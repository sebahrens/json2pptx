package generator

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The painted extent of a slide's exhibit: what a viewer sees, not the frames.
// A filled or outlined shape, a picture, a line and a table paint their whole
// box; a shape that only holds text paints its lines, placed inside the box by
// its anchor (go-slide-creator-d4qrt).

var (
	paintedElemRE  = regexp.MustCompile(`<p:(sp|pic|cxnSp|graphicFrame)[ >]`)
	paintedXfrmRE  = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"\s*/>\s*<a:ext cx="(\d+)" cy="(\d+)"\s*/>`)
	paintedSpPrRE  = regexp.MustCompile(`(?s)<p:spPr\b.*?</p:spPr>`)
	paintedLineRE  = regexp.MustCompile(`(?s)<a:ln\b[^>]*/>|<a:ln\b[^>]*>.*?</a:ln>`)
	paintedFillRE  = regexp.MustCompile(`<a:(solidFill|gradFill|blipFill|pattFill)\b`)
	paintedClearRE = regexp.MustCompile(`<a:solidFill><a:(?:schemeClr|srgbClr) val="\w+"><a:alpha val="0"/></a:(?:schemeClr|srgbClr)></a:solidFill>`)
	paintedBodyRE  = regexp.MustCompile(`<a:bodyPr\b[^>]*>`)
	paintedParaRE  = regexp.MustCompile(`(?s)<a:p>.*?</a:p>`)
	paintedTextRE  = regexp.MustCompile(`<a:t>([^<]*)</a:t>`)
	paintedSizeRE  = regexp.MustCompile(`<a:(?:rPr|defRPr|endParaRPr)\b[^>]*\bsz="(\d+)"`)
	paintedHeadRE  = regexp.MustCompile(`<p:ph\b[^>]*type="(title|ctrTitle|subTitle)"`)
	paintedInsetRE = regexp.MustCompile(`\b(lIns|tIns|rIns|bIns|anchor)="([^"]*)"`)
)

// paintedSpan is the top and bottom of what the slide paints in the exhibit
// column: within the content rows, left of limitX (where the side panel
// starts; a shape reaching into it is a backdrop, not the exhibit).
func paintedSpan(slideData []byte, content template.ChromeRect, limitX int64, font string) (top, bottom int64, found bool) {
	s := string(slideData)
	for _, m := range paintedElemRE.FindAllStringSubmatchIndex(s, -1) {
		tag := s[m[2]:m[3]]
		end := strings.Index(s[m[0]:], "</p:"+tag+">")
		if end < 0 {
			continue
		}
		el := s[m[0] : m[0]+end]
		if paintedHeadRE.MatchString(el) {
			continue
		}
		x := paintedXfrmRE.FindStringSubmatch(el)
		if x == nil {
			continue
		}
		var v [4]int64
		for i := range v {
			v[i], _ = strconv.ParseInt(x[i+1], 10, 64)
		}
		left, y0, cx, y1 := v[0], v[1], v[2], v[1]+v[3]
		if left+cx <= content.X || left >= limitX || left+cx > limitX || y1 <= content.Y || y0 >= content.Bottom() {
			continue
		}
		if tag == "sp" && !paintsBox(el) {
			var ok bool
			if y0, y1, ok = textSpan(el, cx, y0, y1, font); !ok {
				continue
			}
		}
		if !found || y0 < top {
			top = y0
		}
		if !found || y1 > bottom {
			bottom = y1
		}
		found = true
	}
	return top, bottom, found
}

// paintsBox reports whether a shape draws its box: a fill or an outline.
func paintsBox(el string) bool {
	spPr := paintedSpPrRE.FindString(el)
	spPr = paintedClearRE.ReplaceAllString(spPr, "")
	line := paintedLineRE.FindString(spPr)
	return paintedFillRE.MatchString(line) || paintedFillRE.MatchString(paintedLineRE.ReplaceAllString(spPr, ""))
}

// textSpan is the rows the lines of an unfilled text shape occupy inside its
// box top..bottom; ok is false when it holds no text.
func textSpan(el string, cx, top, bottom int64, font string) (int64, int64, bool) {
	ins := map[string]int64{"lIns": 91440, "tIns": 45720, "rIns": 91440, "bIns": 45720}
	anchor := "t"
	for _, a := range paintedInsetRE.FindAllStringSubmatch(paintedBodyRE.FindString(el), -1) {
		if a[1] == "anchor" {
			anchor = a[2]
		} else if n, err := strconv.ParseInt(a[2], 10, 64); err == nil {
			ins[a[1]] = n
		}
	}
	if font == "" {
		font = "Arial"
	}
	var h int64
	hasText := false
	for _, p := range paintedParaRE.FindAllString(el, -1) {
		pt := 18.0
		if sz := paintedSizeRE.FindStringSubmatch(p); sz != nil {
			n, _ := strconv.Atoi(sz[1])
			pt = float64(n) / 100
		}
		var text strings.Builder
		for _, t := range paintedTextRE.FindAllStringSubmatch(p, -1) {
			text.WriteString(t[1])
		}
		lines := 1
		if strings.TrimSpace(text.String()) != "" {
			hasText = true
			m, err := textfit.MeasureStyledRuns(textfit.StyledMeasureParams{
				Runs:     []textfit.StyledRun{{Text: text.String()}},
				FontName: font,
				FontPt:   pt,
				WidthEMU: cx - ins["lIns"] - ins["rIns"],
			})
			if err == nil && m.Lines > 1 {
				lines = m.Lines
			}
		}
		h += int64(float64(lines) * pt * 1.2 * float64(types.EMUPerPoint))
	}
	if !hasText {
		return 0, 0, false
	}
	t, b := top+ins["tIns"], bottom-ins["bIns"]
	h = max(0, min(h, b-t))
	switch anchor {
	case "b":
		t = b - h
	case "ctr":
		t += (b - t - h) / 2
	}
	return t, t + h, true
}
