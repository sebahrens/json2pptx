package generator

import (
	"archive/zip"
	"context"
	"maps"
	"os"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
)

// ZipContext holds ZIP I/O state for single-pass generation.
// Responsible for template reading and output writing operations.
type ZipContext struct {
	templateReader *zip.ReadCloser
	templateIndex  utils.ZipIndex // O(1) filename lookups into templateReader
	templatePath   string
	// Borrowed lazily from templateReader when a table needs template style
	// resolution or definition lookup; both reads use the same ZIP snapshot.
	tableStyleReader *template.Reader
	outputWriter     *zip.Writer
	outputFile       *os.File
	tmpPath          string
	outputPath       string
	// noWrite discards the archive instead of creating a file
	// (GenerationRequest.NoWrite).
	noWrite bool
	// beforeCommit vets the finished temporary archive before the rename.
	beforeCommit func(tempPath string) error
}

// LogoZone describes a rectangular area occupied by a template logo.
// When a small decorative image (typically a company logo) is detected in the
// top-left corner of a slide layout, its bounding box is recorded here so that
// title and diagram content can be shifted to avoid visual overlap.
// All values are in EMUs (English Metric Units).
type LogoZone struct {
	Right  int64 // Right edge X of the logo (X + Width)
	Bottom int64 // Bottom edge Y of the logo (Y + Height)
}

// SlideContext holds slide tracking state for single-pass generation.
// Responsible for managing existing and new slides.
type SlideContext struct {
	existingSlides          int
	excludeTemplateSlides   bool                                          // When true, template slides are excluded from output
	slideWidth              int64                                         // Slide width in EMU (from presentation.xml <p:sldSz>)
	slideHeight             int64                                         // Slide height in EMU (from presentation.xml <p:sldSz>)
	templateSlideData       map[int]*slideXML                             // existing slides that might need modification
	contentTitles           []contentTitleRecord                          // fitted content titles, equalized after the last slide (title_wrap.go)
	newSlideData            map[int][]byte                                // newly created slides
	slideSpecs              []SlideSpec                                   // specs for new slides
	slideContentMap         map[int]SlideSpec                             // slideNum -> content
	shapeGridBackgrounds    map[int]string                                // slideNum -> effective canvas for transparent grid cells
	coverPlans              map[int]*coverPlan                            // slideNum -> accent band and byline drawn on a title slide
	navigatorPlans          map[int]*navigatorPlan                        // slideNum -> framework navigator drawn above the title
	slideRelIDs             map[int]string                                // slideNum -> relationship ID (e.g., "rId15")
	masterBulletLevelCache  map[string]int                                // masterPath -> first bullet level (cached)
	masterBulletsCache      map[string]map[int]template.MasterBulletLevel // masterPath -> bullet-drawing bodyStyle levels (cached)
	slideNotes              map[int]string                                // slideNum -> speaker notes text (only for slides with notes)
	slideSources            map[int]string                                // slideNum -> source attribution text (only for slides with source)
	slideCaptions           map[int][]pictureCaption                      // slideNum -> picture captions to write
	slideTakeaways          map[int]string                                // slideNum -> takeaway / "so what" headline (only for slides with takeaway)
	tableInserts            map[int][]tableInsert                         // slideNum -> table XML inserts (replaces placeholder shapes)
	panelShapeInserts       map[int][]panelShapeInsert                    // slideNum -> native panel shape inserts (replaces placeholder shapes)
	nativeShapeSources      []nativeShapeSource                           // shape-id ranges of native diagram groups, for refusal paths
	logoZones               map[string]*LogoZone                          // per-layout logo zones (key = layout basename, e.g. "slideLayout1"); nil if no logos detected
	footerConfig            *FooterConfig                                 // Footer configuration (nil = disabled)
	footerLineResolved      bool                                          // resolveFooterLineForDeck has run
	footerPlacementCache    map[string]footerPlacement                    // layoutID -> how its footer chrome is produced
	masterDeclaresFooters   map[string]bool                               // masterPath -> some layout on it declares a footer placeholder
	footerPlaceholderRefs   map[int][]footerPlaceholderRef                // slideNum -> footer placeholders the slide carries from a filling layout
	footerPositionsByLayout map[string]map[string]*transformXML           // layoutID -> ("dt"/"ftr"/"sldNum" -> position)
	footerObstaclesByLayout map[string][]footerObstacle                   // layoutID -> inherited visible artwork
	slideBgMedia            map[int]mediaRel                              // slideNum -> background image media relationship
	themeFontName           string                                        // Theme body font (e.g. "Franklin Gothic Book") for text fitting
	profile                 *template.TemplateProfile                     // Template profile (per-layout chrome geometry); nil when the template could not be profiled
}

