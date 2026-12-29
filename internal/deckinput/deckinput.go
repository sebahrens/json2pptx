// Package deckinput holds the raw deck input model — the typed Go
// representation of the JSON deck specification accepted by the CLI/MCP
// surfaces. It lives outside package main so that internal packages (notably
// internal/semantic) can import the raw input types and produce values of
// them; package main cannot be imported.
//
// The types here were relocated verbatim from cmd/json2pptx (json_schema.go,
// json_mode.go, pattern_resolve.go, compose.go, split_slide.go). Package main
// retains thin type aliases so existing CLI/MCP/schema call sites compile
// unchanged. This is a pure relocation: JSON shapes, field tags, and behavior
// are identical. The only intentional change is that SegmentInput.hasPattern/
// hasDiagram are exported (HasPattern/HasDiagram) so package main can call them
// through the alias.
package deckinput

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/bidisafe"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// Type aliases for shape grid and table types defined in internal/jsonschema.
// These let the input types below reference the unqualified names, mirroring
// the historical layout in package main.
// ---------------------------------------------------------------------------

type ShapeGridInput = jsonschema.ShapeGridInput
type GridBoundsInput = jsonschema.GridBoundsInput
type GridRowInput = jsonschema.GridRowInput
type ConnectorSpecInput = jsonschema.ConnectorSpecInput
type GridCellInput = jsonschema.GridCellInput
type AccentBarInput = jsonschema.AccentBarInput
type GridImageInput = jsonschema.GridImageInput
type GridOverlayInput = jsonschema.GridOverlayInput
type GridImageTextInput = jsonschema.GridImageTextInput
type IconInput = jsonschema.IconInput
type ShapeSpecInput = jsonschema.ShapeSpecInput
type LinkInput = jsonschema.LinkInput
type ShapeFillInput = jsonschema.ShapeFillInput
type TableInput = jsonschema.TableInput
type TableCellInput = jsonschema.TableCellInput
type TableStyleInput = jsonschema.TableStyleInput
type OverlayShapeInput = jsonschema.OverlayShapeInput
type OverlayPointInput = jsonschema.OverlayPointInput
type OverlayAnchorCellInput = jsonschema.OverlayAnchorCellInput
type OverlayAnchorImageInput = jsonschema.OverlayAnchorImageInput

// SplitSlideExpander is the hook used by PresentationInput.UnmarshalJSON to
// expand split_slide entries. The expansion logic (expandSplitSlide) lives in
// package main alongside its other callers (mcp_repair.go), so it is injected
// here via init() rather than moved. When nil, encountering a split_slide
// during unmarshal is an error.
var SplitSlideExpander func(SplitSlideInput) ([]SlideInput, error)

// PresentationInput is the top-level typed JSON input.
// Maps to generator.GenerationRequest.
type PresentationInput struct {
	Template string `json:"template"`
	// TemplatePath is a local .pptx to use instead of a registered template
	// name (go-slide-creator-ydbk). Mutually exclusive with Template. On the
	// MCP surface it is resolved against the call's base_dir and must stay
	// inside it; on the CLI it resolves against the input JSON's directory.
	TemplatePath   string `json:"template_path,omitempty"`
	OutputFilename string `json:"output_filename,omitempty"`
	DesignMode     string `json:"design_mode,omitempty"`     // "constrained" (default) or "free"
	AccentStrategy string `json:"accent_strategy,omitempty"` // "primary" (default), "rotate", or "section-keyed"
	ViewingMode    string `json:"viewing_mode,omitempty"`    // "present" (default: projected, 12pt body / 10pt caption floor) or "read"
	Language       string `json:"language,omitempty"`        // BCP 47 text language ("de-CH"); default: JSON2PPTX_LANG, the config file, the template's own, then en-US
	TypeScale      string `json:"type_scale,omitempty"`      // "compact", "comfortable", or "presentation"; raw default is compact
	ChartOutput    string `json:"chart_output,omitempty"`    // "picture" (default: SVG picture with PNG fallback) or "native" (editable chart part for bar, line and pie charts)
	// AllowPlaceholderText downgrades WEAK_CONTENT (lorem ipsum, "Click to add
	// title") from refuse to review, for a template's sample deck or a round
	// trip. Never for a shipped deck (go-slide-creator-en10b).
	AllowPlaceholderText bool            `json:"allow_placeholder_text,omitempty"`
	Footer               *JSONFooter     `json:"footer,omitempty"`
	Chrome               *ChromeInput    `json:"chrome,omitempty"`
	ThemeOverride        *ThemeInput     `json:"theme_override,omitempty"`
	Defaults             *DefaultsInput  `json:"defaults,omitempty"`
	Grid                 *GridConfig     `json:"grid,omitempty"`
	Structure            *StructureInput `json:"structure,omitempty"`
	// Source is the deck-level default source line: every data slide (chart,
	// table of figures, KPI / stat pattern) that cites no source of its own
	// renders this one in its source zone, so a deck built from one data set
	// does not repeat the same string on every slide (go-slide-creator-mp2p4).
	Source string       `json:"source,omitempty"`
	Slides []SlideInput `json:"slides"`

	// ControlCharSites lists the string values from which invisible bidi
	// controls / BOM were removed at decode time (go-slide-creator-7oz3c).
	// Never serialized: it feeds the INPUT_CONTROL_CHARS_REMOVED finding.
	ControlCharSites []bidisafe.Site `json:"-"`
}

