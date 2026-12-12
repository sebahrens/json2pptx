package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/stencil/stenciltest"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A slide on a second-master layout renders in THAT master's theme
// (go-slide-creator-m6wue): the fixture's second theme has accent1 8E2E50 and
// the first master's 2E5090. The same chart on a first-master and a
// second-master layout must draw in each layout's accent, and the generated
// deck must keep both themes intact.
func TestBigTemplateSecondMasterSlideRendersInSecondTheme(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	chart := func() map[string]any {
		return map[string]any{"placeholder_id": "body", "type": "chart", "chart_value": map[string]any{
			"type": "bar", "alt": "Bars a and b", "data": map[string]any{"a": 1, "b": 2},
		}}
	}
	slides := []map[string]any{
		{"layout_id": fx.ByKey("one-content").ID, "content": []any{bigText("title", "First master"), chart()}},
		{"layout_id": fx.ByKey("one-content-m2").ID, "content": []any{bigText("title", "Second master"), chart()}},
	}
	_, pkg := renderBig(t, fx, slides, nil)
	assertCleanBigPackage(t, fx, pkg)

	// Each slide's chart image names the accent colour it was drawn with.
	imageColours := func(slide int) string {
		rels := string(pkg.files["ppt/slides/_rels/slide"+strconv.Itoa(slide)+".xml.rels"])
		var all strings.Builder
		for _, m := range regexp.MustCompile(`Target="\.\./media/([^"]+\.svg)"`).FindAllStringSubmatch(rels, -1) {
			all.Write(pkg.files["ppt/media/"+m[1]])
		}
		return strings.ToUpper(all.String())
	}
	first, second := imageColours(1), imageColours(2)
	if first == "" || second == "" {
		var names []string
		for n := range pkg.files {
			if strings.Contains(n, "media") || strings.Contains(n, "slides/_rels") {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		t.Fatalf("no chart SVG found on both slides; parts: %v", names)
	}
	if !strings.Contains(first, "2E5090") || strings.Contains(first, "8E2E50") {
		t.Errorf("first-master chart is not drawn in the first theme's accent1 2E5090 (has 8E2E50: %v)", strings.Contains(first, "8E2E50"))
	}
	t.Logf("second colours: %v", regexp.MustCompile(`#[0-9A-F]{6}`).FindAllString(second, -1))
	t.Logf("first colours: %v", regexp.MustCompile(`#[0-9A-F]{6}`).FindAllString(first, -1))
	if !strings.Contains(second, "8E2E50") || strings.Contains(second, "2E5090") {
		t.Errorf("second-master chart is not drawn in the second theme's accent1 8E2E50 (has 2E5090: %v)", strings.Contains(second, "2E5090"))
	}
	// Both theme parts survive generation untouched.
	for part, want := range map[string]string{"ppt/theme/theme1.xml": "2E5090", "ppt/theme/theme2.xml": "8E2E50"} {
		if !strings.Contains(strings.ToUpper(string(pkg.files[part])), want) {
			t.Errorf("%s lost its accent1 %s", part, want)
		}
	}
}

// bigThemeAnalyses caches one analysis per fixture.
var bigThemeAnalyses sync.Map

// bigThemeDeck analyses the fixture and decodes a deck over it.
func bigThemeDeck(t *testing.T, fx *bigtemplate.Fixture, slides string, extra string) (*PresentationInput, *types.TemplateAnalysis) {
	t.Helper()
	analysis, ok := bigThemeAnalyses.Load(fx)
	if !ok {
		a, err := template.Analyze(fx.WriteFile(t, "big.pptx"), nil, false)
		if err != nil {
			t.Fatal(err)
		}
		analysis, _ = bigThemeAnalyses.LoadOrStore(fx, a)
	}
	var input PresentationInput
	if err := json.Unmarshal([]byte(`{"template":"big","output_filename":"big-out.pptx",`+extra+`"slides":`+slides+`}`), &input); err != nil {
		t.Fatal(err)
	}
	return &input, analysis.(*types.TemplateAnalysis)
}

func bigSlideFindings(findings []patterns.FitFinding, slide int, code string) []patterns.FitFinding {
	var out []patterns.FitFinding
	for _, f := range findings {
		if f.Code == code && slidepath.SlideIndex(f.Path) == slide {
			out = append(out, f)
		}
	}
	return out
}

// Every fit-report detector that reads theme colours or fonts resolves them
// through the theme of the slide's own layout (go-slide-creator-m6wue). The
// same authoring on a first-master and a second-master layout must give each
// slide its own theme's answer; the first-master slide must not change.
func TestBigTemplateDetectorsUseTheSlidesLayoutTheme(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	first, second := fx.ByKey("title-only").ID, fx.ByKey("title-only-m2").ID

	t.Run("status colours", func(t *testing.T) {
		// accent1 and #8E2E50 coincide only in the second theme.
		pattern := `{"name":"table-highlight","values":{"criteria":[{"label":"Risk","scale":"rag"}],"options":[{"name":"A","scores":["red"]},{"name":"B","scores":["amber"]}]},"overrides":{"rag_colors":{"red":"accent1","amber":"#8E2E50"}}}`
		input, analysis := bigThemeDeck(t, fx, `[{"layout_id":"`+first+`","pattern":`+pattern+`},{"layout_id":"`+second+`","pattern":`+pattern+`}]`, "")
		findings := collectFitFindings(input, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, &analysis.Theme)
		if got := bigSlideFindings(findings, 0, patterns.ErrCodeStatusColorsIndistinct); len(got) != 0 {
			t.Errorf("first-master slide reports indistinct status colours: %+v", got)
		}
		if got := bigSlideFindings(findings, 1, patterns.ErrCodeStatusColorsIndistinct); len(got) != 1 {
			t.Errorf("second-master slide: %d STATUS_COLORS_INDISTINCT findings, want 1 (accent1 = 8E2E50 in its theme): %+v", len(got), findings)
		}
	})

	t.Run("contrast prediction", func(t *testing.T) {
		// The same dk2 canvas is a different colour on each master.
		slide := func(layout string) string {
			return `{"layout_id":"` + layout + `","background":{"color":"dk2"},"content":[{"placeholder_id":"title","type":"text","text_value":"Headline"}]}`
		}
		input, analysis := bigThemeDeck(t, fx, `[`+slide(first)+`,`+slide(second)+`]`, "")
		findings := collectContrastPreflightFindingsAt(input, analysis.Layouts, &analysis.Theme, analysis.SlideWidth, analysis.SlideHeight)
		for slide, want := range []string{"(on #1B2A4A", "(on #4A1B2A"} {
			got := bigSlideFindings(findings, slide, patterns.ErrCodeContrastPredicted)
			if len(got) == 0 {
				t.Fatalf("slide %d: no contrast_predicted finding on its dk2 canvas: %+v", slide, findings)
			}
			for _, f := range got {
				if !strings.Contains(f.Message, want) {
					t.Errorf("slide %d prediction %q does not name its own theme's dk2 canvas %s", slide, f.Message, want)
				}
			}
		}
	})

	t.Run("swap attribution", func(t *testing.T) {
		// Authored text colour accent1 is 8E2E50 on master 2: the swap generation
		// reports must be attributed to that authored cell (a replace_color fix),
		// which resolving accent1 through the first theme would miss.
		grid := `{"rows":[{"cells":[{"shape":{"geometry":"rect","fill":"#1A1A1A","text":{"content":"Hello","color":"accent1","size":18}}}]}]}`
		input, analysis := bigThemeDeck(t, fx, `[{"layout_id":"`+second+`","shape_grid":`+grid+`}]`, "")
		predicted := bigSlideFindings(collectContrastPreflightFindingsAt(input, analysis.Layouts, &analysis.Theme, analysis.SlideWidth, analysis.SlideHeight), 0, patterns.ErrCodeContrastPredicted)
		if len(predicted) != 1 || predicted[0].Fix == nil || !strings.Contains(predicted[0].Message, "#8E2E50") {
			t.Fatalf("second-master prediction does not read accent1 as 8E2E50: %+v", predicted)
		}
		res, _ := renderBig(t, fx, []map[string]any{{"layout_id": second, "shape_grid": json.RawMessage(grid)}}, nil)
		swaps := res.GenResult.ContrastSwaps
		if len(swaps) == 0 {
			t.Fatal("generation made no contrast swap")
		}
		reported := contrastSwapsToFindingsForTheme(swaps, input, analysis.Layouts, &analysis.Theme)
		primary := contrastSwapsToFindings(swaps, input, analysis.Theme.Colors, analysis.Theme.ColorMap)
		if len(reported) == 0 || reported[0].Fix == nil || reported[0].Fix.Params["from"] != "accent1" {
			t.Errorf("swap not attributed to the authored accent1 cell through the layout's theme: %+v", reported)
		}
		if len(primary) == 0 || primary[0].Fix != nil {
			t.Errorf("control: through the first theme the swap should not match the authored colour: %+v", primary)
		}
	})

	t.Run("chart dry render", func(t *testing.T) {
		// A wide-labelled bar chart in one frame: the second theme's body font
		// (Verdana) is wider than the first's (Calibri), so its labels clip.
		chart := `{"placeholder_id":"body","type":"chart","chart_value":{"type":"bar","alt":"Bars","data":{"Operational excellence programme":4,"Customer experience transformation":3,"Regulatory compliance uplift":2,"Digital platform modernisation":5,"Supply chain resilience review":3,"Talent and capability building":2}}}`
		input, analysis := bigThemeDeck(t, fx, `[{"layout_id":"`+fx.ByKey("columns-3").ID+`","content":[`+chart+`]},{"layout_id":"`+fx.ByKey("columns-3-m2").ID+`","content":[`+chart+`]}]`, "")
		findings := collectChartDryRenderFindingsForTheme(input, &analysis.Theme, "warn", true, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
		ellipsized := func(slide int) string {
			got := bigSlideFindings(findings, slide, "chart.label_ellipsized")
			if len(got) != 1 {
				t.Fatalf("slide %d: %d chart.label_ellipsized findings, want 1: %+v", slide, len(got), findings)
			}
			return got[0].Message
		}
		if first, second := ellipsized(0), ellipsized(1); !hostMeasuresCalibriAndVerdanaApart() {
			t.Logf("host has no distinct Calibri / Verdana metrics; label counts not compared: first %q, second %q", first, second)
		} else if !strings.HasPrefix(first, "2 of 6") || !strings.HasPrefix(second, "6 of 6") {
			t.Errorf("labels are not measured in each layout's body font (Calibri then the wider Verdana): first %q, second %q", first, second)
		}
		// The colours the chart is drawn with are the layout theme's.
		resolve := chartThemeResolver(&analysis.Theme, input, analysis.Layouts)
		accent1 := func(i int) string {
			for _, c := range resolve(i).Colors {
				if c.Name == "accent1" {
					return strings.ToUpper(strings.TrimPrefix(c.RGB, "#"))
				}
			}
			return ""
		}
		if accent1(0) != "2E5090" || accent1(1) != "8E2E50" || resolve(0).BodyFont != "Calibri" || resolve(1).BodyFont != "Verdana" {
			t.Errorf("chart theme per slide = %s/%s and %s/%s, want 2E5090/Calibri and 8E2E50/Verdana", accent1(0), resolve(0).BodyFont, accent1(1), resolve(1).BodyFont)
		}
	})

	t.Run("stencil slots", func(t *testing.T) {
		path := fx.WriteFile(t, "big.pptx")
		dk2Fill := `<a:solidFill><a:schemeClr val="dk2"/></a:solidFill>`
		shape := strings.Replace(stenciltest.Text(2, "slot:heading", "Plan", dk2Fill), `val="bg1"`, `val="tx1"`, 1)
		if err := os.WriteFile(stencil.PackPathFor(path), stenciltest.Build([]stenciltest.Slide{{Name: "box", Notes: "stencil: box", Shapes: shape}}), 0o600); err != nil {
			t.Fatal(err)
		}
		analysis, err := template.Analyze(path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		deck := func(text string) *PresentationInput {
			st := func(layout string) SlideInput {
				return SlideInput{LayoutID: layout, Stencil: &deckinput.StencilInput{ID: "box", Values: map[string]any{"heading": text}}}
			}
			return &PresentationInput{TemplatePath: path, Slides: []SlideInput{st(first), st(second)}}
		}
		// Contrast is judged against each master's own dk2 fill.
		fs := collectStencilFindings(deck("Plan"), analysis.Layouts, &analysis.Theme)
		for slide, want := range []string{"(#1B2A4A)", "(#4A1B2A)"} {
			got := bigSlideFindings(fs, slide, patterns.ErrCodeStencilLowContrast)
			if len(got) != 1 || !strings.Contains(got[0].Message, want) {
				t.Errorf("slide %d: stencil contrast findings %+v, want one against its own dk2 fill %s", slide, got, want)
			}
		}
		// Text is measured in each master's body font: somewhere between the
		// two widths a line fits Calibri and overflows the wider Verdana.
		var diverged bool
		for n := 10; n <= 400 && !diverged; n += 5 {
			fs := collectStencilFindings(deck(strings.Repeat("Wide ", n/5+1)[:n]), analysis.Layouts, &analysis.Theme)
			a := len(bigSlideFindings(fs, 0, patterns.ErrCodeFitOverflow)) > 0
			b := len(bigSlideFindings(fs, 1, patterns.ErrCodeFitOverflow)) > 0
			if a && !b {
				t.Fatalf("a %d-character slot overflows in Calibri but not in the wider Verdana", n)
			}
			diverged = !a && b
		}
		if !diverged && !hostMeasuresCalibriAndVerdanaApart() {
			t.Log("host has no distinct Calibri / Verdana metrics; slot widths not compared")
		} else if !diverged {
			t.Error("no slot text length overflows only on the second master: its body font is not the one measured")
		}
	})

	t.Run("footer line font", func(t *testing.T) {
		// The same footer line, on each master's content layout: somewhere between
		// the two fonts' widths the line fits Calibri but not the wider Verdana.
		truncated := func(layout, line string) bool {
			input, analysis := bigThemeDeck(t, fx, `[{"layout_id":"`+layout+`"}]`, `"footer":{"enabled":true,"left_text":"`+line+`"},`)
			for _, f := range collectChromeLineFindingsForTest(input, analysis) {
				if f.Code == patterns.ErrCodeChromeTruncated {
					return true
				}
			}
			return false
		}
		var diverged bool
		for n := 10; n <= 160 && !diverged; n += 2 {
			line := strings.Repeat("Wide ", n/5+1)[:n]
			a, b := truncated(fx.ByKey("one-content").ID, line), truncated(fx.ByKey("one-content-m2").ID, line)
			if a && !b {
				t.Fatalf("a %d-character line truncates in Calibri but not in the wider Verdana", n)
			}
			diverged = !a && b
		}
		if !diverged {
			t.Error("no footer line length truncates only on the second master: its body font is not the one measured")
		}
	})
}

// hostMeasuresCalibriAndVerdanaApart reports whether this host wraps the same
// text differently in the two body fonts of the big fixture. Where neither is
// installed (the Linux CI image) both fall back to one font, and an assertion
// that the wider Verdana overflows first has nothing to observe.
func hostMeasuresCalibriAndVerdanaApart() bool {
	text := strings.Repeat("Wide measured text ", 12)
	width := int64(300 * types.EMUPerPoint)
	a, errA := textfit.MeasureRun(text, "Calibri", 12, width, 0)
	b, errB := textfit.MeasureRun(text, "Verdana", 12, width, 0)
	return errA == nil && errB == nil && a.Lines != b.Lines
}

func collectChromeLineFindingsForTest(input *PresentationInput, analysis *types.TemplateAnalysis) []patterns.FitFinding {
	return fitfindings.CollectChromeLineFindingsFor(input, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight,
		layoutBodyFont(&analysis.Theme, input, analysis.Layouts))
}

// A layout whose only difference from the template theme is its own clrMapOvr
// still resolves through that colour map, and a layout that renders like the
// template theme gets the template theme itself (go-slide-creator-m6wue).
func TestBigTemplateThemeForSlideLayoutHonoursColorMapOverride(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	input, analysis := bigThemeDeck(t, fx, `[]`, "")
	theme := &analysis.Theme
	if got := themeForSlideLayout(theme, input, analysis.Layouts, fx.ByKey("one-content").ID); got != theme {
		t.Errorf("a first-master layout without an override must keep the template theme, got %+v", got)
	}
	inverted := themeForSlideLayout(theme, input, analysis.Layouts, fx.ByKey("title-only-clrmap").ID)
	if inverted == theme || inverted.ColorMap["bg1"] != "dk1" || inverted.ColorMap["tx1"] != "lt1" {
		t.Errorf("inverted layout theme colour map = %v, want bg1=dk1 tx1=lt1", inverted.ColorMap)
	}
	second := themeForSlideLayout(theme, input, analysis.Layouts, fx.ByKey("one-content-m2").ID)
	if second == theme || second.BodyFont != "Verdana" {
		t.Errorf("second-master layout theme = %+v, want the second theme", second)
	}
}
