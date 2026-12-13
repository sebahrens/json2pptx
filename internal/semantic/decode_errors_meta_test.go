package semantic

import (
	"sort"
	"testing"
)

// go-slide-creator-3xtmc: every wrong-typed meta field is reported in the first
// response, not one per call.
func TestWrongTypedMetaFieldsAreAllReported(t *testing.T) {
	doc := `{"meta":{"title":["a"],"template":5,"date":{},"chrome":"x","waivers":"all","archetype":7},"slides":[{"kind":"title","title":"Hello world deck"}]}`
	_, ds := ParseJSON([]byte(doc))
	var paths []string
	for _, d := range ds {
		paths = append(paths, d.Path)
	}
	sort.Strings(paths)
	want := []string{"meta.archetype", "meta.chrome", "meta.date", "meta.template", "meta.title", "meta.waivers"}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("paths = %v, want %v", paths, want)
		}
	}
	// One wrong field still reports exactly one finding.
	_, ds = ParseJSON([]byte(`{"meta":{"title":"T","archetype":7},"slides":[]}`))
	if len(ds) != 1 {
		t.Errorf("one wrong field reported %d findings: %v", len(ds), ds)
	}
}
