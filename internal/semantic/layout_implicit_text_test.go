package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Layouts read from their placeholders alone (go-slide-creator-5ncpx): a badge
// beside the text, a strip above the cards, columns of headings, a figure set
// far larger than its label.

func sizedPH(id string, typ types.PlaceholderType, idx int, x, y, w, h int64, chars, size int) types.PlaceholderInfo {
	ph := sigPH(id, typ, idx, x, y, w, h, chars)
	ph.FontSize = size
	return ph
}

func layoutOf(id, name string, phs ...types.PlaceholderInfo) *types.TemplateAnalysis {
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{ID: id, Name: name, BackgroundHex: "#FFFFFF", Placeholders: phs}}}
}

// A one-character badge placeholder is decoration: the layout is still a
// title, a text and a picture, and the badge stays unfilled.
func TestBadgePlaceholderDoesNotKeepAPictureLayoutFromBinding(t *testing.T) {
	a := layoutOf("slideLayout10", "10", sigTitle(),
		sizedPH("badge", types.PlaceholderBody, 11, 74, 43, 132, 132, 1, 6000),
		sigPH("text", types.PlaceholderBody, 12, 342, 156, 550, 86, 55),
		sigPH("pic", types.PlaceholderImage, 13, 282, 259, 678, 280, 0))
	cat := ImplicitKindCatalog(a)
	if len(cat["image_case"]) != 1 {
		t.Fatalf("image_case layouts = %+v, want the badge page", cat["image_case"])
	}
	input, result := compileOne(t, KindImageCase, map[string]any{"title": "One weekend", "body": "The cutover ran on plan.",
		"image": map[string]any{"path": "control.png", "alt": "Control room"}})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	got := contentSlots(&input.Slides[0])
	if _, filled := got["badge"]; filled || got["pic"] != "image:control.png" || got["text"] == "" {
		t.Errorf("content = %v, want the badge left unfilled", got)
	}
}

// A heading over a text per column, three or more, is a set of pillars an
// author gets by naming the layout; the icon glyph placeholders are badges.
func TestPillarsBindToHeadedColumnsWithIconBadges(t *testing.T) {
	phs := []types.PlaceholderInfo{sigTitle()}
	for c := range 3 {
		x := int64(113 + 264*c)
		phs = append(phs,
			sizedPH(fmt.Sprintf("icon%d", c+1), types.PlaceholderBody, 30+c, x, 132, 204, 204, 2, 10000),
			sigPH(fmt.Sprintf("head%d", c+1), types.PlaceholderBody, 10+c, x, 340, 204, 34, 9),
			sigPH(fmt.Sprintf("text%d", c+1), types.PlaceholderBody, 20+c, x, 377, 204, 96, 40))
	}
	for i := range phs {
		if phs[i].ID[:4] == "icon" {
			phs[i].Role = types.PlaceholderRoleSectionNumber
		}
	}
	a := layoutOf("slideLayout9", "3 icons", phs...)
	if got := ImplicitKindCatalog(a); len(got["pillars"]) != 0 {
		t.Errorf("the deck's own catalogue binds pillars, which stay drawn: %+v", got["pillars"])
	}
	named := NamedLayoutCatalog(a, &a.Layouts[0])
	if len(named["pillars"]) != 1 {
		t.Fatalf("named pillars layouts = %+v", named["pillars"])
	}
	pillars := []any{}
	for _, name := range []string{"Speed", "Safety", "Savings"} {
		pillars = append(pillars, map[string]any{"title": name, "body": []any{name + " first"}})
	}
	input, result := compileOne(t, KindPillars, map[string]any{"title": "Three pillars", "pillars": pillars})
	if BindKindLayouts(result, input, named) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	got := contentSlots(&input.Slides[0])
	var bullets *[]string
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "text3" {
			bullets = c.BulletsValue
		}
	}
	if got["head2"] != "Safety" || bullets == nil || (*bullets)[0] != "Savings first" || got["icon1"] != "" {
		t.Errorf("content = %v, text3 = %v", got, bullets)
	}
	// A house frame has no column to sit in: the slide keeps its pattern.
	input, result = compileOne(t, KindPillars, map[string]any{"title": "Three pillars", "pillars": pillars, "objective": "Trusted platform", "foundation": "People"})
	if BindKindLayouts(result, input, named) != 0 {
		t.Errorf("a strategy house bound a column layout")
	}
}

