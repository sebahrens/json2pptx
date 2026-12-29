package generator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// FooterConfig controls slide footer injection.
// When Enabled, three footer zones are injected into every generated slide:
//   - Left: configurable text (company name, date, etc.)
//   - Center: auto-populated with each slide's title text
//   - Right: auto-incremented slide number
type FooterConfig struct {
	Enabled  bool   // Master switch — when false, no footers are injected
	LeftText string // Left footer text (e.g., "Acme Corp | Confidential")
	// DateText is the date the left line already carries (chrome.footer_date).
	// A layout that declares its own date placeholder gets it there, apart
	// from the footer text, and the line is written without it; a layout with
	// no date placeholder keeps the date inside the line.
	DateText         string
	PageNumberFormat string // Slide number format (e.g., "{current} / {total}"); empty = plain slide number field
	// HidePageNumber suppresses the slide number while keeping the left
	// footer text. It is separate from PageNumberFormat because "" already
	// means "plain slide number" (go-slide-creator-1iy0x).
	HidePageNumber bool
	TotalSlides    int // Total slide count, used when PageNumberFormat contains {total}

	// LeftTextBySlide overrides LeftText for individual slides, indexed by
	// 0-based slide index. An empty string (or a short slice) falls back to
	// LeftText. This is how chrome.section_crumb puts the running section title
	// in the footer (go-slide-creator-ynfv); before it the footer was one
	// deck-wide string with nowhere to vary.
	LeftTextBySlide []string

	// PageLabelBySlide writes a literal page label into the slide-number
	// position of individual slides, indexed by 0-based slide index, instead of
	// PowerPoint's auto-updating slide-number field. Appendix back matter uses
	// it for "A1", "A2", … and main-deck slides after the appendix for their
	// contiguous main-deck number (go-slide-creator-khzni). An empty string (or
	// a short slice) keeps the auto field.
	PageLabelBySlide []string
	// HidePageNumberBySlide suppresses the slide number on individual slides
	// (an appendix divider), keeping the left footer text.
	HidePageNumberBySlide []bool

	// LeftFallbacks are the left footer line with lower-priority segments
	// removed, in drop order (project_code first, then footer_date). When the
	// full line does not fit a slide's footer slot the generator moves the
	// whole deck to the first fallback that fits and reports
	// CHROME_TRUNCATED, instead of ellipsizing a client name
	// (go-slide-creator-m2tlt). Empty for a line with nothing to drop.
	LeftFallbacks []FooterFallback
	// LeftTextPath is the JSON Pointer of the authored block the line comes
	// from, for the CHROME_TRUNCATED finding. Empty means "/footer/left_text".
	LeftTextPath string
}

// FooterFallback is the left footer line without the Dropped input fields.
type FooterFallback struct {
	Dropped         []string // chrome field names removed, cumulative
	LeftText        string
	LeftTextBySlide []string // per-slide override, as FooterConfig.LeftTextBySlide
}

// PageLabelFor returns the literal page label for a 0-based slide index, or ""
// when the slide keeps the auto-updating slide-number field.
func (c *FooterConfig) PageLabelFor(slideIndex int) string {
	if c == nil || slideIndex < 0 || slideIndex >= len(c.PageLabelBySlide) {
		return ""
	}
	return c.PageLabelBySlide[slideIndex]
}

// pageNumberHiddenFor reports whether a 0-based slide shows no page number.
func (c *FooterConfig) pageNumberHiddenFor(slideIndex int) bool {
	if c == nil {
		return false
	}
	if c.HidePageNumber {
		return true
	}
	return slideIndex >= 0 && slideIndex < len(c.HidePageNumberBySlide) && c.HidePageNumberBySlide[slideIndex]
}

// LeftTextFor returns the footer text for a 0-based slide index.
func (c *FooterConfig) LeftTextFor(slideIndex int) string {
	if c == nil {
		return ""
	}
	if slideIndex >= 0 && slideIndex < len(c.LeftTextBySlide) {
		if t := c.LeftTextBySlide[slideIndex]; t != "" {
			return t
		}
	}
	return c.LeftText
}

// GenerationRequest specifies what to generate.
type GenerationRequest struct {
	TemplatePath          string               // Path to template PPTX file
	OutputPath            string               // Where to write generated PPTX
	Slides                []SlideSpec          // Slide specifications
	AllowedImagePaths     []string             // Allowed base paths for image loading (security)
	SVGStrategy           string               // SVG conversion strategy: "png" (default), "emf", or "native"
	SVGScale              float64              // Scale factor for SVG to PNG conversion (default: 2.0)
	SVGNativeCompat       string               // Native SVG compatibility mode: "warn" (default), "fallback", "strict", "ignore"
	MaxPNGWidth           int                  // Maximum pixel width for PNG fallback images (0 = no cap, default: 2500)
	ExcludeTemplateSlides bool                 // When true, exclude template's example slides from output (should always be true)
	ThemeOverride         *types.ThemeOverride // Per-deck theme color/font overrides from frontmatter (nil = no override)
	SyntheticFiles        map[string][]byte    // Synthetic layout files from SynthesisManifest (nil = no synthetic layouts)
	Footer                *FooterConfig        // Footer configuration (nil = disabled)
	StrictFit             string               // Text-fit checking mode for charts: "off", "warn", "strict" (default: "warn")
	DataPalette           []string             // Ordered hex colors for chart series (resolved from TemplateMetadata.DataPalette)
	ValidateOutput        bool                 // When true, run OOXML content validation on generated file
	ChartOutput           string               // Deck chart_output: "native" writes simple charts as editable chart parts; "" / "picture" keeps pictures
	ViewingMode           string               // Deck viewing_mode: "present" (default) or "read"; selects the readability policy
	Language              string               // Deck language: BCP 47 tag of the text ("de-CH"); "" resolves from JSON2PPTX_LANG, the config file, the template, then en-US
	TypeScale             string               // Deck type_scale: "compact", "comfortable", "presentation" or "" (body targets as the density policy sets them)
	// NoWrite runs the whole generation without creating a file: every phase
	// runs as it does for a render and the archive is written to a discarding
	// writer. The result carries the findings, and the error is the refusal a
	// render of the same request returns, so a caller can read generation's
	// verdict before anything is written. OutputPath is not required.
	NoWrite bool
	// RefuseDroppedContent makes a hard content drop (a block whose
	// placeholder is missing or already filled) a refusal: generation returns
	// a *ContentDropRefusal and writes no file, instead of writing a deck that
	// lacks the block and reporting the drop as a finding.
	RefuseDroppedContent bool
	// BeforeCommit, when set, is called with the path of the finished temporary
	// archive before it is renamed onto OutputPath. A non-nil error aborts the
	// generation: the temporary file is removed, OutputPath is neither created
	// nor overwritten, and Generate returns the error (go-slide-creator-kw2tq).
	BeforeCommit func(tempPath string) error
}

