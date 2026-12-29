package svggen

import "testing"

func TestHighlightColorIsTheEmphasis(t *testing.T) {
	want := MustParseColor("#5D4037")
	style := StyleGuideFromSpec(StyleSpec{
		ThemeColors:    []ThemeColorInput{{Name: "accent1", RGB: "#E64A19"}},
		HighlightColor: "#5D4037",
	})
	p := style.Palette
	if got := p.EmphasisOr(p.Accent1); got != want {
		t.Errorf("emphasis = %v, want %v", got, want)
	}
	data := ChartData{Series: []ChartSeries{{Name: "a"}, {Name: "b"}}, SeriesHighlight: []int{1}, SeriesHighlightSet: true}
	if got := seriesHighlightColors(p, []Color{p.Accent1, p.Accent2}, data); got[1] != want {
		t.Errorf("highlighted series = %v, want %v", got[1], want)
	}
	authored := emphasisPalette(p, []Color{p.Accent1})
	if got := authored.EmphasisOr(p.Accent1); got != p.Accent1 {
		t.Errorf("authored colours: emphasis = %v, want accent1", got)
	}
}
