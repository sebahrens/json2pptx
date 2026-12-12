package template

import (
	"encoding/xml"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/types"
)

// PlaceholderStyle contains all styling information for a placeholder.
// This is used when generating new layouts to replicate the visual style
// of the template's existing placeholders.
type PlaceholderStyle struct {
	// Position and dimensions (EMUs)
	Bounds types.BoundingBox

	// Text styling
	FontFamily string // Font family name (e.g., "Arial", "Calibri")
	FontSize   int    // Hundredths of a point (e.g., 1800 = 18pt)
	FontColor  string // Hex color (e.g., "#000000") or empty for scheme default
	FontBold   bool
	FontItalic bool

	// Paragraph styling
	LineSpacing  int   // Line spacing percentage (e.g., 100 = single, 150 = 1.5)
	SpaceBefore  int64 // Space before paragraph in EMUs
	SpaceAfter   int64 // Space after paragraph in EMUs
	MarginLeft   int64 // Left margin in EMUs (from bodyPr lIns)
	MarginRight  int64 // Right margin in EMUs (from bodyPr rIns)
	MarginTop    int64 // Top margin in EMUs (from bodyPr tIns)
	MarginBottom int64 // Bottom margin in EMUs (from bodyPr bIns)

	// First level bullet/paragraph styling
	BulletChar    string // Bullet character (empty if none)
	BulletColor   string // Hex color for bullet
	BulletSize    int    // Percentage of text size (e.g., 100)
	BulletIndent  int64  // Indent from margin for text (EMUs)
	BulletMarginL int64  // Left margin for first level (EMUs)

	// Background
	FillType  string // "none", "solid", "gradient"
	FillColor string // If solid fill
}

// ContentAreaBounds represents the usable content area extracted from a layout.
// This defines where content placeholders can be positioned.
type ContentAreaBounds struct {
	X      int64 // Left edge (EMUs from slide left)
	Y      int64 // Top edge (EMUs from slide top)
	Width  int64 // Available width (EMUs)
	Height int64 // Available height (EMUs)
}

// ExtractPlaceholderStyle extracts styling from a specific placeholder in a layout.
// It resolves inherited properties from the slide master when needed.
func ExtractPlaceholderStyle(reader *Reader, layoutIdx int, placeholderType types.PlaceholderType) (*PlaceholderStyle, error) {
	// List layout files to find the one at the given index
	layoutFiles, err := reader.ListFiles("ppt/slideLayouts/slideLayout*.xml")
	if err != nil {
		return nil, fmt.Errorf("failed to list layout files: %w", err)
	}

	if layoutIdx < 0 || layoutIdx >= len(layoutFiles) {
		return nil, fmt.Errorf("layout index %d out of range (0-%d)", layoutIdx, len(layoutFiles)-1)
	}

	layoutFile := layoutFiles[layoutIdx]

	// The layout was parsed once for ParseLayouts; read-only here.
	parsed := reader.parsedLayoutPart(layoutFile)
	if parsed.readErr != nil {
		return nil, fmt.Errorf("failed to read layout file %s: %w", layoutFile, parsed.readErr)
	}
	if parsed.parseErr != nil {
		return nil, fmt.Errorf("failed to parse layout XML: %w", parsed.parseErr)
	}
	layout := parsed.layout

	// Find the placeholder by type
	for _, shape := range layout.CommonSlideData.ShapeTree.Shapes {
		if shape.NonVisualProperties.Placeholder == nil {
			continue
		}

		phType := determinePlaceholderType(shape.NonVisualProperties.Placeholder.Type)
		if phType != placeholderType {
			continue
		}

		// Extract style from this shape
		return extractStyleFromShape(&shape, reader, extractLayoutID(layoutFile)), nil
	}

	return nil, fmt.Errorf("placeholder type %s not found in layout %d", placeholderType, layoutIdx)
}

// ExtractContentAreaBoundsFromLayouts finds and extracts content area bounds
// from a slice of parsed layouts.
func ExtractContentAreaBoundsFromLayouts(layouts []types.LayoutMetadata, contentLayoutIdx int) (*ContentAreaBounds, error) {
	if contentLayoutIdx < 0 || contentLayoutIdx >= len(layouts) {
		return nil, fmt.Errorf("content layout index %d out of range", contentLayoutIdx)
	}

	layout := layouts[contentLayoutIdx]

	// Find body or content placeholder
	for _, ph := range layout.Placeholders {
		if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
			return &ContentAreaBounds{
				X:      ph.Bounds.X,
				Y:      ph.Bounds.Y,
				Width:  ph.Bounds.Width,
				Height: ph.Bounds.Height,
			}, nil
		}
	}

	return nil, fmt.Errorf("no body or content placeholder found in layout %d (%s)", contentLayoutIdx, layout.Name)
}

