package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

const publicationSpec = `{"meta":{"title":"Quarterly Review","template":"midnight-blue"},"slides":[{"id":"intro","kind":"title","title":"Quarterly Review","subtitle":"FY26 Q2"},{"id":"costs","kind":"closing","title":"Questions","notes":"Original notes"}]}`

func publicationEdit(first renderDeckSpecResponse, path, value string) map[string]any {
	return map[string]any{
		"deck_id": first.DeckID, "expected_revision": first.Revision, "output_filename": "shared.pptx",
		"patch": []any{map[string]any{"op": "replace", "path": path, "value": value}},
	}
}

func TestSemanticPublicationRejectsStaleWriter(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()
	first := renderDeckSpec(t, mc, map[string]any{"spec": publicationSpec})
	started, resume, paused := pausePublicationLog(t, "deck render started")
	loser := asyncPublication(paused, mc.handleRenderDeckSpec, publicationEdit(first, "/slides/0/subtitle", "Losing revision"))
	waitPublication(t, started)
	winner := renderDeckSpec(t, mc, publicationEdit(first, "/slides/0/subtitle", "Winning revision"))
	resume()
	requirePublicationError(t, waitPublication(t, loser), "STALE_REVISION")
	if actual := sha256OfFile(t, winner.PptxPath); actual != winner.ContentHash {
		t.Fatalf("stale request overwrote winner bytes: %s != %s", actual, winner.ContentHash)
	}
	live, _ := mc.deckHandles.Load(first.DeckID)
	if live == nil || live.Revision != first.Revision+1 || live.Revision != winner.Revision ||
		live.RenderedPptx != winner.PptxPath || !bytes.Contains(live.Spec, []byte("Winning revision")) ||
		len(live.Revisions) != 2 || !bytes.Equal(live.Revisions[1].Spec, live.Spec) ||
		!slices.Equal(live.Rendered.renderKeys(), renderedSlideKeys(winner.PptxPath)) {
		t.Fatalf("handle and history disagree with winner: %+v", live)
	}
	requireRenderGate(t, winner)
	if got := len(mc.validatedRuns.entries); got != 2 {
		t.Errorf("expected two committed renders in cache, got %d", got)
	}
}

func TestSemanticPublicationFailureKeepsPriorRevision(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()
	first := renderDeckSpec(t, mc, map[string]any{"spec": publicationSpec})
	before, _ := mc.deckHandles.Load(first.DeckID)
	// An existing directory makes rename fail after the candidate renders.
	path := filepath.Join(mc.outputDir, "shared.pptx")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	requirePublicationError(t, mustCall(t, mc.handleRenderDeckSpec, publicationEdit(first, "/slides/0/subtitle", "Refused revision")), "publish deck")
	after, _ := mc.deckHandles.Load(first.DeckID)
	if before != after || len(mc.validatedRuns.entries) != 1 {
		t.Fatal("failed publication changed the handle or render cache")
	}
	requireRenderGate(t, first)
}

