// Package shapegrid provides layout resolution for grids of preset geometry shapes.
// It converts a declarative grid specification (rows, columns, spans, gaps) into
// resolved cells with absolute EMU coordinates, ready for XML generation.
package shapegrid

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// CellKind identifies the type of content in a grid cell.
type CellKind string

const (
	CellKindShape     CellKind = "shape"
	CellKindTable     CellKind = "table"
	CellKindIcon      CellKind = "icon"
	CellKindImage     CellKind = "image"
	CellKindDiagram   CellKind = "diagram"
	CellKindComposite CellKind = "composite"
	// CellKindSubGrid is a transparent placeholder cell that reserves bounds
	// for a recursively rendered sub-grid or expanded nested pattern. The
	// renderer emits no XML for these cells; the caller is expected to render
	// the nested content using the resolved cell bounds.
	CellKindSubGrid CellKind = "subgrid"
)

// FitMode controls how a shape is scaled within its grid cell bounds.
type FitMode string

const (
	// FitStretch fills the entire cell (default behavior).
	FitStretch FitMode = ""
	// FitContain scales the shape to fit within the cell while preserving
	// a 1:1 aspect ratio, using the smaller dimension. Centered in cell.
	FitContain FitMode = "contain"
	// FitWidth matches the cell width; height equals width. Centered vertically.
	FitWidth FitMode = "fit-width"
	// FitHeight matches the cell height; width equals height. Centered horizontally.
	FitHeight FitMode = "fit-height"
)

// VerticalAlign controls how a grid whose rows do not fill its bounds is
// placed vertically inside them.
type VerticalAlign string

const (
	// VAlignStretch (default) re-scales the rows to fill the bounds — the
	// legacy behavior: a grid always spans its full height.
	VAlignStretch VerticalAlign = ""
	// VAlignTop keeps resolved row heights and anchors the block at the top.
	VAlignTop VerticalAlign = "top"
	// VAlignCenter keeps resolved row heights and centres the block.
	VAlignCenter VerticalAlign = "center"
	// VAlignBottom keeps resolved row heights and anchors the block at the bottom.
	VAlignBottom VerticalAlign = "bottom"
	// VAlignAuto keeps resolved row heights and hangs the block from the
	// template's body line (Grid.AnchorY, see AnchoredAuto) when one is known;
	// without one it top-anchors a block filling less than AutoCenterMinFill
	// of the bounds and centres a fuller one (go-slide-creator-e17xy): a card
	// row sits under the title like native body text instead of floating
	// mid-slide.
	VAlignAuto VerticalAlign = "auto"
)

// AutoCenterMinFill is the share of the available height a content-sized
// block must exceed (by more than a point) before VAlignAuto centres it rather
// than top-anchoring it; a pattern capped at exactly 60% hangs from the top.
const AutoCenterMinFill = 0.6

// ResolveAuto returns the concrete alignment VAlignAuto takes for a block of
// usedEMU inside availEMU; other alignments are returned unchanged.
func (a VerticalAlign) ResolveAuto(usedEMU, availEMU int64) VerticalAlign {
	if a != VAlignAuto {
		return a
	}
	if availEMU > 0 && float64(usedEMU) > AutoCenterMinFill*float64(availEMU)+types.EMUPerPoint {
		return VAlignCenter
	}
	return VAlignTop
}

// AnchoredAuto resolves VAlignAuto to VAlignTop when the template's body
// line is known (anchorY > 0): every content-sized block then hangs from the
// line native body text starts on, whatever its fill, so pattern and native
// slides share one content top (go-slide-creator-e17xy). Without a body line
// auto keeps its fill rule (ResolveAuto); other alignments are unchanged.
func (a VerticalAlign) AnchoredAuto(anchorY int64) VerticalAlign {
	if a == VAlignAuto && anchorY > 0 {
		return VAlignTop
	}
	return a
}

