package template

import (
	"bytes"
	"encoding/xml"
	"image"
	_ "image/jpeg" // decoders for picture backgrounds
	_ "image/png"
	"path"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Picture backgrounds that bake the footer art into the image (a logo, a
// colour block along the bottom) draw it without a shape the decor parser can
// see, so drawn content ran across it (go-slide-creator-ltp2r: Qualis Health,
// State U). backgroundArtRegion reads the background picture of a layout (else
// its master), finds the art along the bottom edge of an otherwise plain
// picture and reports it as a decor region the footer logic treats like any
// other footer artwork.

const (
	// bgArtGrid is the sample grid the picture is reduced to.
	bgArtGrid = 160
	// bgArtMaxBytes bounds the picture read for the analysis.
	bgArtMaxBytes = 16 << 20
	// bgArtMaxPixels bounds the decoded picture: a PNG's decoded size is
	// width x height x depth, unrelated to its file size, and the analysis
	// reduces it to a 160x160 grid anyway (go-slide-creator-zjihs).
	bgArtMaxPixels = 40_000_000
	// bgArtDiff is the channel difference (of 255) at which a sample is art
	// rather than the plain background.
	bgArtDiff = 48
)

var (
	bgSpanRe = regexp.MustCompile(`(?s)<p:bg>.*?</p:bg>`)
	bgBlipRe = regexp.MustCompile(`<a:blip[^>]*?r:embed="([^"]+)"`)
)

// backgroundBlip returns the relationship id of the picture the part's
// background (its <p:bg>, and only that) is filled with.
func backgroundBlip(data []byte) []byte {
	span := bgSpanRe.Find(data)
	if span == nil {
		return nil
	}
	if m := bgBlipRe.FindSubmatch(span); m != nil {
		return m[1]
	}
	return nil
}

// backgroundArtRegion returns the bottom-edge artwork of the layout's (else the
// master's) background picture, in slide EMU.
func (r *Reader) backgroundArtRegion(layoutPath string, layoutData []byte, masterPath string, masterData []byte, slideW, slideH int64) (types.DecorRegion, bool) {
	if slideW <= 0 || slideH <= 0 {
		return types.DecorRegion{}, false
	}
	media, ok := r.backgroundMedia(layoutPath, layoutData, masterPath, masterData)
	if !ok {
		return types.DecorRegion{}, false
	}
	region, ok := r.cachedBackgroundArt(media)
	if !ok {
		return types.DecorRegion{}, false
	}
	return types.DecorRegion{
		Source: "background", Name: "Background picture art",
		X: region.X * slideW / bgArtGrid, Y: region.Y * slideH / bgArtGrid,
		Width: region.Width * slideW / bgArtGrid, Height: region.Height * slideH / bgArtGrid,
	}, true
}

// backgroundMedia resolves the picture the layout's (else the master's)
// background is filled with.
func (r *Reader) backgroundMedia(layoutPath string, layoutData []byte, masterPath string, masterData []byte) (string, bool) {
	part, data := layoutPath, layoutData
	if backgroundBlip(layoutData) == nil {
		if hasBackground(layoutData) {
			return "", false // a solid or gradient layout background hides the master's
		}
		part, data = masterPath, masterData
	}
	id := backgroundBlip(data)
	if id == nil || part == "" {
		return "", false
	}
	return r.relationshipTarget(part, string(id))
}

func hasBackground(data []byte) bool { return bytes.Contains(data, []byte("<p:bg>")) }

// relationshipTarget resolves relationship id of part to a package path.
func (r *Reader) relationshipTarget(part, id string) (string, bool) {
	rels := path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
	data, err := r.ReadFile(rels)
	if err != nil {
		return "", false
	}
	var parsed pptx.RelationshipsXML
	if xml.Unmarshal(data, &parsed) != nil {
		return "", false
	}
	for _, rel := range parsed.Relationships {
		if rel.ID == id && !strings.EqualFold(rel.TargetMode, "External") {
			return ResolveRelativePath(path.Dir(part), rel.Target), true
		}
	}
	return "", false
}

type bgArtEntry struct {
	region types.DecorRegion // in bgArtGrid units
	ok     bool
	stats  pictureStats // busy-picture measures (entries keyed "busy:"+media)
}

// decodeBoundedImage decodes a template picture only when its declared pixel
// count is within bgArtMaxPixels; a larger (or undecodable) picture reports
// false, so the analyses treat it as having no art.
func decodeBoundedImage(data []byte) (image.Image, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > bgArtMaxPixels {
		return nil, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err == nil
}

func (r *Reader) cachedBackgroundArt(media string) (types.DecorRegion, bool) {
	r.layoutMu.Lock()
	if e, ok := r.bgArt[media]; ok {
		r.layoutMu.Unlock()
		return e.region, e.ok
	}
	r.layoutMu.Unlock()
	var e bgArtEntry
	if data, err := r.ReadFile(media); err == nil && len(data) <= bgArtMaxBytes {
		if img, ok := decodeBoundedImage(data); ok {
			e.region, e.ok = bottomArt(img)
		}
	}
	r.layoutMu.Lock()
	if r.bgArt == nil {
		r.bgArt = map[string]bgArtEntry{}
	}
	r.bgArt[media] = e
	r.layoutMu.Unlock()
	return e.region, e.ok
}

// bottomArt finds artwork along the bottom edge of a picture whose middle is
// one plain colour: the box (in bgArtGrid units) from the first sampled row
// below 55% of the height that carries art to the bottom edge. ok is false for
// a picture with no plain middle (a photograph, a gradient), art that does not
// reach the lower tenth, or art starting above 55%.
func bottomArt(img image.Image) (types.DecorRegion, bool) {
	b := img.Bounds()
	if b.Dx() < 8 || b.Dy() < 8 {
		return types.DecorRegion{}, false
	}
	const g = bgArtGrid
	var px [g][g][3]int
	for y := 0; y < g; y++ {
		for x := 0; x < g; x++ {
			r, gr, bl, _ := img.At(b.Min.X+x*b.Dx()/g, b.Min.Y+y*b.Dy()/g).RGBA()
			px[y][x] = [3]int{int(r >> 8), int(gr >> 8), int(bl >> 8)}
		}
	}
	// The plain colour: the most common one (4 bits a channel) in the middle band.
	counts := map[[3]int]int{}
	total := 0
	for y := g * 20 / 100; y < g*55/100; y++ {
		for x := 0; x < g; x++ {
			c := px[y][x]
			counts[[3]int{c[0] >> 4, c[1] >> 4, c[2] >> 4}]++
			total++
		}
	}
	var ref [3]int
	best := 0
	for k, n := range counts {
		if n > best {
			best, ref = n, [3]int{k[0]<<4 + 8, k[1]<<4 + 8, k[2]<<4 + 8}
		}
	}
	if best*100 < total*85 {
		return types.DecorRegion{}, false
	}
	art := func(c [3]int) bool {
		for i := range c {
			d := c[i] - ref[i]
			if d < -bgArtDiff || d > bgArtDiff {
				return true
			}
		}
		return false
	}
	top, bottom, left, right := -1, -1, g, -1
	for y := g * 55 / 100; y < g; y++ {
		n := 0
		first, last := g, -1
		for x := 0; x < g; x++ {
			if art(px[y][x]) {
				n++
				first, last = min(first, x), max(last, x)
			}
		}
		if n*100 < g*2 {
			continue
		}
		if top < 0 {
			top = y
		}
		bottom = y
		left, right = min(left, first), max(right, last)
	}
	if top < 0 || bottom < g*88/100 || (bottom-top+1)*100 < g*4 {
		return types.DecorRegion{}, false
	}
	return types.DecorRegion{X: int64(left), Y: int64(top), Width: int64(right - left + 1), Height: int64(g - top)}, true
}

// busyStats reduces img to the sample grid and measures the area content is
// drawn on (the middle 80% by the rows 15% to 55%): the share of samples that differ from the
// picture's most common colour (4 bits a channel) by more than bgArtDiff on any
// channel, and the share whose right or lower neighbour differs by that much.
// Art along the edges (a logo block, a footer band) is not counted.
func busyStats(img image.Image) (nonDominant, edge float64) {
	b := img.Bounds()
	if b.Dx() < 8 || b.Dy() < 8 {
		return 0, 0
	}
	const g = bgArtGrid
	var px [g][g][3]int
	for y := 0; y < g; y++ {
		for x := 0; x < g; x++ {
			r, gr, bl, _ := img.At(b.Min.X+x*b.Dx()/g, b.Min.Y+y*b.Dy()/g).RGBA()
			px[y][x] = [3]int{int(r >> 8), int(gr >> 8), int(bl >> 8)}
		}
	}
	x0, x1, y0, y1 := g/10, g*9/10, g*15/100, g*55/100
	counts := map[[3]int]int{}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := px[y][x]
			counts[[3]int{c[0] >> 4, c[1] >> 4, c[2] >> 4}]++
		}
	}
	var ref [3]int
	best := 0
	for k, n := range counts {
		if n > best {
			best, ref = n, [3]int{k[0]<<4 + 8, k[1]<<4 + 8, k[2]<<4 + 8}
		}
	}
	differs := func(a, c [3]int) bool {
		for i := range a {
			if d := a[i] - c[i]; d < -bgArtDiff || d > bgArtDiff {
				return true
			}
		}
		return false
	}
	var far, edges int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if differs(px[y][x], ref) {
				far++
			}
			if (x+1 < x1 && differs(px[y][x], px[y][x+1])) || (y+1 < y1 && differs(px[y][x], px[y+1][x])) {
				edges++
			}
		}
	}
	n := float64((x1 - x0) * (y1 - y0))
	return float64(far) / n, float64(edges) / n
}