// A subtitle strip above the cards is not a card's text, and a text that does
// not sit under its own picture is no caption of it.
func TestPhotoCardsIgnoreAnIntroStripAndNeedTheirOwnCaptions(t *testing.T) {
	strip := sigPH("sub", types.PlaceholderBody, 3, 35, 93, 887, 28, 42)
	cards := layoutOf("slideLayout28", "2 columns photo", sigTitle(), strip,
		sigPH("p1", types.PlaceholderImage, 10, 88, 148, 317, 206, 0), sigPH("p2", types.PlaceholderImage, 11, 480, 148, 317, 206, 0),
		sigPH("t2", types.PlaceholderBody, 13, 480, 364, 317, 84, 69), sigPH("t1", types.PlaceholderBody, 12, 88, 364, 317, 84, 69))
	kinds := LayoutKinds(cards)["slideLayout28"]
	if fmt.Sprint(kinds) != "[photo_grid team]" {
		t.Errorf("kinds with a strip above two cards = %v, want [photo_grid team]", kinds)
	}
	// Both texts sit under the first picture: the second picture has none.
	lopsided := layoutOf("slideLayout61", "61", sigTitle(), strip,
		sigPH("p1", types.PlaceholderImage, 10, 65, 147, 188, 188, 0), sigPH("p2", types.PlaceholderImage, 11, 279, 147, 188, 188, 0),
		sigPH("h", types.PlaceholderBody, 12, 65, 335, 188, 24, 21), sigPH("t", types.PlaceholderBody, 13, 65, 377, 188, 101, 65))
	if kinds := LayoutKinds(lopsided)["slideLayout61"]; len(kinds) != 0 {
		t.Errorf("kinds of a layout whose texts belong to one picture = %v, want none", kinds)
	}
}

// A figure set far larger than its label is a KPI; a heading set larger than
// its text is not, and neither is a stat strip over a page of other text.
func TestKPIBindsToFigureSizedValuesOnly(t *testing.T) {
	columns := func(valueSize int, extra bool) *types.TemplateAnalysis {
		phs := []types.PlaceholderInfo{sigTitle()}
		for c := range 3 {
			x := int64(60 + 300*c)
			phs = append(phs,
				sizedPH(fmt.Sprintf("v%d", c+1), types.PlaceholderBody, 10+2*c, x, 160, 260, 90, 8, valueSize),
				sizedPH(fmt.Sprintf("l%d", c+1), types.PlaceholderBody, 11+2*c, x, 260, 260, 40, 30, 1400))
		}
		if extra {
			phs = append(phs, sigPH("more", types.PlaceholderBody, 30, 60, 330, 840, 60, 300), sigPH("more2", types.PlaceholderBody, 31, 60, 400, 840, 60, 300))
		}
		return layoutOf("slideLayout5", "Three figures", phs...)
	}
	if got := ImplicitKindCatalog(columns(6000, false)); len(got["kpi_snapshot"]) != 1 {
		t.Errorf("kpi layouts for 60pt figures over 14pt labels = %+v", got["kpi_snapshot"])
	}
	if got := ImplicitKindCatalog(columns(2400, false)); len(got["kpi_snapshot"]) != 0 {
		t.Errorf("a 24pt heading over a 14pt text bound as a KPI: %+v", got["kpi_snapshot"])
	}
	if got := ImplicitKindCatalog(columns(6000, true)); len(got["kpi_snapshot"]) != 0 {
		t.Errorf("figures above a page of other text bound as a KPI, leaving that text empty: %+v", got["kpi_snapshot"])
	}
}

// A headline over one picture is a photo page an author names; a chart with a
// small heading strip beside its insights is a chart layout; a cover named as
// one is not a content page.
func TestHeroPhotoChartHeadingAndCoverNames(t *testing.T) {
	hero := layoutOf("slideLayout13", "13", sigTitle(),
		sizedPH("badge", types.PlaceholderBody, 11, 43, 401, 132, 132, 1, 6000), sigPH("pic", types.PlaceholderImage, 12, 0, 0, 960, 394, 0))
	if got := ImplicitKindCatalog(hero); len(got["title"]) != 0 {
		t.Errorf("the deck's own catalogue binds a photo page as its title slide: %+v", got["title"])
	}
	if got := LayoutKinds(hero)["slideLayout13"]; fmt.Sprint(got) != "[title]" {
		t.Errorf("kinds of the photo page = %v, want [title]", got)
	}
	chart := layoutOf("slideLayout34", "chart 1", sigTitle(),
		sigPH("c", types.PlaceholderChart, 10, 383, 134, 538, 343, 0),
		sigPH("text", types.PlaceholderBody, 11, 38, 177, 317, 182, 150), sigPH("small", types.PlaceholderBody, 12, 37, 134, 317, 33, 12))
	if got := ImplicitKindCatalog(chart); len(got["chart_insight"]) != 1 {
		t.Errorf("chart_insight layouts = %+v, want the chart with a heading strip", got["chart_insight"])
	}
	for _, name := range []string{"Title Slide-H-Blk-Photos", "Title 2", "Cover 3"} {
		lm := &types.LayoutMetadata{Name: name, Placeholders: []types.PlaceholderInfo{sigTitle(), sigPH("b", types.PlaceholderBody, 1, 32, 160, 400, 300, 200)}}
		if ContentBearingLayout(lm) {
			t.Errorf("%q counted as a content page", name)
		}
	}
	if !ContentBearingLayout(&types.LayoutMetadata{Name: "Title and Content", Placeholders: []types.PlaceholderInfo{sigTitle(), sigPH("b", types.PlaceholderBody, 1, 32, 160, 400, 300, 200)}}) {
		t.Error("Title and Content is a content page")
	}
}
