package svggen

import (
	"testing"
)

// mustRender renders req through the default registry and fails the test on
// error.
func mustRender(t *testing.T, req *RequestEnvelope) *SVGDocument {
	t.Helper()
	doc, err := Render(req)
	if err != nil {
		t.Fatalf("%s: render failed: %v", req.Type, err)
	}
	return doc
}

// mustRenderSVG renders req to SVG through the multi-format pipeline and
// returns the markup, failing the test on error or when no SVG is produced.
// A request without an output size gets 1200x420.
func mustRenderSVG(t *testing.T, req *RequestEnvelope) string {
	t.Helper()
	if req.Output.Width == 0 {
		req.Output = OutputSpec{Width: 1200, Height: 420}
	}
	result, err := RenderMultiFormat(req)
	if err != nil {
		t.Fatalf("%s: render failed: %v", req.Type, err)
	}
	if result == nil || result.SVG == nil {
		t.Fatalf("%s: render returned no SVG", req.Type)
	}
	return string(result.SVG.Content)
}

// mustRenderMultiFormat renders req through the multi-format pipeline in the
// given formats (the defaults when none) and fails the test on error.
func mustRenderMultiFormat(t *testing.T, req *RequestEnvelope, formats ...string) *RenderResult {
	t.Helper()
	result, err := RenderMultiFormat(req, formats...)
	if err != nil {
		t.Fatalf("%s: render failed: %v", req.Type, err)
	}
	return result
}

// mustRenderFindings renders req to SVG and returns the output with its
// findings, failing the test on error or when no SVG is produced.
func mustRenderFindings(t *testing.T, req *RequestEnvelope) *RenderOutput {
	t.Helper()
	output, err := RenderMultiFormatWithFindings(req, "svg")
	if err != nil {
		t.Fatalf("%s: render failed: %v", req.Type, err)
	}
	if output.SVG == nil {
		t.Fatalf("%s: render returned no SVG", req.Type)
	}
	return output
}

// mustRenderSized renders req through Render after giving a request without
// an output size w x h, and returns the SVG markup.
func mustRenderSized(t *testing.T, req *RequestEnvelope, w, h int) string {
	t.Helper()
	if req.Output.Width == 0 {
		req.Output = OutputSpec{Width: w, Height: h}
	}
	return string(mustRender(t, req).Content)
}

// validateCase is one request a diagram's Validate accepts or refuses.
type validateCase struct {
	name    string
	req     *RequestEnvelope
	wantErr bool
}

// runValidateCases runs each case as a subtest against d.Validate.
func runValidateCases(t *testing.T, d Diagram, cases []validateCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if err := d.Validate(tt.req); (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// checkDrawRenders runs draw against builder and, unless an error is wanted,
// checks the builder renders a non-empty SVG document.
func checkDrawRenders(t *testing.T, builder *SVGBuilder, draw func() error, wantErr bool) {
	t.Helper()
	err := draw()
	if (err != nil) != wantErr {
		t.Errorf("Draw() error = %v, wantErr %v", err, wantErr)
		return
	}
	if wantErr {
		return
	}
	doc, err := builder.Render()
	if err != nil {
		t.Errorf("Failed to render SVG: %v", err)
		return
	}
	if doc == nil || len(doc.Content) == 0 {
		t.Error("Expected non-empty SVG document")
	}
}

// checkRenderedSize renders req through d and checks the document size in
// CSS pixels.
func checkRenderedSize(t *testing.T, d Diagram, req *RequestEnvelope, wantW, wantH float64) {
	t.Helper()
	doc, err := d.Render(req)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if doc == nil {
		t.Fatal("Expected non-nil SVG document")
	}
	if doc.Width != wantW || doc.Height != wantH {
		t.Errorf("Expected dimensions %vx%v, got %vx%v", wantW, wantH, doc.Width, doc.Height)
	}
}

// colorPtr returns a pointer to the given Color.
func colorPtr(c Color) *Color {
	return &c
}

func TestResolveColors(t *testing.T) {
	style := DefaultStyleGuide()
	accentCount := len(style.Palette.AccentColors())

	tests := []struct {
		name         string
		configColors []Color
		count        int
	}{
		{name: "3 series (under accent count)", count: 3},
		{name: "6 series (equal to accent count)", count: accentCount},
		{name: "7 series (one over accent count)", count: 7},
		{name: "10 series", count: 10},
		{name: "15 series", count: 15},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			colors := resolveColors(tc.configColors, style, tc.count)
			if len(colors) != tc.count {
				t.Errorf("resolveColors returned %d colors, want %d", len(colors), tc.count)
			}
		})
	}
}

