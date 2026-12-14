package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// staticTextBox is a layout shape that prints a literal (not a placeholder).
func staticTextBox(text string) string {
	return `<p:sp><p:nvSpPr><p:cNvPr id="40" name="TextBox 39"/><p:cNvSpPr txBox="1"/><p:nvPr userDrawn="1"/></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="600000" y="6300000"/><a:ext cx="2000000" cy="300000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>` +
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>` + text + `</a:t></a:r></a:p></p:txBody></p:sp>`
}

func generateOnStaticLayout(t *testing.T, static string, footer *FooterConfig, content []ContentItem) (*GenerationResult, string) {
	t.Helper()
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(staticTextBox(static)),
	})
	out := filepath.Join(t.TempDir(), "out.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Footer:                footer,
		Slides:                []SlideSpec{{LayoutID: "slideLayout2", Content: content}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res, testutil.SlideXML(t, out, 1)
}

// go-slide-creator-pew5q: a footer line equal to a text the layout already
// prints is drawn once, by the layout.
func TestFooterLeftTextEqualToLayoutStaticTextIsNotDrawnTwice(t *testing.T) {
	title := []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Results"}}
	_, slide := generateOnStaticLayout(t, "Acme", &FooterConfig{Enabled: true, LeftText: " acme "}, title)
	if strings.Contains(slide, `name="Footer Left"`) {
		t.Errorf("footer text repeats the layout's own brand mark:\n%s", slide)
	}
	_, slide = generateOnStaticLayout(t, "Acme", &FooterConfig{Enabled: true, LeftText: "Acme | Confidential"}, title)
	if !strings.Contains(slide, `name="Footer Left"`) {
		t.Errorf("a different footer line must still be drawn:\n%s", slide)
	}
}

// go-slide-creator-pew5q: placeholder text equal to a layout static text is
// reported; different text is not.
func TestAuthoredTextEqualToLayoutStaticTextIsReported(t *testing.T) {
	dup := []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Corp.com"}}
	res, _ := generateOnStaticLayout(t, "corp.com", nil, dup)
	if !hasFinding(res.FitFindings, patterns.ErrCodeLayoutTextDuplicated, "") {
		t.Errorf("no %s finding: %+v", patterns.ErrCodeLayoutTextDuplicated, res.FitFindings)
	}
	other := []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Thank you"}}
	res, _ = generateOnStaticLayout(t, "corp.com", nil, other)
	if hasFinding(res.FitFindings, patterns.ErrCodeLayoutTextDuplicated, "") {
		t.Errorf("unexpected %s finding: %+v", patterns.ErrCodeLayoutTextDuplicated, res.FitFindings)
	}
}

// go-slide-creator-seerq: text addressed to a footer placeholder the deck
// footer replaces is reported, not deleted without a word.
func TestTextAddressedToChromePlaceholderIsReportedWhenFooterIsOn(t *testing.T) {
	sldNum := `<p:sp><p:nvSpPr><p:cNvPr id="30" name="Slide Number Placeholder 29"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>` +
		`<p:nvPr><p:ph type="sldNum" sz="quarter" idx="12"/></p:nvPr></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="9000000" y="6300000"/><a:ext cx="2000000" cy="365125"/></a:xfrm></p:spPr>` +
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(sldNum),
	})
	content := []ContentItem{
		{PlaceholderID: "title", Type: ContentText, Value: "Results"},
		{PlaceholderID: "Slide Number Placeholder 29", Type: ContentText, Value: "Section 4"},
	}
	run := func(footer *FooterConfig) *GenerationResult {
		res, err := Generate(context.Background(), GenerationRequest{
			TemplatePath:          tpl,
			OutputPath:            filepath.Join(t.TempDir(), "out.pptx"),
			ExcludeTemplateSlides: true,
			Footer:                footer,
			Slides:                []SlideSpec{{LayoutID: "slideLayout2", Content: content}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := run(&FooterConfig{Enabled: true, LeftText: "Acme"})
	var got *patterns.FitFinding
	for i, f := range res.FitFindings {
		if f.Code == patterns.ErrCodeContentDropped && f.Fix != nil && f.Fix.Params["cause"] == patterns.CausePlaceholderIsChrome {
			got = &res.FitFindings[i]
		}
	}
	if got == nil {
		t.Fatalf("text for the chrome placeholder vanished without a finding: %+v", res.FitFindings)
	}
	if patterns.IsHardContentDrop(*got) {
		t.Errorf("a chrome drop is advisory, got action %q", got.Action)
	}
	res = run(nil)
	for _, f := range res.FitFindings {
		if f.Fix != nil && f.Fix.Params["cause"] == patterns.CausePlaceholderIsChrome {
			t.Errorf("footer off: the placeholder is an ordinary slot, got %+v", f)
		}
	}
}
