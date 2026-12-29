package semantic

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// rotationFixture is a template whose own title-only pages differ: a plain one,
// one with an accent band, a dark one, a twin of the plain one, and a page that
// carries a designer's sample chart. Blank + Title is a synthesized copy.
func rotationFixture() *types.TemplateAnalysis {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: types.BoundingBox{X: 40 * emu, Y: 30 * emu, Width: 880 * emu, Height: 60 * emu}}
	page := func(id, name, bg string, tags []string, decor ...types.DecorRegion) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, Tags: tags, BackgroundHex: bg, Placeholders: []types.PlaceholderInfo{title}, DecorRegions: decor, SlideWidth: 960 * emu, SlideHeight: 540 * emu}
	}
	band := types.DecorRegion{Source: "layout", Name: "band", X: 0, Y: 0, Width: 960 * emu, Height: 12 * emu}
	synth := page("slideLayout1", "Blank + Title", "#FFFFFF", []string{"blank-title"})
	synth.Synthesized, synth.CanonicalType = true, types.CanonicalLayoutBlankTitle
	chart := page("slideLayout6", "Charts", "#FFFFFF", []string{"title-only"})
	chart.StaticGraphicFrames = 2
	// A diagonal across the content zone, and a text page with a body and a band of its
	// own: pages a drawn exhibit does not rotate onto.
	diagonal := page("slideLayout7", "Title Only Diagonal", "#FFFFFF", []string{"title-only"})
	diagonal.RuleRegions = []types.DecorRegion{{Source: "layout", Name: "diagonal", X: 100 * emu, Y: 0, Width: 700 * emu, Height: 540 * emu}}
	text := page("slideLayout8", "Text Band", "#FFFFFF", []string{"content"}, types.DecorRegion{Source: "layout", Name: "band", X: 0, Y: 520 * emu, Width: 960 * emu, Height: 10 * emu})
	text.Placeholders = append(text.Placeholders, types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Index: 1, FontSize: 2400, Bounds: types.BoundingBox{X: 40 * emu, Y: 110 * emu, Width: 880 * emu, Height: 360 * emu}})
	return &types.TemplateAnalysis{SlideWidth: 960 * emu, SlideHeight: 540 * emu, Layouts: []types.LayoutMetadata{
		synth,
		page("slideLayout2", "Title Only", "#FFFFFF", []string{"title-only"}),
		page("slideLayout3", "Title Only Band", "#FFFFFF", []string{"title-only"}, band),
		page("slideLayout4", "Title Only Dark", "#0A1F5C", []string{"title-only"}),
		page("slideLayout5", "Title Only Twin", "#FFFFFF", []string{"title-only"}),
		chart, diagonal, text,
	}}
}

func drawnDeck(kinds []SlideKind, families []VisualFamily) (*CompileResult, *deckinput.PresentationInput) {
	res := &CompileResult{IR: &DeckIR{}}
	in := &deckinput.PresentationInput{}
	for i, k := range kinds {
		res.IR.Slides = append(res.IR.Slides, SlideIR{Kind: k, Visual: VisualPlan{Family: families[i]}})
		sl := deckinput.SlideInput{LayoutID: "blank-title", Pattern: &deckinput.PatternInput{Name: "x"}}
		switch k {
		case KindTitle:
			sl = deckinput.SlideInput{LayoutID: "title", SlideType: "title"}
		case KindSection:
			sl = deckinput.SlideInput{LayoutID: "section", SlideType: "section"}
		}
		in.Slides = append(in.Slides, sl)
	}
	return res, in
}

// Two title-only pages that paint the same page are one look: the pages a drawn
// slide can alternate between differ to the eye. A page with a designer's sample
// chart and a dark page are never among them (a table drawn over chart artwork
// is the defect this guards).
func TestDrawnCanvasLooksAreDistinctPlainPages(t *testing.T) {
	looks := DrawnCanvasLooks(rotationFixture())
	var ids []string
	for _, lm := range looks {
		ids = append(ids, lm.ID)
	}
	if len(ids) != 2 || ids[0] != "slideLayout2" || ids[1] != "slideLayout3" {
		t.Fatalf("looks = %v, want [slideLayout2 slideLayout3]: the plain page, then the banded one (no twin, no chart page, no dark page, no diagonal, no text page)", ids)
	}
}

