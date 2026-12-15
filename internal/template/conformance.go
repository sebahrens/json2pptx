package template

import (
	"encoding/xml"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	layoutpkg "github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// ConformanceStatus indicates the outcome of an individual conformance check.
type ConformanceStatus string

const (
	ConformanceStatusPass ConformanceStatus = "pass"
	ConformanceStatusFail ConformanceStatus = "fail"
	ConformanceStatusWarn ConformanceStatus = "warn"
)

// ConformanceCheck is a single conformance check result.
type ConformanceCheck struct {
	Category string            `json:"category"`
	Check    string            `json:"check"`
	Status   ConformanceStatus `json:"status"`
	Detail   string            `json:"detail,omitempty"`
}

// ConformanceReport is the aggregated result of running every conformance
// check against a template.
type ConformanceReport struct {
	Template string             `json:"template"`
	SHA256   string             `json:"sha256,omitempty"`
	Pass     bool               `json:"pass"`
	Checks   []ConformanceCheck `json:"checks"`
}

// FailCount returns the number of checks with status fail.
func (r *ConformanceReport) FailCount() int {
	n := 0
	for _, c := range r.Checks {
		if c.Status == ConformanceStatusFail {
			n++
		}
	}
	return n
}

// WarnCount returns the number of checks with status warn.
func (r *ConformanceReport) WarnCount() int {
	n := 0
	for _, c := range r.Checks {
		if c.Status == ConformanceStatusWarn {
			n++
		}
	}
	return n
}

// ApplyAllow drops every WARN check the allow list names and returns how many
// it dropped. An entry matches a check by its exact name or as a prefix of it
// (so "Mandatory layout" covers every per-role variant), case-insensitively.
// FAIL checks are never suppressed, so an allow entry cannot hide a real
// failure that shares a check name with a waived warning.
func (r *ConformanceReport) ApplyAllow(allow []string) int {
	if len(allow) == 0 {
		return 0
	}
	kept := r.Checks[:0:0]
	dropped := 0
	for _, c := range r.Checks {
		if c.Status == ConformanceStatusWarn && conformanceAllowed(c.Check, allow) {
			dropped++
			continue
		}
		kept = append(kept, c)
	}
	r.Checks = kept
	return dropped
}

func conformanceAllowed(check string, allow []string) bool {
	lc := strings.ToLower(check)
	for _, a := range allow {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && strings.HasPrefix(lc, a) {
			return true
		}
	}
	return false
}

// MandatoryLayout describes the requirements for one of the mandatory layout
// roles every template must provide.
type MandatoryLayout struct {
	Role         string   // canonical role name (matches ClassifyCanonicalRole)
	Names        []string // accepted layout names (case-insensitive)
	Tags         []string // alternative tag set; any single match is sufficient
	Placeholders []string // required placeholder types: "title", "subtitle", "body"
	MinBody      int      // minimum number of body-type placeholders
}

// MandatoryLayouts is the canonical list of mandatory layout roles enforced by
// template-check.
var MandatoryLayouts = []MandatoryLayout{
	{
		Role:         CanonicalRoleTitleSlide,
		Names:        []string{"title slide"},
		Tags:         []string{"title-slide"},
		Placeholders: []string{"title", "subtitle"},
	},
	{
		Role:         CanonicalRoleOneContent,
		Names:        []string{"one content", "content"},
		Tags:         []string{"content"},
		Placeholders: []string{"title", "body"},
	},
	{
		Role:         CanonicalRoleTwoContent,
		Names:        []string{"two content", "comparison"},
		Tags:         []string{"two-column"},
		Placeholders: []string{"title"},
		MinBody:      2,
	},
	{
		Role:         CanonicalRoleSectionDivider,
		Names:        []string{"section divider", "section header"},
		Tags:         []string{"section-header"},
		Placeholders: []string{"title"},
	},
	{
		Role:  CanonicalRoleBlank,
		Names: []string{"blank"},
		Tags:  []string{"blank"},
	},
	{
		Role:         CanonicalRoleBlankTitle,
		Names:        []string{"blank + title", "blank layout"},
		Tags:         []string{"blank-title"},
		Placeholders: []string{"title"},
	},
	{
		Role:         CanonicalRoleClosing,
		Names:        []string{"closing", "thank you", "end slide"},
		Tags:         []string{"closing"},
		Placeholders: []string{"title"},
	},
}

// CheckConformance opens the template at path, runs every conformance check,
// and returns a structured report. Callers that only need the binary
// pass/fail signal can inspect report.Pass; callers that need to drive
// CI gates or repair pipelines can iterate report.Checks.
func CheckConformance(path string) (*ConformanceReport, error) {
	reader, err := openTemplate(path, false)
	if err != nil {
		return nil, fmt.Errorf("failed to open template: %w", err)
	}
	defer func() { _ = reader.Close() }()
	return CheckConformanceReader(reader, filepath.Base(path))
}

// CheckConformanceReader runs every conformance check against an already
// opened template. name is the display name stamped on the report.
func CheckConformanceReader(reader *Reader, name string) (*ConformanceReport, error) {
	layouts, err := ParseLayouts(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to parse layouts: %w", err)
	}

	slideW, slideH, sizeChecks := checkSlideSize(reader)

	var checks []ConformanceCheck
	checks = append(checks, sizeChecks...)
	checks = append(checks, checkMandatoryLayouts(layouts)...)
	// A layout the template's metadata declares a variant (variant_of) is an
	// intentional sibling of its base: it is neither asked to rename nor
	// reported as a duplicate signature (go-slide-creator-r4afr).
	catalog := withoutDeclaredVariants(reader, layouts)
	checks = append(checks, checkLayoutNameMismatches(catalog)...)
	checks = append(checks, checkDuplicateLayoutSignatures(catalog)...)
	checks = append(checks, checkSectionNumber(layouts)...)
	checks = append(checks, checkPlaceholdersOnCanvas(layouts, slideW, slideH)...)
	checks = append(checks, checkFooterChromeCompleteness(layouts))
	checks = append(checks, checkFooterParkedMidPage(layouts, slideH)...)
	checks = append(checks, checkConflictingLayoutTags(layouts)...)
	checks = append(checks, checkTextPlaceholderOverlap(layouts)...)
	checks = append(checks, checkImageTitleLayerOrder(layouts)...)
	// Title geometry judges what auto-selection can pick: a declared variant
	// and a layout the engine never picks itself are exempt
	// (go-slide-creator-qqi2b).
	autoCatalog := withoutUnselectedLayouts(reader, catalog)
	checks = append(checks, checkContentTitleGeometry(autoCatalog)...)
	checks = append(checks, checkContentTitleBodyHierarchy(autoCatalog)...)
	staticText, err := checkLayoutStaticText(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to check layout text: %w", err)
	}
	checks = append(checks, staticText...)
	themeChecks, themeOK := checkThemeSource(reader)
	checks = append(checks, themeChecks...)
	if themeOK {
		checks = append(checks, checkTheme(ParseTheme(reader))...)
	}
	checks = append(checks, checkMasterColorMap(reader)...)
	checks = append(checks, checkMetadataColors(reader)...)
	if themeOK {
		checks = append(checks, checkDataPaletteSeparation(reader, ParseTheme(reader))...)
	}

	checks = aggregateConformanceWarnings(checks)

	pass := true
	for _, c := range checks {
		if c.Status == ConformanceStatusFail {
			pass = false
			break
		}
	}

	return &ConformanceReport{
		Template: name,
		SHA256:   reader.Hash(),
		Pass:     pass,
		Checks:   checks,
	}, nil
}

// checkContentTitleBodyHierarchy flags content layouts where the first-level
// body type is at least as large as the title. Unknown font sizes are not
// evidence of an inversion, and utility/divider layouts are out of scope.
func checkContentTitleBodyHierarchy(layouts []types.LayoutMetadata) []ConformanceCheck {
	var checks []ConformanceCheck
	for i := range layouts {
		layout := &layouts[i]
		role, _, _ := ClassifyCanonicalRole(layout)
		if role != CanonicalRoleOneContent && role != CanonicalRoleTwoContent && !isContentLayoutName(layout.Name) {
			continue
		}
		var titleSize, bodySize int
		for _, ph := range layout.Placeholders {
			if IsDisclosurePlaceholder(ph) || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
				continue
			}
			switch ph.Type {
			case types.PlaceholderTitle:
				if ph.FontSize > 0 && (titleSize == 0 || ph.FontSize < titleSize) {
					titleSize = ph.FontSize
				}
			case types.PlaceholderBody, types.PlaceholderContent:
				// A display numeral (stat), section number, eyebrow or footer is
				// not body text, so it never sets the body size
				// (go-slide-creator-fp84f).
				if ph.FontSize > bodySize && !types.IsNonBodyTextRole(ph.Role) {
					bodySize = ph.FontSize
				}
			}
		}
		if titleSize == 0 || bodySize == 0 || bodySize < titleSize {
			continue
		}
		checks = append(checks, ConformanceCheck{
			Category: "typography", Check: "Content title larger than body", Status: ConformanceStatusWarn,
			Detail: fmt.Sprintf("Layout %q (%s): title %.0fpt, body %.0fpt; increase title size or reduce first-level body size",
				layout.Name, layout.ID, float64(titleSize)/100, float64(bodySize)/100),
		})
	}
	return checks
}

