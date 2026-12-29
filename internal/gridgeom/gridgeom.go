package gridgeom

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// InferColumnCount determines the effective column count from a jsonschema.ShapeGridInput.
func InferColumnCount(g *jsonschema.ShapeGridInput) int {
	// Try parsing the columns field
	if len(g.Columns) > 0 {
		var n float64
		if err := json.Unmarshal(g.Columns, &n); err == nil {
			// An out-of-range count (1e308, 5e7) is refused by validation;
			// never size a slice from it (go-slide-creator-4kq5m).
			if count, err := shapegrid.ColumnCount(n); err == nil {
				return count
			}
		}
		var arr []float64
		if err := json.Unmarshal(g.Columns, &arr); err == nil && len(arr) > 0 {
			return len(arr)
		}
	}
	// Infer from max cells in any row
	maxCells := 1
	for _, row := range g.Rows {
		totalCols := 0
		for _, cell := range row.Cells {
			span := 1
			if cell != nil && cell.ColSpan > 1 {
				span = cell.ColSpan
			}
			totalCols += span
		}
		if totalCols > maxCells {
			maxCells = totalCols
		}
	}
	return maxCells
}

// ImageOnlyGrid identifies an image composition whose explicit slide-relative
// bounds take priority over the template's title, footer and side decoration.
func ImageOnlyGrid(input *jsonschema.ShapeGridInput) bool {
	hasImage := false
	for _, row := range input.Rows {
		for _, cell := range row.Cells {
			if cell == nil {
				continue
			}
			if cell.Image == nil {
				return false
			}
			hasImage = true
		}
	}
	return hasImage
}

// addLayout adds one layout's samples: one per measure when the template has
// content-role layouts (hasRole), else one per body placeholder.
func (s *layoutDefaultSamples) addLayout(layout *types.LayoutMetadata, hasRole bool) {
	var bodyTop, bodyLeft, bodyRight int64
	haveBody := false
	for _, ph := range layout.Placeholders {
		switch ph.Type {
		case types.PlaceholderTitle:
			tb := ph.Bounds.Y + ph.Bounds.Height
			if tb > 0 {
				s.titleBottoms = append(s.titleBottoms, tb)
			}
		case types.PlaceholderBody, types.PlaceholderContent:
			re := ph.Bounds.X + ph.Bounds.Width
			if !hasRole {
				// Fallback: one sample per placeholder.
				s.addBodySample(ph.Bounds.Y, ph.Bounds.X, re)
				continue
			}
			if !haveBody || (ph.Bounds.Y > 0 && ph.Bounds.Y < bodyTop) {
				bodyTop = ph.Bounds.Y
			}
			if !haveBody || ph.Bounds.X < bodyLeft {
				bodyLeft = ph.Bounds.X
			}
			if !haveBody || re > bodyRight {
				bodyRight = re
			}
			haveBody = true
		}
	}
	if haveBody {
		s.addBodySample(bodyTop, bodyLeft, bodyRight)
	}
}

// addBodySample records a body top, left and right edge, skipping each that is
// not positive.
func (s *layoutDefaultSamples) addBodySample(top, left, right int64) {
	if top > 0 {
		s.contentTops = append(s.contentTops, top)
	}
	if left > 0 {
		s.leftMargins = append(s.leftMargins, left)
	}
	if right > 0 {
		s.rightEdges = append(s.rightEdges, right)
	}
}

// defaultContentBottomPct is the default content bottom as a percentage of slide height.
const defaultContentBottomPct = 92.0

// ExtractLayoutDefaults derives the template's title bottom, content top and
// margins as medians over its content layouts — One Content and Two Content
// (auto-selectable ones; a photo or bio variant places its text elsewhere).
// Each layout contributes ONE sample per measure, so a six-column layout does
// not outvote the plain ones and a catalog dominated by photo, statement and
// closing variants does not move the defaults (go-slide-creator-wuqen). A
// template with no such layout falls back to every non-title/section/closing
// layout, one sample per placeholder.
func ExtractLayoutDefaults(layouts []types.LayoutMetadata) (titleBottom, contentTop, leftMargin, rightEdge int64) {
	var samples layoutDefaultSamples

	hasRole := false
	for i := range layouts {
		if !IsGridExcludedLayout(layouts[i]) && isContentRoleLayout(&layouts[i]) {
			hasRole = true
			break
		}
	}

	for i := range layouts {
		layout := &layouts[i]
		if IsGridExcludedLayout(*layout) || (hasRole && !isContentRoleLayout(layout)) {
			continue
		}
		samples.addLayout(layout, hasRole)
	}

	titleBottom = MedianInt64(samples.titleBottoms)
	contentTop = MedianInt64(samples.contentTops)
	leftMargin = MedianInt64(samples.leftMargins)
	rightEdge = MedianInt64(samples.rightEdges)
	return
}

// GridToContentZone converts a ResolvedGrid to a shapegrid.ContentZone, making
// the grid compatible with the existing bounds computation pipeline.
func GridToContentZone(rg *ResolvedGrid) *shapegrid.ContentZone {
	return &shapegrid.ContentZone{
		TitleBottom: rg.TitleBaselineY,
		FooterTop:   rg.ContentBottomY,
		LeftMargin:  rg.LeftMarginX,
		RightEdge:   rg.RightEdgeX,
		SlideWidth:  rg.SlideWidth,
		SlideHeight: rg.SlideHeight,
	}
}

// isContentRoleLayout reports whether l is an auto-selectable One Content or
// Two Content layout, the roles ExtractLayoutDefaults samples.
func isContentRoleLayout(l *types.LayoutMetadata) bool {
	switch template.EffectiveCanonicalType(l) {
	case types.CanonicalLayoutOneContent, types.CanonicalLayoutTwoContent:
		return l.AutoSelectable()
	}
	return false
}

// IsGridExcludedLayout returns true for layouts that should be excluded from
// grid baseline computation (title slides, section headers) because they
// intentionally use different positioning than content layouts.
func IsGridExcludedLayout(layout types.LayoutMetadata) bool {
	for _, tag := range layout.Tags {
		switch tag {
		case "title-slide", "section-header", "closing":
			return true
		}
	}
	return false
}

// layoutDefaultSamples collects the per-layout samples ExtractLayoutDefaults
// takes the medians of.
type layoutDefaultSamples struct {
	titleBottoms, contentTops, leftMargins, rightEdges []int64
}

// MedianInt64 returns the median of an int64 slice, or 0 if empty.
// For even-length slices, it returns the average of the two middle values.
func MedianInt64(vals []int64) int64 {
	if len(vals) == 0 {
		return 0
	}
	// Simple insertion sort for small slices.
	sorted := make([]int64, len(vals))
	copy(sorted, vals)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	mid := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[mid-1] + sorted[mid]) / 2
	}
	return sorted[mid]
}

// ResolveGrid computes absolute EMU positions from a deckinput.GridConfig, filling in
// defaults from template layout metadata when fields are omitted.
func ResolveGrid(cfg *deckinput.GridConfig, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *ResolvedGrid {
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}

	rg := &ResolvedGrid{
		SlideWidth:  slideWidth,
		SlideHeight: slideHeight,
	}

	// Derive defaults from template layouts if possible.
	var tmplTitleBottom, tmplContentTop, tmplLeftMargin, tmplRightEdge int64
	if len(layouts) > 0 {
		tmplTitleBottom, tmplContentTop, tmplLeftMargin, tmplRightEdge = ExtractLayoutDefaults(layouts)
	}

	// Title baseline.
	if cfg.TitleBaselinePct > 0 {
		rg.TitleBaselineY = shapegrid.PctToEMU(cfg.TitleBaselinePct, slideHeight)
	} else if tmplTitleBottom > 0 {
		rg.TitleBaselineY = tmplTitleBottom
	} else {
		// Fallback: 8% of slide height (sensible default for 16:9).
		rg.TitleBaselineY = shapegrid.PctToEMU(8, slideHeight)
	}

	// Content top.
	if cfg.ContentTopPct > 0 {
		rg.ContentTopY = shapegrid.PctToEMU(cfg.ContentTopPct, slideHeight)
	} else if tmplContentTop > 0 {
		rg.ContentTopY = tmplContentTop
	} else {
		// Fallback: title baseline + 2% gap.
		rg.ContentTopY = rg.TitleBaselineY + shapegrid.PctToEMU(2, slideHeight)
	}

	// Content bottom.
	if cfg.ContentBottomPct > 0 {
		rg.ContentBottomY = shapegrid.PctToEMU(cfg.ContentBottomPct, slideHeight)
	} else {
		rg.ContentBottomY = shapegrid.PctToEMU(defaultContentBottomPct, slideHeight)
	}

	// Left margin.
	if cfg.LeftMarginPct > 0 {
		rg.LeftMarginX = shapegrid.PctToEMU(cfg.LeftMarginPct, slideWidth)
	} else if tmplLeftMargin > 0 {
		rg.LeftMarginX = tmplLeftMargin
	} else {
		rg.LeftMarginX = shapegrid.PctToEMU(5, slideWidth)
	}

	// Right edge.
	if cfg.RightMarginPct > 0 {
		rg.RightEdgeX = slideWidth - shapegrid.PctToEMU(cfg.RightMarginPct, slideWidth)
	} else if tmplRightEdge > 0 {
		rg.RightEdgeX = tmplRightEdge
	} else {
		// Mirror left margin.
		rg.RightEdgeX = slideWidth - rg.LeftMarginX
	}

	return rg
}

// ResolvedGrid holds the computed absolute EMU values derived from a deckinput.GridConfig
// and slide dimensions. It is the internal representation used to snap bounds.
type ResolvedGrid struct {
	TitleBaselineY int64 // Y where title bottom should align
	ContentTopY    int64 // Y where content starts
	ContentBottomY int64 // Y where content ends
	LeftMarginX    int64 // X left content edge
	RightEdgeX     int64 // X right content edge
	SlideWidth     int64
	SlideHeight    int64
}

