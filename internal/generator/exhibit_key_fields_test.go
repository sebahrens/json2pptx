package generator

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen"
)

// The exhibit key hashes the request's JSON, which leaves out every StyleSpec
// field tagged json:"-". Each such field changes the drawing, so exhibitKey
// must name it; a new hidden field fails here until it is added.
func TestExhibitKeyCoversHiddenStyleFields(t *testing.T) {
	covered := map[string]bool{
		"ViewingMode": true, "PlacementWidthPt": true, "PlacementHeightPt": true, "MinReadablePt": true,
		"DataPaletteFixed": true, "DataPaletteSwapped": true, "DataPaletteSwapDistance": true, "ShowValuesSet": true,
		"HighlightColor": true,
	}
	typ := reflect.TypeOf(svggen.StyleSpec{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Tag.Get("json") == "-" && !covered[f.Name] {
			t.Errorf("StyleSpec.%s is hidden from JSON but not part of exhibitKey (%s)", f.Name, strings.TrimSpace(string(f.Tag)))
		}
	}
	base := &svggen.RequestEnvelope{Type: "bar_chart"}
	k0, _ := exhibitKey(base, nil)
	changed := *base
	changed.Style.MinReadablePt = 9
	if k1, _ := exhibitKey(&changed, nil); k1 == k0 {
		t.Error("a hidden style field did not change the key")
	}
}
