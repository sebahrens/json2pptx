package template

import "github.com/sebahrens/json2pptx/internal/types"

// A page-wide run of small touching shapes (a honeycomb, a row of tiles) is one
// ornament drawn as many. Judged shape by shape, each passed for a corner logo
// and excludeCornerArt cut the content column past one after the other, down to
// its minimum width (go-slide-creator-ials7: LibreOffice Impress themes built
// for a 16:9 page and saved on a 4:3 canvas put such a band across the body).

const (
	// tiledBandMinShapes is the fewest touching shapes that make a tiled band.
	tiledBandMinShapes = 6
	// tiledBandMinWidthPct is the share of the slide width a band spans.
	tiledBandMinWidthPct = 80
	// tiledBandMinKeepPct is the share of the content height stepping around a
	// band must leave.
	tiledBandMinKeepPct = 55
)

// tiledBands groups the small artwork shapes that touch each other and
// returns the box of every group wide enough to be a band, with the indices of
// the regions that belong to one.
func tiledBands(regions []types.DecorRegion, w, h int64) ([]types.DecorRegion, map[int]bool) {
	var small []int
	for i, d := range regions {
		if d.Width > 0 && d.Height > 0 && d.Width*100 <= w*25 && d.Height*10 <= h*3 {
			small = append(small, i)
		}
	}
	if len(small) < tiledBandMinShapes {
		return nil, nil
	}
	tol := w / 100
	touch := func(a, b types.DecorRegion) bool {
		return a.X <= b.X+b.Width+tol && b.X <= a.X+a.Width+tol &&
			a.Y <= b.Y+b.Height+tol && b.Y <= a.Y+a.Height+tol
	}
	var bands []types.DecorRegion
	members := map[int]bool{}
	seen := map[int]bool{}
	for _, start := range small {
		if seen[start] {
			continue
		}
		seen[start] = true
		group := []int{start}
		for k := 0; k < len(group); k++ {
			for _, j := range small {
				if !seen[j] && touch(regions[group[k]], regions[j]) {
					seen[j] = true
					group = append(group, j)
				}
			}
		}
		if len(group) < tiledBandMinShapes {
			continue
		}
		box := regions[start]
		x1, y1 := box.X+box.Width, box.Y+box.Height
		for _, j := range group[1:] {
			d := regions[j]
			box.X, box.Y = min(box.X, d.X), min(box.Y, d.Y)
			x1, y1 = max(x1, d.X+d.Width), max(y1, d.Y+d.Height)
		}
		box.Width, box.Height = x1-box.X, y1-box.Y
		if (min(x1, w)-max(box.X, 0))*100 < w*tiledBandMinWidthPct {
			continue
		}
		bands = append(bands, box)
		for _, j := range group {
			members[j] = true
		}
	}
	return bands, members
}

// WithoutTiledBands drops the shapes of tiled bands from regions: a title or a
// cover line standing on such a band is the design, not a collision with a mark.
func WithoutTiledBands(regions []types.DecorRegion, slideWidth, slideHeight int64) []types.DecorRegion {
	_, tiled := tiledBands(regions, slideWidth, slideHeight)
	if len(tiled) == 0 {
		return regions
	}
	out := make([]types.DecorRegion, 0, len(regions)-len(tiled))
	for i, d := range regions {
		if !tiled[i] {
			out = append(out, d)
		}
	}
	return out
}

// ClearTiledBands pulls the top or bottom of a content area clear of the tiled
// bands the layout draws into it: under a band in the upper half, above one in
// the lower half. A band that would leave less than tiledBandMinKeepPct of the
// height is a backdrop and moves nothing.
func ClearTiledBands(layout *types.LayoutMetadata, top, bottom, slideWidth, slideHeight int64) (int64, int64) {
	if layout == nil || bottom <= top {
		return top, bottom
	}
	bands, _ := tiledBands(layout.DecorRegions, slideWidth, slideHeight)
	gap := slideHeight * 70 / 10000
	height, mid := bottom-top, top+(bottom-top)/2
	for _, b := range bands {
		if b.Y >= bottom || b.Y+b.Height <= top {
			continue
		}
		newTop, newBottom := top, bottom
		if b.Y+b.Height/2 < mid {
			newTop = max(top, b.Y+b.Height+gap)
		} else {
			newBottom = min(bottom, b.Y-gap)
		}
		if (newBottom-newTop)*100 >= height*tiledBandMinKeepPct {
			top, bottom = newTop, newBottom
		}
	}
	return top, bottom
}
