package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A designer team page with a name bar and a bio box per person, a photo each
// and a full-width lead strip above (the shape of a "4 People" page): there is
// no box for the role.
func nameAndBioCardsFixture() *types.TemplateAnalysis {
	l := types.LayoutMetadata{ID: "slideLayout63", Name: "Team grid", BackgroundHex: "#FFFFFF"}
	l.Placeholders = append(l.Placeholders, sigTitle(), sigPH("lead", types.PlaceholderBody, 2, 32, 90, 896, 40, 41))
	for c := range 4 {
		x := int64(32 + 230*c)
		n := c + 1
		l.Placeholders = append(l.Placeholders,
			sigPH(fmt.Sprintf("pic%d", n), types.PlaceholderImage, 10+c, x, 140, 210, 150, 0),
			sigPH(fmt.Sprintf("name%d", n), types.PlaceholderBody, 20+c, x, 296, 210, 30, 20),
			sigPH(fmt.Sprintf("bio%d", n), types.PlaceholderBody, 30+c, x, 340, 210, 120, 120))
	}
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{l}}
}

// team on a name-and-bio page: the role is kept as the first line of the bio
// instead of refusing the layout ("no slot member_1.role"), the layout the kind
// itself lists as bindable.
func TestTeamKeepsTheRoleOnANameAndBioLayout(t *testing.T) {
	a := nameAndBioCardsFixture()
	members := make([]any, 4)
	for i := range members {
		members[i] = map[string]any{"name": fmt.Sprintf("Person %c", 'A'+i), "role": "Director", "bio": "Ran the migration.",
			"photo": map[string]any{"path": fmt.Sprintf("p%d.png", i+1), "alt": "headshot"}}
	}
	input, result := compileOne(t, KindTeam, map[string]any{"title": "The team", "members": members, "layout": "Team grid"})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("team not bound to the name-and-bio layout: %+v", result.Diagnostics)
	}
	sl := &input.Slides[0]
	for i := range 4 {
		bio := contentText(sl, fmt.Sprintf("bio%d", i+1))
		if !strings.HasPrefix(bio, "Director") || !strings.Contains(bio, "Ran the migration.") {
			t.Errorf("bio %d = %q, want the role then the bio", i+1, bio)
		}
		if got := contentText(sl, fmt.Sprintf("name%d", i+1)); got != fmt.Sprintf("Person %c", 'A'+i) {
			t.Errorf("name %d = %q", i+1, got)
		}
	}
}

// A subtitle goes to the cover layout's own text box: a title slide with a
// subtitle names its layout like one without (it was "cannot host the slide").
func TestCoverWithSubtitleBindsANamedCoverLayout(t *testing.T) {
	a := coverFixture()
	input, result := compileOne(t, KindTitle, map[string]any{"title": "Ambition", "subtitle": "Open day", "layout": "Brand Title Slide"})
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("title with a subtitle not on its cover layout: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
}