// isContentLayoutName reports whether a layout is named as a mandatory One or
// Two Content layout. An oversized body font can stop the classifier from
// recognising the role, which is exactly when the hierarchy check matters
// (go-slide-creator-csclk.37).
func isContentLayoutName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, ml := range MandatoryLayouts {
		if ml.Role != CanonicalRoleOneContent && ml.Role != CanonicalRoleTwoContent {
			continue
		}
		for _, n := range ml.Names {
			if lower == n {
				return true
			}
		}
	}
	return false
}

// checkFooterChromeCompleteness catches templates whose partial utility
// placeholder set would otherwise make footer rendering depend on a fallback.
// A layout with no footer slots is intentional and is not flagged.
func checkFooterChromeCompleteness(layouts []types.LayoutMetadata) ConformanceCheck {
	var incomplete []string
	for _, layout := range layouts {
		present := make(map[string]bool, len(layout.FooterRegions))
		for _, region := range layout.FooterRegions {
			present[region.Type] = true
		}
		if len(present) == 0 {
			continue
		}
		var missing []string
		for _, typ := range footerChromeTypes {
			if !present[typ] {
				missing = append(missing, typ)
			}
		}
		if len(missing) > 0 {
			incomplete = append(incomplete, fmt.Sprintf("%s missing %s", layout.Name, strings.Join(missing, ", ")))
		}
	}
	if len(incomplete) > 0 {
		return ConformanceCheck{
			Category: "chrome", Check: "Footer placeholder set complete or absent", Status: ConformanceStatusWarn,
			Detail: strings.Join(incomplete, "; "),
		}
	}
	return ConformanceCheck{
		Category: "chrome", Check: "Footer placeholder set complete or absent", Status: ConformanceStatusPass,
		Detail: "Every layout either has all dt/ftr/sldNum footer slots or none",
	}
}

// checkFooterParkedMidPage warns when a layout's date, footer or slide-number
// slot sits mid-page (a Google Slides / Canva export keeping the master's
// 10 x 7.5 in footer coordinates on a larger page): the engine does not treat
// it as the footer band (go-slide-creator-cdieo). It emits nothing when the
// slots are where footers belong.
func checkFooterParkedMidPage(layouts []types.LayoutMetadata, slideH int64) []ConformanceCheck {
	if slideH <= 0 {
		return nil
	}
	var parked []string
	for i := range layouts {
		l := &layouts[i]
		for _, r := range l.FooterRegions {
			if r.Height <= 0 || r.Y < slideH/2 || r.Y+r.Height > slideH {
				continue // hidden below the slide, or in the upper half
			}
			if footerParkedMidPage(l, r, slideH) {
				parked = append(parked, l.Name)
				break
			}
		}
	}
	if len(parked) == 0 {
		return nil
	}
	return []ConformanceCheck{{
		Category: "chrome", Check: "Footer placeholders at the page bottom", Status: ConformanceStatusWarn,
		Detail: fmt.Sprintf("%d layout(s) park dt/ftr/sldNum mid-page (above two thirds of the slide height, or under the layout's own body); the engine ignores them as the footer band and draws deck chrome at the bottom margin instead: %s",
			len(parked), strings.Join(parked, ", ")),
	}}
}

// generatorLayoutIDs maps the mandatory roles every deck depends on to the
// canonical layout_id generation resolves them through. A layout that only
// shares a tag with the role (Two Content carries "content", Closing carries
// "title-slide") is not what generation picks, so template-check holds these
// roles to the generator's own resolution (go-slide-creator-csclk.32).
var generatorLayoutIDs = map[string]string{
	CanonicalRoleTitleSlide: "title",
	CanonicalRoleOneContent: "content",
}

