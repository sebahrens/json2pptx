package semantic

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

var (
	quarterPlanName = regexp.MustCompile(`(?i)^\s*(?:(Q[1-4])(?:[- ]only)?\s+(?:plan|target|budget)|(?:plan|target|budget)\s+(Q[1-4]))(?:\s+only)?(?:\s*\([^()]+\))?\s*$`)
	quarterCategory = regexp.MustCompile(`(?i)^\s*(Q[1-4])\b`)
)

// A named quarter plan is evidence of scope only on a quarterly axis with a
// single matching category. Numeric observations, including zero, always count.
func validateScopedQuarterPlan(path string, entry map[string]any, categories, values []any, s *semDiags) {
	name, _ := entry["name"].(string)
	scope := quarterPlanName.FindStringSubmatch(name)
	if scope == nil || len(categories) != len(values) {
		return
	}
	quarter := strings.ToUpper(scope[1] + scope[2])
	inScope := -1
	var outside []string
	for i, raw := range categories {
		label, _ := raw.(string)
		match := quarterCategory.FindStringSubmatch(label)
		if match == nil {
			return // avoid inferring scope on mixed or non-quarterly axes
		}
		if strings.EqualFold(match[1], quarter) {
			if inScope >= 0 {
				return
			}
			inScope = i
		} else if values[i] != nil {
			outside = append(outside, label)
		}
	}
	if inScope < 0 || values[inScope] == nil || len(outside) == 0 {
		return
	}
	s.advisory(path, diagnostics.CodeChartScopedPlanObservations,
		fmt.Sprintf("Series %q has numeric observations outside %s (%s). Zeros are observations. If this is a %s-only target, keep the %s target of %v (with its units) in a visible insight and remove this series from the multi-quarter chart to keep the other series editable. If all periods genuinely have plan values, use a series name that describes the full scope.",
			name, quarter, strings.Join(outside, ", "), quarter, quarter, values[inScope]))
}
