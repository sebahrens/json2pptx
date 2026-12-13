package shapegrid

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func TestEffectiveTextSizePt(t *testing.T) {
	tests := []struct {
		name     string
		authored float64
		want     float64
	}{
		{"unspecified passes through", 0, 0},
		{"negative passes through", -3, -3},
		{"below floor raised to floor", 10, MinTextSizePt},
		{"just below floor raised", 11.9, MinTextSizePt},
		{"at floor unchanged", 12, 12},
		{"above floor unchanged", 14, 14},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EffectiveTextSizePt(tt.authored); got != tt.want {
				t.Errorf("EffectiveTextSizePt(%v) = %v, want %v", tt.authored, got, tt.want)
			}
		})
	}
	if MinTextSizePt != 12.0 {
		t.Errorf("MinTextSizePt = %v, want 12.0", MinTextSizePt)
	}
}

func TestGenerateShapeXML_MinimalRect(t *testing.T) {
	spec := &ShapeSpec{Geometry: "rect"}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}

	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	if !strings.Contains(s, `prst="rect"`) {
		t.Error("missing rect geometry")
	}
	if !strings.Contains(s, `<p:sp>`) || !strings.Contains(s, `</p:sp>`) {
		t.Error("missing p:sp element")
	}
}

func TestGenerateShapeXML_WithRotation(t *testing.T) {
	spec := &ShapeSpec{Geometry: "rect", Rotation: 45}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}

	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(xml), `rot="2700000"`) {
		t.Error("expected rot=2700000 (45*60000)")
	}
}

func TestResolveFillString_Hex(t *testing.T) {
	fill := ResolveFillString("#4472C4")
	if fill.IsZero() {
		t.Error("expected non-zero fill")
	}
}

func TestResolveFillString_Scheme(t *testing.T) {
	fill := ResolveFillString("accent1")
	if fill.IsZero() {
		t.Error("expected non-zero fill")
	}
}

func TestResolveFillString_None(t *testing.T) {
	fill := ResolveFillString("none")
	if fill.IsZero() {
		t.Error("expected non-zero fill (noFill is still set)")
	}
}

func TestResolveFillInput_ObjectWithAlpha(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent1","alpha":20}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fill.IsZero() {
		t.Error("expected non-zero fill")
	}
	// Verify XML output: alpha 20 → 20000 (20% in OOXML thousandths of a percent)
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	xml := buf.String()
	if !strings.Contains(xml, `<a:alpha val="20000"/>`) {
		t.Errorf("expected alpha val=20000, got: %s", xml)
	}
	if !strings.Contains(xml, `schemeClr val="accent1"`) {
		t.Errorf("expected scheme color accent1, got: %s", xml)
	}
}

func TestResolveLineInput_String(t *testing.T) {
	raw := json.RawMessage(`"accent1"`)
	line, err := ResolveLineInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if line.Width != 12700 {
		t.Errorf("expected default width 12700, got %d", line.Width)
	}
}

func TestResolveLineInput_Object(t *testing.T) {
	raw := json.RawMessage(`{"color":"#FF0000","width":2.5,"dash":"dash"}`)
	line, err := ResolveLineInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	expected := int64(2.5 * 12700)
	if line.Width != expected {
		t.Errorf("expected width %d, got %d", expected, line.Width)
	}
	if line.Dash != "dash" {
		t.Errorf("expected dash 'dash', got %q", line.Dash)
	}
}

func TestResolveTextInput_String(t *testing.T) {
	raw := json.RawMessage(`"Hello"`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Paragraphs) != 1 || tb.Paragraphs[0].Runs[0].Text != "Hello" {
		t.Error("unexpected text body content")
	}
}

func TestResolveTextInput_Multiline(t *testing.T) {
	raw := json.RawMessage(`"Line1\nLine2"`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Paragraphs) != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", len(tb.Paragraphs))
	}
}

