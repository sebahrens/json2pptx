package semantic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Takeaway placement (go-slide-creator-7m8fu).

func placementChart(overlay map[string]any) map[string]any {
	body := map[string]any{
		"title": "Revenue nearly doubled in four quarters",
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"Q1", "Q2", "Q3", "Q4"},
			"series":     []any{map[string]any{"name": "Revenue", "values": []any{12, 14, 17, 21}}},
		}},
		"insights": []any{"Enterprise renewals added 4 points of growth", "New logos slowed in Q3 and recovered in Q4"},
		"takeaway": "Fund the enterprise motion first.",
	}
	for k, v := range overlay {
		body[k] = v
	}
	return body
}

func placementTable(overlay map[string]any) map[string]any {
	body := map[string]any{
		"title":    "Unit costs fell in every region",
		"headers":  []any{"Region", "FY24", "FY25"},
		"rows":     []any{[]any{"EMEA", "4.20", "3.10"}, []any{"APAC", "4.60", "4.10"}},
		"takeaway": "EMEA is now the cheapest region to serve.",
	}
	for k, v := range overlay {
		body[k] = v
	}
	return body
}

func compilePlaced(t *testing.T, kind SlideKind, body map[string]any) (deckinput.SlideInput, string) {
	t.Helper()
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{{Kind: kind, Body: body}}}
	input, _, err := Compile(spec, CompileOptions{})
	if err != nil {
		t.Fatalf("compile %s: %v", kind, err)
	}
	if len(input.Slides) != 1 {
		t.Fatalf("%d slides compiled, want 1", len(input.Slides))
	}
	encoded, err := json.Marshal(input.Slides[0])
	if err != nil {
		t.Fatal(err)
	}
	return input.Slides[0], string(encoded)
}

func TestTakeawayPlacementDefaults(t *testing.T) {
	if got, _ := TakeawayPlacement(SlideSpec{Kind: KindChartInsight, Body: placementChart(nil)}); got != "beside" {
		t.Errorf("chart_insight default placement = %q, want beside", got)
	}
	if got, _ := TakeawayPlacement(SlideSpec{Kind: KindTable, Body: placementTable(nil)}); got != "beside" {
		t.Errorf("table default placement = %q, want beside (go-slide-creator-gh5tj)", got)
	}

	// chart_insight: the takeaway leads the insights panel; no bottom band.
	chart, encoded := compilePlaced(t, KindChartInsight, placementChart(nil))
	if chart.Takeaway != "" {
		t.Errorf("chart_insight default still draws a band takeaway %q", chart.Takeaway)
	}
	if !strings.Contains(encoded, `"so_what":"Fund the enterprise motion first."`) || !strings.Contains(encoded, `"so_what_lead":true`) {
		t.Errorf("takeaway is not the lead line of the insights panel: %s", encoded)
	}

	// An exhibit with a takeaway draws it beside by default.
	table, _ := compilePlaced(t, KindTable, placementTable(nil))
	if table.Takeaway == "" || table.TakeawayPlacement != "beside" {
		t.Errorf("table default: takeaway %q placement %q, want the takeaway beside", table.Takeaway, table.TakeawayPlacement)
	}
}

