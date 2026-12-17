package semantic

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

var (
	quarterPlanName      = regexp.MustCompile(`(?i)^\s*(?:(Q[1-4])(?:[- ]only)?\s+(?:plan|target|budget)|(?:plan|target|budget)\s+(Q[1-4]))(?:\s+only)?(?:\s*\([^()]+\))?\s*$`)
	annotationPlanValue  = regexp.MustCompile(`(?i)[\s:=–—]+\s*(?:[$€£¥]\s*|(?:USD|EUR|GBP|CHF|JPY|CAD|AUD)\s+)?[+-]?\d[\d,.]*(?:\s*(?:%|[KMBT]|million|billion))?\s*$`)
	parenthesizedQuarter = regexp.MustCompile(`(?i)\((Q[1-4])\)`)
	quarterCategory      = regexp.MustCompile(`(?i)^\s*(Q[1-4])\b`)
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
	inScope := quarterCategoryIndex(categories, quarter)
	if inScope < 0 || values[inScope] == nil {
		return
	}
	var outside []string
	for i, raw := range categories {
		if i != inScope && values[i] != nil {
			label, _ := raw.(string)
			outside = append(outside, label)
		}
	}
	if len(outside) == 0 {
		return
	}
	s.advisory(path, diagnostics.CodeChartScopedPlanObservations,
		fmt.Sprintf("Series %q has numeric observations outside %s (%s). Zeros are observations. If this is a %s-only target, keep the %s target of %v (with its units) in a visible insight and remove this series from the multi-quarter chart to keep the other series editable. If all periods genuinely have plan values, use a series name that describes the full scope.",
			name, quarter, strings.Join(outside, ", "), quarter, quarter, values[inScope]))
}

// quarterCategoryIndex finds a single matching quarter on a quarterly axis.
// Mixed axes and repeating quarter labels make the intended scope ambiguous.
func quarterCategoryIndex(categories []any, quarter string) int {
	index := -1
	for i, raw := range categories {
		label, _ := raw.(string)
		match := quarterCategory.FindStringSubmatch(label)
		if match == nil {
			return -1
		}
		if strings.EqualFold(match[1], quarter) {
			if index >= 0 {
				return -1
			}
			index = i
		}
	}
	return index
}

func validateScopedQuarterPlanAnnotations(path string, data map[string]any, categories []any, s *semDiags) {
	if len(categories) < 2 {
		return
	}
	annotations, _ := data["annotations"].([]any)
	for i, raw := range annotations {
		ann, _ := raw.(map[string]any)
		if ann["kind"] != "reference_line" || ann["axis"] == "x" {
			continue
		}
		label, _ := ann["label"].(string)
		name := annotationPlanValue.ReplaceAllString(label, "")
		name = parenthesizedQuarter.ReplaceAllString(name, "$1")
		scope := quarterPlanName.FindStringSubmatch(name)
		if scope == nil {
			continue
		}
		quarter := strings.ToUpper(scope[1] + scope[2])
		if quarterCategoryIndex(categories, quarter) < 0 {
			continue
		}
		s.advisory(fmt.Sprintf("%s.annotations[%d]", path, i), diagnostics.CodeChartScopedPlanObservations,
			fmt.Sprintf("Reference line %q spans multiple quarters. If it represents a %s-only plan, remove the full-width line and put the target with its units in a visible insight to keep the actuals chart editable. If picture output is acceptable, use a point callout anchored to %s. If the benchmark applies across quarters, state that scope explicitly in the label.", label, quarter, quarter))
	}
}
