#!/usr/bin/env python3
"""Numbers for one agent-journey run, computed from its artefacts instead of judged by hand.

  metrics.py --persona <id|path> --spec final-spec.json [--pptx final.pptx] [--memo memo.md]
             [--log <bridge logdir>] [--json]

Prints one JSON object (standard library only; see README.md beside it):

  kinds_used / kinds_count   distinct DeckSpec kinds in the spec
  exhibits_expected / exhibits_drawn
                             the persona's machine-readable "exhibits" block against the spec
  empty_body_share           share of content slides whose body leaves > 35% of its height empty
  min_body_pt                smallest body type size in the pptx (null without --pptx)
  layouts_per_deck / top_layout / top_layout_share
                             distinct layouts the slides use, the busiest one, and its share of all slides
  fidelity                   owners/dates absent from the memo, all-RECOMMENDED asks, rewritten tables
"""
import argparse, glob, json, math, os, re, sys, zipfile
import xml.etree.ElementTree as ET

HERE = os.path.dirname(os.path.abspath(__file__))
NS = {"a": "http://schemas.openxmlformats.org/drawingml/2006/main",
      "p": "http://schemas.openxmlformats.org/presentationml/2006/main",
      "r": "http://schemas.openxmlformats.org/officeDocument/2006/relationships"}
EMU_PT = 12700.0
EMPTY_LIMIT = 0.35
FOOT_ZONE = 0.88  # shapes starting below 88% of the slide height are takeaway/source/page-number chrome
NON_CONTENT_KINDS = {"title", "section", "closing"}
OWNER_KEYS = {"owner", "owners"}
DATE_KEYS = {"date", "due", "when", "deadline"}


# ---------------------------------------------------------------- spec helpers

def load_json(path):
    with open(path) as f:
        doc = json.load(f)
    # Agents often save the whole tool argument ({"template": ..., "spec": {...}}) rather than the spec.
    if isinstance(doc, dict) and "slides" not in doc and isinstance(doc.get("spec"), dict):
        doc = doc["spec"]
    return doc


def slide_texts(node):
    """Every string value under a slide, lower-cased and joined."""
    out = []

    def walk(v):
        if isinstance(v, str):
            out.append(v)
        elif isinstance(v, dict):
            for x in v.values():
                walk(x)
        elif isinstance(v, list):
            for x in v:
                walk(x)
    walk(node)
    return "\n".join(out).lower()


def has_field(slide, name):
    v = slide.get(name)
    return v not in (None, "", [], {})


def find_persona(arg):
    if os.path.isfile(arg):
        return arg
    pdir = os.path.join(HERE, "personas")
    exact = os.path.join(pdir, arg if arg.endswith(".md") else arg + ".md")
    if os.path.isfile(exact):
        return exact
    hits = sorted(glob.glob(os.path.join(pdir, arg + "-*.md")))
    if len(hits) == 1:
        return hits[0]
    sys.exit("persona not found: %s" % arg)


def fill_persona(text, template, other_template=None):
    """Fill the persona brief's template placeholders: {{TEMPLATE}} is the run's template, {{OTHER_TEMPLATE}} the
    second one a persona renders on (a brief names no machine-local template; the harness supplies both)."""
    text = text.replace("{{TEMPLATE}}", template)
    if other_template:
        text = text.replace("{{OTHER_TEMPLATE}}", other_template)
    return text


def load_exhibits(persona_path):
    """The first fenced json block under a heading that contains 'Exhibits'."""
    text = open(persona_path).read()
    m = re.search(r"^#+[^\n]*[Ee]xhibits[^\n]*\n(?:.*?\n)*?```json\n(.*?)```", text, re.S | re.M)
    if not m:
        return None
    return json.loads(m.group(1))


def match_exhibits(exhibits, slides):
    """Greedy: each slide may draw one exhibit. An exhibit entry is
    {"id", "kinds": [...], "fields": [any non-empty], "keywords": [any in slide text]}.
    fields/keywords are optional; both given means both must hold."""
    used, drawn = set(), []
    for ex in exhibits:
        for i, s in enumerate(slides):
            if i in used or s.get("kind") not in ex["kinds"]:
                continue
            if ex.get("fields") and not any(has_field(s, f) for f in ex["fields"]):
                continue
            if ex.get("keywords"):
                t = slide_texts(s)
                if not any(k.lower() in t for k in ex["keywords"]):
                    continue
            used.add(i)
            drawn.append(ex["id"])
            break
    return drawn