// TestResolveTextInput_Vert verifies the optional "vert" text-direction field
// threads onto the resulting TextBody (both the content and paragraphs forms)
// and is emitted as a bodyPr vert attribute. This lets a label read vertically
// inside an unrotated shape without flipping the shape's fill geometry
// (see matrix-2x2 y-axis band, J2P-MATRIX-005).
func TestResolveTextInput_Vert(t *testing.T) {
	for _, raw := range []json.RawMessage{
		json.RawMessage(`{"content":"Y Axis","vert":"vert270"}`),
		json.RawMessage(`{"paragraphs":[{"content":"Y Axis","size":14}],"vert":"vert270"}`),
	} {
		tb, err := ResolveTextInput(raw)
		if err != nil {
			t.Fatalf("ResolveTextInput(%s): %v", raw, err)
		}
		if tb.Vert != "vert270" {
			t.Errorf("ResolveTextInput(%s): Vert = %q, want %q", raw, tb.Vert, "vert270")
		}
		spec := &ShapeSpec{Geometry: "rect", Text: raw}
		xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}})
		if err != nil {
			t.Fatalf("GenerateShapeXML(%s): %v", raw, err)
		}
		if !strings.Contains(string(xml), `vert="vert270"`) {
			t.Errorf("GenerateShapeXML(%s): expected bodyPr vert=\"vert270\" in output", raw)
		}
		// The shape itself must not be rotated.
		if strings.Contains(string(xml), `rot=`) {
			t.Errorf("GenerateShapeXML(%s): shape must not carry a rot attribute when only text is vertical", raw)
		}
	}
}

func TestResolveTextInput_Object(t *testing.T) {
	raw := json.RawMessage(`{"content":"Bold Title","size":16,"bold":true,"align":"ctr","color":"#FFFFFF"}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	run := tb.Paragraphs[0].Runs[0]
	if run.Text != "Bold Title" || !run.Bold || run.FontSize != 1600 {
		t.Errorf("unexpected run: %+v", run)
	}
}

// TestResolveTextInput_ParagraphSpaceAfter verifies the per-paragraph
// space_after field (points) is converted to hundredths of a point on the
// resulting paragraph, giving patterns control over vertical rhythm.
func TestResolveTextInput_ParagraphSpaceAfter(t *testing.T) {
	raw := json.RawMessage(`{"paragraphs":[{"content":"A","size":12,"space_after":6},{"content":"B","size":12}]}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Paragraphs) != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", len(tb.Paragraphs))
	}
	if tb.Paragraphs[0].SpaceAfter != 600 {
		t.Errorf("expected SpaceAfter=600 (6pt) on first paragraph, got %d", tb.Paragraphs[0].SpaceAfter)
	}
	if tb.Paragraphs[1].SpaceAfter != 0 {
		t.Errorf("expected SpaceAfter=0 on second paragraph, got %d", tb.Paragraphs[1].SpaceAfter)
	}
}

