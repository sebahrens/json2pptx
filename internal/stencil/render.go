package stencil

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Media is one picture part a rendered stencil references.
type Media struct {
	RelID string // relationship id in the stencil slide
	Ext   string // lowercase extension without dot ("png", "svg")
	Data  []byte
	Hash  string // hex sha256 of Data, for de-duplication
}

// Rendered is a stencil with its slots filled and unused items dropped. The
// shape ids and relationship ids are still those of the stencil slide;
// Instantiate renumbers them for the target slide.
type Rendered struct {
	shapes []string
	// Media lists the distinct pictures the shapes reference.
	Media []Media
}

// RenderError lists everything wrong with the values supplied for a stencil.
type RenderError struct {
	Stencil  string
	Problems []string
}

func (e *RenderError) Error() string {
	return fmt.Sprintf("stencil %q: %s", e.Stencil, strings.Join(e.Problems, "; "))
}

// Render fills the stencil's slots from values (decoded JSON: objects as
// map[string]any, arrays as []any) and returns the shapes ready to be placed
// on a slide. Layout placeholders of the stencil slide are skipped. Item
// groups beyond the supplied item count are removed when the stencil
// declares the collection droppable; otherwise too few items is an error.
func (s *Stencil) Render(values map[string]any) (*Rendered, error) {
	if HasErrors(s.Issues) {
		var first []string
		for _, is := range s.Issues {
			if is.Severity == SeverityError {
				first = append(first, is.Code+": "+is.Message)
			}
			if len(first) == 3 {
				break
			}
		}
		return nil, &RenderError{Stencil: s.ID, Problems: []string{"stencil is invalid (run json2pptx validate-stencils): " + strings.Join(first, " | ")}}
	}
	var problems []string
	keep := s.itemsToKeep(values, &problems)
	texts, slotPaths := s.slotTexts(values, keep, &problems)
	s.reportUnmatchedValues(values, keep, slotPaths, &problems)
	if len(problems) > 0 {
		return nil, &RenderError{Stencil: s.ID, Problems: problems}
	}

	r := &Rendered{}
	rc := &renderCtx{s: s, keep: keep, texts: texts, dropped: map[string]bool{}}
	for _, top := range s.shapes {
		top.walk(func(n *node) {
			if rc.itemDropped(n) {
				n.walk(func(d *node) {
					if _, id := d.nvProps(); id != "" && d.isShape() {
						rc.dropped[id] = true
					}
				})
			}
		})
	}
	for _, top := range s.shapes {
		var buf bytes.Buffer
		rc.emit(top, &buf)
		if buf.Len() == 0 {
			continue
		}
		r.shapes = append(r.shapes, s.finishFragment(buf.String()))
	}
	if err := s.collectMedia(r); err != nil {
		return nil, &RenderError{Stencil: s.ID, Problems: []string{err.Error()}}
	}
	return r, nil
}

// itemsToKeep returns, per collection, how many items the values supply
// (capped at the stencil's count), recording count problems.
func (s *Stencil) itemsToKeep(values map[string]any, problems *[]string) map[string]int {
	keep := map[string]int{}
	for _, c := range s.Collections {
		raw, ok := values[c.Name]
		if !ok {
			*problems = append(*problems, fmt.Sprintf("values.%s is required (%d items)", c.Name, c.Count))
			keep[c.Name] = c.Count
			continue
		}
		arr, ok := raw.([]any)
		if !ok {
			*problems = append(*problems, fmt.Sprintf("values.%s must be an array of %d items", c.Name, c.Count))
			keep[c.Name] = c.Count
			continue
		}
		n := len(arr)
		switch {
		case n > c.Count:
			*problems = append(*problems, fmt.Sprintf("values.%s has %d items but the stencil holds at most %d", c.Name, n, c.Count))
			n = c.Count
		case n < c.Count && !c.Droppable:
			*problems = append(*problems, fmt.Sprintf("values.%s has %d items; the stencil needs exactly %d (it is not droppable)", c.Name, n, c.Count))
		case n == 0:
			*problems = append(*problems, fmt.Sprintf("values.%s needs at least one item", c.Name))
		}
		keep[c.Name] = n
	}
	return keep
}

