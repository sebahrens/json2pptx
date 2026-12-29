// Package jsonschema defines the JSON DTO (Data Transfer Object) types used to
// deserialize structured JSON input for PPTX generation. These types are the
// canonical input schema for shape grids and tables, shared by cmd/json2pptx
// (the CLI) and internal/patterns (the pattern library).
package jsonschema

import (
	"encoding/json"

	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// Shape Grid types
// ---------------------------------------------------------------------------

// ShapeGridInput defines a grid of preset geometry shapes placed on a slide.
type ShapeGridInput struct {
	ColRule                     json.RawMessage  `json:"col_rule,omitempty"`
	Bounds                      *GridBoundsInput `json:"bounds,omitempty"`
	BoundsRelativeToContentArea bool             `json:"-"`
	TypeScale                   string           `json:"type_scale,omitempty"`
	Gap                         float64          `json:"gap,omitempty"`     // Gap in points (default 8pt). Applies to both col and row gaps.
	ColGap                      float64          `json:"col_gap,omitempty"` // Column gap in points (overrides gap)
	RowGap                      float64          `json:"row_gap,omitempty"` // Row gap in points (overrides gap)
	Columns                     json.RawMessage  `json:"columns,omitempty"` // number | number[]
	Rows                        []GridRowInput   `json:"rows"`
	// Links are explicit connectors between two cells addressed by the row
	// and grid column each starts in — for flows that cross rows (swimlane
	// hand-offs). Row "connector" only chains cells within one row.
	Links []GridLinkInput `json:"links,omitempty"`
	// VerticalAlign places a content-sized row block inside the bounds when
	// the rows (fixed heights, auto heights, flex rows capped by max_height)
	// sum to less than the bounds: "stretch" (default for raw grids — rows
	// are re-scaled to fill), "top", "center", "bottom", "auto". Named
	// patterns default to "auto": a dense block hangs from the body line and
	// a sparse one is composed at the optical centre (shapegrid/compose.go).
	VerticalAlign string `json:"vertical_align,omitempty"`
	// GrowFill (0 = off) stops the rows' grow slack once the row block, row
	// gaps included, fills this fraction (0-1) of the bounds.
	GrowFill float64 `json:"grow_fill,omitempty"`
	// Source records that this grid came out of the engine's own pattern
	// expander, as "pattern:<name>". expand_pattern stamps it so its output can
	// be fed straight back into generate: the expanders emit explicit font
	// sizes, which constrained design mode refuses from an author, and without
	// the stamp the documented expand -> inspect -> tweak -> generate loop was
	// blocked on twenty design_mode_violations the agent could not remove
	// (go-slide-creator-c3po). It waives the absolute-size rule ONLY — raw hex
	// colours are still refused, and the expanders do not emit any.
	//
	// The semantic compiler stamps the grids it builds by hand as
	// "compiler:<kind>" (CompilerSourcePrefix). Like a pattern grid, such a
	// grid's points are the engine's, designed on the standard slide, so it
	// follows the canvas on a larger one (go-slide-creator-o9n8u); the stamp
	// waives nothing.
	Source string `json:"source,omitempty"`
	// FitPolicy is how far the post-layout fit pass may touch this grid:
	// "" (full), "type-only" or "none". Never read from JSON; stamped from the
	// expanding pattern's FitPolicy (cmd/json2pptx/pattern_resolve.go).
	FitPolicy string `json:"-"`
	// EngineBuilt marks a grid the engine assembled that carries no Source (a
	// compose envelope's merge of its segments): its boxes follow the
	// template's corner style like a pattern grid's.
	EngineBuilt bool `json:"-"`
	// VerifiedMatrixPattern is set only by a measured native matrix expansion.
	VerifiedMatrixPattern string `json:"-"`

	// KeepTextSizes marks a design_mode "free" deck's own grid: its authored
	// font sizes are rendered as written instead of settling onto the type
	// scale. Never read from JSON; set by applyDefaults.
	KeepTextSizes bool `json:"-"`

	// BodyPt is the template's own body size in points (ContentZone.BodyPt),
	// the growth ceiling's source (tokens.GrowBodyCeilingPt). The slide's grid
	// takes it from its content zone and a pattern's grid from its expansion
	// context; StampBodyPt hands it to every nested grid, so a half-width
	// pane grows to the template's ceiling and not to a pane-width one
	// (go-slide-creator-jbugk). Never read from JSON.
	BodyPt float64 `json:"-"`

	// FrameStep is the fallback ladder step this grid resolves at
	// (shapegrid.FrameStepScale): 0 is the full frame scale its slide size
	// gives, higher steps lower it toward 1. StampFrameStep hands it to nested
	// grids. Never read from JSON.
	FrameStep int `json:"-"`
}

// StampFrameStep sets the frame ladder step on g and on every grid nested in
// its cells. step <= 0 changes nothing.
func (g *ShapeGridInput) StampFrameStep(step int) {
	if g == nil || step <= 0 {
		return
	}
	g.FrameStep = step
	for i := range g.Rows {
		for _, cell := range g.Rows[i].Cells {
			if cell != nil {
				cell.Grid.StampFrameStep(step)
			}
		}
	}
}

// StampBodyPt sets the template body size on g and on every grid nested in its
// cells that has none of its own. pt <= 0 changes nothing.
func (g *ShapeGridInput) StampBodyPt(pt float64) {
	if g == nil || pt <= 0 {
		return
	}
	if g.BodyPt <= 0 {
		g.BodyPt = pt
	}
	for i := range g.Rows {
		for _, cell := range g.Rows[i].Cells {
			if cell != nil {
				cell.Grid.StampBodyPt(g.BodyPt)
			}
		}
	}
}

// WithBodyPt is StampBodyPt on a copy: it returns g, or when a stamp would
// change anything a copy that shares every untouched part, and never writes to
// g or to a grid nested in it. Generation resolves the copy, so one parsed
// input generated twice is left as it was parsed.
func (g *ShapeGridInput) WithBodyPt(pt float64) *ShapeGridInput {
	if g == nil || pt <= 0 {
		return g
	}
	out := *g
	if out.BodyPt <= 0 {
		out.BodyPt = pt
	}
	var rows []GridRowInput
	for i := range g.Rows {
		var cells []*GridCellInput
		for j, cell := range g.Rows[i].Cells {
			if cell == nil || cell.Grid == nil {
				continue
			}
			nested := cell.Grid.WithBodyPt(out.BodyPt)
			if nested == cell.Grid {
				continue
			}
			if rows == nil {
				rows = append([]GridRowInput(nil), g.Rows...)
			}
			if cells == nil {
				cells = append([]*GridCellInput(nil), rows[i].Cells...)
				rows[i].Cells = cells
			}
			c := *cell
			c.Grid = nested
			cells[j] = &c
		}
	}
	if rows != nil {
		out.Rows = rows
	}
	if out.BodyPt == g.BodyPt && rows == nil {
		return g
	}
	return &out
}

// CompilerSourcePrefix marks a shape_grid the semantic compiler built by hand
// (ShapeGridInput.Source), as opposed to one a named pattern expanded
// ("pattern:<name>") or an author wrote (no source).
const CompilerSourcePrefix = "compiler:"

// CompilerCellSource stamps the one-cell grid the semantic compiler hosts a
// native table or diagram in (blankTitleCellSlide). Like a pattern grid it is
// engine-built, so its table and diagram take the slide's frame scale on a
// poster or an oversize canvas; unlike one it never takes the legacy canvas
// scale, so a slide near the reference size is written as before
// (go-slide-creator-8gvch).
const CompilerCellSource = CompilerSourcePrefix + "cell"

// CompilerRegionsStackSource stamps the stack of a regions slide's main_left /
// main_right arrangement: the two regions beside the main one. The engine
// measures the stack's text region in its column when it expands the stack
// and gives the region stacked with it the rest of the height.
const CompilerRegionsStackSource = CompilerSourcePrefix + "regions-stack"

// CompilerRegionsColumnsSource stamps the grid of a regions slide's columns
// arrangement whose shares were not authored: the engine measures its text and
// table regions in their columns when it expands the grid and re-splits the
// width by what they need.
const CompilerRegionsColumnsSource = CompilerSourcePrefix + "regions-columns"

// GridBoundsInput defines the bounding rectangle as percentages of slide dimensions.
type GridBoundsInput struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// GridRowInput defines a single row in the shape grid.
//
// Row sizing uses CSS-flex-like semantics:
//   - height > 0: fixed percentage of grid height
//   - auto_height: estimate from text content
//   - flex > 0: proportional share of remaining space (default 1 for unspecified rows)
//   - min_height / max_height: constraints in points
type GridRowInput struct {
	Height     float64             `json:"height,omitempty"`      // Percentage of grid height (0 = flex item)
	AutoHeight bool                `json:"auto_height,omitempty"` // Estimate height from text content
	Flex       float64             `json:"flex,omitempty"`        // Flex-grow factor (default 1 when height==0 && !auto_height)
	MinHeight  float64             `json:"min_height,omitempty"`  // Minimum row height in points (0 = no minimum)
	MaxHeight  float64             `json:"max_height,omitempty"`  // Maximum row height in points (0 = no maximum)
	Grow       float64             `json:"grow,omitempty"`        // Share of the leftover height after natural sizing (0 = takes none)
	GrowMax    float64             `json:"grow_max,omitempty"`    // Height cap in points after growing (0 = no cap)
	Cells      []*GridCellInput    `json:"cells"`
	Connector  *ConnectorSpecInput `json:"connector,omitempty"` // Optional connector lines between adjacent cells
	Rule       string              `json:"rule,omitempty"`      // Hairlines that take no height: full-width in the gap "above" / "below" the row or "both"; "sides" = vertical rules left and right of every column of the row
	Band       json.RawMessage     `json:"band,omitempty"`      // Fill of a full-width band drawn behind the row
}

// GridLinkInput is one explicit connector from cell [row, col] to cell
// [row, col] (zero-based row index and grid column of each cell's origin).
type GridLinkInput struct {
	From      [2]int              `json:"from"`
	To        [2]int              `json:"to"`
	Connector *ConnectorSpecInput `json:"connector,omitempty"` // Styling (default: thin black line)
}

// ConnectorSpecInput defines the style of connector lines between adjacent cells in a row.
type ConnectorSpecInput struct {
	Style string  `json:"style,omitempty"` // "arrow" or "line" (default: "line")
	Color string  `json:"color,omitempty"` // Hex color or scheme ref (default: "000000")
	Width float64 `json:"width,omitempty"` // Width in points (default: 1.0)
	Dash  string  `json:"dash,omitempty"`  // "solid", "dash", "dot", "lgDash", "dashDot" (default: "solid")
	Head  string  `json:"head,omitempty"`  // Arrowhead size for style "arrow": "sm", "med" (default) or "lg"
}

// GridCellInput defines a single cell in the shape grid.
// Only one of Shape, Table, Icon, Image, Diagram, Composite, Pattern, or Grid
// should be set per cell. Composite is the sole exception to the single-content
// rule: it bundles a native text shape (text) and an embedded chart
// (sub_diagram) inside the same cell.
//
// Pattern hosts a named pattern (e.g. kpi-3up) nested inside the cell — the
// pattern is expanded to a sub-grid that renders within the cell rectangle.
// Grid hosts a raw sub-grid (recursive ShapeGridInput) rendered within the cell.
// Pattern and Grid are mutually exclusive; setting both is a validation error.
//
// Layers stacks further native shapes inside the cell (see LayerInput). They
// combine with shape, icon or image, or stand alone in an otherwise empty cell.
type GridCellInput struct {
	ColSpan     int                `json:"col_span,omitempty"`
	RowSpan     int                `json:"row_span,omitempty"`
	MaxHeight   float64            `json:"max_height,omitempty"`   // Maximum rendered cell height in points (0 = row height)
	BleedLeft   float64            `json:"bleed_left,omitempty"`   // Points the shape extends past the cell's left edge, over the gap (interlocking chevrons)
	BleedRight  float64            `json:"bleed_right,omitempty"`  // Points the shape extends past the cell's right edge, over the gap (an arrow's point reaching into the next column)
	BleedTop    float64            `json:"bleed_top,omitempty"`    // Points the shape extends above the cell's top edge, into the row above
	InsetTop    float64            `json:"inset_top,omitempty"`    // Points the shape's top edge is pulled in from the cell's
	InsetBottom float64            `json:"inset_bottom,omitempty"` // Points the shape's bottom edge is pulled in from the cell's
	Fit         string             `json:"fit,omitempty"`          // "contain", "fit-width", "fit-height" (default: stretch)
	Group       bool               `json:"group,omitempty"`        // Wrap cell content in a p:grpSp group shape
	Shape       *ShapeSpecInput    `json:"shape,omitempty"`
	Table       *TableInput        `json:"table,omitempty"`
	Icon        *IconInput         `json:"icon,omitempty"`
	Image       *GridImageInput    `json:"image,omitempty"`
	Diagram     *types.DiagramSpec `json:"diagram,omitempty"`     // Chart/diagram rendered via svggen
	Composite   *CompositeInput    `json:"composite,omitempty"`   // Composite stack: native text + sub-diagram (KPI + sparkline)
	Pattern     json.RawMessage    `json:"pattern,omitempty"`     // Nested PatternInput (expanded to a sub-grid before resolution)
	Grid        *ShapeGridInput    `json:"grid,omitempty"`        // Recursive sub-grid rendered within the cell rectangle
	AccentBar   *AccentBarInput    `json:"accent_bar,omitempty"`  // Optional decorative accent bar
	NamedStyle  string             `json:"named_style,omitempty"` // Named cell style reference resolved from template settings
	Layers      []LayerInput       `json:"layers,omitempty"`      // Native shapes stacked inside the cell, drawn after its own content in order (later on top)
}

// LayerInput is one native shape stacked inside a grid cell. Its frame is given
// as fractions of the cell's fitted bounds: the rectangle the cell's own shape
// gets, so with fit "contain" the centred square, not the whole cell. Layers
// draw after the cell's own content, in order, so a later layer sits on top; a
// cell may hold only layers. A layer's shape is written, measured and checked
// exactly like a cell's shape; findings name it <cell path>/layers/<index>.
type LayerInput struct {
	Frame LayerFrameInput `json:"frame"`           // Position and size as fractions (0..1) of the cell's fitted bounds
	Shape *ShapeSpecInput `json:"shape,omitempty"` // The shape: geometry, fill, line, text, rotation, flip_h, adjustments, icon (required)
	Name  string          `json:"name,omitempty"`  // Optional stable id quoted in validation errors (e.g. "segment-3")
}

// LayerFrameInput places a layer inside its cell: x and y are the top-left
// corner and w and h the size, each a fraction (0..1) of the cell's fitted
// bounds, with w, h > 0, x+w <= 1 and y+h <= 1.
type LayerFrameInput struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// CompositeInput defines a composite cell that stacks a native text shape and
// an embedded sub-diagram inside one grid cell. Both Text and SubDiagram are
// required when Composite is set; legacy mutually-exclusive cell keys (shape,
// table, icon, image, diagram) must not be set on the same cell.
//
// Use cases: KPI + sparkline, headline + mini chart, callout + small diagram.
type CompositeInput struct {
	Text       *ShapeSpecInput    `json:"text,omitempty"`        // Native text shape (required)
	SubDiagram *types.DiagramSpec `json:"sub_diagram,omitempty"` // Sub-diagram (required)
	Split      string             `json:"split,omitempty"`       // "top" (text on top, default) or "bottom" (text on bottom)
	Ratio      float64            `json:"ratio,omitempty"`       // Fraction of cell height for the Text portion (0.0–1.0, exclusive). Default: 0.5.
}

// AccentBarInput defines a decorative accent bar rendered alongside a cell.
type AccentBarInput struct {
	Position string  `json:"position,omitempty"` // "left", "right", "top", "bottom" (default: "left")
	Color    string  `json:"color,omitempty"`    // Hex color or scheme ref (default: "accent1")
	Width    float64 `json:"width,omitempty"`    // Bar thickness in points (default: 4)
}

// GridImageInput defines an image to embed in a shape grid cell.
type GridImageInput struct {
	FocalPoint *types.ImageFocalPoint `json:"focal_point,omitempty"`
	Path       string                 `json:"path,omitempty"` // File path to the image
	URL        string                 `json:"url,omitempty"`  // HTTP/HTTPS URL to download the image from
	Alt        string                 `json:"alt,omitempty"`  // Alt text for accessibility
	// Geometry is the picture's frame shape: "rect" (default) or "ellipse".
	// An ellipse clips the cover-cropped picture to a circle when the frame is
	// square (headshots), without editing the image itself.
	Geometry string `json:"geometry,omitempty"`
	// Fit places an SVG or raster picture in its frame (the whole cell, or the
	// centred square a cell-level fit selects): "cover" (default) fills the
	// frame and centre-crops the long axis, "contain" keeps the whole picture
	// centred in it.
	Fit     string              `json:"fit,omitempty"`
	Overlay *GridOverlayInput   `json:"overlay,omitempty"` // Semi-transparent overlay on top of image
	Text    *GridImageTextInput `json:"text,omitempty"`    // Text label on top of image
}

// GridOverlayInput defines a semi-transparent color overlay on an image.
type GridOverlayInput struct {
	Color string  `json:"color,omitempty"` // Hex color or scheme ref (default: "000000")
	Alpha float64 `json:"alpha,omitempty"` // Opacity 0.0-1.0 (default: 0.4)
}

// GridImageTextInput defines text rendered on top of an image cell.
type GridImageTextInput struct {
	Content       string  `json:"content"`                  // Text content
	Size          float64 `json:"size,omitempty"`           // Font size in points (default: 14)
	Bold          bool    `json:"bold,omitempty"`           // Bold text
	Color         string  `json:"color,omitempty"`          // Text color (default: "FFFFFF")
	Align         string  `json:"align,omitempty"`          // Horizontal: "l", "ctr", "r" (default: "ctr")
	VerticalAlign string  `json:"vertical_align,omitempty"` // Vertical: "t", "ctr", "b" (default: "b")
	Font          string  `json:"font,omitempty"`           // Font family
}

// IconInput defines an SVG icon from the bundled icon library, a custom SVG file,
// a URL, or inline SVG markup. Exactly one of Name, Path, URL, or SVGData must be set.
//
// Path supports two convenience expansions before resolution against baseDir:
//   - Leading "~/" (or bare "~") expands to the user's home directory.
//   - "$VAR" and "${VAR}" expand via the process environment.
//
// Unset environment variables yield an ASSET_PATH_ENV_UNSET finding rather
// than silently collapsing to an empty string. Traversal and symlink checks
// run against the expanded path. The same expansion rules apply to
// ImageInput.Path, GridImageInput.Path, and BackgroundInput.Image.
type IconInput struct {
	Name     string  `json:"name,omitempty"`     // Bundled icon name (e.g., "chart-pie", "filled:alert-circle")
	Path     string  `json:"path,omitempty"`     // File path to a custom SVG icon (relative to JSON input directory; supports leading "~/" and "$VAR"/"${VAR}" expansion)
	URL      string  `json:"url,omitempty"`      // HTTP/HTTPS URL to download an SVG icon from
	SVGData  string  `json:"svg_data,omitempty"` // Inline SVG markup (e.g., output of svggen-mcp render_diagram). When set, no disk I/O is performed.
	Alt      string  `json:"alt,omitempty"`      // Alt text / description for accessibility. Falls back to name/path/"icon" when empty.
	Fill     string  `json:"fill,omitempty"`     // Optional fill color override (hex, e.g., "#FF0000"). Applies to bundled and custom SVG icons. Ignored for inline svg_data — emits ICON_FILL_IGNORED_ON_INLINE warning if both are set.
	Position string  `json:"position,omitempty"` // Icon position relative to text: "left", "top", "center". Auto-detected if empty.
	Scale    float64 `json:"scale,omitempty"`    // Optional overlay icon scale factor (0 < scale <= 1). Reduces the icon footprint when overlaid on a shape; out-of-range values fall back to the 0.6 overlay default. Has no effect on standalone icon cells.
}

// ShapeSpecInput defines a preset geometry shape with fill, line, and text.
type ShapeSpecInput struct {
	Geometry    string           `json:"geometry"`
	TypeScale   string           `json:"type_scale,omitempty"`
	Fill        json.RawMessage  `json:"fill,omitempty"`
	Line        json.RawMessage  `json:"line,omitempty"`
	Text        json.RawMessage  `json:"text,omitempty"`
	Rotation    float64          `json:"rotation,omitempty"`
	Adjustments map[string]int64 `json:"adjustments,omitempty"`
	FlipH       bool             `json:"flip_h,omitempty"` // Mirror the outline left to right (a chevron or arrow points left); the text stays upright
	Icon        *IconInput       `json:"icon,omitempty"`   // Optional icon overlay rendered on top of the shape
	Link        *LinkInput       `json:"link,omitempty"`   // Click target for the entire shape

	// MeasureFonts are the theme typefaces a named pattern sized this
	// shape's text in, stamped at expansion. Not part of the input schema:
	// the writer measures the stored autofit shrink in the same face, so
	// generation and validation both write what the pattern sized
	// (go-slide-creator-ohhb2).
	MeasureFonts MeasureFonts `json:"-"`
}

// MeasureFonts names a template theme's heading (major) and body (minor)
// latin typefaces.
type MeasureFonts struct {
	Major string
	Minor string
}

// LinkInput names one external URL or one slide number in the output deck.
type LinkInput struct {
	URL   string `json:"url,omitempty"`
	Slide int    `json:"slide,omitempty"`
}

// ShapeFillInput is the expanded object form for shape fill.
type ShapeFillInput struct {
	Color string  `json:"color"`
	Alpha float64 `json:"alpha,omitempty"` // 0-100, percentage
}

// ---------------------------------------------------------------------------
// Slide-level overlays (free-floating shapes on top of the grid)
// ---------------------------------------------------------------------------

// OverlayShapeInput defines a free-floating shape rendered on top of the
// slide's grid (or as the sole content if the slide has no grid). Positioning
// is by percent-of-slide unless an anchor_cell reference overrides the
// from/to point.
//
// Use cases: diagonal arrows between matrix quadrants, floating "roof" badges
// labelling a strategy-house tier, callout pointers, watermark stripes, and
// exhibit callouts: kind "callout" draws a native label at `from` and a
// leader to `to`, usually an anchor_image point on a screenshot.
//
// Overlays render *after* the grid so they always appear on top.
type OverlayShapeInput struct {
	Kind   string             `json:"kind"`             // "arrow", "line", "badge", "callout"
	From   *OverlayPointInput `json:"from,omitempty"`   // Start point (required for arrow/line; defines top-left for badge and callout label)
	To     *OverlayPointInput `json:"to,omitempty"`     // End point (required for arrow/line; callout target; defines bottom-right for badge when set)
	Color  string             `json:"color,omitempty"`  // Line/arrow stroke color or badge/callout fill (hex or scheme name; default "accent1")
	Width  float64            `json:"width,omitempty"`  // Line/arrow stroke width in points (default 1.5); badge: width in slide-percent when To is omitted; callout: label width in slide-percent (default: sized to the text)
	Height float64            `json:"height,omitempty"` // Badge: height in slide-percent when To is omitted; callout: label height in slide-percent (default: sized to the text)
	Dash   string             `json:"dash,omitempty"`   // "solid", "dash", "dot", "lgDash", "dashDot" (line/arrow/callout leader)
	Text   string             `json:"text,omitempty"`   // Badge / callout label text (callout: required; 12pt bold native text)
	Link   *LinkInput         `json:"link,omitempty"`   // Badge click target
}

// OverlayPointInput specifies a position via percent-of-slide, a cell-anchor
// reference, or a point on an image cell's source picture. AnchorCell or
// AnchorImage, when set, overrides X/Y; setting both is an error.
type OverlayPointInput struct {
	X           float64                  `json:"x,omitempty"`            // Percent of slide width (0–100)
	Y           float64                  `json:"y,omitempty"`            // Percent of slide height (0–100)
	AnchorCell  *OverlayAnchorCellInput  `json:"anchor_cell,omitempty"`  // Optional cell reference (overrides x/y)
	AnchorImage *OverlayAnchorImageInput `json:"anchor_image,omitempty"` // Optional source-image point on an image cell (overrides x/y)
}

// OverlayAnchorImageInput targets a point on the source picture of a
// shape_grid image cell, in normalized source coordinates (x, y in 0–1 from
// the image's top-left corner) or intrinsic pixels (units "px"). The point
// resolves through the same cover / contain transform that places the
// picture, so it stays on its pixel when the frame aspect, fit or template
// changes. A point the crop trims away reports OVERLAY_TARGET_CROPPED.
type OverlayAnchorImageInput struct {
	Row   int     `json:"row"`             // 0-based row index of the image cell in the resolved grid
	Col   int     `json:"col"`             // 0-based column index of the image cell
	X     float64 `json:"x"`               // Source x: fraction of the image width (default units) or pixel column
	Y     float64 `json:"y"`               // Source y: fraction of the image height (default units) or pixel row
	Units string  `json:"units,omitempty"` // "fraction" (default) or "px"
}

// OverlayAnchorCellInput references a cell in the slide's shape_grid by
// 0-based row and column index, and selects a point on its bounds.
type OverlayAnchorCellInput struct {
	Row int    `json:"row"`          // 0-based row index in the resolved grid
	Col int    `json:"col"`          // 0-based column index in the resolved grid
	At  string `json:"at,omitempty"` // "center" (default), "top-left", "top-right", "bottom-left", "bottom-right", "top", "right", "bottom", "left"
}
