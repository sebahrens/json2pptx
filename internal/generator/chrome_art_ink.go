package generator

import (
	"bytes"
	"encoding/xml"
	"image"
	"path"
	"strings"

	_ "image/gif"  // register the decoders chromeArtInk reads
	_ "image/jpeg" // register the decoders chromeArtInk reads
	_ "image/png"  // register the decoders chromeArtInk reads

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/svggen"
)

// chromeInkAlpha is the alpha (of 255) at and above which a pixel counts as
// ink: anti-aliased fringes and near-transparent padding do not.
const chromeInkAlpha = 24

// chromeInkRasterPx is the size, on the longer side, an SVG is rasterized at to
// find its ink: enough to place an edge within about 1% of the picture.
const chromeInkRasterPx = 160

// chromeInkMaxPixels bounds the raster read for its ink: a larger picture keeps
// its frame (a template logo is never this big; a photograph has no margin).
const chromeInkMaxPixels = 12_000_000

// imageInkFractions is the part of a picture its pixels cover: the bounding box
// of the pixels that are not (nearly) transparent, as fractions 0..1 of the
// picture's width and height. A logo exported with a transparent margin covers
// less than its frame. ok is false when the image is unreadable or has no
// transparency to measure (an opaque raster, a picture whose ink is all of it),
// and the whole frame is then the ink.
func imageInkFractions(data []byte) (x0, y0, x1, y1 float64, ok bool) {
	if len(data) == 0 {
		return 0, 0, 0, 0, false
	}
	if isSVGData(data) {
		raster, err := svggen.RasterizeSVGToPNG(data, chromeInkRasterPx)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		data = raster
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width*cfg.Height > chromeInkMaxPixels {
		return 0, 0, 0, 0, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, 0, 0, false
	}
	if op, isOpaque := img.(interface{ Opaque() bool }); isOpaque && op.Opaque() {
		return 0, 0, 0, 0, false
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return 0, 0, 0, 0, false
	}
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a>>8 >= chromeInkAlpha {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		return 0, 0, 0, 0, false // fully transparent: nothing to trim to
	}
	w, h := float64(b.Dx()), float64(b.Dy())
	return float64(minX-b.Min.X) / w, float64(minY-b.Min.Y) / h,
		float64(maxX+1-b.Min.X) / w, float64(maxY+1-b.Min.Y) / h, true
}

// isSVGData reports an SVG document (its first element is <svg>, after any
// XML declaration, comment or whitespace).
func isSVGData(data []byte) bool {
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	return bytes.Contains(bytes.ToLower(head), []byte("<svg"))
}

// partRelTargets maps a part's relationship ids to the package paths they
// target (internal targets only).
func (ctx *singlePassContext) partRelTargets(partPath string) map[string]string {
	dir := path.Dir(partPath)
	data, err := ctx.readFileWithSyntheticFallback(path.Join(dir, "_rels", path.Base(partPath)+".rels"))
	if err != nil {
		return nil
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(data, &rels) != nil {
		return nil
	}
	out := make(map[string]string, len(rels.Items))
	for _, r := range rels.Items {
		if r.Mode != "External" && r.Target != "" {
			out[r.ID] = template.ResolveRelativePath(dir, r.Target)
		}
	}
	return out
}

// trimPictureArtToInk narrows each picture obstacle among obstacles (the artwork
// of the part at partPath) to the pixels it actually draws: an `outline` the
// size of the ink, so a logo whose file carries a transparent margin does not
// count as covering the margin. Rotated, flipped and cropped pictures keep
// their frame, as does any picture whose image cannot be read or measured.
func (ctx *singlePassContext) trimPictureArtToInk(obstacles []footerObstacle, partPath string) {
	var targets map[string]string
	for i := range obstacles {
		o := &obstacles[i]
		if o.kind != footerArtPictureKind || o.embed == "" || o.outline != nil {
			continue
		}
		if o.box.Rot != 0 || o.box.FlipH || o.box.FlipV || o.cropped {
			continue
		}
		if targets == nil {
			if targets = ctx.partRelTargets(partPath); targets == nil {
				return
			}
		}
		media := targets[o.embed]
		if media == "" || !strings.HasPrefix(media, "ppt/media/") {
			continue
		}
		data, err := ctx.readFileWithSyntheticFallback(media)
		if err != nil {
			continue
		}
		x0, y0, x1, y1, ok := imageInkFractions(data)
		if !ok {
			continue
		}
		o.outline = inkRectOutline(o.box, x0, y0, x1, y1)
	}
}

// inkRectOutline is the rectangle the fractions x0..x1, y0..y1 of box cover, as
// an outline polygon in slide coordinates.
func inkRectOutline(box transformXML, x0, y0, x1, y1 float64) []footerPoint {
	bx, by := float64(box.Offset.X), float64(box.Offset.Y)
	bw, bh := float64(box.Extent.CX), float64(box.Extent.CY)
	return []footerPoint{
		{bx + x0*bw, by + y0*bh}, {bx + x1*bw, by + y0*bh},
		{bx + x1*bw, by + y1*bh}, {bx + x0*bw, by + y1*bh},
	}
}
