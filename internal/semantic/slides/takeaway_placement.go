package slides

import (
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Takeaway placements (go-slide-creator-7m8fu). Every slide's conclusion used
// to be one device, the band under the content; a slide now says where its
// conclusion goes, and chart_insight defaults to the side.
const (
	// PlacementBand is the line under the content.
	PlacementBand = patterns.TakeawayPlacementBand
	// PlacementBeside is a callout next to the exhibit; on a chart_insight,
	// the lead line of the insights panel.
	PlacementBeside = patterns.TakeawayPlacementBeside
	// PlacementAnnotation draws the conclusion on the chart, as a callout
	// anchored to a data point.
	PlacementAnnotation = "annotation"
)

// TakeawayPlacements lists the values takeaway_placement accepts.
var TakeawayPlacements = []string{PlacementBand, PlacementBeside, PlacementAnnotation}

// AnnotationMaxChars is the longest takeaway drawn on a chart: a callout
// wraps to a few short lines inside the plot, and a longer sentence would
// cover the data it points at.
const AnnotationMaxChars = 90

// RequestedTakeawayPlacement is the slide's authored takeaway_placement,
// lower-cased and trimmed; "" when it is unset.
func RequestedTakeawayPlacement(body map[string]any) string {
	return strings.ToLower(strings.TrimSpace(strField(body, "takeaway_placement")))
}

// annotatableChartTypes are the chart types whose renderer draws callout
// annotations against a category axis and a value axis.
var annotatableChartTypes = map[string]bool{
	"bar": true, "bar_chart": true, "column": true,
	"line": true, "line_chart": true,
	"grouped_bar": true, "grouped_bar_chart": true,
}

// ChartTakesAnnotation reports whether the slide's chart can carry a callout
// annotation: a renderable bar or line chart drawn upright.
func ChartTakesAnnotation(body map[string]any) bool {
	spec := chartSpec(body)
	if spec == nil || !annotatableChartTypes[strings.ToLower(spec.Type)] {
		return false
	}
	orientation, _ := spec.Data["orientation"].(string)
	return !strings.EqualFold(orientation, "horizontal")
}

// ChartTakeawayPlacement resolves where a chart_insight draws its takeaway:
// the authored takeaway_placement, or beside when there is none. reason is
// set when the slide cannot take that placement and names why; the placement
// returned is then the one it takes instead (annotation gives way to beside,
// beside to band).
//
// Beside, the takeaway is the so-what of the insights panel, at its head. It
// gives way to the band when the panel's callout is already taken by a
// distinct insight, when the slide is the native two-column fallback, or when
// the text is over the callout's budget.
func ChartTakeawayPlacement(body map[string]any) (placement, reason string) {
	takeaway := strField(body, "takeaway")
	if takeaway == "" {
		return PlacementBand, ""
	}
	requested := RequestedTakeawayPlacement(body)
	switch requested {
	case PlacementBand:
		return PlacementBand, ""
	case PlacementAnnotation:
		_, why := chartTakeawayAnnotation(body)
		if why == "" {
			return PlacementAnnotation, ""
		}
		reason = why
	}
	if why := chartBesideProblem(body, takeaway); why != "" {
		if reason == "" && requested != PlacementBeside {
			// The default placement gives way without comment.
			return PlacementBand, ""
		}
		if reason != "" {
			why = reason + "; " + why
		}
		return PlacementBand, why
	}
	return PlacementBeside, reason
}

// chartBesideProblem says why the takeaway cannot lead the insights panel
// ("" when it can).
func chartBesideProblem(body map[string]any, takeaway string) string {
	if chartSpec(body) == nil {
		return "the slide has no chart to set it beside"
	}
	if strField(body, "layout") == "two-column" {
		return "the two-column layout has no insights panel to lead"
	}
	insights, field := chartInsights(body)
	switch {
	case len(insights) == 0:
		return "" // the lone callout beside the chart
	case len(insights) > ChartInsightMaxInsights:
		return fmt.Sprintf("more than %d insights make this a two-column slide with no panel to lead", ChartInsightMaxInsights)
	case field == "insight":
		return "insight is already the callout beside the chart"
	}
	if insight := strField(body, "insight"); insight != "" && !containsFold(insights, insight) {
		return "insight is already the panel's callout"
	}
	if n := utf8.RuneCountInString(takeaway); n > chartSoWhatMax {
		return fmt.Sprintf("the takeaway is %d characters and the panel's callout holds %d", n, chartSoWhatMax)
	}
	total := utf8.RuneCountInString(takeaway)
	for _, insight := range insights {
		total += utf8.RuneCountInString(insight)
	}
	if total > chartLeadPanelMaxChars {
		return fmt.Sprintf("the insights and the takeaway are %d characters together and the panel holds about %d with a lead line", total, chartLeadPanelMaxChars)
	}
	return ""
}

// chartLeadPanelMaxChars is what the insights panel holds at readable sizes
// when the takeaway leads it: the lead line takes the height of about two
// insight lines, so a panel that was full under a band takeaway keeps the
// band.
const chartLeadPanelMaxChars = 300

// chartSoWhatMax mirrors chart-insights-split's so_what budget.
const chartSoWhatMax = 160

func containsFold(list []string, s string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(s)) {
			return true
		}
	}
	return false
}