// The drawn slides of a deck share one page, text and exhibits alike: a chrome
// that flips from slide to slide reads as a mistake (go-slide-creator-32fzf).
// Slides with a layout of their own or no drawing are left alone.
func TestBindDefaultNativeSharesOnePage(t *testing.T) {
	a := rotationFixture()
	res, in := drawnDeck(
		[]SlideKind{KindTitle, KindPlainList, KindTable, KindKPISnapshot, KindPlainList},
		[]VisualFamily{FamilyStructural, FamilyText, FamilyTable, FamilyKPI, FamilyText})
	if n := BindDefaultNativeLayouts(res, in, a); n != 5-1 {
		t.Fatalf("moved = %d, want 4 (every drawn slide; the cover is not drawn)", n)
	}
	want := []string{"title", "slideLayout2", "slideLayout2", "slideLayout2", "slideLayout2"}
	for i, w := range want {
		if got := in.Slides[i].LayoutID; got != w {
			t.Errorf("slide %d layout = %q, want %q", i+1, got, w)
		}
	}
	// meta.layout_map: [] keeps the synthesized canvas.
	res2, in2 := drawnDeck([]SlideKind{KindTable}, []VisualFamily{FamilyTable})
	res2.IR.LayoutMap = []LayoutMapEntry{}
	if n := BindDefaultNativeLayouts(res2, in2, a); n != 0 || in2.Slides[0].LayoutID != "blank-title" {
		t.Errorf("moved %d slides with an empty layout_map", n)
	}
}

// A template whose own Blank + Title is a plain page puts its drawn slides on
// one of the pages it paints besides (the banded title-only page or the text
// page with a body of its own, whose unused box is dropped). A page that holds
// fewer of the slides than the canvas loses to the canvas, so no slide's title
// sits apart from the others'.
func TestBindDefaultNativeMovesToOneContentPage(t *testing.T) {
	a := rotationFixture()
	a.Layouts[0].Synthesized = false
	res, in := drawnDeck([]SlideKind{KindPlainList, KindTable, KindStat}, []VisualFamily{FamilyText, FamilyTable, FamilyKPI})
	n := BindDefaultNativeLayoutsFit(res, in, a, nil)
	got := []string{in.Slides[0].LayoutID, in.Slides[1].LayoutID, in.Slides[2].LayoutID}
	if n != 3 || got[0] != "slideLayout3" || got[1] != "slideLayout3" || got[2] != "slideLayout3" {
		t.Errorf("moved %d: layouts %q; want all on the banded page", n, got)
	}
	// Neither page holds the second slide: the canvas holds all three, and the
	// deck stays on one page rather than splitting.
	res, in = drawnDeck([]SlideKind{KindPlainList, KindTable, KindStat}, []VisualFamily{FamilyText, FamilyTable, FamilyKPI})
	notSecond := func(i int, _ *types.LayoutMetadata) bool { return i != 1 }
	if n := BindDefaultNativeLayoutsFit(res, in, a, notSecond); n != 0 {
		t.Errorf("moved %d slides off the canvas with one slide held only there", n)
	}
	// The fit check keeps a slide off a page it does not fit.
	res, in = drawnDeck([]SlideKind{KindTable}, []VisualFamily{FamilyTable})
	noText := func(_ int, lm *types.LayoutMetadata) bool { return lm.ID != "slideLayout8" }
	if n := BindDefaultNativeLayoutsFit(res, in, a, noText); n != 1 || in.Slides[0].LayoutID != "slideLayout3" {
		t.Errorf("moved %d to %q with the text page refused, want the banded page", n, in.Slides[0].LayoutID)
	}
	res, in = drawnDeck([]SlideKind{KindTable}, []VisualFamily{FamilyTable})
	none := func(int, *types.LayoutMetadata) bool { return false }
	if n := BindDefaultNativeLayoutsFit(res, in, a, none); n != 0 || in.Slides[0].LayoutID != "blank-title" {
		t.Errorf("moved %d to %q with every page refused, want it left on the canvas", n, in.Slides[0].LayoutID)
	}
	// A content page whose zone is smaller than the canvas's is no host.
	small := rotationFixture()
	small.Layouts[0].Synthesized = false
	small.Layouts[7].Placeholders[1].Bounds = types.BoundingBox{X: 600 * emu, Y: 300 * emu, Width: 300 * emu, Height: 200 * emu}
	if pages := contentRotationPages(small, &small.Layouts[0], nil); len(pages) != 0 {
		t.Errorf("content pages with a short zone = %d, want none", len(pages))
	}
}

