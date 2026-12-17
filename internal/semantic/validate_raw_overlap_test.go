package semantic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestRawBlankTitleBodyGridOverlap(t *testing.T) {
	const raw = `{
		"layout_id": "blank-title",
		"slide_type": "content",
		"content": [
			{"placeholder_id":"title", "text_value":"Outage, delay and migration sit in different risk positions", "type":"text"},
			{"placeholder_id":"body", "text_value":"Likelihood\nImpact", "type":"text"}
		],
		"shape_grid": {"columns":2,"gap":10,"rows":[
			{"cells":[
				{"shape":{"geometry":"rect","fill":"dk2","text":{"content":"Likelihood vs impact risk map"}}},
				{"shape":{"geometry":"rect","fill":"lt2","text":{"content":"Outage\nlow / high"}}}
			]},
			{"cells":[
				{"shape":{"geometry":"rect","fill":"lt2","text":{"content":"Delay\nhigh / medium"}}},
				{"shape":{"geometry":"rect","fill":"lt2","text":{"content":"Migration\nmedium / high"}}}
			]}
		]}
	}`
	for _, tc := range []struct {
		name   string
		edit   func(map[string]any)
		report bool
	}{
		{name: "recorded risk map", report: true},
		{name: "title only", edit: func(slide map[string]any) {
			slide["content"] = slide["content"].([]any)[:1]
		}},
		{name: "grid below body text", edit: func(slide map[string]any) {
			slide["shape_grid"].(map[string]any)["bounds"] = map[string]any{"x": 5, "y": 36, "width": 90, "height": 50}
		}},
		{name: "leading cell empty", edit: func(slide map[string]any) {
			slide["shape_grid"].(map[string]any)["rows"].([]any)[0].(map[string]any)["cells"].([]any)[0] = nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var slide map[string]any
			if err := json.Unmarshal([]byte(raw), &slide); err != nil {
				t.Fatal(err)
			}
			if tc.edit != nil {
				tc.edit(slide)
			}
			s := semDiags{strict: StrictnessWarn}
			validateRawEscapeHatch("slides[3]", map[string]any{"slide": slide}, &s)
			if !tc.report {
				if len(s.out) != 0 {
					t.Fatalf("unexpected findings: %+v", s.out)
				}
				return
			}
			if len(s.out) != 1 {
				t.Fatalf("expected one overlap finding, got %+v", s.out)
			}
			d := s.out[0]
			if d.Code != diagnostics.CodeInvalidParameter || d.Path != "slides[3].slide.content[1]" ||
				d.Severity != diagnostics.SeverityWarning || d.Fix != nil || !strings.Contains(d.Message, "Move the body text into a grid cell") {
				t.Fatalf("expected actionable overlap warning without a destructive patch, got %+v", d)
			}
		})
	}
}
