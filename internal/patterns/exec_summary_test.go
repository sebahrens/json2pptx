package patterns

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func TestExecSummaryFivePointSupportBudget(t *testing.T) {
	p := &execSummary{}
	v := &ExecSummaryValues{BottomLine: "Act now"}
	for i := 0; i < 5; i++ {
		v.Points = append(v.Points, ExecSummaryPoint{Lead: "Conclusion", Support: strings.Repeat("S", 200)})
	}
	got := p.PostExpandWarnings(ExpandContext{}, v, nil)
	if len(got) != 1 || !strings.Contains(got[0], "points.support") || !strings.Contains(got[0], "about 60") {
		t.Fatalf("dense support warning: %v", got)
	}
	for i := range v.Points {
		v.Points[i].Support = strings.Repeat("S", 60)
	}
	if got := p.PostExpandWarnings(ExpandContext{}, v, nil); len(got) != 0 {
		t.Fatalf("measured dense target should fit: %v", got)
	}
	v.Points[0].Support = strings.Repeat("S", 200)
	v.Points[1].Support = "Brief"
	v.Points[2].Support = "Brief"
	v.Points[3].Support = "Brief"
	if got := p.PostExpandWarnings(ExpandContext{}, v, nil); len(got) != 0 {
		t.Fatalf("one long support with short neighbors should fit: %v", got)
	}
	// Five points hold about 60 support characters with or without a bottom
	// line.
	v.BottomLine = ""
	for i := range v.Points {
		v.Points[i].Support = strings.Repeat("S", 61)
	}
	if got := p.PostExpandWarnings(ExpandContext{}, v, nil); len(got) != 1 || !strings.Contains(got[0], "about 60") {
		t.Fatalf("five points without bottom line: %v", got)
	}
	v.Points = v.Points[:4]
	for i := range v.Points {
		v.Points[i].Support = strings.Repeat("S", 128)
	}
	if got := p.PostExpandWarnings(ExpandContext{}, v, nil); len(got) != 0 {
		t.Fatalf("four points without bottom line should fit their measured target: %v", got)
	}
	v.Points[0].Support += "S"
	if got := p.PostExpandWarnings(ExpandContext{}, v, nil); len(got) != 1 || !strings.Contains(got[0], "about 128") {
		t.Fatalf("four points over the measured target: %v", got)
	}
	v.Points = v.Points[:3]
	for i := range v.Points {
		v.Points[i].Support = strings.Repeat("S", 200)
	}
	if got := p.PostExpandWarnings(ExpandContext{}, v, nil); len(got) != 0 {
		t.Fatalf("three points without bottom line keep schema maxima: %v", got)
	}
	if got := p.PostExpandWarnings(ExpandContext{}, nil, nil); got != nil {
		t.Fatalf("nil values: %v", got)
	}
}

// fullThemeCtx returns an expand context with a midnight-blue-like theme so
// contrast-aware colour choices resolve deterministically.
func execSummaryPattern(t *testing.T) Pattern {
	t.Helper()
	p, ok := Default().Get("exec-summary")
	if !ok {
		t.Fatal("exec-summary not registered")
	}
	return p
}

func execPoints(n int) []ExecSummaryPoint {
	pts := make([]ExecSummaryPoint, n)
	for i := range pts {
		pts[i] = ExecSummaryPoint{Lead: "Lead statement number " + string(rune('A'+i)), Support: "Short supporting evidence sentence."}
	}
	return pts
}

// cellText returns the concatenated paragraph content of a shape cell.
func cellText(t *testing.T, raw json.RawMessage) textBox {
	t.Helper()
	var txt textBox
	if err := json.Unmarshal(raw, &txt); err != nil {
		t.Fatalf("unmarshal cell text: %v", err)
	}
	return txt
}

// TestExecSummary_Metadata keeps what is specific to exec-summary; the
// registry-wide metadata checks live in TestPatternContract.
func TestExecSummary_Metadata(t *testing.T) {
	p := execSummaryPattern(t)
	if !strings.Contains(p.UseWhen(), "scqa-summary") {
		t.Errorf("UseWhen should contrast with scqa-summary: %q", p.UseWhen())
	}
	if tax := p.Taxonomy(); tax.Category != "narrative" {
		t.Errorf("taxonomy category = %q, want narrative", tax.Category)
	}
}

