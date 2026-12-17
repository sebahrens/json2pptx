package main

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestPaginatedDeckUsesPhysicalSlideIdentities(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()
	spec := map[string]any{
		"meta": map[string]any{"title": "Ledger totals", "template": "atlas-multimaster", "allow_placeholder_text": true},
		"slides": []any{
			map[string]any{"id": "ledger", "kind": "raw_json2pptx", "slide": continuationDeck(t, 40).Slides[0]},
			map[string]any{"id": "totals", "kind": "closing", "title": "Closing totals"},
		},
	}
	first := renderDeckSpec(t, mc, map[string]any{"spec": spec})
	wantIDs := []string{"ledger", "ledger~2", "ledger~3", "totals"}
	if !first.Success || first.SlideCount != len(wantIDs) || len(first.Slides) != len(wantIDs) {
		t.Fatalf("render TOC = %+v, page count = %d, diagnostics = %+v", first.Slides, first.SlideCount, first.Diagnostics)
	}
	for i, id := range wantIDs {
		ref := first.Slides[i]
		if ref.ID != id || ref.Index != i || ref.SlideNumber != i+1 {
			t.Errorf("page %d = %+v, want %s", i+1, ref, id)
		}
		if index, err := slideIDIndex(first.PptxPath, id); err != nil || index != i {
			t.Errorf("slide %q = %d, %v, want %d", id, index, err, i)
		}
	}
	pageTwo := testutil.ReadZipEntry(t, first.PptxPath, testutil.SlidePath(2))
	last := testutil.ReadZipEntry(t, first.PptxPath, testutil.SlidePath(4))
	if !strings.Contains(string(pageTwo), "ROW-14") || !strings.Contains(string(last), "Closing totals") {
		t.Fatal("table continuation or closing text is missing from its physical slide")
	}

	before := generationRuns.Load()
	cached := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "cached-ledger.pptx"})
	if generationRuns.Load() != before || !slices.Equal(cached.Slides, first.Slides) || len(cached.ChangedSlides) != 0 {
		t.Fatalf("cached render TOC = %+v, changed = %v, generations = %d", cached.Slides, cached.ChangedSlides, generationRuns.Load()-before)
	}
	changed := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID,
		"patch": []any{map[string]any{"op": "replace", "path": "/slides/totals/title", "value": "Updated totals"}}})
	if !slices.Equal(changed.ChangedSlides, []int{3}) {
		t.Fatalf("changed_slides = %v; want only physical page 4", changed.ChangedSlides)
	}
	if call := changed.NextToolCall; call == nil || call.Tool != "render_deck_thumbnails" ||
		!slices.Equal(gotThumbnailIndices(t, call.ArgsTemplate), []int{3}) {
		t.Fatalf("next tool call = %+v, want review of page 4", call)
	}

	t.Run("CLI sidecar", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "ledger.pptx")
		data, err := json.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".json", data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, stderr, _ := cliRun(t, nil, "semantic", "render", path+".json", "--out", path, "--templates-dir", "../../templates")
		if index, err := slideIDIndex(path, "totals"); err != nil || index != 3 {
			t.Fatalf("sidecar totals = %d, %v, want 3; CLI stderr %s", index, err, stderr)
		}
	})

	t.Run("thumbnail pixels", func(t *testing.T) {
		if testing.Short() {
			t.Skip("render integration skipped in -short mode")
		}
		testutil.RequireRenderTools(t)
		selected := renderRevisionThumbnails(t, mc, cached.PptxPath, []any{"totals", "ledger~2"}, 2)
		numeric := renderRevisionThumbnails(t, mc, cached.PptxPath, []any{1.0, 3.0}, 2)
		if selected[0].ID != "ledger~2" || selected[1].ID != "totals" ||
			selected[0].ContentHash != numeric[0].ContentHash || selected[1].ContentHash != numeric[1].ContentHash ||
			selected[0].ContentHash == selected[1].ContentHash {
			t.Fatalf("by ID = %+v, by physical index = %+v", selected, numeric)
		}
	})
}

func gotThumbnailIndices(t *testing.T, args map[string]any) []int {
	t.Helper()
	got, _, err := slideIndicesArg(makeRequest(args))
	if err != nil {
		t.Fatalf("invalid thumbnail args %v: %s", args, resultText(err))
	}
	return got
}

