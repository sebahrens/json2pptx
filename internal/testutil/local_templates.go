package testutil

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// This file is the one way a template that is not shipped joins the test
// corpus. A downstream user drops the file in either of two places and every
// corpus test that iterates AllTestTemplateNames / CoreTemplateNames picks it
// up under its file name:
//
//   - templates/local/*.pptx (gitignored with the rest of templates/), or
//   - any directory listed in JSON2PPTX_TEST_TEMPLATES_DIR
//     (os.PathListSeparator separated; each holds *.pptx files).
//
// templates/p-style.pptx stays admitted as the original local name. A template
// may carry a sibling <name>.test-exceptions.json (see TemplateExceptions) so
// the cases a template is known to fail live beside the template and not in a
// table keyed by file name inside a test. JSON2PPTX_SKIP_LOCAL_TEMPLATES=1
// switches every one of these sources off, which reproduces CI.

const (
	// LocalTemplatesEnv lists extra directories of *.pptx files for the corpus.
	LocalTemplatesEnv = "JSON2PPTX_TEST_TEMPLATES_DIR"
	// SkipLocalTemplatesEnv set to "1" restricts the corpus to shipped templates.
	SkipLocalTemplatesEnv = "JSON2PPTX_SKIP_LOCAL_TEMPLATES"
	// legacyLocalTemplate is the one name always looked for in templates/.
	legacyLocalTemplate = "p-style"
)

// localTemplateFiles maps every admitted local template name to its file.
// templatesDir is the repository templates/ directory.
func localTemplateFiles(templatesDir string) map[string]string {
	files := map[string]string{}
	if os.Getenv(SkipLocalTemplatesEnv) == "1" {
		return files
	}
	add := func(name, path string) {
		if _, shipped := builtinTemplateCoverage[name]; shipped {
			return
		}
		if _, dup := files[name]; dup {
			return
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() { //nolint:gosec // stat only; the path comes from the operator's own template directories
			files[name] = path
		}
	}
	add(legacyLocalTemplate, filepath.Join(templatesDir, legacyLocalTemplate+".pptx"))
	dirs := []string{filepath.Join(templatesDir, "local")}
	for _, d := range filepath.SplitList(os.Getenv(LocalTemplatesEnv)) {
		if d = strings.TrimSpace(d); d != "" {
			dirs = append(dirs, d)
		}
	}
	for _, dir := range dirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.pptx"))
		sort.Strings(matches)
		for _, m := range matches {
			add(strings.TrimSuffix(filepath.Base(m), ".pptx"), m)
		}
	}
	return files
}

