package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// go-slide-creator-qhhgv: a revision is bound to the template bytes it was
// made on. Replacing the template file in place must not change what a
// restore brings back, and the server says so when it cannot be faithful.

// byoTemplateDeck renders restoreTemplateSpec on a copy of the 4:3 fixture
// template in a temporary root and returns the config, the deck id, the
// template file and the first render.
func byoTemplateDeck(t *testing.T, snapshots bool) (*mcpConfig, string, string, renderDeckSpecResponse) {
	t.Helper()
	root := t.TempDir()
	original, err := os.ReadFile("../../tests/quality/fixtures/portability/templates/portability-4x3.pptx")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "brand.pptx")
	if err := os.WriteFile(file, original, 0o644); err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t, withDeckHandles())
	if snapshots {
		mc.templateSnapshots = newTemplateSnapshotStore()
	}
	first := renderDeckSpecCall(t, mc, map[string]any{"spec": restoreTemplateSpec, "template_path": "brand.pptx", "base_dir": root})
	if !first.Success {
		t.Fatalf("first render failed: %s %+v", first.Error, first.Diagnostics)
	}
	return mc, root, file, first
}

func replaceTemplateInPlace(t *testing.T, file string) {
	t.Helper()
	other, err := os.ReadFile("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, other, 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasWarning(res renderDeckSpecResponse, substr string) bool {
	for _, w := range res.Warnings {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

func TestRestoreUsesTheTemplateSnapshotAfterTheFileChanged(t *testing.T) {
	mc, _, file, first := byoTemplateDeck(t, true)
	slideOf := func(path string) []byte { return pptxParts(t, path)["ppt/slides/slide1.xml"] }
	want := slideOf(first.PptxPath)
	id := first.DeckID

	replaceTemplateInPlace(t, file)
	patched := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "patch": []any{map[string]any{"op": "replace", "path": "/slides/0/title", "value": "Second revision"}}})
	if bytes.Contains(pptxParts(t, patched.PptxPath)["ppt/presentation.xml"], []byte(fourByThreeSldSz)) {
		t.Fatal("the replaced template should render 16:9")
	}
	if !hasWarning(patched, "has changed since") {
		t.Errorf("a render after the template file changed must say so; warnings: %v", patched.Warnings)
	}

	restored := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1)})
	if !bytes.Contains(pptxParts(t, restored.PptxPath)["ppt/presentation.xml"], []byte(fourByThreeSldSz)) {
		t.Error("restore did not render on the original template bytes")
	}
	if got := slideOf(restored.PptxPath); !bytes.Equal(got, want) {
		t.Error("the restored slide differs from the first render")
	}
	if !hasWarning(restored, "kept copy of the original") {
		t.Errorf("restore on a snapshot must say so; warnings: %v", restored.Warnings)
	}
}

func TestRestoreSaysWhenTheOriginalTemplateIsGone(t *testing.T) {
	mc, _, file, first := byoTemplateDeck(t, false)
	id := first.DeckID
	replaceTemplateInPlace(t, file)
	renderDeckSpec(t, mc, map[string]any{"deck_id": id, "patch": []any{map[string]any{"op": "replace", "path": "/slides/0/title", "value": "Second revision"}}})
	restored := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1)})
	if !hasWarning(restored, "no longer held") {
		t.Errorf("an impossible faithful restore must be reported; warnings: %v", restored.Warnings)
	}
}

// An unchanged spec sent again on a bring-your-own template continues its
// deck: the continuation lookup and the handle use one identity.
func TestUnchangedResubmissionOnABYOTemplateKeepsItsHandle(t *testing.T) {
	mc, root, _, first := byoTemplateDeck(t, true)
	again := renderDeckSpecCall(t, mc, map[string]any{"spec": restoreTemplateSpec, "template_path": "brand.pptx", "base_dir": root})
	if !again.Success {
		t.Fatalf("resubmission failed: %s", again.Error)
	}
	if again.DeckID != first.DeckID {
		t.Errorf("an unchanged resubmission got deck_id %q, want the first %q", again.DeckID, first.DeckID)
	}
}

func TestTemplateSidecarInvalidatesReuseAndRestoresRevision(t *testing.T) {
	mc, root, _, _ := byoTemplateDeck(t, true)
	mc.validatedRuns = newValidatedRunStore()
	sidecar := filepath.Join(root, "brand.metadata.json")
	slide := func(res renderDeckSpecResponse) []byte {
		return pptxParts(t, res.PptxPath)["ppt/slides/_rels/slide1.xml.rels"]
	}
	writeSidecar := func(layout string) {
		t.Helper()
		doc := fmt.Sprintf(`{"version":"1.0","layout_hints":{"%s":{"aliases":["review-cover"]}}}`, layout)
		if err := os.WriteFile(sidecar, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	spec := strings.Replace(restoreTemplateSpec, `"kind":"title"`, `"kind":"title","layout":"review-cover"`, 1)
	args := map[string]any{"spec": spec, "template_path": "brand.pptx", "base_dir": root}
	writeSidecar("slideLayout1")
	val := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, args))
	if !val.OK {
		t.Fatalf("validate original sidecar: %+v", val.Findings)
	}
	before := generationRuns.Load()
	withSidecar := renderDeckSpec(t, mc, args)
	if got := generationRuns.Load() - before; got != 0 {
		t.Fatalf("unchanged sidecar made %d new renders", got)
	}
	want := slide(withSidecar)
	writeSidecar("slideLayout2")
	before = generationRuns.Load()
	changed := renderDeckSpec(t, mc, map[string]any{"deck_id": withSidecar.DeckID})
	if got := generationRuns.Load() - before; got != 1 {
		t.Fatalf("changed sidecar made %d new renders, want 1", got)
	}
	if got := slide(changed); bytes.Equal(got, want) {
		t.Fatalf("sidecar's new layout alias did not change slide layout: %s", got)
	}
	if changed.Revision <= withSidecar.Revision {
		t.Fatalf("sidecar change overwrote revision %d instead of adding a new one", withSidecar.Revision)
	}
	if !hasWarning(changed, "has changed since") {
		t.Errorf("no metadata drift warning: %v", changed.Warnings)
	}
	cold := newTestMC(t, withDeckHandles())
	if got := slide(renderDeckSpec(t, cold, args)); !bytes.Equal(got, slide(changed)) {
		t.Errorf("sidecar used by the warm render differs from the cold render: %s", got)
	}
	if err := os.Remove(sidecar); err != nil {
		t.Fatal(err)
	}
	mc.validatedRuns = newValidatedRunStore() // exercise generation on the actual snapshot
	restored := renderDeckSpec(t, mc, map[string]any{"deck_id": withSidecar.DeckID, "restore": float64(withSidecar.Revision)})
	if got := slide(restored); !bytes.Equal(got, want) {
		t.Errorf("restore after sidecar removal used the wrong layout: %s", got)
	}
	if !hasWarning(restored, "kept copy of the original") {
		t.Errorf("no snapshot warning: %v", restored.Warnings)
	}
}

func TestSnapshotScratchFileLivesOnlyForItsRestore(t *testing.T) {
	store := newTemplateSnapshotStore()
	snap := &templateSnapshot{name: "brand.pptx", pptx: []byte("fixture bytes")}
	store.keep("old", snap)
	active := store.load("old")
	path, release, err := active.materialize()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	for i := range templateSnapshotEntries {
		store.keep(fmt.Sprint(i), snap)
	}
	if store.load("old") != nil {
		t.Fatal("old snapshot was not evicted")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("an active restore lost its snapshot: %v", err)
	}
	release()
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("scratch directory survived the restore: %v", err)
	}
}