// ParseVerticalAlign maps the DTO string to a VerticalAlign. "" and
// "stretch" map to VAlignStretch; ok is false for unknown values.
func ParseVerticalAlign(s string) (VerticalAlign, bool) {
	switch s {
	case "", "stretch":
		return VAlignStretch, true
	case "top":
		return VAlignTop, true
	case "center", "middle", "ctr":
		return VAlignCenter, true
	case "bottom":
		return VAlignBottom, true
	case "auto":
		return VAlignAuto, true
	}
	return VAlignStretch, false
}

// Grid is the domain representation of a shape grid layout.
type Grid struct {
	ColRule json.RawMessage
	// SideRuleFill, when set, is the fill of the side rules (RowRuleSides) in
	// place of tx2.
	SideRuleFill json.RawMessage
	Bounds       pptx.RectEmu // Absolute bounds in EMU (authoritative — never shrunk)
	// TypeScale grows sparse cell text after bounds are resolved. Empty and
	// "compact" preserve authored sizes; "comfortable" and "presentation"
	// use progressively larger fill targets and role-specific caps.
	TypeScale string
	// BodyPt is the template's own body size in points (ContentZone.BodyPt);
	// 0 when unknown. The growth ceilings of TypeScale are derived from it
	// (typeScalePolicy).
	BodyPt  float64
	Columns []float64 // Column width percentages (sum to 100)
	Rows    []Row     // Row definitions
	ColGap  float64   // Column gap in points (1pt = 12700 EMU)
	RowGap  float64   // Row gap in points (1pt = 12700 EMU)
	// VAlign controls placement when the resolved rows (fixed heights, auto
	// heights, and flex rows capped by MaxHeight) sum to less than the
	// bounds. VAlignStretch (default) re-scales rows to fill; the other
	// values keep the content-sized block and place it top/center/bottom.
	VAlign VerticalAlign
	// GrowFill (0 = off) stops the rows' grow slack once the row block, row
	// gaps included, fills this fraction of the bounds.
	GrowFill float64
	// AnchorY is the preferred absolute Y (EMU) of a top-anchored
	// content-sized block — the template's body placeholder top
	// (ContentZone.BodyTop). The block moves down to it only as far as its
	// slack allows; 0 means the bounds top.
	AnchorY int64
	// Compose marks the grid as a slide's own content block. With VAlign
	// "auto", a content-sized block that needs clearly less than the bounds
	// is then composed instead of hung from the top: one type step up, then
	// the optical centre (compose.go). Nested sub-grids and grids resolved
	// for capacity estimates leave it unset.
	Compose bool
	// ComposeGrow lets the composition policy grow a sparse block that is one
	// content-sized row into the free height: the row gets taller (compose.go
	// grownLoneRow) while its shapes keep the height their content needs,
	// centred in it. Callers set it for a slide's own KPI strip, whose
	// dividers then span the taller band (go-slide-creator-i7yju).
	ComposeGrow bool
	// ComposeBand lets the composition policy grow the rows of a sparse block
	// until less than a third of the area is left under it (compose.go
	// bandScaled), at most composeBandMaxScale times their height. Callers
	// set it for a slide's own single-band flow (go-slide-creator-kgfs1).
	ComposeBand bool
	// ComposeBandSquare lets a band-scaled grid's text boxes grow until the
	// narrowest is a 4:5 portrait card (composeBandCardAspect) instead of
	// stopping at composeBandMaxScale: a step box that holds a sentence
	// reads as a card up to there, and as a slab past it.
	ComposeBandSquare bool
	// ComposeZoom lets the composition policy scale a sparse block as a
	// whole towards composeZoomFill of the area (compose.go zoomScaled): rows
	// at most composeBandMaxScale times as tall, type up to two steps of the
	// zoom ladder while it fits. Callers set it for a slide's own full-slide
	// pattern exhibit (go-slide-creator-cyyiy); a compose segment, a nested
	// cell and a supporting band keep their content size.
	ComposeZoom bool
	// ComposeZoomTight has the zoom take its type step and only the row height
	// that type needs: a row of top-anchored text grown for air alone leaves
	// its lower half empty (go-slide-creator-kfmgb).
	ComposeZoomTight bool
	// DefaultGapPt is the column / row gap (points) used when ColGap / RowGap
	// are unset: the template grid's gutter_pt (ContentZone.GutterPt), else
	// the built-in 8pt (go-slide-creator-5ms8c).
	DefaultGapPt float64
	// TextLeft is the absolute X (EMU) where the slide title's text starts
	// (ContentZone.TextLeft). Unfilled left-aligned text in the first column
	// is inset to start there; 0 leaves insets alone (go-slide-creator-svrpx).
	TextLeft int64

	// MeasurePeers makes Resolve record each text cell's peer key and growth
	// on its ResolvedCell, for NewPeerScope. Peers is the scope sibling grids
	// of one parent agreed on in such a measuring pass: a cell grows no
	// further than its peer group across those grids did (peer_growth.go).
	MeasurePeers bool
	Peers        *PeerScope
	// KeepTextSizes leaves authored cell font sizes as written. By default
	// sized text settles onto the type scale (tokens.SnapTextHPt); callers
	// set this only for a design_mode "free" deck's own grids.
	KeepTextSizes bool

	// CanvasScale is the slide's size relative to the standard 13.33 x 7.5in
	// slide a pattern's point sizes are designed on (CanvasScaleFor). Above 1,
	// Resolve grows the grid's point-valued heights, gaps and text sizes by
	// it when the text still fits (canvas.go); 0 and 1 leave the grid as
	// designed. Callers set it on grids a named pattern expanded: an authored
	// grid's points are the author's.
	CanvasScale float64
	// FrameScale, when not 0 or 1, resolves the grid in the reference frame
	// (frame.go): Bounds and the template anchors are the slide's, in slide
	// EMU and points, while Rows, gaps and sizes are in reference points. It
	// replaces CanvasScale for a slide outside the reference size's tolerance.
	FrameScale float64
	// canvasText is the text scale resolveGrid writes and canvasKeep the
	// design sizes it leaves alone: set by resolveCanvas on the scaled copy
	// it resolves.
	canvasText float64
	canvasKeep map[float64]bool

	// Links are explicit connectors between two cells addressed by their
	// (row, grid column) origin, for flows that cross rows (a swimlane
	// hand-off from one lane to the next). Row connectors only chain cells
	// that share a row.
	Links []Link

	// FitPolicy says how much of the FitTree pass may touch this grid (zero:
	// unset, FitFull for a slide-block grid). FitTree switches the pass on for
	// the slide block this grid roots; it defaults off. Neither is JSON-visible.
	FitPolicy FitPolicy `json:"-"`
	FitTree   bool      `json:"-"`
	// TakeawayBelow is true when a takeaway band sits below the content zone the
	// grid was resolved in: a block the pass does not fit stays top-aligned
	// rather than optically centred (FitParams.TakeawayBelow).
	TakeawayBelow bool `json:"-"`
	// FitZone is the slide's free vertical zone (the content area, less the
	// title and any takeaway band) when Bounds is a content-sized box inside
	// it, as a pattern's own height-capped box is. FitTree fits to this zone,
	// not to the box, so the block can grow into the free room and be placed
	// in it; the zero value means the box is the zone (FitFrame).
	FitZone pptx.RectEmu `json:"-"`
	// fitKeep is the set of off-scale sizes the FitTree pass wrote (24pt) that
	// snapShapeTextToScale must leave as written; set on the copies the pass
	// resolves.
	fitKeep map[float64]bool
}

