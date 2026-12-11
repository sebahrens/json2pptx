package svggen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/core"
)

// TestPieChart_ZeroSumFinding verifies that a pie chart with all-zero values
// emits a chart.zero_sum_pie finding and still produces valid SVG output.
func TestPieChart_ZeroSumFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type: "pie_chart",
		Data: map[string]any{
			"labels": []any{"A", "B", "C"},
			"values": []any{0.0, 0.0, 0.0},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingZeroSumPie)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingZeroSumPie, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindReplaceValue {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindReplaceValue)
	}
}

// TestBarChart_AllZeroSeriesFinding verifies that a bar chart with all-zero
// values emits a chart.all_zero_series finding.
func TestBarChart_AllZeroSeriesFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type: "bar_chart",
		Data: map[string]any{
			"categories": []any{"Q1", "Q2", "Q3"},
			"series": []any{
				map[string]any{
					"name":   "Revenue",
					"values": []any{0.0, 0.0, 0.0},
				},
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingAllZeroSeries)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingAllZeroSeries, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
}

func TestBarChart_ValueFormatBehaviorAndFindingsReachRenderOutput(t *testing.T) {
	tests := []struct {
		name        string
		values      []any
		format      *ValueFormatSpec
		wantLabel   string
		wantFinding string
	}{
		{name: "fractional percent scales with distinct auto precision", values: []any{0.412, 0.408, 0.401}, format: &ValueFormatSpec{Style: "percent"}, wantLabel: "41.2%"},
		{name: "already-scaled percent warns", values: []any{41.2, 40.8, 40.1}, format: &ValueFormatSpec{Style: "percent", Decimals: intPtrVF(1)}, wantLabel: "41.2%", wantFinding: FindingPercentScaleAmbiguous},
		{name: "currency defaults visibly and warns", values: []any{412.0, 408.0, 401.0}, format: &ValueFormatSpec{Style: "currency"}, wantLabel: "¤412", wantFinding: FindingCurrencyPrefixDefaulted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &RequestEnvelope{
				Type: "bar_chart",
				Data: map[string]any{
					"categories": []any{"A", "B", "C"},
					"series":     []any{map[string]any{"name": "Rate", "values": tt.values}},
				},
				Style:  StyleSpec{ShowValues: true, ValueFormat: tt.format},
				Output: OutputSpec{Width: 800, Height: 600},
			}
			output, err := RenderMultiFormatWithFindings(req, "svg")
			if err != nil {
				t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
			}
			if !strings.Contains(string(output.SVG.Bytes()), tt.wantLabel) {
				t.Errorf("SVG does not contain formatted label %q", tt.wantLabel)
			}
			found := findFindingByCode(output.Findings, tt.wantFinding)
			if tt.wantFinding == "" && found != nil {
				t.Errorf("unexpected finding %+v", found)
			}
			if tt.wantFinding != "" && found == nil {
				t.Errorf("missing finding %q in %+v", tt.wantFinding, output.Findings)
			}
		})
	}
}

