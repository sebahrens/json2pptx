package generator

import (
	"bytes"
	"encoding/xml"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

func TestKPITrendFillMeetsNormalTextContrast(t *testing.T) {
	// The ignored p-style fixture is optional in CI, so pin its critical
	// palette here as a portable regression case too.
	palettes := []struct {
		name   string
		colors []types.ThemeColor
	}{
		{"p-style pale accents", []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "accent1", RGB: "#FD5108"}, {Name: "accent2", RGB: "#FE7C39"}, {Name: "accent6", RGB: "#CBD1D6"}}},
		{"dark accents remain vivid", []types.ThemeColor{{Name: "dk1", RGB: "#111111"}, {Name: "accent1", RGB: "#3457A4"}, {Name: "accent2", RGB: "#6A1B31"}, {Name: "accent6", RGB: "#17563D"}}},
	}
	for _, path := range testutil.TestTemplatePaths() {
		reader, err := template.OpenTemplate(path)
		if err != nil {
			t.Fatalf("open %s: %v", path, err)
		}
		colors := template.ParseTheme(reader).Colors
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		palettes = append(palettes, struct {
			name   string
			colors []types.ThemeColor
		}{name: filepath.Base(path), colors: colors})
	}
	for _, palette := range palettes {
		t.Run(palette.name, func(t *testing.T) {
			cardBase, err := svggen.ParseColor(resolveSchemeColorToHex(patterns.NeutralSurfaceColor, palette.colors))
			if err != nil {
				t.Fatal(err)
			}
			white := svggen.Color{R: 255, G: 255, B: 255, A: 1}
			card := patterns.EffectiveColorMods(cardBase, nativeNeutralTint(panelBodyTint).mods(), white)
			for _, scheme := range []string{"accent6", "accent2", "dk1"} {
				var xml bytes.Buffer
				kpiTrendFill(scheme, nativeNeutralTint(panelBodyTint), palette.colors).WriteTo(&xml)
				if !strings.Contains(xml.String(), `val="`+scheme+`"`) {
					t.Errorf("%s lost its theme accent: %s", scheme, xml.String())
				}
				shade := 100000
				if m := regexp.MustCompile(`<a:shade val="(\d+)"`).FindStringSubmatch(xml.String()); len(m) == 2 {
					shade, err = strconv.Atoi(m[1])
					if err != nil {
						t.Fatal(err)
					}
				}
				base, err := svggen.ParseColor(resolveSchemeColorToHex(scheme, palette.colors))
				if err != nil {
					t.Fatal(err)
				}
				visible := patterns.EffectiveColorMods(base, patterns.ColorMods{Shade: shade}, white)
				if ratio := visible.ContrastWith(card); ratio < svggen.WCAGAANormal {
					t.Errorf("%s shade %d contrasts %.2f:1 with the card, want 4.5:1", scheme, shade, ratio)
				}
				if palette.name == "dark accents remain vivid" && shade != 100000 {
					t.Errorf("%s was unnecessarily darkened to %d", scheme, shade)
				}
			}
		})
	}
}

