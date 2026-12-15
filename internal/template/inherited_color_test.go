package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-j4364: a layout that leaves its placeholder colour to the
// master's txStyles reported an empty FontColor, so the contrast preflight
// skipped it and validate stayed silent while generate swapped the colour.

func TestInheritedFontColorIsResolvedForAMasterStyledPlaceholder(t *testing.T) {
	layouts := parseBundledLayouts(t, "midnight-blue.pptx")
	title := placeholderOn(t, layouts, "slideLayout4", "title")
	if title.FontColor != "" {
		t.Fatalf("this test assumes the Section Divider title declares no colour of its own, got %q", title.FontColor)
	}
	if title.InheritedFontColor == "" {
		t.Error("InheritedFontColor is empty; the preflight has nothing to check and generate will swap silently")
	}
}

// The shipped templates declare no luminance-modified text colour, so the
// Section Number of a copy of midnight-blue's Section Divider is given one.
func TestLayoutTextColorKeepsLuminanceModifierForPreflight(t *testing.T) {
	src, err := os.ReadFile("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	data := rewriteZipEntry(t, src, "ppt/slideLayouts/slideLayout4.xml", func(xml string) string {
		const plain = `<a:defRPr sz="13600"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr>`
		if strings.Count(xml, plain) != 1 {
			t.Fatal("native Section Number colour declaration changed")
		}
		return strings.Replace(xml, plain, `<a:defRPr sz="13600"><a:solidFill><a:schemeClr val="accent1"><a:lumMod val="95000"/></a:schemeClr></a:solidFill></a:defRPr>`, 1)
	})
	path := filepath.Join(t.TempDir(), "lummod.pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	layouts, err := ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	number := placeholderOn(t, layouts, "slideLayout4", "Section Number")
	if number.FontColor != "accent1" {
		t.Fatalf("section number color = %q, want accent1", number.FontColor)
	}
	if !number.FontColorMods.HasLumMod || number.FontColorMods.LumMod != 95000 {
		t.Fatalf("section number lost its modified color: %+v", number)
	}
}

// FontColor keeps its narrower meaning — examine_template reports it to agents
// as what the template itself declares.
func TestFontColorStillMeansTheLayoutDeclaredIt(t *testing.T) {
	layouts := parseBundledLayouts(t, "midnight-blue.pptx")
	title := placeholderOn(t, layouts, "slideLayout4", "title")
	if title.FontColor != "" {
		t.Errorf("FontColor = %q; widening it would change what examine_template reports", title.FontColor)
	}
	// A placeholder that DOES declare one keeps it, and the inherited value
	// agrees rather than contradicting.
	declared := placeholderOn(t, layouts, "slideLayout2", "title")
	if declared.FontColor == "" {
		t.Fatal("this test assumes slideLayout2's title declares a colour")
	}
	if declared.InheritedFontColor != declared.FontColor {
		t.Errorf("declared %q but inherited resolves to %q", declared.FontColor, declared.InheritedFontColor)
	}
}