// Link is an explicit connector from one cell to another. Cells are
// addressed by the row and grid column they start in (the resolved cell's
// RowIdx/ColIdx). Same-column links run bottom edge to top edge; any other
// link runs side edge to side edge and becomes an elbow when the endpoints
// sit at different heights, so it turns in the column gutter instead of
// cutting through neighbouring cells.
type Link struct {
	FromRow, FromCol int
	ToRow, ToCol     int
	Spec             *ConnectorSpec
}

// Row is a single row in the grid.
//
// Height allocation uses CSS-flex-like semantics:
//   - Height > 0: fixed percentage of grid height (allocated first)
//   - AutoHeight: estimate preferred height from text content (allocated second)
//   - Flex > 0: proportional share of remaining space (default Flex=1 for unspecified rows)
//
// MinHeight and MaxHeight (in points) constrain the resolved height.
type Row struct {
	Height     float64 // Percentage of grid height (0 = flex item)
	AutoHeight bool    // When true, estimate height from text content
	Flex       float64 // Flex-grow factor for remaining space distribution (default 1 when Height==0 && !AutoHeight)
	MinHeight  float64 // Minimum row height in points (0 = no minimum)
	MaxHeight  float64 // Maximum row height in points (0 = no maximum)
	// Grow is the row's share of the height left over once every row has its
	// natural size (0 = the row takes no slack). GrowMax caps the row's height
	// after growing, in points (0 = no cap). See distributeGrow.
	Grow    float64
	GrowMax float64
	// ScaleCap, in points, stops scaledGrid growing the row's MinHeight and
	// MaxHeight past it (0 = no cap): the fit pass holds a row of chevrons to
	// the aspect it was designed at while the rows around it grow.
	ScaleCap  float64
	Cells     []Cell         // Cells in this row
	Connector *ConnectorSpec // Optional connector between adjacent cells in this row
	// Rule draws a full-width hairline (RowRulePt, dk1 at 30%) in the middle
	// of the gap "above" or "below" the row, or "both"; RowRuleSides instead
	// draws solid vertical rules (SideRulePt, tx2) left and right of every
	// column of the row. It takes no height: rows keep their place and their index.
	Rule string
	// Band, when set, is the fill (a colour string or a {color, ...} object)
	// of a rectangle as wide as the grid and as tall as the row, drawn behind
	// the row's cells and behind every connector. It takes no height and no
	// cell: rows and cells keep their place and their index.
	Band json.RawMessage
}

