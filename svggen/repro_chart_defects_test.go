package svggen

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Chart defects found reproducing six professional consulting decks in
// DeckSpec on midnight-blue (go-slide-creator-ygrsz). Every case renders the
// way a presented slide does: live-presentation typography with the chart's
// placement declared, which raises the text floor above the size the layout
// first assumed.

// reproRequest is a chart request drawn into a placement of w x h points.
func reproRequest(typ, title string, data map[string]any, w, h int) *RequestEnvelope {
	req := &RequestEnvelope{Type: typ, Title: title, Data: data, Output: OutputSpec{Width: w, Height: h}}
	req.Style.ViewingMode = "live-presentation"
	req.Style.PlacementWidthPt = float64(w)
	req.Style.PlacementHeightPt = float64(h)
	req.Style.MinReadablePt = 12
	return req
}

func reproSeries(name string, values ...float64) map[string]any {
	vals := make([]any, len(values))
	for i, v := range values {
		vals[i] = v
	}
	return map[string]any{"name": name, "values": vals}
}

func reproCats(names ...string) []any {
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = n
	}
	return out
}

func reproTexts(t *testing.T, req *RequestEnvelope) ([]showcaseText, *RenderOutput) {
	t.Helper()
	out := mustRenderFindings(t, req)
	return showcaseTexts(string(out.SVG.Content)), out
}

// textBox is the box a text run covers, measured by the builder at the run's
// own size; weight 400.
func textBox(b *SVGBuilder, tx showcaseText) Rect {
	b.SetFontSize(tx.size).SetFontWeight(400)
	w, h := b.MeasureText(tx.text)
	x := tx.x
	switch tx.anchor {
	case "middle":
		x -= w / 2
	case "end":
		x -= w
	}
	return Rect{X: x, Y: tx.y - h/2, W: w, H: h}
}

// Item 1: category names of a grouped bar wrap onto lines, never printing over
// the next name, and the legend starts below the wrapped names.
func TestGroupedBarCategoryNamesWrapAndClearTheLegend(t *testing.T) {
	data := map[string]any{
		"data_labels": true,
		"categories":  reproCats("Sales from new products", "Global expansion", "Digital disruption proactiveness", "Average investment speed"),
		"series": []any{
			reproSeries("Outperformers (China, India, Indonesia)", 56, 74, 58, 13),
			reproSeries("Non-outperformers (Brazil, South Africa)", 51, 60, 19, 11),
			reproSeries("High income (Germany, United States)", 48, 47, 25, 19),
		},
	}
	texts, _ := reproTexts(t, reproRequest("grouped_bar", "% of sales", data, 430, 349))
	b := NewSVGBuilder(900, 600)
	var names []showcaseText
	legendTop := math.Inf(1)
	for _, tx := range texts {
		switch {
		case strings.Contains(tx.text, "Digital") || strings.Contains(tx.text, "proactiveness") ||
			strings.Contains(tx.text, "Sales") || strings.Contains(tx.text, "products") ||
			strings.Contains(tx.text, "Average") || strings.Contains(tx.text, "investment") ||
			strings.Contains(tx.text, "Global"):
			names = append(names, tx)
		case strings.Contains(tx.text, "Outperformers") || strings.Contains(tx.text, "High income"):
			legendTop = math.Min(legendTop, tx.y)
		}
	}
	if len(names) < 5 {
		t.Fatalf("category names are not wrapped onto lines: %+v", names)
	}
	for i := range names {
		for j := i + 1; j < len(names); j++ {
			if textBox(b, names[i]).Intersects(textBox(b, names[j])) {
				t.Errorf("category names %q and %q overprint", names[i].text, names[j].text)
			}
		}
		if names[i].y >= legendTop {
			t.Errorf("category name %q at y=%.1f runs into the legend at y=%.1f", names[i].text, names[i].y, legendTop)
		}
	}
}

