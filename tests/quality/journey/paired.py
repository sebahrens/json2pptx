#!/usr/bin/env python3
"""Paired-run benchmark: the same briefs on two engine builds, one agent model, designer templates.

  paired.py plan    --base <ref> --head <ref> [options]     the run matrix; builds and runs nothing (dry run)
  paired.py run     --base <ref> --head <ref> --agent-cmd '<cmd>' [options]
  paired.py report  --results <paired-results.jsonl> [--judge-repeats]
  paired.py frozen  --spec <deck.yaml|json> --base-bin <binary> --head-bin <binary> [options]   no agent, no cost

Standard library only. See README.md ("Paired runs") for the exact command and for what each field means.

A cell is (brief, template, source pack, repeat); the base and the head build each run every cell with the same
agent command and settings, so the per-cell difference head - base is the engine effect. Numeric and conceptual
(number-less) briefs always come in pairs (paired_briefs.json). Each finished run appends one row to the results
file (default: <out>/paired-results.jsonl; the trend file results.jsonl is never touched):

  kinds_used, kinds_count, exhibits_drawn, exhibits_expected, refusals, repairs, fill, min_body_pt,
  gate (ready|pass|blocked|none), gate_pass (1/0), judge_scores (list, when --judge-cmd is set), judge_mean

`report` pairs rows by cell and prints, per metric, the mean and median delta, a bootstrap 95% CI of the mean
delta and an exact two-sided sign test, overall and split by brief type and by template. Authoring repeats
(spread of one build's cells over repeats) and judge repeats (spread of one deck's judge scores) are reported
separately, so a judge's noise is never read as authoring variance.
"""
import argparse, hashlib, json, math, os, random, shlex, shutil, statistics, subprocess, sys, time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import metrics as M  # noqa: E402

DEFAULT_MODEL = "haiku"
# (field, True when higher is better). gate_pass is 1/0; judge_mean only exists when a judge ran.
METRICS = [("kinds_count", True), ("exhibits_drawn", True), ("refusals", False), ("repairs", False),
           ("fill", True), ("min_body_pt", True), ("gate_pass", True), ("judge_mean", True)]
BUILDS = ("base", "head")


# ---------------------------------------------------------------- the matrix

def load_manifest(path=None):
    with open(path or os.path.join(HERE, "paired_briefs.json")) as f:
        return json.load(f)


def cells(manifest, templates=None, packs=None, repeats=1, only=None):
    """Every (brief, template, pack, repeat) cell; numeric and conceptual halves of a pair are never split."""
    out = []
    for pair in manifest["pairs"]:
        if only and pair["id"] not in only:
            continue
        for btype in ("numeric", "conceptual"):
            b = pair[btype]
            for tpl in templates or manifest["templates"]:
                for pack in packs or manifest.get("source_packs", ["default"]):
                    for rep in range(1, repeats + 1):
                        out.append({"pair": pair["id"], "brief_type": btype, "persona": b["persona"],
                                    "memo": b.get("memo"), "template": tpl, "pack": pack, "repeat": rep})
    return out


def cell_key(c):
    return "%s|%s|%s|%s|r%d" % (c["pair"], c["brief_type"], c["template"], c["pack"], c["repeat"])


def schedule(cell_list, builds=BUILDS):
    """(cell, build) in run order. The build order alternates with the repeat so that drift in the model or the
    machine over the session falls on both builds alike."""
    order = []
    for i, c in enumerate(cell_list):
        bs = list(builds) if i % 2 == 0 else list(reversed(builds))
        order.extend((c, b) for b in bs)
    return order


# ---------------------------------------------------------------- reading a run's transcript

