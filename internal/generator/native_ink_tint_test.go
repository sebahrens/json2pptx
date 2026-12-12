package generator

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/templates"
)

// nativeSurfaceSep is the whitespace the shape writer leaves between a
// geometry and its fill.
const nativeSurfaceSep = "\n      "

// nativeSurfaceSample is a native diagram's neutral card: a dk1 tint in the
// shape fill, and the same tint in a text run, which must stay as written.
func nativeSurfaceSample() string {
	lumMod, lumOff := patterns.NeutralSurfaceMods(patterns.NeutralTint8)
	fill := `<a:solidFill><a:schemeClr val="dk1"><a:lumMod val="` + strconv.Itoa(lumMod) + `"/><a:lumOff val="` + strconv.Itoa(lumOff) + `"/></a:schemeClr></a:solidFill>`
	return `<p:sp><p:spPr><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>` + nativeSurfaceSep + fill + `</p:spPr><p:txBody><a:r><a:rPr>` + fill + `</a:rPr></a:r></p:txBody></p:sp>`
}

func inkColors(dk1, dk2 string) []types.ThemeColor {
	return []types.ThemeColor{{Name: "dk1", RGB: dk1}, {Name: "dk2", RGB: dk2}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "accent1", RGB: "#1F3A93"}}
}

// go-slide-creator-olhno: a native diagram's neutral surface follows the rule a
// pattern's does. A saturated-navy dk1 no longer tints periwinkle; a black or
// charcoal dk1 leaves the XML byte-identical.
func TestNeutraliseNativeSurfacesFollowsThePatternRule(t *testing.T) {
	sample := nativeSurfaceSample()
	for name, colors := range map[string][]types.ThemeColor{
		"black dk1":    inkColors("#000000", "#1B2A4A"),
		"charcoal dk1": inkColors("#262626", "#444444"),
		"no theme":     nil,
	} {
		if got := neutraliseNativeSurfaces(sample, colors); got != sample {
			t.Errorf("%s: native surface changed:\n%s", name, got)
		}
	}

	// Navy dk1 with an achromatic dk2: the surface follows dk2, same modifiers.
	got := neutraliseNativeSurfaces(sample, inkColors("#011451", "#1A1A1A"))
	if strings.Count(got, `<a:schemeClr val="dk2">`) != 1 || strings.Count(got, `<a:schemeClr val="dk1">`) != 1 {
		t.Errorf("navy dk1 with a black dk2: want the shape fill on dk2 and the text run left alone:\n%s", got)
	}
	if !strings.Contains(got, "</a:prstGeom>"+nativeSurfaceSep+`<a:solidFill><a:schemeClr val="dk2">`) {
		t.Errorf("the shape fill, not the run, must be rewritten:\n%s", got)
	}
	// With no achromatic dark the surface is a true grey of dk1's lightness.
	got = neutraliseNativeSurfaces(sample, inkColors("#011451", "#1B2A4A"))
	if !strings.Contains(got, "</a:prstGeom>"+nativeSurfaceSep+`<a:solidFill><a:srgbClr val="`) || strings.Count(got, `val="dk1"`) != 1 {
		t.Errorf("navy dk1 with no achromatic dark: want a grey srgbClr shape fill:\n%s", got)
	}
}

// Every shipped template with a near-neutral dk1 renders native diagrams
// byte-identically; the rule only reaches a saturated dark ink.
func TestNeutraliseNativeSurfacesLeavesShippedTemplatesAlone(t *testing.T) {
	sample := nativeSurfaceSample()
	entries, err := fs.Glob(templates.Embedded, "*.pptx")
	if err != nil || len(entries) == 0 {
		t.Fatalf("no embedded templates: %v", err)
	}
	for _, name := range entries {
		raw, err := fs.ReadFile(templates.Embedded, name)
		if err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		theme := template.ParseThemeFromZip(zr)
		if _, _, changed := patterns.NeutralInkTint(theme.Colors, 8000, 92000); changed {
			t.Logf("%s: saturated dk1, the native surface follows the rule", name)
			continue
		}
		if got := neutraliseNativeSurfaces(sample, theme.Colors); got != sample {
			t.Errorf("%s: a near-neutral dk1 must leave the native surface byte-identical", name)
		}
	}
}