// ResolvedValidRhythmGrid returns the deck's configured grid for preview and
// preflight measurements. Invalid grid settings are reported by validation;
// geometry checks keep using template bounds until those errors are fixed.
func ResolvedValidRhythmGrid(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *ResolvedGrid {
	if input == nil || input.Grid == nil || ValidateGridConfig(input.Grid) != nil {
		return nil
	}
	return ResolveGrid(input.Grid, layouts, slideWidth, slideHeight)
}

// ValidateGridConfig checks a deckinput.GridConfig for out-of-range or contradictory values.
func ValidateGridConfig(cfg *deckinput.GridConfig) error {
	if cfg == nil {
		return nil
	}

	if cfg.Columns < 0 || cfg.Columns > 24 {
		return fmt.Errorf("grid.columns must be 1-24, got %d", cfg.Columns)
	}
	if cfg.GutterEMU < 0 {
		return fmt.Errorf("grid.gutter_emu must be >= 0, got %d", cfg.GutterEMU)
	}

	// Percentage fields must be in (0, 100] if set.
	pctFields := []struct {
		name string
		val  float64
	}{
		{"title_baseline_pct", cfg.TitleBaselinePct},
		{"content_top_pct", cfg.ContentTopPct},
		{"content_bottom_pct", cfg.ContentBottomPct},
		{"left_margin_pct", cfg.LeftMarginPct},
		{"right_margin_pct", cfg.RightMarginPct},
	}
	for _, f := range pctFields {
		if f.val != 0 && (f.val < 0 || f.val > 100) {
			return fmt.Errorf("grid.%s must be 0-100, got %.1f", f.name, f.val)
		}
	}

	// Ordering constraints.
	if cfg.TitleBaselinePct > 0 && cfg.ContentTopPct > 0 && cfg.TitleBaselinePct >= cfg.ContentTopPct {
		return fmt.Errorf("grid.title_baseline_pct (%.1f) must be < grid.content_top_pct (%.1f)",
			cfg.TitleBaselinePct, cfg.ContentTopPct)
	}
	if cfg.ContentTopPct > 0 && cfg.ContentBottomPct > 0 && cfg.ContentTopPct >= cfg.ContentBottomPct {
		return fmt.Errorf("grid.content_top_pct (%.1f) must be < grid.content_bottom_pct (%.1f)",
			cfg.ContentTopPct, cfg.ContentBottomPct)
	}
	if cfg.LeftMarginPct > 0 && cfg.RightMarginPct > 0 && cfg.LeftMarginPct+cfg.RightMarginPct >= 100 {
		return fmt.Errorf("grid.left_margin_pct (%.1f) + grid.right_margin_pct (%.1f) must be < 100",
			cfg.LeftMarginPct, cfg.RightMarginPct)
	}

	return nil
}

// GridGeometry is the layout-aware geometry resolved for a shape_grid slide:
// the chrome-safe content zone plus any virtual-layout bounds override. It is
// the single source of truth shared by generation (json_mode.go), preflight
// (fit_findings_collect.go), and preview (mcp_preview.go) so all three evaluate
// shape_grid cells against the SAME coordinates. Before this was shared,
// preflight resolved grid bounds via generic defaults and could not detect the
// title/footer overlap class that generation's zone clamping produces
// (go-slide-creator-s1rd).
type GridGeometry struct {
	// Zone is the template-derived safe content area (nil when no layout
	// geometry could be resolved).
	Zone *shapegrid.ContentZone
	// OverrideBounds are virtual-layout-derived grid bounds (nil for slides
	// resolved against a concrete layout; the grid then derives bounds from
	// the zone or its own explicit bounds).
	OverrideBounds *pptx.RectEmu
	// LayoutID is the base layout selected by virtual resolution (empty for
	// concrete-layout slides).
	LayoutID string
	// VirtualUsed reports whether virtual layout resolution drove the result.
	VirtualUsed bool
	// Lead is where the slide's lead line (SlideInput.Subtitle) is drawn when
	// its layout has no subtitle box; nil when there is none (ReserveLead).
	Lead *pptx.RectEmu
}

// AlignRelativeBounds places a top-anchored (y = 0) content-relative bounds box
// that is shorter than its content area according to the grid's
// vertical_align: "center" centres it in the content area (which already
// excludes the takeaway/source chrome band — see ReserveTakeawayBand),
// "bottom" anchors it at the bottom. This is how height-capped patterns
// (numbered-step-strip's chevron style) avoid leaving the lower half of
// the slide empty. Explicit non-zero y offsets are kept as authored.
//
// A top-placed box (explicit top, or auto on a box under 60% of the area)
// hangs from anchorY — the template's body placeholder top — as far as the
// area's slack allows (go-slide-creator-e17xy).
func AlignRelativeBounds(b, content pptx.RectEmu, input *jsonschema.ShapeGridInput, anchorY int64, slideLevel bool) pptx.RectEmu {
	if input.Bounds == nil || input.Bounds.Y != 0 || b.CY >= content.CY {
		return b
	}
	align, _ := shapegrid.ParseVerticalAlign(input.VerticalAlign)
	// A pattern-capped box that needs clearly less than the area is placed
	// by the composition policy, like a content-sized row block
	// (go-slide-creator-yhzxt): at the optical centre, not under the title.
	if slideLevel && BoxComposes(input, align, b, content) {
		b.Y = content.Y + shapegrid.ComposedTopOffset(b.CY, content.CY, max(anchorY-content.Y, 0))
		return b
	}
	switch align.AnchoredAuto(anchorY).ResolveAuto(b.CY, content.CY) {
	case shapegrid.VAlignTop:
		if anchorY > b.Y {
			b.Y += min(anchorY-b.Y, content.Y+content.CY-b.CY-b.Y)
		}
	case shapegrid.VAlignCenter:
		b.Y = content.Y + (content.CY-b.CY)/2
	case shapegrid.VAlignBottom:
		b.Y = content.Y + content.CY - b.CY
	}
	return b
}

func BoundsFromRectPercentages(base pptx.RectEmu, pct *jsonschema.GridBoundsInput) pptx.RectEmu {
	return pptx.RectEmu{
		X:  base.X + shapegrid.PctToEMU(pct.X, base.CX),
		Y:  base.Y + shapegrid.PctToEMU(pct.Y, base.CY),
		CX: shapegrid.PctToEMU(pct.Width, base.CX),
		CY: shapegrid.PctToEMU(pct.Height, base.CY),
	}
}

// BoxComposes is the composition policy's test for a bounds box b inside
// content: vertical_align "auto", clearly smaller than the area, and the box
// itself is the block — its rows fill it. A box whose rows are content-sized
// inside it is not: its block is smaller than the box. No bundled pattern
// emits one any more (the *-compact variants pin their rows and set no box,
// so shapegrid's Grid.Compose places them); a hand-built grid that does keeps
// hanging from the body line.
func BoxComposes(input *jsonschema.ShapeGridInput, align shapegrid.VerticalAlign, b, content pptx.RectEmu) bool {
	if align != shapegrid.VAlignAuto || !shapegrid.IsSparseBlock(b.CY, content.CY) {
		return false
	}
	for _, row := range input.Rows {
		if row.MaxHeight > 0 {
			return false
		}
	}
	return true
}

// CanvasHeadlineBounds returns the theme-aware headline band used on a true
// blank canvas. The band follows the normal slide margins and leaves a small
// gap before visual content begins.
func CanvasHeadlineBounds(slideWidth, slideHeight int64) pptx.RectEmu {
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	return pptx.RectEmu{
		X:  slideWidth * 6 / 100,
		Y:  slideHeight * 5 / 100,
		CX: slideWidth * 88 / 100,
		CY: slideHeight * 13 / 100,
	}
}

// FitZoneOf is the free zone a height-capped pattern box sits in, for the fit
// pass: the content area, at the box's own X and width. It is the zero rect
// when the grid has no such box: no bounds, bounds that are the slide's (not
// the content area's) or that a user placed (vertical_align "stretch"), or a
// box as tall as the area.
func FitZoneOf(input *jsonschema.ShapeGridInput, align shapegrid.VerticalAlign, box, content pptx.RectEmu) pptx.RectEmu {
	if input == nil || input.Bounds == nil || !input.BoundsRelativeToContentArea || align == shapegrid.VAlignStretch ||
		content.CY <= 0 || box.CY <= 0 || box.CY >= content.CY {
		return pptx.RectEmu{}
	}
	return pptx.RectEmu{X: box.X, Y: content.Y, CX: box.CX, CY: content.CY}
}

func ContentRelativeBoundsBase(overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64) pptx.RectEmu {
	switch {
	case zone != nil:
		return shapegrid.DefaultBoundsFromZone(*zone, GridChromeGapPt)
	case overrideBounds != nil:
		return *overrideBounds
	default:
		return shapegrid.DefaultBounds(slideWidth, slideHeight)
	}
}

// ContentZoneFromLayout derives a ContentZone directly from a concrete layout's
// own placeholders. Used for shape_grid slides that carry an explicit (or
// auto-selected) layout_id: the safe content area (title bottom, footer top,
// horizontal margins) must come from THAT layout, not from ResolveVirtualLayout's
// blank/blank-title pick, which can hand back title/footer bounds from an
// unrelated layout (go-slide-creator-j15r).
//
// When the layout exposes a body/content placeholder, the horizontal extent and
// title/footer derivation reuse fallbackContentZone (the same logic as
// ResolveVirtualLayout's priority-3 path). A title-only layout falls back to
// symmetric margins around the title placeholder. Returns nil when the layout is
// nil or has neither a title nor a body/content placeholder to anchor the zone,
// except for a true Blank layout, which uses the shared title-free canvas rect.
func ContentZoneFromLayout(layout *types.LayoutMetadata, slideWidth, slideHeight int64) *shapegrid.ContentZone {
	if layout == nil {
		return nil
	}
	if template.IsTrueBlankLayout(layout) {
		sw, sh := slideWidth, slideHeight
		if sw <= 0 {
			sw = shapegrid.DefaultSlideWidthEMU
		}
		if sh <= 0 {
			sh = shapegrid.DefaultSlideHeightEMU
		}
		b := template.BlankContentRect(layout, sw, sh)
		return &shapegrid.ContentZone{
			TitleBottom: b.Y, FooterTop: b.Y + b.Height,
			LeftMargin: b.X, RightEdge: b.X + b.Width,
			SlideWidth: sw, SlideHeight: sh,
		}
	}
	if content, ok := contentBodyBounds(layout); ok {
		zone := fallbackContentZone(layout, content, slideWidth, slideHeight)
		return &zone
	}
	return TitleOnlyContentZone(layout, slideWidth, slideHeight)
}

// contentBodyBounds is the body a drawn pattern fills: the first body or
// content placeholder, except that a first one less than half the area of a
// later one is a strip (a sub-header line above the main text box), and the
// largest body is the zone then. Two equal columns keep the first.
func contentBodyBounds(layout *types.LayoutMetadata) (pptx.RectEmu, bool) {
	first, ok := FirstBodyOrContentBounds(layout)
	if !ok {
		return first, false
	}
	best := first
	for _, ph := range layout.Placeholders {
		if types.IsDisclosurePlaceholder(ph) || (ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent) {
			continue
		}
		if ph.Bounds.Width*ph.Bounds.Height > best.CX*best.CY {
			best = pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
		}
	}
	if best.CX*best.CY >= 2*first.CX*first.CY {
		return best, true
	}
	return first, true
}

// fallbackContentZone derives a ContentZone for the priority-3 body/content
// fallback layout. TitleBottom comes from the layout's title placeholder
// (falling back to the content top), FooterTop from the first utility/footer
// placeholder (falling back to a minimum bottom margin), and the horizontal
// extent from the content placeholder. This guarantees ResolveVirtualLayout
// never returns a result with a nil Zone, so chrome-protection clamping runs
// on every shape_grid slide.
func fallbackContentZone(layout *types.LayoutMetadata, content pptx.RectEmu, slideWidth, slideHeight int64) shapegrid.ContentZone {
	sw := slideWidth
	if sw <= 0 {
		sw = shapegrid.DefaultSlideWidthEMU
	}
	sh := slideHeight
	if sh <= 0 {
		sh = shapegrid.DefaultSlideHeightEMU
	}

	titleBottom := content.Y
	footerTop, _ := GridFooterTop(layout, sh)
	sideTitle := false
	for _, ph := range layout.Placeholders {
		if ph.Type != types.PlaceholderTitle {
			continue
		}
		switch template.LayoutTitleEdge(layout, ph.Bounds, sw, sh) {
		case template.TitleEdgeTop:
			titleBottom = ph.Bounds.Y + ph.Bounds.Height
		case template.TitleEdgeLeft, template.TitleEdgeRight:
			sideTitle = true
		}
	}
	// A side title leaves nothing above the body to keep a gap from: the grid
	// starts on the body's own top line, where its native text starts
	// (go-slide-creator-40rym).
	if sideTitle && titleBottom == content.Y {
		titleBottom = max(content.Y-int64(GridChromeGapPt*types.EMUPerPoint), 0)
	}

	zone := shapegrid.ContentZone{
		TitleBottom: titleBottom,
		FooterTop:   footerTop,
		LeftMargin:  content.X,
		RightEdge:   content.X + content.CX,
		SlideWidth:  sw,
		SlideHeight: sh,
	}
	reserveTitleEdgeGridZone(layout, &zone)
	reserveDisclosureGridZone(layout, &zone)
	zone.TitleBottom, zone.FooterTop = template.ClearTiledBands(layout, zone.TitleBottom, zone.FooterTop, sw, sh)
	return zone
}

// FirstBodyOrContentBounds returns the bounds of the first body or content
// placeholder in layout (in placeholder order). The bool is false when the
// layout has neither.
func FirstBodyOrContentBounds(layout *types.LayoutMetadata) (pptx.RectEmu, bool) {
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) {
			return pptx.RectEmu{
				X:  ph.Bounds.X,
				Y:  ph.Bounds.Y,
				CX: ph.Bounds.Width,
				CY: ph.Bounds.Height,
			}, true
		}
	}
	return pptx.RectEmu{}, false
}

