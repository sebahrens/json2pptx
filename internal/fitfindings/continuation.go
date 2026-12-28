package fitfindings

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/rhythm"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// CollectContinuationUnderfilledFindings measures native table rows, including
// wrapping/header geometry, in the actual continuation's content frame.
func CollectContinuationUnderfilledFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	font := ""
	if theme != nil {
		font = theme.BodyFont
	}
	fittedLayouts := PredictSlideLayouts(input, layouts)
	grid := gridgeom.ResolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)
	findings := []patterns.FitFinding{}
	for si, slide := range input.Slides {
		if !slideIsContinuation(slide) {
			continue
		}
		var layout *types.LayoutMetadata
		if si < len(fittedLayouts) {
			layout = fittedLayouts[si]
		}
		findings = append(findings, continuationContentTableFindings(input, si, layout, layouts, slideWidth, slideHeight, font)...)
		if slide.ShapeGrid != nil {
			findings = append(findings, continuationShapeGridFindings(input, si, layouts, slideWidth, slideHeight, grid, font)...)
		}
	}
	return findings
}

// continuationContentTableFindings measures the native content tables of
// continuation slide si.
func continuationContentTableFindings(input *deckinput.PresentationInput, si int, layout *types.LayoutMetadata, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, font string) []patterns.FitFinding {
	var findings []patterns.FitFinding
	slide := input.Slides[si]
	for ci, content := range slide.Content {
		if content.Type != "table" {
			continue
		}
		table := gridgeom.ResolveTableFromContent(&content)
		if table == nil {
			continue
		}
		bounds := gridgeom.TablePlaceholderBounds(content.PlaceholderID, layout)
		bounds = continuationTableBounds(bounds, slide, layout, layouts, slideWidth, slideHeight)
		fontSize := 0
		if content.FontSize != nil {
			fontSize = tokens.WholeHPt(int(*content.FontSize * 100))
		}
		if f := ContinuationTableUnderfilled(table, bounds, gridgeom.ContentTablePath(&content, si, ci), fontSize, font); f != nil {
			addBalancedSplit(f, continuationPageRows(input.Slides, si, table), slide.SemanticKind)
			findings = append(findings, *f)
		}
	}
	return findings
}

// continuationShapeGridFindings measures the shape-grid tables of
// continuation slide si.
func continuationShapeGridFindings(input *deckinput.PresentationInput, si int, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, grid *gridgeom.ResolvedGrid, font string) []patterns.FitFinding {
	slide := input.Slides[si]
	geom, _ := gridgeom.PatternExpansionGeometry(slide, layouts, slideWidth, slideHeight, grid)
	result := gridgeom.ResolveGridForStructural(slide.ShapeGrid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
	if result == nil {
		return nil
	}
	findings := continuationGridTableFindings(slide.ShapeGrid, result, slidepath.ShapeGrid(si), font, 0)
	if t := slideTable(slide); t != nil {
		for i := range findings {
			addBalancedSplit(&findings[i], continuationPageRows(input.Slides, si, t), slide.SemanticKind)
		}
	}
	return findings
}

func ContinuationTableUnderfilled(table *jsonschema.TableInput, bounds types.BoundingBox, path string, fontSize int, font string) *patterns.FitFinding {
	if table == nil || len(table.Headers) == 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return nil
	}
	height := generator.MeasureTableHeight(table.ToTableSpec(), bounds.Width, fontSize, font)
	if height <= 0 || height >= bounds.Height/2 {
		return nil
	}
	share := 100 * float64(height) / float64(bounds.Height)
	return &patterns.FitFinding{ValidationError: patterns.ValidationError{Path: path, Code: patterns.ErrCodeContinuationUnderfilled,
		Message: fmt.Sprintf("continuation table uses %.0f%% of its available height (%.0f of %.0fpt); merge or rebalance its pages while preserving merged row groups", share, float64(height)/types.EMUPerPoint, float64(bounds.Height)/types.EMUPerPoint),
		Fix:     &patterns.FixSuggestion{Kind: "review_layout", Params: map[string]any{"suggestion": "merge or rebalance continuation rows", "used_height_pct": share, "preserve_row_spans": true}}}, Action: "review", Measured: &patterns.Extent{HeightEMU: height}, Allowed: &patterns.Extent{HeightEMU: bounds.Height}}
}

// continuationPageRows lists the data-row counts of the pages of the table
// that slide si continues, first page first and slide si last: the consecutive
// slides before it that carry a table, back to the first page.
func continuationPageRows(all []deckinput.SlideInput, si int, last *jsonschema.TableInput) []int {
	rows := []int{len(last.Rows)}
	for i := si - 1; i >= 0; i-- {
		t := slideTable(all[i])
		if t == nil {
			break
		}
		rows = append([]int{len(t.Rows)}, rows...)
		if !slideIsContinuation(all[i]) {
			break
		}
	}
	return rows
}

