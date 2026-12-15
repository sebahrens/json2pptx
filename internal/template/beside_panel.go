package template

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// BesidePanel is the laid-out text of a takeaway set beside the exhibit: the
// lead sentence, its support points, the sizes they are set in and the
// height the panel needs. The frame (does it fit?) and the generator (draw
// it) read the same layout, so what is measured is what is drawn
// (go-slide-creator-gh5tj).
type BesidePanel struct {
	Lead    string
	Support []string
	// LeadPt is the lead's size in points at frame scale 1.
	LeadPt float64
	// HeightEMU is the panel's height: its text with the air above and below.
	HeightEMU int64
}

const besideLineHeight = 1.2

// besideTextWidthEMU is the width the panel's text wraps at: the panel minus
// the accent bar, the bar-to-text inset and the right padding.
func besideTextWidthEMU(panelCX int64, k float64) int64 {
	return panelCX - int64((patterns.TakeawayBarPt+patterns.TakeawayTextInsetPt+patterns.TakeawayBesidePadPt)*k*types.EMUPerPoint)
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
// font at frame scale k. A lead that would run past
// patterns.TakeawayBesideLeadMaxLines at the lead size steps down to the
// subhead size.
func LayoutBesidePanel(text, font string, panelCX int64, k float64) BesidePanel {
	if k <= 0 {
		k = 1
	}
	lead, support := patterns.SplitBesideTakeaway(text)
	width := besideTextWidthEMU(panelCX, k)
	leadPt := patterns.TakeawayBesideLeadPt
	leadLines := besideLines(lead, font, true, leadPt, width, k)
	if leadLines > patterns.TakeawayBesideLeadMaxLines {
		leadPt = patterns.TakeawayBesideLeadSmallPt
		leadLines = besideLines(lead, font, true, leadPt, width, k)
	}
	h := 2*patterns.TakeawayBesidePadPt + float64(leadLines)*leadPt*besideLineHeight
	indent := int64(patterns.TakeawayBesideIndentPt * k * types.EMUPerPoint)
	for i, point := range support {
		if i == 0 {
			h += patterns.TakeawayBesideLeadGapPt
		} else {
			h += patterns.TakeawayBesidePointGapPt
		}
		h += float64(besideLines(point, font, false, patterns.TakeawayBesideSupportPt, width-indent, k)) * patterns.TakeawayBesideSupportPt * besideLineHeight
	}
	h += takeawaySafetyPt
	return BesidePanel{Lead: lead, Support: support, LeadPt: leadPt, HeightEMU: int64(math.Ceil(h*k)) * types.EMUPerPoint}
}

// takeawaySafetyPt is the slack so a renderer that sets the text a little
// taller than measured does not run it out of the panel.
const takeawaySafetyPt = 4.0
