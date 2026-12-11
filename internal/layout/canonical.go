package layout

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// NOTE ON NAMING: the "canonical" in this file refers to user-facing canonical
// *layout names* (the JSON shorthands "title", "content", "section", …), not the
// canonical layout *taxonomy* in internal/template (types.CanonicalLayoutType).
// The mappings below stay tag-based on purpose: they depend on fine-grained
// structural tags (image-left, two-column variants, quote/statement, agenda,
// nameHints) that have no 1:1 equivalent in the coarse 7-type taxonomy, so they
// are intentionally NOT routed through types.CanonicalLayoutType. The heuristic
// scorer in heuristic.go is tag-based for the same reason. The one selection
// site with a clean 1:1 mapping — chrome page-number/footer skipping — does use
// the canonical taxonomy (see applyChromeSkip in cmd/json2pptx/json_mode.go).

// canonicalRule defines how a canonical layout name maps to template layouts via tags.
type canonicalRule struct {
	requireTags []string // At least one must match
	excludeTags []string // If any present, skip the candidate
	nameHint    string   // Prefer layouts whose name or ID contains this substring
}

// canonicalNames maps human-friendly layout names to tag-based resolution rules.
//
// Two distinct template roles share the word "blank" (see the "blank" /
// "blank-title" classifier tags in internal/template/classifier.go):
//   - "blank-canvas" targets the truly empty Blank layout (tag "blank", zero
//     content placeholders) — for slides whose entire content is a shape_grid or
//     pattern with no slide title.
//   - "blank-title" targets the Blank + Title layout (tag "blank-title", a title
//     placeholder and nothing else) — a title canvas used to host a shape_grid or
//     pattern below a slide title.
//
// "blank" is a LEGACY alias retained for backward compatibility. Historically it
// resolved to a title-bearing canvas (Blank + Title preferred via the "title"
// nameHint, falling back to the true Blank when no Blank + Title exists), and the
// bundled skeletons/skill examples still pass layout_id:"blank" for shape_grid
// slides that need a title. Its blank-title-preferred semantics are kept stable;
// author new decks with the unambiguous "blank-title" / "blank-canvas" IDs.
var canonicalNames = map[string]canonicalRule{
	"title":                  {requireTags: []string{"title-slide"}, excludeTags: []string{"blank-title", "closing"}},
	"content":                {requireTags: []string{"content"}, excludeTags: []string{"two-column", "section-header"}},
	"section":                {requireTags: []string{"section-header"}},
	"closing":                {requireTags: []string{"closing"}},
	"blank":                  {requireTags: []string{"blank-title", "blank"}, nameHint: "title"},
	"blank-title":            {requireTags: []string{"blank-title"}},
	"blank+title":            {requireTags: []string{"blank-title"}},
	"blank-canvas":           {requireTags: []string{"blank"}},
	"two-column":             {requireTags: []string{"two-column"}, nameHint: "50"},
	"two-column-wide-narrow": {requireTags: []string{"two-column"}, nameHint: "50"},
	"two-column-60-40":       {requireTags: []string{"two-column"}, nameHint: "50"},
	"two-column-40-60":       {requireTags: []string{"two-column"}, nameHint: "50"},
	"two-column-70-30":       {requireTags: []string{"two-column"}, nameHint: "50"},
	"two-column-30-70":       {requireTags: []string{"two-column"}, nameHint: "50"},
	"stacked-60-40":          {requireTags: []string{"two-column"}, nameHint: "50"},
	"stacked-40-60":          {requireTags: []string{"two-column"}, nameHint: "50"},
	"stacked":                {requireTags: []string{"two-column"}, nameHint: "50"},
	"two-column-narrow-wide": {requireTags: []string{"two-column"}, nameHint: "50"},
	"image-left":             {requireTags: []string{"image-left"}},
	"image-right":            {requireTags: []string{"image-right"}},
	"quote":                  {requireTags: []string{"quote", "statement"}},
	"agenda":                 {requireTags: []string{"agenda"}},
}