// GridCellAtResolved maps a resolved row/column to the authored cell. Resolved
// coordinates differ from slice indexes when earlier cells span columns or
// rows, so it follows the same occupancy walk as shapegrid.Resolve.
func GridCellAtResolved(grid *jsonschema.ShapeGridInput, rowIdx, colIdx int) *jsonschema.GridCellInput {
	k, ok := GridCellIndexAtResolved(grid, rowIdx, colIdx)
	if !ok {
		return nil
	}
	return grid.Rows[rowIdx].Cells[k]
}

func gridCellHasContent(cell *jsonschema.GridCellInput) bool {
	return cell != nil && (cell.Grid != nil || cell.Shape != nil || cell.Table != nil || cell.Icon != nil || cell.Image != nil || cell.Diagram != nil || cell.Composite != nil || len(cell.Layers) > 0)
}

// GridCellIndexAtResolved is the index in grid.Rows[rowIdx].Cells of the
// authored cell GridCellAtResolved returns.
func GridCellIndexAtResolved(grid *jsonschema.ShapeGridInput, rowIdx, colIdx int) (int, bool) {
	if colIdx < 0 {
		return 0, false
	}
	for k, col := range gridRowCellColumns(grid, rowIdx) {
		if col == colIdx {
			return k, true
		}
	}
	return 0, false
}

// GridCellResolvedColumn is the inverse: the resolved column of the authored
// cell grid.Rows[rowIdx].Cells[cellIdx].
func GridCellResolvedColumn(grid *jsonschema.ShapeGridInput, rowIdx, cellIdx int) (int, bool) {
	cols := gridRowCellColumns(grid, rowIdx)
	if cellIdx < 0 || cellIdx >= len(cols) || cols[cellIdx] < 0 {
		return 0, false
	}
	return cols[cellIdx], true
}

// GridChromeGapPt is the standard gap (points) reserved between grid content and
// surrounding chrome (title/footer/takeaway). Matches the gap ResolveVirtualLayout
// applies between the title/footer edges and the content area.
const GridChromeGapPt = 9.0

// GridFooterTop is the Y the grid must stop above on a layout.
//
// It reads the layout's RESOLVED footer regions — the date / footer / slide-number
// rects the profile resolved from the layout else the master — rather than only
// the layout's own placeholders. A layout that inherits its footer from the
// master used to report no footer at all, and the grid fell back to a 0.4in
// bottom margin: 0.15in BELOW the line the renderer actually draws chrome on, so
// a full-height pattern ended flush against the footer text
// (go-slide-creator-p41d6). Same number as examine_template's content_zone and
// the chrome frame.
func GridFooterTop(layout *types.LayoutMetadata, slideHeight int64) (int64, bool) {
	sh := slideHeight
	if sh <= 0 {
		sh = shapegrid.DefaultSlideHeightEMU
	}
	if layout != nil {
		if ft, ok := template.FooterTop(layout, sh); ok {
			return ft, true
		}
		for i := range layout.Placeholders {
			if b := layout.Placeholders[i].Bounds; layout.Placeholders[i].Type == types.PlaceholderOther && isFooterBand(b, sh) {
				return b.Y, true
			}
		}
	}
	return template.DefaultFooterTop(sh), false
}

// isFooterBand reports whether a utility placeholder box can be a footer line
// under the content: wider than tall, on the lower half of the slide. A slide
// number parked top-left or a footer rotated into a side strip is not one
// (go-slide-creator-ktwr9).
func isFooterBand(b types.BoundingBox, slideHeight int64) bool {
	return b.Height <= 2*b.Width && b.Y >= slideHeight/2
}

// gridRowCellColumns returns the resolved column of each authored cell in
// grid.Rows[rowIdx], or -1 for a cell that does not fit in the row.
func gridRowCellColumns(grid *jsonschema.ShapeGridInput, rowIdx int) []int {
	if grid == nil || rowIdx < 0 || rowIdx >= len(grid.Rows) {
		return nil
	}
	cols := InferColumnCount(grid)
	occupied := make([][]bool, rowIdx+1)
	for r := range occupied {
		occupied[r] = make([]bool, cols)
	}
	out := make([]int, len(grid.Rows[rowIdx].Cells))
	for k := range out {
		out[k] = -1
	}
	for r := 0; r <= rowIdx; r++ {
		col := 0
		for k, cell := range grid.Rows[r].Cells {
			for col < cols && occupied[r][col] {
				col++
			}
			if col >= cols {
				break
			}
			if r == rowIdx {
				out[k] = col
			}
			if !gridCellHasContent(cell) {
				col++
				continue
			}
			colSpan, rowSpan := 1, 1
			if cell != nil {
				colSpan = max(1, cell.ColSpan)
				rowSpan = max(1, cell.RowSpan)
			}
			for dr := 0; dr < rowSpan && r+dr <= rowIdx; dr++ {
				for dc := 0; dc < colSpan && col+dc < cols; dc++ {
					occupied[r+dr][col+dc] = true
				}
			}
			col += colSpan
		}
	}
	return out
}

// IsKPINupPattern reports whether name is a kpi-Nup row (kpi-2up … kpi-6up),
// as opposed to the kpi-inline supporting band.
func IsKPINupPattern(name string) bool {
	return strings.HasPrefix(name, "kpi-") && strings.HasSuffix(name, "up")
}

// NeedsVirtualLayout returns true if the slide should use virtual layout resolution
// (has shape_grid and either no layout_id or a blank/virtual slide type).
func NeedsVirtualLayout(slide deckinput.SlideInput) bool {
	if slide.ShapeGrid == nil {
		return false
	}
	st := strings.ToLower(slide.SlideType)
	return slide.LayoutID == "" || st == "blank" || st == "virtual"
}