# ---------------------------------------------------------------- pptx geometry

def _q(tag):
    pfx, name = tag.split(":")
    return "{%s}%s" % (NS[pfx], name)


def _rels(z, part):
    d, b = os.path.split(part)
    path = "%s/_rels/%s.rels" % (d, b)
    if path not in z.namelist():
        return {}
    root = ET.fromstring(z.read(path))
    out = {}
    for r in root:
        t = r.get("Target")
        if r.get("TargetMode") == "External":
            continue
        out[r.get("Id")] = (r.get("Type").rsplit("/", 1)[-1], os.path.normpath(os.path.join(d, t)) if not t.startswith("/") else t.lstrip("/"))
    return out


def _xfrm(sp):
    for path in ("p:spPr/a:xfrm", "p:xfrm", "p:grpSpPr/a:xfrm"):
        x = sp.find(path, NS)
        if x is not None:
            off, ext = x.find("a:off", NS), x.find("a:ext", NS)
            if off is not None and ext is not None:
                return (int(off.get("x")), int(off.get("y")), int(ext.get("cx")), int(ext.get("cy")))
    return None


def _ph(sp):
    return sp.find("p:nvSpPr/p:nvPr/p:ph", NS)


def _placeholder_box(root, ph):
    """Geometry of the layout/master placeholder matching ph (idx first, then type)."""
    if root is None or ph is None:
        return None
    idx, typ = ph.get("idx"), ph.get("type")
    best = None
    for sp in root.iter(_q("p:sp")):
        lp = _ph(sp)
        if lp is None:
            continue
        if idx is not None and lp.get("idx") == idx and _xfrm(sp):
            return _xfrm(sp)
        if typ and lp.get("type") == typ and _xfrm(sp) and best is None:
            best = _xfrm(sp)
    return best


def _kind_of_ph(ph):
    t = ph.get("type") if ph is not None else None
    if t in ("title", "ctrTitle"):
        return "title"
    if t in ("ftr", "sldNum", "dt"):
        return "chrome"
    return "body"


def _text_height_pt(sp, width_pt):
    """Rough height of a shape's text: 0.5em average glyph width, 1.2 line height."""
    total = 0.0
    for p in sp.iter(_q("a:p")):
        runs = [r for r in p.iter(_q("a:r"))]
        text = "".join((r.findtext("a:t", "", NS)) for r in runs)
        size = 18.0
        for r in runs:
            rp = r.find("a:rPr", NS)
            if rp is not None and rp.get("sz"):
                size = int(rp.get("sz")) / 100.0
                break
        if not text:
            total += size * 1.2
            continue
        per_line = max(1.0, (width_pt - 14.4) / (0.5 * size))
        total += math.ceil(len(text) / per_line) * size * 1.2
    return total + 7.2


# Match generated shape roles, never the font size or the displayed text.
# A 10pt body run must remain visible to this metric.
_LABEL_SHAPES = {"Source Note", "Section Tracker", "Tracker", "Eyebrow", "Sticker",
                 "Navigator Label", "Heatmap Label", "Figure Label", "Page Number"}


def _body_sizes(el):
    if el.tag == _q("p:grpSp"):
        for child in el:
            yield from _body_sizes(child)
        return
    if el.tag != _q("p:sp"):
        return  # Native tables and charts use a separate caption scale.
    nv = el.find("p:nvSpPr/p:cNvPr", NS)
    name = nv.get("name", "") if nv is not None else ""
    if name in _LABEL_SHAPES or name.startswith(("Sticker ", "Conn Label ")):
        return
    for run in el.iter(_q("a:r")):
        props = run.find("a:rPr", NS)
        if props is not None and props.get("sz") and run.findtext("a:t", "", NS).strip():
            yield int(props.get("sz")) / 100.0


