package generator

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A portable id (`body`, `body_2`) names the layout's Nth text slot by its
// position, so on a layout whose first slot is a decorative chip (gbif "Title
// 3": a 0.39in tab drawn beside a picture) the authored line landed in a box
// too narrow to set it and was dropped, as an info note on a deck that
// reported success (go-slide-creator-kyo6b). A block whose portable id
// resolves to such a box is written into the text placeholder that can hold
// it; when no such placeholder exists the text is still not written, and that
// is a warning that blocks ready, predicted by validate at the same path.

var portableBodyID = regexp.MustCompile(`^body(_\d+)?$`)

// NarrowSlot is one text placeholder of a layout, as the routing sees it.
type NarrowSlot struct {
	ID         string
	WidthEMU   int64
	LIns, RIns int64
	Font       string
}

// NarrowBlock is one authored text block: the placeholder id it names and its
// words (nil for a block the routing leaves alone).
type NarrowBlock struct {
	PlaceholderID string
	Words         []string
}

// NarrowRoute is where one block is written.
type NarrowRoute struct {
	// PlaceholderID is the placeholder the block is written into: the
	// authored one unless Rerouted.
	PlaceholderID string
	Rerouted      bool
	// Drop is set when the block still cannot be set in that placeholder.
	Drop *NarrowDrop
}

// NarrowDrop is the fact behind a dropped block.
type NarrowDrop struct {
	PlaceholderID string
	box           textNarrowBox
}

// RouteNarrowBlocks decides, for each block, the slot it is written into. A
// block with a portable id whose slot is too narrow for its words moves to the
// widest slot that holds them: a free slot, or the slot of another portable
// block whose own words fit the narrow one (the two swap). The result is
// the same for generation (placeholder shapes) and validate (layout metadata),
// which build slots and blocks the same way.
func RouteNarrowBlocks(slots []NarrowSlot, blocks []NarrowBlock, floorPt float64) []NarrowRoute {
	bySlot := make(map[string]NarrowSlot, len(slots))
	for _, s := range slots {
		bySlot[s.ID] = s
	}
	assign := make([]string, len(blocks))
	owner := map[string]int{}
	for j, b := range blocks {
		assign[j] = b.PlaceholderID
		if _, taken := owner[b.PlaceholderID]; !taken {
			owner[b.PlaceholderID] = j
		}
	}
	narrow := func(s NarrowSlot, words []string) (textNarrowBox, bool) {
		return narrowTextBox(s.WidthEMU, s.LIns, s.RIns, floorPt, words, s.Font)
	}
	for j, b := range blocks {
		src, ok := bySlot[assign[j]]
		if !ok || !portableBodyID.MatchString(b.PlaceholderID) {
			continue
		}
		if _, isNarrow := narrow(src, b.Words); !isNarrow {
			continue
		}
		best, bestClaim := widestHoldingSlot(slots, src, b, blocks, assign, owner, narrow)
		if best < 0 {
			continue
		}
		if bestClaim >= 0 {
			assign[bestClaim] = src.ID
			owner[src.ID] = bestClaim
		}
		assign[j] = slots[best].ID
		owner[slots[best].ID] = j
	}
	routes := make([]NarrowRoute, len(blocks))
	for j, b := range blocks {
		routes[j] = NarrowRoute{PlaceholderID: assign[j], Rerouted: assign[j] != b.PlaceholderID}
		if s, ok := bySlot[assign[j]]; ok {
			if nb, isNarrow := narrow(s, b.Words); isNarrow {
				routes[j].Drop = &NarrowDrop{PlaceholderID: assign[j], box: nb}
			}
		}
	}
	return routes
}

// widestHoldingSlot picks the slot a narrow block moves to: the widest slot
// that holds the block's words, a free one before a swap. It returns the slot
// index and the index of the block whose slot it claims (-1 for a free slot),
// or best < 0 when no slot qualifies.
func widestHoldingSlot(slots []NarrowSlot, src NarrowSlot, b NarrowBlock, blocks []NarrowBlock, assign []string, owner map[string]int, narrow func(NarrowSlot, []string) (textNarrowBox, bool)) (best, bestClaim int) {
	best, bestClaim = -1, -1
	var bestWidth int64
	for i, c := range slots {
		if c.ID == src.ID {
			continue
		}
		if _, isNarrow := narrow(c, b.Words); isNarrow {
			continue
		}
		claim := -1
		if k, claimed := owner[c.ID]; claimed && assign[k] == c.ID {
			if !portableBodyID.MatchString(blocks[k].PlaceholderID) {
				continue
			}
			if _, isNarrow := narrow(src, blocks[k].Words); isNarrow {
				continue
			}
			claim = k
		}
		// A free slot beats a swap; then the wider one.
		if best < 0 || (claim < 0 && bestClaim >= 0) || ((claim < 0) == (bestClaim < 0) && c.WidthEMU > bestWidth) {
			best, bestClaim, bestWidth = i, claim, c.WidthEMU
		}
	}
	return best, bestClaim
}

