package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"log/slog"
	"math"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/layoutpreview"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// skillInfo is the top-level JSON output for the skill-info subcommand.
//
// Pagination fields (TotalCount, PageSize, NextCursor) are populated by the
// list_templates MCP handler when iterating across template entries. The CLI
// emits all templates at once, so those fields stay zero/empty there.
type skillInfo struct {
	Tool      skillToolInfo       `json:"tool"`
	Templates []skillTemplateInfo `json:"templates"`
	// SupportedTypes is omitted from the compact projection: it is static
	// per-server data (diagram_capabilities + chart_capabilities +
	// shape_geometries alone were 14,388 B) that was attached to every
	// list_templates response and dwarfed the 1,930 B of per-template payload
	// (go-slide-creator-dykl). fields="full" still carries it, and
	// get_chart_capabilities / get_diagram_capabilities / get_shape_catalog
	// serve it on demand.
	SupportedTypes  *skillSupportedTypes  `json:"supported_types,omitempty"`
	PatternsCompact []skillPatternCompact `json:"patterns_compact,omitempty"`
	PatternsFull    []skillPatternFull    `json:"patterns_full,omitempty"`
	Compose         *skillComposeEntry    `json:"compose,omitempty"`
	InputFormats    []string              `json:"input_formats"`
	OutputFormats   []string              `json:"output_formats"`
	IconPolicy      *skillIconPolicy      `json:"icon_policy,omitempty"`
	Deprecations    []skillDeprecation    `json:"deprecations,omitempty"`
	// TotalCount is the total number of templates discovered, irrespective
	// of the current page slice. Omitted when zero (CLI / non-paginated use).
	TotalCount int `json:"total_count,omitempty"`
	// PageSize is the maximum number of template entries the caller
	// requested. Omitted when zero (CLI / non-paginated use).
	PageSize int `json:"page_size,omitempty"`
	// NextCursor is an opaque continuation token. Present only when more
	// template entries remain after the current page; pass it back as the
	// `cursor` argument to retrieve the next slice.
	NextCursor string `json:"next_cursor,omitempty"`
	// Warnings carries per-call advisory hints (e.g. deprecation notices
	// when an agent calls list_templates without the new `fields` projection
	// parameter). It is not a validation/error channel.
	Warnings []string `json:"warnings,omitempty"`
	// SideEffects documents the disk side effects of this discovery call —
	// specifically whether template analysis writes layout-preview PNG cache
	// files, where, and how to suppress them. Always populated by the CLI
	// skill-info and MCP list_templates surfaces so an agent in read-only
	// planning mode can tell whether the call touched the filesystem.
	SideEffects *skillSideEffects `json:"side_effects,omitempty"`
}

// skillSideEffects documents the disk side effects of a discovery call. The
// only side effect skill-info / list_templates can produce is writing
// layout-preview PNG cache files; this block reports whether the current call
// did (or could) write them and names the opt-out so an agent operating in
// read-only planning mode can gather template context without cache writes.
type skillSideEffects struct {
	// PreviewCacheWrites reports whether this call may write layout-preview PNG
	// cache files to disk. False when read-only / no-preview mode is active.
	// When true, actual writes still require the render toolchain (LibreOffice +
	// ImageMagick); when those are absent, preview generation no-ops silently.
	PreviewCacheWrites bool `json:"preview_cache_writes"`
	// ReadOnly reports whether read-only / no-preview mode was active for this
	// call (no layout-preview artifacts written).
	ReadOnly bool `json:"read_only"`
	// PreviewCacheDir is the base directory layout-preview PNGs are cached under
	// when PreviewCacheWrites is true. Reported even in read-only mode so agents
	// know which location the default mode would touch.
	PreviewCacheDir string `json:"preview_cache_dir,omitempty"`
	// DisableWith names the parameter or flag that suppresses preview cache
	// writes (e.g. "read_only=true" for the MCP tool, "--no-preview" for the
	// CLI subcommand).
	DisableWith string `json:"disable_with"`
}

// skillInfoOptions controls optional behavior of per-template skill-info
// analysis.
type skillInfoOptions struct {
	// NoPreview skips layout-preview PNG generation (and the cache writes it
	// performs), making analysis side-effect-free for read-only discovery.
	NoPreview bool

	// LogicalName is the name an agent can actually pass back as
	// `template`. It must be set whenever the analysed path may not be the
	// template's identity: an EMBEDDED template is extracted to an
	// os.CreateTemp file, so deriving the name from the path reported
	// "json2pptx-template-2729383514" — unusable in generate, and different on
	// every call (go-slide-creator-ccpv). Empty falls back to the file's base
	// name, which is correct for templates read from a directory.
	LogicalName string

	// Layouts narrows the per-layout detail to the matching layouts, and
	// Index replaces it with layout_index rows (go-slide-creator-iefpx).
	Layouts layoutSelector
	Index   bool

	// Ctx is the request context layout-preview generation runs under, so a
	// cancelled MCP call kills the LibreOffice / ImageMagick children it
	// started (go-slide-creator-b7qqg.6). Nil means context.Background().
	Ctx context.Context
}

// skillComposeEntry describes the compose envelope feature for agents browsing
// skill-info. It surfaces the capability caps, the supported directions, and
// concrete examples so an agent can author a ComposeInput without reading the
// raw input schema or the recommend_visual schema first.
type skillComposeEntry struct {
	Description     string   `json:"description"`
	Directions      []string `json:"directions"`
	MaxSegments     int      `json:"max_segments"`
	MaxNestingDepth int      `json:"max_nesting_depth"`
	MaxLeafPatterns int      `json:"max_leaf_patterns"`
	SmartCompose    bool     `json:"smart_compose"`
	NestedCompose   bool     `json:"nested_compose"`
	// SupportsBanner advertises that ComposeInput.banner is honored: an
	// envelope-level decoration band rendered above the merged grid that does
	// not consume a segment slot.
	SupportsBanner bool `json:"supports_banner"`
	// SupportsCallout advertises that ComposeInput.callout is honored: an
	// envelope-level decoration band rendered below the merged grid that does
	// not consume a segment slot.
	SupportsCallout bool `json:"supports_callout"`
	// SupportsDiagramSegments advertises that SegmentInput may carry a
	// standalone svggen diagram as a third XOR alternative to pattern /
	// compose, letting a native pattern coexist with a chart/diagram on the
	// same slide without flattening through a single-cell grid.
	SupportsDiagramSegments bool                  `json:"supports_diagram_segments"`
	Examples                []skillComposeExample `json:"examples"`
}

// skillComposeExample is a worked compose envelope an agent can adapt. The
// JSON is intentionally minimal so it fits into a system-prompt-sized hint.
type skillComposeExample struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	JSON        json.RawMessage `json:"json"`
}

// skillIconPolicy advertises the deck-wide icon contract: emoji codepoints are
// rejected by pattern validators, and exactly one of the listed IconInput
// sources must be set per icon. Surfaced so agents reading skill-info pick a
// bundled name (or a loadable source) rather than dropping an emoji glyph into
// a pattern field.
type skillIconPolicy struct {
	NoEmoji         bool     `json:"no_emoji"`         // hard rule: emoji codepoints rejected anywhere in deck JSON
	AcceptedSources []string `json:"accepted_sources"` // ordered: name, path, url, svg_data
	Description     string   `json:"description"`      // agent-facing summary
	BundledCatalog  string   `json:"bundled_catalog"`  // pointer to the bundled icon catalog tool
}

// skillDeprecation describes a deprecated feature and its canonical replacement.
type skillDeprecation struct {
	Feature     string `json:"feature"`
	Replacement string `json:"replacement"`
	Note        string `json:"note"`
}

// skillPatternCompact is a compact pattern entry (≤ 40 tokens) for default mode.
//
// Optional descriptive fields carry `omitempty` so the same struct can serve
// both list_patterns projections: in `fields=compact` they are left unset and
// drop from the wire; in `fields=full` (or the legacy default) they are
// populated as before. Tests targeting full mode see no shape change.
type skillPatternCompact struct {
	*patterns.SegmentFit
	Name                     string   `json:"name"`
	Cells                    string   `json:"cells,omitempty"`
	UseWhen                  string   `json:"use_when,omitempty"`
	NotWhen                  string   `json:"not_when,omitempty"`
	Category                 string   `json:"category"`
	NarrativeRole            []string `json:"narrative_role,omitempty"`
	PairsWith                []string `json:"pairs_with,omitempty"`
	ComposesWith             []string `json:"composes_with,omitempty"`
	RoleOnSlide              []string `json:"role_on_slide,omitempty"`
	DensityClass             string   `json:"density_class,omitempty"`
	AccentWeight             string   `json:"accent_weight,omitempty"`
	SupportsCallout          bool     `json:"supports_callout,omitempty"`
	EstimatedPromptSizeBytes int      `json:"estimated_prompt_size_bytes,omitempty"`
}

// skillPatternFull is a full pattern entry including the hand-authored schema.
type skillPatternFull struct {
	*patterns.SegmentFit
	Name                  string                        `json:"name"`
	Description           string                        `json:"description"`
	Cells                 string                        `json:"cells"`
	UseWhen               string                        `json:"use_when"`
	NotWhen               string                        `json:"not_when"`
	SupportsCallout       bool                          `json:"supports_callout"`
	Version               int                           `json:"version"`
	Schema                json.RawMessage               `json:"schema"`
	CalloutSchema         json.RawMessage               `json:"callout_schema,omitempty"`
	TextBudgetGuide       *textcapacity.TextBudgetGuide `json:"text_budget_guide,omitempty"`
	ExampleValues         any                           `json:"example_values,omitempty"`
	RenderingCapabilities *renderingCapabilities        `json:"rendering_capabilities,omitempty"`
	ComposesWith          []string                      `json:"composes_with,omitempty"`
	RoleOnSlide           []string                      `json:"role_on_slide,omitempty"`
	// DataVisual marks a pattern whose job is to argue from data. A slide
	// using one wants a takeaway saying what the data means; without one it
	// reports takeaway_missing (go-slide-creator-g2cy).
	DataVisual bool `json:"data_visual,omitempty"`
}

