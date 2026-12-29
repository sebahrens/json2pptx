package generator

import (
	"log/slog"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// =============================================================================
// SWOT Native Shapes — 2x2 Grid of Quadrant Cards
// =============================================================================
//
// Replaces SVG-rendered SWOT diagrams with native OOXML grouped shapes.
// Each quadrant is a square-cornered card on the shared neutral surface with
// a bold accent title and bulleted body items (native_surface_style.go). All
// 4 quadrants are wrapped in a single p:grpSp with identity child transform.
//
// Layout:
//
//   ┌─────────────────┐  gap  ┌─────────────────┐
//   │   Strengths     │       │   Weaknesses     │
//   │                 │       │                  │
//   └─────────────────┘       └─────────────────┘
//          gap                        gap
//   ┌─────────────────┐  gap  ┌─────────────────┐
//   │  Opportunities  │       │   Threats        │
//   │                 │       │                  │
//   └─────────────────┘       └─────────────────┘
//
// Color strategy: neutral cards, one accent (the titles). style.colors
// recolours the quadrants as accent tints, in quadrant order.

// SWOT EMU constants.
const (
	// swotGap is the gap between quadrants in EMU.
	// ~0.08" = 7315 EMU — tight gap for 2x2 grid.
	swotGap int64 = 73152

	// swotHeaderFontSize is the quadrant header font size (hundredths of a point).
	// 1400 = 14pt
	swotHeaderFontSize int = 1400

	// swotBodyFontSize is the bullet text font size (hundredths of a point).
	// 1200 = 12pt
	swotBodyFontSize int = 1200

	// swotRoomyHeaderFontSize and swotRoomyBodyFontSize are the pair a grid
	// takes when every quadrant holds its text at them without shrinking
	// (go-slide-creator-2ul0b).
	swotRoomyHeaderFontSize = 1600
	swotRoomyBodyFontSize   = 1400

	// swotGrowMaxBodyFontSize and swotGrowMinBodyFontSize bound the bullet
	// sizes a grid with room is stepped up through.
	swotGrowMaxBodyFontSize = 1600
	swotGrowMinBodyFontSize = 1300

	// swotHeaderHeightRatio is the fraction of quadrant height used for the header area.
	swotHeaderHeightRatio = 0.18

	// swotBodyInset is the text inset for body text (EMU).
	swotBodyInset = pptx.ShapeTextInsetEMU // uniform 0.5 cm shape text margin
)

// swotQuadrantColors defines the accent scheme color for each SWOT quadrant.
// Order: Strengths, Weaknesses, Opportunities, Threats.
var swotQuadrantColors = [4]struct {
	label string
}{
	{"Strengths"}, {"Weaknesses"}, {"Opportunities"}, {"Threats"},
}

// swotDefaultTint is the template-independent default quadrant: the shared
// neutral card with an accent title (native_surface_style.go). The polarity is
// already carried by the four labels and the fixed grid, so no second hue is
// needed (go-slide-creator-amtkg); swotPolarityColors gives the two-tone look.
func swotDefaultTint(int) taxonomyTint { return nativeSurface{}.cardTint(swotHeaderFontSize) }

// swotTonalTints are the default quadrants resolved against a template: tone
// carries the two readings of the grid (go-slide-creator-w107j). The helpful
// column (Strengths, Opportunities) takes the accent's tint and the harmful
// column (Weaknesses, Threats) the neutral surface; the internal row is the
// deeper step of each, the external row the paler one. One accent, no
// second hue, and four tiles that are not interchangeable.
func swotTonalTints(surface nativeSurface) func(int) taxonomyTint {
	tones := [4]nativeTone{
		surface.content(patterns.TonalLighterContent), // Strengths: internal, helpful
		surface.neutral(patterns.NeutralTint8),        // Weaknesses: internal, harmful
		surface.content(patterns.TonalLighterPale),    // Opportunities: external, helpful
		surface.neutral(patterns.NeutralTint4),        // Threats: external, harmful
	}
	return func(i int) taxonomyTint { return tonalTint(tones[i%len(tones)]) }
}

// swotPolarityColors is the style.colors value that restores the two-accent
// polarity tints: Strengths / Opportunities in accent1, Weaknesses / Threats
// in accent2.
var swotPolarityColors = []string{"accent1", "accent2"}

// isSWOTDiagram returns true if the diagram spec is a swot diagram type.
func isSWOTDiagram(spec *types.DiagramSpec) bool {
	return spec.Type == "swot"
}

// swotPanels parses the four quadrants into panel data. SWOT data format:
// {"strengths": [...], "weaknesses": [...], "opportunities": [...], "threats": [...]}
func swotPanels(spec *types.DiagramSpec) []nativePanelData {
	quadrantKeys := [4]string{"strengths", "weaknesses", "opportunities", "threats"}
	panels := make([]nativePanelData, 0, len(quadrantKeys))
	for i, key := range quadrantKeys {
		items := parseSWOTStringList(spec.Data[key])
		body := ""
		if len(items) > 0 {
			// Convert items to bullet format ("- " prefix per line)
			bulletLines := make([]string, len(items))
			for j, item := range items {
				bulletLines[j] = "- " + item
			}
			body = strings.Join(bulletLines, "\n")
		}
		panels = append(panels, nativePanelData{
			title: swotQuadrantColors[i].label,
			body:  body,
		})
	}
	return panels
}

// generateSWOTGroupXML produces the complete <p:grpSp> XML for a 2x2 SWOT grid.
// tints are the resolved per-quadrant fills (see taxonomy_palette.go).
// Each quadrant is a card in its tint with a bold header and a bulleted body.
func generateSWOTGroupXML(panels []nativePanelData, bounds types.BoundingBox, shapeIDBase uint32, tints []taxonomyTint, fontName string) string {
	if len(panels) != 4 {
		slog.Warn("generateSWOTGroupXML: expected 4 panels", "got", len(panels))
		return ""
	}

	// The even grid stands unless the writer had to shrink a quadrant of it;
	// then the first split it writes whole replaces it. When none does, the
	// even grid stays and the readability checks report it.
	if out, ok := swotGrownXML(panels, bounds, shapeIDBase, tints, fontName); ok {
		return out
	}
	even := swotGroupXML(panels, bounds, shapeIDBase, tints, swotEvenGrid(panels, bounds))
	if !strings.Contains(even, "fontScale=") {
		return even
	}
	for _, try := range swotFitTries() {
		grid, ok := swotSplitGrid(panels, bounds, fontName, try)
		if !ok {
			continue
		}
		if out := swotGroupXML(panels, bounds, shapeIDBase, tints, grid); !strings.Contains(out, "fontScale=") {
			return out
		}
	}
	return even
}

// swotGrownXML is the grid at the largest whole bullet size, up to
// swotGrowMaxBodyFontSize, that all four quadrants hold without a shrink: the
// quadrants share one size, and a roomy card is not left half empty under
// small text (go-slide-creator-gt2fd). At each size the even 2x2 is preferred
// to rows sized by need, and the normal spacing to the compact one. It reports
// false when not even swotGrowMinBodyFontSize fits.
func swotGrownXML(panels []nativePanelData, bounds types.BoundingBox, shapeIDBase uint32, tints []taxonomyTint, fontName string) (string, bool) {
	for body := swotGrowMaxBodyFontSize; body >= swotGrowMinBodyFontSize; body -= 100 {
		for _, compact := range []bool{false, true} {
			try := swotFitTry{share: 50, compact: compact, header: max(swotRoomyHeaderFontSize, body+200), body: body}
			grid, ok := swotSplitGrid(panels, bounds, fontName, try)
			if !ok {
				continue
			}
			even := grid
			half := (bounds.Height - swotGap) / 2
			head := max(grid.headerCY[0], grid.headerCY[1])
			even.rowH, even.headerCY = [2]int64{half, half}, [2]int64{head, head}
			grids := []swotGrid{grid}
			if swotRowsHold(panels, even, fontName) {
				grids = []swotGrid{even, grid}
			}
			// The writer has the last word on whether a body shrinks.
			for _, g := range grids {
				if out := swotGroupXML(panels, bounds, shapeIDBase, tints, g); !strings.Contains(out, "fontScale=") {
					return out, true
				}
			}
		}
	}
	return "", false
}

// swotRowsHold reports whether every quadrant body fits under its header in
// the grid's rows.
func swotRowsHold(panels []nativePanelData, g swotGrid, fontName string) bool {
	for i, p := range panels {
		room := g.rowH[i/2] - g.headerCY[i/2]
		need := swotBodyNeedEMU(p.body, g.colW[i%2], 4*g.rowH[i/2], g.bodySize, fontName, g.compact)
		if g.compact && g.grown {
			need += int64(strings.Count(p.body, "\n")) * swotGrownGapHPt / 100 * int64(types.EMUPerPoint)
		}
		if need > room {
			return false
		}
	}
	return true
}

// swotGroupXML writes the group for one grid geometry.
func swotGroupXML(panels []nativePanelData, bounds types.BoundingBox, shapeIDBase uint32, tints []taxonomyTint, grid swotGrid) string {
	headerSize, bodySize := grid.headerSize, grid.bodySize

	var children [][]byte
	for i, panel := range panels {
		col, row := i%2, i/2
		pos := struct{ x, y int64 }{bounds.X + int64(col)*(grid.colW[0]+swotGap), bounds.Y + int64(row)*(grid.rowH[0]+swotGap)}
		quadW, headerCY := grid.colW[col], grid.headerCY[row]
		bodyCY := grid.rowH[row] - headerCY
		qc := swotDefaultTint(i)
		if i < len(tints) {
			qc = tints[i]
		}
		headerID := shapeIDBase + uint32(i*2) + 1
		bodyID := shapeIDBase + uint32(i*2) + 2

		// Header shape: the card fill under a bold left-aligned title
		headerXML := generateSWOTHeaderXML(
			panel.title, pos.x, pos.y, quadW, headerCY,
			headerID, qc, headerSize,
		)
		children = append(children, []byte(headerXML))

		// Body shape: the same fill, top-aligned bulleted text
		bodyXML := generateSWOTBodyXML(
			panel.body, pos.x, pos.y+headerCY, quadW, bodyCY,
			bodyID, qc, bodySize, grid.compact, grid.grown,
		)
		children = append(children, []byte(bodyXML))
	}

	groupBounds := pptx.RectEmu{X: bounds.X, Y: bounds.Y, CX: bounds.Width, CY: bounds.Height}
	return nativeGroupXML("generateSWOTGroupXML failed", pptx.GroupOptions{
		ID:       shapeIDBase,
		Name:     "SWOT Analysis",
		Bounds:   groupBounds,
		Children: children,
	})
}

// swotGrid is the geometry of the 2x2: column widths, row heights and the
// header band of each row, with the type pair they are set in.
type swotGrid struct {
	colW, rowH, headerCY [2]int64
	headerSize, bodySize int
	compact              bool // the bodies give up their spacing
	grown                bool // compact bodies keep a thin gap between bullets
}

// swotColumnShares are the left column's share of the width tried, in order,
// when an even 2x2 cannot hold its text.
var swotColumnShares = [...]int64{50, 55, 45, 60, 40, 65, 35}

// swotEvenGrid splits bounds into four even quadrants.
func swotEvenGrid(panels []nativePanelData, bounds types.BoundingBox) swotGrid {
	quadW := (bounds.Width - swotGap) / 2
	quadH := (bounds.Height - swotGap) / 2
	g := swotGrid{colW: [2]int64{quadW, quadW}, rowH: [2]int64{quadH, quadH}}
	g.headerSize, g.bodySize = swotTypeSizes(panels, quadW, quadH)
	header := swotHeaderHeight(panels, quadW, quadH, g.headerSize)
	g.headerCY = [2]int64{header, header}
	return g
}

// swotSplitGrid sizes the columns by try and the rows by what their text
// needs in them, so a short or narrow page keeps every quadrant at its written
// size (go-slide-creator-wuls3). It reports false when the rows do not fit.
func swotSplitGrid(panels []nativePanelData, bounds types.BoundingBox, fontName string, try swotFitTry) (swotGrid, bool) {
	limit := 4 * bounds.Height
	headerSize, bodySize := swotHeaderFontSize, swotBodyFontSize
	if try.body > 0 {
		headerSize, bodySize = try.header, try.body
	}
	colW := [2]int64{(bounds.Width - swotGap) * try.share / 100, 0}
	colW[1] = bounds.Width - swotGap - colW[0]
	var head, need [2]int64
	for i, p := range panels {
		probe := swotHeaderTextAt(p.title, taxonomyTint{}, headerSize)
		probe.AutoFit = "normAutofit"
		h := nativeTextNeedEMU(probe, colW[i%2], limit)
		if try.body > 0 {
			// A grown title keeps its card's margins: the plain need is the
			// height at which the writer has already given them up, which
			// sets the larger title against the edge of its card.
			line := int64(headerSize) * 12 / 10 * int64(types.EMUPerPoint) / 100
			h = max(h, probe.Insets[1]+line+probe.Insets[3])
		}
		head[i/2] = max(head[i/2], h)
	}
	for i, p := range panels {
		body := swotBodyNeedEMU(p.body, colW[i%2], limit, bodySize, fontName, try.compact)
		if try.compact && try.body > 0 {
			body += int64(strings.Count(p.body, "\n")) * swotGrownGapHPt / 100 * int64(types.EMUPerPoint)
		}
		need[i/2] = max(need[i/2], head[i/2]+body)
	}
	spare := bounds.Height - swotGap - need[0] - need[1]
	if spare < 0 {
		return swotGrid{}, false
	}
	return swotGrid{
		grown:      try.body > 0,
		colW:       colW,
		rowH:       [2]int64{need[0] + spare/2, bounds.Height - swotGap - need[0] - spare/2},
		headerCY:   head,
		headerSize: headerSize,
		bodySize:   bodySize,
		compact:    try.compact,
	}, true
}

// swotFitTry is one way of splitting a grid an even 2x2 cannot hold.
type swotFitTry struct {
	share   int64
	compact bool
	// header and body are the type pair; zero is the 14/12pt pair.
	header, body int
}

// swotFitTries are every column share at the normal spacing, then every share
// with compact bodies.
func swotFitTries() []swotFitTry {
	var out []swotFitTry
	for _, compact := range []bool{false, true} {
		for _, share := range swotColumnShares {
			out = append(out, swotFitTry{share: share, compact: compact})
		}
	}
	return out
}

// swotCompactInset is a compact body's bottom margin.
const swotCompactInset = 3 * int64(types.EMUPerPoint)

// swotCompact takes the air out of a body: no space between bullets and a
// thin bottom margin. The text keeps its size.
func swotCompact(tb *pptx.TextBody) {
	tb.Insets[3] = min(tb.Insets[3], swotCompactInset)
	for i := range tb.Paragraphs {
		tb.Paragraphs[i].SpaceAfter = 0
	}
}

// swotGrownGapHPt is the space between the bullets of a grown compact body:
// larger text with none reads as one block.
const swotGrownGapHPt = 300

func swotThinGaps(tb *pptx.TextBody) {
	for i := range tb.Paragraphs {
		tb.Paragraphs[i].SpaceAfter = swotGrownGapHPt
	}
}

// swotBodyNeedEMU is the height a quadrant body needs, measured in the
// template's face: a wider one (Arial for Calibri) wraps an item the default
// measure holds on one line.
func swotBodyNeedEMU(body string, width, limit int64, size int, fontName string, compact bool) int64 {
	tb := swotBodyTextAt(body, "", size)
	if compact {
		swotCompact(&tb)
	}
	tb.ThemeFonts = pptx.ThemeFonts{Major: fontName, Minor: fontName}
	return nativeTextNeedEMU(tb, width, limit)
}

// generateSWOTHeaderXML produces the header shape of a SWOT quadrant.
func generateSWOTHeaderXML(title string, x, y, cx, cy int64, shapeID uint32, tint taxonomyTint, fontSize int) string {
	text := swotHeaderTextAt(title, tint, fontSize)
	return nativeShapeXML("generateSWOTHeaderXML failed", pptx.ShapeOptions{
		ID:       shapeID,
		Name:     "SWOT " + title,
		Bounds:   pptx.RectEmu{X: x, Y: y, CX: cx, CY: cy},
		Geometry: nativeSurfaceGeometry,
		Fill:     tint.fill(),
		Line:     pptx.Line{Width: panelBorderWidth, Fill: pptx.NoFill()},
		Text:     &text,
	})
}

// swotHeaderText is a quadrant header's text body: the uniform margin on its
// visible edges and the seam inset against its own body below.
func swotHeaderText(title string, tint taxonomyTint) pptx.TextBody {
	return swotHeaderTextAt(title, tint, swotHeaderFontSize)
}

func swotHeaderTextAt(title string, tint taxonomyTint, fontSize int) pptx.TextBody {
	return nativeHeaderText(title, fontSize, nativeCardHeaderInsets(), tint)
}

// swotTypeSizes is the header and body size of a grid of quadW x quadH
// quadrants: the roomy pair when every quadrant holds it, else the 14/12pt
// pair.
func swotTypeSizes(panels []nativePanelData, quadW, quadH int64) (header, body int) {
	headerCY := swotHeaderHeight(panels, quadW, quadH, swotRoomyHeaderFontSize)
	for _, p := range panels {
		if nativeTextNeedEMU(swotBodyTextAt(p.body, "", swotRoomyBodyFontSize), quadW, 4*quadH) > quadH-headerCY {
			return swotHeaderFontSize, swotBodyFontSize
		}
	}
	return swotRoomyHeaderFontSize, swotRoomyBodyFontSize
}

// swotBodyText is a quadrant body's text body, shared by the writer and the
// fit measurement (swotGridHeight).
func swotBodyText(body, schemeColor string) pptx.TextBody {
	return swotBodyTextAt(body, schemeColor, swotBodyFontSize)
}

func swotBodyTextAt(body, schemeColor string, fontSize int) pptx.TextBody {
	paras := panelBulletsParagraphs(body, fontSize)

	// Bullets take the text ink on a theme-linked tint: an accent bullet on a
	// tint of the same accent is the faintest mark in the quadrant. An
	// authored hex keeps its own text colour (diagramPanelBodyColors).
	bulletColor := pptx.SchemeFill("dk1")
	if !pptx.IsSchemeColor(schemeColor) && schemeColor != "" {
		bulletColor = pptx.ResolveColorString(schemeColor)
	}

	// Override bullet color in parsed paragraphs
	for i := range paras {
		if paras[i].Bullet != nil {
			paras[i].Bullet.Color = bulletColor
		}
	}
	diagramPanelBodyColors(paras, schemeColor)
	return pptx.TextBody{
		Wrap:       "square",
		Anchor:     "t",
		Insets:     nativeCardBodyInsets(),
		AutoFit:    "normAutofit",
		Paragraphs: paras,
	}
}

// swotHeaderHeight is the header band every quadrant shares: the default
// ratio of the quadrant, or the tallest measured title when that needs more.
// The title is measured as a normAutofit body so the need is the height at
// which it would not shrink; the header itself is written noAutofit.
func swotHeaderHeight(panels []nativePanelData, quadW, quadH int64, fontSize int) int64 {
	headerCY := int64(float64(quadH) * swotHeaderHeightRatio)
	for _, p := range panels {
		probe := swotHeaderTextAt(p.title, taxonomyTint{}, fontSize)
		probe.AutoFit = "normAutofit"
		headerCY = max(headerCY, nativeTextNeedEMU(probe, quadW, quadH))
	}
	// Never more than half the quadrant: a body squeezed to nothing stores no
	// shrink for the readability check to see (go-slide-creator-w107j).
	return min(headerCY, quadH/2)
}

// swotGridHeight is the 2x2 grid height at which no quadrant body shrinks,
// measured with the writer's own text bodies (see fitNativeFramework).
func swotGridHeight(panels []nativePanelData, bounds types.BoundingBox) nativeFrameworkHeight {
	quadW := (bounds.Width - swotGap) / 2
	if quadW <= 2*swotBodyInset || len(panels) == 0 {
		return nativeFrameworkHeight{}
	}
	limit := 4 * bounds.Height
	var header, body, ink int64
	for _, p := range panels {
		probe := swotHeaderText(p.title, taxonomyTint{})
		probe.AutoFit = "normAutofit"
		h := nativeTextNeedEMU(probe, quadW, limit)
		b := max(nativeTextNeedEMU(swotBodyText(p.body, ""), quadW, limit),
			2*panelLineHeightEMU(swotBodyFontSize)+nativeCardSeamInsetEMU+swotBodyInset)
		header, body = max(header, h), max(body, b)
		ink += max(0, h-swotBodyInset-nativeCardSeamInsetEMU) + max(0, b-swotBodyInset-nativeCardSeamInsetEMU)
	}
	quadNeed := max(header+body, int64(float64(body)/(1-swotHeaderHeightRatio)))
	rows := int64((len(panels) + 1) / 2)
	return nativeFrameworkHeight{box: rows*quadNeed + (rows-1)*swotGap, ink: ink / 2}
}

// generateSWOTBodyXML produces the body shape of a SWOT quadrant.
func generateSWOTBodyXML(body string, x, y, cx, cy int64, shapeID uint32, tint taxonomyTint, fontSize int, compact, grown bool) string {
	text := swotBodyTextAt(body, tint.scheme, fontSize)
	if compact {
		swotCompact(&text)
		if grown {
			swotThinGaps(&text)
		}
	}
	return nativeShapeXML("generateSWOTBodyXML failed", pptx.ShapeOptions{
		ID:       shapeID,
		Name:     "SWOT Body",
		Bounds:   pptx.RectEmu{X: x, Y: y, CX: cx, CY: cy},
		Geometry: nativeSurfaceGeometry,
		Fill:     tint.fill(),
		Line:     pptx.Line{Width: panelBorderWidth, Fill: pptx.NoFill()},
		Text:     &text,
	})
}

// parseSWOTStringList parses a value as a list of strings.
// Handles both []any (from JSON unmarshal) and []string.
func parseSWOTStringList(v any) []string {
	if v == nil {
		return nil
	}
	switch items := v.(type) {
	case []any:
		result := make([]string, 0, len(items))
		for _, item := range items {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	case []string:
		return items
	default:
		return nil
	}
}
