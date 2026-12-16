package patterns

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// Schema-vs-Validate parity (bead m42zs).
//
// Typed patterns state every limit twice: once in the hand-authored JSON
// Schema agents read, once in Validate which the engine enforces. Nothing ties
// the two. This test walks each registered pattern's schema, takes the
// pattern's exemplar payload, pushes one schema-limited field past its limit
// and asserts Validate rejects the result; it also sets the field exactly at
// the limit and asserts Validate raises nothing about that field.
//
// The test goes through the registry, SchemaJSON, ExemplarValues and Validate
// only, so it survives refactors of the validation helpers.

type parityLeaf struct {
	section string   // "values" or "overrides"
	path    []string // object keys; "[]" is element 0 of an array
	kind    string   // maxLength, maxItems, minItems, maximum, minimum
	limit   float64
}

func (l parityLeaf) String() string {
	return fmt.Sprintf("%s.%s %s=%v", l.section, strings.Join(l.path, "."), l.kind, l.limit)
}

func parityWalk(node any, defs map[string]any, section string, path []string, out *[]parityLeaf) {
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		if target, ok := defs[strings.TrimPrefix(ref, "#/$defs/")]; ok && len(path) < 12 {
			parityWalk(target, defs, section, path, out)
		}
		return
	}
	for _, kind := range []string{"maxLength", "maxItems", "minItems", "maximum", "minimum"} {
		if f, ok := m[kind].(float64); ok {
			*out = append(*out, parityLeaf{section, append([]string(nil), path...), kind, f})
		}
	}
	if props, ok := m["properties"].(map[string]any); ok {
		for k, v := range props {
			parityWalk(v, defs, section, append(append([]string(nil), path...), k), out)
		}
	}
	if items, ok := m["items"]; ok {
		parityWalk(items, defs, section, append(append([]string(nil), path...), "[]"), out)
	}
}

// paritySet writes v at path inside tree, creating missing object parents.
// "[]" addresses element 0 of an existing, non-empty array. It reports false
// when the path cannot be reached.
func paritySet(tree map[string]any, path []string, v any) bool {
	var cur any = tree
	for i, k := range path {
		last := i == len(path)-1
		if k == "[]" {
			arr, ok := cur.([]any)
			if !ok || len(arr) == 0 {
				return false
			}
			if last {
				arr[0] = v
				return true
			}
			cur = arr[0]
			continue
		}
		obj, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if last {
			obj[k] = v
			return true
		}
		next, ok := obj[k]
		if !ok || next == nil {
			if path[i+1] == "[]" {
				return false
			}
			next = map[string]any{}
			obj[k] = next
		}
		cur = next
	}
	return false
}

