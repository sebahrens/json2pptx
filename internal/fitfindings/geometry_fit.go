package fitfindings

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Deterministic geometry findings (go-slide-creator-t5gw): TEXT_EXCEEDS_SHAPE,
// SPARSE_FILL and SLIDE_UNDERUSED. They run on the resolved shape_grid
// geometry (the same resolver generation uses) — including the grids named
// patterns expand to — and measure text with real font metrics, so a slide
// that "validates clean" but renders with clipped chevron labels, huge empty
// boxes or 70% blank space does not score as perfect.

const (
	// sparseFillMinShapeSlideFrac: only filled shapes larger than this share
	// of the slide area are checked for SPARSE_FILL.
	sparseFillMinShapeSlideFrac = 0.10
	// sparseFillMaxTextFrac: SPARSE_FILL fires when the estimated text block
	// covers less than this share of the filled shape.
	sparseFillMaxTextFrac = 0.20
	// SlideUnderusedMaxFrac: SLIDE_UNDERUSED fires when the content ink
	// bounding box covers less than this share of the safe content area. It
	// applies to a band the AUTHOR capped (bounds / max_height_pct): they chose
	// the height, so "the cap is too tight" is advice they can act on.
	SlideUnderusedMaxFrac = 0.45
	// Pattern-owned bands are measured by their actual ink, not the enclosing
	// grid bounds. A 29% threshold catches sparse cards and empty columns while
	// leaving deliberately compact but well-populated bands alone.
	SlideUnderusedPatternMaxFrac = 0.29
	// slideUnderusedBoxPatternMaxFrac is the threshold for patterns whose
	// cards / panels are content-sized and middle-anchored by policy
	// (contentSizedBoxPatterns): a row of four KPI cards at their natural
	// ~1.6x-content height covers ~25% of the zone, and stretching them
	// to reach 29% is exactly the empty-box look go-slide-creator-wntyw
	// removed. The finding keeps firing for a genuinely sparse box slide.
	slideUnderusedBoxPatternMaxFrac = 0.20
	// slideUnderusedStripPatternMaxFrac is the threshold for content-sized
	// time-line strips hung from the body line (contentSizedStripPatterns).
	slideUnderusedStripPatternMaxFrac = 0.22
	// slideUnderusedSpectrumMaxFrac is the threshold for a spectrum: one axis
	// with labelled stems between the heading and the takeaway covers 20-28%
	// of the zone; its ink is the strip, not the zone (go-slide-creator-qjk6z).
	slideUnderusedSpectrumMaxFrac = 0.18
	// slideUnderusedHeroPatternMaxFrac is the threshold for a single hero
	// statement (heroStatementPatterns): a figure and its label cover 17-25%
	// of the zone at their designed sizes.
	slideUnderusedHeroPatternMaxFrac = 0.15
	// TextExceedsTolerance absorbs rounding/kerning noise before flagging.
	TextExceedsTolerance = 1.02
)

// CollectGeometryFindings walks every slide's resolved grid geometry and
// emits TEXT_EXCEEDS_SHAPE, SPARSE_FILL and SLIDE_UNDERUSED findings. Shape
// findings are aggregated to one per code per slide (params.cells lists every
// offending cell path) so a row of identical cards does not flood the budget.
func CollectGeometryFindings(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) []patterns.FitFinding {
	return CollectGeometry(input, layouts, slideWidth, slideHeight, theme, nil)
}

// CollectGeometry is CollectGeometryFindings; usage, when set, is told how
// much of its content area every measured slide covers and the share
// SLIDE_UNDERUSED holds it to (TestExemplarsClearTheUnderusedThreshold).
func CollectGeometry(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo, usage func(SlideUsage)) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	m := newGeomMeasurer(theme)
	rhythmGrid := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)
	sectionIndices := slideSectionIndices(input.Slides, layouts)
	var findings []patterns.FitFinding
	for si := range input.Slides {
		slide := input.Slides[si]
		grid := slide.ShapeGrid
		basePath := slidepath.ShapeGrid(si)
		patternName := ""
		if slide.Pattern != nil {
			patternName = slide.Pattern.Name
		}
		if grid == nil {
			grid = hooks.ExpandSlidePatternGrid(&slide, si, slideWidth, slideHeight, theme)
			if grid == nil {
				continue
			}
			basePath = slidepath.SlideField(si, "pattern")
			slide.ShapeGrid = grid
		}
		geom := resolveGridGeometry(slide, layouts, slideWidth, slideHeight)
		result := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
		if result == nil {
			continue
		}
		acc := &GeomAccumulator{M: m, SlideArea: slideWidth * slideHeight, SlideWidth: slideWidth, SlideHeight: slideHeight, slotInk: openColumnPatterns[patternName]}
		acc.Walk(grid, result, basePath, 0)
		explicitPatternBounds := slide.Pattern != nil && slide.Pattern.Bounds != nil
		slideFindings := len(findings)
		findings = append(findings, acc.Findings(patternName, explicitPatternBounds)...)
		if f := acc.narrowWrapFinding(patternName, &input.Slides[si], si); f != nil {
			findings = append(findings, *f)
		}
		safe := contentRelativeBoundsBase(geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
		findings = append(findings, siblingSizeFindings(m, grid, result, basePath, patternName, slideWidth, slideHeight)...)
		// A pattern nested in a cell has no shapes until generation expands
		// it, so its cell reads as empty: coverage and balance are measured
		// on the expanded cells, and not at all when they cannot be expanded
		// (go-slide-creator-2ym44).
		ctx := balanceContext{input: input, layouts: layouts, slideWidth: slideWidth, slideHeight: slideHeight, theme: theme, rhythmGrid: rhythmGrid, sectionIndices: sectionIndices}
		measured := ctx.expandedAccumulator(acc, slide, si, grid, geom, basePath, patternName)
		if measured == nil {
			continue
		}
		review := measured.layoutReviewFindings(safe)
		withImageWidthFix(review, &slide, safe, measured)
		findings = append(findings, LayoutReviewFindingsAtAuthoredPaths(input, review)...)
		// Sparse overall (SLIDE_UNDERUSED, an airiness advisory) and lopsided
		// are different facts: a centred hero number is sparse and balanced,
		// a row of cards over an empty bottom half is lopsided whether or not
		// it is sparse. One imbalance finding per slide: top-to-bottom, else
		// left-to-right.
		stampSparseFillZoneMeasure(findings[slideFindings:], acc, measured.Ink, safe, &slide, patternName)
		underused := CheckSlideUnderused(measured.Ink, safe, &slide, si, patternName, acc.heightSensitiveOverflow())
		if underused != nil {
			findings = append(findings, *underused)
		}
		if usage != nil {
			if u, ok := measureSlideUsage(measured.Ink, safe, &slide, patternName); ok {
				u.slide = si
				usage(u)
			}
		}
		imbalance := ctx.imbalanceFinding(measured, slide, si, geom, patternName, safe)
		if imbalance != nil {
			findings = append(findings, *imbalance)
		}
		findings = append(findings, frameFindings(measured, safe, &slide, si, patternName, input, geom, underused, imbalance)...)
	}
	return findings
}

// frameFindings are the findings that measure the exhibit against the content
// frame: a panel floating between two empty bands, text far smaller than the
// room carries, and a block over an empty lower third.
func frameFindings(measured *GeomAccumulator, safe pptx.RectEmu, slide *SlideInput, si int, patternName string, input *PresentationInput, geom GridGeometry, underused, imbalance *patterns.FitFinding) []patterns.FitFinding {
	var findings []patterns.FitFinding
	// The exhibit's scale against the content frame: a panel floating
	// between two empty bands, text far smaller than the room carries.
	// Without a content zone there is no frame to measure against.
	if geom.Zone != nil && imbalance == nil {
		if f := exhibitFloatingFinding(measured.Ink, safe, slide, si, patternName); f != nil {
			findings = append(findings, *f)
		}
		if f := exhibitTextSmallFinding(measured, safe, slide, si, patternName, input.TypeScale, geom.Zone.BodyPt); f != nil {
			findings = append(findings, *f)
		}
	}
	// A block over an empty lower third that neither check above names:
	// its cells clear the coverage threshold and it sits centred.
	// Without a content zone the block is not placed by the composition
	// policy, so where it sits says nothing about the rendered slide. A
	// flow SPARSE_SINGLE_ROW_FLOW already names is not reported twice.
	if geom.Zone != nil && underused == nil && (imbalance == nil || imbalance.Code != patterns.ErrCodeVerticalImbalance) &&
		DetectSparseSingleRowFlow(input.Slides[si].Pattern, si) == nil {
		renderedPt := typicalTextPt(measured.textSizes) / max(measured.frame, 1)
		if f := bandOrCeilingFinding(measured.Ink, safe, slide, si, patternName, input.TypeScale, geom.Zone.BodyPt, renderedPt, imbalance != nil); f != nil {
			findings = append(findings, *f)
		}
	}
	return findings
}