func TestPieAndDonutValueFormatLabelsAndFindings(t *testing.T) {
	for _, chartType := range []string{"pie_chart", "donut_chart"} {
		for _, tc := range []struct {
			name        string
			values      []any
			format      *ValueFormatSpec
			wantLabel   string
			wantFinding string
		}{
			{name: "default share", wantLabel: "40%"},
			{name: "percent share precision", format: &ValueFormatSpec{Style: "percent", Decimals: intPtrVF(1)}, wantLabel: "40.0%"},
			{name: "raw currency", format: &ValueFormatSpec{Style: "currency", Prefix: "€"}, wantLabel: "€20"},
			{name: "raw compact", values: []any{20000.0, 30000.0}, format: &ValueFormatSpec{Style: "compact"}, wantLabel: "20K"},
			{name: "raw prefix and suffix", format: &ValueFormatSpec{Style: "plain", Prefix: "~", Suffix: " units"}, wantLabel: "~20 units"},
			{name: "currency finding matches default label", format: &ValueFormatSpec{Style: "currency"}, wantLabel: "¤20", wantFinding: FindingCurrencyPrefixDefaulted},
		} {
			t.Run(chartType+"/"+tc.name, func(t *testing.T) {
				values := tc.values
				if values == nil {
					values = []any{20.0, 30.0}
				}
				req := &RequestEnvelope{
					Type:   chartType,
					Data:   map[string]any{"categories": []any{"A", "B"}, "values": values},
					Style:  StyleSpec{ValueFormat: tc.format},
					Output: OutputSpec{Width: 800, Height: 600},
				}
				output, err := RenderMultiFormatWithFindings(req, "svg")
				if err != nil {
					t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
				}
				if !strings.Contains(string(output.SVG.Bytes()), tc.wantLabel) {
					t.Errorf("SVG does not contain formatted slice label %q", tc.wantLabel)
				}
				if tc.format != nil && tc.format.Style == "percent" && findFindingByCode(output.Findings, FindingPercentScaleAmbiguous) != nil {
					t.Errorf("share percentage unexpectedly reported raw-value scale ambiguity: %+v", output.Findings)
				}
				if tc.wantFinding != "" && findFindingByCode(output.Findings, tc.wantFinding) == nil {
					t.Errorf("missing finding %q in %+v", tc.wantFinding, output.Findings)
				}
			})
		}
	}
}

// TestBarChart_NegativeOnLogFinding verifies that a requested log axis
// reports zero values clamped to its baseline.
func TestBarChart_NegativeOnLogFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type:  "bar_chart",
		Style: StyleSpec{Scale: "log"},
		Data: map[string]any{
			"categories": []any{"A", "B", "C", "D"},
			"series": []any{
				map[string]any{
					"name":   "Wide Range",
					"values": []any{0.001, 10000.0, 0.0, 500.0},
				},
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingNegativeOnLog)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingNegativeOnLog, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindExplicitScale {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindExplicitScale)
	}
}

// TestLineChart_InvalidTimeFormatFinding verifies that a line chart with
// unparseable time_strings emits a chart.invalid_time_format finding.
func TestLineChart_InvalidTimeFormatFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type: "line_chart",
		Data: map[string]any{
			"series": []any{
				map[string]any{
					"name":         "Bad Times",
					"time_strings": []any{"not-a-date", "also-bad", "nope"},
					"values":       []any{10.0, 20.0, 30.0},
				},
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingInvalidTimeFormat)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingInvalidTimeFormat, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindReplaceValue {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindReplaceValue)
	}
}

// TestPieChart_NonZeroSum_NoFinding verifies that a pie chart with valid
// positive values does NOT emit a zero_sum_pie finding.
func TestPieChart_NonZeroSum_NoFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type: "pie_chart",
		Data: map[string]any{
			"labels": []any{"A", "B", "C"},
			"values": []any{10.0, 20.0, 30.0},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}

	found := findFindingByCode(output.Findings, FindingZeroSumPie)
	if found != nil {
		t.Errorf("did not expect %q finding for valid pie chart, got: %v", FindingZeroSumPie, found)
	}
}

// TestBarChart_WideRangeLinearFinding verifies that wide-range bars retain
// their linear encoding, show values, and offer explicit remedies.
func TestBarChart_WideRangeLinearFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type: "bar_chart",
		Data: map[string]any{
			"categories": []any{"A", "B", "C", "D"},
			"series": []any{
				map[string]any{
					"name":   "Wide Range",
					"values": []any{0.001, 10000.0, 5.0, 500.0},
				},
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingWideRangeLinear)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingWideRangeLinear, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindExplicitScale {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindExplicitScale)
	}
	if findFindingByCode(output.Findings, FindingAutoLogScaleApplied) != nil {
		t.Error("wide-range linear chart unexpectedly auto-switched to log scale")
	}
	if !strings.Contains(string(output.SVG.Bytes()), "10K") {
		t.Error("wide-range linear chart did not enable visible value labels")
	}
}

