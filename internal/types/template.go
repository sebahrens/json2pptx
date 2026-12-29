package types

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// MetadataVersion constants define supported template metadata schema versions.
// Version history:
//   - v1.0: Initial version with basic metadata (name, description, author, tags)
const (
	// MetadataVersionCurrent is the current metadata schema version.
	MetadataVersionCurrent = "1.0"

	// MetadataVersionMin is the minimum supported metadata schema version.
	MetadataVersionMin = "1.0"
)

// TemplateMetadata contains versioned metadata for a PowerPoint template.
// This is stored as JSON in ppt/go-slide-creator-metadata.json within the PPTX.
type TemplateMetadata struct {
	// Version is the metadata schema version (e.g., "1.0").
	// Required field - templates without version are considered v1.0.
	Version string `json:"version"`

	// Name is the template display name (e.g., "Corporate Presentation").
	Name string `json:"name,omitempty"`

	// Description provides details about the template's purpose and style.
	Description string `json:"description,omitempty"`

	// Author identifies who created the template.
	Author string `json:"author,omitempty"`

	// Tags are keywords for template categorization and search.
	Tags []string `json:"tags,omitempty"`

	// CreatedAt is when the template was first created.
	CreatedAt *time.Time `json:"created_at,omitempty"`

	// UpdatedAt is when the template was last modified.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`

	// AspectRatio overrides auto-detected ratio (e.g., "16:9", "4:3").
	AspectRatio string `json:"aspect_ratio,omitempty"`

	// LayoutHints provides additional hints for specific layouts.
	LayoutHints map[string]LayoutHint `json:"layout_hints,omitempty"`

	// LayoutKeywords extends the layout-name vocabulary for this template only:
	// role -> words ("closing": ["abschlussfolie"]; a leading "=" matches a
	// whole word). See internal/layoutvocab and docs/TEMPLATE_SPEC.md.
	LayoutKeywords map[string][]string `json:"layout_keywords,omitempty"`

	// SemanticAccents maps semantic roles (positive, negative, neutral) to
	// theme accent names (e.g. "accent3"). Patterns that set semantic_accent
	// resolve through this map; templates without it fall back to accent1.
	SemanticAccents map[string]string `json:"semantic_accents,omitempty"`

	// AccentFill picks how a solid accent fill gets its ink: "" (default) deepens
	// a pale accent until light ink reads; "brand-exact" keeps the exact accent
	// and takes whichever theme ink clears 4.5:1 on it, shading only when none
	// does (go-slide-creator-dgwwd). Settable in the metadata sidecar.
	AccentFill string `json:"accent_fill,omitempty"`

	// SurfaceTints maps surface roles to theme color names for tinted backgrounds.
	// Roles: "subtle" (lightest tint), "paper" (card/panel background),
	// "elevated" (raised surface), "inverse" (dark surface for contrast).
	// Values are scheme color names (e.g. "lt2", "accent1").
	SurfaceTints map[string]string `json:"surface_tints,omitempty"`

	// DataPalette is an ordered list of scheme color names for chart series.
	// svggen uses this to ensure chart colors match the template's visual identity.
	// Example: ["accent1", "accent2", "accent5", "accent3", "accent6", "accent4"]
	DataPalette []string `json:"data_palette,omitempty"`

	// AccentUsageGuide maps accent color names to prose descriptions of their
	// intended visual role (e.g., "accent1": "strong primary headers").
	// Template authors supply this; the engine never synthesises it.
	// When present, list_templates surfaces it so agents can pick colours with intent.
	AccentUsageGuide map[string]string `json:"accent_usage_guide,omitempty"`

	// Grid is the optional template-level grid system: outer margin, column
	// count, gutter and title-to-body gap (go-slide-creator-5ms8c). Omitted
	// keys take the engine defaults; see TemplateGrid.
	Grid *TemplateGrid `json:"grid,omitempty"`

	// FontMap says which open face stands for a family the template uses that
	// the host may not have, keyed by family name (case-insensitive); it wins
	// over the deployment config's font_map and the built-in table
	// (go-slide-creator-x5oj9).
	FontMap map[string]FontAlias `json:"font_map,omitempty"`
	// AgentNotes is a long usage note from the template's author, read by an
	// agent only once it has chosen the template: examine_template and
	// get_started(template) return it, the compact list_templates never does.
	// At most MaxAgentNotesBytes (validate-template warns past it and the
	// engine cuts it there); settable in the metadata sidecar.
	AgentNotes string `json:"agent_notes,omitempty"`
}

// AccentFillBrandExact is the TemplateMetadata.AccentFill value that keeps a
// solid accent at its exact hex.
const AccentFillBrandExact = "brand-exact"

// FontAlias is one font_map entry (template metadata or deployment config): the
// face measured in place of a family, whether it is a real metric twin, the
// family's class and an optional width reserve. See fontcache.Alias.
type FontAlias struct {
	// Family is the face to measure with (an embedded face or a host family).
	Family string `json:"family" yaml:"family"`
	// Exact marks Family as a metric twin (identical advance widths): the
	// family is then not reported as substituted.
	Exact bool `json:"exact,omitempty" yaml:"exact,omitempty"`
	// Class is "sans", "serif" or "mono" (picks a same-kind face when Family
	// is not installed).
	Class string `json:"class,omitempty" yaml:"class,omitempty"`
	// MarginPct overrides the width reserve (percent, 1-50) a stand-in keeps.
	MarginPct int `json:"margin_pct,omitempty" yaml:"margin_pct,omitempty"`
}

// MaxAgentNotesBytes is the length limit of TemplateMetadata.AgentNotes.
const MaxAgentNotesBytes = 1200

// AgentNotesText returns AgentNotes trimmed and cut to MaxAgentNotesBytes on a
// rune boundary; "" for nil metadata.
func (m *TemplateMetadata) AgentNotesText() string {
	if m == nil {
		return ""
	}
	s := strings.TrimSpace(m.AgentNotes)
	if len(s) <= MaxAgentNotesBytes {
		return s
	}
	cut := MaxAgentNotesBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut])
}