// ContentDropRefusal is the error for a deck generation refuses because it
// would drop author content. Findings are the CONTENT_DROPPED findings, one per
// dropped block, in the order generation met them.
type ContentDropRefusal struct {
	Findings []patterns.FitFinding
}

func (e *ContentDropRefusal) Error() string {
	lines := make([]string, 0, len(e.Findings))
	for _, f := range e.Findings {
		lines = append(lines, fmt.Sprintf("%s: %s", f.Path, f.Message))
	}
	return fmt.Sprintf("generation refused: %s: %d author content block(s) dropped, so no deck was written; split the slide, choose a layout with a slot for each block, or retarget the placeholder:\n  %s",
		patterns.ErrCodeContentDropped, len(e.Findings), strings.Join(lines, "\n  "))
}

// BackgroundImage specifies a slide background image.
type BackgroundImage struct {
	Path string // File path to background image
	Fit  string // "cover" (default), "stretch", "tile"
	// Color is a solid slide fill (hex, already resolved from any scheme
	// name). Rendered as <p:bg><p:bgPr><a:solidFill>; set on its own it is a
	// coloured slide, set with Path it is the fill behind a transparent image
	// (go-slide-creator-uy5s).
	Color string
	// Overlay is a full-bleed scrim painted over the background image and
	// under every shape, so text on a photo stays legible.
	Overlay *BackgroundOverlay
}

// BackgroundOverlay is the scrim over a slide's background image.
type BackgroundOverlay struct {
	Color string  // Hex or scheme colour name
	Alpha float64 // 0.0-1.0
}

// SlideNavigator is a framework thumbnail: the item labels and the lit index.
type SlideNavigator struct {
	Labels  []string
	Current int
}

// SlideSpec defines a single slide to create.
type SlideSpec struct {
	StackedSplit      bool
	Sticker           string
	LayoutID          string        // Layout to use (e.g., "slideLayout1")
	ColumnLeftPercent int           // Derived two-column split; 0 keeps template geometry
	Content           []ContentItem // Content items to populate
	Eyebrow           string        // Small-caps label prepended to title placeholder
	// Byline is a title slide's audience, presenter and date line, written into
	// a layout slot named for it or drawn under the subtitle; CoverAccent draws
	// a theme-accent band on a title layout that has no artwork of its own
	// (go-slide-creator-zbsi4).
	Byline      string
	CoverAccent bool
	// SectionLine is a section divider's one-line question, drawn under its title.
	SectionLine string
	// Lead is a content slide's lead line (go-slide-creator-f99vp) drawn in a text
	// box at LeadRect, under the title; the body placeholders start below it. A
	// slide whose layout has a subtitle box sets neither: the line is a content
	// item there.
	Lead     string
	LeadRect *pptx.RectEmu
	// Tracker is chrome.tracker's running section name, set above the title
	// in 9pt letter-spaced accent caps (go-slide-creator-r3gsw). An authored
	// Eyebrow wins: both occupy the same band above the title.
	Tracker string
	// Navigator is the framework thumbnail drawn in the band above the title:
	// a strip of the framework's items with the current one lit. It is drawn
	// only where the band has room and nothing else is in the way.
	Navigator    *SlideNavigator
	Background   *BackgroundImage // Slide background image (nil = no background image)
	SpeakerNotes string           // Speaker notes text (written to notesSlide XML)
	SourceNote   string           // Source attribution text (rendered as small text at slide bottom)
	SourceLink   *LinkSpec        // Optional hyperlink on source attribution
	Takeaway     string           // Headline answer / "so what" line (rendered as bold text above the source note)
	// TakeawayPlacement is where the takeaway is drawn: "" / "band" under the
	// content, "beside" in a side panel next to a narrowed content column.
	TakeawayPlacement string
	Transition        string // Slide transition type: "fade", "push", "wipe", "cover", "uncover", "cut", "dissolve"
	TransitionSpeed   string // Transition speed: "slow", "med", "fast" (default: "med")
	Build             string // Build animation: "bullets" for one-by-one bullet reveal
	ContrastCheck     *bool  // When non-nil and false, skip WCAG contrast enforcement for this slide
	// OptionalPictureSlots drops an unfilled picture slot without the
	// PLACEHOLDER_UNFILLED note (the kind never asked for a picture).
	OptionalPictureSlots bool
	// PhotoScrim is set on a slide whose picture fills the page behind the
	// native text (image-hero): that text is set white on a scrim.
	PhotoScrim  *PhotoScrim
	SkipFooter  bool           // When true, footer/chrome is suppressed on this slide
	RawShapeXML [][]byte       // Pre-generated <p:sp> XML fragments to inject into spTree
	Stencil     *StencilInsert // Stencil of the template's stencil pack to clone onto the slide (nil = none)
	// RawShapeSources names the authored element behind each RawShapeXML
	// entry, index for index (nil when the caller does not know). Contrast
	// repairs on a grid shape are reported at that element
	// (go-slide-creator-i1x53).
	RawShapeSources []RawShapeSource
	// GridTextRoles preserves source paragraph roles for generated grid shapes.
	// Keys are the shape IDs in RawShapeXML; values retain emitted paragraph
	// order, including empty paragraphs. Native template chrome is not included.
	GridTextRoles map[uint32][]tokens.TextRole
	// GridFrameScale is the frame scale (shapegrid.Grid.FrameScale) the grid's
	// text was written at; its readability floors scale with it. 0 or 1 is the
	// unscaled frame.
	GridFrameScale float64
	// GridFrameStep is the fallback ladder step the grid was converted at; the
	// caller lowers it when generation refuses the slide.
	GridFrameStep int
	// FullFrame resolves the slide's content frame without the carve to the
	// rectangle its layout's artwork leaves free: the fallback for a slide that
	// did not fit the carved frame (go-slide-creator-hnp68).
	FullFrame bool
	// OverlayShapeXML holds free-floating shapes (badges, arrows, lines) that
	// must paint ON TOP of everything else on the slide. They are kept separate
	// from RawShapeXML because raw grid shapes go in at the START of the spTree
	// while media pics and icons go in later — folding overlays into RawShapeXML
	// put a numbered badge UNDER the screenshot it annotates
	// (go-slide-creator-yomm).
	OverlayShapeXML [][]byte
	ShapeLinks      []ShapeLink   // Links on generated grid shapes and overlay badges
	IconInserts     []IconInsert  // SVG icon images from shape_grid (require media registration)
	ImageInserts    []ImageInsert // Image files from shape_grid (require media registration)
}

