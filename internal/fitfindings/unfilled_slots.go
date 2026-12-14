package fitfindings

import (
	"sort"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// maxUnfilledCandidates bounds the swap_layout candidates one finding names.
const maxUnfilledCandidates = 3

// isSlotPlaceholder reports the non-text placeholders generation drops when no
// content fills them (picture, chart, table).
func isSlotPlaceholder(t types.PlaceholderType) bool {
	return t == types.PlaceholderImage || t == types.PlaceholderChart || t == types.PlaceholderTable
}

// CollectUnfilledSlotFindings projects the render-time PLACEHOLDER_UNFILLED
// finding at validate time, from the layout's picture / chart / table slots
// against the slide's content items, with sibling layouts that would carry the
// slide without the empty slots (go-slide-creator-g5v2f). One finding per slide
// and slot kind, so a four-picture layout given one photo reports "3 of 4" once.
func CollectUnfilledSlotFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, w, h int64) []patterns.FitFinding {
	if input == nil || len(layouts) == 0 {
		return nil
	}
	predicted := PredictSlideLayouts(input, layouts)
	var out []patterns.FitFinding
	for si, slide := range input.Slides {
		if si >= len(predicted) || predicted[si] == nil {
			continue
		}
		out = append(out, unfilledSlotsOnSlide(si, slide, predicted[si], layouts, w, h)...)
	}
	return out
}

func unfilledSlotsOnSlide(si int, slide deckinput.SlideInput, layout *types.LayoutMetadata, layouts []types.LayoutMetadata, w, h int64) []patterns.FitFinding {
	filled := map[*types.PlaceholderInfo]bool{}
	for ci := range slide.Content {
		if ph := slideinfer.FindPlaceholderByID(slide.Content[ci].PlaceholderID, layout.Placeholders); ph != nil {
			filled[ph] = true
		}
	}
	byKind := map[types.PlaceholderType]*patterns.UnfilledSlots{}
	var order []types.PlaceholderType
	filledOfKind := map[types.PlaceholderType]int{}
	area := map[types.PlaceholderType]float64{}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if !isSlotPlaceholder(ph.Type) || types.IsDisclosurePlaceholder(*ph) {
			continue
		}
		u := byKind[ph.Type]
		if u == nil {
			u = &patterns.UnfilledSlots{Kind: slotKindName(ph.Type)}
			byKind[ph.Type] = u
			order = append(order, ph.Type)
		}
		u.Total++
		if filled[ph] {
			filledOfKind[ph.Type]++
			continue
		}
		if ph.Type == types.PlaceholderImage && slide.OptionalPictureSlots {
			continue
		}
		u.Names = append(u.Names, ph.ID)
		area[ph.Type] += float64(ph.Bounds.Width) * float64(ph.Bounds.Height)
	}
	var out []patterns.FitFinding
	for _, t := range order {
		u := byKind[t]
		if len(u.Names) == 0 {
			continue
		}
		if w > 0 && h > 0 {
			u.AreaPct = 100 * area[t] / (float64(w) * float64(h))
		}
		u.Candidates = unfilledSlotCandidates(slide, layout, layouts, filledOfKind)
		out = append(out, patterns.PlaceholderUnfilledSlots(slidepath.Slide(si), si+1, *u))
	}
	return out
}

// slotKindName is the OOXML spelling the render-time finding uses.
func slotKindName(t types.PlaceholderType) string {
	switch t {
	case types.PlaceholderChart:
		return "chart"
	case types.PlaceholderTable:
		return "tbl"
	}
	return "pic"
}

// unfilledSlotCandidates lists layouts of the template that carry the slide
// with exactly the slots it fills: every content placeholder resolves, and each
// slot kind occurs as often as the slide fills it. A layout of another
// canonical type (cover, divider, closing, blank) is not a sibling.
func unfilledSlotCandidates(slide deckinput.SlideInput, current *types.LayoutMetadata, layouts []types.LayoutMetadata, filledOfKind map[types.PlaceholderType]int) []string {
	type scored struct {
		id    string
		delta int
	}
	var found []scored
	for i := range layouts {
		l := &layouts[i]
		if l.ID == current.ID || l.CanonicalType != current.CanonicalType {
			continue
		}
		if !layoutCarriesSlide(slide, l, filledOfKind) {
			continue
		}
		d := len(l.Placeholders) - len(current.Placeholders)
		if d < 0 {
			d = -d
		}
		found = append(found, scored{l.ID, d})
	}
	sort.SliceStable(found, func(a, b int) bool { return found[a].delta < found[b].delta })
	var ids []string
	for _, f := range found {
		if len(ids) == maxUnfilledCandidates {
			break
		}
		ids = append(ids, f.id)
	}
	return ids
}

func layoutCarriesSlide(slide deckinput.SlideInput, l *types.LayoutMetadata, filledOfKind map[types.PlaceholderType]int) bool {
	for ci := range slide.Content {
		if slideinfer.FindPlaceholderByID(slide.Content[ci].PlaceholderID, l.Placeholders) == nil {
			return false
		}
	}
	count := map[types.PlaceholderType]int{}
	for i := range l.Placeholders {
		if isSlotPlaceholder(l.Placeholders[i].Type) {
			count[l.Placeholders[i].Type]++
		}
	}
	for _, t := range []types.PlaceholderType{types.PlaceholderImage, types.PlaceholderChart, types.PlaceholderTable} {
		if count[t] != filledOfKind[t] {
			return false
		}
	}
	return true
}
