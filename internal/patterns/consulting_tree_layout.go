package patterns

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// Native hierarchy drawings shared by issue-tree, decision-tree and org-chart.
// Every box is sized from measured text; when the content cannot be drawn at a
// readable size the pattern refuses and names the node that did not fit
// (go-slide-creator-56kt4, go-slide-creator-2lris).

const (
	treeBoxGapPt   = 8 // vertical gap between two boxes of one column
	treeRuleWeight = 1.25
	treeInsetPt    = 6 // top and bottom text inset of a node box; all sides of an org box and a branch label
	// treeSideInsetPt is the left and right inset of an issue- or
	// decision-tree node: the standard shape margin, so a left-aligned label
	// does not sit on the box edge (go-slide-creator-mvziq).
	treeSideInsetPt = defaultShapeInsetLRPt
	// A leaf box follows its text (treeBoxPadPt of air round it) and is never
	// shorter than treeMinBoxPt.
	treeBoxPadPt = 12.0
	treeMinBoxPt = 44.0
	// A tree of at most treeSparseLeaves leaves is set at the display step
	// first, its boxes with treeSparseBoxPadPt of air.
	treeSparseLeaves   = 3
	treeSparseBoxPadPt = 28.0
	// treeSparsePitchFrac is how tall a leaf row of a sparse tree (two or three
	// leaves) may stand, as a share of the frame: two leaves then take about
	// two thirds of it instead of a band (go-slide-creator-yuw4b).
	treeSparsePitchFrac = 0.37
)

// treeNode is one drawn node of a hierarchy; values are measured strings.
type treeNode struct {
	label, sub        string // sub: org title
	edge, status, val string
	parent            int
	kids              []int
	depth             int
	x, y, w, h        float64
}

func treeFill(color string, lumMod, lumOff int) json.RawMessage {
	if lumMod == 0 {
		return visualRaw(color)
	}
	return json.RawMessage(fmt.Sprintf(`{"color":%q,"lumMod":%d,"lumOff":%d}`, color, lumMod, lumOff))
}

// treeBox appends one rectangle with an optional outline.
func (c *consultingCanvas) treeBox(x, y, w, h float64, fill, line, text json.RawMessage) error {
	return c.treeBoxFor("", "", x, y, w, h, fill, line, text)
}

// treeBoxFor is treeBox naming the box it draws, so a refusal says which node
// or branch label left the frame and by how much
// (go-slide-creator-vdjlx).
func (c *consultingCanvas) treeBoxFor(path, what string, x, y, w, h float64, fill, line, text json.RawMessage) error {
	if w <= 0 || h <= 0 || x < -0.01 || y < -0.01 || x+w > c.w+.01 || y+h > c.h+.01 {
		if what == "" {
			return c.refuse("native geometry does not fit the content frame")
		}
		return c.refusePath(path, fmt.Sprintf("%s does not fit the content frame (%.0fx%.0fpt at %.0f,%.0f in a %.0fx%.0fpt frame): shorten it, or draw fewer levels or leaves", what, w, h, x, y, c.w, c.h))
	}
	c.layers = append(c.layers, jsonschema.LayerInput{Name: fmt.Sprintf("%s-%d", c.name, len(c.layers)), Frame: jsonschema.LayerFrameInput{X: x / c.w, Y: y / c.h, W: w / c.w, H: h / c.h}, Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fill, Line: line, Text: text}})
	return nil
}

func treeRule(c *consultingCanvas, x, y, w, h float64) error {
	return c.rule(x, y, w, h, "dk1")
}

// treeRoot reports whether the node opens a tree.
func (n *treeNode) root() bool { return n.parent < 0 }

// treeText is the text of one node at the given body size: the label first,
// then the optional sub line (an org title), status word and outcome value.
func treeText(n *treeNode, pt float64, ink string, boldLabel bool) json.RawMessage {
	subPt := orgSubPt(pt)
	paras := []textPara{{Content: n.label, Size: pt, Bold: boldLabel, Color: ink}}
	if n.sub != "" {
		paras = append(paras, textPara{Content: n.sub, Size: subPt, Color: ink})
	}
	if n.status != "" {
		paras = append(paras, textPara{Content: treeStatusWord(n.status), Size: subPt, Italic: true, Color: ink})
	}
	if n.val != "" {
		paras = append(paras, textPara{Content: n.val, Size: pt, Bold: true, Color: ink})
	}
	raw := textBox{Paragraphs: paras, Align: "l", VerticalAlign: "ctr"}.withInsets(treeInsetPt).json()
	return withTextInsetSides(raw, treeSideInsetPt, "inset_left", "inset_right")
}

