package patterns

import "strings"

func init() {
	chartRules = append(chartRules, chartRule{chartType: "mekko_chart", keywords: []string{"mekko", "marimekko", "variable width composition"}, baseScore: .99, rationale: "Variable-width segments with 100% composition"}, chartRule{chartType: "combo_chart", keywords: []string{"combo chart", "dual axis", "bars and lines"}, baseScore: .99, rationale: "Bars and lines with explicit labeled units"}, chartRule{chartType: "butterfly_chart", keywords: []string{"butterfly", "tornado comparison", "mirrored bars", "population pyramid"}, baseScore: .99, rationale: "Mirrored magnitudes and shared center category labels"})
	for _, reg := range Default().List() {
		p, ok := reg.(*consultingPattern)
		if !ok || p.rationale == "" {
			continue
		}
		r := rule{pattern: p.name, keywords: p.keywords, baseScore: .99, rationale: p.rationale}
		rules = append(rules, r)
		visualNameAliases["named_pattern:"+r.pattern] = append([]string{strings.ReplaceAll(r.pattern, "-", " ")}, r.keywords...)
	}
}
func unsupportedVisualRecipe(name string) string {
	if name == "sankey" {
		return "Sankey is unsupported. Alternative recipe: use stacked_bar with one category per stage and one series per cohort to show stage composition; add a waterfall for the gains/losses between stages, retain the same cohort labels and totals, and state that individual cross-stage links are not encoded."
	}
	return ""
}