// Beside is the default for an exhibit kind with a takeaway (the exhibit keeps
// the width it reads at); everything else keeps the band, silently
// (go-slide-creator-gh5tj).
func TestTakeawayBesideIsTheDefaultForExhibits(t *testing.T) {
	cells := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = "Col"
		}
		return out
	}
	long := strings.Repeat("A long conclusion that runs on. ", 12)
	for _, tc := range []struct {
		name string
		kind SlideKind
		body map[string]any
		want string
	}{
		{"table of 3 columns", KindTable, placementTable(nil), "beside"},
		{"table of 4 columns", KindTable, placementTable(map[string]any{"headers": cells(4), "rows": []any{cells(4)}}), "beside"},
		{"table of 5 columns is wide", KindTable, placementTable(map[string]any{"headers": cells(5), "rows": []any{cells(5)}}), "band"},
		{"takeaway over the side budget", KindTable, placementTable(map[string]any{"takeaway": long}), "band"},
		{"timeline keeps its width", KindTimeline, map[string]any{"title": "Plan", "takeaway": "Ready by Q3.", "milestones": []any{map[string]any{"date": "Q1", "label": "Start"}, map[string]any{"date": "Q2", "label": "Build"}}}, "band"},
		{"plain list is not an exhibit", KindPlainList, map[string]any{"title": "Points", "takeaway": "Ready by Q3.", "items": []any{"One", "Two"}}, "band"},
		{"kpis keep the band by default", KindKPISnapshot, map[string]any{"title": "KPIs", "takeaway": "Ready by Q3.", "kpis": []any{map[string]any{"value": "1", "label": "A"}, map[string]any{"value": "2", "label": "B"}}}, "band"},
		{"kpis take an authored beside", KindKPISnapshot, map[string]any{"title": "KPIs", "takeaway": "Ready by Q3.", "takeaway_placement": "beside", "kpis": []any{map[string]any{"value": "1", "label": "A"}, map[string]any{"value": "2", "label": "B"}}}, "beside"},
		{"explicit band opts out", KindTable, placementTable(map[string]any{"takeaway_placement": "band"}), "band"},
		{"no takeaway has nothing to place", KindTable, placementTable(map[string]any{"takeaway": ""}), "band"},
	} {
		if got, reason := TakeawayPlacement(SlideSpec{Kind: tc.kind, Body: tc.body}); got != tc.want || reason != "" {
			t.Errorf("%s: placement %q (%q), want %q with no reason", tc.name, got, reason, tc.want)
		}
	}
	// The default giving way is not reported: only an authored beside is.
	wide := placementTable(map[string]any{"headers": cells(5), "rows": []any{cells(5)}})
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{{Kind: KindTable, Body: wide}}}
	if hasCode(Validate(spec, StrictnessWarn), diagnostics.CodeSemanticTakeawayPlacementFallback) {
		t.Error("the default placement gave way with a note")
	}
	opt, _ := compilePlaced(t, KindTable, placementTable(map[string]any{"takeaway_placement": "band"}))
	if opt.Takeaway == "" || opt.TakeawayPlacement != "" {
		t.Errorf("band opt-out: takeaway %q placement %q, want the band", opt.Takeaway, opt.TakeawayPlacement)
	}
}

func TestTakeawayPlacementBand(t *testing.T) {
	chart, encoded := compilePlaced(t, KindChartInsight, placementChart(map[string]any{"takeaway_placement": "band"}))
	if chart.Takeaway != "Fund the enterprise motion first." || strings.Contains(encoded, "so_what_lead") {
		t.Errorf("band on a chart_insight must keep the bottom band: takeaway %q, slide %s", chart.Takeaway, encoded)
	}
}

func TestTakeawayPlacementBeside(t *testing.T) {
	table, _ := compilePlaced(t, KindTable, placementTable(map[string]any{"takeaway_placement": "beside"}))
	if table.Takeaway == "" || table.TakeawayPlacement != "beside" {
		t.Errorf("table beside: takeaway %q placement %q", table.Takeaway, table.TakeawayPlacement)
	}
}

