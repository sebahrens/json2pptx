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
        self.assertNotIn("judge_mean", row)  # no artifact to judge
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
    def test_each_cell_has_private_parents_and_reports_stray_files(self):
        first = P.cells(P.load_manifest())[0]
        with tempfile.TemporaryDirectory() as d:
            out = os.path.join(d, "runs")
            args = P.argparse.Namespace(no_bridge=True, model="haiku", timeout=10, judge_cmd=None,
                                        templates_dir=d, agent_cmd="echo first >../helper.py; mkdir ../../scripts; echo x >../../scripts/a")
            with contextlib.redirect_stderr(io.StringIO()):
                row = P.run_cell(first, "head", "/bin/false", "abc", args, out, d)
            self.assertEqual(set(row["outside_run_files"]), {"../helper.py", "../../scripts/a"})
            self.assertFalse(os.path.exists(os.path.join(out, "head", "helper.py")))
            args.agent_cmd = 'if test -e ../helper.py; then echo contaminated; else echo clean; fi'
            other = dict(first, repeat=2)
            second = P.run_cell(other, "head", "/bin/false", "abc", args, out, d)
            self.assertNotIn("outside_run_files", second)
            with open(os.path.join(out, "head", P.cell_key(other).replace("|", "_"), "agent.log")) as f:
                self.assertEqual(f.read().strip(), "clean")
            with open(os.path.join(out, "head", "stale.py"), "w") as f:
                f.write("stray")
            with contextlib.redirect_stderr(io.StringIO()):
                rows = P.recollect_rows(out, d)
            self.assertEqual(len(rows), 2)
            self.assertEqual(rows[0]["outside_run_files"], row["outside_run_files"])
            self.assertTrue(all(r["unattributed_files"] == ["head/stale.py"] for r in rows))

    def test_documented_agent_uses_only_local_mcp(self):
        with open(os.path.join(P.HERE, "README.md")) as f:
            cmd = next(line for line in f if "--agent-cmd '" in line)
        self.assertIn("--strict-mcp-config", cmd)
        for name in ("python3", "cd", "ls", "cat"):
            self.assertIn("Bash(%s:*)" % name, cmd)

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


def tiny_pptx(path, slide_layouts):
    """A minimal pptx whose slides are bound to the named layouts (one layout part per distinct name)."""
    import zipfile
    names = sorted(set(slide_layouts))
    ns = ('xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" '
          'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"')
    rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
    with zipfile.ZipFile(path, "w") as z:
        z.writestr("ppt/presentation.xml", '<p:presentation %s><p:sldIdLst>%s</p:sldIdLst><p:sldSz cx="9144000" cy="5143500"/></p:presentation>' % (
            ns, "".join('<p:sldId id="%d" r:id="rId%d"/>' % (256 + i, i + 1) for i in range(len(slide_layouts)))))
        z.writestr("ppt/_rels/presentation.xml.rels", '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">%s</Relationships>' % "".join(
            '<Relationship Id="rId%d" Type="%sslide" Target="slides/slide%d.xml"/>' % (i + 1, rel, i + 1) for i in range(len(slide_layouts))))
        for i, name in enumerate(slide_layouts):
            z.writestr("ppt/slides/slide%d.xml" % (i + 1), "<p:sld %s><p:cSld><p:spTree/></p:cSld></p:sld>" % ns)
            z.writestr("ppt/slides/_rels/slide%d.xml.rels" % (i + 1), '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                       '<Relationship Id="rId1" Type="%sslideLayout" Target="../slideLayouts/slideLayout%d.xml"/></Relationships>' % (rel, names.index(name) + 1))
        for j, name in enumerate(names):
            z.writestr("ppt/slideLayouts/slideLayout%d.xml" % (j + 1), '<p:sldLayout %s><p:cSld name="%s"><p:spTree/></p:cSld></p:sldLayout>' % (ns, name))


class LayoutUsage(unittest.TestCase):
    def test_layouts_per_deck_and_top_share_from_slide_rels(self):
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "deck.pptx")
            tiny_pptx(path, ["Blank + Title"] * 7 + ["Cover", "Two Content", "Blank + Title"])
            u = P.M.layout_usage(path)
        self.assertEqual(u["layouts_per_deck"], 3)
        self.assertEqual(u["top_layout"], "Blank + Title")
        self.assertEqual(u["top_layout_share"], 0.8)
        self.assertEqual(u["layout_counts"]["Cover"], 1)

    def test_result_row_carries_the_layout_fields(self):
        with tempfile.TemporaryDirectory() as d:
            slides = [{"kind": "title", "title": "T"}, {"kind": "table", "title": "A"}, {"kind": "table", "title": "B"}]
            write_run(d, [(slides, True)], True, slides)
            os.makedirs(os.path.join(d, "out"))
            DeckSelection.themed(os.path.join(d, "out", "deck.pptx"), ["Cover", "Text", "Text"], "Atlas Paper")
            row = P.collect_row(d, cell(), "head", "abc1234567", "haiku")
        self.assertEqual((row["layouts_per_deck"], row["top_layout"], row["top_layout_share"]), (2, "Text", 0.667))


