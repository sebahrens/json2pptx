package slideinfer

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

func ph(id string, typ types.PlaceholderType, fontSize int) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: typ, FontSize: fontSize}
}

func titleContent() []deckinput.ContentInput {
	title := "Why act now"
	return []deckinput.ContentInput{{PlaceholderID: "title", Type: "text", TextValue: &title}}
}

// A divider with no number frame and no body slot has nowhere to draw the
// number: the auto-assigned number is skipped, not injected to be dropped
// (go-slide-creator-kg3mp).
func TestInjectSectionNumberSkipsDividerWithoutSlot(t *testing.T) {
	cases := map[string]types.LayoutMetadata{
		"title only": {Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 4000)}},
	}
	for name, layout := range cases {
		layout := layout
		if got := InjectSectionNumber(titleContent(), &layout, "02"); len(got) != 1 {
			t.Errorf("%s: %d content items, want the number skipped", name, len(got))
		}
	}
	// A body-only divider shares its one slot between title and number; the
	// converter merges the two text items (TestSectionSlideSharedPlaceholderMerge).
	bodyOnly := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{ph("body", types.PlaceholderBody, 4000)}}
	if got := InjectSectionNumber(titleContent(), &bodyOnly, "02"); len(got) != 2 {
		t.Errorf("body-only divider: %d content items, want the number to share the body slot", len(got))
	}
	withBody := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 4000), ph("body", types.PlaceholderBody, 1800)}}
	if got := InjectSectionNumber(titleContent(), &withBody, "02"); len(got) != 2 {
		t.Errorf("title+body divider: %d content items, want the number routed to the body slot", len(got))
	}
}

// With no subtitle slot a subtitle already takes the body slot, so the number
// must not collide with it.
func TestInjectSectionNumberLeavesSubtitleTheBody(t *testing.T) {
	sub := "Questions"
	content := append(titleContent(), deckinput.ContentInput{PlaceholderID: "subtitle", Type: "text", TextValue: &sub})
	layout := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 4000), ph("body", types.PlaceholderBody, 1800)}}
	if got := InjectSectionNumber(content, &layout, "02"); len(got) != 2 {
		t.Errorf("%d content items, want the number skipped beside a subtitle", len(got))
	}
}

// A cover with a small title slot above a large subtitle slot takes the deck
// title in the prominent one (go-slide-creator-71zol).
func TestAutoMapPutsTitleInTheProminentCoverSlot(t *testing.T) {
	layout := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		ph("Titel 1", types.PlaceholderTitle, 2400),
		ph("Untertitel 2", types.PlaceholderSubtitle, 3200),
	}}
	title, sub := "Automate first", "Steering committee"
	items := []deckinput.ContentInput{
		{PlaceholderID: "title", Type: "text", TextValue: &title},
		{PlaceholderID: "subtitle", Type: "text", TextValue: &sub},
	}
	got := AutoMapPlaceholders(items, layout)
	if got[0].PlaceholderID != "Untertitel 2" || got[1].PlaceholderID != "Titel 1" {
		t.Errorf("title -> %q, subtitle -> %q; want the title in the larger slot", got[0].PlaceholderID, got[1].PlaceholderID)
	}

	normal := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		ph("title", types.PlaceholderTitle, 4400),
		ph("subtitle", types.PlaceholderSubtitle, 2400),
	}}
	got = AutoMapPlaceholders(items, normal)
	if got[0].PlaceholderID != "title" || got[1].PlaceholderID != "subtitle" {
		t.Errorf("a conventional cover must keep title -> title, subtitle -> subtitle; got %q, %q", got[0].PlaceholderID, got[1].PlaceholderID)
	}
}

// A body strip classed as footer furniture is not a slot for the number: the
// divider with a title and only that strip skips the number instead of writing
// it into a box the generator refuses (go-slide-creator-ti89n).
func TestInjectSectionNumberSkipsFooterStrip(t *testing.T) {
	strip := ph("body", types.PlaceholderBody, 800)
	strip.Role = types.PlaceholderRoleFooter
	layout := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 2800), strip}}
	if got := InjectSectionNumber(titleContent(), &layout, "02"); len(got) != 1 {
		t.Errorf("%d content items, want the number skipped", len(got))
	}
}

// A body-only divider whose single body is classified as the section-number
// frame (glasgow-39's divider) must address the number at that body, so the
// converter merges it with the title; a virtual "section_number" ID the layout
// cannot resolve refused the whole deck with CONTENT_DROPPED
// (go-slide-creator-kg3mp).
func TestInjectSectionNumberSharesTheBodyOfASectionNumberRoleDivider(t *testing.T) {
	body := ph("body", types.PlaceholderBody, 4000)
	body.Role = types.PlaceholderRoleSectionNumber
	layout := types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{body}}
	got := InjectSectionNumber(titleContent(), &layout, "02")
	if len(got) != 2 || got[1].PlaceholderID != "body" {
		t.Fatalf("content = %+v, want the number addressed at the body it shares with the title", got)
	}
}