func TestTakeawayPlacementAnnotation(t *testing.T) {
	annotation := func(body map[string]any) map[string]any {
		t.Helper()
		slide, encoded := compilePlaced(t, KindChartInsight, body)
		if slide.Takeaway != "" {
			t.Errorf("annotation still draws a band takeaway %q", slide.Takeaway)
		}
		var found map[string]any
		var walk func(v any)
		walk = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				if list, ok := v["annotations"].([]any); ok && len(list) > 0 {
					found, _ = list[len(list)-1].(map[string]any)
				}
				for _, child := range v {
					walk(child)
				}
			case []any:
				for _, child := range v {
					walk(child)
				}
			}
		}
		var doc any
		if err := json.Unmarshal([]byte(encoded), &doc); err != nil {
			t.Fatal(err)
		}
		walk(doc)
		if found == nil {
			t.Fatalf("no chart annotation in %s", encoded)
		}
		if found["kind"] != "callout" || found["emphasis"] != true || found["text"] != "Fund the enterprise motion first." {
			t.Errorf("annotation = %v, want an emphasised callout carrying the takeaway", found)
		}
		return found
	}

	// Default anchor: the last category.
	if a := annotation(placementChart(map[string]any{"takeaway_placement": "annotation"})); a["x"] != float64(3) || a["y"] != float64(21) {
		t.Errorf("default anchor = (%v, %v), want category index 3 (Q4) at 21", a["x"], a["y"])
	}
	// Explicit anchor: a category label, or {category, series}.
	if a := annotation(placementChart(map[string]any{"takeaway_placement": "annotation", "takeaway_anchor": "Q2"})); a["x"] != float64(1) || a["y"] != float64(14) {
		t.Errorf("string anchor = (%v, %v), want index 1 (Q2) at 14", a["x"], a["y"])
	}
	two := placementChart(map[string]any{"takeaway_placement": "annotation", "takeaway_anchor": map[string]any{"category": "Q3", "series": "Services"}})
	two["chart"] = map[string]any{"type": "line", "data": map[string]any{
		"categories": []any{"Q1", "Q2", "Q3", "Q4"},
		"series": []any{
			map[string]any{"name": "Revenue", "values": []any{12, 14, 17, 21}},
			map[string]any{"name": "Services", "values": []any{3, 4, 5, 6}},
		},
	}}
	if a := annotation(two); a["x"] != float64(2) || a["y"] != float64(5) {
		t.Errorf("series anchor = (%v, %v), want index 2 (Q3) at 5", a["x"], a["y"])
	}

	// The authored chart is not edited in place.
	body := placementChart(map[string]any{"takeaway_placement": "annotation"})
	compilePlaced(t, KindChartInsight, body)
	if _, mutated := body["chart"].(map[string]any)["data"].(map[string]any)["annotations"]; mutated {
		t.Error("compile wrote the annotation into the author's chart data")
	}
}

func TestTakeawayPlacementValidation(t *testing.T) {
	validate := func(kind SlideKind, body map[string]any) []diagnostics.Diagnostic {
		return Validate(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: kind, Body: body}}}, StrictnessWarn)
	}

	// annotation on a kind with no chart: an error that names the two that work.
	ds := validate(KindTable, placementTable(map[string]any{"takeaway_placement": "annotation"}))
	d, ok := findAt(ds, diagnostics.CodeSemanticTakeawayPlacement, "slides[0].takeaway_placement")
	if !ok {
		t.Fatalf("no SEMANTIC_TAKEAWAY_PLACEMENT for annotation on a table: %v", ds)
	}
	if d.Severity != diagnostics.SeverityError || !strings.Contains(d.Message, `"beside"`) || !strings.Contains(d.Message, `"band"`) {
		t.Errorf("severity %q, message %q", d.Severity, d.Message)
	}
	if d.Fix == nil || d.Fix.Params["did_you_mean"] != "beside" {
		t.Errorf("fix = %+v, want did_you_mean beside", d.Fix)
	}

	// annotation on a chart that cannot take a callout (a pie).
	pie := placementChart(map[string]any{"takeaway_placement": "annotation"})
	pie["chart"] = map[string]any{"type": "pie", "data": map[string]any{"categories": []any{"A", "B"}, "values": []any{60, 40}}}
	if !hasCode(validate(KindChartInsight, pie), diagnostics.CodeSemanticTakeawayPlacement) {
		t.Error("annotation on a pie chart is accepted")
	}

	// An unknown value.
	ds = validate(KindTable, placementTable(map[string]any{"takeaway_placement": "besides"}))
	if d, ok := findAt(ds, diagnostics.CodeSemanticTakeawayPlacement, "slides[0].takeaway_placement"); !ok || d.Fix == nil || d.Fix.Params["did_you_mean"] != "beside" {
		t.Errorf("unknown placement: %v", ds)
	}

	// The valid ones raise nothing.
	for _, body := range []map[string]any{
		placementTable(map[string]any{"takeaway_placement": "beside"}),
		placementTable(map[string]any{"takeaway_placement": "band"}),
	} {
		for _, d := range validate(KindTable, body) {
			if strings.Contains(d.Code, "TAKEAWAY_PLACEMENT") {
				t.Errorf("%v raised %s: %s", body["takeaway_placement"], d.Code, d.Message)
			}
		}
	}
	for _, placement := range []string{"beside", "band", "annotation"} {
		for _, d := range validate(KindChartInsight, placementChart(map[string]any{"takeaway_placement": placement})) {
			if strings.Contains(d.Code, "TAKEAWAY_PLACEMENT") {
				t.Errorf("chart_insight %s raised %s: %s", placement, d.Code, d.Message)
			}
		}
	}

	// An anchor the chart does not have is reported; the callout takes the default point.
	ds = validate(KindChartInsight, placementChart(map[string]any{"takeaway_placement": "annotation", "takeaway_anchor": "Q9"}))
	if _, ok := findAt(ds, diagnostics.CodeSemanticReferenceUnresolved, "slides[0].takeaway_anchor"); !ok {
		t.Errorf("unknown takeaway_anchor not reported: %v", ds)
	}
}

