package generator

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A native table on a dark page (go-slide-creator-0q0io): its bands, highlight
// tints and conditional fills are paper-coloured tints of an accent, and its
// ink is the template's dark text. darkenTableXML re-resolves each cell the
// way darkenNativeXML does a diagram shape: pale surfaces step to a tint of the
// page, and text that no longer reads steps to a theme ink that does.

var (
	darkTcRE   = regexp.MustCompile(`(?s)<a:tc\b.*?</a:tc>`)
	darkTcPrRE = regexp.MustCompile(`(?s)<a:tcPr\b[^>]*>.*?</a:tcPr>`)
	darkRPrRE  = regexp.MustCompile(`(?s)<a:rPr\b([^>]*?)(/>|>(.*?)</a:rPr>)`)
)

// tableCanvas is the dark-page rules a table is re-inked with.
func (c TableRenderConfig) tableCanvas() *patterns.DarkCanvas {
	if c.darkCanvas != nil {
		return c.darkCanvas
	}
	return tableDarkCanvas(c.Theme)
}

// tableDarkCanvas is the dark-page rules for a table's theme, nil on a light page.
func tableDarkCanvas(theme *types.ThemeInfo) *patterns.DarkCanvas {
	if theme == nil {
		return nil
	}
	d, ok := patterns.NewDarkCanvas(theme.Colors, theme.ColorMap, "")
	if !ok {
		return nil
	}
	return d
}

func darkenTableXML(xml string, d *patterns.DarkCanvas) string {
	if d == nil {
		return xml
	}
	return darkTcRE.ReplaceAllStringFunc(xml, func(tc string) string { return darkenTableCell(tc, d) })
}

func darkenTableCell(tc string, d *patterns.DarkCanvas) string {
	surface := d.Page()
	tcPr := darkTcPrRE.FindString(tc)
	if tcPr != "" {
		// Borders sit before the fill; only the cell's own solid fill counts.
		head := tcPr
		if i := strings.LastIndex(head, "</a:lnB>"); i >= 0 {
			head = head[i:]
		}
		if m := darkFillRE.FindStringSubmatch(head); m != nil {
			tone := patterns.SurfaceTone{Color: m[2]}
			if m[1] == "srgbClr" {
				tone.Color = "#" + m[2]
			}
			for _, mod := range darkModRE.FindAllStringSubmatch(m[3], -1) {
				v, _ := strconv.Atoi(mod[2])
				switch mod[1] {
				case "lumMod":
					tone.LumMod = v
				case "lumOff":
					tone.LumOff = v
				case "tint":
					tone.Tint = v
				case "shade":
					tone.Shade = v
				}
			}
			if repl, ok := d.Surface(tone, true); ok {
				tc = strings.Replace(tc, tcPr, strings.Replace(tcPr, m[0], nativeToneFillXML(repl), 1), 1)
				if c, ok := d.Resolve(repl); ok {
					surface = c
				}
			} else if c, ok := d.Resolve(tone); ok {
				surface = c
			}
		}
	}
	return darkRPrRE.ReplaceAllStringFunc(tc, func(run string) string {
		m := darkRPrRE.FindStringSubmatch(run)
		attrs, inner := m[1], m[3]
		pt := 0.0
		if sz := darkAttrSzRE.FindStringSubmatch(attrs); sz != nil {
			v, _ := strconv.Atoi(sz[1])
			pt = float64(v) / 100
		}
		bold := darkAttrBoldE.MatchString(attrs)
		color := "dk1" // what a run with no colour inherits from the table style
		if fm := darkFillRE.FindStringSubmatch(inner); fm != nil {
			color = fm[2]
			if fm[1] == "srgbClr" {
				color = "#" + color
			}
		}
		repl := d.InkOn(color, surface, pt, bold)
		if repl == "" {
			return run
		}
		fill := fmt.Sprintf(`<a:solidFill><a:schemeClr val="%s"/></a:solidFill>`, repl)
		if fm := darkFillRE.FindString(inner); fm != "" {
			return strings.Replace(run, fm, fill, 1)
		}
		return `<a:rPr` + attrs + `>` + fill + inner + `</a:rPr>`
	})
}
