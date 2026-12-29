package generator

import (
	"encoding/xml"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Native chart output (go-slide-creator-x6csu). With chart_output "native" a
// placeholder chart of a supported type (clustered column, line, pie) is
// written as a DrawingML chart part with an embedded workbook, so the
// recipient can edit the numbers in PowerPoint. Everything else keeps the
// picture path; a chart whose options cannot be expressed natively falls back
// to the picture and says so in a chart_native_fallback finding.

// ChartOutputNative is the GenerationRequest.ChartOutput value that asks for
// native chart parts. Any other value (including "" and "picture") keeps the
// picture path, byte-identical to a deck generated without the field.
const ChartOutputNative = "native"

// nativeChartPart is one chart part queued for writing.
type nativeChartPart struct {
	n     int
	chart *pptx.NativeChart
}

// nativeChartState is the per-run bookkeeping for native chart parts.
type nativeChartState struct {
	enabled bool
	parts   []nativeChartPart
	next    int // next part number; 0 until first use
}

func (s *nativeChartState) chartPath(n int) string {
	return "ppt/charts/chart" + strconv.Itoa(n) + ".xml"
}
func (s *nativeChartState) chartRelsPath(n int) string {
	return "ppt/charts/_rels/chart" + strconv.Itoa(n) + ".xml.rels"
}
func (s *nativeChartState) workbookName(n int) string {
	return "Microsoft_Excel_Sheet" + strconv.Itoa(n) + ".xlsx"
}

var templateChartNumRe = regexp.MustCompile(`^ppt/(?:charts/chart|embeddings/Microsoft_Excel_Sheet)(\d+)\.`)

// allocChartNumber returns the next part number, above every chart or
// workbook the template already carries.
func (ctx *singlePassContext) allocChartNumber() int {
	s := &ctx.nativeChart
	if s.next == 0 {
		s.next = 1
		for name := range ctx.templateIndex {
			if m := templateChartNumRe.FindStringSubmatch(name); m != nil {
				if n, err := strconv.Atoi(m[1]); err == nil && n >= s.next {
					s.next = n + 1
				}
			}
		}
	}
	n := s.next
	s.next++
	return n
}

// nativeChartTypes maps a diagram type to the native chart type that draws it.
var nativeChartTypes = map[string]pptx.NativeChartType{
	"bar_chart":         pptx.NativeChartColumn,
	"grouped_bar_chart": pptx.NativeChartColumn,
	"line_chart":        pptx.NativeChartLine,
	"pie_chart":         pptx.NativeChartPie,
	// The short names deck authors and the semantic compiler's chart slots
	// write; svggen resolves them to the _chart forms, so native output must
	// too. Without these a "bar" chart was silently drawn as a picture.
	"bar":         pptx.NativeChartColumn,
	"grouped_bar": pptx.NativeChartColumn,
	"line":        pptx.NativeChartLine,
	"pie":         pptx.NativeChartPie,
}

// nativeChartDataKeys are the data keys the native writer expresses, per type.
var nativeChartDataKeys = map[pptx.NativeChartType][]string{
	pptx.NativeChartColumn: {"categories", "series", "highlight", "data_labels", "y_min", "y_max", "orientation"},
	pptx.NativeChartLine:   {"categories", "series", "data_labels", "y_min", "y_max"},
	pptx.NativeChartPie:    {"categories", "labels", "values", "data_labels"},
}

// NativeChartWritten reports whether chart_output "native" writes spec as an
// editable chart part. A chart that stays a picture (an option the native
// writer cannot express) is analysed as a picture; a native one is not, since
// the picture analysis describes a drawing that is not in the deck.
func NativeChartWritten(spec *types.DiagramSpec) bool {
	if spec == nil {
		return false
	}
	chart, _, _ := nativeChartFromSpec(spec)
	return chart != nil
}

// nativeChartFromSpec converts a chart spec. ok is false when the spec is not
// a chart native output covers at all (the picture path is simply used);
// reason is non-empty when it is a supported chart type carrying an option
// the native writer cannot express (the caller reports the fallback).
func nativeChartFromSpec(spec *types.DiagramSpec) (chart *pptx.NativeChart, reason string, ok bool) {
	typ, supported := nativeChartTypes[spec.Type]
	if !supported {
		return nil, "", false
	}
	var bad []string
	for k := range spec.Data {
		if !slices.Contains(nativeChartDataKeys[typ], k) {
			bad = append(bad, k)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		return nil, "data." + strings.Join(bad, ", data.") + " cannot be drawn as a native chart", true
	}
	if o, set := spec.Data["orientation"].(string); set && o != "" && o != "vertical" {
		return nil, "data.orientation " + o + " cannot be drawn as a native chart", true
	}
	if spec.Style != nil && len(spec.Style.Colors) > 0 {
		return nil, "style.colors are hex colours; a native chart takes the theme's accents", true
	}
	c := &pptx.NativeChart{Type: typ, Title: spec.Title, Subtitle: spec.Subtitle}
	if spec.TitleOnSlide {
		c.Title, c.Subtitle = "", ""
	}
	cats, hasCats := stringList(spec.Data["categories"])
	if !hasCats {
		cats, hasCats = stringList(spec.Data["labels"])
	}
	if !hasCats {
		return nil, "data.categories is missing or not a list of text", true
	}
	c.Categories = cats

	series, reason := nativeChartSeries(spec, typ)
	if reason != "" {
		return nil, reason, true
	}
	c.Series = series
	if typ == pptx.NativeChartPie {
		dropNegativePieSlices(c)
	}

	showValues, reason := nativeChartDataLabels(spec.Data["data_labels"])
	if reason != "" {
		return nil, reason, true
	}
	c.ShowValues = showValues
	if raw, set := spec.Data["highlight"]; set && raw != nil {
		if len(c.Series) != 1 {
			return nil, "data.highlight on several series cannot be drawn as a native chart", true
		}
		idx, okIdx := highlightIndices(raw, cats)
		if !okIdx {
			return nil, "data.highlight names no category", true
		}
		c.Highlight, c.HighlightSet = idx, true
	}
	if reason := nativeChartAxisBounds(spec, c); reason != "" {
		return nil, reason, true
	}
	if err := c.Validate(); err != nil {
		return nil, err.Error(), true
	}
	return c, "", true
}

// dropNegativePieSlices removes negative slices (and their labels) from a
// native pie, as the picture path does and its chart.negative_pie_slice
// finding says: a part-to-whole chart cannot show a negative share, and chart
// applications draw the absolute value of a stored negative one
// (go-slide-creator-h4jqf). Zero slices stay. A pie left with no slice is
// kept as authored so the picture path's own handling decides.
func dropNegativePieSlices(c *pptx.NativeChart) {
	if len(c.Series) != 1 || len(c.Series[0].Values) != len(c.Categories) {
		return
	}
	var cats []string
	var vals []float64
	for i, v := range c.Series[0].Values {
		if v < 0 {
			continue
		}
		cats = append(cats, c.Categories[i])
		vals = append(vals, v)
	}
	if len(vals) == 0 || len(vals) == len(c.Categories) {
		return
	}
	c.Categories = cats
	c.Series = []pptx.NativeChartSeries{{Name: c.Series[0].Name, Values: vals}}
}

// nativeChartSeries reads the series of a native chart: the single value list
// of a pie, or the named value lists of the others. reason is non-empty when
// the data cannot be drawn natively.
func nativeChartSeries(spec *types.DiagramSpec, typ pptx.NativeChartType) (series []pptx.NativeChartSeries, reason string) {
	if typ == pptx.NativeChartPie {
		vals, okVals := floatList(spec.Data["values"])
		if !okVals {
			return nil, "data.values is missing or not a list of numbers"
		}
		return []pptx.NativeChartSeries{{Name: "Values", Values: vals}}, ""
	}
	rawSeries := seriesList(spec.Data["series"])
	if len(rawSeries) == 0 {
		return nil, "data.series is missing"
	}
	for i, rs := range rawSeries {
		m, isMap := rs.(map[string]any)
		if !isMap {
			return nil, "data.series entry is not an object"
		}
		for k := range m {
			if k != "name" && k != "values" {
				return nil, "data.series." + k + " cannot be drawn as a native chart"
			}
		}
		name, _ := m["name"].(string)
		vals, okVals := floatList(m["values"])
		if !okVals {
			if values, ok := m["values"].([]any); ok {
				for j, value := range values {
					if value == nil {
						return nil, fmt.Sprintf("data.series[%d].values[%d] is null. Native charts require complete series. Keep gaps in a picture line chart and never fill missing periods with zeros. For a single-period target, use native actuals and state the target and period in the visible slide insight.", i, j)
					}
				}
			}
			return nil, fmt.Sprintf("data.series[%d].values is not a list of numbers", i)
		}
		series = append(series, pptx.NativeChartSeries{Name: name, Values: vals})
	}
	return series, ""
}

// nativeChartDataLabels reads data.data_labels: a bool, or an empty object.
func nativeChartDataLabels(raw any) (show bool, reason string) {
	switch dl := raw.(type) {
	case nil:
		return false, ""
	case bool:
		return dl, ""
	case map[string]any:
		if len(dl) > 0 {
			return false, "data.data_labels options (format) cannot be drawn as a native chart"
		}
		return true, ""
	}
	return false, "data.data_labels has an unsupported shape"
}

// nativeChartAxisBounds sets the chart's y_min and y_max from the data.
func nativeChartAxisBounds(spec *types.DiagramSpec, c *pptx.NativeChart) string {
	for _, b := range []struct {
		key string
		dst **float64
	}{{"y_min", &c.YMin}, {"y_max", &c.YMax}} {
		if raw, set := spec.Data[b.key]; set && raw != nil {
			v, okV := toFloat(raw)
			if !okV {
				return "data." + b.key + " is not a number"
			}
			*b.dst = &v
		}
	}
	return ""
}

// seriesList accepts the series list in either decoded form: the JSON path
// yields []any, the flat-data conversion yields []map[string]any.
func seriesList(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []map[string]any:
		out := make([]any, len(s))
		for i, m := range s {
			out[i] = m
		}
		return out
	}
	return nil
}

func stringList(v any) ([]string, bool) {
	switch s := v.(type) {
	case []string:
		return s, len(s) > 0
	case []any:
		out := make([]string, len(s))
		for i, e := range s {
			str, ok := e.(string)
			if !ok {
				return nil, false
			}
			out[i] = str
		}
		return out, len(out) > 0
	}
	return nil, false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func floatList(v any) ([]float64, bool) {
	switch s := v.(type) {
	case []float64:
		return s, len(s) > 0
	case []any:
		out := make([]float64, len(s))
		for i, e := range s {
			f, ok := toFloat(e)
			if !ok {
				return nil, false
			}
			out[i] = f
		}
		return out, len(out) > 0
	}
	return nil, false
}

// highlightIndices resolves data.highlight (indices or category names).
func highlightIndices(raw any, cats []string) ([]int, bool) {
	entries, isList := raw.([]any)
	if !isList {
		entries = []any{raw}
	}
	out := []int{}
	for _, e := range entries {
		idx := -1
		switch v := e.(type) {
		case string:
			for i, c := range cats {
				if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(v)) {
					idx = i
					break
				}
			}
		default:
			if f, ok := toFloat(e); ok && f == math.Trunc(f) && f >= 0 && int(f) < len(cats) {
				idx = int(f)
			}
		}
		if idx < 0 {
			return nil, false
		}
		if !slices.Contains(out, idx) {
			out = append(out, idx)
		}
	}
	return out, true
}

// tryNativeChart replaces the picture path for a chart when the
// deck asks for native output and the chart is one the writer covers. It
// returns true when the chart was queued as a native part.
func (ctx *singlePassContext) tryNativeChart(slideNum int, contentPath string, item ContentItem, bounds types.BoundingBox, removeIdx int) bool {
	if !ctx.nativeChart.enabled {
		return false
	}
	spec, isSpec := item.Value.(*types.DiagramSpec)
	if !isSpec {
		return false
	}
	chart, reason, covered := nativeChartFromSpec(spec)
	if !covered {
		// A chart native output cannot draw (donut, waterfall, stacked, area
		// ...) stays a picture; say so rather than ignore chart_output.
		if types.IsChartDiagramType(spec.Type) {
			const why = "native charts cover bar, grouped bar, line and pie only"
			ctx.emitFitFinding(patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path:    contentPath,
					Code:    patterns.ErrCodeChartNativeFallback,
					Message: fmt.Sprintf("chart_output native: this %s stays a picture: %s", spec.Type, why),
					Fix:     &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"chart_type": spec.Type, "reason": why}},
				},
				Action: "info",
			})
		}
		return false
	}
	if chart == nil {
		ctx.emitFitFinding(patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    contentPath,
				Code:    patterns.ErrCodeChartNativeFallback,
				Message: fmt.Sprintf("chart_output native: this %s stays a picture: %s", spec.Type, reason),
				Fix:     &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"chart_type": spec.Type, "reason": reason}},
			},
			Action: "info",
		})
		return false
	}
	chart.Dark = nativeChartDark(ctx.darkCanvasForSlide(slideNum))
	if slot := patterns.PrimaryFill(ctx.themeForSlide(slideNum).colors); slot != "" {
		chart.Accent = `<a:schemeClr val="` + slot + `"/>`
	}
	n := ctx.allocChartNumber()
	ctx.nativeChart.parts = append(ctx.nativeChart.parts, nativeChartPart{n: n, chart: chart})
	ctx.slideRelUpdates[slideNum] = append(ctx.slideRelUpdates[slideNum], mediaRel{
		chartPart:      n,
		description:    diagramAltText(item),
		offsetX:        bounds.X,
		offsetY:        bounds.Y,
		extentCX:       bounds.Width,
		extentCY:       bounds.Height,
		placeholderIdx: removeIdx,
	})
	return true
}