// LayoutHint provides additional metadata hints for a specific layout.
//
// The map key in TemplateMetadata.LayoutHints names the layout: its slideLayoutN
// ID, its display name (case and whitespace insensitive) or one of its aliases.
type LayoutHint struct {
	// PreferredFor indicates content types this layout works best with.
	PreferredFor []string `json:"preferred_for,omitempty"`

	// MaxBullets overrides computed bullet capacity.
	MaxBullets int `json:"max_bullets,omitempty"`

	// MaxChars overrides the computed character capacity of the layout's body
	// placeholders (split in proportion to their computed capacity).
	MaxChars int `json:"max_chars,omitempty"`

	// Deprecated marks a layout as deprecated: it is never auto-selected or
	// chosen by a canonical layout_id, but stays addressable explicitly.
	Deprecated bool `json:"deprecated,omitempty"`

	// Aliases are stable layout_id values that resolve to this layout. They must
	// not collide with canonical layout ids, slideLayoutN ids or other aliases.
	Aliases []string `json:"aliases,omitempty"`

	// Kind is the semantic slide kind this layout natively serves.
	Kind string `json:"kind,omitempty"`

	// IntendedUse is a one-line description of when to use the layout.
	IntendedUse string `json:"intended_use,omitempty"`

	// UseSource says where IntendedUse came from when it labels a layout whose
	// name could not: "measured" (generated from the layout's measured ground,
	// artwork and placeholders) or "vision" (written by an agent that looked at
	// the layout). Empty means an author wrote it
	// (go-slide-creator-dgxkb).
	UseSource string `json:"intended_use_source,omitempty"`

	// Slots names placeholders by their OOXML idx; a slot name resolves as a
	// placeholder_id on this layout.
	Slots map[string]LayoutSlotHint `json:"slots,omitempty"`

	// Family groups the layouts that are variants of one another.
	Family string `json:"family,omitempty"`

	// VariantOf names the base layout (alias, display name or slideLayoutN) of
	// the family this layout is a variant of.
	VariantOf string `json:"variant_of,omitempty"`

	// Variant describes how this layout differs from its base.
	Variant *LayoutVariant `json:"variant,omitempty"`

	// Selection is the auto-selection policy: auto, explicit-only or never.
	// Empty means auto for a base layout and explicit-only for a variant.
	Selection string `json:"selection,omitempty"`

	// Reviewed marks a catalog entry a person has checked: onboard-template
	// keeps a reviewed entry verbatim when it re-drafts the catalog.
	Reviewed bool `json:"reviewed,omitempty"`
}

// Layout selection policies for LayoutHint.Selection.
const (
	LayoutSelectionAuto         = "auto"
	LayoutSelectionExplicitOnly = "explicit-only"
	LayoutSelectionNever        = "never"
)

// LayoutSlotHint labels one placeholder of a layout.
type LayoutSlotHint struct {
	// Idx is the OOXML placeholder idx the label addresses.
	Idx int `json:"idx"`
	// Role says what the slot holds (e.g. "stat value").
	Role string `json:"role,omitempty"`
	// MaxChars overrides the computed character capacity of that placeholder.
	MaxChars int `json:"max_chars,omitempty"`
}

// LayoutVariant describes how a variant differs from its family's base layout.
type LayoutVariant struct {
	Tone  string `json:"tone,omitempty"`  // light | dark
	Image string `json:"image,omitempty"` // none | left | right | full
	Count int    `json:"count,omitempty"` // item count of a counted variant
}

// EffectiveSelection returns the layout's selection policy: the declared one,
// else explicit-only for a variant and auto for everything else.
func (h *LayoutHint) EffectiveSelection() string {
	if h == nil {
		return LayoutSelectionAuto
	}
	if h.Selection != "" {
		return h.Selection
	}
	if h.VariantOf != "" {
		return LayoutSelectionExplicitOnly
	}
	return LayoutSelectionAuto
}

// SynthesisManifest stores generated layout XML bytes for synthetic layouts.
// These are produced when a template lacks required capabilities (e.g., two-column).
// The generator writes these bytes into the output PPTX alongside native layout files.
type SynthesisManifest struct {
	// SyntheticFiles maps layout paths (e.g., "ppt/slideLayouts/slideLayout99.xml")
	// to their generated XML bytes. Also includes .rels files.
	SyntheticFiles map[string][]byte
	// LayoutIDs excludes normalized native layouts, which also have replacement
	// XML in SyntheticFiles. It preserves synthesis advice when analysis is cached.
	LayoutIDs    []string
	BaseLayoutID string
	// FromBase marks synthesis that had no content layout to clone: the
	// title, section, closing, content and blank-title layouts were drawn on
	// BaseLayoutID's background and chrome (go-slide-creator-sa1q0).
	FromBase bool
}

// TemplateWarning retains metadata advisories alongside a cached analysis.
type TemplateWarning struct {
	Code    string
	Message string
}

// TemplateAnalysis contains the complete analysis of a PowerPoint template.
type TemplateAnalysis struct {
	TemplatePath string             // Path to the template file
	Hash         string             // SHA256 hash of file for cache validation
	AspectRatio  string             // "16:9" or "4:3"
	SlideWidth   int64              // Slide width in EMU from presentation.xml <p:sldSz> (0 = unknown, use 16:9 default)
	SlideHeight  int64              // Slide height in EMU from presentation.xml <p:sldSz> (0 = unknown, use 16:9 default)
	Layouts      []LayoutMetadata   // Available slide layouts
	Theme        ThemeInfo          // Theme colors and fonts
	AnalyzedAt   time.Time          // Timestamp of analysis
	Metadata     *TemplateMetadata  // Optional embedded metadata (nil if not present)
	Synthesis    *SynthesisManifest // nil if no synthesis needed
	TableStyles  []TableStyleInfo   // Table styles declared in ppt/tableStyles.xml
	Warnings     []TemplateWarning  // Non-fatal metadata validation advisories
}

// SynthesizedLayoutCount is the number of layouts in Layouts that synthesis
// added (a template lacking Two Content or Blank + Title gets them drawn); the
// file's own layouts are the rest. examine_template lists only those native
// layouts, so layout_count must too (go-slide-creator-h32ps).
func (a *TemplateAnalysis) SynthesizedLayoutCount() int {
	if a.Synthesis == nil {
		return 0
	}
	n := 0
	for _, l := range a.Layouts {
		for _, id := range a.Synthesis.LayoutIDs {
			if l.ID == id {
				n++
				break
			}
		}
	}
	return n
}

// SyntheticFiles returns replacement layout parts, including normalized native
// layouts. Like the analysis itself, the returned map is read-only.
func (a *TemplateAnalysis) SyntheticFiles() map[string][]byte {
	if a.Synthesis == nil {
		return nil
	}
	return a.Synthesis.SyntheticFiles
}