// balanceContext carries the deck-level inputs of the imbalance checks.
type balanceContext struct {
	input                   *PresentationInput
	layouts                 []types.LayoutMetadata
	slideWidth, slideHeight int64
	theme                   *types.ThemeInfo
	rhythmGrid              *resolvedGrid
	sectionIndices          []int
}

// expandedAccumulator is the accumulator the slide-level measures read
// (SLIDE_UNDERUSED, the imbalance checks, the lower-third rule): acc itself,
// or, for a grid with a pattern nested in a cell (a DeckSpec regions slide's
// kpis or timeline, a ring beside a text cell), a walk of the grid with those
// patterns expanded as generation expands them. An unexpanded pattern cell
// has no shapes and reads as empty: a slide half filled by a card-grid
// reported 5% coverage. nil when a nested pattern cannot be expanded: an
// empty band that is really a KPI row is not a finding.
func (c balanceContext) expandedAccumulator(acc *GeomAccumulator, slide SlideInput, si int, grid *ShapeGridInput, geom GridGeometry, basePath, patternName string) *GeomAccumulator {
	if !hasNestedCellPattern(grid) {
		return acc
	}
	sectionIdx := 0
	if si < len(c.sectionIndices) {
		sectionIdx = c.sectionIndices[si]
	}
	expanded := GridWithNestedPatternsExpanded(slide, si, basePath, c.layouts, c.slideWidth, c.slideHeight, c.theme, c.rhythmGrid, patterns.AccentStrategy(c.input.AccentStrategy), sectionIdx)
	if expanded == nil {
		return nil
	}
	res := resolveGridForStructural(expanded, geom.OverrideBounds, geom.Zone, c.slideWidth, c.slideHeight)
	if res == nil {
		return nil
	}
	measured := &GeomAccumulator{M: acc.M, SlideArea: c.slideWidth * c.slideHeight, SlideWidth: c.slideWidth, SlideHeight: c.slideHeight, slotInk: openColumnPatterns[patternName]}
	measured.Walk(expanded, res, basePath, 0)
	return measured
}

// GridWithNestedPatternsExpanded returns the slide's grid with the patterns
// nested in its cells expanded in the cells generation gives them
// (expandNestedPatternsForReadability): the grid itself when nothing is
// nested, nil when a nested pattern cannot be expanded. The slide's grid is
// never mutated.
func GridWithNestedPatternsExpanded(slide SlideInput, si int, basePath string, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo, rhythmGrid *resolvedGrid, strategy patterns.AccentStrategy, sectionIdx int) *ShapeGridInput {
	grid := slide.ShapeGrid
	if !hasNestedCellPattern(grid) {
		return grid
	}
	g, contentBounds := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythmGrid)
	expanded, _, err := expandNestedPatternsForReadability(grid, basePath, NestedExpansionGeometry{
		Geom: g, ContentBounds: contentBounds, SlideWidth: slideWidth, SlideHeight: slideHeight,
		Theme: theme, Strategy: strategy, SlideIdx: si, SectionIdx: sectionIdx,
	})
	if err != nil || expanded == nil || hasNestedCellPattern(expanded) {
		return nil
	}
	return expanded
}

// imbalanceFinding returns the slide's one imbalance finding: top-to-bottom,
// else left-to-right, measured on balance (expandedAccumulator).
func (c balanceContext) imbalanceFinding(balance *GeomAccumulator, slide SlideInput, si int, geom GridGeometry, patternName string, safe pptx.RectEmu) *patterns.FitFinding {
	if f := checkVerticalImbalance(balance.Ink, safe, &slide, si, patternName, zoneBodyTop(geom.Zone), true); f != nil {
		if balance.tables > 0 && f.Fix != nil {
			// A table is written at its row heights: vertical_align does not
			// stretch it, so the generic hint names nothing an author can do.
			f.Fix.Params["hint"] = shortTableHint
		}
		return f
	}
	if geom.Zone != nil {
		if f := shortTableBandFinding(balance, safe, &slide, si, patternName); f != nil {
			return f
		}
	}
	return checkHorizontalImbalance(balance.textInk, safe, &slide, si, patternName)
}

// TextExceedsHit / sparseFillHit record one offending cell.
type TextExceedsHit struct {
	Path            string
	Word, Geometry  string
	WordPt, AvailPt float64
	MinGlyphPt      float64
}

type sparseFillHit struct {
	path               string
	textFrac, areaFrac float64
}

// GeomAccumulator walks a resolved grid (recursing into nested sub-grids the
// way renderNestedSubGrids does) and gathers per-cell measurements.
type GeomAccumulator struct {
	M                       *geomMeasurer
	SlideArea               int64
	SlideWidth, SlideHeight int64
	Ink                     []pptx.RectEmu
	// slotInk counts an unfilled text cell (and a standalone icon) by its
	// content-sized grid slot instead of its glyph block (openColumnPatterns).
	slotInk bool
	Exceeds []TextExceedsHit
	sparse  []sparseFillHit
	// narrow lists the boxes whose text wraps into a tall column of very
	// short lines (TEXT_WRAPS_NARROW).
	narrow []narrowWrapHit
	// gridCells are the resolved cells of the grid being walked: the siblings
	// of a narrow box say how many boxes its row holds.
	gridCells []shapegrid.ResolvedCell
	// textInk is ink with every unfilled text cell at its measured text block
	// (never its slot): where the eye finds content left to right. An open
	// column counts as its slot for coverage, but a slot whose text ends
	// mid-slide still leaves the far side empty (HORIZONTAL_IMBALANCE).
	textInk []pptx.RectEmu
	// openCells is set while walking an open KPI strip: its unpainted cells
	// are delimited by hairline dividers and count as content like the tiles
	// they replace, so a content-sized KPI row does not start reading as an
	// underused slide because it lost its card fills
	// (go-slide-creator-8zles).
	openCells bool
	// ruledCell is set while measuring an unfilled text cell that its
	// pattern stands beside an accent rule (ruledColumnPatterns): the cell
	// counts as its slot.
	ruledCell bool
	// tables counts the table cells walked: an imbalance finding on a slide
	// that holds one names the table's own remedies.
	tables int
	// textSizes is every text run's written size and length, scaled by the
	// stored autofit, for the typical-size measure (exhibitTextPt).
	textSizes []textSize
	// frame is the largest frame scale the drawn text was written at: the
	// exhibit-scale judgement reads sizes and ceilings at the reference frame
	// (go-slide-creator-8gvch). 0 when none was framed.
	frame         float64
	ReviewText    []LayoutReviewText
	reviewVisuals []layoutReviewVisual
	ReviewPanes   []LayoutReviewPane
	reviewGridGap float64
	reviewPattern string
}

// addInk records a rectangle that is content in both views: coverage (ink)
// and left-to-right position (textInk).
func (a *GeomAccumulator) addInk(r pptx.RectEmu) {
	a.Ink = append(a.Ink, r)
	a.textInk = append(a.textInk, r)
}

// openCellInk is the ink of an unpainted cell of an open KPI strip: the cell
// its dividers delimit, which is taller than the shape when the row was
// grown into the free height (shapegrid ComposeGrow).
func openCellInk(cell shapegrid.ResolvedCell) pptx.RectEmu {
	if cell.CellBounds.CX > 0 && cell.CellBounds.CY > 0 {
		return cell.CellBounds
	}
	return cell.Bounds
}

// isKPIStripGrid reports whether grid is the expansion of a KPI row pattern.
func isKPIStripGrid(grid *ShapeGridInput) bool {
	return grid != nil && strings.HasPrefix(grid.Source, patternSourcePrefix+"kpi-")
}