// tableInsert tracks a table that replaces a placeholder shape.
type tableInsert struct {
	placeholderIdx  int    // Shape index to remove
	graphicFrameXML string // Complete <p:graphicFrame> XML to insert
	name            string // Frame name (the authored placeholder id); empty: "Table <n>"
}

// panelShapeInsert tracks a native panel shape group that replaces a placeholder shape.
type panelShapeInsert struct {
	fallbackLabel string
	// frame is the frame scale the group is written at: it is laid out and
	// rendered in the reference frame (bounds are reference bounds) and its XML
	// multiplied by this when finalised; 0 or 1 is the unscaled frame
	// (go-slide-creator-8gvch).
	frame          float64
	placeholderIdx int               // Shape index to remove
	bounds         types.BoundingBox // Placeholder EMU bounds
	panels         []nativePanelData // Parsed panel data
	groupXML       string            // Populated during finalizePanelGroupXML()
	altText        string            // Alt text for the group's cNvPr descr (from the DiagramSpec)
	contentPath    string            // Authored JSON path of the diagram (/slides/N/content/J/diagram_value)
	diagramType    string            // DiagramSpec.Type the group draws
	kind           nativeKind        // Which native diagram the group is (zero: column panels)
	nineBoxTints   []taxonomyTint    // Semantic score-band fills for Nine Box Talent
	valueChainMeta valueChainMeta    // Metadata for value chain layout (primary/support counts, margin)
	// fitBudget is what the diagram's region holds at the authored size,
	// measured only for a layout that had to shrink its text; nil otherwise.
	fitBudget *nativeFitBudget
	// taxonomyTints are the per-cell fills for a taxonomy framework (SWOT /
	// PESTEL / BMC), resolved at registration where the diagram spec — and so
	// any authored style.colors — is still in hand (go-slide-creator-w0kj).
	taxonomyTints []taxonomyTint
	// authoredTints are the diagram's style.colors, for the builders that
	// take their surface from nativeSurface (panel family, kpi_dashboard,
	// value_chain); empty means the neutral default (go-slide-creator-amtkg).
	authoredTints    []taxonomyTint
	processFlowMeta  processFlowMeta  // Metadata for process flow layout
	heatmapMeta      heatmapMeta      // Metadata for heatmap layout (rows, cols)
	houseDiagramMeta houseDiagramMeta // Metadata for house diagram layout (floor structure)
}

// nativePanelData holds parsed data for a single panel in a native panel shape group.
type nativePanelData struct {
	title string // Panel title
	body  string // May contain \n and "- " bullets
	value string // Hero value for stat_cards mode (e.g., "10%", "$1.2M")

	// deltaTone says how a kpi_dashboard metric's delta reads: kpiDeltaGood,
	// kpiDeltaBad, or "" to judge it by the arrow it starts with (up is
	// good), which is what a metric with no good_direction does.
	deltaTone string

	// iconSVG holds resolved SVG markup for the panel icon (bundled name, inline
	// svg_data, or external file). It is embedded as a native OOXML SVG image
	// (asvg:svgBlip + transparent stub) — never rasterized to PNG. nil means the
	// panel has no icon. iconAlt is the accessibility description.
	iconSVG []byte
	iconAlt string
}