// checkMandatoryLayouts verifies all mandatory layouts are present with
// required placeholders.
func checkMandatoryLayouts(layouts []types.LayoutMetadata) []ConformanceCheck {
	var checks []ConformanceCheck
	resolved := layoutpkg.ResolveAllCanonicalLayoutsStrict(layouts)

	for _, ml := range MandatoryLayouts {
		found, layout := findMandatoryLayout(layouts, ml)

		if layoutID, ok := generatorLayoutIDs[ml.Role]; ok {
			id, resolvable := resolved[layoutID]
			if !resolvable {
				checks = append(checks, ConformanceCheck{
					Category: "layout",
					Check:    fmt.Sprintf("Mandatory layout: %s", ml.Role),
					Status:   ConformanceStatusFail,
					Detail:   unresolvableRoleDetail(ml, layoutID, found, layout),
				})
				continue
			}
			if l := FindLayout(layouts, id); l != nil {
				found, layout = true, *l
			}
		}

		if !found {
			if synthesizableRoles[ml.Role] && canSynthesizeFrom(layouts) {
				checks = append(checks, ConformanceCheck{
					Category: "layout",
					Check:    fmt.Sprintf("Mandatory layout: %s", ml.Role),
					Status:   ConformanceStatusWarn,
					Detail: fmt.Sprintf("No native layout matching names %v or tags %v; generation synthesizes it from the best content layout "+
						"(finding layout_synthesized), so it carries no designer styling. Author a native layout to control its look", ml.Names, ml.Tags),
				})
				continue
			}
			if sub := substituteLayoutFor(ml.Role, layouts); sub != "" {
				checks = append(checks, ConformanceCheck{
					Category: "layout",
					Check:    fmt.Sprintf("Mandatory layout: %s", ml.Role),
					Status:   ConformanceStatusWarn,
					Detail: fmt.Sprintf("No native layout matching names %v or tags %v; generation substitutes %s, which carries no layout of its own for this role. "+
						"Author a native layout to control its look", ml.Names, ml.Tags, sub),
				})
				continue
			}
			checks = append(checks, ConformanceCheck{
				Category: "layout",
				Check:    fmt.Sprintf("Mandatory layout: %s", ml.Role),
				Status:   ConformanceStatusFail,
				Detail:   fmt.Sprintf("No layout found matching names %v or tags %v", ml.Names, ml.Tags),
			})
			continue
		}

		checks = append(checks, ConformanceCheck{
			Category: "layout",
			Check:    fmt.Sprintf("Mandatory layout: %s", ml.Role),
			Status:   ConformanceStatusPass,
			Detail:   fmt.Sprintf("Found: %q (ID: %s)", layout.Name, layout.ID),
		})

		checks = append(checks, checkPlaceholders(ml, layout, layouts)...)
	}

	return checks
}

// synthesizableRoles are the mandatory roles SynthesizeIfNeeded builds when a
// template lacks them (requiredCapabilities: blank-title, two-column).
var synthesizableRoles = map[string]bool{
	CanonicalRoleBlankTitle: true,
	CanonicalRoleTwoContent: true,
}

// substitutableRoles are the mandatory roles generation can do without: a
// slide asking for one binds to the nearest title-bearing or content layout
// instead, so a template lacking it still generates (go-slide-creator-id3o7).
var substitutableRoles = map[string]bool{
	CanonicalRoleSectionDivider: true,
	CanonicalRoleBlank:          true,
	CanonicalRoleClosing:        true,
}

// optionalPlaceholders are required-placeholder shortfalls that cost a layout
// nothing the engine needs: a cover without a subtitle slot drops the subtitle,
// and a section or closing layout without a title slot is skipped for the role
// (needsTextSlot) in favour of the substitute.
var optionalPlaceholders = map[string]map[string]bool{
	CanonicalRoleTitleSlide:     {"subtitle": true},
	CanonicalRoleSectionDivider: {"title": true},
	CanonicalRoleClosing:        {"title": true},
}

// substituteCanonicalIDs maps a substitutable role to the canonical layout_id
// generation resolves it through.
var substituteCanonicalIDs = map[string]string{
	CanonicalRoleSectionDivider: "section",
	CanonicalRoleBlank:          "blank",
	CanonicalRoleClosing:        "closing",
}

// substituteLayoutFor names what generation binds to when the template has no
// usable layout for a substitutable role, or "" when the role is required (the
// template cannot generate without it). It asks the resolvers generation uses,
// so the layout it names is the layout a slide gets: a blank slide resolves to
// the title canvas ("Blank + Title"), not to the cover, and a divider or closing
// page with no layout of its own gets the layout the scorer picks for one
// (go-slide-creator-lt3vw).
func substituteLayoutFor(role string, layouts []types.LayoutMetadata) string {
	if !substitutableRoles[role] {
		return ""
	}
	canonical := substituteCanonicalIDs[role]
	id, ok := layoutpkg.ResolveCanonicalLayoutID(canonical, layouts)
	if !ok && canonical != "blank" {
		id, ok = layoutpkg.PredictRoleLayout(canonical, layouts)
	}
	if ok {
		if l := FindLayout(layouts, id); l != nil {
			return fmt.Sprintf("%q (ID: %s)", l.Name, l.ID)
		}
	}
	return ""
}

// canSynthesizeFrom mirrors SynthesizeIfNeeded's precondition: a content layout
// with a body placeholder and a title placeholder to derive the layout from.
func canSynthesizeFrom(layouts []types.LayoutMetadata) bool {
	idx := findBestContentLayoutIndex(layouts)
	if idx < 0 {
		return false
	}
	for _, ph := range layouts[idx].Placeholders {
		if ph.Type == types.PlaceholderTitle {
			return true
		}
	}
	return false
}

// unresolvableRoleDetail explains why generation cannot resolve layoutID for a
// mandatory role. When a layout was matched by name, the detail names the
// reason its classification tag is missing: an oversized first-level body font
// leaves too little text capacity to count as a content body
// (go-slide-creator-csclk.37).
func unresolvableRoleDetail(ml MandatoryLayout, layoutID string, found bool, layout types.LayoutMetadata) string {
	base := fmt.Sprintf("layout_id %q does not resolve to any layout, so %s slides cannot generate", layoutID, ml.Role)
	if !found {
		return base + fmt.Sprintf("; no layout matches names %v or tags %v", ml.Names, ml.Tags)
	}
	detail := fmt.Sprintf("%s; %q (ID: %s) must carry tag %v and none of %v (has %v)",
		base, layout.Name, layout.ID, ml.Tags, excludedTagsFor(layoutID), layout.Tags)
	if ml.Role != CanonicalRoleOneContent {
		return detail
	}
	var titleSize int
	for _, ph := range layout.Placeholders {
		if ph.Type == types.PlaceholderTitle && ph.FontSize > 0 {
			titleSize = ph.FontSize
		}
	}
	for _, ph := range layout.Placeholders {
		if IsDisclosurePlaceholder(ph) || (ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent) {
			continue
		}
		if ph.MaxChars > 0 && ph.MaxChars < minUsableBodyChars {
			detail += fmt.Sprintf("; body placeholder %q holds only ~%d chars (< %d) at %.0fpt",
				ph.ID, ph.MaxChars, minUsableBodyChars, float64(ph.FontSize)/100)
			if titleSize > 0 {
				detail += fmt.Sprintf(" (title %.0fpt)", float64(titleSize)/100)
			}
			detail += "; reduce the first-level body font size"
			break
		}
	}
	return detail
}

