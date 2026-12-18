#!/usr/bin/env python3
"""Paired-run benchmark: the same briefs on two engine builds, one agent model, designer templates.

  paired.py plan    --base <ref> --head <ref> [options]     the run matrix; builds and runs nothing (dry run)
  paired.py run     --base <ref> --head <ref> --agent-cmd '<cmd>' [options]
  paired.py report  --results <paired-results.jsonl> [--judge-repeats]
  paired.py frozen  --spec <deck.yaml|json> --base-bin <binary> --head-bin <binary> [options]   no agent, no cost
  paired.py frozen-run --run-dir <out>/head --base-bin <binary> --head-bin <binary> [options]    every spec of a run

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
import argparse, collections, concurrent.futures, hashlib, json, math, os, random, re, shlex, shutil, statistics, subprocess, sys, tempfile, time, zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import metrics as M  # noqa: E402

DEFAULT_MODEL = "haiku"
# (field, True when higher is better). gate_pass is 1/0; judge_mean only exists when a judge ran.
METRICS = [("kinds_count", True), ("exhibits_drawn", True), ("refusals", False), ("repairs", False),
           ("fill", True), ("min_body_pt", True), ("layouts_per_deck", True), ("top_layout_share", False),
           ("gate_pass", True), ("judge_mean", True)]
BUILDS = ("base", "head")
PPTX_METRICS = {"fill", "min_body_pt", "layouts_per_deck", "top_layout_share", "judge_mean", "judge_scores"}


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


REPO_TEMPLATES = os.path.abspath(os.path.join(HERE, "..", "..", "..", "templates"))


def theme_names(pptx):
    """Theme names (a:theme name=...) of a pptx or potx, as a set; empty when the file cannot be read."""
    names = set()
    try:
        with zipfile.ZipFile(pptx) as z:
            for n in z.namelist():
                if re.match(r"ppt/theme/theme\d+\.xml$", n):
                    m = re.search(rb"<a:theme\b[^>]*?\bname=\"([^\"]*)\"", z.read(n))
                    if m:
                        names.add(m.group(1).decode("utf-8", "replace"))
    except (OSError, zipfile.BadZipFile, KeyError):
        pass
    return names


def on_template(pptx, template, templates_dir=None):
    """True when every theme of the deck is a theme of templates/<template>.pptx. A deck rendered on another
    template carries that template's theme names (a persona that re-renders the spec on midnight-blue ends with
    a Midnight Blue deck), whatever its file time says."""
    tpl = os.path.join(templates_dir or REPO_TEMPLATES, template + ".pptx")
    want, have = theme_names(tpl), theme_names(pptx)
    return bool(want) and bool(have) and have <= want


def find_pptx(rundir, template=None, templates_dir=None):
    """(path, matched): the newest pptx under <rundir>/out rendered on `template`. Without a template, or when no
    deck matches it, return a fallback path for diagnostics. Prefer final.pptx among eligible decks."""
    p = os.path.join(rundir, "final.pptx")
    final = p if os.path.isfile(p) else None
    hits = []
    for root, _, files in os.walk(os.path.join(rundir, "out")):
        hits += [os.path.join(root, f) for f in files if f.endswith(".pptx")]
    hits.sort(key=os.path.getmtime, reverse=True)
    if final:
        hits.insert(0, final)
    if not hits:
        return None, None
    if template:
        for h in hits:
            if on_template(h, template, templates_dir):
                return h, True
    return hits[0], (False if template else None)


def collect_row(rundir, cell, build, commit, model, judge_scores=None, templates_dir=None):
    """One results row for a finished run, from its directory (spec, pptx, bridge log under rundir/log)."""
    row = {"cell": cell_key(cell), "build": build, "commit": commit, "model": model,
           "pair": cell["pair"], "brief_type": cell["brief_type"], "persona": cell["persona"],
           "template": cell["template"], "pack": cell["pack"], "repeat": cell["repeat"]}
    audit = os.path.join(rundir, "outside-files.json")
    if os.path.isfile(audit):
        row["outside_run_files"] = M.load_json(audit)
    row.update(transcript_metrics(os.path.join(rundir, "log")))
    pptx, matched = find_pptx(rundir, cell["template"], templates_dir)
    row["pptx_template_match"] = matched
    spec = latest_spec(rundir)
    if spec is None:
        row.update(kinds_used=[], kinds_count=0, exhibits_drawn=None, exhibits_expected=None, fill=None,
                   min_body_pt=None, layouts_per_deck=None, top_layout=None, top_layout_share=None, no_spec=True)
    else:
        ns = argparse.Namespace(persona=cell["persona"], spec=spec, pptx=pptx if matched else None,
                                memo=os.path.join(HERE, cell["memo"]) if cell.get("memo") else None, log=None)
        m = M.compute(ns)
        share = m.get("empty_body_share")
        row.update(kinds_used=m["kinds_used"], kinds_count=m["kinds_count"], exhibits_drawn=m["exhibits_drawn"],
                   exhibits_expected=m["exhibits_expected"], fill=None if share is None else round(1 - share, 3),
                   min_body_pt=m["min_body_pt"], slides=m["slides"], layouts_per_deck=m.get("layouts_per_deck"),
                   top_layout=m.get("top_layout"), top_layout_share=m.get("top_layout_share"),
                   owners_dates_not_in_memo=m["fidelity"]["owners_dates_not_in_memo"])
    if matched and judge_scores:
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


ASSETS_DIR = os.path.join(HERE, "fixtures", "assets")


def pack_files(manifest, cell):
    """Source-pack files (absolute paths) for a cell. 'default' is the brief alone and has none; a pack lists
    paths relative to this directory, with {persona} and {pair} filled in. A pack the manifest does not define is an error."""
    defs = manifest.get("pack_files", {})
    if cell["pack"] != "default" and cell["pack"] not in defs:
        raise SystemExit("unknown source pack %r: define it under pack_files in the manifest" % cell["pack"])
    return [os.path.join(HERE, f.format(persona=cell["persona"], pair=cell["pair"])) for f in defs.get(cell["pack"], [])]


def stage_inputs(rundir, manifest, cell):
    """Copy what the brief points at into the run directory: placeholder images to <J>/assets/ (so a brief naming
    $J/assets/<file> never hits a missing image) and the cell's source-pack files to <J>/sources/. Returns the
    staged source files."""
    if os.path.isdir(ASSETS_DIR):
        shutil.copytree(ASSETS_DIR, os.path.join(rundir, "assets"), dirs_exist_ok=True)
    staged = []
    for src in pack_files(manifest, cell):
        dst = os.path.join(rundir, "sources", os.path.basename(src))
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        shutil.copyfile(src, dst)
        staged.append(dst)
    return staged


def other_template(template, templates):
    """The template a persona renders its second pass on: the next of the manifest's templates after the cell's."""
    pool = [t for t in templates if t != template] or ["midnight-blue"]
    return pool[(list(templates).index(template) if template in templates else 0) % len(pool)]


def prompt_for(cell, repo, sock, rundir, binary, model, sources=(), templates=()):
    brief = open(os.path.join(HERE, "BRIEF.md")).read()
    persona = M.fill_persona(open(M.find_persona(cell["persona"])).read(), cell["template"],
                             other_template(cell["template"], templates))
    pack = ("Source pack %s: besides the brief, read these files in full before authoring; they are source material, so "
            "the brief's no-invention rule covers them too: %s." % (cell["pack"], ", ".join(sources))
            if sources else "Source pack %s: the brief above is the only source." % cell["pack"])
    return ("%s\n\n---\n\n%s\n\n---\nRun parameters: J=%s (work only in %s), BIN=%s, REPO=%s, template=%s.\n%s\n"
            "Images the brief names under $J/assets/ are placeholders already in place.\n"
            "The MCP bridge is already running on %s (use mcpd.py call/list on that socket). Use the template named above "
            "wherever the brief names a template. Save every spec revision as spec-vN.json and the final one as "
            "final-spec.json in %s.\n"
            % (brief, persona, rundir, rundir, binary, repo, cell["template"], pack, sock, rundir))


def _outside_files(root, manifest, results=None):
    """Inventory files outside recognized cells, omitting only harness artifacts."""
    root = os.path.abspath(root)
    owned = {"paired-results.jsonl", "paired-results.recollected.jsonl", "j2p-head", "j2p-base"}
    if results:
        owned.add(os.path.relpath(results, root))
    found = {}
    for base, dirs, files in os.walk(root):
        parent = os.path.relpath(base, root)
        if parent == ".":
            dirs[:] = [n for n in dirs if n not in ("j2p-base-src", "j2p-head-src", ".git")]
        elif parent in BUILDS:
            dirs[:] = [n for n in dirs if not cell_from_dirname(n, manifest)]
        for name in files:
            path = os.path.join(base, name)
            rel = os.path.relpath(path, root)
            if rel not in owned:
                st = os.lstat(path)
                found[rel] = (st.st_size, st.st_mtime_ns)
    return found


def run_cell(cell, build, binary, commit, args, run_root, repo):
    # Give relative paths (even ../helpers or ../../scripts) a fresh parent
    # unique to this invocation. Only the working directory is published.
    name = cell_key(cell).replace("|", "_")
    if os.path.basename(name) != name or build not in BUILDS:
        raise ValueError("invalid benchmark cell path")
    run_root = os.path.abspath(run_root)
    dest = os.path.join(run_root, build, name)
    manifest = load_manifest(getattr(args, "manifest", None))
    results = getattr(args, "results", None)
    before = _outside_files(run_root, manifest, results)
    with tempfile.TemporaryDirectory(prefix="paired-") as sandbox:
        work = os.path.join(sandbox, "agent", name)
        os.makedirs(work)
        _run_agent(cell, os.path.abspath(binary), args, work, os.path.abspath(repo))
        escaped = []
        for base, dirs, files in os.walk(sandbox):
            dirs[:] = [n for n in dirs if os.path.join(base, n) != work]
            escaped.extend(os.path.relpath(os.path.join(base, n), work) for n in files)
        # Preserve the bridge transcript and relative paths of the agent's
        # own files. A resumed job cannot see artifacts from earlier cells.
        shutil.copytree(work, dest, dirs_exist_ok=True, symlinks=True)
    after = _outside_files(run_root, manifest, results)
    escaped.extend(k for k, v in after.items() if before.get(k) != v)
    if escaped:
        with open(os.path.join(dest, "outside-files.json"), "w") as f:
            json.dump(sorted(escaped), f)
        print("outside run directory:", sorted(escaped), file=sys.stderr)
    scores = run_judge(args, dest, cell)
    return collect_row(dest, cell, build, commit, args.model, scores, args.templates_dir)


def _run_agent(cell, binary, args, rundir, repo):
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
    manifest = load_manifest(getattr(args, "manifest", None))
    sources = stage_inputs(rundir, manifest, cell)
    pf = os.path.join(rundir, "prompt.md")
    with open(pf, "w") as f:
        f.write(prompt_for(cell, repo, sock, rundir, binary, args.model, sources,
                              manifest.get("templates", ())))
    cmd = args.agent_cmd.format(prompt_file=pf, J=rundir, BIN=binary, REPO=repo, template=cell["template"],
                                model=args.model, sock=sock, templates_dir=args.templates_dir)
    try:
        with open(os.path.join(rundir, "agent.log"), "w") as lg:
            env = dict(os.environ, TMPDIR=rundir, TMP=rundir, TEMP=rundir, J=rundir,
                       PYTHONDONTWRITEBYTECODE="1")
            subprocess.run(cmd, shell=True, cwd=rundir, env=env, stdout=lg,
                           stderr=subprocess.STDOUT, timeout=args.timeout)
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


def run_judge(args, rundir, cell):
    """--judge-cmd gets {pptx} and {persona}; it prints a JSON object {"score": number} (blind: it is never told the build)."""
    if not args.judge_cmd:
        return None
    pptx, matched = find_pptx(rundir, cell["template"], args.templates_dir)
    if not matched:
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
    args.repo = os.path.abspath(args.repo)
    args.out = os.path.abspath(args.out)
    args.templates_dir = os.path.abspath(args.templates_dir or os.path.join(args.repo, "templates"))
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


def metric_value(row, metric):
    # Older reports without the match flag can still be read. Rows that
    # explicitly lack a matching deck cannot provide artifact metrics.
    if metric in PPTX_METRICS and "pptx_template_match" in row and row["pptx_template_match"] is not True:
        return None
    return row.get(metric)


def paired_deltas(rows, metric, where=None):
    """[(cell, head - base)] over cells that have a numeric value on both builds."""
    by = {}
    for r in rows:
        if where and not where(r):
            continue
        v = metric_value(r, metric)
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
        v = metric_value(r, metric)
        if r["build"] == build and isinstance(v, (int, float)):
            groups.setdefault(r["cell"].rsplit("|r", 1)[0], []).append(v)
    sds = [statistics.stdev(g) for g in groups.values() if len(g) >= 2]
    return round(statistics.mean(sds), 3) if sds else None


def group_key(cell):
    """A cell without its repeat suffix: the repeats of one authoring setup share it."""
    return cell.rsplit("|r", 1)[0]


def delta_spread(rows, metric):
    """Authoring noise of the engine effect: sd of head - base over the repeats of one setup, averaged over setups
    with >= 2 paired repeats. A mean delta smaller than this is inside what a single repeat can do by chance."""
    groups = {}
    for cell, d in paired_deltas(rows, metric):
        groups.setdefault(group_key(cell), []).append(d)
    sds = [statistics.stdev(g) for g in groups.values() if len(g) >= 2]
    return round(statistics.mean(sds), 3) if sds else None


def repeat_counts(rows):
    """{cells (setups), with_repeats, max_repeats} over one build's rows."""
    groups = {}
    for r in rows:
        if r["build"] == "base":
            groups[group_key(r["cell"])] = groups.get(group_key(r["cell"]), 0) + 1
    return {"setups": len(groups), "with_repeats": sum(1 for n in groups.values() if n >= 2), "max_repeats": max(groups.values(), default=0)}