func TestExecSummary_Validate(t *testing.T) {
	p := execSummaryPattern(t)
	for _, n := range []int{3, 4, 5} {
		if err := p.Validate(&ExecSummaryValues{Points: execPoints(n)}, nil, nil); err != nil {
			t.Errorf("n=%d: unexpected error: %v", n, err)
		}
	}

	cases := []struct {
		name    string
		vals    *ExecSummaryValues
		ovr     *ExecSummaryOverrides
		cellOvr map[int]any
		want    string
	}{
		{name: "too few", vals: &ExecSummaryValues{Points: execPoints(2)}, want: "pull-quote"},
		{name: "too many", vals: &ExecSummaryValues{Points: execPoints(6)}, want: "points"},
		{name: "blank lead", vals: &ExecSummaryValues{Points: append(execPoints(2), ExecSummaryPoint{Lead: "  "})}, want: "points[2].lead"},
		{name: "lead too long", vals: &ExecSummaryValues{Points: append(execPoints(2), ExecSummaryPoint{Lead: strings.Repeat("x", execSummaryLeadMax+1)})}, want: "points[2].lead"},
		{name: "support too long", vals: &ExecSummaryValues{Points: append(execPoints(2), ExecSummaryPoint{Lead: "ok", Support: strings.Repeat("x", execSummarySupportMax+1)})}, want: "points[2].support"},
		{name: "bottom line too long", vals: &ExecSummaryValues{Points: execPoints(3), BottomLine: strings.Repeat("x", execSummaryBottomLineMax+1)}, want: "bottom_line"},
		{name: "bad accent mode", vals: &ExecSummaryValues{Points: execPoints(3)}, ovr: &ExecSummaryOverrides{TextOverrides: TextOverrides{CellAccentMode: "rainbow"}}, want: "cell_accent_mode"},
		{name: "cell override out of range", vals: &ExecSummaryValues{Points: execPoints(3)}, cellOvr: map[int]any{3: &CellOverride{AccentBar: true}}, want: "cell_overrides"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ovr any
			if tc.ovr != nil {
				ovr = tc.ovr
			}
			err := p.Validate(tc.vals, ovr, tc.cellOvr)
			assertValidateResult(t, err, false, tc.want)
		})
	}
}

