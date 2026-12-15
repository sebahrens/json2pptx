package generator

import (
	"fmt"
	"strings"
)

// Cover-family text goes into the layout's own placeholders where it has one
// for it, never into a free text box drawn over the layout
// (go-slide-creator-unhiz).

// maxLeadHPt is the largest declared size (1/100 pt) of a lead-line placeholder:
// the oversized numerals and kickers a divider sets in a body placeholder are
// decoration, not a line of text.
const maxLeadHPt = 3600

// sectionLeadSlot is the placeholder a section divider's one-line question goes
// in: a body placeholder under the title, as wide as a line of text and set in
// text size. It returns the placeholder as an idx:N id, "" when the layout has
// none (the question is then drawn as a line under the title).
func sectionLeadSlot(shapes []shapeXML) string {
	title := -1
	for i := range shapes {
		if isTitleShape(&shapes[i]) && shapes[i].ShapeProperties.Transform != nil {
			title = i
			break
		}
	}
	if title < 0 {
		return ""
	}
	tb := shapes[title].ShapeProperties.Transform
	best, bestID := int64(-1), ""
	for i := range shapes {
		s := &shapes[i]
		ph := s.NonVisualProperties.NvPr.Placeholder
		if ph == nil || ph.Index == nil || !isContentPlaceholder(s) || s.ShapeProperties.Transform == nil || s.TextBody == nil {
			continue
		}
		if strings.EqualFold(s.NonVisualProperties.ConnectionNonVisual.Name, "Section Number") {
			continue
		}
		t := s.ShapeProperties.Transform
		if t.Offset.Y < tb.Offset.Y+tb.Extent.CY/2 || t.Extent.CX*4 < tb.Extent.CX || t.Extent.CX < 2*t.Extent.CY/3 {
			continue
		}
		if size := extractFontSizeFromShape(s); size > maxLeadHPt {
			continue
		}
		if best < 0 || t.Offset.Y < best {
			best, bestID = t.Offset.Y, fmt.Sprintf("idx:%d", *ph.Index)
		}
	}
	return bestID
}

// dateSlot is the placeholder a cover's byline goes in when its layout prompts
// for a date there: an unfilled body placeholder the layout prompts a date field in. It is
// found by what the layout says in it, not by its position or order.
func dateSlot(shapes []shapeXML) *shapeXML {
	for i := range shapes {
		s := &shapes[i]
		ph := s.NonVisualProperties.NvPr.Placeholder
		if ph == nil || s.TextBody == nil || isTitleShape(s) || !isContentPlaceholder(s) {
			continue
		}
		if s.promptsDate && isShapeTextEmpty(s) {
			return s
		}
	}
	return nil
}
