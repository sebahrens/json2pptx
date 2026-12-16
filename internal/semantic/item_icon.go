package semantic

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/svggen/icons"
)

// itemIconLists are the per-kind lists whose items may carry an `icon`
// (go-slide-creator-46x5y): a bundled icon name, <name> or <set>:<name>.
var itemIconLists = map[SlideKind][]string{
	KindProcess:     {"steps"},
	KindPillars:     {"pillars"},
	KindKPISnapshot: {"kpis", "metrics"},
}

// validateItemIcons reports an item icon that names no bundled icon, with the
// nearest names as did_you_mean. An item that also has an image is checked too:
// the picture wins, but a misspelt name is still an authoring error.
func validateItemIcons(path string, slide SlideSpec, s *semDiags) {
	for _, field := range itemIconLists[slide.Kind] {
		list, _ := slide.Body[field].([]any)
		for i, e := range list {
			m, ok := e.(map[string]any)
			if !ok {
				continue
			}
			v, present := m["icon"]
			if !present {
				continue
			}
			p := fmt.Sprintf("%s.%s[%d].icon", path, field, i)
			name, isString := v.(string)
			if !isString || name == "" {
				s.hard(p, diagnostics.CodeIconBundledNameUnknown, "icon must be a bundled icon name such as \"rocket\" or \"filled:rocket\" (list_icons lists them)")
				continue
			}
			if icons.Exists(name) {
				continue
			}
			d := diagnostics.Diagnostic{
				Code: diagnostics.CodeIconBundledNameUnknown, Path: p, Severity: diagnostics.SeverityError,
				Message: fmt.Sprintf("icon %q is not a bundled icon name; the item would draw without it (list_icons lists the names, installed <set>:<name> sets included)", name),
			}
			if sug := icons.Suggest(name, 3); len(sug) > 0 {
				d.Message = fmt.Sprintf("icon %q is not a bundled icon name; did you mean %q?", name, sug[0])
				d.Fix = &diagnostics.Fix{Kind: "replace_value", Params: map[string]any{"from": name, "to": sug[0], "did_you_mean": sug[0], "suggestions": sug}}
			}
			s.out = append(s.out, d)
		}
	}
}