// extractStyleFromShape extracts placeholder style from a shape XML element.
func extractStyleFromShape(shape *shapeXML, reader *Reader, layoutID string) *PlaceholderStyle {
	style := &PlaceholderStyle{
		FillType: "none",
	}

	// Extract bounds from transform
	if shape.ShapeProperties.Transform != nil {
		if shape.ShapeProperties.Transform.Offset != nil {
			style.Bounds.X = shape.ShapeProperties.Transform.Offset.X
			style.Bounds.Y = shape.ShapeProperties.Transform.Offset.Y
		}
		if shape.ShapeProperties.Transform.Extents != nil {
			style.Bounds.Width = shape.ShapeProperties.Transform.Extents.CX
			style.Bounds.Height = shape.ShapeProperties.Transform.Extents.CY
		}
	}

	// Extract body properties (margins)
	if shape.TextBody != nil && shape.TextBody.BodyPr != nil {
		bp := shape.TextBody.BodyPr
		style.MarginLeft = xmlInt64Attr(bp.LIns)
		style.MarginRight = xmlInt64Attr(bp.RIns)
		style.MarginTop = xmlInt64Attr(bp.TIns)
		style.MarginBottom = xmlInt64Attr(bp.BIns)
	}

	// Extract text style from lstStyle if present
	if shape.TextBody != nil && shape.TextBody.ListStyle != nil {
		extractListStyle(shape.TextBody.ListStyle, style)
	}

	// Try to get font properties from master if not found in shape
	if style.FontFamily == "" || style.FontSize == 0 {
		theme := ParseTheme(reader)
		fontResolver := NewMasterFontResolver(reader, &theme)
		masterFonts := fontResolver.GetMasterFontsForLayout(layoutID)

		phType := types.PlaceholderBody
		if shape.NonVisualProperties.Placeholder != nil {
			phType = determinePlaceholderType(shape.NonVisualProperties.Placeholder.Type)
		}

		if fontStyle := fontResolver.ResolvePlaceholderFonts(shape, phType, masterFonts); fontStyle != nil {
			if style.FontFamily == "" {
				style.FontFamily = fontStyle.FontFamily
			}
			if style.FontSize == 0 {
				style.FontSize = fontStyle.FontSize
			}
			if style.FontColor == "" {
				style.FontColor = fontStyle.FontColor
			}
		}
	}

	return style
}

// extractListStyle extracts text styling from list style properties.
func extractListStyle(lstStyle *listStyleXML, style *PlaceholderStyle) {
	if lstStyle == nil || lstStyle.Lvl1pPr == nil {
		return
	}

	lvl1 := lstStyle.Lvl1pPr

	// Extract paragraph margins
	style.BulletMarginL = xmlInt64Attr(lvl1.MarL)
	style.BulletIndent = xmlInt64Attr(lvl1.Indent)

	// Extract spacing
	if lvl1.SpcBef != nil && lvl1.SpcBef.SpcPts != nil {
		style.SpaceBefore = int64(lvl1.SpcBef.SpcPts.Val) * types.EMUPerPoint // centipoints to EMU
	}
	if lvl1.SpcAft != nil && lvl1.SpcAft.SpcPts != nil {
		style.SpaceAfter = int64(lvl1.SpcAft.SpcPts.Val) * types.EMUPerPoint
	}
	if lvl1.LnSpc != nil && lvl1.LnSpc.SpcPct != nil {
		style.LineSpacing = lvl1.LnSpc.SpcPct.Val / 1000 // convert from thousandths
	}

	// Extract bullet properties
	if lvl1.BuChar != nil {
		style.BulletChar = lvl1.BuChar.Char
	}
	if lvl1.BuClr != nil {
		if lvl1.BuClr.SRGBColor != nil {
			style.BulletColor = normalizeColorHex(lvl1.BuClr.SRGBColor.Val)
		} else if lvl1.BuClr.SchemeColor != nil {
			style.BulletColor = lvl1.BuClr.SchemeColor.Val
		}
	}
	if lvl1.BuSzPct != nil {
		style.BulletSize = lvl1.BuSzPct.Val / 1000
	}

	// Extract default run properties (font)
	if lvl1.DefRPr != nil {
		defRPr := lvl1.DefRPr
		style.FontSize = defRPr.Size
		style.FontBold = xmlBoolAttr(defRPr.Bold)
		style.FontItalic = xmlBoolAttr(defRPr.Italic)

		if defRPr.Latin != nil {
			style.FontFamily = defRPr.Latin.Typeface
		}
		if defRPr.SolidFill != nil {
			if defRPr.SolidFill.SRGBColor != nil {
				style.FontColor = normalizeColorHex(defRPr.SolidFill.SRGBColor.Val)
			} else if defRPr.SolidFill.SchemeColor != nil {
				style.FontColor = defRPr.SolidFill.SchemeColor.Val
			}
		}
	}
}