// excludedTagsFor lists the tags that disqualify a layout from layoutID in the
// generator's canonical resolution (internal/layout canonicalNames).
func excludedTagsFor(layoutID string) []string {
	switch layoutID {
	case "title":
		return []string{"blank-title", "closing"}
	case "content":
		return []string{"two-column", "section-header"}
	}
	return nil
}

// findMandatoryLayout searches for a mandatory layout by name, tag, or
// canonical-role classification. See the original template_check.go comment
// for the rationale behind the three-tier fallback.
func findMandatoryLayout(layouts []types.LayoutMetadata, ml MandatoryLayout) (bool, types.LayoutMetadata) {
	// The layout generation binds for the role comes first, so template-check
	// names the layout a deck gets (go-slide-creator-mbyvl).
	if name := generationRoleName(ml.Role); name != "" {
		if l, _ := layoutpkg.ResolveCanonicalLayout(layouts, name); l != nil {
			return true, *l
		}
	}
	for _, l := range layouts {
		lowerName := strings.ToLower(l.Name)
		for _, name := range ml.Names {
			if lowerName == name {
				return true, l
			}
		}
	}

	for _, l := range layouts {
		for _, reqTag := range ml.Tags {
			for _, lt := range l.Tags {
				if lt == reqTag {
					return true, l
				}
			}
		}
	}

	if canonical := mandatoryRoleFor(ml); canonical != "" {
		for i := range layouts {
			l := &layouts[i]
			role, _, conf := ClassifyCanonicalRole(l)
			if role == canonical && conf >= CanonicalConfidenceThreshold {
				return true, *l
			}
		}
	}

	return false, types.LayoutMetadata{}
}

// generationRoleName is the canonical layout name generation resolves a
// mandatory role through, or "" for a role without one.
func generationRoleName(role string) string {
	switch role {
	case CanonicalRoleTitleSlide:
		return "title"
	case CanonicalRoleOneContent:
		return "content"
	case CanonicalRoleTwoContent:
		return "two-column"
	case CanonicalRoleSectionDivider:
		return "section"
	case CanonicalRoleBlank:
		return "blank-canvas"
	case CanonicalRoleBlankTitle:
		return "blank-title"
	case CanonicalRoleClosing:
		return "closing"
	}
	return ""
}

// mandatoryRoleFor maps a MandatoryLayout entry to the canonical role name
// used by ClassifyCanonicalRole.
func mandatoryRoleFor(ml MandatoryLayout) string {
	switch ml.Role {
	case CanonicalRoleTitleSlide,
		CanonicalRoleOneContent,
		CanonicalRoleTwoContent,
		CanonicalRoleSectionDivider,
		CanonicalRoleBlank,
		CanonicalRoleBlankTitle,
		CanonicalRoleClosing:
		return ml.Role
	}
	return ""
}

// checkPlaceholders verifies a layout has the required placeholders.
func checkPlaceholders(ml MandatoryLayout, layout types.LayoutMetadata, layouts []types.LayoutMetadata) []ConformanceCheck {
	var checks []ConformanceCheck

	for _, reqType := range ml.Placeholders {
		found := false
		for _, ph := range layout.Placeholders {
			if matchesPlaceholderRequirement(ph, reqType) {
				found = true
				break
			}
		}

		status := ConformanceStatusPass
		detail := ""
		if !found {
			status = ConformanceStatusFail
			detail = fmt.Sprintf("Layout %q missing required %q placeholder", layout.Name, reqType)
			if optionalPlaceholders[ml.Role][reqType] {
				status = ConformanceStatusWarn
				detail += "; " + optionalPlaceholderEffect(ml, reqType, layout, layouts)
			}
		}

		checks = append(checks, ConformanceCheck{
			Category: "placeholder",
			Check:    fmt.Sprintf("%s: has %s placeholder", ml.Role, reqType),
			Status:   status,
			Detail:   detail,
		})
	}

	if ml.MinBody > 0 {
		bodyCount := 0
		for _, ph := range layout.Placeholders {
			if !IsDisclosurePlaceholder(ph) && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) {
				bodyCount++
			}
		}

		status := ConformanceStatusPass
		detail := ""
		if bodyCount < ml.MinBody {
			status = ConformanceStatusFail
			detail = fmt.Sprintf("Layout %q has %d body placeholder(s), need %d", layout.Name, bodyCount, ml.MinBody)
		}

		checks = append(checks, ConformanceCheck{
			Category: "placeholder",
			Check:    fmt.Sprintf("%s: minimum %d body placeholders", ml.Role, ml.MinBody),
			Status:   status,
			Detail:   detail,
		})
	}

	return checks
}

// optionalPlaceholderEffect says what generation really does with a layout that
// lacks an optional placeholder, so the WARN matches the render
// (go-slide-creator-lt3vw).
func optionalPlaceholderEffect(ml MandatoryLayout, reqType string, layout types.LayoutMetadata, layouts []types.LayoutMetadata) string {
	if reqType == "subtitle" {
		return "generation still uses the layout and adds the subtitle as a second line of the title"
	}
	closing := ml.Role == CanonicalRoleClosing
	if layoutpkg.HasHeadingSlot(layout, closing) {
		return "generation still uses the layout and writes the slide title into its body slot"
	}
	sub := substituteLayoutFor(ml.Role, layouts)
	if sub == "" {
		return "generation cannot place the slide title on it"
	}
	return fmt.Sprintf("generation does not use it for this role: its only text slot is a section number or subtitle, so the role binds to %s", sub)
}

// matchesPlaceholderRequirement checks if a placeholder matches a requirement
// string.
func matchesPlaceholderRequirement(ph types.PlaceholderInfo, req string) bool {
	if IsDisclosurePlaceholder(ph) {
		return false
	}
	switch req {
	case "title":
		return ph.Type == types.PlaceholderTitle
	case "subtitle":
		return ph.Type == types.PlaceholderSubtitle
	case "body":
		return ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent
	default:
		return false
	}
}