func renderRevisionThumbnails(t *testing.T, mc *mcpConfig, path string, indices []any, n int) []renderedSlideMeta {
	t.Helper()
	args := map[string]any{"pptx_path": path}
	if indices != nil {
		args["slide_indices"] = indices
	}
	return assertImageContentDeck(t, mustCall(t, mc.handleRenderDeckThumbnails, args), n).Slides
}

func writeRevisionImage(t *testing.T, path string, col color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 144, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 144; x++ {
			img.SetRGBA(x, y, col)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRenderRevisionTracksChangedLinkedMedia(t *testing.T) {
	dir := t.TempDir()
	shared, unique := filepath.Join(dir, "shared.png"), filepath.Join(dir, "unique.png")
	writeRevisionImage(t, shared, color.RGBA{R: 170, A: 255})
	writeRevisionImage(t, unique, color.RGBA{G: 170, A: 255})
	spec := imageCaseSpec(map[string]any{"path": "shared.png"})
	slides := spec["slides"].([]any)
	for _, photo := range []struct{ id, path string }{{"second", "shared.png"}, {"third", "unique.png"}} {
		slides = append(slides, map[string]any{"kind": "image_case", "id": photo.id, "title": photo.id + " image",
			"image": map[string]any{"path": photo.path}, "body": "An image for this part of the deck."})
	}
	spec["slides"] = slides
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()
	first := renderDeckSpec(t, mc, map[string]any{"spec": spec, "base_dir": dir, "output_filename": "media-first.pptx"})
	if !first.Success || first.SlideCount != 3 {
		t.Fatalf("first render: %+v", first)
	}
	noOp := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID})
	if !noOp.Success || noOp.Revision != first.Revision || len(noOp.ChangedSlides) != 0 || noOp.NextToolCall == nil || noOp.NextToolCall.Tool != "render_deck_thumbnails" || noOp.NextToolCall.ArgsTemplate["pptx_path"] != noOp.PptxPath {
		t.Fatalf("same media render: revision %d, changed %v, next %+v", noOp.Revision, noOp.ChangedSlides, noOp.NextToolCall)
	}

	writeRevisionImage(t, unique, color.RGBA{B: 170, A: 255})
	edited := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "media-edited.pptx"})
	if !edited.Success || edited.Revision != first.Revision || edited.ContentHash == first.ContentHash || !slices.Equal(edited.ChangedSlides, []int{2}) {
		t.Fatalf("same-path media replacement: revision %d, changed %v, hash %s", edited.Revision, edited.ChangedSlides, edited.ContentHash)
	}
	if call := edited.NextToolCall; call == nil || call.Tool != "render_deck_thumbnails" ||
		!slices.Equal(gotThumbnailIndices(t, call.ArgsTemplate), []int{2}) {
		t.Fatalf("next tool call = %+v, want a thumbnail of slide 2", call)
	}

	writeRevisionImage(t, shared, color.RGBA{R: 55, B: 180, A: 255})
	sharedEdit := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "media-shared.pptx"})
	if !sharedEdit.Success || !slices.Equal(sharedEdit.ChangedSlides, []int{0, 1}) {
		t.Fatalf("shared image replacement: changed %v, error %s", sharedEdit.ChangedSlides, sharedEdit.Error)
	}
	notes := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID,
		"patch": notesPatchOps(map[string]string{"/slides/third/notes": "Review this image."})})
	if !notes.Success || len(notes.ChangedSlides) != 0 || changeOf(notes.SlideChanges, "third") != slideChangeNotesOnly {
		t.Fatalf("notes-only change: %+v", notes.SlideChanges)
	}
	moved := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID,
		"patch": []any{map[string]any{"op": "move", "from": "/slides/third", "path": "/slides/1"}}})
	if !moved.Success || len(moved.ChangedSlides) != 0 || changeOf(moved.SlideChanges, "third") != slideChangeMoved {
		t.Fatalf("position-only change: %+v", moved.SlideChanges)
	}

	t.Run("thumbnail pixels", func(t *testing.T) {
		if testing.Short() {
			t.Skip("render integration skipped in -short mode")
		}
		testutil.RequireRenderTools(t)
		before := renderRevisionThumbnails(t, mc, first.PptxPath, nil, 3)
		after := renderRevisionThumbnails(t, mc, edited.PptxPath, nil, 3)
		for i := range before {
			if same := before[i].ContentHash == after[i].ContentHash; same != (i != 2) {
				t.Errorf("slide %d hash %s -> %s", i, before[i].ContentHash, after[i].ContentHash)
			}
		}
	})
}

