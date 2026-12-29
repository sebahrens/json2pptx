package patterns

import (
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// SideRuleInk is the scheme colour of the solid borders beside a panel row
// (shapegrid.RowRuleSides): tx2, the second text colour, unless dk2 is under
// 4.5:1 against lt1 (which holds 3:1 against the light panel tints too), when
// the rule takes the body text colour (go-slide-creator-kcqsd).
func SideRuleInk(themeColors []types.ThemeColor) string {
	hex := make(map[string]string, len(themeColors))
	for _, c := range themeColors {
		hex[c.Name] = c.RGB
	}
	second, err1 := svggen.ParseColor(hex["dk2"])
	ground, err2 := svggen.ParseColor(hex["lt1"])
	if err1 != nil || err2 != nil || second.ContrastWith(ground) >= 4.5 {
		return "tx2"
	}
	return "tx1"
}