func TestResolveColorsFirstCycleMatchesAccents(t *testing.T) {
	style := DefaultStyleGuide()
	accents := style.Palette.AccentColors()

	// Request more than the accent count so cycling kicks in.
	colors := resolveColors(nil, style, 10)

	// The first len(accents) colors should be identical to the accents.
	for i, a := range accents {
		if colors[i] != a {
			t.Errorf("color[%d] = %v, want accent %v", i, colors[i], a)
		}
	}

	// Colors beyond the accent count should differ from their base.
	n := len(accents)
	for i := n; i < len(colors); i++ {
		base := accents[i%n]
		if colors[i] == base {
			t.Errorf("cycled color[%d] is identical to its base accent[%d] (%v); expected a shifted variant", i, i%n, base)
		}
	}
}

func TestResolveColorsWithConfigColorsExact(t *testing.T) {
	style := DefaultStyleGuide()
	custom := []Color{
		MustParseColor("#FF0000"),
		MustParseColor("#00FF00"),
		MustParseColor("#0000FF"),
	}

	colors := resolveColors(custom, style, 3)
	for i, c := range custom {
		if colors[i] != c {
			t.Errorf("color[%d] = %v, want %v", i, colors[i], c)
		}
	}
}

func TestResolveColorsWithConfigColorsFallsBackToAccents(t *testing.T) {
	style := DefaultStyleGuide()
	// Only 2 config colors but need 5 — should fall back to accent palette.
	custom := []Color{
		MustParseColor("#FF0000"),
		MustParseColor("#00FF00"),
	}

	colors := resolveColors(custom, style, 5)
	if len(colors) != 5 {
		t.Fatalf("got %d colors, want 5", len(colors))
	}
	// Should be the first 5 accent colors, not the custom ones.
	accents := style.Palette.AccentColors()
	for i := 0; i < 5; i++ {
		if colors[i] != accents[i] {
			t.Errorf("color[%d] = %v, want accent %v", i, colors[i], accents[i])
		}
	}
}

func TestResolveColorsZeroCount(t *testing.T) {
	style := DefaultStyleGuide()
	colors := resolveColors(nil, style, 0)
	if colors != nil {
		t.Errorf("expected nil for count=0, got %v", colors)
	}
}

func TestResolveColorsNoDuplicatesAcrossCycles(t *testing.T) {
	style := DefaultStyleGuide()
	count := 15
	colors := resolveColors(nil, style, count)

	// Verify no two colors in the result are exactly the same.
	for i := 0; i < len(colors); i++ {
		for j := i + 1; j < len(colors); j++ {
			if colors[i] == colors[j] {
				t.Errorf("duplicate color at indices %d and %d: %v", i, j, colors[i])
			}
		}
	}
}

func TestRGBToHSLRoundTrip(t *testing.T) {
	testColors := []Color{
		MustParseColor("#4E79A7"),
		MustParseColor("#FF0000"),
		MustParseColor("#00FF00"),
		MustParseColor("#0000FF"),
		MustParseColor("#808080"),
		MustParseColor("#FFFFFF"),
		MustParseColor("#000000"),
	}

	for _, c := range testColors {
		h, s, l := rgbToHSL(c.R, c.G, c.B)
		r, g, b := hslToRGB(h, s, l)
		// Allow +-1 for rounding.
		if diff(c.R, r) > 1 || diff(c.G, g) > 1 || diff(c.B, b) > 1 {
			t.Errorf("round-trip failed for %v: got (%d,%d,%d) from HSL(%.1f,%.3f,%.3f)",
				c.Hex(), r, g, b, h, s, l)
		}
	}
}

func diff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
