package slides

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Panel-bars slides (go-slide-creator-566v3).
//
// The numeric exhibit consulting decks lean on: N panels side by side that
// share the row categories, each panel its own measure and unit on its own
// zero-based scale, with a pill under it for the gap that matters (+8pp, 2.3x,
// -6wks). Category names run once down the left; bars are drawn natively as
// layers of one grid so every panel's rows line up exactly and each bar can be
// edited as a shape. A payload the grid cannot hold becomes bullets that keep
// every value.

const (
	// PanelBarsMinCategories / MaxCategories bound the shared rows.
	PanelBarsMinCategories = 2
	PanelBarsMaxCategories = 6
	// PanelBarsMinPanels / MaxPanels bound the panels side by side.
	PanelBarsMinPanels = 2
	PanelBarsMaxPanels = 5
	// Text budgets, in characters.
	panelBarsCategoryMax = 40
	panelBarsTitleMax    = 40
	panelBarsUnitMax     = 30
	panelBarsDeltaMax    = 10
	panelBarsSuffixMax   = 8
	// panelBarsLabelPct is the share of the width the category names take.
	panelBarsLabelPct = 24.0
	// panelBarsBarShare is the longest bar's share of its cell, leaving the
	// rest for the value label.
	panelBarsBarShare = 0.64
)

// panelBarsPanel is one measure over the shared categories.
type panelBarsPanel struct {
	Title  string
	Unit   string
	Suffix string
	Delta  string
	Values []float64
}

// panelBarsData is the parsed payload.
type panelBarsData struct {
	Categories []string
	Panels     []panelBarsPanel
}

// panelBarsParse reads the payload and the first thing wrong with it, as the
// payload path and the reason ("" when it fits).
func panelBarsParse(body map[string]any) (panelBarsData, string, string) {
	var d panelBarsData
	cats, ok := body["categories"].([]any)
	if !ok {
		return d, "categories", "categories must be a list of row names shared by every panel"
	}
	for i, c := range cats {
		s, _ := c.(string)
		if s = strings.TrimSpace(s); s == "" {
			return d, fmt.Sprintf("categories[%d]", i), "category must be a non-empty string"
		}
		if n := runeLen(s); n > panelBarsCategoryMax {
			return d, fmt.Sprintf("categories[%d]", i), fmt.Sprintf("category is %d characters; a row label holds %d", n, panelBarsCategoryMax)
		}
		d.Categories = append(d.Categories, s)
	}
	if n := len(d.Categories); n < PanelBarsMinCategories || n > PanelBarsMaxCategories {
		return d, "categories", fmt.Sprintf("has %d categories; the panels draw %d–%d rows", n, PanelBarsMinCategories, PanelBarsMaxCategories)
	}
	raw, _ := body["panels"].([]any)
	if n := len(raw); n < PanelBarsMinPanels || n > PanelBarsMaxPanels {
		return d, "panels", fmt.Sprintf("has %d panels; a row of panels holds %d–%d", n, PanelBarsMinPanels, PanelBarsMaxPanels)
	}
	for i, entry := range raw {
		path := fmt.Sprintf("panels[%d]", i)
		obj, ok := entry.(map[string]any)
		if !ok {
			return d, path, "panel must be an object {title, values, unit?, suffix?, delta?}"
		}
		p := panelBarsPanel{
			Title:  firstNonEmpty(strField(obj, "title"), strField(obj, "label"), strField(obj, "measure")),
			Unit:   strField(obj, "unit"),
			Suffix: strField(obj, "suffix"),
			Delta:  strField(obj, "delta"),
		}
		switch {
		case p.Title == "":
			return d, path + ".title", "panel has no title (the measure it shows)"
		case runeLen(p.Title) > panelBarsTitleMax:
			return d, path + ".title", fmt.Sprintf("title is %d characters; a panel heading holds %d", runeLen(p.Title), panelBarsTitleMax)
		case runeLen(p.Unit) > panelBarsUnitMax:
			return d, path + ".unit", fmt.Sprintf("unit is %d characters; a panel holds %d", runeLen(p.Unit), panelBarsUnitMax)
		case runeLen(p.Delta) > panelBarsDeltaMax:
			return d, path + ".delta", fmt.Sprintf("delta is %d characters; a pill holds %d (+8pp, 2.3x, -6wks)", runeLen(p.Delta), panelBarsDeltaMax)
		case runeLen(p.Suffix) > panelBarsSuffixMax:
			return d, path + ".suffix", fmt.Sprintf("suffix is %d characters; a value label holds %d", runeLen(p.Suffix), panelBarsSuffixMax)
		}
		vals, _ := obj["values"].([]any)
		if len(vals) != len(d.Categories) {
			return d, path + ".values", fmt.Sprintf("has %d values for %d categories; give one per category, in the categories' order", len(vals), len(d.Categories))
		}
		for j, v := range vals {
			f, ok := panelBarsNumber(v)
			if !ok || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
				return d, fmt.Sprintf("%s.values[%d]", path, j), "value must be a finite number of zero or more (bars start at zero)"
			}
			p.Values = append(p.Values, f)
		}
		d.Panels = append(d.Panels, p)
	}
	return d, "", ""
}

func panelBarsNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

// PanelBarsProblem is the first thing that keeps the payload from drawing as
// panels: the path to edit and the reason, "" when it fits.
func PanelBarsProblem(body map[string]any) (field, why string) {
	_, field, why = panelBarsParse(body)
	return field, why
}

// PanelBarsPanelCount is the number of panels the payload lists.
func PanelBarsPanelCount(body map[string]any) int {
	raw, _ := body["panels"].([]any)
	return len(raw)
}

// panelBarsLabel is a value as its bar's label: whole numbers plain, others to
// one decimal.
func panelBarsLabel(v float64, suffix string) string {
	s := strconv.FormatFloat(v, 'f', 0, 64)
	if v != math.Trunc(v) {
		s = strconv.FormatFloat(v, 'f', 1, 64)
	}
	return s + suffix
}

// CompilePanelBars draws the panels as one grid: a heading per panel, a row per
// category, a pill per panel. A payload outside the grid's limits is bullets.
func CompilePanelBars(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	d, field, _ := panelBarsParse(in.Body)
	if field != "" || in.wantsContent() {
		return panelBarsBullets(in)
	}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	links := titleLink(slide, in)
	n := len(d.Panels)
	raw := func(row, col int) string {
		return fmt.Sprintf("%s.shape_grid.rows[%d].cells[%d]", in.rawSlide(), row, col)
	}
	sem := in.semSlide()

	panelPct := (100 - panelBarsLabelPct) / float64(n)
	cols := []float64{panelBarsLabelPct}
	for range d.Panels {
		cols = append(cols, panelPct)
	}
	colsJSON, _ := json.Marshal(cols)

	empty := func() *deckinput.GridCellInput {
		return &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`)}}
	}
	var rows []deckinput.GridRowInput

	// Headings: the measure, then its unit in a muted line.
	head := []*deckinput.GridCellInput{empty()}
	for j, p := range d.Panels {
		paras := []map[string]any{{"content": p.Title, "bold": true, "size": 14}}
		if p.Unit != "" {
			paras = append(paras, map[string]any{"content": p.Unit, "size": 12, "color": "dk1", "alpha": 65})
		}
		head = append(head, panelTextCell(paras, "l", "b"))
		links = append(links, SourceLink{RawPath: raw(0, j+1) + ".shape.text", SemanticPath: fmt.Sprintf("%s.panels[%d].title", sem, j)})
	}
	rows = append(rows, deckinput.GridRowInput{Flex: 2, Cells: head})

	// One row per category: its name, then each panel's bar and value.
	maxima := make([]float64, n)
	for j, p := range d.Panels {
		for _, v := range p.Values {
			maxima[j] = math.Max(maxima[j], v)
		}
	}
	for i, cat := range d.Categories {
		cells := []*deckinput.GridCellInput{panelTextCell([]map[string]any{{"content": cat, "size": 14}}, "l", "ctr")}
		links = append(links, SourceLink{RawPath: raw(i+1, 0) + ".shape.text", SemanticPath: fmt.Sprintf("%s.categories[%d]", sem, i)})
		fill := fmt.Sprintf(`"accent%d"`, i%6+1)
		for j, p := range d.Panels {
			share := 0.0
			if maxima[j] > 0 {
				share = p.Values[i] / maxima[j] * panelBarsBarShare
			}
			share = math.Max(share, 0.006)
			label, _ := json.Marshal(map[string]any{
				"paragraphs":     []map[string]any{{"content": panelBarsLabel(p.Values[i], p.Suffix), "bold": true, "size": 14}},
				"align":          "l",
				"vertical_align": "ctr",
				"inset_left":     4,
				"inset_right":    0,
			})
			cells = append(cells, &deckinput.GridCellInput{Layers: []jsonschema.LayerInput{
				// A pale strip as long as the panel's scale: the bar reads against it.
				{Frame: jsonschema.LayerFrameInput{X: 0, Y: 0.14, W: panelBarsBarShare, H: 0.72}, Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"lt2"`)}},
				{Frame: jsonschema.LayerFrameInput{X: 0, Y: 0.14, W: share, H: 0.72}, Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(fill)}},
				{Frame: jsonschema.LayerFrameInput{X: share + 0.02, Y: 0.14, W: 0.98 - share, H: 0.72}, Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: label}},
			}})
			links = append(links, SourceLink{RawPath: raw(i+1, j+1) + ".layers", SemanticPath: fmt.Sprintf("%s.panels[%d].values[%d]", sem, j, i)})
		}
		rows = append(rows, deckinput.GridRowInput{Flex: 1, Cells: cells})
	}

	// The pill under each panel: the gap that carries the message.
	pills := []*deckinput.GridCellInput{empty()}
	for j, p := range d.Panels {
		if p.Delta == "" {
			pills = append(pills, empty())
			continue
		}
		text, _ := json.Marshal(map[string]any{
			"paragraphs":     []map[string]any{{"content": p.Delta, "bold": true, "size": 14, "color": "lt1"}},
			"align":          "ctr",
			"vertical_align": "ctr",
			"inset_left":     2,
			"inset_right":    2,
		})
		pills = append(pills, &deckinput.GridCellInput{Layers: []jsonschema.LayerInput{{
			Frame: jsonschema.LayerFrameInput{X: 0.15, Y: 0.1, W: 0.7, H: 0.8},
			Shape: &deckinput.ShapeSpecInput{Geometry: "roundRect", Fill: json.RawMessage(`"dk1"`), Text: text, Adjustments: map[string]int64{"adj": 50000}},
		}}})
		links = append(links, SourceLink{RawPath: raw(len(d.Categories)+1, j+1) + ".layers", SemanticPath: fmt.Sprintf("%s.panels[%d].delta", sem, j)})
	}
	rows = append(rows, deckinput.GridRowInput{Flex: 0.7, Cells: pills})

	slide.ShapeGrid = &deckinput.ShapeGridInput{
		Columns: colsJSON,
		Rows:    rows,
		Source:  jsonschema.CompilerSourcePrefix + "panel_bars",
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// panelTextCell is a borderless text-only cell.
func panelTextCell(paras []map[string]any, align, valign string) *deckinput.GridCellInput {
	text, _ := json.Marshal(map[string]any{"paragraphs": paras, "align": align, "vertical_align": valign})
	return &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: text}}
}

