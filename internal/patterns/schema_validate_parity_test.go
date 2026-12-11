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
		return nil // not an object payload; the caller skips the pattern
	}
	if out == nil {
		out = map[string]any{}
	}
	return out
}

// parityValidate decodes the generic values / overrides into the pattern's
// typed structs and runs Validate. decoded is false when the mutated payload
// no longer fits the typed structs (the leaf is then not comparable).
func parityValidate(p Pattern, values, overrides map[string]any) (err error, decoded bool) {
	vp := p.NewValues()
	vraw, _ := json.Marshal(values) //nolint:errcheck // generic maps always marshal
	if json.Unmarshal(vraw, vp) != nil {
		return nil, false
	}
	var op any
	if p.NewOverrides() != nil {
		op = p.NewOverrides()
		oraw, _ := json.Marshal(overrides) //nolint:errcheck // generic maps always marshal
		if json.Unmarshal(oraw, op) != nil {
			return nil, false
		}
	}
	return p.Validate(vp, op, nil), true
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
				out = append(out, arr[len(out)%len(arr)])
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

// parityKnownMismatches is the explicit allow-list of schema limits that
// Validate does not enforce as stated. The key is
// "<pattern> <section>.<path> <kind>=<schema limit>" and the value says what
// Validate does instead. A NEW mismatch fails the test; an entry that starts
// agreeing also fails, so the list cannot rot. Tracked by the follow-up bead
// named in the commit that introduced this test.
var parityKnownMismatches = map[string]string{
	"agenda overrides.highlight maximum=10":                                      parityRejectsAt,
	"agenda overrides.highlight minimum=0":                                       parityAcceptsPast,
	"agenda overrides.number_size maximum=120":                                   parityAcceptsPast,
	"agenda overrides.number_size minimum=6":                                     parityAcceptsPast,
	"agenda overrides.title_size maximum=120":                                    parityAcceptsPast,
	"agenda overrides.title_size minimum=6":                                      parityAcceptsPast,
	"agenda-with-images overrides.image_label_size maximum=40":                   parityAcceptsPast,
	"agenda-with-images overrides.image_label_size minimum=6":                    parityAcceptsPast,
	"agenda-with-images overrides.number_size maximum=60":                        parityAcceptsPast,
	"agenda-with-images overrides.number_size minimum=6":                         parityAcceptsPast,
	"agenda-with-images overrides.subtitle_size maximum=40":                      parityAcceptsPast,
	"agenda-with-images overrides.subtitle_size minimum=6":                       parityAcceptsPast,
	"agenda-with-images overrides.title_size maximum=60":                         parityAcceptsPast,
	"agenda-with-images overrides.title_size minimum=6":                          parityAcceptsPast,
	"agenda-with-images values.items.[].number maximum=999":                      parityAcceptsPast,
	"arch-stack overrides.body_size maximum=120":                                 parityAcceptsPast,
	"arch-stack overrides.body_size minimum=6":                                   parityAcceptsPast,
	"arch-stack overrides.header_size maximum=120":                               parityAcceptsPast,
	"arch-stack overrides.header_size minimum=6":                                 parityAcceptsPast,
	"arch-stack values.tiers.[].description maxLength=120":                       parityRejectsAt,
	"before-after overrides.body_size maximum=120":                               parityAcceptsPast,
	"before-after overrides.body_size minimum=6":                                 parityAcceptsPast,
	"before-after overrides.header_size maximum=120":                             parityAcceptsPast,
	"before-after overrides.header_size minimum=6":                               parityAcceptsPast,
	"before-after-compact overrides.body_size maximum=120":                       parityAcceptsPast,
	"before-after-compact overrides.body_size minimum=6":                         parityAcceptsPast,
	"before-after-compact overrides.header_size maximum=120":                     parityAcceptsPast,
	"before-after-compact overrides.header_size minimum=6":                       parityAcceptsPast,
	"bmc-canvas overrides.bullet_size maximum=120":                               parityAcceptsPast,
	"bmc-canvas overrides.bullet_size minimum=6":                                 parityAcceptsPast,
	"bmc-canvas overrides.header_size maximum=120":                               parityAcceptsPast,
	"bmc-canvas overrides.header_size minimum=6":                                 parityAcceptsPast,
	"capability-heatmap values.columns.[].cells.[].tier maximum=3":               parityRejectsAt,
	"card-grid overrides.body_size maximum=120":                                  parityAcceptsPast,
	"card-grid overrides.body_size minimum=6":                                    parityAcceptsPast,
	"card-grid overrides.header_size maximum=120":                                parityAcceptsPast,
	"card-grid overrides.header_size minimum=6":                                  parityAcceptsPast,
	"card-grid values.cells maxItems=25":                                         parityRejectsAt,
	"card-grid values.columns minimum=1":                                         parityAcceptsPast,
	"card-grid values.rows minimum=1":                                            parityAcceptsPast,
	"chart-insights-split overrides.bullet_size maximum=40":                      parityAcceptsPast,
	"chart-insights-split overrides.bullet_size minimum=6":                       parityAcceptsPast,
	"chart-insights-split overrides.chart_width_pct maximum=80":                  parityAcceptsPast,
	"chart-insights-split overrides.chart_width_pct minimum=40":                  parityAcceptsPast,
	"chart-insights-split overrides.headline_size maximum=60":                    parityAcceptsPast,
	"chart-insights-split overrides.headline_size minimum=18":                    parityAcceptsPast,
	"chart-insights-split overrides.source_size maximum=24":                      parityAcceptsPast,
	"chart-insights-split overrides.source_size minimum=6":                       parityAcceptsPast,
	"chart-insights-split overrides.title_size maximum=40":                       parityAcceptsPast,
	"chart-insights-split overrides.title_size minimum=6":                        parityAcceptsPast,
	"chart-insights-split values.chart.title maxLength=120":                      parityAcceptsPast,
	"chart-insights-split values.chart.type maxLength=60":                        parityAcceptsPast,
	"comparison-2col overrides.body_size maximum=120":                            parityAcceptsPast,
	"comparison-2col overrides.body_size minimum=6":                              parityAcceptsPast,
	"comparison-2col overrides.header_size maximum=120":                          parityAcceptsPast,
	"comparison-2col overrides.header_size minimum=6":                            parityAcceptsPast,
	"comparison-2col values.header_left maxLength=60":                            parityAcceptsPast,
	"comparison-2col values.header_right maxLength=60":                           parityAcceptsPast,
	"comparison-2col values.headers maxItems=2":                                  parityAcceptsPast,
	"comparison-2col values.headers minItems=2":                                  parityAcceptsPast,
	"concentric-rings overrides.body_size maximum=120":                           parityAcceptsPast,
	"concentric-rings overrides.body_size minimum=6":                             parityAcceptsPast,
	"concentric-rings overrides.header_size maximum=120":                         parityAcceptsPast,
	"concentric-rings overrides.header_size minimum=6":                           parityAcceptsPast,
	"concentric-rings values.highlight maximum=5":                                parityRejectsAt,
	"concentric-rings values.highlight minimum=1":                                parityAcceptsPast,
	"contact-directory overrides.name_size maximum=28":                           parityAcceptsPast,
	"contact-directory overrides.name_size minimum=12":                           parityAcceptsPast,
	"contact-directory overrides.title_size maximum=20":                          parityAcceptsPast,
	"contact-directory overrides.title_size minimum=12":                          parityAcceptsPast,
	"contact-directory values.groups.[].people maxItems=24":                      parityRejectsAt,
	"contact-directory values.groups.[].people.[].photo.focal_point.y maximum=1": parityRejectsAt,
	"contact-directory values.groups.[].people.[].photo.focal_point.y minimum=0": parityRejectsAt,
	"cycle-figure-eight overrides.body_size maximum=20":                          parityAcceptsPast,
	"cycle-figure-eight overrides.body_size minimum=12":                          parityAcceptsPast,
	"cycle-figure-eight overrides.header_size maximum=28":                        parityAcceptsPast,
	"cycle-figure-eight overrides.header_size minimum=12":                        parityAcceptsPast,
	"cycle-intake overrides.body_size maximum=20":                                parityAcceptsPast,
	"cycle-intake overrides.body_size minimum=12":                                parityAcceptsPast,
	"cycle-intake overrides.header_size maximum=24":                              parityAcceptsPast,
	"cycle-intake overrides.header_size minimum=12":                              parityAcceptsPast,
	"cycle-intake values.loop maxItems=8":                                        parityRejectsAt,
	"cycle-nodes overrides.body_size maximum=20":                                 parityAcceptsPast,
	"cycle-nodes overrides.body_size minimum=12":                                 parityAcceptsPast,
	"cycle-nodes overrides.header_size maximum=28":                               parityAcceptsPast,
	"cycle-nodes overrides.header_size minimum=12":                               parityAcceptsPast,
	"cycle-nodes values.highlight maximum=8":                                     parityRejectsAt,
	"cycle-ring overrides.body_size maximum=20":                                  parityAcceptsPast,
	"cycle-ring overrides.body_size minimum=12":                                  parityAcceptsPast,
	"cycle-ring overrides.header_size maximum=28":                                parityAcceptsPast,
	"cycle-ring overrides.header_size minimum=12":                                parityAcceptsPast,
	"decision-tree values.nodes.[].id maxLength=24":                              parityRejectsAt,
	"decision-tree values.nodes.[].parent maxLength=24":                          parityRejectsAt,
	"driver-tree overrides.body_size maximum=120":                                parityAcceptsPast,
	"driver-tree overrides.body_size minimum=6":                                  parityAcceptsPast,
	"driver-tree overrides.header_size maximum=120":                              parityAcceptsPast,
	"driver-tree overrides.header_size minimum=6":                                parityAcceptsPast,
	"dual-org-ladder overrides.name_size maximum=40":                             parityAcceptsPast,
	"dual-org-ladder overrides.name_size minimum=6":                              parityAcceptsPast,
	"dual-org-ladder overrides.org_size maximum=40":                              parityAcceptsPast,
	"dual-org-ladder overrides.org_size minimum=6":                               parityAcceptsPast,
	"dual-org-ladder overrides.title_size maximum=40":                            parityAcceptsPast,
	"dual-org-ladder overrides.title_size minimum=6":                             parityAcceptsPast,
	"exec-summary overrides.body_size maximum=40":                                parityAcceptsPast,
	"exec-summary overrides.body_size minimum=12":                                parityAcceptsPast,
	"exec-summary overrides.header_size maximum=40":                              parityAcceptsPast,
	"exec-summary overrides.header_size minimum=12":                              parityAcceptsPast,
	"hero-detail overrides.detail_size maximum=40":                               parityAcceptsPast,
	"hero-detail overrides.detail_size minimum=6":                                parityAcceptsPast,
	"hero-detail overrides.header_size maximum=60":                               parityAcceptsPast,
	"hero-detail overrides.header_size minimum=6":                                parityAcceptsPast,
	"hero-detail overrides.hero_size maximum=200":                                parityAcceptsPast,
	"hero-detail overrides.hero_size minimum=40":                                 parityAcceptsPast,
	"hero-detail overrides.label_size maximum=60":                                parityAcceptsPast,
	"hero-detail overrides.label_size minimum=6":                                 parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.body_size maximum=40":                parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.body_size minimum=6":                 parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.callout_size maximum=40":             parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.callout_size minimum=6":              parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.header_size maximum=40":              parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.header_size minimum=6":               parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.label_size maximum=40":               parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.label_size minimum=6":                parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.value_size maximum=40":               parityAcceptsPast,
	"horizontal-bar-with-callouts overrides.value_size minimum=6":                parityAcceptsPast,
	"horizontal-bar-with-callouts values.bars.[].value maximum=1e+12":            parityAcceptsPast,
	"horizontal-bar-with-callouts values.max_value maximum=1e+12":                parityAcceptsPast,
	"image-hero values.image.url maxLength=1000":                                 parityRejectsAt,
	"image-text-split overrides.body_size maximum=24":                            parityAcceptsPast,
	"image-text-split overrides.body_size minimum=12":                            parityAcceptsPast,
	"image-text-split overrides.heading_size maximum=40":                         parityAcceptsPast,
	"image-text-split overrides.heading_size minimum=14":                         parityAcceptsPast,
	"image-text-split values.image.focal_point.x maximum=1":                      parityRejectsAt,
	"image-text-split values.image.focal_point.x minimum=0":                      parityRejectsAt,
	"issue-tree values.nodes.[].id maxLength=24":                                 parityRejectsAt,
	"issue-tree values.nodes.[].parent maxLength=24":                             parityRejectsAt,
	"journey-maturity-model overrides.body_size maximum=120":                     parityAcceptsPast,
	"journey-maturity-model overrides.body_size minimum=6":                       parityAcceptsPast,
	"journey-maturity-model overrides.header_size maximum=120":                   parityAcceptsPast,
	"journey-maturity-model overrides.header_size minimum=6":                     parityAcceptsPast,
	"journey-maturity-model values.stages.[].number maximum=9":                   parityAcceptsPast,
	"journey-maturity-model values.stages.[].number minimum=1":                   parityAcceptsPast,
	"matrix-2x2 overrides.body_size maximum=120":                                 parityAcceptsPast,
	"matrix-2x2 overrides.body_size minimum=6":                                   parityAcceptsPast,
	"matrix-2x2 overrides.header_size maximum=120":                               parityAcceptsPast,
	"matrix-2x2 overrides.header_size minimum=6":                                 parityAcceptsPast,
	"matrix-2x2 overrides.label_size maximum=120":                                parityAcceptsPast,
	"matrix-2x2 overrides.label_size minimum=6":                                  parityAcceptsPast,
	"metric-list values.items maxItems=7":                                        parityRejectsAt,
	"numbered-step-strip overrides.body_size maximum=120":                        parityAcceptsPast,
	"numbered-step-strip overrides.body_size minimum=6":                          parityAcceptsPast,
	"numbered-step-strip overrides.header_size maximum=120":                      parityAcceptsPast,
	"numbered-step-strip overrides.header_size minimum=6":                        parityAcceptsPast,
	"phase-roadmap overrides.body_size maximum=120":                              parityAcceptsPast,
	"phase-roadmap overrides.body_size minimum=6":                                parityAcceptsPast,
	"phase-roadmap overrides.header_size maximum=120":                            parityAcceptsPast,
	"phase-roadmap overrides.header_size minimum=6":                              parityAcceptsPast,
	"process-flow overrides.body_size maximum=120":                               parityAcceptsPast,
	"process-flow overrides.body_size minimum=6":                                 parityAcceptsPast,
	"process-flow overrides.rows minimum=1":                                      parityAcceptsPast,
	"process-flow values.steps maxItems=8":                                       parityRejectsAt,
	"process-flow-compact overrides.body_size maximum=120":                       parityAcceptsPast,
	"process-flow-compact overrides.body_size minimum=6":                         parityAcceptsPast,
	"process-grid-2row overrides.body_size maximum=120":                          parityAcceptsPast,
	"process-grid-2row overrides.body_size minimum=6":                            parityAcceptsPast,
	"process-grid-2row overrides.header_size maximum=120":                        parityAcceptsPast,
	"process-grid-2row overrides.header_size minimum=6":                          parityAcceptsPast,
	"process-grid-2row values.row1_phases maxItems=6":                            parityRejectsAt,
	"process-grid-2row values.row1_phases minItems=3":                            parityRejectsAt,
	"process-grid-2row values.row2_phases maxItems=6":                            parityRejectsAt,
	"process-grid-2row values.row2_phases minItems=3":                            parityRejectsAt,
	"pull-quote overrides.attr_size maximum=40":                                  parityAcceptsPast,
	"pull-quote overrides.attr_size minimum=6":                                   parityAcceptsPast,
	"pull-quote overrides.quote_size maximum=80":                                 parityAcceptsPast,
	"pull-quote overrides.quote_size minimum=20":                                 parityAcceptsPast,
	"pyramid overrides.body_size maximum=120":                                    parityAcceptsPast,
	"pyramid overrides.body_size minimum=6":                                      parityAcceptsPast,
	"quote-cluster overrides.name_size maximum=40":                               parityAcceptsPast,
	"quote-cluster overrides.name_size minimum=6":                                parityAcceptsPast,
	"quote-cluster overrides.quote_size maximum=40":                              parityAcceptsPast,
	"quote-cluster overrides.quote_size minimum=6":                               parityAcceptsPast,
	"quote-cluster overrides.title_size maximum=40":                              parityAcceptsPast,
	"quote-cluster overrides.title_size minimum=6":                               parityAcceptsPast,
	"raci-matrix values.activities.[].scores maxItems=6":                         parityRejectsAt,
	"raci-matrix values.activities.[].scores minItems=2":                         parityRejectsAt,
	"radial-hub overrides.body_size maximum=20":                                  parityAcceptsPast,
	"radial-hub overrides.body_size minimum=12":                                  parityAcceptsPast,
	"radial-hub overrides.header_size maximum=24":                                parityAcceptsPast,
	"radial-hub overrides.header_size minimum=12":                                parityAcceptsPast,
	"radial-hub values.highlight maximum=8":                                      parityRejectsAt,
	"roadmap-phased overrides.body_size maximum=120":                             parityAcceptsPast,
	"roadmap-phased overrides.body_size minimum=6":                               parityAcceptsPast,
	"roadmap-phased overrides.header_size maximum=120":                           parityAcceptsPast,
	"roadmap-phased overrides.header_size minimum=6":                             parityAcceptsPast,
	"roadmap-phased values.current_phase maxLength=20":                           parityRejectsAt,
	"roadmap-phased values.workstreams.[].bars.[].end maxLength=20":              parityRejectsAt,
	"roadmap-phased values.workstreams.[].bars.[].span maximum=8":                parityRejectsAt,
	"roadmap-phased values.workstreams.[].bars.[].span minimum=1":                parityAcceptsPast,
	"roadmap-phased values.workstreams.[].bars.[].start maxLength=20":            parityRejectsAt,
	"scqa-summary overrides.body_size maximum=120":                               parityAcceptsPast,
	"scqa-summary overrides.body_size minimum=6":                                 parityAcceptsPast,
	"scqa-summary overrides.header_size maximum=120":                             parityAcceptsPast,
	"scqa-summary overrides.header_size minimum=6":                               parityAcceptsPast,
	"stat-hero overrides.context_size maximum=40":                                parityAcceptsPast,
	"stat-hero overrides.context_size minimum=6":                                 parityAcceptsPast,
	"stat-hero overrides.label_size maximum=60":                                  parityAcceptsPast,
	"stat-hero overrides.label_size minimum=6":                                   parityAcceptsPast,
	"stat-hero overrides.value_size maximum=200":                                 parityAcceptsPast,
	"stat-hero overrides.value_size minimum=40":                                  parityAcceptsPast,
	"state-shift-hub overrides.body_size maximum=20":                             parityAcceptsPast,
	"state-shift-hub overrides.body_size minimum=12":                             parityAcceptsPast,
	"state-shift-hub overrides.hub_size maximum=36":                              parityAcceptsPast,
	"state-shift-hub overrides.hub_size minimum=12":                              parityAcceptsPast,
	"state-shift-hub overrides.title_size maximum=28":                            parityAcceptsPast,
	"state-shift-hub overrides.title_size minimum=12":                            parityAcceptsPast,
	"status-board values.rag_colors.amber maxLength=16":                          parityRejectsAt,
	"status-board values.rag_colors.green maxLength=16":                          parityRejectsAt,
	"status-board values.rag_colors.red maxLength=16":                            parityRejectsAt,
	"status-board values.rows.[].statuses maxItems=5":                            parityRejectsAt,
	"status-board values.rows.[].statuses minItems=2":                            parityRejectsAt,
	"strategy-house overrides.body_size maximum=120":                             parityAcceptsPast,
	"strategy-house overrides.body_size minimum=6":                               parityAcceptsPast,
	"strategy-house overrides.header_size maximum=120":                           parityAcceptsPast,
	"strategy-house overrides.header_size minimum=6":                             parityAcceptsPast,
	"swimlane overrides.body_size maximum=120":                                   parityAcceptsPast,
	"swimlane overrides.body_size minimum=6":                                     parityAcceptsPast,
	"swimlane overrides.header_size maximum=120":                                 parityAcceptsPast,
	"swimlane overrides.header_size minimum=6":                                   parityAcceptsPast,
	"swimlane values.highlight.[] maximum=7":                                     parityRejectsAt,
	"swimlane values.highlight.[] minimum=0":                                     parityRejectsAt,
	"swimlane values.lanes.[].steps maxItems=8":                                  parityRejectsAt,
	"swimlane values.lanes.[].steps minItems=2":                                  parityRejectsAt,
	"table-highlight overrides.body_size maximum=28":                             parityAcceptsPast,
	"table-highlight overrides.body_size minimum=12":                             parityAcceptsPast,
	"table-highlight overrides.header_size maximum=28":                           parityAcceptsPast,
	"table-highlight overrides.header_size minimum=11":                           parityAcceptsPast,
	"table-highlight values.highlight_col maximum=5":                             parityRejectsAt,
	"table-highlight values.highlight_row maximum=5":                             parityRejectsAt,
	"table-highlight values.options.[].scores maxItems=6":                        parityRejectsAt,
	"table-highlight values.options.[].scores minItems=2":                        parityRejectsAt,
	"team-bios overrides.bio_size maximum=40":                                    parityAcceptsPast,
	"team-bios overrides.bio_size minimum=6":                                     parityAcceptsPast,
	"team-bios overrides.name_size maximum=40":                                   parityAcceptsPast,
	"team-bios overrides.name_size minimum=6":                                    parityAcceptsPast,
	"team-bios overrides.photo_label_size maximum=60":                            parityAcceptsPast,
	"team-bios overrides.photo_label_size minimum=6":                             parityAcceptsPast,
	"team-bios overrides.role_size maximum=40":                                   parityAcceptsPast,
	"team-bios overrides.role_size minimum=6":                                    parityAcceptsPast,
	"value-chain overrides.body_size maximum=120":                                parityAcceptsPast,
	"value-chain overrides.body_size minimum=6":                                  parityAcceptsPast,
	"value-chain overrides.header_size maximum=120":                              parityAcceptsPast,
	"value-chain overrides.header_size minimum=6":                                parityAcceptsPast,
	"waterfall-bridge overrides.body_size maximum=40":                            parityAcceptsPast,
	"waterfall-bridge overrides.body_size minimum=6":                             parityAcceptsPast,
	"waterfall-bridge overrides.header_size maximum=40":                          parityAcceptsPast,
	"waterfall-bridge overrides.header_size minimum=6":                           parityAcceptsPast,
	"waterfall-bridge overrides.label_size maximum=40":                           parityAcceptsPast,
	"waterfall-bridge overrides.label_size minimum=6":                            parityAcceptsPast,
	"waterfall-bridge overrides.value_size maximum=40":                           parityAcceptsPast,
	"waterfall-bridge overrides.value_size minimum=6":                            parityAcceptsPast,
	"waterfall-bridge values.columns.[].value maximum=1e+12":                     parityAcceptsPast,
	"waterfall-bridge values.columns.[].value minimum=-1e+12":                    parityAcceptsPast,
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
		for _, section := range []string{"values", "overrides"} {
			parityWalk(props[section], defs, section, nil, &leaves)
		}
		if parityClone(t, ex.ExemplarValues()) == nil {
			t.Logf("%s: exemplar is not a JSON object; skipped", pat.Name())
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
