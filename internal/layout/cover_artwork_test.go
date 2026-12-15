package layout

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

const (
	coverW = 12192000
	coverH = 6858000
)

func coverPlaceholders(x, w int64) []types.PlaceholderInfo {
	return []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, FontFamily: "Arial", FontSize: 4000, Bounds: types.BoundingBox{X: x, Y: 1800000, Width: w, Height: 1400000}},
		{ID: "subtitle", Type: types.PlaceholderSubtitle, FontFamily: "Arial", FontSize: 2000, Bounds: types.BoundingBox{X: x, Y: 3300000, Width: w, Height: 900000}},
		{ID: "date", Type: types.PlaceholderOther, Bounds: types.BoundingBox{X: x, Y: 6300000, Width: 1000000, Height: 300000}},
	}
}

// artLayouts is a bare primary title layout and divider, and the same pair on a
// second master that draws a panel along the left third of the slide.
func artLayouts() []types.LayoutMetadata {
	panel := []types.DecorRegion{{X: 0, Y: 0, Width: coverW / 3, Height: coverH}}
	base := func(id, name, tag, master string, art float64, ink []types.DecorRegion, x, w int64) types.LayoutMetadata {
		return types.LayoutMetadata{
			ID: id, Name: name, MasterPath: master, Tags: []string{tag}, Placeholders: coverPlaceholders(x, w),
			BackgroundHex: "#FFFFFF", ArtShare: art, ArtInk: ink, SlideWidth: coverW, SlideHeight: coverH,
		}
	}
	return []types.LayoutMetadata{
		base("slideLayout1", "Title Slide", "title-slide", "", 0, nil, 900000, 10000000),
		base("slideLayout2", "Title Slide", "title-slide", "ppt/slideMasters/slideMaster2.xml", 0.33, panel, 5000000, 6600000),
		base("slideLayout3", "Section Header", "section-header", "", 0, nil, 900000, 10000000),
		base("slideLayout4", "Section Header", "section-header", "ppt/slideMasters/slideMaster2.xml", 0.33, panel, 5000000, 6600000),
		{ID: "slideLayout5", Name: "Content", Tags: []string{"content"}, Placeholders: coverPlaceholders(900000, 10000000), BackgroundHex: "#FFFFFF"},
	}
}

var shortCover = CoverText{Title: "Where our staff work", Subtitle: "Position paper and decision", Byline: "Director of People and Places"}

func coverID(t *testing.T, layouts []types.LayoutMetadata, text CoverText) string {
	t.Helper()
	primary, ok := ResolveCanonicalLayoutID("title", layouts)
	if !ok {
		t.Fatal("no primary title layout")
	}
	return CoverLayoutID(primary, layouts, text)
}

// A bare primary cover moves to the artwork layout when the slide's own text
// fits that layout's free area (go-slide-creator-qoirm).
func TestBareCoverSwitchesToFittingArtworkLayout(t *testing.T) {
	if got := coverID(t, artLayouts(), shortCover); got != "slideLayout2" {
		t.Errorf("cover = %q, want the artwork layout slideLayout2", got)
	}
}

// The canonical id itself never moves: the primary title layout stays the
// answer to "title" whatever artwork other layouts carry.
func TestCanonicalTitleStaysOnPrimaryLayout(t *testing.T) {
	if id, ok := ResolveCanonicalLayoutID("title", artLayouts()); !ok || id != "slideLayout1" {
		t.Errorf("title = %q, %v; want slideLayout1", id, ok)
	}
}

// A title that only fits once autofit shrinks it, as the generator does, is held.
func TestBareCoverSwitchesWhenTitleFitsAfterAutofit(t *testing.T) {
	two := shortCover
	two.Title = "Finance transformation programme: the 2027 delivery plan for the whole group"
	layouts := artLayouts()
	layouts[1].Placeholders[0].Bounds.Height = 800000 // one line at 40pt, two do not fit
	if ph := layouts[1].Placeholders[0]; placeholderHoldsText(ph, two.Title) {
		t.Fatal("fixture: the title must overflow at the layout's own size")
	}
	if got := coverID(t, layouts, two); got != "slideLayout2" {
		t.Errorf("cover = %q, want slideLayout2: the title fits after autofit", got)
	}
}