func TestBarChart_ExplicitLogAxisIsLabelled(t *testing.T) {
	for _, tc := range []struct {
		name, axisTitle, want string
	}{
		{name: "default axis", want: "Log scale"},
		{name: "named axis", axisTitle: "Revenue", want: "Revenue (log scale)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &RequestEnvelope{
				Type: "bar_chart", Style: StyleSpec{Scale: "log"},
				Data: map[string]any{
					"categories":   []any{"A", "B"},
					"series":       []any{map[string]any{"name": "S", "values": []any{1.0, 10000.0}}},
					"y_axis_title": tc.axisTitle,
				},
				Output: OutputSpec{Width: 800, Height: 600},
			}
			output, err := RenderMultiFormatWithFindings(req, "svg")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(output.SVG.Bytes()), tc.want) {
				t.Errorf("SVG does not label explicit log axis %q", tc.want)
			}
			if findFindingByCode(output.Findings, FindingWideRangeLinear) != nil {
				t.Error("explicit log scale should not trigger a linear-axis warning")
			}
		})
	}
}

func TestBarChart_ExplicitLogEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name       string
		values     []any
		wantError  string
		wantMarked bool
	}{
		{name: "equal positives", values: []any{10.0, 10.0}, wantMarked: true},
		{name: "zeros only", values: []any{0.0, 0.0}, wantError: "positive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &RequestEnvelope{
				Type: "bar_chart", Style: StyleSpec{Scale: "log"},
				Data: map[string]any{
					"categories": []any{"A", "B"},
					"series":     []any{map[string]any{"name": "S", "values": tc.values}},
				},
				Output: OutputSpec{Width: 800, Height: 600},
			}
			out, err := RenderMultiFormatWithFindings(req, "svg")
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("error = %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantMarked && (out.SVG == nil || !strings.Contains(string(out.SVG.Bytes()), "Log scale")) {
				t.Error("valid explicit log axis was not labelled")
			}
		})
	}
}

// TestBarChart_NoAutoLogScale_NoFinding verifies that a bar chart with
// a narrow value range does NOT emit auto_log_scale_applied.
func TestBarChart_NoAutoLogScale_NoFinding(t *testing.T) {
	req := &RequestEnvelope{
		Type: "bar_chart",
		Data: map[string]any{
			"categories": []any{"A", "B", "C"},
			"series": []any{
				map[string]any{
					"name":   "Narrow Range",
					"values": []any{10.0, 50.0, 30.0},
				},
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}

	found := findFindingByCode(output.Findings, FindingWideRangeLinear)
	if found != nil {
		t.Errorf("did not expect %q finding for narrow-range bar chart, got: %v", FindingWideRangeLinear, found)
	}
}

// Nominal category labels identify bars and must never be silently thinned.
func TestBarChart_DenseNominalLabelsRequireSplit(t *testing.T) {
	cats := make([]any, 40)
	vals := make([]any, 40)
	for i := range cats {
		cats[i] = "Category " + string(rune('A'+i%26)) + string(rune('0'+i/26))
		vals[i] = float64(i + 1)
	}

	req := &RequestEnvelope{
		Type: "bar_chart",
		Data: map[string]any{
			"categories": cats,
			"series": []any{
				map[string]any{
					"name":   "Dense",
					"values": vals,
				},
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}
	svg := output.SVG.String()
	for _, category := range cats {
		if !strings.Contains(svg, category.(string)) {
			t.Errorf("nominal category %q is missing from the rendered axis", category)
		}
	}

	if got := findFindingByCode(output.Findings, FindingTickThinned); got != nil {
		t.Errorf("nominal axis must not thin labels: %+v", got)
	}
	found := findFindingByCode(output.Findings, FindingCapacityExceeded)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingCapacityExceeded, output.Findings)
	}
	if found.Severity != "shrink_or_split" {
		t.Errorf("severity = %q, want shrink_or_split", found.Severity)
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindReduceItems {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindReduceItems)
	}
}

func TestBarChart_MostLongCategoryLabelsRequireRepair(t *testing.T) {
	categories := make([]any, 14)
	values := make([]any, 14)
	for i := range categories {
		categories[i] = fmt.Sprintf("Category number %d with a long name", i+1)
		values[i] = float64(i + 1)
	}
	req := &RequestEnvelope{
		Type: "bar_chart",
		Data: map[string]any{
			"categories": categories,
			"series":     []any{map[string]any{"name": "S", "values": values}},
		},
		Output: OutputSpec{Width: 800, Height: 360},
	}
	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatal(err)
	}
	finding := findFindingByCode(output.Findings, FindingLabelEllipsized)
	if finding == nil || finding.Severity != "shrink_or_split" {
		t.Fatalf("mostly ellipsized categories must require repair, got %+v", output.Findings)
	}
	if got := findFindingByCode(output.Findings, FindingTickThinned); got != nil {
		t.Errorf("nominal axis was thinned: %+v", got)
	}
}

// TestTruncateText_EmitsEllipsizedFinding verifies that TruncateText emits
// a chart.label_ellipsized finding when text is truncated with ellipsis.
func TestTruncateText_EmitsEllipsizedFinding(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	text := "This is a very long label that will need to be truncated"

	result, _ := b.TruncateText(text, 40, TextOverflowEllipsis)
	if result == text {
		t.Skip("text fits without truncation at this width")
	}

	found := findFindingByCode(b.Findings(), FindingLabelEllipsized)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingLabelEllipsized, b.Findings())
	}
	if found.Severity != "info" {
		t.Errorf("severity = %q, want %q", found.Severity, "info")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindTruncateOrSplit {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindTruncateOrSplit)
	}
}

