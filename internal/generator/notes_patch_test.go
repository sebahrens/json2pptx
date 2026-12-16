package generator

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func notesDeck(t *testing.T, notes [3]string) (string, []byte) {
	t.Helper()
	templatePath := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	out := filepath.Join(t.TempDir(), "out.pptx")
	var slides []SlideSpec
	for i, title := range []string{"One", "Two", "Three"} {
		slides = append(slides, SlideSpec{LayoutID: "slideLayout1", SpeakerNotes: notes[i],
			Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: title}}})
	}
	if _, err := Generate(context.Background(), GenerationRequest{TemplatePath: templatePath, OutputPath: out, ExcludeTemplateSlides: true, Slides: slides}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return out, data
}

func writeDeck(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "patched.pptx")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// A deck patched with new notes holds the notes parts a deck generated with
// those notes holds: the rewritten part, the added part, its relationships and
// the content-type override.
func TestPatchSpeakerNotesMatchesGeneration(t *testing.T) {
	_, kept := notesDeck(t, [3]string{"First talk track.", "", ""})
	patched, ok, err := PatchSpeakerNotes(kept, map[int]string{0: "First talk track, reworded.\nSecond line.", 2: "Added to the third slide."})
	if err != nil || !ok {
		t.Fatalf("patch: ok=%v err=%v", ok, err)
	}
	wantPath, _ := notesDeck(t, [3]string{"First talk track, reworded.\nSecond line.", "", "Added to the third slide."})

	got := testutil.ReadZipFiles(t, writeDeck(t, patched))
	want := testutil.ReadZipFiles(t, wantPath)
	for _, part := range []string{NotesSlideXMLPath(1), NotesSlideXMLPath(3), NotesSlideRelsPath(1), NotesSlideRelsPath(3)} {
		if !bytes.Equal(got[part], want[part]) {
			t.Errorf("%s differs from a generated deck:\n got  %s\n want %s", part, got[part], want[part])
		}
	}
	if _, has := got[NotesSlideXMLPath(2)]; has {
		t.Error("a slide with no notes gained a notes part")
	}
	for _, rels := range []string{"ppt/slides/_rels/slide3.xml.rels"} {
		if !strings.Contains(string(got[rels]), "notesSlide3.xml") {
			t.Errorf("%s does not point at the new notes part: %s", rels, got[rels])
		}
	}
	if !strings.Contains(string(got["[Content_Types].xml"]), "/ppt/notesSlides/notesSlide3.xml") {
		t.Error("the new notes part has no content-type override")
	}
	for name, data := range want {
		if strings.Contains(name, "notes") || name == "[Content_Types].xml" || strings.HasPrefix(name, "ppt/slides/_rels/") {
			continue
		}
		if !bytes.Equal(got[name], data) {
			t.Errorf("%s changed though no notes were involved", name)
		}
	}
}

// A deck that cannot take the patch says so and is left alone: no notes
// master to hang a new part on, a position past the end, or notes removed.
func TestPatchSpeakerNotesDeclinesWhatItCannotDo(t *testing.T) {
	_, noNotes := notesDeck(t, [3]string{})
	if _, ok, err := PatchSpeakerNotes(noNotes, map[int]string{0: "new"}); ok || err != nil {
		t.Errorf("a deck with no notes master: ok=%v err=%v", ok, err)
	}
	_, kept := notesDeck(t, [3]string{"a", "b", "c"})
	for name, notes := range map[string]map[int]string{"past the end": {5: "x"}, "removal": {0: ""}} {
		if _, ok, err := PatchSpeakerNotes(kept, notes); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", name, ok, err)
		}
	}
}
