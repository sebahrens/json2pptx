package patterns

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestConsultingNativeListContractsAndFit(t *testing.T) {
	for _, name := range []string{"checklist", "prose-2col", "ipo-flow", "three-horizons", "sources-list", "timeline-vertical", "spectrum", "issue-tree", "decision-tree", "progress-list"} {
		t.Run(name, func(t *testing.T) {
			p, ok := Default().Get(name)
			if !ok {
				t.Fatal("pattern missing")
			}
			raw, _ := json.Marshal(p.(interface{ ExemplarValues() any }).ExemplarValues())
			values := p.NewValues()
			if err := json.Unmarshal(raw, values); err != nil {
				t.Fatal(err)
			}
			if err := p.Validate(values, nil, nil); err != nil {
				t.Fatal(err)
			}
			grid := mustExpand(t, p, ExpandContext{}, values, nil)
			if len(grid.Rows) != 1 || len(grid.Rows[0].Cells[0].Layers) == 0 {
				t.Fatal("no native layers")
			}
			for _, layer := range grid.Rows[0].Cells[0].Layers {
				if layer.Frame.X < 0 || layer.Frame.Y < 0 || layer.Frame.X+layer.Frame.W > 1.00001 || layer.Frame.Y+layer.Frame.H > 1.00001 {
					t.Fatalf("out of bounds layer: %+v", layer)
				}
			}
			m := values.(*map[string]any)
			(*m)["unknown"] = true
			if err := p.Validate(values, nil, nil); err == nil {
				t.Fatal("unknown field accepted")
			}
		})
	}
}
func TestConsultingNativeRefusesMeasuredOverflow(t *testing.T) {
	p, _ := Default().Get("prose-2col")
	values := p.NewValues()
	_ = json.Unmarshal([]byte(`{"columns":[{"paragraphs":["`+strings.Repeat("Long evidence paragraph with supporting detail. ", 14)+`"]},{"paragraphs":["Other conclusion."]}]}`), values)
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 4000000, Height: 1000000}}
	if _, err := p.Expand(ctx, values, nil, nil); err == nil || !strings.Contains(err.Error(), "split") {
		t.Fatalf("expected actionable refusal, got %v", err)
	}
}

// Sparse prose in a presentation-scale deck sets at body size (18pt), not the
// 14pt step that left the lower half of the page empty (go-slide-creator-oqo1s).
// This proves the type step only: two sentences still cover about a fifth of the
// slide at 18pt and are reported as underused, which
// TestProse2ColPresentationScaleOutcome (cmd/json2pptx) holds (go-slide-creator-iw8fg).
func TestProse2ColSparseContentReachesBodySize(t *testing.T) {
	p, _ := Default().Get("prose-2col")
	values := p.NewValues()
	_ = json.Unmarshal([]byte(`{"columns":[{"heading":"What changed","paragraphs":["Demand has shifted toward managed services."]},{"heading":"What follows","paragraphs":["Build delivery capacity before adding new markets."]}]}`), values)
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 9000000, Height: 4300000}, TypeScale: "presentation"}
	grid := mustExpand(t, p, ctx, values, nil)
	b, _ := json.Marshal(grid)
	if !strings.Contains(string(b), `"size":18`) || strings.Contains(string(b), `"size":14`) {
		t.Fatalf("sparse prose not set at 18pt: %s", b)
	}
}

// Inline **bold** is markup on every text surface, prose_2col included: the
// marked span is bold and no asterisk is printed, a bold span followed by a
// footnote star keeps the star (REPROTEXT, r6, r14).
func TestProse2ColParsesInlineBold(t *testing.T) {
	p, _ := Default().Get("prose-2col")
	values := p.NewValues()
	_ = json.Unmarshal([]byte(`{"columns":[{"paragraphs":["**Lead one.** Plain tail ~1.1x*"]},{"paragraphs":["Ends bold **ONEBOLD*** here"]}]}`), values)
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 9000000, Height: 4300000}}
	grid := mustExpand(t, p, ctx, values, nil)
	b, _ := json.Marshal(grid)
	got := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(b))
	for _, bad := range []string{"**", "ONEBOLD***"} {
		if strings.Contains(got, bad) {
			t.Fatalf("literal %q survives in prose text: %s", bad, got)
		}
	}
	if !strings.Contains(got, "<b>Lead one.</b>") || !strings.Contains(got, "<b>ONEBOLD</b>*") {
		t.Fatalf("bold spans not marked up: %s", got)
	}
	if !strings.Contains(got, "~1.1x*") {
		t.Fatalf("lone footnote star was eaten: %s", got)
	}
}

