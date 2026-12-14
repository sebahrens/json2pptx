package layoutlabel

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func ph(t types.PlaceholderType, id string) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: t}
}

func lay(id, name, bg string, phs ...types.PlaceholderInfo) types.LayoutMetadata {
	return types.LayoutMetadata{ID: id, Name: name, BackgroundHex: bg, Placeholders: phs}
}

func titleBody() []types.PlaceholderInfo {
	return []types.PlaceholderInfo{ph(types.PlaceholderTitle, "title"), ph(types.PlaceholderBody, "body")}
}

func TestDetectFlagsNumericGenericDuplicateAndContradictedNames(t *testing.T) {
	ls := []types.LayoutMetadata{
		lay("slideLayout1", "83", "FFFFFF", titleBody()...),
		lay("slideLayout2", "Layout 12", "FFFFFF", titleBody()...),
		lay("slideLayout3", "1_Title Slide", "FFFFFF", titleBody()...),
		lay("slideLayout4", "Custom Layout", "FFFFFF", titleBody()...),
		lay("slideLayout5", "Quote", "FFFFFF", titleBody()...),
		lay("slideLayout6", "Quote", "FFFFFF", titleBody()...),
		lay("slideLayout7", "01 - Custom Slide (White)", "002639", titleBody()...),
		lay("slideLayout8", "Photo Hero", "FFFFFF", titleBody()...),
		lay("slideLayout9", "Title Slide", "FFFFFF", titleBody()...),
		lay("slideLayout10", "Text only white background", "FFFFFF", titleBody()...),
		lay("slideLayout11", "1_Text_picture_left", "FFFFFF", titleBody()...),
	}
	got := map[string]string{}
	for _, u := range Detect(ls) {
		got[u.Layout.ID] = u.Reason
	}
	for _, id := range []string{"slideLayout1", "slideLayout2", "slideLayout3", "slideLayout4", "slideLayout5", "slideLayout6", "slideLayout7", "slideLayout8"} {
		if got[id] == "" {
			t.Errorf("%s should be unlabelled", id)
		}
	}
	for _, id := range []string{"slideLayout9", "slideLayout10", "slideLayout11"} {
		if got[id] != "" {
			t.Errorf("%s is properly named but flagged: %s", id, got[id])
		}
	}
	if !strings.Contains(got["slideLayout7"], "white") || !strings.Contains(got["slideLayout7"], "dark") {
		t.Errorf("contradiction reason = %q", got["slideLayout7"])
	}
	if !strings.Contains(got["slideLayout8"], "no picture") {
		t.Errorf("photo contradiction reason = %q", got["slideLayout8"])
	}
}

func TestPhotoNameIsProperWhenThereIsAPicture(t *testing.T) {
	l := lay("slideLayout1", "Photo Left", "FFFFFF", ph(types.PlaceholderTitle, "title"), ph(types.PlaceholderImage, "image"))
	if why := Improper(&l, nil); why != "" {
		t.Errorf("a photo layout with a picture slot is flagged: %s", why)
	}
}

func TestMeasuredDescriptionNamesGroundArtworkAndStructure(t *testing.T) {
	l := lay("slideLayout83", "83", "002639", ph(types.PlaceholderTitle, "title"), ph(types.PlaceholderImage, "image"))
	l.ArtShare = 0.5
	if got := Measure(&l).Describe(); got != "dark ground, artwork, title + picture" {
		t.Errorf("Describe() = %q", got)
	}
	only := lay("slideLayout84", "84", "FFFFFF", ph(types.PlaceholderTitle, "title"))
	if got := Measure(&only).Describe(); got != "light ground, title only" {
		t.Errorf("Describe() = %q", got)
	}
	photo := lay("slideLayout85", "85", "", ph(types.PlaceholderTitle, "title"))
	photo.BackgroundUnknown = true
	photo.BackgroundBands = []types.BackgroundBand{{Y0: 0, Y1: 1, Light: "222222", Dark: "000000"}}
	if got := Measure(&photo).Describe(); got != "dark image ground, title only" {
		t.Errorf("Describe() = %q", got)
	}
}