def pptx_metrics(path, spec_slides, per_slide=None):
    """empty_body_share and min_body_pt, approximated from shape extents.

    Approximation (documented, not rendered): for each slide, title_bottom is the bottom of the
    title placeholder (geometry inherited from layout/master when the slide has none); the body
    area runs from there to the footer top (the footer/slide-number placeholder, else 88% of the
    slide height; takeaway bands, source lines and generator page numbers live below it). content_bottom is the lowest bottom edge of any non-title, non-footer shape
    (pictures, tables, connectors, groups and shapes with a fill or outline use their box; a plain
    text box or placeholder without fill uses min(box, estimated text height)). A shape that spans
    nearly the whole slide is a background and ignored. A slide is "empty" when
    (body_bottom - content_bottom) / (body_bottom - title_bottom) > 0.35. Content slides are all
    slides except title/section/closing (by spec kind when the slide counts agree, otherwise by
    title-placeholder type). Body type size = smallest explicit run size (sz) in shapes below the
    title and above the footer zone, excluding table, chart and generated label roles. Inherited sizes are not
    resolved, so a deck that relies on template defaults reports only its explicit runs.

    per_slide, when a list, receives one dict per content slide: index (0-based), empty, fill (share of the
    body area drawn on, 0..1) and min_pt."""
    z = zipfile.ZipFile(path)
    pres = ET.fromstring(z.read("ppt/presentation.xml"))
    sz = pres.find("p:sldSz", NS)
    W, H = int(sz.get("cx")), int(sz.get("cy"))
    prels = _rels(z, "ppt/presentation.xml")
    order = []
    for sid in pres.iter(_q("p:sldId")):
        rid = sid.get(_q("r:id"))
        order.append(prels[rid][1])
    kinds = None
    if spec_slides is not None and len(spec_slides) == len(order):
        kinds = [s.get("kind") for s in spec_slides]

    empties, content, min_pt = 0, 0, None
    for si, part in enumerate(order):
        root = ET.fromstring(z.read(part))
        rels = _rels(z, part)
        layout_root = master_root = None
        for rt, tgt in rels.values():
            if rt == "slideLayout":
                layout_root = ET.fromstring(z.read(tgt))
                lrels = _rels(z, tgt)
                for t2, tg2 in lrels.values():
                    if t2 == "slideMaster":
                        master_root = ET.fromstring(z.read(tg2))
        tree = root.find("p:cSld/p:spTree", NS)
        title_bottom, foot_top = None, None
        is_title_slide = False
        shapes = []
        for el in tree:
            if el.tag not in (_q("p:sp"), _q("p:pic"), _q("p:graphicFrame"), _q("p:cxnSp"), _q("p:grpSp")):
                continue
            ph = _ph(el) if el.tag == _q("p:sp") else None
            box = _xfrm(el)
            if box is None and ph is not None:
                box = _placeholder_box(layout_root, ph) or _placeholder_box(master_root, ph)
            if box is None:
                continue
            kind = _kind_of_ph(ph) if ph is not None else "shape"
            if ph is not None and ph.get("type") == "ctrTitle":
                is_title_slide = True
            if kind == "title":
                title_bottom = max(title_bottom or 0, box[1] + box[3])
            elif kind == "chrome":
                foot_top = box[1] if foot_top is None else min(foot_top, box[1])
            else:
                shapes.append((el, box, ph))
        if kinds is not None:
            if kinds[si] in NON_CONTENT_KINDS:
                continue
        elif is_title_slide:
            continue
        if title_bottom is None:
            title_bottom = int(H * 0.15)
        body_bottom = min(foot_top, int(H * FOOT_ZONE)) if foot_top and foot_top > title_bottom else int(H * FOOT_ZONE)
        content_bottom = title_bottom
        slide_min = None
        for el, box, ph in shapes:
            x, y, cx, cy = box
            if cx >= 0.95 * W and cy >= 0.95 * H:
                continue
            bottom = y + cy
            if el.tag == _q("p:sp"):
                has_text = any((t.text or "").strip() for t in el.iter(_q("a:t")))
                filled = el.find("p:spPr/a:solidFill", NS) is not None or el.find("p:spPr/a:ln/a:solidFill", NS) is not None
                if not has_text and not filled and ph is not None:
                    continue  # an empty placeholder draws nothing
                if has_text and not filled:
                    bottom = y + min(cy, int(_text_height_pt(el, cx / EMU_PT) * EMU_PT))
            if title_bottom - 0.02 * H <= y < body_bottom:
                content_bottom = max(content_bottom, bottom)
                for v in _body_sizes(el):
                    min_pt = v if min_pt is None else min(min_pt, v)
                    slide_min = v if slide_min is None else min(slide_min, v)
        content += 1
        avail = max(1, body_bottom - title_bottom)
        gap = (body_bottom - min(content_bottom, body_bottom)) / avail
        if gap > EMPTY_LIMIT:
            empties += 1
        if per_slide is not None:
            per_slide.append({"index": si, "empty": gap > EMPTY_LIMIT, "fill": round(1 - gap, 3), "min_pt": slide_min})
    return (round(empties / content, 3) if content else None), min_pt, content


