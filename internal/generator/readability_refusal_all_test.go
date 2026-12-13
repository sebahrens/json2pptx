package generator

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// TestReadabilityRefusalNamesEveryUnreadableText covers go-slide-creator-7hskf:
// a deck with unreadable text on several slides is refused once, naming all of
// them, instead of one slide per attempt.
func TestReadabilityRefusalNamesEveryUnreadableText(t *testing.T) {
	bullets := make([]string, 10)
	for i := range bullets {
		bullets[i] = fmt.Sprintf("C1-B%02d Service owner confirms the reporting deadline and documents unresolved handoffs before the monthly close. Cafe teams review resume details and regional delivery constraints.", i)
	}
	dense := func() SlideSpec {
		return SlideSpec{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Required operating review"},
			{PlaceholderID: "body", Type: ContentBullets, Value: bullets},
		}}
	}
	request := GenerationRequest{
		TemplatePath:          filepath.Join(testutil.TemplatesDir(), "blue-corporate.pptx"),
		OutputPath:            filepath.Join(t.TempDir(), "deck.pptx"),
		ExcludeTemplateSlides: true,
		Slides:                []SlideSpec{dense(), dense(), dense()},
	}
	_, err := Generate(context.Background(), request)
	var refusal *ReadabilityRefusal
	if !errors.As(err, &refusal) {
		t.Fatalf("want a ReadabilityRefusal, got %v", err)
	}
	if refusal.Loss.Code != patterns.ErrCodeTextBelowReadableMin || len(refusal.Also) != 2 {
		t.Fatalf("loss=%+v also=%d, want the first refusal plus two more", refusal.Loss, len(refusal.Also))
	}
	paths := []string{refusal.Loss.Path, refusal.Also[0].Path, refusal.Also[1].Path}
	for i, p := range paths {
		if want := fmt.Sprintf("/slides/%d/content/1", i); p != want {
			t.Errorf("refusal %d path = %q, want %q", i, p, want)
		}
	}
	for _, p := range paths[1:] {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error does not name %s: %v", p, err)
		}
	}
}