func TestExecSummary_ExpandStructure(t *testing.T) {
	p := execSummaryPattern(t)
	vals := p.(Exemplar).ExemplarValues().(*ExecSummaryValues)
	grid := mustExpand(t, p, themeCtx(), vals, nil)
	// 4 point rows + 3 rules between them + the bottom-line takeaway band.
	if got := len(grid.Rows); got != 8 {
		t.Fatalf("rows = %d, want 8", got)
	}
	if got := len(grid.Rows[0].Cells); got != 3 {
		t.Errorf("point row cells = %d, want 3 (number, lead, support)", got)
	}
	if grid.Rows[1].Cells[0].ColSpan != 3 {
		t.Errorf("rule row should span all columns, got col_span %d", grid.Rows[1].Cells[0].ColSpan)
	}
	num := cellText(t, grid.Rows[0].Cells[0].Shape.Text)
	if num.Paragraphs[0].Content != "1" || !num.Paragraphs[0].Bold {
		t.Errorf("number cell = %+v, want bold \"1\"", num.Paragraphs[0])
	}
	lead := cellText(t, grid.Rows[0].Cells[1].Shape.Text)
	if !lead.Paragraphs[0].Bold || lead.Paragraphs[0].Size < 12 {
		t.Errorf("lead paragraph must be bold and >= 12pt: %+v", lead.Paragraphs[0])
	}
	support := cellText(t, grid.Rows[0].Cells[2].Shape.Text)
	if support.Paragraphs[0].Size < 12 {
		t.Errorf("support text below 12pt: %v", support.Paragraphs[0].Size)
	}
	// The ask is the shared takeaway band (go-slide-creator-7b5o6): no closing
	// rule, no chevron "BOTTOM LINE" flag, no tinted box — a flush accent bar
	// beside the statement in bold dk1.
	bottom := grid.Rows[7].Cells[0]
	if bottom.ColSpan != 3 || bottom.Grid == nil {
		t.Fatalf("bottom line should be a takeaway sub-grid spanning all columns, got %+v", bottom)
	}
	band := bottom.Grid.Rows[len(bottom.Grid.Rows)-1]
	// The bottom line is a prominent band (go-slide-creator-8n3ai): the accent
	// bar, a 5% tint behind the text, bold dk1 at 16pt or more.
	if len(band.Cells) != 2 || band.Cells[1].Shape == nil || string(band.Cells[1].Shape.Fill) == `"none"` {
		t.Fatalf("bottom line cells = %+v, want an accent bar and a tinted text cell", band.Cells)
	}
	var bottomText textBox
	if err := json.Unmarshal(band.Cells[1].Shape.Text, &bottomText); err != nil {
		t.Fatal(err)
	}
	if bp := bottomText.Paragraphs[0]; bp.Content != vals.BottomLine || !bp.Bold || bp.Size < 16 {
		t.Errorf("bottom line paragraph = %+v, want %q bold at 16pt or more", bp, vals.BottomLine)
	}
	// takeaway_emphasis "band": one filled cell of this grid spanning every
	// column (go-slide-creator-3a1rm).
	filled := mustExpand(t, p, themeCtx(), vals, &ExecSummaryOverrides{TakeawayEmphasis: TakeawayEmphasisBand})
	assertTakeawayFilledBand(t, themeCtx(), filled.Rows[len(filled.Rows)-1].Cells[0], vals.BottomLine)
}

func TestExecSummary_ContentSizedHeight(t *testing.T) {
	p := execSummaryPattern(t)
	short := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "Demand is recovering", Support: "Orders up 12%."},
		{Lead: "Supply is the constraint", Support: "Plants above 95%."},
		{Lead: "Add a third shift", Support: "Costs $3M."},
	}}
	grid := mustExpand(t, p, themeCtx(), short, nil)
	// Every row is capped in points (min == max) so the resolver keeps the
	// content-sized block and centres it instead of stretching the rows.
	_, areaH := sizingAreaPt(themeCtx())
	sum := 0.0
	for i, r := range grid.Rows {
		if r.MaxHeight <= 0 || r.MinHeight != r.MaxHeight || r.Height != 0 {
			t.Fatalf("row %d should be point-capped, got %+v", i, r)
		}
		sum += r.MaxHeight
	}
	if sum >= areaH*0.9 {
		t.Errorf("short summary should not fill the content area: rows sum to %.0fpt of %.0fpt", sum, areaH)
	}
	if grid.Bounds != nil {
		t.Errorf("content-sized rows need no bounds cap, got %+v", grid.Bounds)
	}
}

func TestExecSummary_DenseContentStepsDownTypeScale(t *testing.T) {
	p := execSummaryPattern(t)
	long := strings.Repeat("Evidence sentence with several words. ", 6)[:195]
	dense := &ExecSummaryValues{Points: []ExecSummaryPoint{}}
	for i := 0; i < 4; i++ {
		dense.Points = append(dense.Points, ExecSummaryPoint{Lead: strings.Repeat("Lead words ", 8)[:85], Support: long})
	}
	grid := mustExpand(t, p, themeCtx(), dense, nil)
	lead := cellText(t, grid.Rows[0].Cells[1].Shape.Text).Paragraphs[0]
	if lead.Size >= 17 {
		t.Errorf("dense content should step the lead size below the 17pt default, got %v", lead.Size)
	}
	support := cellText(t, grid.Rows[0].Cells[2].Shape.Text).Paragraphs[0]
	if support.Size < 12 {
		t.Errorf("step-down must not go below 12pt, got %v", support.Size)
	}

	// Explicit sizes pin the scale.
	pinned, _ := p.Expand(themeCtx(), dense, &ExecSummaryOverrides{TextOverrides: TextOverrides{HeaderSize: 20, BodySize: 15}}, nil)
	if got := cellText(t, pinned.Rows[0].Cells[1].Shape.Text).Paragraphs[0].Size; got != 20 {
		t.Errorf("header_size override should pin lead size, got %v", got)
	}
}

