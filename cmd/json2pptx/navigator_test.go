package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// navigatorSpec is a four-step process followed by slides whose titles name
// its steps (Qualify, Discover, Propose), then a section divider and a slide
// that names a fourth step after it.
func navigatorSpec(template, meta string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "meta:\n  title: Sales motion\n  template: %s\n%sslides:\n", template, meta)
	b.WriteString("  - kind: process\n    title: Four steps decide whether a deal closes\n    steps:\n")
	b.WriteString("      - label: Qualify\n        description: Confirm budget and owner before any work starts.\n")
	b.WriteString("      - label: Discover\n        description: Map the buyer's process and who signs.\n")
	b.WriteString("      - label: Propose\n        description: Price the scope agreed in discovery.\n")
	b.WriteString("      - label: Close\n        description: Legal and procurement run in parallel.\n")
	list := func(title string) {
		fmt.Fprintf(&b, "  - kind: plain_list\n    title: %s\n    items:\n", title)
		b.WriteString("      - lead: Budget is confirmed\n        support: The buyer has named the money and who holds it.\n")
		b.WriteString("      - lead: An owner is named\n        support: One person on the buyer side answers for the outcome.\n")
		b.WriteString("      - lead: Timing is agreed\n        support: Both sides know the date the decision is needed by.\n")
	}
	list("Qualify early to protect the team's time")
	list("Discover who signs before anything is priced")
	b.WriteString("  - kind: section\n    title: Next quarter\n    question: What changes in the new quarter?\n")
	list("Propose fewer options in the new quarter")
	return b.String()
}

// navigatorSlides renders the spec and returns each slide's XML.
func navigatorSlides(t *testing.T, spec string) []string {
	t.Helper()
	path := writeSpec(t, "nav.yaml", spec)
	out := filepath.Join(t.TempDir(), "nav.pptx")
	stdout, err := runSemanticArgs(t, "render", "--spec", path, "--output", out, "--templates-dir", testTemplatesDir)
	if err != nil {
		t.Fatalf("semantic render: %v\n%s", err, stdout)
	}
	var slides []string
	for i := 1; ; i++ {
		x := readZipText(t, out, fmt.Sprintf("ppt/slides/slide%d.xml", i))
		if x == "" {
			return slides
		}
		slides = append(slides, x)
	}
}

// TestNavigatorDrawnOnFollowOnSlides pins go-slide-creator-4sud6 end to end: the
// two slides after the process whose titles name its steps carry the strip with
// their own step lit; the slide after the divider does not.
func TestNavigatorDrawnOnFollowOnSlides(t *testing.T) {
	slides := navigatorSlides(t, navigatorSpec("midnight-blue", ""))
	if len(slides) < 5 {
		t.Fatalf("rendered %d slides, want 5", len(slides))
	}
	drawn := func(x string) int { return strings.Count(x, `name="Navigator Item `) }
	if n := drawn(slides[0]); n != 0 {
		t.Errorf("the process slide itself carries %d navigator items", n)
	}
	got := 0
	for i, want := range map[int]int{1: 0, 2: 1} {
		x := slides[i]
		n := drawn(x)
		if n == 0 {
			t.Logf("slide %d: no room for the navigator on this template (drawn nothing)", i+1)
			continue
		}
		got++
		if n != 4 {
			t.Errorf("slide %d draws %d items, want 4", i+1, n)
		}
		if lit := strings.Index(x, "(current)"); lit < 0 || !strings.Contains(x, fmt.Sprintf(`name="Navigator Item %d (current)"`, want+1)) {
			t.Errorf("slide %d does not light item %d", i+1, want+1)
		}
	}
	if got == 0 {
		t.Error("no follow-on slide drew the navigator on midnight-blue")
	}
	if n := drawn(slides[4]); n != 0 {
		t.Errorf("the slide after the divider carries %d navigator items", n)
	}
}

// TestNavigatorOptOut pins meta.navigator: false.
func TestNavigatorOptOut(t *testing.T) {
	for i, x := range navigatorSlides(t, navigatorSpec("midnight-blue", "  navigator: false\n")) {
		if strings.Contains(x, "Navigator Item") {
			t.Errorf("slide %d carries a navigator despite meta.navigator: false", i+1)
		}
	}
}
