package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A dark page whose dk2 / lt2 are saturated: panels are a translucent step of
// the ground, never a slab of those colours (go-slide-creator-2dy9q).
func TestSaturatedDarkSlotsAreNotSurfaces(t *testing.T) {
	colors := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#0070C0"}, {Name: "lt2", RGB: "#18A303"},
		{Name: "accent1", RGB: "#C24023"},
	}
	d, ok := NewDarkCanvas(colors, map[string]string{"bg1": "dk1", "bg2": "dk2"}, "")
	if !ok {
		t.Fatal("expected a dark page")
	}
	for name, tone := range map[string]SurfaceTone{
		"neutral card":       {Color: "dk1", LumMod: 4000, LumOff: 96000},
		"saturated dk2 fill": {Color: "dk2"},
		"saturated lt2 fill": {Color: "lt2"},
	} {
		got, replaced := d.Surface(tone, true)
		if !replaced || got.Color != "lt1" || got.Alpha <= 0 || got.Alpha >= 50 {
			t.Errorf("%s: got %+v (replaced %v), want a translucent lt1 step", name, got, replaced)
			continue
		}
		surface, ok := d.Resolve(got)
		if !ok || surface.Luminance() > 0.1 {
			t.Errorf("%s: composite %v is not a quiet step of the page", name, surface)
		}
		if ink := d.InkOn("dk1", surface, 16, true); ink != "lt1" {
			t.Errorf("%s: dk1 ink on the panel = %q, want lt1", name, ink)
		}
	}
	// A structural fill without text is a rule or marker and is left alone.
	if got, replaced := d.Surface(SurfaceTone{Color: "lt2"}, false); replaced && got.Alpha > 0 && got.Color == "dk2" {
		t.Errorf("textless fill became %+v", got)
	}
}

// A quiet dark bg2 keeps its luminance-offset step.
func TestQuietDarkSlotStaysASlotStep(t *testing.T) {
	colors := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#1B2A4A"},
	}
	d, ok := NewDarkCanvas(colors, map[string]string{"bg1": "dk1", "bg2": "dk2"}, "")
	if !ok {
		t.Fatal("expected a dark page")
	}
	got, _ := d.Surface(SurfaceTone{Color: "dk1", LumMod: 4000, LumOff: 96000}, true)
	if got.Color != "dk2" || got.Alpha != 0 {
		t.Errorf("got %+v, want a dk2 step", got)
	}
}
