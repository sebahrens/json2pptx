package generator

import (
	"math"
	"strconv"
)

const (
	// foldedSubtitleShare is the subtitle's size as a share of the title's
	// (percent): a second, subordinate line under the title.
	foldedSubtitleShare = 50
	// foldedSubtitleMinHPt keeps the subtitle at or above this size (hundredths
	// of a point, standard frame) unless the title is itself smaller.
	foldedSubtitleMinHPt = 1400
)

// sizeFoldedSubtitle sets the paragraphs of a subtitle folded into a title
// placeholder (from is the 1-based index of the first one; 0 is none) at half
// the title's size and in regular weight, so a cover on a one-placeholder title
// layout reads as a title over a subtitle, not as one three-line title
// (go-slide-creator-cppu2). k is the slide's frame scale.
func sizeFoldedSubtitle(shape *shapeXML, from int, k float64) {
	if from <= 1 || shape == nil || shape.TextBody == nil || from > len(shape.TextBody.Paragraphs) {
		return
	}
	paras := shape.TextBody.Paragraphs
	title := runSize(paras[0])
	if title == 0 {
		title = extractFontSizeFromShape(shape)
	}
	if title == 0 {
		return
	}
	if k <= 0 {
		k = 1
	}
	size := title * foldedSubtitleShare / 100
	if floor := int(math.Round(foldedSubtitleMinHPt * k)); size < floor {
		size = min(floor, title)
	}
	for i := from - 1; i < len(paras); i++ {
		for j := range paras[i].Runs {
			run := &paras[i].Runs[j]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			run.RunProperties.FontSize = strconv.Itoa(size)
			run.RunProperties.Bold = "0"
		}
	}
}

// runSize is the explicit size of a paragraph's first sized run, 0 when none.
func runSize(p paragraphXML) int {
	for _, run := range p.Runs {
		if run.RunProperties == nil {
			continue
		}
		if sz, err := strconv.Atoi(run.RunProperties.FontSize); err == nil && sz > 0 {
			return sz
		}
	}
	return 0
}