func (a *GeomAccumulator) Walk(input *ShapeGridInput, result *shapegrid.ResolveResult, basePath string, depth int) {
	outerGap, outerPattern := a.reviewGridGap, a.reviewPattern
	a.reviewGridGap, a.reviewPattern = 8, outerPattern
	if input != nil {
		a.reviewGridGap = input.RowGap
		if a.reviewGridGap == 0 {
			a.reviewGridGap = input.Gap
		}
		if a.reviewGridGap == 0 {
			a.reviewGridGap = 8
		}
		if strings.HasPrefix(input.Source, patternSourcePrefix) {
			a.reviewPattern = strings.TrimPrefix(input.Source, patternSourcePrefix)
		}
	}
	defer func() { a.reviewGridGap, a.reviewPattern = outerGap, outerPattern }()
	outerOpen, outerCells := a.openCells, a.gridCells
	a.openCells, a.gridCells = isKPIStripGrid(input), result.Cells
	defer func() { a.openCells, a.gridCells = outerOpen, outerCells }()
	// A grid a named pattern expanded says so (compose segments are stamped
	// per segment): its own pattern decides how its cells count, and the
	// enclosing grid's rule is restored once it has been walked.
	if input != nil && strings.HasPrefix(input.Source, patternSourcePrefix) {
		outer := a.slotInk
		name := strings.TrimPrefix(input.Source, patternSourcePrefix)
		a.slotInk = openColumnPatterns[name]
		defer func() { a.slotInk = outer }()
	}
	ruled := input != nil && ruledColumnPatterns[strings.TrimPrefix(input.Source, patternSourcePrefix)]
	if input != nil && figureCellPatterns[strings.TrimPrefix(input.Source, patternSourcePrefix)] {
		for _, r := range FigureCellBounds(result.Cells) {
			a.addInk(r)
		}
	}
	for _, cell := range result.Cells {
		cellPath := authoredGridCellPath(basePath, input, cell.RowIdx, cell.ColIdx) + cell.PathSuffix()
		switch cell.Kind {
		case shapegrid.CellKindShape:
			a.ruledCell = false
			if ruled && cell.RowIdx >= 0 && cell.RowIdx < len(input.Rows) {
				src := gridCellAtResolved(input, cell.RowIdx, cell.ColIdx)
				a.ruledCell = src != nil && src.AccentBar != nil
			}
			a.shapeCell(cell, cellPath)
			a.ruledCell = false
		case shapegrid.CellKindIcon:
			a.addInk(a.slotOr(cell, cell.Bounds))
		case shapegrid.CellKindTable:
			a.addInk(tableInk(cell))
			a.tables++
		case shapegrid.CellKindImage, shapegrid.CellKindDiagram, shapegrid.CellKindComposite:
			a.addInk(cell.Bounds)
			a.reviewVisuals = append(a.reviewVisuals, layoutReviewVisual{path: cellPath, frame: cell.Bounds, portrait: cell.Kind == shapegrid.CellKindImage && (a.reviewPattern == "team-bios" || a.reviewPattern == "contact-directory")})
		case shapegrid.CellKindSubGrid:
			a.ReviewPanes = append(a.ReviewPanes, LayoutReviewPane{Path: cellPath, Frame: cell.Bounds})
			a.subGrid(input, cell, cellPath, depth, result.SubGridPeers)
		}
	}
	// A row band (result.Bands) is a backdrop, not content: a lane band with
	// two short steps in it is still a thin slide.
	for _, ab := range result.AccentBars {
		if ab.Decorative {
			continue
		}
		a.addInk(ab.Bounds)
	}
}

// shortTableHint is the remedy of an imbalance finding on a slide whose
// content is a table that ends well above the bottom of the content area.
const shortTableHint = "the table's rows end here and are not stretched: add the rows that complete the picture (a totals row, the next items), set the table beside a text or chart region that uses the band (the regions kind / compose), or move a table this short onto a slide with other content"

// shortTableBandFinding reports a table slide whose content ends with the
// lower third or more of the content area (SlideLowerBandMaxFrac) empty
// beneath it. A block hung from the body line is allowed 40% before
// VERTICAL_IMBALANCE reports it; a table has no other placement — its rows
// are not stretched and it is not composed at the optical centre — so the
// band under it is the whole of the slide's spare height, and a third of the
// area is where it reads as half a slide.
func shortTableBandFinding(acc *GeomAccumulator, safe pptx.RectEmu, slide *SlideInput, si int, patternName string) *patterns.FitFinding {
	if acc.tables == 0 || safe.CY <= 0 || hasBodyPlaceholderContent(slide) {
		return nil
	}
	first, band := lowerBand(acc.Ink, safe)
	if band < verticalImbalanceMinGapEMU || float64(band) < SlideLowerBandMaxFrac*float64(safe.CY) {
		return nil
	}
	f := verticalImbalanceFinding(si, patternName, band, "below it", first-safe.Y, safe)
	f.Fix.Params["hint"] = shortTableHint
	return f
}

// lowerBand returns the top of the first ink inside safe and the height of
// the empty band under the last; band is 0 when no ink lies inside safe.
func lowerBand(ink []pptx.RectEmu, safe pptx.RectEmu) (first, band int64) {
	first, last := safe.Y+safe.CY, safe.Y
	for _, r := range ink {
		if r = intersectRect(r, safe); r.CY > 0 {
			first = min(first, r.Y)
			last = max(last, r.Y+r.CY)
		}
	}
	if last <= first {
		return safe.Y, 0
	}
	return first, safe.Y + safe.CY - last
}

// tableInk is the part of a table cell its rows cover. A table is written at
// its planned row heights from the top of its cell, not stretched to it, so a
// four-row table in a full-height cell leaves the rest of the cell blank:
// counted as the whole cell it read as a full slide and a short table over an
// empty band scored 100 (go-slide-creator-i7yju). The plan is the one
// generation writes (generator.GenerateTableXML); a table that cannot be
// planned counts as its cell.
func tableInk(cell shapegrid.ResolvedCell) pptx.RectEmu {
	if cell.TableSpec == nil {
		return cell.Bounds
	}
	res, err := generator.GenerateTableXML(cell.TableSpec, generator.TableRenderConfig{
		Bounds:           types.BoundingBox{X: cell.Bounds.X, Y: cell.Bounds.Y, Width: cell.Bounds.CX, Height: cell.Bounds.CY},
		Style:            cell.TableSpec.Style,
		ColumnAlignments: cell.TableSpec.ColumnAlignments,
		GrowMaxFont:      generator.TableGrowCeilingFor(cell.TypeScale, cell.BodyPt),
	})
	if err != nil || res == nil || res.Height <= 0 || res.Height >= cell.Bounds.CY {
		return cell.Bounds
	}
	ink := cell.Bounds
	ink.Y += res.OffsetY
	ink.CY = res.Height
	return ink
}

// subGrid resolves a nested grid inside its placeholder bounds (same inset as
// renderNestedSubGrids) and walks it; when it cannot be resolved the
// placeholder rectangle counts as ink so SLIDE_UNDERUSED stays conservative.
func (a *GeomAccumulator) subGrid(input *ShapeGridInput, cell shapegrid.ResolvedCell, cellPath string, depth int, peers *shapegrid.PeerScope) {
	var src *GridCellInput
	if input != nil && cell.RowIdx >= 0 && cell.RowIdx < len(input.Rows) {
		src = gridCellAtResolved(input, cell.RowIdx, cell.ColIdx)
	}
	if src == nil || src.Grid == nil || depth >= maxGeomNestingDepth {
		a.addInk(cell.Bounds)
		return
	}
	inset := pptx.RectEmu{X: cell.Bounds.X + subGridInsetEMU, Y: cell.Bounds.Y + subGridInsetEMU, CX: cell.Bounds.CX - 2*subGridInsetEMU, CY: cell.Bounds.CY - 2*subGridInsetEMU}
	if inset.CX <= 0 || inset.CY <= 0 {
		inset = cell.Bounds
	}
	sub := resolveGridForStructural(src.Grid, &inset, nil, a.SlideWidth, a.SlideHeight, peers)
	if sub == nil {
		a.addInk(cell.Bounds)
		return
	}
	a.Walk(src.Grid, sub, cellPath+"/grid", depth+1)
}