// TestResolveTextInput_VerticalAlignDefaultCenter is a regression test for
// go-slide-creator-hjgz: bar/box text in shape grid cells must default to
// vertical-anchor=center, so colored bars (numbered takeaways, before-after
// headers, KPI cells) don't render with empty space below the text.
func TestResolveTextInput_VerticalAlignDefaultCenter(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"string shorthand", `"Header"`},
		{"object no vAlign", `{"content":"Header","size":14,"bold":true}`},
		{"paragraphs no vAlign", `{"paragraphs":[{"content":"A","size":12}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb, err := ResolveTextInput(json.RawMessage(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			if tb.Anchor != "ctr" {
				t.Errorf("expected anchor=ctr by default, got %q", tb.Anchor)
			}
		})
	}
}

// TestResolveTextInput_VerticalAlignNormalization verifies verbose anchor
// names ("top"/"center"/"middle"/"bottom") are mapped to OOXML codes.
// PowerPoint silently falls back to top alignment for unknown anchor
// strings, which caused the icon-row caption regression (anchor="bottom"
// rendered as top-aligned).
func TestResolveTextInput_VerticalAlignNormalization(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"top", "t"},
		{"center", "ctr"},
		{"middle", "ctr"},
		{"bottom", "b"},
		{"ctr", "ctr"},
		{"t", "t"},
		{"b", "b"},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			raw := json.RawMessage(`{"content":"x","vertical_align":"` + tc.input + `"}`)
			tb, err := ResolveTextInput(raw)
			if err != nil {
				t.Fatal(err)
			}
			if tb.Anchor != tc.expected {
				t.Errorf("vertical_align=%q: expected anchor=%q, got %q", tc.input, tc.expected, tb.Anchor)
			}
		})
	}
}

func TestGenerateShapeXML_AllPhase1Geometries(t *testing.T) {
	geometries := []string{
		"rect", "roundRect", "ellipse", "diamond", "triangle",
		"hexagon", "chevron", "homePlate", "rightArrow", "star5",
		"pentagon", "octagon", "trapezoid", "parallelogram",
		"cloud", "heart", "plus", "donut", "flowChartProcess", "flowChartDecision",
	}
	bounds := pptx.RectEmu{X: 100000, Y: 100000, CX: 2000000, CY: 1000000}
	for _, geom := range geometries {
		t.Run(geom, func(t *testing.T) {
			spec := &ShapeSpec{Geometry: geom}
			xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(xml), fmt.Sprintf(`prst="%s"`, geom)) {
				t.Errorf("expected prst=%q in XML", geom)
			}
		})
	}
}

func TestGenerateShapeXML_ZeroBounds(t *testing.T) {
	spec := &ShapeSpec{Geometry: "rect"}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 0, CY: 0}
	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(xml), `<p:sp>`) {
		t.Error("should generate valid shape even with zero bounds")
	}
}

func TestGenerateShapeXML_LargeBounds(t *testing.T) {
	spec := &ShapeSpec{Geometry: "rect"}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 12192000, CY: 6858000} // full slide
	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(xml), `cx="12192000"`) {
		t.Error("expected full slide width in bounds")
	}
}

func TestGenerateShapeXML_WithAdjustments(t *testing.T) {
	spec := &ShapeSpec{
		Geometry:    "roundRect",
		Adjustments: map[string]int64{"adj": 25000},
	}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}
	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	if !strings.Contains(s, `name="adj"`) {
		t.Error("expected adjustment name in XML")
	}
}

func TestGenerateShapeXML_RoundRectDefaultSharpCorners(t *testing.T) {
	spec := &ShapeSpec{
		Geometry: "roundRect",
		// No explicit adjustments — should default adj=0 (sharp corners)
	}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}
	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	if !strings.Contains(s, `name="adj" fmla="val 0"`) {
		t.Error("expected roundRect to default adj=0 for sharp corners")
	}
}

func TestGenerateShapeXML_RoundRectExplicitRadiusPreserved(t *testing.T) {
	spec := &ShapeSpec{
		Geometry:    "roundRect",
		Adjustments: map[string]int64{"adj": 16667}, // explicit rounded corners
	}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}
	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	if !strings.Contains(s, `name="adj" fmla="val 16667"`) {
		t.Error("expected explicit adj=16667 to be preserved")
	}
	if strings.Contains(s, `fmla="val 0"`) {
		t.Error("should not inject adj=0 when explicit adj is set")
	}
}

func TestGenerateShapeXML_RectNoAdjInjected(t *testing.T) {
	spec := &ShapeSpec{
		Geometry: "rect",
	}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}
	xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	if strings.Contains(s, `name="adj"`) {
		t.Error("rect geometry should not get adj injection")
	}
}

func TestResolveFillInput_HexWithAlpha(t *testing.T) {
	raw := json.RawMessage(`{"color":"#4472C4","alpha":50}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fill.IsZero() {
		t.Error("expected non-zero fill")
	}
	// Verify XML output: alpha 50 → 50000 (50% in OOXML thousandths of a percent)
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	xml := buf.String()
	expected := `<a:solidFill><a:srgbClr val="4472C4"><a:alpha val="50000"/></a:srgbClr></a:solidFill>`
	if xml != expected {
		t.Errorf("HexWithAlpha XML:\ngot:  %s\nwant: %s", xml, expected)
	}
}

