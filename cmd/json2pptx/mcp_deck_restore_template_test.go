package main

import (
	"bytes"
	"cmp"
	"path/filepath"
	"strings"
	"testing"
)

// go-slide-creator-dmiz6: restoring a revision restores the template the deck
// was bound to on it, however that template was named.

const restoreTemplateSpec = `{"meta":{"title":"Restore template test"},"slides":[{"id":"opening","kind":"title","title":"Restore template test"}]}`

func setMetaTemplate(name string) []any {
	return []any{map[string]any{"op": "add", "path": "/meta/template", "value": name}}
}

func boundTemplate(t *testing.T, mc *mcpConfig, deckID string) string {
	t.Helper()
	h, ok := mc.deckHandles.Load(deckID)
	if !ok {
		t.Fatalf("deck_id %q is not stored", deckID)
	}
	return cmp.Or(h.Template, h.TemplatePath)
}

func TestRestoreBringsBackAnArgumentBoundTemplate(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	first := renderDeckSpec(t, mc, map[string]any{"spec": restoreTemplateSpec, "template": "warm-coral"})
	if first.Template != "warm-coral" || first.Revision != 1 {
		t.Fatalf("first render: template=%q revision=%d", first.Template, first.Revision)
	}
	id := first.DeckID
	second := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "patch": setMetaTemplate("studio-rail")})
	if second.Template != "studio-rail" || second.Revision != 2 {
		t.Fatalf("patched render: template=%q revision=%d", second.Template, second.Revision)
	}

	restored := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1)})
	if restored.Template != "warm-coral" || restored.Revision != 3 {
		t.Errorf("restore: template=%q revision=%d, want warm-coral at revision 3", restored.Template, restored.Revision)
	}
	if !equalInts(restored.ChangedSlides, []int{0}) {
		t.Errorf("restore changed the template, so every slide looks different: changed_slides=%v", restored.ChangedSlides)
	}
	if got := boundTemplate(t, mc, id); got != "warm-coral" {
		t.Errorf("deck is bound to %q after the restore, want warm-coral", got)
	}
	// The binding holds for a call that names nothing.
	if again := renderDeckSpec(t, mc, map[string]any{"deck_id": id}); again.Template != "warm-coral" || len(again.ChangedSlides) != 0 {
		t.Errorf("re-render after restore: template=%q changed=%v", again.Template, again.ChangedSlides)
	}
	history := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": id, "read": "history"}))
	if n := len(history.Revisions); n != 3 || !strings.Contains(history.Revisions[n-1].Note, "restored revision 1 on its template warm-coral") {
		t.Errorf("history does not say the template came back: %+v", history.Revisions)
	}

	// Restoring the revision that pinned studio-rail brings that back too.
	if studio := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(2)}); studio.Template != "studio-rail" {
		t.Errorf("restore of the pinned revision: template=%q, want studio-rail", studio.Template)
	}
}

func TestRestoreKeepsAMetaPinnedTemplate(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	pinned := strings.Replace(restoreTemplateSpec, `"meta":{`, `"meta":{"template":"warm-coral",`, 1)
	id := renderDeckSpec(t, mc, map[string]any{"spec": pinned}).DeckID
	renderDeckSpec(t, mc, map[string]any{"deck_id": id, "patch": setMetaTemplate("studio-rail")})
	if restored := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1)}); restored.Template != "warm-coral" {
		t.Errorf("restore of a meta-pinned revision: template=%q, want warm-coral", restored.Template)
	}
}

