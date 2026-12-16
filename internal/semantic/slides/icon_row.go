package slides

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Picture rows for process, pillars and kpi_snapshot (go-slide-creator-gusih).
//
// An item of these kinds may carry its own `image`. A template layout that
// binds the kind with picture slots (step_N.image, pillar_N.image,
// kpi_N.image) takes the pictures into its placeholders (CompileOnLayout).
// Without such a layout the compiler draws one column per item: its picture
// over a caption, the same shape a photo grid draws. An item with no picture
// among pictured ones gets a pale block, so the row stays aligned.

const (
	// iconRowMin / iconRowMax bound the columns a drawn picture row holds.
	iconRowMin = 2
	iconRowMax = 6
	// iconRowHeadPt / iconRowBodyPt are a caption's heading and body sizes
	// (the 14 / 12pt pair of the ladder, as a photo grid sets them).
	iconRowHeadPt = 14.0
	iconRowBodyPt = 12.0
	// iconRowFigurePt is a KPI's figure over its picture.
	iconRowFigurePt = 24.0
)

// iconRowItem is one column: a picture over its caption paragraphs.
type iconRowItem struct {
	Image *imageCaseImage
	Alt   string
	// Lead is the bold first line (a step label, a pillar title, a KPI value).
	Lead   string
	LeadPt float64
	// Lines are the lines under it, set at the body size.
	Lines []string
}

// iconRowFits reports whether n items fit the drawn row and at least one
// carries a picture.
func iconRowFits(n int, pictured bool) bool {
	return pictured && n >= iconRowMin && n <= iconRowMax
}

// compileIconRow draws the items as a row of pictures over captions. field is
// the semantic list the items came from (steps, pillars, kpis).
func compileIconRow(in Input, items []iconRowItem, field, source string) (*deckinput.SlideInput, []SourceLink, error) {
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	links := titleLink(slide, in)
	var pics, words []*deckinput.GridCellInput
	for i, it := range items {
		raw := fmt.Sprintf("%s.shape_grid.rows[%%d].cells[%d]", in.rawSlide(), i)
		sem := fmt.Sprintf("%s.%s[%d]", in.semSlide(), field, i)
		if it.Image != nil {
			pics = append(pics, &deckinput.GridCellInput{Image: &jsonschema.GridImageInput{
				Path: it.Image.Path, URL: it.Image.URL, Alt: firstNonEmpty(it.Image.Alt, it.Alt), Fit: it.Image.Fit, FocalPoint: it.Image.FocalPoint,
			}})
			links = append(links, SourceLink{RawPath: fmt.Sprintf(raw, 0) + ".image", SemanticPath: sem + ".image"})
		} else {
			pics = append(pics, &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"lt2"`)}})
		}
		words = append(words, iconRowCaption(it))
		links = append(links, SourceLink{RawPath: fmt.Sprintf(raw, 1) + ".shape.text", SemanticPath: sem})
	}
	slide.ShapeGrid = &deckinput.ShapeGridInput{
		Columns: json.RawMessage(fmt.Sprint(len(items))),
		Rows:    []deckinput.GridRowInput{{Flex: 3, Cells: pics}, {Flex: 2, Cells: words}},
		Source:  jsonschema.CompilerSourcePrefix + source,
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// iconRowCaption is one column's lead line over its lines.
func iconRowCaption(it iconRowItem) *deckinput.GridCellInput {
	lead := it.LeadPt
	if lead == 0 {
		lead = iconRowHeadPt
	}
	paras := []map[string]any{{"content": it.Lead, "bold": true, "size": lead}}
	for _, line := range it.Lines {
		paras = append(paras, map[string]any{"content": line, "size": iconRowBodyPt})
	}
	text, _ := json.Marshal(map[string]any{"paragraphs": paras, "align": "l", "vertical_align": "t"})
	return &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: text}}
}

// processIconRow is the process steps as picture columns, or nil when the
// process is not one a row of pictures draws (branches, lanes, no pictures,
// outside 2–6 steps).
func processIconRow(steps []processStepDetail) []iconRowItem {
	pictured := false
	items := make([]iconRowItem, 0, len(steps))
	for i, st := range steps {
		if st.Lane != "" || st.Type != "" {
			return nil
		}
		pictured = pictured || st.Image != nil
		it := iconRowItem{Image: st.Image, Alt: st.Label, Lead: fmt.Sprintf("%d. %s", i+1, st.Label)}
		if st.Description != "" {
			it.Lines = []string{st.Description}
		}
		items = append(items, it)
	}
	if !iconRowFits(len(items), pictured) {
		return nil
	}
	return items
}

// pillarsIconRow is the pillars as picture columns, or nil. A house keeps its
// frame, so a payload carrying one never draws as a row.
func pillarsIconRow(body map[string]any) []iconRowItem {
	raw, _ := body["pillars"].([]any)
	if len(raw) == 0 || pillarsCarryHouseFrame(body) {
		return nil
	}
	pictured := false
	items := make([]iconRowItem, 0, len(raw))
	for i, entry := range raw {
		p, _, problem, _ := parsePillar(entry, i)
		if problem != "" {
			return nil
		}
		pictured = pictured || p.Image != nil
		items = append(items, iconRowItem{Image: p.Image, Alt: p.Title, Lead: p.Title, Lines: p.Body})
	}
	if !iconRowFits(len(items), pictured) {
		return nil
	}
	return items
}

// kpiIconRow is the KPI cells as picture columns, or nil.
func kpiIconRow(cells []kpiCell) []iconRowItem {
	pictured := false
	items := make([]iconRowItem, 0, len(cells))
	for _, c := range cells {
		pictured = pictured || c.Image != nil
		it := iconRowItem{Image: c.Image, Alt: c.Small, Lead: c.Big, LeadPt: iconRowFigurePt}
		for _, line := range []string{c.Small, c.Sub, c.Comparator} {
			if line != "" {
				it.Lines = append(it.Lines, line)
			}
		}
		items = append(items, it)
	}
	if !iconRowFits(len(items), pictured) {
		return nil
	}
	return items
}
