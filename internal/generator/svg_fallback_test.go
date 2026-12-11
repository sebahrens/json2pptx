package generator

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestFormatDiagramType(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"bar_chart", "Bar Chart"},
		{"matrix_2x2", "Matrix 2x2"},
		{"gantt", "Gantt"},
		{"kpi_dashboard", "Kpi Dashboard"},
		{"porters_five_forces", "Porters Five Forces"},
		{"", "Diagram"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := formatDiagramType(tt.input)
			if got != tt.want {
				t.Errorf("formatDiagramType(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestInsertDiagramPlaceholder(t *testing.T) {
	ctx := newSinglePassContext("", nil, nil, false, nil)
	bounds := types.BoundingBox{X: 914400, Y: 914400, Width: 4 * 914400, Height: 3 * 914400}
	ctx.insertDiagramPlaceholder(1, bounds, 2, "bar_chart")
	assertNativeFallback(t, ctx, bounds, 2, "Data unavailable")
}

func TestInsertSVGFallbackImage(t *testing.T) {
	ctx := newSinglePassContext("", nil, nil, false, nil)
	bounds := types.BoundingBox{X: 914400, Y: 914400, Width: 4 * 914400, Height: 3 * 914400}
	ctx.insertSVGFallbackImage(1, bounds, 0)
	assertNativeFallback(t, ctx, bounds, 0, "SVG Unavailable")
}

func assertNativeFallback(t *testing.T, ctx *singlePassContext, bounds types.BoundingBox, shapeIdx int, text string) {
	t.Helper()
	if len(ctx.slideRelUpdates[1]) != 0 || len(ctx.nativeSVGInserts[1]) != 0 || len(ctx.panelShapeInserts[1]) != 1 {
		t.Fatal("placeholder depends on media viewer support")
	}
	ins := ctx.panelShapeInserts[1][0]
	if ins.bounds != bounds || ins.placeholderIdx != shapeIdx {
		t.Fatalf("placeholder geometry lost %+v", ins)
	}
	ctx.finalizePanelGroupXML()
	nativeXML := ctx.panelShapeInserts[1][0].groupXML
	var shape shapeXML
	if err := xml.Unmarshal([]byte(nativeXML), &shape); err != nil {
		t.Fatalf("invalid native fallback XML: %v", err)
	}
	transform := shape.ShapeProperties.Transform
	if transform == nil || transform.Offset.X != bounds.X || transform.Offset.Y != bounds.Y || transform.Extent.CX != bounds.Width || transform.Extent.CY != bounds.Height {
		t.Fatalf("written fallback geometry changed: %+v", transform)
	}
	for _, want := range []string{`<p:sp>`, `schemeClr val="lt2"`, `schemeClr val="dk2"`, `typeface="+mn-lt"`} {
		if !strings.Contains(nativeXML, want) {
			t.Errorf("fallback missing native themed content %q", want)
		}
	}
	if ctx.media.NextImageNum() != 1 || len(ctx.usedExtensions) != 0 || len(ctx.mediaFiles) != 0 || strings.Contains(nativeXML, "blip") || strings.Contains(nativeXML, "r:embed") {
		t.Fatal("fallback left allocated or dangling media")
	}
	if !strings.Contains(ctx.panelShapeInserts[1][0].groupXML, text) {
		t.Fatal("native fallback has no visible text")
	}
}
