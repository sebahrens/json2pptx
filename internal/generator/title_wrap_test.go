package generator

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A 50pt template title in an 8.0in x 0.7in box: the shape of the Kent layouts
// whose 72-character headlines blocked a whole deck (go-slide-creator-soiwq).
func oneLineBoxTitle(text string) TitleFitInput {
	return TitleFitInput{
		Title:     text,
		WidthEMU:  7312874,
		HeightEMU: 653005,
		Style:     template.InheritedTextStyle{SizeHPt: 5000, LineSpacingPct: 90},
		FontName:  "Arial",
	}
}

func TestTitleGrowRoomEMU(t *testing.T) {
	const pt = int64(types.EMUPerPoint)
	bottom := int64(1000000)
	if got, want := TitleGrowRoomEMU(bottom, nil), 6*pt; got != want {
		t.Errorf("room with nothing beneath = %d, want 6pt (%d): the 9pt chrome gap less a 3pt reserve", got, want)
	}
	if got, want := TitleGrowRoomEMU(bottom, []int64{bottom + 4*pt}), 1*pt; got != want {
		t.Errorf("room under a placeholder 4pt below = %d, want 1pt (%d)", got, want)
	}
	if got := TitleGrowRoomEMU(bottom, []int64{bottom - 10}); got != 0 {
		t.Errorf("room under a placeholder that starts inside the box = %d, want 0", got)
	}
	if got, want := TitleGrowRoomEMU(bottom, []int64{bottom + 200*pt}), 6*pt; got != want {
		t.Errorf("a distant placeholder must not widen the gap: room = %d, want %d", got, want)
	}
}

// A headline that overran the one-line box used to overflow (an error that
// blocked the deck). It now wraps to two lines at a size above the floor.
func TestLongTitleWrapsInsteadOfOverflowing(t *testing.T) {
	in := oneLineBoxTitle("We propose one enterprise risk framework with named owners, for approval")
	room := TitleGrowRoomEMU(0, nil)
	fit, err := FitContentTitleInput(in, room)
	if err != nil {
		t.Skipf("font cache unavailable: %v", err)
	}
	if fit.Fit.Overflow {
		t.Fatalf("a 72-char title must wrap, not overflow: %+v", fit)
	}
	if !fit.Wrapped {
		t.Error("the title needed the wrap regime and must say so (Wrapped), so TITLE_OVERFLOW is an autofixed info")
	}
	if fit.Lines != 2 {
		t.Errorf("lines = %d, want 2", fit.Lines)
	}
	size := scaleHPt(in.Style.SizeHPt, fit.Fit.FontScale)
	if size < TitleWrapFloorHPt || size >= in.Style.SizeHPt {
		t.Errorf("size = %d, want between the %d floor and the %d template size", size, TitleWrapFloorHPt, in.Style.SizeHPt)
	}
	if fit.GrowEMU < 0 || fit.GrowEMU > room {
		t.Errorf("growth = %d, want within the %d room", fit.GrowEMU, room)
	}
	f := NewWrappedTitleFinding("/slides/1/title", in.Title, fit, "")
	if f.Code != patterns.ErrCodeTitleOverflow || f.Severity() != "info" || f.Fix != nil {
		t.Errorf("autofixed finding = %s severity %s fix %v, want TITLE_OVERFLOW info with no fix", f.Code, f.Severity(), f.Fix)
	}
}

// A title the template's own box holds is left exactly as it was.
func TestComfortableTitleIsUntouched(t *testing.T) {
	fit, err := FitContentTitleInput(oneLineBoxTitle("Four decisions today"), TitleGrowRoomEMU(0, nil))
	if err != nil {
		t.Skipf("font cache unavailable: %v", err)
	}
	if fit.Wrapped || fit.Fit.Overflow || fit.Fit.FontScale != 0 || fit.GrowEMU != 0 {
		t.Errorf("a short title must keep the template size and box: %+v", fit)
	}
}

// Past two lines at the floor the title is reported, as a warning that names a
// shorter title; it is never an error and never recommends another kind.
func TestTitleOverflowingEvenAtTheFloorIsAWarning(t *testing.T) {
	in := oneLineBoxTitle(strings.Repeat("The committee is asked to approve the framework and the taxonomy ", 6))
	fit, err := FitContentTitleInput(in, TitleGrowRoomEMU(0, nil))
	if err != nil {
		t.Skipf("font cache unavailable: %v", err)
	}
	if !fit.Fit.Overflow {
		t.Fatalf("a 400-char title cannot fit a one-line box even at the floor: %+v", fit)
	}
	f := NewWrappedTitleFinding("/slides/1/title", in.Title, fit, "")
	if f.Code != patterns.ErrCodeTitleOverflow || f.Severity() != "warning" {
		t.Errorf("finding = %s severity %s, want TITLE_OVERFLOW warning", f.Code, f.Severity())
	}
	if f.Fix == nil || f.Fix.Kind != "shorten_title" {
		t.Fatalf("fix = %+v, want shorten_title (a fix inside the chosen kind)", f.Fix)
	}
	if max, _ := f.Fix.Params["max_chars"].(int); max <= 0 || max >= len([]rune(in.Title)) {
		t.Errorf("max_chars = %v, want a shorter target than %d", f.Fix.Params["max_chars"], len([]rune(in.Title)))
	}
}