// Item 2: a year axis of eleven columns keeps its labels whole.
func TestComboChartYearLabelsAreNotTruncated(t *testing.T) {
	years := make([]string, 11)
	bars := make([]float64, 11)
	line := make([]float64, 11)
	for i := range years {
		years[i] = fmt.Sprint(2014 + i)
		bars[i] = float64(5 + i)
		line[i] = float64(600 + 70*i)
	}
	data := map[string]any{
		"categories": reproCats(years...),
		"bars":       []any{reproSeries("Investments ($B)", bars...)},
		"lines":      []any{reproSeries("Number of deals", line...)},
		"bar_unit":   "$B", "line_unit": "deals", "data_labels": true,
	}
	out := mustRenderFindings(t, reproRequest("combo_chart", "", data, 386, 285))
	svg := string(out.SVG.Content)
	if strings.Contains(svg, "…") {
		t.Error("a combo chart label is cut with an ellipsis")
	}
	// A label that does not fit upright on its column is tilted (the axis
	// text is then a rotated run), but it is drawn whole.
	for _, y := range years {
		if !strings.Contains(svg, ">"+y+"<") {
			t.Errorf("year label %s is not drawn whole", y)
		}
	}
}

// Item 3: a callout's x given as a category name lands on that category; a
// name that matches none is an error, not index 0.
func TestCalloutXAsCategoryNameResolves(t *testing.T) {
	render := func(x any) (string, error) {
		data := map[string]any{
			"categories":  reproCats("1995-99", "2000-04", "2005-10", "2011-16"),
			"data_labels": true,
			"series":      []any{reproSeries("Revenue", 22, 41, 60, 64)},
			"annotations": []any{map[string]any{"kind": "callout", "x": x, "y": 64.0, "text": "+42"}},
		}
		out, err := RenderMultiFormatWithFindings(reproRequest("bar", "", data, 386, 285), "svg")
		if err != nil {
			return "", err
		}
		return string(out.SVG.Content), nil
	}
	byIndex, err := render(3.0)
	if err != nil {
		t.Fatal(err)
	}
	byName, err := render("2011-16")
	if err != nil {
		t.Fatalf("a callout named after a category must render: %v", err)
	}
	if byName != byIndex {
		t.Error("callout x \"2011-16\" is not drawn where index 3 is")
	}
	if first, _ := render(0.0); first == byIndex {
		t.Fatal("test cannot tell index 0 from index 3")
	}
	if _, err := render("2031"); err == nil || !strings.Contains(err.Error(), "matches no category") {
		t.Errorf("a callout x that names no category must be refused, got %v", err)
	}
}

// Item 4: y_max on a stacked bar is the top of the axis.
func TestStackedBarHonoursYMax(t *testing.T) {
	data := map[string]any{
		"y_max":       100.0,
		"data_labels": true,
		"categories":  reproCats("1995", "2000", "2005"),
		"series": []any{
			reproSeries("North-North", 55, 51, 43),
			reproSeries("South-North", 45, 49, 57),
		},
	}
	texts, _ := reproTexts(t, reproRequest("stacked_bar", "", data, 481, 265))
	top := 0.0
	for _, tx := range texts {
		if tx.anchor == "end" {
			var v float64
			if _, err := fmt.Sscan(tx.text, &v); err == nil {
				top = math.Max(top, v)
			}
		}
	}
	if top != 100 {
		t.Errorf("value axis tops out at %v, want 100 (y_max)", top)
	}
}

// Item 5: thirteen horizontal stacks in a short region neither overprint their
// names nor go without a finding.
func TestHorizontalStackedBarNamesNeverOverprint(t *testing.T) {
	names := reproCats("Academic Affairs", "Business Affairs", "Central Admin.", "CEPS", "CHHS", "COLA", "COLSA", "Extension", "EOS", "Facilities", "IT", "Manchester", "Paul")
	mk := func(name string) map[string]any {
		v := make([]float64, 13)
		for i := range v {
			v[i] = float64(8 + i%4)
		}
		return reproSeries(name, v...)
	}
	data := map[string]any{
		"orientation": "horizontal", "y_max": 100.0, "categories": names,
		"series": []any{mk("General Admin"), mk("Finance & Budget"), mk("A/P & Procurement"), mk("Research Admin"), mk("HR"), mk("IT"), mk("Other")},
	}
	texts, out := reproTexts(t, reproRequest("stacked_bar", "", data, 339, 285))
	b := NewSVGBuilder(900, 600)
	var rows []showcaseText
	for _, tx := range texts {
		if tx.anchor == "end" && strings.ContainsAny(tx.text, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && !strings.HasSuffix(tx.text, "%") {
			rows = append(rows, tx)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].y < rows[j].y })
	for i := 1; i < len(rows); i++ {
		if textBox(b, rows[i-1]).Intersects(textBox(b, rows[i])) {
			t.Errorf("names %q and %q overprint", rows[i-1].text, rows[i].text)
		}
	}
	if len(rows) < len(names) && findFindingByCode(out.Findings, FindingPlotAreaCollapsed) == nil {
		t.Errorf("%d of %d names drawn and no %s finding says so", len(rows), len(names), FindingPlotAreaCollapsed)
	}
}