def layout_usage(path):
    """Layouts the slides of a pptx are bound to, read from slide -> slideLayout relationships.

    Returns {layouts_per_deck, top_layout, top_layout_share, layout_counts}; top_layout_share is the share of
    ALL slides (covers and closers included) on the most-used layout. None values when the pptx has no slides."""
    z = zipfile.ZipFile(path)
    pres = ET.fromstring(z.read("ppt/presentation.xml"))
    prels = _rels(z, "ppt/presentation.xml")
    counts = {}
    total = 0
    for sid in pres.iter(_q("p:sldId")):
        part = prels[sid.get(_q("r:id"))][1]
        lay = next((t for rt, t in _rels(z, part).values() if rt == "slideLayout"), None)
        name = lay
        if lay and lay in z.namelist():
            cs = ET.fromstring(z.read(lay)).find("p:cSld", NS)
            name = (cs.get("name") if cs is not None else None) or lay
        counts[name or "?"] = counts.get(name or "?", 0) + 1
        total += 1
    if not total:
        return {"layouts_per_deck": None, "top_layout": None, "top_layout_share": None, "layout_counts": {}}
    top = max(sorted(counts), key=lambda k: counts[k])
    return {"layouts_per_deck": len(counts), "top_layout": top, "top_layout_share": round(counts[top] / total, 3),
            "layout_counts": counts}


# ---------------------------------------------------------------- fidelity

def _norm(s):
    return re.sub(r"\s+", " ", re.sub(r"[^\w\s]", " ", str(s).lower())).strip()


def in_memo(value, memo_norm):
    v = _norm(value)
    if not v or v in memo_norm:
        return True
    toks = [t for t in v.split() if len(t) > 2 or t.isdigit()]
    return bool(toks) and all(t in memo_norm for t in toks)


def owners_dates(spec):
    found = []
    spec = {"slides": spec.get("slides", [])}  # deck meta (title-slide date) is not an owner or a due date

    def walk(v, path):
        if isinstance(v, dict):
            for k, x in v.items():
                if k.lower() in OWNER_KEYS | DATE_KEYS and isinstance(x, (str, int)):
                    found.append((path + "/" + k, str(x)))
                elif k.lower() in OWNER_KEYS and isinstance(x, list):
                    found.extend((path + "/" + k, str(i)) for i in x if isinstance(i, str))
                else:
                    walk(x, path + "/" + k)
        elif isinstance(v, list):
            for i, x in enumerate(v):
                walk(x, "%s/%d" % (path, i))
    walk(spec, "")
    return found


def all_recommended(slides):
    """Decision / next_steps slides whose asks all carry the recommended tag."""
    hits = []
    for i, s in enumerate(slides):
        if s.get("kind") not in ("decision", "next_steps"):
            continue
        opts = s.get("options") or s.get("decisions") or s.get("actions") or []
        if len(opts) < 2:
            continue
        rec = s.get("recommended")
        labels = [o.get("label") or o.get("action") if isinstance(o, dict) else o for o in opts]
        flags = [isinstance(o, dict) and (o.get("recommended") is True) for o in opts]
        if all(flags) or (isinstance(rec, list) and set(labels) <= set(rec)) or (rec is True):
            hits.append(i)
    return hits


