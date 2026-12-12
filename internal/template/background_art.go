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
	// bgArtDiff is the channel difference (of 255) at which a sample is art
	// rather than the plain background.
	bgArtDiff = 48
)

var bgBlipRe = regexp.MustCompile(`(?s)<p:bg>.*?<a:blip[^>]*?r:embed="([^"]+)"`)

// backgroundArtRegion returns the bottom-edge artwork of the layout's (else the
// master's) background picture, in slide EMU.
func (r *Reader) backgroundArtRegion(layoutPath string, layoutData []byte, masterPath string, masterData []byte, slideW, slideH int64) (types.DecorRegion, bool) {
	if slideW <= 0 || slideH <= 0 {
		return types.DecorRegion{}, false
	}
	part, data := layoutPath, layoutData
	if !bgBlipRe.Match(layoutData) {
		if hasBackground(layoutData) {
			return types.DecorRegion{}, false // a solid or gradient layout background hides the master's
		}
		part, data = masterPath, masterData
	}
	m := bgBlipRe.FindSubmatch(data)
	if m == nil || part == "" {
		return types.DecorRegion{}, false
	}
	media, ok := r.relationshipTarget(part, string(m[1]))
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
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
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
