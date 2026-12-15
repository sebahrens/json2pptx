package generator

import (
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/textdist"
)

// placeholderResolver provides flexible placeholder lookup by canonical name or
// OOXML placeholder index. It supports:
//   - Name-based lookup: "body", "body_2", "title"
//   - Index-based lookup: "idx:1", "idx:10" (targets OOXML ph idx attribute)
//   - Positional matching: when multiple shapes share a name, successive lookups
//     for the same name return shapes in visual order (left-to-right, top-to-bottom)
type placeholderResolver struct {
	byName   map[string][]int // shape name → list of shape indices (in order)
	byIdx    map[int]int      // OOXML placeholder idx → shape index
	nameUsed map[string]int   // tracks positional consumption for duplicate names
	warnings []string
	shapes   []shapeXML
	roleMap  map[int]PlaceholderSemanticRole // lazily-built semantic role map (see below)
	layoutID string                          // layout name for context-sensitive resolution
}

// newPlaceholderResolver builds a resolver from the slide's shape tree.
// An optional layoutID can be passed for context-sensitive resolution (e.g., section_number alias).
func newPlaceholderResolver(shapes []shapeXML, layoutID ...string) *placeholderResolver {
	r := &placeholderResolver{
		byName:   make(map[string][]int),
		byIdx:    make(map[int]int),
		nameUsed: make(map[string]int),
		shapes:   shapes,
	}
	if len(layoutID) > 0 {
		r.layoutID = layoutID[0]
	}

	for i, shape := range shapes {
		name := shape.NonVisualProperties.ConnectionNonVisual.Name
		if name != "" {
			r.byName[name] = append(r.byName[name], i)
		}

		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph != nil && ph.Index != nil {
			r.byIdx[*ph.Index] = i
		}
	}

	// Warn about duplicate names (should not happen after normalization,
	// but provides a safety net for non-normalized templates).
	for name, indices := range r.byName {
		if len(indices) > 1 {
			r.warnings = append(r.warnings,
				fmt.Sprintf("ambiguous placeholder name %q matches %d shapes; use idx:N syntax to disambiguate", name, len(indices)))
		}
	}

	return r
}

// Resolve looks up a shape index by placeholder ID.
// Supports "idx:N" syntax for OOXML placeholder index targeting and
// name-based lookup with positional ordering for duplicate names.
func (r *placeholderResolver) Resolve(placeholderID string) (int, bool) {
	// Check for idx:N syntax (e.g., "idx:1", "idx:10")
	if strings.HasPrefix(placeholderID, "idx:") {
		if idx, err := strconv.Atoi(placeholderID[4:]); err == nil {
			if shapeIdx, ok := r.byIdx[idx]; ok {
				return shapeIdx, true
			}
		}
		return 0, false
	}

	// Name-based lookup
	indices, ok := r.byName[placeholderID]
	if !ok || len(indices) == 0 {
		return 0, false
	}

	// Single match — simple case
	if len(indices) == 1 {
		return indices[0], true
	}

	// Multiple matches — assign positionally (first caller gets first shape, etc.)
	usedCount := r.nameUsed[placeholderID]
	if usedCount < len(indices) {
		r.nameUsed[placeholderID]++
		return indices[usedCount], true
	}

	// All positions consumed — return last
	return indices[len(indices)-1], true
}

// Keys returns the registered placeholder names for error messages: the slots
// a slide can fill. Footer, slide-number and date placeholders are chrome the
// deck footer owns, so they are not offered (go-slide-creator-seerq).
func (r *placeholderResolver) Keys() []string {
	keys := make([]string, 0, len(r.byName))
	for k, indices := range r.byName {
		if !r.allChrome(indices) {
			keys = append(keys, k)
		}
	}
	return keys
}

// allChrome reports whether every shape at indices is a footer, slide-number or
// date placeholder.
func (r *placeholderResolver) allChrome(indices []int) bool {
	for _, i := range indices {
		ph := r.shapes[i].NonVisualProperties.NvPr.Placeholder
		if ph == nil || !footerPlaceholderTypes[ph.Type] {
			return false
		}
	}
	return len(indices) > 0
}

