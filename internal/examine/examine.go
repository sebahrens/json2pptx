// Package examine implements the reusable template-examination service behind
// the `json2pptx examine-template` CLI subcommand. It takes a user-provided
// PPTX template and produces a single, machine- and human-readable report
// describing what the template supports: its theme, slide dimensions, every
// slide layout with canonical layout/placeholder roles, font-aware character
// budgets, exact placeholder bounds, z-order, derived content zones, the
// four-family canonical coverage, derivable higher-level layouts, and a
// FindingEnvelope folding every diagnostic (including TPL.LAYOUT.MISSING_ROLE
// for an absent canonical family).
//
// The service is read-only: it reports facts, preview geometry, and
// remediation suggestions only — it never mutates the template. It is consumed
// by the CLI (which materialises the report into a directory of artifacts) and
// is structured so the report-building core (BuildReport) is testable from
// synthetic layouts without a PPTX on disk.
package examine

import (
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Default 16:9 slide dimensions in EMU, used when presentation.xml omits sldSz.
const (
	defaultSlideWidthEMU  = 12192000
	defaultSlideHeightEMU = 6858000
)

// CodeLayoutMissingRole is the legacy finding code emitted when a template lacks
// one of the four content-bearing canonical layout families. The shared
// envelope adapter namespaces it to "TPL.LAYOUT.MISSING_ROLE" via
// diagnostics.ClassifyCode (the "layout." prefix routes it to the TPL
// namespace).
const CodeLayoutMissingRole = "LAYOUT.MISSING_ROLE"

// Subcommand is the surface name stamped onto the report's FindingEnvelope.
const Subcommand = "examine-template"

// canonicalFamilies is the ordered set of content-bearing canonical layout
// families every usable template should provide. A template missing any of
// these gets a TPL.LAYOUT.MISSING_ROLE finding and present=false in
// canonical_coverage. Utility families (blank, blank+title) are intentionally
// excluded — they are not required for a deck to be authorable.
var canonicalFamilies = []types.CanonicalLayoutFamily{
	types.LayoutFamilyTitleSlide,
	types.LayoutFamilySectionDivider,
	types.LayoutFamilyOneContent,
	types.LayoutFamilyQAClosing,
}

// Options configures an examination run.
type Options struct {
	// TemplatePath is the on-disk path of the template, used for the display
	// name. The SHA-256 is read from the reader.
	TemplatePath string
	// Strict fails metadata validation on warnings, not just errors.
	Strict bool
}

// Report is the complete examination result. It carries the structural facts
// (theme, slide dimensions, masters, layouts) plus the agent-facing diagnostic
// surface (Findings). The CLI materialises this into report.json and the
// per-layout artifact tree.
//
// Findings is a nested FindingEnvelope (under the "findings" key), matching the
// established validate-template shape: report.json itself carries extra
// structural fields the envelope schema forbids at its top level, so the
// envelope lives one level down where it validates against
// docs/api/finding-envelope.schema.json.
type Report struct {
	Template          string                       `json:"template"`
	SHA256            string                       `json:"sha256,omitempty"`
	AspectRatio       string                       `json:"aspect_ratio"`
	Slide             SlideDimensions              `json:"slide"`
	Theme             ThemeReport                  `json:"theme"`
	Masters           []MasterReport               `json:"masters"`
	CanonicalCoverage map[string]CanonicalCoverage `json:"canonical_coverage"`
	DerivableLayouts  []DerivableLayoutReport      `json:"derivable_layouts"`
	Layouts           []LayoutReport               `json:"layouts"`
	// MetadataSources names the documents merged into the template's metadata
	// when a sidecar contributed (<template>.metadata.json, the metadata
	// directories, --metadata); omitted for a template without one.
	MetadataSources []template.MetadataSource `json:"metadata_sources,omitempty"`
	// AgentNotes is the template author's usage note (metadata agent_notes,
	// at most types.MaxAgentNotesBytes); omitted when the template has none.
	AgentNotes string `json:"agent_notes,omitempty"`
	// LayoutFamilies groups the layouts by master and colour word and names
	// the DeckSpec kinds each family takes; present when there are two or more.
	LayoutFamilies []LayoutFamilyReport `json:"layout_families,omitempty"`
	// UnreachedLayouts names the content-bearing layouts no DeckSpec kind
	// takes and no plain text slide lands on: a slide can use them only as
	// raw JSON (go-slide-creator-5ncpx). Always present, empty when every
	// content-bearing layout is reached: the template then needs no
	// meta.layout_map (go-slide-creator-0jjmw).
	UnreachedLayouts []string `json:"unreached_layouts"`
	// DraftLayoutMap is a ready-to-edit meta.layout_map for the unreached
	// layouts, drafted from the positions of their boxes
	// (go-slide-creator-bmuwc). Confirm or correct each entry, then paste the
	// list into the DeckSpec's meta.layout_map.
	DraftLayoutMap []semantic.LayoutMapEntry `json:"draft_layout_map"`
	// UnboundReasons says why an unreached layout has no draft entry, by layout
	// name (go-slide-creator-wqb5j); absent when every one is drafted.
	UnboundReasons map[string]string `json:"unbound_reasons,omitempty"`
	// StoredLayoutMap is the mapping stored beside the template
	// (<template>.layoutmap.json, written by onboard-template --layout-map):
	// DeckSpecs on this template use it without a meta.layout_map entry for
	// the kind. Omitted when there is no current sidecar
	// (go-slide-creator-bmuwc).
	StoredLayoutMap []semantic.LayoutMapEntry `json:"stored_layout_map,omitempty"`
	// StoredNever lists the layouts the sidecar excludes from automatic
	// selection.
	StoredNever []string `json:"stored_never,omitempty"`
	// BoxShapes is the one shape each kind of box content takes: a layout_page
	// slot value and a raw content item, side by side (go-slide-creator-ssfjp).
	BoxShapes []semantic.BoxShape `json:"box_shapes,omitempty"`
	// Grid is the template's effective grid system (metadata "grid" keys or
	// engine defaults) and content frame (go-slide-creator-5ms8c).
	Grid template.ResolvedGrid `json:"grid"`
	// Profile is the summary of the template profile (template.BuildProfile)
	// the generator uses for chrome geometry; nil when profiling failed.
	Profile  *ProfileReport              `json:"profile,omitempty"`
	Findings diagnostics.FindingEnvelope `json:"findings"`

	// conformanceFails are the template-check FAIL results, carried for the
	// CI gate so a template template-check rejects cannot pass the gate
	// (go-slide-creator-csclk.33). Not serialized: report.json already has
	// its own findings surface.
	conformanceFails []template.ConformanceCheck
}

// ProfileReport summarises the relationship-aware template profile: its cache
// identity, canonical role bindings, and profiling diagnostics. Per-layout
// geometry is reported on each LayoutReport.ProfileGeometry.
type ProfileReport struct {
	TemplateHash  string                       `json:"template_hash"`
	ParserVersion string                       `json:"parser_version"`
	RoleBindings  map[string]string            `json:"role_bindings"`
	Diagnostics   []template.ProfileDiagnostic `json:"diagnostics,omitempty"`
}

// SlideDimensions reports the slide canvas size in both EMU and inches.
type SlideDimensions struct {
	WidthEMU  int64   `json:"width_emu"`
	HeightEMU int64   `json:"height_emu"`
	WidthIn   float64 `json:"width_in"`
	HeightIn  float64 `json:"height_in"`
}

// ThemeReport is the theme section of the report.
type ThemeReport struct {
	Name      string            `json:"name"`
	TitleFont string            `json:"title_font"`
	BodyFont  string            `json:"body_font"`
	Colors    map[string]string `json:"colors"`
	// CornerStyle ("sharp" or "rounded") is read from the template's own
	// shapes; generated boxes follow it.
	CornerStyle    string  `json:"corner_style"`
	CornerRadiusPt float64 `json:"corner_radius_pt,omitempty"`
}

// MasterReport names a slide master and where its raw XML lives in the package.
type MasterReport struct {
	Name    string `json:"name"`
	XMLPath string `json:"xml_path"`
	// StaticText is the text of the master's non-placeholder shapes, drawn on
	// every slide of every layout that shows the master's shapes.
	StaticText []template.StaticTextShape `json:"static_text,omitempty"`
}

// CanonicalCoverage records whether a canonical layout family is present and
// which layouts provide it.
type CanonicalCoverage struct {
	Family  string   `json:"family"`
	Present bool     `json:"present"`
	Layouts []string `json:"layouts"`
	// DarkLayouts are the family's layouts drawn on one solid dark page, for
	// the cover-family roles (title slide, section divider, closing): the
	// pages `variant: dark` on a title, section or closing slide moves to
	// (go-slide-creator-qcknr).
	DarkLayouts []string `json:"dark_layouts,omitempty"`
}

// DerivableLayoutReport mirrors template.DerivableLayout for serialization.
type DerivableLayoutReport struct {
	Name          string   `json:"name"`
	Ready         bool     `json:"ready"`
	Missing       []string `json:"missing,omitempty"`
	AddressableAs *string  `json:"addressable_as"`
	RequestVia    string   `json:"request_via"`
}

// LayoutReport describes a single layout: its canonical classification, the
// asset base name shared by its rendered/annotated/raw artifacts, its derived
// content zone, and every placeholder with role, font-aware budget, exact
// bounds, and z-order.
type LayoutReport struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	// Name is how the layout is named to an agent: its own name, or, for a
	// layout whose name cannot label it (a number, a repeated name, a name its
	// measured page contradicts), its description and id, "dark ground,
	// picture, title only (slideLayout83)" (go-slide-creator-dgxkb).
	Name string `json:"name"`
	// OriginalName is the template's own name of a described layout.
	OriginalName        string   `json:"original_name,omitempty"`
	Tags                []string `json:"tags"`
	CanonicalType       string   `json:"canonical_type"`
	CanonicalFamily     string   `json:"canonical_family"`
	CanonicalConfidence float64  `json:"canonical_confidence"`
	AssetBase           string   `json:"asset_base"`
	XMLPath             string   `json:"xml_path"`
	// StaticText is the text of the layout's non-placeholder shapes: drawn on
	// every slide that uses the layout, whatever the deck says (a logo word, a
	// confidentiality footer, a promotional card). Omitted when there is none.
	StaticText   []template.StaticTextShape `json:"static_text,omitempty"`
	ContentZone  ZoneReport                 `json:"content_zone"`
	Placeholders []PlaceholderReport        `json:"placeholders"`
	// ContentExample is a ready content array for the layout: one item per
	// content-bearing placeholder, each addressed by the id generation
	// accepts, with a placeholder value to replace.
	ContentExample []map[string]any `json:"content_example,omitempty"`
	// ProfileGeometry is this layout's chrome geometry from the template
	// profile: resolved footer regions and the chrome frame (content area,
	// takeaway band, source band) the generator renders into.
	ProfileGeometry *template.LayoutGeometry `json:"profile_geometry,omitempty"`
	// Catalog is the layout's template-metadata catalog entry (aliases, kind,
	// intended use, named slots, family and selection policy); omitted when
	// the template declares none for this layout.
	Catalog *LayoutCatalogReport `json:"catalog,omitempty"`
	// Kinds are the DeckSpec kinds a slide takes on this layout: bound by the
	// template's hints, earned by the layout's own placeholders, or named in a
	// slide's `layout` (go-slide-creator-5ncpx).
	Kinds []string `json:"kinds,omitempty"`
}

