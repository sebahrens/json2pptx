package testutil

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Extra allow-list entries from outside the repository (go-slide-creator-x0zg8).
//
// The corpus gates keep their exceptions as sha256-keyed entries in testdata
// files. A downstream template needs entries of its own without editing that
// upstream test data: JSON2PPTX_TEST_ALLOWLIST names one or more JSON files
// (separated like PATH) whose content has one section per allow-list:
//
//	{
//	  "conformance":            {"exceptions": [{"template": "acme.pptx", "sha256": "...", "tracking_issue": "ACME-1", "reason": "...", "checks": ["layout contrast"]}]},
//	  "canonical_placeholders": {"exceptions": [...]},
//	  "text_fit":               {"exceptions": [...]},
//	  "layout_expectations":    {"exceptions": [{"template": "acme.pptx", "sha256": "...", "slide_type": "content", "layout_id": "slideLayout2"}]}
//	}
//
// A section has the schema of the testdata file it extends. Entries stay
// sha256-keyed, so one can never apply to another template, and each list's
// own stale-entry check still fires for an entry that matches no template.
const AllowlistEnv = "JSON2PPTX_TEST_ALLOWLIST"

// Names of the allow-list sections.
const (
	AllowlistConformance   = "conformance"
	AllowlistCanonical     = "canonical_placeholders"
	AllowlistTextFit       = "text_fit"
	AllowlistThemeCorpus   = "theme_corpus"
	AllowlistLayoutChoices = "layout_expectations"
)

// WithExtraAllowlist returns entries followed by the "exceptions" of section
// list from every file JSON2PPTX_TEST_ALLOWLIST names. An unreadable or
// malformed file fails the test: a typo must not silently drop the exceptions
// a downstream template depends on.
func WithExtraAllowlist[E any](t testing.TB, list string, entries []E) []E {
	t.Helper()
	for _, path := range filepath.SplitList(os.Getenv(AllowlistEnv)) {
		if path = strings.TrimSpace(path); path == "" {
			continue
		}
		data, err := os.ReadFile(path) //nolint:gosec // an operator-chosen allowlist path from the environment
		if err != nil {
			t.Fatalf("%s: %v", AllowlistEnv, err)
		}
		var sections map[string]struct {
			Exceptions []E `json:"exceptions"`
		}
		if err := json.Unmarshal(data, &sections); err != nil {
			t.Fatalf("%s: %s: %v", AllowlistEnv, path, err)
		}
		entries = append(entries, sections[list].Exceptions...)
	}
	return entries
}

// FileSHA256 is the lower-case hex sha256 of the file at path, the key every
// allow-list entry uses.
func FileSHA256(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("sha256 of %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
