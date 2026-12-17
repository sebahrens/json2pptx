package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// slideWithTitle is a slide part whose title placeholder reads title.
func slideWithTitle(title string) string {
	return `<p:sld><p:cSld><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>` +
		`<p:txBody><a:p><a:r><a:t>` + title + `</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
}

func writeSlides(t *testing.T, titles ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "deck.pptx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i, title := range titles {
		w, err := zw.Create(fmt.Sprintf("ppt/slides/slide%d.xml", i+1))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(slideWithTitle(title))); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// A moved slide the page cut in two (the second half titled "(cont.)") goes back
// to the page it held whole on; a slide that did not move, or that split where it
// was, stays: the deck holds one more slide than the spec, and the slides are
// numbered by the spec slide they came from.
func TestMovedSlidesThatSplitGoBack(t *testing.T) {
	path := writeSlides(t, "Cover", "Moved and whole", "Moved and cut", "Moved and cut (cont.)", "Not moved and cut", "Not moved and cut (cont.)", "Last")
	moved := map[int]string{1: "slideLayout6", 2: "slideLayout6", 4: "slideLayout6"}
	got := movedSlidesWithWrappedFigures(path, "", moved, 5)
	if want := []int{2}; !slices.Equal(got, want) {
		t.Errorf("moved slides to put back = %v, want %v", got, want)
	}
	// A deck whose slide count does not match the spec's by its continuations is
	// not read: the order no longer names the spec slides.
	if got := movedSlidesWithWrappedFigures(path, "", moved, 6); got != nil {
		t.Errorf("a deck that does not match the spec's slide count reported %v", got)
	}
}
