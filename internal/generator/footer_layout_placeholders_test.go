package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// threeFooterPlaceholders is a layout's own date, footer and slide-number
// placeholders, each with the geometry the designer chose.
func threeFooterPlaceholders() string {
	ph := func(typ, name string, idx, x int) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="9` + string(rune('0'+idx)) + `" name="` + name + `"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>` +
			`<p:nvPr><p:ph type="` + typ + `" sz="quarter" idx="` + string(rune('0'+idx)) + `"/></p:nvPr></p:nvSpPr>` +
			`<p:spPr><a:xfrm><a:off x="` + string(rune('0'+x)) + `00000" y="6300000"/><a:ext cx="3000000" cy="365125"/></a:xfrm></p:spPr>` +
			`<p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr algn="l"><a:defRPr sz="900" cap="all"/></a:lvl1pPr></a:lstStyle><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`
	}
	return ph("dt", "Date Placeholder 5", 5, 6) + ph("ftr", "Footer Placeholder 6", 6, 4) + ph("sldNum", "Slide Number Placeholder 7", 7, 8)
}

func generateFooterDeck(t *testing.T, tpl string, footer *FooterConfig, layouts ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pptx")
	var slides []SlideSpec
	for _, id := range layouts {
		slides = append(slides, SlideSpec{LayoutID: id, Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Results"}}})
	}
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true, Footer: footer, Slides: slides,
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// Each footer placeholder the layout declares gets its own content: the date
// in dt, the footer text without the date in ftr, the slide-number field in
// sldNum, and the engine draws no box of its own.
func TestFooterPlaceholdersAreFilledSeparately(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(threeFooterPlaceholders()),
	})
	out := generateFooterDeck(t, tpl, &FooterConfig{Enabled: true, LeftText: "Acme Corp | 20 May 2026", DateText: "20 May 2026"}, "slideLayout2")
	slide := testutil.SlideXML(t, out, 1)
	dt := placeholderSp(slide, "dt")
	ftr := placeholderSp(slide, "ftr")
	num := placeholderSp(slide, "sldNum")
	if !strings.Contains(dt, "20 May 2026") || strings.Contains(dt, "Acme") {
		t.Errorf("date placeholder = %s", dt)
	}
	if !strings.Contains(ftr, "Acme Corp") || strings.Contains(ftr, "20 May 2026") || strings.Contains(ftr, "|") {
		t.Errorf("footer placeholder merges the date into the footer text: %s", ftr)
	}
	if !strings.Contains(num, `<a:fld `) || !strings.Contains(num, `type="slidenum"`) {
		t.Errorf("slide number placeholder is not a slidenum field: %s", num)
	}
	for name, sp := range map[string]string{"dt": dt, "ftr": ftr, "sldNum": num} {
		// Inherited styling: no position, size, colour, alignment or font of its own.
		for _, own := range []string{"<a:off", "sz=", "srgbClr", "schemeClr", "algn=", "latin", `cap="none"`} {
			if strings.Contains(sp, own) {
				t.Errorf("%s placeholder restates %q, which the layout defines:\n%s", name, own, sp)
			}
		}
	}
	if strings.Contains(slide, "Footer Left") || strings.Contains(slide, "Footer Right") {
		t.Errorf("engine-drawn footer boxes beside the layout's placeholders")
	}
}

// placeholderSp returns the p:sp of a slide whose placeholder has the type.
func placeholderSp(slide, typ string) string {
	for _, part := range strings.Split(slide, "<p:sp>") {
		if strings.Contains(part, `<p:ph type="`+typ+`"`) {
			return part
		}
	}
	return ""
}

// A layout without the placeholders (a cover, a section divider, an art
// layout) shows no footer chrome when other layouts of its master declare
// them: the designer left them off on purpose.
func TestFooterNotDrawnOnLayoutWithoutPlaceholders(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(threeFooterPlaceholders()),
	})
	// slideLayout4 is the section divider of the base template: no placeholders.
	out := generateFooterDeck(t, tpl, &FooterConfig{Enabled: true, LeftText: "Acme Corp"}, "slideLayout2", "slideLayout4")
	content := testutil.SlideXML(t, out, 1)
	if !strings.Contains(content, "Acme Corp") || !strings.Contains(content, `type="slidenum"`) {
		t.Fatalf("premise: the layout that declares the placeholders shows the chrome:\n%s", content)
	}
	section := testutil.SlideXML(t, out, 2)
	for _, bad := range []string{"Acme Corp", `type="slidenum"`, "Footer Left", "Footer Right", `type="ftr"`, `type="sldNum"`} {
		if strings.Contains(section, bad) {
			t.Errorf("footer chrome %q drawn on a layout that has no footer placeholders:\n%s", bad, section)
		}
	}
}

// The date is its own placeholder, so a footer line too long to carry it (the
// fitter would drop the date to keep the confidentiality note) still shows it.
func TestFooterDateKeptWhenTheLineIsLong(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(threeFooterPlaceholders()),
	})
	note := "Note: Materials prepared for the VTA only and should not be used or relied on for any other purpose."
	out := generateFooterDeck(t, tpl, &FooterConfig{Enabled: true, LeftText: note + " — December 20, 2019", DateText: "December 20, 2019"}, "slideLayout2")
	slide := testutil.SlideXML(t, out, 1)
	if dt := placeholderSp(slide, "dt"); !strings.Contains(dt, "December 20, 2019") {
		t.Errorf("date dropped from a long footer line: %s", dt)
	}
	if ftr := placeholderSp(slide, "ftr"); !strings.Contains(ftr, "Materials prepared") {
		t.Errorf("footer text missing: %s", ftr)
	}
}

// A template none of whose layouts declare the placeholders (the authoring
// tool left them off everywhere) keeps the engine-drawn footer.
func TestFooterEngineChromeWhenNoLayoutDeclaresPlaceholders(t *testing.T) {
	out := generateFooterDeck(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"), &FooterConfig{Enabled: true, LeftText: "Acme Corp"}, "slideLayout2")
	slide := testutil.SlideXML(t, out, 1)
	if !strings.Contains(slide, "Footer Left") || !strings.Contains(slide, "Footer Right") {
		t.Errorf("no engine footer on a template that declares no footer placeholders:\n%s", slide)
	}
}

func TestLeftLineWithoutDate(t *testing.T) {
	for _, tc := range []struct{ line, date, want string }{
		{"Acme | May 2026", "May 2026", "Acme"},
		{"Confidential — May 2026", "May 2026", "Confidential"},
		{"Confidential — Acme | May 2026", "May 2026", "Confidential — Acme"},
		{"Acme | May 2026 | Intro", "May 2026", "Acme | Intro"},
		{"May 2026", "May 2026", ""},
		{"Acme", "May 2026", "Acme"},
		{"Acme | May 2026", "", "Acme | May 2026"},
	} {
		if got := leftLineWithoutDate(tc.line, tc.date); got != tc.want {
			t.Errorf("leftLineWithoutDate(%q, %q) = %q, want %q", tc.line, tc.date, got, tc.want)
		}
	}
}

// Preflight and generation judge the chrome colour against the same thing: the
// band behind the footer slot, not the page.
func TestPredictLayoutChromeContrastAgreesWithGeneration(t *testing.T) {
	band := `<p:sp><p:nvSpPr><p:cNvPr id="40" name="Band"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="0" y="6200000"/><a:ext cx="12192000" cy="658000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>` +
		`<a:solidFill><a:srgbClr val="000000"/></a:solidFill></p:spPr></p:sp>`
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(band),
	})
	out := filepath.Join(t.TempDir(), "out.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true,
		Footer: &FooterConfig{Enabled: true, LeftText: "Acme Corp"},
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Results"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var generated *ContrastSwap
	for i := range res.ContrastSwaps {
		if res.ContrastSwaps[i].Source == chromeSwapSource {
			generated = &res.ContrastSwaps[i]
		}
	}
	if generated == nil {
		t.Fatalf("premise: generation recolours the chrome over a black band, swaps = %+v", res.ContrastSwaps)
	}

	r, err := template.OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	layouts, err := template.ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	var layout *types.LayoutMetadata
	for i := range layouts {
		if layouts[i].ID == "slideLayout2" {
			layout = &layouts[i]
		}
	}
	if layout == nil {
		t.Fatal("no slideLayout2")
	}
	colors := template.ParseTheme(r).Colors
	predicted, ok := PredictLayoutChromeContrast(layout, colors)
	if !ok || predicted == nil {
		t.Fatalf("preflight predicts no chrome swap over a black band (ok=%v, swap=%+v), generation made %+v", ok, predicted, generated)
	}
	if predicted.ReplacedColor != generated.ReplacedColor || predicted.BackgroundColor != generated.BackgroundColor {
		t.Errorf("preflight %+v disagrees with generation %+v", predicted, generated)
	}
	// The page-level prediction the preflight used to make sees the white page.
	page := template.ResolveBackgroundRefHexWithMods(layout.ChromeBackgroundRef, layout.ChromeBackgroundMods, colors)
	if swap := PredictChromeContrast(page, "#000000", colors, 0); swap != nil {
		t.Errorf("premise: judged against the page the chrome passes, got %+v", swap)
	}
}