func TestDeckRevisionPreservesEstablishedAssetRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	picA := distinctPNG(t)
	if err := os.WriteFile(filepath.Join(a, "photo.png"), picA, 0o600); err != nil {
		t.Fatal(err)
	}
	writeRevisionImage(t, filepath.Join(b, "photo.png"), color.RGBA{G: 170, A: 255})
	mc := newTestMC(t, withDeckHandles())
	first := renderDeckSpec(t, mc, map[string]any{"spec": imageCaseSpec(map[string]any{"path": "photo.png"}), "base_dir": a})
	if !first.Success || !embedsBytes(pptxParts(t, first.PptxPath), picA) {
		t.Fatalf("initial render failed to embed first root's photo: %v", first.Error)
	}
	rebound := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID, "base_dir": b}))
	if !rebound.OK || rebound.Revision != first.Revision+1 {
		t.Fatalf("rebound root: ok=%v, revision=%d, findings=%+v", rebound.OK, rebound.Revision, rebound.Findings)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(b, alias); err != nil {
		t.Fatal(err)
	}
	sameRoot := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID, "base_dir": alias}))
	if !sameRoot.OK || sameRoot.Revision != rebound.Revision {
		t.Fatalf("normalized root changed revision: %+v", sameRoot)
	}
	stale := mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID,
		"expected_revision": first.Revision, "patch": notesPatchOps(map[string]string{"/slides/0/notes": "Stale edit."})})
	if !stale.IsError || !strings.Contains(resultText(stale), "STALE_REVISION") {
		t.Fatalf("edit at old root revision was accepted: %s", resultText(stale))
	}
	restored := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "restore": first.Revision})
	if !restored.Success || restored.Revision != rebound.Revision+1 || !embedsBytes(pptxParts(t, restored.PptxPath), picA) {
		t.Fatalf("restored render: revision=%d, error=%s", restored.Revision, restored.Error)
	}
}

func TestInvalidRestoreSuggestsSafeHistoryRead(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	first := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": revisionTestSpec}))
	for _, tc := range []struct {
		tool mcp.Tool
		call func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
	}{
		{mcpValidateDeckSpecTool(), mc.handleValidateDeckSpec},
		{mcpExplainDeckSpecTool(), mc.handleExplainDeckSpec},
		{mcpRenderDeckSpecTool(), mc.handleRenderDeckSpec},
	} {
		t.Run(tc.tool.Name, func(t *testing.T) {
			props := tc.tool.InputSchema.Properties["restore"].(map[string]any)
			if n, ok := numericValue(props["minimum"]); props["type"] != "integer" || !ok || n != 1 {
				t.Errorf("restore schema = %v, want integer with minimum 1", props)
			}
			for _, revision := range []float64{1.8, 99} {
				result := mustCall(t, tc.call, map[string]any{"deck_id": first.DeckID, "restore": revision,
					"patch": notesPatchOps(map[string]string{"/slides/0/notes": "Do not replay."})})
				if !result.IsError {
					t.Fatalf("invalid restore %v accepted: %s", revision, resultText(result))
				}
				var env deckSpecEnvelopeResponse
				structuredInto(t, result.StructuredContent, &env)
				if len(env.Findings) != 1 || env.Findings[0].NextToolCall == nil {
					t.Fatalf("invalid restore findings = %+v", env.Findings)
				}
				call := env.Findings[0].NextToolCall
				if call.Tool != "validate_deck_spec" || len(call.ArgsTemplate) != 2 ||
					call.ArgsTemplate["read"] != "history" || call.ArgsTemplate["deck_id"] != first.DeckID {
					t.Fatalf("restore recovery = %+v", call)
				}
				replayed := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, call.ArgsTemplate))
				if !replayed.OK || replayed.Revision != first.Revision || len(replayed.Revisions) != 1 {
					t.Fatalf("history lookup = %+v", replayed)
				}
			}
		})
	}
}
