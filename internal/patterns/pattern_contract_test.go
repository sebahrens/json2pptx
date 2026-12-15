package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

// recommendCase is one intent a pattern must surface for in Recommend.
type recommendCase struct {
	name   string
	intent string
	hints  *ContentHints
}

// assertRecommended asserts that for every case the named pattern appears in
// the top five Recommend candidates of the default registry.
func assertRecommended(t *testing.T, pattern string, cases []recommendCase) {
	t.Helper()
	reg := Default()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := Recommend(reg, tc.intent, tc.hints, 5)
			for _, c := range result.Candidates {
				if c.PatternName == pattern {
					return
				}
			}
			t.Errorf("expected %s in recommendations for intent %q; got %+v", pattern, tc.intent, result.Candidates)
		})
	}
}

// topCase is one intent whose first Recommend candidate must be the wanted
// pattern.
type topCase struct {
	intent string
	hints  *ContentHints
	want   string
}

// assertTopRecommended asserts that for every case the wanted pattern is the
// first Recommend candidate of the default registry.
func assertTopRecommended(t *testing.T, cases []topCase) {
	t.Helper()
	for _, tc := range cases {
		res := Recommend(Default(), tc.intent, tc.hints, 5)
		if len(res.Candidates) == 0 || res.Candidates[0].PatternName != tc.want {
			t.Errorf("intent %q: top = %v, want %s", tc.intent, res.Candidates, tc.want)
		}
	}
}

// topCases turns intents that share one wanted pattern and no hints into
// topCase values.
func topCases(want string, intents ...string) []topCase {
	cases := make([]topCase, len(intents))
	for i, intent := range intents {
		cases[i] = topCase{intent: intent, want: want}
	}
	return cases
}

// assertValidateResult is the shared tail of the table-driven Validate tests:
// either no error, or an error containing wantErr.
func assertValidateResult(t *testing.T, err error, wantNoErr bool, wantErr string) {
	t.Helper()
	if wantNoErr {
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("error %q does not contain %q", err.Error(), wantErr)
	}
}

// pinnedPatternVersions is the Version() of every registered pattern (bead
// s4ptm; it holds what the per-pattern *_Registration and metadata tests
// pinned). A version bump must update its entry on purpose, and a new pattern
// must add one: TestPatternContract fails for a registered pattern with no
// entry.
var pinnedPatternVersions = map[string]int{
	"agenda":                       1,
	"agenda-with-images":           1,
	"arch-stack":                   1,
	"before-after":                 1,
	"before-after-compact":         1,
	"bmc-canvas":                   1,
	"capability-heatmap":           1,
	"card-grid":                    2,
	"chart-insights-split":         1,
	"checklist":                    1,
	"comparison-2col":              1,
	"concentric-rings":             1,
	"contact-directory":            1,
	"cycle-figure-eight":           1,
	"cycle-intake":                 1,
	"cycle-nodes":                  1,
	"cycle-ring":                   1,
	"decision-tree":                1,
	"driver-tree":                  1,
	"dual-org-ladder":              1,
	"exec-summary":                 1,
	"fishbone-framework":           1,
	"framework-grid":               1,
	"hero-detail":                  2,
	"horizontal-bar-with-callouts": 1,
	"icon-row":                     2,
	"image-hero":                   1,
	"image-text-split":             1,
	"ipo-flow":                     1,
	"issue-tree":                   1,
	"org-chart":                    1,
	"journey-maturity-model":       1,
	"maturity-ladder":              1,
	"kpi-2up":                      2,
	"kpi-3up":                      2,
	"kpi-4up":                      2,
	"kpi-5up":                      2,
	"kpi-6up":                      2,
	"kpi-inline":                   2,
	"labeled-rows":                 1,
	"matrix-2x2":                   2,
	"metric-list":                  1,
	"next-steps":                   1,
	"numbered-step-strip":          1,
	"numeric-heatmap":              1,
	"pestel-framework":             1,
	"phase-roadmap":                1,
	"process-flow":                 1,
	"process-flow-compact":         1,
	"process-grid-2row":            1,
	"progress-list":                1,
	"prose-2col":                   1,
	"pull-quote":                   2,
	"pyramid":                      1,
	"quote-cluster":                1,
	"raci-matrix":                  1,
	"radial-hub":                   1,
	"risk-heatmap":                 1,
	"roadmap-phased":               1,
	"scqa-summary":                 1,
	"sources-list":                 1,
	"spectrum":                     1,
	"iceberg":                      1,
	"layer-flow":                   1,
	"stakeholder-map":              1,
	"stat-hero":                    1,
	"state-shift-hub":              1,
	"status-board":                 1,
	"strategy-house":               1,
	"stylish-panels":               1,
	"swimlane":                     1,
	"table-highlight":              1,
	"talent-nine-box":              1,
	"team-bios":                    2,
	"text-sidebar":                 1,
	"three-horizons":               1,
	"timeline-horizontal":          1,
	"timeline-vertical":            1,
	"value-chain":                  1,
	"venn-framework":               1,
	"waterfall-bridge":             1,
}

