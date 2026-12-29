package template

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
)

// ParseTheme extracts theme information from a PPTX template.
// Returns a ThemeInfo with colors and fonts, or a default theme if parsing fails.
func ParseTheme(reader *Reader) types.ThemeInfo {
	// Try to find theme files
	themeFiles, err := reader.ListFiles("ppt/theme/theme*.xml")
	if err != nil || len(themeFiles) == 0 {
		// Return default theme if no theme files found
		return withTemplateMetadata(getDefaultTheme(), reader)
	}

	// The theme is the one the primary slide master's relationship names, not
	// whichever theme part the zip lists first (a notes-master theme stored
	// before theme1.xml must not win). Without a resolvable relationship fall
	// back to theme1.xml, then the lowest-sorted theme part.
	themeFile := primaryThemePath(readerParts{reader})
	if themeFile == "" {
		themeFile = fallbackThemePath(themeFiles)
	}
	data, err := reader.ReadFile(themeFile)
	if err != nil {
		return withTemplateMetadata(getDefaultTheme(), reader)
	}

	theme := parseThemeData(data)
	var names []string
	for _, pattern := range []string{"ppt/slideMasters/*.xml", "ppt/slideLayouts/*.xml"} {
		files, _ := reader.ListFiles(pattern)
		names = append(names, files...)
	}
	theme.Corners = packageCornerStyle(themeFile, names, reader.ReadFile)
	return withTemplateMetadata(theme, reader)
}

// withTemplateMetadata attaches the template's metadata to its theme. Pattern
// expansion reads both, and so a caller that parsed only the theme (validate,
// repair, preview) expands with the same metadata generation does
// (go-slide-creator-sw78d). Unreadable metadata is left out, as
// generation leaves it out.
func withTemplateMetadata(theme types.ThemeInfo, reader *Reader) types.ThemeInfo {
	theme.ColorMap = primaryMasterColorMap(reader)
	metadata, err := ParseMetadata(reader)
	if err != nil || metadata == nil {
		return theme
	}
	theme.Metadata = metadata
	theme.SemanticAccents = metadata.SemanticAccents
	theme.SurfaceTints = metadata.SurfaceTints
	return theme
}

// primaryMasterColorMap is the primary slide master's <p:clrMap> (nil for the
// identity map or no master), the base mapping pattern ink resolves its scheme
// names through (go-slide-creator-xuqbu). It is the same master whose theme
// ParseTheme reads.
func primaryMasterColorMap(reader *Reader) map[string]string {
	master := primaryMasterPath(readerParts{reader})
	if master == "" {
		return nil
	}
	data, err := reader.ReadFile(master)
	if err != nil {
		return nil
	}
	return ParseMasterColorMap(data)
}

func parseThemeData(data []byte) types.ThemeInfo {
	var theme pptx.ThemeXML
	if err := xml.Unmarshal(data, &theme); err != nil {
		return getDefaultTheme()
	}

	// Extract theme name
	name := "Default"
	if theme.Name != "" {
		name = theme.Name
	}

	// Extract colors from color scheme
	colors := extractThemeColors(theme.ThemeElements.ColorScheme)

	// Extract fonts
	titleFont := "Calibri"
	bodyFont := "Calibri"
	if theme.ThemeElements.FontScheme.MajorFont.Latin.Typeface != "" {
		titleFont = theme.ThemeElements.FontScheme.MajorFont.Latin.Typeface
	}
	if theme.ThemeElements.FontScheme.MinorFont.Latin.Typeface != "" {
		bodyFont = theme.ThemeElements.FontScheme.MinorFont.Latin.Typeface
	}

	return types.ThemeInfo{
		Name:      name,
		Colors:    colors,
		TitleFont: titleFont,
		BodyFont:  bodyFont,
	}
}

// colorSlotDef maps a color slot name to a function that extracts the color from the scheme.
type colorSlotDef struct {
	name   string
	getter func(pptx.ColorSchemeXML) pptx.ColorDefXML
}

// colorSlots defines all color slots in the theme color scheme in extraction order.
var colorSlots = []colorSlotDef{
	// Dark colors
	{"dk1", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Dark1 }},
	{"dk2", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Dark2 }},
	// Light colors
	{"lt1", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Light1 }},
	{"lt2", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Light2 }},
	// Accent colors
	{"accent1", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Accent1 }},
	{"accent2", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Accent2 }},
	{"accent3", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Accent3 }},
	{"accent4", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Accent4 }},
	{"accent5", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Accent5 }},
	{"accent6", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Accent6 }},
	// Hyperlink colors
	{"hlink", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.Hyperlink }},
	{"folHlink", func(cs pptx.ColorSchemeXML) pptx.ColorDefXML { return cs.FollowedHyperlink }},
}