// RowRulePt is the thickness of a row rule.
const RowRulePt = 0.75

// SideRulePt is the thickness of a side rule (RowRuleSides).
const SideRulePt = 1.5

// RowRuleSides is the Row.Rule that frames the row's columns with vertical
// rules (the panel row under a row of chevrons).
const RowRuleSides = "sides"

// ConnectorSpec defines connectors drawn between adjacent cells in a row.
type ConnectorSpec struct {
	Style string  // "arrow" (with tail arrowhead), "line" (no arrowheads). Default: "line"
	Color string  // Hex color (e.g., "FF0000") or scheme ref (e.g., "accent1"). Default: "000000"
	Width float64 // Line width in points. Default: 1.0
	Dash  string  // Dash style: "solid", "dash", "dot", "lgDash", "dashDot". Default: "solid"
	// Head is the arrowhead size of the "arrow" style: "sm", "med" (default)
	// or "lg". A renderer draws it about 2x / 3x / 5x the line width long and
	// wide.
	Head string
}

// Cell is a single cell in the grid.
// Only one of Shape, TableSpec, Icon, Image, DiagramSpec, or Composite should be
// set per cell. Composite is the sole exception: it bundles a native text shape
// and an embedded sub-diagram inside the same cell rectangle.
//
// Placeholder, when true, marks the cell as a bounds-only reservation for a
// caller-managed sub-grid: Resolve allocates the cell rectangle and emits a
// ResolvedCell with Kind=CellKindSubGrid, but no rendering happens at this
// layer. The caller (cmd/json2pptx) uses the resolved bounds to recursively
// render a nested grid in place.
type Cell struct {
	ColSpan   int     // Number of columns to span (default 1)
	RowSpan   int     // Number of rows to span (default 1)
	MaxHeight float64 // Maximum rendered height in points, centered in the row (0 = row height)
	// BleedLeft extends the cell's rendered shape this many points past its
	// left edge, over the column gap and into the previous cell's rectangle,
	// so a chevron's tail tucks under the point before it. The cell rectangle
	// (CellBounds) and every other cell keep their place.
	BleedLeft float64
	// BleedRight extends the rendered shape this many points past the cell's
	// right edge, over the column gap and into the next cell's rectangle, so
	// an arrow's shoulder sits on the cell edge and its point reaches into the
	// notch of the shape after it. The cell rectangle keeps its place.
	BleedRight float64
	// BleedTop extends the rendered shape this many points above the cell's
	// top edge, over the row gap and into the row above. InsetTop and
	// InsetBottom pull the shape's top / bottom edge in from the cell's. A
	// row of cells can so step up a staircase while the grid keeps one row
	// per kind of cell. The cell rectangle (CellBounds) keeps its place.
	BleedTop    float64
	InsetTop    float64
	InsetBottom float64
	Fit         FitMode            // How the shape scales within cell bounds
	Group       bool               // Wrap cell content in a p:grpSp group shape
	Shape       *ShapeSpec         // Shape specification (nil = empty cell unless other content set)
	TableSpec   *types.TableSpec   // Table specification
	Icon        *IconSpec          // Icon specification
	Image       *ImageSpec         // Image specification
	DiagramSpec *types.DiagramSpec // Diagram/chart specification (rendered via svggen)
	Composite   *CompositeSpec     // Composite stack: native text + sub-diagram in one cell
	AccentBar   *AccentBarSpec     // Optional decorative accent bar alongside the cell
	Placeholder bool               // Reserve bounds for a caller-managed sub-grid (Kind=CellKindSubGrid in result)
	// Layers are native shapes stacked inside the cell, each in a frame given
	// as fractions of the cell's fitted bounds (the rectangle its own shape
	// gets, after Fit / bleed / inset). They draw after the cell's own content
	// in order, so a later layer sits on top. A cell may hold only layers.
	Layers []Layer
}

