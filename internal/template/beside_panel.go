package template

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// BesidePanel is the laid-out text of a takeaway set beside the exhibit: the
// lead sentence, its support points, the size they are set in and the
// least height the panel needs. The frame (does it fit?) and the generator (draw
// it) read the same layout, so what is measured is what is drawn
// (go-slide-creator-gh5tj).
type BesidePanel struct {
	Lead    string
	Support []string
	// LeadPt is the text's size in points at frame scale 1.
	LeadPt float64
	// HeightEMU is the height of its text with the air above and below.
	HeightEMU int64
}

const besideLineHeight = 1.2

// besideTextWidthEMU is the width the panel's text wraps at: the panel minus
// the padding on both sides.
func besideTextWidthEMU(panelCX int64, k float64) int64 {
	return panelCX - int64((2*patterns.TakeawayBesidePadPt)*k*types.EMUPerPoint)
}

func besideLines(text, font string, bold bool, pt float64, widthEMU int64, k float64) int {
	font = strings.TrimSpace(font)
	if font == "" {
		font = "Arial"
	}
	m, err := textfit.MeasureStyledRuns(textfit.StyledMeasureParams{
		Runs:     []textfit.StyledRun{{Text: text, Bold: bold}},
		FontName: font,
		FontPt:   pt * k,
		WidthEMU: int64(float64(widthEMU) * takeawayWrapSlack),
	})
	if err != nil || m.Lines < 1 {
		return 1
	}
	return m.Lines
}

// LayoutBesidePanel lays a takeaway out in a side panel panelCX wide, set in
// font at frame scale k: at TakeawayBesideLargePt when the whole text stays
// within TakeawayBesideLargeMaxLines lines, else at TakeawayBesideLeadPt.
func LayoutBesidePanel(text, font string, panelCX int64, k float64) BesidePanel {
	if k <= 0 {
		k = 1
	}
	lead, support := patterns.SplitBesideTakeaway(text)
	width := besideTextWidthEMU(panelCX, k)
	indent := int64(patterns.TakeawayBesideIndentPt * k * types.EMUPerPoint)
	measure := func(pt float64) (int, float64) {
		lines := besideLines(lead, font, true, pt, width, k)
		h := 2 * patterns.TakeawayPadPt
		for i, point := range support {
			if i == 0 {
				h += patterns.TakeawayBesideLeadGapPt
			} else {
				h += patterns.TakeawayBesidePointGapPt
			}
			lines += besideLines(point, font, false, pt, width-indent, k)
		}
		return lines, h + float64(lines)*pt*besideLineHeight + takeawaySafetyPt
	}
	pt := patterns.TakeawayBesideLargePt
	lines, h := measure(pt)
	if lines > patterns.TakeawayBesideLargeMaxLines {
		pt = patterns.TakeawayBesideLeadPt
		_, h = measure(pt)
	}
	return BesidePanel{Lead: lead, Support: support, LeadPt: pt, HeightEMU: int64(math.Ceil(h*k)) * types.EMUPerPoint}
}

// takeawaySafetyPt is the slack so a renderer that sets the text a little
// taller than measured does not run it out of the panel.
const takeawaySafetyPt = 4.0
