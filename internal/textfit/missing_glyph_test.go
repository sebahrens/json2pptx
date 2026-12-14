package textfit

import (
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/fontcache"
	"github.com/tdewolff/canvas"
)

// A CJK ideograph is a full em in the font a viewer substitutes, but the
// measuring face shapes it as .notdef (~0.75em). LineWidthMM must estimate the
// glyphs the face lacks (go-slide-creator-lu4x4).
func TestLineWidthMMEstimatesCJKAndEmojiAtOneEm(t *testing.T) {
	face := newFace(fontcache.Get("Arial", ""), 12, canvas.FontRegular)
	for _, tc := range []struct {
		name string
		s    string
		runs int
	}{
		{"cjk", "季度收入增长百分之十四", 11},
		{"emoji", "🚀🎯📈📊💡🔥", 6},
	} {
		want := float64(tc.runs) * 12 * ptToMM
		got := LineWidthMM(face, tc.s)
		if math.Abs(got-want) > 0.05*want {
			t.Errorf("%s: LineWidthMM = %.2f mm, want about %.2f mm (1em per glyph)", tc.name, got, want)
		}
	}
	// Mixed text: covered runes keep their shaped width.
	latin := LineWidthMM(face, "Revenue ")
	mixed := LineWidthMM(face, "Revenue 季度")
	if d := mixed - latin; math.Abs(d-2*12*ptToMM) > 0.5 {
		t.Errorf("mixed text added %.2f mm for two ideographs, want %.2f", d, 2*12*ptToMM)
	}
}

func TestMeasureLineWidthCJKTitleIsWiderThanNotdef(t *testing.T) {
	s := "季度收入增长百分之十四"
	w, err := MeasureLineWidth(s, "Arial", 12)
	if err != nil {
		t.Skip(err)
	}
	wantEMU := float64(11) * 12 * 12700
	if float64(w) < 0.95*wantEMU {
		t.Errorf("MeasureLineWidth = %d EMU, want >= %.0f (1em per ideograph)", w, 0.95*wantEMU)
	}
}
