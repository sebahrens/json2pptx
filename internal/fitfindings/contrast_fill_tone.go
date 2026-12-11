package fitfindings

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// ThemeHexMapped resolves a scheme name or hex literal against the theme
// colours, applying the master's <p:clrMap> to scheme names (nil = identity;
// go-slide-creator-xuqbu).
func ThemeHexMapped(name string, themeColors []types.ThemeColor, clrMap map[string]string) (svggen.Color, bool) {
	name = strings.TrimSpace(name)
	if hex, ok := types.ThemeColorHex(name, themeColors, clrMap); ok {
		c, err := svggen.ParseColor(hex)
		return c, err == nil
	}
	c, err := svggen.ParseColor(name)
	return c, err == nil
}
