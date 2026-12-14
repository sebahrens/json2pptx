package generator

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

const wideLogoSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 100"><rect width="400" height="100" fill="#123456"/></svg>`

// nativeSVGCtx builds a context on the native strategy with no PNG rasteriser
// on PATH, the state of a GUI-launched or Windows host.
func nativeSVGCtx(t *testing.T, dir string, noRasteriser bool) *singlePassContext {
	t.Helper()
	if noRasteriser {
		t.Setenv("PATH", t.TempDir())
	}
	ctx := newSinglePassContext("", nil, nil, false, nil)
	ctx.svgConverter = NewSVGConverterWithConfig(SVGConfig{Strategy: SVGStrategyNative})
	ctx.allowedImagePaths = []string{dir}
	if noRasteriser && ctx.svgConverter.IsPNGAvailable() {
		t.Skip("a rasteriser is still discoverable")
	}
	return ctx
}

func picPlaceholderWithGeometry() *shapeXML {
	idx := 11
	sh := &shapeXML{}
	sh.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: "pic", Index: &idx}
	sh.layoutFrame = &layoutFrame{
		GeometryXML: `<a:custGeom><a:pathLst><a:path w="10" h="10"/></a:pathLst></a:custGeom>`,
		LineXML:     `<a:ln w="12700"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln>`,
	}
	return sh
}

