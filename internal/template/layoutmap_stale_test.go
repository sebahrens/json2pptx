package template

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func neverApplied(a *types.TemplateAnalysis, layoutName string) bool {
	for _, l := range a.Layouts {
		if l.Name == layoutName && l.Hint != nil && l.Hint.Selection == types.LayoutSelectionNever {
			return true
		}
	}
	return false
}

func stalenessWarnings(a *types.TemplateAnalysis) []string {
	var out []string
	for _, w := range a.Warnings {
		if w.Code == "TEMPLATE_LAYOUTMAP_STALE" {
			out = append(out, w.Message)
		}
	}
	return out
}

// Re-saving a deck changes the whole-file hash but not the layouts: the
// reviewer's never-list must survive it, and a sidecar that really does not
// match must say so on every route, not silently re-enable the layouts
// (go-slide-creator-48mo0).
func TestLayoutMapSidecarSurvivesAResaveAndReportsWhenIgnored(t *testing.T) {
	testutil.IsolateUserDirs(t)
	t.Setenv(layoutmapstore.DirEnv, "")
	src := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	dir := t.TempDir()
	orig := filepath.Join(dir, "Deck.PPTX") // the extension's case must not hide the sidecar
	testutil.RewriteZip(t, src, orig, nil, nil)

	probe, err := Analyze(orig, NewMemoryCache(0), false)
	if err != nil {
		t.Fatal(err)
	}
	var victim string
	for _, l := range probe.Layouts {
		if l.Name != "" {
			victim = l.Name
			break
		}
	}
	if err := layoutmapstore.Write(orig, &layoutmapstore.File{Never: []string{victim}}); err != nil {
		t.Fatal(err)
	}
	side := layoutmapstore.PathFor(orig)
	if filepath.Base(side) != "Deck.layoutmap.json" {
		t.Fatalf("sidecar path %s: an upper-case .PPTX must still trim", side)
	}

	a, err := Analyze(orig, NewMemoryCache(0), false)
	if err != nil {
		t.Fatal(err)
	}
	if !neverApplied(a, victim) || len(stalenessWarnings(a)) != 0 {
		t.Fatalf("matching sidecar: never applied=%v warnings=%v", neverApplied(a, victim), stalenessWarnings(a))
	}

	// A re-save: one byte appended to docProps/app.xml, the sidecar copied unchanged.
	resaved := filepath.Join(dir, "resaved.pptx")
	app := testutil.ReadZipPrefix(t, src, "docProps/app.xml")["docProps/app.xml"]
	testutil.RewriteZip(t, src, resaved, map[string][]byte{"docProps/app.xml": append(app, '\n')}, nil)
	data, err := os.ReadFile(side)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layoutmapstore.PathFor(resaved), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if h1, _ := layoutmapstore.HashOf(orig); func() bool { h2, _ := layoutmapstore.HashOf(resaved); return h1 == h2 }() {
		t.Fatal("test setup: the re-saved file must differ from the original")
	}
	b, err := Analyze(resaved, NewMemoryCache(0), false)
	if err != nil {
		t.Fatal(err)
	}
	if !neverApplied(b, victim) || len(stalenessWarnings(b)) != 0 {
		t.Errorf("re-saved template: never applied=%v warnings=%v; the fingerprint should have kept the sidecar", neverApplied(b, victim), stalenessWarnings(b))
	}

	// A sidecar verified against other layouts is ignored, loudly.
	other := filepath.Join(dir, "other.pptx")
	testutil.RewriteZip(t, src, other, map[string][]byte{"docProps/app.xml": append(app, ' ')}, nil)
	stale := `{"version":1,"template_sha256":"0000","layout_fingerprint":"1111","layout_map":[],"never":["` + victim + `"]}`
	if err := os.WriteFile(layoutmapstore.PathFor(other), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Analyze(other, NewMemoryCache(0), false)
	if err != nil {
		t.Fatal(err)
	}
	if neverApplied(c, victim) {
		t.Error("a stale sidecar's never-list applied")
	}
	if w := stalenessWarnings(c); len(w) != 1 {
		t.Fatalf("stale sidecar: warnings = %v, want one TEMPLATE_LAYOUTMAP_STALE", w)
	}
	// The analysis findings every route reads carry it.
	found := false
	for _, f := range AnalysisFindings(c) {
		found = found || f.Code == "TEMPLATE_LAYOUTMAP_STALE"
	}
	if !found {
		t.Error("AnalysisFindings lacks TEMPLATE_LAYOUTMAP_STALE")
	}
}

// The sidecar is also found in a directory, so a read-only templates directory
// can carry one.
func TestLayoutMapSidecarFoundInTheLayoutmapDirectory(t *testing.T) {
	testutil.IsolateUserDirs(t)
	dir := t.TempDir()
	t.Setenv(layoutmapstore.DirEnv, dir)
	tpl := filepath.Join(t.TempDir(), "shared.pptx")
	testutil.RewriteZip(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"), tpl, nil, nil)
	if err := layoutmapstore.Write(tpl, &layoutmapstore.File{Never: []string{"Blank"}}); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(dir, "shared.json")
	if err := os.Rename(layoutmapstore.PathFor(tpl), moved); err != nil {
		t.Fatal(err)
	}
	if got := layoutmapstore.Locate(tpl); got != moved {
		t.Errorf("Locate = %q, want %q", got, moved)
	}
	if got := layoutmapstore.CurrentNever(tpl); !slices.Equal(got, []string{"Blank"}) {
		t.Errorf("CurrentNever = %v", got)
	}
}