// TestTruncateText_EmitsClippedFinding verifies that TruncateText emits
// a chart.label_clipped finding when text is hard-clipped.
func TestTruncateText_EmitsClippedFinding(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	text := "This is a very long label that will need to be clipped"

	result, _ := b.TruncateText(text, 40, TextOverflowClip)
	if result == text {
		t.Skip("text fits without truncation at this width")
	}

	found := findFindingByCode(b.Findings(), FindingLabelClipped)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingLabelClipped, b.Findings())
	}
	if found.Severity != "info" {
		t.Errorf("severity = %q, want %q", found.Severity, "info")
	}
}

// TestTruncateText_NoFindingWhenFits verifies that TruncateText does NOT emit
// a finding when text fits without truncation.
func TestTruncateText_NoFindingWhenFits(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	text := "Hi"

	b.TruncateText(text, 500, TextOverflowEllipsis)

	if len(b.Findings()) > 0 {
		t.Errorf("expected no findings for text that fits, got: %v", b.Findings())
	}
}

// TestLabelFit_EmitsTruncatedFinding verifies that LabelFitStrategy.Fit
// emits a chart.label_truncated finding when text is truncated as last resort.
func TestLabelFit_EmitsTruncatedFinding(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	strategy := LabelFitStrategy{
		PreferredSize: 12,
		MinSize:       6,
		AllowWrap:     false,
	}

	// Very narrow width forces truncation
	result := strategy.Fit(b, "This is a label that definitely does not fit in tiny space", 30, 0)
	if result.DisplayText == "This is a label that definitely does not fit in tiny space" {
		t.Skip("text fits without truncation")
	}

	found := findFindingByCode(b.Findings(), FindingLabelTruncated)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingLabelTruncated, b.Findings())
	}
	if found.Severity != "info" {
		t.Errorf("severity = %q, want %q", found.Severity, "info")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindTruncateOrSplit {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindTruncateOrSplit)
	}
}

// TestLegendGridOverflow_EmitsFinding verifies that when legend items are
// dropped due to insufficient height, a chart.legend_overflow_dropped finding
// is emitted.
func TestLegendGridOverflow_EmitsFinding(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	style := b.StyleGuide()
	config := PresentationPieLegendConfig(style)

	labels := []string{"A", "B", "C", "D", "E", "F", "G", "H"}
	legend := NewLegend(b, config)
	var items []LegendItem
	for _, label := range labels {
		items = append(items, LegendItem{Label: label})
	}
	legend.SetItems(items)

	// Very small height forces overflow
	bounds := Rect{X: 10, Y: 200, W: 380, H: 15}
	legend.Draw(bounds)

	found := findFindingByCode(b.Findings(), FindingLegendOverflowDropped)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingLegendOverflowDropped, b.Findings())
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindReduceItems {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindReduceItems)
	}
}