def read_calls(logdir):
    """Tool calls of a bridge log: [{n, name, args, sc (structuredContent), is_error}] in order."""
    path = os.path.join(logdir, "calls.jsonl")
    calls = []
    if not os.path.exists(path):
        return calls
    with open(path) as f:
        for line in f:
            if not line.strip():
                continue
            c = json.loads(line)
            if c.get("method") != "tools/call":
                continue
            p = c.get("params") or {}
            sc = None
            rp = os.path.join(logdir, "resp-%03d.json" % c["n"])
            if os.path.exists(rp):
                try:
                    res = (json.load(open(rp)).get("result") or {})
                    sc = res.get("structuredContent")
                    if sc is None and res.get("content") and res["content"][0].get("type") == "text":
                        sc = json.loads(res["content"][0]["text"])
                except (ValueError, KeyError, IndexError, OSError):
                    sc = None
            calls.append({"n": c["n"], "name": p.get("name"), "args": p.get("arguments") or {},
                          "sc": sc if isinstance(sc, dict) else {}, "is_error": bool(c.get("is_error"))})
    return calls


def transcript_metrics(logdir):
    """refusals, repairs and the gate verdict from the call log alone.

    refusals: render_deck_spec calls the server turned down (isError, or ok false).
    repairs:  spec revisions sent after a validate that was not ok, plus repair_slide calls.
    gate:     'ready' when the last render says deterministic_ready, 'pass' when the last validate was ok,
              'blocked' when the last gate call failed, 'none' when the agent never called one."""
    calls = read_calls(logdir)
    refusals = sum(1 for c in calls if c["name"] == "render_deck_spec" and (c["is_error"] or c["sc"].get("ok") is False))
    repairs = sum(1 for c in calls if c["name"] == "repair_slide")
    prev_failed, prev_spec = False, None
    for c in calls:
        if c["name"] != "validate_deck_spec":
            continue
        spec = c["args"].get("spec")
        if prev_failed and spec is not None and spec != prev_spec:
            repairs += 1
        prev_failed = c["sc"].get("ok") is False or c["is_error"]
        prev_spec = spec
    gate = "none"
    for c in calls:
        if c["name"] == "render_deck_spec":
            gate = "ready" if c["sc"].get("deterministic_ready") else "blocked"
        elif c["name"] == "validate_deck_spec":
            gate = "pass" if c["sc"].get("ok") is True else "blocked"
    return {"refusals": refusals, "repairs": repairs, "gate": gate, "gate_pass": 1 if gate in ("ready", "pass") else 0,
            "tool_calls": len(calls)}


def latest_spec(rundir):
    """final-spec.json when the agent wrote it, else the highest spec-vN.json."""
    f = os.path.join(rundir, "final-spec.json")
    if os.path.exists(f):
        return f
    vs = [p for p in os.listdir(rundir) if p.startswith("spec-v") and p.endswith(".json")] if os.path.isdir(rundir) else []
    vs.sort(key=lambda p: int(p[6:-5]) if p[6:-5].isdigit() else -1)
    return os.path.join(rundir, vs[-1]) if vs else None


def find_pptx(rundir):
    for name in ("final.pptx",):
        p = os.path.join(rundir, name)
        if os.path.exists(p):
            return p
    out = os.path.join(rundir, "out")
    hits = []
    for root, _, files in os.walk(out):
        hits += [os.path.join(root, f) for f in files if f.endswith(".pptx")]
    return max(hits, key=os.path.getmtime) if hits else None