func (a *GeomAccumulator) shapeCell(cell shapegrid.ResolvedCell, cellPath string) {
	if cell.ShapeSpec == nil {
		return
	}
	txt := parseGeomText(cell.ShapeSpec.Text)
	filled := shapeIsFilled(cell.ShapeSpec.Fill)
	if len(txt.Paragraphs) == 0 {
		// An explicitly empty text payload in a filled card is not content.
		// A fill-only shape with no text field can still be deliberate chrome.
		if filled && len(cell.ShapeSpec.Text) > 0 {
			shapeArea := float64(cell.Bounds.CX) * float64(cell.Bounds.CY)
			if a.SlideArea > 0 && shapeArea > float64(a.SlideArea)*sparseFillMinShapeSlideFrac {
				a.sparse = append(a.sparse, sparseFillHit{path: cellPath + "/shape", textFrac: 0, areaFrac: shapeArea / float64(a.SlideArea)})
			}
			return
		}
		if filled {
			a.addInk(cell.Bounds)
		}
		return
	}
	if filled {
		a.addInk(cell.Bounds)
	}
	// Rotated text runs along the shape's height: the line length it has is the
	// box's height, not its width.
	tw, th := pptx.PresetTextRect(cell.ShapeSpec.Geometry, cell.ShapeSpec.Adjustments, cell.Bounds)
	in := txt.WrittenInsets(pptx.RectEmu{CX: tw, CY: th}, cell.TextInsets)
	availW := geometryTextWidthEMU(cell.ShapeSpec, cell.Bounds) - in[0] - in[2]
	if txt.Rotated() {
		availW = cell.Bounds.CY - in[1] - in[3]
	}
	availPt := math.Max(float64(availW)/types.EMUPerPoint, 0)
	// A word the writer shrinks onto one line (pptx.WordShrinkRescues) is
	// written whole, not broken (go-slide-creator-v74wv).
	if word, wordPt, minGlyphPt := a.M.WidestWord(txt); word != "" && wordPt > availPt*TextExceedsTolerance &&
		!pptx.WordShrinkRescues(txt.Body, wordPt, availPt) {
		geometry := cell.ShapeSpec.Geometry
		if geometry == "" {
			geometry = "rect"
		}
		a.Exceeds = append(a.Exceeds, TextExceedsHit{Path: cellPath + "/shape/text", Word: word, Geometry: geometry, WordPt: wordPt, AvailPt: availPt, MinGlyphPt: minGlyphPt})
	}
	if !txt.Rotated() {
		a.noteNarrowWrap(cellPath+"/shape/text", txt, availPt, cell)
	}
	blockW, blockH := a.M.TextBlockPt(txt, math.Max(availPt, 1))
	a.noteTextSizes(cell, txt)
	a.recordLayoutText(cell, cellPath, txt, in, availPt)
	if txt.Rotated() {
		// The block was measured along the text's own axis; on the slide it
		// occupies the transposed rectangle.
		blockW, blockH = blockH, blockW
	}
	if !filled {
		block := placeTextBlock(cell.Bounds, txt, blockW, blockH)
		a.textInk = append(a.textInk, block)
		if a.openCells {
			a.addInk(openCellInk(cell))
			return
		}
		if a.ruledCell && cell.CellBounds.CX > 0 && cell.CellBounds.CY > 0 {
			a.Ink = append(a.Ink, cell.CellBounds)
			return
		}
		a.Ink = append(a.Ink, a.slotOr(cell, block))
		return
	}
	shapeArea, judged := sparseFillArea(cell, txt, tw, th)
	if !judged {
		return
	}
	if a.SlideArea <= 0 || shapeArea <= float64(a.SlideArea)*sparseFillMinShapeSlideFrac {
		return
	}
	if frac := blockW * blockH / (shapeArea / (types.EMUPerPoint * types.EMUPerPoint)); frac < sparseFillMaxTextFrac {
		a.sparse = append(a.sparse, sparseFillHit{path: cellPath + "/shape", textFrac: frac, areaFrac: shapeArea / float64(a.SlideArea)})
	}
}

// sparseFillDisplayPt is the text size from which a filled shape is a card
// framing a display figure (a KPI value): its air is the design, not a block
// waiting for text.
const sparseFillDisplayPt = 28.0

// carriesDisplayFigure reports a filled shape whose text includes a figure
// set at display size, so SPARSE_FILL does not judge its box by text area.
func carriesDisplayFigure(cell shapegrid.ResolvedCell, txt geomText) bool {
	scale := 1.0
	if cell.AutofitScale > 0 && cell.AutofitScale < 1 {
		scale = cell.AutofitScale
	}
	for _, p := range txt.Paragraphs {
		if p.SizePt*scale/max(txt.Frame, 1) >= sparseFillDisplayPt && strings.TrimSpace(p.Text) != "" {
			return true
		}
	}
	return false
}

// sparseFillArea is the area a filled shape's text is measured against for
// SPARSE_FILL, and whether the shape is judged at all.
func sparseFillArea(cell shapegrid.ResolvedCell, txt geomText, tw, th int64) (area float64, judged bool) {
	if carriesDisplayFigure(cell, txt) {
		return 0, false
	}
	area = float64(cell.Bounds.CX) * float64(cell.Bounds.CY)
	switch pptx.PresetGeometry(cell.ShapeSpec.Geometry) {
	case pptx.GeomUpArrow, pptx.GeomRightArrow, pptx.GeomLeftArrow:
		// An arrow's head — the gable of a strategy-house roof, the point of
		// a process step — is the shape's form, not a box waiting for text:
		// the text belongs to the shaft, so that is the area it is measured
		// against.
		return float64(tw) * float64(th), true
	case pptx.GeomTrapezoid, pptx.GeomTriangle:
		// A pyramid tier is a silhouette: its sloped flanks are the shape and
		// its label is one short line, so the box is never "mostly empty"
		// (go-slide-creator-qjk6z).
		return 0, false
	}
	return area, true
}

// openColumnPatterns are the patterns whose default look is open: headings,
// rules and text standing on the slide in content-sized columns and rows, with
// no tile behind them (layout nativeness, 2026-10-03). Their visual unit is
// the column or row slot, exactly the rectangle the tile they replaced
// filled, so an unfilled text cell or a standalone icon counts as its slot:
// removing a container must not turn the same content into an "underused"
// slide. The slots are sized to their content by the pattern, so a sparse
// payload is still a small block and still reports.
var openColumnPatterns = map[string]bool{
	// overrides.style "open" (the default): a heading on a rule over its
	// body, where the tile was (go-slide-creator-mot7a). A filled card
	// counts as its shape either way.
	"card-grid":            true,
	"icon-row":             true,
	"quote-cluster":        true,
	"comparison-2col":      true,
	"stylish-panels":       true,
	"before-after":         true,
	"before-after-compact": true,
	"matrix-2x2":           true,
	"framework-grid":       true,
	"dual-org-ladder":      true,
	// Numbered rows between hairline rules: the row is the unit, as in the
	// tile list it replaced (go-slide-creator-r3gsw).
	"agenda": true,
	// The same rows beside dashed image slots: a slot is a wireframe (a tint
	// under the filled threshold), so the row is the unit here too
	// (go-slide-creator-ja6oy).
	"agenda-with-images": true,
	// overrides.style "tiles": lanes are bands between full-width hairline
	// rules; the actor label stands in its band instead of a filled lane tile
	// (the default look paints the band itself, a row band)
	// (go-slide-creator-jz5r9).
	"swimlane": true,
	// Numbered rows of a list — action / owner / date between hairline rules,
	// a numbered step beside its label and description: the row is the unit,
	// as in the agenda. A three-action next-steps slide set in 14pt covered
	// 27% of a wide content area by glyphs alone and reported as underused
	// (go-slide-creator-le9d0, -ttpae).
	"next-steps":          true,
	"numbered-step-strip": true,
	// Open text in content-sized columns beside or under drawn shapes
	// (go-slide-creator-am8kr): a value-chain description under its step, a
	// timeline stop's date and description around its dot, a driver-tree
	// annotation beside its rule, the image-text-split text column beside
	// its image. Counted by glyphs these exemplars sat 0.3–2 points over
	// their threshold — 0.1 under it for value-chain in p-style's Arial —
	// so a narrower face or a changed metric reported the pattern's own
	// example. The column is the unit, as above; the bare forms (steps
	// without descriptions, stops without dates) are the shape row alone and
	// still report (TestBareOpenColumnPatternsStillReportUnderused).
	"value-chain":         true,
	"timeline-horizontal": true,
	"driver-tree":         true,
	"image-text-split":    true,
	// Open labels in content-sized rows beside the ring, each on the row of
	// its satellite: the label row is the unit, as for a driver-tree
	// annotation. A hub of bare labels is the ring and six short words and
	// still reports.
	"radial-hub": true,
	// People in content-sized rows: a name and title standing beside its
	// initials disc, under a group heading and its full-width rule. The row
	// is the unit, as in the agenda; counted by glyphs the exemplar covered
	// 28.9% of a designer rail's 10in content area against the 29% threshold
	// and reported its own example. The pattern grows its rows into the free
	// height (two people under one heading span 94% of it), so counting the
	// slot hides no sparse slide.
	"contact-directory": true,
	// The same for the rest of the circular family: a phase, node or layer
	// label stands in a content-sized row beside the figure (outside columns,
	// a keyed legend, the ladder of a nest of rings), on the row of the
	// segment it names. With the labels at their glyphs a ring at half the
	// slide beside three labelled rows covered 28–29% of a shipped template's
	// larger content area and reported its own showcase slide
	// (go-slide-creator-2ym44). The figure itself counts as figureCellPatterns
	// says.
	"cycle-ring":         true,
	"cycle-nodes":        true,
	"cycle-intake":       true,
	"cycle-figure-eight": true,
	"concentric-rings":   true,
}

