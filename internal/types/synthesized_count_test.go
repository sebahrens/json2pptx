package types

import "testing"

func TestSynthesizedLayoutCount(t *testing.T) {
	a := &TemplateAnalysis{Layouts: []LayoutMetadata{{ID: "slideLayout1"}, {ID: "slideLayout2"}, {ID: "slideLayout3"}}}
	if n := a.SynthesizedLayoutCount(); n != 0 {
		t.Errorf("no synthesis = %d, want 0", n)
	}
	a.Synthesis = &SynthesisManifest{LayoutIDs: []string{"slideLayout3", "slideLayout9"}}
	if n := a.SynthesizedLayoutCount(); n != 1 {
		t.Errorf("one synthesized layout = %d, want 1 (ids not in Layouts do not count)", n)
	}
}
