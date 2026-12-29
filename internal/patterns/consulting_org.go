package patterns

import (
	"fmt"
	"math"
)

func init() {
	Default().Register(orgChartPattern())
}

const (
	orgMaxPatternNodes = 16
	orgMaxPatternDepth = 5
	orgBoxMaxW         = 260.0
	orgSiblingGapPt    = 10.0
	orgMinLinkPt       = 18.0 // shortest vertical connector between two levels
)

func orgChartPattern() *consultingPattern {
	node := visualObject(map[string]*Schema{"id": visualString(24), "parent": StringSchema(24), "name": visualString(80), "title": StringSchema(80)}, "id", "name")
	return &consultingPattern{
		name:         "org-chart",
		useWhen:      "Prefer this for who reports to whom, or a governance chain of bodies; use issue-tree for a question broken into sub-questions.",
		category:     "structural",
		keywords:     []string{"org chart", "organisation chart", "reporting lines", "governance structure", "escalation chain"},
		rationale:    "Named bodies or people in a reporting tree, one box per node, drawn at full size",
		description:  "A top-down reporting tree of up to 16 named nodes over up to five levels; one or more roots, any number of reports (a wide tier shrinks the boxes, never the type), a single chain steps down the slide width",
		valuesSchema: visualObject(map[string]*Schema{"nodes": visualArray(node, 1, orgMaxPatternNodes)}, "nodes"),
		exemplar:     orgChartExemplar,
		example: map[string]any{"nodes": []any{
			map[string]any{"id": "steer", "name": "Steering group", "title": "Decision owner"},
			map[string]any{"id": "platform", "name": "Platform lead", "title": "Architecture", "parent": "steer"},
			map[string]any{"id": "data", "name": "Data lead", "title": "Migration", "parent": "steer"},
		}},
		check: func(v map[string]any) error { _, err := orgParse(v); return err },
		draw:  drawOrgChart,
	}
}

func orgParse(v map[string]any) ([]treeNode, error) {
	ns, err := treeParse(visualItems(v, "nodes"), "name")
	if err != nil {
		return nil, err
	}
	if d := treeDepth(ns); d > orgMaxPatternDepth {
		return nil, fmt.Errorf("org-chart draws at most %d reporting levels, got %d", orgMaxPatternDepth, d)
	}
	return ns, nil
}

func drawOrgChart(c *consultingCanvas, v map[string]any) error {
	ns, err := orgParse(v)
	if err != nil {
		return err
	}
	chain := len(ns) >= 3 && treeDepth(ns) == len(ns)
	var last error
	for _, pt := range []float64{scaleLeadPt, scaleSubheadPt, scaleBodyPt} {
		c.layers = nil
		if chain {
			last = drawOrgChain(c, ns, pt)
		} else {
			last = drawOrgTiers(c, ns, pt)
		}
		if last == nil {
			return nil
		}
	}
	return last
}

// orgSubPt is the title size under a name at pt: the next scale step down.
func orgSubPt(pt float64) float64 {
	if pt >= scaleLeadPt {
		return scaleSubheadPt
	}
	return scaleBodyPt
}

// orgText is a node's text: the name bold, the title beneath it.
func orgText(n *treeNode, pt float64, ink string) []textPara {
	paras := []textPara{{Content: n.label, Size: pt, Bold: true, Color: ink, Align: "ctr"}}
	if n.sub != "" {
		paras = append(paras, textPara{Content: n.sub, Size: orgSubPt(pt), Color: ink, Align: "ctr"})
	}
	return paras
}

// orgBox draws one node box at its place; the text is measured by the caller.
func (c *consultingCanvas) orgBox(n *treeNode, pt float64, align string) error {
	accent := c.ctx.DefaultAccent()
	f, ink := treeFill(accent, 12000, 88000), "dk1"
	if n.root() {
		f, ink = visualRaw(accent), readableTextOn(c.ctx, fillTone{Color: accent}, "lt1")
	}
	paras := orgText(n, pt, ink)
	for i := range paras {
		paras[i].Align = align
	}
	raw := textBox{Paragraphs: paras, Align: align, VerticalAlign: "ctr"}.withInsets(treeInsetPt).json()
	return c.treeBox(n.x, n.y, n.w, n.h, f, nil, raw)
}