func TestSemanticDryRunPublishesOnlyPreview(t *testing.T) {
	for _, mode := range []string{"cold", "exact", "notes"} {
		t.Run(mode, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			mc.validatedRuns = newValidatedRunStore()
			first := renderDeckSpec(t, mc, map[string]any{"spec": publicationSpec, "output_filename": "shared.pptx"})
			before, _ := mc.deckHandles.Load(first.DeckID)
			args := publicationMode(first, mode)
			args["dry_run"] = true
			runs := generationRuns.Load()
			preview := renderDeckSpec(t, mc, args)
			wantRuns := int64(0)
			if mode == "cold" {
				wantRuns = 1
			}
			if preview.PptxPath == first.PptxPath || preview.Revision != first.Revision ||
				sha256OfFile(t, preview.PptxPath) != preview.ContentHash ||
				sha256OfFile(t, first.PptxPath) != first.ContentHash ||
				generationRuns.Load()-runs != wantRuns {
				t.Fatalf("invalid %s preview: %+v", mode, preview)
			}
			if mode == "notes" && !bytes.Contains(pptxParts(t, preview.PptxPath)["ppt/notesSlides/notesSlide2.xml"], []byte("Edited notes")) {
				t.Fatal("preview omitted patched notes")
			}
			after, _ := mc.deckHandles.Load(first.DeckID)
			if after != before || len(mc.validatedRuns.entries) != 1 {
				t.Fatal("dry run changed the handle, its history, or the render cache")
			}
			if preview.ContentHash != first.ContentHash {
				if _, known := lookupDeterministicGate(preview.ContentHash); known {
					t.Fatal("dry run recorded a publication gate")
				}
			}
			requireRenderGate(t, first)
			delete(args, "dry_run")
			real := renderDeckSpec(t, mc, args)
			if real.PptxPath != first.PptxPath || sha256OfFile(t, real.PptxPath) != real.ContentHash || !real.Overwrote {
				t.Fatalf("explicit publication did not replace shared output: %+v", real)
			}
			requireRenderGate(t, real)
		})
	}
}

func TestSemanticPublicationCancellation(t *testing.T) {
	for _, mode := range []string{"exact", "notes", "cold"} {
		t.Run(mode, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			mc.validatedRuns = newValidatedRunStore()
			first := renderDeckSpec(t, mc, map[string]any{"spec": publicationSpec})
			before, _ := mc.deckHandles.Load(first.DeckID)
			args := publicationMode(first, mode)
			path := filepath.Join(mc.outputDir, "shared.pptx")
			runs := generationRuns.Load()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			res, err := mc.handleRenderDeckSpec(ctx, makeRequest(args))
			if err != nil {
				t.Fatal(err)
			}
			requirePublicationError(t, res, "context canceled")
			if generationRuns.Load() != runs {
				t.Fatal("pre-canceled request generated a deck")
			}

			unlock := holdPublication(t, path)
			ctx, cancel = context.WithCancel(context.Background())
			defer cancel()
			waiter := asyncPublication(ctx, mc.handleRenderDeckSpec, args)
			waitForPublicationLock(t, path)
			cancel()
			// Cancellation must return while the other writer still holds the lock.
			requirePublicationError(t, waitPublication(t, waiter), "context canceled")
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("canceled render changed the destination: %v", err)
			}
			after, _ := mc.deckHandles.Load(first.DeckID)
			if after != before || len(mc.validatedRuns.entries) != 1 {
				t.Fatal("canceled render changed the revision or cache")
			}
			requireRenderGate(t, first)
			unlock()
			if got := renderDeckSpec(t, mc, args); got.PptxPath != path {
				t.Fatalf("retry wrote %s, want %s", got.PptxPath, path)
			}
		})
	}
}

