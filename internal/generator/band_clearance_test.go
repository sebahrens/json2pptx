package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func TestClearBandRect(t *testing.T) {
	band := pptx.RectEmu{X: 1_000_000, Y: 4_000_000, CX: 8_000_000, CY: 400_000}
	chart := pptx.RectEmu{X: 900_000, Y: 3_000_000, CX: 8_200_000, CY: 2_000_000}

	t.Run("free band is untouched", func(t *testing.T) {
		got, ok := clearBandRect(band, []pptx.RectEmu{{X: 1_000_000, Y: 500_000, CX: 8_000_000, CY: 1_000_000}}, 500_000, 6_000_000)
		if !ok || got != band {
			t.Fatalf("got %+v %v, want the band unchanged", got, ok)
		}
	})
	t.Run("a band over a chart moves to the nearest free strip", func(t *testing.T) {
		got, ok := clearBandRect(band, []pptx.RectEmu{chart}, 500_000, 6_500_000)
		if !ok {
			t.Fatal("a free strip exists above the chart")
		}
		if rectCrossesAny(got, []pptx.RectEmu{chart}) || got.Y < 500_000 || got.CX != band.CX || got.X != band.X {
			t.Fatalf("band %+v still crosses the chart or left its columns", got)
		}
	})
	t.Run("no free strip skips the band", func(t *testing.T) {
		full := pptx.RectEmu{X: 0, Y: 500_000, CX: 12_000_000, CY: 5_900_000}
		if got, ok := clearBandRect(band, []pptx.RectEmu{full}, 500_000, 6_400_000); ok {
			t.Fatalf("got %+v, want no placement over full-height content", got)
		}
	})
	t.Run("content beside the band's columns does not block it", func(t *testing.T) {
		beside := pptx.RectEmu{X: 9_500_000, Y: 3_000_000, CX: 2_000_000, CY: 2_000_000}
		got, ok := clearBandRect(band, []pptx.RectEmu{beside}, 500_000, 6_000_000)
		if !ok || got != band {
			t.Fatalf("got %+v %v, want the band unchanged", got, ok)
		}
	})
}