// ChromeInput configures deck-level persistent chrome (footers, page numbers,
// confidentiality marks) that appear on every content slide but are suppressed
// on title and closing slides.
type ChromeInput struct {
	Sticker string `json:"sticker,omitempty"`
	// Confidentiality is a classification stamp (e.g., "Strictly confidential").
	Confidentiality string `json:"confidentiality,omitempty"`
	// ClientName is the client or company name (e.g., "Acme Corp").
	ClientName string `json:"client_name,omitempty"`
	// ProjectCode is the project identifier (e.g., "Aurora"). The footer
	// renders it as "Project <code>" unless it already starts with "Project".
	ProjectCode string `json:"project_code,omitempty"`
	// FooterDate is the date string shown in the footer (e.g., "May 2026").
	FooterDate string `json:"footer_date,omitempty"`
	// PageNumbers controls slide numbering.
	PageNumbers *PageNumbersInput `json:"page_numbers,omitempty"`
	// SectionCrumb enables running section title in the footer: the
	// slide's structure section, or on a flat deck the preceding
	// section-divider slide, as for Tracker (go-slide-creator-gl5bh).
	SectionCrumb bool `json:"section_crumb,omitempty"`
	// Tracker sets the current section name above the title of every content
	// slide inside a section, in 9pt accent1 caps with +8% letter-spacing,
	// 6pt above the title (go-slide-creator-r3gsw). The section comes from
	// structure.sections (a slide's section_title) or, on a flat deck, from the
	// most recent section-divider slide. Title, section-divider and closing
	// slides carry none, and a slide's own eyebrow wins.
	Tracker bool `json:"tracker,omitempty"`
}

// PageNumbersInput controls slide number display within chrome.
type PageNumbersInput struct {
	// Enabled turns page numbers on or off (default: true when chrome is set).
	Enabled *bool `json:"enabled,omitempty"`
	// Format is the page number format string. Supports {current} and {total}
	// placeholders (e.g., "{current} / {total}"). Default: plain slide number.
	Format string `json:"format,omitempty"`
	// Skip lists slide types that should not show page numbers (e.g., ["title", "closing"]).
	// Default: ["title", "closing"].
	Skip []string `json:"skip,omitempty"`
}

// StructureInput defines deck-level structural grammar. When present, the
// generator expands sections into a flat slide sequence with auto-generated
// section dividers and optional agenda slide. Mutually exclusive with top-level
// slides — if structure is set, slides must be empty.
type StructureInput struct {
	// Cover is the opening title slide (placed first in the deck).
	Cover *SlideInput `json:"cover,omitempty"`
	// Closing is the closing title slide (placed last in the deck).
	Closing *SlideInput `json:"closing,omitempty"`
	// AutoAgenda generates an agenda slide listing all section titles,
	// inserted after the cover slide. Requires at least 2 sections.
	AutoAgenda bool `json:"auto_agenda,omitempty"`
	// Sections defines the content groups. Each section gets an auto-generated
	// section divider slide before its content slides.
	Sections []SectionInput `json:"sections"`
}

// SectionInput defines a single section within the deck structure.
type SectionInput struct {
	// Title is the section name, used for the section divider and agenda.
	Title string `json:"title"`
	// Slides contains the content slides within this section.
	Slides []SlideInput `json:"slides"`
	// Appendix marks back matter (go-slide-creator-deb2h): the divider gets
	// no chapter number (section_number: false), auto_agenda leaves the
	// section out, and its slides' tracker / crumb read "Appendix".
	Appendix bool `json:"appendix,omitempty"`
}

// DefaultsInput provides deck-level defaults that are shallow-applied to every
// matching block before struct validation. Swap-only semantics: if a block sets
// a field inline, that field wins; otherwise the defaults value is copied in.
type DefaultsInput struct {
	TableStyle *TableStyleInput           `json:"table_style,omitempty"`
	CellStyle  *jsonschema.ShapeSpecInput `json:"cell_style,omitempty"`
}