// TableStyleInfo describes a table style declared in a template.
type TableStyleInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// LayoutMetadata describes a single slide layout in a template.
type LayoutMetadata struct {
	ID           string            // Internal layout ID from XML
	Name         string            // Human-readable layout name
	Index        int               // Position in template (zero-based)
	Placeholders []PlaceholderInfo // Placeholders in this layout
	Capacity     CapacityEstimate  // Content capacity estimate
	Tags         []string          // Classification tags

	// SlideLayoutType is the OOXML <p:sldLayout type> attribute ("titleOnly",
	// "secHead", "twoObj", "blank", ...; empty when absent). The classifier
	// uses it as a prior next to the placeholder structure.
	SlideLayoutType string `json:"-"`

	// SlideWidth and SlideHeight are the presentation's slide size in EMU, set
	// by ParseLayouts. Zero means unknown; the classifier then assumes the
	// 13.33 x 7.5 in reference size its thresholds are expressed against
	// (go-slide-creator-lgdqc).
	SlideWidth, SlideHeight int64 `json:"-"`

	// Synthesized marks a layout the engine drew because the template lacked
	// its role (Two Content, Blank + Title): the template's own layouts are
	// the rest (go-slide-creator-pjtvk).
	Synthesized bool `json:"-"`

	// VerticalText marks a layout whose title or body text runs rotated
	// whatever its type attribute says: a placeholder with orient="vert", a
	// text body with a vertical bodyPr, or a title/body turned a quarter
	// turn (go-slide-creator-i15ke).
	VerticalText bool `json:"-"`

	// TitleBeside is -1 when the layout's title box lies wholly left of the
	// layout's (or the reference One Content layout's) body column and 1 when
	// wholly right of it, with vertical overlap: a side title whatever its
	// height. 0 when the title box alone decides (go-slide-creator-95zdz).
	TitleBeside int8 `json:"-"`

	// StaticGraphicFrames counts the layout's own p:graphicFrame shapes that
	// are not placeholders: a designer's sample chart, table or SmartArt drawn
	// on the layout. Text laid over them would sit on fake content, so no
	// slide is routed to such a layout automatically (go-slide-creator-w0irx).
	StaticGraphicFrames int `json:"-"`

	// ContentAreaPt2 is the area in square points of the content frame the
	// chrome resolver gives this layout, set by ParseLayouts; 0 means unknown
	// (go-slide-creator-wuls3).
	ContentAreaPt2 int64 `json:"-"`

	// TitleColumnCap, when positive, is the right edge a title-only layout's
	// drawn content must not pass: the template's One Content body shares the
	// title's left edge and ends at the title's right edge, so the mirrored
	// left margin past it is where the layout keeps artwork
	// (go-slide-creator-mjyw4).
	TitleColumnCap int64 `json:"-"`

	// StaticText lists the layout's own text boxes (p:sp that are not
	// placeholders and carry words), in reading order: designer art layouts
	// keep their headline, tagline or labels there. A layout_page slot or a
	// cover kind can fill one; the engine then moves the box onto the slide so
	// the layout's sample words do not show through (go-slide-creator-5va5s,
	// -tt9qx).
	StaticText []StaticTextBox `json:"-"`

	// Hint is the layout's template-metadata hint (aliases, kind, slots,
	// family, selection policy); nil when the template declares none.
	Hint *LayoutHint `json:"-"`

	// CanonicalType is the canonical layout role assigned by the single
	// authoritative layout classifier (see internal/template.ClassifyLayoutCanonical
	// / ClassifyCanonicalRole). It is the stable wire ID shared by template
	// parsing, generation, and preflight. Empty when the layout does not map to
	// any canonical role.
	CanonicalType CanonicalLayoutType

	// CanonicalConfidence is the 0.0–1.0 confidence of CanonicalType.
	CanonicalConfidence float64

	// OffDesign marks a layout that would break the deck's one look: it sits
	// on a master of another design, or paints a flat page over a template
	// whose pages are artwork (MarkOffDesign). Automatic selection skips it;
	// naming it still takes it.
	OffDesign bool `json:"-"`

	// MasterPath and ThemePath identify the actual OOXML inheritance chain for
	// this layout. Theme is the effective theme reached through that chain.
	// They are populated by template profiling and left empty by older callers.
	MasterPath string
	ThemePath  string
	Theme      ThemeInfo
	// ColorMap is the scheme-slot map a slide on this layout renders with: its
	// own <a:overrideClrMapping> when it has one, else its master's <p:clrMap>
	// (nil = identity). It is meaningful only when HasColorMap is set, which
	// ParseLayouts does when the map differs from the one its theme already
	// carries (the primary master's, or Theme.ColorMap on another master's
	// theme); ThemeInfo.ForLayout then returns it as ThemeInfo.ColorMap.
	ColorMap    map[string]string `json:"-"`
	HasColorMap bool              `json:"-"`
	// BackgroundHex is the visible solid background inherited from this
	// layout or its master. Empty means it cannot be resolved to one color.
	BackgroundHex string
	// BackgroundRef preserves its literal hex or mapped theme scheme slot so
	// contrast preflight can re-resolve it after theme_override.
	BackgroundRef string
	// BackgroundUnknown reports a layout (or its master) whose background is a
	// gradient, photo or other non-solid fill: no single canvas colour exists,
	// so contrast is neither swapped nor assumed against a fallback.
	BackgroundUnknown bool `json:"-"`
	// BackgroundBands are the darkest and lightest tones of a non-solid
	// (gradient or picture) background, top to bottom, nil when it cannot be
	// measured. Text on such a page is judged against the worst tone under it.
	BackgroundBands []BackgroundBand `json:"-"`
	// BackgroundMods records OOXML color transforms on the inherited solid
	// background so theme overrides can re-resolve its visible color.
	BackgroundMods BackgroundColorModifiers `json:"-"`
	// Chrome uses the layout's own background, not the master fallback used by
	// placeholder contrast. Keep that source and tx1 color-map override so
	// preflight can predict footer/page-number repairs after theme_override.
	ChromeBackgroundRef  string                   `json:"-"`
	ChromeBackgroundMods BackgroundColorModifiers `json:"-"`
	ChromeTextRef        string                   `json:"-"`

	// FooterRegions are the resolved date / footer / slide-number chrome
	// rectangles a slide on this layout carries: the layout's own dt/ftr/sldNum
	// placeholders when it declares them, otherwise the slide master's. They
	// are populated by ParseLayouts and feed the takeaway/source band and
	// footer geometry (template.ResolveChromeFrame).
	FooterRegions []ChromeRegion
	// DecorRegions are filled, non-placeholder shapes inherited from the layout
	// and its master. They are potential exclusions from authored content.
	DecorRegions []DecorRegion
	// RuleRegions are the thin straight lines (connectors, line shapes) the
	// layout and its master draw: column rules and separators. They are not
	// exclusions from content; a takeaway band or source line drawn across
	// one is a collision the binder avoids.
	RuleRegions []DecorRegion `json:"-"`
	// ShapeRegions are the boxes of every placed, non-placeholder shape and
	// picture the layout itself draws, whatever its fill (a translucent wave, a
	// freeform): unlike DecorRegions they include the artwork that is not an
	// opaque panel, and leave out the master's.
	ShapeRegions []DecorRegion `json:"-"`
	// ArtShare is the share of the slide the layout's artwork covers: pictures,
	// picture or gradient backgrounds and graphic blocks, not a plain page
	// colour and not logo-sized marks (template.LayoutArt.ArtworkShare). It
	// says whether a cover's layout is bare or branded.
	ArtShare float64 `json:"-"`
	// ArtInk are the frames of everything the layout and its master paint
	// except the page colour and full-page pictures: the area a cover's text
	// must stay clear of (template.LayoutArt.Ink).
	ArtInk []DecorRegion `json:"-"`
	// BusyBackground is true when the layout's artwork is spread over the
	// page (picture cut-outs in every corner, a busy background picture), so
	// no content frame keeps clear of it.
	BusyBackground bool
	// ArtRegions are the pictures and picture-filled shapes the layout and its
	// master draw, kept for a busy layout only: the content frame looks for the
	// largest rectangle they leave free.
	ArtRegions []DecorRegion `json:"-"`
	// PictureRegions are the same pictures and picture-filled shapes for every
	// layout, busy or not: a wordmark, a logo, a cut-out figure. A drawn
	// pattern must not land on them (go-slide-creator-wqlq5).
	PictureRegions []DecorRegion `json:"-"`

	// TemplateGrid is the template's sanitized metadata grid (shared by every
	// layout of the template; nil when it declares none). ParseLayouts sets it
	// so every geometry path that has the layouts also has the grid.
	TemplateGrid *TemplateGrid

	// BodyFont is the template theme's body font (shared by every parsed
	// layout; empty for a synthesized one). ParseLayouts sets it so the chrome
	// frame measures a takeaway's line count in the same font on the preflight
	// and generation paths.
	BodyFont string `json:"-"`

	// TemplatePath is the template file the layout was parsed from (shared by
	// every parsed layout; empty for a synthesized one). ParseLayouts sets it
	// so preflight can read the footer geometry generation resolves from the
	// file itself — master placeholders and footer artwork that the layout
	// metadata does not carry (go-slide-creator-m2tlt).
	TemplatePath string `json:"-"`

	// BodySpanLeft/Right are the horizontal extent of the template's widest
	// text-body column on a layout with no image slot (shared by every layout of
	// the template; zero when none). A layout without a body of its own whose
	// title is indented past that column (a logo beside the title) draws
	// content across the column, not under the title (go-slide-creator-nlm6u).
	BodySpanLeft, BodySpanRight int64 `json:"-"`
}

