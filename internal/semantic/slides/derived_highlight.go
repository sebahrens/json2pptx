package slides

import (
	"strings"

	"github.com/sebahrens/json2pptx/svggen"
)

// Highlights the engine derives from the sentence a slide already says
// (go-slide-creator-7lu1h). A title, takeaway or insight that names one table
// row or one bar of a chart is pointing at it; the exhibit then singles that
// item out with the highlight mechanism the author could have used. Any
// authored highlight wins, and a text that names two items, or none, singles
// out nothing.

// derivedNameMinRunes is the shortest row or category name a sentence can
// name: "A", "Q1" or "No" would match words of any sentence.
const derivedNameMinRunes = 3

// WithDerivedHighlights returns the slide input with the table row or chart
// category its title, takeaway or insights name set as the highlight, when the
// author set none. Only table and chart_insight slides are read; the input's
// body is copied before any change, never edited in place.
func WithDerivedHighlights(kind string, in Input) Input {
	switch kind {
	case "table":
		if body, ok := withDerivedTableHighlight(in); ok {
			in.Body = body
		}
	case "chart_insight":
		if body, ok := withDerivedChartHighlight(in); ok {
			in.Body = body
		}
	}
	return in
}

// derivedNamingText is the prose a slide's highlight is read from.
func derivedNamingText(in Input, extra ...string) string {
	parts := append([]string{in.Title, in.Takeaway, strField(in.Body, "takeaway")}, extra...)
	return strings.Join(parts, " ")
}

// derivedSingleName is the index of the one name the text mentions as whole
// words, or -1 when none or several do. Names too short to be named blank out.
func derivedSingleName(text string, names []string) int {
	use := make([]string, len(names))
	for i, n := range names {
		if n = strings.TrimSpace(strings.ReplaceAll(n, "**", "")); len([]rune(n)) >= derivedNameMinRunes && !tableTotalLabel.MatchString(strings.ToLower(n)) {
			use[i] = n
		}
	}
	return svggen.DefaultSeriesHighlight(text, use)
}

func withDerivedTableHighlight(in Input) (map[string]any, bool) {
	if len(tableHighlightRefs(in.Body)) > 0 || in.Body["highlight_column"] != nil || authoredNoHighlight(in.Body) {
		return nil, false
	}
	headers := tableHeaders(in.Body)
	rows := tableRows(in.Body, len(headers))
	if len(rows) < 2 {
		return nil, false
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		if len(r) > 0 {
			names[i] = r[0].Content
		}
	}
	idx := derivedSingleName(derivedNamingText(in), names)
	if idx < 0 {
		return nil, false
	}
	return withBodyKey(in.Body, "highlight_rows", []any{float64(idx)}), true
}

// authoredNoHighlight reports an explicit empty highlight_rows: the author
// asked for no highlighted row, so none is derived.
func authoredNoHighlight(body map[string]any) bool {
	refs, ok := body["highlight_rows"].([]any)
	return ok && len(refs) == 0
}

func withDerivedChartHighlight(in Input) (map[string]any, bool) {
	raw, ok := in.Body["chart"].(map[string]any)
	if !ok {
		return nil, false
	}
	data, ok := raw["data"].(map[string]any)
	if !ok || data["highlight"] != nil {
		return nil, false
	}
	ctype := strings.TrimSuffix(strField(raw, "type"), "_chart")
	if ctype != "bar" {
		return nil, false
	}
	series, _ := data["series"].([]any)
	cats, _ := data["categories"].([]any)
	if len(series) != 1 || len(cats) < 2 {
		return nil, false
	}
	names := make([]string, len(cats))
	for i, c := range cats {
		names[i], _ = c.(string)
	}
	insights, _ := chartInsights(in.Body)
	idx := derivedSingleName(derivedNamingText(in, insights...), names)
	if idx < 0 {
		return nil, false
	}
	return withBodyKey(in.Body, "chart", withBodyKey(raw, "data", withBodyKey(data, "highlight", []any{names[idx]}))), true
}

// withBodyKey is m with key set, copied so the caller's map is untouched.
func withBodyKey(m map[string]any, key string, value any) map[string]any {
	out := make(map[string]any, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	out[key] = value
	return out
}
