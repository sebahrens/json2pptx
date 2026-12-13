package fitfindings

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Shape-grid readability (go-slide-creator-vbic).
//
// shape_grid text is written at its authored size with <a:normAutofit/>;
// when the text exceeds the cell, the renderer shrinks every
// paragraph by the same factor — which is how real decks ended up with 6pt
// KPI deltas and 9pt chevron descriptions. The fit report predicts that
// shrink using the shape emitter's stored scale (including text insets and
// paragraph spacing) and reports the paragraph that lands
// furthest below the deck viewing_mode floor for its text role.

// CollectReadabilityFindingsWithTheme is collectReadabilityFindings with the
// template theme the renderer hands nested patterns: their content sizing
// measures text in the theme body font.
func CollectReadabilityFindingsWithTheme(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) []patterns.FitFinding {
	return CollectReadability(input, layouts, slideWidth, slideHeight, theme, true)
}

// CollectReadability is CollectReadabilityFindingsWithTheme; budgets says
// whether to search each shared-cell finding for its field-level repair
// budget, which re-runs this check (without budgets) on a cut copy of the
// slide.
func CollectReadability(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo, budgets bool) []patterns.FitFinding {
	authored := input
	mode := tokens.ParseViewingMode(input.ViewingMode)
	rhythm := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	// Expand pattern slides so the check sees the cells generation renders: a
	// slide-level pattern carries slide.Pattern, not ShapeGrid, so no pattern
	// slide was ever evaluated — and "6pt KPI deltas and 9pt chevron
	// descriptions", the motivating examples for this check, are pattern output
	// (go-slide-creator-adur).
	input, fromPattern := ExpandPatternsForFit(input, slideWidth, slideHeight, theme, layouts...)
	sectionIndices := slideSectionIndices(input.Slides, layouts)

	var findings []patterns.FitFinding
	for si, slide := range input.Slides {
		if slide.ShapeGrid == nil {
			continue
		}
		geom, contentBounds := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythm)
		grid, nested, nestedErr := expandNestedPatternsForReadability(slide.ShapeGrid, slidepath.ShapeGrid(si), NestedExpansionGeometry{
			Geom: geom, ContentBounds: contentBounds, SlideWidth: slideWidth, SlideHeight: slideHeight,
			Theme: theme, Strategy: patterns.AccentStrategy(input.AccentStrategy), SlideIdx: si, SectionIdx: sectionIndices[si],
		})
		// A nested pattern that refuses the cell it was given (a kpis region
		// too short for a value over its caption) stops generation; report it
		// here so validate does not approve the slide
		// (go-slide-creator-uj9zq).
		findings = append(findings, hooks.PatternAreaRefusals(nestedErr, slidepath.ShapeGrid(si))...)
		result := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
		if result == nil {
			continue
		}
		var refit refitCells
		cells := ReadabilityGridCells(grid, result, slidepath.ShapeGrid(si), slideWidth, slideHeight, 0)
		byPath := make(map[string]readabilityGridCell, len(cells))
		for _, rc := range cells {
			byPath[rc.path] = rc
		}
		for _, rc := range cells {
			cell := rc.Cell
			if cell.Kind != shapegrid.CellKindShape || cell.ShapeSpec == nil || cell.Bounds.CX <= 0 || cell.Bounds.CY <= 0 {
				continue
			}
			paras := ParseCellParagraphs(cell.ShapeSpec.Text)
			if len(paras) == 0 {
				continue
			}
			scale, err := WrittenCellAutofitScale(cell)
			if err != nil {
				// Generation will report the invalid shape; do not invent a
				// readability measurement for XML that cannot be produced.
				continue
			}
			cellPath := rc.path
			path := slidepath.Join(cellPath, "shape/text")
			roleOverride := PatternCellReadabilityRole(slide, cell.RowIdx)
			f := worstReadabilityWithOriginal(paras, ParseCellParagraphs(cell.AutofitOriginalText()), scale, mode, path, roleOverride)
			refit.note(f, cell, cellPath, paras, scale)
			if f != nil {
				cell, cellPath, paras = attributeSharedReadability(f, rc, byPath, mode, path, roleOverride, paras)
				// Character-budget shaping is needed only for an actual finding,
				// not every readable cell inspected by previews/recommendations.
				maxChars, usable := populatedCellBudget(cell)
				if !usable {
					continue
				}
				// The generic finding suggests reduce_text, which cannot reach a
				// grid cell. Point it at the cell with its measured budget
				// (go-slide-creator-9zof).
				retargetCellReadabilityFix(f, cellPath, maxChars)
				// Generation refuses exactly this outcome: it reads the same
				// stored autofit scale off the same emitted shape and rejects
				// any role-tagged grid paragraph below its floor
				// (generator.reportGridReadability). An advisory here let
				// validate approve a deck render then refused
				// (go-slide-creator-b7qqg.3).
				f.Action = "refuse"
				rerootReadabilityFinding(f, slide, fromPattern[si], fromPattern, nested)
				if budgets {
					// max_chars is the whole cell's budget; name the paragraph
					// whose cut actually clears the floor, with its own budget
					// (go-slide-creator-ifcng).
					FieldRepairBudget(f, FieldRepairScope{
						Authored: authored, SlideIdx: si, layouts: layouts,
						slideWidth: slideWidth, slideHeight: slideHeight, theme: theme,
					}, paras)
				}
				findings = append(findings, *f)
			}
		}
		if f := refit.finding(); f != nil {
			rerootReadabilityFinding(f, slide, fromPattern[si], fromPattern, nested)
			findings = append(findings, *f)
		}
	}
	return findings
}

