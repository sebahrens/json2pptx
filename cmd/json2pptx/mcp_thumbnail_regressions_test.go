package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/visualqa"
)

func thumbnailInputSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	tool := mcpRenderDeckThumbnailsTool()
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	return compileToolInputSchema(t, tool.Name, raw)
}

type thumbnailTestSession struct {
	server.ClientSession
	id string
}

func (s thumbnailTestSession) SessionID() string { return s.id }

func thumbnailSessionContext(t *testing.T, name string) context.Context {
	t.Helper()
	srv := server.NewMCPServer("thumbnail-test", "1")
	return srv.WithContext(context.Background(), thumbnailTestSession{id: t.Name() + name})
}

func thumbnailFixture(t *testing.T, path string, count int) (string, *render.DeckResult) {
	t.Helper()
	sha, err := render.HashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	deck := &render.DeckResult{SlideCount: count}
	for i := 0; i < count; i++ {
		img, err := render.SlideImageFromBytes(i, syntheticSlidePNG(t, 100, 60, uint8(i)), sha)
		if err != nil {
			t.Fatal(err)
		}
		deck.Slides = append(deck.Slides, *img)
	}
	return sha, deck
}

type cancelThumbnailAssembly struct {
	context.Context
	remaining int
}

func (c *cancelThumbnailAssembly) Err() error {
	c.remaining--
	if c.remaining <= 0 {
		return context.Canceled
	}
	return nil
}

func TestThumbnailCancellationDoesNotCommitEvidence(t *testing.T) {
	isolateShownImages(t)
	path := filepath.Join(t.TempDir(), "slides.pptx")
	if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
		t.Fatal(err)
	}
	sha, deck := thumbnailFixture(t, path, 2)
	args := map[string]any{"pptx_path": path, argChangedOnly: true}
	for _, tc := range []struct {
		name string
		at   int
	}{
		{"between images", 3},
		{"after assembling images", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := thumbnailSessionContext(t, tc.name)
			res := deckThumbnailsMCPResult(&cancelThumbnailAssembly{Context: ctx, remaining: tc.at}, makeRequest(args), deck)
			if !res.IsError || !strings.Contains(textContent(res), "CANCELLED") {
				t.Fatalf("expected cancellation: %s", textContent(res))
			}
			key := thumbnailReviewKey{thumbnailSession(ctx), sha}
			hashes, _ := heldThumbnailHashes(ctx, path)
			if missing := thumbnailReviewMissing(key, 2, nil); len(missing) != 2 || len(hashes) != 0 || len(deliveredThumbHashes(ctx)) != 0 {
				t.Fatalf("cancelled response recorded delivery: missing=%v, carried=%v", missing, hashes)
			}
			shownImages.mu.Lock()
			shown := len(shownImages.entries[sha])
			shownImages.mu.Unlock()
			if shown != 0 {
				t.Fatalf("cancelled response recorded %d shown image hashes", shown)
			}
		})
	}
	ctx := thumbnailSessionContext(t, "retry")
	res := deckThumbnailsMCPResult(&cancelThumbnailAssembly{Context: ctx, remaining: 3}, makeRequest(args), deck)
	if !res.IsError {
		t.Fatal("expected cancellation before retry")
	}
	resp := assertImageContentDeck(t, deckThumbnailsMCPResult(ctx, makeRequest(args), deck), 2)
	if len(resp.Remaining) != 0 || resp.NextToolCall.Tool != "submit_visual_review" {
		t.Fatalf("successful retry lost coverage: %+v", resp)
	}
	resp = heldThumbnailResponse(t, deckThumbnailsMCPResult(ctx, makeRequest(args), deck))
	if len(resp.Slides) != 2 || !resp.Slides[0].Unchanged || !resp.Slides[1].Unchanged {
		t.Fatalf("successful delivery was not tracked: %+v", resp.Slides)
	}
}

