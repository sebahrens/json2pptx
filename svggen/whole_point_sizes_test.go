package svggen

import (
	"math"
	"regexp"
	"strconv"
	"testing"
)

// Embedded text is drawn at whole-point sizes, whatever the canvas size or
// placement scale (go-slide-creator-s1w7q). The SVG is in CSS pixels, so a
// whole point is a multiple of 4/3 px.
func TestRenderedFontSizesAreWholePoints(t *testing.T) {
	fontSize := regexp.MustCompile(`font-size:\s*([\d.]+)px`)
	data := map[string]any{"categories": []any{"North region", "South region", "East region"}, "series": []any{map[string]any{"name": "Revenue", "values": []any{12.0, 9.0, 14.0}}}}
	for _, size := range [][2]int{{800, 600}, {333, 210}, {1017, 431}} {
		for _, placement := range []float64{0, 0.66, 0.9} {
			req := &RequestEnvelope{Type: "bar_chart", Title: "Revenue by region", Data: data, Output: OutputSpec{Width: size[0], Height: size[1]}}
			if placement > 0 {
				req.Style.PlacementWidthPt = float64(size[0]) * placement
				req.Style.PlacementHeightPt = float64(size[1]) * placement
				req.Style.MinReadablePt = 12
			}
			doc, err := Render(req)
			if err != nil {
				t.Fatalf("%v x%v: %v", size, placement, err)
			}
			matches := fontSize.FindAllStringSubmatch(doc.String(), -1)
			if len(matches) == 0 {
				t.Fatalf("%v x%v: no font sizes found", size, placement)
			}
			for _, m := range matches {
				px, _ := strconv.ParseFloat(m[1], 64)
				if pt := px * 0.75; math.Abs(pt-math.Round(pt)) > 0.001 {
					t.Errorf("%v x%v: font-size %spx is %.3fpt, not a whole point", size, placement, m[1], pt)
				}
			}
		}
	}
}
