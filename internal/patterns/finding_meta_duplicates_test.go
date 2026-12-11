package patterns

import "testing"

// findingMetaRegistry is built from findingMetas keyed by each entry's own
// Code; a duplicate must fail loudly instead of silently overwriting.
func TestIndexFindingMetasRejectsDuplicates(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic on a duplicate code")
		}
	}()
	indexFindingMetas([]FindingMeta{{Code: "X"}, {Code: "X"}})
}

func TestFindingMetaRegistryKeysMatchCodes(t *testing.T) {
	for code, meta := range findingMetaRegistry {
		if meta.Code != code {
			t.Errorf("registry key %q holds meta for %q", code, meta.Code)
		}
	}
}