// IsCanonicalName reports whether a name is one of the canonical LAYOUT names
// (case-insensitive) — the template-independent ids layout_id accepts, resolved
// per template by tag. It exists so a field that is not layout_id can tell an
// author "that value belongs in layout_id" instead of only listing its own
// vocabulary (go-slide-creator-ejh5u).
func IsCanonicalName(name string) bool {
	_, ok := canonicalNames[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// DerivedColumnLeftPercent returns the left column's requested share for the
// two asymmetric canonical names. Zero means use the template's native split.
func DerivedColumnLeftPercent(name string) int {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "stacked":
		return 50
	case "stacked-60-40":
		return 60
	case "stacked-40-60":
		return 40
	case "two-column-60-40":
		return 60
	case "two-column-40-60":
		return 40
	case "two-column-70-30", "sidebar-right", "main-sidebar":
		return 70
	case "two-column-30-70", "sidebar-left", "sidebar-main":
		return 30
	case "two-column-wide-narrow":
		return 65
	case "two-column-narrow-wide":
		return 35
	default:
		return 0
	}
}

// CanonicalNames returns every canonical layout name, sorted.
func CanonicalNames() []string {
	out := make([]string, 0, len(canonicalNames))
	for name := range canonicalNames {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// ResolveCanonicalLayoutID resolves a layout name to a concrete layout ID using
// tag-based matching against the available template layouts.
//
// Resolution order:
//  1. Pass through concrete slideLayoutN IDs, then resolve metadata aliases.
//  2. Normalize portable aliases, then prefer native hosts by canonical tags.
//     Image-side roles may use a native two-column host.
//  3. Pass through explicit generated IDs, except agenda requires a real host.
//  4. Use a portable two-column alias fallback, or another alias whose target
//     ID actually exists in the template (including literal agenda).
//  5. Return the original name and false when no host resolves.
//
// The second return value indicates whether the name was successfully resolved.
func ResolveCanonicalLayoutID(name string, layouts []types.LayoutMetadata) (string, bool) {
	// Passthrough: slideLayoutN IDs are already concrete
	if strings.HasPrefix(name, "slideLayout") {
		return name, true
	}

	// A metadata alias (layout_hints.<layout>.aliases) addresses its layout.
	if id, ok := resolveHintAlias(name, layouts); ok {
		return id, true
	}

	normalized := strings.ToLower(strings.TrimSpace(name))
	aliasName := normalized
	switch normalized {
	case "sidebar-right", "main-sidebar":
		normalized = "two-column-70-30"
	case "sidebar-left", "sidebar-main":
		normalized = "two-column-30-70"
	case "2-col", "2col", "split":
		normalized = "two-column"
	case "contents", "outline", "toc":
		normalized = "agenda"
	}

	// Check canonical names first — prefer native template layouts over generated ones
	if rule, ok := canonicalNames[normalized]; ok {
		if id, found := findBestMatch(layouts, rule, normalized); found {
			return id, true
		}
	}

	if normalized == "image-left" || normalized == "image-right" {
		if id, ok := findBestMatch(layouts, canonicalNames["two-column"], "two-column"); ok {
			return id, true
		}
	}

	// Passthrough: generated layout IDs (content-2-50-50, grid-2x2, etc.)
	if IsGeneratedLayout(name) && normalized != "agenda" {
		return name, true
	}

	// three-column / four-column / five-column resolve to a native N-pane layout.
	if id, ok := NativeColumnLayout(aliasName, layouts); ok {
		return id, true
	}

	// Fall back to layout aliases (2-col → content-2-50-50, etc.)
	if alias, ok := LayoutAliases[aliasName]; ok {
		// Portable two-column aliases retain their generated fallback when no
		// native host exists; unsupported multi-column aliases need a real host.
		if strings.HasPrefix(alias, "content-2-") {
			return alias, true
		}
		for _, candidate := range layouts {
			if candidate.ID == alias {
				return alias, true
			}
		}
		return name, false
	}

	// Last: the layout's display name (<p:cSld name>), when it is unique.
	if id, candidates := ResolveLayoutDisplayName(name, layouts); id != "" && len(candidates) == 0 {
		return id, true
	}

	return name, false
}

// normalizeLayoutName folds case and collapses runs of whitespace (real
// templates ship names with trailing spaces such as "Four Content Matrix ").
func normalizeLayoutName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// ResolveLayoutDisplayName matches name against layout display names, ignoring
// case and surrounding or repeated whitespace. A unique match returns its ID
// with no candidates. A name shared by several layouts (multi-master templates
// repeat most names) returns an empty ID and the sorted candidate IDs, so the
// caller can report the ambiguity; no match returns empty values.
func ResolveLayoutDisplayName(name string, layouts []types.LayoutMetadata) (string, []string) {
	want := normalizeLayoutName(name)
	if want == "" {
		return "", nil
	}
	var ids []string
	for _, l := range layouts {
		if normalizeLayoutName(l.Name) == want {
			ids = append(ids, l.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", nil
	case 1:
		return ids[0], nil
	}
	sortLayoutIDs(ids)
	return "", ids
}

// FormatLayoutNames renders "Name (id)" pairs ordered by layout number so an
// unknown layout_id message shows authors the display names they can use.
func FormatLayoutNames(layouts []types.LayoutMetadata) string {
	sorted := append([]types.LayoutMetadata(nil), layouts...)
	sort.SliceStable(sorted, func(i, j int) bool { return layoutNumberLess(sorted[i].ID, sorted[j].ID) })
	parts := make([]string, 0, len(sorted))
	for _, l := range sorted {
		parts = append(parts, strings.TrimSpace(l.Name)+" ("+l.ID+")")
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// layoutNumber returns N of a slideLayoutN ID, or -1 for any other ID.
func layoutNumber(id string) int {
	rest, ok := strings.CutPrefix(id, "slideLayout")
	if !ok {
		return -1
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return -1
	}
	return n
}

// layoutNumberLess orders slideLayoutN numerically (slideLayout2 before
// slideLayout10) and every other ID after them, by string.
func layoutNumberLess(a, b string) bool {
	na, nb := layoutNumber(a), layoutNumber(b)
	switch {
	case na >= 0 && nb >= 0:
		return na < nb
	case na >= 0:
		return true
	case nb >= 0:
		return false
	}
	return a < b
}

func sortLayoutIDs(ids []string) {
	sort.SliceStable(ids, func(i, j int) bool { return layoutNumberLess(ids[i], ids[j]) })
}

// ResolveAllCanonicalLayouts resolves every canonical layout name against the
// given template layouts and returns a map of canonical name → concrete layout ID.
// Only names that successfully resolve are included in the result.
func ResolveAllCanonicalLayouts(layouts []types.LayoutMetadata) map[string]string {
	result := make(map[string]string, len(canonicalNames))
	for name := range canonicalNames {
		if id, found := ResolveCanonicalLayoutID(name, layouts); found {
			for _, candidate := range layouts {
				if candidate.ID == id {
					result[name] = id
					break
				}
			}
		}
	}
	return result
}

// resolveHintAlias returns the layout whose metadata declares name as an alias
// (case and surrounding whitespace ignored). Metadata validation rejects
// duplicate aliases; the lowest layout number wins if one slips through.
func resolveHintAlias(name string, layouts []types.LayoutMetadata) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return "", false
	}
	best := ""
	for _, l := range layouts {
		if l.Hint == nil {
			continue
		}
		for _, alias := range l.Hint.Aliases {
			if strings.ToLower(strings.TrimSpace(alias)) == want && (best == "" || layoutNumberLess(l.ID, best)) {
				best = l.ID
			}
		}
	}
	return best, best != ""
}

// matchesMetadataRole reports whether the layout's own metadata names the
// canonical role: a preferred_for entry or its kind equals the canonical name.
func matchesMetadataRole(l types.LayoutMetadata, canonical string) bool {
	if l.Hint == nil || canonical == "" {
		return false
	}
	if strings.EqualFold(l.Hint.Kind, canonical) {
		return true
	}
	for _, p := range l.Hint.PreferredFor {
		if strings.EqualFold(p, canonical) {
			return true
		}
	}
	return false
}

// findBestMatch searches layouts for the best match for a canonical rule.
// canonical is the (normalized) layout name being resolved, which template
// metadata can claim through preferred_for / kind.
func findBestMatch(layouts []types.LayoutMetadata, rule canonicalRule, canonical string) (string, bool) {
	var candidates []types.LayoutMetadata

	for _, l := range layouts {
		// Deprecated, explicit-only and never layouts are addressed by name,
		// not chosen for a canonical id (go-slide-creator-dm4g5).
		if matchesTags(l.Tags, rule.requireTags, rule.excludeTags) && l.AutoSelectable() {
			candidates = append(candidates, l)
		}
	}

	if len(candidates) == 0 {
		return "", false
	}

	// Rank deterministically, independent of archive (zip) order: a layout whose
	// metadata names the role first, a base layout before a declared variant, a
	// name hint match next, then the fewest content slots for the role (plain One
	// Content beats Content Photo 3), then the lowest layout number. Layouts
	// without a number (generated ones) keep their input order after numbered
	// ones.
	hint := strings.ToLower(rule.nameHint)
	best := candidates[0]
	bestKey := candidateRank(best, hint, canonical)
	for _, c := range candidates[1:] {
		if key := candidateRank(c, hint, canonical); key.less(bestKey) {
			best, bestKey = c, key
		}
	}
	return best.ID, true
}

// rankKey orders findBestMatch candidates; lower is better.
type rankKey struct {
	noMeta  int // 0 when the layout's metadata names the role
	variant int // 1 for a layout declared a variant of another
	noHint  int // 0 when the name hint matches
	slots   int // content slots beyond the title and chrome
	number  int // slideLayoutN, or a large value for unnumbered IDs
}

func (a rankKey) less(b rankKey) bool {
	if a.noMeta != b.noMeta {
		return a.noMeta < b.noMeta
	}
	if a.variant != b.variant {
		return a.variant < b.variant
	}
	if a.noHint != b.noHint {
		return a.noHint < b.noHint
	}
	if a.slots != b.slots {
		return a.slots < b.slots
	}
	return a.number < b.number
}

// candidateRank scores one candidate. The hint matches display names and
// generated IDs (content-2-50-50) only: a bare slideLayout50 file stem says
// nothing about a 50/50 split (go-slide-creator-v5055).
func candidateRank(c types.LayoutMetadata, hint, canonical string) rankKey {
	key := rankKey{noMeta: 1, noHint: 1, number: layoutNumber(c.ID)}
	if matchesMetadataRole(c, canonical) {
		key.noMeta = 0
	}
	if c.IsVariant() {
		key.variant = 1
	}
	if key.number < 0 {
		key.number = 1 << 30
	}
	if hint != "" {
		if strings.Contains(strings.ToLower(c.Name), hint) ||
			(!strings.HasPrefix(c.ID, "slideLayout") && strings.Contains(strings.ToLower(c.ID), hint)) {
			key.noHint = 0
		}
	}
	for _, ph := range c.Placeholders {
		switch ph.Type {
		case types.PlaceholderTitle, types.PlaceholderOther:
		default:
			key.slots++
		}
	}
	return key
}

// matchesTags checks if a layout's tags satisfy the require/exclude constraints.
func matchesTags(layoutTags, requireTags, excludeTags []string) bool {
	// Must have at least one required tag
	hasRequired := false
	for _, req := range requireTags {
		for _, lt := range layoutTags {
			if lt == req {
				hasRequired = true
				break
			}
		}
		if hasRequired {
			break
		}
	}
	if !hasRequired {
		return false
	}

	// Must not have any excluded tags
	for _, ex := range excludeTags {
		for _, lt := range layoutTags {
			if lt == ex {
				return false
			}
		}
	}

	return true
}

// UnsupportedNativeAliasHint explains how to author missing multi-pane roles.
func UnsupportedNativeAliasHint(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "three-column", "3-col", "3col", "four-column", "4-col", "4col", "five-column", "5-col", "5col":
		return "use regions columns for two or three panes, regions quad for four panes, or stylish-panels / comparison-2col for structured comparisons"
	}
	return ""
}

// IsStackedName identifies vertical native body splits before layout resolution.
func IsStackedName(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "stacked") && IsCanonicalName(name)
}

// ImageColumnFallback reports the side for a portable image+text native split.
func ImageColumnFallback(name string, layouts []types.LayoutMetadata) string {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized != "image-left" && normalized != "image-right" {
		return ""
	}
	if _, native := findBestMatch(layouts, canonicalNames[normalized], normalized); native {
		return ""
	}
	return strings.TrimPrefix(normalized, "image-")
}
