package generator

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// A chart that runs into the takeaway strip pushes the takeaway down; the
// source then stays below it (or is skipped) and never jumps above it
// (go-slide-creator-u10g7).
func TestPlaceBandsKeepSourceBelowTakeaway(t *testing.T) {
	slideWithChartTo := func(bottom int64) []byte {
		return []byte(fmt.Sprintf(`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree><p:pic><p:nvPicPr><p:cNvPr id="4" name="Chart"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"/></p:blipFill><p:spPr><a:xfrm><a:off x="900000" y="1500000"/><a:ext cx="8200000" cy="%d"/></a:xfrm></p:spPr></p:pic></p:spTree></p:cSld></p:sld>`, bottom-1_500_000))
	}
	rect := func(y, cy int64) template.ChromeRect {
		return template.ChromeRect{X: 1_000_000, Y: y, CX: 8_000_000, CY: cy}
	}
	for name, chartBottom := range map[string]int64{"chart into the takeaway": 4_300_000, "chart into both bands": 4_600_000} {
		frame := template.ChromeFrame{Content: rect(1_000_000, 3_000_000), Takeaway: rect(4_000_000, 400_000), Source: rect(4_450_000, 300_000)}
		ctx := newSinglePassContext("", nil, nil, true, nil)
		ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
		ctx.slideContentMap = map[int]SlideSpec{1: {LayoutID: "slideLayout1"}}
		p := ctx.placeBands(1, slideWithChartTo(chartBottom), frame, true, false, true)
		if !p.takeawayShown {
			continue
		}
		if p.sourceShown && p.source.Y < p.takeaway.Y+p.takeaway.CY {
			t.Errorf("%s: source at y=%d sits above the takeaway's bottom edge %d", name, p.source.Y, p.takeaway.Y+p.takeaway.CY)
		}
	}
}