// TestLegendVerticalOverflow_EmitsFinding verifies that vertical legend layout
// emits a chart.legend_overflow_dropped finding when items are dropped.
func TestLegendVerticalOverflow_EmitsFinding(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	config := DefaultLegendConfig()
	config.Layout = LegendLayoutVertical

	labels := []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon"}
	legend := NewLegend(b, config)
	var items []LegendItem
	for _, label := range labels {
		items = append(items, LegendItem{Label: label})
	}
	legend.SetItems(items)

	// Very small height forces overflow
	bounds := Rect{X: 10, Y: 200, W: 380, H: 20}
	legend.Draw(bounds)

	found := findFindingByCode(b.Findings(), FindingLegendOverflowDropped)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingLegendOverflowDropped, b.Findings())
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
}

// TestLegendNoOverflow_NoFinding verifies that when all legend items fit,
// no chart.legend_overflow_dropped finding is emitted.
func TestLegendNoOverflow_NoFinding(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	config := DefaultLegendConfig()

	legend := NewLegend(b, config)
	legend.SetItems([]LegendItem{{Label: "A"}, {Label: "B"}})

	bounds := Rect{X: 10, Y: 10, W: 380, H: 280}
	legend.Draw(bounds)

	found := findFindingByCode(b.Findings(), FindingLegendOverflowDropped)
	if found != nil {
		t.Errorf("did not expect %q finding when all items fit, got: %v", FindingLegendOverflowDropped, found)
	}
}

// TestScatterChart_LabelSkippedFinding verifies that when scatter labels
// cannot be placed due to collision with all 4 candidate positions, a
// chart.scatter_label_skipped finding is emitted.
func TestScatterChart_LabelSkippedFinding(t *testing.T) {
	// Create many overlapping points with labels to force collisions.
	values := make([]any, 30)
	xValues := make([]any, 30)
	labels := make([]any, 30)
	for i := 0; i < 30; i++ {
		values[i] = 50.0  // All at the same Y
		xValues[i] = 50.0 // All at the same X — maximum collision
		labels[i] = "Label" + string(rune('A'+i%26))
	}

	req := &RequestEnvelope{
		Type: "scatter_chart",
		Data: map[string]any{
			"series": []any{
				map[string]any{
					"name":     "Cluster",
					"values":   values,
					"x_values": xValues,
					"labels":   labels,
				},
			},
		},
		Output: OutputSpec{Width: 200, Height: 200},
		Style:  StyleSpec{ShowValues: true},
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingScatterLabelSkipped)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingScatterLabelSkipped, output.Findings)
	}
	if found.Severity != "info" {
		t.Errorf("severity = %q, want %q", found.Severity, "info")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindIncreaseCanvas {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindIncreaseCanvas)
	}
}

// TestCapacityExceeded_TooManySeries verifies that a chart with more than
// MaxSeries series emits a chart.capacity_exceeded finding.
func TestCapacityExceeded_TooManySeries(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	b.CheckChartCapacity(core.MaxSeries+1, 5)

	found := findFindingByCode(b.Findings(), FindingCapacityExceeded)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingCapacityExceeded, b.Findings())
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindReduceItems {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindReduceItems)
	}
}

// TestCapacityExceeded_NoFindingUnderLimit verifies that a chart within
// capacity limits does NOT emit a capacity_exceeded finding.
func TestCapacityExceeded_NoFindingUnderLimit(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	b.CheckChartCapacity(5, 10)

	found := findFindingByCode(b.Findings(), FindingCapacityExceeded)
	if found != nil {
		t.Errorf("did not expect %q finding within limits, got: %v", FindingCapacityExceeded, found)
	}
}

