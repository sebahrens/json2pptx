package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func phAt(id string, t types.PlaceholderType, x, y, w, h int64) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: t, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
}

// titleAboveLayout is a plain top-title layout with the given body panes.
func titleAboveLayout(id, name string, tags []string, panes ...types.PlaceholderInfo) types.LayoutMetadata {
	phs := []types.PlaceholderInfo{phAt("title", types.PlaceholderTitle, 500000, 300000, 11000000, 800000)}
	phs = append(phs, panes...)
	return types.LayoutMetadata{ID: id, Name: name, Tags: tags, Placeholders: phs}
}

func body(id string, x, y, w, h int64) types.PlaceholderInfo {
	return phAt(id, types.PlaceholderBody, x, y, w, h)
}

// A title-at-bottom "Title and Content" with the lower layout number must not
// beat a title-above "One Content" (go-slide-creator-mbyvl).
func TestResolveCanonicalContent_TitleAboveBodyBeatsLowerNumber(t *testing.T) {
	bottom := types.LayoutMetadata{ID: "slideLayout3", Name: "Title and Content", Tags: []string{"content", "title-at-bottom"},
		Placeholders: []types.PlaceholderInfo{
			phAt("title", types.PlaceholderTitle, 500000, 4000000, 11000000, 800000),
			body("b", 6000000, 500000, 5000000, 3000000),
		}}
	one := titleAboveLayout("slideLayout19", "One Content", []string{"content"}, body("b", 500000, 1400000, 11000000, 4500000))
	layouts := []types.LayoutMetadata{bottom, one}
	id, ok := ResolveCanonicalLayoutID("content", layouts)
	if !ok || id != "slideLayout19" {
		t.Fatalf("content resolved to %q, want slideLayout19", id)
	}
	l, reason := ResolveCanonicalLayout(layouts, "content")
	if l == nil || l.ID != "slideLayout19" || reason == "" {
		t.Fatalf("ResolveCanonicalLayout = %v, %q", l, reason)
	}
}

// An agenda that classifies as side-by-side is not the two-column host while a
// plain pair of text columns exists; with no other layout it still resolves.
func TestResolveCanonicalTwoColumn_SkipsAgendaStatTeamImageGrid(t *testing.T) {
	cols := func(id, name string, tags []string) types.LayoutMetadata {
		return titleAboveLayout(id, name, tags,
			body("l", 500000, 1400000, 5400000, 4500000), body("r", 6300000, 1400000, 5400000, 4500000))
	}
	agenda := cols("slideLayout2", "Agenda 4", []string{"two-column", "agenda"})
	stat := cols("slideLayout3", "Stats", []string{"two-column"})
	stat.Hint = &types.LayoutHint{Kind: "stat"}
	team := cols("slideLayout4", "Team", []string{"two-column", "team"})
	grid := cols("slideLayout5", "Matrix", []string{"two-column", "image-grid"})
	grid.Placeholders = append(grid.Placeholders, phAt("p", types.PlaceholderImage, 500000, 1400000, 100000, 100000))
	two := cols("slideLayout21", "Two Content", []string{"two-column", "content"})

	layouts := []types.LayoutMetadata{agenda, stat, team, grid, two}
	if id, _ := ResolveCanonicalLayoutID("two-column", layouts); id != "slideLayout21" {
		t.Fatalf("two-column resolved to %q, want slideLayout21", id)
	}
	if id, ok := ResolveCanonicalLayoutID("two-column", []types.LayoutMetadata{agenda}); !ok || id != "slideLayout2" {
		t.Fatalf("with only an agenda, two-column = %q, %v; want it to still resolve", id, ok)
	}
}
