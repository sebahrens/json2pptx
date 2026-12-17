package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const ubbklPlaybook = "../../examples/semantic/playbooks/risk-erm-uplift-proposal.yaml"

// validateThenRender runs validate_deck_spec and render_deck_spec on one spec
// and returns the number of full generations and the wall time of the pair.
func validateThenRender(t *testing.T, mc *mcpConfig, spec string) (runs int64, wall time.Duration, pptx []byte) {
	t.Helper()
	before := generationRuns.Load()
	start := time.Now()
	val := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	if val.Findings == nil && !val.OK {
		t.Fatalf("validate failed: %+v", val)
	}
	rendered := mustCall(t, mc.handleRenderDeckSpec, map[string]any{"spec": spec, "output_filename": "ubbkl.pptx"})
	wall = time.Since(start)
	if rendered.IsError {
		t.Fatalf("render failed: %+v", rendered.Content)
	}
	data, err := os.ReadFile(filepath.Join(mc.outputDir, "ubbkl.pptx"))
	if err != nil {
		t.Fatalf("the render left no deck: %v", err)
	}
	return generationRuns.Load() - before, wall, data
}

// An unchanged validate then render generates the deck once, and the deck the
// render writes is byte-identical to one generated without the reuse
// (go-slide-creator-ubbkl).
func TestValidateThenRenderGeneratesOnce(t *testing.T) {
	src, err := os.ReadFile(ubbklPlaybook)
	if err != nil {
		t.Fatal(err)
	}
	spec := string(src)

	plain := newTestMC(t)
	plainRuns, plainWall, plainDeck := validateThenRender(t, plain, spec)

	reuse := newTestMC(t)
	reuse.validatedRuns = newValidatedRunStore()
	reuseRuns, reuseWall, reuseDeck := validateThenRender(t, reuse, spec)

	t.Logf("validate+render: %d generations in %s without reuse, %d in %s with reuse", plainRuns, plainWall, reuseRuns, reuseWall)
	if plainRuns < 2 {
		t.Fatalf("baseline expected validate and render to generate separately, got %d runs", plainRuns)
	}
	if reuseRuns != 1 {
		t.Errorf("validate then render made %d generations, want 1", reuseRuns)
	}
	if !bytes.Equal(plainDeck, reuseDeck) {
		t.Errorf("the promoted deck differs from a fresh generation (%d vs %d bytes)", len(reuseDeck), len(plainDeck))
	}
}

// A changed spec, or different output validation, does not reuse the deck.
func TestValidatedRunNotReusedAcrossDifferentInputs(t *testing.T) {
	src, err := os.ReadFile(ubbklPlaybook)
	if err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t)
	mc.validatedRuns = newValidatedRunStore()
	spec := string(src)
	mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec})

	before := generationRuns.Load()
	mustCall(t, mc.handleRenderDeckSpec, map[string]any{"spec": spec, "output_validation": "warn", "output_filename": "a.pptx"})
	if got := generationRuns.Load() - before; got != 1 {
		t.Errorf("a render with other output validation made %d generations, want 1 fresh", got)
	}
	changed := string(bytes.Replace(src, []byte("Enterprise risk management uplift"), []byte("Enterprise risk uplift"), 1))
	before = generationRuns.Load()
	mustCall(t, mc.handleRenderDeckSpec, map[string]any{"spec": changed, "output_filename": "b.pptx"})
	if got := generationRuns.Load() - before; got != 1 {
		t.Errorf("a render of a changed spec made %d generations, want 1 fresh", got)
	}
}

func tplHash(t *testing.T, path string) string {
	t.Helper()
	h, _, err := readTemplateFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// The fingerprint names the template's and every local asset's bytes.
func TestValidatedRunFingerprintTracksTemplateAndAssetBytes(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "t.pptx")
	img := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(tpl, []byte("template-A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(img, []byte("image-A"), 0o644); err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t)
	mc.validatedRuns = newValidatedRunStore()
	input := &PresentationInput{Template: "x", Slides: []SlideInput{{Content: []ContentInput{{Type: "image", ImageValue: &ImageInput{Path: "pic.png"}}}}}}
	opts := specRunOptions{OutputValidation: "strict"}
	fp := func() string { return mc.validatedRunFingerprint(input, nil, tplHash(t, tpl), dir, opts) }
	base := fp()
	if base == "" || base != fp() {
		t.Fatalf("fingerprint must be stable and non-empty, got %q", base)
	}
	if err := os.WriteFile(img, []byte("image-B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fp() == base {
		t.Error("a replaced image kept the fingerprint")
	}
	if err := os.WriteFile(img, []byte("image-A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fp() != base {
		t.Error("restored asset bytes kept a changed fingerprint")
	}
	if err := os.WriteFile(tpl, []byte("template-B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fp() == base {
		t.Error("a replaced template kept the fingerprint")
	}
	base = fp()
	opts.OutputValidation = "warn"
	if fp() == base {
		t.Error("another output validation kept the fingerprint")
	}
}