// checkLayoutNameMismatches emits a WARN when a canonical role is covered only
// by layouts named something else. A catalog template carries many variants of
// one role; only the layout chosen for the role (highest confidence, first in
// file order) is suggested for renaming, and a role that already has a
// canonically named layout asks for nothing.
func checkLayoutNameMismatches(layouts []types.LayoutMetadata) []ConformanceCheck {
	type candidate struct {
		idx  int
		sig  string
		conf float64
	}
	named := map[string]bool{}
	best := map[string]candidate{}
	var roles []string
	for i := range layouts {
		l := &layouts[i]
		if IsVerticalTextLayout(l) {
			// The engine never binds a horizontal kind to a vertical-text
			// layout, so renaming one to a canonical role fixes nothing.
			continue
		}
		role, sig, conf := ClassifyCanonicalRole(l)
		if role == "" || conf < CanonicalConfidenceThreshold {
			continue
		}
		if IsCanonicalLayoutName(role, l.Name) {
			named[role] = true
			continue
		}
		cur, ok := best[role]
		if !ok {
			roles = append(roles, role)
		}
		if !ok || conf > cur.conf {
			best[role] = candidate{idx: i, sig: sig, conf: conf}
		}
	}

	var checks []ConformanceCheck
	for _, role := range roles {
		if named[role] {
			continue
		}
		c := best[role]
		checks = append(checks, ConformanceCheck{
			Category: "layout",
			Check:    fmt.Sprintf("Layout name matches canonical role: %s", role),
			Status:   ConformanceStatusWarn,
			Detail: fmt.Sprintf(
				"rename suggested: %q → %q (structurally a %s; signature=%s, confidence=%.2f)",
				layouts[c.idx].Name, CanonicalNameFor(role), role, c.sig, c.conf,
			),
		})
	}
	return checks
}

// withoutDeclaredVariants returns layouts minus those whose layout_hints entry
// sets variant_of. Without readable metadata it returns layouts unchanged.
func withoutDeclaredVariants(reader *Reader, layouts []types.LayoutMetadata) []types.LayoutMetadata {
	metadata, err := ParseMetadata(reader)
	if err != nil || metadata == nil || len(metadata.LayoutHints) == 0 {
		return layouts
	}
	out := make([]types.LayoutMetadata, 0, len(layouts))
	for _, l := range layouts {
		if hint, ok := lookupLayoutHint(metadata.LayoutHints, l); ok && hint.VariantOf != "" {
			continue
		}
		out = append(out, l)
	}
	return out
}

// withoutUnselectedLayouts returns layouts minus those whose layout_hints entry
// sets selection to explicit-only or never: the engine never auto-selects them.
func withoutUnselectedLayouts(reader *Reader, layouts []types.LayoutMetadata) []types.LayoutMetadata {
	metadata, err := ParseMetadata(reader)
	if err != nil || metadata == nil || len(metadata.LayoutHints) == 0 {
		return layouts
	}
	out := make([]types.LayoutMetadata, 0, len(layouts))
	for _, l := range layouts {
		if hint, ok := lookupLayoutHint(metadata.LayoutHints, l); ok &&
			(hint.Selection == types.LayoutSelectionExplicitOnly || hint.Selection == types.LayoutSelectionNever) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// layoutNameFamily reduces a layout name to its family: lower-cased, digits
// and punctuation removed, so "Title and Content 01" and "Title and Content 02"
// share a family while "Dark Content" does not.
func layoutNameFamily(name string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' {
			sb.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			sb.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(sb.String()), " ")
}

// checkDuplicateLayoutSignatures flags layouts that share canonical role,
// structural signature AND name family. Layouts that differ in name (colour,
// photo and dark variants of one role) are deliberate and not flagged.
func checkDuplicateLayoutSignatures(layouts []types.LayoutMetadata) []ConformanceCheck {
	var checks []ConformanceCheck

	type bucket struct {
		role  string
		sig   string
		names []string
	}
	buckets := make(map[string]*bucket)
	order := make([]string, 0)
	for i := range layouts {
		l := &layouts[i]
		role, sig, conf := ClassifyCanonicalRole(l)
		if role == "" || conf < CanonicalConfidenceThreshold {
			continue
		}
		if sig == "" || sig == "blank" {
			continue
		}
		key := role + "|" + sig + "|" + layoutNameFamily(l.Name)
		b, ok := buckets[key]
		if !ok {
			b = &bucket{role: role, sig: sig}
			buckets[key] = b
			order = append(order, key)
		}
		b.names = append(b.names, l.Name)
	}

	for _, key := range order {
		b := buckets[key]
		if len(b.names) < 2 {
			continue
		}
		checks = append(checks, ConformanceCheck{
			Category: "layout",
			Check:    "Duplicate layout signature",
			Status:   ConformanceStatusWarn,
			Detail: fmt.Sprintf(
				"%d layouts share role %s + signature %s: %v — consider removing duplicates and renaming the canonical one",
				len(b.names), b.role, b.sig, b.names,
			),
		})
	}

	return checks
}

// aggregateConformanceWarnings merges the WARN results of one check into a
// single WARN listing every affected layout, so a catalog template yields one
// warning per check instead of one per layout. A lone WARN, every PASS and
// every FAIL pass through unchanged.
func aggregateConformanceWarnings(checks []ConformanceCheck) []ConformanceCheck {
	const listed = 5
	type key struct{ category, check string }
	count := map[key]int{}
	for _, c := range checks {
		if c.Status == ConformanceStatusWarn {
			count[key{c.Category, c.Check}]++
		}
	}
	first := map[key]int{}
	details := map[key][]string{}
	var out []ConformanceCheck
	for _, c := range checks {
		k := key{c.Category, c.Check}
		if c.Status != ConformanceStatusWarn || count[k] < 2 {
			out = append(out, c)
			continue
		}
		if _, ok := first[k]; !ok {
			first[k] = len(out)
			out = append(out, c)
		}
		details[k] = append(details[k], c.Detail)
	}
	for k, i := range first {
		ds := details[k]
		shown := ds
		if len(shown) > listed {
			shown = shown[:listed]
		}
		detail := fmt.Sprintf("%d findings: %s", len(ds), strings.Join(shown, "; "))
		if len(ds) > listed {
			detail += fmt.Sprintf("; ... and %d more", len(ds)-listed)
		}
		out[i].Detail = detail
	}
	return out
}

// sectionNumberFrame returns the placeholder the engine writes a section
// ordinal into: a shape named "Section Number" (any case), a section_number
// alias, or a large-font body frame the classifier detects as the number role.
// Nil when the layout has none.
func sectionNumberFrame(layout *types.LayoutMetadata) *types.PlaceholderInfo {
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if strings.EqualFold(ph.ID, "section number") {
			return ph
		}
		if role, _ := ClassifyPlaceholderRole(*ph, layout); role == types.PlaceholderRoleSectionNumber {
			return ph
		}
	}
	return nil
}

