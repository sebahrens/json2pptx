package main

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
)

// layoutPageEntry is one template layout a layout_page slide can name: its
// name and id, and its boxes (slot names) with what each holds.
type layoutPageEntry struct {
	Layout string            `json:"layout"`
	ID     string            `json:"id"`
	Slots  map[string]string `json:"slots"`
	// VerticalText marks a layout whose text runs rotated: a page on it renders
	// sideways, so it is for vertical scripts only.
	VerticalText bool `json:"vertical_text,omitempty"`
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
	for i := range analysis.Layouts {
		if slots := layoutPageSlots(&analysis.Layouts[i]); len(slots) > 0 {
			pages = append(pages, layoutPageEntry{Layout: analysis.Layouts[i].Name, ID: analysis.Layouts[i].ID, Slots: slots, VerticalText: analysis.Layouts[i].IsVerticalText()})
		}
	}
	result["layout_pages"] = pages
	result["slot_shapes"] = semantic.BoxShapes()
	result["layout_pages_note"] = "layout is a name or id; slots maps box name to what it takes and its budget in characters. A slot value is one of slot_shapes[].slot; a raw slide's content item carries the same value under content_item's typed key."
}

// layoutPageSlots describes a layout's fillable boxes: every placeholder a slide
// can fill, not the date, footer and page-number chrome.
func layoutPageSlots(lm *types.LayoutMetadata) map[string]string {
	slots := map[string]string{}
	for i := range lm.Placeholders {
		ph := &lm.Placeholders[i]
		if ph.ID == "" || types.IsAutoFilledPlaceholder(ph.ID) || types.IsDisclosurePlaceholder(*ph) || ph.Role == types.PlaceholderRoleSectionNumber {
			continue
		}
		takes := layoutPageBoxTakes(ph.Type)
		if takes == "" {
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
		slots[ph.ID] = takes
	}
	return slots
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
