package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Roles decided by structure and sldLayout@type, whatever the layout is named
// (go-slide-creator-l4a28).
func TestClassifyRoles_StructuralNotByEnglishName(t *testing.T) {
	chrome := []types.PlaceholderInfo{
		{ID: "Footer Placeholder 4", Type: types.PlaceholderOther, Bounds: box(800000, 6300000, 4000000, 300000)},
		{ID: "Slide Number Placeholder 13", Type: types.PlaceholderOther, Bounds: box(10000000, 6300000, 1000000, 300000)},
	}
	title := types.PlaceholderInfo{ID: "Title", Type: types.PlaceholderTitle, Bounds: box(600000, 400000, 11000000, 900000), MaxChars: 80}
	cases := []struct {
		name     string
		layout   types.LayoutMetadata
		wantRole string
		wantTag  string
	}{
		{"blank with footer chrome only", types.LayoutMetadata{Name: "Leer", Placeholders: slices.Clone(chrome)}, CanonicalRoleBlank, "blank"},
		{"declared blank", types.LayoutMetadata{Name: "Leer", SlideLayoutType: "blank", Placeholders: slices.Clone(chrome)}, CanonicalRoleBlank, "blank"},
		{"title only by structure, foreign name", types.LayoutMetadata{Name: "Nur Titel", Placeholders: append([]types.PlaceholderInfo{title}, chrome...)}, CanonicalRoleBlankTitle, "blank-title"},
		{"divider by number frame, foreign name", types.LayoutMetadata{Name: "Abschnittstrenner", Placeholders: []types.PlaceholderInfo{
			{ID: "Title", Type: types.PlaceholderTitle, Bounds: box(600000, 4300000, 10000000, 1200000), MaxChars: 60},
			{ID: "Text Placeholder 7", Type: types.PlaceholderBody, Index: 10, FontSize: 35000, MaxChars: 2, Bounds: box(600000, 1200000, 6000000, 3000000)},
		}}, CanonicalRoleSectionDivider, ""},
	}
	for _, tc := range cases {
		l := tc.layout
		for i := range l.Placeholders {
			l.Placeholders[i].Role, l.Placeholders[i].RoleConfidence = ClassifyPlaceholderRole(l.Placeholders[i], &l)
		}
		ClassifyLayout(&l)
		role, _, _ := ClassifyCanonicalRole(&l)
		if role != tc.wantRole {
			t.Errorf("%s: role %q, want %q (tags %v)", tc.name, role, tc.wantRole, l.Tags)
		}
		if tc.wantTag != "" && !slices.Contains(l.Tags, tc.wantTag) {
			t.Errorf("%s: tags %v lack %q", tc.name, l.Tags, tc.wantTag)
		}
	}
}
