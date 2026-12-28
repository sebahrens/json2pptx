package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// A template exported from a design tool, or built by changing a default
// deck's slide size, can carry masters and layouts drawn for a smaller canvas
// than its p:sldSz: 10in-wide placeholders on a 20in slide. Every engine
// frame is read from those layouts, so content lands in the top-left corner
// and nothing says why. The layouts are rescaled to the slide once, when the
// package is opened (go-slide-creator-mo1hc).

// CanvasRescale describes a rescaled layout canvas.
type CanvasRescale struct {
	// DesignW and DesignH are the canvas (EMU) the masters and layouts were
	// drawn for; SlideW and SlideH the template's p:sldSz.
	DesignW, DesignH int64
	SlideW, SlideH   int64
}

// ScaleX is the horizontal factor from the design canvas to the slide.
func (c CanvasRescale) ScaleX() float64 { return float64(c.SlideW) / float64(c.DesignW) }

// ScaleY is the vertical factor from the design canvas to the slide.
func (c CanvasRescale) ScaleY() float64 { return float64(c.SlideH) / float64(c.DesignH) }

// Message is the one-line statement of what was rescaled.
func (c CanvasRescale) Message() string {
	return fmt.Sprintf("the template's masters and layouts are drawn for a %.2fx%.2f in canvas but its slide size is %.2fx%.2f in; their geometry and text sizes were scaled to the slide (x%.2f wide, x%.2f high) so content fills it",
		float64(c.DesignW)/914400, float64(c.DesignH)/914400, float64(c.SlideW)/914400, float64(c.SlideH)/914400, c.ScaleX(), c.ScaleY())
}

// designCanvases are the canvases design tools and Office defaults draw
// layouts for, smallest first.
var designCanvases = [][2]int64{
	{9144000, 5143500},  // 10 x 5.625 in (16:9)
	{9144000, 5715000},  // 10 x 6.25 in (16:10)
	{9144000, 6858000},  // 10 x 7.5 in (4:3)
	{12192000, 6858000}, // 13.33 x 7.5 in (16:9)
	{12192000, 7620000}, // 13.33 x 8.33 in (16:10)
}

var (
	canvasXfrmRe  = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"\s*/>(\s*)<a:ext cx="(\d+)" cy="(\d+)"\s*/>`)
	canvasSzRe    = regexp.MustCompile(`(<a:(?:rPr|defRPr|endParaRPr)\b[^>]*?\bsz=")(\d+)(")`)
	canvasMarRe   = regexp.MustCompile(`(\b(?:marL|marR|indent)=")(-?\d+)(")`)
	canvasSldSzRe = regexp.MustCompile(`<p:sldSz\b[^>]*\bcx="(\d+)"[^>]*\bcy="(\d+)"`)
)

func isCanvasPart(name string) bool {
	if !strings.HasSuffix(name, ".xml") {
		return false
	}
	return strings.HasPrefix(name, "ppt/slideMasters/slideMaster") || strings.HasPrefix(name, "ppt/slideLayouts/slideLayout")
}

