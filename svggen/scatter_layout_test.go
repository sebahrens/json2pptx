package svggen

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"testing"
)

func TestScatterChartContentCoverage(t *testing.T) {
	// Test at various dimensions to find which ones have poor coverage
	dims := []struct {
		w, h int
		desc string
	}{
		{800, 600, "standard 4:3"},
		{1200, 400, "very wide"},
		{1200, 900, "large"},
		{960, 540, "16:9"},
		{700, 500, "typical placeholder"},
		{720, 540, "standard slide"},
	}

	for _, dim := range dims {
		t.Run(fmt.Sprintf("%dx%d_%s", dim.w, dim.h, dim.desc), func(t *testing.T) {
			d := &ScatterChartDiagram{NewBaseDiagram("scatter_chart")}
			req := &RequestEnvelope{
				Type:  "scatter_chart",
				Title: "Initiative Prioritization Matrix",
				Data: map[string]any{
					"series": []any{
						map[string]any{
							"name": "Initiatives",
							"points": []any{
								map[string]any{"x": 9.0, "y": 4.6, "label": "Legacy Migration"},
								map[string]any{"x": 8.0, "y": 5.7, "label": "Reporting"},
								map[string]any{"x": 6.0, "y": 6.7, "label": "Admin Portal"},
								map[string]any{"x": 5.0, "y": 7.7, "label": "Integrations"},
								map[string]any{"x": 4.5, "y": 8.6, "label": "Analytics"},
								map[string]any{"x": 7.0, "y": 9.7, "label": "Mobile App"},
								map[string]any{"x": 3.0, "y": 10.7, "label": "API Platform"},
							},
						},
					},
				},
				Output: OutputSpec{
					Width:  dim.w,
					Height: dim.h,
				},
				Style: StyleSpec{ShowValues: true},
			}

			doc, err := d.Render(req)
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}

			svg := string(doc.Content)

			// Find all Y coordinates in the SVG to determine content bounds
			yCoords := extractYCoordinates(svg)
			if len(yCoords) == 0 {
				t.Fatal("No Y coordinates found in SVG")
			}

			minY := math.MaxFloat64
			maxY := 0.0
			for _, y := range yCoords {
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}

			contentH := maxY - minY
			coverage := contentH / doc.Height * 100

			t.Logf("SVG dimensions: %.0fx%.0f", doc.Width, doc.Height)
			t.Logf("Content Y range: %.1f to %.1f (span=%.1f)", minY, maxY, contentH)
			t.Logf("Content vertical coverage: %.1f%%", coverage)

			if coverage < 60 {
				t.Errorf("Content only covers %.1f%% of canvas height (expected >60%%)", coverage)
			}
		})
	}
}