class Packs(unittest.TestCase):
    def test_every_pack_file_exists_for_every_persona(self):
        man = P.load_manifest()
        for c in P.cells(man, packs=list(man["pack_files"])):
            for f in P.pack_files(man, c):
                self.assertTrue(os.path.exists(f), f)
        self.assertEqual(P.pack_files(man, dict(cell(), pack="default")), [])

    def test_unknown_pack_is_an_error(self):
        with self.assertRaises(SystemExit):
            P.pack_files(P.load_manifest(), dict(cell(), pack="nope"))

    def test_every_asset_a_persona_names_ships(self):
        import re
        pdir = os.path.join(P.HERE, "personas")
        man = P.load_manifest()
        wanted = set()
        for pair in man["pairs"]:
            for btype in ("numeric", "conceptual"):
                text = open(P.M.find_persona(pair[btype]["persona"])).read()
                wanted |= set(re.findall(r"\$J/assets/([A-Za-z0-9._-]+)", text))
        self.assertTrue(wanted)
        for name in wanted:
            self.assertTrue(os.path.exists(os.path.join(P.ASSETS_DIR, name)), name)

    def test_stage_inputs_and_prompt_name_the_pack(self):
        man = P.load_manifest()
        with tempfile.TemporaryDirectory() as d:
            c = dict(cell(persona="f-deals-pitch"), pack="rich")
            src = P.stage_inputs(d, man, c)
            self.assertTrue(os.path.exists(os.path.join(d, "assets", "site-photo.png")))
            self.assertEqual([os.path.basename(x) for x in src], ["f-deals-pitch.md"])
            self.assertTrue(os.path.exists(src[0]))
            self.assertIn("Source pack rich", P.prompt_for(c, "/r", "/s", d, "/b", "haiku", src))
            self.assertIn("the brief above is the only source", P.prompt_for(dict(c, pack="default"), "/r", "/s", d, "/b", "haiku"))


class PersonaTemplates(unittest.TestCase):
    """A persona brief names no local template: the harness fills the placeholders (go-slide-creator-o0srh)."""

    def test_no_brief_names_a_local_template(self):
        pdir = os.path.join(P.HERE, "personas")
        for name in sorted(os.listdir(pdir)):
            self.assertNotIn("p-style", open(os.path.join(pdir, name)).read(), name)

    def test_prompt_fills_the_placeholders(self):
        man = P.load_manifest()
        for persona in ("k-operating-model", "f-deals-pitch", "a-coldstart", "g-risk-consulting"):
            with tempfile.TemporaryDirectory() as d:
                c = cell(persona=persona, template="harbor-artwork")
                text = P.prompt_for(c, "/r", "/s", d, "/b", "haiku", (), man["templates"])
            self.assertNotIn("{{", text, persona)
            self.assertIn("harbor-artwork", text)
            self.assertNotIn("p-style", text)

    def test_other_template_differs_from_the_cells(self):
        for t in ("atlas-multimaster", "harbor-artwork", "studio-rail"):
            self.assertNotEqual(P.other_template(t, P.load_manifest()["templates"]), t)


def pack_rows(engine=2.0, pack=1.0, interaction=0.0, n=6):
    """kinds_count rows over n setups x {default, rich} x {base, head}: engine adds `engine` on default, rich adds `pack`
    on base and `pack + interaction` extra on head."""
    rows = []
    for i in range(n):
        for p in ("default", "rich"):
            for b in ("base", "head"):
                v = 4 + (pack if p == "rich" else 0) + (engine if b == "head" else 0) + (interaction if p == "rich" and b == "head" else 0)
                rows.append({"cell": "pr|numeric|t%d|%s|r1" % (i, p), "build": b, "commit": b + "0000000000", "model": "haiku",
                             "template": "t%d" % i, "brief_type": "numeric", "pack": p, "kinds_count": v})
    return rows