// newPatternCompact builds the compact list entry of p. withSegmentFit adds the
// segment-fit block (patterns list --json); skill-info omits it.
func newPatternCompact(p patterns.Pattern, withSegmentFit bool) skillPatternCompact {
	var sizeBytes int
	if ex, ok := p.(patterns.Exemplar); ok {
		sizeBytes, _ = patterns.CanonicalSizeBytes(p, ex.ExemplarValues())
	}
	supportsCallout := false
	if cs, ok := p.(patterns.CalloutSupport); ok {
		supportsCallout = cs.SupportsCallout()
	}
	tax := p.Taxonomy()
	entry := skillPatternCompact{
		Name:                     p.Name(),
		Cells:                    p.CellsHint(),
		UseWhen:                  p.UseWhen(),
		NotWhen:                  p.NotWhen(),
		Category:                 tax.Category,
		NarrativeRole:            tax.NarrativeRole,
		PairsWith:                tax.PairsWith,
		ComposesWith:             tax.ComposesWith,
		RoleOnSlide:              tax.RoleOnSlide,
		DensityClass:             tax.DensityClass,
		AccentWeight:             tax.AccentWeight,
		SupportsCallout:          supportsCallout,
		EstimatedPromptSizeBytes: sizeBytes,
	}
	if withSegmentFit {
		entry.SegmentFit = patterns.SegmentFitFor(p)
	}
	return entry
}

// newPatternFull builds the full entry of p (schema included). detailed adds
// what show_pattern / patterns show --json carry on top of skill-info's entry:
// the text budget guide, example values, rendering capabilities and data_visual.
func newPatternFull(p patterns.Pattern, detailed bool) skillPatternFull {
	tax := p.Taxonomy()
	full := skillPatternFull{
		SegmentFit:   patterns.SegmentFitFor(p),
		Name:         p.Name(),
		Description:  p.Description(),
		Cells:        p.CellsHint(),
		UseWhen:      p.UseWhen(),
		NotWhen:      p.NotWhen(),
		Version:      p.Version(),
		Schema:       patterns.SchemaJSON(p),
		ComposesWith: tax.ComposesWith,
		RoleOnSlide:  tax.RoleOnSlide,
	}
	if cs, ok := p.(patterns.CalloutSupport); ok && cs.SupportsCallout() {
		full.SupportsCallout = true
		full.CalloutSchema = patternCalloutSchemaJSON()
	}
	if !detailed {
		return full
	}
	full.TextBudgetGuide = computeTextBudgetGuide(p)
	full.DataVisual = tax.DataVisual
	if ex, ok := p.(patterns.Exemplar); ok {
		full.ExampleValues = ex.ExemplarValues()
	}
	full.RenderingCapabilities = &renderingCapabilities{IconSupport: tax.IconSupportOrNone()}
	return full
}

// renderingCapabilities describes how a pattern renders icons and other visual elements.
type renderingCapabilities struct {
	IconSupport string `json:"icon_support"` // "none", "text_only", "svg_only", "svg_and_text"
}

// skillToolInfo identifies the tool and its version.
type skillToolInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Built   string `json:"built,omitempty"`
}

// skillTableStyle describes a table style declared by the template.
type skillTableStyle struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// skillTemplateInfo describes a single available template.
type skillTemplateInfo struct {
	Name        string `json:"name"`
	AspectRatio string `json:"aspect_ratio,omitempty"`
	// SlideWidthIn / SlideHeightIn are the real slide size in inches. The
	// compact projection exposes them alongside aspect_ratio so an agent sizing
	// columns and text lengths can see the actual canvas rather than inferring
	// it from a ratio name (go-slide-creator-r9nn).
	SlideWidthIn  float64 `json:"slide_width_in,omitempty"`
	SlideHeightIn float64 `json:"slide_height_in,omitempty"`
	// LayoutCount counts the layouts the template file declares, the ones
	// examine_template lists; SynthesizedLayouts counts the further layouts
	// generation draws for a missing Two Content or Blank + Title.
	LayoutCount        int    `json:"layout_count,omitempty"`
	SynthesizedLayouts int    `json:"synthesized_layouts,omitempty"`
	Error              string `json:"error,omitempty"`
	// SHA256 is the content hash of the template file (template.Reader.Hash()).
	// Agents use it as a stable identity / cache key to detect when a template
	// has changed under a stable name. Present in compact+full.
	SHA256 string `json:"sha256,omitempty"`
	// MetadataVersion is the embedded template metadata schema version (e.g.
	// "1.0"). Omitted when the template carries no metadata block.
	MetadataVersion string            `json:"metadata_version,omitempty"`
	ThemeColors     map[string]string `json:"theme_colors,omitempty"`
	ColorRoles      *skillColorRoles  `json:"color_roles,omitempty"`
	TitleFont       string            `json:"title_font,omitempty"`
	BodyFont        string            `json:"body_font,omitempty"`
	// CornerStyle is how the template draws boxes ("sharp" or "rounded", read
	// from its own shapes); generated cards and panels follow it, with
	// CornerRadiusPt on a rounded template.
	CornerStyle    string  `json:"corner_style,omitempty"`
	CornerRadiusPt float64 `json:"corner_radius_pt,omitempty"`
	// BodyFontSizePt is the nominal generated size on the canonical content
	// layout at five paragraphs, before any content-specific autofit.
	BodyFontSizePt         float64           `json:"body_font_size_pt,omitempty"`
	TemplateBodyFontSizePt float64           `json:"template_body_font_size_pt,omitempty"`
	AccentUsageGuide       map[string]string `json:"accent_usage_guide,omitempty"` // from template metadata, else derived from the theme's contrast
	// AccentUsageGuideDerived is true when the template ships no authored
	// accent_usage_guide and the engine derived one from color_roles
	// (go-slide-creator-u1h9b).
	AccentUsageGuideDerived bool `json:"accent_usage_guide_derived,omitempty"`
	// Grid is the template's effective grid system: margin_pct, columns,
	// gutter_pt and title_gap_pt (declared in its metadata "grid" block, else
	// the engine defaults; "declared" names the authored keys) plus the
	// content frame grid_violation checks against (go-slide-creator-5ms8c).
	Grid *template.ResolvedGrid `json:"grid,omitempty"`
	// SemanticAccents maps semantic roles (positive/negative/neutral) to theme
	// accent names. Mirrors TemplateMetadata.SemanticAccents; omitted when unset.
	SemanticAccents map[string]string `json:"semantic_accents,omitempty"`
	// SurfaceTints maps surface roles (subtle/paper/elevated/inverse) to theme
	// color names for tinted backgrounds. Mirrors TemplateMetadata.SurfaceTints.
	SurfaceTints map[string]string `json:"surface_tints,omitempty"`
	// DataPalette is the ordered list of scheme color names for chart series.
	// Mirrors TemplateMetadata.DataPalette; omitted when unset.
	DataPalette []string `json:"data_palette,omitempty"`
	// LayoutHints carries per-layout authoring hints from template metadata
	// (preferred_for, max_bullets, max_chars, deprecated). Omitted when unset.
	LayoutHints        map[string]types.LayoutHint `json:"layout_hints,omitempty"`
	CanonicalLayoutIDs map[string]string           `json:"canonical_layout_ids,omitempty"` // canonical name → concrete layout ID
	// Availability is a lightweight decision surface present even in the slim
	// list_templates projection. CanonicalLayoutIDs provides concrete bindings
	// in detailed projections; absence from that map must not be mistaken for
	// a valid alias on every template.
	CanonicalLayoutAvailability *skillCanonicalLayoutAvailability `json:"canonical_layout_availability,omitempty"`
	// CanonicalCoverage reports, per content-bearing canonical family
	// (title-slide, section-divider, one-content, qa-closing), whether the
	// template provides a layout and which layouts cover it. Present in
	// compact+full so agents can vet a template before authoring against it.
	CanonicalCoverage map[string]skillCanonicalCoverage `json:"canonical_coverage,omitempty"`
	// DerivableLayouts reports higher-level capabilities, their request surfaces,
	// and what is missing when unavailable. Present in compact+full.
	DerivableLayouts []skillDerivableLayout `json:"derivable_layouts,omitempty"`
	LayoutNames      []string               `json:"layout_names,omitempty"`
	LayoutSummaries  []skillLayoutSummary   `json:"layout_summaries,omitempty"` // compact+full: id+name+placeholders
	TableStyles      []skillTableStyle      `json:"table_styles"`
	Layouts          []skillLayoutInfo      `json:"layouts,omitempty"` // only in full mode
	// Previews reports the layout-preview outcome of this call: how many PNGs
	// were produced, which layouts failed and why, or why there are none
	// (go-slide-creator-pr6ab). Absent when previews were not requested.
	Previews *skillPreviewStatus `json:"previews,omitempty"`
	// LayoutIndex is the fields:"index" projection (id, name, tags,
	// placeholder id/type/idx) that replaces layouts and layout_summaries.
	LayoutIndex []layoutIndexEntry `json:"layout_index,omitempty"`
}

// skillPreviewStatus is the layout-preview outcome of one template analysis.
type skillPreviewStatus struct {
	Generated int                     `json:"generated"`
	Failed    []layoutpreview.Failure `json:"failed,omitempty"`
	Error     string                  `json:"error,omitempty"`
}

// previewStatus reports a preview run: the layouts that rendered, the ones
// that did not, or the error that produced none.
func previewStatus(res *layoutpreview.Result, err error) *skillPreviewStatus {
	switch {
	case err != nil:
		return &skillPreviewStatus{Error: err.Error()}
	case res == nil:
		return &skillPreviewStatus{Error: "layout previews need LibreOffice and ImageMagick, which are not installed"}
	}
	return &skillPreviewStatus{Generated: len(res.Paths), Failed: res.Failed}
}