func treeStatusWord(status string) string {
	switch status {
	case "confirmed":
		return "Confirmed"
	case "rejected":
		return "Rejected"
	case "open":
		return "Open"
	}
	return status
}

func (c *consultingCanvas) treeNeed(n *treeNode, pt float64, w float64) float64 {
	raw := treeText(n, pt, "dk1", true)
	return shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*treeSideInsetPt) + 2*treeInsetPt
}

// treeParse reads {id, parent, label|name, ...} items into nodes. Parents may
// come later in the list; a cycle or a missing parent is an error.
func treeParse(items []any, labelKey string) ([]treeNode, error) {
	ids := map[string]int{}
	ns := make([]treeNode, len(items))
	for i, raw := range items {
		m := visualObj(raw)
		id := visualStr(m, "id")
		if _, dup := ids[id]; dup {
			return nil, fmt.Errorf("duplicate tree node id %q", id)
		}
		ids[id] = i
		ns[i] = treeNode{label: visualStr(m, labelKey), sub: visualStr(m, "title"), edge: visualStr(m, "edge"), status: visualStr(m, "status"), val: visualStr(m, "value"), parent: -1}
	}
	for i, raw := range items {
		p := visualStr(visualObj(raw), "parent")
		if p == "" {
			continue
		}
		pi, ok := ids[p]
		if !ok {
			return nil, fmt.Errorf("node %q must reference an existing parent", visualStr(visualObj(raw), "id"))
		}
		ns[i].parent = pi
		ns[pi].kids = append(ns[pi].kids, i)
	}
	seen := 0
	var walk func(i, d int)
	walk = func(i, d int) {
		seen++
		ns[i].depth = d
		for _, k := range ns[i].kids {
			walk(k, d+1)
		}
	}
	for i := range ns {
		if ns[i].parent < 0 {
			walk(i, 0)
		}
	}
	if seen != len(ns) {
		return nil, fmt.Errorf("tree nodes must form trees without cycles")
	}
	return ns, nil
}

func treeDepth(ns []treeNode) int {
	d := 0
	for _, n := range ns {
		d = max(d, n.depth+1)
	}
	return d
}

// treeLeafRows numbers the leaves in drawing order and returns their count.
func treeLeafRows(ns []treeNode) (rows []int, count int) {
	rows = make([]int, len(ns))
	var walk func(i int)
	walk = func(i int) {
		if len(ns[i].kids) == 0 {
			rows[i] = count
			count++
			return
		}
		for _, k := range ns[i].kids {
			walk(k)
		}
	}
	for i := range ns {
		if ns[i].parent < 0 {
			walk(i)
		}
	}
	return rows, count
}

func drawConsultingTree(c *consultingCanvas, v map[string]any) error {
	maxDepth := 4
	if err := consultingTreeLevels(v, maxDepth); err != nil {
		return err
	}
	ns, err := treeParse(visualItems(v, "nodes"), "label")
	if err != nil {
		return err
	}
	var last error
	sizes := []float64{scaleLeadPt, scaleSubheadPt, scaleBodyPt}
	if _, leaves := treeLeafRows(ns); leaves <= treeSparseLeaves {
		// A tree of two or three leaves fills the frame with larger type, not
		// with boxes taller than their text (go-slide-creator-mvziq).
		sizes = append([]float64{scaleDisplayPt}, sizes...)
	}
	for _, pt := range sizes {
		if last = drawTreeLTR(c, ns, pt); last == nil {
			return nil
		}
		c.layers = nil
	}
	return last
}

