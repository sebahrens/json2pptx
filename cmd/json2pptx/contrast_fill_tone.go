package main

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// themeHex resolves a scheme name or hex literal against the theme colours
// through the identity colour map.
func themeHex(name string, themeColors []types.ThemeColor) (svggen.Color, bool) {
	return themeHexMapped(name, themeColors, nil)
}

// themeHexMapped is themeHex with the master's <p:clrMap> applied to scheme
// names (go-slide-creator-xuqbu).
func themeHexMapped(name string, themeColors []types.ThemeColor, clrMap map[string]string) (svggen.Color, bool) {
	name = strings.TrimSpace(name)
	if hex, ok := types.ThemeColorHex(name, themeColors, clrMap); ok {
		c, err := svggen.ParseColor(hex)
		return c, err == nil
	}
	c, err := svggen.ParseColor(name)
	return c, err == nil
}
