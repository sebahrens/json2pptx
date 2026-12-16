package slides

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TitleBox is the title placeholder of an implicit layout: the frame and type
// the render fits the slide's title into. A layout whose title cannot hold the
// slide's title is a miss, like a text that does not fit its slot, so the slide
// falls to the next layout or its drawn form instead of failing at render
// (go-slide-creator-sj7r7). A layout that hides its title has none.
type TitleBox struct {
	Ph types.PlaceholderInfo
	// MaxLines is the most lines the title may take at the size it is written
	// in (the TITLE_TOO_LONG advisory's limit); 0 leaves the line count alone.
	MaxLines int
}

// titleMisfit says why the slide's title does not fit the layout's title
// placeholder, using the measurement validation and render apply: no overflow,
// no fit below the comfort size, and no more lines than MaxLines. It is empty
// when it fits or cannot be measured (the render then decides).
func (b *TitleBox) titleMisfit(title string) string {
	title = strings.TrimSpace(title)
	if b == nil || title == "" {
		return ""
	}
	ph := b.Ph
	in := generator.TitleFitInputForPlaceholder(title, &ph)
	res, err := generator.MeasureTitleFit(in)
	if err != nil {
		return ""
	}
	chars := runeLen(title)
	width := float64(ph.Bounds.Width) / types.EMUPerInch
	if res.Overflow {
		return fmt.Sprintf("the title (%d chars) does not fit the layout's %.1fin wide title placeholder even at its smallest size", chars, width)
	}
	if generator.TitleNeedsShortening(res, ph.FontSize) {
		if fits := generator.MaxTitleCharsAtScale(in, generator.TitleComfortScalePct(ph.FontSize)); fits < chars {
			return fmt.Sprintf("the title (%d chars) only fits the layout's %.1fin wide title placeholder below its comfortable size; it holds about %d", chars, width, fits)
		}
	}
	if b.MaxLines <= 0 {
		return ""
	}
	size := ph.FontSize
	if res.FontScale > 0 && res.FontScale < 100000 {
		size = size * res.FontScale / 100000
	}
	text := title
	if ph.TextCaps {
		text = strings.ToUpper(title)
	}
	if m, err := textfit.MeasureRun(text, ph.FontFamily, float64(size)/100, ph.Bounds.Width, 0); err == nil && m.Lines > b.MaxLines {
		return fmt.Sprintf("the title (%d chars) runs to %d lines in the layout's %.1fin wide title placeholder at %.0fpt; a headline holds %d", chars, m.Lines, width, float64(size)/100, b.MaxLines)
	}
	return ""
}

// titleBreaksWord reports a measured mid-word break: at the size the render
// fits the title to, its longest word is wider than the title frame, so the
// renderer breaks it across lines (go-slide-creator-i2z5m).
func (b *TitleBox) titleBreaksWord(title string) bool {
	title = strings.TrimSpace(title)
	if b == nil || title == "" {
		return false
	}
	ph := b.Ph
	res, err := generator.MeasureTitleFit(generator.TitleFitInputForPlaceholder(title, &ph))
	if err != nil {
		return false
	}
	size := ph.FontSize
	if res.FontScale > 0 && res.FontScale < 100000 {
		size = size * res.FontScale / 100000
	}
	if size <= 0 || ph.Bounds.Width <= 0 {
		return false
	}
	for _, w := range strings.Fields(title) {
		if ph.TextCaps {
			w = strings.ToUpper(w)
		}
		if m, err := textfit.MeasureRun(w, ph.FontFamily, float64(size)/100, ph.Bounds.Width, 0); err == nil && m.Lines > 1 {
			return true
		}
	}
	return false
}

// tableMisfit says why a table of the slide does not fit the frame at the size
// the renderer writes it: the table's own preflight predicts rows it would drop
// (table_rows_truncated) or columns it cannot give their content
// (column_width_deficit) in that frame. It is empty when the table fits
// (go-slide-creator-sj7r7).
func (b SlotBox) tableMisfit(spec *types.TableSpec) string {
	if spec == nil || len(spec.Headers) == 0 {
		return ""
	}
	findings := generator.DetectTablePreflight(generator.TablePreflightInput{
		Headers: spec.Headers, Rows: spec.Rows, HeaderGroups: spec.HeaderGroups, ColumnWidths: spec.ColumnWidths,
		MinimumFontSize: spec.MinimumFontSize,
		Bounds:          types.BoundingBox{Width: b.WidthEMU, Height: b.HeightEMU},
	})
	for _, f := range findings {
		if f.Code == patterns.ErrCodeTableRowsTruncated {
			return "the table would lose rows in the layout's table frame"
		}
	}
	return ""
}
