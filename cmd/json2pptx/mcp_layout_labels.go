package main

import (
	"context"
	"encoding/json"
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

// Unlabelled layouts are named by measurement (go-slide-creator-dgxkb): a layout
// called "83", or by a name the template repeats or its measured page
// contradicts, shows as "light ground, title + body, body left (slideLayout83)"
// on every surface, with no action from the agent. Only when two layouts of the
// deck's own master family still read the same after that, yet place their
// slots differently (layoutlabel.Ambiguous), is the agent asked, once per
// template, to look at a contact sheet of just those layouts and describe them
// (examine_template layout_descriptions). The descriptions are validated
// against the measured facts and stored beside a user template, or in the
// output folder, never in a cache folder the agent cannot write to
// (go-slide-creator-420xj).

const (
	// layoutLabelAskMax is how many layouts one ask names.
	layoutLabelAskMax = 4
	// layoutLabelAskBytes is the size the ask keeps to: it rides along a
	// validate or get_started response that is mostly about something else.
	layoutLabelAskBytes = 800
	// layoutLabelSheetTimeout bounds the preview render the sheet needs.
	layoutLabelSheetTimeout = 90 * time.Second
	layoutLabelSheetSub     = "layout-labels"
)

// layoutLabelFacts is one layout the measurement could not tell from a sibling.
type layoutLabelFacts struct {
	ID string `json:"id"`
	// Name is the template's own name.
	Name string `json:"name"`
	// Measured is the engine's description: ground, artwork and slots.
	Measured string `json:"measured"`
}

// layoutLabelAsk is the template_hints block asking the agent to describe the
// layouts measurement cannot separate.
type layoutLabelAsk struct {
	Layouts []layoutLabelFacts `json:"layouts"`
	// Sheet is the absolute path of a PNG contact sheet of exactly these layouts,
	// inside the output folder.
	Sheet     string `json:"sheet,omitempty"`
	SheetNote string `json:"sheet_note,omitempty"`
	Use       string `json:"use"`
	// Call is the examine_template call that stores the descriptions.
	Call map[string]any `json:"call"`
}

// buildLayoutLabelAsk returns the ask for the template at path, nil when
// measurement names every layout a deck could route onto. The sheet and the
// stored descriptions live under outDir.
func buildLayoutLabelAsk(name, path, outDir string, analysis *types.TemplateAnalysis) *layoutLabelAsk {
	un := pickAmbiguousLayouts(analysis.Layouts, layoutlabel.Detect(analysis.Layouts))
	if len(un) < 2 {
		return nil
	}
	if len(un) > layoutLabelAskMax {
		un = un[:layoutLabelAskMax]
	}
	ask := &layoutLabelAsk{Call: map[string]any{"tool": "examine_template", "args": map[string]any{
		"template_name": name, "layout_descriptions": []map[string]any{{"layout_id": un[0].Layout.ID, "description": "<ground, imagery, role>"}},
	}}}
	for _, u := range un {
		measured := u.Facts.Describe()
		if h := u.Layout.Hint; h != nil && h.IntendedUse != "" {
			measured = h.IntendedUse
		}
		ask.Layouts = append(ask.Layouts, layoutLabelFacts{ID: u.Layout.ID, Name: u.Layout.Name, Measured: measured})
	}
	// Fit the size with a stand-in for the sheet path, then draw the sheet of
	// exactly the layouts that stay in the ask.
	dir, _ := labelSheetDir(outDir)
	ask.Sheet, ask.Use = strings.Repeat("x", len(dir)+60), labelAskUse(true)
	for len(ask.Layouts) > 2 && askSize(ask) > layoutLabelAskBytes {
		ask.Layouts = ask.Layouts[:len(ask.Layouts)-1]
	}
	un = un[:len(ask.Layouts)]
	ask.Sheet, ask.SheetNote = layoutLabelSheet(path, outDir, analysis, un)
	ask.Use = labelAskUse(ask.Sheet != "")
	return ask
}

func askSize(a *layoutLabelAsk) int {
	b, _ := json.Marshal(a)
	return len(b)
}

func labelAskUse(sheet bool) string {
	look := "Look at the sheet, then"
	if !sheet {
		look = "Judge from the page, then"
	}
	return fmt.Sprintf("Measurement cannot tell these layouts apart. %s describe each in <=%d chars (ground, imagery, role) with the call below; kept for the next agent on this template. Shown once.", look, layoutlabel.MaxDescriptionRunes)
}

// pickAmbiguousLayouts is layoutlabel.Ambiguous (a variable so a test can force
// an ambiguity without building a template whose layouts defy measurement).
var pickAmbiguousLayouts = layoutlabel.Ambiguous

// layoutLabelSheet draws the contact sheet (a variable so tests need no renderer).
var layoutLabelSheet = renderLabelSheet

// renderLabelSheet draws the contact sheet of the layouts into outDir and
// returns its path, or a note saying why there is none. Previews are rendered
// under outDir too: a cache folder the agent cannot write to must not decide
// whether it gets a sheet.
func renderLabelSheet(path, outDir string, analysis *types.TemplateAnalysis, un []layoutlabel.Unlabelled) (string, string) {
	dir, opts := labelSheetDir(outDir)
	if dir == "" {
		return "", "no sheet: no output folder resolves"
	}
	picked := make([]types.LayoutMetadata, len(un))
	for i, u := range un {
		picked[i] = *u.Layout
	}
	sub := *analysis
	sub.Layouts = picked
	ctx, cancel := context.WithTimeout(context.Background(), layoutLabelSheetTimeout)
	defer cancel()
	res, err := layoutpreview.GenerateContext(ctx, path, &sub, opts)
	if err != nil {
		slog.Warn("layout label sheet: previews failed", "template", path, "error", err)
		return "", "no sheet: the layouts could not be drawn (" + shortErr(err) + ")"
	}
	if res == nil {
		return "", "no sheet: LibreOffice and a PDF rasterizer (pdftoppm or ImageMagick) are not both installed"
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
	sheetOpts := onboard.LabelSheetOptions{SlideW: analysis.SlideWidth, SlideH: analysis.SlideHeight}
	if err := onboard.RenderLabelSheet(out, "Layouts to describe: "+templateStemOf(path), cells, sheetOpts); err != nil {
		return "", "no sheet: " + shortErr(err)
	}
	return out, ""
}

// labelSheetDir is the folder the sheet and its previews go to: the output
// folder when there is one (previews included), else the user cache.
func labelSheetDir(outDir string) (string, *layoutpreview.Options) {
	if strings.TrimSpace(outDir) != "" {
		abs, err := filepath.Abs(outDir)
		if err != nil {
			return "", nil
		}
		dir := filepath.Join(abs, layoutLabelSheetSub)
		return dir, &layoutpreview.Options{CacheDir: filepath.Join(dir, "previews")}
	}
	return userdirs.CacheSub(layoutLabelSheetSub), nil
}

func templateStemOf(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 90 {
		s = s[:90] + "..."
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
// its layout and stores the accepted ones beside the template (or in the output
// folder). Nothing is stored for a rejected one; the reason says what to fix.
func storeLayoutDescriptions(templatePath, outDir string, inputs []layoutDescriptionInput) (*layoutDescriptionResult, error) {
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
		if res.StoredIn, err = template.StoreLayoutDescriptionsIn(templatePath, outDir, store); err != nil {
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
