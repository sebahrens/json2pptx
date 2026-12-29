package generator

import (
	"strings"
	"testing"
)

// The footer line carries a run property of its own, or LibreOffice draws it in
// Times; a line too long for one line of a narrow slot wraps instead of being
// cut (go-slide-creator-xf18a).
func TestFooterPlaceholderRunAndWrap(t *testing.T) {
	cfg := &FooterConfig{Enabled: true, LeftText: "Confidential - Audit Committee"}
	got := footerPlaceholderContent("ftr", cfg, false, 0, nil, "")
	if !strings.Contains(got, `noProof="1"`) || strings.Contains(got, "sz=") {
		t.Errorf("ftr run = %s, want noProof and the inherited size", got)
	}

	fits := func(s string, _ int64, _ int) bool { return len(s) <= 20 }
	long := cfg.LeftText + " - Cobalt Insurance"
	if n := wrappedFooterLines(long, 1, fits); n != 3 {
		t.Errorf("wrapped lines = %d, want 3", n)
	}
	if wrapsWithin(long, 1, 2, fits) || !wrapsWithin(long, 1, 3, fits) {
		t.Error("a three-line footer fits only a box that takes three")
	}
	if got := footerBoxMaxLines(320040); got != 3 {
		t.Errorf("320040 EMU box takes %d lines, want 3 (two, plus one by growing)", got)
	}
	if got := footerBoxMaxLines(182880); got != 1 {
		t.Errorf("182880 EMU box takes %d lines, want 1", got)
	}
}