// figureCellPatterns are the patterns that draw one figure out of the layers
// of a cell: the circular family, whose ring, hub, loop or nest of circles is
// a round drawing in a square frame. The figure is the unit — the eye reads a
// ring of six nodes as one shape the size of its circle, not as six discs —
// so the cell counts as the bounding rectangle of its layers
// (FigureCellBounds), the way a pyramid counts as its tiers and a
// state-shift-hub as the frames of its arcs. Counted disc by disc, a hub of
// six satellites beside its labels covered 24–28% of a content area it
// visibly fills and reported as underused, and 27% of a compose envelope it
// shared with a text column (go-slide-creator-2ym44). The rectangle is as
// large as the figure is drawn: a small ring alone in a wide content area is
// still a small block and still reports
// (TestSmallRingAloneStillReportsUnderused).
var figureCellPatterns = map[string]bool{
	"cycle-ring":         true,
	"cycle-nodes":        true,
	"cycle-intake":       true,
	"cycle-figure-eight": true,
	"radial-hub":         true,
	"concentric-rings":   true,
}

// FigureCellBounds returns, for every cell of a resolved grid that holds
// layers, the bounding rectangle of those layers, in cell order.
func FigureCellBounds(cells []shapegrid.ResolvedCell) []pptx.RectEmu {
	var out []pptx.RectEmu
	at := map[[2]int]int{}
	for _, cell := range cells {
		if !cell.Layer || cell.Bounds.CX <= 0 || cell.Bounds.CY <= 0 {
			continue
		}
		key := [2]int{cell.RowIdx, cell.ColIdx}
		i, seen := at[key]
		if !seen {
			at[key] = len(out)
			out = append(out, cell.Bounds)
			continue
		}
		r := out[i]
		x2, y2 := max(r.X+r.CX, cell.Bounds.X+cell.Bounds.CX), max(r.Y+r.CY, cell.Bounds.Y+cell.Bounds.CY)
		r.X, r.Y = min(r.X, cell.Bounds.X), min(r.Y, cell.Bounds.Y)
		r.CX, r.CY = x2-r.X, y2-r.Y
		out[i] = r
	}
	return out
}

// ruledColumnPatterns are the patterns that set open text columns beside an
// accent rule as tall as the column: hero-detail's default detail cards. The
// rule draws the column's edge the way the card fill it replaced did
// (go-slide-creator-19pp9), so a ruled cell counts as its slot — the same
// reasoning as openColumnPatterns, applied to the ruled cells only: the hero
// figure above them still counts by its glyphs. Counted by glyphs, the
// exemplar sat at 29.1% of a shipped template's larger content area against
// the 29% threshold (go-slide-creator-0e0en); a hero over two bare titles is
// still a small block and still reports.
var ruledColumnPatterns = map[string]bool{
	"hero-detail": true,
}

// slotOr returns the cell's grid slot when the slide's pattern counts ink by
// slot clipped to its text (slotToText), else rect.
func (a *GeomAccumulator) slotOr(cell shapegrid.ResolvedCell, rect pptx.RectEmu) pptx.RectEmu {
	if a.slotInk && cell.CellBounds.CX > 0 && cell.CellBounds.CY > 0 {
		return slotToText(cell.CellBounds, rect)
	}
	return rect
}

// slotToText is the part of an open column's slot that is drawn: the slot from
// its top to the bottom of the text standing in it. An open column has no tile,
// so a slot grown taller than its text is a band the eye reads as empty, not as
// the column's body (go-slide-creator-1goi6: four columns of three short
// bullets stopped at 60% of the page and counted as 100%). A cell without
// text (an icon) keeps its slot.
func slotToText(slot, block pptx.RectEmu) pptx.RectEmu {
	if block.CX <= 0 || block.CY <= 0 || block.Y+block.CY <= slot.Y {
		return slot
	}
	if bottom := block.Y + block.CY - slot.Y; bottom < slot.CY {
		slot.CY = bottom
	}
	return slot
}

// Findings converts the accumulated hits into (at most) one
// TEXT_EXCEEDS_SHAPE and one SPARSE_FILL finding for the slide.
func (a *GeomAccumulator) Findings(patternName string, explicitPatternBounds bool) []patterns.FitFinding {
	var out []patterns.FitFinding
	if len(a.Exceeds) > 0 {
		worst := a.Exceeds[0]
		cells := make([]string, len(a.Exceeds))
		words := make([]string, len(a.Exceeds))
		for i, h := range a.Exceeds {
			cells[i], words[i] = h.Path, h.Word
			if GeometryOverflowRatio(h) > GeometryOverflowRatio(worst) {
				worst = h
			}
		}
		ratio := GeometryOverflowRatio(worst)
		action := "review"
		if ratio >= 2 {
			action = "shrink_or_split"
		}
		hint := "shorten the label, lower its text size, or give this cell more width; check the next fit report"
		if worst.AvailPt < worst.MinGlyphPt {
			hint = "even one glyph cannot fit: widen the text area or change the shape geometry; shortening the label alone cannot work"
			if heightSensitiveGeometry(worst.Geometry) {
				hint = "even one glyph cannot fit: widen the text area by reducing the height of this pointed shape or changing its geometry; shortening the label alone cannot work"
			}
		}
		params := map[string]any{
			"cells": cells, "word": worst.Word, "required_pt": round1(worst.WordPt),
			"available_pt": round1(worst.AvailPt), "geometry": worst.Geometry, "hint": hint,
		}
		if worst.AvailPt < worst.MinGlyphPt {
			params["minimum_glyph_pt"] = round1(worst.MinGlyphPt)
			if patternName != "" && heightSensitiveGeometry(worst.Geometry) {
				patchField := "max_height_pct"
				if explicitPatternBounds {
					patchField = "bounds/height"
				}
				params["patch_path"] = fmt.Sprintf("/slides/%d/pattern/%s", slidepath.SlideIndex(worst.Path), patchField)
				params["alternative_patch"] = "change the affected pattern geometry or style to one with a wider text area"
				if patternName == "process-flow" || patternName == "process-flow-compact" {
					params["alternative_patch"] = "change the affected pattern step type from a pointed geometry to step"
				}
			} else if patternName != "" {
				params["patch_path"] = fmt.Sprintf("/slides/%d/pattern/values", slidepath.SlideIndex(worst.Path))
				params["alternative_patch"] = "give the affected steps more width or use a wider geometry"
			} else {
				params["patch_path"] = strings.TrimSuffix(worst.Path, "/text") + "/geometry"
				params["alternative_patch"] = "change the affected shape geometry to rect or use fewer columns"
			}
		}
		msg := fmt.Sprintf("%q needs %.0fpt but the %s shape leaves %.0fpt of text width after geometry and insets — it will break mid-word or be clipped", worst.Word, worst.WordPt, worst.Geometry, worst.AvailPt)
		if len(a.Exceeds) > 1 {
			msg = fmt.Sprintf("%d shapes have words wider than their text area (%s); worst: %s", len(a.Exceeds), strings.Join(words, ", "), msg)
		}
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Pattern: patternName,
				Path:    a.Exceeds[0].Path,
				Code:    patterns.ErrCodeTextExceedsShape,
				Message: msg,
				Fix: &patterns.FixSuggestion{
					Kind:   "widen_shape_text_area",
					Params: params,
				},
			},
			Action:        action,
			Measured:      &patterns.Extent{WidthEMU: int64(worst.WordPt * types.EMUPerPoint)},
			Allowed:       &patterns.Extent{WidthEMU: int64(worst.AvailPt * types.EMUPerPoint)},
			OverflowRatio: ratio,
		})
	}
	if len(a.sparse) > 0 {
		cells := make([]string, len(a.sparse))
		minT, maxT, maxA := 1.0, 0.0, 0.0
		for i, h := range a.sparse {
			cells[i] = h.path
			minT, maxT, maxA = math.Min(minT, h.textFrac), math.Max(maxT, h.textFrac), math.Max(maxA, h.areaFrac)
		}
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Pattern: patternName,
				Path:    a.sparse[0].path,
				Code:    patterns.ErrCodeSparseFill,
				Message: fmt.Sprintf("%d filled shape(s) each cover >%.0f%% of the slide (up to %.0f%%) but their text fills only %.0f–%.0f%% of the box — large, mostly empty blocks", len(a.sparse), 100*sparseFillMinShapeSlideFrac, 100*maxA, 100*minT, 100*maxT),
				Fix: &patterns.FixSuggestion{
					Kind: "add_detail_or_resize",
					Params: map[string]any{
						"cells":             cells,
						"max_text_area_pct": math.Round(100 * maxT),
						"hint":              "add detail, cap the grid height (bounds / max_height_pct), or use a compact / unfilled variant",
					},
				},
			},
			Action: "review",
		})
	}
	return out
}

func GeometryOverflowRatio(h TextExceedsHit) float64 {
	// Zero usable width is the most severe case, not a zero overflow ratio.
	return OverflowRatio(h.WordPt, math.Max(h.AvailPt, 0.1))
}

