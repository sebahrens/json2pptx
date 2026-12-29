package slides

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// chartInsightsValues mirrors patterns.ChartInsightsSplitValues for emission.
type chartInsightsValues struct {
	Chart         *types.DiagramSpec `json:"chart,omitempty"`
	InsightsTitle string             `json:"insights_title,omitempty"`
	Insights      []string           `json:"insights"`
	SoWhat        string             `json:"so_what,omitempty"`
	Source        string             `json:"source,omitempty"`
}

// ChartInsightMaxInsights is the insight-bullet cap of the chart-insights-split
// pattern. Beyond it the compiler degrades to a native two-column slide (chart
// beside the full insight list), so validation and the explain planner share
// this bound to stay in step with compile.
const ChartInsightMaxInsights = 6

// ChartInsightInsightCount returns the number of insight items a chart_insight
// payload will compile with, mirroring CompileChartInsight: the "insights" list
// (or the single "insight" callout) — or, when those are absent but a chart
// and a "takeaway" are present, the takeaway counts as a single insight (the
// takeaway-as-lone-insight fallback). Validation and the explain planner consult
// this so neither flags nor advertises a treatment that disagrees with compile.
func ChartInsightInsightCount(body map[string]any) int {
	insights, _ := chartInsights(body)
	if len(insights) == 0 && strField(body, "takeaway") != "" && chartSpec(body) != nil {
		if placement, _ := ChartTakeawayPlacement(body); placement == PlacementAnnotation {
			// Drawn on the chart, the takeaway is not also the callout
			// beside it: the chart takes the slide.
			return 0
		}
		return 1
	}
	return len(insights)
}

// ChartInsightPatternFeasible reports whether a chart_insight payload will
// compile to the chart-insights-split pattern rather than degrading to the
// native two-column fallback: it must resolve to 1–ChartInsightMaxInsights
// usable insight items (bullets or a lone callout).
func ChartInsightPatternFeasible(body map[string]any) bool {
	if chartLoneCallout(body, strField(body, "takeaway")) != "" {
		return false
	}
	n := ChartInsightInsightCount(body)
	return n >= 1 && n <= ChartInsightMaxInsights
}

// CompileChartInsight compiles a chart-insight slide. When the payload exposes
// 1–ChartInsightMaxInsights insight items it emits a chart-insights-split
// pattern (left chart panel + right insights), including the chart only when it
// carries a type and a non-empty data payload — the pattern renders insights
// full-width otherwise. Without usable insights (or beyond the cap) it degrades
// to a native two-column (chart + insights) or content slide so the deck still
// compiles without losing either.
func CompileChartInsight(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	placement := placeChartTakeaway(&in)
	insights, insightsField := chartInsightItems(in)

	// A lone insight that IS the takeaway would print the same sentence twice:
	// once in the pattern and once verbatim in the takeaway bar. The pattern
	// carries the slide's content, so the band is what gives way
	// (go-slide-creator-pyxn).
	in.Takeaway = dropDuplicateTakeaway(in.Takeaway, insights)

	if in.Override.Layout != "two-column" {
		if callout := chartLoneCallout(in.Body, in.Takeaway); callout != "" {
			return compileChartCallout(in, callout)
		}
	}

	if len(insights) == 0 || len(insights) > ChartInsightMaxInsights || in.Override.Layout == "two-column" {
		return compileChartFallback(in, insights, insightsField)
	}

	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	var links []SourceLink

	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}

	vals := chartInsightsValues{Insights: insights, InsightsTitle: strField(in.Body, "insights_title")}
	if insightsField == "insight" || insightsField == "takeaway" {
		// A single implication is a callout, not a one-item list headed
		// "Key Insights". The pattern accepts callout-only content.
		vals.Insights = []string{}
		vals.SoWhat = insights[0]
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.so_what",
			SemanticPath: in.semSlide() + "." + insightsField,
		})
	}
	if insight := strField(in.Body, "insight"); insight != "" && insightsField == "insights" {
		// When an author supplies both evidence bullets and one implication,
		// the scalar insight is the callout, not another copy in the footer.
		duplicate := false
		for _, bullet := range insights {
			if strings.EqualFold(strings.TrimSpace(bullet), strings.TrimSpace(insight)) {
				duplicate = true
				break
			}
		}
		if duplicate && strField(in.Body, "takeaway") == "" && in.Takeaway == insight {
			// The scalar alias is already one of the evidence bullets.
			// Do not reprint it in the footer, even for a multi-bullet list.
			in.Takeaway = ""
		} else if !duplicate {
			vals.SoWhat = insight
			links = append(links, SourceLink{
				RawPath:      in.rawSlide() + ".pattern.values.so_what",
				SemanticPath: in.semSlide() + ".insight",
			})
			if strField(in.Body, "takeaway") == "" && in.Takeaway == insight {
				in.Takeaway = ""
			}
		}
	}
	lead := false
	if link, ok := leadChartTakeaway(&in, &vals, placement); ok {
		lead = true
		links = append(links, link)
	}
	if chart := in.chart(); chart != nil {
		vals.Chart = chart
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.chart",
			SemanticPath: in.semSlide() + ".chart",
		})
	}
	if src := strField(in.Body, "source"); src != "" {
		vals.Source = src
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.source",
			SemanticPath: in.semSlide() + ".source",
		})
	}

	encoded, err := json.Marshal(vals)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal chart-insights-split values: %w", err)
	}
	slide.Pattern = &deckinput.PatternInput{
		Name:   "chart-insights-split",
		Values: encoded,
	}
	slide.Pattern.Overrides, err = json.Marshal(patterns.ChartInsightsSplitOverrides{TitleSize: 14, BulletSize: 14, SoWhatLead: lead})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal chart-insight design defaults: %w", err)
	}
	if len(vals.Insights) > 0 {
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.insights",
			SemanticPath: in.semSlide() + "." + insightsField,
		})
	}

	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// chartLoneCallout is the one sentence of a chart_insight that has a chart and