// GridConfig specifies a deck-level layout rhythm grid that normalizes content
// positioning across all slides. When set, the generator snaps shape_grid bounds
// to the grid, ensuring titles align at the same Y and content regions start at
// the same Y across the deck.
type GridConfig struct {
	// Columns is the number of logical columns (default: 12). Currently
	// informational — column snapping is a future enhancement.
	Columns int `json:"columns,omitempty"`
	// GutterEMU is the gutter width between columns in EMU (default: 228600 = 0.25 inch).
	GutterEMU int64 `json:"gutter_emu,omitempty"`
	// TitleBaselinePct is the Y-position of the title baseline as a percentage
	// of slide height. All title placeholders align to this value (default: derived from template).
	TitleBaselinePct float64 `json:"title_baseline_pct,omitempty"`
	// ContentTopPct is the Y-position where content starts as a percentage of
	// slide height. Shape grids and body placeholders align to this value (default: derived from template).
	ContentTopPct float64 `json:"content_top_pct,omitempty"`
	// ContentBottomPct is the Y-position where content ends as a percentage of
	// slide height. Shape grids do not extend below this line (default: 92).
	ContentBottomPct float64 `json:"content_bottom_pct,omitempty"`
	// LeftMarginPct is the left margin as a percentage of slide width (default: derived from template).
	LeftMarginPct float64 `json:"left_margin_pct,omitempty"`
	// RightMarginPct is the right margin as a percentage of slide width (default: mirrors left).
	RightMarginPct float64 `json:"right_margin_pct,omitempty"`
}

// UnmarshalJSON handles both regular slides and split_slide entries.
// A split_slide entry is expanded inline into N regular SlideInput entries.
func (p *PresentationInput) UnmarshalJSON(data []byte) error {
	// Invisible bidi override / isolate controls and BOMs are removed from
	// every string before decoding: they spoof reading order and crash the
	// text shaper (go-slide-creator-7oz3c).
	data, sites := bidisafe.Neutralize(data)
	defer func() { p.ControlCharSites = sites }()
	// Use type alias to avoid infinite recursion.
	type Alias PresentationInput
	aux := &struct {
		Slides []json.RawMessage `json:"slides"`
		*Alias
	}{
		Alias: (*Alias)(p),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}

	p.Slides = nil
	// pointers is the authored address of each decoded slide. It differs from
	// the slide's index once a split_slide entry has become several slides.
	var pointers []string
	split := false
	for i, raw := range aux.Slides {
		// Probe for the "type" field to detect split_slide entries.
		var probe struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil {
			return fmt.Errorf("slide %d: %w", i+1, err)
		}

		if probe.Type == "split_slide" {
			// An omitted repeat_headers means true: a table page needs its
			// column headers (go-slide-creator-xnbnm).
			ss := SplitSlideInput{Split: SplitConfig{RepeatHeaders: true}}
			if err := json.Unmarshal(raw, &ss); err != nil {
				return fmt.Errorf("slide %d: invalid split_slide: %w", i+1, err)
			}
			if SplitSlideExpander == nil {
				return fmt.Errorf("slide %d: split_slide is not supported in this context", i+1)
			}
			expanded, err := SplitSlideExpander(ss)
			if err != nil {
				return fmt.Errorf("slide %d: %w", i+1, err)
			}
			p.Slides = append(p.Slides, expanded...)
			for range expanded {
				pointers = append(pointers, slidesPointer(i)+"/base")
			}
			split = true
		} else {
			var slide SlideInput
			if err := json.Unmarshal(raw, &slide); err != nil {
				return fmt.Errorf("slide %d: %w", i+1, err)
			}
			p.Slides = append(p.Slides, slide)
			pointers = append(pointers, slidesPointer(i))
		}
	}
	if split {
		markSlideOrigins(p.Slides, pointers)
	}

	return nil
}

// ThemeInput maps to types.ThemeOverride.
type ThemeInput struct {
	Colors    map[string]string `json:"colors,omitempty"`
	TitleFont string            `json:"title_font,omitempty"`
	BodyFont  string            `json:"body_font,omitempty"`
}

// ToThemeOverride converts ThemeInput to types.ThemeOverride.
func (t *ThemeInput) ToThemeOverride() *types.ThemeOverride {
	if t == nil {
		return nil
	}
	return &types.ThemeOverride{
		Colors:    t.Colors,
		TitleFont: t.TitleFont,
		BodyFont:  t.BodyFont,
	}
}

// SlideInput maps to generator.SlideSpec with full metadata.
// NavigatorInput is a framework navigator: the item labels of the pillars,
// cycle, process or framework slide a run of later slides elaborates, and the
// index of the item this slide is about.
type NavigatorInput struct {
	Labels  []string
	Current int
}