// NarrowSlotsOfLayout is the text slots of a layout as validate sees them: the
// body and content placeholders, with the default 0.1in side insets.
func NarrowSlotsOfLayout(layout *types.LayoutMetadata) []NarrowSlot {
	if layout == nil {
		return nil
	}
	var slots []NarrowSlot
	for _, ph := range layout.Placeholders {
		if ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent || ph.Bounds.Width <= 0 {
			continue
		}
		slots = append(slots, NarrowSlot{ID: ph.ID, WidthEMU: ph.Bounds.Width, LIns: 91440, RIns: 91440, Font: ph.FontFamily})
	}
	return slots
}

// narrowSlotsOfShapes is the text slots of a slide as generation sees them: the
// non-title placeholder shapes with a text body that lays text horizontally.
func narrowSlotsOfShapes(shapes []shapeXML, font string) []NarrowSlot {
	var slots []NarrowSlot
	for i := range shapes {
		shape := &shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		name := shape.NonVisualProperties.ConnectionNonVisual.Name
		if ph == nil || name == "" || shape.TextBody == nil || isTitleShape(shape) {
			continue
		}
		switch ph.Type {
		case "", "body", "obj":
		default:
			continue
		}
		bp := shape.TextBody.BodyProperties
		if bp != nil && bp.Vert != "" && bp.Vert != "horz" {
			continue
		}
		w, h := getShapeDimensions(shape)
		if w <= 0 || h <= 0 {
			continue
		}
		slots = append(slots, NarrowSlot{ID: name, WidthEMU: w, LIns: bodyInsetEMU(bp, true), RIns: bodyInsetEMU(bp, false), Font: font})
	}
	return slots
}

// narrowBlocksOf is the routing blocks of a slide's content: the plain-text and
// bullet blocks, nil words for anything else.
func narrowBlocksOf(content []ContentItem) []NarrowBlock {
	blocks := make([]NarrowBlock, len(content))
	for j, item := range content {
		blocks[j].PlaceholderID = item.PlaceholderID
		switch item.Type {
		case ContentImage, ContentDiagram, ContentTable:
		default:
			blocks[j].Words = contentItemWords(item)
		}
	}
	return blocks
}

// routeNarrowContent writes the routing onto a copy of content, with an info
// finding for each block that moved.
func (ctx *singlePassContext) routeNarrowContent(shapes []shapeXML, content []ContentItem, layoutID string, slideIndex int) []ContentItem {
	slots := narrowSlotsOfShapes(shapes, ctx.themeForLayout(layoutID).bodyFont)
	if len(slots) < 2 {
		return content
	}
	floorPt := float64(FramedMinReadableHPt(ctx.viewingMode, tokens.TextRoleBody, ctx.slideFrameScale())) / 100
	routes := RouteNarrowBlocks(slots, narrowBlocksOf(content), floorPt)
	out := append([]ContentItem(nil), content...)
	for j, r := range routes {
		if !r.Rerouted {
			continue
		}
		ctx.emitFitFinding(NarrowRemapFinding(slidepath.ContentField(slideIndex, j, "placeholder_id"), out[j].PlaceholderID, r.PlaceholderID, layoutID))
		out[j].PlaceholderID = r.PlaceholderID
	}
	return out
}

// NarrowRemapFinding is the info finding for a block moved off a box too narrow
// for its text.
func NarrowRemapFinding(path, from, to, layoutID string) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    path,
			Code:    patterns.ErrCodePlaceholderRemapped,
			Message: fmt.Sprintf("placeholder %q of layout %q is too narrow for its text; the text is written into %q, where it fits", from, layoutID, to),
			Fix: &patterns.FixSuggestion{
				Kind:   "remap_placeholder",
				Params: map[string]any{"from": from, "to": to, "cause": narrowBoxCause},
			},
		},
		Action: "info",
	}
}

// NarrowDropFinding is the CONTENT_DROPPED finding for a block whose text no
// placeholder of the layout can set: a warning (action shrink_or_split) that
// blocks ready, the same in validate and generate.
func NarrowDropFinding(path, locator, layoutID string, d NarrowDrop) patterns.FitFinding {
	nb := d.box
	reason := fmt.Sprintf("placeholder %q of layout %q is %.2fin wide (%.0fpt of text width): the word %q needs %.0fpt at the %.0fpt readable minimum, so it would break between letters; the box was left as the layout draws it. Put this text in a wider placeholder of the layout, or choose a layout whose box is wide enough",
		d.PlaceholderID, layoutID, nb.widthIn, nb.usablePt, nb.word, nb.neededPt, nb.floorPt)
	f := patterns.ContentDropped(path, locator, reason)
	f.Fix.Params["cause"] = narrowBoxCause
	f.Fix.Params["placeholder_id"] = d.PlaceholderID
	f.Fix.Params["box_width_in"] = nb.widthIn
	f.Fix.Params["usable_width_pt"] = nb.usablePt
	f.Fix.Params["needed_width_pt"] = nb.neededPt
	f.Action = "shrink_or_split"
	return f
}

// NarrowDropLocator is the locator words of block j (0-based) of a slide.
func NarrowDropLocator(j int, kind string) string {
	return fmt.Sprintf("content block %d (%s)", j+1, strings.TrimSpace(kind))
}
