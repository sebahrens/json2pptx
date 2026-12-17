package generator

import (
	"regexp"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

const nbsp = " "

const defaultSubtitlePt = 24.0

const monthNames = `(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)`

// dateTokenRE matches the date forms a dateline carries: "15 November 2026",
// "November 15, 2026", "November 2026", "Q3 2026" / "H1 FY26".
var dateTokenRE = regexp.MustCompile(`\b(?:\d{1,2} ` + monthNames + `\.? \d{4}|` + monthNames + `\.? \d{1,2}, \d{4}|` + monthNames + `\.? \d{4}|[QH][1-4] (?:FY)?\d{2,4})\b`)

// keepDatesTogether joins the words of each date token with non-breaking
// spaces so a wrap never strands the year on its own line
// (go-slide-creator-9bmaz).
func keepDatesTogether(text string) string {
	return dateTokenRE.ReplaceAllStringFunc(text, func(m string) string {
		return strings.ReplaceAll(m, " ", nbsp)
	})
}

// shapeTextWidth is the frame width available to text after the bodyPr insets
// (OOXML default 0.1in per side).
func shapeTextWidth(shape *shapeXML) int64 {
	w, _ := getShapeDimensions(shape)
	l, r := int64(91440), int64(91440)
	if tb := shape.TextBody; tb != nil && tb.BodyProperties != nil {
		if tb.BodyProperties.LIns != nil {
			l = *tb.BodyProperties.LIns
		}
		if tb.BodyProperties.RIns != nil {
			r = *tb.BodyProperties.RIns
		}
	}
	return w - l - r
}

// subtitleLines measures text in shape's current width at its font size.
func subtitleLines(shape *shapeXML, text, fontName string) int {
	w := shapeTextWidth(shape)
	if w <= 0 {
		return 0
	}
	return subtitleTextLines(text, fontName, subtitlePt(shape), w, 1)
}

func subtitleTextLines(text, fontName string, fontPt float64, width int64, maxLines int) int {
	m, err := textfit.MeasureRun(text, fontName, fontPt, width, maxLines)
	if err != nil {
		return 0
	}
	return m.Lines
}

// subtitlePt is the size the subtitle is measured at, in points.
func subtitlePt(shape *shapeXML) float64 {
	size := extractFontSizeFromShape(shape)
	if size <= 0 {
		return defaultSubtitlePt
	}
	return float64(size) / 100
}

// SubtitleCapacity measures writing guidance at the size and width used by
// subtitle wrapping. Longer subtitles may span the title's width. The total
// estimates how much ordinary text fits vertically, even when it wraps.
func SubtitleCapacity(subtitle, title *types.PlaceholderInfo, bodyFont string) (total, oneLine, lines int) {
	if subtitle == nil {
		return 0, 0, 0
	}
	outerWidth := subtitle.Bounds.Width
	if title != nil {
		outerWidth = max(outerWidth, title.Bounds.Width)
	}
	insets := [4]int64{91440, 45720, 91440, 45720}
	if subtitle.InsetsEMU != nil {
		insets = *subtitle.InsetsEMU
	}
	width := outerWidth - insets[0] - insets[2]
	if width <= 0 || subtitle.Bounds.Height <= 0 {
		return 0, 0, 0
	}
	size := subtitle.SubtitleParagraphSizeHPt
	if size == 0 {
		for _, level := range subtitle.LevelStyles {
			if level.SizeSource == types.StyleSourceLayout && level.SizeHundredthsPt > 0 {
				size = level.SizeHundredthsPt
				break
			}
		}
	}
	fontPt := defaultSubtitlePt
	if size > 0 {
		fontPt = float64(size) / 100
	}
	height := subtitle.Bounds.Height - insets[1] - insets[3]
	lines = max(1, int(float64(height)/(fontPt*1.2*types.EMUPerPoint)))
	const sample = "The steering committee reviewed progress and agreed on a revised delivery plan. "
	probe := strings.Repeat(sample, 16)
	capacity := func(allowed int) int {
		firstOver := sort.Search(len(probe), func(i int) bool {
			n := subtitleTextLines(probe[:i+1], bodyFont, fontPt, width, allowed)
			return n == 0 || n > allowed
		})
		return len(strings.TrimRight(probe[:firstOver], " "))
	}
	oneLine = capacity(1)
	if oneLine == 0 {
		return 0, 0, 0
	}
	return capacity(lines), oneLine, lines
}

// subtitleOneLinePrefix is the longest whole-word start of text that holds on
// one line in shape's width, "" when not even the first word does.
func subtitleOneLinePrefix(shape *shapeXML, text, fontName string) string {
	words := strings.Fields(strings.ReplaceAll(text, nbsp, " "))
	for n := len(words) - 1; n >= 1; n-- {
		candidate := strings.Join(words[:n], " ")
		if subtitleLines(shape, candidate, fontName) <= 1 {
			return strings.TrimRight(candidate, ",;:")
		}
	}
	return ""
}

// fitTitleSlideSubtitle prepares a title / closing subtitle before it is
// populated: date tokens are kept together, and a subtitle that would wrap in
// a placeholder narrower than the slide's title is widened to the title's
// span (its left edge and width). A subtitle that still wraps reports
// SUBTITLE_WRAPS. Abstract's 3.0in and p-style's 3.3in cover subtitles used
// to wrap "Steering committee read-out | 1 October 2026" to an orphaned
// "2026" (go-slide-creator-9bmaz). Returns content with the rewritten value.
func (ctx *singlePassContext) fitTitleSlideSubtitle(shapes []shapeXML, content []ContentItem, layoutID string, slideIndex int) []ContentItem {
	titleIdx := -1
	for i := range shapes {
		if isTitleShape(&shapes[i]) && shapes[i].ShapeProperties.Transform != nil {
			titleIdx = i
			break
		}
	}
	var out []ContentItem
	for j, item := range content {
		text, ok := item.Value.(string)
		if item.Type != ContentTitleSlideTitle || !ok || text == "" || isTitlePlaceholder(item.PlaceholderID) {
			continue
		}
		if out == nil {
			out = append([]ContentItem(nil), content...)
		}
		text = keepDatesTogether(text)
		out[j].Value = text
		idx, _, found := newPlaceholderResolver(shapes, layoutID).ResolveWithFallback(item.PlaceholderID)
		if !found || idx == titleIdx || shapes[idx].ShapeProperties.Transform == nil {
			continue
		}
		sub := &shapes[idx]
		lines := subtitleLines(sub, text, ctx.themeForLayout(layoutID).bodyFont)
		if lines <= 1 {
			continue
		}
		if titleIdx >= 0 {
			tx := shapes[titleIdx].ShapeProperties.Transform
			if tx.Extent.CX > sub.ShapeProperties.Transform.Extent.CX {
				// Copy: the transform may be shared with resolved layout data.
				widened := *sub.ShapeProperties.Transform
				widened.Offset.X, widened.Extent.CX = tx.Offset.X, tx.Extent.CX
				sub.ShapeProperties.Transform = &widened
				lines = subtitleLines(sub, text, ctx.themeForLayout(layoutID).bodyFont)
			}
		}
		if lines > 1 {
			font := ctx.themeForLayout(layoutID).bodyFont
			ctx.emitFitFinding(patterns.SubtitleWraps(slidepath.ContentIndex(slideIndex, j), slideIndex+1, lines, subtitlePt(sub), subtitleOneLinePrefix(sub, text, font)))
		}
	}
	if out == nil {
		return content
	}
	return out
}