func TestExecSummary_OverridesAndAccentModes(t *testing.T) {
	p := execSummaryPattern(t)
	vals := &ExecSummaryValues{Points: execPoints(4)}
	no := false
	grid := mustExpand(t, p, themeCtx(), vals, &ExecSummaryOverrides{Numbered: &no})
	if got := len(grid.Rows[0].Cells); got != 2 {
		t.Errorf("numbered=false should drop the number column, got %d cells", got)
	}

	for _, base := range []string{"accent1", "accent3"} {
		for _, mode := range []string{"uniform", "alternate", "progressive"} {
			ovr := &ExecSummaryOverrides{TextOverrides: TextOverrides{Accent: base, CellAccentMode: mode}}
			g := mustExpand(t, p, ExpandContext{}, vals, ovr)
			for i := 0; i < 3; i++ {
				row := g.Rows[i*2] // rules sit between point rows
				got := cellText(t, row.Cells[0].Shape.Text).Paragraphs[0].Color
				if want := ResolveCellAccent(base, i, mode); got != want {
					t.Errorf("%s/%s point %d number colour = %s, want %s", base, mode, i, got, want)
				}
			}
		}
	}

	g, _ := p.Expand(themeCtx(), vals, nil, map[int]any{1: &CellOverride{AccentBar: true}})
	if g.Rows[2].Cells[1].AccentBar == nil {
		t.Error("cell_overrides accent_bar should decorate the lead cell of point 1")
	}
}

func TestExecSummary_LowContrastAccentFallsBackToDark(t *testing.T) {
	ctx := themeCtx()
	for i := range ctx.Theme.Colors {
		if ctx.Theme.Colors[i].Name == "accent6" {
			ctx.Theme.Colors[i].RGB = "#F5F5F0"
		}
	}
	p := execSummaryPattern(t)
	g := mustExpand(t, p, ctx, &ExecSummaryValues{Points: execPoints(3)}, &ExecSummaryOverrides{TextOverrides: TextOverrides{Accent: "accent6"}})
	if got := cellText(t, g.Rows[0].Cells[0].Shape.Text).Paragraphs[0].Color; got != "dk1" {
		t.Errorf("near-white accent numbers should fall back to dk1, got %s", got)
	}
}

func TestExecSummary_Recommend(t *testing.T) {
	assertTopRecommended(t, []topCase{
		{"key messages for the board", &ContentHints{ItemCount: 4}, "exec-summary"},
		// SCQA must stay on scqa-summary.
		{"SCQA executive summary", nil, "scqa-summary"},
	})
}

// A short summary declares its point rows elastic (grow, capped at
// contentStretchMax x their need) and the grid shares the slack up to the
// minimum fill; the expander precomputes no stretched heights.
func TestExecSummary_PointRowsAreElastic(t *testing.T) {
	p := execSummaryPattern(t)
	short := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "Demand is recovering", Support: "Orders up 12%."},
		{Lead: "Supply is the constraint", Support: "Plants above 95%."},
		{Lead: "Add a third shift", Support: "Costs $3M."},
	}}
	grid := mustExpand(t, p, themeCtx(), short, nil)
	if grid.GrowFill != 0 && grid.GrowFill != execSummaryMinFillPct/100 {
		t.Fatalf("grow_fill = %v, want %v or 0 (rows pinned at their cap)", grid.GrowFill, execSummaryMinFillPct/100)
	}
	elastic := 0
	for i, r := range grid.Rows {
		if r.Grow > 0 {
			elastic++
			if r.GrowMax != math.Round(r.MaxHeight*contentStretchMax*10)/10 {
				t.Errorf("row %d grow_max = %v, want %vx its %v need", i, r.GrowMax, contentStretchMax, r.MaxHeight)
			}
		}
	}
	if grid.GrowFill != 0 && elastic != len(short.Points) {
		t.Errorf("%d elastic rows, want one per point (%d)", elastic, len(short.Points))
	}
}

