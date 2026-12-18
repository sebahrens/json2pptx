package patterns

import "testing"

// go-slide-creator-byh7s: the patterns that pin their peer text compact take
// their growth ceiling from the deck's type scale (ExpandContext.TypeScale).

func TestPhaseRoadmapDescriptionCeilingFollowsTypeScale(t *testing.T) {
	p, _ := Default().Get("phase-roadmap")
	vals := validPhaseRoadmapValues()
	for i := range vals.Phases {
		vals.Phases[i].Description = "Appoint owners and agree the design."
	}
	if len(vals.Phases) > phaseRoadmapLeadMaxCount {
		vals.Phases = vals.Phases[:phaseRoadmapLeadMaxCount]
	}
	size := func(mode string) float64 {
		ctx := fillCtx(5000000)
		ctx.TypeScale = mode
		grid := mustExpand(t, p, ctx, vals, nil)
		// The description is the smallest paragraph of a panel (the date
		// range above it is bold at its own size).
		best := 0.0
		for _, c := range grid.Rows[1].Cells {
			if c != nil && c.Shape != nil {
				for _, s := range paragraphSizesOf(t, c.Shape.Text) {
					if best == 0 || s < best {
						best = s
					}
				}
			}
		}
		return best
	}
	compact, comfortable, presentation := size("compact"), size("comfortable"), size("presentation")
	// A short roadmap reaches the lead step under comfortable as under
	// presentation (go-slide-creator-m273o); only compact keeps the ladder.
	if compact >= comfortable || comfortable > presentation {
		t.Errorf("panel text compact %v, comfortable %v, presentation %v: want compact below the grown steps", compact, comfortable, presentation)
	}
	if presentation != scaleLeadPt {
		t.Errorf("presentation panel text = %vpt, want %vpt", presentation, scaleLeadPt)
	}
}

func TestTableHighlightBodyCeilingFollowsTypeScale(t *testing.T) {
	p := tableHighlightPattern(t)
	v := p.(Exemplar).ExemplarValues().(*TableHighlightValues)
	nameSize := func(mode string, h int64) float64 {
		ctx := fillCtx(h)
		ctx.TypeScale = mode
		grid := mustExpand(t, p, ctx, v, nil)
		// Row 2 is the first option row: its first cell is the option name.
		return cellText(t, grid.Rows[2].Cells[0].Shape.Text).Paragraphs[0].Size
	}
	if got := nameSize("compact", 6000000); got != scaleBodyPt {
		t.Errorf("compact option name = %vpt, want %vpt", got, scaleBodyPt)
	}
	if got := nameSize("comfortable", 4700000); got != scaleSubheadPt {
		t.Errorf("comfortable option name = %vpt, want %vpt", got, scaleSubheadPt)
	}
	if got := nameSize("presentation", 6000000); got != scaleLeadPt {
		t.Errorf("presentation option name = %vpt, want %vpt", got, scaleLeadPt)
	}
	// A table that does not fit the larger step keeps the default.
	if got := nameSize("comfortable", 3500000); got != scaleBodyPt {
		t.Errorf("tight comfortable option name = %vpt, want %vpt", got, scaleBodyPt)
	}
}

func TestWaterfallBridgeTextCeilingFollowsTypeScale(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	v := &WaterfallBridgeValues{Unit: "EUR m", Columns: []WaterfallBridgeColumn{
		{Label: "FY25", Value: 210, Type: "total"},
		{Label: "Volume", Value: 35, Type: "delta"},
		{Label: "Price", Value: -12, Type: "delta"},
		{Label: "FY26", Value: 233, Type: "total"},
	}}
	labelSize := func(mode string, v *WaterfallBridgeValues) float64 {
		ctx := fillCtx(6000000)
		ctx.TypeScale = mode
		grid := mustExpand(t, p, ctx, v, nil)
		// The label band is the last row (a long unit adds a scale note above the bars).
		return cellText(t, grid.Rows[len(grid.Rows)-1].Cells[0].Shape.Text).Paragraphs[0].Size
	}
	if got := labelSize("compact", v); got != sizeDenseCaptionPt {
		t.Errorf("compact label = %vpt, want the measured %vpt", got, sizeDenseCaptionPt)
	}
	if got := labelSize("comfortable", v); got != scaleLeadPt {
		t.Errorf("comfortable label = %vpt, want %vpt (a wide slide takes the lead step)", got, scaleLeadPt)
	}
	if got := labelSize("presentation", v); got != scaleLeadPt {
		t.Errorf("presentation label = %vpt, want %vpt", got, scaleLeadPt)
	}
	// A label that wraps past two lines at the larger step holds the bridge
	// at the default.
	long := *v
	long.Columns = append([]WaterfallBridgeColumn(nil), v.Columns...)
	long.Columns[1].Label = "Volume and mix effects of the new contracts in the second half of the year"
	if got := labelSize("comfortable", &long); got != sizeDenseCaptionPt {
		t.Errorf("long label = %vpt, want the default %vpt", got, sizeDenseCaptionPt)
	}
}

func TestArchStackComponentSizesFollowTypeScale(t *testing.T) {
	pat := &archStack{}
	vals := pat.ExemplarValues().(*ArchStackValues)
	at := func(mode string) (float64, float64) {
		ctx := themeCtx()
		ctx.TypeScale = mode
		lay := layoutArchStackComponents(ctx, vals, &ArchStackOverrides{})
		return lay.headerSize, lay.bodySize
	}
	if h, b := at("compact"); h != scaleSubheadPt || b != scaleDenseBodyPt {
		t.Errorf("compact = %v / %v, want the standard %v / %v", h, b, scaleSubheadPt, scaleDenseBodyPt)
	}
	if h, b := at("comfortable"); h != scaleLeadPt || b != scaleSubheadPt {
		t.Errorf("comfortable = %v / %v, want 18 / 14 on a wide slide: the heading keeps a step above its body", h, b)
	}
	if h, b := at("presentation"); h < scaleLeadPt || b < scaleSubheadPt || h < b+4 {
		t.Errorf("presentation = %v / %v, want a heading at least 4pt above a body of at least 14", h, b)
	}
}

// go-slide-creator-yuw4b: the raci table's row may take the frame the legend
// leaves, so the generator's table grow (generator.TableGrowCeiling) can spend
// it on type and row pitch under the deck's type scale; compact keeps the
// written height.
func TestRaciTableRowTakesTheFrameUnlessCompact(t *testing.T) {
	p, _ := Default().Get("raci-matrix")
	rowFor := func(mode string) (lo, hi float64) {
		ctx := fillCtx(4300000)
		ctx.TypeScale = mode
		values := p.(interface{ ExemplarValues() any }).ExemplarValues().(*map[string]any)
		grid, err := p.Expand(ctx, values, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return grid.Rows[0].MinHeight, grid.Rows[0].MaxHeight
	}
	if lo, hi := rowFor("compact"); lo != hi {
		t.Errorf("compact table row %v..%v, want the written height", lo, hi)
	}
	lo, hi := rowFor("comfortable")
	_, areaH := sizingAreaPt(fillCtx(4300000))
	if hi <= lo || hi > areaH {
		t.Errorf("comfortable table row %v..%v, want room to grow inside the %vpt frame", lo, hi, areaH)
	}
}