// IconInsert describes an SVG icon or grid-cell diagram embedded as p:pic.
// The generator registers the SVG + PNG fallback as media files and creates
// the necessary relationships.
type IconInsert struct {
	SVGData []byte // Raw SVG content
	Alt     string // Alt text for accessibility
	// FallbackSizePx is the target longer side for the PNG paired with the SVG.
	// Zero keeps the small-icon default; diagrams set this from their frame size.
	FallbackSizePx int
	// Diagram marks an svggen chart/diagram cell. Diagram inserts obey the
	// resolved SVG strategy like placeholder charts: native embeds the SVG
	// with a PNG fallback; png / emf embed a PNG only, rasterized at the
	// configured scale and capped at MaxPNGWidth (go-slide-creator-4c9m7).
	// Icons stay native SVG regardless of strategy.
	Diagram bool
	// RenderFallback renders a diagram's PNG in-process. It is called only
	// when neither rsvg-convert nor resvg is installed.
	RenderFallback func(maxPNGWidth int) ([]byte, error) `json:"-"`
	// ChartSpec opts a grid diagram into editable chart output. SVGData carries
	// the picture fallback when the editable chart writer cannot represent it.
	ChartSpec *types.DiagramSpec
	ChartPath string
	OffsetX   int64 // X position in EMU
	OffsetY   int64 // Y position in EMU
	ExtentCX  int64 // Width in EMU
	ExtentCY  int64 // Height in EMU
	Group     bool  // When true, wrap the emitted p:pic in a p:grpSp so PowerPoint treats it as a single selection target.
}

// ImageInsert describes an image file to embed in a slide as a p:pic element.
// Used by shape_grid cells with CellKindImage.
type ImageInsert struct {
	FocalPoint *types.ImageFocalPoint
	// BehindShapes keeps image-cell overlays and layers above their base picture.
	BehindShapes bool
	Path         string // File path to the image
	Alt          string // Alt text for accessibility
	Geometry     string // Frame preset: "" / "rect" or "ellipse" (circular headshots)
	Fit          string // Raster placement in the frame: "" / "cover" (crop to fill) or "contain" (whole picture, centred)
	OffsetX      int64  // X position in EMU
	OffsetY      int64  // Y position in EMU
	ExtentCX     int64  // Width in EMU
	ExtentCY     int64  // Height in EMU
	// SourcePath is the JSON pointer of the authored field this picture came
	// from (e.g. /slides/0/pattern/values/image). When the file cannot be
	// embedded the IMAGE_ASSET_UNAVAILABLE finding is addressed to it; empty
	// falls back to the slide's shape_grid path.
	SourcePath string
}

// ContentItem represents content to place in a placeholder.
type ContentItem struct {
	Heading        string
	PlaceholderID  string      // Target placeholder ID
	Type           ContentType // Type of content
	Value          any         // Type-specific value
	FontSize       int         // Font size override in hundredths of a point (e.g., 7200 = 72pt). 0 means no override.
	ParagraphSpace int         // Space before each paragraph after the first, in hundredths of a point. 0 keeps the template's spacing.
	VerticalAlign  string      // Optional bodyPr anchor for the item's text: "top", "center" or "bottom". Empty keeps the template's anchor.
	TextColor      string      // Optional theme scheme color for generated text runs (e.g., "accent2").
	Link           *LinkSpec   // Optional hyperlink on every text run in this item
	// ColumnHeader marks a body / body_2 bullet list on a slide_type
	// "comparison" slide: its first line always renders as the column header
	// (go-slide-creator-gndpw), not only when the header heuristic agrees.
	ColumnHeader bool
	// Plain writes a bullets / body_and_bullets list without template glyphs
	// or hanging indent (the author's plain: true, go-slide-creator-woreu).
	Plain bool
	// PullQuote sets the last paragraph of a text item (a quotation's
	// attribution line) smaller and secondary.
	PullQuote  bool
	linkMarker string // Temporary run relationship marker, resolved during slide writing
	// subtitleFrom is the 1-based index of the first paragraph of a subtitle
	// folded into this title (foldSubtitleIntoTitle); 0 for none.
	subtitleFrom int
}

