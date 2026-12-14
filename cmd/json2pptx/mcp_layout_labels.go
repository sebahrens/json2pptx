package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/layoutpreview"
	"github.com/sebahrens/json2pptx/internal/onboard"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// Unlabelled layouts get descriptions from the agent's own eyes
// (go-slide-creator-dgxkb). A layout named "83", or by a name the template
// repeats or its measured page contradicts, cannot be chosen by name. The first
// validate_deck_spec (template_hints) and get_started(template) say so and hand
// the agent a contact sheet of just those layouts with the facts measured on
// each; the agent looks and sends one short description per layout
// (examine_template layout_descriptions). The descriptions are validated
// against the measured facts, stored beside the template, and replace the name
// on every surface. Until then every surface shows the measured description.

const (
	// layoutLabelSheetMax is how many layouts one sheet asks about; the rest
	// keep their measured description and come on the next ask.
	layoutLabelSheetMax = 12
	// layoutLabelSheetTimeout bounds the preview render the sheet needs.
	layoutLabelSheetTimeout = 90 * time.Second
	layoutLabelSheetSub     = "layout-labels"
)

// layoutLabelFacts is what was measured on one layout awaiting a description.
type layoutLabelFacts struct {
	ID string `json:"id"`
	// Name is the template's own name.
	Name string `json:"name"`
	// Why is generic, repeated or contradicted.
	Why          string `json:"why"`
	Ground       string `json:"ground,omitempty"`
	GroundHex    string `json:"ground_hex,omitempty"`
	Picture      bool   `json:"picture"`
	Placeholders string `json:"placeholders"`
	Measured     string `json:"measured"`
}

// layoutLabelAsk is the template_hints block asking the agent to describe the
// layouts the engine could not name.
type layoutLabelAsk struct {
	Layouts     []layoutLabelFacts `json:"layouts"`
	LayoutsMore int                `json:"layouts_more,omitempty"`
	// Sheet is the absolute path of a PNG contact sheet of exactly these layouts.
	Sheet     string `json:"sheet,omitempty"`
	SheetNote string `json:"sheet_note,omitempty"`
	Use       string `json:"use"`
	// Call is the examine_template call that stores the descriptions.
	Call map[string]any `json:"call"`
}

// buildLayoutLabelAsk returns the ask for the template at path, nil when every
// layout a deck could use has a proper name or an agent's description.
func buildLayoutLabelAsk(name, path string, analysis *types.TemplateAnalysis) *layoutLabelAsk {
	un := layoutlabel.Detect(analysis.Layouts)
	if len(un) == 0 {
		return nil
	}
	more := 0
	if len(un) > layoutLabelSheetMax {
		more, un = len(un)-layoutLabelSheetMax, un[:layoutLabelSheetMax]
	}
	ask := &layoutLabelAsk{LayoutsMore: more}
	examples := make([]map[string]any, 0, 2)
	for _, u := range un {
		ask.Layouts = append(ask.Layouts, layoutLabelFacts{
			ID: u.Layout.ID, Name: u.Layout.Name, Why: u.Kind, Ground: u.Facts.Ground, GroundHex: u.Facts.GroundHex,
			Picture: u.Facts.HasPicture(), Placeholders: u.Facts.Structure, Measured: u.Facts.Describe(),
		})
		if len(examples) < 2 {
			examples = append(examples, map[string]any{"layout_id": u.Layout.ID, "description": "<ground, imagery, what it is for>"})
		}
	}
	ask.Call = map[string]any{"tool": "examine_template", "args": map[string]any{"template_name": name, "layout_descriptions": examples}}
	ask.Sheet, ask.SheetNote = layoutLabelSheet(path, analysis, un)
	ask.Use = labelAskUse(len(un), more, ask.Sheet != "")
	return ask
}

func labelAskUse(n, more int, sheet bool) string {
	look := "Look at the sheet, then"
	if !sheet {
		look = "Judge from the measured facts, then"
	}
	rest := ""
	if more > 0 {
		rest = fmt.Sprintf(" %d more follow once these are described.", more)
	}
	return fmt.Sprintf("%d layouts have no usable name (why: generic = a number, repeated = a name the template reuses, contradicted = a name the measured page refutes). %s send one short description per layout (max %d chars: ground, imagery, what it is for) in the call below. It is checked against the measured facts, stored for the next agent on this template, and replaces the name everywhere. Until then they show as `measured`.%s",
		n, look, layoutlabel.MaxDescriptionRunes, rest)
}

// layoutLabelSheet draws the contact sheet (a variable so tests need no renderer).
var layoutLabelSheet = renderLabelSheet

