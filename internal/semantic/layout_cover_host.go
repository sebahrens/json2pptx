package semantic

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Cover-family slides (title, section, closing) on a named layout.
//
// A cover's words go into the layout's own title (and subtitle) placeholders;
// nothing is drawn over a content zone. The checks a drawn exhibit needs (a
// content zone of a size, no picture placeholder to cover) do not apply: a
// cover layout is built from a title, a line or two of text and artwork, and
// its zone is the strip the text sits in. What decides is whether the layout
// has a title to carry the headline and whether the headline fits it, measured
// in the layout's inherited type (go-slide-creator-86moj).

// coverFamily reports the kinds whose words sit in a layout's own title
// placeholders: the opening, the dividers and the closing.
func coverFamily(kind SlideKind) bool {
	return kind == KindTitle || kind == KindSection || kind == KindClosing
}

// coverTextSlide reports a cover-family slide made of text only (a title and
// its subtitle, byline or asks): it moves to a named layout like a plain page of
// text, whatever placeholders it fills (textPageSlide admits only title and
// body, and a cover's subtitle goes to the layout's subtitle or body box).
func coverTextSlide(sl *deckinput.SlideInput, kind SlideKind) bool {
	if !coverFamily(kind) || sl.Pattern != nil || sl.ShapeGrid != nil || sl.Compose != nil || sl.Stencil != nil || len(sl.Content) == 0 {
		return false
	}
	for _, c := range sl.Content {
		switch c.Type {
		case "text", "bullets", "image":
		default:
			return false
		}
	}
	return true
}

// coverHostable reports whether a cover-family slide can sit on the layout, and
// why not when it cannot: no title placeholder, a chart or table in the way, or
// a title placeholder the layout hides. A long headline never blocks: it wraps
// and shrinks to its frame. Picture placeholders are not in the way: the slide does not
// emit the ones it leaves empty (the layout's artwork stays).
func coverHostable(lm *types.LayoutMetadata, _ *deckinput.SlideInput) (bool, string) {
	s := shapeOf(lm)
	if s.title == 0 && s.image+s.chart+s.table+s.other+len(s.bodies)+s.badges == 0 {
		// An art layout with no placeholders: the headline goes in the
		// layout's own headline-sized text box (go-slide-creator-tt9qx).
		if titleLikeStatic(lm) != nil {
			return true, ""
		}
	}
	switch {
	case s.title == 0 && s.image+s.chart+s.table+s.other+len(s.bodies)+s.badges == 0:
		return false, coverageReason(s)
	case s.title == 0:
		return false, "the layout has no title placeholder to carry the headline"
	case s.title > 1:
		return false, coverageReason(s)
	case s.chart+s.table > 0:
		return false, "the layout holds a chart or table placeholder, which a cover does not fill"
	}
	ph := titlePlaceholder(lm)
	if ph == nil || hiddenTitle(lm) {
		return false, "the layout hides its title placeholder"
	}
	// Titles never block: a long headline wraps and shrinks in the title frame
	// (the render reports a title it must crush), it does not refuse the layout.
	return true, ""
}

// titleLikeStatic is the static text box of a layout that carries a cover's
// headline: the first headline-sized box in reading order, nil when the layout
// has none.
func titleLikeStatic(lm *types.LayoutMetadata) *types.StaticTextBox {
	for i := range lm.StaticText {
		if lm.StaticText[i].Role == types.StaticRoleTitle {
			return &lm.StaticText[i]
		}
	}
	return nil
}

// placeCoverInStatics addresses a cover-family slide's text to the layout's
// static text boxes: the title to the headline-like box, the next text (the
// subtitle, byline or asks) to the following boxes in reading order. A text
// with no box left is dropped from the slide and named in the result.
func placeCoverInStatics(sl *deckinput.SlideInput, lm *types.LayoutMetadata) (dropped []string) {
	head := titleLikeStatic(lm)
	if head == nil {
		return nil
	}
	var rest []*types.StaticTextBox
	for i := range lm.StaticText {
		if st := &lm.StaticText[i]; st != head {
			rest = append(rest, st)
		}
	}
	kept := sl.Content[:0]
	for _, c := range sl.Content {
		switch {
		case c.PlaceholderID == "title":
			c.PlaceholderID = fmt.Sprintf("idx:%d", head.Index)
		case len(rest) > 0:
			c.PlaceholderID = fmt.Sprintf("idx:%d", rest[0].Index)
			rest = rest[1:]
		default:
			dropped = append(dropped, c.PlaceholderID)
			continue
		}
		kept = append(kept, c)
	}
	sl.Content = kept
	return dropped
}

// staticSlotList names a layout's static text boxes for a message.
func staticSlotList(lm *types.LayoutMetadata) string {
	names := make([]string, len(lm.StaticText))
	for i, st := range lm.StaticText {
		names[i] = st.Slot
	}
	return joinQuoted(names)
}
