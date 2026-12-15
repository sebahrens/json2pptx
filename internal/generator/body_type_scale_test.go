package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
)

// go-slide-creator-a527w: the deck's type_scale moves the body target inside
// the density policy's range. "" and "comfortable" are the policy as it was.
func TestBodySizeForScale(t *testing.T) {
	for _, tc := range []struct {
		name          string
		source, count int
		scale         string
		want          int
	}{
		{"raw default keeps the policy", 2000, 5, "", 2000},
		{"comfortable keeps the policy", 2000, 5, "comfortable", 2000},
		{"comfortable normalises as before", 3200, 5, "comfortable", 1800},
		{"compact takes the range's low end", 2000, 5, "compact", 1600},
		{"compact on a template already low", 1400, 5, "compact", 1600},
		{"compact on a dense slide", 1600, 10, "compact", 1200},
		{"compact keeps a size already at the floor", 1200, 10, "compact", 1200},
		{"presentation alone does not change the base", 1800, 5, "presentation", 1800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := BodySizeForScale(tc.source, tc.count, tc.scale)
			if got != tc.want {
				t.Errorf("size = %d, want %d", got, tc.want)
			}
		})
	}
}

func scaleBodyShape(cx, cy int64) *shapeXML {
	return &shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: "body"}}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: cx, CY: cy}}},
		TextBody:            &textBodyXML{BodyProperties: &bodyPropertiesXML{}, ListStyle: &listStyleXML{}, Paragraphs: []paragraphXML{emptyParagraph()}},
	}
}

func scaleBodySize(t *testing.T, shape *shapeXML, bullets []string, scale string) (string, []patterns.FitFinding) {
	t.Helper()
	var findings []patterns.FitFinding
	if err := populateShapeText(shape, ContentItem{PlaceholderID: "body", Type: ContentBullets, Value: bullets}, 0, "Arial",
		withInheritedTextStyle(template.InheritedTextStyle{SizeHPt: 1600}, "Arial"),
		withBodyTypeScale(scale),
		withFindingsCollector(&findings, "/slides/0/content/0")); err != nil {
		t.Fatal(err)
	}
	return shape.TextBody.Paragraphs[0].Runs[0].RunProperties.FontSize, findings
}

// A plain bullet body follows meta.type_scale: compact sets it smaller,
// presentation raises it when the placeholder holds the text at the larger
// size, comfortable and the raw default leave it as the policy set it.
func TestBodyBulletsFollowTheTypeScale(t *testing.T) {
	bullets := []string{"Manual handoffs", "Five-day close", "Fragmented reporting", "Rework", "Delayed decisions", "Late data", "No owner"}
	// 7 paragraphs: the policy's range is 14-18pt, target 16.
	size := func(scale string) string {
		got, _ := scaleBodySize(t, scaleBodyShape(9000000, 4500000), bullets, scale)
		return got
	}
	if got := size(""); got != "" {
		t.Fatalf("raw default size = %q, want the template's own 16pt kept (no explicit run size)", got)
	}
	if got := size("comfortable"); got != size("") {
		t.Errorf("comfortable = %q, want the raw default %q", got, size(""))
	}
	if got := size("compact"); got != "1400" {
		t.Errorf("compact = %q, want 1400", got)
	}
	if got := size("presentation"); got != "1800" {
		t.Errorf("presentation = %q, want 1800 (the placeholder holds it)", got)
	}
}

// When the placeholder cannot hold the text at the presentation size the
// slide keeps the size it holds and reports it, with the existing
// TEXT_SIZE_OFF_TARGET code.
func TestPresentationScaleReportsASlideThatCannotHonourIt(t *testing.T) {
	long := strings.Repeat("a clause that runs well on ", 3)
	bullets := []string{"Alpha " + long, "Bravo " + long, "Charlie " + long, "Delta " + long, "Echo " + long, "Foxtrot " + long, "Golf " + long}
	got, findings := scaleBodySize(t, scaleBodyShape(6000000, 3600000), bullets, "presentation")
	if got == "2000" {
		t.Fatalf("size = %s: the box was meant to be too small for it", got)
	}
	var f *patterns.FitFinding
	for i := range findings {
		if findings[i].Code == patterns.ErrCodeTextSizeOffTarget && strings.Contains(findings[i].Message, "type_scale presentation") {
			f = &findings[i]
		}
	}
	if f == nil || f.Action != "info" || f.Path != "/slides/0/content/0" {
		t.Fatalf("no type_scale TEXT_SIZE_OFF_TARGET finding: %+v", findings)
	}
	// An honoured scale reports nothing about the scale.
	_, ok := scaleBodySize(t, scaleBodyShape(9000000, 4500000), bullets[:3], "presentation")
	for _, f := range ok {
		if strings.Contains(f.Message, "type_scale") {
			t.Errorf("honoured presentation scale reported: %+v", f)
		}
	}
}