// buildPlaceholderMap creates a lookup map from canonical shape names to indices.
// After normalization, each placeholder has a unique canonical name
// (e.g., "title", "body", "body_2", "image"), so only name-based lookup is needed.
func buildPlaceholderMap(shapes []shapeXML) map[string]int {
	m := make(map[string]int, len(shapes))
	for i, shape := range shapes {
		if name := shape.NonVisualProperties.ConnectionNonVisual.Name; name != "" {
			m[name] = i
		}
	}
	return m
}

// ResolutionTier indicates which level of the resolver matched.
type ResolutionTier int

const (
	// TierExact is a direct match by canonical name or idx:N syntax.
	TierExact ResolutionTier = iota + 1
	// TierSemantic matched via structural role classification.
	TierSemantic
	// TierFuzzy matched via Levenshtein distance on normalized names.
	TierFuzzy
	// TierPositional matched via slot/positional ordering.
	TierPositional
	// TierTopmost matched by picking the topmost placeholder (smallest Y offset).
	// Used as a last resort for "title" content when no title-type placeholder exists.
	TierTopmost
)

// String returns a human-readable tier name.
func (t ResolutionTier) String() string {
	switch t {
	case TierExact:
		return "exact"
	case TierSemantic:
		return "semantic"
	case TierFuzzy:
		return "fuzzy"
	case TierPositional:
		return "positional"
	case TierTopmost:
		return "topmost"
	default:
		return "unknown"
	}
}

// =============================================================================
// Semantic Role Classification
// =============================================================================

// PlaceholderSemanticRole classifies a placeholder by its structural purpose.
type PlaceholderSemanticRole int

const (
	RoleUnknown       PlaceholderSemanticRole = iota
	RoleTitle                                 // ph.Type == "title" or "ctrTitle"
	RoleSubtitle                              // ph.Type == "subTitle"
	RoleBodyPrimary                           // Largest body-type placeholder by area
	RoleBodySecondary                         // Second largest body-type placeholder
	RoleBodyTertiary                          // Third body-type placeholder
	RoleAccentLarge                           // Body placeholder with very large font (Big Statement number)
	RoleCaption                               // Small body placeholder (caption strip)
	RoleDisclosure                            // Explicitly named legal disclosure; never subtitle/body fallback
)

// semanticAliases maps common placeholder_id conventions to semantic roles.
var semanticAliases = map[string]PlaceholderSemanticRole{
	"Content Placeholder 1": RoleBodyPrimary,
	"Content Placeholder 2": RoleBodySecondary,
	"Content Placeholder 3": RoleBodyTertiary,
	"Text Placeholder 1":    RoleBodyPrimary,
	"Text Placeholder 2":    RoleBodySecondary,
	"Text Placeholder 3":    RoleBodyTertiary,
	"body":                  RoleBodyPrimary,
	"body_2":                RoleBodySecondary,
	"body_3":                RoleBodyTertiary,
	"subtitle":              RoleSubtitle,
	"title":                 RoleTitle,
	"legal_disclosure":      RoleDisclosure,
}

// classifyShapeRole determines the semantic role of a shape based on its
// placeholder type and structural properties (position, size).
func classifyShapeRole(shape *shapeXML) PlaceholderSemanticRole {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil {
		return RoleUnknown
	}
	if placeholderrole.IsDisclosureAlias(shape.NonVisualProperties.ConnectionNonVisual.Name) && placeholderrole.IsDisclosureTextType(ph.Type) {
		return RoleDisclosure
	}

	switch ph.Type {
	case "title", "ctrTitle":
		return RoleTitle
	case "subTitle":
		return RoleSubtitle
	}

	// For body/obj/implicit types, classification requires context
	// (relative area comparison). Return RoleUnknown here; the resolver
	// builds a sorted role map from all shapes together.
	return RoleUnknown
}

// shapeArea returns the area of a shape in EMU² (or 0 if no transform).
func shapeArea(shape *shapeXML) int64 {
	if shape.ShapeProperties.Transform == nil {
		return 0
	}
	return shape.ShapeProperties.Transform.Extent.CX * shape.ShapeProperties.Transform.Extent.CY
}

// shapeXPosition returns the X offset of a shape (or 0 if no transform).
func shapeXPosition(shape *shapeXML) int64 {
	if shape.ShapeProperties.Transform == nil {
		return 0
	}
	return shape.ShapeProperties.Transform.Offset.X
}

