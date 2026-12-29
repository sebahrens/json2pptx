package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A grid the semantic compiler built is measured in the theme faces it renders
// in: a Poppins bullet list that fits the narrower stand-in but not its own
// face was written unshrunk and ran its lines into each other
// (go-slide-creator-vb65n).
func TestCompilerGridTextIsMeasuredInTheThemeFont(t *testing.T) {
	text := json.RawMessage(`{"paragraphs":[{"content":"Privileged access not recertified for 3 of 9 applications","bullet":true,"size":14},{"content":"SOC 2 reports not reviewed for 2 of 4 cloud providers","bullet":true,"size":14}],"align":"l","vertical_align":"t","inset_top":2,"inset_bottom":2}`)
	smallest := func(source string) int {
		t.Helper()
		slide := SlideInput{LayoutID: "content", ShapeGrid: &ShapeGridInput{
			Source: source, Columns: json.RawMessage(`1`),
			Bounds: &GridBoundsInput{X: 5, Y: 20, Width: 25.6, Height: 14.1},
			Rows:   []GridRowInput{{Cells: []*GridCellInput{{Shape: &ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: text}}}}},
		}}
		specs, _, _, err := convertPresentationSlides([]SlideInput{slide}, slideConversion{Layouts: patternDiagLayouts(), SlideWidth: validationDefaultSlideWidthEMU, SlideHeight: validationDefaultSlideHeightEMU, DiagCtx: &GridDiagramContext{FontFamily: "Poppins", TitleFont: "Poppins"}})
		if err != nil {
			t.Fatal(err)
		}
		xml := string(bytes.Join(specs[0].RawShapeXML, nil))
		size := 0.0
		for _, m := range regexp.MustCompile(` sz="(\d+)"`).FindAllStringSubmatch(xml, -1) {
			v, _ := strconv.ParseFloat(m[1], 64)
			if size == 0 || v < size {
				size = v
			}
		}
		if m := regexp.MustCompile(`fontScale="(\d+)"`).FindStringSubmatch(xml); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			size *= v / 100000
		}
		return int(size)
	}
	authored, compiled := smallest(""), smallest(jsonschema.CompilerSourcePrefix+"regions")
	if compiled >= authored {
		t.Errorf("compiler grid written at %d hpt, authored (stand-in measure) at %d: want the theme face to shrink it", compiled, authored)
	}
}