// PatternExpansionGeometry resolves the render rectangle before a pattern or
// compose envelope has produced a ShapeGrid. The probe makes virtual-layout
// selection use the same branch it takes after expansion.
func PatternExpansionGeometry(slide deckinput.SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, rhythmGrid *ResolvedGrid) (GridGeometry, pptx.RectEmu) {
	probe := slide
	probe.LayoutID = slideinfer.CanonicalGridLayoutID(probe.LayoutID, layouts)
	if probe.ShapeGrid == nil && (probe.Pattern != nil || probe.Compose != nil) {
		probe.ShapeGrid = &jsonschema.ShapeGridInput{}
	}
	geom := ResolveGridGeometry(probe, layouts, slideWidth, slideHeight)
	if rhythmGrid != nil && !slideinfer.IsBlankCanvasLayout(probe.LayoutID, layouts) {
		layoutID := probe.LayoutID
		if geom.VirtualUsed {
			layoutID = geom.LayoutID
		}
		geom.Zone = ReserveTakeawayBand(GridGeometry{Zone: GridToContentZone(rhythmGrid), LayoutID: layoutID}, probe, layouts).Zone
		geom.OverrideBounds = nil
		geom = reserveGridSideDecor(geom, probe, layouts, slideWidth, slideHeight)
		geom = reserveGridCornerArt(geom, probe, layouts)
		geom = reserveCanvas(geom, probe, layouts)
	}
	geom = reserveCanvasHeadline(geom, probe, layouts, slideWidth, slideHeight)
	bounds := ResolveGridBounds(&jsonschema.ShapeGridInput{}, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
	return geom, bounds
}

// PickBlankLayout tries the blank (with title) layout first, then blank-title.
// Both place the grid between the title and the footer with a 9pt gap.
func PickBlankLayout(blank, blankTitle *types.LayoutMetadata, slideWidth, slideHeight int64) *virtualLayoutResult {
	candidates := []*types.LayoutMetadata{blank, blankTitle}
	if blank != nil && blankTitle != nil {
		above, blankAbove := LayoutTitleAbove(blankTitle, slideWidth, slideHeight), LayoutTitleAbove(blank, slideWidth, slideHeight)
		swap := blankTitle.CanvasUnfitness() < blank.CanvasUnfitness()
		if above != blankAbove {
			swap = above
		}
		if swap {
			candidates[0], candidates[1] = blankTitle, blank // a top title, else a plainer canvas, first
		}
	}
	for _, layout := range candidates {
		if layout == nil {
			continue
		}
		var titleRect pptx.RectEmu
		var footerRect pptx.RectEmu
		hasTitle := false
		hasFooter := false

		for _, ph := range layout.Placeholders {
			if ph.Type == types.PlaceholderTitle {
				titleRect = pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
				hasTitle = true
			}
			if ph.Type == types.PlaceholderOther && !hasFooter && isFooterBand(ph.Bounds, slideHeight) {
				// Use the first utility placeholder (footer/slide number) as bottom boundary
				footerRect = pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
				hasFooter = true
			}
		}

		if !hasTitle {
			continue
		}

		if !hasFooter {
			// No footer placeholder on the layout itself: take the resolved
			// footer line (layout else master) rather than a fixed bottom
			// margin, which sat below the chrome the renderer draws
			// (go-slide-creator-p41d6).
			top, _ := GridFooterTop(layout, slideHeight)
			footerRect = pptx.RectEmu{
				X:  titleRect.X,
				Y:  top,
				CX: titleRect.CX,
				CY: 0,
			}
		}

		const gapPt = 9.0 // standard gap between title/footer and grid area

		// Compute ContentZone from actual template geometry
		sw := slideWidth
		if sw <= 0 {
			sw = shapegrid.DefaultSlideWidthEMU
		}
		sh := slideHeight
		if sh <= 0 {
			sh = shapegrid.DefaultSlideHeightEMU
		}
		tBox := types.BoundingBox{X: titleRect.X, Y: titleRect.Y, Width: titleRect.CX, Height: titleRect.CY}
		tEdge := template.LayoutTitleEdge(layout, tBox, sw, sh)
		leftEdge, rightEdge := titleEdgeHorizontal(layout, tBox, tEdge, sw)
		titleBottom := titleRect.Y + titleRect.CY
		if tEdge != template.TitleEdgeTop {
			titleBottom = sh * 290 / 10000
		}
		zone := &shapegrid.ContentZone{
			TitleBottom: titleBottom,
			FooterTop:   footerRect.Y,
			LeftMargin:  leftEdge,
			RightEdge:   rightEdge,
			SlideWidth:  sw,
			SlideHeight: sh,
		}
		reserveTitleEdgeGridZone(layout, zone)
		reserveDisclosureGridZone(layout, zone)

		return &virtualLayoutResult{
			LayoutID: layout.ID,
			Bounds:   shapegrid.DefaultBoundsFromZone(*zone, gapPt),
			Zone:     zone,
		}
	}
	return nil
}

func reserveCanvasHeadline(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) GridGeometry {
	if strings.TrimSpace(slide.Headline) == "" || !slideinfer.HeadlineLayout(slide.LayoutID, layouts) {
		return g
	}
	b := CanvasHeadlineBounds(slideWidth, slideHeight)
	top := b.Y + b.CY
	if g.Zone == nil {
		g.Zone = &shapegrid.ContentZone{
			TitleBottom: top, FooterTop: slideHeight * 94 / 100,
			LeftMargin: b.X, RightEdge: b.X + b.CX,
			SlideWidth: slideWidth, SlideHeight: slideHeight,
		}
	} else if g.Zone.TitleBottom < top {
		g.Zone.TitleBottom = top
	}
	if g.OverrideBounds != nil && g.OverrideBounds.Y < top {
		adjusted := *g.OverrideBounds
		bottom := adjusted.Y + adjusted.CY
		adjusted.Y = top
		adjusted.CY = bottom - top
		if adjusted.CY < 1 {
			adjusted.CY = 1
		}
		g.OverrideBounds = &adjusted
	}
	return g
}

func reserveDisclosureGridZone(layout *types.LayoutMetadata, zone *shapegrid.ContentZone) {
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) {
			continue
		}
		if ph.Bounds.Y < zone.SlideHeight/2 {
			zone.TitleBottom = max(zone.TitleBottom, ph.Bounds.Y+ph.Bounds.Height)
		} else if ph.Bounds.Y < zone.FooterTop {
			zone.FooterTop = ph.Bounds.Y
		}
	}
	if zone.TitleBottom > zone.FooterTop {
		zone.TitleBottom = zone.FooterTop
	}
}

// cornerArtMaxSharePct is the largest share of the slide a picture may cover
// and still be a logo or badge the content zone steps around; a larger one is
// a backdrop or a side panel, which other rules handle.
const cornerArtMaxSharePct = 12

// reserveGridCornerArt keeps the content zone clear of a logo or badge the
// layout or master draws over it (go-slide-creator-qoirm: a university mark
// over the bottom-right of a drawn exhibit). Side panels are carved by
// reserveGridSideDecor; this handles the small picture that sits in the zone's
// corner: the zone gives up whichever edge strip costs it the least area.
func reserveGridCornerArt(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if g.Zone == nil || g.Zone.SlideWidth <= 0 || g.Zone.SlideHeight <= 0 {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slide.LayoutID
	}
	layout := template.FindLayout(layouts, id)
	if layout == nil || slide.FullFrame {
		return g
	}
	z := *g.Zone
	gap := int64(GridChromeGapPt * types.EMUPerPoint)
	changed := false
	art := append(append([]types.DecorRegion{}, layout.PictureRegions...), layout.ArtRegions...)
	for _, r := range art {
		if carveCornerArt(&z, r, gap) {
			changed = true
		}
	}
	if !changed || z.RightEdge-z.LeftMargin <= 0 || z.FooterTop-z.TitleBottom <= 0 {
		return g
	}
	g.Zone = &z
	if g.OverrideBounds != nil {
		b := *g.OverrideBounds
		if b.X+b.CX > z.RightEdge && b.X < z.RightEdge {
			b.CX = z.RightEdge - b.X
		}
		if b.Y+b.CY > z.FooterTop && b.Y < z.FooterTop {
			b.CY = z.FooterTop - b.Y
		}
		g.OverrideBounds = &b
	}
	return g
}

// carveCornerArt trims zone z by the cheaper edge strip when the small picture
// r overlaps it; it reports whether the zone changed.
func carveCornerArt(z *shapegrid.ContentZone, r types.DecorRegion, gap int64) bool {
	if r.Width <= 0 || r.Height <= 0 || r.Width*r.Height*100 > z.SlideWidth*z.SlideHeight*cornerArtMaxSharePct {
		return false
	}
	ox := min(z.RightEdge, r.X+r.Width) - max(z.LeftMargin, r.X)
	oy := min(z.FooterTop, r.Y+r.Height) - max(z.TitleBottom, r.Y)
	if ox <= 0 || oy <= 0 {
		return false
	}
	w, h := z.RightEdge-z.LeftMargin, z.FooterTop-z.TitleBottom
	rightCost, bottomCost := int64(-1), int64(-1)
	if r.X >= z.LeftMargin+w/2 {
		rightCost = (z.RightEdge - r.X + gap) * h
	}
	if r.Y >= z.TitleBottom+h/2 {
		bottomCost = (z.FooterTop - r.Y + gap) * w
	}
	switch {
	case rightCost >= 0 && (bottomCost < 0 || rightCost <= bottomCost):
		z.RightEdge = r.X - gap
		z.SideDecor = true
	case bottomCost >= 0:
		z.FooterTop = r.Y - gap
	default:
		return false
	}
	return true
}