// DecorRegion is the bounding box of visible template artwork.
type DecorRegion struct {
	Source string `json:"source"` // "layout" or "master"
	Name   string `json:"name"`
	X      int64  `json:"x_emu"`
	Y      int64  `json:"y_emu"`
	Width  int64  `json:"w_emu"`
	Height int64  `json:"h_emu"`
}

// BackgroundColorModifiers are OOXML background-fill transforms in 1/100000
// units. Presence flags distinguish an absent transform from an explicit zero.
type BackgroundColorModifiers struct {
	LumMod, LumOff, Tint, Shade, Alpha int
	HasLumMod, HasAlpha                bool
}

// BackgroundBand is one horizontal slice of a non-solid background: the
// fractions of the slide height it spans and its lightest and darkest tone.
type BackgroundBand struct {
	Y0, Y1      float64
	Light, Dark string
}

// ChromeRegion is one resolved chrome rectangle of a layout (e.g. the "ftr"
// footer placeholder inherited from the slide master).
type ChromeRegion struct {
	Type   string `json:"type"` // OOXML placeholder type: "dt", "ftr", or "sldNum"
	X      int64  `json:"x_emu"`
	Y      int64  `json:"y_emu"`
	Width  int64  `json:"w_emu"`
	Height int64  `json:"h_emu"`
}

// Where an inherited text style came from (ResolvedLevelStyle.ColorSource and
// SizeSource); it is also the Source of the swap record the render pass writes.
const (
	StyleSourceLayout = "layout-lstStyle"
	StyleSourceMaster = "master-txStyles"
)

// ResolvedLevelStyle is the text style one list level of a placeholder
// inherits, resolved once from the layout's lstStyle and the slide master's
// txStyles. Both the validate-time preflight and the generator's render pass
// read it, so they agree on colour and size by construction
// (go-slide-creator-kd29a).
type ResolvedLevelStyle struct {
	// Level is the 1-based list level (lvlNpPr).
	Level int
	// ColorRef is a scheme name (not yet mapped through the layout's clrMapOvr)
	// or a "#RRGGBB" literal; "" when no level of the chain names a colour.
	ColorRef  string
	ColorMods BackgroundColorModifiers
	// SizeHundredthsPt and Bold come from the fragment that styles the level:
	// the layout's own level element when it defines one, else the master's. A
	// layout level that states no size leaves it 0; it does not borrow the
	// master's.
	SizeHundredthsPt int
	Bold             bool
	// ColorSource and SizeSource are StyleSourceLayout / StyleSourceMaster, ""
	// when nothing styles the level.
	ColorSource string
	SizeSource  string
	// MasterColorRef and MasterColorMods are the master's own colour for the
	// level when the layout's colour wins, for a consumer that cannot resolve
	// the layout's reference.
	MasterColorRef  string
	MasterColorMods BackgroundColorModifiers
}