type skillCanonicalLayoutAvailability struct {
	Available   []string `json:"available"`
	Unavailable []string `json:"unavailable"`
	// Note says, when the template has more layouts than the canonical set,
	// that kinds bind to the others (go-slide-creator-fdjlj).
	Note string `json:"note,omitempty"`
}

func canonicalLayoutAvailability(ids map[string]string) *skillCanonicalLayoutAvailability {
	availability := &skillCanonicalLayoutAvailability{Available: []string{}, Unavailable: []string{}}
	for _, name := range layout.CanonicalNames() {
		if _, ok := ids[name]; ok {
			availability.Available = append(availability.Available, name)
		} else {
			availability.Unavailable = append(availability.Unavailable, name)
		}
	}
	return availability
}

// skillCanonicalCoverage reports whether a canonical layout family is present in
// a template and names the layouts that cover it.
type skillCanonicalCoverage struct {
	Family  string   `json:"family"`
	Present bool     `json:"present"`
	Layouts []string `json:"layouts,omitempty"`
}

// skillDerivableLayout distinguishes a producible capability from a directly
// addressable layout_id.
type skillDerivableLayout struct {
	Name          string   `json:"name"`
	Ready         bool     `json:"ready"`
	Missing       []string `json:"missing,omitempty"`
	AddressableAs *string  `json:"addressable_as"`
	RequestVia    string   `json:"request_via"`
}

// skillColorRoles maps design intent to scheme color names for a template.
// Agents use this to pick safe color pairings without manual WCAG checks.
type skillColorRoles struct {
	PrimaryFill           string   `json:"primary_fill"`            // dark accent for headers (white body text safe when available)
	SecondaryFill         string   `json:"secondary_fill"`          // second accent for headers (white body text safe when available)
	BodyFill              string   `json:"body_fill"`               // light fill for body/card cells
	BodyText              string   `json:"body_text"`               // dark text on light backgrounds
	WhiteTextSafe         []string `json:"white_text_safe"`         // backward-compatible alias for white_text_safe_body
	WhiteTextSafeBody     []string `json:"white_text_safe_body"`    // accents passing 4.5:1 against white
	WhiteTextSafeLarge    []string `json:"white_text_safe_large"`   // accents passing 3:1 against white
	NearBackgroundAccents []string `json:"near_background_accents"` // accents below 2:1 against lt1
	// InkOnAccent names, per accent, the text colour a fill of that accent
	// can carry (lt1 when white passes 4.5:1, else dk2 / dk1) and its ratio
	// (go-slide-creator-2mia4).
	InkOnAccent map[string]skillInk `json:"ink_on_accent,omitempty"`
}

// skillLayoutSummary is a lightweight layout entry included in compact mode
// so agents can address layouts by ID and gauge placeholder capacity without
// escalating to full mode.
type skillLayoutSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CanonicalType is the layout's canonical role (e.g. "Title Slide",
	// "One Content", "Section Divider"). Lets agents pick a layout by intent
	// without escalating to full mode. Omitted when unclassified.
	CanonicalType  string                    `json:"canonical_type,omitempty"`
	Placeholders   []skillPlaceholderCompact `json:"placeholders,omitempty"`
	PreviewPNGPath string                    `json:"preview_png_path,omitempty"`
}

// skillPlaceholderCompact is the minimal placeholder info surfaced in compact
// mode — just enough for agents to size content and place it by role.
type skillPlaceholderCompact struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	AutoFilled bool   `json:"auto_filled,omitempty"`
	// Role is the canonical, intent-level placeholder role (title, eyebrow,
	// section_number, body, image, chart, …) — refines Type for role-aware
	// placement. Omitted when unclassified.
	Role            string `json:"role,omitempty"`
	MaxChars        int    `json:"max_chars"`
	MaxCharsPerLine int    `json:"max_chars_per_line,omitempty"`
}

// skillLayoutInfo describes a single layout (only included in full mode).
type skillLayoutInfo struct {
	Name string   `json:"name"`
	ID   string   `json:"id"`
	Tags []string `json:"tags"`
	// CanonicalType / CanonicalFamily / CanonicalConfidence are the layout's
	// canonical classification (the same taxonomy examine_template reports).
	// Empty CanonicalType means the layout maps to no canonical role.
	CanonicalType       string                 `json:"canonical_type,omitempty"`
	CanonicalFamily     string                 `json:"canonical_family,omitempty"`
	CanonicalConfidence float64                `json:"canonical_confidence,omitempty"`
	Placeholders        []skillPlaceholderInfo `json:"placeholders"`
	Capacity            skillCapacity          `json:"capacity"`
	PreviewPNGPath      string                 `json:"preview_png_path,omitempty"`
}

// skillPlaceholderInfo describes a placeholder within a layout.
type skillPlaceholderInfo struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	AutoFilled bool   `json:"auto_filled,omitempty"`
	// Role / RoleConfidence are the canonical, intent-level placeholder role and
	// the classifier's 0.0–1.0 confidence in it.
	Role            string  `json:"role,omitempty"`
	RoleConfidence  float64 `json:"role_confidence,omitempty"`
	MaxChars        int     `json:"max_chars"`
	MaxCharsPerLine int     `json:"max_chars_per_line,omitempty"`
	X               int64   `json:"x_emu"`
	Y               int64   `json:"y_emu"`
	Width           int64   `json:"width_emu"`
	Height          int64   `json:"height_emu"`
	FontFamily      string  `json:"font_family,omitempty"`
	FontSize        int     `json:"font_size_hundredths,omitempty"`
	// FontSizePt is FontSize expressed in points (the font-size evidence behind
	// the font-aware MaxChars estimate). Omitted when unknown.
	FontSizePt float64 `json:"font_size_pt,omitempty"`
	FontColor  string  `json:"font_color,omitempty"`
}

// skillCapacity summarizes a layout's content capacity.
type skillCapacity struct {
	MaxBullets   int  `json:"max_bullets"`
	MaxTextLines int  `json:"max_text_lines"`
	HasImageSlot bool `json:"has_image_slot"`
	HasChartSlot bool `json:"has_chart_slot"`
}

// skillSupportedTypes lists all supported slide, chart, diagram, and grid types.
type skillSupportedTypes struct {
	SlideTypes            []string                   `json:"slide_types"`
	ChartTypes            []string                   `json:"chart_types"`
	DiagramTypes          []string                   `json:"diagram_types"`
	ChartCapabilities     []svggen.ChartCapability   `json:"chart_capabilities"`
	DiagramCapabilities   []svggen.DiagramCapability `json:"diagram_capabilities"`
	GridCellTypes         []string                   `json:"grid_cell_types"`
	ShapeGeometries       []string                   `json:"shape_geometries"`
	DataFormatHints       map[string]skillDataFormat `json:"data_format_hints,omitempty"`
	DataFormatHintsDigest string                     `json:"data_format_hints_digest,omitempty"`
}

// skillDataFormat describes the expected data structure for a chart or diagram type.
type skillDataFormat struct {
	RequiredKeys []string `json:"required_keys"`
	OptionalKeys []string `json:"optional_keys,omitempty"`
	Description  string   `json:"description"`
}

// runSkillInfo implements the skill-info subcommand.
func runSkillInfo() error {
	// Suppress non-essential info/warn logging so stdout stays clean JSON.
	// Template analysis (synthesis, placeholder resolution) emits slog.Info
	// that would pollute machine-readable output when stderr is merged.
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelError,
	})))
	defer slog.SetDefault(prevLogger)

	fs := flag.NewFlagSet("skill-info", flag.ContinueOnError)

	templatesDir := repeatablePathFlag(fs, "./templates", "Directory containing templates")
	templateName := fs.String("template", "", "Analyze a single template by name (optional)")
	mode := fs.String("mode", "compact", "Output mode: list (large, ~80 KB), compact (large, ~200 KB), or full (huge, ~800 KB: adds patterns_full with JSON schemas). For template names only use 'json2pptx templates' (under 2 KB)")
	// Deprecated: --mode=full now always includes full pattern schemas. The flag
	// is accepted for backward compatibility but has no effect; agents should
	// drop it. Kept here so existing callers don't break with an "unknown flag"
	// error on upgrade.
	includeFullSchemas := fs.Bool("include-full-schemas", false, "(Deprecated; --mode=full already includes full pattern schemas)")
	noPreview := fs.Bool("no-preview", false, "Read-only discovery: skip layout-preview PNG generation so no cache files are written (preview_png_path is then omitted). Use when gathering template context in a read-only planning context.")
	jsonFlag := fs.Bool("json", true, "Output as JSON (default: true)")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: json2pptx skill-info [options]\n\n")
		fmt.Fprintf(os.Stderr, "Show template capabilities for Claude Code skill integration.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		printDoubleDashUsage(fs)
	}

	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}

	// Validate mode
	switch *mode {
	case "list", "compact", "full":
		// valid
	default:
		return cliInvalidArg("invalid mode %q: must be list, compact, or full", *mode)
	}

	// Discover templates using the same search path as generate
	var templateNames []string
	if *templateName != "" {
		templateNames = []string{*templateName}
	} else {
		templateNames = listAvailableTemplates(*templatesDir)
		sort.Strings(templateNames)
	}

	// Resolve each template name to a path via the search path
	var templatePaths []string
	for _, name := range templateNames {
		path, cleanup, err := resolveTemplatePath(name, *templatesDir)
		if err != nil {
			if *templateName != "" {
				// The one template the caller asked about: an answer with
				// templates:null and exit 0 is not an answer.
				return err
			}
			fmt.Fprintf(os.Stderr, "warning: could not resolve template %q: %v\n", name, err)
			continue
		}
		defer cleanup()
		templatePaths = append(templatePaths, path)
	}

	// Build template cache
	cache := template.NewMemoryCache(24 * time.Hour)

	// Analyze each template
	skillOpts := skillInfoOptions{NoPreview: *noPreview}
	var templates []skillTemplateInfo
	for _, path := range templatePaths {
		info, err := analyzeTemplateForSkillInfoOpts(path, cache, *mode, skillOpts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to analyze %s: %v\n", filepath.Base(path), err)
			continue
		}
		templates = append(templates, info)
	}

	// Build pattern entries. In "full" mode we always emit patterns_full with
	// full JSON schemas — no silent downgrade. The legacy --include-full-schemas
	// flag is a deprecated no-op and is intentionally not consulted here.
	_ = includeFullSchemas
	var patternsCompact []skillPatternCompact
	var patternsFull []skillPatternFull
	if *mode != "list" {
		patternsCompact, patternsFull = buildPatternEntries(*mode)
	}

	// Build output
	output := skillInfo{
		Tool: skillToolInfo{
			Name:    "json2pptx",
			Version: Version,
			Commit:  CommitSHA,
			Built:   BuildTime,
		},
		Templates:       templates,
		SupportedTypes:  ptrTo(buildSupportedTypes()),
		PatternsCompact: patternsCompact,
		PatternsFull:    patternsFull,
		Compose:         buildComposeEntry(),
		InputFormats:    []string{"json"},
		OutputFormats:   []string{"pptx"},
		IconPolicy:      buildIconPolicy(),
		Deprecations:    buildDeprecations(),
		SideEffects:     buildSkillSideEffects(*noPreview, "--no-preview"),
	}

	if *jsonFlag {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(output)
	}

	// Plain text fallback
	printSkillInfoText(output, *mode)
	return nil
}