func TestSemanticPublicationBindsEvidenceToArtifact(t *testing.T) {
	for _, mode := range []string{"cold", "cached"} {
		t.Run(mode, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			aSpec := publicationSpec
			bSpec := strings.Replace(pitchSpec(`,"template":"warm-coral"`), `{"kind":"closing"`, `{"id":"margin","kind":"closing"`, 1)
			if mode == "cached" {
				mc.validatedRuns = newValidatedRunStore()
				mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": aSpec})
				mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": bSpec})
			}
			runs := generationRuns.Load()
			path := filepath.Join(mc.outputDir, "shared.pptx")
			started, resume, paused := pausePublicationLog(t, "deck render finished")
			task := asyncPublication(paused, mc.handleRenderDeckSpec, map[string]any{"spec": aSpec, "output_filename": "shared.pptx", "new_deck": true})
			waitPublication(t, started)
			aBytes, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			b := renderDeckSpec(t, mc, map[string]any{"spec": bSpec, "output_filename": "shared.pptx", "new_deck": true})
			resume()
			aResult := waitPublication(t, task)
			var a renderDeckSpecResponse
			structuredInto(t, aResult.StructuredContent, &a)
			if !a.Success || a.ContentHash == b.ContentHash || a.DeckID == b.DeckID {
				t.Fatalf("renders are not distinct: %v vs %v", a.ContentHash, b.ContentHash)
			}
			if slices.Equal(a.DeterministicBlockingReasons, b.DeterministicBlockingReasons) {
				t.Fatalf("fixture needs different publication gates: %v", a.DeterministicBlockingReasons)
			}
			savedA := filepath.Join(t.TempDir(), "first.pptx")
			if err := os.WriteFile(savedA, aBytes, 0o600); err != nil {
				t.Fatal(err)
			}
			for _, item := range []struct {
				res      renderDeckSpecResponse
				path, id string
			}{{a, savedA, "costs"}, {b, path, "margin"}} {
				if sha256OfFile(t, item.path) != item.res.ContentHash {
					t.Fatalf("response hash does not match %s", item.path)
				}
				refs := slideRefsForPptx(item.path)
				if len(refs) != item.res.SlideCount || refs[len(refs)-1].ID != item.id {
					t.Errorf("artifact %s got slide refs %v, want %s", item.res.ContentHash, refs, item.id)
				}
				requireRenderGate(t, item.res)
				h, _ := mc.deckHandles.Load(item.res.DeckID)
				if h == nil || !slices.Equal(h.Rendered.renderKeys(), renderedSlideKeys(item.path)) {
					t.Errorf("render keys did not follow %s", item.res.ContentHash)
				}
			}
			if mode == "cached" && runs != generationRuns.Load() {
				t.Fatal("warm render performed generation")
			}
		})
	}
}

func TestRawPublicationChecksSourceAndRename(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	first := renderDeckSpec(t, mc, map[string]any{"spec": publicationSpec})
	generate := func(args map[string]any) JSONOutput {
		t.Helper()
		res := mustCall(t, mc.handleGenerate, args)
		if res.IsError {
			t.Fatalf("raw generation failed: %s", resultText(res))
		}
		var out JSONOutput
		structuredInto(t, res.StructuredContent, &out)
		return out
	}
	original := generate(map[string]any{"deck_id": first.DeckID, "output_filename": "shared.pptx"})
	h, _ := mc.deckHandles.Load(original.DeckID)
	if h == nil {
		t.Fatal("no raw deck handle")
	}
	args := map[string]any{"deck_id": original.DeckID, "output_filename": "shared.pptx"}
	unlock := holdPublication(t, original.OutputPath)
	concurrent := asyncPublication(context.Background(), mc.handleGenerate, args)
	waitForPublicationLock(t, original.OutputPath)
	next := bytes.Replace(h.RawPresentation, []byte("Quarterly Review"), []byte("Updated Raw Deck"), 1)
	if !mc.deckHandles.UpdateRaw(original.DeckID, h.RawPresentation, next) {
		t.Fatal("could not update raw deck while the previous request waited")
	}
	unlock()
	requirePublicationError(t, waitPublication(t, concurrent), "STALE_REVISION")
	if got := sha256OfFile(t, original.OutputPath); got != original.ContentHash {
		t.Fatalf("stale raw generation changed %s: %s", original.OutputPath, got)
	}
	curr, _ := mc.deckHandles.Load(original.DeckID)
	if curr == nil || !bytes.Equal(curr.RawPresentation, next) {
		t.Fatal("stale generation changed raw handle")
	}

	failPath := filepath.Join(mc.outputDir, "directory.pptx")
	if err := os.Mkdir(failPath, 0o755); err != nil {
		t.Fatal(err)
	}
	requirePublicationError(t, mustCall(t, mc.handleGenerate, map[string]any{
		"deck_id": original.DeckID, "output_filename": filepath.Base(failPath),
	}), "publish deck")
	after, _ := mc.deckHandles.Load(original.DeckID)
	if curr != after {
		t.Fatal("failed raw publication changed handle")
	}
	got := generate(args)
	if got.DeckID != original.DeckID || sha256OfFile(t, got.OutputPath) != got.ContentHash || got.ContentHash == original.ContentHash {
		t.Fatalf("raw retry failed to publish its new revision: %+v", got)
	}
}