func TestResolveFillInput_SchemeAlpha_XML(t *testing.T) {
	raw := json.RawMessage(`{"color":"dk1","alpha":65}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="dk1"><a:alpha val="65000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("SchemeAlpha XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_AlphaZeroDiffersFromOmitted(t *testing.T) {
	for _, tc := range []struct{ raw, expected string }{
		{`{"color":"accent1","alpha":0}`, `<a:solidFill><a:schemeClr val="accent1"><a:alpha val="0"/></a:schemeClr></a:solidFill>`},
		{`{"color":"#2E5090","alpha":0}`, `<a:solidFill><a:srgbClr val="2E5090"><a:alpha val="0"/></a:srgbClr></a:solidFill>`},
		{`{"color":"accent1"}`, `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`},
	} {
		fill, err := ResolveFillInput(json.RawMessage(tc.raw))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		fill.WriteTo(&buf)
		if got := buf.String(); got != tc.expected {
			t.Errorf("%s: XML = %s, want %s", tc.raw, got, tc.expected)
		}
	}
}

func TestResolveFillInput_RejectsNonColour(t *testing.T) {
	for _, raw := range []string{`"#GGGGGG"`, `"chartreuse"`, `{"color":"#12345"}`} {
		if _, err := ResolveFillInput(json.RawMessage(raw)); err == nil || !strings.Contains(err.Error(), "is not a colour") {
			t.Errorf("%s: error = %v, want a not-a-colour error", raw, err)
		}
	}
	for _, raw := range []string{`"#2E5090"`, `"2E5090"`, `"accent1"`, `"none"`, `"#abc"`, `{"color":"dk1","alpha":50}`} {
		if _, err := ResolveFillInput(json.RawMessage(raw)); err != nil {
			t.Errorf("%s refused: %v", raw, err)
		}
	}
	if got := ResolveFillString("#abc"); !reflect.DeepEqual(got, ResolveFillString("#aabbcc")) {
		t.Errorf("#abc should expand to #aabbcc")
	}
}

func TestResolveFillInput_RejectsOutOfRangeAlpha(t *testing.T) {
	for _, raw := range []string{
		`{"color":"accent1","alpha":-1}`,
		`{"color":"#2E5090","alpha":101}`,
	} {
		if _, err := ResolveFillInput(json.RawMessage(raw)); err == nil || !strings.Contains(err.Error(), "fill alpha must be between 0 and 100") {
			t.Errorf("%s: error = %v, want alpha range error", raw, err)
		}
	}
}

func TestResolveFillInput_FractionalAlpha(t *testing.T) {
	// Fractional alpha (0-1) as used in JSON inputs: 0.3 = 30% opacity → val="30000"
	raw := json.RawMessage(`{"color":"#000000","alpha":0.3}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:srgbClr val="000000"><a:alpha val="30000"/></a:srgbClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("FractionalAlpha XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_FractionalAlpha_Scheme(t *testing.T) {
	// Fractional alpha on scheme color: 0.6 = 60% opacity → val="60000"
	raw := json.RawMessage(`{"color":"accent1","alpha":0.6}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="accent1"><a:alpha val="60000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("FractionalAlpha Scheme XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_InvalidJSON(t *testing.T) {
	raw := json.RawMessage(`{invalid}`)
	_, err := ResolveFillInput(raw)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestResolveFillString_HexWithoutHash(t *testing.T) {
	fill := ResolveFillString("4472C4")
	if fill.IsZero() {
		t.Error("expected non-zero fill for hex without #")
	}
}

func TestResolveFillString_EmptyString(t *testing.T) {
	fill := ResolveFillString("")
	// Empty string treated as "none"
	if fill.IsZero() {
		t.Error("expected non-zero fill (noFill is still set)")
	}
}

func TestResolveFillString_AllSchemeColors(t *testing.T) {
	colors := []string{
		"accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
		"dk1", "dk2", "lt1", "lt2", "tx1", "tx2", "bg1", "bg2",
		"hlink", "folHlink",
	}
	for _, c := range colors {
		t.Run(c, func(t *testing.T) {
			fill := ResolveFillString(c)
			if fill.IsZero() {
				t.Errorf("expected non-zero fill for scheme color %s", c)
			}
		})
	}
}

func TestResolveFillInput_LumModLumOff(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent3","lumMod":20000,"lumOff":80000}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="accent3"><a:lumMod val="20000"/><a:lumOff val="80000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("LumModLumOff XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_Tint(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent1","tint":50000}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="accent1"><a:tint val="50000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("Tint XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_Shade(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent2","shade":75000}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="accent2"><a:shade val="75000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("Shade XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_AlphaWithLumMod(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent1","alpha":50,"lumMod":80000}`)
	fill, err := ResolveFillInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="accent1"><a:alpha val="50000"/><a:lumMod val="80000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("AlphaWithLumMod XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveFillInput_LumModOutOfRange(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent1","lumMod":200000}`)
	_, err := ResolveFillInput(raw)
	if err == nil {
		t.Error("expected error for lumMod > 100000")
	}
}

func TestResolveFillInput_ShadeNegative(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent1","shade":-1}`)
	_, err := ResolveFillInput(raw)
	if err == nil {
		t.Error("expected error for shade < 0")
	}
}

func TestResolveLineInput_WithLumMod(t *testing.T) {
	raw := json.RawMessage(`{"color":"dk1","lumMod":50000,"width":2}`)
	line, err := ResolveLineInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	line.Fill.WriteTo(&buf)
	expected := `<a:solidFill><a:schemeClr val="dk1"><a:lumMod val="50000"/></a:schemeClr></a:solidFill>`
	if buf.String() != expected {
		t.Errorf("Line LumMod XML:\ngot:  %s\nwant: %s", buf.String(), expected)
	}
}

func TestResolveLineInput_InvalidJSON(t *testing.T) {
	raw := json.RawMessage(`{invalid}`)
	_, err := ResolveLineInput(raw)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestResolveLineInput_ZeroWidth(t *testing.T) {
	raw := json.RawMessage(`{"color":"accent1","width":0}`)
	line, err := ResolveLineInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	// width=0 should use default
	if line.Width != 12700 {
		t.Errorf("expected default width 12700 for width=0, got %d", line.Width)
	}
}

func TestResolveTextInput_InvalidJSON(t *testing.T) {
	raw := json.RawMessage(`{invalid}`)
	_, err := ResolveTextInput(raw)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestResolveTextInput_WithFont(t *testing.T) {
	raw := json.RawMessage(`{"content":"Hello","font":"Arial"}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Paragraphs[0].Runs[0].FontFamily != "Arial" {
		t.Errorf("expected font Arial, got %q", tb.Paragraphs[0].Runs[0].FontFamily)
	}
}

func TestResolveTextInput_DefaultFont(t *testing.T) {
	raw := json.RawMessage(`"Hello"`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Paragraphs[0].Runs[0].FontFamily != "+mn-lt" {
		t.Errorf("expected default font +mn-lt, got %q", tb.Paragraphs[0].Runs[0].FontFamily)
	}
}

func TestResolveTextInput_WithInsets(t *testing.T) {
	raw := json.RawMessage(`{"content":"Test","inset_left":5,"inset_right":5,"inset_top":3,"inset_bottom":3}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	expectedL := int64(5 * 12700)
	if tb.Insets[0] != expectedL {
		t.Errorf("expected inset_left=%d, got %d", expectedL, tb.Insets[0])
	}
}

func TestResolveTextInput_VerticalAlignTop(t *testing.T) {
	raw := json.RawMessage(`{"content":"Top","vertical_align":"t"}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Anchor != "t" {
		t.Errorf("expected anchor=t, got %q", tb.Anchor)
	}
}

func TestResolveTextInput_EmptyContent(t *testing.T) {
	raw := json.RawMessage(`""`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Paragraphs) != 1 || tb.Paragraphs[0].Runs[0].Text != "" {
		t.Error("expected single paragraph with empty text")
	}
}

func TestResolveTextInput_ParagraphsArray(t *testing.T) {
	raw := json.RawMessage(`{
		"paragraphs": [
			{"content": "$8.4M", "size": 28, "bold": true, "color": "#FFFFFF"},
			{"content": "Total Investment", "size": 12, "color": "#CCCCCC"}
		]
	}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Paragraphs) != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", len(tb.Paragraphs))
	}

	// First paragraph: large bold headline
	p0 := tb.Paragraphs[0]
	if p0.Runs[0].Text != "$8.4M" {
		t.Errorf("expected text '$8.4M', got %q", p0.Runs[0].Text)
	}
	if p0.Runs[0].FontSize != 2800 {
		t.Errorf("expected fontSize 2800, got %d", p0.Runs[0].FontSize)
	}
	if !p0.Runs[0].Bold {
		t.Error("expected bold=true")
	}

	// Second paragraph: smaller label
	p1 := tb.Paragraphs[1]
	if p1.Runs[0].Text != "Total Investment" {
		t.Errorf("expected text 'Total Investment', got %q", p1.Runs[0].Text)
	}
	if p1.Runs[0].FontSize != 1200 {
		t.Errorf("expected fontSize 1200, got %d", p1.Runs[0].FontSize)
	}
	if p1.Runs[0].Bold {
		t.Error("expected bold=false")
	}
}

func TestResolveTextInput_ParagraphsWithDefaults(t *testing.T) {
	raw := json.RawMessage(`{
		"paragraphs": [
			{"content": "Hello"}
		],
		"align": "l",
		"vertical_align": "t"
	}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Anchor != "t" {
		t.Errorf("expected anchor=t, got %q", tb.Anchor)
	}
	if tb.Paragraphs[0].Align != "l" {
		t.Errorf("expected align=l, got %q", tb.Paragraphs[0].Align)
	}
	if tb.Paragraphs[0].Runs[0].FontFamily != "+mn-lt" {
		t.Errorf("expected default font +mn-lt, got %q", tb.Paragraphs[0].Runs[0].FontFamily)
	}
}

func TestResolveTextInput_ParagraphsPerParaAlign(t *testing.T) {
	raw := json.RawMessage(`{
		"paragraphs": [
			{"content": "Centered", "align": "ctr"},
			{"content": "Left", "align": "l"}
		],
		"align": "r"
	}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Paragraphs[0].Align != "ctr" {
		t.Errorf("expected first paragraph align=ctr, got %q", tb.Paragraphs[0].Align)
	}
	if tb.Paragraphs[1].Align != "l" {
		t.Errorf("expected second paragraph align=l, got %q", tb.Paragraphs[1].Align)
	}
}

func TestResolveTextInput_ParagraphsWithFont(t *testing.T) {
	raw := json.RawMessage(`{
		"paragraphs": [
			{"content": "Custom", "font": "Arial"},
			{"content": "Default"}
		],
		"font": "Helvetica"
	}`)
	tb, err := ResolveTextInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Paragraphs[0].Runs[0].FontFamily != "Arial" {
		t.Errorf("expected Arial, got %q", tb.Paragraphs[0].Runs[0].FontFamily)
	}
	if tb.Paragraphs[1].Runs[0].FontFamily != "Helvetica" {
		t.Errorf("expected Helvetica fallback, got %q", tb.Paragraphs[1].Runs[0].FontFamily)
	}
}

func TestGenerateAccentBarXML(t *testing.T) {
	bar := &ResolvedAccentBar{
		Bounds: pptx.RectEmu{X: 10000, Y: 20000, CX: 50800, CY: 300000},
		ID:     42,
		Spec:   &AccentBarSpec{Position: "left", Color: "accent1", Width: 4},
	}

	xml, err := GenerateAccentBarXML(bar)
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	if !strings.Contains(s, `<p:sp>`) {
		t.Error("missing p:sp element")
	}
	if !strings.Contains(s, `prst="rect"`) {
		t.Error("expected rect geometry for accent bar")
	}
	// Should have a scheme fill for accent1
	if !strings.Contains(s, `accent1`) {
		t.Error("expected accent1 scheme color")
	}
	// Should have no line (noFill on line)
	if !strings.Contains(s, `<a:noFill/>`) {
		t.Error("expected noFill on accent bar line")
	}
}

func TestGenerateAccentBarXML_DefaultColor(t *testing.T) {
	bar := &ResolvedAccentBar{
		Bounds: pptx.RectEmu{X: 10000, Y: 20000, CX: 50800, CY: 300000},
		ID:     1,
		Spec:   &AccentBarSpec{}, // all defaults
	}

	xml, err := GenerateAccentBarXML(bar)
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	// Default color is accent1
	if !strings.Contains(s, `accent1`) {
		t.Error("expected default accent1 color")
	}
}

func TestGenerateImageOverlayXML(t *testing.T) {
	bounds := pptx.RectEmu{X: 100000, Y: 200000, CX: 3000000, CY: 2000000}

	t.Run("default_values", func(t *testing.T) {
		spec := &OverlaySpec{}
		xml, err := GenerateImageOverlayXML(spec, 42, bounds)
		if err != nil {
			t.Fatal(err)
		}
		s := string(xml)
		if !strings.Contains(s, `<p:sp>`) {
			t.Error("expected p:sp element")
		}
		if !strings.Contains(s, `prst="rect"`) {
			t.Error("expected rect geometry")
		}
		// Default theme dark ink, default alpha 0.4 = 40000
		if !strings.Contains(s, `<a:schemeClr val="dk1">`) {
			t.Error("expected default theme dark color")
		}
		if !strings.Contains(s, `<a:alpha`) {
			t.Error("expected alpha transparency")
		}
	})

	t.Run("custom_color_and_alpha", func(t *testing.T) {
		spec := &OverlaySpec{Color: "#003366", Alpha: 0.6}
		xml, err := GenerateImageOverlayXML(spec, 43, bounds)
		if err != nil {
			t.Fatal(err)
		}
		s := string(xml)
		if !strings.Contains(s, `003366`) {
			t.Error("expected custom color 003366")
		}
	})

	t.Run("scheme_color", func(t *testing.T) {
		spec := &OverlaySpec{Color: "dk1", Alpha: 0.5}
		xml, err := GenerateImageOverlayXML(spec, 44, bounds)
		if err != nil {
			t.Fatal(err)
		}
		s := string(xml)
		if !strings.Contains(s, `dk1`) {
			t.Error("expected scheme color dk1")
		}
	})
}

func TestGenerateImageTextXML(t *testing.T) {
	bounds := pptx.RectEmu{X: 100000, Y: 200000, CX: 3000000, CY: 2000000}

	t.Run("default_values", func(t *testing.T) {
		spec := &ImageText{Content: "Hello World"}
		xml, err := GenerateImageTextXML(spec, 50, bounds)
		if err != nil {
			t.Fatal(err)
		}
		s := string(xml)
		if !strings.Contains(s, "Hello World") {
			t.Error("expected text content")
		}
		if !strings.Contains(s, `<p:sp>`) {
			t.Error("expected p:sp element")
		}
		// Default theme light text
		if !strings.Contains(s, `<a:schemeClr val="lt1"`) {
			t.Error("expected default theme light color")
		}
	})

	t.Run("custom_styling", func(t *testing.T) {
		spec := &ImageText{
			Content: "Custom Label",
			Size:    18,
			Bold:    true,
			Color:   "00FF00",
			Align:   "l",
		}
		xml, err := GenerateImageTextXML(spec, 51, bounds)
		if err != nil {
			t.Fatal(err)
		}
		s := string(xml)
		if !strings.Contains(s, "Custom Label") {
			t.Error("expected text content")
		}
		if !strings.Contains(s, `00FF00`) {
			t.Error("expected custom green color")
		}
		if !strings.Contains(s, `b="1"`) {
			t.Error("expected bold attribute")
		}
	})
}

// The reported shape: one rect whose text is "2. Enabler bar: funded first"
// was written with <a:buAutoNum type="arabicPeriod"/> and the "2." stripped.
// A list that starts at N keeps its typed numbers; a list from 1 is
// auto-numbered as before.
func TestGenerateShapeXML_NumberedTextRendersAsWritten(t *testing.T) {
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 4000000, CY: 1500000}
	render := func(text string) string {
		t.Helper()
		raw, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		xml, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: &ShapeSpec{Geometry: "rect", Text: raw}, ID: 7, Bounds: bounds})
		if err != nil {
			t.Fatal(err)
		}
		return string(xml)
	}

	lone := render("2. Enabler bar: funded first")
	if strings.Contains(lone, "buAutoNum") {
		t.Errorf("a lone numbered line was turned into a list: %s", lone)
	}
	if !strings.Contains(lone, "<a:t>2. Enabler bar: funded first</a:t>") {
		t.Errorf("the authored number is gone: %s", lone)
	}

	list := render("3. Third thing\n4. Fourth thing")
	if strings.Contains(list, "buAutoNum") {
		t.Errorf("a list starting at 3 must not be auto-numbered (it would count from 1): %s", list)
	}
	if !strings.Contains(list, "<a:t>3. Third thing</a:t>") || !strings.Contains(list, "<a:t>4. Fourth thing</a:t>") {
		t.Errorf("a list starting at 3 should keep its typed numbers: %s", list)
	}

	fromOne := render("1. One\n2. Two")
	if got := strings.Count(fromOne, `<a:buAutoNum type="arabicPeriod"/>`); got != 2 {
		t.Errorf("a list from 1 should be auto-numbered without startAt, got %d: %s", got, fromOne)
	}
}

func TestBuildTextBody_BulletDetection(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantBullet bool
		wantText   string
	}{
		{"plain line", "Hello world", false, "Hello world"},
		{"dash bullet", "- First item", true, "First item"},
		// A lone line that opens with a number is text, not a one-item list:
		// stripped to auto-numbering it rendered "1." whatever the author
		// typed (go-slide-creator-zdzk2).
		{"numbered item", "1. Step one", false, "1. Step one"},
		{"lone line numbered two", "2. Enabler bar: funded first", false, "2. Enabler bar: funded first"},
		{"multi-digit numbered", "12. Step twelve", false, "12. Step twelve"},
		{"not a bullet", "- ", true, ""},
		{"no space after dash", "-noSpace", false, "-noSpace"},
		{"no space after number", "1.noSpace", false, "1.noSpace"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tb := buildTextBody(tt.content, 0, false, false, "l", "t", "", "", [4]int64{}, 1)
			if len(tb.Paragraphs) != 1 {
				t.Fatalf("expected 1 paragraph, got %d", len(tb.Paragraphs))
			}
			p := tb.Paragraphs[0]
			hasBullet := p.Bullet != nil
			if hasBullet != tt.wantBullet {
				t.Errorf("bullet: got %v, want %v", hasBullet, tt.wantBullet)
			}
			if len(p.Runs) != 1 {
				t.Fatalf("expected 1 run, got %d", len(p.Runs))
			}
			if p.Runs[0].Text != tt.wantText {
				t.Errorf("text: got %q, want %q", p.Runs[0].Text, tt.wantText)
			}
			if hasBullet {
				if p.MarginL != bulletMarginLeft {
					t.Errorf("MarginL: got %d, want %d", p.MarginL, bulletMarginLeft)
				}
				if p.Indent != bulletIndent {
					t.Errorf("Indent: got %d, want %d", p.Indent, bulletIndent)
				}
			}
		})
	}
}

// flip_h mirrors the outline through a:xfrm flipH; the text body is untouched,
// so renderers keep it upright (go-slide-creator-yniru).
func TestGenerateShapeXML_FlipH(t *testing.T) {
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000000, CY: 500000}
	spec := &ShapeSpec{Geometry: "chevron", FlipH: true, Text: json.RawMessage(`"Test"`)}
	flipped, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(flipped), `<a:xfrm flipH="1">`) {
		t.Errorf("expected a:xfrm flipH=\"1\" in %s", flipped)
	}
	spec.FlipH = false
	plain, err := GenerateCellShapeXML(ResolvedCell{ShapeSpec: spec, ID: 1, Bounds: bounds})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "flipH") {
		t.Error("an unflipped shape wrote flipH")
	}
	if got := strings.Replace(string(flipped), ` flipH="1"`, "", 1); got != string(plain) {
		t.Error("flip_h changed more than the transform")
	}
}