// MediaContext holds media tracking state for single-pass generation.
// Responsible for managing image files, extensions, and relationships.
type MediaContext struct {
	media           *pptx.MediaAllocator
	mediaFiles      map[string]string  // image path -> media filename
	usedExtensions  map[string]bool    // image extensions for Content_Types.xml
	slideRelUpdates map[int][]mediaRel // slideNum -> relationships to add
	stencils        stencilState       // rendered stencils per slide (stencil_render.go)

	// pictureFrames records the final frame of every authored content image
	// per slide, so footer chrome can stand down where a photo covers the
	// footer band (go-slide-creator-3bph8). Lazily allocated.
	pictureFrames map[int][]types.BoundingBox
	// pictureSources are the placed raster pictures whose pixels can be read,
	// by slide; chromeOverPictureInk is the footer colour chosen for a slide
	// whose picture reaches the footer band ("" keeps the inherited one)
	// (go-slide-creator-ruub9).
	pictureSources       map[int][]pictureSource
	chromeOverPictureInk map[int]string

	// tableStyleIDsUsed tracks the resolved <a:tableStyleId> GUIDs referenced
	// by rendered tables. Used to synthesize a populated ppt/tableStyles.xml so
	// strict OOXML readers (e.g. LibreOffice) see at least a stub <a:tblStyle>
	// for every referenced GUID rather than a bare <a:tblStyleLst def="..."/>.
	tableStyleIDsUsed map[string]bool
}

// SVGContext holds SVG conversion state for single-pass generation.
// Responsible for SVG conversion strategies and native SVG handling.
type SVGContext struct {
	svgConverter     *SVGConverter // SVG converter with configured strategy
	svgCleanupFuncs  []func()      // cleanup functions for converted SVG temp files
	nativeSVGInserts map[int][]nativeSVGInsert
}

// SecurityContext holds security-related configuration.
type SecurityContext struct {
	allowedImagePaths []string // allowed base paths for image loading
}

// ChartContext holds chart rendering state.
type ChartContext struct {
	// Theme colors from template for chart styling
	themeColors []types.ThemeColor

	// layoutThemes holds, by layout ID, the own theme of each layout whose
	// master names a different theme part than the primary master
	// (go-slide-creator-m6wue); nil for a single-theme template.
	layoutThemes map[string]slideTheme

	// whiteTextSafeHex is the set of uppercase hex colors (e.g., "#4472C4")
	// for accent colors that the template certifies as safe for white text.
	// Used by enforceShapeGridContrast to skip auto-fixing white/lt1 text
	// on these fills.
	whiteTextSafeHex map[string]bool

	// dataPalette is an ordered list of hex colors for chart series.
	// Resolved from TemplateMetadata.DataPalette (scheme names → hex) at init time.
	// When non-empty, passed to svggen StyleSpec.DataPalette to override accent ordering.
	dataPalette []string

	// semanticAccents maps roles such as positive, negative, and neutral to
	// template scheme colors. Native diagrams use this instead of guessing
	// that a positional accent has a universal meaning.
	semanticAccents map[string]string

	// nativeChart tracks the native chart parts of a chart_output "native" run.
	nativeChart nativeChartState

	// themeOverride contains per-deck color/font overrides from frontmatter.
	// Applied after template theme is parsed, before chart rendering.
	themeOverride *types.ThemeOverride

	// strictFit controls how chart/diagram fit findings affect generation.
	// Threaded to svggen via RequestEnvelope.Output.StrictFit.
	strictFit string
}