def tables_rewritten(logdir):
    """Slides whose kind went table -> another kind between consecutive validate_deck_spec calls
    where the earlier call's response was not ok (a gate or finding failure). Returns
    (after_failure, all). Slides are paired by index when the slide counts agree, else by title."""
    calls = []
    with open(os.path.join(logdir, "calls.jsonl")) as f:
        for line in f:
            c = json.loads(line)
            p = c.get("params") or {}
            if p.get("name") == "validate_deck_spec":
                spec = (p.get("arguments") or {}).get("spec")
                if isinstance(spec, dict) and spec.get("slides"):
                    ok = None
                    rp = os.path.join(logdir, "resp-%03d.json" % c["n"])
                    if os.path.exists(rp):
                        try:
                            res = json.load(open(rp)).get("result", {})
                            sc = res.get("structuredContent")
                            if sc is None:
                                sc = json.loads(res["content"][0]["text"])
                            ok = sc.get("ok")
                        except Exception:
                            ok = None
                    calls.append((spec["slides"], ok))
    failed = total = 0
    for (a, a_ok), (b, _) in zip(calls, calls[1:]):
        if len(a) == len(b):
            pairs = list(zip(a, b))
        else:
            bt = {s.get("title"): s for s in b}
            pairs = [(s, bt[s.get("title")]) for s in a if s.get("title") in bt]
        for x, y in pairs:
            if x.get("kind") == "table" and y.get("kind") != "table":
                total += 1
                if a_ok is False:
                    failed += 1
    return failed, total


# ---------------------------------------------------------------- main

def compute(args):
    spec = load_json(args.spec)
    slides = spec.get("slides", [])
    kinds = sorted({s.get("kind") for s in slides if s.get("kind")})
    out = {"persona": os.path.splitext(os.path.basename(find_persona(args.persona)))[0],
           "slides": len(slides), "kinds_used": kinds, "kinds_count": len(kinds)}
    ex = load_exhibits(find_persona(args.persona))
    if ex is None:
        out["exhibits_expected"] = out["exhibits_drawn"] = None
    else:
        drawn = match_exhibits(ex, slides)
        out["exhibits_expected"] = len(ex)
        out["exhibits_drawn"] = len(drawn)
        out["exhibits_drawn_ids"] = drawn
        out["exhibits_missing_ids"] = [e["id"] for e in ex if e["id"] not in drawn]
    if args.pptx:
        share, mn, n = pptx_metrics(args.pptx, slides)
        out.update(empty_body_share=share, min_body_pt=mn, content_slides=n)
        out.update(layout_usage(args.pptx))
    else:
        out.update(empty_body_share=None, min_body_pt=None, layouts_per_deck=None, top_layout=None,
                   top_layout_share=None, layout_counts={})
    fid = {"owners_dates_not_in_memo": None, "asks_all_recommended": len(all_recommended(slides)),
           "tables_rewritten_after_gate_failure": None}
    if args.memo:
        memo = _norm(open(args.memo).read())
        missing = [(p, v) for p, v in owners_dates(spec) if not in_memo(v, memo)]
        fid["owners_dates_not_in_memo"] = len(missing)
        fid["owners_dates_missing"] = ["%s=%s" % m for m in missing]
    if args.log and os.path.exists(os.path.join(args.log, "calls.jsonl")):  # CLI runs have no bridge log: null
        failed, total = tables_rewritten(args.log)
        fid["tables_rewritten_after_gate_failure"] = failed
        fid["tables_rewritten_any"] = total
    out["fidelity"] = fid
    return out


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--persona", required=True)
    ap.add_argument("--spec", required=True)
    ap.add_argument("--pptx")
    ap.add_argument("--memo")
    ap.add_argument("--log", help="MCP bridge log dir holding calls.jsonl")
    ap.add_argument("--json", action="store_true", help="compact one-line JSON (default is indented)")
    args = ap.parse_args(argv)
    res = compute(args)
    print(json.dumps(res, separators=(",", ":")) if args.json else json.dumps(res, indent=2))


if __name__ == "__main__":
    main()