// validate (DetectTextAutofitPreflight) predicts what generate does.
func TestPreflightFollowsTheTypeScale(t *testing.T) {
	long := strings.Repeat("a clause that runs well on ", 3)
	paras := []string{"Alpha " + long, "Bravo " + long, "Charlie " + long, "Delta " + long, "Echo " + long, "Foxtrot " + long, "Golf " + long}
	in := TextAutofitPreflightInput{Path: "/slides/0/content/0", Paragraphs: paras, WidthEMU: 6000000, HeightEMU: 3600000,
		FontSizeHPt: 1800, FontName: "Arial", NormalizeBody: true, TypeScale: "presentation"}
	found := false
	for _, f := range DetectTextAutofitPreflight(in) {
		found = found || (f.Code == patterns.ErrCodeTextSizeOffTarget && strings.Contains(f.Message, "type_scale presentation"))
	}
	if !found {
		t.Error("preflight does not report the presentation scale the slide cannot honour")
	}
	in.TypeScale = "comfortable"
	for _, f := range DetectTextAutofitPreflight(in) {
		if strings.Contains(f.Message, "type_scale") {
			t.Errorf("comfortable reported a scale finding: %+v", f)
		}
	}
}

// A short list in a tall placeholder grows to the template's body size and,
// while it still fills under half of the placeholder, is centred in it
// instead of hung from the top (go-slide-creator-a527w, jbugk). The raw
// default scale and a dense list are left as they were.
func TestSparseListGrowsAndCentres(t *testing.T) {
	short := []string{"Revenue grew 18%", "Margin held at 32%", "Two partners signed"}
	shape := scaleBodyShape(10515600, 3000000)
	// Under comfortable a short list stays at the template's own size: a
	// layout's 16pt is not grown to 20pt to fill its frame
	// (go-slide-creator-it378). Presentation is the author asking for growth.
	size, _ := scaleBodySize(t, shape, short, "comfortable")
	if size != "" {
		t.Errorf("a short list under comfortable is %s, want the template's own size kept", size)
	}
	grown := scaleBodyShape(10515600, 3000000)
	size, _ = scaleBodySize(t, grown, short, "presentation")
	if size != "2000" {
		t.Errorf("a short list under presentation is %s, want 2000", size)
	}
	if got := grown.TextBody.BodyProperties.Anchor; got != "ctr" {
		t.Errorf("a short list filling under half its placeholder has anchor %q, want ctr", got)
	}

	raw := scaleBodyShape(10515600, 3000000)
	rawSize, _ := scaleBodySize(t, raw, short, "")
	if rawSize != "" || raw.TextBody.BodyProperties.Anchor != "" {
		t.Errorf("the raw default scale changed: size %s anchor %q", rawSize, raw.TextBody.BodyProperties.Anchor)
	}

	dense := scaleBodyShape(10515600, 3000000)
	many := []string{"One point", "Two points", "Three points", "Four points", "Five points", "Six points", "Seven points"}
	scaleBodySize(t, dense, many, "comfortable")
	if dense.TextBody.BodyProperties.Anchor != "" {
		t.Errorf("a list of seven keeps the template anchor, got %q", dense.TextBody.BodyProperties.Anchor)
	}
}

// A layout that declares the body size for level 1 only, with the bullets
// written on the master's third level, left them at that level's small
// inherited size while the density policy measured 20pt
// (go-slide-creator-jbugk, p-style): the runs carry the size.
func TestBulletsOnAnUndeclaredLevelCarryTheBodySize(t *testing.T) {
	shape := scaleBodyShape(10515600, 3000000)
	shape.TextBody.ListStyle = &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="2000"/></a:lvl1pPr>`}
	if err := populateShapeText(shape, ContentItem{PlaceholderID: "body", Type: ContentBullets,
		Value: []string{"One", "Two", "Three", "Four", "Five", "Six", "Seven"}}, 2, "Arial", withBodyTypeScale("comfortable")); err != nil {
		t.Fatal(err)
	}
	if got := shape.TextBody.Paragraphs[0].Runs[0].RunProperties.FontSize; got == "" {
		t.Error("bullets on an undeclared level carry no explicit size and render at the master level's size")
	}
}
