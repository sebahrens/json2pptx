package semantic

import (
	"fmt"
	"strings"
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

// Photo cards bind only where the name is set at least as large as the text
// under it (go-slide-creator-25ib7). The metrics are showeet-oki layout 64: a
// 12pt name strip over a 14pt text, which would show the heading smaller than
// its body; the same layout with a 20pt name binds.
func TestPhotoCardsKeepHeadingAboveBodyInProminence(t *testing.T) {
	oki := func(namePt int) *types.TemplateAnalysis {
		phs := []types.PlaceholderInfo{sizedPH("title", types.PlaceholderTitle, 0, 66, 21, 828, 66, 12, 5400)}
		for c := range 3 {
			x, n := int64(66+282*c), c+1
			phs = append(phs,
				sizedPH(fmt.Sprintf("image%d", n), types.PlaceholderImage, 14+c, x, 147, 262, 188, 0, 2000),
				sizedPH(fmt.Sprintf("name%d", n), types.PlaceholderBody, 18+c, x, 335, 262, 24, 29, namePt),
				sizedPH(fmt.Sprintf("text%d", n), types.PlaceholderBody, 30+c, x, 375, 262, 101, 91, 1400))
		}
		return layoutOf("slideLayout64", "64", phs...)
	}
	if cat := ImplicitKindCatalog(oki(1200)); len(cat["photo_grid"]) != 0 || len(cat["team"]) != 0 {
		t.Errorf("a 12pt name over 14pt text bound: photo_grid %+v team %+v", cat["photo_grid"], cat["team"])
	}
	if cat := ImplicitKindCatalog(oki(2000)); len(cat["photo_grid"]) != 1 {
		t.Errorf("a 20pt name over 14pt text did not bind: %+v", cat["photo_grid"])
	}
}

// A card's text keeps the layout's own size: showeet-oki layout 65 sets the name
// at 16pt over a 14pt text, and a text raised to fill its frame would pass the
// name (go-slide-creator-25ib7).
func TestPhotoCardTextIsNotRaisedPastItsHeading(t *testing.T) {
	phs := []types.PlaceholderInfo{sizedPH("title", types.PlaceholderTitle, 0, 66, 21, 828, 66, 12, 5400)}
	for c := range 3 {
		x, n := int64(66+282*c), c+1
		phs = append(phs,
			sizedPH(fmt.Sprintf("image%d", n), types.PlaceholderImage, 14+c, x, 147, 262, 188, 0, 2000),
			sizedPH(fmt.Sprintf("name%d", n), types.PlaceholderBody, 18+c, x, 337, 262, 31, 21, 1600),
			sizedPH(fmt.Sprintf("text%d", n), types.PlaceholderBody, 30+c, x, 394, 262, 83, 74, 1400))
	}
	cat := ImplicitKindCatalog(layoutOf("slideLayout65", "65", phs...))
	var items []any
	for i := range 3 {
		items = append(items, map[string]any{"image": map[string]any{"path": fmt.Sprintf("p%d.png", i), "alt": "site"}, "heading": "Zurich", "body": "Treasury hub"})
	}
	input, result := compileOne(t, KindPhotoGrid, map[string]any{"title": "Three hubs", "items": items})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	for _, c := range input.Slides[0].Content {
		if strings.HasPrefix(c.PlaceholderID, "text") && (c.FontSize == nil || *c.FontSize != 14) {
			t.Errorf("%s font_size = %v, want the layout's own 14pt pinned so the generator does not normalise it past the 16pt heading", c.PlaceholderID, c.FontSize)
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
	// process: a row of step boxes under the pictures (go-slide-creator-86moj).
	if fmt.Sprint(kinds) != "[photo_grid process team]" {
		t.Errorf("kinds of the named layout = %v, want [photo_grid process team]", kinds)
	}
}

// One picture and one text with no title is a statement layout only on
// positive evidence (go-slide-creator-uvtfi): a statement tag, or large type
// laid over the picture. Every case below carries the metrics of the real file
// the reviewer showed bound wrongly.
func TestBigStatementNeedsEvidenceOfAStatementPage(t *testing.T) {
	statement := func(name string, tags []string, phs ...types.PlaceholderInfo) *types.TemplateAnalysis {
		return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{ID: "slideLayout7", Name: name, Tags: tags, BackgroundHex: "#FFFFFF", Placeholders: phs}}}
	}
	cases := []struct {
		name  string
		a     *types.TemplateAnalysis
		bound bool
	}{
		{"large type over a full-bleed photo (showeet-oki 81)", statement("81", nil,
			sizedPH("pic", types.PlaceholderImage, 13, 0, 0, 960, 540, 0, 1800), sizedPH("words", types.PlaceholderBody, 14, 70, 111, 819, 318, 108, 4000)), true},
		{"a statement tag with a picture beside", statement("Statement with photo", []string{"statement"},
			sizedPH("pic", types.PlaceholderImage, 10, 0, 0, 480, 540, 0, 1800), sizedPH("words", types.PlaceholderBody, 1, 520, 160, 400, 220, 200, 2000)), true},
		{"a text column beside a picture (showeet-network 29)", statement("29", []string{"image-right"},
			sizedPH("words", types.PlaceholderBody, 16, 37, 40, 493, 449, 188, 2800), sizedPH("pic", types.PlaceholderImage, 10, 629, 122, 423, 272, 0, 1800)), false},
		{"a divider with a thumbnail, named in Russian (sc-case002 3)", statement("1_Разделительный", nil,
			sizedPH("pic", types.PlaceholderImage, 10, 105, 88, 255, 255, 0, 1400), sizedPH("words", types.PlaceholderBody, 11, 74, 381, 570, 133, 49, 3200)), false},
		{"a picture beside a text column (showeet-oki 77)", statement("77", []string{"image-left"},
			sizedPH("pic", types.PlaceholderImage, 13, 0, 0, 480, 540, 0, 1800), sizedPH("words", types.PlaceholderBody, 14, 540, 111, 360, 318, 97, 2800)), false},
		{"a caption on a full-page picture (cern 7)", statement("Full page Picture", nil,
			sizedPH("pic", types.PlaceholderImage, 13, 0, 0, 960, 501, 0, 1800), sizedPH("words", types.PlaceholderBody, 1, 635, 0, 324, 503, 138, 2800)), false},
		{"large type over a picture on a divider layout", statement("Section", []string{"section-header"},
			sizedPH("pic", types.PlaceholderImage, 13, 0, 0, 960, 540, 0, 1800), sizedPH("words", types.PlaceholderBody, 14, 70, 111, 819, 318, 108, 4000)), false},
		{"large type over a device mockup picture", statement("Phone", []string{"mockup"},
			sizedPH("pic", types.PlaceholderImage, 13, 0, 0, 960, 540, 0, 1800), sizedPH("words", types.PlaceholderBody, 14, 70, 111, 819, 318, 108, 4000)), false},
	}
	for _, c := range cases {
		cat := ImplicitKindCatalog(c.a)
		if got := len(cat["big_statement"]) == 1; got != c.bound {
			t.Errorf("%s: bound = %v, want %v (%+v)", c.name, got, c.bound, cat["big_statement"])
		}
		if c.bound {
			if _, has := cat["big_statement"][0].Slots["title"]; has {
				t.Errorf("%s: a layout with no title placeholder declares a title slot", c.name)
			}
		}
	}
}