// A content page whose own shapes (a translucent wave included) reach the page
// number, or cover the master's brand mark, is no host: the analysis's decor
// regions skip translucent shapes, ShapeRegions do not.
func TestContentRotationRejectsArtworkOverTextAndMasterMarks(t *testing.T) {
	for name, art := range map[string][]types.DecorRegion{
		"over the page number": {{Source: "layout", Name: "Wave", X: 820 * emu, Y: 480 * emu, Width: 140 * emu, Height: 60 * emu}},
		"over a master mark":   {{Source: "layout", Name: "Block", X: 800 * emu, Y: 10 * emu, Width: 150 * emu, Height: 40 * emu}},
	} {
		a := rotationFixture()
		a.Layouts[0].Synthesized = false
		a.Layouts[7].Placeholders = append(a.Layouts[7].Placeholders, types.PlaceholderInfo{ID: "num", Type: types.PlaceholderOther, Role: types.PlaceholderRolePageNumber, Bounds: types.BoundingBox{X: 840 * emu, Y: 500 * emu, Width: 100 * emu, Height: 30 * emu}})
		a.Layouts[7].DecorRegions = append(a.Layouts[7].DecorRegions, types.DecorRegion{Source: "master", Name: "Brand", X: 810 * emu, Y: 15 * emu, Width: 130 * emu, Height: 30 * emu})
		if pages := contentRotationPages(a, &a.Layouts[0], nil); len(pages) != 1 {
			t.Fatalf("%s: clean text page not offered (%d pages)", name, len(pages))
		}
		a.Layouts[7].ShapeRegions = art
		if pages := contentRotationPages(a, &a.Layouts[0], nil); len(pages) != 0 {
			t.Errorf("text page with artwork %s offered, want none", name)
		}
	}
}

// A template with one plain page of its own and no other is left alone.
func TestBindDefaultNativeLeavesATemplateWithOnePlainPage(t *testing.T) {
	one := rotationFixture()
	one.Layouts[0].Synthesized = false
	one.Layouts = []types.LayoutMetadata{one.Layouts[0], one.Layouts[1], one.Layouts[4]}
	res, in := drawnDeck([]SlideKind{KindTable}, []VisualFamily{FamilyTable})
	if n := BindDefaultNativeLayouts(res, in, one); n != 0 {
		t.Errorf("moved %d slides on a template with one plain page", n)
	}
}

// A lone statement turns the ground over: it takes the template's dark page, never
// beside a cover, a divider or another dark page, and at most one in four slides.
func TestBindDarkStatementsKeepsTheRhythm(t *testing.T) {
	a := rotationFixture()
	kinds := []SlideKind{KindTitle, KindStat, KindTable, KindQuote, KindTable, KindBigStatement, KindSection, KindTable, KindStat, KindTable}
	fam := []VisualFamily{FamilyStructural, FamilyKPI, FamilyTable, FamilyText, FamilyTable, FamilyText, FamilyStructural, FamilyTable, FamilyKPI, FamilyTable}
	res, in := drawnDeck(kinds, fam)
	BindDefaultNativeLayouts(res, in, a)
	n := BindDarkStatements(res, in, a)
	var dark []int
	for i, sl := range in.Slides {
		if sl.LayoutID == "slideLayout4" {
			dark = append(dark, i)
		}
	}
	// Slide 2 touches the cover, slide 6 is within three of slide 4 and beside a divider: the
	// quote at 4 goes dark, the statement at 6 is refused, the stat at 9 is next
	// to nothing framing and four slides on.
	if n != len(dark) || len(dark) != 2 || dark[0] != 3 || dark[1] != 8 {
		t.Fatalf("dark slides (0-based) = %v (moved %d), want [3 8]", dark, n)
	}
	for _, i := range dark {
		for _, j := range []int{i - 1, i + 1} {
			if k := kinds[j]; k == KindTitle || k == KindSection || in.Slides[j].LayoutID == "slideLayout4" {
				t.Errorf("dark slide %d sits beside %s on %q", i+1, k, in.Slides[j].LayoutID)
			}
		}
	}
	// No dark page offered, or an empty layout_map: nothing moves.
	res, in = drawnDeck(kinds, fam)
	res.IR.LayoutMap = []LayoutMapEntry{}
	if n := BindDarkStatements(res, in, a); n != 0 {
		t.Errorf("moved %d with an empty layout_map", n)
	}
	noDark := rotationFixture()
	noDark.Layouts = append(noDark.Layouts[:3], noDark.Layouts[4:]...)
	res, in = drawnDeck(kinds, fam)
	if n := BindDarkStatements(res, in, noDark); n != 0 {
		t.Errorf("moved %d on a template with no dark page", n)
	}
}