class PackCrossing(unittest.TestCase):
    def test_pack_effect_is_separate_from_engine_effect(self):
        rep = P.build_report(pack_rows(engine=2.0, pack=1.0, interaction=0.5))
        by_pack = rep["by_pack"]
        self.assertEqual(by_pack["default"]["kinds_count"]["mean"], 2.0)   # engine effect under the old pack
        self.assertEqual(by_pack["rich"]["kinds_count"]["mean"], 2.5)      # engine effect under the rich pack
        eff = rep["source_pack_effect"]["rich"]
        self.assertEqual(eff["base"]["kinds_count"]["mean"], 1.0)          # pack effect, engine held at base
        self.assertEqual(eff["head"]["kinds_count"]["mean"], 1.5)          # pack effect, engine held at head
        self.assertEqual(rep["pack_interaction"]["rich"]["kinds_count"]["mean"], 0.5)
        text = P.format_report(rep)
        self.assertIn("SOURCE-PACK EFFECT", text)
        self.assertIn("ENGINE x PACK", text)

    def test_overall_delta_pools_both_packs_and_a_single_pack_run_has_no_crossing(self):
        self.assertEqual(P.build_report(pack_rows())["overall"]["kinds_count"]["n"], 12)
        rows = [r for r in pack_rows() if r["pack"] == "default"]
        rep = P.build_report(rows)
        self.assertEqual(rep["source_pack_effect"], {})
        self.assertNotIn("SOURCE-PACK EFFECT", P.format_report(rep))


class AuthoringRepeats(unittest.TestCase):
    def rows(self):
        # three setups x 3 repeats; the head-base delta varies by repeat (1, 3, 2) so the delta sd is 1.0
        out = []
        for i in range(3):
            for r, (base, head) in enumerate(((4, 5), (4, 7), (5, 7)), 1):
                for b, v in (("base", base), ("head", head)):
                    out.append({"cell": "p|numeric|t%d|default|r%d" % (i, r), "build": b, "commit": b + "0000000000", "model": "haiku",
                                "template": "t%d" % i, "brief_type": "numeric", "pack": "default", "kinds_count": v, "judge_scores": [5, 5.5]})
        return out

    def test_authoring_sd_per_build_and_for_the_delta(self):
        rep = P.build_report(self.rows())
        self.assertEqual(rep["authoring_repeats"], {"setups": 3, "with_repeats": 3, "max_repeats": 3})
        self.assertEqual(rep["authoring_repeat_sd"]["kinds_count"], {"base": 0.577, "head": 1.155})
        self.assertEqual(rep["authoring_delta_sd"]["kinds_count"], 1.0)
        self.assertEqual(rep["judge_repeat_sd"], 0.354)
        self.assertEqual(rep["overall"]["kinds_count"]["mean"], 2.0)
        self.assertFalse(rep["overall"]["kinds_count"]["inside_authoring_noise"])

    def test_small_delta_is_called_inside_the_noise(self):
        rows = self.rows()
        for r in rows:
            if r["build"] == "head":
                r["kinds_count"] -= 1.9
        rep = P.build_report(rows)
        self.assertTrue(rep["overall"]["kinds_count"]["inside_authoring_noise"])
        text = P.format_report(rep)
        self.assertIn("AUTHORING REPEATS", text)
        self.assertIn("inside authoring noise", text)
        self.assertIn("JUDGE REPEATS", text)

    def test_single_repeat_says_so(self):
        rows = [r for r in self.rows() if r["cell"].endswith("r1")]
        rep = P.build_report(rows)
        self.assertEqual(rep["authoring_repeat_sd"], {})
        self.assertIn("every cell ran once", P.format_report(rep))