// reserveSideTitleColumn starts the content zone of a layout whose title stands
// in a left rail where the template's body column starts (the chrome frame's
// content edge, which also clears the master's rail art), not at the title
// column's right edge: a grid there sat 4pt from the headline and under the rail
// band the master paints on every layout that shows it, and its text began left
// of the takeaway and source bands (go-slide-creator-40rym).
func reserveSideTitleColumn(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if g.Zone == nil || slide.FullFrame {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	layout := slideinfer.FindLayoutByID(layouts, id)
	if layout == nil || slideinfer.IsBlankCanvasLayout(id, layouts) {
		return g
	}
	if _, edge, ok := template.LayoutTitle(layout, g.Zone.SlideWidth, g.Zone.SlideHeight); !ok || edge != template.TitleEdgeLeft {
		return g
	}
	left := SlideChromeFrame(slide, id, layouts, g.Zone.SlideWidth, g.Zone.SlideHeight).Content.X
	if left <= g.Zone.LeftMargin || left >= g.Zone.RightEdge {
		return g
	}
	zone := *g.Zone
	zone.LeftMargin = left
	g.Zone = &zone
	if g.OverrideBounds != nil {
		b := *g.OverrideBounds
		if b.X < left && b.X+b.CX > left {
			b.CX -= left - b.X
			b.X = left
			g.OverrideBounds = &b
		}
	}
	return g
}

// reserveGridSideDecor applies the same master/layout side-art exclusion as
// placeholder content. Explicit bounds are subsequently clamped to this zone
// by resolveShapeGrid, while virtual-layout defaults need clipping here too.
func reserveGridSideDecor(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) GridGeometry {
	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slide.LayoutID
	}
	layout := template.FindLayout(layouts, id)
	if slide.FullFrame {
		layout = template.WithoutArtCarve(layout)
	}
	ref := template.ChromeReferenceLayout(layouts)
	frame := template.ResolveChromeFrame(layout, ref, slideWidth, slideHeight, false, false)
	bareLayout, bareRef := layout, ref
	if layout != nil {
		copy := *layout
		copy.DecorRegions = nil
		bareLayout = &copy
	}
	if ref != nil {
		copy := *ref
		copy.DecorRegions = nil
		bareRef = &copy
	}
	bare := template.ResolveChromeFrame(bareLayout, bareRef, slideWidth, slideHeight, false, false)
	if frame.Content.X == bare.Content.X && frame.Content.CX == bare.Content.CX && !zoneOnEdgeArt(*g.Zone, layout, frame.Content) {
		return g
	}
	g.Zone.SideDecor = true
	left, right := frame.Content.X, frame.Content.X+frame.Content.CX
	if left > g.Zone.LeftMargin {
		g.Zone.LeftMargin = left
	}
	if right < g.Zone.RightEdge {
		g.Zone.RightEdge = right
	}
	if g.OverrideBounds != nil {
		b := *g.OverrideBounds
		if b.X < g.Zone.LeftMargin && b.X+b.CX > g.Zone.LeftMargin {
			b.CX -= g.Zone.LeftMargin - b.X
			b.X = g.Zone.LeftMargin
		}
		if limit := g.Zone.RightEdge; b.X+b.CX > limit && b.X < limit {
			b.CX = limit - b.X
		}
		if b.CX > 0 {
			g.OverrideBounds = &b
		}
	}
	return g
}

// zoneOnEdgeArt reports a content zone that starts (or ends) on artwork
// standing along that side of the slide, while the chrome frame clears it: a
// thin edge stripe the frame's own margin already stands past narrows no frame,
// so the side-art comparison above saw no difference, yet a zone read off a
// side title reached the page edge and drew the exhibit over the stripe, left
// of its own takeaway and source (go-slide-creator-shunc).
func zoneOnEdgeArt(z shapegrid.ContentZone, layout *types.LayoutMetadata, content template.ChromeRect) bool {
	if layout == nil || content.CX <= 0 {
		return false
	}
	for _, d := range layout.DecorRegions {
		overlap := min(z.FooterTop, d.Y+d.Height) - max(z.TitleBottom, d.Y)
		if d.Width <= 0 || d.Width*5 >= z.SlideWidth*2 || overlap*2 < z.FooterTop-z.TitleBottom {
			continue
		}
		end := d.X + d.Width
		if d.X <= z.LeftMargin && end > z.LeftMargin && content.X >= end {
			return true
		}
		if d.X < z.RightEdge && end >= z.RightEdge && content.X+content.CX <= d.X {
			return true
		}
	}
	return false
}

// ReserveTakeawayBand pulls the content zone's FooterTop above the takeaway /
// source band stack when the slide carries a takeaway headline or source note,
// so full-area patterns (e.g. kpi-Nup) leave a clear gap instead of extending
// their cards down into the band (go-slide-creator-rdtn). The band stack is the
// layout-derived chrome frame (template.ResolveChromeFrame): body column
// x-range, stacked above the layout's footer placeholders — the same frame the
// generator emits the takeaway/source shapes into. Returns g unchanged when
// there is no takeaway/source, no zone, the band does not fit the layout (the
// band is skipped at render and preflight reports chrome_band_no_fit), or the
// footer chrome already sits above the band. When the zone carries virtual
// override bounds, their bottom edge is clamped to leave the standard gap
// above the band. This runs inside the shared geometry contract so generation,
// preflight, fit-report, and preview all reserve the band identically.
func ReserveTakeawayBand(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if (slide.Takeaway == "" && slide.Source == "") || g.Zone == nil {
		return g
	}
	frame := SlideChromeFrame(slide, g.LayoutID, layouts, g.Zone.SlideWidth, g.Zone.SlideHeight)
	if !frame.Fits {
		return g
	}
	bandTop := frame.Content.Bottom()
	// A takeaway beside the exhibit takes the right of the content column:
	// the grid stops at the exhibit's edge (go-slide-creator-7m8fu).
	besideEdge := int64(0)
	if frame.TakeawayBeside {
		if edge := frame.Content.X + frame.Content.CX; edge < g.Zone.RightEdge {
			besideEdge = edge
		}
	}
	adjusted := *g.Zone
	// A band under the zone: a block the fit pass leaves short hangs from the top.
	adjusted.TakeawayBelow = !frame.TakeawayBeside
	if g.Zone.FooterTop <= bandTop && besideEdge == 0 {
		g.Zone = &adjusted
		return g
	}
	adjusted.FooterTop = min(adjusted.FooterTop, bandTop)
	if besideEdge > 0 {
		adjusted.RightEdge = besideEdge
	}
	g.Zone = &adjusted

	if g.OverrideBounds != nil {
		maxBottom := bandTop - int64(GridChromeGapPt*types.EMUPerPoint)
		b := *g.OverrideBounds
		if b.Y+b.CY > maxBottom {
			b.CY = maxBottom - b.Y
			if b.CY < 0 {
				b.CY = 0
			}
			g.OverrideBounds = &b
		}
		if besideEdge > 0 && b.X < besideEdge && b.X+b.CX > besideEdge {
			b.CX = besideEdge - b.X
			g.OverrideBounds = &b
		}
	}
	return g
}

// reserveTitleEdgeGridZone keeps grid content clear of a title that is not a
// band across the top (go-slide-creator-73zsf): a bottom-band title lowers
// the footer line to the title's top edge, a side-column title narrows the
// zone horizontally to the side of it. A top-band title is already covered by
// TitleBottom.
func reserveTitleEdgeGridZone(layout *types.LayoutMetadata, zone *shapegrid.ContentZone) {
	title, edge, ok := template.LayoutTitle(layout, zone.SlideWidth, zone.SlideHeight)
	if !ok || edge == template.TitleEdgeTop {
		return
	}
	gap := zone.SlideHeight * 70 / 10000
	switch edge {
	case template.TitleEdgeBottom:
		zone.FooterTop = min(zone.FooterTop, title.Y)
	case template.TitleEdgeLeft:
		if l := title.X + title.Width + gap; l > zone.LeftMargin && l < zone.RightEdge {
			zone.LeftMargin = l
		}
	case template.TitleEdgeRight:
		if r := title.X - gap; r < zone.RightEdge && r > zone.LeftMargin {
			zone.RightEdge = r
		}
	}
}

// ResolveGridBounds computes the absolute grid bounds for a jsonschema.ShapeGridInput
// using the precedence shared by generation and preflight:
//
//	explicit input.Bounds (clamped to zone) > overrideBounds > zone default > generic default
//
// With overrideBounds == nil and zone == nil this reduces to the legacy
// "explicit bounds or DefaultBounds" behavior, so callers that have no layout
// geometry get identical results to before.
func ResolveGridBounds(input *jsonschema.ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64) pptx.RectEmu {
	switch {
	case input.Bounds != nil:
		if input.BoundsRelativeToContentArea {
			contentBounds := ContentRelativeBoundsBase(overrideBounds, zone, slideWidth, slideHeight)
			b := BoundsFromRectPercentages(contentBounds, input.Bounds)
			var anchorY int64
			if zone != nil {
				anchorY = zone.BodyTop
			}
			return AlignRelativeBounds(b, contentBounds, input, anchorY, zone != nil)
		}
		bounds := shapegrid.BoundsFromPercentages(input.Bounds.X, input.Bounds.Y, input.Bounds.Width, input.Bounds.Height, slideWidth, slideHeight)
		// Image-only grids may intentionally cover the slide chrome (for example
		// a complete slide exported as SVG). Other grids retain chrome protection.
		if zone != nil && !ImageOnlyGrid(input) {
			bounds = shapegrid.ClampBoundsToZone(bounds, *zone)
			if zone.SideDecor {
				if bounds.X < zone.LeftMargin {
					bounds.CX -= zone.LeftMargin - bounds.X
					bounds.X = zone.LeftMargin
				}
				if bounds.X+bounds.CX > zone.RightEdge {
					bounds.CX = zone.RightEdge - bounds.X
				}
				if bounds.CX < 0 {
					bounds.CX = 0
				}
			}
		}
		return bounds
	case overrideBounds != nil:
		return *overrideBounds
	case zone != nil:
		return shapegrid.DefaultBoundsFromZone(*zone, 9.0)
	default:
		return shapegrid.DefaultBounds(slideWidth, slideHeight)
	}
}

