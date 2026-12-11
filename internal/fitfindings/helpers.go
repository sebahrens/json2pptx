package fitfindings

// IsChartishDiagramType reports whether a diagram type renders as a data
// chart (bar, line, area, scatter, etc.) rather than a structural diagram.
// Chart-shaped diagrams benefit from a takeaway in the same way native
// chart placeholders do.
func IsChartishDiagramType(t string) bool {
	switch t {
	case "bar", "bar_chart", "line", "line_chart", "area", "area_chart",
		"scatter", "bubble", "pie", "donut", "stacked_bar", "grouped_bar",
		"waterfall", "funnel", "radar", "gauge", "treemap",
		"small_multiples", "small_multiples_chart",
		"mekko", "marimekko", "mekko_chart", "combo", "combo_chart", "butterfly", "butterfly_chart":
		return true
	}
	return false
}
