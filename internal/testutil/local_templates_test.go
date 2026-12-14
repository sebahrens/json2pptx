package testutil

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeLocalFixture(t *testing.T, dir, file, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, file)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// A downstream template under any file name joins every corpus list through the
// directory variable, with no rename to p-style and no per-test glob.
func TestExternalTemplateJoinsCorpus(t *testing.T) {
	t.Setenv(SkipLocalTemplatesEnv, "0")
	ext := t.TempDir()
	file := writeLocalFixture(t, ext, "acme-brand.pptx", "fixture")
	t.Setenv(LocalTemplatesEnv, ext+string(os.PathListSeparator)+filepath.Join(ext, "missing"))

	for _, list := range [][]string{AllTestTemplateNames(), CoreTemplateNames(), LocalTemplateNames()} {
		if !slices.Contains(list, "acme-brand") {
			t.Fatalf("acme-brand missing from %v", list)
		}
	}
	if got := TemplatePath("acme-brand"); got != file {
		t.Errorf("TemplatePath = %q, want %q", got, file)
	}
	if !slices.Contains(AllPaths(), file) || !slices.Contains(CorePaths(), file) || !slices.Contains(LocalPaths(), file) {
		t.Error("path lists omit the external template")
	}
	if !LocalTemplateAvailable("acme-brand") || LocalTemplateAvailable("midnight-blue") {
		t.Error("LocalTemplateAvailable must admit local names only")
	}
	// Tests that join a name onto TemplatesDir() still find the file, and the
	// shipped templates stay reachable there.
	dir := TemplatesDir()
	for _, name := range []string{"acme-brand.pptx", "midnight-blue.pptx"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("TemplatesDir() lacks %s: %v", name, err)
		}
	}
	if slices.Contains(AllBuiltinTemplateNames(), "acme-brand") {
		t.Error("an external template must not become a shipped built-in")
	}
}

func TestSkipLocalTemplatesDropsEveryLocalSource(t *testing.T) {
	ext := t.TempDir()
	writeLocalFixture(t, ext, "acme-brand.pptx", "fixture")
	t.Setenv(LocalTemplatesEnv, ext)
	t.Setenv(SkipLocalTemplatesEnv, "1")
	if got := LocalTemplateNames(); len(got) != 0 {
		t.Fatalf("local templates admitted despite opt-out: %v", got)
	}
	if TemplatesDir() != repoTemplatesDir() {
		t.Error("opt-out must leave TemplatesDir at the repository directory")
	}
}

func TestShippedNameCannotBeShadowedByLocalFile(t *testing.T) {
	t.Setenv(SkipLocalTemplatesEnv, "0")
	ext := t.TempDir()
	writeLocalFixture(t, ext, "midnight-blue.pptx", "impostor")
	t.Setenv(LocalTemplatesEnv, ext)
	if slices.Contains(LocalTemplateNames(), "midnight-blue") {
		t.Fatal("a local file must not replace a shipped template")
	}
}

func TestTemplateExceptionsLiveBesideTheTemplate(t *testing.T) {
	t.Setenv(SkipLocalTemplatesEnv, "0")
	ext := t.TempDir()
	writeLocalFixture(t, ext, "acme-brand.pptx", "fixture")
	writeLocalFixture(t, ext, "acme-brand.test-exceptions.json", `{
  "known_broken": [{"category": "layout_contrast", "tracking": "ACME-12"}],
  "skip_tests": ["TestStatementLayoutsAreStillRare"],
  "size_pins": {"title_pt": 28}
}`)
	t.Setenv(LocalTemplatesEnv, ext)

	ex := TemplateExceptionsFor(t, "acme-brand")
	if !ex.IsKnownBroken("layout_contrast") || ex.IsKnownBroken("other") {
		t.Errorf("known_broken not read: %+v", ex.KnownBroken)
	}
	if !ex.SkipsTest("TestStatementLayoutsAreStillRare") || !ex.SkipsTest("TestStatementLayoutsAreStillRare/acme-brand") || ex.SkipsTest("TestOther") {
		t.Errorf("skip_tests not honoured: %v", ex.SkipTests)
	}
	if ex.SizePins["title_pt"] != 28 {
		t.Errorf("size_pins not read: %v", ex.SizePins)
	}
	if none := TemplateExceptionsFor(t, "midnight-blue"); len(none.KnownBroken)+len(none.SkipTests) != 0 {
		t.Error("a template without an exceptions file has none")
	}
	if !strings.HasSuffix(TemplatePath("acme-brand"), "acme-brand.pptx") {
		t.Error("exceptions are looked up beside the template file")
	}
}
