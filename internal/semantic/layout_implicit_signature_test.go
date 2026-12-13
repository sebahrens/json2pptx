package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Box-signature bindings (go-slide-creator-5ncpx): a layout earns kinds from
// the count, kind and position of its placeholders, with no hint and no tag.

func sigPH(id string, typ types.PlaceholderType, idx int, x, y, w, h int64, chars int) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: typ, Index: idx, FontSize: 1800, FontFamily: "Arial", MaxChars: chars,
		Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
}

func sigTitle() types.PlaceholderInfo {
	return sigPH("title", types.PlaceholderTitle, 0, 32, 28, 896, 60, 60)
}

// A title, a lead line, a text column and a picture: the lead is the heading.
func leadAndPictureFixture() *types.TemplateAnalysis {
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{
		ID: "slideLayout9", Name: "Lead and picture", BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{sigTitle(),
			sigPH("lead", types.PlaceholderBody, 13, 32, 100, 896, 40, 60),
			sigPH("text", types.PlaceholderBody, 1, 32, 160, 420, 320, 600),
			sigPH("pic", types.PlaceholderImage, 14, 500, 160, 420, 320, 0)},
	}}}
}

func TestImageCaseBindsToALeadTextPictureLayout(t *testing.T) {
	cat := ImplicitKindCatalog(leadAndPictureFixture())
	if len(cat["image_case"]) != 1 {
		t.Fatalf("image_case layouts = %+v, want the lead + text + picture layout", cat["image_case"])
	}
	body := map[string]any{"title": "Station renewal", "heading": "Why now",
		"image": map[string]any{"path": "carriage.png", "alt": "A carriage"},
		"body":  "The fleet has reached the end of its life and refits cost more each year, so renewal now saves money later on."}
	input, result := compileOne(t, KindImageCase, body)
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	got := contentSlots(&input.Slides[0])
	if got["lead"] != "Why now" || got["pic"] != "image:carriage.png" || got["text"] == "" {
		t.Errorf("content = %v", got)
	}
	// Without a heading the lead strip would stay empty: the slide is not bound.
	delete(body, "heading")
	input, result = compileOne(t, KindImageCase, body)
	if BindKindLayouts(result, input, cat) != 0 {
		t.Errorf("a slide with no heading bound to a layout whose lead line would stay empty: %v", contentSlots(&input.Slides[0]))
	}
}

// Four photo cards, each with a name, a role and a bio placeholder.
func photoCardsFixture() *types.TemplateAnalysis {
	l := types.LayoutMetadata{ID: "slideLayout12", Name: "4 pictures title and desc", BackgroundHex: "#FFFFFF"}
	l.Placeholders = append(l.Placeholders, sigTitle())
	idx := 10
	// Declared column by column so the placeholder order is not the reading order.
	for c := range 4 {
		x := int64(32 + 230*c)
		l.Placeholders = append(l.Placeholders,
			sigPH(fmt.Sprintf("pic%d", c+1), types.PlaceholderImage, idx, x, 120, 210, 150, 0),
			sigPH(fmt.Sprintf("bio%d", c+1), types.PlaceholderBody, idx+1, x, 350, 210, 120, 120),
			sigPH(fmt.Sprintf("name%d", c+1), types.PlaceholderBody, idx+2, x, 276, 210, 36, 24),
			sigPH(fmt.Sprintf("role%d", c+1), types.PlaceholderBody, idx+3, x, 312, 210, 36, 30))
		idx += 4
	}
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{l}}
}

func TestTeamBindsToPhotoCardsWithAPlaceholderPerField(t *testing.T) {
	a := photoCardsFixture()
	cat := ImplicitKindCatalog(a)
	if len(cat["team"]) != 1 || len(cat["photo_grid"]) != 0 {
		t.Fatalf("team layouts = %d, photo_grid = %d: three texts a card are a team's name, role and bio", len(cat["team"]), len(cat["photo_grid"]))
	}
	members := make([]any, 4)
	for i := range members {
		members[i] = map[string]any{"name": fmt.Sprintf("Person %c", 'A'+i), "role": "Lead", "bio": "Ran the migration.",
			"photo": map[string]any{"path": fmt.Sprintf("p%d.png", i+1), "alt": "headshot"}}
	}
	input, result := compileOne(t, KindTeam, map[string]any{"title": "The team", "members": members})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	got := contentSlots(&input.Slides[0])
	for i, want := range []string{"Person A", "Person B", "Person C", "Person D"} {
		if got[fmt.Sprintf("name%d", i+1)] != want || got[fmt.Sprintf("role%d", i+1)] != "Lead" ||
			got[fmt.Sprintf("bio%d", i+1)] != "Ran the migration." || got[fmt.Sprintf("pic%d", i+1)] != fmt.Sprintf("image:p%d.png", i+1) {
			t.Fatalf("card %d content = %v", i+1, got)
		}
	}
}

// A named layout takes every kind its boxes hold, including the kinds a deck
// draws by default.
func TestNamedLayoutTakesDrawnByDefaultKinds(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{
		ID: "slideLayout5", Name: "Three photos", BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{sigTitle(),
			sigPH("p1", types.PlaceholderImage, 10, 32, 120, 280, 200, 0), sigPH("t1", types.PlaceholderBody, 11, 32, 340, 280, 100, 100),
			sigPH("p2", types.PlaceholderImage, 12, 340, 120, 280, 200, 0), sigPH("t2", types.PlaceholderBody, 13, 340, 340, 280, 100, 100),
			sigPH("p3", types.PlaceholderImage, 14, 648, 120, 280, 200, 0), sigPH("t3", types.PlaceholderBody, 15, 648, 340, 280, 100, 100)},
	}}}
	if got := ImplicitKindCatalog(a); len(got["team"]) != 0 || len(got["photo_grid"]) != 0 {
		t.Errorf("the deck's own catalogue binds a single text box a card: %+v", got)
	}
	kinds := LayoutKinds(a)["slideLayout5"]
	if fmt.Sprint(kinds) != "[photo_grid team]" {
		t.Errorf("kinds of the named layout = %v, want [photo_grid team]", kinds)
	}
}

// A photo with one statement and no title is a statement layout.
func TestBigStatementBindsToAPictureAndStatementLayout(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{
		ID: "slideLayout7", Name: "Photo and words", BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{
			sigPH("pic", types.PlaceholderImage, 10, 0, 0, 480, 540, 0),
			sigPH("words", types.PlaceholderBody, 1, 520, 160, 400, 220, 200)},
	}}}
	cat := ImplicitKindCatalog(a)
	if len(cat["big_statement"]) != 1 {
		t.Fatalf("big_statement layouts = %+v", cat["big_statement"])
	}
	if _, has := cat["big_statement"][0].Slots["title"]; has {
		t.Error("a layout with no title placeholder declares a title slot")
	}
}