// When the rows at their cap still leave the summary short, the row gap
// opens and the rows are pinned at that cap (the gap takes only what the rows
// could not), so grow cannot double-count the same slack.
func TestExecSummary_OpenGapPinsRowsAtTheirCap(t *testing.T) {
	ctx := themeCtx()
	_, areaH := sizingAreaPt(ctx)
	rows := []jsonschema.GridRowInput{{MinHeight: 20, MaxHeight: 20, Grow: 1, GrowMax: 32}, {MinHeight: 1, MaxHeight: 1}, {MinHeight: 20, MaxHeight: 20, Grow: 1, GrowMax: 32}}
	grid := &jsonschema.ShapeGridInput{Rows: rows, RowGap: 6, GrowFill: 0.72}
	gap := execSummaryOpenGap(ctx, grid)
	if gap <= 6 || gap > 6*execSummaryMaxGapScale {
		t.Fatalf("gap = %v, want opened within (6, %v]", gap, 6*execSummaryMaxGapScale)
	}
	if grid.GrowFill != 0 || rows[0].Grow != 0 || rows[0].MinHeight != 32 || rows[0].MaxHeight != 32 || rows[1].MaxHeight != 1 {
		t.Errorf("rows must be pinned at their cap once the gap opens: %+v fill=%v", rows, grid.GrowFill)
	}
	want := areaH * execSummaryMinFillPct / 100
	if got := 32 + 1 + 32 + 2*gap; gap < 6*execSummaryMaxGapScale && math.Abs(got-want) > 0.3 {
		t.Errorf("block = %.1fpt, want the minimum fill %.1fpt", got, want)
	}

	// Rows with room left to grow take the slack first: the gap stays.
	roomy := &jsonschema.ShapeGridInput{RowGap: 6, GrowFill: 0.72, Rows: []jsonschema.GridRowInput{
		{MinHeight: 20, MaxHeight: 20, Grow: 1, GrowMax: areaH}, {MinHeight: 20, MaxHeight: 20, Grow: 1, GrowMax: areaH}}}
	if g := execSummaryOpenGap(ctx, roomy); g != 6 || roomy.GrowFill != 0.72 || roomy.Rows[0].Grow != 1 {
		t.Errorf("rows that can still grow must keep the slack: gap=%v %+v", g, roomy.Rows[0])
	}
}

// Four two-line points on a wide frame keep the 18pt lead once the rows sit
// closer: the air (row gap, then row padding) gives way before the type does
// (go-slide-creator-jbugk). At the uniform margin they needed 397pt of 349.
func TestExecSummaryWideFourPointsKeepTheLeadStepWhenRowsTighten(t *testing.T) {
	raw := `{"points":[{"lead":"The cost base is 12% above peers","support":"Run costs per transaction exceed the peer median in five of six categories."},{"lead":"Two quick wins release EUR 3.2M","support":"Rightsizing and storage tiering need no new team and pay back inside a year."},{"lead":"FinOps holds the saving","support":"Commitments and tagging hold the run rate down after the clean-up fades."},{"lead":"Re-platforming is not yet justified","support":"The EUR 6M investment returns after 24 months and carries high delivery risk."}],"bottom_line":"Approve the clean-up now and decide on the programme in Q3."}`
	p, _ := Default().Get("exec-summary")
	v := p.NewValues()
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		t.Fatal(err)
	}
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 10119600, Height: 4437062}, SlideWidth: 12192000, SlideHeight: 6858000}
	_, lay := layoutExecSummary(ctx, v.(*ExecSummaryValues), &ExecSummaryOverrides{})
	if lay.leadSize < scaleLeadPt {
		t.Errorf("lead set at %vpt, want at least %vpt", lay.leadSize, scaleLeadPt)
	}
}