// shapeYPosition returns the Y offset of a shape (or 0 if no transform).
func shapeYPosition(shape *shapeXML) int64 {
	if shape.ShapeProperties.Transform == nil {
		return 0
	}
	return shape.ShapeProperties.Transform.Offset.Y
}

// isContentPlaceholder returns true if the shape is a body, obj, or typeless
// (implicit) placeholder — the kinds that receive user content.
func isContentPlaceholder(shape *shapeXML) bool {
	// An explicitly named legal slot is addressable, but never an ordinary
	// positional or title fallback even when its OOXML type is body or obj.
	if classifyShapeRole(shape) == RoleDisclosure {
		return false
	}
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil {
		return false
	}
	switch ph.Type {
	case "body", "obj", "":
		return true
	}
	return false
}

// buildSemanticRoleMap classifies body-type placeholders into semantic roles
// by sorting them by area (descending). The largest is RoleBodyPrimary, the
// second is RoleBodySecondary, etc.
func buildSemanticRoleMap(shapes []shapeXML) map[int]PlaceholderSemanticRole {
	roles := make(map[int]PlaceholderSemanticRole)

	// First pass: classify title/subtitle by placeholder type.
	for i := range shapes {
		if role := classifyShapeRole(&shapes[i]); role != RoleUnknown {
			roles[i] = role
		}
	}

	// Collect body-type placeholder indices and sort by area (largest first).
	type bodyShape struct {
		idx  int
		area int64
	}
	var bodies []bodyShape
	for i := range shapes {
		if _, already := roles[i]; already {
			continue
		}
		if isContentPlaceholder(&shapes[i]) {
			bodies = append(bodies, bodyShape{idx: i, area: shapeArea(&shapes[i])})
		}
	}

	sort.Slice(bodies, func(a, b int) bool {
		return bodies[a].area > bodies[b].area
	})

	// Assign roles by descending area.
	bodyRoles := []PlaceholderSemanticRole{RoleBodyPrimary, RoleBodySecondary, RoleBodyTertiary}
	for i, bs := range bodies {
		if i < len(bodyRoles) {
			roles[bs.idx] = bodyRoles[i]
		}
	}

	return roles
}

// =============================================================================
// Multi-tier Resolution Methods
// =============================================================================

// resolveSectionNumber resolves section_number aliases using a priority chain:
//  1. Shape whose cNvPr name equals "Section Number" (case-insensitive)
//  2. body idx=1 on a layout whose name contains "Section" (case-insensitive)
//  3. Fallback: body idx=1
func (r *placeholderResolver) resolveSectionNumber() (int, bool) {
	// Priority 1: Shape named "Section Number" (case-insensitive)
	for i := range r.shapes {
		name := r.shapes[i].NonVisualProperties.ConnectionNonVisual.Name
		if strings.EqualFold(name, "Section Number") {
			return i, true
		}
	}

	// Priority 2: body idx=1 on a section layout
	if strings.Contains(strings.ToLower(r.layoutID), "section") {
		if shapeIdx, ok := r.byIdx[1]; ok && classifyShapeRole(&r.shapes[shapeIdx]) != RoleDisclosure {
			return shapeIdx, true
		}
	}

	// Priority 3: body idx=1 unconditionally
	if shapeIdx, ok := r.byIdx[1]; ok && classifyShapeRole(&r.shapes[shapeIdx]) != RoleDisclosure {
		return shapeIdx, true
	}

	return 0, false
}

