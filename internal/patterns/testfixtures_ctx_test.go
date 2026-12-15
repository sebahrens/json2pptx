package patterns

import "github.com/sebahrens/json2pptx/internal/types"

// areaCtx is an ExpandContext whose content area is w x h points (no theme).
func areaCtx(w, h float64) ExpandContext {
	return ExpandContext{LayoutBounds: LayoutBounds{Width: int64(w * 12700), Height: int64(h * 12700)}}
}

// contentArea is a named content area in points.
type contentArea struct {
	name string
	w, h float64
}

// shippedAreas are a 687 x 294pt stress area (shorter than any shipped
// content layout), a typical shipped one (midnight-blue) and the local p-style, in points.
// Per-family tables extend it with their own areas.
var shippedAreas = []contentArea{
	{"stress-short", 687, 294},
	{"midnight-blue", 828, 349},
	{"p-style", 899, 360},
}

// themeCtx is a full-slide context with a ten-colour theme (dk1/lt1, dk2/lt2
// and six accents).
func themeCtx() ExpandContext {
	return ExpandContext{
		SlideWidth:  12192000,
		SlideHeight: 6858000,
		Theme: types.ThemeInfo{Colors: []types.ThemeColor{
			{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
			{Name: "dk2", RGB: "#1B2A4A"}, {Name: "lt2", RGB: "#E8ECF1"},
			{Name: "accent1", RGB: "#2E5090"}, {Name: "accent2", RGB: "#D4463A"},
			{Name: "accent3", RGB: "#E8A838"}, {Name: "accent4", RGB: "#43A047"},
			{Name: "accent5", RGB: "#5C6BC0"}, {Name: "accent6", RGB: "#26A69A"},
		}},
	}
}

// lightPrimaryTheme is a theme whose accent1 (a pale yellow) cannot carry
// white text, so the default accent falls to accent2.
func lightPrimaryTheme() types.ThemeInfo {
	return types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#1F2937"}, {Name: "lt2", RGB: "#EEEEEE"},
		{Name: "accent1", RGB: "#FFD54F"}, {Name: "accent2", RGB: "#0B3D91"},
	}}
}