func (a *GeomAccumulator) heightSensitiveOverflow() bool {
	for _, h := range a.Exceeds {
		if heightSensitiveGeometry(h.Geometry) {
			return true
		}
	}
	return false
}

func heightSensitiveGeometry(geometry string) bool {
	switch geometry {
	case "chevron", "homePlate", "hexagon", "octagon":
		return true
	}
	return false
}

// contentSizedBoxPatterns are the patterns whose filled cards / panels hug
// their content instead of stretching to fill the zone
// (go-slide-creator-wntyw); kpi-Nup is matched by prefix.
var contentSizedBoxPatterns = map[string]bool{
	"card-grid":            true,
	"before-after":         true,
	"before-after-compact": true,
	"strategy-house":       true,
	// Content-sized since the restrained-accent pass (go-slide-creator-xb06p,
	// -3nsll, -x0b82). process-flow-compact stays at the pattern threshold:
	// its shallow band is supporting context, and alone on a
	// slide it should be paired with a zone.
	"process-flow":    true,
	"arch-stack":      true,
	"comparison-2col": true,
}

// contentSizedStripPatterns are the time-line patterns whose rows are
// content-sized (go-slide-creator-7km8, -n1muf) and hang from the template's
// body line (go-slide-creator-e17xy): a three-phase roadmap or a four-stop
// timeline with one-line descriptions covers ~24-29% of the zone at its
// natural height, and the only ways to 29% were stretching the phase boxes
// past contentStretchMax or centring a thin band mid-slide — the dead space
// the 2026-10-01 review flagged on every template. A roadmap of bare phase
// names (~20%: the header boxes alone) or a timeline of bare labels still
// reports.
var contentSizedStripPatterns = map[string]bool{
	"phase-roadmap":       true,
	"timeline-horizontal": true,
}

// SlideUsage is how much of its safe content area a slide's ink covers
// (frac) against the share SLIDE_UNDERUSED holds it to (threshold), for the
// band-cap source that chose the threshold.
type SlideUsage struct {
	slide     int
	Pattern   string
	Frac      float64
	Threshold float64
	source    string
	// LowerBand is the share of the content area left empty beneath the
	// slide's last ink (the lower-third rule, SlideLowerBandMaxFrac).
	LowerBand float64
	// Span is the share of the content area's height between the slide's
	// first and last ink: the vertical extent the block reads at.
	Span float64
}

// SlideIndex is the zero-based slide the usage was measured on.
func (u SlideUsage) SlideIndex() int { return u.slide }

// measureSlideUsage is the measurement behind SLIDE_UNDERUSED; ok is false
// for a slide the finding does not judge.
func measureSlideUsage(ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, patternName string) (SlideUsage, bool) {
	if safe.CX <= 0 || safe.CY <= 0 || hasBodyPlaceholderContent(slide) {
		return SlideUsage{}, false
	}
	// A restrictive author cap uses the stricter threshold. An uncapped raw
	// grid needs different advice from a content-sized pattern.
	u := SlideUsage{Pattern: patternName, Frac: InkCoverageFraction(ink, safe), source: BandCapSource(slide), Threshold: SlideUnderusedPatternMaxFrac}
	first, band := lowerBand(ink, safe)
	u.LowerBand = float64(band) / float64(safe.CY)
	if band > 0 {
		u.Span = float64(safe.Y+safe.CY-band-first) / float64(safe.CY)
	}
	switch u.source {
	case "author":
		u.Threshold = SlideUnderusedMaxFrac
	case "pattern":
		switch {
		case contentSizedBoxPatterns[patternName] || strings.HasPrefix(patternName, "kpi-"):
			u.Threshold = slideUnderusedBoxPatternMaxFrac
		case contentSizedStripPatterns[patternName]:
			u.Threshold = slideUnderusedStripPatternMaxFrac
		case heroStatementPatterns[patternName]:
			u.Threshold = slideUnderusedHeroPatternMaxFrac
		case patternName == "spectrum":
			u.Threshold = slideUnderusedSpectrumMaxFrac
		}
	}
	return u, true
}

// UnderusedCoverageMessage is the one sentence that states how much of the
// layout's content zone (the safe content area below the title) a slide's
// content covers, whichever producer found the slide sparse
// (go-slide-creator-2wl9u): pct and thresholdPct are whole percents. Above its
// threshold the share is stated without it, for a finding raised on another
// ground (large blocks that are mostly empty inside).
func UnderusedCoverageMessage(pct, thresholdPct float64, reason string) string {
	if pct > thresholdPct {
		return fmt.Sprintf("slide content covers %.0f%% of the safe content area — %s", pct, reason)
	}
	return fmt.Sprintf("slide content covers %.0f%% of the safe content area (threshold %.0f%%) — %s", pct, thresholdPct, reason)
}

// stampSparseFillZoneMeasure gives a slide's SPARSE_FILL finding the measure
// SLIDE_UNDERUSED states: content_area_pct, the share of the safe content
// area the slide's content covers once the empty insides of the large blocks
// it names are taken out, and threshold_pct, the share the slide is held to.
// SPARSE_FILL's own numbers (text share of a box, box share of the slide) have
// other denominators; the DeckSpec surface states this one.
func stampSparseFillZoneMeasure(fs []patterns.FitFinding, acc *GeomAccumulator, ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, patternName string) {
	if safe.CX <= 0 || safe.CY <= 0 || len(acc.sparse) == 0 {
		return
	}
	zone := float64(safe.CX) * float64(safe.CY)
	covered := InkCoverageFraction(ink, safe) * zone
	for _, h := range acc.sparse {
		covered -= h.areaFrac * float64(acc.SlideArea) * (1 - h.textFrac)
	}
	pct := math.Round(100 * math.Max(covered, 0) / zone)
	threshold := SlideUnderusedPatternMaxFrac
	if u, ok := measureSlideUsage(ink, safe, slide, patternName); ok {
		threshold = u.Threshold
	}
	for i := range fs {
		f := &fs[i]
		if f.Code != patterns.ErrCodeSparseFill || f.Fix == nil {
			continue
		}
		f.Fix.Params["content_area_pct"] = pct
		f.Fix.Params["threshold_pct"] = math.Round(100 * threshold)
	}
}

func CheckSlideUnderused(ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, si int, patternName string, heightSensitiveOverflow bool) *patterns.FitFinding {
	u, ok := measureSlideUsage(ink, safe, slide, patternName)
	if !ok {
		return nil
	}
	frac, threshold, source := u.Frac, u.Threshold, u.source
	hint := "add detail to the grid, pair it with supporting content, or merge with another slide"
	switch source {
	case "author":
		hint = "raise or remove the bounds / max_height_pct cap on this slide, add a supporting zone, or merge with another slide"
		if heightSensitiveOverflow {
			hint = "a taller band would narrow the pointed shape's text area further; widen or replace that shape, add a supporting zone, or merge with another slide"
		}
	case "pattern":
		hint = "this block sizes itself to its content — add detail to it, pair it with a supporting zone using compose, or choose a denser pattern"
	}
	// A content-sized, middle-anchored block (a KPI row, before-after panels)
	// leaves equal bands above and below it by design: boxes are not stretched
	// to fill the zone (go-slide-creator-wntyw). Only the ink share counts —
	// the former KPI "empty band >= 0.75in" clause pushed cards back towards
	// the 270pt-for-60pt-of-content stretch and is gone. A lopsided band is
	// VERTICAL_IMBALANCE's business.
	if frac >= threshold {
		return nil
	}

	reason := "the rendered content leaves most of the slide's content zone empty"
	switch source {
	case "author":
		reason = "the bounds / max_height_pct cap leaves too little rendered content"
	case "pattern":
		reason = "the pattern's visible content occupies too little of the slide"
	}
	message := UnderusedCoverageMessage(math.Round(100*frac), math.Round(100*threshold), reason)
	params := map[string]any{
		"content_area_pct": math.Round(100 * frac),
		"threshold_pct":    math.Round(100 * threshold),
		"band_capped_by":   source,
		"hint":             hint,
	}
	return withFullSlideSwap(&patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: patternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeSlideUnderused,
			Message: message,
			Fix: &patterns.FixSuggestion{
				Kind:   "add_detail_or_resize",
				Params: params,
			},
		},
		Action: "review",
	}, slide, patternName)
}

// fullSlideTwin names, for a supporting band that takes the same values as
// its full-slide sibling, that sibling. kpi-inline shares kpi-Nup's values
// (the sibling is picked by the cell count, kpiNupTwin); spectrum -> matrix-2x2
// changes the shape of the values (one axis, N markers -> two axes, four
// quadrants), so no mechanical swap exists and the advisory stays.
var fullSlideTwin = map[string]string{
	"process-flow-compact": "process-flow",
	"before-after-compact": "before-after",
}

