package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// copyShipped copies the midnight-blue template under name (any case of the extension).
func copyShipped(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func writeJSON(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func parseSidecarMetadata(t *testing.T, tpl string) (accents map[string]string, hintsFor map[string][]string, srcs []MetadataSource, hash string) {
	t.Helper()
	r, err := OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	md, srcs, err := ParseMetadataSources(r)
	if err != nil {
		t.Fatalf("ParseMetadataSources: %v", err)
	}
	hintsFor = map[string][]string{}
	if md != nil {
		accents = md.SemanticAccents
		for k, h := range md.LayoutHints {
			hintsFor[k] = h.PreferredFor
		}
	}
	return accents, hintsFor, srcs, r.Hash()
}

// A sidecar beside the template supplies metadata the file does not carry, so
// a designer file is used unmodified (go-slide-creator-mewec).
func TestMetadataSidecarBesideTemplateSuppliesAndOverrides(t *testing.T) {
	testutil.IsolateUserDirs(t)
	t.Setenv(MetadataDirEnv, "")
	tpl := copyShipped(t, "Brand.PPTX") // extension case must not matter
	acc, _, srcs, plainHash := parseSidecarMetadata(t, tpl)
	if acc["negative"] != "accent2" || len(srcs) != 1 || srcs[0].Kind != MetadataSourceEmbedded {
		t.Fatalf("baseline: the embedded part alone, got %v %v", acc, srcs)
	}

	side := filepath.Join(filepath.Dir(tpl), "Brand"+MetadataSidecarSuffix)
	writeJSON(t, side, `{"semantic_accents":{"negative":"accent3"},"layout_hints":{"One Content":{"preferred_for":["content"]}}}`)
	acc, hints, srcs, hash := parseSidecarMetadata(t, tpl)
	if acc["negative"] != "accent3" || acc["positive"] != "accent4" {
		t.Errorf("semantic_accents = %v, want negative=accent3 from the sidecar and the embedded positive kept", acc)
	}
	if got := hints["One Content"]; len(got) != 1 || got[0] != "content" {
		t.Errorf("layout_hints preferred_for = %v", hints)
	}
	if len(srcs) != 2 || srcs[1].Kind != MetadataSourceBeside || srcs[1].Path != side {
		t.Errorf("sources = %+v, want the embedded part then the beside-template sidecar", srcs)
	}
	if hash == plainHash {
		t.Error("the template hash (the cache identity) must change when a sidecar appears")
	}
}

// Sidecar fields win field by field over the embedded part; fields it does
// not mention survive.
func TestMergeMetadataJSONIsFieldByField(t *testing.T) {
	base := `{"version":"1.0","name":"Designer","semantic_accents":{"negative":"accent1","positive":"accent3"},
	  "layout_hints":{"A":{"preferred_for":["content"],"aliases":["a"]},"B":{"aliases":["b"]}}}`
	over := `{"semantic_accents":{"negative":"accent2"},"layout_hints":{"A":{"preferred_for":["two-column"]}},"data_palette":["accent1"]}`
	out, err := MergeMetadataJSON([]byte(base), []byte(over))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{`"negative":"accent2"`, `"positive":"accent3"`, `"name":"Designer"`, `"aliases":["a"]`, `"aliases":["b"]`, `"preferred_for":["two-column"]`, `"data_palette":["accent1"]`} {
		if !strings.Contains(s, want) {
			t.Errorf("merged metadata lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, `"preferred_for":["content"]`) || strings.Contains(s, `"negative":"accent1"`) {
		t.Errorf("sidecar values did not win:\n%s", s)
	}
}

// The directory override, the per-OS config directory and --metadata are
// searched in order; the nearest wins.
func TestMetadataSidecarSearchOrder(t *testing.T) {
	testutil.IsolateUserDirs(t)
	t.Setenv(MetadataDirEnv, "")
	t.Cleanup(func() { SetMetadataOverride("") })
	tpl := copyShipped(t, "brand.pptx")

	// The per-OS config directory (the resolver's, whatever the host OS is).
	cands := userdirs.Current().Dirs(userdirs.KindConfig, "template-metadata", "")
	cfg := filepath.Join(cands[0].Path, "brand.json")
	writeJSON(t, cfg, `{"semantic_accents":{"negative":"accent6"}}`)
	acc, _, srcs, _ := parseSidecarMetadata(t, tpl)
	if acc["negative"] != "accent6" || len(srcs) != 2 || srcs[1].Kind != MetadataSourceDir {
		t.Fatalf("config dir: accents=%v sources=%+v", acc, srcs)
	}

	envDir := t.TempDir()
	t.Setenv(MetadataDirEnv, envDir)
	writeJSON(t, filepath.Join(envDir, "brand.json"), `{"semantic_accents":{"negative":"accent5"}}`)
	if acc, _, _, _ = parseSidecarMetadata(t, tpl); acc["negative"] != "accent5" {
		t.Errorf("env dir must outrank the config dir, got %v", acc)
	}

	writeJSON(t, filepath.Join(filepath.Dir(tpl), "brand"+MetadataSidecarSuffix), `{"semantic_accents":{"negative":"accent3"}}`)
	if acc, _, _, _ = parseSidecarMetadata(t, tpl); acc["negative"] != "accent3" {
		t.Errorf("the file beside the template must outrank the directories, got %v", acc)
	}

	flag := filepath.Join(t.TempDir(), "x.json")
	writeJSON(t, flag, `{"semantic_accents":{"negative":"accent1"}}`)
	SetMetadataOverride(flag)
	acc, _, srcs, _ = parseSidecarMetadata(t, tpl)
	if acc["negative"] != "accent1" || srcs[len(srcs)-1].Kind != MetadataSourceFlag {
		t.Errorf("--metadata must win: accents=%v sources=%+v", acc, srcs)
	}
}

// A broken sidecar is an error that names the sidecar, not the template.
func TestMetadataSidecarInvalidJSONNamesTheFile(t *testing.T) {
	testutil.IsolateUserDirs(t)
	t.Setenv(MetadataDirEnv, "")
	tpl := copyShipped(t, "brand.pptx")
	side := filepath.Join(filepath.Dir(tpl), "brand"+MetadataSidecarSuffix)
	writeJSON(t, side, `{"semantic_accents": `)
	r, err := OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := ParseMetadata(r); err == nil || !strings.Contains(err.Error(), side) {
		t.Errorf("ParseMetadata error = %v, want one naming %s", err, side)
	}
}

func TestAnalyzeRefreshesSidecarWithUnchangedPPTX(t *testing.T) {
	testutil.IsolateUserDirs(t)
	t.Setenv(MetadataDirEnv, "")
	tpl := copyShipped(t, "brand.pptx")
	side := filepath.Join(filepath.Dir(tpl), "brand"+MetadataSidecarSuffix)
	cache := NewMemoryCache(0)
	previous := ""
	for _, step := range []struct {
		document string
		accent   string
	}{
		{"", "accent2"},
		{`{"semantic_accents":{"negative":"accent3"}}`, "accent3"},
		{`{"semantic_accents":{"negative":"accent5"}}`, "accent5"},
		{"", "accent2"},
	} {
		if step.document != "" {
			writeJSON(t, side, step.document)
		} else if err := os.Remove(side); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		analysis, err := Analyze(tpl, cache, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := analysis.Theme.SemanticAccents["negative"]; got != step.accent {
			t.Fatalf("negative accent = %s, want %s", got, step.accent)
		}
		if analysis.Hash == previous {
			t.Error("changed sidecar kept the previous identity")
		}
		previous = analysis.Hash
	}
}