// Attribute only inherited loss that restoring the authored size can repair.
func attributeSharedReadability(f *patterns.FitFinding, rc readabilityGridCell, byPath map[string]readabilityGridCell, mode tokens.ViewingMode, path string, role tokens.TextRole, paras []CellParagraph) (shapegrid.ResolvedCell, string, []CellParagraph) {
	cell := rc.Cell
	original := ParseCellParagraphs(cell.AutofitOriginalText())
	if len(rc.causes) == 0 || len(original) == 0 || WorstReadability(original, 1, mode, path, role) != nil {
		return cell, rc.path, paras
	}
	cause, ok := byPath[rc.causes[0]]
	if !ok || cause.Cell.ShapeSpec == nil || f == nil || f.Fix == nil {
		return cell, rc.path, paras
	}
	f.Message += fmt.Sprintf("; shared autofit from %s affects %s", strings.Join(rc.causes, ", "), rc.path)
	f.Path = slidepath.Join(cause.path, "shape/text")
	paras = ParseCellParagraphs(cause.Cell.ShapeSpec.Text)
	f.Fix.Params["measurement_source"] = "predicted"
	if candidates := fieldRepairCandidates(paras); len(candidates) > 0 {
		f.Fix.Params["paragraph_text"] = candidates[0]
	}
	f.Fix.Params["shared_autofit_sources"] = rc.causes
	f.Fix.Params["affected_cell_path"] = rc.path
	return cause.Cell, cause.path, paras
}

// Text left to a stored autofit scale (go-slide-creator-217cd).
//
// Generation writes a shrink into the text sizes wherever it can
// (shapegrid.writeSharedShrink), so a shape renders at one size everywhere.
// It cannot where the shrunk size would fall under the grid's 12pt floor or a
// run carries a size of its own: such a shape keeps <a:normAutofit
// fontScale>, which PowerPoint applies and LibreOffice ignores — it fits the
// shape again by itself. While the result stays readable no other finding
// says so, and the deck renders differently from renderer to renderer with
// nothing in the report to explain it. One advisory per slide names the
// cells.

// refitCells collects, for one slide, the cells whose text fits only through
// a stored scale.
type refitCells struct {
	cells []refitCell
	// refused says a cell of the slide is under its readable floor: the
	// slide is refused for it, and the cells that share that row's scale
	// need no second finding.
	refused bool
}

