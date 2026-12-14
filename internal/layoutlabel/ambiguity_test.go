package layoutlabel

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func slot(t types.PlaceholderType, id string, x, y, w, h int64) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: t, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
}

const (
	sw = int64(12192000)
	sh = int64(6858000)
)

func titleTop() types.PlaceholderInfo {
	return slot(types.PlaceholderTitle, "title", sw/12, sh/20, sw*10/12, sh/8)
}

func wideBody() types.PlaceholderInfo {
	return slot(types.PlaceholderBody, "body", sw/12, sh/4, sw*10/12, sh*6/10)
}

func leftBody() types.PlaceholderInfo {
	return slot(types.PlaceholderBody, "body", sw/12, sh/4, sw*4/12, sh*6/10)
}

func rightBody() types.PlaceholderInfo {
	return slot(types.PlaceholderBody, "body", sw*7/12, sh/4, sw*4/12, sh*6/10)
}

func primaryLayouts(ls []types.LayoutMetadata) []Unlabelled {
	var out []Unlabelled
	for _, u := range Detect(ls) {
		u.Primary = true
		out = append(out, u)
	}
	return out
}

// Two numbered layouts whose slots sit differently are told apart by the engine:
// no question to the agent, and each description says where its body sits.
func TestMeasurementSeparatesLayoutsBySlotPlacement(t *testing.T) {
	ls := []types.LayoutMetadata{
		lay("slideLayout1", "83", "FFFFFF", titleTop(), wideBody()),
		lay("slideLayout2", "84", "FFFFFF", titleTop(), leftBody()),
		lay("slideLayout3", "85", "FFFFFF", titleTop(), rightBody()),
	}
	un := primaryLayouts(ls)
	Apply(ls)
	got := map[string]string{}
	for _, l := range ls {
		got[l.ID] = l.Hint.IntendedUse
	}
	if !strings.Contains(got["slideLayout2"], "body left") || !strings.Contains(got["slideLayout3"], "body right") {
		t.Errorf("descriptions do not say where the body sits: %v", got)
	}
	if got["slideLayout1"] == got["slideLayout2"] || got["slideLayout2"] == got["slideLayout3"] {
		t.Errorf("descriptions still collide: %v", got)
	}
	if amb := Ambiguous(ls, un); len(amb) != 0 {
		t.Errorf("a pair measurement separates was asked about: %v", ids(amb))
	}
}

// Twins (same slots, same place) need no question either: either serves.
func TestTwinsAreNotAmbiguous(t *testing.T) {
	ls := []types.LayoutMetadata{
		lay("slideLayout1", "83", "FFFFFF", titleTop(), wideBody()),
		lay("slideLayout2", "84", "FFFFFF", titleTop(), wideBody()),
	}
	if amb := Ambiguous(ls, primaryLayouts(ls)); len(amb) != 0 {
		t.Errorf("twins asked about: %v", ids(amb))
	}
}

// Two layouts that differ in geometry the cue does not name (a body shifted
// down a little) still collide in measurement: that is the case worth a look.
func TestUnseparableGeometryIsAmbiguous(t *testing.T) {
	low := slot(types.PlaceholderBody, "body", sw/12, sh*4/10, sw*10/12, sh*5/10)
	ls := []types.LayoutMetadata{
		lay("slideLayout1", "83", "FFFFFF", titleTop(), wideBody()),
		lay("slideLayout2", "84", "FFFFFF", titleTop(), low),
		lay("slideLayout3", "85", "000000", titleTop(), wideBody()),
	}
	amb := Ambiguous(ls, primaryLayouts(ls))
	if len(amb) != 2 || amb[0].Layout.ID != "slideLayout1" || amb[1].Layout.ID != "slideLayout2" {
		t.Fatalf("ambiguous = %v", ids(amb))
	}
}

// A layout with a picture slot, or off the deck's own master family, is never
// asked about: text kinds do not route there.
func TestPictureAndOtherFamilyLayoutsAreNotAsked(t *testing.T) {
	low := slot(types.PlaceholderBody, "body", sw/12, sh*4/10, sw*10/12, sh*5/10)
	pic := slot(types.PlaceholderImage, "pic", 0, 0, sw/3, sh)
	ls := []types.LayoutMetadata{
		lay("slideLayout1", "83", "FFFFFF", titleTop(), wideBody(), pic),
		lay("slideLayout2", "84", "FFFFFF", titleTop(), low, pic),
		lay("slideLayout3", "85", "FFFFFF", titleTop(), wideBody()),
		lay("slideLayout4", "86", "FFFFFF", titleTop(), low),
	}
	un := primaryLayouts(ls)
	un[3].Primary = false
	if amb := Ambiguous(ls, un); len(amb) != 0 {
		t.Fatalf("asked about %v", ids(amb))
	}
}

func ids(us []Unlabelled) []string {
	var out []string
	for _, u := range us {
		out = append(out, u.Layout.ID)
	}
	return out
}