// ResolveGridGeometry resolves the ContentZone and any bounds override for a
// shape_grid slide using the SAME priority rules as generation:
//
//   - A concrete true Blank layout uses its title-free canvas rect.
//   - Other blank / virtual slides go through ResolveVirtualLayout, which
//     selects a base layout and supplies override bounds.
//   - Slides bound to a concrete layout take their zone from THAT layout's
//     placeholders (ContentZoneFromLayout), falling back to the virtual zone
//     for chrome protection when the concrete layout has no usable geometry.
//
// Returns the zero value when no layouts are available (the grid then falls
// back to generic default bounds, matching resolveShapeGrid). This mirrors the
// switch previously inlined in json_mode.go so generation and preflight cannot
// drift.
func ResolveGridGeometry(slide deckinput.SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) GridGeometry {
	var g GridGeometry
	if len(layouts) == 0 {
		return g
	}
	slide.LayoutID = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	switch {
	case slideinfer.IsBlankCanvasLayout(slide.LayoutID, layouts) && slideinfer.FindLayoutByID(layouts, slide.LayoutID) != nil:
		g.Zone = ContentZoneFromLayout(slideinfer.FindLayoutByID(layouts, slide.LayoutID), slideWidth, slideHeight)
		g.LayoutID = slide.LayoutID
	case NeedsVirtualLayout(slide):
		if vl := ResolveVirtualLayout(layouts, slideWidth, slideHeight); vl != nil {
			g.Zone = vl.Zone
			b := vl.Bounds
			g.OverrideBounds = &b
			g.LayoutID = vl.LayoutID
			g.VirtualUsed = true
		}
	default:
		g.Zone = ContentZoneFromLayout(slideinfer.FindLayoutByID(layouts, slide.LayoutID), slideWidth, slideHeight)
		if g.Zone == nil {
			// Concrete layout had no usable title/body/footer geometry — fall
			// back to the virtual zone for chrome protection.
			if vl := ResolveVirtualLayout(layouts, slideWidth, slideHeight); vl != nil {
				g.Zone = vl.Zone
			}
		}
	}
	g = applyTemplateGrid(g, layouts, slideWidth)
	g = ReserveMeasuredTitle(g, slide, layouts)
	g = reserveBodyAnchor(g, slide, layouts)
	g = reserveBodySize(g, slide, layouts)
	g = reserveCanvas(g, slide, layouts)
	g = ReserveTakeawayBand(g, slide, layouts)
	g = reserveCanvasHeadline(g, slide, layouts, slideWidth, slideHeight)
	g = reserveGridSideDecor(g, slide, layouts, slideWidth, slideHeight)
	g = reserveSideTitleColumn(g, slide, layouts)
	g = reserveGridCornerArt(g, slide, layouts)
	return ReserveLead(reserveTitleTextEdge(g, slide, layouts), slide, layouts)
}

// ResolveVirtualLayout selects a base layout for shape_grid slides and computes
// grid bounds from the layout's placeholder metadata.
//
// Selection priority:
//  1. Canonical Blank layout with a title placeholder
//  2. Canonical Blank+Title layout (synthesized)
//  3. Any layout with a body/content placeholder (bounds = body placeholder)
//
// Selection is driven by the canonical layout type assigned during template
// parsing (types.CanonicalLayoutType), so generation and preflight share one
// source of truth instead of matching ad-hoc classification tags.
//
// Returns nil if no suitable layout is found.
func ResolveVirtualLayout(layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *virtualLayoutResult {
	// Priority 1 & 2: find blank or blank-title layout with title placeholder
	var blankLayout, blankTitleLayout *types.LayoutMetadata
	onPrimary := types.DeckPrimaryTest(layouts)
	for i := range layouts {
		switch template.EffectiveCanonicalType(&layouts[i]) {
		case types.CanonicalLayoutBlankTitle:
			// The plainest canvas wins; among equals the last one, as before.
			if betterBaseLayout(&layouts[i], blankTitleLayout, onPrimary, slideWidth, slideHeight) {
				blankTitleLayout = &layouts[i]
			}
		case types.CanonicalLayoutBlank:
			// Check if it has a title placeholder
			for _, ph := range layouts[i].Placeholders {
				if ph.Type == types.PlaceholderTitle {
					if betterBaseLayout(&layouts[i], blankLayout, onPrimary, slideWidth, slideHeight) {
						blankLayout = &layouts[i]
					}
					break
				}
			}
		}
	}

	// Try blank with title first, then blank-title
	if chosen := PickBlankLayout(blankLayout, blankTitleLayout, slideWidth, slideHeight); chosen != nil {
		return chosen
	}

	// Priority 3: any layout with a body/content placeholder. Always derive a
	// ContentZone from that layout's title/footer placeholders so downstream
	// clamping (ClampBoundsToZone / DefaultBoundsFromZone) protects title and
	// footer chrome. Without a Zone here, callers fall back to generic
	// full-slide DefaultBounds and content overlaps the title/footer
	// (go-slide-creator-ihmo).
	for i := range layouts {
		content, ok := FirstBodyOrContentBounds(&layouts[i])
		if !ok {
			continue
		}
		zone := fallbackContentZone(&layouts[i], content, slideWidth, slideHeight)
		return &virtualLayoutResult{
			LayoutID: layouts[i].ID,
			Bounds:   content,
			Zone:     &zone,
		}
	}

	return nil
}

// LayoutTitleAbove reports whether layout's title is a band across the top (or
// the layout has none): the position a drawn composition is laid out under. A
// left or right rail title, or a bottom band, is not. Slide dimensions of 0
// fall back to the default 16:9 slide.
func LayoutTitleAbove(layout *types.LayoutMetadata, slideWidth, slideHeight int64) bool {
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	_, edge, ok := template.LayoutTitle(layout, slideWidth, slideHeight)
	return !ok || edge == template.TitleEdgeTop
}

// betterBaseLayout reports whether cand replaces cur as the base layout: a
// top title first, then a plainer canvas wins; among equally plain ones the
// template's primary master wins over a companion master (a dark one's Title Only must not take over
// the page of a light deck's blank slides), and otherwise the later layout
// does, as before.
func betterBaseLayout(cand, cur *types.LayoutMetadata, onPrimary func(types.LayoutMetadata) bool, slideWidth, slideHeight int64) bool {
	if cur == nil {
		return true
	}
	// A title across the top beats a side-rail title when it keeps most of the
	// area (go-slide-creator-40rym).
	if ca, ba := LayoutTitleAbove(cand, slideWidth, slideHeight), LayoutTitleAbove(cur, slideWidth, slideHeight); ca != ba {
		return ca
	}
	cu, bu := cand.CanvasUnfitness(), cur.CanvasUnfitness()
	if cu != bu {
		return cu < bu
	}
	return onPrimary(*cand) || !onPrimary(*cur)
}

// SlideChromeFrame resolves the layout-derived chrome frame (takeaway/source
// band stack) for a slide. layoutID is the geometry's resolved layout (the
// virtual base layout when no explicit layout_id was given); the slide's own
// layout_id wins when it names a known layout.
func SlideChromeFrame(slide deckinput.SlideInput, layoutID string, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) template.ChromeFrame {
	layout := slideinfer.FindLayoutByID(layouts, slide.LayoutID)
	if layout == nil {
		layout = slideinfer.FindLayoutByID(layouts, layoutID)
	}
	if slide.FullFrame {
		layout = template.WithoutArtCarve(layout)
	}
	return template.ResolveChromeFrameForPlacedTakeaway(layout, template.ChromeReferenceLayout(layouts), slideWidth, slideHeight, slide.Takeaway, slide.TakeawayPlacement, slide.Source != "")
}

// SubGridInsetEMU is the inset applied to nested sub-grid bounds so the
// nested grid does not visually butt up against the parent cell edges. Keeps
// nested patterns visually distinct from neighbouring siblings.
const SubGridInsetEMU int64 = 50800 // 4pt = 4 * 12700

// titleEdgeHorizontal returns the symmetric left/right content edges around a
// title placeholder: a band title (top or bottom) and a left column keep the
// title's left edge and mirror it; a right-side column mirrors its right edge.
func titleEdgeHorizontal(layout *types.LayoutMetadata, title types.BoundingBox, edge template.TitleEdge, sw int64) (left, right int64) {
	if edge == template.TitleEdgeRight {
		left = max(sw-(title.X+title.Width), 0)
		return left, min(max(title.X, left), sw)
	}
	left = title.X
	right = template.LayoutTitleColumnRight(layout, left, title.X+title.Width, sw)
	return left, right
}

// HostsCompositionCanvas reports whether an explicitly chosen layout can carry
// a pattern, compose or shape_grid even though its tags (title-slide, closing,
// section-header) say it is a page of another kind. That holds for a layout
// with no body, content, image, chart or table placeholder, which is a title
// band over artwork or no placeholder at all, when the free area its zone
// leaves is a real canvas: at least 40% of the slide high and 60% wide
// (go-slide-creator-a4kcs, go-slide-creator-pjtvk).
func HostsCompositionCanvas(layout *types.LayoutMetadata, slideWidth, slideHeight int64) bool {
	if layout == nil {
		return false
	}
	for _, ph := range layout.Placeholders {
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderImage,
			types.PlaceholderChart, types.PlaceholderTable, types.PlaceholderSubtitle:
			return false
		}
	}
	zone := ContentZoneFromLayout(layout, slideWidth, slideHeight)
	if zone == nil || zone.SlideHeight <= 0 || zone.SlideWidth <= 0 {
		return false
	}
	roomy := (zone.FooterTop-zone.TitleBottom)*100 >= zone.SlideHeight*40 &&
		(zone.RightEdge-zone.LeftMargin)*100 >= zone.SlideWidth*60
	return roomy && !layoutArtInZone(layout, zone)
}