// note records a measured cell: readability is its TEXT_BELOW_READABLE_MIN
// finding, nil when it stays readable.
func (r *refitCells) note(readability *patterns.FitFinding, cell shapegrid.ResolvedCell, path string, paras []CellParagraph, scale float64) {
	switch {
	case readability != nil:
		r.refused = true
	case scale < 1:
		r.cells = append(r.cells, newRefitCell(cell, path, paras, scale))
	}
}

// finding is the slide's advisory, nil when it has none.
func (r *refitCells) finding() *patterns.FitFinding {
	if r.refused {
		return nil
	}
	return rendererRefitFinding(r.cells)
}

// refitCell is a grid cell whose text fits only through a stored scale.
type refitCell struct {
	path     string
	scale    float64
	sizePt   float64 // smallest written paragraph size
	maxChars int     // characters the cell holds unshrunk; 0 when unknown
}

func newRefitCell(cell shapegrid.ResolvedCell, path string, paras []CellParagraph, scale float64) refitCell {
	rc := refitCell{path: path, scale: scale}
	for _, p := range paras {
		if p.SizePt > 0 && (rc.sizePt == 0 || p.SizePt < rc.sizePt) {
			rc.sizePt = p.SizePt
		}
	}
	if maxChars, usable := populatedCellBudget(cell); usable {
		rc.maxChars = maxChars
	}
	return rc
}

// rendererRefitFinding is the per-slide advisory for cells left to a stored
// autofit scale; nil when there are none. It is fit_overflow at action
// "info": the text overflows its cell at the size written and every word is
// still drawn, so nothing is refused. The fix targets the cell that shrinks
// most.
func rendererRefitFinding(cells []refitCell) *patterns.FitFinding {
	if len(cells) == 0 {
		return nil
	}
	worst := cells[0]
	paths := make([]any, 0, len(cells))
	for _, c := range cells {
		paths = append(paths, c.path)
		if c.scale < worst.scale {
			worst = c
		}
	}
	noun, verb := "cells hold", "them"
	if len(cells) == 1 {
		noun, verb = "cell holds", "it"
	}
	params := map[string]any{
		"cell_path":  worst.path,
		"cells":      paths,
		"font_scale": math.Round(worst.scale*1000) / 1000,
		"written_pt": round1(worst.sizePt),
		"fitted_pt":  round1(worst.sizePt * worst.scale),
	}
	if worst.maxChars > 1 {
		params["max_chars"] = worst.maxChars
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "shape_grid",
			Path:    slidepath.Join(worst.path, "shape/text"),
			Code:    patterns.ErrCodeFitOverflow,
			Message: fmt.Sprintf("%d %s more text than fits at the %.0fpt written: a stored shrink (down to %.0f%%, about %.1fpt) fits %s in PowerPoint, and LibreOffice and other renderers ignore it and re-fit each shape themselves, so the sizes differ between renderers — shorten the text or give it more room",
				len(cells), noun, worst.sizePt, worst.scale*100, worst.sizePt*worst.scale, verb),
			Fix: &patterns.FixSuggestion{Kind: "reduce_cell_text", Params: params},
		},
		Action: "info",
	}
}

// rerootReadabilityFinding points a finding measured on an expanded pattern
// (slide-level or nested in a grid cell) at the authored pattern and tags its
// fix with the pattern name.
func rerootReadabilityFinding(f *patterns.FitFinding, slide SlideInput, slideFromPattern bool, fromPattern map[int]bool, nested NestedPatternCells) {
	if path, name, ok := nested.reroot(f.Path); ok {
		f.Path = path
		f.Fix = PatternCellFix(f.Fix, name)
		return
	}
	if !slideFromPattern {
		return
	}
	patternName := ""
	if slide.Pattern != nil {
		patternName = slide.Pattern.Name
	}
	f.Path = rerootPatternPath(f.Path, fromPattern)
	f.Fix = PatternCellFix(f.Fix, patternName)
}