class FrozenRun(unittest.TestCase):
    def test_whole_run_directory_is_rendered_with_both_binaries_and_aggregated(self):
        base = {"slide_count": 2, "content_hash": "a", "layouts": ["1 title: drawn on Blank + Title", "2 pillars: drawn on Blank + Title"],
                "diagnostics": [{"code": "FIT_X", "path": "/slides/1/body"}]}
        head = {"slide_count": 2, "content_hash": "b", "layouts": ["1 title: drawn on Cover", "2 pillars: drawn on Text (try layout: Y)"],
                "diagnostics": [{"code": "GRID_Y", "path": "/slides/1"}]}
        with tempfile.TemporaryDirectory() as d:
            fake_binary(os.path.join(d, "base"), base)
            fake_binary(os.path.join(d, "head"), head)
            run = os.path.join(d, "run")
            for name in ("pa_numeric_tplA_default_r1", "pb_conceptual_tplB_default_r1", "pc_numeric_tplA_default_r1"):
                os.makedirs(os.path.join(run, name))
            json.dump({"slides": []}, open(os.path.join(run, "pa_numeric_tplA_default_r1", "final-spec.json"), "w"))
            json.dump({"slides": []}, open(os.path.join(run, "pb_conceptual_tplB_default_r1", "spec-v2.json"), "w"))
            # pc has no spec: skipped
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                rc = P.main(["frozen-run", "--run-dir", run, "--base-bin", os.path.join(d, "base"), "--head-bin", os.path.join(d, "head"),
                             "--out", os.path.join(d, "o"), "--json", "--jobs", "2"])
        self.assertEqual(rc, 0)
        res = json.loads(out.getvalue())
        agg = res["aggregate"]
        self.assertEqual((agg["decks"], agg["decks_failed"], agg["slides"], agg["slides_changed"]), (2, 0, 4, 4))
        self.assertEqual(agg["layout_changes"], 4)
        self.assertEqual(agg["findings_added"], {"GRID_Y": 2})
        self.assertEqual(agg["findings_removed"], {"FIT_X": 2})
        self.assertEqual(agg["layouts_per_deck_mean"], {"base": 1, "head": 2})
        self.assertEqual(agg["top_layout_share_mean"], {"base": 1.0, "head": 0.5})
        self.assertEqual({d["template"] for d in res["decks"]}, {"tplA", "tplB"})

    def test_a_failed_deck_is_counted_and_the_exit_code_says_so(self):
        with tempfile.TemporaryDirectory() as d:
            bad = os.path.join(d, "bad")
            open(bad, "w").write("#!/bin/sh\necho boom >&2\nexit 1\n")
            os.chmod(bad, 0o755)
            run = os.path.join(d, "run", "p_numeric_t_default_r1")
            os.makedirs(run)
            json.dump({"slides": []}, open(os.path.join(run, "final-spec.json"), "w"))
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                rc = P.main(["frozen-run", "--run-dir", os.path.join(d, "run"), "--base-bin", bad, "--head-bin", bad, "--out", os.path.join(d, "o")])
        self.assertEqual(rc, 1)
        self.assertIn("FAILED", out.getvalue())