// textPage is rotationFixture's text page copied under another id with its body
// and title placed as given: a clean page on the plain ground, no band.
func textPage(a *types.TemplateAnalysis, id string, titleX, titleW, bodyX, bodyW int64) types.LayoutMetadata {
	lm := a.Layouts[7]
	lm.ID, lm.Name = id, id
	lm.DecorRegions = nil
	lm.Placeholders = []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: types.BoundingBox{X: titleX * emu, Y: 30 * emu, Width: titleW * emu, Height: 60 * emu}},
		{ID: "body", Type: types.PlaceholderBody, Index: 1, FontSize: 2400, Bounds: types.BoundingBox{X: bodyX * emu, Y: 110 * emu, Width: bodyW * emu, Height: 360 * emu}},
	}
	return lm
}

// A second content page joins the rotation when it reads as another page (its
// own colour or artwork) and keeps most of the first page's zone; one that only
// boxes its title a little differently, or shrinks the exhibit, does not. A page
// that moves the title joins only where the template places it differently by
// design (TestContentRotationFollowsTemplateTitlePlacement).
func TestContentRotationOffersVisiblyDistinctPages(t *testing.T) {
	ids := func(a *types.TemplateAnalysis) []string {
		var out []string
		for _, lm := range contentRotationPages(a, &a.Layouts[0], nil) {
			out = append(out, lm.ID)
		}
		return out
	}
	a := rotationFixture()
	a.Layouts[0].Synthesized = false
	banded := textPage(a, "slideLayout9", 40, 880, 40, 880) // the title where it is, another look
	banded.DecorRegions = []types.DecorRegion{{Source: "layout", Name: "band", X: 0, Y: 0, Width: 960 * emu, Height: 12 * emu}}
	a.Layouts = append(a.Layouts,
		banded,
		textPage(a, "slideLayout10", 40, 880, 40, 880),   // the plain canvas again
		textPage(a, "slideLayout11", 300, 620, 300, 620), // title moved, zone 70%: the exhibit would shrink
		textPage(a, "slideLayout12", 40, 840, 40, 880),   // the title boxed a little narrower: no new page
	)
	if got := ids(a); len(got) != 2 || got[0] != "slideLayout8" || got[1] != "slideLayout9" {
		t.Errorf("rotation pages = %v, want [slideLayout8 slideLayout9]", got)
	}
	// A deck still takes one of them for all its drawn slides.
	res, in := drawnDeck([]SlideKind{KindTable, KindTable, KindTable, KindTable}, []VisualFamily{FamilyTable, FamilyTable, FamilyTable, FamilyTable})
	BindDefaultNativeLayoutsFit(res, in, a, nil)
	for i := 1; i < len(in.Slides); i++ {
		if in.Slides[i].LayoutID != in.Slides[i-1].LayoutID {
			t.Errorf("slides %d and %d are on %q and %q, want one page", i, i+1, in.Slides[i-1].LayoutID, in.Slides[i].LayoutID)
		}
	}
}

