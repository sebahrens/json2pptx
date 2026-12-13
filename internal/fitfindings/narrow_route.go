package fitfindings

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// NarrowFloorPt is the readable floor, in points, of body text on a slide of
// the given size in the deck's viewing mode: the size generation measures a
// box too narrow for its words against (go-slide-creator-kyo6b).
func NarrowFloorPt(viewingMode string, slideWidth, slideHeight int64) float64 {
	frame := shapegrid.FrameScaleFor(slideWidth, slideHeight, 0)
	return float64(generator.FramedMinReadableHPt(tokens.ParseViewingMode(viewingMode), tokens.TextRoleBody, frame)) / 100
}

func narrowBlocks(slide *SlideInput) []generator.NarrowBlock {
	blocks := make([]generator.NarrowBlock, len(slide.Content))
	for j := range slide.Content {
		c := &slide.Content[j]
		blocks[j].PlaceholderID = c.PlaceholderID
		switch c.Type {
		case "image", "diagram", "table", "chart":
		default:
			blocks[j].Words = strings.Fields(strings.Join(extractContentParagraphs(c), " "))
		}
	}
	return blocks
}

// RouteNarrowBodies applies to input the routing generation applies to a
// portable body id whose placeholder is too narrow for its text: the block's
// placeholder_id is rewritten to the placeholder that holds it. It returns the
// findings generation reports for the same slides at the same paths: an info
// placeholder_remapped for each move and a CONTENT_DROPPED warning for each
// block no placeholder holds (go-slide-creator-kyo6b).
func RouteNarrowBodies(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []patterns.FitFinding {
	var findings []patterns.FitFinding
	floor := NarrowFloorPt(input.ViewingMode, slideWidth, slideHeight)
	for si := range input.Slides {
		slide := &input.Slides[si]
		layout := findLayoutForSlide(slide, layouts)
		if layout == nil || len(slide.Content) == 0 {
			continue
		}
		slots := generator.NarrowSlotsOfLayout(layout)
		if len(slots) == 0 {
			continue
		}
		routes := generator.RouteNarrowBlocks(slots, narrowBlocks(slide), floor)
		for j, r := range routes {
			if r.Rerouted {
				findings = append(findings, generator.NarrowRemapFinding(slidepath.ContentField(si, j, "placeholder_id"), slide.Content[j].PlaceholderID, r.PlaceholderID, layout.ID))
				slide.Content[j].PlaceholderID = r.PlaceholderID
			}
			if r.Drop != nil {
				findings = append(findings, generator.NarrowDropFinding(slidepath.ContentIndex(si, j), generator.NarrowDropLocator(j, string(slide.Content[j].Type)), layout.ID, *r.Drop))
			}
		}
	}
	return findings
}

// IsNarrowDropped reports whether text of the given words cannot be set in the
// layout placeholder ph: generation writes none of it, so no fit finding about
// its overflow applies.
func IsNarrowDropped(ph *types.PlaceholderInfo, paragraphs []string, floorPt float64) bool {
	if ph == nil || floorPt <= 0 {
		return false
	}
	slots := []generator.NarrowSlot{{ID: ph.ID, WidthEMU: ph.Bounds.Width, LIns: 91440, RIns: 91440, Font: ph.FontFamily}}
	routes := generator.RouteNarrowBlocks(slots, []generator.NarrowBlock{{PlaceholderID: ph.ID, Words: strings.Fields(strings.Join(paragraphs, " "))}}, floorPt)
	return routes[0].Drop != nil
}

// CopyForNarrowRouting is input with its slides and their content copied one
// level deep, so RouteNarrowBodies can rewrite ids without touching the
// caller's deck.
func CopyForNarrowRouting(input *PresentationInput) *PresentationInput {
	cp := *input
	cp.Slides = append([]SlideInput(nil), input.Slides...)
	for i := range cp.Slides {
		cp.Slides[i].Content = append([]ContentInput(nil), cp.Slides[i].Content...)
	}
	return &cp
}