// kpiNupTwin is the kpi-Nup pattern for a kpi-inline slide: same cells, one
// per KPI, 2 to 6 of them. The inline-only bar styles map onto the Nup ones
// (tinted is tiles; solid has no Nup name, so the style is dropped).
func kpiNupTwin(p *deckinput.PatternInput) (to string, overrides map[string]any, ok bool) {
	if p == nil || p.Name != "kpi-inline" {
		return "", nil, false
	}
	var cells []json.RawMessage
	if json.Unmarshal(p.Values, &cells) != nil || len(cells) < 2 || len(cells) > 6 {
		return "", nil, false
	}
	to = fmt.Sprintf("kpi-%dup", len(cells))
	if len(p.Overrides) == 0 {
		return to, nil, true
	}
	if json.Unmarshal(p.Overrides, &overrides) != nil {
		return "", nil, false
	}
	switch overrides["style"] {
	case "tinted":
		overrides["style"] = "tiles"
	case "solid":
		delete(overrides, "style")
	}
	return to, overrides, true
}

// withFullSlideSwap turns the advisory fix of a supporting band alone on its
// slide into the swap that gives the content the whole slide
// (go-slide-creator-rijnv).
func withFullSlideSwap(f *patterns.FitFinding, slide *SlideInput, patternName string) *patterns.FitFinding {
	if f == nil || f.Fix == nil {
		return f
	}
	to, ok := fullSlideTwin[patternName]
	if !ok && slide != nil {
		var overrides map[string]any
		if to, overrides, ok = kpiNupTwin(slide.Pattern); ok && overrides != nil {
			f.Fix.Params["overrides"] = overrides
		}
	}
	if !ok {
		return f
	}
	f.Fix.Kind = "swap_pattern"
	f.Fix.Params["to"] = to
	return f
}

// SlideLowerBandMaxFrac is the share of the content area a slide's block may
// leave empty beneath it: the lower third. The owner's rule is general — a
// slide whose lower third or more is an empty band must not score 100
// silently — and so is the check: every pattern, compose block and raw grid
// on a slide with a known content zone (go-slide-creator-i7yju applied it to
// KPI rows and tables, go-slide-creator-kgfs1 to everything else). A block
// that clears its coverage threshold and sits centred is named by neither
// SLIDE_UNDERUSED's coverage test nor VERTICAL_IMBALANCE; this is the check
// that names it.
//
// What keeps a full-slide pattern clear of it: an open kpi-Nup row alone on a
// slide is grown into the free height (shapegrid ComposeGrow, about 28% left
// under it); a value-chain and a process-flow of sentence labels have their
// rows grown to the same 28% when 1.6x their height reaches it (ComposeBand).
// Tiles, which keep their content height, and the supporting bands
// (supportingBandPatterns) do not grow and report.
const SlideLowerBandMaxFrac = 1.0 / 3

// lowerBandHint is the remedy of a lower-third finding for a pattern and the
// source of the block's height cap (BandCapSource).
func lowerBandHint(patternName, source string) string {
	switch {
	case isKPINupPattern(patternName):
		return "use the band: give each KPI a delta or comparator line, add a takeaway, or set the row over a chart, table or text zone (compose / the regions kind); an open kpi-Nup row alone on a slide is grown into the free height, so leave overrides.style and vertical_align unset"
	case patternName == "kpi-inline":
		return "kpi-inline is a supporting band: use it as a compose segment or regions cell beside the content it supports, or use kpi-Nup, whose open row is grown into the free height of a slide of its own"
	case supportingBandPatterns[patternName] != "":
		return fmt.Sprintf("%s is a supporting band: use it as a compose segment or regions cell beside the content it supports, or use %s on a slide of its own", patternName, supportingBandPatterns[patternName])
	case source == "author":
		return "the bounds / max_height_pct cap ends the block above the lower third: raise or remove the cap, or put a second zone in the band (compose / the regions kind)"
	case source == "pattern":
		return "use the band: add what completes the exhibit (the remaining items, a description or body line per item), add a takeaway, or set the block over a second zone (compose / the regions kind); the pattern sizes itself to its content and is not stretched"
	}
	return "use the band: add rows or detail to the grid, or pair it with supporting content in the lower third"
}

// lowerBandFinding reports a slide whose block leaves SlideLowerBandMaxFrac
// or more of the content area empty beneath it. The hero statements
// (stat-hero, pull-quote) are not held to it: the white space around one
// figure or quote is the composition.
func lowerBandFinding(ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, si int, patternName string) *patterns.FitFinding {
	if safe.CY <= 0 || hasBodyPlaceholderContent(slide) || heroStatementPatterns[patternName] {
		return nil
	}
	first, band := lowerBand(ink, safe)
	bandFrac := float64(band) / float64(safe.CY)
	if band < verticalImbalanceMinGapEMU || bandFrac < SlideLowerBandMaxFrac {
		return nil
	}
	// A block the author (or the set_vertical_align fix) centred has balanced
	// margins by decision: it is as large as its content allows, and the
	// empty bands are the composition, not a lopsided slide.
	topFrac := float64(first-safe.Y) / float64(safe.CY)
	centred := slide != nil && slide.Pattern != nil && slide.Pattern.VerticalAlign == "center" && math.Abs(topFrac-bandFrac) < lowerBandCentredSkewFrac
	if centred {
		return nil
	}
	source := BandCapSource(slide)
	subject := "the content"
	if strings.HasPrefix(patternName, "kpi-") {
		subject = "the KPI row"
	}
	f := withFullSlideSwap(&patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: patternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeSlideUnderused,
			Message: fmt.Sprintf("%s leaves the lower %.0f%% of the content area empty (%.1fin; limit %.0f%%) — the slide reads as a strip over a blank band", subject, 100*bandFrac, float64(band)/types.EMUPerInch, 100*SlideLowerBandMaxFrac),
			Fix: &patterns.FixSuggestion{
				Kind: "add_detail_or_resize",
				Params: map[string]any{
					"empty_band_in":   round1(float64(band) / types.EMUPerInch),
					"empty_band_pct":  math.Round(100 * bandFrac),
					"empty_band_side": "below",
					"threshold_pct":   math.Round(100 * SlideLowerBandMaxFrac),
					"band_capped_by":  source,
					"hint":            lowerBandHint(patternName, source),
				},
			},
		},
		Action: "review",
	}, slide, patternName)
	// A block that cannot be swapped for a twin and has already grown to its
	// type ceiling is centred by an executable edit (set_vertical_align), the
	// accepted end state of an exhibit that is short by its content, instead
	// of an advisory to add detail nobody can invent.
	if f.Fix.Kind == "add_detail_or_resize" {
		f = withVerticalAlignFix(f, slide)
	}
	return f
}

// lowerBandCentredSkewFrac is how far the bands above and below a block may
// differ, as a share of the content area, for it to count as centred.
const lowerBandCentredSkewFrac = 0.10

// CeilingUnderfilledMaxFrac is the share of the content area's height a slide's
// content may span once its type has grown to the ceiling: under it the slide
// still reads as a band with air above and below (go-slide-creator-jbugk).
const CeilingUnderfilledMaxFrac = 0.55

// ceilingPatternMinFrac is the least span a pattern slide's block may have to
// be reported at the type ceiling: below it the coverage and lower-band
// findings already name the slide.
const ceilingPatternMinFrac = 0.45

// wideCeilingEMU is the content width from which growth takes the wide ceiling
// (shapegrid wideGridEMU: 10.5in).
const wideCeilingEMU = 9601200

// bandOrCeilingFinding is the lower-third finding when the block leaves one,
// else (with no imbalance finding already on the slide) the ceiling one.
func bandOrCeilingFinding(ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, si int, patternName, typeScale string, bodyPt, renderedPt float64, imbalanced bool) *patterns.FitFinding {
	if f := lowerBandFinding(ink, safe, slide, si, patternName); f != nil {
		return f
	}
	if imbalanced {
		return nil
	}
	return ceilingUnderfilledFinding(ink, safe, slide, si, patternName, typeScale, bodyPt, renderedPt)
}

// figureFullWidthFrac is the share of the content width a figure's ink spans
// for it to count as width-bound.
const figureFullWidthFrac = 0.85

// inkWidthFrac is the share of safe's width between the leftmost and the
// rightmost ink inside it.
func inkWidthFrac(ink []pptx.RectEmu, safe pptx.RectEmu) float64 {
	if safe.CX <= 0 {
		return 0
	}
	left, right := safe.X+safe.CX, safe.X
	for _, r := range ink {
		if r = intersectRect(r, safe); r.CX > 0 && r.CY > 0 {
			left = min(left, r.X)
			right = max(right, r.X+r.CX)
		}
	}
	if right <= left {
		return 0
	}
	return float64(right-left) / float64(safe.CX)
}

