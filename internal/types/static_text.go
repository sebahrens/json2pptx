package types

import (
	"strconv"
	"strings"
)

// Static text box roles, a guess from size and position.
const (
	StaticRoleTitle = "title" // the layout's headline-sized box
	StaticRoleBody  = "body"  // a running-text box
	StaticRoleLabel = "label" // a short tagline, kicker or caption
)

// StaticTextBox is a text box a layout draws itself (not a placeholder).
type StaticTextBox struct {
	// Slot is the name a layout_page slot or a cover kind addresses the box by:
	// the shape's name in lower case with underscores, made unique with its
	// shape id when two boxes share a name or a placeholder id.
	Slot string
	// Name and ShapeID are the shape's own name and id.
	Name    string
	ShapeID int
	// Index is the placeholder index the engine gives the box on a slide
	// (StaticIndexBase + its position).
	Index  int
	Role   string
	Bounds BoundingBox
	// FontSize is the largest declared run size in hundredths of a point (0
	// when none is declared).
	FontSize int
	// Text is the layout's sample text.
	Text string
}

// StaticIndexBase is the first placeholder index a static text box gets when
// the engine turns it into a placeholder on the output layout; real layouts
// do not use indices this high.
const StaticIndexBase = 900

// StaticTextAt returns the layout's static text box the placeholder id
// "idx:N" addresses (N from StaticIndexBase), nil when there is none.
func (l *LayoutMetadata) StaticTextAt(id string) *StaticTextBox {
	rest, ok := strings.CutPrefix(id, "idx:")
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return nil
	}
	for i := range l.StaticText {
		if l.StaticText[i].Index == n {
			return &l.StaticText[i]
		}
	}
	return nil
}

// AsPlaceholder is the box as the placeholder a slot is checked against: a body
// box of the box's frame and type size, with a character budget from its area
// (half an em per character, 1.2 em lines).
func (st *StaticTextBox) AsPlaceholder() PlaceholderInfo {
	size := st.FontSize
	if size <= 0 {
		size = 1800
	}
	emEMU := int64(size) * EMUPerPoint / 100
	budget := 0
	if emEMU > 0 {
		lines := max(st.Bounds.Height*10/(emEMU*12), 1)
		perLine := max(st.Bounds.Width*2/emEMU, 1)
		budget = int(lines * perLine)
	}
	return PlaceholderInfo{ID: st.Slot, Type: PlaceholderBody, Index: st.Index, Bounds: st.Bounds, FontSize: st.FontSize, MaxChars: budget}
}