// analyzeTemplateForSkillInfoOpts analyzes a single template and returns skill
// info, honoring opts. When opts.NoPreview is set, layout-preview PNG
// generation is skipped entirely so the call writes no files; preview_png_path
// fields are then omitted from the result.
func analyzeTemplateForSkillInfoOpts(templatePath string, cache types.TemplateCache, mode string, opts skillInfoOptions) (skillTemplateInfo, error) {
	analysis, err := getOrAnalyzeTemplate(templatePath, cache)
	if err != nil {
		return skillTemplateInfo{}, err
	}

	name := opts.LogicalName
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(templatePath), ".pptx")
	}
	info := skillTemplateInfo{
		Name:               name,
		AspectRatio:        analysis.AspectRatio,
		LayoutCount:        len(analysis.Layouts) - analysis.SynthesizedLayoutCount(),
		SynthesizedLayouts: analysis.SynthesizedLayoutCount(),
		SlideWidthIn:       emuToInches(analysis.SlideWidth),
		SlideHeightIn:      emuToInches(analysis.SlideHeight),
	}
	canonicalIDs := layout.ResolveAllCanonicalLayouts(analysis.Layouts)
	info.CanonicalLayoutAvailability = canonicalLayoutAvailability(canonicalIDs)
	if extra := len(analysis.Layouts) - len(canonicalIDs); extra > 0 {
		info.CanonicalLayoutAvailability.Note = fmt.Sprintf("%d more layouts than the canonical set: table, chart_insight, executive_summary, image_case, quote, big_statement and kpi_snapshot slides bind to the one whose placeholders fit; a slide's layout may name a title-only one (layout_names)", extra)
	}
	info.CanonicalLayoutIDs = canonicalIDs

	// Always include table_styles (empty array, never null).
	info.TableStyles = skillTableStyles(templatePath)
	// These small, actionable theme fields belong in every projection. Agents
	// need them to choose readable fills without requesting full layout detail.
	info.TitleFont = analysis.Theme.TitleFont
	info.BodyFont = analysis.Theme.BodyFont
	info.CornerStyle, info.CornerRadiusPt = analysis.Theme.Corners.Name(), analysis.Theme.Corners.RadiusPt()
	info.TemplateBodyFontSizePt, info.BodyFontSizePt = canonicalContentBodySizes(analysis.Layouts, canonicalIDs["content"])
	info.ColorRoles = buildColorRoles(analysis.Theme.Colors)
	if md := analysis.Metadata; md != nil {
		info.MetadataVersion = md.Version
		info.SemanticAccents = md.SemanticAccents
	}

	if mode == "list" {
		return info, nil
	}

	// compact and full: include theme colors and layout names
	info.ThemeColors = make(map[string]string, len(analysis.Theme.Colors))
	for _, c := range analysis.Theme.Colors {
		info.ThemeColors[c.Name] = c.RGB
	}

	// Stable content identity for change detection / cache keys.
	info.SHA256 = analysis.Hash

	// Per-layout hints are only useful in detailed projections.
	if md := analysis.Metadata; md != nil {
		info.AccentUsageGuide = md.AccentUsageGuide
		info.SurfaceTints = md.SurfaceTints
		info.DataPalette = md.DataPalette
		if len(md.LayoutHints) > 0 {
			info.LayoutHints = md.LayoutHints
		}
	}
	if len(info.AccentUsageGuide) == 0 {
		info.AccentUsageGuide = deriveAccentUsageGuide(analysis.Theme.Colors, info.ColorRoles)
		info.AccentUsageGuideDerived = len(info.AccentUsageGuide) > 0
	}
	grid := template.ResolveTemplateGrid(analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	info.Grid = &grid

	// Canonical family coverage + derivable-layout readiness let agents vet a
	// template's planning surface without escalating to examine_template.
	info.CanonicalCoverage = buildSkillCanonicalCoverage(analysis.Layouts)
	info.DerivableLayouts = buildSkillDerivableLayouts(analysis.Layouts)

	// Generate layout preview PNGs (best-effort, non-blocking). Skipped in
	// read-only mode so discovery writes no cache files; downstream code already
	// treats a nil previews result as "no previews available".
	var previews *layoutpreview.Result
	if !opts.NoPreview && !opts.Index {
		ctx := opts.Ctx
		if ctx == nil {
			ctx = context.Background()
		}
		var previewErr error
		previews, previewErr = layoutpreview.GenerateContext(ctx, templatePath, analysis, nil)
		if previewErr != nil {
			slog.Warn("layout previews unavailable", "template", templatePath, "error", previewErr)
		}
		info.Previews = previewStatus(previews, previewErr)
	}

	// layout_index / a layout selector replace the all-layouts summaries
	// (go-slide-creator-iefpx): fetch one layout's detail alone, or an index.
	if opts.Index || opts.Layouts.active() {
		picked := make([]types.LayoutMetadata, 0, len(analysis.Layouts))
		for i := range analysis.Layouts {
			l := &analysis.Layouts[i]
			if opts.Layouts.match(l.ID, layoutShown(l), l.Tags, metadataAlts(l)...) {
				picked = append(picked, *l)
			}
		}
		if opts.Index {
			info.LayoutIndex = make([]layoutIndexEntry, 0, len(picked))
			for i := range picked {
				info.LayoutIndex = append(info.LayoutIndex, indexFromMetadata(&picked[i], string(template.EffectiveCanonicalType(&picked[i]))))
			}
		} else if mode == "full" {
			info.Layouts = buildFullLayoutInfos(picked, previews)
		}
		return info, nil
	}

	info.LayoutNames, info.LayoutSummaries = buildSkillLayoutSummaries(analysis.Layouts, previews)

	if mode == "full" {
		info.Layouts = buildFullLayoutInfos(analysis.Layouts, previews)
	}

	return info, nil
}

// buildSkillLayoutSummaries returns the layout names and the compact summary of
// each layout, with its preview path when previews has one.
func buildSkillLayoutSummaries(layouts []types.LayoutMetadata, previews *layoutpreview.Result) ([]string, []skillLayoutSummary) {
	layoutNames := make([]string, len(layouts))
	layoutSummaries := make([]skillLayoutSummary, len(layouts))
	for i, l := range layouts {
		layoutNames[i] = layoutShown(&layouts[i])
		summary := skillLayoutSummary{
			ID:            l.ID,
			Name:          layoutShown(&layouts[i]),
			CanonicalType: string(template.EffectiveCanonicalType(&layouts[i])),
		}

		// Compact and full projections share examine-template's physical
		// placeholder list, including utility chrome and no synthetic aliases.
		projected := examine.ProjectLayoutPlaceholders(&l)
		phs := make([]skillPlaceholderCompact, len(projected))
		for k, ph := range projected {
			phs[k] = skillPlaceholderCompact{
				ID:              ph.ID,
				Type:            ph.Type,
				AutoFilled:      ph.AutoFilled,
				Role:            ph.Role,
				MaxChars:        ph.MaxChars,
				MaxCharsPerLine: ph.MaxCharsPerLine,
			}
		}
		if len(phs) > 0 {
			summary.Placeholders = phs
		}

		if previews != nil {
			if p, ok := previews.Paths[l.ID]; ok {
				summary.PreviewPNGPath = p
			}
		}
		layoutSummaries[i] = summary
	}
	return layoutNames, layoutSummaries
}

// skillTableStyles lists the table styles the template at templatePath
// defines: empty (never nil) when it cannot be opened.
func skillTableStyles(templatePath string) []skillTableStyle {
	reader, err := template.OpenTemplate(templatePath)
	if err != nil {
		return []skillTableStyle{}
	}
	defer func() { _ = reader.Close() }()
	entries := reader.TableStyles()
	tblStyles := make([]skillTableStyle, len(entries))
	for i, e := range entries {
		tblStyles[i] = skillTableStyle{ID: e.ID, Name: e.Name}
	}
	return tblStyles
}