func TestConsultingTreesRejectCyclesAndDeepTrees(t *testing.T) {
	p, _ := Default().Get("issue-tree")
	for _, raw := range []string{
		`{"nodes":[{"id":"a","parent":"b","label":"a"},{"id":"b","parent":"a","label":"b"},{"id":"c","label":"c"}]}`,
		`{"nodes":[{"id":"a","label":"a"},{"id":"b","parent":"a","label":"b"},{"id":"c","parent":"b","label":"c"},{"id":"d","parent":"c","label":"d"},{"id":"e","parent":"d","label":"e"}]}`,
	} {
		v := p.NewValues()
		_ = json.Unmarshal([]byte(raw), v)
		if err := p.Validate(v, nil, nil); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

// A decision or issue tree may open with more than one root: sequential
// decisions need no invented parent (go-slide-creator-56kt4).
func TestConsultingTreesAcceptSeveralRoots(t *testing.T) {
	for _, name := range []string{"issue-tree", "decision-tree"} {
		p, _ := Default().Get(name)
		v := p.NewValues()
		_ = json.Unmarshal([]byte(`{"nodes":[{"id":"a","label":"a"},{"id":"b","label":"b"},{"id":"c","parent":"a","label":"c"}]}`), v)
		if err := p.Validate(v, nil, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		mustExpand(t, p, ExpandContext{}, v, nil)
	}
}

// progress-list and numeric-heatmap print a million or more with thousands
// separators, never in exponent form (go-slide-creator-jwznj).
func TestConsultingLargeNumbersAreNotExponent(t *testing.T) {
	text := func(name, raw string) string {
		p, _ := Default().Get(name)
		v := p.NewValues()
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			t.Fatal(err)
		}
		grid := mustExpand(t, p, ExpandContext{}, v, nil)
		b, _ := json.Marshal(grid)
		return string(b)
	}
	got := text("progress-list", `{"rows":[{"label":"Users","actual":1250000,"target":1500000,"unit":""},{"label":"ARR","actual":2400000,"target":3000000,"unit":" EUR"},{"label":"Parcels","actual":980000,"target":1000000,"unit":""}]}`)
	for _, want := range []string{"1,250,000", "1,500,000", "2,400,000" + thinSpace + "EUR", "980,000"} {
		if !strings.Contains(got, want) {
			t.Errorf("progress-list lacks %q", want)
		}
	}
	got += text("numeric-heatmap", `{"row_labels":["North","South"],"col_labels":["Q1","Q2"],"values":[[1250000,2400000],[980000,12500000]]}`)
	for _, want := range []string{"12,500,000", "980,000"} {
		if !strings.Contains(got, want) {
			t.Errorf("heatmap lacks %q", want)
		}
	}
	if strings.Contains(got, "e+0") {
		t.Errorf("exponent notation in output")
	}
}

// No stem runs through a label: two markers at one position put the upper
// stem through the lower label before (go-slide-creator-s6jpb).
func TestConsultingSpectrumStemsClearLabels(t *testing.T) {
	p, _ := Default().Get("spectrum")
	v := p.NewValues()
	_ = json.Unmarshal([]byte(`{"left_label":"Centralised","right_label":"Distributed","highlight":"Target","markers":[{"label":"Today","position":0.25},{"label":"Closest peer","position":0.7},{"label":"Target","position":0.7}]}`), v)
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 7500000, Height: 3500000}}
	grid, err := p.Expand(ctx, v, nil, nil)
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	type rect struct{ x, y, w, h float64 }
	var stems, labels []rect
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if layer.Shape == nil {
			continue
		}
		r := rect{layer.Frame.X, layer.Frame.Y, layer.Frame.W, layer.Frame.H}
		switch {
		case len(layer.Shape.Text) > 0 && r.w > 0.05 && r.y < 0.7:
			labels = append(labels, r)
		case layer.Shape.Geometry == "rect" && len(layer.Shape.Text) == 0 && r.w < 0.01:
			stems = append(stems, r)
		}
	}
	if len(stems) != 3 {
		t.Fatalf("want 3 stems, got %d (labels %d)", len(stems), len(labels))
	}
	for _, s := range stems {
		for _, l := range labels {
			ox := min(s.x+s.w, l.x+l.w) - max(s.x, l.x)
			oy := min(s.y+s.h, l.y+l.h) - max(s.y, l.y)
			if ox > 1e-4 && oy > 1e-3 {
				t.Errorf("stem %+v runs through label %+v", s, l)
			}
		}
	}
}

