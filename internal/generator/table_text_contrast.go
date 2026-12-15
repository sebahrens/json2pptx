package generator

import (
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// Authored table text colour (go-slide-creator-afk4r). A table cell's
// text_color is written as given and kept, unlike shape_grid text which the
// contrast pass repairs; but a colour that cannot be read on the cell it sits
// in (white ink on the white page) is the author's to know about. Each cell
// that names a colour is judged against the surface the engine wrote under
// it: its own solid fill, or the page when it is explicitly unfilled. A cell
// whose surface the table style supplies is not judged (the style's fills are
// not in the written XML), and a dark page is left to darkenTableXML, which
// re-inks it.

// tableTextContrastNote is one authored cell colour that fails its surface.
type tableTextContrastNote struct {
	row, col         int
	text, ink, under string
	ratio, need      float64
}

// tableContrastSink collects the notes of one GenerateTableXML call. It is a
// pointer in TableRenderConfig so the cell writers, which take the config by
// value, share it.
type tableContrastSink struct {
	notes []tableTextContrastNote
	// swaps are the style inks the engine replaced because the table style's
	// own text colour cannot be read on the style's own fill
	// (go-slide-creator-0t19l), one per role (header, totals, body).
	swaps []ContrastSwap
}

// tableStyleSwapSource labels the contrast swaps made on a table style's ink.
const tableStyleSwapSource = "table style"

// noteStyleSwap records that a table style's text colour was replaced on its
// fill. It reports once per role however many cells the ink is written for.
func (s *tableContrastSink) noteStyleSwap(role string, from, to, fill svggen.Color) {
	if s == nil {
		return
	}
	for _, sw := range s.swaps {
		if sw.Path == role {
			return
		}
	}
	s.swaps = append(s.swaps, ContrastSwap{
		OriginalColor: from.Hex(), ReplacedColor: to.Hex(), BackgroundColor: fill.Hex(),
		RatioBefore: math.Round(from.ContrastWith(fill)*100) / 100, RatioAfter: math.Round(to.ContrastWith(fill)*100) / 100,
		Path: role,
	})
}

// noteAuthoredCellInk judges the authored ink of one written cell against its
// surface and records a note when it fails.
func (c TableRenderConfig) noteAuthoredCellInk(cell types.TableCell, rowIdx, colIdx int, tcPr string) {
	if c.contrastSink == nil || cell.TextColor == "" || c.Theme == nil || len(c.Theme.Colors) == 0 || c.tableCanvas() != nil {
		return
	}
	colors, colorMap := c.Theme.Colors, c.Theme.ColorMap
	page := resolveSchemeColorMapped("bg1", colorMap, colors)
	surface, surfaceName := "", ""
	if m := darkFillRE.FindStringSubmatch(tcFillHead(tcPr)); m != nil {
		var base string
		if m[1] == "schemeClr" {
			base = resolveSchemeColorMapped(m[2], colorMap, colors)
		} else {
			base = "#" + m[2]
		}
		surface = applyShapeFillModifiers(base, []byte(m[0]), colors, canvasOf(page))
		surfaceName = "its fill " + strings.ToUpper(surface)
	} else if strings.Contains(tcFillHead(tcPr), "<a:noFill/>") {
		surface, surfaceName = page, "the page "+strings.ToUpper(page)
	}
	if surface == "" {
		return
	}
	ink := cell.TextColor
	if pptx.IsSchemeColor(ink) {
		ink = resolveSchemeColorMapped(ink, colorMap, colors)
	} else {
		ink = "#" + strings.TrimPrefix(ink, "#")
	}
	fg, ferr := svggen.ParseColor(ink)
	bg, berr := svggen.ParseColor(surface)
	if ferr != nil || berr != nil {
		return
	}
	need := contrastThresholdFor(float64(c.DefaultSize)/100, cell.Bold)
	ratio := fg.ContrastWith(bg)
	if ratio >= need {
		return
	}
	c.contrastSink.notes = append(c.contrastSink.notes, tableTextContrastNote{
		row: rowIdx, col: colIdx, text: cell.Content, ink: cell.TextColor, under: surfaceName, ratio: ratio, need: need,
	})
}

// tcFillHead is the part of a cell's tcPr that precedes its borders' end: the
// cell fill is written after the border lines.
func tcFillHead(tcPr string) string {
	if i := strings.LastIndex(tcPr, "</a:lnB>"); i >= 0 {
		return tcPr[i:]
	}
	return tcPr
}

// tableTextContrastFindings turns the collected notes into one finding.
func tableTextContrastFindings(sink *tableContrastSink) []patterns.FitFinding {
	if sink == nil || len(sink.notes) == 0 {
		return nil
	}
	n := sink.notes[0]
	msg := fmt.Sprintf("table cell %q is set in text_color %s on %s (%.1f:1, needs %.1f:1); the colour is kept as authored, so the text is hard to read",
		n.text, n.ink, n.under, math.Round(n.ratio*10)/10, n.need)
	if len(sink.notes) > 1 {
		msg += fmt.Sprintf(" — %d cells like this in the table", len(sink.notes))
	}
	cells := make([]map[string]any, 0, len(sink.notes))
	for _, note := range sink.notes {
		cells = append(cells, map[string]any{"row": note.row, "column": note.col, "text_color": note.ink})
	}
	return []patterns.FitFinding{{
		ValidationError: patterns.ValidationError{
			Code:    patterns.ErrCodeTableTextLowContrast,
			Message: msg,
			Fix:     &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"cells": cells}},
		},
		Action: "review",
	}}
}