// LinkSpec targets either an external URL or a slide in the same deck.
type LinkSpec struct {
	URL   string
	Slide int
}

type ShapeLink struct {
	Marker string
	Link   LinkSpec
}

// ContentType indicates the kind of content.
type ContentType string

const (
	ContentText            ContentType = "text"
	ContentSectionTitle    ContentType = "section_title"     // Section divider title (large, prominent text)
	ContentTitleSlideTitle ContentType = "title_slide_title" // Title slide ctrTitle (preserves template font/alignment)
	ContentBullets         ContentType = "bullets"
	ContentBodyAndBullets  ContentType = "body_and_bullets" // Body text followed by bullets
	ContentBodyAndLead     ContentType = "body_and_lead"    // Bold lead paragraph one step above density-sized supporting bullets
	ContentBulletGroups    ContentType = "bullet_groups"    // Grouped bullets with section headers
	ContentImage           ContentType = "image"
	ContentDiagram         ContentType = "diagram" // Unified diagram type (charts, infographics)
)

// AllContentTypes returns the sorted list of user-facing content types.
func AllContentTypes() []string {
	return []string{
		string(ContentBodyAndBullets),
		string(ContentBodyAndLead),
		string(ContentBulletGroups),
		string(ContentBullets),
		string(ContentDiagram),
		string(ContentImage),
		string(ContentTable),
		string(ContentText),
	}
}

// BodyAndBulletsContent represents body text followed by bullet points,
// with optional trailing body text after the bullets.
type BodyAndBulletsContent struct {
	Body         string   // Body text paragraph before bullets (no bullet marker)
	Bullets      []string // Bullet points (with bullet markers)
	TrailingBody string   // Body text paragraph after bullets (no bullet marker)
	// InheritLead keeps Body in the placeholder's own weight instead of bold.
	InheritLead bool
	// Plain writes the bullets without glyph or hanging indent.
	Plain bool
}

// BodyAndLeadContent represents a lead-in paragraph (thesis statement)
// followed by supporting bullets (evidence). The lead renders at 16pt bold;
// supporting bullets at 12pt regular.
type BodyAndLeadContent struct {
	Lead    string   // Lead-in paragraph (16pt bold, no bullet marker)
	Bullets []string // Supporting bullet points (12pt, with bullet markers)
}

// BulletGroupsContent represents grouped bullets with section headers.
// Each group has an optional header and a list of bullets beneath it.
// Body is always rendered before all groups (it is the intro text preceding
// the first section header/bullets in the markdown source).
// If TrailingBody is non-empty, it is rendered as a paragraph after the last group.
type BulletGroupsContent struct {
	Body         string        // Optional intro paragraph before the first group
	Groups       []BulletGroup // Ordered list of bullet groups
	TrailingBody string        // Optional concluding paragraph after the last group
	// Stacked keeps each group's header over its body whatever the count,
	// where three or more groups would run header and body in together.
	Stacked bool
}

// BulletGroup is an alias for types.BulletGroup.
// It represents a section with an optional header and bullet items.
type BulletGroup = types.BulletGroup

// GenerationResult contains the result of generation.
type GenerationResult struct {
	OutputPath       string                      // Path to generated file
	FileSize         int64                       // Size of generated file in bytes
	SlideCount       int                         // Number of slides created
	ContentHash      string                      // SHA-256 hex digest of the output file
	Warnings         []string                    // Non-fatal warnings
	ValidationErrors []*patterns.ValidationError // Structured validation errors (e.g. placeholder_not_found)
	Duration         time.Duration               // Time taken to generate
	MediaFailures    []MediaFailure              // Structured per-slide media errors (diagrams, images, tables)
	ContrastSwaps    []ContrastSwap              // WCAG contrast auto-fix color replacements
	FitFindings      []patterns.FitFinding       // Render-time fit findings (overflow, truncation, clamping)
}

// MediaFailure describes a media content item that failed to render on a slide.
// This enables callers to distinguish between informational warnings and actual
// content failures, allowing decisions about retry, fallback, or reporting.
type MediaFailure struct {
	SlideNum      int    // 1-based slide number
	PlaceholderID string // Target placeholder that failed
	ContentType   string // "diagram", "image", "table"
	DiagramType   string // e.g., "pie_chart", "timeline" (only for diagrams)
	Reason        string // Human-readable failure reason
	Fallback      string // What was done instead: "native_placeholder", "skipped"
}

// ImageContent represents image content to embed.
type ImageContent struct {
	FocalPoint *types.ImageFocalPoint
	Path       string             // File path to image
	Alt        string             // Alt text for accessibility
	Fit        string             // "cover" (default) or "contain" to retain all source evidence
	Bounds     *types.BoundingBox // Optional bounds override
	Caption    string             // Line set under the picture, inside its frame
}

// Generator defines the interface for PPTX generation.
// This interface enables dependency injection and mocking in tests.
type Generator interface {
	// Generate creates a PPTX file from the request.
	Generate(ctx context.Context, req GenerationRequest) (*GenerationResult, error)
}