// ResolveWithFallback looks up a shape index using the full five-tier resolution
// chain. Returns the shape index, which tier matched, and whether a match was found.
//
// Tiers (in order):
//  1. Exact: canonical name or idx:N syntax
//  2. Semantic: structural role classification
//  3. Fuzzy: Levenshtein distance on normalized names
//  4. Positional: slot-based or position-ordered content placeholders
//  5. Topmost: for "title" only — picks the placeholder with smallest Y offset
func (r *placeholderResolver) ResolveWithFallback(placeholderID string) (int, ResolutionTier, bool) {
	// Section number aliases: resolve via dedicated priority chain.
	if placeholderrole.IsSectionNumberAlias(placeholderID) {
		if idx, ok := r.resolveSectionNumber(); ok {
			return idx, TierSemantic, true
		}
	}

	// Tier 1: Exact match (existing behavior)
	if idx, ok := r.Resolve(placeholderID); ok {
		return idx, TierExact, true
	}

	// Legal text requires an explicit legal slot. Do not guess an incidental
	// near-name shape or an ordinary content position when that slot is absent.
	if placeholderrole.IsDisclosureAlias(placeholderID) {
		for i := range r.shapes {
			if classifyShapeRole(&r.shapes[i]) == RoleDisclosure {
				return i, TierSemantic, true
			}
		}
		return 0, 0, false
	}

	// Tier 2: Semantic role match
	if idx, ok := r.resolveBySemanticRole(placeholderID); ok {
		return idx, TierSemantic, true
	}

	// Tier 3: Fuzzy name match
	if idx, ok := r.resolveByFuzzyName(placeholderID); ok {
		return idx, TierFuzzy, true
	}

	// Tier 4: Positional fallback
	if idx, ok := r.resolveByPosition(placeholderID); ok {
		return idx, TierPositional, true
	}

	// Tier 5: Topmost placeholder fallback (title only).
	// Some layouts lack a title-type
	// placeholder entirely. Rather than silently dropping the title text,
	// route it to the topmost content placeholder so the text is visible.
	if placeholderID == "title" {
		if idx, ok := r.resolveByTopmostPlaceholder(); ok {
			return idx, TierTopmost, true
		}
	}

	return 0, 0, false
}

// subtitleFallbackChain defines the role fallback order when "subtitle" is
// requested but the layout lacks a subTitle-typed placeholder. The chain is:
// RoleSubtitle → RoleBodySecondary → RoleBodyPrimary.
var subtitleFallbackChain = []PlaceholderSemanticRole{
	RoleSubtitle,
	RoleBodySecondary,
	RoleBodyPrimary,
}

// resolveBySemanticRole maps a placeholder ID to a semantic role and then
// finds the shape with that role. For "subtitle", applies a fallback chain
// (subTitle → body_2 → body) so that content isn't silently dropped when the
// layout lacks a dedicated subtitle placeholder.
func (r *placeholderResolver) resolveBySemanticRole(placeholderID string) (int, bool) {
	targetRole, ok := semanticAliases[placeholderID]
	if !ok {
		return 0, false
	}

	roles := r.semanticRoles()

	// For subtitle, try a fallback chain rather than a single role lookup.
	if targetRole == RoleSubtitle {
		return r.subtitleFallback(roles)
	}

	for idx, role := range roles {
		if role == targetRole {
			return idx, true
		}
	}

	return 0, false
}

// subtitleFallback resolves "subtitle" on a layout with no subTitle placeholder
// through the fallback chain. A body placeholder under the title is the
// subtitle's; one above it (a date or kicker line) is not, whatever its size
// ranks it, so those are only used when nothing sits under the title. Within a
// role the topmost placeholder wins, not the first the map yields.
func (r *placeholderResolver) subtitleFallback(roles map[int]PlaceholderSemanticRole) (int, bool) {
	below := func(idx int) bool { return true }
	for i := range r.shapes {
		if roles[i] != RoleTitle || r.shapes[i].ShapeProperties.Transform == nil {
			continue
		}
		tb := r.shapes[i].ShapeProperties.Transform
		line := tb.Offset.Y + tb.Extent.CY/2
		under := false
		for j, role := range roles {
			if role != RoleTitle && j != i && r.shapes[j].ShapeProperties.Transform != nil && r.shapes[j].ShapeProperties.Transform.Offset.Y >= line {
				under = true
				break
			}
		}
		if under {
			below = func(idx int) bool {
				t := r.shapes[idx].ShapeProperties.Transform
				return t != nil && t.Offset.Y >= line
			}
		}
		break
	}
	for _, fallback := range subtitleFallbackChain {
		pick, found := 0, false
		for idx, role := range roles {
			if role != fallback || (fallback != RoleSubtitle && !below(idx)) {
				continue
			}
			if !found || shapeYPosition(&r.shapes[idx]) < shapeYPosition(&r.shapes[pick]) ||
				(shapeYPosition(&r.shapes[idx]) == shapeYPosition(&r.shapes[pick]) && idx < pick) {
				pick, found = idx, true
			}
		}
		if found {
			return pick, true
		}
	}
	return 0, false
}