// Item 6: a key of short names flows several to a row across the canvas.
func TestLegendFlowsAcrossTheWidth(t *testing.T) {
	data := map[string]any{
		"orientation": "horizontal",
		"categories":  reproCats("CEPS", "COLSA", "PAUL"),
		"series": []any{
			reproSeries("General Admin", 1, 2, 3), reproSeries("Finance & Budget", 1, 2, 3),
			reproSeries("A/P & Procurement", 1, 2, 3), reproSeries("Research Admin", 1, 2, 3),
			reproSeries("HR", 1, 2, 3), reproSeries("Other", 1, 2, 3),
		},
	}
	texts, _ := reproTexts(t, reproRequest("stacked_bar", "", data, 339, 285))
	rowsAt := map[int]int{}
	for _, tx := range texts {
		switch tx.text {
		case "General Admin", "Finance & Budget", "A/P & Procurement", "Research Admin", "HR", "Other":
			rowsAt[int(math.Round(tx.y))]++
		}
	}
	if len(rowsAt) > 3 {
		t.Errorf("the key takes %d rows for 6 short names, one entry to a row: %v", len(rowsAt), rowsAt)
	}
}

// Item 6: a donut in a small cell keeps every legend entry.
func TestDonutLegendKeepsEveryEntry(t *testing.T) {
	names := []string{"Addressable", "Non-Addressable", "Not Categorized", "Other spend", "Fifth item"}
	for _, typ := range []string{"donut", "pie"} {
		for _, size := range [][2]int{{230, 150}, {300, 130}} {
			data := map[string]any{"categories": reproCats(names...), "values": []any{150.6, 19.0, 23.8, 10.0, 5.0}}
			texts, out := reproTexts(t, reproRequest(typ, "", data, size[0], size[1]))
			drawn := map[string]bool{}
			for _, tx := range texts {
				drawn[tx.text] = true
			}
			for _, n := range names {
				if !drawn[n] {
					t.Errorf("%s %v: legend entry %q is dropped", typ, size, n)
				}
			}
			if f := findFindingByCode(out.Findings, FindingLegendOverflowDropped); f != nil {
				t.Errorf("%s %v: %s", typ, size, f.Message)
			}
		}
	}
}

// Item 7: a combo chart's value label that does not fit on its column stays
// off the column's edge, and a bubble chart's long labels wrap and, where they
// find no room, say so.
func TestComboValueLabelsDoNotStraddleAColumnEdge(t *testing.T) {
	years := make([]string, 11)
	for i := range years {
		years[i] = fmt.Sprint(2014 + i)
	}
	data := map[string]any{
		"categories": reproCats(years...),
		"bars":       []any{reproSeries("Investments ($B)", 4.6, 6.3, 4.8, 4.7, 6.6, 11.1, 10.0, 38.5, 25.7, 9.6, 13.7)},
		"lines":      []any{reproSeries("Number of deals", 684, 987, 854, 589, 571, 756, 809, 1545, 1611, 880, 1270)},
		"bar_unit":   "$B", "line_unit": "deals", "data_labels": true,
	}
	req := reproRequest("combo_chart", "", data, 386, 285)
	out := mustRenderFindings(t, req)
	svg := string(out.SVG.Content)
	// A label drawn inside a column is set in the background colour; such a
	// label must be narrower than the column it sits in, so the two that are
	// wider than a column ("11.1", "10.0") are never set that way.
	re := regexp.MustCompile(`<text[^>]*style="[^"]*fill:#(?:fff|ffffff)[^"]*"[^>]*>(?:<tspan[^>]*>)?([^<]+)<`)
	for _, m := range re.FindAllStringSubmatch(svg, -1) {
		if m[1] == "11.1" || m[1] == "10.0" {
			t.Errorf("label %q is set in the background colour across a column edge", m[1])
		}
	}
}