def without_pack(cell):
    """cell key with the pack field removed (pair|type|template|pack|rN -> pair|type|template|rN), None for other shapes."""
    parts = cell.split("|")
    return "|".join(parts[:3] + parts[4:]) if len(parts) == 5 else None


def pack_value_table(rows, metric):
    """{(cell without pack, build): {pack: value}} for numeric values."""
    out = {}
    for r in rows:
        k = without_pack(r["cell"])
        v = metric_value(r, metric)
        if k and isinstance(v, (int, float)) and not isinstance(v, bool):
            out.setdefault((k, r["build"]), {})[r.get("pack", "default")] = v
    return out


def pack_effects(rows, metric, pack, base_pack="default"):
    """Source-pack effect per build: the same cell on the same build with `pack` minus with `base_pack`, as
    [(cell, delta)] per build; and the interaction, (head - base) under `pack` minus (head - base) under `base_pack`."""
    t = pack_value_table(rows, metric)
    eff = {b: sorted((k, v[pack] - v[base_pack]) for (k, build), v in t.items() if build == b and pack in v and base_pack in v)
           for b in BUILDS}
    inter = []
    for k in sorted({k for k, _ in t}):
        vals = [t.get((k, b), {}) for b in BUILDS]
        if all(pack in v and base_pack in v for v in vals):
            inter.append((k, (vals[1][pack] - vals[0][pack]) - (vals[1][base_pack] - vals[0][base_pack])))
    return eff, inter


