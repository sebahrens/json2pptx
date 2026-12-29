package layout

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layoutvocab"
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
//     placeholder and nothing else) — a title canvas hosting a shape_grid or
//     pattern below a slide title.
//
// "blank" is a legacy alias that resolves to a title-bearing canvas (Blank +
// Title preferred via the "title" nameHint, the true Blank when no Blank + Title
// exists); the bundled skeletons and skill examples pass layout_id:"blank" for
// shape_grid slides that need a title. Author new decks with the unambiguous
// "blank-title" / "blank-canvas" IDs.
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

// IsCoverName reports a layout name that declares a cover slide ("Title Slide",
// "Cover", "Titelfolie", "Page de garde", ...) in the shared layout vocabulary
// (internal/layoutvocab): English, German, French, Italian and Spanish words
// plus the deployment's extensions.
func IsCoverName(name string) bool {
	return layoutvocab.Match(layoutvocab.RoleCover, name)
}

// isCoverLayoutName is IsCoverName with the layout's own template vocabulary.
func isCoverLayoutName(l *types.LayoutMetadata) bool {
	return layoutvocab.For(l.TemplatePath).Match(layoutvocab.RoleCover, l.Name)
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
	return resolveCanonicalLayoutID(name, layouts, true)
}

// ResolveCanonicalLayoutIDStrict is ResolveCanonicalLayoutID without the
// nearest-usable-layout fallback for title and blank-title: it resolves only a
// layout the template tags for the role, which is what template conformance
// holds a template to.
func ResolveCanonicalLayoutIDStrict(name string, layouts []types.LayoutMetadata) (string, bool) {
	return resolveCanonicalLayoutID(name, layouts, false)
}