// panelBarsBullets keeps every value as one bullet per panel when the grid
// cannot hold the payload: "Measure (unit): row value, row value; delta".
func panelBarsBullets(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	var cats []string
	for _, c := range mapAnyList(in.Body["categories"]) {
		cats = append(cats, fmt.Sprint(c))
	}
	var bullets []string
	for _, p := range mapList(in.Body, "panels") {
		head := firstNonEmpty(strField(p, "title"), strField(p, "label"), strField(p, "measure"))
		if unit := strField(p, "unit"); unit != "" {
			head += " (" + unit + ")"
		}
		var parts []string
		vals, _ := p["values"].([]any)
		for i, v := range vals {
			name := ""
			if i < len(cats) {
				name = cats[i] + " "
			}
			parts = append(parts, name+fmt.Sprint(v)+strField(p, "suffix"))
		}
		line := head
		if len(parts) > 0 {
			line += ": " + strings.Join(parts, "; ")
		}
		if delta := strField(p, "delta"); delta != "" {
			line += " (" + delta + ")"
		}
		if strings.TrimSpace(line) != "" {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}
	return bulletFallback(in, "panels", bullets)
}

// mapAnyList is v as a list, or nil.
func mapAnyList(v any) []any {
	l, _ := v.([]any)
	return l
}