// DefaultGenerator is the production implementation of Generator.
// It uses the package-level Generate function internally.
type DefaultGenerator struct{}

// NewGenerator creates a new DefaultGenerator instance.
func NewGenerator() *DefaultGenerator {
	return &DefaultGenerator{}
}

// Generate implements the Generator interface using the package-level Generate function.
func (g *DefaultGenerator) Generate(ctx context.Context, req GenerationRequest) (*GenerationResult, error) {
	return Generate(ctx, req)
}

// Generate creates a PPTX file from the request.
// AC1: Valid PPTX output
// AC2: Correct slide count
// AC9: Layout accuracy
//
// Performance optimization (C1 fix):
// This function uses single-pass ZIP generation, performing only ONE ZIP read
// and ONE ZIP write operation instead of the previous 3x read/write cycles.
func Generate(ctx context.Context, req GenerationRequest) (*GenerationResult, error) {
	startTime := time.Now()

	// Validate request
	if err := validateRequest(req); err != nil {
		return nil, fmt.Errorf("invalid request: %w", err)
	}

	// Use single-pass generation for optimal performance
	result, warnings, err := generateSinglePass(ctx, req)
	if err != nil {
		return nil, err
	}

	// Set duration (single-pass returns without duration set)
	result.Duration = time.Since(startTime)
	result.Warnings = warnings
	if req.NoWrite {
		return result, nil
	}

	// Compute content hash (SHA-256) of the output file for idempotency checks.
	if hash, hashErr := hashFile(req.OutputPath); hashErr == nil {
		result.ContentHash = hash
	}

	// Post-generation OOXML content validation
	if req.ValidateOutput {
		if ooxmlErrs := validateOutputOOXML(req.OutputPath); ooxmlErrs != nil {
			result.Warnings = append(result.Warnings, ooxmlErrs...)
		}
	}

	return result, nil
}

// hashFile returns the SHA-256 hex digest of the file at path.
func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// validateRequest checks that the request is valid.
func validateRequest(req GenerationRequest) error {
	if req.TemplatePath == "" {
		return fmt.Errorf("template path is required")
	}
	if req.OutputPath == "" && !req.NoWrite {
		return fmt.Errorf("output path is required")
	}
	if len(req.Slides) == 0 {
		return fmt.Errorf("at least one slide is required")
	}

	// Check template exists
	if _, err := os.Stat(req.TemplatePath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("template file not found: %s", req.TemplatePath)
		}
		return fmt.Errorf("cannot access template: %w", err)
	}
	if req.NoWrite {
		return nil
	}

	// Check output directory exists
	outputDir := filepath.Dir(req.OutputPath)
	if _, err := os.Stat(outputDir); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("output directory does not exist: %s", outputDir)
		}
		return fmt.Errorf("cannot access output directory: %w", err)
	}

	return nil
}

// createSlideFromLayout creates a slide XML struct from a layout XML template.
// masterPositions maps placeholder type/index to transforms from the slide master.
func createSlideFromLayout(layoutData []byte, slideNum int, masterPositions map[string]*transformXML) (*slideXML, error) {
	// Parse layout XML
	layoutData, err := localizeNativeQNameBindings(layoutData)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve layout namespaces: %w", err)
	}
	var layout slideLayoutXML
	if err := xml.Unmarshal(layoutData, &layout); err != nil {
		return nil, fmt.Errorf("failed to parse layout: %w", err)
	}

	// Resolve empty spPr transforms from slide master
	if masterPositions != nil {
		resolveEmptyTransforms(&layout.CommonSlideData.ShapeTree, masterPositions)
	}

	// Only placeholders belong on a slide. Layout decoration (labels, rules,
	// accent shapes) renders from the layout itself; copying it would paint a
	// degraded duplicate (no fill, rotation or style) over the original.
	phOnly := layout.CommonSlideData.ShapeTree.Shapes[:0:0]
	for _, shape := range layout.CommonSlideData.ShapeTree.Shapes {
		if shape.NonVisualProperties.NvPr.Placeholder != nil {
			phOnly = append(phOnly, shape)
		}
	}
	for i := range phOnly {
		if tb := phOnly[i].TextBody; tb != nil && tb.ListStyle != nil {
			tb.ListStyle.Inner = stripRelBlipFills(tb.ListStyle.Inner)
		}
	}
	layout.CommonSlideData.ShapeTree.Shapes = phOnly
	attachLayoutFrames(layout.CommonSlideData.ShapeTree.Shapes, layoutData)

	// Create slide XML structure from layout
	slide := &slideXML{
		XMLName: xml.Name{Space: "http://schemas.openxmlformats.org/presentationml/2006/main", Local: "sld"},
		CommonSlideData: commonSlideDataXML{
			Name:      fmt.Sprintf("Slide %d", slideNum),
			ShapeTree: layout.CommonSlideData.ShapeTree,
		},
		ColorMapOverride: colorMapOverrideXML{
			MasterColorMapping: masterColorMappingXML{},
		},
	}

	return slide, nil
}

// relBlipFillRE matches a picture fill (text blipFill) element.
var relBlipFillRE = regexp.MustCompile(`(?s)<(?:\w+:)?blipFill\b[^>]*>.*?</(?:\w+:)?blipFill>`)

// stripRelBlipFills removes picture fills from a copied lstStyle. The fill
// points at a relationship of the LAYOUT part; the slide has no such
// relationship, so the copy would dangle. The slide placeholder still inherits
// the fill from the layout's own lstStyle, so the look is kept
// (go-slide-creator-98j1d).
func stripRelBlipFills(inner string) string {
	if !strings.Contains(inner, "blipFill") {
		return inner
	}
	return relBlipFillRE.ReplaceAllStringFunc(inner, func(m string) string {
		if strings.Contains(m, "r:embed") || strings.Contains(m, "r:link") {
			return ""
		}
		return m
	})
}

