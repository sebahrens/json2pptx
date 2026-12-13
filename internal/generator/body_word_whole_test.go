package generator

import (
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

func wordShape(word string, cx, cy int64, bodyInner string, layoutGeom string) *shapeXML {
	sh := &shapeXML{
		ShapeProperties: shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: cx, CY: cy}}},
		TextBody: &textBodyXML{
			BodyProperties: &bodyPropertiesXML{Inner: bodyInner},
			Paragraphs: []paragraphXML{{Runs: []runXML{{
				Text:          word,
				RunProperties: &runPropertiesXML{Lang: "en-US", FontSize: "2000"},
			}}}},
		},
	}
	if layoutGeom != "" {
		sh.layoutFrame = &layoutFrame{GeometryXML: layoutGeom}
	}
	return sh
}

func firstRunHPt(t *testing.T, sh *shapeXML) int {
	t.Helper()
	sz, err := strconv.Atoi(sh.TextBody.Paragraphs[0].Runs[0].RunProperties.FontSize)
	if err != nil {
		t.Fatalf("run size: %v", err)
	}
	return sz
}

// A body or label placeholder never breaks a word inside: the size comes down
// until the widest word fits one line (a tab label "Trac / k", go-slide-creator-9fgdk).
func TestBodyPlaceholderKeepsWordWhole(t *testing.T) {
	const word = "Cancellations"
	for name, inner := range map[string]string{"normAutofit": "<a:normAutofit/>", "pinned noAutofit": "<a:noAutofit/>"} {
		t.Run(name, func(t *testing.T) {
			sh := wordShape(word, 1500000, 600000, inner, "")
			applySmartAutofitWithOptions(sh)
			sz := firstRunHPt(t, sh)
			need, ok := pptx.WordLineNeedEMU(word, "Calibri", float64(sz)/100, false, 0)
			if !ok {
				t.Skip("no measurement font")
			}
			if need > 1500000-2*91440 {
				t.Errorf("%s needs %d EMU at %d hpt, the line holds %d", word, need, sz, 1500000-2*91440)
			}
			if sz >= 2000 {
				t.Errorf("size stayed %d, the word does not fit at the layout size", sz)
			}
		})
	}
}

// A shape the layout draws as an ellipse holds its text in the inscribed
// rectangle, so the same word needs a smaller size there.
func TestBodyPlaceholderWordFitsPresetTextRect(t *testing.T) {
	const word = "Cancellations"
	plain := wordShape(word, 1920240, 1920240, "<a:normAutofit/>", "")
	round := wordShape(word, 1920240, 1920240, "<a:normAutofit/>", `<a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom>`)
	applySmartAutofitWithOptions(plain)
	applySmartAutofitWithOptions(round)
	if firstRunHPt(t, round) >= firstRunHPt(t, plain) {
		t.Errorf("a word in a circle is set at %d hpt, no smaller than %d in the square box: it would break inside", firstRunHPt(t, round), firstRunHPt(t, plain))
	}
}

// A word that cannot fit even at the autofit floor is reported, not broken in
// silence.
func TestBodyPlaceholderWordBeyondFloorIsReported(t *testing.T) {
	sh := wordShape("Internationalisationsstrategieentwicklung", 900000, 600000, "<a:normAutofit/>", "")
	var findings []patterns.FitFinding
	applySmartAutofitWithOptions(sh, withFindingsCollector(&findings, "/slides/1/content/body"))
	for _, f := range findings {
		if f.Code == patterns.ErrCodePlaceholderOverflow && f.Path == "/slides/1/content/body" {
			return
		}
	}
	t.Errorf("no placeholder_overflow for an unbreakable word wider than its box: %+v", findings)
}

// A title-balancing margin that would squeeze the line below the widest word
// is refused ("Frontlin / e crew", go-slide-creator-9fgdk).
func TestBalanceMarginKeepsWordsWhole(t *testing.T) {
	sh := wordShape("Frontline crew", 4114799, 2852737, "<a:normAutofit/>", "")
	params := buildTextfitParams(sh, 4114799, 2852737, []string{"Frontline crew"}, &autofitConfig{})
	if !marginKeepsWordsWhole(sh, params, 6000, 0, &autofitConfig{}) {
		t.Skip("word does not fit even unconstrained")
	}
	if marginKeepsWordsWhole(sh, params, 6000, 1424220, &autofitConfig{}) {
		t.Error("a 1.56in margin on a 4.5in title at 60pt leaves less than the word needs")
	}
}