// nativeChartDark is the dark-page look of a native chart (nil on a light
// page): the series keep their accent where it reads on the page (3:1, a graphic)
// and take a step of the light ink where it does not, so an accent that
// equals the page (accent1 on a navy layout) is not lost.
func nativeChartDark(d *patterns.DarkCanvas) *pptx.NativeChartDark {
	if d == nil {
		return nil
	}
	page := d.Page()
	out := &pptx.NativeChartDark{PageHex: strings.TrimPrefix(page.Opaque().Hex(), "#")}
	step := 0
	for i := 1; i <= 6; i++ {
		name := "accent" + strconv.Itoa(i)
		if c, ok := d.ResolveInk(name); ok && c.ContrastWith(page) >= 3 {
			out.Palette = append(out.Palette, `<a:schemeClr val="`+name+`"/>`)
			continue
		}
		out.Palette = append(out.Palette, `<a:schemeClr val="lt1"><a:lumMod val="`+strconv.Itoa(100000-step*18000)+`"/></a:schemeClr>`)
		step++
	}
	return out
}

// chartFrameXML returns the graphicFrame for a native chart media rel.
func chartFrameXML(mr *mediaRel) []byte {
	return pptx.GenerateChartFrame(pptx.ChartFrameOptions{
		ID: mr.shapeID, Description: mr.description, RelID: mr.relID,
		OffsetX: mr.offsetX, OffsetY: mr.offsetY, ExtentCX: mr.extentCX, ExtentCY: mr.extentCY,
	})
}