func canonicalContentBodySizes(layouts []types.LayoutMetadata, contentLayoutID string) (templatePt, effectivePt float64) {
	for _, candidate := range layouts {
		if candidate.ID != contentLayoutID {
			continue
		}
		for _, ph := range candidate.Placeholders {
			if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
				if ph.FontSize > 4000 {
					return float64(ph.FontSize) / 100, float64(ph.FontSize) / 100
				}
				effective, _ := generator.BodySizeForDensity(ph.FontSize, 5)
				return float64(ph.FontSize) / 100, float64(effective) / 100
			}
		}
	}
	return 0, 0
}

// buildSkillSideEffects describes the disk side effects of a discovery call.
// noPreview reflects whether read-only / no-preview mode was active; disableWith
// names the surface-specific opt-out (e.g. "read_only=true" or "--no-preview").
func buildSkillSideEffects(noPreview bool, disableWith string) *skillSideEffects {
	return &skillSideEffects{
		PreviewCacheWrites: !noPreview,
		ReadOnly:           noPreview,
		PreviewCacheDir:    layoutpreview.DefaultCacheDir(),
		DisableWith:        disableWith,
	}
}

// buildFullLayoutInfos constructs detailed layout info with placeholders and previews.
func buildFullLayoutInfos(layouts []types.LayoutMetadata, previews *layoutpreview.Result) []skillLayoutInfo {
	result := make([]skillLayoutInfo, len(layouts))
	for i, l := range layouts {
		projected := examine.ProjectLayoutPlaceholders(&l)
		phs := make([]skillPlaceholderInfo, len(projected))
		for k, ph := range projected {
			raw := &l.Placeholders[k]
			phs[k] = skillPlaceholderInfo{
				ID:              ph.ID,
				Type:            ph.Type,
				AutoFilled:      ph.AutoFilled,
				Role:            ph.Role,
				RoleConfidence:  ph.RoleConfidence,
				MaxChars:        ph.MaxChars,
				MaxCharsPerLine: ph.MaxCharsPerLine,
				X:               ph.Bounds.XEMU,
				Y:               ph.Bounds.YEMU,
				Width:           ph.Bounds.WEMU,
				Height:          ph.Bounds.HEMU,
				FontFamily:      raw.FontFamily,
				FontSize:        raw.FontSize,
				FontSizePt:      fontHundredthsToPt(raw.FontSize),
				FontColor:       raw.FontColor,
			}
		}
		tags := l.Tags
		if tags == nil {
			tags = []string{}
		}
		ct := template.EffectiveCanonicalType(&layouts[i])
		li := skillLayoutInfo{
			Name:                layoutShown(&layouts[i]),
			ID:                  l.ID,
			Tags:                tags,
			CanonicalType:       string(ct),
			CanonicalFamily:     string(ct.Family()),
			CanonicalConfidence: l.CanonicalConfidence,
			Placeholders:        phs,
			Capacity: skillCapacity{
				MaxBullets:   l.Capacity.MaxBullets,
				MaxTextLines: l.Capacity.MaxTextLines,
				HasImageSlot: l.Capacity.HasImageSlot,
				HasChartSlot: l.Capacity.HasChartSlot,
			},
		}
		if previews != nil {
			if p, ok := previews.Paths[l.ID]; ok {
				li.PreviewPNGPath = p
			}
		}
		result[i] = li
	}
	return result
}

// buildColorRoles derives color_roles from a template's theme colors.
// It reports white-on-accent safety separately for body and large text, then
// prefers body-safe accents for primary/secondary fill roles.
func buildColorRoles(colors []types.ThemeColor) *skillColorRoles {
	white := svggen.MustParseColor("#FFFFFF")

	// accentOrder is the order we check accents for white-text safety.
	accentOrder := []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6"}

	safeLarge := make([]string, 0, len(accentOrder))
	safeBody := make([]string, 0, len(accentOrder))
	nearBackground := make([]string, 0, len(accentOrder))
	backgroundHex := findColorHex(colors, "lt1")
	background, bgErr := svggen.ParseColor(backgroundHex)
	for _, name := range accentOrder {
		hex := findColorHex(colors, name)
		if hex == "" {
			continue
		}
		c, err := svggen.ParseColor(hex)
		if err != nil {
			continue
		}
		ratio := c.ContrastWith(white)
		if ratio >= svggen.WCAGAALarge {
			safeLarge = append(safeLarge, name)
		}
		if ratio >= svggen.WCAGAANormal {
			safeBody = append(safeBody, name)
		}
		if bgErr == nil && c.ContrastWith(background) < 2 {
			nearBackground = append(nearBackground, name)
		}
	}

	roles := &skillColorRoles{
		PrimaryFill:           "accent1",
		SecondaryFill:         "accent2",
		BodyFill:              "lt2",
		BodyText:              "dk1",
		WhiteTextSafe:         safeBody,
		WhiteTextSafeBody:     safeBody,
		WhiteTextSafeLarge:    safeLarge,
		NearBackgroundAccents: nearBackground,
		InkOnAccent:           buildInkOnAccent(colors),
	}

	// Prefer body-safe accents, then large-text-safe accents. A theme with no
	// qualifying accent must not recommend a near-background fill for white
	// text; use a qualifying dark theme slot instead. Patterns default to the
	// same slot (patterns.PrimaryFillCandidates, ExpandContext.DefaultAccent;
	// go-slide-creator-2mia4).
	candidates := patterns.PrimaryFillCandidates(colors)
	roles.PrimaryFill, roles.SecondaryFill = "", ""
	if len(candidates) > 0 {
		roles.PrimaryFill = candidates[0]
		roles.SecondaryFill = candidates[0]
	}
	if len(candidates) > 1 {
		roles.SecondaryFill = candidates[1]
	}

	return roles
}

// findColorHex returns the hex value for a named theme color, or "".
func findColorHex(colors []types.ThemeColor, name string) string {
	for _, c := range colors {
		if c.Name == name {
			return c.RGB
		}
	}
	return ""
}

// contentCanonicalFamilies enumerates the four content-bearing canonical layout
// families every template is expected to provide. Utility families (Blank,
// Blank+Title) are intentionally excluded — they are not planning targets.
var contentCanonicalFamilies = []types.CanonicalLayoutFamily{
	types.LayoutFamilyTitleSlide,
	types.LayoutFamilySectionDivider,
	types.LayoutFamilyOneContent,
	types.LayoutFamilyQAClosing,
}

// buildSkillCanonicalCoverage reports, for each content-bearing canonical family,
// whether the template provides a covering layout and which layouts cover it.
// Absent families are still listed with present=false so agents see the full
// coverage matrix (mirrors examine_template's canonical_coverage).
func buildSkillCanonicalCoverage(layouts []types.LayoutMetadata) map[string]skillCanonicalCoverage {
	byFamily := template.CanonicalFamilyCoverage(layouts)
	out := make(map[string]skillCanonicalCoverage, len(contentCanonicalFamilies))
	for _, fam := range contentCanonicalFamilies {
		names := byFamily[fam]
		out[string(fam)] = skillCanonicalCoverage{
			Family:  string(fam),
			Present: len(names) > 0,
			Layouts: names,
		}
	}
	return out
}

// buildSkillDerivableLayouts projects template.DerivableLayouts into the
// skill-info wire shape.
func buildSkillDerivableLayouts(layouts []types.LayoutMetadata) []skillDerivableLayout {
	dls := template.DerivableLayouts(layouts)
	out := make([]skillDerivableLayout, len(dls))
	for i, d := range dls {
		out[i] = skillDerivableLayout{Name: d.Name, Ready: d.Ready, Missing: d.Missing, RequestVia: d.RequestVia}
		if d.AddressableAs != "" {
			out[i].AddressableAs = &d.AddressableAs
		}
	}
	return out
}

// fontHundredthsToPt converts a font size in hundredths of a point (the OOXML /
// PlaceholderInfo.FontSize unit) to points. Returns 0 when unknown.
func fontHundredthsToPt(hundredths int) float64 {
	if hundredths <= 0 {
		return 0
	}
	return float64(hundredths) / 100.0
}

// readyDiagramTypeNames returns the names of diagram types with Status "ready".
func readyDiagramTypeNames() []string {
	caps := svggen.DiagramCapabilitiesReady()
	names := make([]string, len(caps))
	for i, c := range caps {
		names[i] = c.Type
	}
	return names
}

// buildSupportedTypes derives visual types from their capability registries.
func buildSupportedTypes() skillSupportedTypes {
	chartCaps := svggen.ChartCapabilities()
	chartTypes := make([]string, len(chartCaps))
	for i, capability := range chartCaps {
		chartTypes[i] = capability.Type
	}
	sort.Strings(chartTypes)
	return skillSupportedTypes{
		SlideTypes: []string{
			"title",
			"content",
			"two-column",
			"image",
			"chart",
			"comparison",
			"blank",
			"section",
			"diagram",
		},
		ChartTypes:          chartTypes,
		DiagramTypes:        readyDiagramTypeNames(),
		ChartCapabilities:   chartCaps,
		DiagramCapabilities: svggen.DiagramCapabilitiesReady(),
		GridCellTypes:       []string{"shape", "table", "icon", "image", "diagram", "composite"},
		ShapeGeometries:     buildShapeGeometries(),
		DataFormatHints:     buildDataFormatHints(),
	}
}

