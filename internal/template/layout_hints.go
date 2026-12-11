package template

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// validateLayoutHintsAgainstLayouts checks layout_hints against the template's
// parsed layouts: every key must address a layout, aliases must be unique and
// must not shadow a canonical layout id, slot idx values must exist, and the
// family / variant_of / selection fields must be coherent. Each problem is an
// error: a stale key or colliding alias silently re-routes layout_id.
func validateLayoutHintsAgainstLayouts(metadata *types.TemplateMetadata, layouts []types.LayoutMetadata, result *ValidationResult) {
	keys := make([]string, 0, len(metadata.LayoutHints))
	for k := range metadata.LayoutHints {
		if k != "" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	fail := func(format string, args ...any) {
		result.addError(diagnostics.CodeTemplateLayoutHintInvalid, fmt.Sprintf(format, args...))
	}

	targets := resolveHintTargets(keys, layouts, fail)
	aliasOwner := validateHintAliases(metadata, keys, targets, fail)

	for _, key := range keys {
		hint := metadata.LayoutHints[key]
		validateHintSlots(key, hint, targets[key], layouts, fail)
		validateHintSelectionAndVariant(key, hint, fail)
	}

	validateHintFamilies(metadata, keys, targets, layouts, aliasOwner, fail)
}

// resolveHintTargets maps each hint key to the layout indexes it addresses.
func resolveHintTargets(keys []string, layouts []types.LayoutMetadata, fail func(string, ...any)) map[string][]int {
	// Resolve each key to the layouts it addresses, independently of the other
	// keys. Two keys addressing one layout (an ID and its display name) are
	// ambiguous: ApplyMetadataHints would take only one of them.
	targets := make(map[string][]int, len(keys)) // key -> layout indexes
	owner := make(map[int]string)                // layout index -> first key
	for _, key := range keys {
		for i := range layouts {
			if layouts[i].ID != key && normalizeHintName(layouts[i].Name) != normalizeHintName(key) {
				continue
			}
			targets[key] = append(targets[key], i)
			if first, dup := owner[i]; dup {
				fail("layout_hints keys %q and %q both address layout %s", first, key, layouts[i].ID)
			} else {
				owner[i] = key
			}
		}
		if len(targets[key]) == 0 {
			fail("layout_hints key %q matches no layout (use a slideLayoutN id or a layout display name; available: %s)",
				key, layout.FormatLayoutNames(layouts))
		}
	}
	return targets
}

// validateHintAliases checks that aliases are unique and never a canonical id,
// and returns the alias -> owning key map.
func validateHintAliases(metadata *types.TemplateMetadata, keys []string, targets map[string][]int, fail func(string, ...any)) map[string]string {
	aliasOwner := make(map[string]string)
	for _, key := range keys {
		hint := metadata.LayoutHints[key]
		for _, alias := range hint.Aliases {
			norm := strings.ToLower(strings.TrimSpace(alias))
			switch {
			case norm == "":
				fail("layout %q has an empty alias", key)
			case strings.HasPrefix(norm, "slidelayout"):
				fail("layout %q alias %q collides with the slideLayoutN ids", key, alias)
			case layout.IsCanonicalName(norm), layout.IsGeneratedLayout(norm), isPortableAlias(norm):
				fail("layout %q alias %q collides with a canonical layout id", key, alias)
			case aliasOwner[norm] != "":
				fail("layout %q alias %q is already used by %q", key, alias, aliasOwner[norm])
			default:
				aliasOwner[norm] = key
			}
			if len(targets[key]) > 1 {
				fail("layout %q declares aliases but matches %d layouts; address one layout by its slideLayoutN id", key, len(targets[key]))
				break
			}
		}
	}
	return aliasOwner
}

func validateHintSelectionAndVariant(key string, hint types.LayoutHint, fail func(string, ...any)) {
	switch hint.Selection {
	case "", types.LayoutSelectionAuto, types.LayoutSelectionExplicitOnly, types.LayoutSelectionNever:
	default:
		fail("layout %q has invalid selection %q (use auto, explicit-only or never)", key, hint.Selection)
	}
	if v := hint.Variant; v != nil {
		switch v.Tone {
		case "", "light", "dark":
		default:
			fail("layout %q has invalid variant.tone %q (use light or dark)", key, v.Tone)
		}
		switch v.Image {
		case "", "none", "left", "right", "full":
		default:
			fail("layout %q has invalid variant.image %q (use none, left, right or full)", key, v.Image)
		}
		if v.Count < 0 {
			fail("layout %q has invalid variant.count: %d (must be non-negative)", key, v.Count)
		}
	}
}

func validateHintSlots(key string, hint types.LayoutHint, target []int, layouts []types.LayoutMetadata, fail func(string, ...any)) {
	names := make([]string, 0, len(hint.Slots))
	for n := range hint.Slots {
		names = append(names, n)
	}
	slices.Sort(names)
	idxOwner := make(map[int]string)
	for _, name := range names {
		slot := hint.Slots[name]
		if strings.TrimSpace(name) == "" {
			fail("layout %q has a slot with an empty name", key)
			continue
		}
		if slot.MaxChars < 0 {
			fail("layout %q slot %q has invalid max_chars: %d (must be non-negative)", key, name, slot.MaxChars)
		}
		if prev, dup := idxOwner[slot.Idx]; dup {
			fail("layout %q slots %q and %q both label idx %d", key, prev, name, slot.Idx)
		}
		idxOwner[slot.Idx] = name
		for _, i := range target {
			found := false
			for _, ph := range layouts[i].Placeholders {
				if ph.Index == slot.Idx {
					found = true
					break
				}
			}
			if !found {
				fail("layout %q slot %q labels idx %d, which layout %s does not have", key, name, slot.Idx, layouts[i].ID)
			}
		}
	}
}

// validateHintFamilies checks variant_of targets, cycles and families that
// have no base layout.
func validateHintFamilies(metadata *types.TemplateMetadata, keys []string, targets map[string][]int, layouts []types.LayoutMetadata, aliasOwner map[string]string, fail func(string, ...any)) {
	// resolve maps a variant_of reference (alias, slideLayoutN or display name)
	// to the hint key of its layout.
	resolve := func(ref string) (string, bool) {
		norm := strings.ToLower(strings.TrimSpace(ref))
		if k, ok := aliasOwner[norm]; ok {
			return k, true
		}
		for _, key := range keys {
			for _, i := range targets[key] {
				if layouts[i].ID == ref || normalizeHintName(layouts[i].Name) == normalizeHintName(ref) {
					return key, true
				}
			}
		}
		// A layout without its own hint can still be a base.
		for i := range layouts {
			if layouts[i].ID == ref || normalizeHintName(layouts[i].Name) == normalizeHintName(ref) {
				return layouts[i].ID, true
			}
		}
		return "", false
	}

	parent := variantParents(metadata, keys, resolve, fail)
	checkVariantCycles(keys, parent, fail)
	checkFamilyBases(metadata, keys, fail)
}

// variantParents resolves every variant_of to its base key, reporting
// unresolved, self-referential and cross-family references.
func variantParents(metadata *types.TemplateMetadata, keys []string, resolve func(string) (string, bool), fail func(string, ...any)) map[string]string {
	parent := make(map[string]string)
	for _, key := range keys {
		hint := metadata.LayoutHints[key]
		if hint.VariantOf == "" {
			continue
		}
		base, ok := resolve(hint.VariantOf)
		if !ok {
			fail("layout %q has variant_of %q, which matches no layout or alias", key, hint.VariantOf)
			continue
		}
		if base == key {
			fail("layout %q is a variant of itself", key)
			continue
		}
		parent[key] = base
		if bh, has := metadata.LayoutHints[base]; has && bh.Family != "" && hint.Family != "" && bh.Family != hint.Family {
			fail("layout %q (family %q) is a variant of %q in family %q", key, hint.Family, base, bh.Family)
		}
	}
	return parent
}

// checkVariantCycles reports every key whose variant_of chain loops.
func checkVariantCycles(keys []string, parent map[string]string, fail func(string, ...any)) {
	for _, key := range keys {
		seen := map[string]bool{key: true}
		for cur := parent[key]; cur != ""; cur = parent[cur] {
			if seen[cur] {
				fail("layout %q has a variant_of cycle through %q", key, cur)
				break
			}
			seen[cur] = true
		}
	}
}

// checkFamilyBases reports families whose members all declare variant_of.
func checkFamilyBases(metadata *types.TemplateMetadata, keys []string, fail func(string, ...any)) {
	// A family needs at least one base: a member that is not a variant.
	families := make(map[string]bool) // family -> has a base
	for _, key := range keys {
		hint := metadata.LayoutHints[key]
		if hint.Family == "" {
			continue
		}
		if hint.VariantOf == "" {
			families[hint.Family] = true
		} else if _, seen := families[hint.Family]; !seen {
			families[hint.Family] = false
		}
	}
	names := make([]string, 0, len(families))
	for f, hasBase := range families {
		if !hasBase {
			names = append(names, f)
		}
	}
	slices.Sort(names)
	for _, f := range names {
		fail("layout family %q has no base layout (every member declares variant_of)", f)
	}
}

func isPortableAlias(norm string) bool {
	_, ok := layout.LayoutAliases[norm]
	return ok
}
