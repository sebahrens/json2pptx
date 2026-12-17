#!/usr/bin/env python3
"""Unit tests for metrics.py: python3 -m unittest tests/quality/journey/test_metrics.py"""
import io, json, os, sys, tempfile, unittest, zipfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import metrics as M

A = "http://schemas.openxmlformats.org/drawingml/2006/main"
P = "http://schemas.openxmlformats.org/presentationml/2006/main"
R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
H = 6858000


def sp(name, x, y, cx, cy, text="", sz=1400, ph=None):
    nv = '<p:nvPr><p:ph type="%s"/></p:nvPr>' % ph if ph else "<p:nvPr/>"
    body = ('<a:p><a:r><a:rPr sz="%d"/><a:t>%s</a:t></a:r></a:p>' % (sz, text)) if text else "<a:p/>"
    return ('<p:sp><p:nvSpPr><p:cNvPr id="1" name="%s"/><p:cNvSpPr/>%s</p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/>'
            '<a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/>%s</p:txBody></p:sp>' % (name, nv, x, y, cx, cy, body))


def pptx(slides):
    """slides: list of lists of sp() strings; returns a path to a minimal deck."""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        ids = "".join('<p:sldId id="%d" r:id="rId%d"/>' % (256 + i, i + 1) for i in range(len(slides)))
        z.writestr("ppt/presentation.xml", '<p:presentation xmlns:a="%s" xmlns:p="%s" xmlns:r="%s"><p:sldIdLst>%s</p:sldIdLst>'
                   '<p:sldSz cx="12192000" cy="%d"/></p:presentation>' % (A, P, R, ids, H))
        rels = "".join('<Relationship Id="rId%d" Type="x/slide" Target="slides/slide%d.xml"/>' % (i + 1, i + 1) for i in range(len(slides)))
        z.writestr("ppt/_rels/presentation.xml.rels", "<Relationships>%s</Relationships>" % rels)
        for i, shapes in enumerate(slides):
            z.writestr("ppt/slides/slide%d.xml" % (i + 1), '<p:sld xmlns:a="%s" xmlns:p="%s"><p:cSld><p:spTree>'
                       '<p:nvGrpSpPr/><p:grpSpPr/>%s</p:spTree></p:cSld></p:sld>' % (A, P, "".join(shapes)))
    f = tempfile.NamedTemporaryFile(suffix=".pptx", delete=False)
    f.write(buf.getvalue())
    f.close()
    return f.name


class Exhibits(unittest.TestCase):
    ex = [{"id": "layers", "kinds": ["pillars"], "fields": ["foundation"]},
          {"id": "escalation", "kinds": ["process"], "keywords": ["escalat"]},
          {"id": "matrix", "kinds": ["raci"]}]

    def test_stand_ins_do_not_count(self):
        slides = [{"kind": "table", "title": "decision rights"},
                  {"kind": "executive_summary"},
                  {"kind": "pillars", "title": "people", "pillars": []},      # no foundation
                  {"kind": "process", "title": "rollout in four stages"}]    # wrong keyword
        self.assertEqual(M.match_exhibits(self.ex, slides), [])

    def test_matching_kind_fields_keywords(self):
        slides = [{"kind": "pillars", "foundation": ["common data"]},
                  {"kind": "process", "title": "Risks escalate the same day"},
                  {"kind": "raci"}]
        self.assertEqual(M.match_exhibits(self.ex, slides), ["layers", "escalation", "matrix"])

    def test_one_slide_draws_one_exhibit(self):
        ex = [{"id": "a", "kinds": ["cycle"]}, {"id": "b", "kinds": ["cycle"]}]
        self.assertEqual(M.match_exhibits(ex, [{"kind": "cycle"}]), ["a"])

    def test_every_persona_block_parses(self):
        d = os.path.join(os.path.dirname(os.path.abspath(__file__)), "personas")
        for letter in "klmnopqr":
            path = M.find_persona(letter)
            ex = M.load_exhibits(path)
            self.assertTrue(ex, path)
            for e in ex:
                self.assertTrue(e["id"] and e["kinds"], (path, e))


