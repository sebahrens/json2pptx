package semantic

import (
	"strings"
	"testing"
	"time"
)

// go-slide-creator-kwkdz: a title hundreds of times over any budget is refused
// by length at parse, in milliseconds, with the kept text cut to the limit.
func TestOverlongTitleIsRefusedByLength(t *testing.T) {
	doc := `{"meta":{"title":"T","template":"midnight-blue"},"slides":[{"kind":"title","title":"` + strings.Repeat("word ", 120000) + `"}]}`
	start := time.Now()
	spec, ds := ParseJSON([]byte(doc))
	if time.Since(start) > 2*time.Second {
		t.Errorf("parse took %v", time.Since(start))
	}
	if !ds.HasErrors() || len(ds) != 1 || ds[0].Path != "slides[0].title" {
		t.Fatalf("diagnostics = %+v, want one error at slides[0].title", ds)
	}
	if got, _ := spec.Slides[0].Body["title"].(string); len([]rune(got)) != maxSlideTitleRunes {
		t.Errorf("kept title has %d runes, want %d", len([]rune(got)), maxSlideTitleRunes)
	}
	// A long but sane title is untouched (below).
	ok := `{"meta":{"title":"T"},"slides":[{"kind":"title","title":"` + strings.Repeat("a", 200) + `"}]}`
	if _, ds := ParseJSON([]byte(ok)); ds.HasErrors() {
		t.Errorf("a 200-character title was refused: %+v", ds)
	}
}