// treeColumns is the left edge and width of each level's column: a gap per
// level wide enough for its branch labels, the leaf level taking the larger
// share.
func treeColumns(c *consultingCanvas, ns []treeNode, D int) (colX, colW []float64) {
	gap := make([]float64, D)
	edgeW := make([]float64, D)
	for _, n := range ns {
		if n.edge == "" || n.parent < 0 {
			continue
		}
		if w, err := textfit.MeasureStyledLineWidth(n.edge, c.ctx.Theme.BodyFont, scaleBodyPt, false); err == nil {
			edgeW[n.depth] = max(edgeW[n.depth], math.Min(float64(w)/12700*1.1+2*treeInsetPt+4, 124))
		}
	}
	total := 0.0
	for d := 1; d < D; d++ {
		gap[d] = 30
		if edgeW[d] > 0 {
			gap[d] = 18 + edgeW[d]
		}
		total += gap[d]
	}
	avail := c.w - total
	weight := func(d int) float64 {
		if d == D-1 {
			return 1.7
		}
		return 1
	}
	sum := 0.0
	for d := 0; d < D; d++ {
		sum += weight(d)
	}
	colX = make([]float64, D)
	colW = make([]float64, D)
	x := 0.0
	for d := 0; d < D; d++ {
		colW[d] = avail * weight(d) / sum
		colX[d] = x
		x += colW[d]
		if d+1 < D {
			x += gap[d+1]
		}
	}
	return colX, colW
}

// drawTreeConnectors draws every parent's stub, bus and child rules, first,
// so they never cover text.
func drawTreeConnectors(c *consultingCanvas, ns []treeNode) error {
	for i := range ns {
		n := &ns[i]
		if len(n.kids) == 0 {
			continue
		}
		cy := n.y + n.h/2
		bus := n.x + n.w + 12
		if err := treeRule(c, n.x+n.w, cy-treeRuleWeight/2, 12, treeRuleWeight); err != nil {
			return err
		}
		top, bottom := cy, cy
		for _, k := range n.kids {
			ky := ns[k].y + ns[k].h/2
			top, bottom = math.Min(top, ky), math.Max(bottom, ky)
			if err := treeRule(c, bus, ky-treeRuleWeight/2, ns[k].x-bus, treeRuleWeight); err != nil {
				return err
			}
		}
		if bottom > top {
			if err := treeRule(c, bus-treeRuleWeight/2, top-treeRuleWeight/2, treeRuleWeight, bottom-top+treeRuleWeight); err != nil {
				return err
			}
		}
	}
	return nil
}

// treeSpans is, for each node, the first and last leaf row its branch covers.
func treeSpans(ns []treeNode, rows []int) [][2]int {
	span := make([][2]int, len(ns))
	var spanOf func(i int)
	spanOf = func(i int) {
		if len(ns[i].kids) == 0 {
			span[i] = [2]int{rows[i], rows[i]}
			return
		}
		for _, k := range ns[i].kids {
			spanOf(k)
		}
		span[i] = [2]int{span[ns[i].kids[0]][0], span[ns[i].kids[len(ns[i].kids)-1]][1]}
	}
	for i := range ns {
		if ns[i].parent < 0 {
			spanOf(i)
		}
	}
	return span
}