func resolveCanonicalLayoutID(name string, layouts []types.LayoutMetadata, fallback bool) (string, bool) {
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
	normalized = canonicalRoleSynonym(normalized)

	// Check canonical names first — prefer native template layouts over generated ones
	if rule, ok := canonicalNames[normalized]; ok {
		if id, found := findBestMatch(layouts, rule, normalized); found {
			return id, true
		}
	}

	if fallback {
		if id, ok := fallbackRoleLayout(normalized, layouts); ok {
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

	if id, ok, matched := resolveLayoutAlias(aliasName, layouts); matched {
		if ok {
			return id, true
		}
		return name, false
	}

	// Last: the layout's display name (<p:cSld name>), when it is unique.
	if id, candidates := ResolveLayoutDisplayName(name, layouts); id != "" && len(candidates) == 0 {
		// A layout merely NAMED like a role that needs a heading box is not that
		// role when it has none (go-slide-creator-lt3vw).
		if l := findLayoutByID(layouts, id); !(needsHeadingSlot(normalized) && l != nil && !HasHeadingSlot(*l, normalized == "closing")) {
			return id, true
		}
	}

	return name, false
}

// canonicalRoleSynonym folds the sidebar, 2-col and contents spellings onto the
// canonical role name they mean; any other name is returned unchanged.
func canonicalRoleSynonym(normalized string) string {
	switch normalized {
	case "sidebar-right", "main-sidebar":
		return "two-column-70-30"
	case "sidebar-left", "sidebar-main":
		return "two-column-30-70"
	case "2-col", "2col", "split":
		return "two-column"
	case "contents", "outline", "toc":
		return "agenda"
	}
	return normalized
}

// resolveLayoutAlias resolves a LayoutAliases entry (2-col -> content-2-50-50,
// etc.). matched reports whether aliasName is an alias at all; ok whether it
// resolved to a usable layout.
func resolveLayoutAlias(aliasName string, layouts []types.LayoutMetadata) (id string, ok, matched bool) {
	alias, found := LayoutAliases[aliasName]
	if !found {
		return "", false, false
	}
	// Portable two-column aliases retain their generated fallback when no
	// native host exists; unsupported multi-column aliases need a real host.
	if strings.HasPrefix(alias, "content-2-") {
		return alias, true, true
	}
	for _, candidate := range layouts {
		if candidate.ID == alias {
			return alias, true, true
		}
	}
	return "", false, true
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
	return resolveAllCanonicalLayouts(layouts, true)
}

// ResolveAllCanonicalLayoutsStrict is ResolveAllCanonicalLayouts without the
// title / blank-title fallback (see ResolveCanonicalLayoutIDStrict).
func ResolveAllCanonicalLayoutsStrict(layouts []types.LayoutMetadata) map[string]string {
	return resolveAllCanonicalLayouts(layouts, false)
}

func resolveAllCanonicalLayouts(layouts []types.LayoutMetadata, fallback bool) map[string]string {
	result := make(map[string]string, len(canonicalNames))
	for name := range canonicalNames {
		if id, found := resolveCanonicalLayoutID(name, layouts, fallback); found {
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

	if needsTextSlot(canonical) {
		candidates = textCapable(candidates)
	}
	if needsHeadingSlot(canonical) {
		candidates = headingCapable(candidates, canonical == "closing")
	}
	if len(candidates) == 0 {
		return "", false
	}
	if isDrawnContentBase(canonical) {
		candidates = preferDeckTitleStyle(preferRoomyCanvas(preferPlainCanvas(candidates)), layouts)
	}
	candidates = preferPrimaryMaster(candidates, layouts)
	if slices.Contains(rule.requireTags, "two-column") {
		candidates = preferTextColumnHosts(candidates)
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

// roomyCanvasPct is the share of the largest candidate's content area a
// drawn-content base must keep: a Title Only beside broad artwork (a
// LibreOffice "Table of Content") has a column too narrow for an exhibit.
const roomyCanvasPct = 70

// preferRoomyCanvas drops the candidates whose content frame is much smaller
// than the roomiest one's (go-slide-creator-wuls3). Only canvases with a title
// are compared with each other: a bare Blank always has more room, and must not
// push out the Blank + Title the slide's title needs.
func preferRoomyCanvas(candidates []types.LayoutMetadata) []types.LayoutMetadata {
	hasTitle := func(l *types.LayoutMetadata) bool {
		return slices.ContainsFunc(l.Placeholders, func(p types.PlaceholderInfo) bool {
			return p.Type == types.PlaceholderTitle
		})
	}
	var best int64
	titled := slices.ContainsFunc(candidates, func(l types.LayoutMetadata) bool { return hasTitle(&l) })
	for i := range candidates {
		if hasTitle(&candidates[i]) == titled {
			best = max(best, candidates[i].ContentAreaPt2)
		}
	}
	var roomy []types.LayoutMetadata
	for _, c := range candidates {
		if hasTitle(&c) != titled || RoomyCanvas(&c, best) {
			roomy = append(roomy, c)
		}
	}
	return roomy
}

// RoomyCanvas reports a layout whose content frame keeps roomyCanvasPct of
// best (the roomiest candidate's ContentAreaPt2). An unknown frame (0, a
// synthesized layout) passes.
func RoomyCanvas(l *types.LayoutMetadata, best int64) bool {
	return l.ContentAreaPt2 == 0 || l.ContentAreaPt2*100 >= best*roomyCanvasPct
}

// preferTextColumnHosts keeps the candidates that are plain pairs of text
// columns: an agenda, a stat, team or image grid carries the two-column tag
// from its geometry alone. When none qualifies every candidate stays, so a
// template with only such layouts still resolves (go-slide-creator-mbyvl).
func preferTextColumnHosts(candidates []types.LayoutMetadata) []types.LayoutMetadata {
	var hosts []types.LayoutMetadata
	for _, c := range candidates {
		if isPlainTextColumnHost(c) {
			hosts = append(hosts, c)
		}
	}
	if len(hosts) == 0 {
		return candidates
	}
	return hosts
}

// preferPrimaryMaster keeps a deck on one master: when the candidates span
// several slide masters and the template's primary master hosts a candidate,
// only that master's candidates remain, so title, section and content slides do
// not alternate between differently styled masters (go-slide-creator-ff73t).
// Template analysis leaves MasterPath empty on the primary master's layouts;
// when every layout names its master, the lowest-numbered one is primary.
func preferPrimaryMaster(candidates, all []types.LayoutMetadata) []types.LayoutMetadata {
	onMaster := PrimaryMasterTest(all)
	var onPrimary []types.LayoutMetadata
	for _, c := range candidates {
		if onMaster(c) {
			onPrimary = append(onPrimary, c)
		}
	}
	if len(onPrimary) == 0 {
		return candidates
	}
	return onPrimary
}

// PrimaryMasterTest returns a predicate for layouts on the template's primary
// master; it is always true when the layouts do not span several masters.
func PrimaryMasterTest(all []types.LayoutMetadata) func(types.LayoutMetadata) bool {
	return types.DeckPrimaryTest(all)
}

// isDrawnContentBase reports the canonical roles whose layout hosts content
// the engine draws (a pattern, table or diagram) on an otherwise empty page.
func isDrawnContentBase(canonical string) bool {
	switch canonical {
	case "blank-title", "blank+title", "blank":
		return true
	}
	return false
}

// preferPlainCanvas keeps the candidates with the plainest canvas
// (types.LayoutMetadata.CanvasUnfitness): a Blank + Title that carries a
// designer's sample charts, a photograph or large artwork shows it through the
// exhibit drawn on it, so a plain one goes first even on another master. When
// every candidate is equally busy all stay.
func preferPlainCanvas(candidates []types.LayoutMetadata) []types.LayoutMetadata {
	best := types.CanvasUnfit + 1
	for i := range candidates {
		best = min(best, candidates[i].CanvasUnfitness())
	}
	var plain []types.LayoutMetadata
	for _, c := range candidates {
		if c.CanvasUnfitness() == best {
			plain = append(plain, c)
		}
	}
	return plain
}

// Slide size the title-edge reading assumes: layouts carry no slide size, and
// the classification only compares proportions.
const (
	titleEdgeSlideWidth  int64 = 12192000
	titleEdgeSlideHeight int64 = 6858000
)

// TitleAcrossTop reports whether l's title is a band across the top of the
// slide, or l has no title: not a side rail (a tall, narrow box, or one a body
// column lies beside) and not a bottom band. It mirrors template.ClassifyTitle
// and LayoutTitleEdge, which this package cannot import; a test in package
// template holds the two together.
func TitleAcrossTop(l types.LayoutMetadata) bool {
	for _, ph := range l.Placeholders {
		if ph.Type != types.PlaceholderTitle || ph.Bounds.Height <= 0 || ph.Bounds.Width <= 0 {
			continue
		}
		b := ph.Bounds
		switch {
		case b.Height*2 >= titleEdgeSlideHeight && b.Width*100 <= titleEdgeSlideWidth*60:
			return false
		case b.Y >= titleEdgeSlideHeight/2:
			return false
		}
		return l.TitleBeside == 0
	}
	return true
}

// titleStyle is a layout's title look: the colour and typeface its title
// placeholder resolves to.
func titleStyle(l types.LayoutMetadata) string {
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Y >= 0 {
			return strings.ToLower(ph.FontColor + "|" + ph.FontFamily)
		}
	}
	return ""
}

// preferDeckTitleStyle keeps, among equally plain candidates, those whose title
// looks like the titles of the template's content layouts (the majority style
// there): a Blank + Title in another colour or face than the One Content slides
// beside it makes the deck's titles jump between slides. When no candidate
// matches, or the content layouts name no style, all stay.
func preferDeckTitleStyle(candidates, all []types.LayoutMetadata) []types.LayoutMetadata {
	if len(candidates) < 2 {
		return candidates
	}
	votes := make(map[string]int)
	for _, l := range all {
		if style := titleStyle(l); style != "" && style != "|" && slices.Contains(l.Tags, "content") {
			votes[style]++
		}
	}
	best, bestVotes := "", 0
	for style, n := range votes {
		if n > bestVotes || (n == bestVotes && style < best) {
			best, bestVotes = style, n
		}
	}
	if bestVotes == 0 {
		return candidates
	}
	var same []types.LayoutMetadata
	for _, c := range candidates {
		if titleStyle(c) == best {
			same = append(same, c)
		}
	}
	if len(same) == 0 {
		return candidates
	}
	return same
}

// needsTextSlot reports the roles that hold the author's heading, so a layout
// with no title, body or subtitle slot (a logo-only closing art layout) cannot
// serve them (go-slide-creator-uwqwp).
func needsTextSlot(canonical string) bool {
	switch canonical {
	case "title", "section", "closing":
		return true
	}
	return false
}

// fallbackRoleLayout is the nearest usable layout for the roles every deck
// needs when the template has none tagged for them: the cover (or a section
// divider, or any title-bearing layout) for "title", and a title-only or any
// title-bearing layout for "blank-title". It never returns a layout without a
// visible title placeholder, so a template whose layouts carry none (wmich)
// still reports the role unavailable (go-slide-creator-8pc3c).
func fallbackRoleLayout(canonical string, layouts []types.LayoutMetadata) (string, bool) {
	var tierOf func(l types.LayoutMetadata) int
	switch canonical {
	case "title":
		tierOf = func(l types.LayoutMetadata) int {
			switch {
			case isCoverLayoutName(&l):
				return 0
			case slices.Contains(l.Tags, "section-header"):
				return 1
			case slices.Contains(l.Tags, "title-only") || slices.Contains(l.Tags, "blank-title"):
				return 2
			}
			return 3
		}
	case "blank-title", "blank+title", "blank":
		tierOf = func(l types.LayoutMetadata) int {
			if slices.Contains(l.Tags, "title-only") {
				return 0
			}
			return 1
		}
	default:
		return "", false
	}
	bestTier, bestSlots, bestNum, best := 0, 0, 0, ""
	for _, l := range layouts {
		if !l.AutoSelectable() || !hasVisibleTitle(l) || slices.Contains(l.Tags, "closing") {
			continue
		}
		tier, slots, num := tierOf(l), 0, layoutNumber(l.ID)
		if num < 0 {
			num = 1 << 30
		}
		for _, ph := range l.Placeholders {
			switch ph.Type {
			case types.PlaceholderTitle, types.PlaceholderOther:
			default:
				slots++
			}
		}
		if best == "" || tier < bestTier || (tier == bestTier && (slots < bestSlots || (slots == bestSlots && num < bestNum))) {
			best, bestTier, bestSlots, bestNum = l.ID, tier, slots, num
		}
	}
	return best, best != ""
}

// hasVisibleTitle reports a layout with a title placeholder on the slide.
func hasVisibleTitle(l types.LayoutMetadata) bool {
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Y >= 0 {
			return true
		}
	}
	return false
}

// needsHeadingSlot reports the roles whose slide title must land in a box that
// can hold a heading: the divider and the closing page (go-slide-creator-lt3vw).
func needsHeadingSlot(canonical string) bool {
	return canonical == "section" || canonical == "closing"
}

// numberFrameMaxChars is the largest capacity of a section-number frame: a
// decorative ordinal ("01") at 100-200pt holds a couple of characters, while a
// large divider heading in a body box holds a line.
const numberFrameMaxChars = 6

// HasHeadingSlot reports whether a layout can carry the title of the role: a
// divider or closing page takes a title or body slot (a section-header layout
// may carry its title in the body, go-slide-creator-w0irx), a divider also a
// subtitle (the closing's title is addressed to a title or body slot, so a
// subtitle-only closing fails to generate), unless the slot is only the
// section-number frame, where the title would be written over the "01"
// ordinal (go-slide-creator-lt3vw). A layout with no placeholder data is not
// judged.
func HasHeadingSlot(l types.LayoutMetadata, closing bool) bool {
	if len(l.Placeholders) == 0 {
		return !slices.Contains(l.Tags, "blank")
	}
	for _, ph := range l.Placeholders {
		if types.IsDisclosurePlaceholder(ph) {
			continue
		}
		switch ph.Type {
		case types.PlaceholderTitle:
			return true
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderSubtitle:
			numberFrame := ph.Role == types.PlaceholderRoleSectionNumber && ph.MaxChars <= numberFrameMaxChars
			if !numberFrame && !(closing && ph.Type == types.PlaceholderSubtitle) {
				return true
			}
		}
	}
	return false
}

func findLayoutByID(layouts []types.LayoutMetadata, id string) *types.LayoutMetadata {
	for i := range layouts {
		if layouts[i].ID == id {
			return &layouts[i]
		}
	}
	return nil
}

func headingCapable(candidates []types.LayoutMetadata, closing bool) []types.LayoutMetadata {
	var out []types.LayoutMetadata
	for _, c := range candidates {
		if HasHeadingSlot(c, closing) {
			out = append(out, c)
		}
	}
	return out
}

// textCapable keeps the candidates with a title, body, content or subtitle slot.
func textCapable(candidates []types.LayoutMetadata) []types.LayoutMetadata {
	var out []types.LayoutMetadata
	for _, c := range candidates {
		if len(c.Placeholders) == 0 && !slices.Contains(c.Tags, "blank") {
			out = append(out, c) // no placeholder data to judge by
			continue
		}
		for _, ph := range c.Placeholders {
			switch ph.Type {
			case types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderSubtitle:
				if !types.IsDisclosurePlaceholder(ph) {
					out = append(out, c)
				}
			default:
				continue
			}
			break
		}
	}
	return out
}

// rankKey orders findBestMatch candidates; lower is better.
type rankKey struct {
	noMeta  int // 0 when the layout's metadata names the role
	variant int // 1 for a layout declared a variant of another
	noHint  int // 0 when the name hint matches
	divider int // 1 for a section divider ranked for the title role
	// titleBelow is 1 when a body-like slot starts above the title (a
	// title-at-bottom variant): a title above its body goes first
	// (go-slide-creator-mbyvl).
	titleBelow int
	slots      int // content slots beyond the title and chrome
	number     int // slideLayoutN, or a large value for unnumbered IDs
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
	if a.divider != b.divider {
		return a.divider < b.divider
	}
	if a.titleBelow != b.titleBelow {
		return a.titleBelow < b.titleBelow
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
	if c.BusyBackground && canonical != "title" && canonical != "section" && canonical != "closing" {
		// Artwork spread over the page leaves a content slide nowhere clear
		// to sit: a plainer layout of the same role goes first
		// (go-slide-creator-vp9ll).
		key.variant = 1
	}
	if key.number < 0 {
		key.number = 1 << 30
	}
	if canonical == "title" && isCoverLayoutName(&c) {
		// A layout that names itself the cover beats a title-only art layout.
		key.noHint = 0
	}
	if canonical == "title" && slices.Contains(c.Tags, "section-header") {
		// A divider has the fewest slots but no subtitle: a title layout
		// that carries one is the cover (go-slide-creator-sa1q0).
		key.divider = 1
	}
	if hint != "" {
		if strings.Contains(strings.ToLower(c.Name), hint) ||
			(!strings.HasPrefix(c.ID, "slideLayout") && strings.Contains(strings.ToLower(c.ID), hint)) {
			key.noHint = 0
		}
	}
	if canonical != "title" && canonical != "section" && canonical != "closing" && !TitleAboveBody(c) {
		key.titleBelow = 1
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

// TitleAboveBody reports whether no body-like placeholder starts above the
// layout's title; a layout without a title or a body counts as true. A
// title-at-bottom variant fails it.
func TitleAboveBody(l types.LayoutMetadata) bool {
	titleY, haveTitle := int64(0), false
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Height > 0 {
			titleY, haveTitle = ph.Bounds.Y, true
			break
		}
	}
	if !haveTitle {
		return true
	}
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent:
			if ph.Bounds.Height > 0 && ph.Bounds.Y < titleY {
				return false
			}
		}
	}
	return true
}

// ResolveCanonicalLayout resolves a canonical layout name against the
// template's layouts the way generation does, without the nearest-usable
// fallback, and says why the layout was chosen. Template conformance and
// generation share it, so template-check names the layout a deck binds
// (go-slide-creator-mbyvl).
func ResolveCanonicalLayout(layouts []types.LayoutMetadata, name string) (*types.LayoutMetadata, string) {
	id, ok := ResolveCanonicalLayoutIDStrict(name, layouts)
	if !ok {
		return nil, ""
	}
	l := findLayoutByID(layouts, id)
	if l == nil {
		return nil, ""
	}
	reason := "tag rule for " + strings.ToLower(strings.TrimSpace(name))
	switch {
	case matchesMetadataRole(*l, strings.ToLower(strings.TrimSpace(name))):
		reason = "layout metadata names the role"
	case !strings.HasPrefix(name, "slideLayout") && strings.EqualFold(strings.TrimSpace(name), l.Name):
		reason = "display name"
	}
	return l, reason + "; title above body, fewest content slots, lowest layout number"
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
