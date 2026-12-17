package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

func TestDefaultProfileScopedChartDiscovery(t *testing.T) {
	withToolProfile(t, toolProfileDeckSpec)
	mc := newTestMC(t)
	guideResult := mustCall(t, mc.handleGetStarted, map[string]any{"task": "brief", "template": "studio-rail"})
	var guide getStartedResponse
	structuredInto(t, guideResult.StructuredContent, &guide)
	overview := false
	for _, step := range guide.Sequence {
		if step.Tool != "list_slide_kinds" {
			continue
		}
		overview = true
		if len(step.ArgsTemplate) != 0 || !strings.Contains(step.WhenToCall, slideKindDiscoveryHint) || !strings.Contains(step.WhenToCall, chartAuthoringHint) {
			t.Fatalf("brief workflow skips scoped chart discovery: %+v", step)
		}
	}
	if !overview {
		t.Fatal("brief workflow has no slide kind overview")
	}
	abridged := abridgedListings["list_slide_kinds"].Description
	for _, hint := range []string{slideKindDiscoveryHint, chartAuthoringHint} {
		if !strings.Contains(abridged, hint) || !strings.Contains(mcpListSlideKindsTool().Description, hint) {
			t.Errorf("missing discovery guidance: %q", hint)
		}
	}

	for _, tc := range []struct {
		name   string
		args   map[string]any
		rows   int
		schema bool
	}{
		{"overview", nil, len(semantic.AllSlideKinds()), false},
		{"chart example", map[string]any{"kinds": []any{"chart_insight"}, "template": "studio-rail"}, 1, false},
		{"chart schema", map[string]any{"kinds": []any{"chart_insight"}, "template": "studio-rail", "fields": []any{"item_schema"}}, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := mustCall(t, mc.handleListSlideKinds, tc.args)
			if size := len(textContent(res)); size > 10000 {
				t.Errorf("response is %d bytes, want at most 10,000", size)
			}
			var data struct {
				SlideKinds []slideKindListEntry `json:"slide_kinds"`
			}
			structuredInto(t, res.StructuredContent, &data)
			if len(data.SlideKinds) != tc.rows {
				t.Fatalf("got %d kinds, want %d", len(data.SlideKinds), tc.rows)
			}
			if tc.rows == 1 {
				row := data.SlideKinds[0]
				if !strings.Contains(row.Summary, chartAuthoringHint) || (tc.schema && row.ItemSchema == nil) || (!tc.schema && row.Example == nil) {
					t.Errorf("missing chart authoring detail: %+v", row)
				}
			}
		})
	}
}
