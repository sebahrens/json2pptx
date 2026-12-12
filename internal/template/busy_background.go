package template

import (
	"bytes"
	"image"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout whose artwork is spread over the page (cut-out figures and brush
// strokes in every corner, a photograph or pattern behind the whole slide)
// leaves no frame the content can keep clear of: the content frame reserves
// side stripes and footer blocks, not scattered art. Such a layout is flagged
// busy and a content slide on it is reported once per deck
// (go-slide-creator-vp9ll).

const (
	// busyArtCoverage is the share of the slide that picture artwork covers
	// at which a layout is busy.
	busyArtCoverage = 0.25
	// busyPictureFar and busyPictureEdge are the shares of a background
	// picture's samples that differ from its commonest colour and that sit on
	// a colour edge at which the picture is busy: a flat colour with a few
	// shapes, or a smooth gradient, is not.
	busyPictureFar  = 0.45
	busyPictureEdge = 0.05
	busyGrid        = 48
)

// layoutBusyBackground reports whether the layout (with its master's artwork
// when it shows it) is busy: picture artwork covering busyArtCoverage of the
// slide, or a background picture that busyStats finds busy.
func (r *Reader) layoutBusyBackground(layoutPath string, layoutData []byte, masterPath string, masterData []byte, showMaster bool, slideW, slideH int64) bool {
	if slideW <= 0 || slideH <= 0 {
		return false
	}
	art, err := parseArtRegions(layoutData, "layout")
	if err != nil {
		return false
	}
	if showMaster {
		if m, merr := parseArtRegions(masterData, "master"); merr == nil {
			art = append(art, m...)
		}
	}
	if artCoverage(art, slideW, slideH) >= busyArtCoverage {
		return true
	}
	media, ok := r.backgroundMedia(layoutPath, layoutData, masterPath, masterData)
	if !ok {
		return false
	}
	data, err := r.ReadFile(media)
	if err != nil || len(data) > bgArtMaxBytes {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	far, edge := busyStats(img)
	return far >= busyPictureFar && edge >= busyPictureEdge
}

// artCoverage is the share of the slide the regions cover (their union on a
// coarse grid, clipped to the slide). A region over a third of the slide is a
// backdrop, not artwork, and is left out.
func artCoverage(regions []types.DecorRegion, slideW, slideH int64) float64 {
	const g = busyGrid
	var covered [g][g]bool
	for _, d := range regions {
		if d.Width <= 0 || d.Height <= 0 || d.Width*d.Height*3 > slideW*slideH {
			continue
		}
		x0, x1 := max(d.X, 0), min(d.X+d.Width, slideW)
		y0, y1 := max(d.Y, 0), min(d.Y+d.Height, slideH)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		for gy := int(y0 * g / slideH); gy <= int((y1-1)*g/slideH) && gy < g; gy++ {
			for gx := int(x0 * g / slideW); gx <= int((x1-1)*g/slideW) && gx < g; gx++ {
				covered[gy][gx] = true
			}
		}
	}
	n := 0
	for y := range covered {
		for x := range covered[y] {
			if covered[y][x] {
				n++
			}
		}
	}
	return float64(n) / (g * g)
}