// PlaceholderLevelText is the text colour one list level of a placeholder
// renders at, as the contrast passes resolve it: the colour the layout's own
// lstStyle states for the level, else the colour the master's text style
// gives it.
type PlaceholderLevelText struct {
	// Level is the a:pPr lvl value (0-based; lvl="1" selects lvl2pPr).
	Level int
	// Color is a scheme name (mapped through the layout's clrMapOvr) or a
	// "#RRGGBB" literal.
	Color     string
	ColorMods BackgroundColorModifiers
	// FontSize is the size the level declares where its colour is checked, in
	// hundredths of a point; 0 when it declares none.
	FontSize int
	// Bold reports a level whose default run is bold.
	Bold bool
	// FromMaster reports a colour the layout's list style does not state for
	// this level: the slide states none either, so the render-time inherited
	// pass resolves it and replaces a failing one with a template text
	// colour. A colour the layout does state is copied onto the slide and
	// fixed by the lstStyle pass, which preserves its hue instead.
	FromMaster bool
}

// PlaceholderInfo describes a placeholder within a layout.
type PlaceholderInfo struct {
	ID       string          // Placeholder ID
	Type     PlaceholderType // Type of placeholder
	Index    int             // Placeholder index for population
	Bounds   BoundingBox     // Position and size in EMUs
	MaxChars int             // Estimated character capacity
	// AuthoredSize marks a copy whose FontSize the author set (content font_size):
	// title fitting leaves such a title to the legacy shrink-only fit.
	AuthoredSize bool

	// SubtitleParagraphSizeHPt is the first explicit size on an authored
	// subtitle paragraph or run. Zero falls back to layout list styles.
	SubtitleParagraphSizeHPt int `json:"-"`

	// Font properties (resolved from placeholder, layout, master, or theme)
	FontFamily string // Font family name (e.g., "Arial", "Calibri")
	FontSize   int    // Font size in hundredths of a point (e.g., 1400 = 14pt)
	FontColor  string // Font color as hex string (e.g., "#000000")
	// FillStops retains the placeholder's own solid or gradient area fill for
	// contrast preflight. References stay unresolved until the effective deck
	// theme is known (theme_override can change every accent).
	FillStops []PlaceholderFillStop `json:"-"`
	FillSolid bool                  `json:"-"`
	// FillGradient distinguishes a gradient with missing/unresolvable stops
	// from a placeholder with no area fill at all.
	FillGradient bool `json:"-"`
	// FontColorMods and InheritedFontColorMods retain text-color transforms so
	// preflight can judge the visible color against an authored background.
	// These are internal analysis metadata, not an author-facing color change.
	FontColorMods          BackgroundColorModifiers `json:"-"`
	InheritedFontColorMods BackgroundColorModifiers `json:"-"`
	// InheritedFontColor is the effective layout/master text-color reference,
	// mapped through the layout's clrMapOvr. FontColor keeps its narrower
	// meaning — "the layout declared this" — because examine_template reports
	// it to agents as the template's own declaration.
	//
	// Without it the contrast preflight simply skipped every placeholder whose
	// colour is inherited, so a layout like midnight-blue's Section Divider got
	// a contrast_autofixed swap at generate time and silence at validate time
	// (go-slide-creator-j4364).
	InheritedFontColor string
	// InheritedFontColorFromMaster is PlaceholderLevelText.FromMaster for the
	// first level: InheritedFontColor is the master's, not the layout's.
	InheritedFontColorFromMaster bool `json:"-"`

	// LevelText is the text colour and size of the list levels BELOW the
	// first (a:pPr lvl="1".."8"), for the levels where the layout or the
	// master states a colour. FontColor / InheritedFontColor / FontSize above
	// describe level 0 only, which is all the contrast preflight used to
	// model: a low-contrast colour on a deeper level a nested bullet does use
	// was swapped at generate time without a prediction
	// (go-slide-creator-50xzk).
	LevelText []PlaceholderLevelText `json:"-"`
	// LevelStyles is the resolved inherited text style of list levels 1-9,
	// from which InheritedFontColor and LevelText are derived.
	LevelStyles []ResolvedLevelStyle `json:"-"`
	// BulletBaseLevel is the a:pPr lvl a top-level bullet in this placeholder
	// is written at: the first level of the master's bodyStyle that draws a
	// bullet marker. An authored sub-bullet sits that many levels deeper.
	BulletBaseLevel int `json:"-"`

	// TextCaps and LineSpacingPct are the inherited text style that changes
	// measured fit (resolved for title placeholders from the layout lstStyle →
	// master titleStyle): all-caps rendering and the lnSpc percentage (0 =
	// single spacing).
	TextCaps       bool
	LineSpacingPct int

	// TextBold and CharSpacingHPt are the inherited title run weight (b="1")
	// and letter spacing (spc, hundredths of a point) from the master
	// titleStyle overridden by the layout lstStyle. Both widen every line, so
	// measuring a tracked, bold title with the regular face under-counted its
	// lines and the pattern below was placed into the title's second line
	// (go-slide-creator-b7qqg.13).
	TextBold       bool `json:"-"`
	CharSpacingHPt int  `json:"-"`

	// Anchor is the effective vertical text anchor of a title placeholder
	// ("t", "ctr", "b"), resolved from the layout bodyPr, then the master's
	// title placeholder, then the OOXML default "t". Empty for other types.
	// Grid geometry uses it to find where a top-anchored title's text really
	// ends instead of reserving the whole (often much taller) title box
	// (go-slide-creator-pymy7).
	Anchor string `json:"-"`

	// TextInsetLeftEMU is the effective left text inset of a title
	// placeholder (layout bodyPr lIns, then the master title's, then the
	// OOXML default 91440). Grid geometry starts unfilled first-column text
	// at the title's text edge (go-slide-creator-svrpx). 0 for other types
	// and for a title that sets lIns="0".
	TextInsetLeftEMU int64 `json:"-"`

	// SpcBefPt is the inherited space-before in points (master bodyStyle /
	// titleStyle level 1, overridden by the layout placeholder's own lstStyle).
	// A body placeholder's autofit has to budget it per paragraph: fourteen
	// bullets at a 10pt spcBef is 140pt of height, which is the difference
	// between a predicted 70% font scale and the 50% the renderer applies
	// (go-slide-creator-nlrg).
	SpcBefPt float64

	// NoAutofit marks a body / content placeholder whose layout bodyPr is
	// noAutofit: the renderer keeps the text at its size and never shrinks it,
	// so a preflight must not predict an autofit shrink for it
	// (go-slide-creator-7kpcz).
	NoAutofit bool `json:"-"`

	// InsetsEMU are the left, top, right and bottom bodyPr insets the layout
	// declares for a body / content placeholder (a side it leaves out takes the
	// OOXML default); nil when it declares none. The fit measures against them
	// instead of assuming 7.2pt / 3.6pt (go-slide-creator-29tf7).
	InsetsEMU *[4]int64 `json:"-"`
	// BodyMarginLPt is the first-level left margin (marL, points) the layout's
	// own list style gives a body's paragraphs: the bullet indent that narrows
	// the measure the text wraps in.
	BodyMarginLPt float64 `json:"-"`
	// GrowsWithText marks a layout bodyPr of spAutoFit: the box grows with its
	// text, so one line is never refused for the height the layout drew.
	GrowsWithText bool `json:"-"`

	// Role is the canonical, agent-facing placeholder role assigned by
	// internal/template.ClassifyPlaceholderRole. It refines Type with
	// intent-level distinctions (eyebrow vs title, section_number vs body,
	// date/footer/page_number vs other) and is the single source of truth for
	// role-aware content placement and diagnostics. Empty until classified.
	Role PlaceholderRole

	// RoleConfidence is the 0.0–1.0 confidence of Role.
	RoleConfidence float64
}