// slotTexts resolves the text of every slot whose item is kept and returns it
// with the set of all slot paths.
func (s *Stencil) slotTexts(values map[string]any, keep map[string]int, problems *[]string) (map[string]string, map[string]bool) {
	texts := map[string]string{}
	slotPaths := map[string]bool{}
	for _, sl := range s.Slots {
		slotPaths[sl.Path] = true
		if coll, idx, ok := itemOf(sl.segs); ok && idx >= keep[coll] {
			continue // item dropped
		}
		v, ok := lookup(values, sl.segs)
		if !ok {
			*problems = append(*problems, fmt.Sprintf("values.%s is required (slot %s)", sl.Path, sl.Shape))
			continue
		}
		t, err := slotText(v)
		if err != nil {
			*problems = append(*problems, fmt.Sprintf("values.%s: %v", sl.Path, err))
			continue
		}
		texts[sl.Path] = t
	}
	return texts, slotPaths
}

// reportUnmatchedValues records every supplied leaf that matches no slot.
func (s *Stencil) reportUnmatchedValues(values map[string]any, keep map[string]int, slotPaths map[string]bool, problems *[]string) {
	collNames := map[string]bool{}
	for _, c := range s.Collections {
		collNames[c.Name] = true
	}
	var leaves []string
	flatten("", map[string]any(values), func(p string) bool { return slotPaths[p] }, &leaves)
	sort.Strings(leaves)
	for _, leaf := range leaves {
		if slotPaths[leaf] || collNames[leaf] {
			continue
		}
		if segs, err := parsePath(leaf); err == nil {
			if coll, idx, ok := itemOf(segs); ok && collNames[coll] && idx >= keep[coll] {
				continue // already reported as too many items
			}
		}
		*problems = append(*problems, fmt.Sprintf("values.%s matches no slot of the stencil", leaf))
	}
}

type renderCtx struct {
	s       *Stencil
	keep    map[string]int
	texts   map[string]string
	dropped map[string]bool // shape ids removed with their item
}

// itemDropped reports whether n is an item group beyond the supplied count.
func (rc *renderCtx) itemDropped(n *node) bool {
	if !n.isShape() {
		return false
	}
	name, _ := n.nvProps()
	name = strings.TrimSpace(name)
	if !strings.HasPrefix(name, ItemPrefix) {
		return false
	}
	m := itemRe.FindStringSubmatch(strings.TrimPrefix(name, ItemPrefix))
	if m == nil {
		return false
	}
	idx, _ := strconv.Atoi(m[2])
	k, ok := rc.keep[m[1]]
	return ok && idx >= k
}

// gluedToDropped reports whether a connector is glued to a dropped shape.
func (rc *renderCtx) gluedToDropped(n *node) bool {
	found := false
	n.walk(func(c *node) {
		if (c.Local == "stCxn" || c.Local == "endCxn") && rc.dropped[c.attr("id")] {
			found = true
		}
	})
	return found
}

// emit writes the shape n, honouring dropped items and filled slots.
func (rc *renderCtx) emit(n *node, buf *bytes.Buffer) {
	data := rc.s.data
	if !n.isShape() {
		buf.Write(data[n.Start:n.End])
		return
	}
	name, _ := n.nvProps()
	name = strings.TrimSpace(name)
	if rc.itemDropped(n) || (n.Local == "cxnSp" && rc.gluedToDropped(n)) {
		return
	}
	if strings.HasPrefix(name, SlotPrefix) && n.Local == "sp" {
		if text, ok := rc.texts[strings.TrimPrefix(name, SlotPrefix)]; ok {
			rc.emitSlot(n, text, buf)
			return
		}
	}
	if n.Local != "grpSp" {
		buf.Write(data[n.Start:n.End])
		return
	}
	pos := n.Start
	for _, c := range n.Children {
		if !c.isShape() {
			continue
		}
		buf.Write(data[pos:c.Start])
		rc.emit(c, buf)
		pos = c.End
	}
	buf.Write(data[pos:n.End])
}