// Layer is one native shape stacked inside a cell (Cell.Layers).
type Layer struct {
	Frame LayerFrame
	Shape *ShapeSpec
	Name  string // Stable id reported in errors and kept on the resolved cell
	// Icon is an icon overlaid on Shape, laid out inside the layer's frame
	// exactly as a cell's shape + icon overlay is inside the cell
	// (iconOverlayBounds): centred when the shape has no text, else beside or
	// above the text, which gets the matching extra inset. Icons are pictures
	// written after the slide's shapes, so one sits above every layer.
	Icon *IconSpec
}

// LayerFrame places a layer inside its cell's fitted bounds: X, Y, W and H are
// fractions (0..1) of that rectangle, measured from its top-left corner.
type LayerFrame struct {
	X, Y, W, H float64
}

// layerFrameSlack is how far a frame may run past the cell's edge before it is
// rejected: frames computed from trigonometry land a hair outside.
const layerFrameSlack = 0.0001

// LayerFrameOutOfCell is the token Validate puts in the message of a layer
// frame that has no area or leaves its cell. It is not a finding code of its
// own: like every grid validation error it is reported as INVALID_SLIDE at
// the grid's path.
const LayerFrameOutOfCell = "LAYER_FRAME_OUT_OF_CELL"

// Rect returns the frame's rectangle inside fitted, the cell's fitted bounds.
// Edges are rounded independently, so two frames that share an edge share it
// in EMU as well.
func (f LayerFrame) Rect(fitted pptx.RectEmu) pptx.RectEmu {
	x0 := fitted.X + int64(math.Round(f.X*float64(fitted.CX)))
	y0 := fitted.Y + int64(math.Round(f.Y*float64(fitted.CY)))
	x1 := fitted.X + int64(math.Round((f.X+f.W)*float64(fitted.CX)))
	y1 := fitted.Y + int64(math.Round((f.Y+f.H)*float64(fitted.CY)))
	return pptx.RectEmu{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0}
}

// hasContent reports whether the cell renders anything or reserves bounds.
func (c *Cell) hasContent() bool {
	return c.Shape != nil || c.TableSpec != nil || c.Icon != nil || c.Image != nil || c.DiagramSpec != nil || c.Composite != nil || c.Placeholder || len(c.Layers) > 0
}

// CompositeSpec defines a composite cell that stacks a native text shape and
// an embedded sub-diagram (chart) inside the same cell rectangle. The cell is
// vertically split into a "text" portion and a "diagram" portion; Split chooses
// which portion is on top, and Ratio controls the fraction of cell height
// allocated to the Text portion.
//
// Use cases: KPI + sparkline, headline + mini chart, callout + small diagram.
type CompositeSpec struct {
	Text       *ShapeSpec         // Native text shape (required)
	SubDiagram *types.DiagramSpec // Sub-diagram/chart rendered via svggen (required)
	Split      CompositeSplit     // Which portion is on top ("top" = text on top, "bottom" = text on bottom). Default: "top".
	Ratio      float64            // Fraction of cell height for the Text portion (0.0–1.0, exclusive). Default: 0.5.
}