// A title the alternative's box cannot hold, even autofit to the floor, keeps the
// cover on the primary layout.
func TestBareCoverStaysWhenTitleDoesNotFitAlternative(t *testing.T) {
	long := shortCover
	long.Title = strings.Repeat("Where our staff work and what the regional hubs mean for how we plan, hire and invest. ", 4)
	if got := coverID(t, artLayouts(), long); got != "slideLayout1" {
		t.Errorf("cover = %q, want the primary slideLayout1 for a title that does not fit", got)
	}
}

// A byline that would run into the artwork keeps the cover on the primary layout.
func TestBareCoverStaysWhenBylineHitsArtwork(t *testing.T) {
	layouts := artLayouts()
	// A bar of ink across the strip under the subtitle where the byline goes.
	layouts[1].ArtInk = append(layouts[1].ArtInk, types.DecorRegion{X: 5000000, Y: 4300000, Width: 6600000, Height: 300000})
	if got := coverID(t, layouts, shortCover); got != "slideLayout1" {
		t.Errorf("cover = %q, want slideLayout1 when the byline meets artwork ink", got)
	}
	// Without a byline the same layout holds the cover.
	noByline := shortCover
	noByline.Byline = ""
	if got := coverID(t, layouts, noByline); got != "slideLayout2" {
		t.Errorf("cover without byline = %q, want slideLayout2", got)
	}
}

// A title set below its subtitle ends the cover's text: the byline needs room
// under the title, and an alternative that has none keeps the cover on the
// primary layout.
func TestBareCoverStaysWhenTitleBelowSubtitleLeavesNoRoomForByline(t *testing.T) {
	layouts := artLayouts()
	layouts[1].Placeholders[0].Bounds.Y = 4300000 // title under the subtitle, near the slide's foot
	layouts[1].Placeholders[0].Bounds.Height = 1900000
	if got := coverID(t, layouts, shortCover); got != "slideLayout1" {
		t.Errorf("cover = %q, want slideLayout1 when the byline has no room under the title", got)
	}
}

// An alternative that carries a placeholder the cover has nothing for (a
// picture) is not the same title layout.
func TestBareCoverIgnoresAlternativeWithExtraPlaceholder(t *testing.T) {
	layouts := artLayouts()
	layouts[1].Placeholders = append(layouts[1].Placeholders, types.PlaceholderInfo{ID: "picture", Type: types.PlaceholderImage})
	if got := coverID(t, layouts, shortCover); got != "slideLayout1" {
		t.Errorf("cover = %q, want slideLayout1", got)
	}
}

// A primary layout that already carries artwork is the cover, whatever the
// other title layouts draw.
func TestCoverStaysOnPrimaryWithArtwork(t *testing.T) {
	layouts := artLayouts()
	layouts[0].ArtShare = 0.2
	if got := coverID(t, layouts, shortCover); got != "slideLayout1" {
		t.Errorf("cover = %q, want slideLayout1 (primary has artwork)", got)
	}
	// A primary whose page could not be read is not known to be bare.
	layouts[0].ArtShare, layouts[0].BackgroundUnknown = 0, true
	if got := coverID(t, layouts, shortCover); got != "slideLayout1" {
		t.Errorf("cover = %q, want slideLayout1 (primary ground unreadable)", got)
	}
}

// A layout the author named is never moved.
func TestCoverRuleLeavesOtherLayoutsAlone(t *testing.T) {
	if got := CoverLayoutID("slideLayout5", artLayouts(), shortCover); got != "slideLayout5" {
		t.Errorf("cover on a named layout = %q, want it unchanged", got)
	}
}

