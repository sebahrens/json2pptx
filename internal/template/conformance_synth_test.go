package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func synthBase() types.LayoutMetadata {
	l := types.LayoutMetadata{ID: "slideLayout2", Name: "One Content", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}},
		{ID: "body", Type: types.PlaceholderBody, Index: 1, Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 8000000, Height: 4000000}, MaxChars: 600},
	}}
	ClassifyLayout(&l)
	return l
}

// A role the engine synthesizes at generation (Blank + Title, Two Content) is a
// WARN naming the synthesis, not a FAIL: the synthesizer and the check must
// agree about whether the template is usable (go-slide-creator-phsw6).
func TestMissingSynthesizableLayoutWarns(t *testing.T) {
	checks := checkMandatoryLayouts([]types.LayoutMetadata{synthBase()})
	for _, role := range []string{CanonicalRoleBlankTitle, CanonicalRoleTwoContent} {
		status, detail := mandatoryStatus(checks, role)
		if status != ConformanceStatusWarn || !strings.Contains(detail, "synthesi") {
			t.Errorf("%s = %q (%s), want WARN naming synthesis", role, status, detail)
		}
	}
	// Roles the engine cannot synthesize still FAIL.
	if status, _ := mandatoryStatus(checks, CanonicalRoleClosing); status != ConformanceStatusFail {
		t.Errorf("Closing = %q, want FAIL", status)
	}
}

// With no content layout to synthesize from, the missing role still FAILs.
func TestMissingSynthesizableLayoutFailsWithoutBase(t *testing.T) {
	checks := checkMandatoryLayouts([]types.LayoutMetadata{{ID: "slideLayout1", Name: "Blank"}})
	if status, detail := mandatoryStatus(checks, CanonicalRoleBlankTitle); status != ConformanceStatusFail {
		t.Errorf("Blank + Title = %q (%s), want FAIL", status, detail)
	}
}