func TestTakeawayPlacementBesideFallsBackToBand(t *testing.T) {
	// A nine-column table needs the full width.
	wide := placementTable(map[string]any{"takeaway_placement": "beside"})
	wide["headers"] = []any{"A", "B", "C", "D", "E", "F", "G", "H", "I"}
	wide["rows"] = []any{[]any{"1", "2", "3", "4", "5", "6", "7", "8", "9"}}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{{Kind: KindTable, Body: wide}}}
	ds := Validate(spec, StrictnessWarn)
	d, ok := findAt(ds, diagnostics.CodeSemanticTakeawayPlacementFallback, "slides[0].takeaway_placement")
	if !ok {
		t.Fatalf("no fallback note: %v", ds)
	}
	if d.Severity != diagnostics.SeverityInfo || d.Details["requested"] != "beside" || d.Details["used"] != "band" {
		t.Errorf("fallback note severity %q details %v", d.Severity, d.Details)
	}
	slide, _ := compilePlaced(t, KindTable, wide)
	if slide.Takeaway == "" || slide.TakeawayPlacement != "" {
		t.Errorf("fallback: takeaway %q placement %q, want the band", slide.Takeaway, slide.TakeawayPlacement)
	}

	// A long takeaway does not fit a side panel either.
	long := placementTable(map[string]any{"takeaway_placement": "beside", "takeaway": strings.Repeat("A long conclusion that runs on. ", 12)})
	if used, reason := TakeawayPlacement(SlideSpec{Kind: KindTable, Body: long}); used != "band" || reason == "" {
		t.Errorf("long beside takeaway resolved to %q (%q), want band with a reason", used, reason)
	}
}

// A full insights panel keeps the band: the default gives way silently, an
// authored beside says so.
func TestChartTakeawayKeepsTheBandWhenThePanelIsFull(t *testing.T) {
	full := func(overlay map[string]any) map[string]any {
		body := placementChart(overlay)
		body["insights"] = []any{strings.Repeat("Compute scales with usage. ", 4), strings.Repeat("Licences are fixed. ", 5), strings.Repeat("People costs fall. ", 5)}
		return body
	}
	slide, _ := compilePlaced(t, KindChartInsight, full(nil))
	if slide.Takeaway == "" {
		t.Error("a full insights panel lost its band takeaway to the lead line")
	}
	spec := func(body map[string]any) *DeckSpec {
		return &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: KindChartInsight, Body: body}}}
	}
	if hasCode(Validate(spec(full(nil)), StrictnessWarn), diagnostics.CodeSemanticTakeawayPlacementFallback) {
		t.Error("the default placement gave way with a note; only an authored placement is reported")
	}
	if !hasCode(Validate(spec(full(map[string]any{"takeaway_placement": "beside"})), StrictnessWarn), diagnostics.CodeSemanticTakeawayPlacementFallback) {
		t.Error("an authored beside that does not fit is not reported")
	}
}