// localTestTemplateNames returns the sorted names of the admitted local
// templates for the given repository templates directory.
func localTestTemplateNames(templatesDir string) []string {
	files := localTemplateFiles(templatesDir)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// LocalTemplateNames returns the names of the local (non-shipped) templates
// that joined the corpus, sorted.
func LocalTemplateNames() []string { return localTestTemplateNames(repoTemplatesDir()) }

// LocalPaths returns the absolute paths of the local templates, in name order.
func LocalPaths() []string {
	files := localTemplateFiles(repoTemplatesDir())
	var paths []string
	for _, n := range LocalTemplateNames() {
		paths = append(paths, files[n])
	}
	return paths
}

// CorePaths returns the paths of the TierCore templates plus the local ones,
// in the order of CoreTemplateNames.
func CorePaths() []string { return pathsOf(CoreTemplateNames()) }

// AllPaths returns the paths of every shipped and local template, in the
// order of AllTestTemplateNames. TestTemplatePaths is the same list.
func AllPaths() []string { return pathsOf(AllTestTemplateNames()) }

func pathsOf(names []string) []string {
	paths := make([]string, 0, len(names))
	for _, n := range names {
		paths = append(paths, TemplatePath(n))
	}
	return paths
}

// TemplatePath returns the file of a shipped or admitted local template by
// name, or the path it would have under templates/ when it is neither.
func TemplatePath(name string) string {
	if p, ok := localTemplateFiles(repoTemplatesDir())[name]; ok {
		return p
	}
	return filepath.Join(repoTemplatesDir(), name+".pptx")
}

// LocalTemplateAvailable reports whether the named local template joined the
// corpus. Only admitted local templates are reported; shipped names are false.
func LocalTemplateAvailable(name string) bool {
	_, ok := localTemplateFiles(repoTemplatesDir())[name]
	return ok
}

// TemplateExceptions is the content of <name>.test-exceptions.json, kept next
// to the template it describes.
type TemplateExceptions struct {
	// KnownBroken lists corpus categories the template is known to fail, each
	// with the issue that tracks it.
	KnownBroken []KnownBroken `json:"known_broken"`
	// SkipTests lists test names (the top-level Test function, or a
	// subtest path) that must not run for this template.
	SkipTests []string `json:"skip_tests"`
	// SizePins holds per-template measured values a corpus test pins.
	SizePins map[string]float64 `json:"size_pins"`
}

// KnownBroken is one tracked, accepted failure category.
type KnownBroken struct {
	Category string `json:"category"`
	Tracking string `json:"tracking"`
	Reason   string `json:"reason,omitempty"`
}

// TemplateExceptionsFor reads <name>.test-exceptions.json beside the template
// file. A missing file yields the zero value; a malformed one fails the test.
func TemplateExceptionsFor(t testing.TB, name string) TemplateExceptions {
	t.Helper()
	var ex TemplateExceptions
	path := strings.TrimSuffix(TemplatePath(name), ".pptx") + ".test-exceptions.json"
	data, err := os.ReadFile(path)
	if err != nil {
		return ex
	}
	if err := json.Unmarshal(data, &ex); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return ex
}

// IsKnownBroken reports whether the template's exceptions file lists the
// category.
func (e TemplateExceptions) IsKnownBroken(category string) bool {
	for _, kb := range e.KnownBroken {
		if kb.Category == category {
			return true
		}
	}
	return false
}

// SkipsTest reports whether the exceptions file lists the test (by the name
// t.Name() returns, or any parent of it).
func (e TemplateExceptions) SkipsTest(testName string) bool {
	for _, s := range e.SkipTests {
		if testName == s || strings.HasPrefix(testName, s+"/") {
			return true
		}
	}
	return false
}

// SkipIfTemplateExcepted skips t when the template's exceptions file lists it.
func SkipIfTemplateExcepted(t *testing.T, name string) {
	t.Helper()
	if TemplateExceptionsFor(t, name).SkipsTest(t.Name()) {
		t.Skipf("%s lists %s in skip_tests", name, t.Name())
	}
}

var (
	corpusDirMu    sync.Mutex
	corpusDirCache = map[string]string{}
)

// corpusTemplatesDir is the directory behind TemplatesDir. Local templates in
// templates/ (p-style) already sit in the repository directory; templates from
// templates/local or JSON2PPTX_TEST_TEMPLATES_DIR do not, so tests that join
// a name onto the directory would not find them. In that case the directory is
// a temp directory linking everything, keyed by the file set so concurrent test
// binaries share it.
func corpusTemplatesDir() string {
	repo := repoTemplatesDir()
	var outside []string
	for name, path := range localTemplateFiles(repo) {
		if filepath.Dir(path) != repo {
			outside = append(outside, name+"="+path)
		}
	}
	if len(outside) == 0 {
		return repo
	}
	sort.Strings(outside)
	sum := sha256.Sum256([]byte(strings.Join(outside, "\n")))
	key := hex.EncodeToString(sum[:6])

	corpusDirMu.Lock()
	defer corpusDirMu.Unlock()
	if dir, ok := corpusDirCache[key]; ok {
		return dir
	}
	dir := filepath.Join(os.TempDir(), "json2pptx-test-templates-"+key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return repo
	}
	link := func(target, name string) {
		l := filepath.Join(dir, name)
		if _, err := os.Lstat(l); err == nil {
			return
		}
		_ = os.Symlink(target, l)
	}
	if entries, err := os.ReadDir(repo); err == nil {
		for _, e := range entries {
			link(filepath.Join(repo, e.Name()), e.Name())
		}
	}
	for _, kv := range outside {
		name, path, _ := strings.Cut(kv, "=")
		link(path, name+".pptx")
	}
	corpusDirCache[key] = dir
	return dir
}