// OutputContext holds output tracking state.
type OutputContext struct {
	// Files that need modification
	modifiedFiles map[string][]byte // path -> content

	// dropParts lists the template ZIP entries (parts and .rels) that are not
	// copied when the template's sample slides are excluded; see
	// planTemplateParts.
	dropParts map[string]bool

	// Synthetic layout files from SynthesisManifest.
	// Maps ZIP paths (e.g., "ppt/slideLayouts/slideLayout99.xml") to XML bytes.
	// Checked before the template ZIP in readLayoutFile and getMasterPositionsForLayout.
	syntheticFiles map[string][]byte
	// syntheticIDs caches the sldLayoutId allocated per synthetic layout.
	syntheticIDs map[string]int64

	// notesMaster is the notes master every notes slide relates to, set by
	// prepareNotesMaster when the deck has speaker notes
	// (go-slide-creator-s1uvj.28).
	notesMaster *notesMasterState

	// Warnings accumulated during generation
	warnings []string

	// Structured validation errors emitted during generation (e.g. placeholder_not_found)
	validationErrors []*patterns.ValidationError

	// Structured media failures (diagrams, images, tables that failed to render)
	mediaFailures []MediaFailure

	// Contrast swaps recorded during WCAG text contrast enforcement
	contrastSwaps []ContrastSwap

	// chromeColorCache memoizes the chrome-contrast verdict per layout, since
	// one layout backs many slides (go-slide-creator-hln7).
	chromeColorCache map[string]chromeVerdict

	// layoutStaticTextCache memoizes the static (non-placeholder) texts a
	// layout shows, per layout (go-slide-creator-pew5q).
	layoutStaticTextCache map[string]map[string]bool

	// Render-time fit findings emitted during generation
	fitFindings []patterns.FitFinding

	// readabilityEvidence keeps the measured size behind a grid readability
	// refusal, keyed by finding path. The refusal finding carries no fix, so
	// without this the numbers survive only as prose (go-slide-creator-b7qqg.4).
	readabilityEvidence map[string]ReadabilityEvidence
}

// singlePassContext holds all state needed for single-pass ZIP generation.
//
// The struct embeds focused sub-contexts to maintain single responsibility:
//   - ZipContext: ZIP I/O operations
//   - SlideContext: Slide tracking and manipulation
//   - MediaContext: Media file management
//   - SVGContext: SVG conversion and embedding
//   - SecurityContext: Security configuration
//   - ChartContext: Chart rendering
//   - OutputContext: Output files and warnings
type singlePassContext struct {
	// busyBackgroundReported is set once the deck's busy-background finding
	// (CONTENT_OVER_CHROME at /slides) has been emitted.
	busyBackgroundReported bool

	// lang is the deck's resolved text language (resolveLanguage), written in
	// place of the default on every part the generator builds.
	lang string

	// corners is the template's box corner style, applied to the boxes of
	// native diagrams and the other chrome the generator draws.
	corners types.CornerStyle

	inheritedStyleCache map[string]*template.InheritedTextStyles
	ctx                 context.Context // propagated from Generate() for cancellation and timeouts
	ZipContext
	SlideContext
	MediaContext
	SVGContext
	SecurityContext
	ChartContext
	OutputContext
	TitleFitContext
}

// newSinglePassContext creates a new singlePassContext with initialized maps.
func newSinglePassContext(outputPath string, slides []SlideSpec, allowedPaths []string, excludeTemplateSlides bool, syntheticFiles map[string][]byte) *singlePassContext {
	return &singlePassContext{
		ZipContext: ZipContext{
			outputPath: outputPath,
		},
		SlideContext: SlideContext{
			slideSpecs:             slides,
			excludeTemplateSlides:  excludeTemplateSlides,
			templateSlideData:      make(map[int]*slideXML),
			newSlideData:           make(map[int][]byte),
			slideContentMap:        make(map[int]SlideSpec),
			shapeGridBackgrounds:   make(map[int]string),
			slideRelIDs:            make(map[int]string),
			masterBulletLevelCache: make(map[string]int),
			masterBulletsCache:     make(map[string]map[int]template.MasterBulletLevel),
			slideNotes:             make(map[int]string),
			slideSources:           make(map[int]string),
			slideCaptions:          make(map[int][]pictureCaption),
			slideTakeaways:         make(map[int]string),
			tableInserts:           make(map[int][]tableInsert),
			panelShapeInserts:      make(map[int][]panelShapeInsert),
			slideBgMedia:           make(map[int]mediaRel),
		},
		MediaContext: MediaContext{
			media:             pptx.NewMediaAllocator(),
			mediaFiles:        make(map[string]string),
			usedExtensions:    make(map[string]bool),
			slideRelUpdates:   make(map[int][]mediaRel),
			tableStyleIDsUsed: make(map[string]bool),
		},
		SVGContext: SVGContext{
			nativeSVGInserts: make(map[int][]nativeSVGInsert),
		},
		SecurityContext: SecurityContext{
			allowedImagePaths: allowedPaths,
		},
		ChartContext: ChartContext{},
		OutputContext: OutputContext{
			modifiedFiles: make(map[string][]byte),
			// A copy: generation adds parts (notes master, table styles,
			// patched themes) and the request's map is shared by every
			// render of a template (go-slide-creator-xq3bo).
			syntheticFiles: maps.Clone(syntheticFiles),
		},
	}
}

