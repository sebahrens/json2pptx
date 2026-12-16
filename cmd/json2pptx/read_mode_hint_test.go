package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// A projected deck that trips the word budget is told read mode exists, at the
// finding; a deck already in read mode is not (go-slide-creator-eclv2).
func TestDenseWordWallNamesReadMode(t *testing.T) {
	long := strings.Repeat("word ", 120)
	title := "Revenue grew 18% on enterprise renewals"
	input := &PresentationInput{Slides: []SlideInput{{SlideType: "content", Content: []ContentInput{
		{PlaceholderID: "title", Type: "text", TextValue: &title},
		{PlaceholderID: "body", Type: "text", TextValue: &long},
	}}}}
	hint := func() string {
		f := collectTextDensityFindings(input, nil)
		if len(f) != 1 {
			t.Fatalf("want one SLIDE_TEXT_DENSE, got %+v", f)
		}
		h, _ := f[0].Fix.Params["hint"].(string)
		return h
	}
	if h := hint(); !strings.Contains(h, `meta.viewing_mode "read" raises the word budget to 110`) {
		t.Errorf("a projected deck's hint does not name read mode: %q", h)
	}
	input.ViewingMode = "read"
	if h := hint(); strings.Contains(h, "viewing_mode") {
		t.Errorf("a read-mode deck is told about read mode: %q", h)
	}
}

// A readability refusal names read mode in a projected deck only.
func TestReadabilityRefusalNamesReadMode(t *testing.T) {
	d := semanticDiagnostic{Message: "caption text renders at 7.4pt, below the 10pt minimum for viewing_mode \"present\""}
	ir := &semantic.DeckIR{}
	if msg := readabilitySentence(d, ir, 0); !strings.Contains(msg, `meta.viewing_mode: "read"`) {
		t.Errorf("projected deck: refusal does not name read mode: %q", msg)
	}
	ir.ViewingMode = "read"
	if msg := readabilitySentence(d, ir, 0); strings.Contains(msg, "viewing_mode") {
		t.Errorf("read-mode deck: refusal names read mode: %q", msg)
	}
}
