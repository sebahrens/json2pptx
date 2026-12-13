package generator

import (
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A picture placed in a layout frame with flipH is mirrored before it is
// placed, so the flip the p:pic inherits turns it upright again
// (go-slide-creator-31pbz).
func TestPictureInFlippedPlaceholderIsNotMirrored(t *testing.T) {
	red, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	src := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			if x < 20 {
				src.SetNRGBA(x, y, red)
			} else {
				src.SetNRGBA(x, y, blue)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "lr.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	var shape shapeXML
	if err := xml.Unmarshal([]byte(`<p:sp xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:nvSpPr><p:cNvPr id="3" name="Picture"/><p:cNvSpPr/><p:nvPr><p:ph type="pic" idx="10"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm flipH="1"><a:off x="0" y="0"/><a:ext cx="400" cy="200"/></a:xfrm></p:spPr></p:sp>`), &shape); err != nil {
		t.Fatal(err)
	}
	ctx := newSinglePassContext("", nil, nil, false, nil)
	ctx.processRegularImage(1, path, "lr", types.BoundingBox{Width: 400, Height: 200}, &shape, 2, "")
	rels := ctx.slideRelUpdates[1]
	if len(rels) != 1 || !rels[0].origin.FlipH {
		t.Fatalf("want one picture that keeps the frame's flipH, got %+v (warnings %v)", rels, ctx.warnings)
	}
	g, err := os.Open(rels[0].imagePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g.Close() }()
	placed, err := png.Decode(g)
	if err != nil {
		t.Fatal(err)
	}
	// The placed file is mirrored (blue on the left): flipH turns it red-left.
	if r, _, b, _ := placed.At(2, 10).RGBA(); b == 0 || r != 0 {
		t.Errorf("left of the placed file = r%d b%d, want blue (mirrored for the flipped frame)", r, b)
	}
	for _, c := range ctx.svgCleanupFuncs {
		c()
	}
}