// The drawn slides of a deck keep one title frame (go-slide-creator-h68ts): a
// page that moves or narrows the title stays out, even where the template places
// it differently by design.
func TestContentRotationKeepsOneTitleFrame(t *testing.T) {
	banded := func(a *types.TemplateAnalysis, id string, titleX, titleW int64) types.LayoutMetadata {
		lm := textPage(a, id, titleX, titleW, 40, 880)
		lm.DecorRegions = []types.DecorRegion{{Source: "layout", Name: "band", X: 0, Y: 0, Width: 960 * emu, Height: 12 * emu}}
		return lm
	}
	a := rotationFixture()
	a.Layouts[0].Synthesized = false
	a.Layouts = append(a.Layouts, banded(a, "slideLayout9", 140, 780), banded(a, "slideLayout10", 40, 880))
	a.Layouts[len(a.Layouts)-1].DecorRegions[0].Height = 40 * emu
	var got []string
	for _, lm := range contentRotationPages(a, &a.Layouts[0], nil) {
		got = append(got, lm.ID)
	}
	if slices.Contains(got, "slideLayout9") || !slices.Contains(got, "slideLayout10") {
		t.Errorf("rotation pages = %v, want the page that keeps the title (slideLayout10) and not the one that moves it", got)
	}
}

// A canvas with its title in a narrow side rail is not the deck's frame when the
// template has a wide-title content page: a 14-slide drawn deck keeps every
// title in that page's frame.
func TestSideRailCanvasKeepsOneWideTitleFrame(t *testing.T) {
	a := rotationFixture()
	a.Layouts[0].Synthesized = false
	rail := types.BoundingBox{X: 20 * emu, Y: 50 * emu, Width: 120 * emu, Height: 200 * emu}
	for i := range a.Layouts[:7] {
		a.Layouts[i].Placeholders = []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle, FontSize: 2600, Bounds: rail}}
	}
	top := textPage(a, "slideLayout9", 200, 700, 40, 880)
	tall := textPage(a, "slideLayout10", 20, 120, 40, 880)
	tall.Placeholders[0].Bounds = types.BoundingBox{X: 20 * emu, Y: 50 * emu, Width: 120 * emu, Height: 400 * emu}
	top.Placeholders[1].Bounds.Height = 420 * emu
	tall.Placeholders[1].Bounds.Height = 420 * emu
	a.Layouts = append(a.Layouts[:7:7], top, tall)
	kinds, fams := make([]SlideKind, 14), make([]VisualFamily, 14)
	for i := range kinds {
		kinds[i], fams[i] = KindTable, FamilyTable
	}
	kinds[5], fams[5] = KindStat, FamilyKPI
	res, in := drawnDeck(kinds, fams)
	BindDefaultNativeLayoutsFit(res, in, a, nil)
	for i, sl := range in.Slides {
		if sl.LayoutID != "slideLayout9" {
			t.Errorf("slide %d layout = %q, want the wide-title page", i+1, sl.LayoutID)
		}
	}
}

// A footer rule on the master is no brand mark: a stripe laid across it leaves
// the page a host, a block over the master's logo still does not.
func TestArtworkSpoilsPageIgnoresThinMasterRules(t *testing.T) {
	a := rotationFixture()
	a.Layouts[7].DecorRegions = []types.DecorRegion{{Source: "master", Name: "Base Line", X: 0, Y: 515 * emu, Width: 960 * emu, Height: 6 * emu}}
	a.Layouts[7].ShapeRegions = []types.DecorRegion{{Source: "layout", Name: "Stripe", X: 0, Y: 0, Width: 30 * emu, Height: 540 * emu}}
	if artworkSpoilsPage(&a.Layouts[7], a) {
		t.Error("a stripe across a footer rule spoils the page")
	}
	a.Layouts[7].DecorRegions = append(a.Layouts[7].DecorRegions, types.DecorRegion{Source: "master", Name: "Brand", X: 0, Y: 10 * emu, Width: 100 * emu, Height: 40 * emu})
	if !artworkSpoilsPage(&a.Layouts[7], a) {
		t.Error("a stripe over the master's logo does not spoil the page")
	}
}
