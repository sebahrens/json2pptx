#!/usr/bin/env python3
"""Tests for paired.py on a fake agent transcript: python3 -m unittest tests/quality/journey/test_paired.py"""
import contextlib, io, json, os, sys, tempfile, unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import paired as P


def write_run(rundir, validates, render_ready, slides, extra=()):
    """A fake agent run: a bridge log (calls.jsonl + resp-NNN.json) and final-spec.json, as mcpd.py would leave them."""
    log = os.path.join(rundir, "log")
    os.makedirs(log, exist_ok=True)
    calls = [("get_started", {"task": "brief"}, {"ok": True})]
    for spec, ok in validates:
        calls.append(("validate_deck_spec", {"spec": spec}, {"ok": ok}))
    calls.extend(extra)
    calls.append(("render_deck_spec", {"spec": validates[-1][0]}, {"ok": True, "deterministic_ready": render_ready}))
    with open(os.path.join(log, "calls.jsonl"), "w") as f:
        for n, (name, args, sc) in enumerate(calls, 1):
            f.write(json.dumps({"n": n, "ts": 1000 + n, "method": "tools/call", "params": {"name": name, "arguments": args},
                                "seconds": 0.1, "response_bytes": 10, "is_error": False}) + "\n")
            json.dump({"result": {"structuredContent": sc}}, open(os.path.join(log, "resp-%03d.json" % n), "w"))
    json.dump({"slides": slides}, open(os.path.join(rundir, "final-spec.json"), "w"))


def cell(btype="conceptual", persona="k-operating-model", repeat=1, template="atlas-multimaster"):
    return {"pair": "p1", "brief_type": btype, "persona": persona, "memo": None, "template": template,
            "pack": "default", "repeat": repeat}