type SlideInput struct {
	Sticker         string `json:"sticker,omitempty"`
	StackedSplit    bool   `json:"-"`
	ImageColumnSide string `json:"-"`
	// FullFrame sizes the slide's content against the layout's full frame,
	// without the carve to the rectangle its artwork leaves free: set when
	// generation could not fit the slide in the carved one. Never read from JSON.
	FullFrame bool `json:"-"`
	// OptionalPictureSlots marks a slide whose layout may carry picture slots
	// the slide's kind never asked for (a closing slide on a layout with a
	// photo): an unfilled one is dropped without a PLACEHOLDER_UNFILLED note
	// no edit could clear (go-slide-creator-8lrlz). Set by the DeckSpec
	// compiler; never serialized.
	OptionalPictureSlots bool `json:"-"`
	// Origin is where the slide was authored when the deck's slide list is
	// not the one the author wrote (split_slide pages, a structure block);
	// nil when the slide's index is its address. Never serialized.
	Origin *SlideOrigin `json:"-"`

	// SemanticKind is the DeckSpec kind the slide was compiled from, however
	// it is drawn (pattern or bound layout); empty on raw slides. Never serialized.
	SemanticKind string `json:"-"`

	// TwoColumnFrom is the slide as authored while it is redrawn as two
	// columns before a spill (go-slide-creator-eclv2); TwoColumnTried marks a
	// slide that was tried and went back. Never serialized.
	TwoColumnFrom  *SlideInput `json:"-"`
	TwoColumnTried bool        `json:"-"`

	// Navigator is the framework thumbnail the slide carries above its title:
	// the items of the framework slide it follows, with the one this slide is
	// about lit. Derived by the DeckSpec compiler; never serialized.
	Navigator *NavigatorInput `json:"-"`

	LayoutID string `json:"layout_id,omitempty"`
	// ColumnLeftPercent preserves the requested asymmetric two-column variant
	// after layout_id is resolved to a concrete template layout. It is internal
	// and must not become a second author-facing way to specify geometry.
	ColumnLeftPercent int `json:"-"`
	// ColumnBaseLayoutID lets repeated resolution distinguish the concrete
	// layout this split belongs to from a later edited layout_id.
	ColumnBaseLayoutID string `json:"-"`
	SlideType          string `json:"slide_type,omitempty"` // Optional hint: content, title, section, chart, two-column, diagram, image, comparison, blank
	Eyebrow            string `json:"eyebrow,omitempty"`    // Small-caps label above title (e.g., "STRATEGY — Market Expansion")
	// Byline is a title slide's audience / presenter / date line; CoverAccent asks
	// for a theme-accent band when the title layout draws no artwork.
	Byline            string               `json:"byline,omitempty"`
	CoverAccent       bool                 `json:"cover_accent,omitempty"`
	SectionLine       string               `json:"section_line,omitempty"` // Section divider: the question this part answers, drawn under the title.
	Headline          string               `json:"headline,omitempty"`     // Visible slide headline for blank-canvas compositions; rendered in a reserved title band.
	Background        *BackgroundInput     `json:"background,omitempty"`
	Content           []ContentInput       `json:"content"`
	ShapeGrid         *ShapeGridInput      `json:"shape_grid,omitempty"`
	Pattern           *PatternInput        `json:"pattern,omitempty"`
	Compose           *ComposeInput        `json:"compose,omitempty"`
	Stencil           *StencilInput        `json:"stencil,omitempty"`  // Clone a stencil of the template's pack onto the slide and fill its slots (docs/STENCILS.md)
	Overlays          []*OverlayShapeInput `json:"overlays,omitempty"` // Free-floating shapes (arrows, lines, badges) rendered on top of the grid. See OverlayShapeInput for positioning.
	SpeakerNotes      string               `json:"speaker_notes,omitempty"`
	Source            string               `json:"source,omitempty"`
	NoSource          bool                 `json:"no_source,omitempty"` // The slide opts out of the deck-level default source.
	SourceLink        *LinkInput           `json:"source_link,omitempty"`
	Takeaway          string               `json:"takeaway,omitempty"`           // Optional "so what" line the title does not already state; drawn as a band above the source note, or beside the exhibit (takeaway_placement).
	TakeawayPlacement string               `json:"takeaway_placement,omitempty"` // Where the takeaway is drawn: "band" (default) under the content, or "beside" — a callout next to the exhibit, which keeps about 72% of the content width. Falls back to the band when the side panel cannot hold the text.
	Transition        string               `json:"transition,omitempty"`
	TransitionSpeed   string               `json:"transition_speed,omitempty"`
	Build             string               `json:"build,omitempty"`
	ContrastCheck     *bool                `json:"contrast_check,omitempty"`

	// SectionNumber overrides the automatic chapter number of a section
	// divider (go-slide-creator-7ldh9): false suppresses it (and the divider
	// does not count towards later numbers), a short string ("A", "02") is
	// rendered verbatim. Omitted, dividers titled Appendix / Backup / Annex /
	// Q&A / Questions / Thank you are unnumbered and every other divider gets
	// the next "01", "02", … number.
	SectionNumber *SectionNumberInput `json:"section_number,omitempty"`

	// SectionTitle is the title of the structure.sections[] entry this slide was
	// expanded from, and is what chrome.section_crumb puts in the footer
	// (go-slide-creator-ynfv). The engine sets it when expanding a structure
	// block; it is serialised so the flat slides `semantic compile` emits keep
	// their crumbs when fed back to generate (go-slide-creator-csclk.49).
	SectionTitle string `json:"section_title,omitempty"`

	// Appendix marks a section divider as the start of appendix back matter
	// (go-slide-creator-khzni): the slides after it, up to the next ordinary
	// divider, are numbered A1, A2, … in the footer instead of continuing the
	// main deck's page numbers, and are exempt from the deck-rhythm checks.
	// Dividers titled Appendix / Backup / Annex are back matter without it; the
	// engine sets it on the divider of a structure.sections[] entry marked
	// appendix: true and on a DeckSpec section kind with appendix: true.
	Appendix bool `json:"appendix,omitempty"`

	// Subtitle is the lead line under a content slide's title
	// (go-slide-creator-f99vp): it fills the layout's subtitle box when it has
	// one, else it is drawn under the title and takes its height from the body.
	// A cover's subtitle is a content item on the layout's subtitle placeholder,
	// not this field.
	Subtitle string `json:"subtitle,omitempty"`
}