def judge_spread(rows):
    """Judge noise: sd of the judge's repeated scores of one deck, averaged over decks that have >= 2 scores."""
    scores = [metric_value(r, "judge_scores") for r in rows]
    sds = [statistics.stdev(values) for values in scores if values and len(values) >= 2]
    return round(statistics.mean(sds), 3) if sds else None


def build_report(rows):
    rep = {"runs": len(rows), "builds": {b: sorted({r["commit"][:10] for r in rows if r["build"] == b}) for b in BUILDS},
           "models": sorted({r.get("model", "?") for r in rows}), "overall": {}, "by_brief_type": {}, "by_template": {},
           "by_pack": {}, "template_regressions": [], "authoring_repeats": repeat_counts(rows), "authoring_repeat_sd": {},
           "authoring_delta_sd": {}, "judge_repeat_sd": judge_spread(rows), "source_pack_effect": {}, "pack_interaction": {}}
    rep["runs_without_matching_pptx"] = sum("pptx_template_match" in r and r["pptx_template_match"] is not True for r in rows)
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
        dsd = delta_spread(rows, metric)
        if dsd is not None:
            rep["authoring_delta_sd"][metric] = dsd
            if metric in rep["overall"]:
                rep["overall"][metric]["inside_authoring_noise"] = abs(rep["overall"][metric]["mean"]) <= dsd
    for pack in sorted({r.get("pack", "default") for r in rows} - {"default"}):
        for metric, _ in METRICS:
            eff, inter = pack_effects(rows, metric, pack)
            for b in BUILDS:
                s = summarize(eff[b])
                if s:
                    rep["source_pack_effect"].setdefault(pack, {}).setdefault(b, {})[metric] = s
            s = summarize(inter)
            if s:
                rep["pack_interaction"].setdefault(pack, {})[metric] = s
    return rep


