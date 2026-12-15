package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func splitFindings(slides ...SlideSpec) []diagnostics.Diagnostic {
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: slides}
	var out []diagnostics.Diagnostic
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Code == string(diagnostics.CodeSemanticSplitAvailable) {
			out = append(out, d)
		}
	}
	return out
}

func lossChart() SlideSpec {
	return SlideSpec{Kind: KindChartInsight, Body: map[string]any{
		"title": "Operational losses rose 84% in two years to EUR 11.2M",
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"2023", "2024", "2025"},
			"series":     []any{map[string]any{"name": "Losses", "values": []any{6.1, 8.4, 11.2}}},
		}},
	}}
}

func lossExplained() SlideSpec {
	return SlideSpec{Kind: KindPlainList, Body: map[string]any{
		"title": "Why losses rose",
		"items": []any{
			map[string]any{"lead": "Losses reached EUR 11.2M in 2025", "support": "Up 84% from EUR 6.1M in 2023."},
			map[string]any{"lead": "Controls are self-assessed", "support": "1,200 owners, no independent testing."},
			map[string]any{"lead": "No integrated reporting", "support": "Repeat incidents go unseen across units."},
		},
	}}
}

func splitValue(t *testing.T, d diagnostics.Diagnostic) map[string]any {
	t.Helper()
	if d.Severity != diagnostics.SeverityInfo {
		t.Errorf("severity %q, want info (never blocking)", d.Severity)
	}
	if d.Fix == nil || d.Fix.Kind != "provide_value" {
		t.Fatalf("fix = %+v", d.Fix)
	}
	value, _ := d.Fix.Params["value"].(map[string]any)
	if value["kind"] != "regions" {
		t.Fatalf("value kind = %v, want regions", value["kind"])
	}
	// The patch is a slide the validator accepts.
	body := map[string]any{}
	for k, v := range value {
		if k != "kind" {
			body[k] = v
		}
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: KindRegions, Body: body}}}
	for _, f := range Validate(spec, StrictnessWarn) {
		if f.Severity != diagnostics.SeverityInfo {
			t.Errorf("replacement slide raises %s: %s", f.Code, f.Message)
		}
	}
	return value
}

func TestSplitNumberThenText(t *testing.T) {
	ds := splitFindings(lossChart(), lossExplained())
	if len(ds) != 1 {
		t.Fatalf("want 1 finding, got %d: %+v", len(ds), ds)
	}
	d := ds[0]
	if d.Path != "slides[0]" {
		t.Errorf("path = %q, want the chart slide", d.Path)
	}
	if got := d.Fix.Params["remove"]; got != "slides[1]" {
		t.Errorf("remove = %v, want the explaining slide", got)
	}
	value := splitValue(t, d)
	regions, _ := value["regions"].([]any)
	if len(regions) < 2 {
		t.Fatalf("regions = %v", regions)
	}
	first, _ := regions[0].(map[string]any)
	if first["kind"] != "chart" {
		t.Errorf("main region = %v, want the chart", first["kind"])
	}
	stat, _ := regions[1].(map[string]any)
	if stat["kind"] != "stat" || !strings.Contains(stat["value"].(string), "11.2") {
		t.Errorf("narrow side leads with %v, want the figure the next slide quotes", stat)
	}
}

func TestSplitNumberThenTextNeedsSharedFigures(t *testing.T) {
	other := lossExplained()
	other.Body = map[string]any{"title": "Why", "items": []any{
		map[string]any{"lead": "Controls are self-assessed", "support": "No independent testing happens."},
		map[string]any{"lead": "No integrated reporting", "support": "Repeat incidents go unseen."},
		map[string]any{"lead": "Ownership is diffuse", "support": "Nobody holds the whole risk."},
	}}
	if ds := splitFindings(lossChart(), other); len(ds) != 0 {
		t.Errorf("a text slide that quotes none of the chart's figures is its own message: %+v", ds)
	}
}

func TestSplitKPIsWithProse(t *testing.T) {
	slide := SlideSpec{Kind: KindKPISnapshot, Body: map[string]any{
		"title":    "Q4 at a glance",
		"kpis":     []any{map[string]any{"value": "$48M", "label": "Annual revenue", "delta": "+41%"}},
		"takeaway": "Revenue grew 41% to $48M against a 30% plan, driven by enterprise bookings and the EMEA launch in Q3.",
		// A slide that opts out of the default split is still offered it.
		"takeaway_placement": "band",
	}}
	ds := splitFindings(slide)
	if len(ds) != 1 {
		t.Fatalf("want 1 finding, got %d", len(ds))
	}
	value := splitValue(t, ds[0])
	if _, kept := value["takeaway"]; kept {
		t.Error("the takeaway moved into the text region and must not repeat as a band")
	}
	short := SlideSpec{Kind: KindKPISnapshot, Body: map[string]any{
		"title": "Q4 at a glance", "takeaway": "Revenue beat plan.",
		"kpis": []any{map[string]any{"value": "$48M", "label": "Annual revenue"}},
	}}
	if ds := splitFindings(short); len(ds) != 0 {
		t.Errorf("a one-line takeaway needs no split: %+v", ds)
	}
}

func TestSplitTextWithFigures(t *testing.T) {
	ds := splitFindings(lossExplained())
	if len(ds) != 1 {
		t.Fatalf("want 1 finding, got %d", len(ds))
	}
	splitValue(t, ds[0])
	if ds[0].Fix.Params["remove"] != nil {
		t.Error("a single-slide split removes nothing")
	}
}

func TestSplitTableWithProse(t *testing.T) {
	slide := SlideSpec{Kind: KindTable, Body: map[string]any{
		"title":    "Peer comparison",
		"headers":  []any{"Bank", "Losses"},
		"rows":     []any{[]any{"Harbour", "11.2"}, []any{"Peer", "8.4"}},
		"takeaway": "Harbour loses a third more than the peer median, and the gap has widened every year since 2023 because of control gaps.",
		// A slide that opts out of the default split is still offered it.
		"takeaway_placement": "band",
	}}
	ds := splitFindings(slide)
	if len(ds) != 1 {
		t.Fatalf("want 1 finding, got %d", len(ds))
	}
	splitValue(t, ds[0])
	slide.Body["rows"] = []any{[]any{"a", "1"}, []any{"b", "2"}, []any{"c", "3"}, []any{"d", "4"}}
	if ds := splitFindings(slide); len(ds) != 0 {
		t.Errorf("a table of four rows keeps its slide: %+v", ds)
	}
}

func TestSplitNotOfferedForRegionsOrCappedPerDeck(t *testing.T) {
	regions := SlideSpec{Kind: KindRegions, Body: map[string]any{"title": "x", "regions": []any{}}}
	if ds := splitFindings(regions); len(ds) != 0 {
		t.Errorf("a regions slide is already a split: %+v", ds)
	}
	var many []SlideSpec
	for i := 0; i < 6; i++ {
		many = append(many, lossExplained())
	}
	if ds := splitFindings(many...); len(ds) != splitMaxPerDeck {
		t.Errorf("a deck carries at most %d split suggestions, got %d", splitMaxPerDeck, len(ds))
	}
}

func TestFiguresInSkipsYearsAndSingleDigits(t *testing.T) {
	got := figuresIn("In 2025 we had 3 sites, 84% growth, EUR 11.2M and $1,200")
	var keys []string
	for _, f := range got {
		keys = append(keys, f.key)
	}
	want := "84%,11.2,1200"
	if strings.Join(keys, ",") != want {
		t.Errorf("figures = %v, want %s", keys, want)
	}
}