// tableStyleIndex provides lazy, cached lookup of table style GUIDs declared in
// a template's ppt/tableStyles.xml.  Parse happens at most once per instance.
type tableStyleIndex struct {
	reader       *Reader
	once         sync.Once
	styles       map[string]string // styleId → styleName
	definitions  map[string]bool   // styleId → has non-empty formatting rules
	headers      map[string]TableStyleHeader
	defaultStyle string // def attribute from tblStyleLst (template's declared default)
}

// newTableStyleIndex creates an index bound to the given template reader.
// No parsing occurs until lookup is called.
func newTableStyleIndex(r *Reader) *tableStyleIndex {
	return &tableStyleIndex{reader: r}
}

func (idx *tableStyleIndex) hasDefinition(id string) bool {
	id = idx.canonicalID(id)
	return idx.definitions[id]
}

// canonicalID preserves the template's spelling while matching GUIDs without
// regard to hex-letter case. Unknown IDs retain their authored spelling.
func (idx *tableStyleIndex) canonicalID(id string) string {
	idx.once.Do(idx.parse)
	if _, ok := idx.styles[id]; ok {
		return id
	}
	for declared := range idx.styles {
		if strings.EqualFold(id, declared) {
			return declared
		}
	}
	return id
}

// TableStyleEntry is an {ID, Name} pair from ppt/tableStyles.xml.
type TableStyleEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// all returns every declared table style as a sorted slice.
// Returns an empty (non-nil) slice when the template has no styles.
func (idx *tableStyleIndex) all() []TableStyleEntry {
	idx.once.Do(idx.parse)
	entries := make([]TableStyleEntry, 0, len(idx.styles))
	for id, name := range idx.styles {
		entries = append(entries, TableStyleEntry{ID: id, Name: name})
	}
	// Sort by name for stable output.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})
	return entries
}

// declaredDefault returns the template's declared default table style GUID
// (the def attribute of <a:tblStyleLst>).  Returns ("", false) if the
// template has no tableStyles.xml, no def attribute, or malformed XML.
func (idx *tableStyleIndex) declaredDefault() (string, bool) {
	idx.once.Do(idx.parse)
	if idx.defaultStyle == "" {
		return "", false
	}
	return idx.defaultStyle, true
}

// parse reads and unmarshals ppt/tableStyles.xml.  Called at most once via
// sync.Once.  Malformed or missing XML results in an empty index and a debug
// log — never a load failure.
func (idx *tableStyleIndex) parse() {
	idx.styles = make(map[string]string)
	idx.definitions = make(map[string]bool)
	idx.headers = make(map[string]TableStyleHeader)

	data, err := idx.reader.ReadFile("ppt/tableStyles.xml")
	if err != nil {
		slog.Debug("tableStyleIndex: tableStyles.xml not found, index will be empty",
			"template", idx.reader.Path(), "error", err)
		return
	}

	var lst tblStyleLstXML
	if err := xml.Unmarshal(data, &lst); err != nil {
		slog.Debug("tableStyleIndex: malformed tableStyles.xml, index will be empty",
			"template", idx.reader.Path(), "error", err)
		return
	}

	idx.defaultStyle = lst.Default

	for _, s := range lst.Styles {
		if s.StyleID != "" {
			idx.styles[s.StyleID] = s.StyleName
			idx.definitions[s.StyleID] = idx.definitions[s.StyleID] || strings.TrimSpace(s.InnerXML) != ""
			idx.headers[s.StyleID] = parseTableStyleHeader(s.InnerXML)
		}
	}
}

// tblStyleLstXML is the root element of ppt/tableStyles.xml.
type tblStyleLstXML struct {
	XMLName xml.Name      `xml:"tblStyleLst"`
	Default string        `xml:"def,attr,omitempty"`
	Styles  []tblStyleXML `xml:"tblStyle"`
}

// tblStyleXML represents a single <a:tblStyle> entry. The body is kept only
// to distinguish a real definition from an empty styleId/styleName stub.
type tblStyleXML struct {
	StyleID   string `xml:"styleId,attr"`
	StyleName string `xml:"styleName,attr"`
	InnerXML  string `xml:",innerxml"`
}