func TestConsultingSpectrumDenseMarkersRefuseWithoutDropping(t *testing.T) {
	p, _ := Default().Get("spectrum")
	v := p.NewValues()
	_ = json.Unmarshal([]byte(`{"left_label":"Low","right_label":"High","markers":[{"label":"A","position":0.5},{"label":"B","position":0.5},{"label":"C","position":0.5},{"label":"D","position":0.5},{"label":"E","position":0.5},{"label":"F","position":0.5}]}`), v)
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 6000000, Height: 2000000}}
	if _, err := p.Expand(ctx, v, nil, nil); err == nil || !strings.Contains(err.Error(), "split") {
		t.Fatalf("expected bounded refusal, got %v", err)
	}
}

func TestConsultingChecklistTenShortItemsRemainReadable(t *testing.T) {
	p, _ := Default().Get("checklist")
	items := []any{}
	for i := 0; i < 10; i++ {
		items = append(items, map[string]any{"label": "Requirement", "state": "done"})
	}
	v := map[string]any{"items": items}
	grid := mustExpand(t, p, ExpandContext{}, &v, nil)
	raw, _ := json.Marshal(grid)
	if count := strings.Count(string(raw), "Requirement"); count != 10 {
		t.Fatalf("wrote %d requirements", count)
	}
}

func TestConsultingProgressEightRowsNeedMeasuredHeight(t *testing.T) {
	p, _ := Default().Get("progress-list")
	rows := []any{}
	for i := 0; i < 8; i++ {
		rows = append(rows, map[string]any{"label": "KPI", "actual": 8.0, "target": 10.0})
	}
	v := map[string]any{"rows": rows}
	for _, height := range []int64{3733800, 4572000} {
		ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 11000000, Height: height}}
		grid, err := p.Expand(ctx, &v, nil, nil)
		if height == 3733800 {
			if err == nil || !strings.Contains(err.Error(), "44pt") {
				t.Fatalf("short frame needs actionable 44pt-row refusal, got %v", err)
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(grid)
			if strings.Count(string(raw), "target 10") != 8 {
				t.Fatal("an actual/target row was dropped")
			}
		}
	}
}

func TestConsultingMatrixIncludesTemplateGutterInFit(t *testing.T) {
	p, _ := Default().Get("raci-matrix")
	for _, tc := range []struct {
		name      string
		height    int64
		gutter    float64
		wantError bool
	}{{"gap-overflow", 122, 8, true}, {"fits-with-gap", 123, 8, false}, {"larger-template-gap", 123, 16, true}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 11000000, Height: tc.height * 12700}, Metadata: &types.TemplateMetadata{Grid: &types.TemplateGrid{GutterPt: tc.gutter}}}
			values := p.(interface{ ExemplarValues() any }).ExemplarValues().(*map[string]any)
			(*values)["activities"] = (*values)["activities"].([]any)[:3]
			grid, err := p.Expand(ctx, values, nil, nil)
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), "split") {
					t.Fatalf("expected measured refusal, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			used := grid.Gap
			for _, row := range grid.Rows {
				used += row.MinHeight
			}
			if used > float64(tc.height) {
				t.Fatalf("rows and gap use %gpt in %dpt frame", used, tc.height)
			}
		})
	}
}

func TestConsultingHeatmapAxisAndValueRoles(t *testing.T) {
	p, _ := Default().Get("numeric-heatmap")
	grid := mustExpand(t, p, ExpandContext{}, p.(Exemplar).ExemplarValues(), nil)
	axes, values := 0, 0
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if layer.Shape == nil || len(layer.Shape.Text) == 0 {
			continue
		}
		var text struct {
			Paragraphs []textPara `json:"paragraphs"`
		}
		if err := json.Unmarshal(layer.Shape.Text, &text); err != nil {
			t.Fatal(err)
		}
		for _, run := range text.Paragraphs {
			if run.Content == "North" || run.Content == "South" || run.Content == "Q1" || run.Content == "Q2" {
				axes++
				if run.Size < 12 {
					t.Errorf("axis at%gpt", run.Size)
				}
			} else {
				values++
				// Without a loaded theme the ink is explicit white / black by tint
				// strength; the themed contrast is covered in heatmap_theme_test.go.
				if run.Content == "5" && run.Color != "#FFFFFF" {
					t.Errorf("dark numeric cell must use explicit white ink, got %s", run.Color)
				}
				if run.Content == "4" && run.Color != "#000000" {
					t.Errorf("medium numeric cell must use explicit black ink, got %s", run.Color)
				}
				if run.Size != 10 {
					t.Errorf("dense value at%gpt", run.Size)
				}
			}
		}
	}
	if axes != 4 || values != 4 {
		t.Fatalf("lost content: %d axes %d values", axes, values)
	}
}