// resolveEmptyTransforms fills in missing transforms from the slide master.
// In OOXML, when a layout's <p:spPr/> is empty, it inherits position from the master.
// We must explicitly copy the transform since we're creating a standalone slide.
func resolveEmptyTransforms(tree *shapeTreeXML, masterPositions map[string]*transformXML) {
	var emptyCount, resolvedCount, unresolvedCount int
	for i := range tree.Shapes {
		shape := &tree.Shapes[i]
		// Check if shape has empty spPr (no transform)
		if shape.ShapeProperties.Transform == nil {
			emptyCount++
			// Try multiple keys to find a match in the master
			keys := getPlaceholderKeys(shape)
			resolved := false
			for _, key := range keys {
				if masterXfrm, ok := masterPositions[key]; ok {
					// Copy the transform from the master
					shape.ShapeProperties.Transform = &transformXML{
						Offset: offsetXML{X: masterXfrm.Offset.X, Y: masterXfrm.Offset.Y},
						Extent: extentXML{CX: masterXfrm.Extent.CX, CY: masterXfrm.Extent.CY},
						Rot:    masterXfrm.Rot,
						FlipH:  masterXfrm.FlipH,
						FlipV:  masterXfrm.FlipV,
					}
					resolved = true
					resolvedCount++
					slog.Debug("resolved empty transform from master",
						slog.String("key_used", key),
						slog.Int64("offset_x", masterXfrm.Offset.X),
						slog.Int64("offset_y", masterXfrm.Offset.Y),
						slog.Int64("extent_cx", masterXfrm.Extent.CX),
						slog.Int64("extent_cy", masterXfrm.Extent.CY),
					)
					break
				}
			}
			if !resolved {
				unresolvedCount++
				slog.Debug("failed to resolve empty transform, shape will have zero bounds",
					slog.Any("keys_tried", keys),
					slog.Int("available_master_positions", len(masterPositions)),
				)
			}
		}
	}
	if emptyCount > 0 {
		slog.Debug("empty transform resolution summary",
			slog.Int("total_shapes", len(tree.Shapes)),
			slog.Int("empty_transforms", emptyCount),
			slog.Int("resolved", resolvedCount),
			slog.Int("unresolved", unresolvedCount),
		)
	}
}

// getPlaceholderKeys generates all possible lookup keys for a shape's placeholder.
// Returns keys in priority order: type, type+idx, idx
// This handles the OOXML inheritance where layouts may have only idx but masters have type+idx.
//
// Per OOXML spec ECMA-376 §19.3.1.36, a placeholder with no explicit type attribute
// defaults to type="body". We use this effective type for key generation so that
// implicit body placeholders (e.g., <p:ph idx="12"/>) match master entries keyed
// by "type:body".
func getPlaceholderKeys(shape *shapeXML) []string {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil {
		return nil
	}

	var keys []string

	// Determine effective type: empty means implicit body per OOXML spec
	effectiveType := ph.Type
	if effectiveType == "" {
		effectiveType = "body"
	}

	// Type-based key (highest priority)
	keys = append(keys, "type:"+effectiveType)

	// Combined type+index key (for exact matching)
	if ph.Index != nil {
		keys = append(keys, fmt.Sprintf("type:%s:idx:%d", effectiveType, *ph.Index))
	}

	// Index-based key (lowest priority)
	if ph.Index != nil {
		keys = append(keys, fmt.Sprintf("idx:%d", *ph.Index))
	}

	return keys
}

// XML structures for parsing and generating PPTX content
// Presentation and slide ID types are from internal/pptx package.

type slideXML struct {
	XMLName          xml.Name            `xml:"sld"`
	CommonSlideData  commonSlideDataXML  `xml:"cSld"`
	ColorMapOverride colorMapOverrideXML `xml:"clrMapOvr"`
}

type slideLayoutXML struct {
	XMLName         xml.Name           `xml:"sldLayout"`
	CommonSlideData commonSlideDataXML `xml:"cSld"`
}

type commonSlideDataXML struct {
	Name      string       `xml:"name,attr"`
	ShapeTree shapeTreeXML `xml:"spTree"`
}

type shapeTreeXML struct {
	NvGrpSpPr nvGrpSpPrXML `xml:"nvGrpSpPr"`
	GrpSpPr   grpSpPrXML   `xml:"grpSpPr"`
	Shapes    []shapeXML   `xml:"sp"`
}

// nvGrpSpPrXML is the non-visual group shape properties (required by OOXML).
type nvGrpSpPrXML struct {
	CNvPr      grpCNvPrXML      `xml:"cNvPr"`
	CNvGrpSpPr grpCNvGrpSpPrXML `xml:"cNvGrpSpPr"`
	NvPr       grpNvPrXML       `xml:"nvPr"`
}

type grpCNvPrXML struct {
	ID   uint32 `xml:"id,attr"`
	Name string `xml:"name,attr"`
}

type grpCNvGrpSpPrXML struct {
	// Empty - just needs to exist
}

type grpNvPrXML struct {
	// Empty - just needs to exist
}

// grpSpPrXML is the group shape properties with transform (required by OOXML).
// Note: XML tags use unprefixed names for parsing; namespace prefixes are added
// by fixOOXMLNamespaces during output.
type grpSpPrXML struct {
	Xfrm *grpXfrmXML `xml:"xfrm,omitempty"`
}