// TestScatterAxisTicksAlignWithGrid verifies that the Y-axis tick labels
// appear at the same Y positions as the horizontal grid lines.  A previous
// bug had the scatter chart's axis ticks shifted because the shared axis
// drawing code added plotArea.Y to already-absolute scale positions.
func TestScatterAxisTicksAlignWithGrid(t *testing.T) {
	d := &ScatterChartDiagram{NewBaseDiagram("scatter_chart")}
	req := &RequestEnvelope{
		// No title: the exhibit heading's rule is a horizontal line too, and
		// this test counts the grid's.
		Type: "scatter_chart",
		Data: map[string]any{
			"series": []any{
				map[string]any{
					"name": "A",
					"points": []any{
						map[string]any{"x": 10.0, "y": 25.0},
						map[string]any{"x": 30.0, "y": 75.0},
						map[string]any{"x": 50.0, "y": 50.0},
						map[string]any{"x": 70.0, "y": 90.0},
						map[string]any{"x": 90.0, "y": 15.0},
					},
				},
			},
		},
		Output: OutputSpec{Width: 800, Height: 600},
	}

	doc, err := d.Render(req)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	svg := string(doc.Content)

	// Horizontal grid lines are <path> elements with horizontal moves
	// (same Y for start and end): M<x1> <y>H<x2> or M<x1>,<y> ... <x2>,<y>
	gridLineRe := regexp.MustCompile(`M([\d.]+)\s+([\d.]+)H([\d.]+)`)
	gridMatches := gridLineRe.FindAllStringSubmatch(svg, -1)
	if len(gridMatches) == 0 {
		t.Fatal("No horizontal grid lines found in SVG")
	}

	gridYs := make(map[float64]bool)
	for _, m := range gridMatches {
		y, _ := strconv.ParseFloat(m[2], 64)
		gridYs[y] = true
	}

	// Y-axis tick labels are <text><tspan> elements to the left of the grid
	// (small X), with numeric content and varying Y coordinates.
	// Extract all numeric <tspan> elements with their coordinates.
	numericRe := regexp.MustCompile(`^-?\d+\.?\d*$`)
	var numericTspans []SVGTspan
	for _, el := range parseSVGTexts(svg) {
		for _, ts := range el.Tspans {
			if ts.HasX && ts.HasY && numericRe.MatchString(ts.Content) {
				numericTspans = append(numericTspans, ts)
			}
		}
	}

	// The grid's left edge (plotArea.X) is the start X of horizontal grid lines.
	plotX := 0.0
	if len(gridMatches) > 0 {
		plotX, _ = strconv.ParseFloat(gridMatches[0][1], 64)
	}

	// Y-axis labels sit to the left of plotArea.X.
	var tickYs []float64
	for _, ts := range numericTspans {
		if ts.X < plotX {
			tickYs = append(tickYs, ts.Y)
		}
	}

	if len(tickYs) == 0 {
		t.Fatal("No Y-axis tick labels found in SVG")
	}

	// The text y is the alphabetic baseline, not the visual middle of a tick.
	// The baked baseline offset is about 9px here; all ticks must have the
	// same offset from their corresponding grid lines. The old double-offset
	// bug shifted labels by the plot origin (~88px).
	const maxBaselineOffset = 12.0
	var referenceOffset float64
	var haveReference bool
	for _, ty := range tickYs {
		nearest := math.Inf(1)
		for gy := range gridYs {
			if delta := ty - gy; math.Abs(delta) < math.Abs(nearest) {
				nearest = delta
			}
		}
		if nearest <= 0 || nearest >= maxBaselineOffset {
			t.Errorf("Y-axis tick at y=%.1f has no matching grid line (grid Ys: %v)", ty, gridYKeys(gridYs))
			continue
		}
		if !haveReference {
			referenceOffset = nearest
			haveReference = true
		} else if math.Abs(nearest-referenceOffset) > 1 {
			t.Errorf("Y-axis tick at y=%.1f has inconsistent grid offset %.2fpx (first %.2fpx)", ty, nearest, referenceOffset)
		}
	}

	// Grid lines and tick labels should have equal counts.  Before the fix,
	// the double-offset caused some ticks to be filtered by RangeExtent,
	// producing a mismatch (e.g. 11 grid lines but only 5 tick labels).
	if len(gridYs) != len(tickYs) {
		t.Errorf("grid line count (%d) != tick label count (%d)", len(gridYs), len(tickYs))
	}

	t.Logf("Grid lines: %d, Tick labels: %d", len(gridYs), len(tickYs))
}

func gridYKeys(m map[float64]bool) []float64 {
	keys := make([]float64, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// extractYCoordinates extracts all Y coordinates from SVG path data and attributes
func extractYCoordinates(svg string) []float64 {
	var coords []float64

	// Extract Y from M/L/C commands in path d= attributes
	pathRe := regexp.MustCompile(`[MLCmlcHVhvSsQqTtAa][\d\s.,eE+-]+`)
	moveRe := regexp.MustCompile(`[ML]\s*([\d.eE+-]+)\s*[,\s]\s*([\d.eE+-]+)`)
	matches := moveRe.FindAllStringSubmatch(svg, -1)
	for _, m := range matches {
		if y, err := strconv.ParseFloat(m[2], 64); err == nil {
			coords = append(coords, y)
		}
	}

	// Also look for y= attributes
	yAttrRe := regexp.MustCompile(`\by="([\d.eE+-]+)"`)
	yMatches := yAttrRe.FindAllStringSubmatch(svg, -1)
	for _, m := range yMatches {
		if y, err := strconv.ParseFloat(m[1], 64); err == nil {
			coords = append(coords, y)
		}
	}

	// Also cy= for circles
	cyRe := regexp.MustCompile(`\bcy="([\d.eE+-]+)"`)
	cyMatches := cyRe.FindAllStringSubmatch(svg, -1)
	for _, m := range cyMatches {
		if y, err := strconv.ParseFloat(m[1], 64); err == nil {
			coords = append(coords, y)
		}
	}

	_ = pathRe
	return coords
}
