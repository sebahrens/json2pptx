package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// frameIdentityTemplates are the nine shipped templates. Every one is within
// the reference size's tolerance (or on the legacy canvas scale), so frame
// scaling must leave the deck it writes byte for byte as it was before the
// frame scale existed (go-slide-creator-8gvch).
var frameIdentityTemplates = []string{
	"abstract", "blue-corporate", "business-template", "forest-green", "midnight-blue",
	"modern", "modern-template", "modern-yellow", "warm-coral",
}

// frameIdentityDecks are pattern-heavy example decks: cards, KPIs, a
// framework, a heatmap, a waterfall and a roadmap.
var frameIdentityDecks = []string{
	"patterns-smoke", "kpi-big-numbers", "framework-grid", "waterfall-bridge", "phase-roadmap", "capability-heatmap",
}

const frameIdentityHashesPath = "testdata/frame_identity_hashes.json"

// TestFrameScaleKeepsShippedTemplatesByteIdentical renders the pattern decks
// against all nine embedded templates and compares each file's sha256 with the
// hash the engine wrote before frame scaling (the commit before
// go-slide-creator-8gvch). A template outside the reference size's tolerance
// scales its patterns; one inside must not move a byte. A deck a template
// refuses is recorded as "refused" and must keep refusing.
//
// FRAME_IDENTITY_WRITE=<file> writes the hashes instead of comparing, which is
// how the checked-in file was produced from a checkout of the earlier commit.
func TestFrameScaleKeepsShippedTemplatesByteIdentical(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")
	t.Setenv("TZ", "UTC")

	got := map[string]string{}
	for _, tmpl := range frameIdentityTemplates {
		for _, deck := range frameIdentityDecks {
			got[tmpl+"/"+deck] = frameIdentityHash(t, root, tmpl, deck)
		}
	}
	if out := os.Getenv("FRAME_IDENTITY_WRITE"); out != "" {
		data, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(frameIdentityHashesPath)
	if err != nil {
		t.Fatalf("read %s: %v", frameIdentityHashesPath, err)
	}
	var want map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if want[k] != got[k] {
			t.Errorf("%s: %s, want %s (frame scaling moved a shipped template's output)", k, got[k], want[k])
		}
	}
	if len(want) != len(got) {
		t.Errorf("%d recorded hashes, %d rendered", len(want), len(got))
	}
}

// frameIdentityHash renders one example deck against one template and returns
// the sha256 of the file, or "refused" when generation refuses it.
func frameIdentityHash(t *testing.T, root, tmpl, deck string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "examples", deck+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := deck + "_" + tmpl + ".pptx"
	input["template"] = tmpl
	input["output_filename"] = name
	patched, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "in.json")
	if err := os.WriteFile(in, patched, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runJSONModeDeck(jsonModeRun{JSONPath: in, JSONOutputPath: filepath.Join(dir, "result.json"), TemplatesDir: filepath.Join(root, "templates"), OutputDir: dir, TemplateOverride: tmpl, StrictFit: "off", OutputValidation: "off", DesignModeOverride: "free", Options: generationOptions{BaseDir: filepath.Join(root, "examples")}}); err != nil {
		return "refused"
	}
	pptx, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "refused"
	}
	sum := sha256.Sum256(pptx)
	return hex.EncodeToString(sum[:])
}
