package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// go-slide-creator-tsgwg: a one-slide pass of a revision's file must not
// shrink the hashes the thumbnails step carries: the slides it left out keep
// the hashes an earlier artifact of the same deck delivered.
func TestHeldThumbnailHashesSurvivePartialRender(t *testing.T) {
	older, newer := "/tmp/tsgwg-rev1.pptx", "/tmp/tsgwg-rev2.pptx"
	recordDeliveredThumbnails(context.Background(), older, defaultThumbnailDensity, map[int]string{0: "a0", 1: "a1", 2: "a2", 3: "a3"})
	recordDeliveredThumbnails(context.Background(), newer, defaultThumbnailDensity, map[int]string{2: "b2"})
	got, density := heldThumbnailHashes(context.Background(), newer, older)
	want := []string{"a0", "a1", "b2", "a3"}
	if density != defaultThumbnailDensity || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("held = %v at %d, want %v", got, density, want)
	}
	call := nextCallRenderThumbnails(context.Background(), newer, []int{2}, older)
	var known []string
	structuredInto(t, call.ArgsTemplate[argKnownHashes], &known)
	if len(known) != 4 {
		t.Errorf("next call carries %d known_hashes, want 4: %+v", len(known), call.ArgsTemplate)
	}
}

// go-slide-creator-e0qsy: an image the agent was shown (the delivered image
// block, saved by its client) verifies like the PNG path, and a rejection
// names the exact entry shape.
func TestSubmitVisualReviewAcceptsTheShownImage(t *testing.T) {
	pptxPath, sha, imgs := renderReviewFixture(t)
	stubRenderCacheHashes(t, map[int][]string{0: {"png0"}, 1: {"png1"}})
	shown := make([]string, len(imgs))
	for i := range imgs {
		shown[i] = filepath.Join(filepath.Dir(imgs[i]), "shown-"+filepath.Base(imgs[i]))
		data := []byte("jpeg-bytes-" + filepath.Base(imgs[i]))
		if err := os.WriteFile(shown[i], data, 0o600); err != nil {
			t.Fatal(err)
		}
		recordShownImageHash(sha, i, data)
	}
	out, err := submitVisualReview(submitVisualReviewInput{PPTXPath: pptxPath, PPTXRevision: sha, Slides: allSlides(shown, "approved")})
	if err != nil {
		t.Fatalf("shown images rejected: %v", err)
	}
	if !out.ImageVerification.verified() {
		t.Errorf("image_verification = %+v, want verified", out.ImageVerification)
	}
	// A foreign image is still rejected, and the message says what to submit.
	_, err = submitVisualReview(submitVisualReviewInput{PPTXPath: pptxPath, PPTXRevision: sha, Slides: allSlides(imgs, "approved")})
	if err == nil || !strings.Contains(err.Error(), "slides[].path") {
		t.Errorf("foreign image: err = %v, want a rejection naming slides[].path", err)
	}
	// A missing index names the whole entry shape.
	_, err = submitVisualReview(submitVisualReviewInput{PPTXPath: pptxPath, PPTXRevision: sha, Slides: []visualReviewSlideInput{{Verdict: "approved"}}})
	if err == nil || !strings.Contains(err.Error(), `"verdict":"approved"`) || !strings.Contains(err.Error(), "0-based") {
		t.Errorf("missing index: err = %v, want the complete entry shape", err)
	}
}