// LayoutCatalogReport surfaces layout_hints fields an agent can address or
// choose by: stable aliases, the one-line intended use and the named slots.
type LayoutCatalogReport struct {
	Aliases     []string `json:"aliases,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	IntendedUse string   `json:"intended_use,omitempty"`
	// IntendedUseSource is "measured" (generated from the layout's measured
	// ground, artwork and placeholders) or "vision" (an agent's description);
	// empty for an authored intended_use.
	IntendedUseSource string                          `json:"intended_use_source,omitempty"`
	Slots             map[string]types.LayoutSlotHint `json:"slots,omitempty"`
	Family            string                          `json:"family,omitempty"`
	VariantOf         string                          `json:"variant_of,omitempty"`
	Variant           *types.LayoutVariant            `json:"variant,omitempty"`
	Selection         string                          `json:"selection,omitempty"`
	Deprecated        bool                            `json:"deprecated,omitempty"`
}

// layoutCatalog projects a layout's hint, or nil when it has no catalog fields.
func layoutCatalog(l *types.LayoutMetadata) *LayoutCatalogReport {
	h := l.Hint
	if h == nil {
		return nil
	}
	c := &LayoutCatalogReport{
		Aliases: h.Aliases, Kind: h.Kind, IntendedUse: h.IntendedUse, IntendedUseSource: h.UseSource, Slots: h.Slots,
		Family: h.Family, VariantOf: h.VariantOf, Variant: h.Variant,
		Selection: h.Selection, Deprecated: h.Deprecated,
	}
	if len(c.Aliases) == 0 && c.Kind == "" && c.IntendedUse == "" && len(c.Slots) == 0 &&
		c.Family == "" && c.VariantOf == "" && c.Variant == nil && c.Selection == "" && !c.Deprecated {
		return nil
	}
	return c
}

// ZoneReport is the derived safe content area (title-bottom, footer-top,
// side-margins) in EMU.
type ZoneReport struct {
	LeftEMU   int64 `json:"left_emu"`
	TopEMU    int64 `json:"top_emu"`
	RightEMU  int64 `json:"right_emu"`
	BottomEMU int64 `json:"bottom_emu"`
}

// PlaceholderReport describes one placeholder. ZIndex is the document order of
// the placeholder in the layout shape tree (later = drawn on top). FontPt and
// MaxChars are font-aware writing guidance: titles get a conservative measured
// three-line budget plus a per-line width hint. Actual-title fit decisions use
// the authored words, which can differ from this generic budget.
type PlaceholderReport struct {
	ID              string  `json:"id"`
	Type            string  `json:"type"`
	AutoFilled      bool    `json:"auto_filled,omitempty"`
	Role            string  `json:"role"`
	RoleConfidence  float64 `json:"role_confidence"`
	Index           int     `json:"index"`
	ZIndex          int     `json:"z_index"`
	FontPt          float64 `json:"font_pt"`
	MaxChars        int     `json:"max_chars"`
	MaxCharsPerLine int     `json:"max_chars_per_line,omitempty"`
	// AspectRatio and ImagePx describe a picture placeholder's box: width over
	// height, and the pixel size of an image that fills it at 150 dpi. A
	// picture of another aspect is cropped by cover (IMAGE_HEAVY_CROP).
	AspectRatio float64 `json:"aspect_ratio,omitempty"`
	ImagePx     string  `json:"image_px,omitempty"`
	// Hint is the box's place in reading order ("r2c1": row, column) and its
	// role when it has one ("figure", "caption of image_2"). A layout's
	// placeholders are listed in that order; z_index keeps the drawing order.
	Hint   string       `json:"hint,omitempty"`
	Bounds BoundsReport `json:"bounds"`
}

// BoundsReport carries a placeholder's rectangle in both EMU and inches.
type BoundsReport struct {
	XEMU int64   `json:"x_emu"`
	YEMU int64   `json:"y_emu"`
	WEMU int64   `json:"w_emu"`
	HEMU int64   `json:"h_emu"`
	XIn  float64 `json:"x_in"`
	YIn  float64 `json:"y_in"`
	WIn  float64 `json:"w_in"`
	HIn  float64 `json:"h_in"`
}

// Inputs is the decoupled input to BuildReport, so the report-building logic is
// testable from synthetic layouts without a PPTX reader.
type Inputs struct {
	Template       string
	SHA256         string
	AspectRatio    string
	SlideWidthEMU  int64
	SlideHeightEMU int64
	Theme          types.ThemeInfo
	Layouts        []types.LayoutMetadata
	Masters        []MasterReport
	// LayoutStaticText is each layout part's non-placeholder text, keyed by
	// part path (ppt/slideLayouts/slideLayoutN.xml).
	LayoutStaticText map[string][]template.StaticTextShape
	// MetadataDiagnostics are diagnostics produced by metadata validation,
	// folded into the report's findings alongside canonical-coverage findings.
	MetadataDiagnostics []diagnostics.Diagnostic
	// Profile is the template profile; when set, the report carries its
	// summary and per-layout chrome geometry.
	Profile *template.TemplateProfile
}

// Examine parses a template via the reader and builds the full report.
func Examine(reader *template.Reader, opts Options) (*Report, error) {
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		return nil, fmt.Errorf("parse layouts: %w", err)
	}
	theme := template.ParseTheme(reader)
	vr := template.ValidateTemplateMetadata(reader, opts.Strict)
	template.ApplyMetadataHints(layouts, vr.Metadata)
	layoutlabel.Apply(layouts)
	// Generation renames a layout's placeholders to their portable ids (title,
	// body, body_2, image, chart, table) before it resolves placeholder_id, so
	// the report names them the same way: an id the report lists is an id a
	// slide may use (go-slide-creator-b8a68). The rewritten layout XML is not
	// needed here, only the ids it updates in place.
	if _, nerr := template.NormalizeLayoutFiles(reader, layouts); nerr != nil {
		return nil, fmt.Errorf("normalize layouts: %w", nerr)
	}

	w, h := template.ParseSlideDimensions(reader)
	if w == 0 || h == 0 {
		w, h = defaultSlideWidthEMU, defaultSlideHeightEMU
	}

	// Measure the ratio from the slide the template actually declares; metadata
	// only overrides it. The hardcoded "16:9" default survived here after
	// go-slide-creator-r9nn fixed the same bug in discovery, and it lands in the
	// one case examine_template exists for: a bring-your-own .pptx carries no
	// json2pptx metadata, so a 10x7.5in corporate template reported itself as
	// widescreen to the agent about to author for it (go-slide-creator-ydbk).
	aspect := template.AspectRatio(w, h)
	if vr.Metadata != nil && vr.Metadata.AspectRatio != "" {
		aspect = vr.Metadata.AspectRatio
	}

	masters := collectMasters(reader)
	// Static text is best-effort evidence: a part that will not parse is
	// reported by the conformance pass, not here.
	layoutText, _ := template.StaticTextByPart(reader, "ppt/slideLayouts/slideLayout*.xml")
	masterText, _ := template.StaticTextByPart(reader, "ppt/slideMasters/slideMaster*.xml")
	for i := range masters {
		masters[i].StaticText = masterText[masters[i].XMLPath]
	}

	// The profile is best-effort: a template the profiler rejects still gets
	// the rest of its examination report.
	profile, _ := template.BuildProfile(reader)

	report := BuildReport(Inputs{
		Template:            displayName(opts.TemplatePath),
		SHA256:              reader.Hash(),
		AspectRatio:         aspect,
		SlideWidthEMU:       w,
		SlideHeightEMU:      h,
		Theme:               theme,
		Layouts:             layouts,
		Masters:             masters,
		LayoutStaticText:    layoutText,
		MetadataDiagnostics: vr.Diagnostics,
		Profile:             profile,
	})
	report.MetadataSources = vr.MetadataSources
	report.AgentNotes = vr.Metadata.AgentNotesText()
	if stored := semantic.LoadStoredLayoutMap(opts.TemplatePath); len(stored.Entries)+len(stored.Never) > 0 {
		report.StoredLayoutMap, report.StoredNever = stored.Entries, stored.Never
	}
	cr, err := template.CheckConformanceReader(reader, report.Template)
	if err != nil {
		return nil, fmt.Errorf("conformance: %w", err)
	}
	for _, c := range cr.Checks {
		if c.Status == template.ConformanceStatusFail {
			report.conformanceFails = append(report.conformanceFails, c)
		}
	}
	return report, nil
}

// BuildReport assembles a Report from already-parsed inputs. It is the pure
// core shared by Examine and the unit tests.
func BuildReport(in Inputs) *Report {
	w, h := in.SlideWidthEMU, in.SlideHeightEMU
	if w == 0 || h == 0 {
		w, h = defaultSlideWidthEMU, defaultSlideHeightEMU
	}

	layoutReports := make([]LayoutReport, len(in.Layouts))
	for i := range in.Layouts {
		layoutReports[i] = buildLayoutReport(&in.Layouts[i], w, h)
		layoutReports[i].ProfileGeometry = profileGeometry(in.Profile, in.Layouts[i].ID)
		clampZoneToFooter(&layoutReports[i])
		layoutReports[i].StaticText = in.LayoutStaticText[layoutReports[i].XMLPath]
	}

	reach := &types.TemplateAnalysis{Layouts: withProfile(in.Layouts, in.Profile), Theme: in.Theme, SlideWidth: w, SlideHeight: h}
	kindsOfID := semantic.LayoutKinds(reach)
	for i := range layoutReports {
		layoutReports[i].Kinds = kindsOfID[layoutReports[i].ID]
	}

	coverage, coverageDiags := buildCanonicalCoverage(in.Layouts)

	diags := make([]diagnostics.Diagnostic, 0, len(in.MetadataDiagnostics)+len(coverageDiags))
	diags = append(diags, in.MetadataDiagnostics...)
	diags = append(diags, coverageDiags...)
	diags = append(diags, staticTextDiagnostics(layoutReports, in.Masters)...)
	diags = append(diags, offSlideDiagnostics(in.Layouts, w, h)...)
	sort.SliceStable(diags, func(i, j int) bool {
		return severityRank(diags[i].Severity) < severityRank(diags[j].Severity)
	})

	env := diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
		Subcommand:  Subcommand,
		Template:    in.Template,
		InputSHA256: in.SHA256,
	}, diags)

	unreached := semantic.UnreachedLayouts(reach)
	if unreached == nil {
		unreached = []string{}
	}
	draft := semantic.DraftLayoutMap(reach, func(lm *types.LayoutMetadata) bool { return slices.Contains(unreached, semantic.LayoutDisplayName(lm)) })
	if draft == nil {
		draft = []semantic.LayoutMapEntry{}
	}
	return &Report{
		Template:    in.Template,
		SHA256:      in.SHA256,
		AspectRatio: in.AspectRatio,
		Slide: SlideDimensions{
			WidthEMU:  w,
			HeightEMU: h,
			WidthIn:   inches(w),
			HeightIn:  inches(h),
		},
		Theme:             buildThemeReport(in.Theme),
		Masters:           in.Masters,
		CanonicalCoverage: coverage,
		DerivableLayouts:  buildDerivable(in.Layouts),
		Layouts:           layoutReports,
		LayoutFamilies:    buildLayoutFamilies(in.Layouts, in.Profile, in.Theme, w, h),
		UnreachedLayouts:  unreached,
		BoxShapes:         semantic.BoxShapes(),
		DraftLayoutMap:    draft,
		UnboundReasons:    semantic.UnboundLayoutReasons(reach, unreached, draft),
		Grid:              template.ResolveTemplateGrid(in.Layouts, w, h),
		Profile:           buildProfileReport(in.Profile),
		Findings:          env,
	}
}

// profileGeometry returns a copy of the profiled geometry for layoutID, or nil.
func profileGeometry(p *template.TemplateProfile, layoutID string) *template.LayoutGeometry {
	if p == nil {
		return nil
	}
	for i := range p.Geometry {
		if p.Geometry[i].LayoutID == layoutID {
			g := p.Geometry[i]
			return &g
		}
	}
	return nil
}

// buildProfileReport projects the profile's identity, role bindings, and
// diagnostics into the report.
func buildProfileReport(p *template.TemplateProfile) *ProfileReport {
	if p == nil {
		return nil
	}
	bindings := make(map[string]string, len(p.RoleBindings))
	for role, id := range p.RoleBindings {
		bindings[string(role)] = id
	}
	return &ProfileReport{
		TemplateHash:  p.TemplateHash,
		ParserVersion: p.ParserVersion,
		RoleBindings:  bindings,
		Diagnostics:   p.Diagnostics,
	}
}

// buildCanonicalCoverage groups layouts by canonical family and emits a
// TPL.LAYOUT.MISSING_ROLE finding for each absent content-bearing family.
func buildCanonicalCoverage(layouts []types.LayoutMetadata) (map[string]CanonicalCoverage, []diagnostics.Diagnostic) {
	byFamily := make(map[types.CanonicalLayoutFamily][]string)
	darkBy := make(map[types.CanonicalLayoutFamily][]string)
	for i := range layouts {
		fam := template.EffectiveCanonicalType(&layouts[i]).Family()
		byFamily[fam] = append(byFamily[fam], layouts[i].Name)
		if coverFamilyRole(fam) && plainDarkGround(&layouts[i]) {
			darkBy[fam] = append(darkBy[fam], layouts[i].Name)
		}
	}

	coverage := make(map[string]CanonicalCoverage, len(canonicalFamilies))
	var diags []diagnostics.Diagnostic
	for _, fam := range canonicalFamilies {
		names := byFamily[fam]
		present := len(names) > 0
		coverage[string(fam)] = CanonicalCoverage{
			Family:  string(fam),
			Present: present,
			Layouts: names, DarkLayouts: darkBy[fam],
		}
		if !present {
			diags = append(diags, diagnostics.Diagnostic{
				Code:     CodeLayoutMissingRole,
				Severity: diagnostics.SeverityWarning,
				Message: fmt.Sprintf(
					"Template has no %s layout. Decks that need a %s slide cannot resolve a native layout; "+
						"add a layout in this family or rely on synthesis where supported.",
					familyLabel(fam), familyLabel(fam),
				),
				Details: map[string]any{
					"family":               string(fam),
					"expected_layout_type": string(canonicalTypeForFamily(fam)),
				},
			})
		}
	}
	return coverage, diags
}

// coverFamilyRole reports the families whose slides take `variant: dark`.
func coverFamilyRole(f types.CanonicalLayoutFamily) bool {
	return f == types.LayoutFamilyTitleSlide || f == types.LayoutFamilySectionDivider || f == types.LayoutFamilyQAClosing
}

// plainDarkGround reports a layout whose page is one solid dark colour (the
// measure `variant: dark` binds by: light text stays legible on it).
func plainDarkGround(l *types.LayoutMetadata) bool {
	if l.BackgroundUnknown || l.BusyBackground {
		return false
	}
	hex := strings.TrimPrefix(strings.TrimSpace(l.BackgroundHex), "#")
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 6 {
		return false
	}
	r, g, b := float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255
	return 0.2126*r+0.7152*g+0.0722*b <= 0.2
}

// buildLayoutReport projects a parsed layout into a LayoutReport, including its
// canonical classification, asset base, derived content zone, and placeholders
// in z-order.
func buildLayoutReport(l *types.LayoutMetadata, slideW, slideH int64) LayoutReport {
	ct := template.EffectiveCanonicalType(l)
	phs := ProjectLayoutPlaceholders(l)

	tags := l.Tags
	if tags == nil {
		tags = []string{}
	}

	zone := computeZone(phs, slideW, slideH)
	if template.IsTrueBlankLayout(l) {
		blank := template.BlankContentRect(l, slideW, slideH)
		zone = ZoneReport{LeftEMU: blank.X, TopEMU: blank.Y, RightEMU: blank.X + blank.Width, BottomEMU: blank.Y + blank.Height}
	}
	name, original := l.Name, ""
	if layoutlabel.Described(l) {
		name, original = layoutlabel.Label(l), l.Name
	}
	return LayoutReport{
		Index:               l.Index,
		ID:                  l.ID,
		Name:                name,
		OriginalName:        original,
		Tags:                tags,
		CanonicalType:       string(ct),
		CanonicalFamily:     string(ct.Family()),
		CanonicalConfidence: l.CanonicalConfidence,
		AssetBase:           assetBase(l.ID, ct),
		XMLPath:             "ppt/slideLayouts/" + l.ID + ".xml",
		ContentZone:         zone,
		Placeholders:        inReadingOrder(l, phs),
		ContentExample:      layoutContentExample(l),
		Catalog:             layoutCatalog(l),
	}
}

// inReadingOrder lists the placeholder reports top to bottom, left to right,
// each with its position and role hint (go-slide-creator-bf54o).
func inReadingOrder(l *types.LayoutMetadata, phs []PlaceholderReport) []PlaceholderReport {
	out := make([]PlaceholderReport, 0, len(phs))
	for _, h := range ReadingOrder(l.Placeholders) {
		r := phs[h.Index]
		r.Hint = h.String()
		out = append(out, r)
	}
	return out
}

// layoutContentExample builds the content array a raw slide on layout l starts
// from: a content item for every placeholder a slide can fill (titles, bodies,
// pictures, charts, tables; not date / footer / page number chrome, the
// auto-filled section number or the legal disclosure), addressed by the
// placeholder's portable id.
func layoutContentExample(l *types.LayoutMetadata) []map[string]any {
	var out []map[string]any
	for i := range l.Placeholders {
		ph := &l.Placeholders[i]
		if ph.ID == "" || types.IsAutoFilledPlaceholder(ph.ID) || types.IsDisclosurePlaceholder(*ph) ||
			ph.Role == types.PlaceholderRoleSectionNumber {
			continue
		}
		content := ""
		switch ph.Type {
		case types.PlaceholderTitle, types.PlaceholderSubtitle:
			content = "text"
		case types.PlaceholderBody, types.PlaceholderContent:
			content = "bullets"
		case types.PlaceholderImage:
			content = "picture"
		case types.PlaceholderChart:
			content = "chart"
		case types.PlaceholderTable:
			content = "table"
		default:
			continue
		}
		shape, _ := semantic.BoxShapeFor(content)
		item := map[string]any{"placeholder_id": ph.ID}
		maps.Copy(item, shape.ContentItem)
		out = append(out, item)
	}
	return out
}

// ProjectLayoutPlaceholders is the shared physical-placeholder projection for
// examine-template and list_templates/skill-info. It preserves utility chrome
// (footer, date, page number) and never inserts a second alias entry for a
// section number; its canonical role is carried by Role instead.
func ProjectLayoutPlaceholders(l *types.LayoutMetadata) []PlaceholderReport {
	phs := make([]PlaceholderReport, len(l.Placeholders))
	for i := range l.Placeholders {
		phs[i] = buildPlaceholderReport(&l.Placeholders[i], i)
	}
	return phs
}

// buildPlaceholderReport projects a placeholder, carrying its document order as
// z-index and converting EMU bounds to inches.
func buildPlaceholderReport(ph *types.PlaceholderInfo, zIndex int) PlaceholderReport {
	r := newPlaceholderReport(ph, zIndex)
	if ph.Type == types.PlaceholderImage {
		r.AspectRatio, r.ImagePx = PictureBox(ph.Bounds.Width, ph.Bounds.Height)
	}
	return r
}

// PictureBox returns the aspect ratio (width over height, 2 decimals) of a
// picture box given in EMU and the pixel size of an image that fills it at
// 150 dpi ("1650x900"); zero and "" for an empty box.
func PictureBox(wEMU, hEMU int64) (float64, string) {
	if wEMU <= 0 || hEMU <= 0 {
		return 0, ""
	}
	const emuPerInch, dpi = 914400.0, 150.0
	return round2(float64(wEMU) / float64(hEMU)),
		fmt.Sprintf("%dx%d", int(math.Round(float64(wEMU)/emuPerInch*dpi)), int(math.Round(float64(hEMU)/emuPerInch*dpi)))
}

func newPlaceholderReport(ph *types.PlaceholderInfo, zIndex int) PlaceholderReport {
	return PlaceholderReport{
		ID:              ph.ID,
		Type:            string(ph.Type),
		AutoFilled:      types.IsAutoFilledPlaceholder(ph.ID),
		Role:            string(ph.Role),
		RoleConfidence:  ph.RoleConfidence,
		Index:           ph.Index,
		ZIndex:          zIndex,
		FontPt:          round2(float64(ph.FontSize) / 100.0),
		MaxChars:        generator.ReportedMaxChars(ph),
		MaxCharsPerLine: generator.ReportedMaxCharsPerLine(ph),
		Bounds: BoundsReport{
			XEMU: ph.Bounds.X,
			YEMU: ph.Bounds.Y,
			WEMU: ph.Bounds.Width,
			HEMU: ph.Bounds.Height,
			XIn:  inches(ph.Bounds.X),
			YIn:  inches(ph.Bounds.Y),
			WIn:  inches(ph.Bounds.Width),
			HIn:  inches(ph.Bounds.Height),
		},
	}
}

// computeZone derives the safe content area from a layout's placeholders: the
// top edge sits below the header band (title/eyebrow/subtitle), the bottom edge
// above any footer chrome, and the sides bracket the content placeholders.
// Falls back to symmetric 5% margins where a signal is absent.
func computeZone(phs []PlaceholderReport, slideW, slideH int64) ZoneReport {
	left := int64(float64(slideW) * 0.05)
	right := int64(float64(slideW) * 0.95)
	top := int64(float64(slideH) * 0.05)
	bottom := int64(float64(slideH) * 0.95)

	haveSide := false
	haveDisclosure := false
	var sideLeft, sideRight int64
	for i := range phs {
		ph := &phs[i]
		b := ph.Bounds
		switch ph.Role {
		case string(types.PlaceholderRoleTitle),
			string(types.PlaceholderRoleEyebrow),
			string(types.PlaceholderRoleSubtitle):
			// Header band: push the content top below it, but only when the
			// header lives in the upper half (a section_number can be huge and
			// centered, so it is excluded above).
			if bot := b.YEMU + b.HEMU; bot > top && b.YEMU < slideH/2 {
				top = bot
			}
		case string(types.PlaceholderRoleFooter),
			string(types.PlaceholderRoleDate),
			string(types.PlaceholderRolePageNumber):
			if b.YEMU < bottom && b.YEMU > slideH/2 {
				bottom = b.YEMU
			}
		case string(types.PlaceholderRoleDisclosure):
			haveDisclosure = true
			// Explicit legal text is protected content, not an ordinary body
			// slot. Reserve its band whether authored above or below content.
			top, bottom = reserveDisclosureBand(b, slideH, top, bottom)
		case string(types.PlaceholderRoleBody),
			string(types.PlaceholderRoleImage),
			string(types.PlaceholderRoleChart):
			if b.WEMU <= 0 {
				continue
			}
			if !haveSide || b.XEMU < sideLeft {
				sideLeft = b.XEMU
			}
			if r := b.XEMU + b.WEMU; !haveSide || r > sideRight {
				sideRight = r
			}
			haveSide = true
		}
	}
	if haveSide && sideLeft < sideRight {
		left, right = sideLeft, sideRight
	}
	if top >= bottom {
		if haveDisclosure {
			// No usable content band remains. An empty zone is honest;
			// generic margins would advertise protected legal text as free.
			top = bottom
		} else {
			top = int64(float64(slideH) * 0.05)
			bottom = int64(float64(slideH) * 0.95)
		}
	}
	return ZoneReport{LeftEMU: left, TopEMU: top, RightEMU: right, BottomEMU: bottom}
}

func reserveDisclosureBand(bounds BoundsReport, slideHeight, top, bottom int64) (int64, int64) {
	if bounds.YEMU < slideHeight/2 {
		return max(top, bounds.YEMU+bounds.HEMU), bottom
	}
	return top, min(bottom, bounds.YEMU)
}

// buildDerivable maps template.DerivableLayouts into the report shape.
func buildDerivable(layouts []types.LayoutMetadata) []DerivableLayoutReport {
	dls := template.DerivableLayouts(layouts)
	out := make([]DerivableLayoutReport, len(dls))
	for i, d := range dls {
		out[i] = DerivableLayoutReport{Name: d.Name, Ready: d.Ready, Missing: d.Missing, RequestVia: d.RequestVia}
		if d.AddressableAs != "" {
			out[i].AddressableAs = &d.AddressableAs
		}
	}
	return out
}

// buildThemeReport converts ThemeInfo into the serializable theme section.
func buildThemeReport(theme types.ThemeInfo) ThemeReport {
	colors := make(map[string]string, len(theme.Colors))
	for _, c := range theme.Colors {
		colors[c.Name] = c.RGB
	}
	return ThemeReport{
		Name:      theme.Name,
		TitleFont: theme.TitleFont,
		BodyFont:  theme.BodyFont,
		Colors:    colors,

		CornerStyle:    theme.Corners.Name(),
		CornerRadiusPt: theme.Corners.RadiusPt(),
	}
}

// collectMasters lists the slide masters in the template package.
func collectMasters(reader *template.Reader) []MasterReport {
	files, err := reader.ListFiles("ppt/slideMasters/slideMaster*.xml")
	if err != nil || len(files) == 0 {
		return []MasterReport{}
	}
	sort.Strings(files)
	out := make([]MasterReport, 0, len(files))
	for _, f := range files {
		name := trimExt(filepath.Base(f))
		out = append(out, MasterReport{Name: name, XMLPath: f})
	}
	return out
}

// assetBase returns the shared base name for a layout's artifacts, e.g.
// "slideLayout3__section-divider".
func assetBase(id string, ct types.CanonicalLayoutType) string {
	return id + "__" + canonicalSlug(ct)
}

// canonicalSlug maps a canonical layout type to a filesystem-friendly slug.
func canonicalSlug(ct types.CanonicalLayoutType) string {
	switch ct {
	case types.CanonicalLayoutTitleSlide:
		return "title-slide"
	case types.CanonicalLayoutOneContent:
		return "one-content"
	case types.CanonicalLayoutTwoContent:
		return "two-content"
	case types.CanonicalLayoutSectionDivider:
		return "section-divider"
	case types.CanonicalLayoutBlank:
		return "blank"
	case types.CanonicalLayoutBlankTitle:
		return "blank-title"
	case types.CanonicalLayoutClosing:
		return "closing"
	default:
		return "unknown"
	}
}

// canonicalTypeForFamily returns the representative canonical layout type for a
// family, used in finding evidence to name the expected layout.
func canonicalTypeForFamily(fam types.CanonicalLayoutFamily) types.CanonicalLayoutType {
	switch fam {
	case types.LayoutFamilyTitleSlide:
		return types.CanonicalLayoutTitleSlide
	case types.LayoutFamilySectionDivider:
		return types.CanonicalLayoutSectionDivider
	case types.LayoutFamilyOneContent:
		return types.CanonicalLayoutOneContent
	case types.LayoutFamilyQAClosing:
		return types.CanonicalLayoutClosing
	default:
		return types.CanonicalLayoutUnknown
	}
}

// familyLabel returns a human-readable label for a canonical family.
func familyLabel(fam types.CanonicalLayoutFamily) string {
	switch fam {
	case types.LayoutFamilyTitleSlide:
		return "title-slide (Title Slide)"
	case types.LayoutFamilySectionDivider:
		return "section-divider (Section Divider)"
	case types.LayoutFamilyOneContent:
		return "one-content (One/Two Content)"
	case types.LayoutFamilyQAClosing:
		return "qa-closing (Closing)"
	default:
		return string(fam)
	}
}

// severityRank orders diagnostics error-first for the findings array.
func severityRank(s diagnostics.Severity) int {
	switch s {
	case diagnostics.SeverityError:
		return 0
	case diagnostics.SeverityWarning:
		return 1
	default:
		return 2
	}
}

// displayName returns the base file name of a template path.
func displayName(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}

// trimExt strips a file extension.
func trimExt(name string) string {
	ext := filepath.Ext(name)
	return name[:len(name)-len(ext)]
}

// inches converts EMU to inches, rounded to 3 decimals for stable wire output.
func inches(emu int64) float64 {
	return round3(float64(emu) / types.EMUPerInch)
}

func round3(f float64) float64 {
	return math.Round(f*1000) / 1000
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

// footerClearanceEMU is the gap the reported content zone keeps above the
// footer line: 0.1in, the same inset the footer shapes carry.
const footerClearanceEMU int64 = 91440

// clampZoneToFooter keeps the reported content zone above the footer band.
//
// The zone was derived from the LAYOUT's own placeholders, so a layout that
// inherits its footer from the master reported a bottom below the footer line:
// portability-4x3 slideLayout2 said content_zone.bottom 6,515,100 while the
// same response's profile_geometry.footer_top_emu said 6,356,350. An agent
// computing bounds from the zone put content into the footer band — which is
// what the reviewer's agenda slide did, ending flush against the footer text
// (go-slide-creator-p41d6).
//
// The zone is advisory geometry, so it is clamped rather than the footer moved:
// whatever the placeholders say, the safe area stops a tenth of an inch above
// the chrome the renderer will draw.
func clampZoneToFooter(l *LayoutReport) {
	g := l.ProfileGeometry
	if g == nil || !g.Frame.HasFooter || g.Frame.FooterTop <= 0 {
		return
	}
	limit := g.Frame.FooterTop - footerClearanceEMU
	if limit <= l.ContentZone.TopEMU || l.ContentZone.BottomEMU <= limit {
		return
	}
	l.ContentZone.BottomEMU = limit
}