// TestPatternContract runs the checks every registered pattern must satisfy.
// It replaces the per-pattern *_Registration tests, the non-empty halves of
// the *_Taxonomy tests and the schema_valid_json_schema subtests that were
// cloned across pattern test files (pattern-specific taxonomy values stay in
// the pattern's own test).
func TestPatternContract(t *testing.T) {
	reg := Default()
	for _, p := range reg.List() {
		t.Run(p.Name(), func(t *testing.T) {
			t.Run("registration", func(t *testing.T) {
				got, ok := reg.Get(p.Name())
				if !ok {
					t.Fatalf("%s is not resolvable by its own name in the default registry", p.Name())
				}
				if got.Name() != p.Name() {
					t.Errorf("Name() = %q, want %q", got.Name(), p.Name())
				}
				if p.UseWhen() == "" || p.NotWhen() == "" || p.Description() == "" || p.CellsHint() == "" {
					t.Errorf("UseWhen()/NotWhen()/Description()/CellsHint() must be non-empty (D6)")
				}
			})

			t.Run("schema_valid_json_schema", func(t *testing.T) {
				s := p.Schema()
				if s == nil {
					t.Fatal("Schema() returned nil")
				}
				data, err := json.MarshalIndent(s, "", "  ")
				if err != nil {
					t.Fatalf("Schema marshal: %v", err)
				}
				var m map[string]any
				if err := json.Unmarshal(data, &m); err != nil {
					t.Fatalf("Schema unmarshal: %v", err)
				}
				if m["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
					t.Errorf("missing $schema draft 2020-12")
				}
				if m["type"] != "object" {
					t.Errorf("root type = %v, want object", m["type"])
				}
			})

			t.Run("taxonomy", func(t *testing.T) {
				tx := p.Taxonomy()
				if tx.Category == "" || tx.DensityClass == "" || tx.AccentWeight == "" {
					t.Errorf("taxonomy fields must be populated: %+v", tx)
				}
				if len(tx.NarrativeRole) == 0 {
					t.Errorf("narrative role must have at least one value")
				}
				if len(tx.PairsWith) == 0 {
					t.Errorf("PairsWith must have at least one sibling")
				}
				for _, sib := range tx.PairsWith {
					// "chart" is a content type hero-detail pairs with, not a pattern.
					if _, ok := reg.Get(sib); !ok && sib != "chart" {
						t.Errorf("PairsWith names unregistered pattern %q", sib)
					}
				}
			})
		})
	}

	for _, p := range reg.List() {
		if _, ok := pinnedPatternVersions[p.Name()]; !ok {
			t.Errorf("%s is registered but has no entry in pinnedPatternVersions", p.Name())
		}
	}
	for name, want := range pinnedPatternVersions {
		p, ok := reg.Get(name)
		if !ok {
			t.Errorf("pinned pattern %q is not registered", name)
			continue
		}
		if p.Version() != want {
			t.Errorf("%s Version() = %d, want %d", name, p.Version(), want)
		}
	}
}