// CompositeSplit identifies which portion of a composite cell hosts the text shape.
type CompositeSplit string

const (
	// CompositeSplitDefault is the unset value; treated as CompositeSplitTop.
	CompositeSplitDefault CompositeSplit = ""
	// CompositeSplitTop places the text shape in the top portion, sub-diagram below.
	CompositeSplitTop CompositeSplit = "top"
	// CompositeSplitBottom places the text shape in the bottom portion, sub-diagram above.
	CompositeSplitBottom CompositeSplit = "bottom"
)

// AccentBarSpec defines a decorative accent bar rendered alongside a cell.
type AccentBarSpec struct {
	// Fill, when set, is the bar's fill value (a colour string or a
	// {color, alpha, ...} object) and takes precedence over Color.
	Fill     json.RawMessage
	Position string  // "left", "right", "top", "bottom" (default: "left")
	Color    string  // Hex color (e.g., "FF0000") or scheme ref (e.g., "accent1"). Default: "accent1"
	Width    float64 // Bar thickness in points. Default: 4.0
}

// IconSpec defines an embedded SVG icon from the bundled icon library, a custom SVG file,
// or inline SVG markup. Exactly one of Name, Path, or SVGData should be set.
type IconSpec struct {
	Name     string  // Bundled icon name (e.g., "chart-pie", "filled:alert-circle")
	Path     string  // File path to a custom SVG icon (absolute, resolved from JSON input directory)
	SVGData  string  // Inline SVG markup. When set, no disk I/O is performed and Fill is ignored.
	Alt      string  // Optional explicit alt text; falls back to a derived value when empty.
	Fill     string  // Optional fill color override (hex, e.g., "#FF0000"). Applies to bundled and path-based SVG icons.
	Scale    float64 // Scale factor 0.0-1.0 for icon sizing (default: 1.0 for standalone, 0.6 for overlay on shape)
	Position string  // Icon position relative to text: "left", "top", "center". Auto-detected if empty.
}

// ImageSpec defines an image to embed in a grid cell.
type ImageSpec struct {
	FocalPoint *types.ImageFocalPoint
	Path       string // File path to the image (SVG, PNG, JPG, etc.)
	Alt        string // Alt text / description for accessibility
	// Geometry is the picture frame's preset shape: "" / "rect" or "ellipse".
	Geometry string
	// Fit is the image placement inside the frame: "" / "cover" or
	// "contain" (whole picture, centred).
	Fit     string
	Overlay *OverlaySpec // Optional semi-transparent overlay on top of image
	Text    *ImageText   // Optional text label rendered on top of image (and overlay)
}

// OverlaySpec defines a semi-transparent color overlay rendered on top of an image.
type OverlaySpec struct {
	Color string  // Hex color (e.g., "000000") or scheme ref (e.g., "dk1"). Default: "000000"
	Alpha float64 // Opacity from 0.0 (transparent) to 1.0 (opaque). Default: 0.4
}

// ImageText defines a text label rendered on top of an image cell.
type ImageText struct {
	Content       string  // Text content
	Size          float64 // Font size in points (default: 14)
	Bold          bool    // Bold text
	Color         string  // Text color (hex or scheme ref). Default: "lt1" (theme light ink)
	Align         string  // Horizontal alignment: "l", "ctr", "r". Default: "ctr"
	VerticalAlign string  // Vertical alignment: "t", "ctr", "b". Default: "b" (bottom)
	Font          string  // Font family. Default: theme minor font
	// Frame is the frame scale the label is written at (Grid.FrameScale);
	// Size is then already in slide points. 0 is the standard frame.
	Frame float64
}

// TypeScalePeer is the shape-level type_scale a pattern sets on a run of peer
// text (go-slide-creator-3871a). The per-cell growth mechanisms hold it at its
// authored size exactly as "compact" does, so peers stay one size; FitTree
// scales it with the rest of the tree, one size for every peer, unless the
// grid itself is "compact" (the author's pin).
const TypeScalePeer = "peer"