// mediaRel represents a media relationship to add.
// For streaming ZIP writes, it supports both file paths and in-memory byte data.
// This eliminates temp file creation for charts, keeping memory bounded.
type mediaRel struct {
	behindRawShapes bool
	imagePath       string // File path (used when data is nil)
	mediaFileName   string
	chartPart       int    // >0: a native chart part number (no picture; see native_chart.go)
	data            []byte // Direct byte data (used for charts, eliminates temp files)

	// Alt text for accessibility (cNvPr/@descr)
	description string

	// Position/size for p:pic element insertion (from placeholder)
	offsetX, offsetY   int64
	extentCX, extentCY int64

	// Relationship ID (allocated during write)
	relID string

	// Shape ID for p:pic element (allocated during write)
	shapeID uint32

	// Placeholder index to remove from slide (required for p:pic insertion)
	placeholderIdx int

	// crop optionally cover-crops the picture into its frame instead of
	// stretching it. Nil means no crop was needed or could be computed.
	crop *pptx.SrcRect

	// geometry is the picture frame's preset shape ("" = rect).
	geometry string

	// origin is the picture placeholder the picture fills: its identity,
	// rotation, mask and outline (zero for a free picture).
	origin pictureOrigin
}

// nativeSVGInsert tracks a native SVG+PNG insert for a slide.
// This is used for native SVG embedding (both external SVG images and svggen-rendered charts).
type nativeSVGInsert struct {
	// File paths (for external SVG images loaded from disk)
	svgPath string // Path to original SVG file
	pngPath string // Path to generated PNG fallback

	// Byte data (for svggen-rendered charts/diagrams — in-memory, no temp files)
	svgData []byte // SVG XML content
	pngData []byte // PNG fallback image

	// Media filenames in ZIP
	svgMediaFile string // e.g., "image1.svg"
	pngMediaFile string // e.g., "image2.png"

	// Relationship IDs (allocated during writeOutput)
	svgRelID string
	pngRelID string

	// Alt text for accessibility (cNvPr/@descr)
	description string

	// Shape position/size (from placeholder)
	offsetX, offsetY   int64
	extentCX, extentCY int64
	crop               *pptx.SrcRect
	geometry           string
	// origin keeps a picture placeholder's p:ph link, rotation, flips, custom
	// geometry and outline on the native SVG picture, as for raster pictures.
	origin pictureOrigin

	// Shape ID (allocated during writeOutput)
	shapeID uint32

	// Placeholder to remove from slide
	placeholderIdx int
	// Placeholder-backed images belong below native text. Shape-grid icons and
	// other explicit overlays remain above their cells.
	behindText bool

	// When true, the emitted p:pic is wrapped in a p:grpSp so PowerPoint treats
	// the SVG as a single selection target. Set by callers that want grouping
	// (e.g., shape_grid diagram cells with cell.Group=true).
	group bool
}

