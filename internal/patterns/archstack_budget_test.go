package patterns

import (
	"strings"
	"testing"
)

// A tier's description is a line on a lane block, so the old per-count
// character budgets are gone: the warning is for a stack taller than the
// slide, and rails still hold about 26 wide characters
// (go-slide-creator-y6wo8).
func TestArchStackDescriptionBudgets(t *testing.T) {
	p := &archStack{}
	ctx := themeCtx()
	v := &ArchStackValues{SideRails: []string{"Security", "Ops", "Data"}}
	for i := 0; i < 6; i++ {
		v.Tiers = append(v.Tiers, ArchStackTier{Label: "Tier", Description: "Brief"})
	}
	if got := p.PostExpandWarnings(ctx, v, nil); len(got) != 0 {
		t.Fatalf("six one-line descriptions should fit: %v", got)
	}
	long := strings.Repeat("word ", 48)
	for i := range v.Tiers {
		v.Tiers[i].Description = long
	}
	got := p.PostExpandWarnings(ctx, v, nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], ErrCodeBodyTooLong) || !strings.Contains(got[0], "description") {
		t.Fatalf("six 240-character descriptions overflow the slide and should warn once: %v", got)
	}
	// Side rails hold about 26 wide characters.
	for i := range v.Tiers {
		v.Tiers[i].Description = "Brief"
	}
	v.SideRails[0] = strings.Repeat("W", 27)
	if got := p.PostExpandWarnings(ctx, v, nil); len(got) != 1 || !strings.Contains(got[0], "side_rails[0]") {
		t.Fatalf("rail unbroken warning: %v", got)
	}
}