// PlaceholderFillStop is one color of a placeholder's own area fill. A solid
// fill has one stop; gradients have two or more stops ordered by Position.
type PlaceholderFillStop struct {
	Position int
	Ref      string
	Mods     BackgroundColorModifiers
}

// IsAutoFilledPlaceholder reports template fields populated by the generator,
// not by an authored slide placeholder value.
func IsAutoFilledPlaceholder(id string) bool {
	return strings.EqualFold(id, "Section Number") || strings.EqualFold(id, "section_number")
}

// PlaceholderRole is the canonical, agent-facing role of a placeholder within a
// layout. Unlike PlaceholderType (which mirrors the raw OOXML placeholder type),
// the role captures intent: an eyebrow/kicker is distinguished from a title, a
// decorative section number from a body, and date/footer/page-number chrome from
// generic "other" placeholders. The string values are stable wire IDs.
type PlaceholderRole string

const (
	PlaceholderRoleTitle         PlaceholderRole = "title"
	PlaceholderRoleSubtitle      PlaceholderRole = "subtitle"
	PlaceholderRoleDisclosure    PlaceholderRole = "disclosure"
	PlaceholderRoleEyebrow       PlaceholderRole = "eyebrow"
	PlaceholderRoleSectionNumber PlaceholderRole = "section_number"
	// PlaceholderRoleStat is a display numeral (a headline figure set in
	// 90pt+ type) on a content layout: an ordinary fillable slot, unlike a
	// divider's auto-filled section number (go-slide-creator-7gekr).
	PlaceholderRoleStat       PlaceholderRole = "stat"
	PlaceholderRoleBody       PlaceholderRole = "body"
	PlaceholderRoleImage      PlaceholderRole = "image"
	PlaceholderRoleChart      PlaceholderRole = "chart"
	PlaceholderRoleFooter     PlaceholderRole = "footer"
	PlaceholderRolePageNumber PlaceholderRole = "page_number"
	PlaceholderRoleDate       PlaceholderRole = "date"
	PlaceholderRoleOther      PlaceholderRole = "other"
)

// IsNonBodyTextRole reports roles whose text is not running body copy: a
// display numeral, section number, eyebrow or footer-family chrome. Type
// hierarchy checks skip them (go-slide-creator-fp84f).
func IsNonBodyTextRole(r PlaceholderRole) bool {
	switch r {
	case PlaceholderRoleStat, PlaceholderRoleSectionNumber, PlaceholderRoleEyebrow,
		PlaceholderRoleFooter, PlaceholderRolePageNumber, PlaceholderRoleDate:
		return true
	}
	return false
}

// CanonicalLayoutType is the canonical, agent-facing type of a slide layout. Its
// values are the same stable wire IDs used by the layout classifier in
// internal/template (CanonicalRole* constants); there is intentionally one
// layout taxonomy, not two. Empty (CanonicalLayoutUnknown) means the layout does
// not structurally correspond to any canonical role.
type CanonicalLayoutType string

const (
	CanonicalLayoutUnknown        CanonicalLayoutType = ""
	CanonicalLayoutTitleSlide     CanonicalLayoutType = "Title Slide"
	CanonicalLayoutOneContent     CanonicalLayoutType = "One Content"
	CanonicalLayoutTwoContent     CanonicalLayoutType = "Two Content"
	CanonicalLayoutSectionDivider CanonicalLayoutType = "Section Divider"
	CanonicalLayoutBlank          CanonicalLayoutType = "Blank"
	CanonicalLayoutBlankTitle     CanonicalLayoutType = "Blank + Title"
	CanonicalLayoutClosing        CanonicalLayoutType = "Closing"
)

// CanonicalLayoutFamily is the coarse four-way grouping of layout types used by
// the layout taxonomy (title-slide, section-divider, one-content, qa-closing).
// It is a view over CanonicalLayoutType — every template should provide at least
// one layout in each content-bearing family — not an independent taxonomy.
type CanonicalLayoutFamily string

const (
	LayoutFamilyTitleSlide     CanonicalLayoutFamily = "title-slide"
	LayoutFamilySectionDivider CanonicalLayoutFamily = "section-divider"
	LayoutFamilyOneContent     CanonicalLayoutFamily = "one-content"
	LayoutFamilyQAClosing      CanonicalLayoutFamily = "qa-closing"
	LayoutFamilyOther          CanonicalLayoutFamily = "other"
)

// Family maps a canonical layout type to its coarse four-way family. Blank and
// Blank+Title are utility layouts and map to LayoutFamilyOther.
func (t CanonicalLayoutType) Family() CanonicalLayoutFamily {
	switch t {
	case CanonicalLayoutTitleSlide:
		return LayoutFamilyTitleSlide
	case CanonicalLayoutSectionDivider:
		return LayoutFamilySectionDivider
	case CanonicalLayoutOneContent, CanonicalLayoutTwoContent:
		return LayoutFamilyOneContent
	case CanonicalLayoutClosing:
		return LayoutFamilyQAClosing
	default:
		return LayoutFamilyOther
	}
}

// PlaceholderType represents the type of content a placeholder accepts.
type PlaceholderType string

const (
	PlaceholderTitle    PlaceholderType = "title"    // Title placeholder
	PlaceholderSubtitle PlaceholderType = "subtitle" // Subtitle placeholder (on title slides)
	PlaceholderBody     PlaceholderType = "body"     // Body text placeholder
	PlaceholderImage    PlaceholderType = "image"    // Image placeholder
	PlaceholderChart    PlaceholderType = "chart"    // Chart placeholder
	PlaceholderTable    PlaceholderType = "table"    // Table placeholder
	PlaceholderContent  PlaceholderType = "content"  // Generic content placeholder
	PlaceholderOther    PlaceholderType = "other"    // Non-content utility placeholders (date, footer, slide number)
)