// extractThemeColors extracts color definitions from the color scheme.
func extractThemeColors(colorScheme pptx.ColorSchemeXML) []types.ThemeColor {
	colors := make([]types.ThemeColor, 0, len(colorSlots))

	for _, slot := range colorSlots {
		if rgb := extractRGB(slot.getter(colorScheme)); rgb != "" {
			colors = append(colors, types.ThemeColor{Name: slot.name, RGB: rgb})
		}
	}

	return colors
}

// extractRGB extracts RGB hex value from a color definition.
// Handles both srgbClr and sysClr color types.
func extractRGB(colorDef pptx.ColorDefXML) string {
	// Try sRGB color first
	if colorDef.SRGBColor.Val != "" {
		return normalizeRGB(colorDef.SRGBColor.Val)
	}

	// Try system color with lastClr fallback
	if colorDef.SystemColor.LastClr != "" {
		return normalizeRGB(colorDef.SystemColor.LastClr)
	}

	return ""
}

// normalizeRGB ensures RGB values are in #RRGGBB format.
func normalizeRGB(rgb string) string {
	// Remove any whitespace
	rgb = strings.TrimSpace(rgb)

	// Add # prefix if missing
	if !strings.HasPrefix(rgb, "#") {
		rgb = "#" + rgb
	}

	// Convert to uppercase for consistency
	rgb = strings.ToUpper(rgb)

	// Validate format (#RRGGBB with hex digits). A non-hex value such as
	// "GGHHII" is not a colour; treating it as missing keeps it out of chart
	// palettes and lets template-check report it (go-slide-creator-csclk.34).
	if !types.IsHex6(rgb[1:]) {
		return ""
	}

	return rgb
}

// getDefaultTheme returns a default theme for fallback.
//
// Hex values are sourced from svggen.DefaultTheme*Hex so this native OOXML
// fallback and svggen.DefaultPalette agree on the same colors when the PPTX
// theme cannot be parsed. Without this shared symbol the two sides silently
// diverged (Office-2007 accents here vs. Tableau-10 in svggen).
func getDefaultTheme() types.ThemeInfo {
	return types.ThemeInfo{
		Name:      "Default",
		TitleFont: "Calibri",
		BodyFont:  "Calibri",
		Colors: []types.ThemeColor{
			{Name: "dk1", RGB: svggen.DefaultThemeDK1Hex},
			{Name: "lt1", RGB: svggen.DefaultThemeLT1Hex},
			{Name: "dk2", RGB: svggen.DefaultThemeDK2Hex},
			{Name: "lt2", RGB: svggen.DefaultThemeLT2Hex},
			{Name: "accent1", RGB: svggen.DefaultThemeAccent1Hex},
			{Name: "accent2", RGB: svggen.DefaultThemeAccent2Hex},
			{Name: "accent3", RGB: svggen.DefaultThemeAccent3Hex},
			{Name: "accent4", RGB: svggen.DefaultThemeAccent4Hex},
			{Name: "accent5", RGB: svggen.DefaultThemeAccent5Hex},
			{Name: "accent6", RGB: svggen.DefaultThemeAccent6Hex},
		},
	}
}

// XML structure definitions for parsing PPTX theme files are in internal/pptx package.

