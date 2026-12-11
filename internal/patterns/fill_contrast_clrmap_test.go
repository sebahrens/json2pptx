package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-xuqbu: pattern ink resolves tx1/bg1 through the master's
// clrMap, so a dark master (bg1=dk1, tx1=lt1) reads tx1 as the light slot.
func TestResolveThemeColorHonoursMasterColorMap(t *testing.T) {
	colors := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}
	identity := ExpandContext{Theme: types.ThemeInfo{Colors: colors}}
	dark := ExpandContext{Theme: types.ThemeInfo{Colors: colors, ColorMap: map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"}}}
	if c, ok := resolveThemeColor(identity, "tx1"); !ok || c.Hex() != "#000000" {
		t.Errorf("identity tx1 = %v,%v want #000000", c.Hex(), ok)
	}
	if c, ok := resolveThemeColor(dark, "tx1"); !ok || c.Hex() != "#FFFFFF" {
		t.Errorf("dark-master tx1 = %v,%v want #FFFFFF", c.Hex(), ok)
	}
	if c, ok := resolveThemeColor(dark, "bg1"); !ok || c.Hex() != "#000000" {
		t.Errorf("dark-master bg1 = %v,%v want #000000", c.Hex(), ok)
	}
	if c, ok := resolveThemeColor(dark, "lt1"); !ok || c.Hex() != "#FFFFFF" {
		t.Errorf("physical lt1 must not be remapped, got %v,%v", c.Hex(), ok)
	}
}