func TestIsKPIDashboardDiagram(t *testing.T) {
	tests := []struct {
		name     string
		spec     *types.DiagramSpec
		expected bool
	}{
		{
			name:     "kpi_dashboard type",
			spec:     &types.DiagramSpec{Type: "kpi_dashboard"},
			expected: true,
		},
		{
			name:     "non-kpi type",
			spec:     &types.DiagramSpec{Type: "swot"},
			expected: false,
		},
		{
			name:     "panel_layout type",
			spec:     &types.DiagramSpec{Type: "panel_layout"},
			expected: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isKPIDashboardDiagram(tt.spec)
			if got != tt.expected {
				t.Errorf("isKPIDashboardDiagram() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestParseKPIMetrics(t *testing.T) {
	tests := []struct {
		name     string
		data     map[string]any
		expected int
	}{
		{
			name: "metrics key",
			data: map[string]any{
				"metrics": []any{
					map[string]any{"label": "Revenue", "value": "$21M"},
					map[string]any{"label": "NPS", "value": "72"},
				},
			},
			expected: 2,
		},
		{
			name: "kpis alias",
			data: map[string]any{
				"kpis": []any{
					map[string]any{"label": "Revenue", "value": "$21M"},
				},
			},
			expected: 1,
		},
		{
			name:     "empty data",
			data:     map[string]any{},
			expected: 0,
		},
		{
			name:     "nil data",
			data:     nil,
			expected: 0,
		},
		{
			name: "numeric value",
			data: map[string]any{
				"metrics": []any{
					map[string]any{"label": "Count", "value": float64(42)},
				},
			},
			expected: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseKPIMetrics(tt.data)
			if len(result) != tt.expected {
				t.Errorf("parseKPIMetrics() returned %d metrics, want %d", len(result), tt.expected)
			}
		})
	}
}

func TestParseKPIMetrics_FieldParsing(t *testing.T) {
	data := map[string]any{
		"metrics": []any{
			map[string]any{
				"label": "Revenue",
				"value": "$21M",
				"delta": "+17%",
				"trend": "up",
			},
		},
	}
	metrics := parseKPIMetrics(data)
	if len(metrics) != 1 {
		t.Fatalf("expected 1 metric, got %d", len(metrics))
	}
	m := metrics[0]
	if m.label != "Revenue" {
		t.Errorf("label = %q, want %q", m.label, "Revenue")
	}
	if m.value != "$21M" {
		t.Errorf("value = %q, want %q", m.value, "$21M")
	}
	if m.delta != "+17%" {
		t.Errorf("delta = %q, want %q", m.delta, "+17%")
	}
	if m.trend != "up" {
		t.Errorf("trend = %q, want %q", m.trend, "up")
	}
}

func TestBuildKPIDeltaText(t *testing.T) {
	tests := []struct {
		name     string
		delta    string
		trend    string
		expected string
	}{
		{"up trend", "+17%", "up", "\u25B2 +17%"},
		{"down trend", "-3%", "down", "\u25BC -3%"},
		{"flat trend", "0%", "flat", "\u2192 0%"},
		{"no trend", "+5%", "", "+5%"},
		{"no delta up", "", "up", "\u25B2"},
		{"empty both", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildKPIDeltaText(tt.delta, tt.trend)
			if got != tt.expected {
				t.Errorf("buildKPIDeltaText(%q, %q) = %q, want %q", tt.delta, tt.trend, got, tt.expected)
			}
		})
	}
}

func TestGenerateKPIDashboardGroupXML_Basic(t *testing.T) {
	panels := []nativePanelData{
		{title: "Revenue", value: "$21M", body: "\u25B2 +17%"},
		{title: "Customers", value: "1,250", body: "\u25B2 +8%"},
		{title: "NPS", value: "72", body: "\u25B2 +5"},
		{title: "Churn", value: "2.1%", body: "\u25BC -0.3%"},
	}
	bounds := types.BoundingBox{X: 100000, Y: 200000, Width: 8000000, Height: 4000000}

	result := generateKPIDashboardGroupXML(panels, bounds, 100, nativeSurface{})

	if result == "" {
		t.Fatal("generateKPIDashboardGroupXML returned empty string")
	}

	// Should be well-formed XML
	var parsed interface{}
	if err := xml.Unmarshal([]byte(result), &parsed); err != nil {
		t.Errorf("generated XML should be valid, got: %v", err)
	}

	// Should contain group element
	if !strings.Contains(result, "p:grpSp") {
		t.Error("should contain p:grpSp group element")
	}

	// Should contain KPI Dashboard name
	if !strings.Contains(result, "KPI Dashboard") {
		t.Error("should contain 'KPI Dashboard' group name")
	}

	// Should contain all metric values
	for _, v := range []string{"$21M", "1,250", "72", "2.1%"} {
		if !strings.Contains(result, v) {
			t.Errorf("should contain metric value %q", v)
		}
	}

	// Labels are set as authored, not in capitals (go-slide-creator-w107j).
	for _, label := range []string{"Revenue", "Customers", "NPS", "Churn"} {
		if !strings.Contains(result, "<a:t>"+label+"</a:t>") {
			t.Errorf("should contain label %q as authored", label)
		}
	}

	// Open by default: the numbers sit on the page between hairline
	// dividers, with no tile behind them (go-slide-creator-w107j).
	if strings.Contains(result, `schemeClr val="dk1"><a:lumMod val="4000"/><a:lumOff val="96000"/>`) {
		t.Error("the default dashboard draws no tile")
	}
	if got := strings.Count(result, `name="KPI Divider"`); got != 3 {
		t.Errorf("four metrics in a row take 3 dividers, got %d", got)
	}
	for _, color := range []string{"accent1", "accent2", "accent6"} {
		if !strings.Contains(result, color) {
			t.Errorf("should contain scheme color %q", color)
		}
	}

	// One surface style: square corners, as the patterns (go-slide-creator-amtkg).
	if strings.Contains(result, "roundRect") || !strings.Contains(result, `prst="rect"`) {
		t.Error("cards should be square-cornered rects, not roundRect")
	}

	// Should NOT contain srgbClr (no hardcoded hex)
	if strings.Contains(result, "srgbClr") {
		t.Error("should not contain srgbClr (hardcoded hex colors)")
	}

	// Should use dk1 for label text
	if !strings.Contains(result, `schemeClr val="dk1"`) {
		t.Error("label text should use dk1 scheme color")
	}
}

func TestGenerateKPIDashboardGroupXML_Empty(t *testing.T) {
	result := generateKPIDashboardGroupXML(nil, types.BoundingBox{}, 100, nativeSurface{})
	if result != "" {
		t.Error("should return empty for nil panels")
	}
}

func TestGenerateKPIDashboardGroupXML_SingleMetric(t *testing.T) {
	panels := []nativePanelData{
		{title: "Revenue", value: "$21M", body: "\u25B2 +17%"},
	}
	bounds := types.BoundingBox{X: 0, Y: 0, Width: 8000000, Height: 4000000}

	result := generateKPIDashboardGroupXML(panels, bounds, 100, nativeSurface{})
	if result == "" {
		t.Fatal("should generate XML for single metric")
	}

	var parsed interface{}
	if err := xml.Unmarshal([]byte(result), &parsed); err != nil {
		t.Errorf("generated XML should be valid, got: %v", err)
	}
}

func TestGenerateKPIDashboardGroupXML_NoDeltas(t *testing.T) {
	panels := []nativePanelData{
		{title: "Revenue", value: "$21M"},
		{title: "NPS", value: "72"},
	}
	bounds := types.BoundingBox{X: 0, Y: 0, Width: 8000000, Height: 4000000}

	result := generateKPIDashboardGroupXML(panels, bounds, 100, nativeSurface{})
	if result == "" {
		t.Fatal("should generate XML without delta text")
	}

	// Should still contain values and labels
	if !strings.Contains(result, "$21M") {
		t.Error("should contain value '$21M'")
	}
	if !strings.Contains(result, "Revenue") {
		t.Error("should contain label 'Revenue'")
	}
}

func TestKPIGridLayout(t *testing.T) {
	tests := []struct {
		n            int
		expectedCols int
		expectedRows int
	}{
		{1, 1, 1},
		{2, 2, 1},
		{3, 3, 1},
		{4, 4, 1},
		{5, 3, 2},
		{6, 3, 2},
		{7, 4, 2},
		{8, 4, 2},
	}
	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			cols, rows := kpiGridLayout(tt.n)
			if cols != tt.expectedCols || rows != tt.expectedRows {
				t.Errorf("kpiGridLayout(%d) = (%d, %d), want (%d, %d)",
					tt.n, cols, rows, tt.expectedCols, tt.expectedRows)
			}
		})
	}
}