def format_report(rep):
    L = ["Paired report: %d runs, base %s, head %s, model %s" % (rep["runs"], ",".join(rep["builds"]["base"]),
                                                              ",".join(rep["builds"]["head"]), ",".join(rep["models"])), ""]
    if rep.get("runs_without_matching_pptx"):
        L.append("%d runs had no PPTX on the selected template. Excluded from PPTX metrics." % rep["runs_without_matching_pptx"])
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
    rc = rep["authoring_repeats"]
    L.append("AUTHORING REPEATS (the agent run again on the same cell; kept apart from judge repeats): %d setups, %d with repeats, max %d" % (
        rc["setups"], rc["with_repeats"], rc["max_repeats"]))
    if rep["authoring_repeat_sd"]:
        L.append("%-18s %10s %10s %12s  %s" % ("metric", "sd base", "sd head", "sd head-base", "overall delta vs that noise"))
        for metric, _ in METRICS:
            sd = rep["authoring_repeat_sd"].get(metric)
            if sd:
                dsd = rep["authoring_delta_sd"].get(metric)
                ov = rep["overall"].get(metric)
                verdict = "" if ov is None or dsd is None else ("inside authoring noise" if ov.get("inside_authoring_noise") else "above authoring noise")
                L.append("%-18s %10s %10s %12s  %s" % (metric, sd.get("base") if sd.get("base") is not None else "n/a",
                                                         sd.get("head") if sd.get("head") is not None else "n/a",
                                                         dsd if dsd is not None else "n/a", verdict))
    else:
        L.append("  n/a: every cell ran once (--repeats 1), so a delta cannot be compared with run-to-run noise")
    L.append("JUDGE REPEATS (one deck scored again): %s" % (rep["judge_repeat_sd"] if rep["judge_repeat_sd"] is not None else "n/a (no judge or one score per deck)"))
    L.append("")
    if rep["source_pack_effect"]:
        L.append("SOURCE-PACK EFFECT (same build, same cell: pack minus default; the engine is held fixed)")
        for pack, byb in rep["source_pack_effect"].items():
            for b in BUILDS:
                if b in byb:
                    table("pack %s - default, on the %s build" % (pack, b), byb[b])
        L.append("ENGINE x PACK (head-base under the pack minus head-base under default; near 0 means the engine effect does not depend on the pack)")
        for pack, block in rep["pack_interaction"].items():
            table("pack %s" % pack, block)
        L.append("Engine effect inside each pack is the 'source pack = ...' tables above.")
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