func TestSemanticPrivateTemplateReturnName(t *testing.T) {
	dir := t.TempDir()
	template, err := os.ReadFile("../../tests/quality/fixtures/portability/templates/portability-4x3.pptx")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Brand.pptx", "Override.pptx"} {
		if err := os.WriteFile(filepath.Join(dir, name), template, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()
	spec := strings.Replace(publicationSpec, `,"template":"midnight-blue"`, "", 1)
	render := func(args map[string]any, want string) renderDeckSpecResponse {
		t.Helper()
		result := mustCall(t, mc.handleRenderDeckSpec, args)
		if result.IsError {
			t.Fatalf("render failed: %s", resultText(result))
		}
		if strings.Contains(string(structuredBytes(t, result)), filepath.Base(dir)+"/") ||
			bytes.Contains(structuredBytes(t, result), []byte(dir)) {
			t.Fatalf("render exposed its private template directory: %s", resultText(result))
		}
		var out renderDeckSpecResponse
		structuredInto(t, result.StructuredContent, &out)
		if !out.Success || out.Template != want {
			t.Fatalf("template = %q, want %q (error %q)", out.Template, want, out.Error)
		}
		return out
	}
	first := render(map[string]any{"spec": spec, "base_dir": dir, "template_path": "Brand.pptx"}, "Brand.pptx")
	runs := generationRuns.Load()
	render(map[string]any{"deck_id": first.DeckID}, "Brand.pptx")
	if generationRuns.Load() != runs {
		t.Fatal("stored private template render did not hit the cache")
	}
	render(map[string]any{"deck_id": first.DeckID, "template_path": "Override.pptx"}, "Override.pptx")
	render(map[string]any{"deck_id": first.DeckID}, "Brand.pptx")
}

func publicationMode(first renderDeckSpecResponse, mode string) map[string]any {
	switch mode {
	case "cold":
		return publicationEdit(first, "/slides/0/subtitle", "Edited subtitle")
	case "notes":
		return publicationEdit(first, "/slides/1/notes", "Edited notes")
	default:
		return map[string]any{"deck_id": first.DeckID, "output_filename": "shared.pptx"}
	}
}

func requireRenderGate(t *testing.T, res renderDeckSpecResponse) {
	t.Helper()
	reasons, ok := lookupDeterministicGate(res.ContentHash)
	if !ok || !slices.Equal(reasons, res.DeterministicBlockingReasons) {
		t.Fatalf("gate for %s is %v, %v, want %v", res.ContentHash, reasons, ok, res.DeterministicBlockingReasons)
	}
}

func requirePublicationError(t *testing.T, result *mcp.CallToolResult, want string) {
	t.Helper()
	if result == nil || !result.IsError || !strings.Contains(resultText(result), want) {
		t.Fatalf("expected %q, got %+v", want, result)
	}
}

func asyncPublication(ctx context.Context, handler func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error), args map[string]any) <-chan *mcp.CallToolResult {
	done := make(chan *mcp.CallToolResult, 1)
	go func() {
		out, _ := handler(ctx, makeRequest(args))
		done <- out
	}()
	return done
}

func waitPublication[T any](t *testing.T, done <-chan T) T {
	t.Helper()
	select {
	case out := <-done:
		return out
	case <-time.After(40 * time.Second):
		t.Fatal("publication did not reach the expected stage")
		var zero T
		return zero
	}
}

func holdPublication(t *testing.T, path string) func() {
	t.Helper()
	unlock := sync.OnceFunc(lockOutputPath(path))
	t.Cleanup(unlock)
	return unlock
}

