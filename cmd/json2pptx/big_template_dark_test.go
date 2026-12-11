package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// Dark layouts (bgRef, inverted colour map, and a full-bleed dark shape) must
// not ship the master's dark title colour on a dark canvas.
func TestBigTemplateDarkLayoutsKeepTextReadable(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	keys := []string{"title-only-bgref", "title-only-clrmap", "title-only-bleed"}
	var slides []map[string]any
	for _, k := range keys {
		slides = append(slides, map[string]any{"layout_id": fx.ByKey(k).ID, "content": []any{bigText("title", "Headline "+k)}})
	}
	res, _ := renderBig(t, fx, slides, nil)
	swapped := map[int]bool{}
	for _, s := range res.GenResult.ContrastSwaps {
		swapped[s.SlideIndex] = true
	}
	for i, k := range keys {
		t.Run(k, func(t *testing.T) {
			if k == "title-only-bleed" {
				bigtemplate.KnownDefect(t, "va9e0", swapped[i], "the dk2 title sits on a full-slide dk2 rectangle (ratio 1.0) and is neither swapped nor reported")
				return
			}
			if !swapped[i] {
				t.Errorf("slide %d (%s): the dark-canvas title was not contrast-fixed; swaps %+v", i+1, k, res.GenResult.ContrastSwaps)
			}
		})
	}
}

// Negative control: the fixture really carries what the leak checks look for,
// so a clean generated deck is evidence rather than a vacuous pass.
func TestBigTemplateFixtureCarriesTheTraitsTheChecksTarget(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	pkg := readBigPackage(t, fx.Bytes)
	pres := string(pkg.files["ppt/presentation.xml"])
	for _, want := range []string{"sectionLst", "custShow", "<p:sldId "} {
		if !strings.Contains(pres, want) {
			t.Errorf("template presentation.xml lacks %s", want)
		}
	}
	hashes := pkg.mediaHashes()
	for _, h := range fx.SampleMediaHashes {
		if _, ok := hashes[h]; !ok {
			t.Errorf("sample media %s is not in the template", h)
		}
	}
	if orphans := pkg.orphanMedia(t); len(orphans) != 1 || !strings.Contains(orphans[0], "orphan") {
		t.Errorf("template orphan media = %v, want exactly the orphan image", orphans)
	}
	if bad := pkg.danglingRels(t); len(bad) > 0 {
		t.Errorf("the fixture itself has dangling relationships: %v", bad)
	}
	if bad := pkg.duplicateShapeIDs(t); len(bad) > 0 {
		t.Errorf("the fixture itself has duplicate shape ids: %v", bad)
	}
}
