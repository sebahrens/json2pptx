package semantic

import (
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// titleMaxLines is the most lines a content slide's headline may take: the
// TITLE_TOO_LONG advisory's limit.
const titleMaxLines = 2

// titlePlaceholder is the layout's title placeholder, nil when it has none.
func titlePlaceholder(lm *types.LayoutMetadata) *types.PlaceholderInfo {
	for i := range lm.Placeholders {
		if ph := &lm.Placeholders[i]; ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle {
			return ph
		}
	}
	return nil
}

// hiddenTitle reports a layout whose title placeholder is not on the slide
// (its frame ends at or above the top edge) or that the classifier tags
// title-hidden: the text is kept for the outline and screen readers, but
// nothing is read from it on the slide (go-slide-creator-du959).
func hiddenTitle(lm *types.LayoutMetadata) bool {
	if hasTag(lm, "title-hidden") {
		return true
	}
	return generator.HiddenTitlePlaceholder(titlePlaceholder(lm))
}

// titleOutOfPlace reports a layout that carries its title at the foot of the
// slide or hides it: a Quote or Statement layout built that way, not a page for
// a headline over content (go-slide-creator-141fa).
func titleOutOfPlace(lm *types.LayoutMetadata) bool {
	return hiddenTitle(lm) || hasTag(lm, "title-at-bottom")
}

// titleBoxOf is the measured frame of the layout's visible title, nil when the
// title is hidden or its frame or type size is unknown.
func titleBoxOf(lm *types.LayoutMetadata) *slides.TitleBox {
	ph := titlePlaceholder(lm)
	if ph == nil || hiddenTitle(lm) || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 {
		return nil
	}
	return &slides.TitleBox{Ph: *ph, MaxLines: titleMaxLines}
}

// withTitleBox gives the entries a layout adds the layout's title frame, so a
// title the placeholder cannot hold refuses the layout.
func withTitleBox(lm *types.LayoutMetadata, add func(kind string, l slides.KindLayout)) func(kind string, l slides.KindLayout) {
	box := titleBoxOf(lm)
	return func(kind string, l slides.KindLayout) {
		l.Title = box
		add(kind, l)
	}
}

// withTableFrame measures the slide's table against the layout's table (or
// body) frame: a table the frame cannot take without dropping rows makes the
// layout a miss (go-slide-creator-sj7r7). A frame of unknown size leaves the
// layout unmeasured.
func withTableFrame(l slides.KindLayout, ph types.PlaceholderInfo) slides.KindLayout {
	if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return l
	}
	boxes := make(map[string]slides.SlotBox, len(l.Boxes)+1)
	for slot, b := range l.Boxes {
		boxes[slot] = b
	}
	boxes["table"] = slides.SlotBox{WidthEMU: ph.Bounds.Width, HeightEMU: ph.Bounds.Height, YEMU: ph.Bounds.Y, Font: ph.FontFamily}
	l.Boxes = boxes
	return l
}