func TestThumbnailNextCallCarriesOnlySessionHashes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slides.pptx")
	if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
		t.Fatal(err)
	}
	_, deck := thumbnailFixture(t, path, 2)
	a, b := thumbnailSessionContext(t, "-a"), thumbnailSessionContext(t, "-b")
	first := &render.DeckResult{SlideCount: deck.SlideCount, Selected: []int{0}, Slides: deck.Slides[:1]}
	assertImageContentDeck(t, deckThumbnailsMCPResult(a, makeRequest(map[string]any{"pptx_path": path}), first), 1)
	own := nextCallRenderThumbnails(a, path, nil).ArgsTemplate
	resp := heldThumbnailResponse(t, deckThumbnailsMCPResult(a, makeRequest(own), first))
	if !resp.Slides[0].Unchanged {
		t.Fatal("the original session should skip its held image")
	}
	other := nextCallRenderThumbnails(b, path, []int{1}).ArgsTemplate
	if other[argKnownHashes] != nil {
		t.Fatalf("second session inherited held hashes: %v", other)
	}
	second := &render.DeckResult{SlideCount: deck.SlideCount, Selected: []int{1}, Slides: deck.Slides[1:]}
	resp = assertImageContentDeck(t, deckThumbnailsMCPResult(b, makeRequest(other), second), 1)
	if !slices.Equal(resp.Remaining, []int{0}) {
		t.Fatalf("second session inherited coverage: %v", resp.Remaining)
	}
	other[argKnownHashes] = []string{deck.Slides[0].ContentHash}
	resp = heldThumbnailResponse(t, deckThumbnailsMCPResult(b, makeRequest(other), first))
	if !resp.Slides[0].Unchanged || len(resp.Remaining) != 0 {
		t.Fatal("explicit caller-held hashes should still count")
	}
}

func TestSingleSlideEvidenceUsesConverterDigest(t *testing.T) {
	isolateShownImages(t)
	path := filepath.Join(t.TempDir(), "slides.pptx")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	source, deck := thumbnailFixture(t, path, 1)
	replacement := path + ".replacement"
	if err := os.WriteFile(replacement, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	current, err := render.HashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := thumbnailSessionContext(t, "")
	result := slideImageMCPResult(ctx, makeRequest(map[string]any{"pptx_path": path}), &deck.Slides[0])
	if result.IsError {
		t.Fatal(textContent(result))
	}
	data, err := base64.StdEncoding.DecodeString(result.Content[1].(mcp.ImageContent).Data)
	if err != nil {
		t.Fatal(err)
	}
	hash := visualqa.PixelHash(data)
	if !containsHash(knownSlideHashes(source)[0], hash) || containsHash(knownSlideHashes(current)[0], hash) {
		t.Fatal("single-slide evidence should belong to the converted bytes")
	}
}

func TestThumbnailMaxSlidesSchemaAndRuntimeRejectInvalidCaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slides.pptx")
	if err := os.WriteFile(path, []byte("no conversion should be attempted"), 0o600); err != nil {
		t.Fatal(err)
	}
	schema := thumbnailInputSchema(t)
	mc := &mcpConfig{}
	for name, value := range map[string]any{"zero": 0.0, "negative": -1.0, "fractional": 1.9, "string": "1", "null": nil} {
		t.Run(name, func(t *testing.T) {
			args := map[string]any{"pptx_path": path, "max_slides": value}
			if err := schema.Validate(roundTripJSON(t, args)); err == nil {
				t.Fatal("thumbnail wire schema accepted invalid max_slides")
			}
			got, err := mc.handleRenderDeckThumbnails(context.Background(), makeRequest(args))
			if err != nil || !got.IsError || !strings.Contains(textContent(got), "max_slides must be a positive integer") {
				t.Fatalf("invalid max_slides was not rejected before rendering: %v %v", got, err)
			}
		})
	}
	for _, args := range []map[string]any{
		{"pptx_path": path},
		{"pptx_path": path, "max_slides": 1},
		{"pptx_path": path, "max_slides": 500},
	} {
		if err := schema.Validate(roundTripJSON(t, args)); err != nil {
			t.Errorf("valid max_slides: %v", err)
		}
	}
}

func TestThumbnailLargerCallHasTypedSlideSelection(t *testing.T) {
	schema := thumbnailInputSchema(t)
	for _, slides := range [][]renderedSlideMeta{
		{{Index: 2, ImageWidth: 667}},
		{{Index: 2, ImageWidth: 667}, {Index: 3, ImageWidth: 667}},
	} {
		call := largerRenderFor("/tmp/deck.pptx", slides)
		if call == nil || !slices.Equal(call.ArgsTemplate["slide_indices"].([]int), []int{2}) || call.ArgsTemplate["density"] != largerRenderDensity {
			t.Fatalf("wrong larger render: %+v", call)
		}
		if err := schema.Validate(roundTripJSON(t, call.ArgsTemplate)); err != nil {
			t.Fatalf("larger render schema: %v", err)
		}
	}
}