// ceilingUnderfilledFinding reports a slide whose content spans under
// CeilingUnderfilledMaxFrac of the content area's height although its type has
// been grown as far as the deck's type scale and the template's own body size
// allow: growing further would make it a billboard, so the remedy is a
// different exhibit, not larger type. It is SLIDE_UNDERUSED's quieter sibling
// for the block that clears its coverage threshold and has no lopsided band
// (a centred row of KPIs, a three-step flow): the fix swaps in the full-slide
// twin where the pattern has one, else it is advisory. A compact deck asks for
// no growth and a hero statement is sparse by design: neither is reported. A
// slide that names a pattern is reported only when its block still spans
// ceilingPatternMinFrac..CeilingUnderfilledMaxFrac after the composition
// policy's growth (under it the coverage and lower-band rules speak); a compose
// slide is placed by the policy on purpose and is not judged here. The fix is
// executable only where a full-slide twin exists (withFullSlideSwap), so the
// quality gate counts it only then.
func ceilingUnderfilledFinding(ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, si int, patternName, typeScale string, bodyPt, renderedPt float64) *patterns.FitFinding {
	if safe.CY <= 0 || hasBodyPlaceholderContent(slide) || heroStatementPatterns[patternName] || smallTextByDesign[patternName] || typeScale == "compact" || (slide != nil && slide.Compose != nil) {
		return nil
	}
	first, band := lowerBand(ink, safe)
	if band == 0 {
		return nil
	}
	span := float64(safe.Y+safe.CY-band-first) / float64(safe.CY)
	if span >= CeilingUnderfilledMaxFrac {
		return nil
	}
	// A circular figure that runs the content width is bound by its aspect,
	// not underused: a figure eight in a narrow rail column is as tall as its
	// width lets it be, and larger type or a larger figure cannot fill the rest.
	if figureCellPatterns[patternName] && inkWidthFrac(ink, safe) >= figureFullWidthFrac {
		return nil
	}
	// A pattern slide is placed and grown by the composition policy; only a
	// block that still spans the 45-55% band after that growth is reported
	// (under it SLIDE_UNDERUSED's coverage and lower-band rules speak).
	if slide != nil && slide.Pattern != nil && span < ceilingPatternMinFrac {
		return nil
	}
	ceiling := tokens.GrowBodyCeilingPt(typeScale, safe.CX >= wideCeilingEMU, bodyPt)
	message, hint := ceilingUnderfilledWording(span, ceiling, renderedPt)
	params := map[string]any{
		"content_height_pct": math.Round(100 * span),
		"threshold_pct":      math.Round(100 * CeilingUnderfilledMaxFrac),
		"type_ceiling_pt":    ceiling,
		"band_capped_by":     BandCapSource(slide),
		"hint":               hint,
	}
	if renderedPt > 0 {
		params["rendered_pt"] = round1(renderedPt)
	}
	f := &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: patternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeSlideUnderused,
			Message: message,
			Fix:     &patterns.FixSuggestion{Kind: "add_detail_or_resize", Params: params},
		},
		Action: "review",
	}
	return withFullSlideSwap(f, slide, patternName)
}

// ceilingUnderfilledWording words the ceiling finding by what the slide renders.
// "Already at the ceiling" is claimed only when the measured type is within a
// step of it; a slide whose type is smaller is told its size and that shorter
// items let the type step up, so the message never says the type is maxed out
// when it is not.
func ceilingUnderfilledWording(span, ceiling, renderedPt float64) (message, hint string) {
	if renderedPt > 0 && renderedPt < ceiling*0.9 {
		return fmt.Sprintf("the content spans %.0f%% of the content area's height at %.0fpt type, under the %.0fpt this deck's type scale allows here (limit %.0f%%) — the slide reads as a band with air above and below",
				100*span, math.Round(renderedPt), ceiling, 100*CeilingUnderfilledMaxFrac),
			fmt.Sprintf("fewer or shorter items let the type step up from %.0fpt toward %.0fpt; or give the exhibit a companion (a regions or compose slide with a second view), add the item that completes it, or merge the slide with a related one", math.Round(renderedPt), ceiling)
	}
	return fmt.Sprintf("the content spans %.0f%% of the content area's height with its type at the ceiling (%.0fpt body, from the template's own body size and the deck's type scale; limit %.0f%%) — the slide reads as a band with air above and below", 100*span, ceiling, 100*CeilingUnderfilledMaxFrac),
		"larger type would not fill it: give the exhibit a companion (a regions or compose slide with a second view), add the item that completes it, or merge the slide with a related one"
}

// InkCoverageFraction measures the union of *visible* rectangles inside the
// content zone. A bounding box reports a full slide when two small labels sit
// at opposite corners, and summing areas double-counts overlapping card/text
// rectangles. The x-sweep is exact for axis-aligned resolved ink rectangles.
func InkCoverageFraction(ink []pptx.RectEmu, safe pptx.RectEmu) float64 {
	if safe.CX <= 0 || safe.CY <= 0 {
		return 0
	}
	clipped := make([]pptx.RectEmu, 0, len(ink))
	xs := make([]int64, 0, 2*len(ink))
	for _, r := range ink {
		r = intersectRect(r, safe)
		if r.CX <= 0 || r.CY <= 0 {
			continue
		}
		clipped = append(clipped, r)
		xs = append(xs, r.X, r.X+r.CX)
	}
	if len(xs) == 0 {
		return 0
	}
	slices.Sort(xs)
	var area float64
	for i := 1; i < len(xs); i++ {
		if xs[i] == xs[i-1] {
			continue
		}
		var spans [][2]int64
		for _, r := range clipped {
			if r.X < xs[i] && r.X+r.CX > xs[i-1] {
				spans = append(spans, [2]int64{r.Y, r.Y + r.CY})
			}
		}
		slices.SortFunc(spans, func(a, b [2]int64) int { return cmp.Compare(a[0], b[0]) })
		var covered, end int64
		for j, span := range spans {
			if j == 0 || span[0] > end {
				covered += span[1] - span[0]
				end = span[1]
			} else if span[1] > end {
				covered += span[1] - end
				end = span[1]
			}
		}
		area += float64(xs[i]-xs[i-1]) * float64(covered)
	}
	return area / (float64(safe.CX) * float64(safe.CY))
}

// BandCapSource identifies a restrictive authored bound, a pattern-owned
// content-sized band, or a raw/full-area grid with no effective cap.
func BandCapSource(slide *SlideInput) string {
	if slide == nil {
		return "none"
	}
	if slide.Pattern != nil {
		if b, _ := resolvePatternBounds(slide.Pattern); b != nil {
			if BoundsConstrainArea(b) {
				return "author"
			}
			return "none"
		}
		// Fit preflight may already have expanded the pattern into ShapeGrid.
		// Its grid bounds are pattern-owned, never an author cap.
		return "pattern"
	}
	if slide.ShapeGrid != nil && BoundsConstrainArea(slide.ShapeGrid.Bounds) {
		return "author"
	}
	return "none"
}

// BoundsConstrainArea excludes explicit full-slide bounds: x/y may be shifted
// or width/height expanded and still cover the whole slide, but a missing edge
// is a real author-imposed restriction that can make the grid underuse it.
func BoundsConstrainArea(b *GridBoundsInput) bool {
	if b == nil {
		return false
	}
	return b.X > 0 || b.Y > 0 || b.X+b.Width < 100 || b.Y+b.Height < 100
}

func OverflowRatio(measured, allowed float64) float64 {
	if allowed <= 0 {
		return 0
	}
	return math.Round(measured/allowed*100) / 100
}

// zoneBodyTop is the zone's body line, 0 without a zone.
func zoneBodyTop(zone *shapegrid.ContentZone) int64 {
	if zone == nil {
		return 0
	}
	return zone.BodyTop
}

// textSize is one paragraph's size in points and its length in characters.
type textSize struct {
	pt    float64
	chars int
}

// noteTextSizes records the sizes a shape's paragraphs are drawn at.
func (a *GeomAccumulator) noteTextSizes(cell shapegrid.ResolvedCell, txt geomText) {
	scale := 1.0
	if cell.AutofitScale > 0 && cell.AutofitScale < 1 {
		scale = cell.AutofitScale
	}
	for _, p := range txt.Paragraphs {
		if n := utf8.RuneCountInString(strings.TrimSpace(p.Text)); n > 0 && p.SizePt > 0 {
			a.textSizes = append(a.textSizes, textSize{pt: p.SizePt * scale / max(txt.Frame, 1), chars: n})
			a.frame = max(a.frame, txt.Frame)
		}
	}
}