// emitSlot writes a p:sp whose text is replaced by text, keeping the body
// properties, list style, first paragraph's pPr and first run's rPr.
func (rc *renderCtx) emitSlot(n *node, text string, buf *bytes.Buffer) {
	data := rc.s.data
	tb := n.child("txBody")
	if tb == nil {
		insertAt := n.End - len("</p:sp>")
		if i := bytes.LastIndex(data[n.Start:n.End], []byte("</")); i >= 0 {
			insertAt = n.Start + i
		}
		if ext := n.child("extLst"); ext != nil {
			insertAt = ext.Start
		}
		buf.Write(data[n.Start:insertAt])
		buf.WriteString("<p:txBody><a:bodyPr/><a:lstStyle/>")
		buf.WriteString(buildParagraphs(text, "", ""))
		buf.WriteString("</p:txBody>")
		buf.Write(data[insertAt:n.End])
		return
	}
	var paras []*node
	for _, c := range tb.Children {
		if c.Local == "p" && c.Prefix == "a" {
			paras = append(paras, c)
		}
	}
	pPr, rPr := "", ""
	headEnd := bytes.LastIndex(data[tb.Start:tb.End], []byte("</")) + tb.Start
	tailStart := headEnd
	if len(paras) > 0 {
		first := paras[0]
		headEnd = first.Start
		tailStart = paras[len(paras)-1].End
		if p := first.child("pPr"); p != nil {
			pPr = string(data[p.Start:p.End])
		}
		for _, c := range first.Children {
			if c.Local == "r" {
				if rp := c.child("rPr"); rp != nil {
					rPr = string(data[rp.Start:rp.End])
				}
				break
			}
		}
		if rPr == "" {
			if e := first.child("endParaRPr"); e != nil {
				rPr = renameTag(string(data[e.Start:e.End]), "endParaRPr", "rPr")
			}
		}
	}
	buf.Write(data[n.Start:headEnd])
	buf.WriteString(buildParagraphs(text, pPr, rPr))
	buf.Write(data[tailStart:n.End])
}

// renameTag renames the element tag of a serialised a:* element.
func renameTag(raw, from, to string) string {
	raw = strings.Replace(raw, "<a:"+from, "<a:"+to, 1)
	if i := strings.LastIndex(raw, "</a:"+from+">"); i >= 0 {
		raw = raw[:i] + "</a:" + to + ">" + raw[i+len("</a:"+from+">"):]
	}
	return raw
}

// buildParagraphs makes one a:p per line of text.
func buildParagraphs(text, pPr, rPr string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var sb strings.Builder
	for _, line := range strings.Split(text, "\n") {
		sb.WriteString("<a:p>")
		sb.WriteString(pPr)
		if line != "" {
			sb.WriteString("<a:r>")
			sb.WriteString(rPr)
			sb.WriteString("<a:t>")
			sb.WriteString(escapeText(line))
			sb.WriteString("</a:t></a:r>")
		}
		if rPr != "" {
			sb.WriteString(renameTag(rPr, "rPr", "endParaRPr"))
		}
		sb.WriteString("</a:p>")
	}
	return sb.String()
}

// escapeText XML-escapes text and drops characters XML 1.0 forbids.
func escapeText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' || r >= 0x20 && r != 0x7f && r != 0xfffe && r != 0xffff {
			return r
		}
		return -1
	}, s)
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

var (
	firstTagRe = regexp.MustCompile(`^<[A-Za-z0-9_:.-]+`)
	hlinkRe    = regexp.MustCompile(`(?s)<a:hlink(?:Click|Hover)\b[^>]*?\br:id="(rId[0-9]+)"[^>]*?(?:/>|>.*?</a:hlink(?:Click|Hover)>)`)
	cNvPrIDRe  = regexp.MustCompile(`(<p:cNvPr\b[^>]*?\bid=")([0-9]+)(")`)
	cxnRe      = regexp.MustCompile(`<a:(?:stCxn|endCxn)\b[^>]*?\bid="([0-9]+)"[^>]*?/>`)
	cxnIDRe    = regexp.MustCompile(`(\bid=")([0-9]+)(")`)
)