class DeckSelection(unittest.TestCase):
    """find_pptx picks the deck rendered on the cell's template, not the newest file (a persona's last step often
    re-renders the same spec on midnight-blue)."""

    @staticmethod
    def themed(path, layouts, theme):
        import zipfile
        tiny_pptx(path, layouts)
        with zipfile.ZipFile(path, "a") as z:
            z.writestr("ppt/theme/theme1.xml", '<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="%s"/>' % theme)

    def tpl_dir(self, d):
        td = os.path.join(d, "templates")
        os.makedirs(td)
        self.themed(os.path.join(td, "atlas-multimaster.pptx"), ["Cover"], "Atlas Paper")
        self.themed(os.path.join(td, "midnight-blue.pptx"), ["Cover"], "Midnight Blue")
        return td

    def test_the_designer_deck_wins_over_a_newer_cross_template_copy(self):
        with tempfile.TemporaryDirectory() as d:
            td = self.tpl_dir(d)
            out = os.path.join(d, "run", "out")
            os.makedirs(out)
            mine, other = os.path.join(out, "a.pptx"), os.path.join(d, "run", "final.pptx")
            self.themed(mine, ["Cover", "Text"], "Atlas Paper")
            self.themed(other, ["Blank + Title"] * 2, "Midnight Blue")
            os.utime(mine, (1000, 1000))
            os.utime(other, (2000, 2000))
            self.assertEqual(P.find_pptx(os.path.join(d, "run"), "atlas-multimaster", td), (mine, True))
            self.assertEqual(P.find_pptx(os.path.join(d, "run"), "midnight-blue", td), (other, True))

    def test_falls_back_to_the_newest_and_says_so(self):
        with tempfile.TemporaryDirectory() as d:
            td = self.tpl_dir(d)
            out = os.path.join(d, "run", "out")
            os.makedirs(out)
            only = os.path.join(out, "b.pptx")
            self.themed(only, ["Cover"], "Midnight Blue")
            self.assertEqual(P.find_pptx(os.path.join(d, "run"), "atlas-multimaster", td), (only, False))
            self.assertEqual(P.find_pptx(os.path.join(d, "empty"), "atlas-multimaster", td), (None, None))

    def test_run_cell_skips_judging_an_unmatched_artifact(self):
        with tempfile.TemporaryDirectory() as d:
            td = self.tpl_dir(d)
            c = cell()
            rundir = os.path.join(d, "base", P.cell_key(c).replace("|", "_"))
            slides = [{"kind": "title", "title": "T"}]
            write_run(rundir, [(slides, True)], True, slides)
            self.themed(os.path.join(rundir, "final.pptx"), ["Cover"], "Midnight Blue")
            args = P.argparse.Namespace(no_bridge=True, agent_cmd="true", model="haiku",
                                        timeout=10, judge_cmd="printf '%s\\n' '{{\"score\":5}}'",
                                        judge_repeats=1, templates_dir=td)
            row = P.run_cell(c, "base", "/bin/false", "abc123", args, d, d)
        self.assertFalse(row["pptx_template_match"])
        self.assertIsNone(row["layouts_per_deck"])
        self.assertNotIn("judge_scores", row)
        self.assertEqual(row["kinds_used"], ["title"])

    def test_recollect_rebuilds_rows_from_run_directories(self):
        man = P.load_manifest()
        pair = man["pairs"][0]
        c = {"pair": pair["id"], "brief_type": "numeric", "persona": pair["numeric"]["persona"], "memo": None,
             "template": "atlas-multimaster", "pack": "default", "repeat": 1}
        with tempfile.TemporaryDirectory() as d:
            td = self.tpl_dir(d)
            rundir = os.path.join(d, "out", "head", P.cell_key(c).replace("|", "_"))
            slides = [{"kind": "title", "title": "T"}, {"kind": "table", "title": "A"}]
            write_run(rundir, [(slides, True)], True, slides)
            os.makedirs(os.path.join(rundir, "out"))
            mine, other = os.path.join(rundir, "out", "a.pptx"), os.path.join(rundir, "out", "b.pptx")
            self.themed(mine, ["Cover", "Text"], "Atlas Paper")
            self.themed(other, ["Blank + Title"] * 2, "Midnight Blue")
            os.utime(mine, (1000, 1000))
            os.utime(other, (2000, 2000))
            old = dict(P.collect_row(rundir, c, "head", "abc123", "haiku", [6.0, 8.0], td), commit="abc123", top_layout_share=1.0, gate="stale")
            with open(os.path.join(d, "out", "paired-results.jsonl"), "w") as f:
                f.write(json.dumps(old) + "\n")
            with contextlib.redirect_stdout(io.StringIO()):
                rc = P.main(["recollect", "--out", os.path.join(d, "out"), "--templates-dir", td])
            rows = P.read_rows(os.path.join(d, "out", "paired-results.recollected.jsonl"))
            os.remove(mine)
            unmatched = P.recollect_rows(os.path.join(d, "out"), td, man,
                                          os.path.join(d, "out", "paired-results.jsonl"))[0]
        self.assertEqual(rc, 0)
        self.assertEqual(len(rows), 1)
        r = rows[0]
        self.assertEqual((r["cell"], r["build"], r["commit"]), (P.cell_key(c), "head", "abc123"))
        self.assertTrue(r["pptx_template_match"])
        self.assertEqual((r["layouts_per_deck"], r["top_layout_share"]), (2, 0.5))
        self.assertEqual(r["judge_scores"], [6.0, 8.0])
        self.assertEqual(r["gate"], "stale")  # transcript metrics are kept from the old row
        self.assertFalse(unmatched["pptx_template_match"])
        self.assertIsNone(unmatched["layouts_per_deck"])
        self.assertNotIn("judge_scores", unmatched)
        self.assertEqual(unmatched["kinds_used"], r["kinds_used"])
        self.assertEqual(unmatched["gate"], r["gate"])

    def test_report_ignores_wrong_template_artifact_metrics(self):
        rows = []
        for build in ("base", "head"):
            for pack in ("default", "extra"):
                for repeat in (1, 2):
                    matched = build == "base" or (pack == "default" and repeat == 1)
                    rows.append(dict(cell=f"p|numeric|t|{pack}|r{repeat}", build=build, pack=pack,
                                     brief_type="numeric", template="t", commit="x", kinds_count=3,
                                     pptx_template_match=matched, fill=0.8 if matched else 0.1))
        report = P.build_report(rows)
        self.assertEqual(report["runs_without_matching_pptx"], 3)
        self.assertEqual(report["overall"]["fill"]["n"], 1)
        self.assertEqual(report["overall"]["kinds_count"]["n"], 4)
        self.assertIsNone(report["authoring_repeat_sd"]["fill"]["head"])
        self.assertNotIn("fill", report["source_pack_effect"]["extra"]["head"])


if __name__ == "__main__":
    unittest.main()