func parityGet(tree map[string]any, path []string) (any, bool) {
	var cur any = tree
	for _, k := range path {
		if k == "[]" {
			arr, ok := cur.([]any)
			if !ok || len(arr) == 0 {
				return nil, false
			}
			cur = arr[0]
			continue
		}
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := obj[k]
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

func parityClone(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		// A pattern whose values are a top-level array (icon-row, the
		// kpi-Nup family, stylish-panels, timeline-horizontal) is held under
		// parityRootKey so the same path walker reaches it.
		var arr []any
		if json.Unmarshal(raw, &arr) != nil || arr == nil {
			return nil // neither object nor array; the caller skips the pattern
		}
		return map[string]any{parityRootKey: arr}
	}
	if out == nil {
		out = map[string]any{}
	}
	return out
}

// parityRootKey holds an array-shaped values payload inside the map tree.
const parityRootKey = "$root"

// parityValidate decodes the generic values / overrides into the pattern's
// typed structs and runs Validate. decoded is false when the mutated payload
// no longer fits the typed structs (the leaf is then not comparable).
func parityValidate(p Pattern, values, overrides map[string]any) (err error, decoded bool) {
	vp := p.NewValues()
	var rawValues any = values
	if root, ok := values[parityRootKey]; ok && len(values) == 1 {
		rawValues = root
	}
	vraw, _ := json.Marshal(rawValues)
	if json.Unmarshal(vraw, vp) != nil {
		return nil, false
	}
	var op any
	if p.NewOverrides() != nil {
		op = p.NewOverrides()
		oraw, _ := json.Marshal(overrides)
		if json.Unmarshal(oraw, op) != nil {
			return nil, false
		}
	}
	return p.Validate(vp, op, nil), true
}

// parityWithoutHighlight returns a deep copy of a list element with its
// "highlight" flag dropped, so growing a list past the exemplar does not trip
// the at-most-one-highlight rule instead of the list-size rule under test.
func parityWithoutHighlight(el any) any {
	raw, err := json.Marshal(el)
	if err != nil {
		return el
	}
	var out any
	if json.Unmarshal(raw, &out) != nil {
		return el
	}
	if m, ok := out.(map[string]any); ok {
		delete(m, "highlight")
	}
	return out
}

// parityLimitValues returns a value just past the limit and one exactly at it.
func parityLimitValues(l parityLeaf, cur any) (over, at any, ok bool) {
	switch l.kind {
	case "maxLength":
		n := int(l.limit)
		return strings.Repeat("a", n+1), strings.Repeat("a", n), true
	case "maxItems":
		arr, isArr := cur.([]any)
		if !isArr || len(arr) == 0 {
			return nil, nil, false
		}
		grow := func(n int) []any {
			out := make([]any, 0, n)
			for len(out) < n {
				el := arr[len(out)%len(arr)]
				if len(out) >= len(arr) {
					// A copy must not repeat the single-highlight emphasis.
					el = parityWithoutHighlight(el)
				}
				out = append(out, el)
			}
			return out
		}
		return grow(int(l.limit) + 1), grow(int(l.limit)), true
	case "minItems":
		arr, isArr := cur.([]any)
		n := int(l.limit)
		if !isArr || len(arr) < n || n < 2 {
			return nil, nil, false
		}
		return arr[:n-1], arr[:n], true
	case "maximum":
		return l.limit + 1, l.limit, true
	case "minimum":
		return l.limit - 1, l.limit, true
	}
	return nil, nil, false
}

const (
	// parityAcceptsPast: Validate accepts a value past the schema limit, so
	// the schema promises a bound the engine does not enforce.
	parityAcceptsPast = "validate accepts a value past the schema limit"
	// parityRejectsAt: Validate rejects a value exactly at the schema limit.
	// Most are cross-field rules (the exemplar's other fields, one status per
	// column, equal-length rows, at most one highlight) or caps derived from
	// the grid, i.e. legitimately stricter than the per-field schema bound;
	// each is still a place where the schema alone over-promises.
	parityRejectsAt = "validate rejects a value at the schema limit"
)

// Reasons an allow-listed mismatch is left in place. Each names a rule JSON
// Schema cannot state per field (cross-field rules, zero-as-unset decoding) or
// a limit of the mutation harness (it changes one field and leaves the rest of
// the exemplar alone).
const (
	parityZeroUnset     = "0 decodes as unset (Go zero value); the schema cannot tell an explicit 0 from an absent field"
	parityHeadersWin    = "legacy alias: the exemplar's headers array takes precedence over header_left / header_right"
	parityParentRef     = "cross-field: a node's id / parent must name an earlier node, so a long free-text one fails the reference rule"
	parityPeriodNames   = "cross-field: bars and current_phase must name periods on the axis; the length bound is only a ceiling"
	parityColorValue    = "the value must be a theme reference or hex colour; a length bound cannot say that"
	parityImageSource   = "an image needs a path or url; the harness sets only this field of it"
	parityTierExclusive = "cross-field: a tier carries components or a description, not both"
	parityIndexesList   = "cross-field: the value indexes the tiers list, so its ceiling is the list length"
	parityGridCapacity  = "cross-field: bounded by columns x rows (or the room the grid has), not by the field alone"
	parityTotalPeople   = "cross-field: the 24-person ceiling is the total across all groups on the slide"
	parityEqualLength   = "cross-field: sibling lists (rows, lanes, scores, columns) must have equal length"
	parityGanttOnly     = "cross-field: end_date is only valid with overrides.style gantt"
	parityIndexBound    = "cross-field: an index into the rows, columns, lanes or items actually present"
)

// parityKnownMismatches is the explicit allow-list of schema limits that
// Validate does not enforce as stated. The key is
// "<pattern> <section>.<path> <kind>=<schema limit>" and the value says what
// Validate does instead. A NEW mismatch fails the test; an entry that starts
// agreeing also fails, so the list cannot rot. Tracked by the follow-up bead
// named in the commit that introduced this test.
var parityKnownMismatches = map[string]string{
	"agenda overrides.highlight maximum=10":                                      parityIndexBound,
	"arch-stack values.tiers.[].description maxLength=120":                       parityTierExclusive,
	"capability-heatmap values.columns.[].cells.[].tier maximum=3":               parityIndexesList,
	"card-grid values.cells maxItems=25":                                         parityGridCapacity,
	"card-grid values.columns minimum=1":                                         parityZeroUnset,
	"card-grid values.rows minimum=1":                                            parityZeroUnset,
	"comparison-2col values.header_left maxLength=60":                            parityHeadersWin,
	"comparison-2col values.header_right maxLength=60":                           parityHeadersWin,
	"concentric-rings values.highlight maximum=5":                                parityIndexBound,
	"concentric-rings values.highlight minimum=1":                                parityZeroUnset,
	"contact-directory values.groups.[].people maxItems=24":                      parityTotalPeople,
	"contact-directory values.groups.[].people.[].photo.focal_point.y maximum=1": parityImageSource,
	"contact-directory values.groups.[].people.[].photo.focal_point.y minimum=0": parityImageSource,
	"cycle-nodes values.highlight maximum=8":                                     parityIndexBound,
	"decision-tree values.nodes.[].id maxLength=24":                              parityParentRef,
	"decision-tree values.nodes.[].parent maxLength=24":                          parityParentRef,
	"image-hero values.image.url maxLength=1000":                                 parityImageSource,
	"org-chart values.nodes.[].parent maxLength=24":                              parityParentRef,
	"image-text-split values.image.focal_point.x maximum=1":                      parityImageSource,
	"image-text-split values.image.focal_point.x minimum=0":                      parityImageSource,
	"issue-tree values.nodes.[].id maxLength=24":                                 parityParentRef,
	"issue-tree values.nodes.[].parent maxLength=24":                             parityParentRef,
	"journey-maturity-model values.stages.[].number minimum=1":                   parityZeroUnset,
	"process-flow overrides.rows minimum=1":                                      parityZeroUnset,
	"process-grid-2row values.row1_phases maxItems=6":                            parityEqualLength,
	"process-grid-2row values.row1_phases minItems=3":                            parityEqualLength,
	"process-grid-2row values.row2_phases maxItems=6":                            parityEqualLength,
	"process-grid-2row values.row2_phases minItems=3":                            parityEqualLength,
	"raci-matrix values.activities.[].scores maxItems=12":                        parityEqualLength,
	"raci-matrix values.activities.[].scores minItems=2":                         parityEqualLength,
	"radial-hub values.highlight maximum=8":                                      parityIndexBound,
	"roadmap-phased values.current_phase maxLength=20":                           parityPeriodNames,
	"roadmap-phased values.workstreams.[].bars.[].end maxLength=20":              parityPeriodNames,
	"roadmap-phased values.workstreams.[].bars.[].span maximum=8":                parityPeriodNames,
	"roadmap-phased values.workstreams.[].bars.[].span minimum=1":                parityZeroUnset,
	"roadmap-phased values.workstreams.[].bars.[].start maxLength=20":            parityPeriodNames,
	"status-board values.rag_colors.amber maxLength=16":                          parityColorValue,
	"status-board values.rag_colors.green maxLength=16":                          parityColorValue,
	"status-board values.rag_colors.grey maxLength=16":                           parityColorValue,
	"status-board values.rag_colors.red maxLength=16":                            parityColorValue,
	"status-board values.rows.[].statuses maxItems=5":                            parityEqualLength,
	"timeline-horizontal values.$root.[].end_date maxLength=30":                  parityGanttOnly,
	"timeline-horizontal values.$root.[].phase maxLength=40":                     parityGanttOnly,
	"swimlane values.highlight.[] maximum=7":                                     parityIndexBound,
	"swimlane values.highlight.[] minimum=0":                                     parityIndexBound,
	"swimlane values.lanes.[].steps maxItems=8":                                  parityEqualLength,
	"swimlane values.lanes.[].steps minItems=2":                                  parityEqualLength,
	"table-highlight values.highlight_col maximum=5":                             parityIndexBound,
	"table-highlight values.highlight_row maximum=5":                             parityIndexBound,
	"table-highlight values.options.[].scores maxItems=6":                        parityEqualLength,
	"table-highlight values.options.[].scores minItems=2":                        parityEqualLength,
}

func TestSchemaLimitsMatchValidate(t *testing.T) {
	mismatches := map[string]string{}
	compared := 0
	for _, pat := range Default().List() {
		ex, ok := pat.(Exemplar)
		if !ok {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(SchemaJSON(pat), &doc); err != nil {
			t.Fatal(err)
		}
		defs, _ := doc["$defs"].(map[string]any)
		props, _ := doc["properties"].(map[string]any)
		var leaves []parityLeaf
		var rootPath []string
		if _, wrapped := parityClone(t, ex.ExemplarValues())[parityRootKey]; wrapped {
			rootPath = []string{parityRootKey}
		}
		parityWalk(props["values"], defs, "values", rootPath, &leaves)
		parityWalk(props["overrides"], defs, "overrides", nil, &leaves)
		if parityClone(t, ex.ExemplarValues()) == nil {
			t.Logf("%s: exemplar is neither a JSON object nor array; skipped", pat.Name())
			continue
		}
		if baseErr, decoded := parityValidate(pat, parityClone(t, ex.ExemplarValues()), map[string]any{}); !decoded || baseErr != nil {
			// The exemplar is the baseline every mutation starts from.
			t.Logf("%s: exemplar baseline unusable (decoded=%v err=%v)", pat.Name(), decoded, baseErr)
			continue
		}
		for _, l := range leaves {
			key := pat.Name() + " " + l.String()
			target := func() (vals, ovr, tree map[string]any) {
				vals, ovr = parityClone(t, ex.ExemplarValues()), map[string]any{}
				if l.section == "overrides" {
					return vals, ovr, ovr
				}
				return vals, ovr, vals
			}
			vals, ovr, tree := target()
			cur, _ := parityGet(tree, l.path)
			over, at, ok := parityLimitValues(l, cur)
			if !ok || !paritySet(tree, l.path, over) {
				continue
			}
			overErr, decoded := parityValidate(pat, vals, ovr)
			if !decoded {
				continue
			}
			compared++
			if overErr == nil {
				mismatches[key] = parityAcceptsPast
				continue
			}
			vals, ovr, tree = target()
			paritySet(tree, l.path, at)
			if atErr, decoded := parityValidate(pat, vals, ovr); decoded && atErr != nil {
				leaf := l.path[len(l.path)-1]
				if leaf == "[]" && len(l.path) > 1 {
					leaf = l.path[len(l.path)-2]
				}
				if strings.Contains(atErr.Error(), leaf) {
					mismatches[key] = parityRejectsAt
				}
			}
		}
	}
	if compared == 0 {
		t.Fatal("no schema limit was compared; the walker is broken")
	}
	t.Logf("compared %d schema limits across the registry; %d known mismatches", compared, len(parityKnownMismatches))

	var keys []string
	for k := range mismatches {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, known := parityKnownMismatches[k]; !known {
			t.Errorf("NEW schema/Validate mismatch: %s — %s", k, mismatches[k])
		}
	}
	for k := range parityKnownMismatches {
		if _, still := mismatches[k]; !still {
			t.Errorf("allow-listed mismatch no longer exists, remove it: %s", k)
		}
	}
}
