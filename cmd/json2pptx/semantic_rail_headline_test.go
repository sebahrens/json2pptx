package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func railHeadlineFixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "rail-headlines", "pilot.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func pinnedRailHeadline(spec, layout string) string {
	return strings.Replace(spec, "    id: pilot-kpis", "    id: pilot-kpis\n    layout: "+layout, 1)
}

func assertRailSlideLayout(t *testing.T, pptxPath, want string) {
	t.Helper()
	rels := string(testutil.ReadZipEntry(t, pptxPath, "ppt/slides/_rels/slide1.xml.rels"))
	if !strings.Contains(rels, "../slideLayouts/"+want+".xml") {
		t.Fatalf("slide relationship does not use %s: %s", want, rels)
	}
}

func assertPilotKPIText(t *testing.T, pptxPath, title string) {
	t.Helper()
	slide := string(readDeckSlide(t, pptxPath, 1))
	for _, text := range []string{title, "10 days", "7 days", "30%", "Pilot operations log"} {
		if !strings.Contains(slide, text) {
			t.Errorf("slide XML is missing %q", text)
		}
	}
}

func TestRailHeadlineRoutesAndVerifiesRepair(t *testing.T) {
	spec := railHeadlineFixture(t)
	mc := newTestMC(t, withDeckHandles())
	auto := renderDeckSpecCall(t, mc, map[string]any{"spec": spec})
	assertRailSlideLayout(t, auto.PptxPath, "slideLayout8")
	assertPilotKPIText(t, auto.PptxPath, "The pilot cut cycle time by three days")

	pinned := renderDeckSpecCall(t, mc, map[string]any{"spec": pinnedRailHeadline(spec, "Content Tall Rail")})
	assertRailSlideLayout(t, pinned.PptxPath, "slideLayout13")
	if pinned.Quality == nil || auto.Quality == nil || pinned.Quality.Score >= auto.Quality.Score {
		t.Fatalf("pinned rail must lose score, got %+v vs %+v", pinned.Quality, auto.Quality)
	}
	var repair *patterns.ToolCallSuggestion
	for _, d := range pinned.Diagnostics {
		if d.Code != patterns.ErrCodeTitleFragmented {
			continue
		}
		if d.SlideID != "pilot-kpis" || !strings.Contains(d.Message, "7 lines") || !d.patchVerified {
			t.Fatalf("expected a measured repair at pilot-kpis, got %+v", d)
		}
		if d.Severity != "warning" || d.Blocking || !strings.Contains(d.Message, `"slideLayout8"`) {
			t.Fatalf("a pinned rail headline is a visible warning naming the wider layout, got %s %q", d.Severity, d.Message)
		}
		repair = d.NextToolCall
	}
	if repair == nil {
		t.Fatalf("missing layout patch: %+v", pinned.Diagnostics)
	}
	patched := renderDeckSpecCall(t, mc, repair.ArgsTemplate)
	assertRailSlideLayout(t, patched.PptxPath, "slideLayout8")
	assertPilotKPIText(t, patched.PptxPath, "The pilot cut cycle time by three days")
	if hasFinding(patched.Diagnostics, patterns.ErrCodeTitleFragmented) {
		t.Fatalf("the wider layout still reports fragmentation: %+v", patched.Diagnostics)
	}

	short := strings.Replace(spec, "The pilot cut cycle time by three days", "Pilot cuts delays", 1)
	// Unnamed drawn slides keep the deck's wide title frame
	// (go-slide-creator-h68ts), so the deliberate stack is one the author names.
	deliberate := renderDeckSpecCall(t, mc, map[string]any{"spec": pinnedRailHeadline(short, "Content Tall Rail")})
	assertRailSlideLayout(t, deliberate.PptxPath, "slideLayout13")
	if hasFinding(deliberate.Diagnostics, patterns.ErrCodeTitleFragmented) {
		t.Fatalf("short deliberate stack was flagged: %+v", deliberate.Diagnostics)
	}
}