// transparentPNG1x1 is a minimal 1x1 transparent PNG image (67 bytes).
// Used as the OOXML a:blip fallback reference when native SVG embedding is active.
// The OOXML spec requires a:blip r:embed to reference a valid image, but PowerPoint
// 2016+ renders the asvg:svgBlip extension instead. This avoids rasterizing each
// diagram just to produce a never-displayed fallback PNG.
var transparentPNG1x1 = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, // PNG signature
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52, // IHDR chunk
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, // 1x1
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, // RGBA, CRC
	0x89,
	0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54, // IDAT chunk
	0x78, 0x9c, 0x62, 0x00, 0x00, 0x00, 0x02, 0x00, // zlib compressed
	0x01, 0xe5, 0x27, 0xde, 0xfc,
	0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, // IEND chunk
	0xae, 0x42, 0x60, 0x82,
}

// iconFallbackPNGSizePx is the longer-side pixel size of the rasterized PNG
// fallback emitted alongside shape_grid icon SVGs.
const iconFallbackPNGSizePx = 128

// iconFallbackPNG rasterizes a (small) icon SVG into a real PNG fallback for
// the a:blip reference, so viewers that ignore the asvg:svgBlip extension
// still show the icon. Diagram cells use SVGConverter.RasterizeBytesToPNG
// instead because this in-process renderer drops svggen chart text. Falls
// back to transparentPNG1x1 when the icon cannot be parsed or rasterized.
func iconFallbackPNG(svgData []byte) []byte {
	if len(svgData) == 0 {
		return transparentPNG1x1
	}
	png, err := svggen.RasterizeSVGToPNG(svgData, iconFallbackPNGSizePx)
	if err != nil || len(png) == 0 {
		return transparentPNG1x1
	}
	return png
}

// allocSVGPNGPair allocates a paired SVG+PNG media filename slot via the MediaAllocator.
// sourceID should uniquely identify the content (e.g., "chart-slide3-idx2").
// Returns (svgMediaFile, pngMediaFile) basenames like ("image5.svg", "image6.png").
func (ctx *singlePassContext) allocSVGPNGPair(sourceID string) (svgMediaFile, pngMediaFile string) {
	svgPath := ctx.media.Allocate("svg", sourceID+":svg")
	pngPath := ctx.media.Allocate("png", sourceID+":png")
	ctx.usedExtensions["svg"] = true
	ctx.usedExtensions["png"] = true
	return pptx.MediaFilename(svgPath), pptx.MediaFilename(pngPath)
}

// allocPNG allocates a single PNG media filename slot via the MediaAllocator.
// Returns the basename like "image5.png".
func (ctx *singlePassContext) allocPNG(sourceID string) string {
	mediaPath := ctx.media.AllocatePNG(sourceID)
	ctx.usedExtensions["png"] = true
	return pptx.MediaFilename(mediaPath)
}

// allocPNGForFile allocates a media filename for an image file path, with deduplication.
// If the same file path was already allocated, returns the existing filename.
// Returns the basename like "image5.png".
func (ctx *singlePassContext) allocPNGForFile(imagePath string) string {
	if existing, present := ctx.mediaFiles[imagePath]; present {
		return existing
	}
	ext, err := rasterMediaExtension(imagePath)
	if err != nil {
		return ""
	}
	mediaPath := ctx.media.Allocate(strings.TrimPrefix(ext, "."), "file:"+imagePath)
	mediaFileName := pptx.MediaFilename(mediaPath)
	ctx.mediaFiles[imagePath] = mediaFileName

	extLower := strings.TrimPrefix(strings.ToLower(ext), ".")
	ctx.usedExtensions[extLower] = true
	return mediaFileName
}

// getPlaceholderBounds extracts bounds from shape transform or uses explicit bounds.
func getPlaceholderBounds(shape *shapeXML, explicitBounds *types.BoundingBox) types.BoundingBox {
	var placeholderBounds types.BoundingBox
	if shape.ShapeProperties.Transform != nil {
		placeholderBounds = types.BoundingBox{
			X:      shape.ShapeProperties.Transform.Offset.X,
			Y:      shape.ShapeProperties.Transform.Offset.Y,
			Width:  shape.ShapeProperties.Transform.Extent.CX,
			Height: shape.ShapeProperties.Transform.Extent.CY,
		}
	}
	if explicitBounds != nil {
		placeholderBounds = *explicitBounds
	}
	return placeholderBounds
}