// composeExampleSlides are the copy-ready compose examples skill-info
// advertises. Each is a COMPLETE json2pptx slide — slide_type + layout_id, an
// action title, a source on every numeric example — so it validates and
// renders as the only slide of a deck exactly as emitted. Pattern values
// follow each pattern's current schema (array-valued patterns take the array
// itself, never an object wrapping it: {panels:[…]} / {kpis:[…]} wrappers or
// bare {"type":"blank", "compose":…} fragments are rejected by validate_input
// (go-slide-creator-8wv63); TestComposeExamplesRoundTrip validates (fit_report) and generates every
// one on tracked templates and p-style.
//
// The last example is the composed proof slide — a dominant chart, a KPI
// region and a timeline footer all proving one title — that list_slide_kinds
// returns as raw_json2pptx's composed_example (composedProofSlideExample), so
// the DeckSpec path and skill-info share one copy (go-slide-creator-tknmi).
var composeExampleSlides = []skillComposeExample{
	{
		Title:       "Vertical: panels above a pull-quote",
		Description: "Stylish-panels (65% height) sit above a pull-quote (35%): the pillars and the line that frames them prove one title. stylish-panels values are the panel array itself.",
		JSON: json.RawMessage(`{
  "slide_type": "content",
  "layout_id": "blank-title",
  "content": [{"placeholder_id": "title", "type": "text", "text_value": "We set 3 goals to focus"}],
  "compose": {
    "direction": "vertical",
    "gap": 12,
    "segments": [
      {"size_pct": 65, "pattern": {"name": "stylish-panels", "values": [
        {"title": "Focus the core", "body": ["Exit two sub-scale markets", "Reinvest in the top three accounts"]},
        {"title": "Build the platform", "body": ["One shared data layer", "Self-serve onboarding"]},
        {"title": "Grow the people", "body": ["Leadership bench for each region", "Skills academy for analysts"]}
      ]}},
      {"size_pct": 35, "pattern": {"name": "pull-quote", "values": {"quote": "Strategy is choosing what not to do.", "attribution": "Chief Executive"}}}
    ]
  }
}`),
	},
	{
		Title:       "Vertical: KPI strip above a step strip",
		Description: "kpi-3up (40% height) states the result, a chevron numbered-step-strip (60%) the plan it justifies. kpi-3up values are the KPI array itself; the slide cites a source because it shows numbers.",
		JSON: json.RawMessage(`{
  "slide_type": "content",
  "layout_id": "blank-title",
  "source": "Illustrative",
  "content": [{"placeholder_id": "title", "type": "text", "text_value": "We win 42% of all bids"}],
  "compose": {
    "direction": "vertical",
    "gap": 12,
    "segments": [
      {"size_pct": 40, "pattern": {"name": "kpi-3up", "values": [
        {"big": "42%", "small": "Win rate"},
        {"big": "$1.2M", "small": "New ARR"},
        {"big": "12", "small": "New logos"}
      ]}},
      {"size_pct": 60, "pattern": {"name": "numbered-step-strip", "values": {"style": "chevron", "steps": [
        {"label": "Discover", "body": "Qualify 40 target accounts with the pilot playbook"},
        {"label": "Pilot", "body": "Run two regions for one quarter and track win rate weekly"},
        {"label": "Scale", "body": "Roll out to all six regions once win rate holds above 40%"}
      ]}}}
    ]
  }
}`),
	},
	{
		Title:       "Horizontal: svggen chart beside a native pattern",
		Description: "An svggen bar chart diagram segment (55% width) beside native labeled-rows (45%). The diagram segment is the third XOR alternative to pattern/compose, so the native pattern is not flattened through a single-cell grid; give it alt text.",
		JSON: json.RawMessage(`{
  "slide_type": "content",
  "layout_id": "blank-title",
  "source": "Illustrative",
  "content": [{"placeholder_id": "title", "type": "text", "text_value": "We lose 60% at first review"}],
  "compose": {
    "direction": "horizontal",
    "gap": 12,
    "segments": [
      {"size_pct": 55, "diagram": {"type": "bar", "title": "Leads lost at each stage (%)", "alt": "Qualification loses 60% of leads; later stages lose 25% or less",
        "data": {"categories": ["Qualify", "Propose", "Negotiate", "Close"], "series": [{"name": "Leads lost", "values": [60, 25, 15, 10]}]}}},
      {"size_pct": 45, "pattern": {"name": "labeled-rows", "values": {"rows": [
        {"label": "Cause", "body": "Inbound leads reach a rep before anyone checks budget or fit."},
        {"label": "Fix", "body": "A dedicated qualifier screens every lead within one day."},
        {"label": "Ask", "body": "Approve one qualifier role for Q1."}
      ]}}}
    ]
  }
}`),
	},
	{
		Title:       "Nested: dominant chart + KPI region + timeline footer",
		Description: "Several supporting views proving ONE title: a vertical envelope whose top 65% nests a horizontal split (line chart 66% | metric-list 34%) above a full-width timeline footer (35%). The narrow KPI column holds 3 short metrics with no detail lines; the footer stops carry the month in the label (a separate date row needs a taller footer than this split leaves). This is the slide list_slide_kinds returns as raw_json2pptx composed_example.",
		JSON: json.RawMessage(`{
  "slide_type": "content",
  "layout_id": "blank-title",
  "source": "Illustrative",
  "content": [{"placeholder_id": "title", "type": "text", "text_value": "Q4 sales rose 75% on Q1"}],
  "compose": {
    "direction": "vertical",
    "gap": 6,
    "segments": [
      {"size_pct": 65, "compose": {"direction": "horizontal", "gap": 6, "segments": [
        {"size_pct": 66, "diagram": {"type": "line", "title": "Quarterly revenue (€m)", "alt": "Quarterly revenue rises from €12m in Q1 to €21m in Q4",
          "data": {"categories": ["Q1", "Q2", "Q3", "Q4"], "series": [{"name": "Revenue", "values": [12, 14, 17, 21]}]}}},
        {"size_pct": 34, "pattern": {"name": "metric-list", "values": {"items": [
          {"value": "+75%", "label": "Revenue growth"},
          {"value": "32%", "label": "Gross margin"},
          {"value": "4", "label": "Markets live"}
        ]}}}
      ]}},
      {"size_pct": 35, "pattern": {"name": "timeline-horizontal", "values": [
        {"label": "Oct: Design"},
        {"label": "Nov: Pilot"},
        {"label": "Dec: Rollout"}
      ]}}
    ]
  }
}`),
	},
}

// composedProofSlideExample returns the composed proof slide (the last
// composeExampleSlides entry) wrapped as a DeckSpec raw_json2pptx slide, the
// form list_slide_kinds hands a DeckSpec author: the semantic spec stays the
// source and only this one slide drops to raw json2pptx.
func composedProofSlideExample() map[string]any {
	var slide map[string]any
	if err := json.Unmarshal(composeExampleSlides[len(composeExampleSlides)-1].JSON, &slide); err != nil {
		panic(fmt.Sprintf("composed proof slide example is not valid JSON: %v", err))
	}
	return map[string]any{"kind": "raw_json2pptx", "slide": slide}
}

// buildComposeEntry returns the compose envelope skill-info descriptor with
// the capability caps drawn from composeCapabilities() and the copy-ready
// composeExampleSlides, so an agent can copy-adapt without reading the raw
// input schema.
func buildComposeEntry() *skillComposeEntry {
	caps := composeCapabilities()
	return &skillComposeEntry{
		Description:             "Compose envelope: stack two or more sibling regions on one slide when they all prove the slide's one title (unrelated conclusions belong on separate slides). Each segment hosts exactly one pattern, compose, diagram, shape_grid, table, text or image. Heading/caption reserve space before fit; vertical size:content measures intrinsic height. Per-seam gaps and divider control seams. Smart allocation measures remaining demand while preserving fixed shares. Direction picks vertical stack or horizontal side-by-side; size_pct controls share (defaults to equal). Every example is a complete slide (slide_type + layout_id + action title, source on numbers) that validates as emitted; pattern values follow show_pattern's schema. Use recommend_visual to discover high-affinity pattern pairs (Category=='compose'). Optional banner (above) and callout (below) decoration bands attach to the envelope without consuming a segment slot.",
		Directions:              append([]string(nil), caps.Directions...),
		MaxSegments:             caps.MaxSegments,
		MaxNestingDepth:         caps.MaxNestingDepth,
		MaxLeafPatterns:         caps.MaxLeafPatterns,
		SmartCompose:            caps.SupportsSmartCompose,
		NestedCompose:           caps.SupportsNestedCompose,
		SupportsBanner:          true,
		SupportsCallout:         true,
		SupportsDiagramSegments: caps.SupportsDiagramSegments,
		Examples:                append([]skillComposeExample(nil), composeExampleSlides...),
	}
}

// buildDeprecations returns the list of deprecated features with their replacements.
// buildIconPolicy returns the deck-wide icon contract surfaced to skill-info
// readers. Mirrors the no-emoji rule documented in
// skills/generate-deck/SKILL.md (Icon Names) and docs/INPUT_FORMAT.md, and
// the validators in internal/patterns/{cardgrid,iconrow,herodetail}.go.
func buildIconPolicy() *skillIconPolicy {
	return &skillIconPolicy{
		NoEmoji:         true,
		AcceptedSources: []string{"name", "path", "url", "svg_data"},
		Description: "Emoji codepoints are rejected anywhere in deck JSON " +
			"(icon fields, pattern values, shape text, titles, bullets). " +
			"Use a bundled SVG icon name (preferred) or supply a user icon " +
			"via path / url / svg_data. Exactly one of " +
			"name|path|url|svg_data must be set per IconInput.",
		BundledCatalog: "list_icons (MCP) or `json2pptx icons list` (CLI)",
	}
}

func buildDeprecations() []skillDeprecation {
	return []skillDeprecation{
		{
			Feature:     "value (untyped content field)",
			Replacement: "Use typed fields: text_value, bullets_value, table_value, chart_value, diagram_value, image_value, body_and_bullets_value, bullet_groups_value",
			Note:        "The legacy \"value\" field (json.RawMessage) is still accepted for backward compatibility but should not be used in new decks. Typed fields provide schema validation and clearer intent.",
		},
		{
			Feature:     "Raw template placeholder names (e.g. \"Title 1\", \"Content Placeholder 2\")",
			Replacement: "Use portable placeholder IDs: title, subtitle, body, body_2",
			Note:        "Raw OOXML placeholder names are template-specific and resolved via semantic fallback. Portable IDs work across all templates and resolve at the exact tier.",
		},
	}
}

