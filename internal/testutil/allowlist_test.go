package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

type probeEntry struct {
	Template string `json:"template"`
	SHA256   string `json:"sha256"`
}

func TestWithExtraAllowlistAppendsNamedSectionFromEveryFile(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.json")
	b := filepath.Join(dir, "b.json")
	if err := os.WriteFile(a, []byte(`{"conformance":{"exceptions":[{"template":"a.pptx","sha256":"aa"}]},"text_fit":{"exceptions":[{"template":"other.pptx","sha256":"zz"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte(`{"conformance":{"exceptions":[{"template":"b.pptx","sha256":"bb"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	base := []probeEntry{{Template: "shipped.pptx", SHA256: "00"}}

	t.Setenv(AllowlistEnv, "")
	if got := WithExtraAllowlist(t, AllowlistConformance, base); len(got) != 1 {
		t.Fatalf("no env: %+v, want the testdata entries only", got)
	}

	t.Setenv(AllowlistEnv, a+string(os.PathListSeparator)+b)
	got := WithExtraAllowlist(t, AllowlistConformance, base)
	if len(got) != 3 || got[0].Template != "shipped.pptx" || got[1].SHA256 != "aa" || got[2].SHA256 != "bb" {
		t.Errorf("conformance entries = %+v, want shipped, then a.json's, then b.json's", got)
	}
	if got := WithExtraAllowlist(t, AllowlistCanonical, base); len(got) != 1 {
		t.Errorf("a section no file names must add nothing: %+v", got)
	}
	if got := WithExtraAllowlist(t, AllowlistTextFit, base); len(got) != 2 || got[1].Template != "other.pptx" {
		t.Errorf("text_fit entries = %+v", got)
	}
}
