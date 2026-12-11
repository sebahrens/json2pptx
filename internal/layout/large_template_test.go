package layout

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func phs(tys ...types.PlaceholderType) []types.PlaceholderInfo {
	var out []types.PlaceholderInfo
	for i, ty := range tys {
		out = append(out, types.PlaceholderInfo{
			ID: fmt.Sprintf("p%d", i), Type: ty, MaxChars: 400,
			Bounds: types.BoundingBox{X: int64(i) * 100, Y: 1000000, Width: 4000000, Height: 3000000},
		})
	}
	return out
}

func largeTemplateLayouts() []types.LayoutMetadata {
	T, B, P := types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderImage
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}},
		{ID: "slideLayout2", Name: "Content Photo 3", Tags: []string{"content"}, Placeholders: phs(T, B, P, P, P)},
		{ID: "slideLayout3", Name: "Two Content", Tags: []string{"content", "two-column"}, Placeholders: phs(T, B, B)},
		{ID: "slideLayout10", Name: "Content Photo", Tags: []string{"content"}, Placeholders: phs(T, B, P)},
		{ID: "slideLayout11", Name: "One Content", Tags: []string{"content"}, Placeholders: phs(T, B)},
		{ID: "slideLayout12", Name: "Another Content", Tags: []string{"content"}, Placeholders: phs(T, B)},
		{ID: "slideLayout50", Name: "Four Column Matrix", Tags: []string{"content", "two-column"}, Placeholders: phs(T, B, B, B, B)},
	}
}

// TestResolveCanonicalLayoutID_LargeTemplateIsOrderIndependent pins
// go-slide-creator-y1vph and go-slide-creator-v5055: canonical resolution
// prefers the simplest matching layout, never keys on a slideLayoutN file
// stem, and is identical for every archive order.
func TestResolveCanonicalLayoutID_LargeTemplateIsOrderIndependent(t *testing.T) {
	base := largeTemplateLayouts()
	for shift := 0; shift < len(base); shift++ {
		shuffled := append(append([]types.LayoutMetadata(nil), base[shift:]...), base[:shift]...)
		if id, ok := ResolveCanonicalLayoutID("content", shuffled); !ok || id != "slideLayout11" {
			t.Errorf("shift %d: content = (%q, %v), want slideLayout11", shift, id, ok)
		}
		if id, ok := ResolveCanonicalLayoutID("two-column", shuffled); !ok || id != "slideLayout3" {
			t.Errorf("shift %d: two-column = (%q, %v), want slideLayout3 (slideLayout50 is not a 50/50 hint)", shift, id, ok)
		}
	}
}

// TestResolveCanonicalLayoutID_DisplayName pins go-slide-creator-f24rx.
func TestResolveCanonicalLayoutID_DisplayName(t *testing.T) {
	ls := append(largeTemplateLayouts(),
		types.LayoutMetadata{ID: "slideLayout60", Name: "Six Content ", Tags: []string{"content"}},
		types.LayoutMetadata{ID: "slideLayout61", Name: "Dup Name", Tags: []string{"content"}},
		types.LayoutMetadata{ID: "slideLayout62", Name: "dup  name", Tags: []string{"content"}},
	)
	if id, ok := ResolveCanonicalLayoutID("six   content", ls); !ok || id != "slideLayout60" {
		t.Errorf("display name = (%q, %v), want slideLayout60", id, ok)
	}
	if id, ok := ResolveCanonicalLayoutID("Four Column Matrix", ls); !ok || id != "slideLayout50" {
		t.Errorf("display name = (%q, %v), want slideLayout50", id, ok)
	}
	if id, ok := ResolveCanonicalLayoutID("Dup Name", ls); ok {
		t.Errorf("ambiguous name resolved to %q", id)
	}
	if _, cands := ResolveLayoutDisplayName("Dup Name", ls); len(cands) != 2 || cands[0] != "slideLayout61" || cands[1] != "slideLayout62" {
		t.Errorf("ambiguity candidates = %v", cands)
	}
	if got := FormatLayoutNames(ls[:4]); !strings.Contains(got, "Title Slide (slideLayout1), Content Photo 3 (slideLayout2), Two Content (slideLayout3), Content Photo (slideLayout10)") {
		t.Errorf("FormatLayoutNames = %s", got)
	}
}

// TestSelectLayout_PlainTextNeverRotatesOntoPictureLayouts pins
// go-slide-creator-h2hdr: variety and consistency must not rotate plain
// bullet slides onto Content Photo / Bio layouts whose picture slot would stay
// empty.
func TestSelectLayout_PlainTextNeverRotatesOntoPictureLayouts(t *testing.T) {
	T, B, P := types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderImage
	capacity := types.CapacityEstimate{MaxBullets: 6, MaxTextLines: 12}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout2", Name: "One Content", Tags: []string{"content"}, Placeholders: phs(T, B), Capacity: capacity},
		{ID: "slideLayout10", Name: "Content Photo", Tags: []string{"content"}, Placeholders: phs(T, B, P), Capacity: capacity},
		{ID: "slideLayout11", Name: "Content Photo 2", Tags: []string{"content"}, Placeholders: phs(T, B, P), Capacity: capacity},
		{ID: "slideLayout12", Name: "Bio", Tags: []string{"content"}, Placeholders: phs(T, B, P), Capacity: capacity},
		{ID: "slideLayout13", Name: "Bio 2", Tags: []string{"content"}, Placeholders: phs(T, B, P), Capacity: capacity},
	}
	used := map[string]int{}
	prev := ""
	for pos := 0; pos < 8; pos++ {
		slide := types.SlideDefinition{Type: types.SlideTypeContent, Title: "T", Content: types.SlideContent{Bullets: []string{"a", "b", "c"}}}
		res, err := SelectLayout(SelectionRequest{Slide: slide, Layouts: layouts,
			Context: SelectionContext{Position: pos, TotalSlides: 8, PreviousType: prev, UsedLayouts: used}})
		if err != nil {
			t.Fatal(err)
		}
		if res.LayoutID != "slideLayout2" {
			t.Errorf("slide %d: plain text on %s, want slideLayout2", pos, res.LayoutID)
		}
		used[res.LayoutID]++
		prev = res.LayoutID
	}
	// A content slide that carries an image may still use a picture layout.
	withImage := types.SlideDefinition{Type: types.SlideTypeContent, Title: "T", Content: types.SlideContent{Bullets: []string{"a"}, ImagePath: "x.png"}}
	if got := penalizeUnfilledMediaSlot(layouts[1], withImage); got != 0 {
		t.Errorf("image-bearing slide penalised picture layout by %v", got)
	}
}