# ---------------------------------------------------------------- frozen-spec comparison over a whole run directory

def run_dirs(root):
    """[(name, spec path, template or None)] for every run directory under `root` that holds a spec.

    The template is the third field of the directory name (pair_type_template_pack_rN, as `run` names them)."""
    out = []
    for name in sorted(os.listdir(root)):
        d = os.path.join(root, name)
        if not os.path.isdir(d):
            continue
        spec = latest_spec(d)
        if spec is None:
            continue
        parts = name.split("_")
        out.append((name, spec, parts[2] if len(parts) == 5 else None))
    return out


def _layout_stats(render):
    names = [sl["layout"] for sl in render["slides"] if sl.get("layout")]
    if not names:
        return None, None
    top = collections.Counter(names).most_common(1)[0][1]
    return len(set(names)), round(top / len(names), 3)


def frozen_deck(name, spec, template, args):
    """Render one saved spec with both binaries; {name, template, ok, error | comparison + layout stats}."""
    res = {}
    for build, binary in (("base", args.base_bin), ("head", args.head_bin)):
        res[build] = render_frozen(binary, spec, os.path.join(args.out, name, build), args.template or template,
                                   args.templates_dir, args.images)
        if not res[build]["ok"]:
            return {"name": name, "template": args.template or template, "ok": False,
                    "error": "%s render failed: %s" % (build, res[build]["error"])}
    cmp_ = compare_frozen(res["base"], res["head"])
    bl, bs = _layout_stats(res["base"])
    hl, hs = _layout_stats(res["head"])
    cmp_.update(name=name, template=args.template or template, ok=True, slides_total=len(res["base"]["slides"]),
                layouts_per_deck={"base": bl, "head": hl}, top_layout_share={"base": bs, "head": hs})
    return cmp_