// checkSectionNumber verifies the section-number frame on every section
// divider layout. The engine accepts any frame it detects by role; a divider
// without one is not a failure because generation falls back to the divider's
// first body placeholder, so it is reported as a WARN naming the layouts.
func checkSectionNumber(layouts []types.LayoutMetadata) []ConformanceCheck {
	const (
		name     = "Section Divider: has Section Number placeholder"
		widthChk = "Section Number: minimum width (3 inches)"
	)
	var (
		dividers, missing, narrow []string
		measured                  bool
	)
	const minWidthEMU int64 = 2743200
	for i := range layouts {
		l := &layouts[i]
		if !slices.Contains(l.Tags, "section-header") {
			continue
		}
		dividers = append(dividers, l.Name)
		frame := sectionNumberFrame(l)
		if frame == nil {
			missing = append(missing, fmt.Sprintf("%q", l.Name))
			continue
		}
		if frame.Bounds.Width > 0 {
			measured = true
			if frame.Bounds.Width < minWidthEMU {
				narrow = append(narrow, fmt.Sprintf("%q (%.1f in)", l.Name, float64(frame.Bounds.Width)/types.EMUPerInch))
			}
		}
	}
	if len(dividers) == 0 {
		return nil
	}

	var checks []ConformanceCheck
	if len(missing) > 0 {
		checks = append(checks, ConformanceCheck{
			Category: "placeholder", Check: name, Status: ConformanceStatusWarn,
			Detail: fmt.Sprintf("No section-number frame (a placeholder named \"Section Number\" or a large body frame the engine detects as section_number) on %s; "+
				"the ordinal falls back to the layout's first body placeholder", strings.Join(missing, ", ")),
		})
	} else {
		checks = append(checks, ConformanceCheck{Category: "placeholder", Check: name, Status: ConformanceStatusPass})
	}
	switch {
	case len(narrow) > 0:
		checks = append(checks, ConformanceCheck{
			Category: "typography", Check: widthChk, Status: ConformanceStatusWarn,
			Detail: "Width below 3.0 inches on " + strings.Join(narrow, ", "),
		})
	case measured:
		checks = append(checks, ConformanceCheck{Category: "typography", Check: widthChk, Status: ConformanceStatusPass})
	}
	return checks
}

// OOXML ST_SlideSizeCoordinate bounds for p:sldSz cx/cy.
const (
	minSlideSizeEMU int64 = types.EMUPerInch
	maxSlideSizeEMU int64 = 51206400
)

// checkSlideSize fails a missing or out-of-range p:sldSz, which the generator
// would otherwise copy verbatim into every output deck
// (go-slide-creator-csclk.39). It returns the slide size for the canvas checks,
// or zeros when the size is unusable.
func checkSlideSize(reader *Reader) (int64, int64, []ConformanceCheck) {
	const name = "Slide size: p:sldSz present and within OOXML range"
	w, h := ParseSlideDimensions(reader)
	if w == 0 && h == 0 {
		return 0, 0, []ConformanceCheck{{Category: "slide", Check: name, Status: ConformanceStatusFail,
			Detail: "ppt/presentation.xml declares no usable <p:sldSz>"}}
	}
	if !slideSizeInRange(w) || !slideSizeInRange(h) {
		return 0, 0, []ConformanceCheck{{Category: "slide", Check: name, Status: ConformanceStatusFail,
			Detail: fmt.Sprintf("sldSz cx=%d cy=%d; each must be %d..%d EMU", w, h, minSlideSizeEMU, maxSlideSizeEMU)}}
	}
	return w, h, []ConformanceCheck{{Category: "slide", Check: name, Status: ConformanceStatusPass,
		Detail: fmt.Sprintf("%.2fin x %.2fin", float64(w)/types.EMUPerInch, float64(h)/types.EMUPerInch)}}
}

// checkPlaceholdersOnCanvas warns when layout placeholders extend past the
// right or bottom slide edge, e.g. 16:9 master geometry in a 4:3 deck
// (go-slide-creator-csclk.39). Placeholders parked at negative coordinates are
// intentionally off-slide and are not judged; a 1% tolerance absorbs rounding.
func checkPlaceholdersOnCanvas(layouts []types.LayoutMetadata, slideW, slideH int64) []ConformanceCheck {
	if slideW <= 0 || slideH <= 0 {
		return nil
	}
	const name = "Placeholders within slide canvas"
	var off []string
	for _, l := range layouts {
		for _, ph := range l.Placeholders {
			b := ph.Bounds
			if b.Width <= 0 || b.Height <= 0 || b.X < 0 || b.Y < 0 {
				continue
			}
			if b.X+b.Width > slideW+slideW/100 || b.Y+b.Height > slideH+slideH/100 {
				off = append(off, fmt.Sprintf("%s/%s", l.Name, ph.ID))
			}
		}
	}
	if len(off) == 0 {
		return []ConformanceCheck{{Category: "slide", Check: name, Status: ConformanceStatusPass}}
	}
	return []ConformanceCheck{{Category: "slide", Check: name, Status: ConformanceStatusWarn,
		Detail: fmt.Sprintf("%d placeholder(s) extend past the %.2fin x %.2fin slide: %s",
			len(off), float64(slideW)/types.EMUPerInch, float64(slideH)/types.EMUPerInch, strings.Join(off, ", "))}}
}

