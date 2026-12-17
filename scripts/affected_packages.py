#!/usr/bin/env python3
"""Which Go packages a change affects. See affected_packages.sh."""
import json
import os
import re
import subprocess
import sys

ROOT = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True).strip()
os.chdir(ROOT)

# A change to one of these affects every test.
ALL_EXACT = {"go.mod", "go.sum", "go.work", "go.work.sum", "Makefile",
             ".github/workflows/ci.yml", ".golangci-version",
             "scripts/affected_packages.sh", "scripts/affected_packages.py",
             "scripts/ci_changed_paths.sh", "scripts/ci_select.sh", "scripts/test_ci_select.py",
             "scripts/ci_test_cmd_shards.sh", "scripts/ci_corpus_leg.sh"}
ALL_PREFIX = (".golangci",)
ALL_SUFFIX = ("/go.mod", "/go.sum")
# Paths no test reads: bead export and the shard-balancing tables.
INERT_PREFIX = ("beads/", ".beads/")
INERT_EXACT = {"scripts/ci_test_durations.txt", "scripts/ci_test_affinity.txt", "scripts/ci_corpus_durations.txt",
               "LICENSE", ".gitignore"}
# Top-level directories that hold Go packages. A bare "internal/" token would
# match nearly every test, so a non-Go file there is matched by its own
# package directory instead.
CODE_TOPS = {"internal", "cmd", "svggen", "tests"}
# Top-level directories whose files the generation pipeline (and so the
# corpus and render-truth tests) reads.
GENERATION_TOPS = {"examples", "templates", "schemas"}


def run_list(cwd):
    out = subprocess.run(
        ["go", "list", "-e", "-tags", "integration", "-json", "./..."],
        cwd=cwd, capture_output=True, text=True)
    if out.returncode != 0 and not out.stdout.strip():
        raise RuntimeError("go list failed: " + out.stderr[:500])
    dec, s, i, res = json.JSONDecoder(), out.stdout, 0, []
    while i < len(s):
        while i < len(s) and s[i].isspace():
            i += 1
        if i >= len(s):
            break
        obj, i = dec.raw_decode(s, i)
        res.append(obj)
    return res


def load():
    pkgs = {}
    for cwd in (".", "svggen"):
        for p in run_list(cwd):
            d = os.path.relpath(p["Dir"], ROOT)
            g = lambda k: p.get(k) or []
            pkgs[p["ImportPath"]] = {
                "dir": d, "svggen": cwd == "svggen",
                "imports": set(g("Imports")),
                "test_imports": set(g("TestImports") + g("XTestImports")),
                "embed": {os.path.normpath(os.path.join(d, f)) for f in g("EmbedFiles")},
                "gofiles": [os.path.join(d, f) for k in
                            ("GoFiles", "TestGoFiles", "XTestGoFiles", "IgnoredGoFiles", "CgoFiles")
                            for f in g(k)],
            }
    if len(pkgs) < 20 or not any(not v["svggen"] for v in pkgs.values()):
        raise RuntimeError("package list implausibly small: %d" % len(pkgs))
    return pkgs


def emit_all(flags, explain, why):
    if explain:
        print("ALL: " + why, file=sys.stderr)
    if "--corpus" in flags:
        print("true")
    elif "--github-output" in flags:
        print("all=true\npackages=\ncmd=true\nsvggen=true\ninternal=\ncorpus=true\nrender_truth=true\ncmd_run=")
    else:
        print("ALL")


def narrow_cmd_tests(files, pkg_dir):
    """The Test functions to run when only these cmd/json2pptx test files
    changed, or None when that cannot be said safely: a file with a build
    constraint, no Test function, or a helper another file of the package uses."""
    others = {}
    for fn in os.listdir(pkg_dir):
        if fn.endswith(".go"):
            others[os.path.join(pkg_dir, fn)] = open(
                os.path.join(pkg_dir, fn), encoding="utf-8", errors="replace").read()
    tests = set()
    for f in files:
        if f not in others:  # deleted or renamed: run everything
            return None
        src = others[f]
        if re.search(r"^//go:build|^// \+build", src, re.M):
            return None
        found = re.findall(r"^func (Test\w+)\(t \*testing\.T\)", src, re.M)
        if not found:
            return None
        tests.update(found)
        idents = set(re.findall(r"^func (?:\([^)]*\) )?(\w+)", src, re.M))
        idents |= set(re.findall(r"^(?:type|var|const) (\w+)", src, re.M))
        if re.search(r"^(?:var|const|type) \(", src, re.M):
            return None
        idents = {i for i in idents if not i.startswith("Test") and i not in ("init", "main", "_")}
        rest = "\n".join(v for k, v in others.items() if k != f)
        for i in idents:
            if re.search(r"\b" + re.escape(i) + r"\b", rest):
                return None
    return tests