def aggregate_frozen(decks):
    """Totals over the decks that rendered: slides changed, layout changes, mean fill and min-pt deltas, findings
    added and removed by code, layouts per deck and the share on the busiest layout on each build."""
    ok = [d for d in decks if d["ok"]]
    rows = [r for d in ok for r in d["slides"] if "missing" not in r]
    fills = [r["fill_delta"] for r in rows if r["fill_delta"] is not None]
    pts = [r["min_pt_delta"] for r in rows if r["min_pt_delta"] is not None]
    added, removed = collections.Counter(), collections.Counter()
    for r in rows:
        added.update(r["findings_added"])
        removed.update(r["findings_removed"])
    for d in ok:
        added.update(d["deck_findings_added"])
        removed.update(d["deck_findings_removed"])

    def mean(key, build):
        v = [d[key][build] for d in ok if d[key][build] is not None]
        return round(statistics.mean(v), 3) if v else None

    return {"decks": len(decks), "decks_failed": len(decks) - len(ok), "slides": sum(d["slides_total"] for d in ok),
            "slides_changed": sum(len(d["changed_slides"]) for d in ok),
            "decks_unchanged": sum(1 for d in ok if not d["changed_slides"] and not d["deck_findings_added"] and not d["deck_findings_removed"]),
            "decks_identical_content": sum(1 for d in ok if d["identical_content"]),
            "layout_changes": sum(1 for r in rows if r["layout"]),
            "fill_delta": {"slides": len(fills), "mean": round(statistics.mean(fills), 4) if fills else None,
                           "up": sum(f > 0 for f in fills), "down": sum(f < 0 for f in fills)},
            "min_pt_delta": {"slides": len(pts), "mean": round(statistics.mean(pts), 3) if pts else None,
                             "up": sum(f > 0 for f in pts), "down": sum(f < 0 for f in pts)},
            "findings_added": dict(sorted(added.items())), "findings_removed": dict(sorted(removed.items())),
            "layouts_per_deck_mean": {b: mean("layouts_per_deck", b) for b in BUILDS},
            "top_layout_share_mean": {b: mean("top_layout_share", b) for b in BUILDS}}


