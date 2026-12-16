package generator

import (
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A short table in a tall cell used to hang from the cell top at 12pt and
// leave the rest of the cell empty (go-slide-creator-ik7hh). The grow plan
// spends that spare height the way a person would: first on type, one step
// at a time while no cell gains a wrapped line, then on row pitch, then on
// the placement of the block. It is opt-in through TableRenderConfig.GrowMaxFont
// so only tables whose caller owns the cell (a grid table under a type scale,
// a table in a template's table placeholder) take part.
const (
	// tableGrowBelowFill is the fill of the cell under which a table grows.
	tableGrowBelowFill = 0.9
	// tableGrowTypeFill is the largest share of the cell a type step may take.
	tableGrowTypeFill = 0.95
	// tableGrowTargetFill is the fill the row pitch grows towards.
	tableGrowTargetFill = 0.95
	// tableGrowPitchFill is the fill the row pitch grows towards for a table
	// that opts in with TableSpec.GrowRowPitch (a responsibility matrix).
	tableGrowPitchFill = 0.9
	// tableGrowMaxRowScale caps the row-pitch growth.
	tableGrowMaxRowScale = 2.4
	// tableGrowPlaceholderRowScale is the cap for a table in a template's own
	// placeholder, which owns its whole cell: a few rows fill most of it
	// instead of leaving half the body empty (go-slide-creator-bc3xs).
	tableGrowPlaceholderRowScale = 2.6
	// tableGrowPitchMaxRowScale is the cap for a table that opts in with
	// TableSpec.GrowRowPitch: a four-row matrix with nine roles holds its type
	// at the header's width and spends the rest of the frame on pitch
	// (go-slide-creator-bi7mi).
	tableGrowPitchMaxRowScale = 1.9
	// tableGrowTopShare is the share of the spare height left above a grown
	// table: the optical centre, a little above the middle.
	tableGrowTopShare = 0.45
	// tableGrowWordSlack is the margin a grown step keeps over the measured
	// width of a column's longest word (tableWordsFitColumns).
	tableGrowWordSlack = 1.2
)

// tableGrowSteps are the body sizes (hundredths of a point) a table may grow to.
var tableGrowSteps = []int{1400, 1600, 1800, 2000, 2200, 2400}

// TableGrowCeiling is the largest body size (hundredths of a point) a grid
// table grows to under a grid type scale: 14pt for "comfortable", 16pt for
// "presentation", 0 (no growth) for "compact" or no scale.
func TableGrowCeiling(typeScale string) int {
	return tokens.TableGrowCeilingHPt(typeScale, 0)
}

// TableGrowCeilingFor is TableGrowCeiling raised to the template's own body
// size (bodyPt points, 0 when unknown): a table in a template whose body text
// is 20pt grows to 20pt, not 14pt (go-slide-creator-jbugk).
func TableGrowCeilingFor(typeScale string, bodyPt float64) int {
	return tokens.TableGrowCeilingHPt(typeScale, bodyPt)
}

// tableGrowth is the result of the grow plan: the font and row plan to draw
// with and the offset of the block from the cell top.
type tableGrowth struct {
	fontSize int
	colWidth []int64
	plan     tableRowPlan
	offsetY  int64
}

// planTableGrowth returns the grown plan for a table that fills less than
// tableGrowBelowFill of its cell, or false when the table keeps its plan. It
// reads config.DefaultSize as the current size and never mutates config.
func planTableGrowth(table *types.TableSpec, config TableRenderConfig, colWidths []int64, base tableRowPlan) (tableGrowth, bool) {
	height := config.Bounds.Height
	belowFill, target, maxScale := tableGrowBelowFill, tableGrowTargetFill, tableGrowMaxRowScale
	if config.growFromTop {
		maxScale = tableGrowPlaceholderRowScale
	}
	if table.GrowRowPitch {
		belowFill, target, maxScale = tableGrowPitchFill, tableGrowPitchFill, tableGrowPitchMaxRowScale
	}
	if (config.GrowMaxFont <= config.DefaultSize && !table.GrowRowPitch) || height <= 0 || base.HiddenRows > 0 ||
		float64(base.TotalHeight) >= belowFill*float64(height) {
		return tableGrowth{}, false
	}
	best := tableGrowth{fontSize: config.DefaultSize, colWidth: colWidths, plan: base}
	for _, size := range tableGrowSteps {
		if size <= config.DefaultSize || size > config.GrowMaxFont || (table.MaxFontSize > 0 && size > table.MaxFontSize) {
			continue
		}
		trial := config
		trial.DefaultSize = size
		widths, deficit := tableSpecColumnWidths(table, config.Bounds.Width, size, config.DefaultFont)
		widths, fits := tableWordsFitColumns(table, widths, size, config.DefaultFont)
		if !fits {
			break
		}
		plan := planTableRows(table, widths, trial)
		if deficit || plan.HiddenRows > 0 || float64(plan.TotalHeight) > tableGrowTypeFill*float64(height) ||
			!tableGrowKeepsLines(base, plan, config.DefaultSize, size) {
			break
		}
		best = tableGrowth{fontSize: size, colWidth: widths, plan: plan}
	}
	best.plan = growTableRowPitch(best.plan, height, target, maxScale)
	if !config.growFromTop {
		best.offsetY = int64(tableGrowTopShare * float64(max(height-best.plan.TotalHeight, 0)))
	}
	if best.fontSize == config.DefaultSize && best.plan.TotalHeight == base.TotalHeight {
		return tableGrowth{}, false
	}
	return best, true
}

// tableWordsFitColumns returns the column widths a grown step draws with: the
// longest word of every column (header included) must set on one line, with
// the slack tableGrowWordSlack gives the measure (Wave 20,
// go-slide-creator-1hdn1). A column short of it takes width from the columns
// with the most to spare; false when the table has not the width, or the
// author pinned the widths. Text that cannot be measured is let through.
func tableWordsFitColumns(table *types.TableSpec, widths []int64, size int, font string) ([]int64, bool) {
	_, minimum, _, ok := measureTableColumns(len(table.Headers), table.Headers, table.Rows, size, tableMeasureFont([]string{font}))
	if !ok {
		return widths, true
	}
	need := make([]int64, len(widths))
	var short, spare int64
	for i := range widths {
		if i < len(minimum) {
			need[i] = int64(float64(minimum[i]) * tableGrowWordSlack)
		}
		if need[i] > widths[i] {
			short += need[i] - widths[i]
		} else {
			spare += widths[i] - need[i]
		}
	}
	if short == 0 {
		return widths, true
	}
	if short > spare || types.ResolveTableColumnWidths(table.ColumnWidths, len(table.Headers), 1<<30) != nil {
		return nil, false
	}
	out := make([]int64, len(widths))
	var given int64
	widest := 0
	for i, w := range widths {
		if need[i] > w {
			out[i] = need[i]
			continue
		}
		cut := short * (w - need[i]) / spare
		out[i] = w - cut
		given += cut
		if w-need[i] > widths[widest]-need[widest] {
			widest = i
		}
	}
	out[widest] -= short - given
	return out, true
}

// tableGrowKeepsLines reports whether a table drawn at size has the lines it
// had at the base size: a row stays one line if it was one, and a wrapped row
// gains no line. Row heights are compared because they are measured from the
// wrapped text.
func tableGrowKeepsLines(base, grown tableRowPlan, baseSize, size int) bool {
	scale := float64(size) / float64(baseSize)
	// Wave 20 (go-slide-creator-1hdn1): type grows into the room it was given. A
	// body row may take one more line at the larger size (tableGrowTypeFill
	// already bounds the table to its cell); a header keeps its lines.
	extraLine := float64(size) / 100 * 12700 * 1.2
	fits := func(was, now int64, headerSize bool) bool {
		floor := contentRowHeight(size)
		if headerSize {
			floor = contentRowHeight(size * engineDefaultHeaderFontSize / engineDefaultRowFontSize)
			return float64(now) <= max(float64(floor), float64(was)*scale*1.03)
		}
		return float64(now) <= max(float64(floor), float64(was)*scale*1.03+extraLine)
	}
	if !fits(base.HeaderHeight, grown.HeaderHeight, true) || len(base.RowHeights) != len(grown.RowHeights) {
		return false
	}
	for i := range base.RowHeights {
		if !fits(base.RowHeights[i], grown.RowHeights[i], false) {
			return false
		}
	}
	return true
}

// growTableRowPitch scales every row of plan towards target (a share) of
// the cell, at most maxScale times. The text sits mid-row, so a taller
// row only adds air around it.
func growTableRowPitch(plan tableRowPlan, height int64, target, maxScale float64) tableRowPlan {
	if plan.TotalHeight <= 0 {
		return plan
	}
	scale := min(maxScale, target*float64(height)/float64(plan.TotalHeight))
	if scale <= 1 {
		return plan
	}
	out := plan
	out.HeaderHeight = int64(float64(plan.HeaderHeight) * scale)
	out.GroupHeight = int64(float64(plan.GroupHeight) * scale)
	out.RowHeights = make([]int64, len(plan.RowHeights))
	total := out.HeaderHeight
	for i, h := range plan.RowHeights {
		out.RowHeights[i] = int64(float64(h) * scale)
		total += out.RowHeights[i]
	}
	out.TotalHeight = total
	out.RowPitchEMU = int64(float64(plan.RowPitchEMU) * scale)
	return out
}

func firstOr(v []int, def int) int {
	if len(v) > 0 {
		return v[0]
	}
	return def
}

// placeholderTableGrowCeiling is the size a table in a template's table or body
// placeholder may grow to: the text size the placeholder sets or inherits
// (hundredths of a point; layout, then the master's body style, level 1), the
// same size the body-text policy starts from, held to the 14-20pt table steps.
// An unknown size (0) is the 14pt floor. Under a deck type scale it is at least
// the ceiling a drawn grid takes (TableGrowCeilingFor), so a table in a
// placeholder reaches the type of the same table drawn
// (go-slide-creator-5del1, go-slide-creator-k9xyl).
func placeholderTableGrowCeiling(placeholderSize int, typeScale string) int {
	size := min(max(placeholderSize, tableGrowSteps[0]), tableGrowSteps[len(tableGrowSteps)-1])
	return max(size, TableGrowCeilingFor(typeScale, float64(placeholderSize)/100))
}

// placeholderTextSizeHPt is the text size of a content placeholder: its own
// declared size, else the size its layout's master gives body text (0 when
// neither declares one).
func (ctx *singlePassContext) placeholderTextSizeHPt(shape *shapeXML, layoutID string) int {
	if size := extractFontSizeFromShape(shape); size > 0 {
		return size
	}
	if st, ok := ctx.inheritedBodyStyle(layoutID); ok {
		return st.SizeHPt
	}
	return 0
}