// writeNativeChartParts writes every queued chart part, its relationships and
// its embedded workbook.
func (ctx *singlePassContext) writeNativeChartParts() {
	s := &ctx.nativeChart
	for _, p := range s.parts {
		part, err := p.chart.PartXML()
		if err != nil {
			ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to build chart part %d: %v", p.n, err))
			continue
		}
		part = localizeLang(part, ctx.lang)
		wb, err := p.chart.Workbook()
		if err != nil {
			ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to build chart workbook %d: %v", p.n, err))
			continue
		}
		rels := pptx.PartRelsXML("../embeddings/" + s.workbookName(p.n))
		for _, f := range []struct {
			path string
			data []byte
		}{
			{s.chartPath(p.n), part},
			{s.chartRelsPath(p.n), rels},
			{"ppt/embeddings/" + s.workbookName(p.n), wb},
		} {
			if err := streamBytesToZip(ctx.outputWriter, f.data, f.path); err != nil {
				ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to write %s: %v", f.path, err))
			}
		}
	}
}

// addNativeChartContentTypes registers the chart parts and the workbook
// extension in [Content_Types].xml.
func addNativeChartContentTypes(ctData []byte, s *nativeChartState) ([]byte, error) {
	if len(s.parts) == 0 {
		return ctData, nil
	}
	var ct pptx.ContentTypesXML
	if err := xml.Unmarshal(ctData, &ct); err != nil {
		return nil, fmt.Errorf("failed to parse [Content_Types].xml for charts: %w", err)
	}
	hasXLSX := false
	for _, d := range ct.Defaults {
		if strings.EqualFold(d.Extension, "xlsx") {
			hasXLSX = true
		}
	}
	if !hasXLSX {
		ct.Defaults = append(ct.Defaults, pptx.ContentTypeDefault{Extension: "xlsx", ContentType: pptx.ContentTypeWorkbook})
	}
	have := make(map[string]bool, len(ct.Overrides))
	for _, o := range ct.Overrides {
		have[o.PartName] = true
	}
	for _, p := range s.parts {
		name := "/" + s.chartPath(p.n)
		if !have[name] {
			ct.Overrides = append(ct.Overrides, pptx.ContentTypeOverride{PartName: name, ContentType: pptx.ContentTypeChart})
		}
	}
	out, err := xml.Marshal(ct)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal [Content_Types].xml with charts: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}
