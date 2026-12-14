package template

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/types"
)

// applyStoredNever marks the layouts the template's layout-map sidecar lists as
// never to select automatically (go-slide-creator-bmuwc), by the same policy a
// layout_hints entry with selection "never" sets. A template without a sidecar,
// or one that changed since the sidecar was written, is left as it is.
func applyStoredNever(templatePath string, layouts []types.LayoutMetadata) {
	never := layoutmapstore.CurrentNever(templatePath)
	if len(never) == 0 {
		return
	}
	for i := range layouts {
		if !neverListed(never, &layouts[i]) {
			continue
		}
		if layouts[i].Hint == nil {
			layouts[i].Hint = &types.LayoutHint{}
		} else {
			h := *layouts[i].Hint // the hint may be shared with the cached metadata
			layouts[i].Hint = &h
		}
		layouts[i].Hint.Selection = types.LayoutSelectionNever
	}
}

func neverListed(never []string, lm *types.LayoutMetadata) bool {
	for _, n := range never {
		n = strings.ToLower(strings.Join(strings.Fields(n), " "))
		if n != "" && (n == strings.ToLower(lm.ID) || n == strings.ToLower(strings.Join(strings.Fields(lm.Name), " "))) {
			return true
		}
	}
	return false
}

// layoutMapSidecarWarning says when a layout-map sidecar exists for the
// template but is ignored, so no route silently re-enables the layouts a
// reviewer excluded (go-slide-creator-48mo0). A sidecar that matches, or none
// at all, returns nil.
func layoutMapSidecarWarning(templatePath string) *types.TemplateWarning {
	f, st, err := layoutmapstore.Load(templatePath)
	where := layoutmapstore.Locate(templatePath)
	switch {
	case err != nil:
		return &types.TemplateWarning{Code: string(diagnostics.CodeTemplateLayoutmapStale),
			Message: fmt.Sprintf("the layout-map sidecar %s cannot be read (%v) and is ignored: its never-list is not in force", where, err)}
	case st == layoutmapstore.Stale:
		return &types.TemplateWarning{Code: string(diagnostics.CodeTemplateLayoutmapStale),
			Message: fmt.Sprintf("the layout-map sidecar %s was verified against other layouts than this file has and is ignored: its never-list (%d) and stored layout map (%d) are not in force; re-run onboard-template --layout-map to verify and store it again",
				where, len(f.Never), len(f.LayoutMap))}
	}
	return nil
}