// semanticRoles returns or lazily builds the semantic role map.
func (r *placeholderResolver) semanticRoles() map[int]PlaceholderSemanticRole {
	if r.roleMap == nil {
		r.roleMap = buildSemanticRoleMap(r.shapes)
	}
	return r.roleMap
}

// resolveByFuzzyName uses Levenshtein distance to find a close match.
// Names are normalized before comparison: lowercased, "placeholder" removed,
// trailing digits stripped.
func (r *placeholderResolver) resolveByFuzzyName(placeholderID string) (int, bool) {
	normalized := normalizePlaceholderName(placeholderID)
	if normalized == "" {
		return 0, false
	}

	bestIdx := -1
	bestDist := 1<<31 - 1

	for i := range r.shapes {
		if classifyShapeRole(&r.shapes[i]) == RoleDisclosure {
			continue
		}
		name := r.shapes[i].NonVisualProperties.ConnectionNonVisual.Name
		if name == "" {
			continue
		}
		normName := normalizePlaceholderName(name)
		dist := textdist.Distance(normalized, normName)

		// Threshold: max(len/3, 2) — generous enough for "Content Placeholder 1"
		// → "body" type matches, but tight enough to avoid false positives.
		threshold := len(normalized) / 3
		if threshold < 2 {
			threshold = 2
		}
		if dist <= threshold && dist < bestDist {
			bestIdx = i
			bestDist = dist
		}
	}

	if bestIdx >= 0 {
		return bestIdx, true
	}
	return 0, false
}

// resolveByPosition interprets the placeholder ID as a slot reference
// (e.g., "slot1", "body_left", "body_right") and resolves by X-position
// among content placeholders.
func (r *placeholderResolver) resolveByPosition(placeholderID string) (int, bool) {
	slotIdx := parseSlotIndex(placeholderID)
	if slotIdx < 0 {
		return 0, false
	}

	contentShapes := r.contentPlaceholdersByXPosition()
	if slotIdx < len(contentShapes) {
		return contentShapes[slotIdx], true
	}

	return 0, false
}

// resolveByTopmostPlaceholder returns the content placeholder with the smallest
// Y offset (topmost in the slide). This is used as a last-resort fallback when
// no title-type placeholder exists in the layout. Rather than silently dropping
// the title text, routing it to the topmost content area keeps it visible.
func (r *placeholderResolver) resolveByTopmostPlaceholder() (int, bool) {
	bestIdx := -1
	var bestY int64 = 1<<62 - 1 // max int64 sentinel

	for i := range r.shapes {
		if !isContentPlaceholder(&r.shapes[i]) {
			continue
		}
		y := shapeYPosition(&r.shapes[i])
		if y < bestY {
			bestY = y
			bestIdx = i
		}
	}

	if bestIdx >= 0 {
		return bestIdx, true
	}
	return 0, false
}

// contentPlaceholdersByXPosition returns content placeholder shape indices
// sorted by X position (left to right).
func (r *placeholderResolver) contentPlaceholdersByXPosition() []int {
	type posShape struct {
		idx int
		x   int64
	}
	var content []posShape
	for i := range r.shapes {
		if isContentPlaceholder(&r.shapes[i]) {
			content = append(content, posShape{idx: i, x: shapeXPosition(&r.shapes[i])})
		}
	}

	sort.Slice(content, func(a, b int) bool {
		return content[a].x < content[b].x
	})

	result := make([]int, len(content))
	for i, cs := range content {
		result[i] = cs.idx
	}
	return result
}

// =============================================================================
// Name Normalization Utilities
// =============================================================================

