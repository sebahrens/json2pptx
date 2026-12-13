package generator

import "regexp"

// bulletMarkupRe matches every bullet element of a paragraph (marker, font, size, colour).
var bulletMarkupRe = regexp.MustCompile(`(?s)<a:bu(?:None|Char|AutoNum|Blip|Font|SzPct|SzPts|SzTx|ClrTx|Clr)\b[^>]*?(?:/>|>.*?</a:bu(?:None|Char|AutoNum|Blip|Font|SzPct|SzPts|SzTx|ClrTx|Clr)>)`)

// isBodyHostPlaceholder reports whether a shape is a body-type placeholder (an
// untyped, body or object placeholder), as opposed to a title or subtitle one.
func isBodyHostPlaceholder(shape *shapeXML) bool {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil {
		return false
	}
	switch ph.Type {
	case "", "body", "obj":
		return true
	}
	return false
}