// TestRenderMultiFormat_StrictFitRefusal_Parity verifies that the legacy
// RenderMultiFormat entry point honors strict-fit refusal identically to
// RenderMultiFormatWithFindings. Regression test for bd
// go-slide-creator-ehe2: previously renderMultiFormat dropped the builder
// and bypassed the strict-fit refuse-severity gate, so any caller still on
// the non-findings API silently received output instead of an error.
func TestRenderMultiFormat_StrictFitRefusal_Parity(t *testing.T) {
	// Build a bar_chart request with more than MaxSeries series so the
	// renderer emits chart.capacity_exceeded, which the strict promotion
	// table maps to SeverityRefuse.
	series := make([]any, core.MaxSeries+1)
	values := []any{1.0, 2.0, 3.0}
	for i := range series {
		series[i] = map[string]any{
			"name":   "S" + string(rune('A'+i%26)),
			"values": values,
		}
	}
	mkReq := func() *RequestEnvelope {
		return &RequestEnvelope{
			Type: "bar_chart",
			Data: map[string]any{
				"categories": []any{"Q1", "Q2", "Q3"},
				"series":     series,
			},
			Output: OutputSpec{Width: 800, Height: 600, StrictFit: "strict"},
		}
	}

	// Findings variant: must refuse with an error.
	out, err := RenderMultiFormatWithFindings(mkReq(), "svg")
	if err == nil {
		t.Fatalf("RenderMultiFormatWithFindings: expected strict-fit refusal error, got nil (findings=%v)", out.Findings)
	}
	if found := findFindingByCode(out.Findings, FindingCapacityExceeded); found == nil || found.Severity != core.SeverityRefuse {
		t.Fatalf("WithFindings: expected %q at severity %q, got findings=%v", FindingCapacityExceeded, core.SeverityRefuse, out.Findings)
	}

	// Legacy variant: must also refuse with an error (parity check).
	if _, err := RenderMultiFormat(mkReq(), "svg"); err == nil {
		t.Fatal("RenderMultiFormat: expected strict-fit refusal error, got nil")
	}
}

// TestGanttOverflow_EmitsOverflowSuppressed verifies that a gantt chart with
// more rows than fit in the canvas emits a chart.overflow_suppressed finding.
func TestGanttOverflow_EmitsOverflowSuppressed(t *testing.T) {
	// Create many tasks to force overflow in a small canvas.
	tasks := make([]any, 30)
	for i := 0; i < 30; i++ {
		tasks[i] = map[string]any{
			"id":    string(rune('A' + i%26)),
			"name":  "Task " + string(rune('A'+i%26)),
			"start": "2024-01-01",
			"end":   "2024-01-15",
		}
	}

	req := &RequestEnvelope{
		Type: "gantt",
		Data: map[string]any{
			"tasks": tasks,
		},
		Output: OutputSpec{Width: 400, Height: 100}, // very short
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingOverflowSuppressed)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingOverflowSuppressed, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
	if found.Fix == nil {
		t.Error("expected Fix to be non-nil")
	} else if found.Fix.Kind != FixKindReduceItems {
		t.Errorf("Fix.Kind = %q, want %q", found.Fix.Kind, FixKindReduceItems)
	}
}

// TestOrgChartOverflow_EmitsOverflowSuppressed verifies that an org chart with
// siblings exceeding MaxVisibleSiblings emits a chart.overflow_suppressed finding.
func TestOrgChartOverflow_EmitsOverflowSuppressed(t *testing.T) {
	// Create an org chart with many children under one parent.
	children := make([]any, 15)
	for i := 0; i < 15; i++ {
		children[i] = map[string]any{
			"name":  "Employee " + string(rune('A'+i%26)),
			"title": "Staff",
		}
	}

	req := &RequestEnvelope{
		Type: "org_chart",
		Data: map[string]any{
			"root": map[string]any{
				"name":     "CEO",
				"title":    "Chief Executive",
				"children": children,
			},
		},
		Output: OutputSpec{Width: 400, Height: 300},
		// Default MaxVisibleSiblings is 9; 15 children triggers collapsing.
	}

	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("RenderMultiFormatWithFindings() error = %v", err)
	}
	if output.SVG == nil {
		t.Fatal("expected SVG output")
	}

	found := findFindingByCode(output.Findings, FindingOverflowSuppressed)
	if found == nil {
		t.Fatalf("expected finding with code %q, got findings: %v", FindingOverflowSuppressed, output.Findings)
	}
	if found.Severity != "warning" {
		t.Errorf("severity = %q, want %q", found.Severity, "warning")
	}
}

// findFindingByCode returns the first Finding with the given code, or nil.
func findFindingByCode(findings []Finding, code string) *Finding {
	for i := range findings {
		if findings[i].Code == code {
			return &findings[i]
		}
	}
	return nil
}