// BoundingBox represents a rectangular area in EMUs (English Metric Units).
// 914400 EMUs = 1 inch
type BoundingBox struct {
	X      int64 // EMUs from left edge
	Y      int64 // EMUs from top edge
	Width  int64 // Width in EMUs
	Height int64 // Height in EMUs
}

// CapacityEstimate provides hints about layout content capacity.
type CapacityEstimate struct {
	MaxBullets    int  // Comfortable number of bullet points
	MaxTextLines  int  // Text lines before overflow
	MaxChars      int  // Metadata max_chars override for body text (0 = computed)
	HasImageSlot  bool // Contains image placeholder
	HasChartSlot  bool // Contains chart placeholder
	TextHeavy     bool // Primarily text-focused layout
	VisualFocused bool // Primarily visual-focused layout
}

// ThemeInfo contains theme colors and typography information.
type ThemeInfo struct {
	Name      string       // Theme name
	Colors    []ThemeColor // Theme colors
	TitleFont string       // Font for titles
	BodyFont  string       // Font for body text
	// SemanticAccents mirrors the template metadata for read-only colour
	// preflight; it is not an OOXML theme slot.
	SemanticAccents map[string]string
	// SurfaceTints mirrors the template metadata surface_tints so read-only
	// preflight (validate / fit-report) resolves the same neutral surface
	// fills as generation; it is not an OOXML theme slot.
	SurfaceTints map[string]string
	// Metadata is the template's parsed metadata (nil when it ships none),
	// carried with the theme so every read-only pass that expands a pattern
	// (validate, the fit report, preview) hands the expander the metadata
	// generation hands it: semantic accents, surface tints and the template
	// grid. It is not an OOXML theme slot (go-slide-creator-sw78d).
	Metadata *TemplateMetadata `json:"-" yaml:"-"`
	// ColorMap is the slide master's <p:clrMap> renaming of bg1/tx1/bg2/tx2
	// (nil = identity: bg1=lt1, tx1=dk1). Pattern ink resolves its scheme
	// names through it (go-slide-creator-xuqbu); it is not an OOXML theme slot.
	ColorMap map[string]string `json:"-" yaml:"-"`
	// DefaultColorMap is the colour map of the template's first slide master
	// (nil = unknown). A renderer that resolves unstyled table text without
	// the slide's own master takes tx1 from it; when it disagrees with
	// ColorMap on tx1, text that names no colour can draw in the wrong ink.
	DefaultColorMap map[string]string `json:"-" yaml:"-"`
	// Corners is how the template draws its boxes, read from the geometry of
	// its own shapes; generated cards and panels follow it. It is not an
	// OOXML theme slot (go-slide-creator-rvb5m).
	Corners CornerStyle `json:"-" yaml:"-"`
}

// CornerStyle is a template's box corner style: sharp (the zero value) or
// rounded with a corner radius in EMU.
type CornerStyle struct {
	Rounded   bool
	RadiusEMU int64
}

// Name is the style as template reports spell it.
func (c CornerStyle) Name() string {
	if c.Rounded {
		return "rounded"
	}
	return "sharp"
}

// RadiusPt is the corner radius in points, 0 for a sharp template.
func (c CornerStyle) RadiusPt() float64 {
	return math.Round(float64(c.RadiusEMU)/float64(EMUPerPoint)*10) / 10
}

// ThemeColor represents a single color in the theme.
type ThemeColor struct {
	Name string // Color name (accent1, accent2, dk1, lt1, etc.)
	RGB  string // Hex color value (e.g., "#FF0000")
}

// IsThemeOverrideHex reports whether s is a valid theme_override colour value
// (six hex digits, optional leading '#'). Anything else would be written
// verbatim into the theme part's srgbClr val attribute.
func IsThemeOverrideHex(s string) bool {
	return IsHexRGB(strings.TrimSpace(s))
}

// ForLayout is the theme a slide on layout l renders with. t is the
// template-level (primary master) theme; when the layout's master names a
// different theme part, the layout's own colours, fonts and master colour map
// replace the primary's while the template metadata (semantic accents, surface
// tints) stays the template's. A layout whose own clrMapOvr (or master clrMap)
// differs from its theme's map also gets that effective colour map. A nil
// layout, or one that shares the primary theme and colour map, yields t
// unchanged (go-slide-creator-m6wue).
func (t ThemeInfo) ForLayout(l *LayoutMetadata) ThemeInfo {
	if l == nil {
		return t
	}
	out := t
	// A master on its own theme part names its own colour map even when the
	// part repeats the primary's colours and fonts (four masters, one palette,
	// bg1 mapped to dk1 on one and lt1 on another): the layout's map wins.
	if len(l.Theme.Colors) != 0 && (!sameThemeSlots(t, l.Theme) || !sameColorMap(t.ColorMap, l.Theme.ColorMap)) {
		out = l.Theme
		out.SemanticAccents, out.SurfaceTints, out.Metadata = t.SemanticAccents, t.SurfaceTints, t.Metadata
		out.Corners = t.Corners
	}
	if l.HasColorMap {
		out.ColorMap = l.ColorMap
	}
	return out
}

// ForLayoutID is ForLayout for the layout with the given ID in layouts (t when
// no layout has it).
func (t ThemeInfo) ForLayoutID(layouts []LayoutMetadata, layoutID string) ThemeInfo {
	for i := range layouts {
		if layouts[i].ID == layoutID {
			return t.ForLayout(&layouts[i])
		}
	}
	return t
}

// ForLayoutRef is ForLayout for the layout whose ID or display name is ref
// (the form an authored layout_id takes); t when ref is empty or names none.
func (t ThemeInfo) ForLayoutRef(layouts []LayoutMetadata, ref string) ThemeInfo {
	if ref == "" {
		return t
	}
	for i := range layouts {
		if layouts[i].ID == ref || layouts[i].Name == ref {
			return t.ForLayout(&layouts[i])
		}
	}
	return t
}

// SameRenderSlots reports whether t and o resolve every colour, font and
// scheme-slot rename identically, so a consumer can keep using t for a layout
// whose ForLayout theme is o.
func (t ThemeInfo) SameRenderSlots(o ThemeInfo) bool {
	return sameThemeSlots(t, o) && sameColorMap(t.ColorMap, o.ColorMap)
}