func TestConsultingSpectrumAdvertisesSupportingPlacement(t *testing.T) {
	p, _ := Default().Get("spectrum")
	if !SegmentFitFor(p).SegmentOnly {
		t.Fatal("spectrum must advertise supporting placement")
	}
	if _, err := p.Expand(ExpandContext{LayoutBounds: LayoutBounds{Width: 9000000, Height: 2500000}}, p.(Exemplar).ExemplarValues(), nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestConsultingStakeholderPreservesGeometryAndReadableLabels(t *testing.T) {
	p, _ := Default().Get("stakeholder-map")
	values := p.(Exemplar).ExemplarValues()
	grid := mustExpand(t, p, ExpandContext{}, values, nil)
	texts, markers := 0, 0
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if layer.Shape.Geometry == "ellipse" {
			markers++
		}
		if len(layer.Shape.Text) == 0 {
			continue
		}
		var text struct {
			Paragraphs []textPara `json:"paragraphs"`
		}
		if err := json.Unmarshal(layer.Shape.Text, &text); err != nil {
			t.Fatal(err)
		}
		for _, run := range text.Paragraphs {
			texts++
			if run.Size < 12 {
				t.Errorf("%q at%gpt", run.Content, run.Size)
			}
		}
	}
	// Two axis titles, four quadrant names, three points, three legend words.
	if texts != 12 || markers != 6 {
		t.Fatalf("lost axes/points/legend: %d texts %d markers", texts, markers)
	}
	v := values.(*map[string]any)
	points := visualItems(*v, "points")
	for _, raw := range points {
		point := visualObj(raw)
		point["x"] = 50.0
		point["y"] = 50.0
	}
	if _, err := p.Expand(ExpandContext{}, v, nil, nil); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("expected explicit coincident marker refusal: %v", err)
	}
}

func TestConsultingHeatmapExtremeFiniteRange(t *testing.T) {
	p, _ := Default().Get("numeric-heatmap")
	v := map[string]any{"row_labels": []any{"North", "South"}, "col_labels": []any{"A", "B"}, "values": []any{[]any{-1e308, 0.0}, []any{1e308, 1.0}}}
	grid := mustExpand(t, p, ExpandContext{}, &v, nil)
	fills := []string{}
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if len(layer.Shape.Text) == 0 {
			fills = append(fills, string(layer.Shape.Fill))
		}
	}
	if len(fills) != 4 || fills[0] != `{"color":"accent1","lumMod":12000,"lumOff":88000}` || fills[2] != `"accent1"` {
		t.Fatalf("extremefinite range lost scale: %v", fills)
	}
}

func TestConsultingStakeholderVerticalDomainKeepsMidpoint(t *testing.T) {
	p, _ := Default().Get("stakeholder-map")
	v := map[string]any{"x_axis_label": "Interest", "y_axis_label": "Influence", "points": []any{map[string]any{"label": "A", "x": 0.0, "y": 100.0, "size": 40.0, "status": "supporter"}, map[string]any{"label": "M", "x": 50.0, "y": 50.0, "size": 40.0, "status": "neutral"}, map[string]any{"label": "B", "x": 100.0, "y": 0.0, "size": 40.0, "status": "blocker"}}}
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 12700000, Height: 6350000}}
	grid := mustExpand(t, p, ctx, &v, nil)
	centers := []float64{}
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if layer.Shape.Geometry == "ellipse" && layer.Frame.H*500 > 20 {
			centers = append(centers, (layer.Frame.Y+layer.Frame.H/2)*500)
		}
	}
	if len(centers) != 3 {
		t.Fatalf("lost explicitmarkers: %v", centers)
	}
	wantMid := (500 - stakeholderXRowPt - stakeholderLegendRowPt) / 2
	if math.Abs(centers[1]-wantMid) > .001 || math.Abs((centers[0]+centers[2])/2-wantMid) > .001 {
		t.Fatalf("normalizedmidpoint changed: %v want %g", centers, wantMid)
	}
	if centers[0] < stakeholderNamePt+24 || centers[2] > 500-stakeholderXRowPt-stakeholderLegendRowPt-stakeholderNamePt-24 {
		t.Fatalf("missing radius clearance: %v", centers)
	}
	ctx.LayoutBounds.Height = 100 * 12700
	v["y_axis_label"] = "I"
	if _, err := p.Expand(ctx, &v, nil, nil); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Fatalf("expected measured undersized-domain refusal, got %v", err)
	}
}

// The copy-ready prose_2col example stays within the 80 words a column under
// which it writes onto a template's two-content page (go-slide-creator-4z16h).
func TestProse2ColExemplarWithinBodyWordBudget(t *testing.T) {
	for i, c := range prose2colExemplar()["columns"].([]any) {
		col := c.(map[string]any)
		text := col["heading"].(string)
		for _, p := range col["paragraphs"].([]any) {
			text += " " + p.(string)
		}
		if n := len(strings.Fields(text)); n > 80 {
			t.Errorf("column %d has %d words, want at most 80", i, n)
		}
	}
}