// Every content title in a deck is set at the smallest size any of them needed.
func TestContentTitlesShareTheSmallestSize(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.templateSlideData = map[int]*slideXML{}
	titles := []string{
		"Four decisions today",
		"We propose one enterprise risk framework with named owners, for approval",
		"Rollout runs in four stages",
	}
	for i, title := range titles {
		slideNum := i + 1
		shape := shapeXML{
			NonVisualProperties: nonVisualPropertiesXML{
				ConnectionNonVisual: connectionNonVisualXML{ID: 10, Name: "title"},
				NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: "title"}},
			},
			ShapeProperties: shapePropertiesXML{Transform: &transformXML{Offset: offsetXML{X: 671173, Y: 596385}, Extent: extentXML{CX: 7312874, CY: 1100000}}},
			TextBody: &textBodyXML{
				BodyProperties: &bodyPropertiesXML{},
				ListStyle:      &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="5000"/></a:lvl1pPr>`},
				Paragraphs:     []paragraphXML{{}},
			},
		}
		slide := &slideXML{}
		slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{shape}
		ctx.templateSlideData[slideNum] = slide
		cc := &contentTitleCfg{roomEMU: TitleGrowRoomEMU(0, nil), record: ctx.recordContentTitle, shapeID: 10, slideNum: slideNum}
		var findings []patterns.FitFinding
		err := populateShapeText(&slide.CommonSlideData.ShapeTree.Shapes[0], ContentItem{PlaceholderID: "title", Type: ContentText, Value: title}, 0, "Arial",
			withTitleRole(), withContentTitleWrap(cc), withFindingsCollector(&findings, "/slides/"+strconv.Itoa(i)+"/title"))
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx.equalizeContentTitles()

	var sizes []string
	for n := 1; n <= len(titles); n++ {
		sizes = append(sizes, ctx.templateSlideData[n].CommonSlideData.ShapeTree.Shapes[0].TextBody.Paragraphs[0].Runs[0].RunProperties.FontSize)
	}
	if sizes[0] != sizes[1] || sizes[1] != sizes[2] {
		t.Fatalf("content title sizes = %v, want one shared size", sizes)
	}
	if got, _ := strconv.Atoi(sizes[0]); got >= 5000 || got < TitleWrapFloorHPt {
		t.Errorf("shared size = %d, want a wrapped size between the floor and 5000", got)
	}
}

// A deck whose titles all fit keeps each title's own size: no equalizing, no bytes changed.
func TestContentTitlesStayUntouchedWhenNoneWraps(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.templateSlideData = map[int]*slideXML{}
	for i, title := range []string{"Four decisions today", "Rollout in four stages"} {
		slideNum := i + 1
		shape := shapeXML{
			NonVisualProperties: nonVisualPropertiesXML{
				ConnectionNonVisual: connectionNonVisualXML{ID: 10, Name: "title"},
				NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: "title"}},
			},
			ShapeProperties: shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 7312874, CY: 653005}}},
			TextBody: &textBodyXML{
				BodyProperties: &bodyPropertiesXML{},
				ListStyle:      &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="5000"/></a:lvl1pPr>`},
				Paragraphs:     []paragraphXML{{}},
			},
		}
		slide := &slideXML{}
		slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{shape}
		ctx.templateSlideData[slideNum] = slide
		cc := &contentTitleCfg{roomEMU: TitleGrowRoomEMU(0, nil), record: ctx.recordContentTitle, shapeID: 10, slideNum: slideNum}
		if err := populateShapeText(&slide.CommonSlideData.ShapeTree.Shapes[0], ContentItem{PlaceholderID: "title", Type: ContentText, Value: title}, 0, "Arial",
			withTitleRole(), withContentTitleWrap(cc)); err != nil {
			t.Fatal(err)
		}
	}
	ctx.equalizeContentTitles()
	for n := 1; n <= 2; n++ {
		runs := ctx.templateSlideData[n].CommonSlideData.ShapeTree.Shapes[0].TextBody.Paragraphs[0].Runs
		if rp := runs[0].RunProperties; rp != nil && rp.FontSize != "" {
			t.Errorf("slide %d: a title that fits was given size %s", n, rp.FontSize)
		}
	}
}