// checkThemeSource validates the theme part itself: the slide master's theme
// relationship must resolve, the theme must parse, both font scheme typefaces
// must be present, and every scheme colour value must be six hex digits.
// ParseTheme silently substitutes defaults for all of these, so checks on its
// result could not fail (go-slide-creator-csclk.33, -.34). The bool reports
// whether a theme was read, so callers skip the parsed-theme checks otherwise.
func checkThemeSource(reader *Reader) ([]ConformanceCheck, bool) {
	var checks []ConformanceCheck
	masters, _ := reader.ListFiles("ppt/slideMasters/slideMaster*.xml")
	slices.Sort(masters)
	var dangling []string
	themeByMaster := make(map[string]string)
	for _, master := range masters {
		relsPath := filepath.ToSlash(filepath.Join(filepath.Dir(master), "_rels", filepath.Base(master)+".rels"))
		data, err := reader.ReadFile(relsPath)
		if err != nil {
			continue
		}
		var rels pptx.RelationshipsXML
		if xml.Unmarshal(data, &rels) != nil {
			continue
		}
		for _, rel := range rels.Relationships {
			if pptx.NormalizeRelType(rel.Type) != pptx.RelTypeTheme {
				continue
			}
			target := ResolveRelativePath(filepath.Dir(master), rel.Target)
			if !reader.hasFile(target) {
				dangling = append(dangling, fmt.Sprintf("%s -> %s", master, target))
			} else {
				themeByMaster[master] = target
			}
		}
	}
	if distinct := distinctMasterThemes(reader, masters, themeByMaster); len(distinct) > 1 {
		checks = append(checks, ConformanceCheck{Category: "theme", Check: "Theme: all slide masters share one theme", Status: ConformanceStatusWarn,
			Detail: "the engine resolves colours and fonts from the primary master's theme for every layout; masters reference different themes: " + strings.Join(distinct, "; ")})
	}
	if len(dangling) > 0 {
		checks = append(checks, ConformanceCheck{Category: "theme", Check: "Theme: slide master theme relationship resolves", Status: ConformanceStatusFail,
			Detail: "dangling theme relationship: " + strings.Join(dangling, "; ")})
	}

	themeFiles, _ := reader.ListFiles("ppt/theme/theme*.xml")
	if len(themeFiles) == 0 {
		return append(checks, ConformanceCheck{Category: "theme", Check: "Theme: theme part present", Status: ConformanceStatusFail,
			Detail: "the package has no ppt/theme/theme*.xml"}), false
	}
	themeFile := primaryThemePath(readerParts{reader})
	if themeFile == "" {
		themeFile = fallbackThemePath(themeFiles)
	}
	data, err := reader.ReadFile(themeFile)
	var theme pptx.ThemeXML
	if err == nil {
		err = xml.Unmarshal(data, &theme)
	}
	if err != nil {
		return append(checks, ConformanceCheck{Category: "theme", Check: "Theme: theme part parses", Status: ConformanceStatusFail,
			Detail: fmt.Sprintf("%s: %v", themeFile, err)}), false
	}

	fonts := theme.ThemeElements.FontScheme
	for _, f := range []struct{ check, typeface string }{
		{"Theme: major font (titles) defined", fonts.MajorFont.Latin.Typeface},
		{"Theme: minor font (body) defined", fonts.MinorFont.Latin.Typeface},
	} {
		c := ConformanceCheck{Category: "theme", Check: f.check, Status: ConformanceStatusPass, Detail: f.typeface}
		if strings.TrimSpace(f.typeface) == "" {
			c.Status = ConformanceStatusFail
			c.Detail = fmt.Sprintf("%s has no a:fontScheme latin typeface", themeFile)
		}
		checks = append(checks, c)
	}

	var invalid []string
	for _, slot := range colorSlots {
		def := slot.getter(theme.ThemeElements.ColorScheme)
		raw := def.SRGBColor.Val
		if raw == "" {
			raw = def.SystemColor.LastClr
		}
		if raw != "" && !types.IsHex6(strings.TrimSpace(raw)) {
			invalid = append(invalid, fmt.Sprintf("%s=%q", slot.name, raw))
		}
	}
	c := ConformanceCheck{Category: "theme", Check: "Theme: scheme colors are 6-digit hex", Status: ConformanceStatusPass}
	if len(invalid) > 0 {
		c.Status = ConformanceStatusFail
		c.Detail = "invalid color value(s): " + strings.Join(invalid, ", ")
	}
	checks = append(checks, c)
	return checks, true
}

// surfaceTintRoles are the four roles TEMPLATE_SPEC requires in surface_tints.
var surfaceTintRoles = []string{"subtle", "paper", "elevated", "inverse"}

// validMetadataColor accepts an OOXML scheme color name or a 6-digit hex
// value (optionally '#'-prefixed), the two forms fills resolve.
func validMetadataColor(v string) bool {
	return pptx.IsSchemeColor(v) || types.IsHex6(strings.TrimPrefix(v, "#"))
}

// checkMetadataColors validates the embedded metadata's surface_tints and
// data_palette values, which are otherwise written verbatim into slide XML
// (go-slide-creator-csclk.36). Templates without metadata are not judged.
func checkMetadataColors(reader *Reader) []ConformanceCheck {
	md, err := ParseMetadata(reader)
	if err != nil || md == nil || (len(md.SurfaceTints) == 0 && len(md.DataPalette) == 0) {
		return nil
	}
	var invalid, missing []string
	for _, role := range surfaceTintRoles {
		v, ok := md.SurfaceTints[role]
		switch {
		case !ok && len(md.SurfaceTints) > 0:
			missing = append(missing, role)
		case ok && !validMetadataColor(v):
			invalid = append(invalid, fmt.Sprintf("surface_tints.%s=%q", role, v))
		}
	}
	// data_palette resolves only through the theme's scheme slots; any other
	// entry (hex included) is silently dropped from chart palettes.
	themeSlots := make(map[string]bool, len(colorSlots))
	for _, slot := range colorSlots {
		themeSlots[slot.name] = true
	}
	for i, v := range md.DataPalette {
		if !themeSlots[v] {
			invalid = append(invalid, fmt.Sprintf("data_palette[%d]=%q", i, v))
		}
	}
	valid := ConformanceCheck{Category: "metadata", Check: "Metadata: surface_tints and data_palette colors valid", Status: ConformanceStatusPass}
	if len(invalid) > 0 {
		valid.Status = ConformanceStatusFail
		valid.Detail = "surface_tints values must be scheme color names or 6-digit hex and data_palette entries theme slot names (dk1..accent6, hlink, folHlink): " +
			strings.Join(invalid, ", ")
	}
	checks := []ConformanceCheck{valid}
	if len(missing) > 0 {
		checks = append(checks, ConformanceCheck{Category: "metadata", Check: "Metadata: surface_tints defines all four roles", Status: ConformanceStatusWarn,
			Detail: "missing role(s): " + strings.Join(missing, ", ")})
	}
	return checks
}

// checkDataPaletteSeparation warns when the metadata's data_palette, resolved
// through the theme, has two neighbouring series colours closer than
// svggen.MinSeriesDeltaE: charts would draw them as near-identical series
// (three oranges, three greys), so generation swaps the palette for the tonal
// ladder of accent1 (go-slide-creator-q8ny1). Templates without a data_palette
// are not judged.
func checkDataPaletteSeparation(reader *Reader, theme types.ThemeInfo) []ConformanceCheck {
	md, err := ParseMetadata(reader)
	if err != nil {
		return nil
	}
	return dataPaletteSeparationChecks(md, theme)
}