// orgNameWraps refuses a type size above the body step at which a name needs
// more than two lines: the next size down reads better than a name broken into
// a column of fragments.
func (c *consultingCanvas) orgNameWraps(n *treeNode, pt, w float64) error {
	if pt <= scaleBodyPt {
		return nil
	}
	raw := textBox{Paragraphs: []textPara{{Content: n.label, Size: pt, Bold: true}}}.json()
	if shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*treeInsetPt) > 2.6*pt {
		return c.refusePath("", fmt.Sprintf("name %q breaks into more than two lines at %.0fpt", n.label, pt))
	}
	return nil
}

func (c *consultingCanvas) orgNeed(n *treeNode, pt, w float64) float64 {
	raw := textBox{Paragraphs: orgText(n, pt, "dk1")}.withInsets(treeInsetPt).json()
	return shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*treeInsetPt) + 2*treeInsetPt
}

// drawOrgTiers draws a tree top-down: one row per level, every leaf in its own
// slot, each parent centred over its reports and joined to them by a bus.
func drawOrgTiers(c *consultingCanvas, ns []treeNode, pt float64) error {
	D := treeDepth(ns)
	rows, L := treeLeafRows(ns)
	slotW := (c.w + orgSiblingGapPt) / float64(L)
	boxW := math.Min(orgBoxMaxW, slotW-orgSiblingGapPt)
	if boxW < 60 {
		return c.refuse(fmt.Sprintf("%d reports in one tier leave %.0fpt per box; group them under a middle body", L, boxW))
	}
	// A body over several reports stands as wide as they do, up to the cap.
	under := make([]int, len(ns))
	var count func(i int) int
	count = func(i int) int {
		if len(ns[i].kids) == 0 {
			under[i] = 1
			return 1
		}
		for _, k := range ns[i].kids {
			under[i] += count(k)
		}
		return under[i]
	}
	for i := range ns {
		if ns[i].root() {
			count(i)
		}
	}
	need, worst := 0.0, 0
	for i := range ns {
		ns[i].w = math.Min(orgBoxMaxW, math.Max(boxW, float64(under[i])*slotW-orgSiblingGapPt))
		if err := c.orgNameWraps(&ns[i], pt, ns[i].w); err != nil {
			return err
		}
		if h := c.orgNeed(&ns[i], pt, ns[i].w); h > need {
			need, worst = h, i
		}
	}
	room := (c.h - float64(D-1)*orgMinLinkPt) / float64(D)
	if need > room {
		return c.refusePath(fmt.Sprintf(".nodes[%d]", worst), fmt.Sprintf("node %q needs %.0fpt at %.0fpt type in a %.0fpt-wide box but each of the %d levels holds %.0fpt; shorten it or draw fewer reports per tier", ns[worst].label, need, pt, boxW, D, room))
	}
	boxH := math.Min(room, math.Max(need+16, 0.7*room))
	link := 0.0
	if D > 1 {
		link = math.Min((c.h-float64(D)*boxH)/float64(D-1), 56)
	}
	y0 := (c.h - (float64(D)*boxH + float64(D-1)*link)) / 2
	// Leaves take consecutive slots, centred on the frame; parents sit over
	// their reports.
	x0 := (c.w - (float64(L)*slotW - orgSiblingGapPt)) / 2
	var place func(i int)
	place = func(i int) {
		n := &ns[i]
		n.h, n.y = boxH, y0+float64(n.depth)*(boxH+link)
		if len(n.kids) == 0 {
			n.x = x0 + float64(rows[i])*slotW + (slotW-orgSiblingGapPt-boxW)/2
			return
		}
		for _, k := range n.kids {
			place(k)
		}
		first, lastK := &ns[n.kids[0]], &ns[n.kids[len(n.kids)-1]]
		n.x = (first.x+first.w/2+lastK.x+lastK.w/2)/2 - n.w/2
	}
	for i := range ns {
		if ns[i].root() {
			place(i)
		}
	}
	// Reports of one parent are drawn in list order; roots follow the same
	// rule, so a second root simply opens its own slots.
	for i := range ns {
		if err := orgRulesFor(c, ns, i); err != nil {
			return err
		}
	}
	for i := range ns {
		if err := c.orgBox(&ns[i], pt, "ctr"); err != nil {
			return err
		}
	}
	return nil
}

