package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

func widowInput(title, font string, widthPt int64) (TitleFitInput, textfit.FitResult) {
	in := TitleFitInput{
		Title:     title,
		WidthEMU:  widthPt * 12700,
		HeightEMU: 200 * 12700,
		Style:     template.InheritedTextStyle{SizeHPt: 2800},
		FontName:  font,
	}
	res, _ := MeasureTitleFit(in)
	return in, res
}

// scanWidows returns the titles, built word by word, that wrap with a lone
// last word, split into the ones generation repairs and the ones it leaves.
func scanWidows(t *testing.T, font string, width int64) (balanced, left, clean []string) {
	t.Helper()
	words := strings.Fields("Two onboarding steps feed a six-phase operating loop and the monthly review is the weakest phase of all that we run across every site in the network today")
	for n := 4; n <= len(words); n++ {
		title := strings.Join(words[:n], " ")
		in, res := widowInput(title, font, width)
		widow, fixed, ok := PredictTitleWidow(in, res)
		if !ok {
			t.Fatalf("%q not measurable with %s", title, font)
		}
		switch {
		case widow && fixed:
			balanced = append(balanced, title)
		case widow:
			left = append(left, title)
		default:
			clean = append(clean, title)
		}
	}
	return balanced, left, clean
}

func TestPredictTitleWidowFollowsTheGeneratorBalance(t *testing.T) {
	balanced, left, clean := scanWidows(t, "Arial", 300)
	if len(balanced) == 0 {
		t.Fatalf("no widow the generator repairs among the scanned titles (left=%d clean=%d)", len(left), len(clean))
	}
	if len(clean) == 0 {
		t.Fatal("every scanned title reads as a widow")
	}
	// The prediction must agree with the written title: balanceTitleLines
	// gives the repaired widows a marR and leaves the clean ones alone.
	for _, title := range balanced[:1] {
		in, res := widowInput(title, "Arial", 300)
		params := titleFitParams(in)
		shape := &shapeXML{TextBody: &textBodyXML{Paragraphs: []paragraphXML{{}}}}
		balanceTitleLines(shape, params, res, &autofitConfig{inherited: &template.InheritedTextStyle{Align: "l"}})
		if p := shape.TextBody.Paragraphs[0].Properties; p == nil || p.MarR == nil || *p.MarR <= 0 {
			t.Errorf("%q predicted as repaired but generation wrote no marR", title)
		}
	}
	for _, title := range clean[:1] {
		in, res := widowInput(title, "Arial", 300)
		shape := &shapeXML{TextBody: &textBodyXML{Paragraphs: []paragraphXML{{}}}}
		balanceTitleLines(shape, titleFitParams(in), res, &autofitConfig{inherited: &template.InheritedTextStyle{Align: "l"}})
		if p := shape.TextBody.Paragraphs[0].Properties; p != nil && p.MarR != nil {
			t.Errorf("%q predicted clean but generation wrote a marR", title)
		}
	}
}

func TestPredictTitleWidowIsSilentWithoutOwnMetrics(t *testing.T) {
	in, res := widowInput("Two onboarding steps feed a six-phase operating loop; the monthly review", "Nonexistent Display Face", 300)
	if _, _, ok := PredictTitleWidow(in, res); ok {
		t.Error("a substituted font was judged as if its metrics were the renderer's")
	}
}