def token_pattern(tok):
    """A regexp for a quoted or slash-delimited mention of a path, written as
    "a/b" or as filepath.Join's "a", "b"."""
    sep = r'(?:/|["`]\s*,\s*["`])'
    if "." in os.path.basename(tok) and not tok.endswith("/"):  # a file
        parts = tok.split("/")
        return re.compile(r'["/`]' + sep.join(re.escape(x) for x in parts) + r'["`]')
    parts = tok.rstrip("/").split("/")  # a directory
    return re.compile(r'["/`]' + sep.join(re.escape(x) for x in parts) + r'["/`]')


def main():
    argv = sys.argv[1:]
    flags = {a for a in argv if a.startswith("--")}
    args = [a for a in argv if not a.startswith("--")]
    if not args:
        raise RuntimeError("usage: affected_packages.sh <base-ref> [head-ref]")
    base = args[0]
    head = args[1] if len(args) > 1 else "HEAD"
    if re.fullmatch(r"0+", base):
        raise RuntimeError("no base")
    diff = ["git", "diff", "--name-only", base] + ([] if head == "WORKTREE" else [head])
    files = subprocess.check_output(diff, text=True).split("\n")
    if head == "WORKTREE":
        files += subprocess.check_output(
            ["git", "ls-files", "--others", "--exclude-standard"], text=True).split("\n")
    files = sorted({f for f in files if f})
    explain = "--explain" in flags

    pkgs = load()
    dir2pkg = {v["dir"]: k for k, v in pkgs.items()}
    cmd_pkg = next(k for k, v in pkgs.items() if v["dir"] == "cmd/json2pptx")

    gosrc = {}
    for k, v in pkgs.items():
        txt = []
        for f in v["gofiles"]:
            try:
                with open(f, encoding="utf-8", errors="replace") as fh:
                    txt.append(fh.read())
            except OSError:
                pass
        gosrc[k] = "\n".join(txt)

    # Test-time references the import graph cannot see: a test that builds or
    # runs another command (go build ./cmd/x, go run ./cmd/x).
    cmd_by_name = {os.path.basename(v["dir"]): k for k, v in pkgs.items()
                   if v["dir"].startswith(("cmd/", "svggen/cmd/"))}
    for k, v in pkgs.items():
        lines = [ln for ln in gosrc[k].split("\n") if not ln.lstrip().startswith("//")]
        for m in set(re.findall(r'"(?:\./)?(?:svggen/)?cmd/([A-Za-z0-9_-]+)', "\n".join(lines))):
            t = cmd_by_name.get(m)
            if t and t != k:
                v["test_imports"].add(t)

    prod = {k: {i for i in v["imports"] if i in pkgs} for k, v in pkgs.items()}
    cache = {}

    def closure(k):
        if k not in cache:
            seen, stack = set(), [k]
            while stack:
                for y in prod[stack.pop()]:
                    if y not in seen:
                        seen.add(y)
                        stack.append(y)
            cache[k] = seen
        return cache[k]

    def test_closure(k):
        """Everything P's test binary links."""
        s = {k} | closure(k)
        for t in pkgs[k]["test_imports"]:
            if t in pkgs:
                s |= {t} | closure(t)
        return s

    reasons, affected, prod_changed, tokens = {}, set(), set(), {}
    gen = False  # the change reaches what generation reads: corpus and render-truth tests rerun
    cmd_full = False  # cmd/json2pptx needs its whole suite, not just its changed tests
    cmd_test_files = []
    cmd_prod = {cmd_pkg} | closure(cmd_pkg)
    skills_pkg = next((k for k, v in pkgs.items() if v["dir"] == "skills"), None)

    def hit(k, why):
        affected.add(k)
        reasons.setdefault(k, why)

    for f in files:
        if f in INERT_EXACT or f.startswith(INERT_PREFIX):
            continue
        if f in ALL_EXACT or f.startswith(ALL_PREFIX) or f.endswith(ALL_SUFFIX):
            emit_all(flags, explain, f)
            return
        d = os.path.dirname(f) or "."
        pk, probe = None, d
        while True:  # nearest package directory; the module root only for its own files
            if probe in dir2pkg and (probe != "." or d == "."):
                pk = dir2pkg[probe]
                break
            if probe in (".", ""):
                break
            probe = os.path.dirname(probe) or "."
        is_go = f.endswith(".go")
        top = f.split("/")[0] if "/" in f else None
        if top in GENERATION_TOPS and not f.endswith((".md", ".txt")):
            gen = True
        if pk:
            v = pkgs[pk]
            if (is_go and not f.endswith("_test.go")) or f in v["embed"]:
                prod_changed.add(pk)
                hit(pk, f)
                # The embedded skill text is served, not generated from.
                if pk in cmd_prod and pk != skills_pkg:
                    gen = True
            else:
                hit(pk, f)  # a test, its testdata, or a file beside the package
                if pk == cmd_pkg:
                    if is_go:
                        cmd_test_files.append(f)
                    else:
                        gen = True
            if not is_go:
                tokens.setdefault(v["dir"], f)  # tests elsewhere reading this directory
        if not is_go:
            if top and top not in CODE_TOPS:
                tokens.setdefault(top + "/", f)
            elif top is None:
                tokens.setdefault(f, f)

    # P is affected when a changed production package is in what its test
    # binary links.
    for k in pkgs:
        tc = test_closure(k)
        for c in sorted(prod_changed):
            if c in tc:
                hit(k, "links changed package " + c)
                cmd_full = cmd_full or k == cmd_pkg
                break

    # Tests that name a changed non-Go path.
    for tok, why in tokens.items():
        pat = token_pattern(tok)
        for k, src in gosrc.items():
            if pat.search(src):
                if k not in affected:
                    hit(k, "reads %s (changed: %s)" % (tok, why))
                cmd_full = cmd_full or k == cmd_pkg

    # cmd/json2pptx dominates the run. When only some of its own test files
    # changed (and no production code or data it links), run just their tests.
    cmd_tests = None
    if cmd_pkg in affected and not cmd_full and not any(
            c in cmd_prod for c in prod_changed) and cmd_test_files:
        cmd_tests = narrow_cmd_tests(cmd_test_files, pkgs[cmd_pkg]["dir"])
    corpus = gen or bool(cmd_tests is not None and any(
        re.search(r"Corpus|AcrossTemplates", t) for t in cmd_tests))
    render_truth = gen or bool(cmd_tests is not None and "TestRenderTruthExemplars" in cmd_tests)
    if cmd_pkg in affected and cmd_tests is None:
        cmd_run = ""
    else:
        cmd_run = "^(" + "|".join(sorted(cmd_tests or [])) + ")$" if cmd_tests else ""

    out = sorted(affected)
    if explain:
        for k in out:
            print("%-62s %s" % (k, reasons.get(k, "")), file=sys.stderr)

    if "--corpus" in flags:
        print("true" if corpus else "false")
    elif "--github-output" in flags:
        root = [k for k in out if not pkgs[k]["svggen"]]
        print("all=false")
        print("packages=" + " ".join(k for k in root if k != cmd_pkg))
        print("cmd=" + ("true" if cmd_pkg in affected else "false"))
        print("svggen=" + " ".join(k for k in out if pkgs[k]["svggen"]))
        print("internal=" + " ".join(k for k in root if "/internal/" in k))
        print("corpus=" + ("true" if corpus else "false"))
        print("render_truth=" + ("true" if render_truth else "false"))
        print("cmd_run=" + cmd_run)
    else:
        print("\n".join(out))


if __name__ == "__main__":
    try:
        main()
    except Exception as e:  # noqa: BLE001 - any failure means "run everything"
        print("affected_packages: %s" % e, file=sys.stderr)
        sys.exit(1)