type grpXfrmXML struct {
	Off   grpOffXML `xml:"off"`
	Ext   grpExtXML `xml:"ext"`
	ChOff grpOffXML `xml:"chOff"`
	ChExt grpExtXML `xml:"chExt"`
}

// grpOffXML is for offset elements (off, chOff) which use x and y attributes.
type grpOffXML struct {
	X int64 `xml:"x,attr"`
	Y int64 `xml:"y,attr"`
}

// grpExtXML is for extent elements (ext, chExt) which use cx and cy attributes.
type grpExtXML struct {
	CX int64 `xml:"cx,attr"`
	CY int64 `xml:"cy,attr"`
}

type shapeXML struct {
	NonVisualProperties nonVisualPropertiesXML `xml:"nvSpPr"`
	ShapeProperties     shapePropertiesXML     `xml:"spPr"`
	TextBody            *textBodyXML           `xml:"txBody,omitempty"`

	// layoutFrame is the layout's raw geometry / outline for a placeholder;
	// it never marshals (the slide inherits it) and feeds pictures that fill
	// the placeholder.
	layoutFrame *layoutFrame `xml:"-"`

	// promptsDate records that the layout prompts a date field in this
	// placeholder (a body placeholder the designer set aside for the date).
	promptsDate bool `xml:"-"`

	// textPlanned records that a planning step (the cover byline) wrote this
	// placeholder's text: the sweep for unmapped placeholders leaves it.
	textPlanned bool `xml:"-"`

	// growsWithText records that the layout's bodyPr was spAutoFit (the box
	// grows with its text) before the element was stripped for fitting.
	growsWithText bool `xml:"-"`

	// bodySourceHPt is the size the template drew the body text at, before the
	// density policy raised it; peers are compared by it.
	bodySourceHPt int `xml:"-"`

	// masterBullets is the bodyStyle levels of the slide master that draw a
	// bullet glyph; nil when unknown. A list slot on a layout whose own level
	// says buNone takes the template's glyph from here.
	masterBullets map[int]template.MasterBulletLevel `xml:"-"`
}

type nonVisualPropertiesXML struct {
	ConnectionNonVisual connectionNonVisualXML `xml:"cNvPr"`
	NonVisualShape      nonVisualShapeXML      `xml:"cNvSpPr"`
	NvPr                nvPrXML                `xml:"nvPr"`
}

type nvPrXML struct {
	Placeholder *placeholderXML `xml:"http://schemas.openxmlformats.org/presentationml/2006/main ph,omitempty"`
}

type connectionNonVisualXML struct {
	ID   uint32 `xml:"id,attr"`
	Name string `xml:"name,attr"`
}

type nonVisualShapeXML struct {
	TxBox bool `xml:"txBox,attr,omitempty"`
}

type placeholderXML struct {
	Type            string `xml:"type,attr,omitempty"`
	Index           *int   `xml:"idx,attr,omitempty"`
	HasCustomPrompt string `xml:"hasCustomPrompt,attr,omitempty"`
}

// shapePropertiesXML represents shape properties including transform.
// Note: XML tags use unprefixed names for parsing; namespace prefixes are added
// by fixOOXMLNamespaces during output.
type shapePropertiesXML struct {
	Transform *transformXML `xml:"xfrm,omitempty"`
}

type transformXML struct {
	// Rot (60000ths of a degree), FlipH and FlipV are carried because a slide
	// xfrm replaces the layout's as a unit: dropping them un-rotates a
	// placeholder the layout rotates (go-slide-creator-y2le2).
	Rot    int64     `xml:"rot,attr,omitempty"`
	FlipH  bool      `xml:"flipH,attr,omitempty"`
	FlipV  bool      `xml:"flipV,attr,omitempty"`
	Offset offsetXML `xml:"off"`
	Extent extentXML `xml:"ext"`

	// fontSize is the text size, in hundredths of a point, the template's own
	// footer placeholder declares for this slot; 0 means none. It is carried
	// on footer slot positions only and never serialized.
	fontSize int

	// ink and align are the text colour and horizontal alignment the
	// template's own footer placeholder declares for this slot (layout first,
	// then master); the zero value means none declared. Like fontSize they are
	// carried on footer slot positions only and never serialized
	// (go-slide-creator-ruub9).
	ink   footerInk
	align string

	// defaulted marks a footer slot the engine computed because the master and
	// layout declare no footer placeholders at all (computeDefaultFooterPositions).
	// Only such a slot gets an engine-drawn date box (go-slide-creator-0zvip).
	defaulted bool
}

// offsetXML represents position offset using x and y attributes.
type offsetXML struct {
	X int64 `xml:"x,attr"`
	Y int64 `xml:"y,attr"`
}

// extentXML represents extent/size using cx and cy attributes.
type extentXML struct {
	CX int64 `xml:"cx,attr"`
	CY int64 `xml:"cy,attr"`
}

type textBodyXML struct {
	BodyProperties *bodyPropertiesXML `xml:"bodyPr,omitempty"`
	ListStyle      *listStyleXML      `xml:"lstStyle,omitempty"`
	Paragraphs     []paragraphXML     `xml:"p"`
}