func waitForPublicationLock(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		outputPathLocks.mu.Lock()
		l := outputPathLocks.locks[path]
		waiting := l != nil && l.refs > 1
		outputPathLocks.mu.Unlock()
		if waiting {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("request did not wait for the publication lock")
}

type publicationLogContext struct{}

type publicationLogHandler struct {
	slog.Handler
	pause func(context.Context, slog.Record)
}

func (l publicationLogHandler) Handle(ctx context.Context, r slog.Record) error {
	l.pause(ctx, r)
	return nil
}

func pausePublicationLog(t *testing.T, event string) (<-chan struct{}, func(), context.Context) {
	t.Helper()
	started, resume := make(chan struct{}), make(chan struct{})
	unpause := sync.OnceFunc(func() { close(resume) })
	t.Cleanup(unpause)
	logger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(logger) })
	slog.SetDefault(slog.New(publicationLogHandler{
		Handler: slog.NewTextHandler(io.Discard, nil),
		pause: func(ctx context.Context, r slog.Record) {
			if r.Message == event && ctx.Value(publicationLogContext{}) == true {
				close(started)
				<-resume
			}
		},
	}))
	return started, unpause, context.WithValue(context.Background(), publicationLogContext{}, true)
}

func TestSemanticPreviewReviewOffersPinnedPublication(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	first := renderDeckSpec(t, mc, map[string]any{"spec": publicationSpec})
	args := publicationEdit(first, "/slides/0/subtitle", "Reviewed preview")
	delete(args, "expected_revision")
	args["dry_run"] = true
	preview := renderDeckSpec(t, mc, args)

	slides := make([]any, 2)
	var images []string
	for i, name := range []string{"first", "second"} {
		path := filepath.Join(t.TempDir(), name+".png")
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		images = append(images, path)
		slides[i] = map[string]any{"index": i, "verdict": "approved", "image_path": path}
	}
	stubRenderCache(t, images)
	res := mustCall(t, handleSubmitVisualReview, map[string]any{
		"pptx_path": preview.PptxPath, "pptx_revision": preview.ContentHash, "slides": slides,
	})
	var out submitVisualReviewOutput
	structuredInto(t, res.StructuredContent, &out)
	if out.Status != visualReviewPreviewStatus || !out.PreviewOnly || out.Publishable == nil || *out.Publishable ||
		out.Revision != preview.ContentHash || !out.Evidence.Approved || out.NextToolCall == nil ||
		out.DeliveryAdvice == nil || out.DeliveryAdvice.Code != "save_preview" || !strings.Contains(out.DeliveryAdvice.Message, "next_tool_call") {
		t.Fatalf("invalid preview review: %+v", out)
	}
	otherSession := submitVisualReviewOutput{
		Status: visualReviewCompleteStatus, PPTXPath: preview.PptxPath, ArtifactSHA256: preview.ContentHash,
	}
	markPreviewReview(thumbnailSessionContext(t, "other-reviewer"), &otherSession)
	if otherSession.NextToolCall != nil || otherSession.DeliveryAdvice == nil ||
		strings.Contains(otherSession.DeliveryAdvice.Message, "next_tool_call") {
		t.Fatalf("another session received replay guidance: %+v", otherSession)
	}
	replay := out.NextToolCall.ArgsTemplate
	if out.NextToolCall.Tool != "render_deck_spec" || replay["dry_run"] != false ||
		replay["expected_revision"] != float64(first.Revision) || replay["deck_id"] != first.DeckID {
		t.Fatalf("invalid replay: %+v", out.NextToolCall)
	}
	saved := renderDeckSpec(t, mc, replay)
	if !saved.Stored || saved.PptxPath == preview.PptxPath || saved.Revision != first.Revision+1 {
		t.Fatalf("replay did not publish the previewed patch: %+v", saved)
	}
	res = mustCall(t, handleSubmitVisualReview, map[string]any{
		"pptx_path": saved.PptxPath, "pptx_revision": saved.ContentHash, "slides": slides,
	})
	out = submitVisualReviewOutput{}
	structuredInto(t, res.StructuredContent, &out)
	if out.PreviewOnly || out.Status != visualReviewCompleteStatus || out.Publishable == nil || !*out.Publishable {
		t.Fatalf("invalid saved review: %+v", out)
	}
}
