package semantic

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Text-only signature bindings (go-slide-creator-5ncpx).
//
// A title over text placeholders with no picture, chart or table says what it
// holds by how the placeholders sit and how large their type is, with no tag:
// a heading over a text per column is a set of pillars, a figure set far larger
// than the label under it is a KPI.

// minPillars is the fewest columns a heading-over-text layout needs to be read
// as pillars; two columns are a comparison.
const minPillars = 3

// textSignatureBindings derives the kinds a title over text placeholders earns
// from their geometry and type size. A quote has no signature here: the quote
// layouts of the 100-odd local templates all say so in their names (the quote
// tag), and a large body over a small line matched only "Content with Caption"
// and notes pages.
func textSignatureBindings(lm *types.LayoutMetadata, base slides.KindLayout, s implicitShape) []kindBinding {
	if s.image+s.chart+s.table != 0 {
		return nil
	}
	var out []kindBinding
	if pairs := headerPairs(s.bodies); len(pairs) >= minPillars {
		var slots [][2]any
		for i, p := range pairs {
			n := strconv.Itoa(i + 1)
			slots = append(slots, [2]any{"pillar_" + n + ".title", p[0]}, [2]any{"pillar_" + n + ".body", p[1]})
		}
		out = append(out, kindBinding{"pillars", taggedKindLayout(base, slots)})
	}
	if !hasTag(lm, "big-number") {
		// The figures are the page: a layout whose other text boxes (a stat strip
		// above a project overview) would stay empty is not a KPI layout.
		if pairs := signatureKPIPairs(s.bodies); pairs != nil && len(pairs)+1 >= len(s.bodies) {
			l := taggedKindLayout(base, pairs)
			// A column's description body left empty leaves it half empty.
			l.Required = slotsWithSuffix(pairs, ".delta")
			out = append(out, kindBinding{"kpi_snapshot", l})
		}
	}
	return out
}

// signatureKPIPairs reads bodies as a value and a label per figure from their
// geometry and type size alone: the columns of a multi-body stat layout, or
// pairs of a figure set at least minValueRatio larger than the label directly
// under it. nil when they are not that regular.
func signatureKPIPairs(bodies []types.PlaceholderInfo) [][2]any {
	if pairs := geometricKPIPairs(bodies); pairs != nil && figureSized(bodies, pairs) {
		return pairs
	}
	if len(bodies) < 4 || len(bodies)%2 != 0 {
		return nil
	}
	var cells [][2]types.PlaceholderInfo
	for _, col := range columnsOf(bodies) {
		if len(col) != 2 || col[0].FontSize <= 0 || col[1].FontSize <= 0 ||
			float64(col[0].FontSize) < minValueRatio*float64(col[1].FontSize) || col[0].FontSize < minFigureFontSize || col[0].MaxChars > maxFigureChars {
			return nil
		}
		cells = append(cells, [2]types.PlaceholderInfo{col[0], col[1]})
	}
	if len(cells) < 2 || len(cells) > 6 || len(cells)*2 != len(bodies) {
		return nil
	}
	var pairs [][2]any
	for i, c := range cells {
		n := strconv.Itoa(i + 1)
		pairs = append(pairs, [2]any{"kpi_" + n + ".value", c[0]}, [2]any{"kpi_" + n + ".label", c[1]})
	}
	return pairs
}

// minFigureFontSize is the smallest type (1/100 pt) a figure's value is set in:
// a heading over a text per column is set larger than its text too, but not
// large like a number.
const minFigureFontSize = 3600

// figureSized reports whether every value placeholder of the pairs is set in
// figure-size type.
func figureSized(bodies []types.PlaceholderInfo, pairs [][2]any) bool {
	for _, p := range pairs {
		if slot, _ := p[0].(string); strings.HasSuffix(slot, ".value") {
			if ph, _ := p[1].(types.PlaceholderInfo); ph.FontSize < minFigureFontSize {
				return false
			}
		}
	}
	return len(bodies) > 0
}

// maxFigureChars is the largest text capacity a figure's value placeholder has:
// a value is a number and a unit, not a sentence.
const maxFigureChars = 16

// columnsOf groups bodies that share a left edge, each column from the top.
func columnsOf(bodies []types.PlaceholderInfo) [][]types.PlaceholderInfo {
	var cols [][]types.PlaceholderInfo
	for _, b := range sortedByXThenY(bodies) {
		if n := len(cols); n > 0 && absEMU(b.Bounds.X-cols[n-1][0].Bounds.X) <= titleBoxToleranceEMU {
			cols[n-1] = append(cols[n-1], b)
			continue
		}
		cols = append(cols, []types.PlaceholderInfo{b})
	}
	return cols
}

// sortedByXThenY returns the placeholders left to right, each column from the top.
func sortedByXThenY(phs []types.PlaceholderInfo) []types.PlaceholderInfo {
	out := slices.Clone(phs)
	sort.SliceStable(out, func(a, b int) bool {
		if d := out[a].Bounds.X - out[b].Bounds.X; absEMU(d) > titleBoxToleranceEMU {
			return d < 0
		}
		return out[a].Bounds.Y < out[b].Bounds.Y
	})
	return out
}
