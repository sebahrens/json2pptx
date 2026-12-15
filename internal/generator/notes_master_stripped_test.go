package generator

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// deckWithSpeakerNotes renders n slides with speaker notes from a shipped
// template and returns the package: a deck that carries a notes master and
// notes slides, to be used as a template in its own right.
func deckWithSpeakerNotes(t *testing.T, name string, n int) string {
	t.Helper()
	slides := make([]SlideSpec, n)
	for i := range slides {
		slides[i] = SlideSpec{LayoutID: "slideLayout1", SpeakerNotes: "Talk track.",
			Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Notes carrier"}}}
	}
	out := filepath.Join(t.TempDir(), "with-notes.pptx")
	req := GenerationRequest{TemplatePath: filepath.Join("..", "..", "templates", name+".pptx"), OutputPath: out, ExcludeTemplateSlides: true, Slides: slides}
	if _, err := Generate(context.Background(), req); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return out
}

// TestGenerate_NotesMasterStrippedTemplateRegistersEveryCreatedPart covers
// go-slide-creator-xq3bo: a template whose package has no notes master (a
// designer package with several slide masters and themes) must still render a
// deck with speaker notes under strict output validation. Every part the
// generator creates for the notes (the master, its own theme copy, the notes
// slides) is listed in [Content_Types].xml and the master is related from
// presentation.xml.rels.
func TestGenerate_NotesMasterStrippedTemplateRegistersEveryCreatedPart(t *testing.T) {
	// No shipped template carries a notes master, so one is created first: a
	// deck rendered with speaker notes from the multi-master designer template
	// is the package to strip.
	src := deckWithSpeakerNotes(t, "atlas-multimaster", 1)
	dir := t.TempDir()
	stripped := filepath.Join(dir, "no-notes-master.pptx")

	files := testutil.ReadZipFiles(t, src)
	masterRels := string(files["ppt/notesMasters/_rels/notesMaster1.xml.rels"])
	exclude := map[string]bool{
		"ppt/notesMasters/notesMaster1.xml":            true,
		"ppt/notesMasters/_rels/notesMaster1.xml.rels": true,
		"ppt/notesMasters/":                            true,
		"ppt/notesMasters/_rels/":                      true,
	}
	for _, m := range regexp.MustCompile(`Target="\.\./theme/(theme\d+\.xml)"`).FindAllStringSubmatch(masterRels, -1) {
		exclude["ppt/theme/"+m[1]] = true
	}
	notesRel := regexp.MustCompile(`<Relationship [^>]*relationships/notesMaster"[^>]*/>`)
	idList := regexp.MustCompile(`<p:notesMasterIdLst>.*?</p:notesMasterIdLst>`)
	override := regexp.MustCompile(`<Override [^>]*PartName="/([^"]+)"[^>]*/>`)
	replace := map[string][]byte{
		PathPresentationRels: notesRel.ReplaceAll(files[PathPresentationRels], nil),
		PathPresentationXML:  idList.ReplaceAll(files[PathPresentationXML], nil),
		PathContentTypes: override.ReplaceAllFunc(files[PathContentTypes], func(o []byte) []byte {
			if exclude[string(override.FindSubmatch(o)[1])] {
				return nil
			}
			return o
		}),
	}
	testutil.RewriteZip(t, src, stripped, replace, exclude)
	if got := strings.Join(testutil.ZipEntryNames(t, stripped), " "); strings.Contains(got, "notesMaster") {
		t.Fatalf("fixture still carries a notes master: %s", got)
	}

	outputPath := filepath.Join(dir, "out.pptx")
	req := GenerationRequest{
		TemplatePath:          stripped,
		OutputPath:            outputPath,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{
			{LayoutID: "slideLayout1", SpeakerNotes: "Talk track.",
				Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "One"}}},
		},
	}
	if _, err := Generate(context.Background(), req); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	out := testutil.ReadZipFiles(t, outputPath)
	ct := string(out[PathContentTypes])
	for _, part := range []string{"ppt/notesMasters/notesMaster1.xml", "ppt/notesSlides/notesSlide1.xml"} {
		if _, ok := out[part]; !ok {
			t.Fatalf("output lacks %s", part)
		}
	}
	for name := range out {
		isPart := strings.HasSuffix(name, ".xml") && !strings.Contains(name, "_rels")
		if isPart && (strings.HasPrefix(name, "ppt/notesMasters/") || strings.HasPrefix(name, "ppt/notesSlides/") || strings.HasPrefix(name, "ppt/theme/")) &&
			!strings.Contains(ct, `PartName="/`+name+`"`) {
			t.Errorf("[Content_Types].xml has no Override for %s", name)
		}
	}
	report, err := pptx.ValidateOutputFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Blocking() {
		t.Errorf("blocking finding under strict validation: %s", f.Error())
	}
}

// TestGenerate_SharedSyntheticFilesNotMutatedByNotes is the cause of
// go-slide-creator-xq3bo: a deck with speaker notes on a template without a
// notes master wrote the synthesized master into the request's SyntheticFiles
// map, which the caller reuses for every render of that template, so a later
// deck WITHOUT notes shipped the master parts with no relationship or
// [Content_Types].xml Override.
func TestGenerate_SharedSyntheticFilesNotMutatedByNotes(t *testing.T) {
	tpl := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	if _, err := os.Stat(tpl); err != nil {
		t.Skip("template midnight-blue.pptx not found")
	}
	shared := map[string][]byte{}
	render := func(notes string) string {
		out := filepath.Join(t.TempDir(), "out.pptx")
		req := GenerationRequest{
			TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true, SyntheticFiles: shared,
			Slides: []SlideSpec{{LayoutID: "slideLayout1", SpeakerNotes: notes,
				Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "One"}}}},
		}
		if _, err := Generate(context.Background(), req); err != nil {
			t.Fatalf("Generate: %v", err)
		}
		return out
	}
	render("Talk track.")
	if len(shared) != 0 {
		t.Fatalf("Generate mutated the caller's SyntheticFiles: %d entries", len(shared))
	}
	out := render("")
	for _, name := range testutil.ZipEntryNames(t, out) {
		if strings.Contains(name, "notesMaster") {
			t.Errorf("deck without notes carries %s", name)
		}
	}
	report, err := pptx.ValidateOutputFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Blocking() {
		t.Errorf("blocking finding: %s", f.Error())
	}
}
