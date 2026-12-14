package generator

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// allocateMediaRelIDs pre-allocates relationship IDs for media inserts (images, charts, infographics).
// This must be called before writing slides so that the p:pic elements have correct rIds.
// For new slides, relationship IDs start at rId2 (rId1 is reserved for layout).
func (ctx *singlePassContext) allocateMediaRelIDs() {
	for slideNum, mediaRels := range ctx.slideRelUpdates {
		if len(mediaRels) == 0 {
			continue
		}

		// For new slides, we know the layout relationship is rId1
		// so media starts at rId2
		nextRelID := 2

		// Allocate IDs for each media item
		for i := range mediaRels {
			mediaRels[i].relID = fmt.Sprintf("rId%d", nextRelID)
			nextRelID++
		}

		// Update the map with allocated IDs
		ctx.slideRelUpdates[slideNum] = mediaRels
	}
}

// allocateBackgroundRelIDs pre-allocates relationship IDs for slide background images.
// Called after all other rel ID allocations. Computes the next available rId for each
// slide that has a background image by counting already-allocated relationships.
func (ctx *singlePassContext) allocateBackgroundRelIDs() {
	for slideNum, bgMedia := range ctx.slideBgMedia {
		// rId1 = layout
		nextRelID := 2

		// Count regular media rels
		if mediaRels, ok := ctx.slideRelUpdates[slideNum]; ok {
			nextRelID += len(mediaRels)
		}

		// Count native SVG rels (2 per insert: PNG + SVG)
		if nativeSVGs, ok := ctx.nativeSVGInserts[slideNum]; ok {
			nextRelID += len(nativeSVGs) * 2
		}

		bgMedia.relID = fmt.Sprintf("rId%d", nextRelID)
		ctx.slideBgMedia[slideNum] = bgMedia
	}
}

// allocateNativeSVGRelIDs pre-allocates relationship IDs for native SVG inserts.
// This must be called before writing slides so that the p:pic elements have correct rIds.
func (ctx *singlePassContext) allocateNativeSVGRelIDs() {
	for slideNum, nativeSVGs := range ctx.nativeSVGInserts {
		if len(nativeSVGs) == 0 {
			continue
		}

		// Every output slide is a new slide (template example slides are
		// always excluded and new slides reuse their numbers), so its rels
		// are exactly what writeNewSlideRelationships writes: rId1 = layout,
		// then regular media, then these SVG pairs, then background, notes
		// and hyperlinks. Do NOT seed from the template's example-slide rels:
		// the background/notes/hyperlink allocators count only new-slide rels,
		// and diverging here produced duplicate rIds (go-slide-creator-s1uvj.23).
		nextRelID := 2 + len(ctx.slideRelUpdates[slideNum])

		// Allocate IDs for each native SVG insert (PNG first, then SVG)
		for i := range nativeSVGs {
			nativeSVGs[i].pngRelID = fmt.Sprintf("rId%d", nextRelID)
			nextRelID++
			nativeSVGs[i].svgRelID = fmt.Sprintf("rId%d", nextRelID)
			nextRelID++
		}

		// Update the map with allocated IDs
		ctx.nativeSVGInserts[slideNum] = nativeSVGs
	}
}

// insertNativeSVGPics inserts p:pic elements for native SVG inserts into slide XML.
// Placeholder-backed media sits below text; free-floating grid icons stay on top.
// Relationship IDs must already be allocated via allocateNativeSVGRelIDs().
func (ctx *singlePassContext) insertNativeSVGPics(slideNum int, slideData []byte, nativeSVGs []nativeSVGInsert) ([]byte, error) {
	// Find the next shape ID using pre-compiled regex (faster than O(n) string scan)
	maxID := findMaxShapeID(slideData)
	nextShapeID := maxID + 1
	if nextShapeID < 100 {
		nextShapeID = 100 // Start high to avoid conflicts with typical OOXML IDs
	}

	// Generate p:pic elements for each native SVG
	var behindText, overlays []string
	for i := range nativeSVGs {
		svg := &nativeSVGs[i]

		// Skip zero-size SVGs — these result from placeholders with unresolved
		// bounds (e.g., implicit body type not matched in master lookup).
		// Without this guard, PowerPoint renders them as invisible 0x0 elements.
		if svg.extentCX == 0 && svg.extentCY == 0 {
			slog.Warn("skipping zero-size native SVG insert",
				slog.Int("slide", slideNum),
				slog.Int("index", i),
			)
			continue
		}

		svg.shapeID = nextShapeID
		nextShapeID++

		// Generate p:pic XML using the pptx package
		// Relationship IDs were pre-allocated by allocateNativeSVGRelIDs()
		picXML, err := pptx.GeneratePic(pptx.PicOptions{
			ID:             svg.shapeID,
			PNGRelID:       svg.pngRelID,
			SVGRelID:       svg.svgRelID,
			Description:    svg.description,
			OffsetX:        svg.offsetX,
			OffsetY:        svg.offsetY,
			ExtentCX:       svg.extentCX,
			ExtentCY:       svg.extentCY,
			SrcRect:        svg.crop,
			Geometry:       svg.geometry,
			PlaceholderXML: svg.origin.PlaceholderXML,
			Rot:            svg.origin.Rot,
			FlipH:          svg.origin.FlipH,
			FlipV:          svg.origin.FlipV,
			GeometryXML:    svg.origin.GeometryXML,
			LineXML:        svg.origin.LineXML,
			OmitNamespaces: true,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to generate p:pic for SVG: %w", err)
		}

		// Optionally wrap the p:pic in a p:grpSp so PowerPoint treats the
		// SVG (e.g., a shape_grid diagram cell with cell.Group=true) as a
		// single selection target. The wrapping group uses the same
		// slide-space bounds as the picture, so visual placement is unchanged.
		if svg.group {
			groupID := nextShapeID
			nextShapeID++
			grpXML, err := pptx.GenerateGroup(pptx.GroupOptions{
				ID:          groupID,
				Description: svg.description,
				Bounds: pptx.RectEmu{
					X:  svg.offsetX,
					Y:  svg.offsetY,
					CX: svg.extentCX,
					CY: svg.extentCY,
				},
				Children: [][]byte{picXML},
			})
			if err != nil {
				return nil, fmt.Errorf("failed to generate p:grpSp wrapper for SVG: %w", err)
			}
			if svg.behindText {
				behindText = append(behindText, string(grpXML))
			} else {
				overlays = append(overlays, string(grpXML))
			}
			continue
		}
		if svg.behindText {
			behindText = append(behindText, string(picXML))
		} else {
			overlays = append(overlays, string(picXML))
		}
	}

	// Store the updated inserts back (with shape IDs)
	ctx.nativeSVGInserts[slideNum] = nativeSVGs

	if len(behindText) == 0 && len(overlays) == 0 {
		// Preserve malformed-slide validation even when every SVG has zero bounds.
		return pptx.InsertIntoSpTree(slideData, nil, pptx.InsertAtEnd)
	}
	if len(behindText) > 0 {
		var err error
		slideData, err = pptx.InsertIntoSpTree(slideData, []byte(strings.Join(behindText, "\n")), pptx.InsertAtStart)
		if err != nil {
			return nil, err
		}
	}
	if len(overlays) == 0 {
		return slideData, nil
	}
	return pptx.InsertIntoSpTree(slideData, []byte(strings.Join(overlays, "\n")), pptx.InsertAtEnd)
}