// orgRulesFor draws the bus joining a node to its reports.
func orgRulesFor(c *consultingCanvas, ns []treeNode, i int) error {
	n := &ns[i]
	if len(n.kids) == 0 {
		return nil
	}
	pcx := n.x + n.w/2
	pb := n.y + n.h
	mid := pb + (ns[n.kids[0]].y-pb)/2
	if err := treeRule(c, pcx-treeRuleWeight/2, pb, treeRuleWeight, mid-pb+treeRuleWeight/2); err != nil {
		return err
	}
	left, right := pcx, pcx
	for _, k := range n.kids {
		kcx := ns[k].x + ns[k].w/2
		left, right = math.Min(left, kcx), math.Max(right, kcx)
		if err := treeRule(c, kcx-treeRuleWeight/2, mid-treeRuleWeight/2, treeRuleWeight, ns[k].y-mid+treeRuleWeight/2); err != nil {
			return err
		}
	}
	if right > left {
		return treeRule(c, left-treeRuleWeight/2, mid-treeRuleWeight/2, right-left+treeRuleWeight, treeRuleWeight)
	}
	return nil
}

// drawOrgChain draws a single line of descent as a staircase that runs down
// the slide width, so a five-level governance chain is not a thin column.
func drawOrgChain(c *consultingCanvas, ns []treeNode, pt float64) error {
	D := len(ns)
	order := make([]int, 0, D)
	for i := range ns {
		if ns[i].root() {
			order = append(order, i)
		}
	}
	for len(order) < D {
		order = append(order, ns[order[len(order)-1]].kids[0])
	}
	boxW := math.Min(math.Max(c.w*0.55, 240), c.w-float64(D-1)*34)
	if boxW < 160 {
		return c.refuse("a chain this long leaves no readable box width")
	}
	need, worst := 0.0, 0
	for _, i := range order {
		if h := c.orgNeed(&ns[i], pt, boxW); h > need {
			need, worst = h, i
		}
	}
	room := (c.h - float64(D-1)*orgMinLinkPt) / float64(D)
	if need > room {
		return c.refusePath(fmt.Sprintf(".nodes[%d]", worst), fmt.Sprintf("node %q needs %.0fpt at %.0fpt type but each of the %d levels holds %.0fpt; shorten it", ns[worst].label, need, pt, D, room))
	}
	boxH := math.Min(room, math.Max(need+16, 64))
	link := math.Min((c.h-float64(D)*boxH)/float64(D-1), 30)
	y0 := (c.h - (float64(D)*boxH + float64(D-1)*link)) / 2
	step := (c.w - boxW) / float64(D-1)
	for pos, i := range order {
		n := &ns[i]
		n.w, n.h = boxW, boxH
		n.x, n.y = float64(pos)*step, y0+float64(pos)*(boxH+link)
	}
	for pos := 0; pos+1 < D; pos++ {
		p, k := &ns[order[pos]], &ns[order[pos+1]]
		sx := p.x + 18
		if err := treeRule(c, sx-treeRuleWeight/2, p.y+p.h, treeRuleWeight, k.y+k.h/2-(p.y+p.h)+treeRuleWeight/2); err != nil {
			return err
		}
		if err := treeRule(c, sx, k.y+k.h/2-treeRuleWeight/2, k.x-sx, treeRuleWeight); err != nil {
			return err
		}
	}
	for _, i := range order {
		if err := c.orgBox(&ns[i], pt, "l"); err != nil {
			return err
		}
	}
	return nil
}

func orgChartExemplar() map[string]any {
	node := func(id, name, title, parent string) any {
		n := map[string]any{"id": id, "name": name, "title": title}
		if parent != "" {
			n["parent"] = parent
		}
		return n
	}
	return map[string]any{"nodes": []any{
		node("steer", "Steering group", "Decision owner", ""),
		node("platform", "Platform lead", "Architecture", "steer"),
		node("data", "Data lead", "Migration", "steer"),
		node("risk", "Risk lead", "Controls", "steer"),
		node("change", "Change lead", "Adoption", "steer"),
		node("cloud", "Cloud team", "Environments", "platform"),
		node("integration", "Integration team", "Interfaces", "platform"),
		node("quality", "Data quality team", "Reconciliation", "data"),
	}}
}