// StencilInput selects a stencil from the template's stencil pack
// (<template>.stencils.pptx) and supplies its slot values. Values is addressed
// by slot path: slot "steps[2].heading" is values.steps[2].heading.
type StencilInput struct {
	ID     string         `json:"id"`
	Values map[string]any `json:"values,omitempty"`
}

// BackgroundInput defines a slide background image.
type BackgroundInput struct {
	Image string `json:"image,omitempty"` // File path to background image
	URL   string `json:"url,omitempty"`   // HTTP/HTTPS URL to download background image from
	Fit   string `json:"fit,omitempty"`   // "cover" (default), "stretch", "tile"
	// Color fills the whole slide with a solid colour — a scheme name
	// (accent1, dk1, lt2, …) or a hex value. It is how a light deck gets its
	// one dark statement slide; before go-slide-creator-uy5s the only way was
	// a full-bleed shape_grid cell, which then fought the layout's own title
	// placeholder. Text contrast is enforced against this colour, so a title
	// the template renders in near-black flips to light automatically.
	Color string `json:"color,omitempty"`
	// Overlay is a semi-transparent scrim painted over the background image
	// and under everything else, so text stays legible over a photo. The same
	// {color, alpha} shape a shape_grid image cell already accepts.
	Overlay *BackgroundOverlayInput `json:"overlay,omitempty"`
}

// BackgroundOverlayInput is the scrim over a background image.
type BackgroundOverlayInput struct {
	Color string  `json:"color,omitempty"` // Hex or scheme colour (default: dk1)
	Alpha float64 `json:"alpha,omitempty"` // Opacity 0.0-1.0 (default: 0.45)
}

// ContentInput is a discriminated union for content items.
// The "type" field determines which typed value field to use.
// For backward compat, "value" (json.RawMessage) is also supported.
type ContentInput struct {
	Heading       string     `json:"heading,omitempty"`
	PlaceholderID string     `json:"placeholder_id"`
	Type          string     `json:"type"`
	Link          *LinkInput `json:"link,omitempty"`

	// Legacy field — used when typed fields are not set.
	Value json.RawMessage `json:"value,omitempty"`

	// Typed value fields (use ONE, matching the "type" discriminator):
	TextValue           *string              `json:"text_value,omitempty"`
	BulletsValue        *[]string            `json:"bullets_value,omitempty"`
	BodyAndBulletsValue *BodyAndBulletsInput `json:"body_and_bullets_value,omitempty"`
	BodyAndLeadValue    *BodyAndLeadInput    `json:"body_and_lead_value,omitempty"`
	BulletGroupsValue   *BulletGroupsInput   `json:"bullet_groups_value,omitempty"`
	TableValue          *TableInput          `json:"table_value,omitempty"`
	ChartValue          *types.ChartSpec     `json:"chart_value,omitempty"` //nolint:staticcheck // ChartSpec is deprecated but still used for backward compat
	DiagramValue        *types.DiagramSpec   `json:"diagram_value,omitempty"`
	ImageValue          *ImageInput          `json:"image_value,omitempty"`

	// FontSize overrides the template's default font size for this content item.
	// Value is in points (e.g., 72 for 72pt). Only applies to text-based content types.
	FontSize *float64 `json:"font_size,omitempty"`

	// ParagraphSpace is the space before each paragraph after the first, in
	// points (0-36): a short list in a tall placeholder spaced to fill it.
	// Unset keeps the template's own spacing.
	ParagraphSpace *float64 `json:"paragraph_space,omitempty"`

	// PlainList writes a bullets item with no glyph and no hanging indent (a
	// slot list marked plain: true). Never read from JSON.
	PlainList bool `json:"-"`

	// PullQuote marks a text item whose last paragraph is a quotation's
	// attribution line, set smaller and secondary. Never read from JSON.
	PullQuote bool `json:"-"`

	// VerticalAlign anchors a text-based item's text in its placeholder: "top",
	// "center" or "bottom". Unset keeps the template's own anchor; it is the
	// edit SPARSE_PLACEHOLDER offers for a short list in a tall body.
	VerticalAlign string `json:"vertical_align,omitempty"`
}

