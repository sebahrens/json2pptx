package patterns

import "encoding/json"

// textPara is one paragraph of a shape_grid text object ({paragraphs}). It is
// the superset of the fields the patterns emit; every optional field is
// omitted when zero, so a pattern that never sets it emits the same JSON as
// before the per-pattern copies of this type were folded into one
// (go-slide-creator-c5bkt). Field order is the marshalled key order.
type textPara struct {
	Content    string  `json:"content"`
	Size       float64 `json:"size"`
	Bold       bool    `json:"bold,omitempty"`
	Italic     bool    `json:"italic,omitempty"`
	Color      string  `json:"color,omitempty"`
	Align      string  `json:"align,omitempty"`
	Font       string  `json:"font,omitempty"`
	Alpha      float64 `json:"alpha,omitempty"`
	SpaceAfter float64 `json:"space_after,omitempty"`
	Bullet     bool    `json:"bullet,omitempty"`
	// Figure keeps the value at the size it was fitted to (shapegrid's
	// paragraph "figure").
	Figure     bool    `json:"figure,omitempty"`
	Suffix     string  `json:"suffix,omitempty"`
	SuffixSize float64 `json:"suffix_size,omitempty"`
}

// textBox is a shape_grid text object: paragraphs, the default horizontal
// alignment and vertical anchor, and optional per-side insets in points (nil
// keeps the shape's own margin).
type textBox struct {
	Paragraphs    []textPara `json:"paragraphs"`
	Align         string     `json:"align"`
	VerticalAlign string     `json:"vertical_align"`
	Vert          string     `json:"vert,omitempty"`
	InsetLeft     *float64   `json:"inset_left,omitempty"`
	InsetRight    *float64   `json:"inset_right,omitempty"`
	InsetTop      *float64   `json:"inset_top,omitempty"`
	InsetBottom   *float64   `json:"inset_bottom,omitempty"`
}

// json marshals the text box into the raw payload a shape carries.
func (t textBox) json() json.RawMessage {
	data, _ := json.Marshal(t)
	return data
}

// textOf is a text box of the given paragraphs with the box's default
// alignment and vertical anchor set: the constructor the per-pattern text
// builders share.
func textOf(align, anchor string, ps ...textPara) json.RawMessage {
	return textBox{Paragraphs: ps, Align: align, VerticalAlign: anchor}.json()
}

// simpleText is a text box of one paragraph whose alignment is also the
// box's default: the shape most single-label builders emit.
func simpleText(content string, size float64, bold bool, color, align, anchor string) json.RawMessage {
	return textBox{
		Paragraphs:    []textPara{{Content: content, Size: size, Bold: bold, Color: color, Align: align}},
		Align:         align,
		VerticalAlign: anchor,
	}.json()
}

// labelText is simpleText anchored in the middle: one aligned label.
func labelText(content string, size float64, bold bool, color, align string) json.RawMessage {
	return simpleText(content, size, bold, color, align, "ctr")
}

// boldCtrText is one bold label centred both ways in the given ink: the badge
// numeral, step name or tab label most patterns draw.
func boldCtrText(content string, size float64, color string) json.RawMessage {
	return labelText(content, size, true, color, "ctr")
}

// optPt returns a pointer to pt, or nil for 0: the inset of a text box that
// only sets a side when it is non-zero.
func optPt(pt float64) *float64 {
	if pt == 0 {
		return nil
	}
	return &pt
}