// DetectCanvasRescale reports whether the package's masters and layouts are
// drawn for a canvas much smaller than its slide size. read returns a part's
// bytes (nil when absent); names lists the package's part names. It returns
// nil for a package whose layouts fill the slide, which is every ordinary
// template: the design canvas must be a standard one that the shapes reach the
// edges of, and at most 60% of the slide wide and 80% high.
func DetectCanvasRescale(names []string, read func(string) []byte) *CanvasRescale {
	m := canvasSldSzRe.FindSubmatch(read("ppt/presentation.xml"))
	if m == nil {
		return nil
	}
	sw, _ := strconv.ParseInt(string(m[1]), 10, 64)
	sh, _ := strconv.ParseInt(string(m[2]), 10, 64)
	if sw <= 0 || sh <= 0 {
		return nil
	}
	var maxR, maxB int64
	for _, name := range names {
		if !isCanvasPart(name) {
			continue
		}
		for _, x := range canvasXfrmRe.FindAllSubmatch(read(name), -1) {
			ox, _ := strconv.ParseInt(string(x[1]), 10, 64)
			oy, _ := strconv.ParseInt(string(x[2]), 10, 64)
			cx, _ := strconv.ParseInt(string(x[4]), 10, 64)
			cy, _ := strconv.ParseInt(string(x[5]), 10, 64)
			maxR, maxB = max(maxR, ox+cx), max(maxB, oy+cy)
		}
	}
	if maxR <= 0 || maxB <= 0 {
		return nil
	}
	for _, c := range designCanvases {
		if c[0] < maxR || c[1] < maxB {
			continue
		}
		// The shapes must reach the candidate's edges: a rail template whose
		// art sits in the left half of a full-size slide is not a small canvas.
		if float64(maxR) < 0.8*float64(c[0]) || float64(maxB) < 0.75*float64(c[1]) {
			return nil
		}
		if float64(c[0]) > 0.6*float64(sw) || float64(c[1]) > 0.8*float64(sh) {
			return nil
		}
		return &CanvasRescale{DesignW: c[0], DesignH: c[1], SlideW: sw, SlideH: sh}
	}
	return nil
}

// ScaleCanvasPart scales the geometry (offsets, extents, indents) of one
// master or layout part by the horizontal and vertical factors and its text
// sizes by the smaller of the two.
func ScaleCanvasPart(data []byte, sx, sy float64) []byte {
	round := func(v float64) string { return strconv.FormatInt(int64(math.Round(v)), 10) }
	num := func(b []byte) float64 { v, _ := strconv.ParseFloat(string(b), 64); return v }
	out := canvasXfrmRe.ReplaceAllFunc(data, func(m []byte) []byte {
		g := canvasXfrmRe.FindSubmatch(m)
		return []byte(`<a:off x="` + round(num(g[1])*sx) + `" y="` + round(num(g[2])*sy) + `"/>` + string(g[3]) +
			`<a:ext cx="` + round(num(g[4])*sx) + `" cy="` + round(num(g[5])*sy) + `"/>`)
	})
	out = FloorFontSizes(scaleAttr(out, canvasSzRe, math.Min(sx, sy)))
	return scaleAttr(out, canvasMarRe, sx)
}

// scaleAttr multiplies the number in the second group of re by factor.
func scaleAttr(data []byte, re *regexp.Regexp, factor float64) []byte {
	return re.ReplaceAllFunc(data, func(m []byte) []byte {
		g := re.FindSubmatch(m)
		v, _ := strconv.ParseFloat(string(g[2]), 64)
		return []byte(string(g[1]) + strconv.FormatInt(int64(math.Round(v*factor)), 10) + string(g[3]))
	})
}

// OpenPackageBytes opens package bytes as a ZIP through a temporary file that
// is unlinked as soon as it is open, so nothing is left behind.
func OpenPackageBytes(data []byte) (*zip.ReadCloser, error) {
	tmp, err := os.CreateTemp("", "json2pptx-rewritten-*.pptx")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return nil, werr
	}
	return zip.OpenReader(tmp.Name())
}

// RescaleCanvasPackage returns the package with its masters and layouts scaled
// to the slide size when DetectCanvasRescale finds a mismatch, and (nil, nil,
// nil) when it does not. Parts other than masters and layouts are copied byte
// for byte.
func RescaleCanvasPackage(zr *zip.Reader) ([]byte, *CanvasRescale, error) {
	cache := make(map[string][]byte)
	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	read := func(name string) []byte {
		if d, ok := cache[name]; ok {
			return d
		}
		for _, f := range zr.File {
			if f.Name != name {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				break
			}
			d, _ := io.ReadAll(io.LimitReader(rc, 64<<20))
			_ = rc.Close()
			cache[name] = d
			return d
		}
		cache[name] = nil
		return nil
	}
	info := DetectCanvasRescale(names, read)
	if info == nil {
		return nil, nil, nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		data := read(f.Name)
		if isCanvasPart(f.Name) {
			data = ScaleCanvasPart(data, info.ScaleX(), info.ScaleY())
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil, nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), info, nil
}
