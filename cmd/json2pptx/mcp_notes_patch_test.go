package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"
)

func notesPatchOps(notes map[string]string) []any {
	var ops []any
	for path, text := range notes {
		ops = append(ops, map[string]any{"op": "add", "path": path, "value": text})
	}
	return ops
}

// A revision that changes only speaker notes patches them into the deck the
// last render wrote: no generation, the same findings, notes parts as a fresh
// render writes them, and a hash that names the patched file
// (go-slide-creator-ubbkl).
func TestNotesOnlyPatchEditsTheKeptDeck(t *testing.T) {
	src, err := os.ReadFile(ubbklPlaybook)
	if err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()

	start := time.Now()
	first := renderDeckSpecCall(t, mc, map[string]any{"spec": string(src), "output_filename": "first.pptx"})
	firstWall := time.Since(start)
	if !first.Success || first.DeckID == "" {
		t.Fatalf("first render: success=%v deck_id=%q error=%q", first.Success, first.DeckID, first.Error)
	}
	// Notes on one slide give the deck its notes master; the next edit patches.
	seeded := renderDeckSpecCall(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "seeded.pptx",
		"patch": notesPatchOps(map[string]string{"/slides/0/notes": "Open with the question."})})
	if !seeded.Success {
		t.Fatalf("seeding notes: %s", seeded.Error)
	}

	before := generationRuns.Load()
	start = time.Now()
	patched := renderDeckSpecCall(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "patched.pptx",
		"patch": notesPatchOps(map[string]string{"/slides/0/notes": "Open with the question, then pause.", "/slides/2/notes": "Stay on the number."})})
	patchWall := time.Since(start)
	if !patched.Success {
		t.Fatalf("notes patch: %s %+v", patched.Error, patched.Diagnostics)
	}
	t.Logf("first render %s; notes-only revision %s (%d generations)", firstWall, patchWall, generationRuns.Load()-before)
	if got := generationRuns.Load() - before; got != 0 {
		t.Fatalf("a notes-only revision generated %d times, want 0", got)
	}

	// The patched file carries the new notes and hashes to what the response says.
	parts := pptxParts(t, patched.PptxPath)
	if !strings.Contains(string(parts["ppt/notesSlides/notesSlide1.xml"]), "then pause") ||
		!strings.Contains(string(parts["ppt/notesSlides/notesSlide3.xml"]), "Stay on the number") {
		t.Errorf("the patched deck does not carry the new notes")
	}
	data, err := os.ReadFile(patched.PptxPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if patched.ContentHash != hex.EncodeToString(sum[:]) {
		t.Errorf("content_hash %q does not name the patched file", patched.ContentHash)
	}

	// The findings are the kept deck's: a revision reports a finding it
	// already reported once, so the patched answer may be shorter, never new.
	seen := map[string]bool{}
	for _, d := range seeded.Diagnostics {
		seen[d.Code] = true
	}
	for _, d := range patched.Diagnostics {
		if !seen[d.Code] {
			t.Errorf("a notes-only revision reports %s, which the kept deck did not", d.Code)
		}
	}

	// Removing a note is not a patch: it generates.
	before = generationRuns.Load()
	removed := renderDeckSpecCall(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "removed.pptx",
		"patch": []any{map[string]any{"op": "remove", "path": "/slides/2/notes"}}})
	if !removed.Success || generationRuns.Load()-before != 1 {
		t.Errorf("removing notes: success=%v generations=%d, want one fresh generation", removed.Success, generationRuns.Load()-before)
	}
}