func heldThumbnailResponse(t *testing.T, result *mcp.CallToolResult) renderedDeckThumbnailsResponse {
	t.Helper()
	if result.IsError || len(result.Content) != 1 {
		t.Fatalf("expected held-thumbnail metadata only: %s", textContent(result))
	}
	return result.StructuredContent.(renderedDeckThumbnailsResponse)
}

func TestThumbnailHostApprovalNeedsIndividualEvidence(t *testing.T) {
	path, sha, _ := renderReviewFixture(t)
	_, deck := thumbnailFixture(t, path, 2)
	stubRenderCacheHashes(t, map[int][]string{0: {deck.Slides[0].ContentHash}, 1: {deck.Slides[1].ContentHash}})

	for _, tc := range []struct {
		name    string
		args    map[string]any
		slides  []render.SlideImage
		missing []int
	}{
		{"subset", nil, deck.Slides[:1], []int{1}},
		{"contact sheet", map[string]any{argSheet: true}, deck.Slides, []int{0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := thumbnailSessionContext(t, "")
			args := map[string]any{"pptx_path": path}
			for key, value := range tc.args {
				args[key] = value
			}
			preview := deckThumbnailsMCPResult(ctx, makeRequest(args), &render.DeckResult{SlideCount: 2, Slides: tc.slides})
			if preview.IsError {
				t.Fatal(textContent(preview))
			}
			meta := preview.StructuredContent.(renderedDeckThumbnailsResponse)
			if !slices.Equal(meta.Remaining, tc.missing) {
				t.Fatalf("missing=%v, want %v", meta.Remaining, tc.missing)
			}
			review := makeRequest(map[string]any{"pptx_path": path, "pptx_revision": sha, "approve_all": true})
			rejected, err := handleSubmitVisualReview(ctx, review)
			if err != nil || !rejected.IsError {
				t.Fatalf("cached but undelivered images were counted as implicit evidence: %v %v", rejected, err)
			}
			path := "slides[0].image_sha256"
			if tc.name == "subset" {
				path = "slides[1].image_sha256"
			}
			finding := findingForPath(t, rejected, path)
			if finding == nil || finding.NextToolCall == nil || finding.NextToolCall.Tool != "render_deck_thumbnails" {
				t.Fatalf("missing image guidance: %+v", finding)
			}

			assertImageContentDeck(t, deckThumbnailsMCPResult(ctx, makeRequest(map[string]any{"pptx_path": review.GetString("pptx_path", "")}), deck), 2)
			approved, err := handleSubmitVisualReview(ctx, review)
			if err != nil || approved.IsError {
				t.Fatalf("all thumbnails delivered: %v %s", err, textContent(approved))
			}
			var out submitVisualReviewOutput
			structuredInto(t, approved.StructuredContent, &out)
			if !out.ImageVerification.verified() || out.ImageVerification.VerifiedSlides != 2 {
				t.Fatalf("individual evidence did not verify: %+v", out.ImageVerification)
			}
		})
	}

	var items []any
	for i, s := range deck.Slides {
		items = append(items, map[string]any{"index": i, "verdict": "approved", "image_sha256": s.ContentHash})
	}
	manual, err := handleSubmitVisualReview(thumbnailSessionContext(t, "manual"), makeRequest(map[string]any{
		"pptx_path": path, "pptx_revision": sha, "reviewer": "manual", "slides": items,
	}))
	if err != nil || manual.IsError {
		t.Fatalf("explicit manual evidence: %v %s", err, textContent(manual))
	}
}