func TestRailHeadlineWithoutEligibleAlternative(t *testing.T) {
	spec := pinnedRailHeadline(railHeadlineFixture(t), "Content Tall Rail")
	parsed, parseDiags := semantic.Parse("pilot.yaml", []byte(spec))
	if parseDiags.HasErrors() {
		t.Fatalf("parse: %+v", parseDiags)
	}
	input, result, err := semantic.Compile(parsed, semantic.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := analyzeAndInstallFonts(filepath.Join("..", "..", "templates", "studio-rail.pptx"), nil)
	if err != nil {
		t.Fatal(err)
	}
	current := *layoutNamed(analysis, "Content Tall Rail")
	otherMaster := *layoutNamed(analysis, "Content Top Title")
	otherMaster.MasterPath += "-different"
	unavailable := *layoutNamed(analysis, "Content Top Title")
	unavailable.Hint = &types.LayoutHint{Selection: types.LayoutSelectionNever}
	analysis.Layouts = []types.LayoutMetadata{current, otherMaster, unavailable}
	input.Slides[0].LayoutID = current.ID
	fitRailHeadlines(input, result, analysis, map[int]string{})
	if input.Slides[0].LayoutID != current.ID || len(result.HeadlineLayoutSuggestions) != 0 {
		t.Fatalf("off-master or forbidden layout was offered: %+v", result.HeadlineLayoutSuggestions)
	}
}

func TestCompileRailHeadlinePreservesExplicitLayout(t *testing.T) {
	spec := pinnedRailHeadline(railHeadlineFixture(t), "Content Top Title")
	mc := newTestMC(t)
	direct := renderDeckSpecCall(t, mc, map[string]any{"spec": spec})
	assertRailSlideLayout(t, direct.PptxPath, "slideLayout8")

	var compiled compileDeckSpecResponse
	res := mustCall(t, mc.handleCompileDeckSpec, map[string]any{"spec": spec, "include_compiled_json": true})
	structuredInto(t, res.StructuredContent, &compiled)
	if !compiled.OK || hasFinding(compiled.Diagnostics, "SEMANTIC_PATTERN_NOT_AVAILABLE") {
		t.Fatalf("explicit template layout was lost: %+v", compiled)
	}
	var presentation map[string]any
	if err := json.Unmarshal(compiled.CompiledJSON, &presentation); err != nil {
		t.Fatal(err)
	}
	var raw struct {
		OutputPath string `json:"output_path"`
	}
	out, err := mc.handleGenerate(context.Background(), makeRequest(map[string]any{
		"presentation": presentation, "output_filename": "pilot-compiled.pptx",
	}))
	if err != nil || out.IsError {
		t.Fatalf("raw generation failed: %+v / %v", out, err)
	}
	structuredInto(t, out.StructuredContent, &raw)
	assertRailSlideLayout(t, raw.OutputPath, "slideLayout8")
	assertPilotKPIText(t, raw.OutputPath, "The pilot cut cycle time by three days")
}

func TestGetStartedRailHeadlineGuidance(t *testing.T) {
	for _, profile := range []string{toolProfileDeckSpec, toolProfileAll} {
		withToolProfile(t, profile)
		response := buildGetStartedResponseOpts("brief", testRenderReady(), false)
		raw, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range []string{"two lines", "short, deliberate rail stacks", "wider native layout", "same headline, body and source", "inspect the thumbnail"} {
			if !strings.Contains(string(raw), phrase) {
				t.Errorf("%s brief guidance is missing %q", profile, phrase)
			}
		}
	}
}

func TestRailChartHeadlinePreservesEvidence(t *testing.T) {
	const spec = `meta:
  title: Pilot readout
  template: studio-rail
  chart_output: native
slides:
  - kind: chart_insight
    id: pilot-cases
    title: Completed cases increased each week of the pilot
    source: Operations pilot log
    chart:
      type: bar
      title: Weekly completed cases
      data:
        categories: [W1, W2, W3, W4]
        series:
          - name: Completed cases
            values: [42, 48, 51, 63]
`
	for _, tt := range []struct {
		name, insight string
	}{
		{name: "chart alone"},
		{name: "chart with insight", insight: "Week 4 reached 63 cases."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := spec
			if tt.insight != "" {
				input += "    insight: " + tt.insight + "\n"
			}
			mc := newTestMC(t, withDeckHandles())
			res := renderDeckSpecCall(t, mc, map[string]any{"spec": input})
			assertRailSlideLayout(t, res.PptxPath, "slideLayout8")
			if hasFinding(res.Diagnostics, patterns.ErrCodeTitleFragmented) {
				t.Fatalf("chart headline remains fragmented: %+v", res.Diagnostics)
			}
			slide := strings.ReplaceAll(string(readDeckSlide(t, res.PptxPath, 1)), "\u00a0", " ")
			for _, text := range []string{"Completed cases increased each week of the pilot", "Operations pilot log", tt.insight} {
				if !strings.Contains(slide, text) {
					t.Errorf("slide XML is missing %q", text)
				}
			}
			chartPath := "ppt/charts/chart1.xml"
			if !strings.Contains(slide, "<c:chart") {
				chartPath = "ppt/media/image1.svg"
			}
			chart := string(testutil.ReadZipEntry(t, res.PptxPath, chartPath))
			for _, label := range []string{"Weekly completed cases", "W1", "W2", "W3", "W4", "42", "48", "51", "63"} {
				if !strings.Contains(chart, ">"+label+"<") {
					t.Errorf("chart XML is missing %q", label)
				}
			}
		})
	}
}

// A deck whose canvas page is a title rail rotates its drawn slides across the
// template's pages; a long headline with a takeaway must not stay on the rail
// because the rail's wider takeaway band beats the top-title page's budget
// (go-slide-creator-f6sxh).
func TestRailRotationMovesLongHeadlinesWithTakeawaysOffTheRail(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "examples", "semantic", "worked_concepts_operating_model.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.Replace(string(raw), "template: midnight-blue", "template: studio-rail", 1)
	mc := newTestMC(t, withDeckHandles())
	res := renderDeckSpecCall(t, mc, map[string]any{"spec": spec})
	for _, n := range []int{5, 6} { // the org chart and the RACI slide carry a takeaway and a long headline
		rels := string(testutil.ReadZipEntry(t, res.PptxPath, "ppt/slides/_rels/slide"+strconv.Itoa(n)+".xml.rels"))
		if strings.Contains(rels, "../slideLayouts/slideLayout13.xml") {
			t.Errorf("slide %d stayed on the title rail: %s", n, rels)
		}
	}
}