// no insight bullets: the scalar "insight", else the takeaway. It is "" when
// the slide keeps chart-insights-split: there are bullets, "insight" and a
// different takeaway are both authored (one beside, one in the band), the
// takeaway is asked for in the band or drawn on the chart, or the sentence is
// longer than the callout budget.
func chartLoneCallout(body map[string]any, takeaway string) string {
	if chartSpec(body) == nil || strField(body, "layout") == "two-column" {
		return ""
	}
	insights, field := chartInsights(body)
	switch {
	case field == "insight" && len(insights) == 1:
		if takeaway != "" && !strings.EqualFold(strings.TrimSpace(takeaway), strings.TrimSpace(insights[0])) {
			if placement, _ := ChartTakeawayPlacement(body); placement != PlacementAnnotation {
				return ""
			}
		}
		takeaway = insights[0]
	case len(insights) != 0:
		return ""
	default:
		if placement, _ := ChartTakeawayPlacement(body); placement != PlacementBeside {
			return ""
		}
		takeaway = strField(body, "takeaway")
	}
	if utf8.RuneCountInString(takeaway) > chartSoWhatMax {
		return ""
	}
	return takeaway
}

// compileChartCallout draws a chart with its lone sentence as a native chart
// slide whose takeaway is set beside it, so it is the same full-height panel
// every other exhibit gets (go-slide-creator-dqtmb). takeaway_placement: band
// keeps an "insight" in the band.
func compileChartCallout(in Input, callout string) (*deckinput.SlideInput, []SourceLink, error) {
	in.Takeaway = callout
	slide, links, err := compileChartFallback(in, nil, "")
	if err != nil {
		return nil, nil, err
	}
	slide.SlideType, slide.LayoutID = "content", "content"
	for i := range slide.Content {
		if d := slide.Content[i].DiagramValue; d != nil {
			chart := *d
			// One series has no legend, so its name captions the plot.
			if chart.Title == "" {
				if _, names, _ := chartPoints(chart.Data); len(names) == 1 {
					chart.Title = names[0]
				}
			}
			slide.Content[i].DiagramValue = &chart
		}
	}
	if RequestedTakeawayPlacement(in.Body) != PlacementBand {
		links = append(links, ApplyBesideTakeaway(slide, in.rawSlide(), in.semSlide()))
	}
	return slide, links, nil
}

// placeChartTakeaway resolves where a chart_insight's takeaway goes: on the
// chart, at the head of the insights panel, or in the band
// (go-slide-creator-7m8fu). An annotation is recorded on the input, whose
// band takeaway it replaces.
func placeChartTakeaway(in *Input) string {
	placement, _ := ChartTakeawayPlacement(in.Body)
	if in.Override.Layout == "two-column" && placement == PlacementBeside {
		placement = PlacementBand
	}
	if placement == PlacementAnnotation {
		in.annotation, _ = chartTakeawayAnnotation(in.Body)
		in.Takeaway = ""
	}
	return placement
}