def collect_row(rundir, cell, build, commit, model, judge_scores=None):
    """One results row for a finished run, from its directory (spec, pptx, bridge log under rundir/log)."""
    row = {"cell": cell_key(cell), "build": build, "commit": commit, "model": model,
           "pair": cell["pair"], "brief_type": cell["brief_type"], "persona": cell["persona"],
           "template": cell["template"], "pack": cell["pack"], "repeat": cell["repeat"]}
    row.update(transcript_metrics(os.path.join(rundir, "log")))
    spec = latest_spec(rundir)
    if spec is None:
        row.update(kinds_used=[], kinds_count=0, exhibits_drawn=None, exhibits_expected=None, fill=None,
                   min_body_pt=None, no_spec=True)
    else:
        ns = argparse.Namespace(persona=cell["persona"], spec=spec, pptx=find_pptx(rundir),
                                memo=os.path.join(HERE, cell["memo"]) if cell.get("memo") else None, log=None)
        m = M.compute(ns)
        share = m.get("empty_body_share")
        row.update(kinds_used=m["kinds_used"], kinds_count=m["kinds_count"], exhibits_drawn=m["exhibits_drawn"],
                   exhibits_expected=m["exhibits_expected"], fill=None if share is None else round(1 - share, 3),
                   min_body_pt=m["min_body_pt"], slides=m["slides"],
                   owners_dates_not_in_memo=m["fidelity"]["owners_dates_not_in_memo"])
    if judge_scores:
        row["judge_scores"] = judge_scores
        row["judge_mean"] = round(statistics.mean(judge_scores), 3)
    return row


# ---------------------------------------------------------------- running