// finishFragment drops hyperlinks (they cannot be carried), and declares the
// namespaces the stencil slide's root declared and the fragment uses, so the
// fragment is well-formed inside any slide.
func (s *Stencil) finishFragment(frag string) string {
	frag = hlinkRe.ReplaceAllStringFunc(frag, func(m string) string {
		id := hlinkRe.FindStringSubmatch(m)[1]
		if r, ok := s.rels[id]; ok && r.Type == pptx.RelTypeHyperlink {
			return ""
		}
		return m
	})
	var decls []string
	for _, prefix := range sortedKeys(s.nsDecl) {
		switch prefix {
		case "p", "a", "r", "xml":
			continue
		}
		if strings.Contains(frag, prefix+":") || strings.Contains(frag, `"`+prefix+`"`) || strings.Contains(frag, " "+prefix+" ") {
			decls = append(decls, fmt.Sprintf(` xmlns:%s="%s"`, prefix, s.nsDecl[prefix]))
		}
	}
	if len(decls) > 0 {
		if loc := firstTagRe.FindStringIndex(frag); loc != nil {
			frag = frag[:loc[1]] + strings.Join(decls, "") + frag[loc[1]:]
		}
	}
	return frag
}

// collectMedia finds every relationship the rendered shapes use, checks it
// can be carried, and loads the media bytes.
func (s *Stencil) collectMedia(r *Rendered) error {
	seen := map[string]bool{}
	for _, frag := range r.shapes {
		for _, m := range relAttrRe.FindAllStringSubmatch(frag, -1) {
			id := m[2]
			if seen[id] {
				continue
			}
			seen[id] = true
			rel, ok := s.rels[id]
			if !ok {
				return fmt.Errorf("shape references %s which has no relationship in the stencil slide", id)
			}
			if reason := s.checkCarryable(rel); reason != "" {
				return fmt.Errorf("%s", strings.TrimPrefix(strings.TrimPrefix(reason, "!media "), "!hyperlink "))
			}
			target := resolveTarget(s.part, rel)
			data, err := utils.ReadFileFromZipIndex(s.pack.idx, target)
			if err != nil {
				return fmt.Errorf("relationship %s: %w", id, err)
			}
			sum := sha256.Sum256(data)
			r.Media = append(r.Media, Media{
				RelID: id,
				Ext:   strings.ToLower(strings.TrimPrefix(path.Ext(target), ".")),
				Data:  data,
				Hash:  hex.EncodeToString(sum[:]),
			})
		}
	}
	return nil
}

// Instantiate returns the shapes with fresh shape ids starting at firstID
// (connector links follow the renumbering) and relationship ids taken from
// relID, which is called once per distinct Media entry.
func (r *Rendered) Instantiate(firstID uint32, relID func(Media) string) [][]byte {
	shapes := make([]string, len(r.shapes))
	copy(shapes, r.shapes)

	ids := map[string]string{}
	next := firstID
	for i, frag := range shapes {
		shapes[i] = cNvPrIDRe.ReplaceAllStringFunc(frag, func(m string) string {
			sm := cNvPrIDRe.FindStringSubmatch(m)
			newID := strconv.FormatUint(uint64(next), 10)
			next++
			if _, seen := ids[sm[2]]; !seen {
				ids[sm[2]] = newID
			}
			return sm[1] + newID + sm[3]
		})
	}
	for i, frag := range shapes {
		shapes[i] = cxnRe.ReplaceAllStringFunc(frag, func(m string) string {
			sm := cxnRe.FindStringSubmatch(m)
			newID, ok := ids[sm[1]]
			if !ok {
				return "" // connected shape was dropped with its item
			}
			return cxnIDRe.ReplaceAllString(m, "${1}"+newID+"${3}")
		})
	}

	rels := map[string]string{}
	for _, m := range r.Media {
		rels[m.RelID] = relID(m)
	}
	out := make([][]byte, len(shapes))
	for i, frag := range shapes {
		frag = relAttrRe.ReplaceAllStringFunc(frag, func(m string) string {
			sm := relAttrRe.FindStringSubmatch(m)
			if nr, ok := rels[sm[2]]; ok {
				return `r:` + sm[1] + `="` + nr + `"`
			}
			return m
		})
		out[i] = []byte(frag)
	}
	return out
}

// ShapeCount is the number of top-level shapes the render produced.
func (r *Rendered) ShapeCount() int { return len(r.shapes) }
