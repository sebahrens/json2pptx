// Package generator provides PPTX file generation from slide specifications.
package generator

// formatDiagramType converts a snake_case diagram type to a human-readable label.
// e.g. "bar_chart" -> "Bar Chart", "matrix_2x2" -> "Matrix 2x2"
func formatDiagramType(t string) string {
	if t == "" {
		return "Diagram"
	}
	result := make([]byte, 0, len(t))
	capitalizeNext := true
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c == '_' {
			result = append(result, ' ')
			capitalizeNext = true
		} else if capitalizeNext && c >= 'a' && c <= 'z' {
			result = append(result, c-32) // uppercase
			capitalizeNext = false
		} else {
			result = append(result, c)
			capitalizeNext = false
		}
	}
	return string(result)
}