// TakeawayAnchor is the data point a chart annotation points at.
type TakeawayAnchor struct {
	Category string
	Series   string
}

// takeawayAnchor reads takeaway_anchor: a category label, or
// {category, series}.
func takeawayAnchor(body map[string]any) TakeawayAnchor {
	switch v := body["takeaway_anchor"].(type) {
	case string:
		return TakeawayAnchor{Category: strings.TrimSpace(v)}
	case map[string]any:
		return TakeawayAnchor{Category: strings.TrimSpace(strField(v, "category")), Series: strings.TrimSpace(strField(v, "series"))}
	}
	return TakeawayAnchor{}
}

// chartPoints reads the categories and series of a category chart.
func chartPoints(data map[string]any) (categories []string, names []string, values [][]float64) {
	for _, key := range []string{"categories", "labels", "x_labels"} {
		if list, ok := data[key].([]any); ok && len(list) > 0 {
			for _, c := range list {
				categories = append(categories, strings.TrimSpace(fmt.Sprint(c)))
			}
			break
		}
	}
	series, _ := data["series"].([]any)
	for _, raw := range series {
		s, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		list, _ := s["values"].([]any)
		row := make([]float64, 0, len(list))
		for _, v := range list {
			n, _ := numberValue(v)
			row = append(row, n)
		}
		names = append(names, strings.TrimSpace(strField(s, "name")))
		values = append(values, row)
	}
	return categories, names, values
}

func numberValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func indexFold(list []string, s string) int {
	for i, item := range list {
		if strings.EqualFold(item, s) {
			return i
		}
	}
	return -1
}

// TakeawayAnchorProblem says which part of an authored takeaway_anchor names
// nothing on the slide's chart: field is "category" or "series" and allowed
// the names it could have been. field is "" when the anchor resolves, is not
// set, or the slide has no annotatable chart.
func TakeawayAnchorProblem(body map[string]any) (field string, allowed []string) {
	anchor := takeawayAnchor(body)
	spec := chartSpec(body)
	if spec == nil || (anchor.Category == "" && anchor.Series == "") {
		return "", nil
	}
	categories, names, _ := chartPoints(spec.Data)
	if anchor.Category != "" && indexFold(categories, anchor.Category) < 0 {
		return "category", categories
	}
	if anchor.Series != "" && indexFold(names, anchor.Series) < 0 {
		return "series", names
	}
	return "", nil
}

// chartTakeawayAnnotation builds the callout annotation that draws the
// slide's takeaway on its chart, anchored to takeaway_anchor — or, without
// one, to the highlighted category, else the last. why is set (and the
// annotation nil) when the chart cannot carry it.
func chartTakeawayAnnotation(body map[string]any) (annotation map[string]any, why string) {
	takeaway := strField(body, "takeaway")
	if !ChartTakesAnnotation(body) {
		return nil, "only an upright bar or line chart takes a callout annotation"
	}
	if n := utf8.RuneCountInString(takeaway); n > AnnotationMaxChars {
		return nil, fmt.Sprintf("the takeaway is %d characters and a chart callout holds %d", n, AnnotationMaxChars)
	}
	data := chartSpec(body).Data
	categories, names, values := chartPoints(data)
	if len(categories) == 0 || len(values) == 0 {
		return nil, "the chart has no categories and series to anchor a callout to"
	}
	anchor := takeawayAnchor(body)
	series := 0
	if i := indexFold(names, anchor.Series); anchor.Series != "" && i >= 0 {
		series = i
	} else if i, ok := highlightIndex(data, names); ok && len(values) > 1 {
		// A multi-series highlight names the series the slide is about.
		series = i
	}
	category := len(categories) - 1
	if i := indexFold(categories, anchor.Category); anchor.Category != "" && i >= 0 {
		category = i
	} else if i, ok := highlightIndex(data, categories); ok && len(values) == 1 {
		category = i
	}
	if category >= len(values[series]) {
		return nil, "the anchored series has no value at that category"
	}
	return map[string]any{
		"kind": "callout", "x": category, "y": values[series][category],
		"text": takeaway, "emphasis": true,
	}, ""
}

// highlightIndex resolves the first entry of data.highlight (an index or a
// name) against names.
func highlightIndex(data map[string]any, names []string) (int, bool) {
	list, _ := data["highlight"].([]any)
	if len(list) == 0 {
		return 0, false
	}
	switch v := list[0].(type) {
	case string:
		if i := indexFold(names, strings.TrimSpace(v)); i >= 0 {
			return i, true
		}
	default:
		if n, ok := numberValue(v); ok && int(n) >= 0 && int(n) < len(names) {
			return int(n), true
		}
	}
	return 0, false
}

// annotatedChart returns the chart with the takeaway callout added to a copy
// of its data: the payload the slide was authored with is not written to.
func annotatedChart(chart *types.DiagramSpec, annotation map[string]any) *types.DiagramSpec {
	out := *chart
	out.Data = maps.Clone(chart.Data)
	existing, _ := chart.Data["annotations"].([]any)
	out.Data["annotations"] = append(append([]any(nil), existing...), annotation)
	return &out
}

