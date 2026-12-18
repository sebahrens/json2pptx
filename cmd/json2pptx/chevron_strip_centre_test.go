package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A thin numbered-step chevron strip is a block the composition centres in the
// content frame, and its descriptions take the same type scale as its labels
// (go-slide-creator-2wl9u, measured: not a defect). The ink's centre sits at
// most 8% of the frame above the geometric centre (the optical lift: a
// description box is taller than its one line of text) and never below it, and
// a strip with descriptions sets no worded text under 18pt (the bare strip's
// labels are grown at render time, not by the pattern). The phase-roadmap hangs from the body line by
// the owner's decision and is not held to this.
func TestThinChevronStripSitsAtTheOpticalCentre(t *testing.T) {
	cases := []sparseFillCase{
		{name: "four bare chevrons", pattern: "numbered-step-strip",
			values: `{"style":"chevron","steps":[{"label":"Request"},{"label":"Approve"},{"label":"Select"},{"label":"Onboard"}]}`},
		{name: "four chevrons with one line each", pattern: "numbered-step-strip",
			values:    `{"style":"chevron","steps":[{"label":"Request","body":"Hiring manager files"},{"label":"Approve","body":"Finance signs off"},{"label":"Select","body":"Panel interviews"},{"label":"Onboard","body":"Day one ready"}]}`,
			minTextPt: 18},
	}
	for _, tpl := range []string{"midnight-blue", "warm-coral", "atlas-multimaster", "harbor-artwork", "studio-rail"} {
		if _, err := os.Stat(filepath.Join("..", "..", "templates", tpl+".pptx")); err != nil {
			t.Logf("template %s not present; skipped", tpl)
			continue
		}
		for _, c := range cases {
			m := measureSparseFill(t, tpl, c)
			lift := (m.below - m.above) / 2
			t.Logf("%-18s %-34s above=%3.0f%% below=%3.0f%% lift=%4.1f%% minPt=%.0f", tpl, c.name, 100*m.above, 100*m.below, 100*lift, m.minPt)
			if lift < -0.02 || lift > 0.08 {
				t.Errorf("%s on %s: the ink's centre sits %.1f%% of the frame above the geometric centre, want between -2%% and 8%%", c.name, tpl, 100*lift)
			}
			if m.minPt < c.minTextPt {
				t.Errorf("%s on %s: the smallest worded text is %.1fpt, want at least %.0fpt (labels and descriptions share the scale)", c.name, tpl, m.minPt, c.minTextPt)
			}
		}
	}
}