def git(*a, cwd):
    return subprocess.run(["git", *a], cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


def build_engine(repo, ref, dest):
    """Check `ref` out into a throwaway worktree and build its binary; returns (binary, full commit)."""
    commit = git("rev-parse", ref, cwd=repo)
    wt = dest + "-src"
    if not os.path.isdir(wt):
        git("worktree", "add", "--detach", wt, commit, cwd=repo)
    subprocess.run(["go", "build", "-o", dest, "./cmd/json2pptx"], cwd=wt, check=True)
    return dest, commit


def prompt_for(cell, repo, sock, rundir, binary, model):
    brief = open(os.path.join(HERE, "BRIEF.md")).read()
    persona = open(M.find_persona(cell["persona"])).read()
    return ("%s\n\n---\n\n%s\n\n---\nRun parameters: J=%s (work only in %s), BIN=%s, REPO=%s, template=%s, source pack=%s.\n"
            "The MCP bridge is already running on %s (use mcpd.py call/list on that socket). Use the template named above "
            "wherever the brief names a template. Save every spec revision as spec-vN.json and the final one as "
            "final-spec.json in %s.\n"
            % (brief, persona, rundir, rundir, binary, repo, cell["template"], cell["pack"], sock, rundir))


def run_cell(cell, build, binary, commit, args, run_root, repo):
    rundir = os.path.join(run_root, build, cell_key(cell).replace("|", "_"))
    os.makedirs(os.path.join(rundir, "out"), exist_ok=True)
    sock = "/tmp/jjp-%d-%s.sock" % (os.getpid(), abs(hash(rundir)) % 10 ** 8)
    bridge = None
    if not args.no_bridge:
        bridge = subprocess.Popen([sys.executable, os.path.join(HERE, "mcpd.py"), "serve", sock, os.path.join(rundir, "log"),
                                   "--", binary, "mcp", "--templates-dir", args.templates_dir, "--out", os.path.join(rundir, "out")],
                                  cwd=rundir, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        for _ in range(100):
            if os.path.exists(sock):
                break
            time.sleep(0.1)
    pf = os.path.join(rundir, "prompt.md")
    with open(pf, "w") as f:
        f.write(prompt_for(cell, repo, sock, rundir, binary, args.model))
    cmd = args.agent_cmd.format(prompt_file=pf, J=rundir, BIN=binary, REPO=repo, template=cell["template"],
                                model=args.model, sock=sock, templates_dir=args.templates_dir)
    try:
        with open(os.path.join(rundir, "agent.log"), "w") as lg:
            subprocess.run(cmd, shell=True, cwd=rundir, stdout=lg, stderr=subprocess.STDOUT, timeout=args.timeout)
    except subprocess.TimeoutExpired:
        with open(os.path.join(rundir, "agent.log"), "a") as lg:
            lg.write("\n[paired.py: agent timed out after %ds]\n" % args.timeout)
    finally:
        if bridge:
            subprocess.run([sys.executable, os.path.join(HERE, "mcpd.py"), "stop", sock], capture_output=True)
            try:
                bridge.wait(timeout=15)
            except subprocess.TimeoutExpired:
                bridge.kill()
    scores = run_judge(args, rundir, cell)
    return collect_row(rundir, cell, build, commit, args.model, scores)


def run_judge(args, rundir, cell):
    """--judge-cmd gets {pptx} and {persona}; it prints a JSON object {"score": number} (blind: it is never told the build)."""
    if not args.judge_cmd:
        return None
    pptx = find_pptx(rundir)
    if not pptx:
        return None
    scores = []
    for _ in range(args.judge_repeats):
        r = subprocess.run(args.judge_cmd.format(pptx=pptx, persona=cell["persona"], J=rundir), shell=True,
                           capture_output=True, text=True, timeout=args.timeout)
        try:
            scores.append(float(json.loads(r.stdout.strip().splitlines()[-1])["score"]))
        except (ValueError, KeyError, IndexError):
            pass
    return scores or None


def common_parser(ap):
    ap.add_argument("--base", required=True, help="git ref of the base engine build")
    ap.add_argument("--head", required=True, help="git ref of the head engine build")
    ap.add_argument("--repo", default=os.path.abspath(os.path.join(HERE, "..", "..", "..")))
    ap.add_argument("--manifest")
    ap.add_argument("--templates", help="comma list; default: the manifest's designer templates")
    ap.add_argument("--packs", help="comma list of source packs; default: the manifest's")
    ap.add_argument("--pairs", help="comma list of pair ids to run; default all")
    ap.add_argument("--repeats", type=int, default=1, help="authoring repeats per cell")
    ap.add_argument("--model", default=DEFAULT_MODEL, help="the one agent model for both builds (Haiku is the baseline)")
    ap.add_argument("--out", default="/tmp/jj-paired")
    ap.add_argument("--templates-dir", default=None, help="default: <repo>/templates")


def selected_cells(args):
    return cells(load_manifest(args.manifest), args.templates.split(",") if args.templates else None,
                 args.packs.split(",") if args.packs else None, args.repeats, args.pairs.split(",") if args.pairs else None)


def cmd_plan(args):
    cl = selected_cells(args)
    sched = schedule(cl)
    print("paired run plan: base=%s head=%s model=%s" % (args.base, args.head, args.model))
    print("%d cells x 2 builds = %d agent runs (%d numeric, %d conceptual cells)" % (
        len(cl), len(sched), sum(c["brief_type"] == "numeric" for c in cl), sum(c["brief_type"] == "conceptual" for c in cl)))
    for i, (c, b) in enumerate(sched, 1):
        print("%3d. %-5s %-10s %-24s %-18s %-8s r%d" % (i, b, c["brief_type"], c["persona"], c["template"], c["pack"], c["repeat"]))
    print("no engine was built and no agent was started (dry run)")
    return 0


def cmd_run(args):
    if args.dry_run:
        return cmd_plan(args)
    if not args.agent_cmd:
        sys.exit("--agent-cmd is required (or use --dry-run / the plan subcommand)")
    args.templates_dir = args.templates_dir or os.path.join(args.repo, "templates")
    os.makedirs(args.out, exist_ok=True)
    results = args.results or os.path.join(args.out, "paired-results.jsonl")
    bins = {}
    for build, ref in (("base", args.base), ("head", args.head)):
        bins[build] = build_engine(args.repo, ref, os.path.join(args.out, "j2p-" + build))
        print("%s: %s -> %s" % (build, ref, bins[build][1][:10]), file=sys.stderr)
    for c, build in schedule(selected_cells(args)):
        key = (cell_key(c), build)
        if key in done_keys(results):
            continue  # resume: a finished run is never paid for twice
        binary, commit = bins[build]
        row = run_cell(c, build, binary, commit, args, args.out, args.repo)
        with open(results, "a") as f:
            f.write(json.dumps(row, separators=(",", ":")) + "\n")
        print("%s %s: gate=%s kinds=%s exhibits=%s/%s" % (build, c["persona"], row["gate"], row["kinds_count"],
                                                          row["exhibits_drawn"], row["exhibits_expected"]), file=sys.stderr)
    print("results: " + results)
    return 0


def done_keys(path):
    if not os.path.exists(path):
        return set()
    return {(r["cell"], r["build"]) for r in read_rows(path)}


# ---------------------------------------------------------------- statistics

def sign_test(deltas):
    """Exact two-sided sign test on the non-zero deltas: (positives, negatives, p)."""
    pos = sum(d > 0 for d in deltas)
    neg = sum(d < 0 for d in deltas)
    n = pos + neg
    if n == 0:
        return pos, neg, 1.0
    k = min(pos, neg)
    p = sum(math.comb(n, i) for i in range(k + 1)) / 2 ** n * 2
    return pos, neg, min(1.0, p)


def bootstrap_ci(deltas, n_boot=4000, alpha=0.05, seed=20261216):
    """Percentile bootstrap CI of the mean delta, seeded so a report is reproducible."""
    if not deltas:
        return None
    rng = random.Random(seed)
    k = len(deltas)
    means = sorted(sum(rng.choice(deltas) for _ in range(k)) / k for _ in range(n_boot))
    return means[int(n_boot * alpha / 2)], means[min(n_boot - 1, int(n_boot * (1 - alpha / 2)))]


def read_rows(path):
    with open(path) as f:
        return [json.loads(line) for line in f if line.strip()]


def paired_deltas(rows, metric, where=None):
    """[(cell, head - base)] over cells that have a numeric value on both builds."""
    by = {}
    for r in rows:
        if where and not where(r):
            continue
        v = r.get(metric)
        if isinstance(v, (int, float)) and not isinstance(v, bool):
            by.setdefault(r["cell"], {})[r["build"]] = v
    return [(k, v["head"] - v["base"]) for k, v in sorted(by.items()) if "base" in v and "head" in v]


def summarize(deltas):
    ds = [d for _, d in deltas]
    if not ds:
        return None
    pos, neg, p = sign_test(ds)
    ci = bootstrap_ci(ds)
    return {"n": len(ds), "mean": round(statistics.mean(ds), 3), "median": round(statistics.median(ds), 3),
            "ci95": [round(ci[0], 3), round(ci[1], 3)], "up": pos, "down": neg, "ties": len(ds) - pos - neg,
            "sign_p": round(p, 4)}


def spread(rows, metric, build):
    """Authoring variance: sd of one build's values over repeats of the same cell, averaged over cells with >= 2 repeats."""
    groups = {}
    for r in rows:
        v = r.get(metric)
        if r["build"] == build and isinstance(v, (int, float)):
            groups.setdefault(r["cell"].rsplit("|r", 1)[0], []).append(v)
    sds = [statistics.stdev(g) for g in groups.values() if len(g) >= 2]
    return round(statistics.mean(sds), 3) if sds else None


def judge_spread(rows):
    """Judge noise: sd of the judge's repeated scores of one deck, averaged over decks that have >= 2 scores."""
    sds = [statistics.stdev(r["judge_scores"]) for r in rows if len(r.get("judge_scores") or []) >= 2]
    return round(statistics.mean(sds), 3) if sds else None


def build_report(rows):
    rep = {"runs": len(rows), "builds": {b: sorted({r["commit"][:10] for r in rows if r["build"] == b}) for b in BUILDS},
           "models": sorted({r.get("model", "?") for r in rows}), "overall": {}, "by_brief_type": {}, "by_template": {},
           "by_pack": {}, "template_regressions": [], "authoring_repeat_sd": {}, "judge_repeat_sd": judge_spread(rows)}
    for metric, higher in METRICS:
        s = summarize(paired_deltas(rows, metric))
        if s:
            rep["overall"][metric] = s
        for dim, key in (("brief_type", "by_brief_type"), ("template", "by_template"), ("pack", "by_pack")):
            for val in sorted({r[dim] for r in rows}):
                s = summarize(paired_deltas(rows, metric, lambda r, d=dim, v=val: r[d] == v))
                if s:
                    rep[key].setdefault(val, {})[metric] = s
                    if dim == "template" and ((s["mean"] < 0) if higher else (s["mean"] > 0)) and s["down" if higher else "up"] > s["up" if higher else "down"]:
                        rep["template_regressions"].append({"template": val, "metric": metric, "mean_delta": s["mean"]})
        sd = {b: spread(rows, metric, b) for b in BUILDS}
        if any(v is not None for v in sd.values()):
            rep["authoring_repeat_sd"][metric] = sd
    return rep


def format_report(rep):
    L = ["Paired report: %d runs, base %s, head %s, model %s" % (rep["runs"], ",".join(rep["builds"]["base"]),
                                                              ",".join(rep["builds"]["head"]), ",".join(rep["models"])), ""]
    hdr = "%-18s %3s %8s %8s %-18s %8s %8s" % ("metric (head-base)", "n", "mean", "median", "95% CI", "up/down", "sign p")

    def table(title, block):
        L.append(title)
        L.append(hdr)
        for metric, _ in METRICS:
            s = block.get(metric)
            if s:
                L.append("%-18s %3d %8.3f %8.3f %-18s %8s %8.4f" % (metric, s["n"], s["mean"], s["median"],
                                                                    "[%.3f, %.3f]" % tuple(s["ci95"]), "%d/%d" % (s["up"], s["down"]), s["sign_p"]))
        L.append("")
    table("ALL CELLS (engine effect)", rep["overall"])
    for dim, key in (("brief type", "by_brief_type"), ("template", "by_template"), ("source pack", "by_pack")):
        if len(rep[key]) > 1 or dim == "brief type":
            for val, block in rep[key].items():
                table("%s = %s" % (dim, val), block)
    L.append("Template regressions (mean worse on head and more cells worse than better): " +
             (", ".join("%s/%s %+.3f" % (r["template"], r["metric"], r["mean_delta"]) for r in rep["template_regressions"]) or "none"))
    L.append("Authoring repeat sd (same build, same cell, repeated): " + (json.dumps(rep["authoring_repeat_sd"]) or "n/a"))
    L.append("Judge repeat sd (same deck, scored again): %s" % (rep["judge_repeat_sd"] if rep["judge_repeat_sd"] is not None else "n/a (no judge or one score per deck)"))
    L.append("")
    L.append("Read a delta as real only when its CI excludes 0 and the sign test agrees; authoring sd is the noise floor of a single run.")
    return "\n".join(L)


def cmd_report(args):
    rows = read_rows(args.results)
    rep = build_report(rows)
    print(json.dumps(rep, indent=1) if args.json else format_report(rep))
    return 0


# ---------------------------------------------------------------- frozen-spec render comparison

def _slide_of(path):
    """0-based slide index from a diagnostic path such as /slides/3/..., else None (a deck-level finding)."""
    parts = (path or "").split("/")
    if len(parts) > 2 and parts[1] == "slides" and parts[2].isdigit():
        return int(parts[2])
    return None


def _pdf_slide_hashes(pptx, workdir):
    """sha1 of each slide's rendered PNG (soffice, then pdftoppm); None when the tools are missing or fail."""
    if not (shutil.which("soffice") and shutil.which("pdftoppm")):
        return None
    os.makedirs(workdir, exist_ok=True)
    prof = "file://" + os.path.abspath(os.path.join(workdir, "lo-profile"))
    try:
        subprocess.run(["soffice", "-env:UserInstallation=" + prof, "--headless", "--convert-to", "pdf", "--outdir", workdir, pptx],
                       check=True, capture_output=True, timeout=300)
        pdf = os.path.join(workdir, os.path.splitext(os.path.basename(pptx))[0] + ".pdf")
        subprocess.run(["pdftoppm", "-r", "50", "-png", pdf, os.path.join(workdir, "s")], check=True, capture_output=True, timeout=300)
    except (subprocess.SubprocessError, OSError):
        return None
    pngs = sorted((f for f in os.listdir(workdir) if f.startswith("s-") and f.endswith(".png")),
                  key=lambda f: int(f[2:-4]))
    return [hashlib.sha1(open(os.path.join(workdir, f), "rb").read()).hexdigest() for f in pngs]


def render_frozen(binary, spec, outdir, template=None, templates_dir=None, images=False):
    """Render one saved spec with one binary; returns per-slide findings, layout, fill, min pt and image hash."""
    os.makedirs(outdir, exist_ok=True)
    pptx = os.path.join(outdir, "deck.pptx")
    cmd = [binary, "semantic", "render", spec, "--out", pptx, "--no-manifest"]
    if template:
        cmd += ["--template", template]
    if templates_dir:
        cmd += ["--templates-dir", templates_dir]
    proc = subprocess.run(cmd, capture_output=True, text=True)
    out = proc.stdout
    try:
        env = json.loads(out[out.index("{"):])
    except ValueError:
        env = None
    if env is None or not os.path.exists(pptx):
        return {"ok": False, "error": (proc.stderr or out)[-400:].strip(), "slides": []}
    findings = {}
    deck_level = []
    for d in env.get("diagnostics", []):
        si = _slide_of(d.get("path"))
        (deck_level if si is None else findings.setdefault(si, [])).append(d.get("code"))
    layouts = {}
    for entry in env.get("layouts", []):
        head, _, rest = str(entry).partition(" ")
        if head.isdigit():
            layouts[int(head) - 1] = rest.partition(":")[2].split("(")[0].strip().replace("drawn on ", "", 1) or rest
    stats = []
    try:
        M.pptx_metrics(pptx, None, per_slide=stats)
    except Exception:  # an unreadable deck still compares on findings
        stats = []
    by_index = {s["index"]: s for s in stats}
    hashes = _pdf_slide_hashes(pptx, os.path.join(outdir, "img")) if images else None
    slides = []
    for i in range(env.get("slide_count") or 0):
        st = by_index.get(i, {})
        slides.append({"index": i, "findings": sorted(findings.get(i, [])), "layout": layouts.get(i),
                       "fill": st.get("fill"), "min_pt": st.get("min_pt"),
                       "image": hashes[i] if hashes and i < len(hashes) else None})
    return {"ok": True, "slides": slides, "deck_findings": sorted(deck_level),
            "deterministic_ready": env.get("deterministic_ready"), "content_hash": env.get("content_hash")}


def _delta(a, b):
    return None if a is None or b is None else round(b - a, 3)


def compare_frozen(base, head):
    """Per-slide head-versus-base differences for two render_frozen results."""
    rows = []
    for i in range(max(len(base["slides"]), len(head["slides"]))):
        a = base["slides"][i] if i < len(base["slides"]) else None
        b = head["slides"][i] if i < len(head["slides"]) else None
        if a is None or b is None:
            rows.append({"index": i, "missing": "base" if a is None else "head"})
            continue
        row = {"index": i,
               "findings_added": sorted(set(b["findings"]) - set(a["findings"])),
               "findings_removed": sorted(set(a["findings"]) - set(b["findings"])),
               "layout": [a["layout"], b["layout"]] if a["layout"] != b["layout"] else None,
               "fill_delta": _delta(a["fill"], b["fill"]), "min_pt_delta": _delta(a["min_pt"], b["min_pt"]),
               "image_changed": None if a["image"] is None or b["image"] is None else a["image"] != b["image"]}
        row["changed"] = bool(row["findings_added"] or row["findings_removed"] or row["layout"] or row["fill_delta"]
                              or row["min_pt_delta"] or row["image_changed"])
        rows.append(row)
    return {"slides": rows, "changed_slides": [r["index"] for r in rows if r.get("changed") or r.get("missing")],
            "deck_findings_added": sorted(set(head["deck_findings"]) - set(base["deck_findings"])),
            "deck_findings_removed": sorted(set(base["deck_findings"]) - set(head["deck_findings"])),
            "identical_content": base.get("content_hash") is not None and base.get("content_hash") == head.get("content_hash")}


def format_frozen(cmp_):
    lines = ["frozen-spec comparison (head vs base): %d slide(s) differ%s" % (
        len(cmp_["changed_slides"]), "; content hash identical" if cmp_["identical_content"] else "")]
    for r in cmp_["slides"]:
        if r.get("missing"):
            lines.append("  slide %d: missing in %s" % (r["index"] + 1, r["missing"]))
        elif r["changed"]:
            bits = []
            if r["layout"]:
                bits.append("layout %s -> %s" % tuple(r["layout"]))
            if r["findings_added"]:
                bits.append("+findings " + ",".join(r["findings_added"]))
            if r["findings_removed"]:
                bits.append("-findings " + ",".join(r["findings_removed"]))
            if r["fill_delta"]:
                bits.append("fill %+.3f" % r["fill_delta"])
            if r["min_pt_delta"]:
                bits.append("min pt %+.1f" % r["min_pt_delta"])
            if r["image_changed"]:
                bits.append("image differs")
            lines.append("  slide %d: %s" % (r["index"] + 1, "; ".join(bits)))
    for key, sign in (("deck_findings_added", "+"), ("deck_findings_removed", "-")):
        if cmp_[key]:
            lines.append("  deck %sfindings %s" % (sign, ",".join(cmp_[key])))
    return "\n".join(lines)


def cmd_frozen(args):
    results = {}
    for name, binary in (("base", args.base_bin), ("head", args.head_bin)):
        results[name] = render_frozen(binary, args.spec, os.path.join(args.out, name), args.template, args.templates_dir, args.images)
        if not results[name]["ok"]:
            print("%s render failed: %s" % (name, results[name]["error"]), file=sys.stderr)
            return 1
    cmp_ = compare_frozen(results["base"], results["head"])
    print(json.dumps(cmp_, indent=1) if args.json else format_frozen(cmp_))
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("plan", help="dry run: print the run matrix")
    common_parser(p)
    p.set_defaults(fn=cmd_plan)
    r = sub.add_parser("run", help="build both refs, run every cell on both, append rows")
    common_parser(r)
    r.add_argument("--agent-cmd", help="shell command per run; placeholders {prompt_file} {J} {BIN} {REPO} {template} {model} {sock} {templates_dir}")
    r.add_argument("--judge-cmd", help="shell command per scoring; placeholders {pptx} {persona} {J}; prints {\"score\": n}")
    r.add_argument("--judge-repeats", type=int, default=1)
    r.add_argument("--timeout", type=int, default=2400, help="seconds per agent run")
    r.add_argument("--results", help="default: <out>/paired-results.jsonl")
    r.add_argument("--no-bridge", action="store_true", help="do not start the MCP bridge (the agent writes its own log/)")
    r.add_argument("--dry-run", action="store_true")
    r.set_defaults(fn=cmd_run)
    q = sub.add_parser("report", help="paired deltas from a results file")
    q.add_argument("--results", required=True)
    q.add_argument("--json", action="store_true")
    q.set_defaults(fn=cmd_report)
    f = sub.add_parser("frozen", help="render one saved spec with a base and a head binary; per-slide diffs (no agent)")
    f.add_argument("--spec", required=True)
    f.add_argument("--base-bin", required=True)
    f.add_argument("--head-bin", required=True)
    f.add_argument("--template")
    f.add_argument("--templates-dir")
    f.add_argument("--out", default="frozen-out")
    f.add_argument("--images", action="store_true", help="also hash each rendered slide image (needs soffice and pdftoppm)")
    f.add_argument("--json", action="store_true")
    f.set_defaults(fn=cmd_frozen)
    args = ap.parse_args(argv)
    return args.fn(args)


if __name__ == "__main__":
    sys.exit(main())