// artCrossTolerance is the overlap, on both axes, under which artwork only
// touches the canvas: 0.05in.
const artCrossTolerance int64 = 45720

// layoutArtInZone reports artwork the layout or its master draws inside the
// canvas zone: a picture, a picture-filled shape or a filled panel (one that is
// not the page's own background), or a busy picture background. A pattern
// drawn there lands on it, so such a layout is no free canvas
// (go-slide-creator-wqlq5).
func layoutArtInZone(layout *types.LayoutMetadata, zone *shapegrid.ContentZone) bool {
	if layout.BusyBackground {
		return true
	}
	regions := make([]types.DecorRegion, 0, len(layout.PictureRegions)+len(layout.ArtRegions)+len(layout.DecorRegions))
	regions = append(regions, layout.PictureRegions...)
	regions = append(regions, layout.ArtRegions...)
	for _, d := range layout.DecorRegions {
		// A panel over a third of the slide is the page's own background.
		if d.Width*d.Height*3 <= zone.SlideWidth*zone.SlideHeight {
			regions = append(regions, d)
		}
	}
	for _, a := range regions {
		ox := min(a.X+a.Width, zone.RightEdge) - max(a.X, zone.LeftMargin)
		oy := min(a.Y+a.Height, zone.FooterTop) - max(a.Y, zone.TitleBottom)
		if ox > artCrossTolerance && oy > artCrossTolerance {
			return true
		}
	}
	return false
}

// TitleOnlyContentZone derives a ContentZone for a concrete layout that has a
// title placeholder but no body/content placeholder. The horizontal extent uses
// symmetric margins around the title; FooterTop comes from the first
// utility/footer placeholder, falling back to the minimum bottom margin. Returns
// nil when the layout has no title placeholder.
func TitleOnlyContentZone(layout *types.LayoutMetadata, slideWidth, slideHeight int64) *shapegrid.ContentZone {
	sw := slideWidth
	if sw <= 0 {
		sw = shapegrid.DefaultSlideWidthEMU
	}
	sh := slideHeight
	if sh <= 0 {
		sh = shapegrid.DefaultSlideHeightEMU
	}

	var title *pptx.RectEmu
	footerTop, _ := GridFooterTop(layout, sh)
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type == types.PlaceholderTitle && title == nil {
			title = &pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
		}
	}
	if title == nil {
		return nil
	}

	tBox := types.BoundingBox{X: title.X, Y: title.Y, Width: title.CX, Height: title.CY}
	tEdge := template.LayoutTitleEdge(layout, tBox, sw, sh)
	leftEdge, rightEdge := titleEdgeHorizontal(layout, tBox, tEdge, sw)
	if tEdge == template.TitleEdgeTop {
		leftEdge, rightEdge = template.WidenTitleSpan(layout, leftEdge, rightEdge)
	}
	titleBottom := title.Y + title.CY
	if tEdge != template.TitleEdgeTop {
		// A bottom or side title is not a band above the content.
		titleBottom = sh * 290 / 10000
	}
	zone := &shapegrid.ContentZone{
		TitleBottom: titleBottom,
		FooterTop:   footerTop,
		LeftMargin:  leftEdge,
		RightEdge:   rightEdge,
		SlideWidth:  sw,
		SlideHeight: sh,
	}
	reserveTitleEdgeGridZone(layout, zone)
	reserveDisclosureGridZone(layout, zone)
	zone.TitleBottom, zone.FooterTop = template.ClearTiledBands(layout, zone.TitleBottom, zone.FooterTop, sw, sh)
	return zone
}

// virtualLayoutResult holds the result of virtual layout resolution.
type virtualLayoutResult struct {
	LayoutID string                 // Selected base layout ID
	Bounds   pptx.RectEmu           // Computed grid bounds from placeholder metadata
	Zone     *shapegrid.ContentZone // Template-derived safe content area (nil if unavailable)
}

// applyTemplateGrid applies the template grid's margin and gutter to the
// resolved zone (and to virtual override bounds).
func applyTemplateGrid(g GridGeometry, layouts []types.LayoutMetadata, slideWidth int64) GridGeometry {
	grid := types.TemplateGridOf(layouts)
	if grid == nil || g.Zone == nil {
		return g
	}
	zone := *g.Zone
	zone.GutterPt = grid.GutterPt
	if w := templateGridWidth(zone, slideWidth); grid.MarginPct > 0 && w > 0 {
		margin := shapegrid.PctToEMU(grid.MarginPct, w)
		zone.LeftMargin = max(zone.LeftMargin, margin)
		zone.RightEdge = min(zone.RightEdge, w-margin)
		if g.OverrideBounds != nil {
			b := *g.OverrideBounds
			if b.X < zone.LeftMargin {
				b.CX -= zone.LeftMargin - b.X
				b.X = zone.LeftMargin
			}
			if b.X+b.CX > zone.RightEdge {
				b.CX = zone.RightEdge - b.X
			}
			b.CX = max(b.CX, 0)
			g.OverrideBounds = &b
		}
	}
	g.Zone = &zone
	return g
}

func templateGridWidth(zone shapegrid.ContentZone, slideWidth int64) int64 {
	if zone.SlideWidth > 0 {
		return zone.SlideWidth
	}
	return slideWidth
}

// bodyAnchorTitleTolerance is how far (EMU, ~2pt) two layouts' title boxes may
// differ and still count as the same title band.
const bodyAnchorTitleTolerance = 25400

// BodyAnchorTop returns the top of the native body content the layout's
// slides line up with: the layout's own body / content placeholder, else the
// template's reference one-content layout's when both layouts draw the same
// title box (blank-title / title-only pattern layouts).
func BodyAnchorTop(layout *types.LayoutMetadata, title *types.PlaceholderInfo, layouts []types.LayoutMetadata) (int64, bool) {
	if content, ok := FirstBodyOrContentBounds(layout); ok {
		return content.Y, true
	}
	ref := template.ChromeReferenceLayout(layouts)
	if ref == nil || ref.ID == layout.ID {
		return 0, false
	}
	refTitle := LayoutTitlePlaceholder(ref)
	if refTitle == nil {
		return 0, false
	}
	absDiff := func(a, b int64) int64 {
		if a > b {
			return a - b
		}
		return b - a
	}
	if absDiff(refTitle.Bounds.Y, title.Bounds.Y) > bodyAnchorTitleTolerance ||
		absDiff(refTitle.Bounds.Height, title.Bounds.Height) > bodyAnchorTitleTolerance {
		return 0, false
	}
	content, ok := FirstBodyOrContentBounds(ref)
	if !ok {
		return 0, false
	}
	return content.Y, true
}

// BodyStartTop is where full-area grids start (ContentZone.ContentTop): the
// body line anchor, but never below GridChromeGapPt under the title box — the
// zone every pattern's schema maxima are sized and pinned for
// (TestSchemaMaximaStayReadable). Where a template's body placeholder sits
// further below its title box (p-style ~11pt, designer templates up to
// ~28pt), starting there would shrink that zone and push
// dense content under the readable floor, so those templates start full-area
// grids at the title-box line and only content-sized blocks hang from the
// body line. A measured short title (ReserveMeasuredTitle) lifts only the
// zone's limit, never this start line, so pattern slides no longer start
// hard under a one-line title while native body text starts lower.
func BodyStartTop(titleBottom int64, title *types.PlaceholderInfo, anchor int64) int64 {
	base := title.Bounds.Y + title.Bounds.Height
	if titleBottom > base {
		base = titleBottom
	}
	return min(anchor, base+int64(GridChromeGapPt*types.EMUPerPoint))
}