// buildShapeGeometries returns the sorted list of all known preset geometry names.
func buildShapeGeometries() []string {
	geoms := pptx.KnownGeometries()
	names := make([]string, len(geoms))
	for i, g := range geoms {
		names[i] = string(g)
	}
	sort.Strings(names)
	return names
}

// buildDataFormatHints returns the expected data format for each chart and diagram type.
func buildDataFormatHints() map[string]skillDataFormat {
	return map[string]skillDataFormat{
		// --- Charts ---
		"butterfly_chart": {
			RequiredKeys: []string{"categories", "left", "right"},
			Description:  "categories: 2–12 center labels; left / right: {name, values:number[]} with one finite nonnegative value per category. Both sides use one shared magnitude scale; magnitudes are nonnegative (zero allowed), with left bars drawn to the left.",
		},
		"mekko_chart": {
			RequiredKeys: []string{"segments"},
			Description:  "segments: 2–8 {name, width, parts:[{name, value}]}; width is a positive finite segment weight. Each segment has the same ordered 2–6 part names with finite nonnegative values and a positive total. Widths determine horizontal share; each segment's parts sum to 100% vertically.",
		},
		"combo_chart": {
			RequiredKeys: []string{"categories"},
			OptionalKeys: []string{"series", "bars", "lines", "secondary_axis", "bar_unit", "line_unit", "highlight", "data_labels"},
			Description:  "categories: 2–12 shared labels. Series, one finite value per category: series: [{name, values:number[], type?:\"bar\"|\"line\"}] (1–3 bars, 1–2 lines), or the older bars / lines lists; not both. bar_unit / line_unit label the axes; secondary_axis:true puts lines on a right scale (required when the units differ). highlight names one bar series.",
		},
		"bar": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"colors", "x_label", "y_label", "annotations", "data_labels", "highlight", "sort", "orientation", "y_min", "y_max"},
			Description:  "categories: string array; series: [{name, values: number[]}]. The value axis starts at zero unless a value is negative; y_min / y_max zoom it (the axis is then kept visible; y_min above the smallest bar is rejected, hiding over half of it reports chart.axis_not_zero). Up to 16 bars are labelled by default (value on each bar, no value axis or gridlines; data_labels: false or style.show_values: false opts out). sort: desc|asc|none (default desc for a single series of non-time, non-ordinal categories). orientation: \"horizontal\" for rankings or category names over ~14 characters. highlight: category indices or names painted accent1 (single series).",
		},
		"line": {
			RequiredKeys: []string{"series"},
			OptionalKeys: []string{"categories", "colors", "x_label", "y_label", "annotations", "data_labels", "highlight", "y_min", "y_max"},
			Description:  "series: [{name, values: number[]}]; categories required unless series contain time_strings or time_values. The axis starts at zero for non-negative data; y_min / y_max zoom it (y_min above the lowest point is rejected). highlight: the series (names or indices) the slide is about — kept in accent1 and labelled at the line end, the rest grey context (defaults to the one series the slide title names). A single series up to 12 points is labelled by default; markers drop past 12 points.",
		},
		"pie": {
			RequiredKeys: []string{"values"},
			OptionalKeys: []string{"categories", "colors", "highlight", "sort", "group_small_below_pct"},
			Description:  "values: number[]; categories: string[] for slice labels. Slices sort largest-first (sort: none keeps the authored order); up to 6 slices are labelled \"Name NN%\" with no legend; slices under 3% fold into \"Other\" when two or more qualify (group_small_below_pct, 0 = never); highlight paints the named slices accent1 and the rest grey. More than 7 slices: use a bar chart.",
		},
		"donut": {
			RequiredKeys: []string{"values"},
			OptionalKeys: []string{"categories", "colors", "highlight", "sort", "group_small_below_pct"},
			Description:  "values: number[]; categories: string[] for slice labels. Same defaults as pie: sorted largest-first, direct \"Name NN%\" labels up to 6 slices, small slices folded into \"Other\", highlight for the slice the slide is about.",
		},
		"area": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"colors", "x_label", "y_label", "annotations", "data_labels", "highlight", "y_min", "y_max"},
			Description:  "categories: string array; series: [{name, values: number[]}]. The filled band is measured from zero; y_min / y_max zoom the axis (kept visible; y_min above the lowest value is rejected, hiding over half of it reports chart.axis_not_zero).",
		},
		"radar": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"colors", "annotations", "data_labels"},
			Description:  "categories: string[] (min 3 axes); series: [{name, values: number[]}]",
		},
		"scatter": {
			RequiredKeys: []string{"series"},
			OptionalKeys: []string{"colors", "x_label", "y_label"},
			Description:  "series: [{name, points: [{x, y, label?}]}]",
		},
		"stacked_bar": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"colors", "x_label", "y_label", "annotations", "data_labels", "sort", "orientation", "y_min", "y_max"},
			Description:  "categories: string[]; series: [{name, values: number[]}]. Stacks are measured from zero; y_min / y_max zoom the axis (y_min above the smallest stack is rejected). Up to 16 segments carry segment labels (>= 10pt, one number format) and a bold total above each stack; data_labels: false drops both.",
		},
		"bubble": {
			RequiredKeys: []string{"series"},
			OptionalKeys: []string{"colors", "x_label", "y_label"},
			Description:  "series: [{name, points: [{x, y, size, label?}]}]",
		},
		"stacked_area": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"colors", "x_label", "y_label", "annotations", "data_labels", "y_min", "y_max"},
			Description:  "categories: string[]; series: [{name, values: number[]}] (values >= 0). Bands are measured from zero; y_min / y_max zoom the axis (y_min above the smallest stack is rejected).",
		},
		"grouped_bar": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"colors", "x_label", "y_label", "annotations", "data_labels", "highlight", "sort", "orientation", "y_min", "y_max"},
			Description:  "categories: string[]; series: [{name, values: number[]}] (min 2 series). The value axis starts at zero unless a value is negative; y_min / y_max zoom it (y_min above the smallest bar is rejected). highlight: the series the slide is about (others grey); orientation: \"horizontal\"; sort: desc|asc|none by category total.",
		},
		"small_multiples": {
			RequiredKeys: []string{"categories", "series"},
			OptionalKeys: []string{"y_scale", "highlight", "colors", "footnote"},
			Description:  "categories: string[] shared by every panel; series: 2–6 panels [{name (the panel title, required), values: number[] one per category}]. One y domain is computed from all panels so magnitudes compare (equal values sit at equal heights); y_scale: \"independent\" gives each panel its own axis and labels the chart \"compare shapes, not levels\". highlight: panel names or indices kept in the accent, the rest grey. When no panel grid fits the canvas above the readability floors the chart reports chart.plot_area_collapsed (shrink_or_split, fix.params.max_panels_per_slide): split the panels across slides.",
		},
		"waterfall": {
			RequiredKeys: []string{"points"},
			OptionalKeys: []string{"colors", "footnote", "y_min", "y_max"},
			Description:  "points: [{label, value, type: \"increase\"|\"decrease\"|\"total\"}]. The axis starts at zero whenever no running total is negative, so totals read as lengths; y_min / y_max zoom a bridge whose steps are small against its totals (the axis is then kept visible; y_min above the lowest running total is rejected, hiding over half of the smallest total reports chart.axis_not_zero).",
		},
		"funnel": {
			RequiredKeys: []string{"values"},
			OptionalKeys: []string{"categories", "neck_width", "gap", "show_percentage", "show_conversion", "style"},
			Description:  "values: [{label, value}] or number[] with categories for labels; show_percentage adds percent of the largest stage (the first stage in a narrowing funnel; default false), show_conversion adds stage-to-stage percent (default true); set both false to suppress percentages. Drawn as centred bars with the stage names on the left; style: \"tapered\" draws stacked trapezoids",
		},
		"gauge": {
			RequiredKeys: []string{"value"},
			OptionalKeys: []string{"min", "max", "thresholds", "label", "unit", "style"},
			Description:  "value: number; min/max: number; thresholds: [{value, color, label}]. Drawn as a large value over a horizontal bar; style: \"dial\" draws the speedometer arc",
		},
		"treemap": {
			RequiredKeys: []string{"nodes"},
			OptionalKeys: []string{"padding", "corner_radius", "label_position"},
			Description:  "nodes: [{label, value, children?, color?}] (alias: items or values). Cells print name + value (with share of the whole) by default; style.show_values: false shows names only.",
		},
		// --- Diagrams ---
		"timeline": {
			RequiredKeys: []string{"events"},
			OptionalKeys: []string{"milestones", "show_today", "time_unit"},
			Description:  "events: [{label, start_date, end_date}] (alias: activities); milestones: [{label, date}]",
		},
		"process_flow": {
			RequiredKeys: []string{"steps"},
			OptionalKeys: []string{"connections", "direction"},
			Description:  "steps: [{id, label, type?, color?}]; connections: [{from, to, label?}]; direction: \"horizontal\"|\"vertical\"",
		},
		"pyramid": {
			RequiredKeys: []string{"levels"},
			OptionalKeys: []string{"gap", "top_width_ratio"},
			Description:  "levels: [{label, description?, color?}]",
		},
		"venn": {
			RequiredKeys: []string{"circles"},
			OptionalKeys: []string{"overlap", "intersections", "circle_opacity", "overlap_ratio"},
			Description:  "circles: [{label, items: string[]}] (min 2; alias: sets); overlap: {label, items?} is what all sets share, drawn in the accent (an unnamed overlap stays neutral)",
		},
		"swot": {
			RequiredKeys: []string{"strengths", "weaknesses", "opportunities", "threats"},
			OptionalKeys: []string{"footnote"},
			Description:  "strengths/weaknesses/opportunities/threats: string[] for each quadrant",
		},
		"org_chart": {
			RequiredKeys: []string{"root"},
			OptionalKeys: []string{"node_width", "node_height"},
			Description:  "root: {name, title, children?: [{name, title, children?}...]}",
		},
		"gantt": {
			RequiredKeys: []string{"tasks"},
			OptionalKeys: []string{"milestones", "time_unit", "show_progress", "footnote"},
			Description:  "tasks: [{id, label, start_date, end_date, progress?, group?}]; milestones: [{id, label, date}]",
		},
		"matrix_2x2": {
			RequiredKeys: []string{},
			OptionalKeys: []string{"points", "quadrants", "x_axis_label", "y_axis_label", "quadrant_labels", "x_min", "x_max", "y_min", "y_max"},
			Description:  "points: [{label, x, y, size?, color?}] with x/y on a 0-100 scale by default (origin bottom-left; quadrant split at 50, NOT 0-1) — override the range with x_min/x_max/y_min/y_max (set max=1 to use 0-1 coords); OR quadrants: [{position: \"top-left\"|\"top-right\"|\"bottom-left\"|\"bottom-right\", title, items}] for coordinate-free placement",
		},
		"porters_five_forces": {
			RequiredKeys: []string{},
			OptionalKeys: []string{"forces", "industry_name", "rivalry", "new_entrants", "substitutes", "suppliers", "buyers"},
			Description:  "forces: [{type: \"rivalry\"|\"new_entrants\"|\"substitutes\"|\"suppliers\"|\"buyers\" (canonical only in array form), label?, intensity: 0.0-1.0, factors?: string[], description?}]; OR object-keyed: top-level force keys (rivalry/new_entrants/substitutes/supplier_power/buyer_power, synonyms accepted) each {label?, intensity: 0.0-1.0, description?|factors?}; industry_name: string",
		},
		"house_diagram": {
			RequiredKeys: []string{},
			OptionalKeys: []string{"roof", "sections", "floors", "foundation", "footnote"},
			Description:  "roof: string or {label}; sections: [{label, items?}] — the pillar row (strings allowed); floors: further levels drawn top to bottom under the pillar row, each a string or {label, items?} (a full-width band) or {sections: [...]} (a row of cells) — any other floors shape is refused; foundation: string or {label} — the bottom band. Example: {\"roof\": \"Leader in digital payments\", \"sections\": [{\"label\": \"Technology\", \"items\": [\"Cloud platform\"]}, {\"label\": \"Product\", \"items\": [\"Mobile wallet\"]}, {\"label\": \"People\", \"items\": [\"Talent\"]}], \"floors\": [\"Shared data platform\", {\"sections\": [\"Risk\", \"Controls\", \"Partners\"]}], \"foundation\": \"Trust and compliance\"}. Without sections, floors alone lists every level in order. One accent, neutral surfaces; at most 12 cells per level",
		},
		"business_model_canvas": {
			RequiredKeys: []string{"key_partners", "key_activities", "key_resources", "value_propositions", "customer_relations", "channels", "customer_segments", "cost_structure", "revenue_streams"},
			OptionalKeys: []string{},
			Description:  "9 BMC sections, each a string[] (e.g., key_partners: [\"Partner A\", \"Partner B\"])",
		},
		"value_chain": {
			RequiredKeys: []string{},
			OptionalKeys: []string{"primary", "support", "margin_label", "show_arrows"},
			Description:  "primary: [{label, description?, items?}]; support: [{label, description?, items?}]",
		},
		"nine_box_talent": {
			RequiredKeys: []string{},
			OptionalKeys: []string{"employees", "cells", "x_axis_label", "y_axis_label", "x_axis_labels", "y_axis_labels"},
			Description:  "employees: [{name, performance, potential}] where performance/potential are \"low\"|\"medium\"|\"high\" strings (NOT 1-3 numbers) — performance picks column (low=left), potential picks row (high=top); OR cells: [{position: {row, col} 0-2 (row 0=top/high potential, col 0=left/low performance), label?, items: string[] or [{name}]}]",
		},
		"kpi_dashboard": {
			RequiredKeys: []string{"metrics"},
			OptionalKeys: []string{"gap", "max_columns"},
			Description:  "metrics: [{label, value, unit?, change?, trend?: up|down|flat, good_direction?: up (default) | down}] (alias: kpis); trend sets the arrow, good_direction the colour: set \"down\" for a cost or a churn rate, whose fall is good",
		},
		"heatmap": {
			RequiredKeys: []string{"values"},
			OptionalKeys: []string{"row_labels", "col_labels", "color_scale"},
			Description:  "values: number[][] (2D array); row_labels/col_labels: string[]; color_scale: sequential (default), diverging, or red",
		},
		"fishbone": {
			RequiredKeys: []string{"effect"},
			OptionalKeys: []string{"categories"},
			Description:  "effect: string (problem label); categories: [{name, causes: string[]}]",
		},
		"pestel": {
			RequiredKeys: []string{},
			OptionalKeys: []string{"segments", "political", "economic", "social", "technological", "environmental", "legal"},
			Description:  "segments: [{name, items: string[]}] or individual keys (political, economic, etc.): string[]",
		},
		// The panel aliases resolve to panel_layout with a fixed layout mode
		// (svggen.panelAliasLayoutMode). They are advertised as diagram types,
		// so they need their own hint: an agent that only sees the type name
		// had to guess the payload from optional_fields
		// (go-slide-creator-umji).
		"stat_cards": {
			RequiredKeys: []string{"panels"},
			OptionalKeys: []string{"gap", "icon_size"},
			Description:  "panels: [{title, value|body, icon?, color?}] — panel_layout with layout \"stat_cards\". The NUMBER is the hero: an explicit value wins, otherwise a short body carrying a digit (\"EUR 184m\") is drawn large with title as its caption",
		},
		"icon_columns": {
			RequiredKeys: []string{"panels"},
			OptionalKeys: []string{"gap", "icon_size"},
			Description:  "panels: [{title, body, icon?, color?}] — panel_layout with layout \"columns\"; one column per panel, icon above the title",
		},
		"icon_rows": {
			RequiredKeys: []string{"panels"},
			OptionalKeys: []string{"gap", "icon_size"},
			Description:  "panels: [{title, body, icon?, color?}] — panel_layout with layout \"rows\"; one full-width row per panel, icon beside the title",
		},
		"panel_layout": {
			RequiredKeys: []string{"panels"},
			OptionalKeys: []string{"layout", "gap", "icon_size"},
			Description:  "panels: [{title, body, icon?, color?}]; layout: \"columns\"|\"rows\"|\"stat_cards\"|\"stylish_panels\" (inside data). In stat_cards the NUMBER is the hero: an explicit value wins, otherwise a short body carrying a digit (\"EUR 184m\") is drawn large with title as its caption; a prose body stays small under the title",
		},
	}
}

