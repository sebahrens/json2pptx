package generator

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A native diagram draws its neutral surfaces as dk1 at lumMod / lumOff
// (patterns.NeutralSurfaceMods). On a template whose dk1 is a saturated dark
// (glasgow's navy #011451) an HSL tint keeps the hue, so the surface is a
// periwinkle where every other template gets a quiet grey. A pattern already
// follows patterns.NeutralInkTint's rule (go-slide-creator-saxwr); the native
// diagrams apply the same rule to the shape fills of the group they emit
// (go-slide-creator-olhno). A template whose dk1 is a near-neutral never
// matches, so its output is unchanged.
var nativeSurfaceTintRE = regexp.MustCompile(`(</a:(?:prstGeom|custGeom)>\s*)<a:solidFill><a:schemeClr val="dk1"><a:lumMod val="(\d+)"/><a:lumOff val="(\d+)"/></a:schemeClr></a:solidFill>`)

// neutraliseNativeSurfaces rewrites the dk1 neutral shape fills of a native
// diagram's group XML for a template with a saturated dk1.
func neutraliseNativeSurfaces(xml string, colors []types.ThemeColor) string {
	if !strings.Contains(xml, `<a:schemeClr val="dk1"><a:lumMod`) {
		return xml
	}
	if _, _, ok := patterns.NeutralInkTint(colors, 50000, 50000); !ok {
		return xml
	}
	return nativeSurfaceTintRE.ReplaceAllStringFunc(xml, func(m string) string {
		sub := nativeSurfaceTintRE.FindStringSubmatch(m)
		mod, _ := strconv.Atoi(sub[2])
		off, _ := strconv.Atoi(sub[3])
		role, hex, ok := patterns.NeutralInkTint(colors, mod, off)
		if !ok {
			return m
		}
		if role != "" {
			return fmt.Sprintf(`%s<a:solidFill><a:schemeClr val="%s"><a:lumMod val="%d"/><a:lumOff val="%d"/></a:schemeClr></a:solidFill>`, sub[1], role, mod, off)
		}
		return fmt.Sprintf(`%s<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, sub[1], strings.TrimPrefix(hex, "#"))
	})
}