// Section dividers and closings are bound as they were before the cover rule:
// the primary master's layout, whatever artwork another master carries.
func TestSectionAndClosingIgnoreArtwork(t *testing.T) {
	layouts := artLayouts()
	if id, ok := ResolveCanonicalLayoutID("section", layouts); !ok || id != "slideLayout3" {
		t.Errorf("section = %q, %v; want the primary master's slideLayout3", id, ok)
	}
	closing := append(layouts, types.LayoutMetadata{ID: "slideLayout6", Name: "Closing", Tags: []string{"closing", "title-slide"}, Placeholders: coverPlaceholders(900000, 10000000), BackgroundHex: "#FFFFFF"},
		types.LayoutMetadata{ID: "slideLayout7", Name: "Closing", MasterPath: "ppt/slideMasters/slideMaster2.xml", Tags: []string{"closing", "title-slide"}, Placeholders: coverPlaceholders(5000000, 6600000), ArtShare: 0.4})
	if id, ok := ResolveCanonicalLayoutID("closing", closing); !ok || id != "slideLayout6" {
		t.Errorf("closing = %q, %v; want the primary master's slideLayout6", id, ok)
	}
	for _, typ := range []types.SlideType{types.SlideTypeSection, types.SlideTypeTitle} {
		res, err := SelectLayout(SelectionRequest{Slide: types.SlideDefinition{Type: typ, Title: "Part one"}, Layouts: layouts})
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		want := map[types.SlideType]string{types.SlideTypeSection: "slideLayout3", types.SlideTypeTitle: "slideLayout1"}[typ]
		if res.LayoutID != want {
			t.Errorf("%s slide selected %q, want %q (artwork must not steer it)", typ, res.LayoutID, want)
		}
	}
}

// A page whose tones could not be measured, with no artwork, is not credited.
func TestLayoutArtworkSkipsUnreadableGround(t *testing.T) {
	if got := layoutArtwork(types.LayoutMetadata{BackgroundUnknown: true}); got != 0 {
		t.Errorf("unreadable ground credited %.2f", got)
	}
	if got := layoutArtwork(types.LayoutMetadata{BackgroundUnknown: true, BackgroundBands: []types.BackgroundBand{{}}}); got <= 0 {
		t.Errorf("measured gradient page not credited: %.2f", got)
	}
}

// A primary cover with no subtitle placeholder runs the slide's subtitle into
// the title; the same family's title layout with a subtitle slot takes the cover
// (go-slide-creator-qslw4).
func TestCoverPrefersATitleLayoutWithASubtitleSlot(t *testing.T) {
	layouts := artLayouts()
	layouts[0].ArtShare = 0.2 // not bare: the artwork rule is out of play
	layouts[0].Placeholders = layouts[0].Placeholders[:1]
	layouts[0].Placeholders = append(layouts[0].Placeholders, types.PlaceholderInfo{ID: "date", Type: types.PlaceholderOther})
	if got := coverID(t, layouts, shortCover); got != "slideLayout2" {
		t.Errorf("cover = %q, want slideLayout2, the title layout with a subtitle slot", got)
	}
	noSub := shortCover
	noSub.Subtitle = ""
	if got := coverID(t, layouts, noSub); got != "slideLayout1" {
		t.Errorf("cover without a subtitle = %q, want the primary slideLayout1", got)
	}
	// A title layout in another palette is not the cover's family.
	other := artLayouts()
	other[0].ArtShare = 0.2
	other[0].Placeholders = other[0].Placeholders[:1]
	other[1].Theme = types.ThemeInfo{TitleFont: "Other"}
	if got := coverID(t, other, shortCover); got != "slideLayout1" {
		t.Errorf("cover = %q, want slideLayout1: the subtitle layout draws from another palette", got)
	}
}

// A primary cover holding a picture frame the cover has nothing for would show it
// empty: the title layout without one takes the cover.
func TestCoverAvoidsAnEmptyPictureFrame(t *testing.T) {
	layouts := artLayouts()
	layouts[0].ArtShare = 0.2
	layouts[0].Placeholders = append(layouts[0].Placeholders, types.PlaceholderInfo{ID: "picture", Type: types.PlaceholderImage})
	if got := coverID(t, layouts, shortCover); got != "slideLayout2" {
		t.Errorf("cover = %q, want slideLayout2: the primary shows an empty picture frame", got)
	}
}

// The artwork rule moves a bare cover onto a title layout of any palette the
// template ships (owner decision 2026-12-14): a dark or branded opening on
// another master is the template's own cover.
func TestBareCoverMovesToArtworkOfAnotherPalette(t *testing.T) {
	layouts := artLayouts()
	layouts[1].Theme = types.ThemeInfo{TitleFont: "Other", Colors: []types.ThemeColor{{Name: "accent1", RGB: "#00AA00"}}}
	if got := coverID(t, layouts, shortCover); got != "slideLayout2" {
		t.Errorf("cover = %q, want slideLayout2: the artwork layout on another theme", got)
	}
}