// leadChartTakeaway moves an authored takeaway to the head of the insights
// panel when the slide places it beside the chart: the conclusion leads the
// panel that argues it, and no band repeats the device under the slide.
func leadChartTakeaway(in *Input, vals *chartInsightsValues, placement string) (SourceLink, bool) {
	if placement != PlacementBeside || len(vals.Insights) == 0 || vals.SoWhat != "" ||
		in.Takeaway == "" || in.Takeaway != strField(in.Body, "takeaway") {
		return SourceLink{}, false
	}
	vals.SoWhat = in.Takeaway
	in.Takeaway = ""
	return SourceLink{RawPath: in.rawSlide() + ".pattern.values.so_what", SemanticPath: in.semSlide() + ".takeaway"}, true
}

// chartInsightItems returns the insight items a chart_insight compiles with
// and the semantic field they came from.
//
// A chart_insight may carry a usable chart and a takeaway but no explicit
// insight bullets. The content fallback cannot render a chart, so without this
// the chart silently disappears even though validation passed. The takeaway
// stands in as the single insight so the chart-insights-split pattern still
// emits the chart. Like a scalar "insight" it becomes the pattern's so-what
// callout: filed as a lone bullet under "Key Insights" it left the slide with
// no stated implication, and the deck was refused with takeaway_missing for a
// takeaway the author had written (go-slide-creator-5ba5m).
//
// Asked for as two-column, or with takeaway_placement band, there is nothing
// to put beside the chart: the items stay empty, the chart takes the slide and
// the takeaway stays its band (go-slide-creator-tx871).
func chartInsightItems(in Input) ([]string, string) {
	insights, field := chartInsights(in.Body)
	if len(insights) == 0 && in.Takeaway != "" && chartSpec(in.Body) != nil && in.Override.Layout != "two-column" &&
		RequestedTakeawayPlacement(in.Body) != PlacementBand {
		return []string{in.Takeaway}, "takeaway"
	}
	return insights, field
}

// dropDuplicateTakeaway returns "" when the takeaway is the slide's only
// insight — the same sentence in two places on one slide is not emphasis, it
// reads as a mistake. A takeaway that summarises SEVERAL insights is kept: it
// is saying something the bullets do not.
func dropDuplicateTakeaway(takeaway string, insights []string) string {
	if takeaway == "" || len(insights) != 1 {
		return takeaway
	}
	if strings.EqualFold(strings.TrimSpace(insights[0]), strings.TrimSpace(takeaway)) {
		return ""
	}
	return takeaway
}

// ChartInsightFallbackSlideType returns the native slide_type the density
// fallback compiles to: a two-column slide (chart left in "body", insights
// right in "body_2") when a renderable chart is present, so both survive, or a
// plain content slide when there is no chart. The explain planner consults this
// so its alternative stays in step with compile.
func ChartInsightFallbackSlideType(body map[string]any) string {
	if chartSpec(body) == nil {
		return "content"
	}
	if insights, _ := chartInsights(body); len(insights) == 0 && strField(body, "takeaway") != "" {
		// A chart and a takeaway, nothing for a second column: the chart takes
		// the slide and the takeaway stays in its band.
		return "content"
	}
	return "two-column"
}

// compileChartFallback renders the title, every insight bullet, the chart (when
// renderable) and the takeaway when the chart-insights-split shape does not fit.
// With a chart it compiles to a two-column slide — chart in "body", insights in
// "body_2" — so the two never contend for one placeholder (a one-content layout
// would resolve body_2 onto body and the chart would bury every insight).
func compileChartFallback(in Input, insights []string, insightsField string) (*deckinput.SlideInput, []SourceLink, error) {
	slide := &deckinput.SlideInput{SlideType: ChartInsightFallbackSlideType(in.Body)}
	// Pin the canonical two-column layout rather than leaving the heuristic to
	// infer it. It is resolved per template by ResolveCanonicalLayoutID, and on
	// a template whose scoring quirks pick a divider the insights land in a
	// "Section Number" placeholder and run off the slide
	// (go-slide-creator-ujya). Slides without a chart stay single-column.
	if slide.SlideType == "two-column" {
		slide.LayoutID = "two-column"
	}
	var links []SourceLink

	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}

	if len(insights) > 0 {
		placeholder := "body"
		if chartSpec(in.Body) != nil {
			placeholder = "body_2"
		}
		idx := appendContent(slide, bulletsContent(placeholder, insights))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].bullets_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + "." + insightsField,
		})
	}

	// A density fallback may change the composition, but it must not turn a
	// chart-backed claim into unsupported prose. Preserve the complete diagram
	// payload as native content and keep the insights alongside it.
	if chart := in.chart(); chart != nil {
		idx := appendContent(slide, diagramContent("body", chart))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].diagram_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".chart",
		})
	}

	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// chart is the slide's chart, carrying the takeaway callout when the
