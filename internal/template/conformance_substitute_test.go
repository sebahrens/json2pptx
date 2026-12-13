package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The WARN for a substitutable role names the layout generation really binds:
// a blank slide resolves to the title canvas, not the cover, and a divider whose
// only text slot is the section number binds to a layout that can hold its title
// (go-slide-creator-lt3vw).
func TestSubstituteWarnNamesTheLayoutGenerationBinds(t *testing.T) {
	cover := types.LayoutMetadata{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle}, {ID: "subtitle", Type: types.PlaceholderSubtitle, Index: 1},
	}}
	canvas := types.LayoutMetadata{ID: "slideLayout7", Name: "Blank + Title", Tags: []string{"title-slide", "blank-title"}, Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle},
	}}
	numberDivider := types.LayoutMetadata{ID: "slideLayout4", Name: "Section Divider", Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{
		{ID: "Section Number", Type: types.PlaceholderBody, Index: 1, MaxChars: 2, Role: types.PlaceholderRoleSectionNumber},
	}}
	checks := checkMandatoryLayouts([]types.LayoutMetadata{cover, synthBase(), canvas, numberDivider})

	status, detail := mandatoryStatus(checks, CanonicalRoleBlank)
	if status != ConformanceStatusWarn || !strings.Contains(detail, `"Blank + Title" (ID: slideLayout7)`) || strings.Contains(detail, "Title Slide") {
		t.Errorf("Blank = %q (%s), want WARN naming Blank + Title", status, detail)
	}
	seen := false
	for _, c := range checks {
		if c.Check != "Section Divider: has title placeholder" {
			continue
		}
		seen = true
		if c.Status != ConformanceStatusWarn || !strings.Contains(c.Detail, "does not use it for this role") || !strings.Contains(c.Detail, "(ID: slideLayout") {
			t.Errorf("section title check = %q (%s), want a WARN naming the layout the role binds to", c.Status, c.Detail)
		}
		if strings.Contains(c.Detail, "binds to \"Section Divider\"") {
			t.Errorf("section WARN names the number-only layout as the binding: %s", c.Detail)
		}
	}
	if !seen {
		t.Error("no section title check emitted")
	}
}