func TestAllocatePanelIconRelIDs_KPIDashboardMode(t *testing.T) {
	ctx := &singlePassContext{
		SlideContext: SlideContext{
			panelShapeInserts: map[int][]panelShapeInsert{
				1: {
					{
						placeholderIdx: 0,
						bounds:         types.BoundingBox{X: 0, Y: 0, Width: 8000000, Height: 4000000},
						panels: []nativePanelData{
							{title: "Revenue", value: "$21M", body: "\u25B2 +17%"},
							{title: "Customers", value: "1,250", body: "\u25B2 +8%"},
							{title: "NPS", value: "72", body: "\u25B2 +5"},
							{title: "Churn", value: "2.1%", body: "\u25BC -0.3%"},
						},
						kind: nativeKindKPIDashboard,
					},
				},
			},
		},
		MediaContext: MediaContext{
			media:           pptx.NewMediaAllocator(),
			usedExtensions:  make(map[string]bool),
			mediaFiles:      make(map[string]string),
			slideRelUpdates: make(map[int][]mediaRel),
		},
		SVGContext: SVGContext{
			nativeSVGInserts: make(map[int][]nativeSVGInsert),
		},
	}

	ctx.finalizePanelGroupXML()

	inserts := ctx.panelShapeInserts[1]
	if len(inserts) != 1 {
		t.Fatalf("expected 1 insert, got %d", len(inserts))
	}

	if inserts[0].groupXML == "" {
		t.Error("groupXML should be generated for KPI dashboard mode")
	}

	if !strings.Contains(inserts[0].groupXML, "KPI Dashboard") {
		t.Error("groupXML should contain 'KPI Dashboard' name")
	}

	if strings.Contains(inserts[0].groupXML, "roundRect") || !strings.Contains(inserts[0].groupXML, `prst="rect"`) {
		t.Error("cards should be square-cornered rects, not roundRect")
	}

	var parsed interface{}
	if err := xml.Unmarshal([]byte(inserts[0].groupXML), &parsed); err != nil {
		t.Errorf("groupXML should be valid XML, got: %v", err)
	}
}