func TestTakeawayRepetitiveAdvisory(t *testing.T) {
	process := func(title, takeaway string) SlideSpec {
		body := map[string]any{"title": title, "items": []any{"Scope", "Test", "Report"}}
		if takeaway != "" {
			body["takeaway"] = takeaway
		}
		return SlideSpec{Kind: KindPlainList, Body: body}
	}
	count := func(slides ...SlideSpec) (int, diagnostics.Diagnostic) {
		n := 0
		var last diagnostics.Diagnostic
		for _, d := range Validate(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: slides}, StrictnessWarn) {
			if d.Code == diagnostics.CodeSemanticTakeawayRepetitive {
				n++
				last = d
			}
		}
		return n, last
	}

	// More than half of the content slides end in the band: one note for the deck.
	n, d := count(
		process("Scoping took two weeks", "The sample was agreed up front."),
		process("Testing covered nine applications", "No application was left out."),
		process("Reporting closed in October", "Management accepted every action."),
		process("Follow-up starts in Q3", ""),
	)
	if n != 1 || d.Severity != diagnostics.SeverityInfo || d.Path != "slides" || d.Details["band_slides"] != 3 {
		t.Errorf("heavy deck: %d notes, %+v", n, d)
	}
	// The finding carries the patch: three band slides of four keep two, so
	// the last one goes.
	if patch, _ := d.Details["patch"].([]map[string]any); len(patch) != 1 || patch[0]["op"] != "remove" || patch[0]["path"] != "/slides/2/takeaway" {
		t.Errorf("heavy deck patch = %v, want remove /slides/2/takeaway", d.Details["patch"])
	}
	if d.Fix == nil || d.Fix.Kind != "remove_field" {
		t.Errorf("heavy deck fix = %+v, want remove_field", d.Fix)
	}

	// Half or fewer: nothing.
	if n, _ := count(
		process("Scoping took two weeks", "The sample was agreed up front."),
		process("Testing covered nine applications", "No application was left out."),
		process("Reporting closed in October", ""),
		process("Follow-up starts in Q3", ""),
	); n != 0 {
		t.Errorf("half the slides carry a takeaway: %d notes, want none", n)
	}

	// The verdict of a comparison is one per exhibit by design: a deck of
	// comparison slides with a takeaway each is not a repeated device.
	verdict := func(kind SlideKind, title, takeaway string) SlideSpec {
		return SlideSpec{Kind: kind, Body: map[string]any{"title": title, "takeaway": takeaway}}
	}
	if n, _ := count(
		verdict(KindRiskHeatmap, "Supply risk is concentrated", "Two risks need an owner this quarter."),
		verdict(KindOptionMatrix, "Vendor B scores highest", "It wins on cost and delivery."),
		verdict(KindPillars, "Three levers drive the plan", "Each lever has a named owner."),
		verdict(KindComparison, "Option two beats the status quo", "The switch pays back in a year."),
	); n != 0 {
		t.Errorf("comparison verdicts: %d notes, want none", n)
	}

	// A takeaway that repeats its title, at that slide.
	n, d = count(
		process("Scoping took two weeks", "Scoping took two weeks."),
		process("Testing covered nine applications", ""),
		process("Reporting closed in October", ""),
	)
	if n != 1 || d.Path != "slides[0].takeaway" {
		t.Errorf("restating takeaway: %d notes at %q", n, d.Path)
	}

	// Still one note when both hold.
	if n, _ := count(
		process("Scoping took two weeks", "Scoping took two weeks."),
		process("Testing covered nine applications", "No application was left out."),
		process("Reporting closed in October", "Management accepted every action."),
		process("Follow-up starts in Q3", ""),
	); n != 1 {
		t.Errorf("both conditions: %d notes, want one", n)
	}
}

// The bundled kind examples practise what the guidance says: a minority
// carry a takeaway, and none repeats its title.
func TestKindExamplesCarryATakeawayOnlyWhereItAdds(t *testing.T) {
	with, total := 0, 0
	for _, kind := range AllSlideKinds() {
		example := KindExample(kind)
		if example == nil {
			continue
		}
		total++
		takeaway, _ := example["takeaway"].(string)
		if takeaway == "" {
			continue
		}
		with++
		title, _ := example["title"].(string)
		if overlap := wordOverlap(title, takeaway); overlap >= 0.5 {
			t.Errorf("%s example takeaway %q restates its title %q (overlap %.2f)", kind, takeaway, title, overlap)
		}
	}
	if with*2 >= total {
		t.Errorf("%d of %d kind examples carry a takeaway; the examples teach it as the default", with, total)
	}
}