class Matrix(unittest.TestCase):
    def test_pairs_numeric_with_conceptual(self):
        cl = P.cells(P.load_manifest(), repeats=2)
        for pair in {c["pair"] for c in cl}:
            kinds = {c["brief_type"] for c in cl if c["pair"] == pair}
            self.assertEqual(kinds, {"numeric", "conceptual"})
        self.assertEqual(len(cl), 4 * 2 * 3 * 2)

    def test_personas_exist(self):
        for c in P.cells(P.load_manifest()):
            P.M.find_persona(c["persona"])

    def test_schedule_runs_both_builds_per_cell_and_alternates(self):
        s = P.schedule(P.cells(P.load_manifest(), repeats=2))
        self.assertEqual(len(s), 2 * len(P.cells(P.load_manifest(), repeats=2)))
        firsts = {b for i, (_, b) in enumerate(s) if i % 2 == 0}
        self.assertEqual(firsts, {"base", "head"})
        for i in range(0, len(s), 2):
            self.assertEqual(s[i][0], s[i + 1][0])

    def test_dry_run_builds_nothing(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = P.main(["run", "--dry-run", "--base", "HEAD~1", "--head", "HEAD", "--out", "/nonexistent/x", "--repeats", "1"])
        self.assertEqual(rc, 0)
        self.assertIn("dry run", out.getvalue())
        self.assertIn("48 agent runs", out.getvalue())
        self.assertFalse(os.path.exists("/nonexistent/x"))


class Transcript(unittest.TestCase):
    def test_metrics_from_a_fake_run(self):
        slides_v1 = [{"kind": "title", "title": "T"}, {"kind": "table", "title": "A"}]
        slides_v2 = [{"kind": "title", "title": "T"}, {"kind": "pillars", "title": "A", "foundation": "x"}]
        with tempfile.TemporaryDirectory() as d:
            write_run(d, [(slides_v1, False), (slides_v2, True)], True, slides_v2,
                      extra=[("repair_slide", {}, {"ok": True}), ("render_deck_spec", {"spec": slides_v1}, {"ok": False})])
            m = P.transcript_metrics(os.path.join(d, "log"))
            self.assertEqual(m["repairs"], 2)  # one revision after a failing validate, one repair_slide
            self.assertEqual(m["refusals"], 1)
            self.assertEqual(m["gate"], "ready")
            self.assertEqual(m["gate_pass"], 1)
            row = P.collect_row(d, cell(), "head", "abc1234567", "haiku", judge_scores=[6, 7])
        self.assertEqual(row["kinds_used"], ["pillars", "title"])
        self.assertEqual(row["exhibits_expected"], 4)
        self.assertEqual(row["exhibits_drawn"], 1)  # the pillars slide draws the layers exhibit
        self.assertEqual(row["judge_mean"], 6.5)
        self.assertIsNone(row["fill"])  # no pptx

    def test_blocked_and_empty_runs(self):
        with tempfile.TemporaryDirectory() as d:
            write_run(d, [([{"kind": "title"}], False)], False, [{"kind": "title"}])
            self.assertEqual(P.transcript_metrics(os.path.join(d, "log"))["gate"], "blocked")
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(P.transcript_metrics(os.path.join(d, "log"))["gate"], "none")
            row = P.collect_row(d, cell(), "base", "c", "haiku")
            self.assertTrue(row["no_spec"])


class RunCell(unittest.TestCase):
    def test_run_cell_with_a_fake_agent_command(self):
        fake = "\n".join(["import json, os, sys", "j = sys.argv[1]", "os.makedirs(j + '/log', exist_ok=True)",
                          "call = {'n': 1, 'method': 'tools/call', 'params': {'name': 'validate_deck_spec', 'arguments': {'spec': {}}}, 'is_error': False}",
                          "open(j + '/log/calls.jsonl', 'w').write(json.dumps(call) + chr(10))",
                          "json.dump({'result': {'structuredContent': {'ok': True}}}, open(j + '/log/resp-001.json', 'w'))",
                          "json.dump({'slides': [{'kind': 'roadmap', 'title': 'x'}]}, open(j + '/final-spec.json', 'w'))"])
        with tempfile.TemporaryDirectory() as d:
            script = os.path.join(d, "fake_agent.py")
            open(script, "w").write(fake)
            args = P.argparse.Namespace(no_bridge=True, agent_cmd="%s %s {J}" % (sys.executable, script),
                                        model="haiku", timeout=60, judge_cmd=None, judge_repeats=1, templates_dir=d)
            row = P.run_cell(cell(), "base", "/bin/false", "deadbeef00", args, d, d)
            self.assertEqual(row["gate"], "pass")
            self.assertEqual(row["kinds_used"], ["roadmap"])
            self.assertEqual(row["exhibits_drawn"], 1)
            self.assertTrue(os.path.exists(os.path.join(d, "base", P.cell_key(cell()).replace("|", "_"), "prompt.md")))


class Stats(unittest.TestCase):
    def test_sign_test(self):
        self.assertEqual(P.sign_test([1, 1, 1, 1, 1]), (5, 0, 0.0625))
        self.assertEqual(P.sign_test([0, 0]), (0, 0, 1.0))
        pos, neg, p = P.sign_test([1, -1, 1, -1])
        self.assertEqual(p, 1.0)

    def test_bootstrap_ci_is_seeded_and_brackets_the_mean(self):
        d = [1, 2, 3, 2, 1, 2]
        lo, hi = P.bootstrap_ci(d)
        self.assertEqual((lo, hi), P.bootstrap_ci(d))
        self.assertLessEqual(lo, sum(d) / len(d))
        self.assertGreaterEqual(hi, sum(d) / len(d))
        self.assertEqual(P.bootstrap_ci([3, 3, 3]), (3.0, 3.0))

    def rows(self):
        out = []
        for i in range(8):
            for build, kinds in (("base", 5), ("head", 7)):
                out.append({"cell": "p|conceptual|t%d|default|r1" % (i % 2), "build": build, "commit": build + "0000000000",
                            "model": "haiku", "template": "t%d" % (i % 2), "brief_type": "conceptual", "pack": "default",
                            "kinds_count": kinds + (i % 3 if build == "head" else 0), "exhibits_drawn": 2, "refusals": 0})
        return out

    def test_paired_deltas_pair_by_cell_and_report(self):
        rows = []
        for i in range(6):
            for build, k in (("base", 4), ("head", 6)):
                rows.append({"cell": "c%d" % i, "build": build, "commit": "x" * 10, "model": "haiku", "template": "tA" if i < 3 else "tB",
                             "brief_type": "numeric", "pack": "default", "kinds_count": k, "judge_scores": [5, 6], "gate_pass": 1})
        rows.append({"cell": "orphan", "build": "head", "commit": "x" * 10, "template": "tA", "brief_type": "numeric", "pack": "default", "kinds_count": 9})
        deltas = P.paired_deltas(rows, "kinds_count")
        self.assertEqual(len(deltas), 6)  # the cell with no base run is dropped
        rep = P.build_report(rows)
        s = rep["overall"]["kinds_count"]
        self.assertEqual((s["mean"], s["up"], s["down"]), (2, 6, 0))
        self.assertAlmostEqual(s["sign_p"], 0.03125, places=3)
        self.assertEqual(rep["template_regressions"], [])
        self.assertEqual(rep["judge_repeat_sd"], round(0.7071, 3))
        self.assertIn("ALL CELLS", P.format_report(rep))

    def test_template_regression_flagged(self):
        rows = []
        for i in range(4):
            for build, f in (("base", 0.8), ("head", 0.6)):
                rows.append({"cell": "c%d" % i, "build": build, "commit": "y" * 10, "model": "haiku", "template": "bad",
                             "brief_type": "numeric", "pack": "default", "fill": f})
        self.assertEqual(P.build_report(rows)["template_regressions"][0]["template"], "bad")

    def test_authoring_spread_is_separate_from_judge_spread(self):
        rows = [{"cell": "c|r1", "build": "base", "kinds_count": 4}, {"cell": "c|r2", "build": "base", "kinds_count": 6}]
        for r in rows:
            r.update(commit="z" * 10, model="haiku", template="t", brief_type="numeric", pack="default")
        rep = P.build_report(rows)
        self.assertEqual(rep["authoring_repeat_sd"]["kinds_count"]["base"], 1.414)
        self.assertIsNone(rep["judge_repeat_sd"])


FAKE_BIN = """#!/usr/bin/env python3
import json, sys
out = sys.argv[sys.argv.index("--out") + 1]
open(out, "wb").write(b"not a real pptx")
print("2026/12/16 WARN something on stderr-ish stdout noise")
print(json.dumps(%s))
"""


def fake_binary(path, env):
    with open(path, "w") as f:
        f.write(FAKE_BIN % json.dumps(env))
    os.chmod(path, 0o755)


class Frozen(unittest.TestCase):
    def test_per_slide_diffs_between_two_binaries(self):
        base = {"slide_count": 2, "content_hash": "a", "layouts": ["1 title: drawn on Blank + Title", "2 pillars: drawn on Blank + Title"],
                "diagnostics": [{"code": "FIT_X", "path": "/slides/1/body"}]}
        head = {"slide_count": 2, "content_hash": "b", "layouts": ["1 title: drawn on Blank + Title", "2 pillars: drawn on Text (try layout: Y)"],
                "diagnostics": [{"code": "GRID_Y", "path": "/slides/1"}, {"code": "DECK_Z", "path": "/slides"}]}
        with tempfile.TemporaryDirectory() as d:
            fake_binary(os.path.join(d, "base"), base)
            fake_binary(os.path.join(d, "head"), head)
            spec = os.path.join(d, "spec.yaml")
            open(spec, "w").write("slides: []\n")
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                rc = P.main(["frozen", "--spec", spec, "--base-bin", os.path.join(d, "base"), "--head-bin", os.path.join(d, "head"),
                             "--out", os.path.join(d, "o"), "--json"])
        self.assertEqual(rc, 0)
        res = json.loads(out.getvalue())
        self.assertEqual(res["changed_slides"], [1])
        s1 = res["slides"][1]
        self.assertEqual(s1["layout"], ["Blank + Title", "Text"])
        self.assertEqual(s1["findings_added"], ["GRID_Y"])
        self.assertEqual(s1["findings_removed"], ["FIT_X"])
        self.assertFalse(res["slides"][0]["changed"])
        self.assertEqual(res["deck_findings_added"], ["DECK_Z"])
        self.assertFalse(res["identical_content"])

    def test_failed_render_reports_and_exits_nonzero(self):
        with tempfile.TemporaryDirectory() as d:
            bad = os.path.join(d, "bad")
            open(bad, "w").write("#!/bin/sh\necho boom >&2\nexit 1\n")
            os.chmod(bad, 0o755)
            err = io.StringIO()
            with contextlib.redirect_stderr(err):
                rc = P.main(["frozen", "--spec", "x.yaml", "--base-bin", bad, "--head-bin", bad, "--out", os.path.join(d, "o")])
        self.assertEqual(rc, 1)
        self.assertIn("render failed", err.getvalue())


if __name__ == "__main__":
    unittest.main()