// renderLabelSheet draws the contact sheet of the layouts and returns its path,
// or a note saying why there is none.
func renderLabelSheet(path string, analysis *types.TemplateAnalysis, un []layoutlabel.Unlabelled) (string, string) {
	dir := userdirs.CacheSub(layoutLabelSheetSub)
	if dir == "" {
		return "", "no sheet: no cache folder resolves; the measured facts above are all there is"
	}
	picked := make([]types.LayoutMetadata, len(un))
	for i, u := range un {
		picked[i] = *u.Layout
	}
	sub := *analysis
	sub.Layouts = picked
	ctx, cancel := context.WithTimeout(context.Background(), layoutLabelSheetTimeout)
	defer cancel()
	res, err := layoutpreview.GenerateContext(ctx, path, &sub, nil)
	if err != nil {
		slog.Warn("layout label sheet: previews failed", "template", path, "error", err)
		return "", "no sheet: the layout previews could not be rendered (" + shortErr(err) + "); the measured facts above are all there is"
	}
	if res == nil {
		return "", "no sheet: LibreOffice or ImageMagick is not installed, so the layouts cannot be drawn; the measured facts above are all there is"
	}
	cells := make([]onboard.LabelCell, len(un))
	for i, u := range un {
		cells[i] = onboard.LabelCell{ID: u.Layout.ID, Facts: u.Facts.Describe(), Preview: res.Paths[u.Layout.ID]}
	}
	hash := analysis.Hash
	if len(hash) > 12 {
		hash = hash[:12]
	}
	out := filepath.Join(dir, "sheets", templateStemOf(path)+"-"+hash+".png")
	opts := onboard.LabelSheetOptions{SlideW: analysis.SlideWidth, SlideH: analysis.SlideHeight}
	if err := onboard.RenderLabelSheet(out, "Layouts to describe: "+templateStemOf(path), cells, opts); err != nil {
		return "", "no sheet: " + shortErr(err) + "; the measured facts above are all there is"
	}
	return out, ""
}

func templateStemOf(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}

// layoutDescriptionInput is one {layout_id, description} an agent sends.
type layoutDescriptionInput struct {
	LayoutID    string `json:"layout_id"`
	Description string `json:"description"`
}

// layoutDescriptionResult is what examine_template says about the descriptions
// it was sent.
type layoutDescriptionResult struct {
	Accepted []layoutDescriptionAccepted `json:"accepted,omitempty"`
	Rejected []layoutDescriptionRejected `json:"rejected,omitempty"`
	StoredIn string                      `json:"stored_in,omitempty"`
}

type layoutDescriptionAccepted struct {
	LayoutID string `json:"layout_id"`
	Label    string `json:"label"`
	Alias    string `json:"alias,omitempty"`
}

type layoutDescriptionRejected struct {
	LayoutID string `json:"layout_id"`
	Reason   string `json:"reason"`
}

// parseLayoutDescriptions reads the layout_descriptions argument.
func parseLayoutDescriptions(v any) []layoutDescriptionInput {
	items, _ := v.([]any)
	var out []layoutDescriptionInput
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["layout_id"].(string)
		desc, _ := m["description"].(string)
		out = append(out, layoutDescriptionInput{LayoutID: strings.TrimSpace(id), Description: desc})
	}
	return out
}

// storeLayoutDescriptions checks each description against the facts measured on
// its layout and stores the accepted ones beside the template (or in the cache
// folder). Nothing is stored for a rejected one; the reason says what to fix.
func storeLayoutDescriptions(templatePath string, inputs []layoutDescriptionInput) (*layoutDescriptionResult, error) {
	reader, err := template.OpenTemplate(templatePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for i := range layouts {
		used[strings.ToLower(layouts[i].ID)], used[strings.ToLower(strings.TrimSpace(layouts[i].Name))] = true, true
	}
	res := &layoutDescriptionResult{}
	var store []template.StoredDescription
	for _, in := range inputs {
		lm := findLayoutLoose(layouts, in.LayoutID)
		if lm == nil {
			res.Rejected = append(res.Rejected, layoutDescriptionRejected{LayoutID: in.LayoutID, Reason: "no layout with this id in the template"})
			continue
		}
		desc, cerr := layoutlabel.Check(in.Description, layoutlabel.Measure(lm))
		if cerr != nil {
			res.Rejected = append(res.Rejected, layoutDescriptionRejected{LayoutID: lm.ID, Reason: cerr.Error()})
			continue
		}
		alias := layoutlabel.Slug(desc, lm.ID, used)
		used[alias] = true
		store = append(store, template.StoredDescription{LayoutID: lm.ID, Description: desc, Alias: alias})
		res.Accepted = append(res.Accepted, layoutDescriptionAccepted{LayoutID: lm.ID, Label: desc + " (" + lm.ID + ")", Alias: alias})
	}
	if len(store) > 0 {
		if res.StoredIn, err = template.StoreLayoutDescriptions(templatePath, store); err != nil {
			return nil, err
		}
		templateHintsCache.Range(func(k, _ any) bool { templateHintsCache.Delete(k); return true })
	}
	return res, nil
}

// findLayoutLoose finds a layout by id or by its name (case aside).
func findLayoutLoose(layouts []types.LayoutMetadata, ref string) *types.LayoutMetadata {
	for i := range layouts {
		if strings.EqualFold(layouts[i].ID, ref) {
			return &layouts[i]
		}
	}
	for i := range layouts {
		if n := strings.TrimSpace(layouts[i].Name); n != "" && strings.EqualFold(n, ref) {
			return &layouts[i]
		}
	}
	return nil
}
