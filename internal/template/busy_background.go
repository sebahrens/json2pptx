package template

import (
	"bytes"
	"image"
	"math"
	"regexp"
	"strconv"
	"strings"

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
	// backdropPicturePercent is the share of the slide a picture shape covers
	// at which it counts as a backdrop whose content is judged like a
	// background picture.
	backdropPicturePercent = 60
	// busyPhotoResidual and busyPhotoTones are the luminance deviation left
	// after a row-plus-column fit (photoStats) and the number of occupied tone
	// bins at which a picture is a photograph. A flat or two-tone brand
	// background has one to five tones; a vignette or gradient fits the
	// row-plus-column model; the photographs calibrated on sit at 28 or more
	// with 7 or more tones.
	busyPhotoResidual = 24.0
	busyPhotoTones    = 6
	// busyScrimHides is the opacity of a full-slide layout panel at which it
	// mutes a master picture beneath it to a texture (a dark scrim at half
	// opacity leaves a photograph that carries no content of its own).
	busyScrimHides = 0.5
)

// layoutBusyBackground reports whether the layout (with its master's artwork
// when it shows it) is busy: picture artwork covering busyArtCoverage of the
// slide, or a picture behind the content (the background fill, or a picture
// shape across most of the slide on the layout or the master) that
// pictureStats finds busy.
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
	var medias []string
	if media, ok := r.backgroundMedia(layoutPath, layoutData, masterPath, masterData); ok {
		medias = append(medias, media)
	}
	medias = append(medias, r.backdropPictureMedia(layoutPath, layoutData, slideW, slideH)...)
	scrim := layoutScrim(layoutData, slideW, slideH)
	if showMaster && scrim < busyScrimHides {
		medias = append(medias, r.backdropPictureMedia(masterPath, masterData, slideW, slideH)...)
	}
	for _, media := range medias {
		if st := r.cachedPictureStats(media); st.busy() {
			return true
		}
	}
	return false
}

// pictureStats are the measures that decide whether a picture is busy.
type pictureStats struct {
	far, edge, residual float64
	tones               int
}

// busy reports a picture content cannot sit on: one with edges across the
// content area (busyStats), or a photograph (photoStats), whose soft tonal
// variation has no edges the first measure can find.
func (s pictureStats) busy() bool {
	if s.far >= busyPictureFar && s.edge >= busyPictureEdge {
		return true
	}
	return s.residual >= busyPhotoResidual && s.tones >= busyPhotoTones
}

// cachedPictureStats measures a picture once per package.
func (r *Reader) cachedPictureStats(media string) pictureStats {
	key := "busy:" + media
	r.layoutMu.Lock()
	if e, ok := r.bgArt[key]; ok {
		r.layoutMu.Unlock()
		return e.stats
	}
	r.layoutMu.Unlock()
	var st pictureStats
	if data, err := r.ReadFile(media); err == nil && len(data) <= bgArtMaxBytes {
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			st.far, st.edge = busyStats(img)
			st.residual, st.tones = photoStats(img)
		}
	}
	r.layoutMu.Lock()
	if r.bgArt == nil {
		r.bgArt = map[string]bgArtEntry{}
	}
	r.bgArt[key] = bgArtEntry{stats: st}
	r.layoutMu.Unlock()
	return st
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

// photoStats measures how photographic the middle of a picture is. The
// luminance of the sampled area (the content region: 5% to 95% of the width,
// 15% to 85% of the height) is fitted with a row profile plus a column profile
// and the standard deviation of what is left over is returned: a flat colour, a
// linear gradient and a band along an edge fit that model, a photograph or a
// pattern does not. tones counts the 16-level luminance bins that hold at least
// 1% of the samples.
func photoStats(img image.Image) (residual float64, tones int) {
	b := img.Bounds()
	if b.Dx() < 8 || b.Dy() < 8 {
		return 0, 0
	}
	const g = bgArtGrid
	x0, x1, y0, y1 := g*5/100, g*95/100, g*15/100, g*85/100
	w, h := x1-x0, y1-y0
	lum := make([]float64, w*h)
	var hist [16]int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, gr, bl, _ := img.At(b.Min.X+x*b.Dx()/g, b.Min.Y+y*b.Dy()/g).RGBA()
			l := (0.299*float64(r>>8) + 0.587*float64(gr>>8) + 0.114*float64(bl>>8))
			lum[(y-y0)*w+(x-x0)] = l
			hist[min(int(l)/16, 15)]++
		}
	}
	rows, cols := make([]float64, h), make([]float64, w)
	var total float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := lum[y*w+x]
			rows[y] += v
			cols[x] += v
			total += v
		}
	}
	mean := total / float64(w*h)
	for y := range rows {
		rows[y] /= float64(w)
	}
	for x := range cols {
		cols[x] /= float64(h)
	}
	var ss float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			d := lum[y*w+x] - (rows[y] + cols[x] - mean)
			ss += d * d
		}
	}
	for _, n := range hist {
		if n*100 >= w*h {
			tones++
		}
	}
	return math.Sqrt(ss / float64(w*h)), tones
}

// layoutScrim is the opacity (0 to 1) of the most opaque non-placeholder solid
// shape the layout lays over nearly the whole slide, 0 when there is none. A
// designer parks a campus photograph on the master for the cover layouts and
// covers it with a white or brand-colour panel on the content layouts; a
// panel at busyScrimHides or above hides the picture for this purpose.
func layoutScrim(layoutData []byte, slideW, slideH int64) float64 {
	best := 0.0
	for _, sp := range coverSpRe.FindAllString(string(layoutData), -1) {
		if strings.Contains(sp, "<p:ph") {
			continue
		}
		head := sp
		if end := strings.Index(head, "</p:spPr>"); end >= 0 {
			head = head[:end]
		}
		if !strings.Contains(head, "<a:solidFill>") {
			continue
		}
		alpha := 1.0
		if m := coverAlphaRe.FindStringSubmatch(head); m != nil {
			a, _ := strconv.Atoi(m[1])
			alpha = float64(a) / 100000
		}
		xf := backdropXfrmRe.FindStringSubmatch(head)
		if xf == nil {
			continue
		}
		v := [4]int64{}
		for i := range v {
			v[i], _ = strconv.ParseInt(xf[i+1], 10, 64)
		}
		cx, cy := min(v[0]+v[2], slideW)-max(v[0], 0), min(v[1]+v[3], slideH)-max(v[1], 0)
		if cx > 0 && cy > 0 && cx*cy*100 >= slideW*slideH*85 {
			best = max(best, alpha)
		}
	}
	return best
}

var (
	coverSpRe    = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	coverAlphaRe = regexp.MustCompile(`<a:alpha val="(\d+)"`)
)

// pageArtRegions are the pictures and picture-filled shapes of a layout and its
// master.
func pageArtRegions(layoutData, masterData []byte) []types.DecorRegion {
	art, _ := parseArtRegions(layoutData, "layout")
	if m, err := parseArtRegions(masterData, "master"); err == nil {
		art = append(art, m...)
	}
	return art
}
