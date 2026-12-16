package svggen

import (
	"fmt"
	"math"
)

// DataRow is one line of figures printed under the category axis, aligned
// with the categories: a margin %, a headcount, the n of a survey
// (go-slide-creator-a9jid). Values are text, one per category.
type DataRow struct {
	Label  string
	Values []string
}

// dataRowGap separates the axis labels from the first data row.
const dataRowGap = 6.0

// dataRowPitch is the vertical pitch of the data rows.
func dataRowPitch(style *StyleGuide) float64 {
	return style.Typography.SizeSmall * 1.5
}

// dataRowsHeight is the bottom margin the rows add.
func dataRowsHeight(b *SVGBuilder, rows []DataRow) float64 {
	if len(rows) == 0 {
		return 0
	}
	return dataRowGap + dataRowPitch(b.StyleGuide())*float64(len(rows))
}

// dataRowsLeftMargin is the left margin the row labels need beside the plot,
// capped at a fifth of the canvas.
func dataRowsLeftMargin(b *SVGBuilder, rows []DataRow, width float64) float64 {
	b.Push()
	defer b.Pop()
	b.SetFontSize(b.StyleGuide().Typography.SizeSmall)
	widest := 0.0
	for _, r := range rows {
		if w, _ := b.MeasureText(r.Label); w > widest {
			widest = w
		}
	}
	if widest == 0 {
		return 0
	}
	return math.Min(widest+14, width*0.2)
}

// extractDataRows reads data.data_rows: [{label, values: [...]}]. A value may
// be a string or a number; null is a blank cell.
func extractDataRows(data map[string]any, categories int) ([]DataRow, error) {
	raw, ok := toAnySlice(data["data_rows"])
	if !ok {
		return nil, nil
	}
	rows := make([]DataRow, 0, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		row := DataRow{}
		opt(m, "label", &row.Label)
		vals, _ := toAnySlice(m["values"])
		if categories > 0 && len(vals) != categories {
			return nil, &ValidationError{
				Field:   fmt.Sprintf("data.data_rows[%d].values", i),
				Code:    ErrCodeConstraint,
				Message: fmt.Sprintf("a data row needs one value per category (%d categories, %d values)", categories, len(vals)),
			}
		}
		for _, v := range vals {
			switch n := v.(type) {
			case nil:
				row.Values = append(row.Values, "")
			case string:
				row.Values = append(row.Values, n)
			case float64:
				row.Values = append(row.Values, fmt.Sprintf("%g", n))
			default:
				row.Values = append(row.Values, fmt.Sprint(n))
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// drawDataRows prints the rows under the axis labels. top is the y where the
// axis labels end; the row label is right-aligned in the left margin.
func drawDataRows(b *SVGBuilder, rows []DataRow, plotArea Rect, xScale *CategoricalScale, top float64) {
	if len(rows) == 0 {
		return
	}
	style := b.StyleGuide()
	size := style.Typography.SizeSmall
	pitch := dataRowPitch(style)
	cats := xScale.Categories()
	b.Push()
	b.SetFontSize(size).SetFontWeight(style.Typography.WeightNormal)
	for ri, row := range rows {
		y := top + dataRowGap + pitch*float64(ri) + size
		b.SetTextColor(style.Palette.TextSecondary)
		if row.Label != "" {
			label := b.TruncateToWidth(row.Label, math.Max(plotArea.X-6, 20))
			b.DrawText(label, plotArea.X-8, y, TextAlignRight, TextBaselineAlphabetic)
		}
		b.SetTextColor(style.Palette.TextPrimary)
		for i, v := range row.Values {
			if v == "" || i >= len(cats) {
				continue
			}
			b.DrawText(v, plotArea.X+xScale.Scale(cats[i]), y, TextAlignCenter, TextBaselineAlphabetic)
		}
	}
	b.Pop()
}

// axisLabelsBottom is the lowest edge of the text drawn since textStart that
// lies below the plot: where the category labels end.
func axisLabelsBottom(b *SVGBuilder, textStart int, plotBottom float64) float64 {
	bottom := plotBottom
	for _, tb := range b.textBoxes[textStart:] {
		if tb.rect.Y >= plotBottom-1 {
			bottom = math.Max(bottom, tb.rect.Y+tb.rect.H)
		}
	}
	return bottom
}