// computeDataFormatHintsDigest returns a stable SHA-256 hex digest of the
// canonical JSON encoding of the data format hints map. The digest is stable
// across runs because json.Marshal sorts map keys deterministically.
func computeDataFormatHintsDigest(hints map[string]skillDataFormat) string {
	b, err := json.Marshal(hints)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// buildPatternEntries builds compact (always) and full (mode=full only) pattern
// entries from the default pattern registry.
func buildPatternEntries(mode string) ([]skillPatternCompact, []skillPatternFull) {
	reg := patterns.Default()
	all := reg.List() // sorted by name

	compact := make([]skillPatternCompact, len(all))
	for i, p := range all {
		compact[i] = newPatternCompact(p, false)
	}

	if mode != "full" {
		return compact, nil
	}

	full := make([]skillPatternFull, len(all))
	for i, p := range all {
		full[i] = newPatternFull(p, false)
	}
	return compact, full
}

// printSkillInfoText outputs skill info as human-readable text.
func printSkillInfoText(info skillInfo, mode string) {
	fmt.Printf("Tool: %s %s\n", info.Tool.Name, info.Tool.Version)
	fmt.Printf("Input Formats: %s\n", strings.Join(info.InputFormats, ", "))
	fmt.Printf("Output Formats: %s\n", strings.Join(info.OutputFormats, ", "))
	fmt.Println()

	fmt.Printf("Templates (%d):\n", len(info.Templates))
	for _, t := range info.Templates {
		if mode == "list" {
			fmt.Printf("  - %s\n", t.Name)
		} else {
			fmt.Printf("  - %s (%s, %d layouts)\n", t.Name, t.AspectRatio, t.LayoutCount)
		}
	}
	fmt.Println()

	fmt.Printf("Slide Types: %s\n", strings.Join(info.SupportedTypes.SlideTypes, ", "))
	fmt.Printf("Chart Types: %s\n", strings.Join(info.SupportedTypes.ChartTypes, ", "))
	fmt.Printf("Diagram Types: %s\n", strings.Join(info.SupportedTypes.DiagramTypes, ", "))
	if info.IconPolicy != nil {
		fmt.Println()
		fmt.Println("Icon Policy:")
		fmt.Printf("  No Emoji: %t\n", info.IconPolicy.NoEmoji)
		fmt.Printf("  Accepted Sources: %s\n", strings.Join(info.IconPolicy.AcceptedSources, ", "))
		fmt.Printf("  Bundled Catalog: %s\n", info.IconPolicy.BundledCatalog)
		fmt.Printf("  %s\n", info.IconPolicy.Description)
	}
}

// emuToInches converts an EMU length to inches, rounded to three decimals.
// 914400 EMU = 1 inch.
func emuToInches(emu int64) float64 {
	if emu <= 0 {
		return 0
	}
	return math.Round(types.EMU(emu).Inches()*1000) / 1000
}

// ptrTo returns a pointer to v. SupportedTypes is a pointer so the compact
// list_templates projection can omit it (go-slide-creator-dykl).
func ptrTo[T any](v T) *T { return &v }
