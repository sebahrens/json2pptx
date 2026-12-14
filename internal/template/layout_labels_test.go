package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func layoutByID(t *testing.T, tpl, id string) types.LayoutMetadata {
	t.Helper()
	InvalidateAnalysis(tpl)
	a, err := Analyze(tpl, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range a.Layouts {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no layout %s", id)
	return types.LayoutMetadata{}
}

// A description an agent wrote is stored in the sidecar beside the template,
// keeps every other key of an existing sidecar, and is read back as the
// layout's hint (go-slide-creator-dgxkb).
func TestStoreLayoutDescriptionsRoundTripsThroughTheSidecar(t *testing.T) {
	tpl := copyShipped(t, "brand.pptx")
	side := filepath.Join(filepath.Dir(tpl), "brand.metadata.json")
	writeJSON(t, side, `{"version":"1.0","accent_fill":"brand-exact","layout_hints":{"slideLayout3":{"preferred_for":["two-column"]}}}`)

	got, err := StoreLayoutDescriptions(tpl, []StoredDescription{
		{LayoutID: "slideLayout2", Description: "light page, one wide text column", Alias: "one-wide-column"},
		{LayoutID: "slideLayout3", Description: "light page, two text columns", Alias: "two-text-columns"},
	})
	if err != nil || got != side {
		t.Fatalf("StoreLayoutDescriptions = %q, %v", got, err)
	}
	raw, _ := os.ReadFile(side)
	if !strings.Contains(string(raw), `"accent_fill": "brand-exact"`) || !strings.Contains(string(raw), `"two-column"`) {
		t.Errorf("an existing key or hint field was lost: %s", raw)
	}
	l := layoutByID(t, tpl, "slideLayout2")
	if l.Hint == nil || l.Hint.IntendedUse != "light page, one wide text column" || l.Hint.UseSource != layoutlabel.SourceVision || l.Hint.Aliases[0] != "one-wide-column" {
		t.Fatalf("hint = %+v", l.Hint)
	}
	if got := layoutlabel.Label(&l); got != "light page, one wide text column (slideLayout2)" {
		t.Errorf("Label = %q", got)
	}
	two := layoutByID(t, tpl, "slideLayout3")
	if len(two.Hint.PreferredFor) != 1 || two.Hint.IntendedUse == "" {
		t.Errorf("merging into an existing hint lost a field: %+v", two.Hint)
	}
	// The template file itself is untouched.
	if _, err := os.Stat(tpl + ".tmp"); err == nil {
		t.Error("temporary file left behind")
	}
}

// A shipped template is extracted to a throwaway folder: its descriptions go to
// the cache folder, keyed by the template's hash, and are read back from there.
func TestStoreLayoutDescriptionsForAnExtractedTemplateUsesTheCacheFolder(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("JSON2PPTX_CACHE_DIR", cache)
	data, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "json2pptx-template-123")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(dir, "midnight-blue.pptx")
	if err := os.WriteFile(tpl, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := StoreLayoutDescriptions(tpl, []StoredDescription{{LayoutID: "slideLayout2", Description: "plain text page", Alias: "plain-text-page"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, filepath.Join(cache, "layout-labels")) || !strings.Contains(filepath.Base(got), "midnight-blue-") {
		t.Fatalf("stored in %q, want the cache folder", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "midnight-blue.metadata.json")); err == nil {
		t.Error("a sidecar was written beside an extracted template")
	}
	l := layoutByID(t, tpl, "slideLayout2")
	if l.Hint == nil || l.Hint.IntendedUse != "plain text page" || l.Hint.UseSource != layoutlabel.SourceVision {
		t.Fatalf("hint = %+v", l.Hint)
	}
	// A different template of the same name does not inherit them.
	other := filepath.Join(t.TempDir(), "midnight-blue.pptx")
	if err := os.WriteFile(other, append(append([]byte{}, data...), 0), 0o644); err != nil {
		t.Fatal(err)
	}
	if srcs := MetadataSidecarPaths(other); len(srcs) != 0 {
		t.Errorf("descriptions leaked to a template with another hash: %+v", srcs)
	}
}

// A template that cannot take a sidecar keeps its descriptions in the output
// folder the agent already writes to, not in the user cache, and reads them back
// from there (go-slide-creator-420xj).
func TestStoreLayoutDescriptionsForAnExtractedTemplateUsesTheOutputFolder(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("JSON2PPTX_CACHE_DIR", cache)
	out := t.TempDir()
	data, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "json2pptx-template-456")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(dir, "midnight-blue.pptx")
	if err := os.WriteFile(tpl, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := StoreLayoutDescriptionsIn(tpl, out, []StoredDescription{{LayoutID: "slideLayout2", Description: "plain text page", Alias: "plain-text-page"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, filepath.Join(out, "layout-labels")) {
		t.Fatalf("stored in %q, want the output folder %q", got, out)
	}
	if entries, _ := os.ReadDir(cache); len(entries) != 0 {
		t.Errorf("the user cache folder was written: %v", entries)
	}
	l := layoutByID(t, tpl, "slideLayout2")
	if l.Hint == nil || l.Hint.IntendedUse != "plain text page" || l.Hint.UseSource != layoutlabel.SourceVision {
		t.Fatalf("hint = %+v", l.Hint)
	}
}
