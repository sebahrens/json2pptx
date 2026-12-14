package template

import (
	"slices"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// This file is the single, authoritative entry point for the canonical layout
// and placeholder taxonomies that generation and preflight share.
//
//   - Layout taxonomy: ClassifyLayoutCanonical is a typed facade over
//     ClassifyCanonicalRole (internal/template/classifier.go). There is exactly
//     one layout classifier; this function only re-types its result so callers
//     can persist and compare it via types.CanonicalLayoutType. It deliberately
//     does NOT introduce a second set of rules beside ClassifyCanonicalRole.
//   - Placeholder taxonomy: ClassifyPlaceholderRole is the genuinely new
//     classifier. It refines the raw OOXML placeholder type into an
//     intent-level role (eyebrow vs title, section number vs body,
//     date/footer/page-number vs other).
//
// Both return enums defined in internal/types so they can be stored on
// types.LayoutMetadata / types.PlaceholderInfo without internal/template <->
// internal/types import cycles.

// The section-number font-size threshold and the placeholder-name alias / hint
// sets live in internal/placeholderrole, a stdlib-only leaf package shared with
// internal/generator's resolver. internal/template references them from there so
// the two classifiers never drift and internal/template never has to import
// internal/generator.

// ClassifyLayoutCanonical returns the canonical layout type and confidence for a
// layout. It delegates to ClassifyCanonicalRole so that the layout taxonomy has a
// single source of truth; the role string and types.CanonicalLayoutType share
// the same stable wire IDs.
func ClassifyLayoutCanonical(layout *types.LayoutMetadata) (types.CanonicalLayoutType, float64) {
	// "Title and Vertical Text" and "Vertical Title and Text" lay their text
	// out rotated: no horizontal text kind may bind to them
	// (go-slide-creator-ltp2r: poi-themes drew an executive summary rotated).
	if IsVerticalTextLayout(layout) {
		return types.CanonicalLayoutUnknown, 0
	}
	role, _, confidence := ClassifyCanonicalRole(layout)
	if role == "" {
		return types.CanonicalLayoutUnknown, confidence
	}
	return types.CanonicalLayoutType(role), confidence
}

// EffectiveCanonicalType returns a layout's canonical type, preferring the value
// persisted by ParseLayouts and falling back to on-the-fly classification when it
// is unset (e.g. hand-built or synthesized layouts that never passed through
// ParseLayouts). This keeps every consumer reading the same canonical taxonomy
// regardless of how the layout was constructed.
func EffectiveCanonicalType(layout *types.LayoutMetadata) types.CanonicalLayoutType {
	if layout == nil {
		return types.CanonicalLayoutUnknown
	}
	if layout.CanonicalType != types.CanonicalLayoutUnknown {
		return layout.CanonicalType
	}
	ct, _ := ClassifyLayoutCanonical(layout)
	return ct
}

// ClassifyPlaceholderRole assigns a canonical, intent-level role to a placeholder
// using its OOXML type, font size, name hints, and the section-number alias set.
// The layout argument is accepted for context-sensitive refinement and future
// use; classification today is placeholder-local.
//
// The returned confidence is 0.0–1.0: structural types (image, chart, subtitle,
// title) classify with high confidence, while chrome subtypes (date, footer,
// page number) and decorative bodies (eyebrow, section number) rely on name and
// font-size hints and report lower confidence.
// IsDisclosurePlaceholder recognizes the explicit legal text identifier without
// inferring semantics from small fonts or incidental names.
func IsDisclosurePlaceholder(ph types.PlaceholderInfo) bool {
	return types.IsDisclosurePlaceholder(ph)
}

func ClassifyPlaceholderRole(ph types.PlaceholderInfo, layout *types.LayoutMetadata) (types.PlaceholderRole, float64) {
	id := strings.ToLower(strings.TrimSpace(ph.ID))
	if IsDisclosurePlaceholder(ph) {
		return types.PlaceholderRoleDisclosure, 1.0
	}

	switch ph.Type {
	case types.PlaceholderImage:
		return types.PlaceholderRoleImage, 1.0
	case types.PlaceholderChart:
		return types.PlaceholderRoleChart, 1.0
	case types.PlaceholderTable:
		// Tables are content; treat them as body for placement purposes.
		return types.PlaceholderRoleBody, 0.6
	case types.PlaceholderSubtitle:
		return types.PlaceholderRoleSubtitle, 0.95
	case types.PlaceholderTitle:
		if placeholderrole.ContainsAnyHint(id, placeholderrole.EyebrowHints) {
			return types.PlaceholderRoleEyebrow, 0.75
		}
		return types.PlaceholderRoleTitle, 0.95
	case types.PlaceholderBody, types.PlaceholderContent:
		if isFootStrip(ph) {
			return types.PlaceholderRoleFooter, 0.7
		}
		if conf, ok := sectionNumberConfidence(ph, id); ok && !isLoneTextBox(ph, id, layout) {
			if isStatNumeral(ph, id, layout) {
				return types.PlaceholderRoleStat, 0.8
			}
			return types.PlaceholderRoleSectionNumber, conf
		}
		if placeholderrole.ContainsAnyHint(id, placeholderrole.EyebrowHints) {
			return types.PlaceholderRoleEyebrow, 0.7
		}
		if placeholderrole.ContainsAnyHint(id, placeholderrole.SubtitleHints) {
			return types.PlaceholderRoleSubtitle, 0.7
		}
		return types.PlaceholderRoleBody, 0.85
	case types.PlaceholderOther:
		return classifyChromeRole(id)
	}
	return types.PlaceholderRoleOther, 0.3
}

// numberFrameMaxChars is the largest text capacity of a section-number frame
// (internal/layout uses the same figure): a box that holds more is text.
const numberFrameMaxChars = 6

// isLoneTextBox reports a body box that the layout's size alone would read as a
// section number but that is the layout's only text box and holds a line of
// text: a divider's own wording set in display type (glasgow's "5_divider uni
// blue bg white text" has one 90pt body of 25 characters). A name or alias that
// says number still wins (go-slide-creator-4md78).
func isLoneTextBox(ph types.PlaceholderInfo, id string, layout *types.LayoutMetadata) bool {
	if layout == nil || ph.MaxChars <= numberFrameMaxChars ||
		placeholderrole.IsSectionNumberAlias(id) || strings.Contains(id, "number") {
		return false
	}
	for i := range layout.Placeholders {
		o := &layout.Placeholders[i]
		if o.ID == ph.ID {
			continue
		}
		switch o.Type {
		case types.PlaceholderTitle, types.PlaceholderSubtitle, types.PlaceholderBody, types.PlaceholderContent:
			if !IsDisclosurePlaceholder(*o) {
				return false
			}
		}
	}
	return true
}

// isStatNumeral reports a slot that only its size reads as a section number
// but that sits on a content layout: no alias or "section number" name, and
// either another usable text slot beside it or another large slot (a layout
// has at most one section number, and only a divider, which has no usable
// body, carries it). Such a slot is a display numeral to fill
// (go-slide-creator-7gekr).
func isStatNumeral(ph types.PlaceholderInfo, id string, layout *types.LayoutMetadata) bool {
	if layout == nil || placeholderrole.IsSectionNumberAlias(id) || (strings.Contains(id, "section") && strings.Contains(id, "number")) {
		return false
	}
	usable := geomOf(layout).usableBodyChars()
	for i := range layout.Placeholders {
		o := &layout.Placeholders[i]
		if o.ID == ph.ID || (o.Type != types.PlaceholderBody && o.Type != types.PlaceholderContent) || IsDisclosurePlaceholder(*o) {
			continue
		}
		if o.FontSize >= placeholderrole.SectionNumberMinFontSize || o.MaxChars >= usable {
			return true
		}
	}
	return false
}

// footStripMaxHeightHPt is the tallest a box can be, in hundredths of a point,
// and still be too short for one line of text at the smallest readable body
// size in any viewing mode.
var footStripMaxHeightHPt = tokens.MinReadableHPt(tokens.ViewingModeReport, tokens.TextRoleBody)

// isFootStrip reports a body box too short for a single line at the smallest
// readable body size (asp-fonts' 8pt, 0.13in strips at the page foot): the
// generator raises text in it to the floor and refuses it, so it is page
// furniture the template draws, not a slot an author fills
// (go-slide-creator-ti89n).
func isFootStrip(ph types.PlaceholderInfo) bool {
	if ph.Bounds.Height <= 0 || ph.Bounds.Width <= 0 {
		return false
	}
	return ph.Bounds.Height < int64(footStripMaxHeightHPt)*types.EMUPerPoint/100 &&
		(ph.FontSize == 0 || ph.FontSize < footStripMaxHeightHPt)
}

// sectionNumberConfidence reports whether a body/content placeholder is a
// decorative section number and, if so, the confidence. It triggers on an
// explicit alias ID, a "section … number" name, or a very large resolved font.
func sectionNumberConfidence(ph types.PlaceholderInfo, id string) (float64, bool) {
	if placeholderrole.IsSectionNumberAlias(id) {
		return 0.95, true
	}
	if strings.Contains(id, "section") && strings.Contains(id, "number") {
		return 0.9, true
	}
	if ph.FontSize >= placeholderrole.SectionNumberMinFontSize {
		return 0.85, true
	}
	return 0, false
}

// classifyChromeRole resolves a PlaceholderOther (date/footer/slide-number/header)
// into its specific role using name hints. The raw OOXML subtype is collapsed to
// PlaceholderOther upstream, so name is the only available signal.
func classifyChromeRole(id string) (types.PlaceholderRole, float64) {
	switch {
	case placeholderrole.ContainsAnyHint(id, placeholderrole.DateHints):
		return types.PlaceholderRoleDate, 0.85
	case placeholderrole.ContainsAnyHint(id, placeholderrole.PageNumHints):
		return types.PlaceholderRolePageNumber, 0.85
	case placeholderrole.ContainsAnyHint(id, placeholderrole.FooterHints):
		return types.PlaceholderRoleFooter, 0.85
	default:
		return types.PlaceholderRoleOther, 0.6
	}
}

// CanonicalFamilyCoverage returns, for each coarse layout family, the names of
// the layouts that provide it. Utility families (LayoutFamilyOther) are omitted.
// Callers use it to assert that a template covers the content-bearing families
// (title-slide, section-divider, one-content, qa-closing).
func CanonicalFamilyCoverage(layouts []types.LayoutMetadata) map[types.CanonicalLayoutFamily][]string {
	coverage := make(map[types.CanonicalLayoutFamily][]string)
	for i := range layouts {
		fam := EffectiveCanonicalType(&layouts[i]).Family()
		if fam == types.LayoutFamilyOther {
			continue
		}
		coverage[fam] = append(coverage[fam], layouts[i].Name)
	}
	return coverage
}

// DerivableLayout describes whether a higher-level capability can be derived
// from a template and how an author can request it.
type DerivableLayout struct {
	Name          string   // derivable capability name (e.g. "two-content")
	Ready         bool     // true when the template can produce this capability
	Missing       []string // specific prerequisites that are absent (empty when Ready)
	AddressableAs string   // layout_id to request it, if one exists; otherwise empty
	RequestVia    string   // authoring surface for this capability
}

// layoutCapabilities is a one-pass summary of the base capabilities a template's
// layouts provide, used to evaluate derivable layouts.
type layoutCapabilities struct {
	hasOneContent  bool
	hasTwoContent  bool
	hasBlankTitle  bool
	hasBlank       bool
	hasTitleHolder bool // any layout with a title placeholder
	hasBodyHolder  bool // any layout with a usable body/content placeholder
	hasLargeImage  bool // any layout with a large image placeholder
}

// scanCapabilities summarises the base capabilities of a layout set in one pass.
func scanCapabilities(layouts []types.LayoutMetadata) layoutCapabilities {
	var c layoutCapabilities
	for i := range layouts {
		l := &layouts[i]
		g := geomOf(l)
		switch EffectiveCanonicalType(l) {
		case types.CanonicalLayoutOneContent:
			c.hasOneContent = true
		case types.CanonicalLayoutTwoContent:
			c.hasTwoContent = true
		case types.CanonicalLayoutBlankTitle:
			c.hasBlankTitle = true
		case types.CanonicalLayoutBlank:
			c.hasBlank = true
		}
		for _, ph := range l.Placeholders {
			if IsDisclosurePlaceholder(ph) {
				continue
			}
			switch ph.Type {
			case types.PlaceholderTitle:
				c.hasTitleHolder = true
			case types.PlaceholderBody, types.PlaceholderContent:
				if ph.MaxChars == 0 || ph.MaxChars >= g.usableBodyChars() {
					c.hasBodyHolder = true
				}
			case types.PlaceholderImage:
				if ph.Bounds.Width > g.largeImageW() && ph.Bounds.Height > g.largeImageH() {
					c.hasLargeImage = true
				}
			}
		}
	}
	return c
}

// DerivableLayouts evaluates which higher-level capabilities the template can
// produce from its base layouts, returning a deterministically-ordered list.
// Ready means the engine can select a native layout or synthesise/overlay the
// capability, not that its name itself is a valid layout_id. AddressableAs is
// set only when an exact layout_id is available; otherwise RequestVia tells
// authors which slide field to use.
func DerivableLayouts(layouts []types.LayoutMetadata) []DerivableLayout {
	c := scanCapabilities(layouts)

	// A grid base (used by SVG/shape-grid patterns) needs a title-or-content
	// canvas to overlay; resolveVirtualLayout accepts a blank-title, a title
	// placeholder, or any body placeholder.
	gridBaseReady := c.hasBlankTitle || c.hasTitleHolder || c.hasBodyHolder
	gridBaseMissing := func() []string {
		if gridBaseReady {
			return nil
		}
		return []string{"no blank-title, title, or body placeholder to overlay a grid on"}
	}

	results := []DerivableLayout{
		derivableTwoContent("two-content", c),
		derivableTwoContent("comparison", c),
		derivableFullImage(c),
		derivableBlankTitle(c),
		gridPattern("stat-grid", gridBaseReady, gridBaseMissing()),
		gridPattern("timeline", gridBaseReady, gridBaseMissing()),
		gridPattern("journey", gridBaseReady, gridBaseMissing()),
		gridPattern("panel-layout", gridBaseReady, gridBaseMissing()),
	}
	for i := range results {
		if !results[i].Ready {
			continue
		}
		switch results[i].Name {
		case "two-content", "comparison":
			for _, layout := range layouts {
				if slices.Contains(layout.Tags, "two-column") || layout.ID == "content-2-50-50" {
					results[i].AddressableAs = "two-column"
					results[i].RequestVia = "layout_id"
					break
				}
			}
		case "full-image":
			for _, layout := range layouts {
				if slices.Contains(layout.Tags, "full-image") {
					results[i].AddressableAs = layout.ID
					break
				}
			}
		case "blank-title":
			for _, layout := range layouts {
				if slices.Contains(layout.Tags, "blank-title") {
					results[i].AddressableAs = "blank-title"
					results[i].RequestVia = "layout_id"
					break
				}
			}
		}
	}

	sort.SliceStable(results, func(i, j int) bool { return results[i].Name < results[j].Name })
	return results
}

// derivableTwoContent evaluates two-content / comparison: a native Two Content
// layout, or a One Content layout the synthesiser can split.
func derivableTwoContent(name string, c layoutCapabilities) DerivableLayout {
	via := "type:two-column"
	if name == "comparison" {
		via = "type:comparison"
	}
	if c.hasTwoContent || c.hasOneContent {
		return DerivableLayout{Name: name, Ready: true, RequestVia: via}
	}
	return DerivableLayout{
		Name:       name,
		Missing:    []string{"no Two Content layout and no One Content layout to split into two columns"},
		RequestVia: via,
	}
}

// derivableFullImage evaluates full-image: a large image placeholder, or a blank
// canvas onto which a full-bleed picture can be placed.
func derivableFullImage(c layoutCapabilities) DerivableLayout {
	if c.hasLargeImage || c.hasBlank || c.hasBlankTitle {
		return DerivableLayout{Name: "full-image", Ready: true, RequestVia: "type:image"}
	}
	return DerivableLayout{
		Name:       "full-image",
		Missing:    []string{"no large image placeholder and no blank canvas for a full-bleed image"},
		RequestVia: "type:image",
	}
}

// derivableBlankTitle evaluates blank-title: a native blank-title layout or any
// layout carrying a title placeholder that can be cleared to a title-only canvas.
func derivableBlankTitle(c layoutCapabilities) DerivableLayout {
	if c.hasBlankTitle || c.hasTitleHolder {
		return DerivableLayout{Name: "blank-title", Ready: true, RequestVia: "shape_grid"}
	}
	return DerivableLayout{
		Name:       "blank-title",
		Missing:    []string{"no blank-title layout and no layout with a title placeholder"},
		RequestVia: "layout_id",
	}
}

// gridPattern builds a DerivableLayout for an SVG/shape-grid pattern that shares
// the grid-base prerequisite.
func gridPattern(name string, ready bool, missing []string) DerivableLayout {
	return DerivableLayout{Name: name, Ready: ready, Missing: missing, RequestVia: "shape_grid_or_pattern"}
}
