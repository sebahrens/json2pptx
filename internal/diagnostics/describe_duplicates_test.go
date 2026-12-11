package diagnostics

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// The describe registry is built from a slice keyed by each entry's own Code:
// a duplicate must fail loudly instead of silently overwriting.
func TestIndexCodeMetasRejectsDuplicates(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic on a duplicate code")
		}
	}()
	indexCodeMetas([]patterns.FindingMeta{{Code: "X"}, {Code: "X"}})
}

func TestCodeMetasKeyedByOwnCode(t *testing.T) {
	if len(codeMetaRegistry) < len(codeMetas) {
		t.Fatalf("registry has %d entries for %d metas", len(codeMetaRegistry), len(codeMetas))
	}
	for code, meta := range codeMetaRegistry {
		if meta.Code != code {
			t.Errorf("registry key %q holds meta for %q", code, meta.Code)
		}
	}
}
