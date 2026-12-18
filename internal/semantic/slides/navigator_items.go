package slides

import "strings"

// NavigatorItems are the item labels a pillars, cycle, process or framework
// slide introduces, in reading order: the pillar titles, the cycle phases, the
// process steps, and the parts of a complete named framework. A slide of any
// other kind, or a payload that does not parse, has none. The framework
// navigator reads them to find the later slides that elaborate one item.
func NavigatorItems(kind string, body map[string]any) []string {
	var out []string
	switch kind {
	case "pillars":
		if r := resolvePillars(body); r.problem == "" {
			for _, p := range r.items {
				out = append(out, p.Title)
			}
		}
	case "cycle":
		for _, it := range resolveCycle(body).Items {
			out = append(out, it.Label)
		}
	case "process":
		for _, st := range ProcessStepDetails(body) {
			out = append(out, st.Label)
		}
	case "framework":
		if FrameworkName(body) == frameworkParts {
			for _, p := range frameworkPartsList(body) {
				out = append(out, p.Name)
			}
			break
		}
		content := FrameworkContent(body)
		for _, s := range frameworkSections[FrameworkName(body)] {
			if len(content[s.key]) > 0 {
				out = append(out, s.heading)
			}
		}
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}