// UsesLegacyValue reports whether this content item relies on the legacy
// "value" field instead of the canonical typed fields (text_value, etc.).
func (c *ContentInput) UsesLegacyValue() bool {
	if len(c.Value) == 0 {
		return false
	}
	// If any typed field is set, the legacy field is ignored.
	switch c.Type {
	case "text":
		return c.TextValue == nil
	case "bullets":
		return c.BulletsValue == nil
	case "body_and_bullets":
		return c.BodyAndBulletsValue == nil
	case "body_and_lead":
		return c.BodyAndLeadValue == nil
	case "bullet_groups":
		return c.BulletGroupsValue == nil
	case "table":
		return c.TableValue == nil
	case "chart":
		return c.ChartValue == nil
	case "diagram":
		return c.DiagramValue == nil
	case "image":
		return c.ImageValue == nil
	default:
		return false
	}
}

// ResolveValue returns the typed value for this content item.
// Priority: typed field > legacy Value json.RawMessage.
// Returns (value, error). A nil value with nil error signals
// that the caller should use the legacy decode path.
func (c *ContentInput) ResolveValue() (any, error) { //nolint:gocognit,gocyclo // one flat case per content type, each decoding its own shape
	switch c.Type {
	case "text":
		if c.TextValue != nil {
			return *c.TextValue, nil
		}
		if len(c.Value) == 0 {
			return nil, fmt.Errorf("text content requires text_value or value")
		}
		var s string
		if err := json.Unmarshal(c.Value, &s); err != nil {
			return nil, fmt.Errorf("invalid text value: %w", err)
		}
		return s, nil

	case "bullets":
		if c.BulletsValue != nil {
			return *c.BulletsValue, nil
		}
		if len(c.Value) == 0 {
			return nil, fmt.Errorf("bullets content requires bullets_value or value")
		}
		var b []string
		if err := json.Unmarshal(c.Value, &b); err != nil {
			return nil, fmt.Errorf("invalid bullets value: %w", err)
		}
		return b, nil

	case "body_and_bullets":
		if c.BodyAndBulletsValue != nil {
			return c.BodyAndBulletsValue, nil
		}
		if len(c.Value) == 0 {
			return nil, fmt.Errorf("body_and_bullets content requires body_and_bullets_value or value")
		}
		var v BodyAndBulletsInput
		if err := json.Unmarshal(c.Value, &v); err != nil {
			return nil, fmt.Errorf("invalid body_and_bullets value: %w", err)
		}
		return &v, nil

	case "body_and_lead":
		if c.BodyAndLeadValue != nil {
			return c.BodyAndLeadValue, nil
		}
		if len(c.Value) == 0 {
			return nil, fmt.Errorf("body_and_lead content requires body_and_lead_value or value")
		}
		var v BodyAndLeadInput
		if err := json.Unmarshal(c.Value, &v); err != nil {
			return nil, fmt.Errorf("invalid body_and_lead value: %w", err)
		}
		return &v, nil

	case "bullet_groups":
		if c.BulletGroupsValue != nil {
			return c.BulletGroupsValue, nil
		}
		if len(c.Value) == 0 {
			return nil, fmt.Errorf("bullet_groups content requires bullet_groups_value or value")
		}
		var v BulletGroupsInput
		if err := json.Unmarshal(c.Value, &v); err != nil {
			return nil, fmt.Errorf("invalid bullet_groups value: %w", err)
		}
		return &v, nil

	case "table":
		if c.TableValue != nil {
			return c.TableValue, nil
		}
		if len(c.Value) == 0 {
			return nil, fmt.Errorf("table content requires table_value or value")
		}
		var v TableInput
		if err := json.Unmarshal(c.Value, &v); err != nil {
			return nil, fmt.Errorf("invalid table value: %w", err)
		}
		return &v, nil

	case "chart":
		if c.ChartValue != nil {
			return c.ChartValue, nil
		}
		// nil signals: use legacy decode path in json_mode.go
		return nil, nil

	case "diagram":
		if c.DiagramValue != nil {
			return c.DiagramValue, nil
		}
		return nil, nil

	case "image":
		if c.ImageValue != nil {
			return c.ImageValue, nil
		}
		return nil, nil

	default:
		return nil, fmt.Errorf("%s", UnknownContentTypeMessage(c.Type))
	}
}