// NestedPatternCells maps the JSON pointer of each grid cell that authored a
// nested pattern to that pattern's name.
type NestedPatternCells map[string]string

// reroot rewrites a finding path inside an expanded nested pattern
// (<cell>/grid/...) to the authored pattern (<cell>/pattern/...), the way
// rerootPatternPath does for a slide-level pattern, and returns the pattern
// name. The deepest matching cell wins.
func (n NestedPatternCells) reroot(path string) (string, string, bool) {
	best := ""
	for cell := range n {
		if strings.HasPrefix(path, cell+"/grid/") && len(cell) > len(best) {
			best = cell
		}
	}
	if best == "" {
		return path, "", false
	}
	return best + "/pattern" + strings.TrimPrefix(path, best+"/grid"), n[best], true
}

// shapeSources returns sources with every shape that a nested pattern wrote
// pointed at the authored pattern (<cell>/pattern/...) instead of the grid it
// expanded to, and without a text spec: the author wrote the pattern's
// values, not that text, so no cell-level colour repair applies. sources is
// not modified.
func (n NestedPatternCells) ShapeSources(sources []gridShapeSource) []gridShapeSource {
	if len(n) == 0 {
		return sources
	}
	out := make([]gridShapeSource, len(sources))
	for i, src := range sources {
		src.SharedAutofitSources = append([]string(nil), src.SharedAutofitSources...)
		for j, cause := range src.SharedAutofitSources {
			if path, _, ok := n.reroot(cause); ok {
				src.SharedAutofitSources[j] = path
			}
		}
		if path, _, ok := n.reroot(src.Path); ok {
			src.Path, src.Text = path, nil
		}
		out[i] = src
	}
	return out
}

// NestedExpansionGeometry is the expansion context generation hands patterns
// nested in a slide grid's cells.
type NestedExpansionGeometry struct {
	Geom                    GridGeometry
	ContentBounds           pptx.RectEmu
	SlideWidth, SlideHeight int64
	Theme                   *types.ThemeInfo
	Strategy                patterns.AccentStrategy
	SlideIdx, SectionIdx    int
}

// expandNestedPatternsForReadability expands patterns nested in a slide grid's
// cells (a DeckSpec regions slide's stat-hero or timeline) on a copy of the
// grid, at the content rectangle and expansion context generation uses
// (convertSinglePresentationSlide → expandNestedCellPatternsInBounds).
// Generation measures and refuses the text those patterns write; skipping
// them let validate approve a regions slide that render refused
// (go-slide-creator-fn2ka). The source grid is never mutated. When nothing is
// nested, or expansion fails, the source grid is returned with no nested
// cells; the expansion error is returned for the caller to report.
func expandNestedPatternsForReadability(grid *ShapeGridInput, base string, g NestedExpansionGeometry) (*ShapeGridInput, NestedPatternCells, error) {
	if !hasNestedCellPattern(grid) {
		return grid, nil, nil
	}
	cloned := NestedPatternExpansionCopy(grid)
	ctx := SlideExpandContext(g.Theme, nil, g.Geom.Zone,
		patterns.LayoutBounds{X: g.ContentBounds.X, Y: g.ContentBounds.Y, Width: g.ContentBounds.CX, Height: g.ContentBounds.CY},
		g.SlideWidth, g.SlideHeight, g.Strategy, g.SlideIdx, g.SectionIdx)
	if err := hooks.ExpandNestedCellPatternsInBounds(cloned, ctx, g.ContentBounds, patterns.Default(), true); err != nil {
		return grid, nil, err
	}
	nested := NestedPatternCells{}
	if err := CollectNestedPatternCells(grid, base, nested, 0); err != nil {
		return grid, nil, err
	}
	return cloned, nested, nil
}

