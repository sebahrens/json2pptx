package pptx

import (
	"strings"
	"testing"
)

// GeomNotchedRect is no OOXML preset: it is written as a custom geometry
// whose path carries the notch and ends flat, and whose text rectangle starts
// at the notch (go-slide-creator-v0u5u).
func TestNotchedRectIsWrittenAsCustomGeometry(t *testing.T) {
	bounds := RectEmu{X: 0, Y: 0, CX: 2000000, CY: 600000}
	out, err := GenerateShape(ShapeOptions{
		ID:          7,
		Geometry:    GeomNotchedRect,
		Bounds:      bounds,
		Adjustments: []AdjustValue{{Name: "adj", Value: 30000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	xml := string(out)
	if strings.Contains(xml, "prstGeom") {
		t.Errorf("notchedRect was written as a preset: %s", xml)
	}
	for _, want := range []string{
		`<a:gd name="notch" fmla="val 180000"/>`, // 30% of the 600000 short side
		`<a:rect l="notch" t="t" r="r" b="b"/>`,
		`<a:path w="2000000" h="600000">`,
		`<a:pt x="180000" y="300000"/>`, // the notch's tip at mid-height
		`<a:pt x="2000000" y="600000"/>`,
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s in %s", want, xml)
		}
	}
	if got := NotchedRectNotchEMU(30000, bounds); got != 180000 {
		t.Errorf("notch = %d, want 180000", got)
	}
	if w, h := PresetTextRectSize("notchedRect", 30000, bounds); w != bounds.CX-180000 || h != bounds.CY {
		t.Errorf("text rect = %dx%d, want %dx%d", w, h, bounds.CX-180000, bounds.CY)
	}
	if !IsKnownGeometry("notchedRect") {
		t.Error("notchedRect is not a known geometry")
	}
}