// ApplyBesideTakeaway marks a compiled slide's takeaway as set beside the
// exhibit and returns the source link for the field.
func ApplyBesideTakeaway(slide *deckinput.SlideInput, rawSlide, semSlide string) SourceLink {
	slide.TakeawayPlacement = PlacementBeside
	return SourceLink{RawPath: rawSlide + ".takeaway_placement", SemanticPath: semSlide + ".takeaway_placement"}
}

// BesideMaxChars is the longest takeaway set beside an exhibit: the side
// panel is a "what it means" panel of a lead sentence and up to three short
// support points (go-slide-creator-gh5tj), about a quarter of the content width
// wide, and more text than that is a paragraph there. The template's own panel
// is measured at render.
const BesideMaxChars = 280

// besideCapacity lists the kinds whose exhibit still reads on about 72% of
// the content width, with the list that sets how wide it is and the most
// entries it may hold there when beside is asked for. A kind not listed needs
// its full width.
var besideCapacity = map[string]struct {
	fields []string
	max    int
}{
	"table":         {[]string{"columns", "headers"}, 5},
	"bridge":        {[]string{"columns"}, 7},
	"kpi_snapshot":  {[]string{"kpis", "metrics"}, 4},
	"comparison":    {[]string{"columns"}, 3},
	"option_matrix": {[]string{"criteria"}, 4},
	"process":       {[]string{"steps"}, 5},
	"timeline":      {[]string{"milestones", "events", "timeline"}, 5},
	"pillars":       {[]string{"pillars"}, 4},
	"matrix_2x2":    {},
	"risk_heatmap":  {},
	"architecture":  {},
	"org":           {},
}

// besideDefault lists the exhibit kinds whose takeaway is drawn beside the
// exhibit when the slide does not say (go-slide-creator-gh5tj), with the most
// entries the exhibit holds and still reads on the narrowed column. Narrower
// than besideCapacity: an authored beside may squeeze an exhibit to its limit,
// the default keeps it comfortable. A kind not listed (a timeline, an org
// chart, a roadmap, a process strip, a plain list) keeps the band by default.
var besideDefault = map[string]int{
	"table": 4, "bridge": 5, "comparison": 3, "option_matrix": 3,
	"pillars": 3, "matrix_2x2": 0, "risk_heatmap": 0, "architecture": 0,
}

// DefaultBesideProblem says why a slide that did not ask for beside keeps the
// band ("" when its takeaway is drawn beside by default): the kind is not an
// exhibit that narrows well, or the exhibit is wide enough that the side panel
// would squeeze it under its readable size. An explicit takeaway_placement of
// band is the caller's.
func DefaultBesideProblem(kind string, body map[string]any) string {
	limit, ok := besideDefault[kind]
	if !ok {
		return fmt.Sprintf("a %s exhibit keeps its full width", kind)
	}
	capacity := besideCapacity[kind]
	for _, field := range capacity.fields {
		if list, isList := body[field].([]any); isList && len(list) > 0 {
			if len(list) > limit {
				return fmt.Sprintf("%d %s are too wide to narrow (default beside holds up to %d)", len(list), field, limit)
			}
			break
		}
	}
	if kind == "comparison" && comparisonTextSqueezed(body) {
		return "the text columns would be squeezed beside the takeaway"
	}
	return ""
}

// comparisonBesideMaxItems and comparisonBesideMaxChars bound the columns of a
// comparison whose takeaway goes beside them by default: beyond either, two
// columns of prose in three quarters of the width wrap into a wall of small
// type, so the takeaway goes below (go-slide-creator-vb65n).
const (
	comparisonBesideMaxItems = 4
	comparisonBesideMaxChars = 240
)

func comparisonTextSqueezed(body map[string]any) bool {
	total := 0
	for _, col := range mapList(body, "columns") {
		items := columnItems(col)
		if len(items) > comparisonBesideMaxItems {
			return true
		}
		for _, item := range items {
			total += utf8.RuneCountInString(item)
		}
	}
	return total > comparisonBesideMaxChars
}

// BesideProblem says why a slide of this kind cannot set its takeaway beside
// the exhibit ("" when it can): the kind's exhibit needs the full width, it
// holds more entries than read on the narrowed column, or the takeaway is too
// long for a side callout. chart_insight has its own rule
// (ChartTakeawayPlacement).
func BesideProblem(kind string, body map[string]any) string {
	capacity, ok := besideCapacity[kind]
	if !ok {
		return fmt.Sprintf("a %s slide needs its full width", kind)
	}
	for _, field := range capacity.fields {
		if list, isList := body[field].([]any); isList && len(list) > 0 {
			if len(list) > capacity.max {
				return fmt.Sprintf("%d %s need the full width (beside holds up to %d)", len(list), field, capacity.max)
			}
			break
		}
	}
	if n := utf8.RuneCountInString(strField(body, "takeaway")); n > BesideMaxChars {
		return fmt.Sprintf("the takeaway is %d characters and a side callout holds %d", n, BesideMaxChars)
	}
	return ""
}