func CollectNestedPatternCells(grid *ShapeGridInput, base string, out NestedPatternCells, depth int) error {
	if grid == nil || depth > maxGeomNestingDepth {
		return nil
	}
	for ri, row := range grid.Rows {
		for ci, cell := range row.Cells {
			if cell == nil {
				continue
			}
			path := fmt.Sprintf("%s/rows/%d/cells/%d", base, ri, ci)
			if len(cell.Pattern) > 0 {
				name, err := patternName(cell.Pattern)
				if err != nil {
					return fmt.Errorf("%s/pattern: %w", path, err)
				}
				out[path] = name
			}
			if err := CollectNestedPatternCells(cell.Grid, path+"/grid", out, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// readabilityGridCell is one resolved grid cell with its JSON-pointer path.
type readabilityGridCell struct {
	Cell   shapegrid.ResolvedCell
	path   string
	causes []string
}

// ReadabilityGridCells flattens a resolved grid the way generation does
// (renderNestedSubGrids): nested sub-grids resolve inside their placeholder
// bounds less subGridInsetEMU, and their shape cells are checked too.
// Generation refuses unreadable text in a nested cell (a stacked
// chart-insights-split column, for example), so the fit report must predict
// it there as well (go-slide-creator-bzh34).
func ReadabilityGridCells(grid *ShapeGridInput, result *shapegrid.ResolveResult, base string, slideWidth, slideHeight int64, depth int) []readabilityGridCell {
	var out []readabilityGridCell
	for _, rc := range result.Cells {
		path := authoredGridCellPath(base, grid, rc.RowIdx, rc.ColIdx) + rc.PathSuffix()
		if rc.Kind != shapegrid.CellKindSubGrid {
			var causes []string
			for _, cause := range rc.AutofitCauses() {
				causes = append(causes, authoredGridCellPath(base, grid, cause.RowIdx, cause.ColIdx))
			}
			out = append(out, readabilityGridCell{Cell: rc, path: path, causes: causes})
			continue
		}
		src := gridCellAtResolved(grid, rc.RowIdx, rc.ColIdx)
		if src == nil || src.Grid == nil || depth >= maxGeomNestingDepth {
			continue
		}
		inset := pptx.RectEmu{X: rc.Bounds.X + subGridInsetEMU, Y: rc.Bounds.Y + subGridInsetEMU, CX: rc.Bounds.CX - 2*subGridInsetEMU, CY: rc.Bounds.CY - 2*subGridInsetEMU}
		if inset.CX <= 0 || inset.CY <= 0 {
			inset = rc.Bounds
		}
		if sub := resolveGridForStructural(src.Grid, &inset, nil, slideWidth, slideHeight, result.SubGridPeers); sub != nil {
			out = append(out, ReadabilityGridCells(src.Grid, sub, path+"/grid", slideWidth, slideHeight, depth+1)...)
		}
	}
	return out
}

func populatedCellBudget(cell shapegrid.ResolvedCell) (int, bool) {
	d := textcapacity.ForResolvedGrid(&shapegrid.ResolveResult{Cells: []shapegrid.ResolvedCell{cell}})[0]
	return d.MaxChars, d.ActualChars > 0 && d.WidthEMU > 0 && d.HeightEMU > 0
}

// Measure the same shape body generation writes. A density rectangle has
// already subtracted authored padding, so measuring it through textcapacity
// subtracts default padding a second time. Reusing the shape emitter also
// preserves paragraph spacing, overlay insets and the final resolved bounds.
func WrittenCellAutofitScale(cell shapegrid.ResolvedCell) (float64, error) {
	data, err := shapegrid.GenerateCellShapeXML(cell)
	if err != nil {
		return 0, err
	}
	var emitted struct {
		TextBody struct {
			BodyProperties struct {
				Autofit struct {
					FontScale int `xml:"fontScale,attr"`
				} `xml:"normAutofit"`
			} `xml:"bodyPr"`
		} `xml:"txBody"`
	}
	if err := xml.Unmarshal(data, &emitted); err != nil {
		return 0, err
	}
	if scale := emitted.TextBody.BodyProperties.Autofit.FontScale; scale > 0 {
		return float64(scale) / 100000, nil
	}
	return 1, nil
}

// Resolve the same paragraphs as the writer, retaining blank paragraphs and
// inline run boundaries so roles cannot slide onto a neighbouring paragraph.
func ResolvedCellTextRoles(cell shapegrid.ResolvedCell, override tokens.TextRole) []tokens.TextRole {
	if cell.ShapeSpec == nil || len(cell.ShapeSpec.Text) == 0 {
		return nil
	}
	raw := cell.ShapeSpec.Text
	if original := cell.AutofitOriginalText(); len(original) > 0 {
		raw = original
	}
	body, err := shapegrid.ResolveTextInput(raw)
	if err != nil {
		return nil // shape generation reports invalid text before publication
	}
	roles := make([]tokens.TextRole, len(body.Paragraphs))
	populated := 0
	for _, p := range body.Paragraphs {
		for _, run := range p.Runs {
			if strings.TrimSpace(run.Text) != "" {
				populated++
				break
			}
		}
	}
	for i, p := range body.Paragraphs {
		var text strings.Builder
		bold := true
		size := 0
		for _, run := range p.Runs {
			if strings.TrimSpace(run.Text) == "" {
				continue
			}
			text.WriteString(run.Text)
			bold = bold && run.Bold
			size = max(size, run.FontSize)
		}
		if text.Len() == 0 {
			continue
		}
		roles[i] = applyRoleOverride(CellTextRole(float64(size)/100/max(body.FrameScale, 1), bold, text.String(), populated), override)
	}
	return roles
}

// PatternCellReadabilityRole applies a pattern's semantic role when font size
// alone is misleading. The pull-quote's 36pt quote row is prose, not a KPI;
// both named and editable expanded patterns carry the source stamp.
func PatternCellReadabilityRole(slide SlideInput, row int) tokens.TextRole {
	if row == 0 && slide.ShapeGrid != nil && slide.ShapeGrid.Source == "pattern:pull-quote" {
		return tokens.TextRoleBody
	}
	// A pillar's bullets are body copy however short: judged by length alone a
	// 40-character bullet was a caption at the 10pt floor while a 44-character
	// one was refused at 12pt (go-slide-creator-tqis1).
	if slide.ShapeGrid != nil && slide.ShapeGrid.Source == "pattern:strategy-house" {
		return tokens.TextRoleCardBody
	}
	return ""
}

// applyRoleOverride is the role a paragraph is judged at under a pattern's
// role override. A card-body override only lifts the length-inferred caption
// (short body copy) to card-body; titles and figures keep their own role.
func applyRoleOverride(inferred, override tokens.TextRole) tokens.TextRole {
	switch {
	case override == "":
		return inferred
	case override == tokens.TextRoleCardBody && inferred != tokens.TextRoleCaption:
		return inferred
	}
	return override
}

// CellParagraph is one paragraph of shape_grid cell text at its rendered
// (floored) size.
type CellParagraph struct {
	Text   string
	SizePt float64
	Bold   bool
	// Frame is the frame scale the text was written at (the "frame" key of a
	// framed grid's text): SizePt is in slide points, and the readability
	// floor and role thresholds are judged at SizePt / Frame. 0 is the
	// standard frame.
	Frame float64
}

// RenderDefaultCellPt mirrors the shape_grid renderer's default text size
// (shapegrid defaultTextSizeHPt) for text without an authored size.
const RenderDefaultCellPt = 14.0

// ParseCellParagraphs reads a shape_grid text payload (string shorthand,
// object, or paragraphs array) into paragraphs at their rendered sizes.
func ParseCellParagraphs(raw json.RawMessage) []CellParagraph {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return SplitCellParagraphs(s, RenderDefaultCellPt, false)
	}
	var obj struct {
		Content    string  `json:"content"`
		Size       float64 `json:"size"`
		Bold       bool    `json:"bold"`
		Frame      float64 `json:"frame"`
		Paragraphs []struct {
			Content string  `json:"content"`
			Size    float64 `json:"size"`
			Bold    *bool   `json:"bold"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	frame := max(obj.Frame, 1)
	base := RenderDefaultCellPt * frame
	if obj.Size > 0 {
		base = shapegrid.EffectiveTextSizePtAt(obj.Size, frame)
	}
	var out []CellParagraph
	if len(obj.Paragraphs) == 0 {
		out = SplitCellParagraphs(obj.Content, base, obj.Bold)
	}
	for _, p := range obj.Paragraphs {
		size := base
		if p.Size > 0 {
			size = shapegrid.EffectiveTextSizePtAt(p.Size, frame)
		}
		bold := obj.Bold
		if p.Bold != nil {
			bold = *p.Bold
		}
		out = append(out, SplitCellParagraphs(p.Content, size, bold)...)
	}
	if obj.Frame > 0 && obj.Frame != 1 {
		for i := range out {
			out[i].Frame = obj.Frame
		}
	}
	return out
}

func SplitCellParagraphs(content string, sizePt float64, bold bool) []CellParagraph {
	var out []CellParagraph
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, CellParagraph{Text: line, SizePt: sizePt, Bold: bold})
	}
	return out
}

// WorstReadability returns the TEXT_BELOW_READABLE_MIN finding for the
// paragraph furthest below its role's floor after the predicted autofit
// scale, or nil when every paragraph stays readable.
// Keep paragraph indexes (including blanks) aligned with generated OOXML.
func OriginalParagraphSizes(raw json.RawMessage) []int {
	if len(raw) == 0 {
		return nil
	}
	body, err := shapegrid.ResolveTextInput(raw)
	if err != nil || body == nil {
		return nil
	}
	sizes := make([]int, len(body.Paragraphs))
	for i, p := range body.Paragraphs {
		for _, r := range p.Runs {
			if strings.TrimSpace(r.Text) != "" && r.FontSize > 0 && (sizes[i] == 0 || r.FontSize < sizes[i]) {
				sizes[i] = r.FontSize
			}
		}
	}
	return sizes
}

// Shared shrink changes sizes, never the authored paragraph roles.
func worstReadabilityWithOriginal(paras, original []CellParagraph, scale float64, mode tokens.ViewingMode, path string, override tokens.TextRole) *patterns.FitFinding {
	if len(original) != len(paras) || len(original) == 0 {
		return WorstReadability(paras, scale, mode, path, override)
	}
	var worst *patterns.FitFinding
	ratio := 1.0
	for i, p := range paras {
		o := original[i]
		role := applyRoleOverride(CellTextRole(o.SizePt/max(o.Frame, 1), o.Bold, o.Text, PopulatedCellParagraphs(original)), override)
		f := WorstReadability([]CellParagraph{p}, scale, mode, path, role)
		if f != nil {
			actual, actualOK := f.Fix.Params["actual_pt"].(float64)
			minimum, minimumOK := f.Fix.Params["min_pt"].(float64)
			if !actualOK || !minimumOK || minimum <= 0 {
				continue
			}
			r := actual / minimum
			if r < ratio {
				worst, ratio = f, r
			}
		}
	}
	return worst
}

func WorstReadability(paras []CellParagraph, scale float64, mode tokens.ViewingMode, path string, roleOverride tokens.TextRole) *patterns.FitFinding {
	var worst *patterns.FitFinding
	worstRatio := 1.0
	populated := PopulatedCellParagraphs(paras)
	for _, p := range paras {
		role := applyRoleOverride(CellTextRole(p.SizePt/max(p.Frame, 1), p.Bold, p.Text, populated), roleOverride)
		// The same integer arithmetic generation uses on the written run size
		// and stored fontScale (generator.reportGridReadability), so a
		// paragraph a hair under its floor is refused by both or neither.
		effectiveHPt := int(math.Round(p.SizePt*100) * math.Round(scale*100000) / 100000)
		effective := float64(effectiveHPt) / 100
		minPt := float64(generator.FramedMinReadableHPt(mode, role, p.Frame)) / 100.0
		ratio := effective / minPt
		if ratio >= worstRatio {
			continue
		}
		ctx := fmt.Sprintf("authored %.0fpt", p.SizePt)
		measurementSource := "authored"
		if scale < 1 {
			ctx = fmt.Sprintf("cell text overflows; autofit shrinks %.0fpt to ~%.1fpt", p.SizePt, effective)
			measurementSource = "predicted"
		}
		f := generator.NewReadabilityFinding(generator.ReadabilityFindingInput{
			Path:              path,
			Mode:              mode,
			Role:              role,
			EffectiveHPt:      effectiveHPt,
			FrameScale:        p.Frame,
			Paragraphs:        len(paras),
			Context:           ctx,
			MeasurementSource: measurementSource,
		})
		if f != nil {
			// The paragraph text lets a DeckSpec caller name the authored
			// field behind a generated cell (go-slide-creator-b7qqg.3).
			f.Fix.Params["paragraph_text"] = strings.TrimSpace(p.Text)
			worst, worstRatio = f, ratio
		}
	}
	return worst
}

// retargetCellReadabilityFix rewrites a readability finding's fix so it names a
// directive that can edit grid-cell text, keeping the readability params that
// explain the verdict.
func retargetCellReadabilityFix(f *patterns.FitFinding, cellPath string, maxChars int) {
	if f == nil || f.Fix == nil || f.Fix.Kind != "reduce_text" {
		return
	}
	params := map[string]any{"cell_path": cellPath}
	for k, v := range f.Fix.Params {
		params[k] = v
	}
	if maxChars > 1 {
		params["max_chars"] = maxChars
	}
	f.Fix = &patterns.FixSuggestion{Kind: "reduce_cell_text", Params: params}
}

// CellTextRole infers the text role of a shape_grid paragraph from its style:
// display-size text stating a figure is a KPI value, a lone index marker an
// axis/step caption, bold text a card title, short text a caption (KPI
// labels, deltas, chips), anything else card body copy. populated counts the
// cell's non-blank paragraphs.
func CellTextRole(fontPt float64, bold bool, text string, populated int) tokens.TextRole {
	switch {
	case populated == 1 && isIndexMarker(strings.TrimSpace(text)):
		return tokens.TextRoleCaption
	case fontPt >= 24 && isKPIValueText(text):
		return tokens.TextRoleKPIValue
	case bold:
		return tokens.TextRoleCardTitle
	case len([]rune(text)) <= 40:
		return tokens.TextRoleCaption
	default:
		return tokens.TextRoleCardBody
	}
}

// isKPIValueText reports whether display-size text states a figure. Size
// alone also matches display words ("Domestic" at 28pt is a heading) and lone
// index markers such as the sovereign-ai-strategy matrix axis numbers, which
// CellTextRole classifies as captions first. A marker accompanied by a caption
// paragraph ("4" over "new markets") is a KPI however short.
func isKPIValueText(text string) bool {
	return strings.ContainsAny(text, "0123456789")
}

// isIndexMarker matches a bare one- or two-digit ordinal: "1", "04", "3.",
// "(2)", "#5".
func isIndexMarker(t string) bool {
	t = strings.TrimPrefix(strings.TrimPrefix(t, "#"), "(")
	t = strings.TrimSuffix(strings.TrimSuffix(t, "."), ")")
	if len(t) == 0 || len(t) > 2 {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// PopulatedCellParagraphs counts paragraphs carrying visible text.
func PopulatedCellParagraphs(paras []CellParagraph) int {
	n := 0
	for _, p := range paras {
		if strings.TrimSpace(p.Text) != "" {
			n++
		}
	}
	return n
}