func TestBubbleLabelsWrapAndNothingIsDroppedSilently(t *testing.T) {
	pts := []struct {
		x, y, size float64
		label      string
	}{
		{-3, 203, 2.7, "Other consumer tech (incl. gaming, foodtech, edtech) $2.7B"},
		{99, 74, 1.1, "BFSI $1.1B"},
		{-17, 32, 1.4, "Software and SaaS (excl. generative AI) $1.4B"},
		{68, 23, 2.3, "B2C commerce $2.3B"},
		{134, -5, 0.9, "Consumer/ retail $0.9B"},
		{195, -10, 1.4, "Other traditional $1.4B"},
		{-25, -15, 0.4, "Electric mobility $0.4B"},
		{93, -21, 0.4, "Generative AI $0.4B"},
		{162, -54, 0.5, "Healthcare $0.5B"},
	}
	var points []any
	for _, p := range pts {
		points = append(points, map[string]any{"x": p.x, "y": p.y, "size": p.size, "label": p.label})
	}
	data := map[string]any{"x_label": "Deal count growth", "y_label": "Deal value growth", "series": []any{map[string]any{"name": "Sectors", "points": points}}}
	texts, out := reproTexts(t, reproRequest("bubble", "", data, 465, 285))
	drawn := 0
	for _, tx := range texts {
		if strings.Contains(tx.text, "…") {
			t.Errorf("label %q is cut with an ellipsis", tx.text)
		}
		if strings.Contains(tx.text, "$") {
			drawn++
		}
	}
	if drawn*2 < len(pts) {
		t.Errorf("only %d of %d bubble labels are drawn", drawn, len(pts))
	}
	// Every label either is drawn or is counted in the skipped finding.
	skipped := 0
	if f := findFindingByCode(out.Findings, FindingScatterLabelSkipped); f != nil {
		if _, err := fmt.Sscanf(f.Message, "%d of", &skipped); err != nil {
			t.Fatalf("cannot read the skipped count from %q", f.Message)
		}
	}
	if skipped == 0 && drawn < len(pts) {
		t.Errorf("%d labels missing and no finding names them", len(pts)-drawn)
	}
}

// Item 8: a chart title wider than its canvas wraps onto a second line, and
// the plot starts below it.
func TestChartTitleWrapsInsteadOfEndingInAnEllipsis(t *testing.T) {
	title := "Number of countries classified by regime type in the V-Dem dataset, 1972-2022"
	data := map[string]any{
		"categories": reproCats("1972", "1990", "2008", "2022"),
		"series":     []any{reproSeries("Electoral democracies", 16, 32, 52, 58)},
	}
	texts, _ := reproTexts(t, reproRequest("line_chart", title, data, 300, 285))
	var lines []showcaseText
	for _, tx := range texts {
		if strings.Contains(tx.text, "…") {
			t.Errorf("title run %q ends in an ellipsis", tx.text)
		}
		if tx.size >= 16 && tx.anchor == "" && tx.y < 90 {
			lines = append(lines, tx)
		}
	}
	if len(lines) < 2 {
		t.Fatalf("the title is not wrapped onto lines: %+v", lines)
	}
	joined := ""
	for _, l := range lines {
		joined += l.text + " "
	}
	if strings.Join(strings.Fields(joined), " ") != title {
		t.Errorf("wrapped title %q does not read as %q", joined, title)
	}
}

// Thirteen horizontal bars in a short region name the collapse and do not
// overprint their value labels (go-slide-creator-2b4uq).
func TestHorizontalBarsInShortRegionDropValueLabelsNotOverprint(t *testing.T) {
	v := make([]float64, 13)
	for i := range v {
		v[i] = float64(8 + i%5)
	}
	data := map[string]any{
		"orientation": "horizontal",
		"categories":  reproCats("Academic Affairs", "Business Affairs", "Central Admin.", "CEPS", "CHHS", "COLA", "COLSA", "Extension", "EOS", "Facilities", "IT", "Manchester", "Paul"),
		"series":      []any{reproSeries("S", v...)},
	}
	_, out := reproTexts(t, reproRequest("bar_chart", "", data, 500, 150))
	if findFindingByCode(out.Findings, FindingPlotAreaCollapsed) == nil {
		t.Errorf("the squeeze is not reported: %+v", out.Findings)
	}
	for _, f := range out.Findings {
		if strings.Contains(f.Code, "text_overlap") {
			t.Errorf("drawn text overprints: %s %s", f.Code, f.Message)
		}
	}
}