// dataPaletteSeparationChecks is checkDataPaletteSeparation on parsed inputs.
func dataPaletteSeparationChecks(md *types.TemplateMetadata, theme types.ThemeInfo) []ConformanceCheck {
	palette := ResolveDataPalette(md, theme.Colors)
	if len(palette) < 2 {
		return nil
	}
	const checkName = "Metadata: data_palette neighbours distinguishable"
	if d := svggen.MinAdjacentSeriesDeltaE(palette); d < svggen.MinSeriesDeltaE {
		return []ConformanceCheck{{Category: "metadata", Check: checkName, Status: ConformanceStatusWarn,
			Detail: fmt.Sprintf("data_palette %s has neighbouring colours that differ by only %.0f (CIE76 delta E, minimum %.0f): charts fall back to the accent series palette (svggen AccentSeriesPalette: the theme accents, shaded and separated) (chart.palette_indistinguishable); reorder data_palette or pick slots that differ",
				strings.Join(md.DataPalette, ", "), d, svggen.MinSeriesDeltaE)}}
	}
	return nil
}

// checkTheme verifies theme requirements.
func checkTheme(theme types.ThemeInfo) []ConformanceCheck {
	var checks []ConformanceCheck

	requiredColors := []string{"dk1", "dk2", "lt1", "lt2",
		"accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
		"hlink", "folHlink"}

	colorMap := make(map[string]string, len(theme.Colors))
	for _, c := range theme.Colors {
		colorMap[c.Name] = c.RGB
	}

	var missingColors []string
	for _, name := range requiredColors {
		if _, ok := colorMap[name]; !ok {
			missingColors = append(missingColors, name)
		}
	}

	if len(missingColors) > 0 {
		checks = append(checks, ConformanceCheck{
			Category: "theme",
			Check:    "Theme: all 12 scheme colors defined",
			Status:   ConformanceStatusFail,
			Detail:   fmt.Sprintf("Missing: %s", strings.Join(missingColors, ", ")),
		})
	} else {
		checks = append(checks, ConformanceCheck{
			Category: "theme",
			Check:    "Theme: all 12 scheme colors defined",
			Status:   ConformanceStatusPass,
		})
	}

	// Fonts are checked on the raw theme XML by checkThemeSource: ParseTheme
	// defaults a missing or empty typeface to Calibri, so a check on the
	// parsed value could never fail (go-slide-creator-csclk.34).

	checks = append(checks, checkColorPolarity(colorMap)...)
	checks = append(checks, checkAccentVisibility(colorMap)...)

	return checks
}

// checkAccentVisibility warns when the first chart/data accent nearly
// disappears on the template's light canvas. It is a warning rather than a
// failure because accent1 can still be used intentionally on dark surfaces.
func checkAccentVisibility(colorMap map[string]string) []ConformanceCheck {
	const checkName = "Theme: accent1 visible on lt1 (contrast >= 2:1)"
	accentHex, accentOK := colorMap["accent1"]
	backgroundHex, backgroundOK := colorMap["lt1"]
	if !accentOK || !backgroundOK {
		return nil // missing scheme slots are reported by checkTheme
	}
	accent, accentErr := svggen.ParseColor(accentHex)
	background, backgroundErr := svggen.ParseColor(backgroundHex)
	if accentErr != nil || backgroundErr != nil {
		return nil
	}
	ratio := accent.ContrastWith(background)
	if ratio < 2 {
		return []ConformanceCheck{{
			Category: "theme", Check: checkName, Status: ConformanceStatusWarn,
			Detail: fmt.Sprintf("accent1 %s has only %.2f:1 contrast on lt1 %s; chart series and fills may be hard to see", accentHex, ratio, backgroundHex),
		}}
	}
	return []ConformanceCheck{{Category: "theme", Check: checkName, Status: ConformanceStatusPass}}
}

// checkColorPolarity verifies dark colors are dark and light colors are light.
func checkColorPolarity(colorMap map[string]string) []ConformanceCheck {
	var checks []ConformanceCheck

	for _, name := range []string{"dk1", "dk2"} {
		rgb, ok := colorMap[name]
		if !ok {
			continue
		}
		lum := hexLuminance(rgb)
		if lum > 0.5 {
			checks = append(checks, ConformanceCheck{
				Category: "theme",
				Check:    fmt.Sprintf("Theme: %s is dark (luminance < 50%%)", name),
				Status:   ConformanceStatusWarn,
				Detail:   fmt.Sprintf("%s has luminance %.0f%% — expected dark", rgb, lum*100),
			})
		} else {
			checks = append(checks, ConformanceCheck{
				Category: "theme",
				Check:    fmt.Sprintf("Theme: %s is dark (luminance < 50%%)", name),
				Status:   ConformanceStatusPass,
			})
		}
	}

	for _, name := range []string{"lt1", "lt2"} {
		rgb, ok := colorMap[name]
		if !ok {
			continue
		}
		lum := hexLuminance(rgb)
		if lum < 0.5 {
			checks = append(checks, ConformanceCheck{
				Category: "theme",
				Check:    fmt.Sprintf("Theme: %s is light (luminance > 50%%)", name),
				Status:   ConformanceStatusWarn,
				Detail:   fmt.Sprintf("%s has luminance %.0f%% — expected light", rgb, lum*100),
			})
		} else {
			checks = append(checks, ConformanceCheck{
				Category: "theme",
				Check:    fmt.Sprintf("Theme: %s is light (luminance > 50%%)", name),
				Status:   ConformanceStatusPass,
			})
		}
	}

	return checks
}

// hexLuminance computes relative luminance from a hex RGB string.
func hexLuminance(hex string) float64 {
	color, err := svggen.ParseColor(hex)
	if err != nil {
		return 0
	}
	return color.Luminance()
}

// distinctMasterThemes lists "master -> theme" for every master when their
// themes differ in colours or fonts (separate parts with identical values, as a
// duplicated master leaves behind, are one theme); nil when they agree.
func distinctMasterThemes(reader *Reader, masters []string, themeByMaster map[string]string) []string {
	var list []string
	var first *types.ThemeInfo
	differ := false
	for _, m := range masters {
		t, ok := themeByMaster[m]
		if !ok {
			continue
		}
		list = append(list, fmt.Sprintf("%s -> %s", m, t))
		data, err := reader.ReadFile(t)
		if err != nil {
			continue
		}
		info := parseThemeData(data)
		if first == nil {
			first = &info
		} else if !sameThemeValues(*first, info) {
			differ = true
		}
	}
	if !differ {
		return nil
	}
	return list
}

func sameThemeValues(a, b types.ThemeInfo) bool {
	if a.TitleFont != b.TitleFont || a.BodyFont != b.BodyFont || len(a.Colors) != len(b.Colors) {
		return false
	}
	for i := range a.Colors {
		if a.Colors[i] != b.Colors[i] {
			return false
		}
	}
	return true
}