// ParseThemeFromZip extracts theme information from a raw zip.Reader.
// This is useful when you already have an open ZIP archive and don't want
// to create a full template.Reader. Returns default theme on parse failure.
func ParseThemeFromZip(zipReader *zip.Reader) types.ThemeInfo {
	// Same selection as ParseTheme: the primary master's theme relationship.
	var themeNames []string
	byName := make(map[string]*zip.File, len(zipReader.File))
	for _, f := range zipReader.File {
		byName[f.Name] = f
		if strings.HasPrefix(f.Name, "ppt/theme/theme") && strings.HasSuffix(f.Name, ".xml") {
			themeNames = append(themeNames, f.Name)
		}
	}
	themePath := primaryThemePath(zipParts{byName})
	if themePath == "" {
		themePath = fallbackThemePath(themeNames)
	}
	themeFile := byName[themePath]

	if themeFile == nil {
		return getDefaultTheme()
	}

	// Read theme file
	rc, err := themeFile.Open()
	if err != nil {
		return getDefaultTheme()
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(io.LimitReader(rc, utils.MaxZipEntrySize))
	if err != nil {
		return getDefaultTheme()
	}

	var theme pptx.ThemeXML
	if err := xml.Unmarshal(utils.DecodeXMLPart(data), &theme); err != nil {
		return getDefaultTheme()
	}

	// Extract theme name
	name := "Default"
	if theme.Name != "" {
		name = theme.Name
	}

	// Extract colors from color scheme
	colors := extractThemeColors(theme.ThemeElements.ColorScheme)

	// Extract fonts
	titleFont := "Calibri"
	bodyFont := "Calibri"
	if theme.ThemeElements.FontScheme.MajorFont.Latin.Typeface != "" {
		titleFont = theme.ThemeElements.FontScheme.MajorFont.Latin.Typeface
	}
	if theme.ThemeElements.FontScheme.MinorFont.Latin.Typeface != "" {
		bodyFont = theme.ThemeElements.FontScheme.MinorFont.Latin.Typeface
	}

	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	slices.Sort(names)

	return types.ThemeInfo{
		Name:      name,
		Colors:    colors,
		TitleFont: titleFont,
		BodyFont:  bodyFont,
		Corners:   packageCornerStyle(themePath, names, zipParts{byName}.read),
	}
}

// partSource is the minimal view of a package that theme resolution needs, so
// the template Reader and a raw zip.Reader share one selection rule.
type partSource interface {
	read(name string) ([]byte, error)
	has(name string) bool
	masters() []string
}

type readerParts struct{ r *Reader }

func (p readerParts) read(name string) ([]byte, error) { return p.r.ReadFile(name) }
func (p readerParts) has(name string) bool             { return p.r.hasFile(name) }
func (p readerParts) masters() []string {
	files, _ := p.r.ListFiles("ppt/slideMasters/slideMaster*.xml")
	return files
}

type zipParts struct{ byName map[string]*zip.File }

func (p zipParts) read(name string) ([]byte, error) {
	f, ok := p.byName[name]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, utils.MaxZipEntrySize))
	return utils.DecodeXMLPart(data), err
}
func (p zipParts) has(name string) bool { _, ok := p.byName[name]; return ok }
func (p zipParts) masters() []string {
	var out []string
	for n := range p.byName {
		if m, _ := path.Match("ppt/slideMasters/slideMaster*.xml", n); m {
			out = append(out, n)
		}
	}
	return out
}

// fallbackThemePath picks a theme part when no master relationship names one:
// ppt/theme/theme1.xml if present, else the lexically first part (zip order is
// not a stable choice).
func fallbackThemePath(themeFiles []string) string {
	if len(themeFiles) == 0 {
		return ""
	}
	sorted := append([]string(nil), themeFiles...)
	slices.Sort(sorted)
	for _, f := range sorted {
		if f == "ppt/theme/theme1.xml" {
			return f
		}
	}
	return sorted[0]
}

// masterThemePath returns the theme part a slide master's relationships name
// (empty when it has none or the target is missing from the package).
func masterThemePath(src partSource, master string) string {
	relsPath := path.Join(path.Dir(master), "_rels", path.Base(master)+".rels")
	data, err := src.read(relsPath)
	if err != nil {
		return ""
	}
	var rels pptx.RelationshipsXML
	if xml.Unmarshal(data, &rels) != nil {
		return ""
	}
	for _, rel := range rels.Relationships {
		if pptx.NormalizeRelType(rel.Type) != pptx.RelTypeTheme {
			continue
		}
		target := ResolveRelativePath(path.Dir(master), rel.Target)
		if src.has(target) {
			return target
		}
		return ""
	}
	return ""
}

// primaryMasterPath returns the first slide master of ppt/presentation.xml's
// sldMasterIdLst, resolved through presentation.xml.rels; without one it is the
// lowest-numbered ppt/slideMasters/slideMaster*.xml.
func primaryMasterPath(src partSource) string {
	if data, err := src.read("ppt/presentation.xml"); err == nil {
		var pres struct {
			Masters []struct {
				RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			} `xml:"sldMasterIdLst>sldMasterId"`
		}
		if xml.Unmarshal(data, &pres) == nil && len(pres.Masters) > 0 {
			if relData, relErr := src.read("ppt/_rels/presentation.xml.rels"); relErr == nil {
				var rels pptx.RelationshipsXML
				if xml.Unmarshal(relData, &rels) == nil {
					for _, rel := range rels.Relationships {
						if rel.ID == pres.Masters[0].RID && pptx.NormalizeRelType(rel.Type) == pptx.RelTypeSlideMaster {
							if target := ResolveRelativePath("ppt", rel.Target); src.has(target) {
								return target
							}
						}
					}
				}
			}
		}
	}
	masters := src.masters()
	if len(masters) == 0 {
		return ""
	}
	sort.Slice(masters, func(i, j int) bool { return naturalLess(masters[i], masters[j]) })
	return masters[0]
}

// naturalLess orders slideMaster2.xml before slideMaster10.xml.
func naturalLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// primaryThemePath is the theme part the deck's primary slide master names in
// its relationships, or "" when it cannot be resolved. ParseTheme, the
// conformance checks and the generator all select the theme through it, so a
// validate run and a render read the same colours and fonts.
func primaryThemePath(src partSource) string {
	master := primaryMasterPath(src)
	if master == "" {
		return ""
	}
	return masterThemePath(src, master)
}