// bodyPropertiesXML preserves the raw XML content of body properties.
// Attributes are explicitly declared so they survive XML round-tripping;
// innerxml captures child elements (normAutofit, noAutofit, etc.).
type bodyPropertiesXML struct {
	Wrap      string `xml:"wrap,attr,omitempty"`      // Text wrapping: "square" (word wrap) or "none"
	LIns      *int64 `xml:"lIns,attr,omitempty"`      // Left inset in EMU
	RIns      *int64 `xml:"rIns,attr,omitempty"`      // Right inset in EMU
	TIns      *int64 `xml:"tIns,attr,omitempty"`      // Top inset in EMU
	BIns      *int64 `xml:"bIns,attr,omitempty"`      // Bottom inset in EMU
	Anchor    string `xml:"anchor,attr,omitempty"`    // Vertical anchor: "t", "ctr", "b"
	AnchorCtr string `xml:"anchorCtr,attr,omitempty"` // Center anchor: "0" or "1"
	RtlCol    string `xml:"rtlCol,attr,omitempty"`    // RTL columns: "0" or "1"
	Vert      string `xml:"vert,attr,omitempty"`      // Text direction: "horz", "vert", etc.
	Inner     string `xml:",innerxml"`
}

// listStyleXML preserves the raw XML content of list styles.
// We use innerxml to preserve styling from the layout without parsing every detail.
type listStyleXML struct {
	Inner string `xml:",innerxml"`
}

type paragraphXML struct {
	// Match local names when decoding DrawingML. Literal "a:" tags silently
	// drop native properties/runs because encoding/xml resolves the prefix.
	// fixOOXMLNamespaces adds the DrawingML prefixes when writing the slide.
	Properties *paragraphPropertiesXML `xml:"pPr,omitempty"`
	Runs       []runXML                `xml:"r"`
	EndParaRPr *endParaRPrXML          `xml:"endParaRPr,omitempty"`
}

// paragraphPropertiesXML preserves paragraph properties including the level attribute.
// The Level attribute (lvl) is critical for bullet inheritance from slide master styles.
// Inner captures any child elements (buChar, buFont, etc.) using innerxml.
type paragraphPropertiesXML struct {
	Level  *int   `xml:"lvl,attr,omitempty"`    // Bullet level (0-8), nil if not set
	MarL   *int   `xml:"marL,attr,omitempty"`   // Left margin in EMU, nil inherits from bodyStyle
	MarR   *int   `xml:"marR,attr,omitempty"`   // Right margin in EMU (title line balancing), nil inherits
	Indent *int   `xml:"indent,attr,omitempty"` // First-line indent in EMU, nil inherits from bodyStyle
	Algn   string `xml:"algn,attr,omitempty"`   // Paragraph alignment: "l", "ctr", "r", "just"
	Inner  string `xml:",innerxml"`             // Child elements (preserved verbatim)
}

type runXML struct {
	RunProperties *runPropertiesXML `xml:"rPr,omitempty"`
	Text          string            `xml:"t"`
	// Break marks a line break inside a paragraph: it is written as <a:br>
	// carrying RunProperties (DrawingML has no line break inside a:t). Text
	// holds "\n" so measuring code reads the break as a line feed.
	Break bool `xml:"-"`
}

// plainRunXML is runXML without its MarshalXML method, for the default encoding.
type plainRunXML runXML

// lineBreakXML is the <a:br> element.
type lineBreakXML struct {
	RunProperties *runPropertiesXML `xml:"rPr,omitempty"`
}

// MarshalXML writes a Break run as <br> and any other run as <r>.
func (r runXML) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if r.Break {
		start.Name = xml.Name{Local: "br"}
		return e.EncodeElement(lineBreakXML{RunProperties: r.RunProperties}, start)
	}
	return e.EncodeElement(plainRunXML(r), start)
}

// runPropertiesXML preserves run properties including the language attribute.
// The Lang attribute is needed for proper text rendering. Inner captures any
// child elements (solidFill, latin font, etc.) using innerxml.
// Bold and Italic are used for inline <b>bold</b> and <i>italic</i> formatting.
type runPropertiesXML struct {
	Lang      string `xml:"lang,attr,omitempty"`     // Language code (e.g., "en-US")
	FontSize  string `xml:"sz,attr,omitempty"`       // Font size in hundredths of a point (e.g., "7200" = 72pt)
	Bold      string `xml:"b,attr,omitempty"`        // Bold flag: "1" for bold, omit otherwise
	Italic    string `xml:"i,attr,omitempty"`        // Italic flag: "1" for italic, omit otherwise
	Underline string `xml:"u,attr,omitempty"`        // Underline style: "sng" for single, omit otherwise
	Baseline  string `xml:"baseline,attr,omitempty"` // Baseline shift in thousandths of a percent: "30000" superscript, "-25000" subscript
	Caps      string `xml:"cap,attr,omitempty"`      // Capitalization: "small" for small-caps, "all" for all-caps
	Spacing   string `xml:"spc,attr,omitempty"`      // Letter spacing in hundredths of a point (e.g. "72" = +0.72pt)
	Inner     string `xml:",innerxml"`               // Child elements (preserved verbatim)
}

// endParaRPrXML preserves end paragraph run properties (used by OOXML for cursor styling).
// The Lang attribute is required by ECMA-376 §19.3.1.33 for every <a:p> element.
type endParaRPrXML struct {
	Lang  string `xml:"lang,attr,omitempty"` // Language code (e.g., "en-US")
	Inner string `xml:",innerxml"`
}

// emptyParagraph returns a spec-compliant empty paragraph with the required
// <a:endParaRPr lang="en-US"/> element (ECMA-376 §19.3.1.33).
// Use this instead of bare paragraphXML{} to avoid triggering PowerPoint repair.
func emptyParagraph() paragraphXML {
	return paragraphXML{
		EndParaRPr: &endParaRPrXML{Lang: "en-US"},
	}
}

type colorMapOverrideXML struct {
	MasterColorMapping masterColorMappingXML `xml:"masterClrMapping"`
}

type masterColorMappingXML struct {
}

// Picture XML types for image embedding are defined in internal/pptx package.