// holdsTextSizes reports whether a shape-level type scale keeps the text at
// its authored size under the per-cell growth mechanisms.
func holdsTextSizes(mode string) bool { return mode == "compact" || mode == TypeScalePeer }

// ShapeSpec defines a preset geometry shape with fill, line, and text.
type ShapeSpec struct {
	Geometry    string
	TypeScale   string
	Fill        json.RawMessage
	Line        json.RawMessage
	Text        json.RawMessage
	Rotation    float64
	Adjustments map[string]int64
	// FlipH mirrors the shape's outline left to right (a:xfrm flipH): a
	// chevron or an arrow then points left. The text is not mirrored — it
	// stays upright in the mirrored text rectangle.
	FlipH bool
	Link  *LinkSpec
	// ThemeFonts are the theme typefaces a named pattern sized this shape's
	// text in. The writer measures the stored autofit shrink in the same
	// face — Calibri as its metric clone Carlito — so text the pattern sized
	// to fit is not written shrunk (go-slide-creator-ohhb2). Zero (authored
	// grids) keeps the Liberation Sans measure.
	ThemeFonts pptx.ThemeFonts
	// NoCapsTracking leaves the shape's caps labels untracked: a peer label
	// of the same size in its grid has no room for tracking, and labels of
	// one size are tracked together or not at all (shareCapsTracking).
	NoCapsTracking bool
}

type LinkSpec struct {
	URL   string
	Slide int
}

// ResolvedCell is the output of grid resolution: a cell with its absolute
// position, size, kind, and associated specification.
type ResolvedCell struct {
	Kind       CellKind
	Bounds     pptx.RectEmu // Shape bounds (may differ from cell bounds when fit mode is applied)
	CellBounds pptx.RectEmu // Original cell bounds before fit adjustment
	IconBounds pptx.RectEmu // Icon overlay bounds (contained square within shape bounds); zero when no icon overlay
	TextInsets [4]int64     // Extra text insets [L,T,R,B] in EMU to avoid icon overlap (added to any JSON-specified insets)
	// AutofitScale, when in (0,1), is the normAutofit shrink shared by this
	// cell's same-size siblings in its row; 0 lets the shape measure its own.
	AutofitScale float64
	// autofitGroup is the peer group AutofitScale was shared across (1-based; 0
	// for a cell that shares none). writeSharedShrink writes the shrink of one
	// group as one set of sizes.
	autofitGroup int
	// autofitCauses retain the cells that needed shrink before it was shared.
	// A short peer must not be offered as the text to cut merely because it
	// inherited the group's scale.
	autofitCauses       []AutofitCause
	autofitOriginalText json.RawMessage
	// FrameScale is the frame scale the cell was resolved at (Grid.FrameScale):
	// 0 for the reference frame. A table or diagram cell is written in the
	// reference frame and scaled by it (writer), and BodyPt stays reference.
	FrameScale float64
	ID         uint32
	RowIdx     int              // Zero-based row index in the source grid
	ColIdx     int              // Zero-based column index in the source grid
	Group      bool             // Wrap cell content in a p:grpSp group shape
	ShapeSpec  *ShapeSpec       // Set when Kind == CellKindShape
	TableSpec  *types.TableSpec // Set when Kind == CellKindTable
	// TypeScale is the grid's type-scale mode, recorded on a table cell so
	// the table grows by the same policy as shape text (Kind == CellKindTable).
	TypeScale string
	// BodyPt is the template's own body size (Grid.BodyPt), recorded with
	// TypeScale on a table cell: the table's grow ceiling follows it.
	BodyPt      float64
	IconSpec    *IconSpec          // Set when Kind == CellKindIcon
	ImageSpec   *ImageSpec         // Set when Kind == CellKindImage
	DiagramSpec *types.DiagramSpec // Set when Kind == CellKindDiagram
	// Layer marks a shape of the cell's Layers: a CellKindShape entry that
	// follows its cell's own entry (when the cell has one) and shares its
	// RowIdx / ColIdx. LayerIdx is its index in Cell.Layers and LayerName the
	// layer's name. Bounds is the layer's frame; CellBounds stays the host
	// cell's rectangle. A layer is not a connector or link endpoint and does
	// not share its row's autofit scale.
	Layer     bool
	LayerIdx  int
	LayerName string
	// peer, peered and peerGrow are what a measuring resolve
	// (Grid.MeasurePeers) recorded for NewPeerScope: the cell's peer key and
	// the growth its own grid settled on, before that growth was written.
	peer     peerKey
	peered   bool
	peerGrow float64
	// peerShrink is the stored shrink the cell's sibling regions share when
	// the size they agreed on is under the renderer's floor.
	peerShrink float64
}

