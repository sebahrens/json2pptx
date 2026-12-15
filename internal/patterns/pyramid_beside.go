package patterns

import (
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Per-tier descriptions beside the tiers (go-slide-creator-8hraj).
//
// A tier written "Label: description" carries the label inside its trapezoid.
// The narrow upper tiers cannot hold a description at a readable size, so the
// pyramid used to refuse the slide (TEXT_BELOW_READABLE_MIN) and the author cut
// the descriptions. When any tier's whole text does not fit inside its tier at
// the body floor, the pyramid keeps every label inside and sets each
// description in a column to the right, on the tier's own row.
const (
	// pyramidBesideWidthPct is the share of the width the tiers take when the
	// descriptions stand beside them; pyramidBesideGapPct separates the two.
	pyramidBesideWidthPct = 50.0
	pyramidBesideGapPct   = 2.0
	// pyramidLabelMaxRunes is the longest label the "Label: description"
	// form splits: a longer lead-in is a sentence, not a label.
	pyramidLabelMaxRunes = 48
	// pyramidDescriptionPt is the size of a description set beside its tier.
	pyramidDescriptionPt = scaleSubheadPt
	// pyramidBesideFill is the share of its row a tier's whole text may take
	// at the body floor before it moves beside: the writer shrinks a label that
	// fills more, under the slanted sides.
	pyramidBesideFill = 0.8
	// pyramidInsideMinPt is the size the whole text of a tier must set at
	// inside its tier: a step above the 12pt floor, for the writer's slack.
	pyramidInsideMinPt = scaleBodyPt + 1
)

// pyramidSplitTier splits "Label: description" at its first colon. ok is false
// when the tier has no description or its lead-in is too long to be a label.
func pyramidSplitTier(tier string) (label, description string, ok bool) {
	i := strings.Index(tier, ": ")
	if i <= 0 {
		return tier, "", false
	}
	label, description = strings.TrimSpace(tier[:i]), strings.TrimSpace(tier[i+2:])
	if description == "" || runeLen(label) > pyramidLabelMaxRunes {
		return tier, "", false
	}
	if r := []rune(description); unicode.IsLower(r[0]) {
		description = string(unicode.ToUpper(r[0])) + string(r[1:])
	}
	return label, description, true
}

// pyramidDescriptionsBeside reports whether the tiers carry descriptions that
// do not all fit inside their trapezoids at the body floor, and so stand
// beside them. It is false when no tier has a description, and when the full
// text of every tier sets inside its own width.
func pyramidDescriptionsBeside(ctx ExpandContext, tiers []string, cols []float64) bool {
	found := false
	for _, t := range tiers {
		if _, _, ok := pyramidSplitTier(t); ok {
			found = true
		}
	}
	if !found {
		return false
	}
	w, h := expandContentSize(ctx)
	n := len(tiers)
	if w <= 0 || h <= 0 || n <= 1 {
		return false
	}
	areaW := float64(w) / types.EMUPerPoint
	rowH := (float64(h)/types.EMUPerPoint - ctx.Gap(pyramidRowGapPt)*float64(n-1)) / float64(n)
	for i, tier := range tiers {
		span := cols[n-1] + 2*float64(i)*cols[0]
		textW := areaW * (span - 2*cols[0]) / 100 * pyramidTierWidthShare
		if textW <= 0 {
			return true
		}
		if sizedTextHeightPt(ctx.Theme.BodyFont, textW-2*defaultShapeInsetLRPt, textParagraph{text: tier, size: pyramidInsideMinPt, bold: true}) > rowH*pyramidBesideFill {
			return true
		}
	}
	return false
}

// pyramidBesideColumns is the column plan of a pyramid with its descriptions
// beside it: the 2n-1 tier columns scaled into the left share, a gap column and
// the description column.
func pyramidBesideColumns(n int, top float64) []float64 {
	cols := pyramidColumnsFor(n, top)
	for i := range cols {
		cols[i] *= pyramidBesideWidthPct / 100
	}
	return append(cols, pyramidBesideGapPct, 100-pyramidBesideWidthPct-pyramidBesideGapPct)
}

// pyramidBesideCells are the cells that follow a tier on its row: empty
// columns out to the gap, the gap, then the description.
func pyramidBesideCells(tierIdx, n int, description, ink string) []*jsonschema.GridCellInput {
	var cells []*jsonschema.GridCellInput
	for k := 0; k < n-1-tierIdx+1; k++ {
		cells = append(cells, &jsonschema.GridCellInput{})
	}
	cells = append(cells, &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
		Geometry: "rect",
		Text:     simpleText(description, pyramidDescriptionPt, false, ink, "left", "ctr"),
	}})
	return cells
}