class Fidelity(unittest.TestCase):
    def test_owners_dates_not_in_memo(self):
        spec = {"meta": {"date": "12 December 2026"}, "slides": [
            {"kind": "next_steps", "actions": [{"action": "x", "owner": "Ward sisters", "date": "Q3"},
                                               {"action": "y", "owner": "Head of Nothing", "date": "Today"}]}]}
        memo = M._norm("The ward sisters sign off each ward in Q3.")
        miss = [v for _, v in M.owners_dates(spec) if not M.in_memo(v, memo)]
        self.assertEqual(miss, ["Head of Nothing", "Today"])

    def test_all_recommended(self):
        s = [{"kind": "decision", "options": [{"label": "A"}, {"label": "B"}], "recommended": ["A", "B"]},
             {"kind": "decision", "options": [{"label": "A"}, {"label": "B"}], "recommended": ["A"]},
             {"kind": "decision", "options": [{"label": "A", "recommended": True}, {"label": "B", "recommended": True}]}]
        self.assertEqual(M.all_recommended(s), [0, 2])

    def test_tables_rewritten(self):
        with tempfile.TemporaryDirectory() as d:
            def call(n, kinds, ok):
                return {"n": n, "method": "tools/call", "params": {"name": "validate_deck_spec", "arguments": {
                    "spec": {"slides": [{"kind": k, "title": "t%d" % i} for i, k in enumerate(kinds)]}}}}, ok
            seq = [call(1, ["title", "table", "table"], False), call(2, ["title", "pillars", "table"], True),
                   call(3, ["title", "pillars", "comparison"], True)]
            with open(os.path.join(d, "calls.jsonl"), "w") as f:
                for c, ok in seq:
                    f.write(json.dumps(c) + "\n")
                    r = {"result": {"structuredContent": {"ok": ok}}}
                    json.dump(r, open(os.path.join(d, "resp-%03d.json" % c["n"]), "w"))
            self.assertEqual(M.tables_rewritten(d), (1, 2))


class Geometry(unittest.TestCase):
    title = sp("Title", 400000, 400000, 11000000, 1000000, "A title", 2800, ph="title")

    def test_empty_band_and_min_size(self):
        full = [self.title, sp("Body", 400000, 1500000, 11000000, 4200000, "x" * 50, 1400),
                sp("Box", 400000, 1500000, 11000000, 4200000, "", 1400)]
        top = [self.title, sp("Body", 400000, 1500000, 11000000, 400000, "short", 1000)]
        path = pptx([[self.title], full, top])
        spec = [{"kind": "title"}, {"kind": "pillars"}, {"kind": "table"}]
        share, mn, n = M.pptx_metrics(path, spec)
        os.unlink(path)
        self.assertEqual(n, 2)          # the title slide is not a content slide
        self.assertEqual(share, 0.5)    # one of two content slides leaves > 35% empty
        self.assertEqual(mn, 10.0)

    def test_body_minimum_distinguishes_labels_tables_and_real_small_copy(self):
        def item(name, size):
            return sp(name, 400000, 1600000, 11000000, 400000, "Visible", size)

        labels = [item(name, 1000) for name in ("Source Note", "Section Tracker", "Sticker", "Figure Label")]
        table = item("body", 1000).replace("<p:sp>", "<p:graphicFrame>").replace("</p:sp>", "</p:graphicFrame>")
        group = '<p:grpSp><p:grpSpPr><a:xfrm><a:off x="0" y="1600000"/><a:ext cx="5000000" cy="600000"/></a:xfrm></p:grpSpPr>%s%s</p:grpSp>' % (
            item("Navigator Label", 1000), item("Body", 1200))
        deck = pptx([[self.title, *labels, table, group], [self.title, *labels], [self.title, item("Body", 1000)]])
        self.addCleanup(os.unlink, deck)
        by_slide = []
        _, mn, _ = M.pptx_metrics(deck, None, by_slide)
        self.assertEqual([row["min_pt"] for row in by_slide], [12, None, 10])
        self.assertEqual(mn, 10)

    def test_no_pptx_is_null(self):
        with tempfile.TemporaryDirectory() as d:
            sp_path = os.path.join(d, "s.json")
            json.dump({"slides": [{"kind": "title"}]}, open(sp_path, "w"))
            ns = type("A", (), {"persona": "k", "spec": sp_path, "pptx": None, "memo": None, "log": None})
            out = M.compute(ns)
        self.assertIsNone(out["empty_body_share"])
        self.assertIsNone(out["min_body_pt"])
        self.assertIsNone(out["fidelity"]["owners_dates_not_in_memo"])


if __name__ == "__main__":
    unittest.main()
