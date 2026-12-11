package template

import (
	"fmt"
	"testing"
)

// TestConformanceIgnoresDeclaredVariants pins go-slide-creator-r4afr: a layout
// whose layout_hints entry sets variant_of is an intentional sibling of its
// base, so the duplicate-signature and rename checks never see it.
func TestConformanceIgnoresDeclaredVariants(t *testing.T) {
	plain := analyzerFixture(t, `{"version":"1.0"}`, false)
	r, err := OpenTemplate(plain)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	layouts, err := ParseLayouts(r)
	if err != nil || len(layouts) < 3 {
		t.Fatalf("layouts: %v (%d)", err, len(layouts))
	}
	if got := withoutDeclaredVariants(r, layouts); len(got) != len(layouts) {
		t.Fatalf("no metadata hints: got %d layouts, want %d", len(got), len(layouts))
	}

	base, variant := layouts[0].ID, layouts[1].ID
	meta := fmt.Sprintf(`{"version":"1.0","layout_hints":{%q:{"family":"f"},%q:{"family":"f","variant_of":%q}}}`, base, variant, base)
	r2, err := OpenTemplate(analyzerFixture(t, meta, false))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r2.Close() }()
	got := withoutDeclaredVariants(r2, layouts)
	if len(got) != len(layouts)-1 {
		t.Fatalf("got %d layouts, want %d (the declared variant dropped)", len(got), len(layouts)-1)
	}
	for _, l := range got {
		if l.ID == variant {
			t.Errorf("declared variant %s is still checked", variant)
		}
	}
}
