package svggen

import (
	"strings"
	"testing"
)

func bandReq(typ string, anns []any) *RequestEnvelope {
	req := highlightReq([]any{"Q1", "Q2", "Q3", "Q4"}, []any{10.0, 14.0, 18.0, 24.0}, map[string]any{"annotations": anns}, false)
	req.Type = typ
	return req
}

// go-slide-creator-a9jid: a reference band shades a value range or a run of
// categories behind the data; a marker rings one point.
func TestAnnotationBand_ValueRangeAndPhase(t *testing.T) {
	for _, typ := range []string{"bar_chart", "line_chart"} {
		plain := string(mustRender(t, bandReq(typ, nil)).Content)
		withBand := string(mustRender(t, bandReq(typ, []any{
			map[string]any{"kind": "reference_band", "axis": "y", "from": 12.0, "to": 20.0, "label": "Target corridor"},
			map[string]any{"kind": "reference_band", "axis": "x", "from": "Q2", "to": "Q3", "label": "Phase 2"},
			map[string]any{"kind": "marker", "x": "Q4", "y": 24.0, "label": "Peak"},
		})).Content)
		for _, want := range []string{"Target corridor", "Phase 2", "Peak"} {
			if !strings.Contains(withBand, want) {
				t.Errorf("%s: band/marker label %q missing from the render", typ, want)
			}
			if strings.Contains(plain, want) {
				t.Errorf("%s: %q present without the annotation", typ, want)
			}
		}
		if len(withBand) <= len(plain) {
			t.Errorf("%s: annotations added no ink", typ)
		}
	}
}

func TestAnnotationBand_UnknownCategoryIsAnError(t *testing.T) {
	_, err := Render(bandReq("bar_chart", []any{
		map[string]any{"kind": "reference_band", "axis": "x", "from": "Q9", "to": "Q3", "label": "Ghost"},
	}))
	if err == nil || !strings.Contains(err.Error(), "matches no category") {
		t.Errorf("a band on a category the chart lacks must be refused, got %v", err)
	}
}