func TestApplyGivesMeasuredDescriptionAndAlias(t *testing.T) {
	ls := []types.LayoutMetadata{
		lay("slideLayout83", "83", "002639", ph(types.PlaceholderTitle, "title")),
		lay("slideLayout84", "84", "002639", ph(types.PlaceholderTitle, "title")),
		lay("slideLayout2", "Content", "FFFFFF", titleBody()...),
	}
	Apply(ls)
	h := ls[0].Hint
	if h == nil || h.IntendedUse != "dark ground, title only" || h.UseSource != SourceMeasured {
		t.Fatalf("hint = %+v", h)
	}
	if len(h.Aliases) != 1 || h.Aliases[0] != "dark-ground-title-only" {
		t.Errorf("alias = %v", h.Aliases)
	}
	if a := ls[1].Hint.Aliases; len(a) != 1 || a[0] != "dark-ground-title-only-84" {
		t.Errorf("second layout with the same description needs a distinct alias, got %v", a)
	}
	if ls[2].Hint != nil {
		t.Errorf("a properly named layout got a hint: %+v", ls[2].Hint)
	}
	if got := Label(&ls[0]); got != "dark ground, title only (slideLayout83)" {
		t.Errorf("Label = %q", got)
	}
	if got := Label(&ls[2]); got != "Content" {
		t.Errorf("Label of a proper name = %q", got)
	}
}

func TestVisionDescriptionOverridesMeasuredAndAuthoredStays(t *testing.T) {
	ls := []types.LayoutMetadata{
		lay("slideLayout83", "83", "002639", ph(types.PlaceholderTitle, "title")),
		lay("slideLayout84", "84", "FFFFFF", ph(types.PlaceholderTitle, "title")),
	}
	ls[0].Hint = &types.LayoutHint{IntendedUse: "navy closing page with logo", UseSource: SourceVision, Aliases: []string{"navy-closing"}}
	ls[1].Hint = &types.LayoutHint{IntendedUse: "Big number slide"}
	Apply(ls)
	if ls[0].Hint.IntendedUse != "navy closing page with logo" || ls[0].Hint.UseSource != SourceVision {
		t.Errorf("vision description replaced: %+v", ls[0].Hint)
	}
	if ls[1].Hint.IntendedUse != "Big number slide" || ls[1].Hint.UseSource != "" {
		t.Errorf("authored intended_use replaced: %+v", ls[1].Hint)
	}
	if got := Label(&ls[0]); got != "navy closing page with logo (slideLayout83)" {
		t.Errorf("Label = %q", got)
	}
}

func TestCheckRejectsDescriptionsTheMeasuredFactsRefute(t *testing.T) {
	dark := Measure(&types.LayoutMetadata{BackgroundHex: "002639", Placeholders: []types.PlaceholderInfo{ph(types.PlaceholderTitle, "title")}})
	if _, err := Check("white page, title only", dark); err == nil || !strings.Contains(err.Error(), "dark") {
		t.Errorf("white on a dark ground accepted: %v", err)
	}
	if _, err := Check("dark navy page, white title only", dark); err != nil {
		t.Errorf("white TEXT on a dark ground rejected: %v", err)
	}
	if _, err := Check("dark, full-bleed photo, title only", dark); err == nil || !strings.Contains(err.Error(), "no picture") {
		t.Errorf("photo without a picture accepted: %v", err)
	}
	if _, err := Check("dark, no photo, title only", dark); err != nil {
		t.Errorf("negated photo rejected: %v", err)
	}
	withPic := Measure(&types.LayoutMetadata{BackgroundHex: "002639", Placeholders: []types.PlaceholderInfo{ph(types.PlaceholderImage, "image")}})
	if got, err := Check("  dark, full-bleed photo, title only ", withPic); err != nil || got != "dark, full-bleed photo, title only" {
		t.Errorf("Check = %q, %v", got, err)
	}
	if _, err := Check(strings.Repeat("a", 61), dark); err == nil {
		t.Error("an over-long description was accepted")
	}
	if _, err := Check("  ", dark); err == nil {
		t.Error("an empty description was accepted")
	}
	light := Measure(&types.LayoutMetadata{BackgroundHex: "FFFFFF"})
	if _, err := Check("black page with title", light); err == nil {
		t.Error("black on a light ground accepted")
	}
}