// normalizePlaceholderName strips noise from a placeholder name for fuzzy
// comparison: lowercases, removes "placeholder", strips trailing digits,
// and collapses whitespace.
func normalizePlaceholderName(name string) string {
	s := strings.ToLower(name)
	s = strings.ReplaceAll(s, "placeholder", "")
	// Strip trailing digits (e.g., "15" from "Text Placeholder 15")
	s = strings.TrimRight(s, "0123456789")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

// parseSlotIndex extracts a 0-based slot index from placeholder IDs like
// "slot1", "slot2", "body_left", "body_right".
// Returns -1 if the ID doesn't look like a slot reference.
func parseSlotIndex(id string) int {
	lower := strings.ToLower(id)

	// Direct slot references: "slot1" → 0, "slot2" → 1
	if strings.HasPrefix(lower, "slot") {
		rest := lower[4:]
		if len(rest) == 1 && rest[0] >= '1' && rest[0] <= '9' {
			return int(rest[0]-'0') - 1 // 1-indexed to 0-indexed
		}
	}

	// Positional aliases
	switch lower {
	case "body_left", "left":
		return 0
	case "body_right", "right":
		return 1
	case "body_center", "center":
		return 0 // For single-column, center maps to first
	}

	return -1
}

// =============================================================================
// Observability: Log Fallback Resolutions
// =============================================================================

// logFallbackResolution logs when a non-exact tier was used for resolution.
func logFallbackResolution(placeholderID string, resolvedTo string, tier ResolutionTier, layoutID string) {
	slog.Info("placeholder resolved via fallback",
		"requested", placeholderID,
		"resolved_to", resolvedTo,
		"tier", tier.String(),
		"layout_id", layoutID,
	)
}

// =============================================================================
// Collision Detection: two content items on one physical placeholder
// =============================================================================

// PlaceholderCollisionError reports that two content items with distinct
// placeholder IDs resolve — via a non-exact fallback tier — to the same
// physical placeholder shape. Rendering would silently bury one of them (a
// chart replacing the placeholder that received bullets, or one text body
// overwriting another), so generation fails instead of dropping content.
type PlaceholderCollisionError struct {
	SlideIndex   int    // 0-based slide index
	LayoutID     string // layout the slide was built from
	FirstID      string // requested placeholder_id of the item that claimed the shape first
	FirstIndex   int    // 0-based content index of that item
	SecondID     string // requested placeholder_id of the colliding item
	SecondIndex  int    // 0-based content index of the colliding item
	ResolvedName string // physical shape name both resolved to
	Tier         ResolutionTier
}

func (e *PlaceholderCollisionError) Error() string {
	return fmt.Sprintf(
		"slide %d: content %d (placeholder_id %q) and content %d (placeholder_id %q) both resolve to placeholder %q on layout %q (%s fallback) — one would be silently dropped; choose a layout that provides distinct placeholders (e.g. slide_type \"two-column\" for body + body_2) or merge the content",
		e.SlideIndex+1, e.FirstIndex+1, e.FirstID, e.SecondIndex+1, e.SecondID,
		e.ResolvedName, e.LayoutID, e.Tier)
}

// checkPlaceholderCollisions resolves every content item against the slide's
// shapes and returns a *PlaceholderCollisionError when two items carrying
// different placeholder IDs land on the same shape and at least one of them got
// there through a fallback tier (semantic/fuzzy/positional). Same-ID items
// (merged text, text-above-diagram) and distinct IDs that both name the shape
// exactly (e.g. "body" and "idx:1") are intentional and allowed. The "title"
// topmost-placeholder rescue is also exempt: it exists precisely for layouts
// without a title placeholder.
func checkPlaceholderCollisions(shapes []shapeXML, content []ContentItem, layoutID string, slideIndex int) error {
	if len(content) < 2 {
		return nil
	}
	resolver := newPlaceholderResolver(shapes, layoutID)
	type claim struct {
		contentIdx int
		id         string
		tier       ResolutionTier
	}
	claims := make(map[int]claim)
	for j, item := range content {
		shapeIdx, tier, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if !found || tier == TierTopmost {
			continue
		}
		prev, taken := claims[shapeIdx]
		if !taken {
			claims[shapeIdx] = claim{contentIdx: j, id: item.PlaceholderID, tier: tier}
			continue
		}
		if prev.id == item.PlaceholderID || (tier == TierExact && prev.tier == TierExact) {
			continue
		}
		reported := tier
		if reported == TierExact {
			reported = prev.tier
		}
		return &PlaceholderCollisionError{
			SlideIndex:   slideIndex,
			LayoutID:     layoutID,
			FirstID:      prev.id,
			FirstIndex:   prev.contentIdx,
			SecondID:     item.PlaceholderID,
			SecondIndex:  j,
			ResolvedName: shapes[shapeIdx].NonVisualProperties.ConnectionNonVisual.Name,
			Tier:         reported,
		}
	}
	return nil
}
