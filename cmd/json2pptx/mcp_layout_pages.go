package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// layoutPageEntry is one template layout a layout_page slide can name: its
// name and id, and its boxes (slot names) with what each holds.
type layoutPageEntry struct {
	Layout string       `json:"layout"`
	ID     string       `json:"id"`
	Slots  orderedSlots `json:"slots"`
	// VerticalText marks a layout whose text runs rotated: a page on it renders
	// sideways, so it is for vertical scripts only.
	VerticalText bool `json:"vertical_text,omitempty"`
}

// orderedSlots is a layout's boxes in reading order (rows top to bottom, boxes
// of a row left to right), serialised as a JSON object in that order: a Go map
// would list them by name, and a template names its boxes in drawing order
// (go-slide-creator-bf54o).
type orderedSlots struct {
	names []string
	takes map[string]string
}

// UnmarshalJSON reads the boxes of an object in the order it lists them.
func (o *orderedSlots) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return err
	}
	o.names, o.takes = nil, map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		name, _ := key.(string)
		var takes string
		if err := dec.Decode(&takes); err != nil {
			return err
		}
		o.names = append(o.names, name)
		o.takes[name] = takes
	}
	return nil
}

// MarshalJSON writes the boxes as an object in reading order.
func (o orderedSlots) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, n := range o.names {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(n)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(o.takes[n])
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// addLayoutPagesToSlideKinds answers list_slide_kinds kinds:["layout_page"]
// with the named template's layouts and, for each, the slots a layout_page
// slide fills: box name, what it takes and its size budget in characters.
func addLayoutPagesToSlideKinds(result map[string]any, analysis *types.TemplateAnalysis) {
	if analysis == nil {
		result["layout_pages_note"] = "Pass template to list its layouts with their slot names, types and budgets (examine_template has the full report)."
		return
	}
	var pages []layoutPageEntry
	var unboxed []string
	for i := range analysis.Layouts {
		slots := layoutPageSlots(&analysis.Layouts[i])
		if len(slots.names) == 0 {
			unboxed = append(unboxed, analysis.Layouts[i].ID+" "+analysis.Layouts[i].Name)
			continue
		}
		pages = append(pages, layoutPageEntry{Layout: analysis.Layouts[i].Name, ID: analysis.Layouts[i].ID, Slots: slots, VerticalText: analysis.Layouts[i].IsVerticalText()})
	}
	result["layout_pages"] = pages
	if len(unboxed) > 0 {
		// Static pages (photo intros, dividers drawn as art, blanks): a layout_page
		// on one carries no slots (go-slide-creator-rcopd).
		result["layout_pages_no_boxes"] = unboxed
	}
	result["slot_shapes"] = semantic.BoxShapes()
	result["layout_pages_note"] = "layout is a name or id; slots lists boxes in reading order (row r, column c) with what each takes, its budget in characters, font size and role (figure, caption of <picture>). A slot value is one of slot_shapes[].slot; a raw slide's content item carries the same value under content_item's typed key. layout_pages_no_boxes: static pages (id name) with no slot; layout_page names them with slots {}."
}

// layoutPageSlots describes a layout's fillable boxes: every placeholder a slide
// can fill, not the date, footer and page-number chrome.
func layoutPageSlots(lm *types.LayoutMetadata) orderedSlots {
	slots := orderedSlots{takes: map[string]string{}}
	for _, h := range examine.ReadingOrder(lm.Placeholders) {
		ph := &lm.Placeholders[h.Index]
		if ph.ID == "" || types.IsAutoFilledPlaceholder(ph.ID) || types.IsDisclosurePlaceholder(*ph) || ph.Role == types.PlaceholderRoleSectionNumber || isFurnitureRole(ph.Role) {
			continue
		}
		takes := layoutPageBoxTakes(ph.Type)
		if takes == "" || !boxHoldsReadableLine(ph) {
			continue
		}
		if n := generator.ReportedMaxChars(ph); n > 0 && strings.HasPrefix(takes, "text") {
			takes += fmt.Sprintf(" ≤%d", n)
		}
		if ph.Type == types.PlaceholderImage {
			if aspect, px := examine.PictureBox(ph.Bounds.Width, ph.Bounds.Height); px != "" {
				takes += fmt.Sprintf(" %.2f:1, %s px", aspect, px)
			}
		}
		if ph.FontSize > 0 && strings.HasPrefix(takes, "text") {
			takes += fmt.Sprintf(" %gpt", float64(ph.FontSize)/100)
		}
		if hint := h.String(); hint != "" {
			takes += ", " + hint
		}
		slots.names = append(slots.names, ph.ID)
		slots.takes[ph.ID] = takes
	}
	// The layout's own text boxes (a headline, tagline or label drawn on the
	// layout) take a slot too: filling one replaces the layout's sample words
	// (go-slide-creator-5va5s).
	for i := range lm.StaticText {
		st := &lm.StaticText[i]
		if slots.takes[st.Slot] != "" {
			continue
		}
		takes := "text"
		if n := generator.ReportedMaxChars(&types.PlaceholderInfo{Type: types.PlaceholderBody, Bounds: st.Bounds, FontSize: st.FontSize, MaxChars: st.AsPlaceholder().MaxChars}); n > 0 {
			takes += fmt.Sprintf(" ≤%d", n)
		}
		if st.FontSize > 0 {
			takes += fmt.Sprintf(" %gpt", float64(st.FontSize)/100)
		}
		takes += fmt.Sprintf(", layout text box (%s) now reading %q", st.Role, truncateRunes(st.Text, 24))
		slots.names = append(slots.names, st.Slot)
		slots.takes[st.Slot] = takes
	}
	return slots
}

// truncateRunes cuts s to n runes with an ellipsis.
func truncateRunes(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

// layoutPageBoxTakes names what a placeholder type takes; "" for a box no slot
// fills.
func layoutPageBoxTakes(t types.PlaceholderType) string {
	switch t {
	case types.PlaceholderTitle, types.PlaceholderSubtitle:
		return "text"
	case types.PlaceholderBody:
		return "text or bullets"
	case types.PlaceholderContent:
		return "text, bullets, chart or table"
	case types.PlaceholderImage:
		return "picture"
	case types.PlaceholderChart:
		return "chart"
	case types.PlaceholderTable:
		return "table"
	}
	return ""
}

// boxHoldsReadableLine reports whether a text box can hold one short line at the
// readable body size of the default viewing mode. A box that cannot is refused
// whatever it is given (TEXT_BELOW_READABLE_MIN, "cannot hold readable text of
// any length"), so the listing leaves it out instead of offering a slot that
// always fails: asp-fonts' 12pt prompts 0.20in high and its 8pt foot strips
// (go-slide-creator-ti89n). A box with no geometry, and a picture, chart or
// table box, is kept.
func boxHoldsReadableLine(ph *types.PlaceholderInfo) bool {
	if !strings.HasPrefix(layoutPageBoxTakes(ph.Type), "text") || ph.NoAutofit || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return true
	}
	floor := tokens.MinReadableHPt(tokens.ViewingModePresentation, tokens.TextRoleBody)
	res, err := textfit.Calculate(textfit.Params{
		WidthEMU: ph.Bounds.Width, HeightEMU: ph.Bounds.Height, FontSizeHPt: floor,
		FontName: ph.FontFamily, Paragraphs: []string{"Source"}, ExtraSpacingPt: ph.SpcBefPt,
		PlaceholderInsets: true, InsetsEMU: ph.InsetsEMU,
	})
	if err != nil {
		return true
	}
	return !res.Overflow && (res.FontScale <= 0 || res.FontScale >= 100000)
}

// isFurnitureRole reports the roles of page furniture a template draws, which a
// slide never fills: a body-typed strip at the page foot the template classes
// as footer (go-slide-creator-ti89n).
func isFurnitureRole(r types.PlaceholderRole) bool {
	return r == types.PlaceholderRoleFooter || r == types.PlaceholderRoleDate || r == types.PlaceholderRolePageNumber
}