// The colour map is the part that cannot be skipped: a layout such as
// atlas-multimaster's Section Dark Override maps tx1 -> lt1, so resolving against the theme alone would predict
// the opposite of what renders.
func TestColorMapOverrideIsApplied(t *testing.T) {
	override := map[string]string{"tx1": "lt1", "bg1": "dk1"}
	cases := []struct{ in, want string }{
		{"tx1", "lt1"},         // remapped
		{"accent1", "accent1"}, // not mentioned, passes through
		{"#123456", "#123456"}, // a literal has no scheme slot to remap
		{"", ""},               // nothing to resolve
	}
	for _, c := range cases {
		if got := inheritedPlaceholderColor(c.in, override); got != c.want {
			t.Errorf("inheritedPlaceholderColor(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// No override at all is the common case and must not change anything.
	if got := inheritedPlaceholderColor("tx1", nil); got != "tx1" {
		t.Errorf("with no override, tx1 resolved to %q", got)
	}
}

func TestLayoutColorModifierSurvivesSchemeSlotOverride(t *testing.T) {
	layout := `<p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:txBody><a:lstStyle><a:lvl1pPr>` +
		`<a:defRPr><a:solidFill><a:schemeClr val="tx1"><a:lumMod val="95000"/></a:schemeClr></a:solidFill></a:defRPr>` +
		`</a:lvl1pPr></a:lstStyle></p:txBody></p:sp>`
	styles := ParseInheritedTextStyles([]byte(layout), nil)
	var info types.PlaceholderInfo
	info.Type = types.PlaceholderTitle
	applyInheritedLevelStyles(&info, &placeholderXML{Type: "title"}, 0, styles, map[string]string{"tx1": "lt1"})
	if info.InheritedFontColor != "lt1" {
		t.Errorf("mapped title color = %q, want lt1", info.InheritedFontColor)
	}
	mods := info.InheritedFontColorMods
	if !mods.HasLumMod || mods.LumMod != 95000 {
		t.Errorf("mapped title lost luminance modifier: %+v", mods)
	}
	if info.InheritedFontColorFromMaster {
		t.Error("a colour the layout states is not the master's")
	}
}

func TestSubtitleInheritsMasterBodyColorAndModifiers(t *testing.T) {
	master := `<p:txStyles><p:bodyStyle><a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="tx1"><a:lumMod val="85000"/></a:schemeClr></a:solidFill></a:defRPr></a:lvl1pPr></p:bodyStyle></p:txStyles>`
	shape := shapeXML{NonVisualProperties: nonVisualPropertiesXML{
		ConnectionNonVisual: connectionNonVisualXML{Name: "subtitle"},
		Placeholder:         &placeholderXML{Type: "subTitle"},
	}}
	styles := ParseInheritedTextStyles(nil, []byte(master))
	placeholders := extractPlaceholders([]shapeXML{shape}, "test", nil, nil, nil, styles, map[string]string{"tx1": "lt1"})
	if len(placeholders) != 1 || placeholders[0].InheritedFontColor != "lt1" {
		t.Fatalf("subtitle inherited color = %+v, want lt1", placeholders)
	}
	mods := placeholders[0].InheritedFontColorMods
	if !mods.HasLumMod || mods.LumMod != 85000 {
		t.Errorf("subtitle lost master modifiers: %+v", mods)
	}
	if !placeholders[0].InheritedFontColorFromMaster {
		t.Error("the subtitle's colour is the master's")
	}
}

// The parser must read the same element internal/generator reads, or the
// preflight and the render disagree about an inverted layout.
func TestParseLayoutColorMapOverrideReadsAnInvertedLayout(t *testing.T) {
	layouts := parseBundledLayouts(t, "atlas-multimaster.pptx")
	var sectionTitle string
	for i := range layouts {
		if layouts[i].ID != "slideLayout23" {
			continue
		}
		for pi := range layouts[i].Placeholders {
			if layouts[i].Placeholders[pi].Type == types.PlaceholderTitle {
				sectionTitle = layouts[i].Placeholders[pi].InheritedFontColor
			}
		}
	}
	// atlas-multimaster's Section Dark Override declares overrideClrMapping
	// tx1="lt1". Whatever the master states, the resolved value must not come
	// back as a tx/dk slot the override renames away from.
	if sectionTitle == "tx1" || sectionTitle == "" {
		t.Errorf("inherited colour = %q; the layout's clrMapOvr renames tx1 to lt1", sectionTitle)
	}
}

func parseBundledLayouts(t *testing.T, name string) []types.LayoutMetadata {
	t.Helper()
	r, err := OpenTemplate("../../templates/" + name)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer func() { _ = r.Close() }()
	layouts, err := ParseLayouts(r)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return layouts
}

func placeholderOn(t *testing.T, layouts []types.LayoutMetadata, layoutID, phID string) types.PlaceholderInfo {
	t.Helper()
	for i := range layouts {
		if layouts[i].ID != layoutID {
			continue
		}
		for pi := range layouts[i].Placeholders {
			if layouts[i].Placeholders[pi].ID == phID {
				return layouts[i].Placeholders[pi]
			}
		}
	}
	t.Fatalf("placeholder %q not found on %s", phID, layoutID)
	return types.PlaceholderInfo{}
}
