package types

import "testing"

func familyLayout(id, master, bg string, unknownBG bool, busy bool) LayoutMetadata {
	return LayoutMetadata{
		ID: id, Name: id, MasterPath: master, BackgroundHex: bg, BackgroundUnknown: unknownBG, BusyBackground: busy, Tags: []string{"content"},
		Placeholders: []PlaceholderInfo{{ID: "title", Type: PlaceholderTitle}, {ID: "body", Type: PlaceholderBody}},
	}
}

func familyMembers(all []LayoutMetadata) []string {
	test := DeckPrimaryTest(all)
	var ids []string
	for _, l := range all {
		if test(l) {
			ids = append(ids, l.ID)
		}
	}
	return ids
}

// go-slide-creator-5fap4: the deck stays on the first master while that has a
// plain page of text; otherwise on the master that has one.
func TestDeckPrimaryTestKeepsTheFirstMasterWhenItHasAPlainPage(t *testing.T) {
	all := []LayoutMetadata{
		familyLayout("a", "", "#FFFFFF", false, false),
		familyLayout("b", "ppt/slideMasters/slideMaster2.xml", "#FFFFFF", false, false),
	}
	if got := familyMembers(all); len(got) != 1 || got[0] != "a" {
		t.Errorf("family = %v, want the first master only", got)
	}
}

func TestDeckPrimaryTestMovesOffAMasterWithNoPlainPage(t *testing.T) {
	all := []LayoutMetadata{
		familyLayout("photo1", "", "", true, true),
		familyLayout("photo2", "", "", true, true),
		familyLayout("navy", "ppt/slideMasters/slideMaster2.xml", "#002639", false, false),
		familyLayout("white", "ppt/slideMasters/slideMaster3.xml", "#FEFFFF", false, false),
		familyLayout("white2", "ppt/slideMasters/slideMaster3.xml", "#FEFFFF", false, false),
	}
	got := familyMembers(all)
	if len(got) != 2 || got[0] != "white" || got[1] != "white2" {
		t.Errorf("family = %v, want the lightest plain master (white, white2)", got)
	}
}

// A first master whose ground is inherited (unknown) but clean is the deck's
// own page, not a reason to leave it for a master with a known ground.
func TestDeckPrimaryTestKeepsAFirstMasterWithAnInheritedGround(t *testing.T) {
	all := []LayoutMetadata{
		familyLayout("purple", "", "", true, false),
		familyLayout("blue", "ppt/slideMasters/slideMaster2.xml", "#FFFFFF", false, false),
	}
	if got := familyMembers(all); len(got) != 1 || got[0] != "purple" {
		t.Errorf("family = %v, want the first master", got)
	}
}

// A page with a picture placeholder is not a plain page of text.
func TestDeckPrimaryTestIgnoresPictureLayouts(t *testing.T) {
	pic := familyLayout("pic", "", "#FFFFFF", false, false)
	pic.Placeholders = append(pic.Placeholders, PlaceholderInfo{ID: "pic", Type: PlaceholderImage})
	all := []LayoutMetadata{pic, familyLayout("text", "ppt/slideMasters/slideMaster2.xml", "#FFFFFF", false, false)}
	if got := familyMembers(all); len(got) != 1 || got[0] != "text" {
		t.Errorf("family = %v, want the master with the plain text page", got)
	}
}

func TestDeckPrimaryTestFallsBackToTheFirstMasterWhenNoneIsPlain(t *testing.T) {
	all := []LayoutMetadata{
		familyLayout("a", "", "", true, true),
		familyLayout("b", "ppt/slideMasters/slideMaster2.xml", "", true, true),
	}
	if got := familyMembers(all); len(got) != 1 || got[0] != "a" {
		t.Errorf("family = %v, want the first master (nothing plainer exists)", got)
	}
}

func TestDeckPrimaryTestSingleMasterIsEverything(t *testing.T) {
	all := []LayoutMetadata{familyLayout("a", "", "", true, false), familyLayout("b", "", "", true, false)}
	if got := familyMembers(all); len(got) != 2 {
		t.Errorf("family = %v, want all layouts of a one-master template", got)
	}
}
