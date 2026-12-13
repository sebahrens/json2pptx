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

// Populated placeholders with their own frame are content for the chrome and
// band checks; titles only when asked for, footer chrome never
// (go-slide-creator-ey0g9, go-slide-creator-x7mws).
func TestPlaceholderTextObstacles(t *testing.T) {
	ph := func(typ, name string, withText bool) string {
		text := ""
		if withText {
			text = `<a:p><a:r><a:t>Words</a:t></a:r></a:p>`
		}
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="` + name + `"/><p:cNvSpPr/><p:nvPr><p:ph type="` + typ + `"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="100" y="200"/><a:ext cx="3000" cy="4000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/>` + text + `</p:txBody></p:sp>`
	}
	slide := []byte(`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>` +
		ph("title", "title", true) + ph("body", "body", true) + ph("body", "empty", false) + ph("sldNum", "num", true) + `</p:spTree></p:cSld></p:sld>`)
	if got := placeholderTextObstacles(slide, false); len(got) != 1 || got[0].name != "body" {
		t.Fatalf("without heads: %+v, want only the populated body", got)
	}
	if got := placeholderTextObstacles(slide, true); len(got) != 2 {
		t.Fatalf("with heads: %+v, want title and body", got)
	}
}
