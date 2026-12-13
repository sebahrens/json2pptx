package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// go-slide-creator-a6r0q: a slip in a JSON spec sent as a string is a JSON
// error with line, column and an excerpt, not the YAML decoder's message.
func TestSpecStringJSONSlipNamesLineAndColumn(t *testing.T) {
	mc := newTestMC(t)
	spec := "{\n  \"meta\": {\"title\": \"T\", \"template\": \"midnight-blue\"},\n" +
		"  \"slides\": [{\"kind\": \"title\", \"title\": \"He said \"hi\" there\"}]\n}"
	for name, tool := range map[string]func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error){
		"validate_deck_spec": mc.handleValidateDeckSpec,
		"render_deck_spec":   mc.handleRenderDeckSpec,
	} {
		t.Run(name, func(t *testing.T) {
			res := mustCall(t, tool, map[string]any{"spec": spec})
			if !res.IsError {
				t.Fatal("a JSON syntax error must be an error result")
			}
			text := textContent(res)
			if strings.Contains(text, "invalid YAML") {
				t.Errorf("a JSON spec is reported as invalid YAML: %s", text)
			}
			if !strings.Contains(text, "invalid JSON at line 3, column") || !strings.Contains(text, "near") {
				t.Errorf("no line, column and excerpt in: %s", text)
			}
		})
	}
	// Flow-style YAML that is not JSON keeps working.
	if got := stringSpecFilename("{meta: {title: T}, slides: []}"); got != "spec.yaml" {
		t.Errorf("flow YAML routed to %s", got)
	}
}

// go-slide-creator-7gwi7: the DeckSpec sent as the arguments says how to wrap it.
func TestDeckSpecAsArgumentsHintsSpecWrapper(t *testing.T) {
	res := unknownArgumentsError(mcpValidateDeckSpecTool(), map[string]any{"meta": map[string]any{}, "slides": []any{}})
	if res == nil {
		t.Fatal("meta and slides must be refused as unknown arguments")
	}
	text := textContent(res)
	for _, want := range []string{`"spec"`, "DeckSpec field", "UNKNOWN_PARAMETER"} {
		if !strings.Contains(text, want) {
			t.Errorf("hint lacks %q: %s", want, text)
		}
	}
}

// go-slide-creator-2r8du: a strict output-validation refusal names the finding
// and the slide it blocks on.
func TestOutputValidationFailureNamesFindingAndSlide(t *testing.T) {
	report := &pptx.Report{Findings: []pptx.Finding{
		{Code: "OOXML_INVALID_COLOR", Severity: pptx.SeverityBlocking, Path: "ppt/slides/slide2.xml", Message: "bad srgbClr", SlideIndex: 1},
		{Code: "OTHER", Severity: pptx.SeverityWarning, Message: "ignored", SlideIndex: -1},
	}}
	err := &OutputValidationFailure{Report: report}
	for _, want := range []string{"OOXML_INVALID_COLOR", "ppt/slides/slide2.xml", "slide 2", "bad srgbClr"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err.Error(), want)
		}
	}

	spec, ds := semantic.ParseJSON([]byte(`{"meta":{"title":"T","template":"midnight-blue"},"slides":[{"kind":"title","title":"A"},{"kind":"title","title":"B"}]}`))
	if ds.HasErrors() {
		t.Fatalf("parse: %v", ds)
	}
	input, cr, cerr := semantic.Compile(spec, semantic.CompileOptions{})
	if cerr != nil {
		t.Fatalf("compile: %v", cerr)
	}
	res := buildSemanticRunFailure(input, cr, RenderResult{}, err)
	for _, d := range res.Diagnostics {
		if d.Code == string(diagnostics.CodeOutputValidationError) {
			if d.SemanticPath == "" || !strings.Contains(d.Message, "OOXML_INVALID_COLOR") {
				t.Errorf("output validation finding has no path or finding code: %+v", d)
			}
			return
		}
	}
	t.Errorf("no OUTPUT_VALIDATION_ERROR diagnostic in %+v", res.Diagnostics)
}

