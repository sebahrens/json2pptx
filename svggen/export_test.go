package svggen

import "testing"

// Test-only exports: they let the external package svggen_test reuse the
// helpers of the internal test files instead of keeping copies.

// StripBase64Data removes base64-encoded data from SVG content.
func StripBase64Data(svg string) string { return stripBase64FromSVG(svg) }

// StripTextContent removes the text between <tspan> and <text> tags so a
// search for NaN or Inf does not match user-provided strings.
func StripTextContent(svg string) string { return stripTextContentFromSVG(svg) }

// MustRender renders req and fails the test on error.
func MustRender(t *testing.T, req *RequestEnvelope) *SVGDocument {
	t.Helper()
	return mustRender(t, req)
}

// MustRenderMultiFormat renders req in the given formats and fails the test on
// error.
func MustRenderMultiFormat(t *testing.T, req *RequestEnvelope, formats ...string) *RenderResult {
	t.Helper()
	return mustRenderMultiFormat(t, req, formats...)
}
