package template

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// oneContentVariant is a title + body layout, a "One Content" structurally.
func oneContentVariant(id int, name string) types.LayoutMetadata {
	l := types.LayoutMetadata{ID: fmt.Sprintf("slideLayout%d", id), Name: name, Placeholders: []types.PlaceholderInfo{
		{ID: "Title 1", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}},
		{ID: "Content Placeholder 2", Type: types.PlaceholderBody, Index: 1, Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 8000000, Height: 4000000}, MaxChars: 600},
	}}
	ClassifyLayout(&l)
	return l
}

func warnsNamed(checks []ConformanceCheck, check string) []ConformanceCheck {
	var out []ConformanceCheck
	for _, c := range checks {
		if c.Check == check && c.Status == ConformanceStatusWarn {
			out = append(out, c)
		}
	}
	return out
}

// A catalog with many variants of one role gets a rename suggestion for the
// one layout chosen for the role, not one per variant (go-slide-creator-5b1f4).
func TestRenameSuggestedOnlyForChosenLayoutPerRole(t *testing.T) {
	var layouts []types.LayoutMetadata
	for i := 0; i < 21; i++ {
		layouts = append(layouts, oneContentVariant(i+2, fmt.Sprintf("Content Variant %d", i+1)))
	}
	checks := checkLayoutNameMismatches(layouts)
	if len(checks) != 1 {
		t.Fatalf("got %d rename warnings, want 1: %+v", len(checks), checks)
	}
}

// With a layout already named for the role, nothing else is asked to rename.
func TestNoRenameSuggestionWhenCanonicalNameExists(t *testing.T) {
	layouts := []types.LayoutMetadata{oneContentVariant(2, "One Content"), oneContentVariant(3, "Photo Content"), oneContentVariant(4, "Dark Content")}
	if checks := checkLayoutNameMismatches(layouts); len(checks) != 0 {
		t.Fatalf("got rename warnings %+v, want none", checks)
	}
}

// Colour / photo variants are deliberate: only layouts of one name family with
// the same signature are duplicates.
func TestDuplicateSignatureNeedsSameNameFamily(t *testing.T) {
	variants := []types.LayoutMetadata{oneContentVariant(2, "One Content"), oneContentVariant(3, "Dark Variant"), oneContentVariant(4, "Photo Page")}
	if checks := checkDuplicateLayoutSignatures(variants); len(checks) != 0 {
		t.Errorf("distinct names flagged as duplicates: %+v", checks)
	}
	family := []types.LayoutMetadata{oneContentVariant(2, "Title and Content 01"), oneContentVariant(3, "Title and Content 02")}
	if checks := checkDuplicateLayoutSignatures(family); len(checks) != 1 {
		t.Errorf("same-family layouts: got %+v, want one duplicate warning", checks)
	}
}

// One WARN per check, listing the affected layouts, instead of one per layout.
func TestAggregateWarningsMergesPerCheck(t *testing.T) {
	var checks []ConformanceCheck
	for i := 0; i < 90; i++ {
		checks = append(checks,
			ConformanceCheck{Category: "geometry", Check: titleGeometryCheck, Status: ConformanceStatusWarn, Detail: fmt.Sprintf("Layout %d differs", i)},
			ConformanceCheck{Category: "content", Check: "No fixed text in layout shapes", Status: ConformanceStatusWarn, Detail: fmt.Sprintf("slideLayout%d.xml shape \"Confidential\"", i)},
		)
	}
	checks = append(checks,
		ConformanceCheck{Category: "layout", Check: "Single", Status: ConformanceStatusWarn, Detail: "only one"},
		ConformanceCheck{Category: "layout", Check: "Failing", Status: ConformanceStatusFail, Detail: "a"},
		ConformanceCheck{Category: "layout", Check: "Failing", Status: ConformanceStatusFail, Detail: "b"},
	)
	got := aggregateConformanceWarnings(checks)
	if n := len(warnsNamed(got, titleGeometryCheck)); n != 1 {
		t.Errorf("title geometry warnings = %d, want 1", n)
	}
	if n := len(warnsNamed(got, "No fixed text in layout shapes")); n != 1 {
		t.Errorf("static text warnings = %d, want 1", n)
	}
	merged := warnsNamed(got, titleGeometryCheck)[0]
	if !strings.Contains(merged.Detail, "90") {
		t.Errorf("merged detail %q does not state the count", merged.Detail)
	}
	if len(warnsNamed(got, "Single")) != 1 || len(warnsNamed(got, "Single")[0].Detail) != len("only one") {
		t.Errorf("a lone warning must pass through unchanged: %+v", warnsNamed(got, "Single"))
	}
	fails := 0
	for _, c := range got {
		if c.Status == ConformanceStatusFail {
			fails++
		}
	}
	if fails != 2 {
		t.Errorf("FAIL checks = %d, want both kept", fails)
	}
}