func TestRestoreTemplatePrecedence(t *testing.T) {
	setup := func(t *testing.T) (*mcpConfig, string) {
		mc := newTestMC(t, withDeckHandles())
		id := renderDeckSpec(t, mc, map[string]any{"spec": restoreTemplateSpec, "template": "warm-coral"}).DeckID
		renderDeckSpec(t, mc, map[string]any{"deck_id": id, "patch": setMetaTemplate("studio-rail")})
		return mc, id
	}

	t.Run("a template argument is a one-off on the restored binding", func(t *testing.T) {
		mc, id := setup(t)
		res := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1), "template": "atlas-multimaster"})
		if res.Template != "atlas-multimaster" {
			t.Errorf("template=%q, want the argument atlas-multimaster for this call", res.Template)
		}
		if got := boundTemplate(t, mc, id); got != "warm-coral" {
			t.Errorf("deck is bound to %q, want the restored warm-coral", got)
		}
		if !strings.Contains(strings.Join(res.Warnings, " "), `stays bound to "warm-coral"`) {
			t.Errorf("the one-off warning should name the restored binding: %v", res.Warnings)
		}
	})

	t.Run("a patch to meta.template wins", func(t *testing.T) {
		mc, id := setup(t)
		res := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1), "patch": setMetaTemplate("atlas-multimaster")})
		if res.Template != "atlas-multimaster" || boundTemplate(t, mc, id) != "atlas-multimaster" {
			t.Errorf("template=%q bound=%q, want atlas-multimaster for both", res.Template, boundTemplate(t, mc, id))
		}
	})

	t.Run("a fork of the restored revision takes its template", func(t *testing.T) {
		mc, id := setup(t)
		fork := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1), "fork": true})
		if fork.DeckID == id || fork.Template != "warm-coral" || boundTemplate(t, mc, fork.DeckID) != "warm-coral" {
			t.Errorf("fork: deck_id=%q template=%q bound=%q", fork.DeckID, fork.Template, boundTemplate(t, mc, fork.DeckID))
		}
		if got := boundTemplate(t, mc, id); got != "studio-rail" {
			t.Errorf("the fork rebound its source to %q", got)
		}
	})

	t.Run("validate restores the binding too", func(t *testing.T) {
		mc, id := setup(t)
		env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": id, "restore": float64(1)}))
		if !env.Stored || env.Revision != 3 || boundTemplate(t, mc, id) != "warm-coral" {
			t.Errorf("validate restore: stored=%v revision=%d bound=%q", env.Stored, env.Revision, boundTemplate(t, mc, id))
		}
	})

	t.Run("a dry run restores nothing", func(t *testing.T) {
		mc, id := setup(t)
		res := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1), "dry_run": true})
		if res.Template != "warm-coral" || res.Stored {
			t.Errorf("dry run: template=%q stored=%v, want a warm-coral preview that is not stored", res.Template, res.Stored)
		}
		if got := boundTemplate(t, mc, id); got != "studio-rail" {
			t.Errorf("a dry run rebound the deck to %q", got)
		}
	})
}

// A bring-your-own template and the root it was vetted against come back with
// the revision that used them.
func TestRestoreBringsBackABYOTemplate(t *testing.T) {
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t, withDeckHandles())
	first := renderDeckSpecCall(t, mc, map[string]any{
		"spec":          restoreTemplateSpec,
		"template_path": "tests/quality/fixtures/portability/templates/portability-4x3.pptx",
		"base_dir":      repoRoot,
	})
	if !first.Success {
		t.Fatalf("BYO render failed: %s %+v", first.Error, first.Diagnostics)
	}
	id := first.DeckID
	before, _ := mc.deckHandles.Load(id)
	renderDeckSpec(t, mc, map[string]any{"deck_id": id, "patch": setMetaTemplate("studio-rail")})

	restored := renderDeckSpec(t, mc, map[string]any{"deck_id": id, "restore": float64(1)})
	if !bytes.Contains(pptxParts(t, restored.PptxPath)["ppt/presentation.xml"], []byte(fourByThreeSldSz)) {
		t.Error("the restored deck is not on the 4:3 bring-your-own template")
	}
	after, _ := mc.deckHandles.Load(id)
	if after.TemplatePath != before.TemplatePath || after.BaseDir != before.BaseDir || after.Template != "" {
		t.Errorf("binding after restore = %+v, want %+v", after.binding(), before.binding())
	}
}