// slideTable is the first table a slide carries: a content item's, or a
// top-level shape-grid cell's (a table drawn on a blank layout).
func slideTable(s deckinput.SlideInput) *jsonschema.TableInput {
	for i := range s.Content {
		if s.Content[i].Type == "table" {
			return gridgeom.ResolveTableFromContent(&s.Content[i])
		}
	}
	if s.ShapeGrid != nil {
		for _, row := range s.ShapeGrid.Rows {
			for _, cell := range row.Cells {
				if cell != nil && cell.Table != nil {
					return cell.Table
				}
			}
		}
	}
	return nil
}

func slideIsContinuation(s deckinput.SlideInput) bool {
	_, title := slideinfer.ExtractTitleText(s)
	if title == "" {
		title = s.Headline
	}
	_, marked := rhythm.ParseContinuation(title)
	return marked || (s.Origin != nil && s.Origin.SplitPage)
}

// addBalancedSplit names the page size that spreads the table evenly over the
// pages it already has, so the last page is no stub: an author sets it as the
// table's split_at_row (go-slide-creator-d3o31).
func addBalancedSplit(f *patterns.FitFinding, pages []int, semanticKind string) {
	if len(pages) < 2 {
		return
	}
	total := 0
	for _, n := range pages {
		total += n
	}
	per := (total + len(pages) - 1) / len(pages)
	if per <= 0 || per >= pages[0] {
		return
	}
	f.Message += fmt.Sprintf("; %d data rows over %d pages balance at %d rows a page", total, len(pages), per)
	if kindHasSplitField(semanticKind) {
		f.Message += fmt.Sprintf(" (split_at_row: %d)", per)
	}
	if f.Fix != nil {
		f.Fix.Params["split_at_row"] = per
	}
}

// kindHasSplitField reports whether an author of the DeckSpec kind can set
// split_at_row: a raw slide (no semantic kind) can, any other kind only when
// its payload names the field, so the message never cites a field the kind lacks.
func kindHasSplitField(semanticKind string) bool {
	if semanticKind == "" {
		return true
	}
	for _, name := range semantic.PayloadFieldNames(semantic.SlideKind(semanticKind)) {
		if name == "split_at_row" {
			return true
		}
	}
	return false
}

func continuationGridTableFindings(grid *jsonschema.ShapeGridInput, result *shapegrid.ResolveResult, base, font string, depth int) []patterns.FitFinding {
	findings := []patterns.FitFinding{}
	for _, rc := range result.Cells {
		cell := gridgeom.GridCellAtResolved(grid, rc.RowIdx, rc.ColIdx)
		if cell == nil {
			continue
		}
		path := gridgeom.AuthoredGridCellPath(base, grid, rc.RowIdx, rc.ColIdx)
		if rc.Kind == shapegrid.CellKindTable && cell.Table != nil {
			bounds := types.BoundingBox{X: rc.CellBounds.X, Y: rc.CellBounds.Y, Width: rc.CellBounds.CX, Height: rc.CellBounds.CY}
			if f := ContinuationTableUnderfilled(cell.Table, bounds, path+"/table", 0, font); f != nil {
				findings = append(findings, *f)
			}
		}
		if rc.Kind == shapegrid.CellKindSubGrid && cell.Grid != nil && depth < gridgeom.MaxGeomNestingDepth {
			bounds := pptx.RectEmu{X: rc.Bounds.X + gridgeom.SubGridInsetEMU, Y: rc.Bounds.Y + gridgeom.SubGridInsetEMU, CX: rc.Bounds.CX - 2*gridgeom.SubGridInsetEMU, CY: rc.Bounds.CY - 2*gridgeom.SubGridInsetEMU}
			if bounds.CX <= 0 || bounds.CY <= 0 {
				bounds = rc.Bounds
			}
			if sub := gridgeom.ResolveGridForStructural(cell.Grid, &bounds, nil, 0, 0, result.SubGridPeers); sub != nil {
				findings = append(findings, continuationGridTableFindings(cell.Grid, sub, path+"/grid", font, depth+1)...)
			}
		}
	}
	return findings
}

func continuationTableBounds(bounds types.BoundingBox, slide deckinput.SlideInput, layout *types.LayoutMetadata, layouts []types.LayoutMetadata, width, height int64) types.BoundingBox {
	if layout == nil {
		return bounds
	}
	frame := gridgeom.SlideChromeFrame(slide, layout.ID, layouts, width, height)
	if slide.Takeaway == "" && slide.Source == "" {
		frame.Fits = false
	}
	return gridgeom.ClipDerivedColumnToChrome(bounds, frame)
}
