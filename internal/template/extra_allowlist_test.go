package template_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// Entries in the file JSON2PPTX_TEST_ALLOWLIST names reach every sha256-keyed
// allow-list the template corpus reads, beside the testdata entries, and stay
// keyed by sha256 so the stale-entry checks that iterate them still fire
// (go-slide-creator-x0zg8).
func TestExtraAllowlistReachesTheCorpusLists(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	extra := filepath.Join(t.TempDir(), "downstream.json")
	entry := `{"template":"acme.pptx","sha256":"` + sha + `","tracking_issue":"ACME-1","reason":"r","checks":["layout contrast"]}`
	body := `{"conformance":{"exceptions":[` + entry + `]},"canonical_placeholders":{"exceptions":[` + entry + `]},"theme_corpus":{"exceptions":[` + entry + `]}}`
	if err := os.WriteFile(extra, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	baseline := len(loadThemeCorpusAllowlist(t))
	t.Setenv(testutil.AllowlistEnv, extra)

	if got := loadAllowlist(t).Exceptions; len(got) == 0 || got[len(got)-1].SHA256 != sha || !got[len(got)-1].waives("layout contrast") {
		t.Errorf("conformance allow-list lacks the downstream entry: %+v", got)
	}
	if got := loadCanonicalAllowlist(t).Exceptions; len(got) == 0 || got[len(got)-1].SHA256 != sha {
		t.Errorf("canonical allow-list lacks the downstream entry: %+v", got)
	}
	theme := loadThemeCorpusAllowlist(t)
	if len(theme) != baseline+1 || theme[len(theme)-1].SHA256 != sha {
		t.Errorf("theme-corpus allow-list lacks the downstream entry: %+v", theme)
	}
	// The entry keys on the hash, so it waives nothing on a template it does not name.
	if got := lookupException(t, "midnight-blue.pptx", "layout contrast"); got != "" {
		t.Errorf("a downstream entry leaked to midnight-blue: %q", got)
	}
}

// The theme-corpus gate for atlas-multimaster is waived through its sha256 entry
// (the list that was a Go slice keyed by file name).
func TestThemeCorpusAllowlistKeysOnSHA256(t *testing.T) {
	t.Setenv(testutil.AllowlistEnv, "")
	if got := lookupException(t, "atlas-multimaster.pptx", "layout contrast"); got != "go-slide-creator-ot18w" {
		t.Errorf("atlas-multimaster layout contrast tracking = %q", got)
	}
	if got := lookupException(t, "atlas-multimaster.pptx", "scheme colors"); got != "" {
		t.Errorf("an entry waives only the gates it names: %q", got)
	}
	if got := lookupException(t, "midnight-blue.pptx", "layout contrast"); got != "" {
		t.Errorf("midnight-blue is not allow-listed: %q", got)
	}
}