// sameColorMap compares two slide colour maps by what they rename: a nil map
// is the identity (bg1=lt1, tx1=dk1, bg2=lt2, tx2=dk2), as is a layout map that
// spells it out.
func sameColorMap(a, b map[string]string) bool {
	if maps.Equal(a, b) {
		return true
	}
	for key, identity := range map[string]string{"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2"} {
		x, y := a[key], b[key]
		if x == "" {
			x = identity
		}
		if y == "" {
			y = identity
		}
		if x != y {
			return false
		}
	}
	for _, m := range []map[string]string{a, b} {
		for key := range m {
			if _, std := map[string]bool{"bg1": true, "tx1": true, "bg2": true, "tx2": true}[key]; std {
				continue
			}
			x, y := a[key], b[key]
			if x == "" {
				x = key
			}
			if y == "" {
				y = key
			}
			if x != y {
				return false
			}
		}
	}
	return true
}

func sameThemeSlots(a, b ThemeInfo) bool {
	return a.TitleFont == b.TitleFont && a.BodyFont == b.BodyFont && slices.Equal(a.Colors, b.Colors)
}

// ApplyOverride merges a ThemeOverride into this ThemeInfo, returning a new copy
// and warnings for non-embedded font overrides or unrecognized color keys.
// Only non-empty override values replace template defaults.
func (t ThemeInfo) ApplyOverride(o *ThemeOverride) (ThemeInfo, []string) {
	if o == nil {
		return t, nil
	}

	result := ThemeInfo{
		Name:            t.Name,
		TitleFont:       t.TitleFont,
		BodyFont:        t.BodyFont,
		Colors:          make([]ThemeColor, len(t.Colors)),
		SemanticAccents: t.SemanticAccents,
		SurfaceTints:    t.SurfaceTints,
		Metadata:        t.Metadata,
		ColorMap:        t.ColorMap,
		Corners:         t.Corners,
	}
	copy(result.Colors, t.Colors)

	// Override fonts, warning when the replacement font is not in the template's theme.
	var warnings []string
	if o.TitleFont != "" {
		if o.TitleFont != t.TitleFont {
			warnings = append(warnings, fmt.Sprintf(
				"theme_override.title_font: %q is not embedded in template (template uses %q) and may substitute at render time",
				o.TitleFont, t.TitleFont))
		}
		result.TitleFont = o.TitleFont
	}
	if o.BodyFont != "" {
		if o.BodyFont != t.BodyFont {
			warnings = append(warnings, fmt.Sprintf(
				"theme_override.body_font: %q is not embedded in template (template uses %q) and may substitute at render time",
				o.BodyFont, t.BodyFont))
		}
		result.BodyFont = o.BodyFont
	}

	// Override colors by name, tracking which keys matched
	matched := make(map[string]bool, len(o.Colors))
	if len(o.Colors) > 0 {
		for i, c := range result.Colors {
			if hex, ok := o.Colors[c.Name]; ok {
				matched[c.Name] = true
				if !IsThemeOverrideHex(hex) {
					// Input validation rejects these; this is the defensive
					// apply-time guard (go-slide-creator-s1uvj.24).
					warnings = append(warnings, fmt.Sprintf(
						"theme_override.colors.%s: %q is not a 6-digit hex color like #1A2B3C (ignored)",
						c.Name, hex))
					continue
				}
				result.Colors[i].RGB = hex
			}
		}
	}

	// Warn about unrecognized color keys
	if len(matched) < len(o.Colors) {
		// Collect valid names for the suggestion
		validNames := make([]string, len(t.Colors))
		for i, c := range t.Colors {
			validNames[i] = c.Name
		}
		for key := range o.Colors {
			if !matched[key] {
				warnings = append(warnings, fmt.Sprintf(
					"theme_override.colors.%s: unknown scheme color key (ignored); valid keys: %v",
					key, validNames))
			}
		}
		sort.Strings(warnings)
	}

	return result, warnings
}

// TemplateCache provides caching for template analysis results.
type TemplateCache interface {
	Get(path string) (*TemplateAnalysis, bool)
	Set(path string, analysis *TemplateAnalysis)
	Invalidate(path string)
	Clear()    // Clear removes all entries from the cache
	Size() int // Size returns the number of entries in the cache
}

// FastValidationCache is an optional interface for caches that support fast modTime-based validation.
// This avoids expensive hash calculation on every request.
// Implementations should embed TemplateCache.
type FastValidationCache interface {
	TemplateCache
	GetWithFastValidation(path string) (*TemplateAnalysis, bool)
	SetWithModTime(path string, analysis *TemplateAnalysis, modTime time.Time)
}

// AutoSelectable reports whether engine layout selection (auto selection and
// canonical layout_id resolution) may choose the layout. Deprecated layouts and
// those whose policy is explicit-only or never are reached only by naming them.
func (l *LayoutMetadata) AutoSelectable() bool {
	// A vertical-text layout rotates Latin text a quarter turn: it is chosen
	// by naming it, never by selection or as a fallback
	// (go-slide-creator-km48k).
	if l.IsVerticalText() || l.OffDesign {
		return false
	}
	if l.Hint == nil {
		return true
	}
	return !l.Hint.Deprecated && l.Hint.EffectiveSelection() == LayoutSelectionAuto
}

// IsVerticalText reports whether the layout is a "Title and Vertical Text" or
// "Vertical Title and Text" layout, whose text runs rotated: by its type
// attribute or by its placeholders alone.
func (l *LayoutMetadata) IsVerticalText() bool {
	return l != nil && (l.VerticalText || l.SlideLayoutType == "vertTx" || l.SlideLayoutType == "vertTitleAndTx")
}

// IsVariant reports whether the layout is declared a variant of another.
func (l *LayoutMetadata) IsVariant() bool {
	return l.Hint != nil && l.Hint.VariantOf != ""
}

// SlotPlaceholderID resolves a metadata slot name to the ID of the placeholder
// whose OOXML idx it labels.
func (l *LayoutMetadata) SlotPlaceholderID(name string) (string, bool) {
	if l.Hint == nil {
		return "", false
	}
	slot, ok := l.Hint.Slots[name]
	if !ok {
		return "", false
	}
	for _, ph := range l.Placeholders {
		if ph.Index == slot.Idx {
			return ph.ID, true
		}
	}
	return "", false
}