// BodyAndBulletsInput maps to generator.BodyAndBulletsContent.
type BodyAndBulletsInput struct {
	Body         string   `json:"body"`
	Bullets      []string `json:"bullets"`
	TrailingBody string   `json:"trailing_body,omitempty"`
	// InheritLead keeps the lead paragraph in the layout's own text style (no
	// forced bold) and bullets it with the list glyph where the layout's level
	// draws none: set where a slot or kind fills a template's placeholder, as a
	// plain string slot would. Never read from JSON.
	InheritLead bool `json:"-"`
	// Plain writes the bullets with no glyph and no hanging indent (a slot
	// list the author marked plain: true). Never read from JSON.
	Plain bool `json:"-"`
}

// BodyAndLeadInput maps to generator.BodyAndLeadContent.
type BodyAndLeadInput struct {
	Lead    string   `json:"lead"`    // Lead-in paragraph (bold, one 2pt step above the bullets)
	Bullets []string `json:"bullets"` // Supporting bullets (sized by the body density policy)
}

// BulletGroupsInput maps to generator.BulletGroupsContent.
type BulletGroupsInput struct {
	Body         string             `json:"body,omitempty"`
	Groups       []BulletGroupInput `json:"groups"`
	TrailingBody string             `json:"trailing_body,omitempty"`
	// Stacked keeps header over body at any group count. Never read from JSON.
	Stacked bool `json:"-"`
}

// BulletGroupInput maps to generator.BulletGroup.
type BulletGroupInput struct {
	Header     string   `json:"header,omitempty"`
	Body       string   `json:"body,omitempty"`
	Bullets    []string `json:"bullets"`
	GroupLabel string   `json:"group_label,omitempty"` // Small-caps accent label above header
}

// ImageInput maps to generator.ImageContent.
type ImageInput struct {
	FocalPoint *types.ImageFocalPoint `json:"focal_point,omitempty"`
	Path       string                 `json:"path,omitempty"`
	URL        string                 `json:"url,omitempty"` // HTTP/HTTPS URL to download the image from
	Alt        string                 `json:"alt,omitempty"`
	Fit        string                 `json:"fit,omitempty"` // "cover" (default) or "contain"
	// Caption is a line set directly under the picture, inside the frame the
	// picture would have filled.
	Caption string `json:"caption,omitempty"`
}

// JSONFooter configures slide footer injection.
type JSONFooter struct {
	// Enabled is the master switch — when false, no footers are injected
	Enabled bool `json:"enabled"`

	// LeftText is the left footer text (e.g., "Acme Corp | Confidential")
	LeftText string `json:"left_text,omitempty"`
}

// PatternInput is the JSON schema for pattern-based slides.
// Placed at the same level as shape_grid in SlideInput (XOR — D1).
type PatternInput struct {
	Name          string                      `json:"name"`
	Values        json.RawMessage             `json:"values"`
	Overrides     json.RawMessage             `json:"overrides,omitempty"`
	CellOverrides map[string]json.RawMessage  `json:"cell_overrides,omitempty"`
	Callout       *patterns.PatternCallout    `json:"callout,omitempty"`
	Bounds        *jsonschema.GridBoundsInput `json:"bounds,omitempty"`
	MaxHeightPct  float64                     `json:"max_height_pct,omitempty"`
	// VerticalAlign places a content-sized pattern block in its area: "auto"
	// (default; a dense block hangs from the body line, a sparse one is
	// composed — one type step up, optical centre, go-slide-creator-yhzxt),
	// "top", "center", "bottom" or "stretch" (go-slide-creator-e17xy).
	VerticalAlign    string `json:"vertical_align,omitempty"`
	DefaultTypeScale string `json:"-"` // inherited deck policy; overrides.type_scale wins
	// FrameStep is the least fallback ladder step the pattern expands at
	// (shapegrid.FrameStepScale), raised when generation refused the slide at
	// a larger frame scale. Never read from JSON.
	FrameStep int `json:"-"`
}