def format_frozen_run(decks, agg):
    L = ["frozen-spec comparison over a run directory (head vs base): %d deck(s), %d failed, %d slides, %d changed (%d deck(s) unchanged, %d with identical content)" % (
        agg["decks"], agg["decks_failed"], agg["slides"], agg["slides_changed"], agg["decks_unchanged"], agg["decks_identical_content"]),
        "  layout changes: %d" % agg["layout_changes"],
        "  fill delta: mean %s over %d slides (%d up, %d down)" % (agg["fill_delta"]["mean"], agg["fill_delta"]["slides"], agg["fill_delta"]["up"], agg["fill_delta"]["down"]),
        "  min pt delta: mean %s over %d slides (%d up, %d down)" % (agg["min_pt_delta"]["mean"], agg["min_pt_delta"]["slides"], agg["min_pt_delta"]["up"], agg["min_pt_delta"]["down"]),
        "  findings added: %s" % (json.dumps(agg["findings_added"]) if agg["findings_added"] else "none"),
        "  findings removed: %s" % (json.dumps(agg["findings_removed"]) if agg["findings_removed"] else "none"),
        "  layouts per deck (mean): base %s, head %s; share of slides on the busiest layout (mean): base %s, head %s" % (
            agg["layouts_per_deck_mean"]["base"], agg["layouts_per_deck_mean"]["head"],
            agg["top_layout_share_mean"]["base"], agg["top_layout_share_mean"]["head"]), "", "per deck:"]
    for d in decks:
        if not d["ok"]:
            L.append("  %s: FAILED %s" % (d["name"], d["error"].splitlines()[0] if d["error"] else ""))
            continue
        L.append("  %s: %d/%d slides changed%s" % (d["name"], len(d["changed_slides"]), d["slides_total"],
                                                  ("; layouts %s -> %s" % (d["layouts_per_deck"]["base"], d["layouts_per_deck"]["head"])
                                                   if d["layouts_per_deck"]["base"] != d["layouts_per_deck"]["head"] else "")))
    return "\n".join(L)


def cmd_frozen_run(args):
    if args.stage_assets:  # runs made before the placeholder assets shipped: a spec naming $J/assets/<file> cannot render
        for name, spec, _ in run_dirs(args.run_dir):
            target = os.path.join(args.run_dir, name, "assets")
            if os.path.isdir(ASSETS_DIR):
                shutil.copytree(ASSETS_DIR, target, dirs_exist_ok=True)
    todo = [t for t in run_dirs(args.run_dir) if not args.only or any(o in t[0] for o in args.only.split(","))]
    if not todo:
        print("no run directory with a spec under %s" % args.run_dir, file=sys.stderr)
        return 1
    with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, args.jobs)) as ex:
        decks = list(ex.map(lambda t: frozen_deck(t[0], t[1], t[2], args), todo))
    agg = aggregate_frozen(decks)
    if args.json:
        print(json.dumps({"aggregate": agg, "decks": decks}, indent=1))
    else:
        print(format_frozen_run(decks, agg))
    return 1 if agg["decks_failed"] else 0


TRANSCRIPT_KEYS = ("refusals", "repairs", "gate", "gate_pass", "tool_calls")


def cell_from_dirname(name, manifest):
    """Cell of a run directory named <pair>_<brief_type>_<template>_<pack>_r<N> (cell_key with | as _)."""
    parts = name.split("_")
    if len(parts) != 5 or not re.fullmatch(r"r\d+", parts[4]):
        return None
    pair, btype, tpl, pack, rep = parts
    brief = next((p[btype] for p in manifest["pairs"] if p["id"] == pair and btype in p), None)
    if brief is None:
        return None
    return {"pair": pair, "brief_type": btype, "persona": brief["persona"], "memo": brief.get("memo"),
            "template": tpl, "pack": pack, "repeat": int(rep[1:])}


