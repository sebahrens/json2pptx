package generator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestBeforeCommitRunsOnce: the vetting hook runs exactly once per deck
// (go-slide-creator-xhbbx).
func TestBeforeCommitRunsOnce(t *testing.T) {
	calls := 0
	req := GenerationRequest{
		TemplatePath:          filepath.Join("..", "..", "templates", "midnight-blue.pptx"),
		OutputPath:            filepath.Join(t.TempDir(), "deck.pptx"),
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Revenue grew"},
		}}},
		BeforeCommit: func(string) error { calls++; return nil },
	}
	if _, err := Generate(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("BeforeCommit ran %d times, want 1", calls)
	}
}

// TestBeforeCommitRejectionLeavesTheOutputPathUntouched: a deck the caller
// vets and rejects before the rename neither replaces a good deck at the
// output path nor leaves a temporary file (go-slide-creator-kw2tq).
func TestBeforeCommitRejectionLeavesTheOutputPathUntouched(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "deck.pptx")
	if err := os.WriteFile(out, []byte("previous good deck"), 0o600); err != nil {
		t.Fatal(err)
	}
	reject := errors.New("rejected by the caller")
	var vetted string
	req := GenerationRequest{
		TemplatePath:          filepath.Join("..", "..", "templates", "midnight-blue.pptx"),
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Revenue grew"},
		}}},
		BeforeCommit: func(tempPath string) error {
			vetted = tempPath
			if _, err := os.Stat(tempPath); err != nil {
				t.Errorf("the finished archive is not at the temp path: %v", err)
			}
			return reject
		},
	}
	if _, err := Generate(context.Background(), req); !errors.Is(err, reject) {
		t.Fatalf("error = %v, want the caller's rejection", err)
	}
	if vetted == "" {
		t.Fatal("BeforeCommit never ran")
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != "previous good deck" {
		t.Errorf("output path changed: %q, %v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("leftover files after a rejected deck: %v", entries)
	}

	// Accepting renames it into place.
	req.BeforeCommit = func(string) error { return nil }
	if _, err := Generate(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) == "previous good deck" {
		t.Error("an accepted deck did not replace the output")
	}
}
