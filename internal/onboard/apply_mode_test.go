//go:build !windows

package onboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// EmbedHints rewriting a template in place keeps its permission bits
// (go-slide-creator-ujpmv).
func TestEmbedHintsKeepsFileMode(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "m.pptx")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil { //nolint:gosec // same: a world-readable file is the case under test
		t.Fatal(err)
	}
	if err := EmbedHints(p, p, map[string]types.LayoutHint{}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Errorf("mode after embed = %v, want 0644", st.Mode().Perm())
	}
}
