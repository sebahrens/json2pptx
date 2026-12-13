package template

import (
	"strings"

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
