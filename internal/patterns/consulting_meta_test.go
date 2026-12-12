package patterns

import "testing"

// Every consulting pattern carries its own selection guidance, taxonomy
// category and recommend rule; a missing one used to yield silent empties.
func TestConsultingPatternsCarryTheirMetadata(t *testing.T) {
	n := 0
	for _, reg := range Default().List() {
		p, ok := reg.(*consultingPattern)
		if !ok {
			continue
		}
		n++
		if p.useWhen == "" || p.category == "" || p.rationale == "" || len(p.keywords) == 0 {
			t.Errorf("%s: useWhen/category/rationale/keywords must all be set", p.name)
		}
	}
	if n != 20 {
		t.Errorf("consulting patterns = %d, want 20", n)
	}
}