func TestThumbnailReviewNextStepTracksExactRevision(t *testing.T) {
	ctx := thumbnailSessionContext(t, "")
	path := filepath.Join(t.TempDir(), "deck.pptx")
	firstHash, notesHash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	firstKey := thumbnailReviewKey{thumbnailSession(ctx), firstHash}
	notesKey := thumbnailReviewKey{thumbnailSession(ctx), notesHash}
	next := func(hash string) string {
		t.Helper()
		res := &renderDeckSpecResponse{ContentHash: hash, PptxPath: path, SlideCount: 2,
			NextToolCall: nextCallRenderThumbnails(ctx, path, nil)}
		narrowThumbnailCall(ctx, res, true)
		if res.NextToolCall == nil {
			return ""
		}
		if res.NextToolCall.Tool == "submit_visual_review" && res.NextToolCall.ArgsTemplate["pptx_revision"] != hash {
			t.Fatalf("wrong review revision: %+v", res.NextToolCall)
		}
		return res.NextToolCall.Tool
	}
	expect := func(hash, want string) {
		t.Helper()
		if got := next(hash); got != want {
			t.Fatalf("next step for %s = %q, want %q", hash, got, want)
		}
	}
	expect(firstHash, "render_deck_thumbnails")
	expect(notesHash, "render_deck_thumbnails")
	updateThumbnailReviewState(firstKey, map[int]string{0: "red", 1: "blue"}, nil)
	expect(firstHash, "submit_visual_review")
	expect(notesHash, "render_deck_thumbnails")
	approved := true
	updateThumbnailReviewState(firstKey, nil, &approved)
	expect(firstHash, "")
	expect(notesHash, "render_deck_thumbnails")
	updateThumbnailReviewState(notesKey, map[int]string{0: "red", 1: "blue"}, nil)
	expect(notesHash, "submit_visual_review")
	updateThumbnailReviewState(notesKey, nil, &approved)
	expect(notesHash, "")
}

func installCachedThumbnails(t *testing.T, sha string, density, count, width int) {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("JSON2PPTX_RENDER_CACHE_DIR", cache)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The renderer checks tool availability even on a cache hit.
	t.Setenv("JSON2PPTX_SOFFICE", exe)
	t.Setenv("JSON2PPTX_PDFTOPPM", exe)
	writeCachedThumbnails(t, cache, sha, density, count, width)
}