// drawTreeLTR draws a left-rooted tree: one column per level, leaves stacked
// in rows, each parent centred on its children, the branch label written on
// the connector that leads to its node.
func drawTreeLTR(c *consultingCanvas, ns []treeNode, pt float64) error {
	D := treeDepth(ns)
	rows, L := treeLeafRows(ns)
	colX, colW := treeColumns(c, ns, D)
	for i := range ns {
		n := &ns[i]
		n.x, n.w = colX[n.depth], colW[n.depth]
		if len(n.kids) == 0 {
			n.w = c.w - n.x // a shallow leaf runs on to the right edge
		}
	}
	// Rows are sized by the leaves; a parent may stand taller than one row,
	// within the rows its own leaves take.
	span := treeSpans(ns, rows)
	pitch := c.h / float64(L)
	need := make([]float64, len(ns))
	leafNeed, worst := 0.0, -1
	for i := range ns {
		need[i] = c.treeNeed(&ns[i], pt, ns[i].w)
		if len(ns[i].kids) == 0 && need[i] > leafNeed {
			leafNeed, worst = need[i], i
		}
	}
	if worst >= 0 && leafNeed+treeBoxGapPt > pitch {
		return c.refusePath(fmt.Sprintf(".nodes[%d]", worst), fmt.Sprintf("node %q needs %.0fpt at %.0fpt type but each of the %d rows holds %.0fpt; shorten it or draw fewer leaves", ns[worst].label, leafNeed, pt, L, pitch-treeBoxGapPt))
	}
	pitch = math.Min(pitch, math.Max(leafNeed+treeBoxGapPt, math.Max(112, treeSparsePitchFrac*c.h)))
	// Rows may spread over the frame; the boxes follow their text.
	pad := treeBoxPadPt
	if L <= treeSparseLeaves {
		pad = treeSparseBoxPadPt
	}
	H := math.Min(pitch-treeBoxGapPt, math.Max(treeMinBoxPt, leafNeed+pad))
	y0 := (c.h - (float64(L)*pitch - treeBoxGapPt)) / 2
	for i := range ns {
		n := &ns[i]
		top := y0 + float64(span[i][0])*pitch
		room := float64(span[i][1]-span[i][0]+1)*pitch - treeBoxGapPt
		if need[i] > room {
			return c.refusePath(fmt.Sprintf(".nodes[%d]", i), fmt.Sprintf("node %q needs %.0fpt at %.0fpt type but the rows of its branch hold %.0fpt; shorten it", n.label, need[i], pt, room))
		}
		n.h = math.Min(room, math.Max(H, need[i]))
		n.y = top + (room-n.h)/2
	}
	for i := len(ns) - 1; i >= 0; i-- {
		n := &ns[i]
		if len(n.kids) == 0 {
			continue
		}
		first, lastK := &ns[n.kids[0]], &ns[n.kids[len(n.kids)-1]]
		cy := (first.y + first.h/2 + lastK.y + lastK.h/2) / 2
		top := y0 + float64(span[i][0])*pitch
		room := float64(span[i][1]-span[i][0]+1)*pitch - treeBoxGapPt
		n.y = math.Min(math.Max(cy-n.h/2, top), top+room-n.h)
	}
	if err := drawTreeConnectors(c, ns); err != nil {
		return err
	}
	accent := c.ctx.DefaultAccent()
	for i := range ns {
		n := &ns[i]
		fill, ink := treeFill(accent, 12000, 88000), "dk1"
		var line json.RawMessage
		switch {
		case n.root():
			fill, ink = visualRaw(accent), readableTextOn(c.ctx, fillTone{Color: accent}, "lt1")
		case len(n.kids) == 0:
			fill = visualRaw("lt2")
		}
		if err := c.treeBoxFor(fmt.Sprintf(".nodes[%d]", i), fmt.Sprintf("node %q", n.label), n.x, n.y, n.w, n.h, fill, line, treeText(n, pt, ink, !(len(n.kids) == 0 && !n.root()))); err != nil {
			return err
		}
	}
	for i := range ns {
		n := &ns[i]
		if n.edge == "" || n.parent < 0 {
			continue
		}
		p := &ns[n.parent]
		lx := p.x + p.w + 16
		lw := n.x - lx - 2
		para := textPara{Content: n.edge, Size: scaleBodyPt, Italic: true, Color: "dk1"}
		raw := textBox{Paragraphs: []textPara{para}, Align: "l", VerticalAlign: "b"}.withInsets(treeInsetPt).json()
		h := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, lw-2*treeInsetPt) + 2*treeInsetPt
		if h > (pitch-treeBoxGapPt)/2+treeBoxGapPt {
			return c.refusePath(fmt.Sprintf(".nodes[%d].edge", i), fmt.Sprintf("branch label %q needs %.0fpt but the connector leaves %.0fpt; shorten it", n.edge, h, (pitch-treeBoxGapPt)/2+treeBoxGapPt))
		}
		if err := c.treeBoxFor(fmt.Sprintf(".nodes[%d].edge", i), fmt.Sprintf("branch label %q", n.edge), lx, n.y+n.h/2-h-1, lw, h, visualRaw("none"), nil, raw); err != nil {
			return err
		}
	}
	return nil
}