// AutofitCause names a source cell whose own text requires shared shrink.
type AutofitCause struct {
	RowIdx, ColIdx int
	Scale          float64
}

// AutofitOriginalText returns text before shared shrink was written into sizes.
func (c ResolvedCell) AutofitOriginalText() json.RawMessage {
	return append(json.RawMessage(nil), c.autofitOriginalText...)
}

// AutofitCauses returns the overflowing peers, worst first. The locations
// belong to this cell's grid, including when that grid is nested.
func (c ResolvedCell) AutofitCauses() []AutofitCause {
	return append([]AutofitCause(nil), c.autofitCauses...)
}

// PathSuffix is the JSON-pointer tail that tells a layer from its host cell:
// "/layers/<index>" for a layer, "" for the cell's own content.
func (c ResolvedCell) PathSuffix() string {
	if !c.Layer {
		return ""
	}
	return "/layers/" + strconv.Itoa(c.LayerIdx)
}

// ResolvedConnector is a connector line between two adjacent cells in a row.
type ResolvedConnector struct {
	NoArrow   bool           // An intermediate segment of an obstacle detour; only the last has an arrow.
	Bounds    pptx.RectEmu   // Position and size of the connector
	ID        uint32         // Unique shape ID
	Spec      *ConnectorSpec // Connector styling
	SourceID  uint32         // Shape ID of the source cell
	TargetID  uint32         // Shape ID of the target cell
	StartSite int            // Connection site index on source; -1 = unattached (drawn at Bounds)
	EndSite   int            // Connection site index on target; -1 = unattached
	Elbow     bool           // Route as an elbow (bentConnector3) — endpoints at different heights
	FlipH     bool           // End point lies left of the start point
	FlipV     bool           // End point lies above the start point
}

// ResolvedAccentBar is a decorative accent bar shape attached to a cell.
type ResolvedAccentBar struct {
	SideRule   bool           // A panel border of a "sides" row (RowRuleSides).
	Decorative bool           // Structural rule; excluded from content/ink accounting.
	Bounds     pptx.RectEmu   // Position and size of the bar
	ID         uint32         // Unique shape ID
	Spec       *AccentBarSpec // Accent bar styling
}

// RowOverflow records a row whose content exceeds its max_height constraint.
type RowOverflow struct {
	RowIndex    int     // Zero-based row index
	ContentPt   float64 // Estimated content height in points
	MaxHeightPt float64 // Max height constraint in points
}

// ResolveResult holds the output of grid resolution: resolved cells, connectors, accent bars,
// and any row overflow diagnostics.
type ResolveResult struct {
	Cells      []ResolvedCell
	Connectors []ResolvedConnector
	AccentBars []ResolvedAccentBar
	// Bands are the row bands (Row.Band), written before everything else so
	// they sit behind the connectors and the cells.
	Bands        []ResolvedAccentBar
	RowOverflows []RowOverflow // Rows whose content exceeded max_height
	// Composed reports that the block was placed by the composition policy
	// (compose.go): a sparse content-sized block at the optical centre of its
	// area instead of hung from the body line.
	Composed bool
	// SubGridPeers is the peer scope of the grids nested in this one's
	// sub-grid cells, set by the caller that resolves them (it owns the
	// nested grids; Resolve only reserves their frames). Each nested grid is
	// resolved with it as Grid.Peers. Nil when no nested text is held.
	SubGridPeers *PeerScope
}