// ComposeInput defines a composition envelope that arranges multiple patterns
// on a single slide. Each segment is independently validated and expanded,
// then the resulting grids are merged into a single ShapeGridInput.
//
// Banner and Callout are envelope-level decorations rendered respectively
// above and below the merged grid. They do NOT consume a segment slot, so
// agents can add a Strategy-House-style banner without sacrificing a segment
// budget to a faux-banner pattern like pull-quote.
type ComposeInput struct {
	GapSet       bool                     `json:"-"`
	Gaps         []float64                `json:"gaps,omitempty"`
	Divider      bool                     `json:"divider,omitempty"`
	Direction    string                   `json:"direction"`               // "vertical" or "horizontal"
	Gap          float64                  `json:"gap,omitempty"`           // Gap in points between segments (default: 8)
	SmartCompose bool                     `json:"smart_compose,omitempty"` // Auto-balance segment sizes by content density
	Segments     []SegmentInput           `json:"segments"`
	Banner       *patterns.BannerSpec     `json:"banner,omitempty"`  // Optional banner band rendered above the merged grid
	Callout      *patterns.PatternCallout `json:"callout,omitempty"` // Optional callout band rendered below the merged grid
	// TypeScale is the deck's type-scale policy, stamped on the native leaves
	// (text, table, image) so they grow into their pane like a pattern's text.
	TypeScale string `json:"-"`
	// FrameStep is the least fallback ladder step the envelope expands at.
	// Never read from JSON.
	FrameStep int `json:"-"`
}

// SegmentInput defines one child within a compose envelope. A segment hosts
// exactly one of `pattern` (a leaf pattern expansion), `compose` (a nested
// envelope that recursively expands and merges into the parent grid), or
// `diagram` (a standalone svggen-rendered diagram placed in its own region
// of the merged grid). The XOR is enforced by validateCompose. Nesting depth
// is capped at composeMaxNestingDepth and the total number of leaf segments
// (pattern + diagram) across the tree is capped at composeMaxLeafPatterns.
//
// Diagram segments are the canonical way to let a native pattern coexist
// with an svggen chart/diagram on the same slide without flattening the
// pattern through a single-cell grid: each segment owns its own merged
// region, and the envelope's gap/gutter applies uniformly across all three
// segment kinds. See go-slide-creator-zg8q.6.
type SegmentInput struct {
	Heading   string                     `json:"heading,omitempty"`
	Caption   string                     `json:"caption,omitempty"`
	Size      string                     `json:"size,omitempty"`
	ShapeGrid *jsonschema.ShapeGridInput `json:"shape_grid,omitempty"`
	Table     *jsonschema.TableInput     `json:"table,omitempty"`
	Text      *ComposeTextInput          `json:"text,omitempty"`
	Image     *jsonschema.GridImageInput `json:"image,omitempty"`
	Pattern   PatternInput               `json:"pattern,omitempty"`
	Compose   *ComposeInput              `json:"compose,omitempty"`
	Diagram   *types.DiagramSpec         `json:"diagram,omitempty"`
	SizePct   float64                    `json:"size_pct,omitempty"` // Percentage of available space (0 = equal split)
}

// HasPattern reports whether the segment carries a leaf pattern (non-empty
// pattern name). An empty Pattern struct is treated as "unset" so the XOR
// check in validateCompose can distinguish leaves from nested compose
// segments.
func (s SegmentInput) HasPattern() bool {
	return s.Pattern.Name != ""
}

// HasDiagram reports whether the segment carries a standalone diagram.
// A nil DiagramSpec is treated as "unset" so the XOR check in
// validateCompose can distinguish diagram segments from pattern / compose
// segments.
func (s SegmentInput) HasDiagram() bool {
	return s.Diagram != nil
}

// SplitSlideInput represents a split_slide entry in the slides array.
type SplitSlideInput struct {
	Type  string      `json:"type"` // must be "split_slide"
	Base  SlideInput  `json:"base"`
	Split SplitConfig `json:"split"`
}

// SplitConfig controls how the base slide's table data is windowed.
type SplitConfig struct {
	By            string `json:"by"`                       // only "table.rows"
	GroupSize     int    `json:"group_size"`               // rows per page
	TitleSuffix   string `json:"title_suffix,omitempty"`   // e.g. " ({page}/{total})"
	RepeatHeaders bool   `json:"repeat_headers,omitempty"` // repeat table headers on each page
}

// ComposeTextInput is a native pane of body text and bullet paragraphs.
type ComposeTextInput struct {
	Body    string   `json:"body,omitempty"`
	Bullets []string `json:"bullets,omitempty"`
}
