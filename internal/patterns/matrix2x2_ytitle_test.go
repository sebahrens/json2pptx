package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The y-axis title sits on one line of its bar with clear length on both
// sides, down to the low, wide-faced content areas of the designer templates
// (go-slide-creator-qjsw6).
func TestMatrixYTitleSitsOnOneLine(t *testing.T) {
	v := &Matrix2x2Values{XAxisLabel: "Delivery effort", YAxisLabel: "Impact on settlement risk", XLow: "Low effort", XHigh: "High effort", YLow: "Low impact", YHigh: "High impact"}
	for _, font := range []string{"Calibri", "Arial", "Poppins", "Inter"} {
		for _, hPt := range []int64{316, 345, 420} {
			ctx := ExpandContext{Theme: types.ThemeInfo{BodyFont: font}, LayoutBounds: LayoutBounds{Width: 620 * types.EMUPerPoint, Height: hPt * types.EMUPerPoint}}
			b := layoutMatrix2x2Bars(ctx, v, scaleSubheadPt, false)
			w, err := textfit.MeasureStyledLineWidth(v.YAxisLabel, font, b.titlePt, true)
			if err != nil {
				t.Fatal(err)
			}
			titleW := float64(w) / types.EMUPerPoint
			titleLen := float64(hPt) - 2*(b.yEndPt+pentagonTabPointPt)
			if titleW+2*matrix2x2BarInsetPt+2*matrix2x2TitleAirPt > titleLen {
				t.Errorf("%s %dpt: title %.0fpt at %gpt does not sit on one line of %.0fpt", font, hPt, titleW, b.titlePt, titleLen)
			}
			text := matrix2x2BarText(v.YAxisLabel, b.titlePt, true, "lt1", "ctr", "vert270", 0)
			if !writtenFitsAt(ctx.themeFonts(), text, b.yThickPt, titleLen) {
				t.Errorf("%s %dpt: the writer shrinks the title", font, hPt)
			}
			if b.titlePt < 12 {
				t.Errorf("%s %dpt: title %gpt under the floor", font, hPt, b.titlePt)
			}
		}
	}
}

// The ends of both y-bar sides take the same length, so the two quadrant rows
// stay equal while the bar runs to the foot of the x bar.
func TestMatrixYBarRunsToTheFootOfTheXBar(t *testing.T) {
	p, _ := Default().Get("matrix-2x2")
	var v Matrix2x2Values
	raw, _ := json.Marshal(p.(Exemplar).ExemplarValues())
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	grid := mustExpand(t, p, ExpandContext{LayoutBounds: LayoutBounds{Width: 620 * types.EMUPerPoint, Height: 340 * types.EMUPerPoint}}, &v, nil)
	low := grid.Rows[len(grid.Rows)-3].Cells[0]
	if low.RowSpan != 3 {
		t.Fatalf("low end spans %d rows, want the corner beside the gap and the x bar", low.RowSpan)
	}
}