// With no rasteriser the SVG still embeds natively (no placeholder box), keeps
// the layout frame's p:ph link, custom geometry and outline (J2P-005, J2P-040).
func TestNativeSVGInPicturePlaceholderKeepsFrameWithoutRasteriser(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logo.svg")
	if err := os.WriteFile(path, []byte(wideLogoSVG), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := nativeSVGCtx(t, dir, true)
	frame := types.BoundingBox{X: 100, Y: 200, Width: 1100000, Height: 1000000}
	if problem := ctx.processSVGImage(1, path, "logo", frame, picPlaceholderWithGeometry(), 3, "cover"); problem != "" {
		t.Fatalf("unexpected refusal: %s", problem)
	}
	if len(ctx.panelShapeInserts[1]) != 0 || len(ctx.nativeSVGInserts[1]) != 1 {
		t.Fatalf("SVG did not embed natively: panels=%d inserts=%d warnings=%v", len(ctx.panelShapeInserts[1]), len(ctx.nativeSVGInserts[1]), ctx.warnings)
	}
	ins := ctx.nativeSVGInserts[1][0]
	if ins.crop == nil || ins.crop.L == 0 || ins.crop.L != ins.crop.R {
		t.Errorf("400x100 cover into 1.1:1 must crop left/right equally, got %+v", ins.crop)
	}
	if len(ins.pngData) == 0 {
		t.Error("blank 1x1 fallback missing")
	}
	if !warned(ctx, "no PNG rasteriser") {
		t.Errorf("missing raster-fallback warning: %v", ctx.warnings)
	}

	ctx.allocateNativeSVGRelIDs()
	slide := []byte(`<p:sld><p:cSld><p:spTree></p:spTree></p:cSld></p:sld>`)
	out, err := ctx.insertNativeSVGPics(1, slide, ctx.nativeSVGInserts[1])
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{`<p:ph type="pic" idx="11"/>`, `<a:custGeom>`, `<a:ln w="12700">`} {
		if !strings.Contains(got, want) {
			t.Errorf("native SVG picture lost %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `prst="rect"`) {
		t.Errorf("native SVG picture fell back to a rect:\n%s", got)
	}
}

func warned(ctx *singlePassContext, sub string) bool {
	for _, w := range ctx.warnings {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

// An SVG whose size cannot be read at all is the only case with no picture:
// it is refuse-class IMAGE_ASSET_UNAVAILABLE, not a warning string.
func TestNativeSVGWithoutSizeAndRasteriserIsRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nosize.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := nativeSVGCtx(t, dir, true)
	item := ContentItem{Type: ContentImage, PlaceholderID: "pic", Value: ImageContent{Path: path, Alt: "x", Bounds: &types.BoundingBox{Width: 100, Height: 100}}}
	ctx.processImageContent(1, 0, item, picPlaceholderWithGeometry(), 0)
	if len(ctx.nativeSVGInserts[1]) != 0 {
		t.Fatal("unreadable SVG must not embed")
	}
	for _, f := range ctx.fitFindings {
		if f.Code == patterns.ErrCodeImageAssetUnavailable && f.Action == "refuse" {
			return
		}
	}
	t.Fatalf("no IMAGE_ASSET_UNAVAILABLE refuse finding: %+v", ctx.fitFindings)
}

// A cover crop of an SVG reports IMAGE_HEAVY_CROP like a raster (J2P-065).
func TestSVGCoverCropReportsHeavyCrop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logo.svg")
	if err := os.WriteFile(path, []byte(wideLogoSVG), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := nativeSVGCtx(t, dir, true)
	item := ContentItem{Type: ContentImage, PlaceholderID: "pic", Value: ImageContent{Path: path, Alt: "x", Bounds: &types.BoundingBox{Width: 1100000, Height: 1000000}}}
	ctx.processImageContent(1, 0, item, picPlaceholderWithGeometry(), 0)
	for _, f := range ctx.fitFindings {
		if f.Code == patterns.ErrCodeImageHeavyCrop {
			return
		}
	}
	t.Fatalf("no IMAGE_HEAVY_CROP for a 4:1 SVG in a 1.1:1 frame: %+v", ctx.fitFindings)
}

func writeJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// withExifOrientation inserts an APP1/Exif segment carrying Orientation o
// (big-endian TIFF) right after the JPEG SOI.
func withExifOrientation(t *testing.T, path string, o byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, o, 0, 0, 0, 0, 0, 0}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	n := len(payload) + 2
	seg := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	out := append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A 1200x800 JPEG tagged orientation 6 is displayed 800x1200: it is embedded as
// an upright copy and placed by that aspect (J2P-066).
func TestEXIFRotatedJPEGIsEmbeddedUpright(t *testing.T) {
	for _, o := range []byte{5, 6, 7, 8} {
		dir := t.TempDir()
		path := filepath.Join(dir, "photo.jpg")
		writeJPEG(t, path, 120, 80)
		withExifOrientation(t, path, o)

		ctx := newSinglePassContext("", nil, nil, false, nil)
		t.Cleanup(func() {
			for _, c := range ctx.svgCleanupFuncs {
				c()
			}
		})
		frame := types.BoundingBox{Width: 300, Height: 300}
		ctx.processRegularImage(1, path, "photo", frame, nil, 0, "cover")
		rels := ctx.slideRelUpdates[1]
		if len(rels) != 1 {
			t.Fatalf("orientation %d: not placed: %v", o, ctx.warnings)
		}
		// Displayed 80x120 into a square: the tall axis is trimmed, not the wide one.
		c := rels[0].crop
		if c == nil || c.T == 0 || c.T != c.B || c.L != 0 || c.R != 0 {
			t.Errorf("orientation %d: crop %+v, want top/bottom trim of the displayed portrait", o, c)
		}
		if rels[0].imagePath == path {
			t.Errorf("orientation %d: original with its tag was embedded", o)
		}
		f, err := os.Open(rels[0].imagePath)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(f)
		_ = f.Close()
		if err != nil || cfg.Width != 80 || cfg.Height != 120 {
			t.Errorf("orientation %d: embedded %dx%d (%v), want 80x120", o, cfg.Width, cfg.Height, err)
		}
	}
}

func TestEXIFOrientationOneLeavesFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.jpg")
	writeJPEG(t, path, 120, 80)
	withExifOrientation(t, path, 1)
	got, cleanup, err := uprightJPEG(path)
	if err != nil || cleanup != nil || got != path {
		t.Fatalf("orientation 1 rewritten: %q %v %v", got, cleanup != nil, err)
	}
}

// IMAGE_HEAVY_CROP names the installed pack images a cover fit would crop less,
// and a full-bleed frame is not told to use contain (go-slide-creator-h5zc7).
func TestHeavyCropOffersPackAlternativesAndNoContainWhenFullBleed(t *testing.T) {
	root := t.TempDir()
	pack := filepath.Join(root, "photos")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	writeJPEG(t, filepath.Join(pack, "square.jpg"), 100, 100)
	writeJPEG(t, filepath.Join(pack, "wide.jpg"), 400, 100)
	if err := os.WriteFile(filepath.Join(pack, "manifest.json"), []byte(`{"images":[{"name":"square","file":"square.jpg"},{"name":"wide","file":"wide.jpg"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_ASSETS", root)

	dir := t.TempDir()
	path := filepath.Join(dir, "logo.svg")
	if err := os.WriteFile(path, []byte(wideLogoSVG), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(frame types.BoundingBox) patterns.FitFinding {
		ctx := nativeSVGCtx(t, dir, true)
		ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
		item := ContentItem{Type: ContentImage, PlaceholderID: "pic", Value: ImageContent{Path: path, Alt: "x", Bounds: &frame}}
		ctx.processImageContent(1, 0, item, picPlaceholderWithGeometry(), 0)
		for _, f := range ctx.fitFindings {
			if f.Code == patterns.ErrCodeImageHeavyCrop {
				return f
			}
		}
		t.Fatalf("no IMAGE_HEAVY_CROP for frame %+v: %+v", frame, ctx.fitFindings)
		return patterns.FitFinding{}
	}

	// A near-square frame: a 4:1 logo is heavily cropped; the square photo fits.
	f := run(types.BoundingBox{Width: 1100000, Height: 1000000})
	alts, _ := f.Fix.Params["alternatives"].([]patterns.CropAlternative)
	if len(alts) == 0 || alts[0].Ref != "photos:square" {
		t.Errorf("alternatives = %+v, want photos:square first", alts)
	}
	if f.Fix.Params["value"] != "contain" {
		t.Errorf("a framed picture keeps the contain suggestion: %v", f.Fix.Params)
	}

	// A full-bleed frame (>= 90% of the slide width): no contain suggestion.
	f = run(types.BoundingBox{Width: 12192000, Height: 6858000})
	if _, has := f.Fix.Params["value"]; has {
		t.Errorf("full-bleed frame must not suggest contain: %v", f.Fix.Params)
	}
}