// heavyWeightFamily reports whether a family name itself names a weight above
// regular ("Segoe UI Semibold", "Arial Black"). Such weights ship as separate
// fonts; when one is substituted by a regular face, the bold face is the
// closer width proxy.
func heavyWeightFamily(name string) bool {
	n := strings.ToLower(name)
	for _, w := range []string{"semibold", "semi bold", "demibold", "bold", "black", "heavy"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

func isExecSummarySlide(slide deckinput.SlideInput) bool {
	return slide.Pattern != nil && slide.Pattern.Name == "exec-summary" || slide.ShapeGrid != nil && slide.ShapeGrid.Source == "pattern:exec-summary"
}

// LayoutTitlePlaceholder returns the layout's first title placeholder.
func LayoutTitlePlaceholder(layout *types.LayoutMetadata) *types.PlaceholderInfo {
	for i := range layout.Placeholders {
		if layout.Placeholders[i].Type == types.PlaceholderTitle {
			return &layout.Placeholders[i]
		}
	}
	return nil
}

// MeasuredTitleBottom estimates the Y (EMU) where a top-anchored title's text
// ends, plus the part of the title gap (titleGapPt) the zone's own gap does not cover. ok is false when the text cannot be
// measured (no font cache), in which case the caller keeps the box edge.
func MeasuredTitleBottom(title *types.PlaceholderInfo, text string, titleGapPt float64) (int64, bool) {
	if title.TextCaps {
		text = strings.ToUpper(text)
	}
	lineSpacing := tokens.LineHeight
	if title.LineSpacingPct > 0 {
		lineSpacing = tokens.LineHeight * float64(title.LineSpacingPct) / 100.0
	}
	bold, width := title.TextBold, title.Bounds.Width
	if textfit.FontSubstituted(title.FontFamily) {
		// The template's title face is not available to the measurer, and the
		// renderer's substitute is unknown too (a designer template's "Segoe UI
		// Semibold" measures as regular Arial here but wraps "quarters" onto a
		// second line in LibreOffice). The reservation errs toward the extra
		// line: a heavy-weight family measures bold, and every substituted
		// face gets a width margin (go-slide-creator-b7qqg.13).
		bold = bold || heavyWeightFamily(title.FontFamily)
		width = width * int64(100-textfit.StandInMarginPct(title.FontFamily)) / 100
	}
	h, err := textfit.MeasureHeight(textfit.Params{
		WidthEMU:    width,
		HeightEMU:   title.Bounds.Height,
		FontSizeHPt: title.FontSize,
		FontName:    title.FontFamily,
		Paragraphs:  []string{text},
		LineSpacing: lineSpacing,
		// A wrapped mixed-case title is written at the wrapped-title leading
		// floor when the template's is tighter (go-slide-creator-vxnfu).
		WrappedLineSpacing: generator.WrappedTitleLineSpacing(title.TextCaps),
		// A bold, tracked title (a corporate template: b="1", spc="300", all caps)
		// wraps well before the regular untracked face says it does
		// (go-slide-creator-b7qqg.13).
		Bold:            bold,
		LetterSpacingPt: float64(title.CharSpacingHPt) / 100.0,
	})
	if err != nil || h <= 0 {
		return 0, false
	}
	// The zone's bounds add GridChromeGapPt below TitleBottom; reserve the
	// rest of the title gap (the template grid's title_gap_pt, default
	// types.DefaultGridTitleGapPt) here.
	safety := int64(max(titleGapPt-GridChromeGapPt, 0) * types.EMUPerPoint)
	return title.Bounds.Y + h + safety, true
}

// reserveBodyAnchor records where the template starts native body content
// (go-slide-creator-e17xy).
//
// The zone's top edge comes from the title (its box, or its measured text —
// ReserveMeasuredTitle), so a short pattern on p-style started hard under a
// one-line title while the native bullets of the next slide started at the
// body placeholder, ~70pt lower. Consulting decks hang every slide's content
// from one line. The layout's body / content placeholder top — or, for a
// title-only layout that draws the same title box as the template's
// reference one-content layout, that layout's — is recorded as BodyTop: a
// content-sized block ("auto" / "top") starts there whenever its slack
// allows. Full-area grids start there too (ContentTop) as far as
// BodyStartTop allows, so dense patterns keep the height they are sized for.
func reserveBodyAnchor(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	// A conclusion list hangs directly below its measured title text. Keeping
	// the native bullet anchor would restore the tall title box's empty band.
	if isExecSummarySlide(slide) {
		if g.Zone != nil {
			// Record the actual reclaimed body line for generic balance checks.
			// It is already the grid's top edge, so this does not move content.
			zone := *g.Zone
			zone.BodyTop = ContentRelativeBoundsBase(g.OverrideBounds, g.Zone, 0, 0).Y
			g.Zone = &zone
		}
		return g
	}

	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	layout := slideinfer.FindLayoutByID(layouts, id)
	if layout == nil || slideinfer.IsBlankCanvasLayout(id, layouts) {
		return g
	}
	title := LayoutTitlePlaceholder(layout)
	if title == nil {
		return g
	}
	anchor, ok := BodyAnchorTop(layout, title, layouts)
	if !ok {
		return g
	}
	gap := int64(GridChromeGapPt * types.EMUPerPoint)
	if anchor >= g.Zone.FooterTop-gap {
		return g
	}
	zone := *g.Zone
	zone.BodyTop = anchor
	if top := BodyStartTop(zone.TitleBottom, title, anchor); top > zone.TitleBottom+gap {
		zone.ContentTop = top
		if g.OverrideBounds != nil && g.OverrideBounds.Y < top {
			b := *g.OverrideBounds
			b.CY -= top - b.Y
			b.Y = top
			if b.CY < 0 {
				b.CY = 0
			}
			g.OverrideBounds = &b
		}
	}
	g.Zone = &zone
	return g
}

// reserveCanvas records the solid background of the slide's layout
// (ContentZone.CanvasHex) for the exhibit colour choices that must read
// against it (go-slide-creator-3ga7n).
func reserveCanvas(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	layout := slideinfer.FindLayoutByID(layouts, id)
	// A busy layout's content sits on a panel in the page colour: that is the
	// canvas the exhibit inks resolve against (go-slide-creator-hnp68).
	if hex := scrimCanvasHex(g, slide, id, layout, layouts); hex != "" {
		zone := *g.Zone
		zone.CanvasHex = hex
		zone.CanvasBands = nil
		g.Zone = &zone
		return g
	}
	if layout != nil && layout.BackgroundUnknown && len(layout.BackgroundBands) > 0 {
		zone := *g.Zone
		zone.CanvasBands = layout.BackgroundBands
		g.Zone = &zone
		return g
	}
	if layout == nil || layout.BackgroundUnknown || layout.BackgroundHex == "" {
		return g
	}
	zone := *g.Zone
	zone.CanvasHex = layout.BackgroundHex
	g.Zone = &zone
	return g
}

// reserveBodySize records the size the template sets body text at
// (ContentZone.BodyPt): the first body / content placeholder of the slide's
// layout that declares one, else the template's reference one-content layout's
// (title-only and blank-title pattern layouts carry no body placeholder). The
// growth ceilings read it (go-slide-creator-jbugk).
func reserveBodySize(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	pt := LayoutBodyPt(slideinfer.FindLayoutByID(layouts, id))
	if pt == 0 {
		pt = LayoutBodyPt(template.ChromeReferenceLayout(layouts))
	}
	if pt == 0 {
		return g
	}
	zone := *g.Zone
	zone.BodyPt = pt
	g.Zone = &zone
	return g
}

// LayoutBodyPt is the declared size, in points, of the first body or content
// placeholder of layout, or 0 when the layout has none or sets no size.
func LayoutBodyPt(layout *types.LayoutMetadata) float64 {
	if layout == nil {
		return 0
	}
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) && ph.FontSize > 0 {
			return float64(ph.FontSize) / 100
		}
	}
	return 0
}

// ReserveMeasuredTitle pulls the content zone's TitleBottom up from the title
// placeholder's bottom edge to the bottom of the title's measured text when the
// title is top-anchored (go-slide-creator-pymy7).
//
// Templates such as p-style draw a tall, top-anchored title box (~100pt) that
// a one-line 28pt title fills only at the top; reserving the whole box left a
// dead band between the title and every pattern / shape_grid. The rule is
// template-agnostic: it reads the layout's resolved title anchor, font size,
// line spacing and caps, and it never moves content above the text. Centre and
// bottom anchored titles, slides without title text, and zones whose title edge
// came from something other than the title box (a canvas headline, a
// disclosure reservation) keep their geometry. Virtual override bounds that
// start just below the old edge move up by the same amount.
func ReserveMeasuredTitle(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	layout := slideinfer.FindLayoutByID(layouts, id)
	if layout == nil {
		return g
	}
	var title *types.PlaceholderInfo
	for i := range layout.Placeholders {
		if layout.Placeholders[i].Type == types.PlaceholderTitle {
			title = &layout.Placeholders[i]
			break
		}
	}
	if title == nil || title.Anchor != "t" || title.FontSize <= 0 {
		return g
	}
	boxBottom := title.Bounds.Y + title.Bounds.Height
	if g.Zone.TitleBottom != boxBottom {
		return g
	}
	_, text := slideinfer.ExtractTitleText(slide)
	if text == "" {
		return g
	}
	textBottom, ok := MeasuredTitleBottom(title, text, types.TemplateGridOf(layouts).TitleGapPtOrDefault())
	if !ok || textBottom >= boxBottom {
		return g
	}

	zone := *g.Zone
	zone.TitleBottom = textBottom
	g.Zone = &zone

	if g.OverrideBounds != nil {
		gap := int64(GridChromeGapPt * types.EMUPerPoint)
		b := *g.OverrideBounds
		if b.Y >= boxBottom && b.Y <= boxBottom+2*gap {
			delta := boxBottom - textBottom
			b.Y -= delta
			b.CY += delta
			g.OverrideBounds = &b
		}
	}
	return g
}

// reserveTitleTextEdge records where the slide title's text starts — the
// title placeholder X plus its left inset — so unfilled first-column grid
// text can start on the same line (go-slide-creator-svrpx). When side artwork
// moved the content column right, the generator shifts the title with it
// (go-slide-creator-oa0ru), so the edge follows the column.
func reserveTitleTextEdge(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	layout := slideinfer.FindLayoutByID(layouts, id)
	if layout == nil || slideinfer.IsBlankCanvasLayout(id, layouts) {
		return g
	}
	title := LayoutTitlePlaceholder(layout)
	// Anchor is only resolved (with the inset beside it) for titles parsed
	// from a real template.
	if title == nil || title.Anchor == "" {
		return g
	}
	x := title.Bounds.X
	if g.Zone.SideDecor && g.Zone.LeftMargin > x {
		x = g.Zone.LeftMargin
	}
	// A title in a side rail is no text line to align to: the grid's text
	// follows the body column it starts (go-slide-creator-40rym).
	if _, edge, ok := template.LayoutTitle(layout, g.Zone.SlideWidth, g.Zone.SlideHeight); ok && edge != template.TitleEdgeTop && edge != template.TitleEdgeBottom {
		x = g.Zone.LeftMargin
	}
	zone := *g.Zone
	zone.TextLeft = x + title.TextInsetLeftEMU
	g.Zone = &zone
	return g
}

// scrimCanvasHex is the page colour of the scrim panel a slide on a busy layout
// gets behind its content (template.ResolveContentScrim), "" when it gets none:
// the layout is plain, the slide sets a background of its own, or the content
// frame carves to a rectangle the art leaves free.
func scrimCanvasHex(g GridGeometry, slide deckinput.SlideInput, id string, layout *types.LayoutMetadata, layouts []types.LayoutMetadata) string {
	if layout == nil || !layout.BusyBackground || slide.Background != nil {
		return ""
	}
	frame := SlideChromeFrame(slide, id, layouts, g.Zone.SlideWidth, g.Zone.SlideHeight)
	scrim, ok := template.ResolveContentScrim(layout, frame, g.Zone.SlideWidth, g.Zone.SlideHeight)
	if !ok || !scrim.Body {
		return ""
	}
	return scrim.Hex
}
