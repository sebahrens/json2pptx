package fitfindings

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// nativeDiagramStress returns data that overfills the named native diagram
// type, so its native preflight reports diagram.text_overlap. Types with a
// shaped payload carry one; the rest read any string leaf.
func nativeDiagramStress(typ string) map[string]any {
	long := strings.Repeat("Long architecture capability ", 3)
	items := make([]any, 9)
	for i := range items {
		items[i] = long
	}
	switch typ {
	case "business_model_canvas":
		return map[string]any{
			"key_partners": items, "key_activities": items, "key_resources": items,
			"value_propositions": items, "customer_relations": items, "channels": items,
			"customer_segments": items, "cost_structure": items, "revenue_streams": items,
		}
	case "panel_layout", "stat_cards", "icon_columns", "icon_rows":
		panels := make([]any, 6)
		for i := range panels {
			panels[i] = map[string]any{"title": "Panel", "body": strings.Repeat("dense content ", 80)}
		}
		return map[string]any{"panels": panels}
	case "value_chain":
		dense := make([]any, 5)
		for i := range dense {
			dense[i] = map[string]any{"label": "Step", "items": items}
		}
		return map[string]any{"primary": dense}
	case "heatmap":
		labels := make([]any, 14)
		values := make([]any, 14)
		for i := range labels {
			labels[i] = strings.Repeat("Long header ", 4)
			row := make([]any, 14)
			for j := range row {
				row[j] = float64(i + j)
			}
			values[i] = row
		}
		return map[string]any{"row_labels": labels, "column_labels": labels, "values": values}
	}
	return map[string]any{"label": strings.Repeat("s", 3000)}
}

// nativeTypesWithoutPreflight are native types whose preflight has no text
// budget and so reports nothing for any payload. For them the deck must stay
// silent too: svggen does not know the type, and a picture-path dry render
// would answer with a diagram_render_failed refusal for a drawing that renders.
var nativeTypesWithoutPreflight = map[string]bool{"swot": true, "kpi_dashboard": true}

func diagramCodes(findings []patterns.FitFinding) []string {
	var codes []string
	for _, f := range findings {
		codes = append(codes, f.Code)
	}
	sort.Strings(codes)
	return codes
}

func nativeDiagramDeck(t *testing.T, output string, spec *types.DiagramSpec) *deckinput.PresentationInput {
	t.Helper()
	data, err := json.Marshal(spec.Data)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"template":"midnight-blue","chart_output":"` + output + `","slides":[{"slide_type":"diagram","content":[` +
		`{"placeholder_id":"title","type":"text","text_value":"Native diagram under test"},` +
		`{"placeholder_id":"body","type":"diagram","diagram_value":{"type":"` + spec.Type + `","data":` + string(data) + `}}]}]}`
	var in deckinput.PresentationInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	return &in
}

// go-slide-creator-h4jqf: a diagram the generator writes as native shapes is
// never dry-rendered as the svggen picture it is not. For every native
// diagram type, under chart_output native and picture alike, the findings of
// a deck are exactly the native preflight's: no picture-path finding
// (diagram.text_overlap, diagram_render_failed, a colour finding) is added,
// and the native preflight's own findings are still there.
func TestNativeDiagramsAreNotAnalysedAsPictures(t *testing.T) {
	typesUnderTest := append(generator.NativeDiagramTypeNames(),
		"panel_layout:rows", "panel_layout:stat_cards", "panel_layout:stylish_panels")
	for _, name := range typesUnderTest {
		typ, layout, _ := strings.Cut(name, ":")
		t.Run(name, func(t *testing.T) {
			data := nativeDiagramStress(typ)
			if layout != "" {
				data["layout"] = layout
			}
			spec := &types.DiagramSpec{Type: typ, Data: data}
			if !generator.IsNativeDiagramType(spec) {
				t.Fatalf("%s is not a native diagram type: the fixture is wrong", name)
			}
			want := diagramCodes(generator.NativeDiagramPreflight(spec, "", ""))
			if len(want) == 0 && !nativeTypesWithoutPreflight[typ] {
				t.Fatalf("the stress fixture for %s raises no native preflight finding; the test would prove nothing", name)
			}
			for _, output := range []string{"native", "picture"} {
				got := diagramCodes(CollectChartDryRenderFindingsWithConverter(nativeDiagramDeck(t, output, spec), true))
				if strings.Join(got, ",") != strings.Join(want, ",") {
					t.Errorf("chart_output %s: deck findings %v, want the native preflight's %v", output, got, want)
				}
			}
			// The same holds on a shape_grid / compose surface.
			got := diagramCodes(DryRenderSpecInBounds(spec, nil, "", "", "p", true, types.BoundingBox{Width: 9144000, Height: 4572000}))
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("grid surface: findings %v, want %v", got, want)
			}
		})
	}
}