def recollect_rows(out, templates_dir=None, manifest=None, old_results=None, model=DEFAULT_MODEL):
    """Rebuild every row from the run directories under <out>/<build>/ with the template-matched deck, running no
    agent. The cell and the commit come from the existing row when there is one, else from the directory name;
    judge scores and transcript metrics are kept from the old row."""
    manifest = manifest or load_manifest()
    old = {}
    if old_results and os.path.exists(old_results):
        old = {(r["cell"], r["build"]): r for r in read_rows(old_results)}
    outside = sorted(_outside_files(out, manifest, old_results))
    if outside:
        print("unattributed files outside run directories:", outside, file=sys.stderr)
    rows = []
    for build in BUILDS:
        bdir = os.path.join(out, build)
        for name in sorted(os.listdir(bdir)) if os.path.isdir(bdir) else []:
            rundir = os.path.join(bdir, name)
            cell = cell_from_dirname(name, manifest)
            if cell is None or not os.path.isdir(rundir):
                continue
            prev = old.get((cell_key(cell), build), {})
            cell["persona"] = prev.get("persona", cell["persona"])
            row = collect_row(rundir, cell, build, prev.get("commit", ""), prev.get("model", model),
                              prev.get("judge_scores") if prev.get("pptx_template_match") is True else None, templates_dir)
            if outside:
                row["unattributed_files"] = outside
            row.update({k: prev[k] for k in TRANSCRIPT_KEYS if k in prev})
            rows.append(row)
    return rows


def cmd_recollect(args):
    dest = args.results or os.path.join(args.out, "paired-results.recollected.jsonl")
    rows = recollect_rows(args.out, args.templates_dir, load_manifest(args.manifest), os.path.join(args.out, "paired-results.jsonl"), args.model)
    with open(dest, "w") as f:
        for r in rows:
            f.write(json.dumps(r, separators=(",", ":")) + "\n")
    miss = sum(1 for r in rows if r.get("pptx_template_match") is not True)
    print("recollected %d rows (%d without a deck on the cell's template) -> %s" % (len(rows), miss, dest))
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
    fr = sub.add_parser("frozen-run", help="frozen-spec comparison over every run directory of a finished run (no agent, no cost)")
    fr.add_argument("--run-dir", required=True, help="a build's run directory, e.g. <out>/head: one subdirectory per cell")
    fr.add_argument("--base-bin", required=True)
    fr.add_argument("--head-bin", required=True)
    fr.add_argument("--template", help="override the template read from each directory name")
    fr.add_argument("--templates-dir")
    fr.add_argument("--out", default="frozen-run-out")
    fr.add_argument("--only", help="comma list of substrings; keep run directories whose name contains one")
    fr.add_argument("--jobs", type=int, default=4, help="decks rendered in parallel")
    fr.add_argument("--stage-assets", action="store_true",
                    help="copy the placeholder images into each run directory's assets/ first (only for runs made without them)")
    fr.add_argument("--images", action="store_true", help="also hash each rendered slide image (needs soffice and pdftoppm)")
    fr.add_argument("--json", action="store_true")
    fr.set_defaults(fn=cmd_frozen_run)
    rc = sub.add_parser("recollect", help="rebuild every row from the run directories with the template-matched deck (no agent)")
    rc.add_argument("--out", required=True, help="the run's --out: holds base/, head/ and paired-results.jsonl")
    rc.add_argument("--results", help="file to write; default <out>/paired-results.recollected.jsonl (the old rows are read from <out>/paired-results.jsonl)")
    rc.add_argument("--manifest")
    rc.add_argument("--templates-dir", default=None, help="default: <repo>/templates")
    rc.add_argument("--model", default=DEFAULT_MODEL)
    rc.set_defaults(fn=cmd_recollect)
    args = ap.parse_args(argv)
    return args.fn(args)


if __name__ == "__main__":
    sys.exit(main())