func writeCachedThumbnails(t *testing.T, cache, sha string, density, count, width int) {
	t.Helper()
	dir := filepath.Join(cache, fmt.Sprintf("%s-d%d", sha, density))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		png := syntheticSlidePNG(t, width, 60, uint8(i))
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("slide-%d.png", i)), png, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".complete"), []byte(strconv.Itoa(count)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestThumbnailStaleReviewRefreshesCurrentImages(t *testing.T) {
	path, oldHash, _ := renderReviewFixture(t)
	ctx := thumbnailSessionContext(t, "")
	_, deck := thumbnailFixture(t, path, 2)
	req := makeRequest(map[string]any{"pptx_path": path})
	partial := *deck
	partial.Slides = deck.Slides[:1]
	partialResp := assertImageContentDeck(t, deckThumbnailsMCPResult(ctx, req, &partial), 1)
	if partialResp.NextToolCall.Tool != "render_deck_thumbnails" {
		t.Fatalf("partial delivery offered a review: %+v", partialResp.NextToolCall)
	}
	expectReview := func(ctx context.Context, args map[string]any, errorPath string) *mcp.CallToolResult {
		t.Helper()
		result, err := handleSubmitVisualReview(ctx, makeRequest(args))
		if err != nil || result.IsError != (errorPath != "") {
			t.Fatalf("review error=%v, result: %s", err, textContent(result))
		}
		if errorPath != "" && findingForPath(t, result, errorPath) == nil {
			t.Fatalf("missing %s diagnostic: %s", errorPath, textContent(result))
		}
		return result
	}
	expectReview(ctx, map[string]any{"pptx_path": path, "review_ref": thumbnailReviewRef(ctx, path, oldHash), "approve_all": true}, "review_ref")
	first := assertImageContentDeck(t, deckThumbnailsMCPResult(ctx, req, deck), 2)
	compact := first.NextToolCall.ArgsTemplate
	expectReview(thumbnailSessionContext(t, "-other"), compact, "review_ref")
	withFindings := copyArgs(compact)
	withFindings["slides"] = []any{map[string]any{
		"slide_index": 1, "verdict": "changes_requested",
		"findings": []any{map[string]any{"severity": "P1", "category": "contrast", "description": "Text blends into the background."}},
	}}
	result := expectReview(ctx, withFindings, "")
	var review submitVisualReviewOutput
	if err := json.Unmarshal([]byte(textContent(result)), &review); err != nil || review.Verdict != "changes_requested" ||
		len(review.Review.Findings) != 1 || review.Review.Findings[0].SlideIndex != 1 {
		t.Fatalf("review did not preserve findings: %s", textContent(result))
	}
	mismatched := copyArgs(compact)
	mismatched["slides"] = []any{map[string]any{"index": 1, "image_sha256": deck.Slides[0].ContentHash}}
	expectReview(ctx, mismatched, "slides")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := path + ".replacement"
	if err := os.WriteFile(replacement, append(data, []byte("replacement revision")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	sha, err := render.HashFile(path)
	if err != nil || sha == oldHash {
		t.Fatalf("replacement digest=%s err=%v", sha, err)
	}
	installCachedThumbnails(t, sha, defaultThumbnailDensity, 2, 667)
	expectReview(ctx, compact, "review_ref")
	rejected, err := handleSubmitVisualReview(ctx, makeRequest(map[string]any{
		"pptx_path": path, "pptx_revision": oldHash, "approve_all": true,
	}))
	if err != nil || !rejected.IsError {
		t.Fatalf("old review should be rejected: %v %v", rejected, err)
	}
	finding := findingForPath(t, rejected, "pptx_revision")
	if finding == nil || finding.NextToolCall == nil || finding.NextToolCall.Tool != "render_deck_thumbnails" ||
		len(finding.NextToolCall.ArgsTemplate) != 1 || finding.NextToolCall.ArgsTemplate["pptx_path"] != path {
		t.Fatalf("stale review should request current evidence: %+v", finding)
	}
	mc := &mcpConfig{}
	refreshed, err := mc.handleRenderDeckThumbnails(ctx, makeRequest(finding.NextToolCall.ArgsTemplate))
	if err != nil {
		t.Fatal(err)
	}
	resp := assertImageContentDeck(t, refreshed, 2)
	if resp.SourceHash != sha || resp.NextToolCall == nil || resp.NextToolCall.ArgsTemplate["review_ref"] != thumbnailReviewRef(ctx, path, sha) ||
		resp.NextToolCall.ArgsTemplate["approve_all"] != true {
		t.Fatalf("refresh should return current thumbnails for a fresh verdict: %+v", resp)
	}
	expectReview(ctx, compact, "review_ref")
	result = expectReview(ctx, resp.NextToolCall.ArgsTemplate, "")
	if err := json.Unmarshal([]byte(textContent(result)), &review); err != nil || review.Verdict != "approved" ||
		review.ArtifactSHA256 != sha || !review.ImageVerification.verified() {
		t.Fatalf("review did not approve refreshed artifact: %s", textContent(result))
	}
}

func TestThumbnailMaxSlidesPreservesPrefixAndLargerCallRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deck.pptx")
	if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
		t.Fatal(err)
	}
	sha, err := render.HashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	installCachedThumbnails(t, sha, defaultThumbnailDensity, 3, 667)
	writeCachedThumbnails(t, os.Getenv("JSON2PPTX_RENDER_CACHE_DIR"), sha, largerRenderDensity, 3, 1334)
	mc := &mcpConfig{}
	for _, tc := range []struct {
		name string
		cap  int
		want int
	}{
		{"omitted", 0, 3},
		{"first slide", 1, 1},
		{"larger than deck", 100, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := thumbnailSessionContext(t, "")
			args := map[string]any{"pptx_path": path}
			if tc.cap > 0 {
				args["max_slides"] = float64(tc.cap)
			}
			result, err := mc.handleRenderDeckThumbnails(ctx, makeRequest(args))
			if err != nil {
				t.Fatal(err)
			}
			resp := assertImageContentDeck(t, result, tc.want)
			if resp.SlideCount != 3 || resp.Truncated != (tc.want < 3) {
				t.Fatalf("unexpected prefix response: %+v", resp)
			}
		})
	}
	ctx := thumbnailSessionContext(t, "larger")
	preview, err := mc.handleRenderDeckThumbnails(ctx, makeRequest(map[string]any{"pptx_path": path, "slide_indices": []any{2.0}}))
	if err != nil {
		t.Fatal(err)
	}
	resp := assertImageContentDeck(t, preview, 1)
	if resp.Slides[0].ImageWidth >= 1280 || resp.LargerRender == nil {
		t.Fatalf("expected a larger render suggestion: %+v", resp)
	}
	var args map[string]any
	structuredInto(t, resp.LargerRender.ArgsTemplate, &args)
	zoom, err := mc.handleRenderDeckThumbnails(ctx, makeRequest(args))
	if err != nil {
		t.Fatal(err)
	}
	resp = assertImageContentDeck(t, zoom, 1)
	if resp.Slides[0].Index != 2 || resp.Slides[0].ImageWidth != 1280 {
		t.Fatalf("larger call should show slide 2 at full delivery width: %+v", resp)
	}
}
