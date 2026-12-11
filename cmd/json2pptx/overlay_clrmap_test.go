package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-xuqbu: overlay and fill-tone colour references resolve
// through the master clrMap.
func TestOverlayColourRefsHonourMasterColorMap(t *testing.T) {
	colors := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1"}
	if got := resolveColorRefToHexMapped("tx1", colors, dark); got != "#FFFFFF" {
		t.Errorf("dark tx1 = %q want #FFFFFF", got)
	}
	if got := resolveColorRefToHexMapped("tx1", colors, nil); got != "#000000" {
		t.Errorf("identity tx1 = %q want #000000", got)
	}
	if c, ok := themeHexMapped("bg1", colors, dark); !ok || c.Hex() != "#000000" {
		t.Errorf("dark bg1 = %v,%v want #000000", c.Hex(), ok)
	}
}