// takeaway is drawn on it.
func (in Input) chart() *types.DiagramSpec {
	chart := chartSpec(in.Body)
	if chart != nil && in.annotation != nil {
		return annotatedChart(chart, in.annotation)
	}
	return chart
}

// chartInsights collects the insight bullets from the payload, preferring the
// "insights" list, then the single "insight" string. The returned string is the
// semantic field the bullets came from.
func chartInsights(body map[string]any) ([]string, string) {
	if list, ok := stringList(body, "insights"); ok && len(list) > 0 {
		return boldInsightLeads(body, list), "insights"
	}
	if s := strField(body, "insight"); s != "" {
		return []string{s}, "insight"
	}
	return nil, "insights"
}

// boldInsightLeads sets the title of each {title, description} insight in bold
// ("**title** — description"): the lead is what a reader scans, and the plain
// join flattened it into the sentence (go-slide-creator-zsmnw). Plain string
// entries and objects without both parts keep their stringList text.
func boldInsightLeads(body map[string]any, list []string) []string {
	raw, _ := body["insights"].([]any)
	out := make([]string, 0, len(list))
	for _, e := range raw {
		if m, ok := e.(map[string]any); ok {
			lead := firstNonEmpty(strField(m, "title"), strField(m, "label"), strField(m, "name"), strField(m, "heading"))
			detail := firstNonEmpty(strField(m, "description"), strField(m, "detail"), strField(m, "summary"), strField(m, "caption"), strField(m, "body"))
			if lead != "" && detail != "" && !strings.Contains(lead, "**") {
				out = append(out, "**"+strings.TrimSpace(lead)+"** — "+strings.TrimSpace(detail))
				continue
			}
		}
		if one, ok := stringList(map[string]any{"k": []any{e}}, "k"); ok {
			out = append(out, one...)
		}
	}
	if len(out) != len(list) {
		return list
	}
	return out
}

// chartSpec builds a DiagramSpec from the payload's "chart" field, returning nil
// when no chart, no type, or no data is present (the pattern requires a typed,
// data-bearing chart to render the left panel).
func chartSpec(body map[string]any) *types.DiagramSpec {
	raw, ok := body["chart"].(map[string]any)
	if !ok {
		return nil
	}
	ctype := strField(raw, "type")
	data, hasData := raw["data"].(map[string]any)
	if ctype == "" || !hasData || len(data) == 0 {
		return nil
	}
	spec := &types.DiagramSpec{
		Type:  ctype,
		Title: strField(raw, "title"),
		Alt:   strField(raw, "alt"),
		Data:  chartDataForType(ctype, data),
	}
	if rawFormat, ok := raw["value_format"].(map[string]any); ok {
		encoded, err := json.Marshal(rawFormat)
		if err == nil {
			var format types.ValueFormatSpec
			if json.Unmarshal(encoded, &format) == nil {
				spec.Style = &types.DiagramStyle{ValueFormat: &format}
			}
		}
	}
	return spec
}

// chartDataForType accepts the obvious equivalent data shapes (go-slide-creator-dm1j1):
// a pie, donut or funnel given one series reads it as its values, and a
// waterfall reads categories as labels and one series as its values. The
// authored map is not changed.
func chartDataForType(ctype string, data map[string]any) map[string]any {
	flat := false
	switch strings.TrimSuffix(ctype, "_chart") {
	case "pie", "donut", "funnel":
		flat = true
	case "waterfall":
		flat = true
		if _, has := data["labels"]; !has {
			if cats, ok := data["categories"]; ok {
				data = withoutKey(data, "categories")
				data["labels"] = cats
			}
		}
	default:
		return data
	}
	series, _ := data["series"].([]any)
	if _, has := data["values"]; flat && !has && len(series) == 1 {
		if first, ok := series[0].(map[string]any); ok && first["values"] != nil {
			data = withoutKey(data, "series")
			data["values"] = first["values"]
		}
	}
	return data
}

func withoutKey(data map[string]any, key string) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		if k != key {
			out[k] = v
		}
	}
	return out
}