// go-slide-creator-r2g5g: one result carries at most 8 images; the rest is
// reachable through next_tool_call.
func TestDeckThumbnailsPagesAtEightImages(t *testing.T) {
	mkDeck := func(n, count int) *render.DeckResult {
		deck := &render.DeckResult{SlideCount: count}
		for i := 0; i < n; i++ {
			img, err := render.SlideImageFromBytes(i, syntheticSlidePNG(t, 667, 375, uint8(i)), "src")
			if err != nil {
				t.Fatal(err)
			}
			deck.Slides = append(deck.Slides, *img)
		}
		return deck
	}
	call := func(deck *render.DeckResult, args map[string]any) renderedDeckThumbnailsResponse {
		res := deckThumbnailsMCPResult(context.Background(), makeRequest(args), deck)
		return assertImageContentDeck(t, res, countImages(res))
	}

	resp := call(mkDeck(12, 12), map[string]any{"pptx_path": "/tmp/none/deck.pptx", "density": float64(60)})
	if len(resp.Slides) != 8 || len(resp.Remaining) != 4 || resp.Remaining[0] != 8 || !resp.Truncated {
		t.Fatalf("slides=%d remaining=%v truncated=%v, want 8 slides and remaining [8..11]", len(resp.Slides), resp.Remaining, resp.Truncated)
	}
	next := resp.NextToolCall
	if next == nil || next.Tool != "render_deck_thumbnails" {
		t.Fatalf("next_tool_call = %+v, want the next page", next)
	}
	if idx, _ := next.ArgsTemplate["slide_indices"].([]any); len(idx) != 4 || idx[0] != float64(8) {
		t.Errorf("next page slide_indices = %v", next.ArgsTemplate["slide_indices"])
	}

	// A deck cut at 50 slides by the render keeps the rest reachable too.
	resp = call(mkDeck(10, 60), map[string]any{"pptx_path": "/tmp/none/deck.pptx"})
	if len(resp.Slides) != 8 || len(resp.Remaining) != 52 {
		t.Errorf("slides=%d remaining=%d, want 8 and 52", len(resp.Slides), len(resp.Remaining))
	}

	// A deck that fits is delivered whole, with the review step next.
	resp = call(mkDeck(8, 8), map[string]any{"pptx_path": "/tmp/none/deck.pptx"})
	if len(resp.Slides) != 8 || len(resp.Remaining) != 0 || resp.Truncated {
		t.Errorf("a deck of 8 was paged: slides=%d remaining=%v", len(resp.Slides), resp.Remaining)
	}

	// The caller who sets max_slides chose its own size.
	deck := mkDeck(10, 20)
	deck.Truncated = true
	resp = call(deck, map[string]any{"pptx_path": "/tmp/none/deck.pptx", "max_slides": float64(10)})
	if len(resp.Slides) != 10 || len(resp.Remaining) != 0 {
		t.Errorf("explicit max_slides was paged: slides=%d remaining=%v", len(resp.Slides), resp.Remaining)
	}
}

func countImages(res *mcp.CallToolResult) int {
	n := 0
	for _, c := range res.Content {
		if _, ok := c.(mcp.ImageContent); ok {
			n++
		}
	}
	return n
}

// go-slide-creator-1oq7q: base_dir given to validate_deck_spec is kept by the
// stored deck, so render_deck_spec by deck_id resolves relative images.
func TestStoredDeckKeepsBaseDirFromValidate(t *testing.T) {
	dir := t.TempDir()
	pngBytes := distinctPNG(t)
	if err := os.WriteFile(filepath.Join(dir, "photo.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t, withDeckHandles())
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{
		"spec":     imageCaseSpec(map[string]any{"path": "photo.png"}),
		"base_dir": dir,
	}))
	if env.DeckID == "" {
		t.Fatalf("validate returned no deck_id: %+v", env)
	}
	out := renderDeckSpecCall(t, mc, map[string]any{"deck_id": env.DeckID})
	if !out.Success {
		t.Fatalf("render by deck_id lost base_dir: %s %+v", out.Error, out.Diagnostics)
	}
	if !embedsBytes(pptxParts(t, out.PptxPath), pngBytes) {
		t.Error("the deck does not embed the relative image's bytes")
	}
}
