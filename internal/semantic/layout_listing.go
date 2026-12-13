package semantic

import (
	"slices"
	"sort"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TemplateLayoutMenu is what a slide's `layout` field accepts on one template
// beyond the kind's own compositions (go-slide-creator-0asdh): the template's
// own layouts a slide of a kind can bind to (by display name or layout id), and
// the title-only layouts any pattern-drawn slide can sit on.
type TemplateLayoutMenu struct {
	// ByKind maps a kind to the display names of the layouts a slide of that
	// kind binds to, hinted or derived from the layout's placeholders.
	ByKind map[string][]string `json:"by_kind,omitempty"`
	// TitleOnly are the layouts that hold a title and nothing else: a
	// pattern-drawn slide of any kind is drawn on one, its artwork showing.
	TitleOnly []string `json:"title_only,omitempty"`
}

// catalogKindNames maps the catalog's internal kinds to the DeckSpec kind an
// author writes.
var catalogKindNames = map[string]string{
	"closing_asks":             "closing",
	slides.AgendaSubtitledKind: "agenda",
}

// TemplateLayoutsFor lists the template layouts a slide's `layout` can name.
func TemplateLayoutsFor(analysis *types.TemplateAnalysis) TemplateLayoutMenu {
	var menu TemplateLayoutMenu
	if analysis == nil {
		return menu
	}
	nameOf := func(id string) string {
		for i := range analysis.Layouts {
			if analysis.Layouts[i].ID == id && analysis.Layouts[i].Name != "" {
				return analysis.Layouts[i].Name
			}
		}
		return id
	}
	for kind, layouts := range KindLayoutCatalogFor(analysis) {
		if mapped, ok := catalogKindNames[kind]; ok {
			kind = mapped
		}
		for _, l := range layouts {
			name := nameOf(l.LayoutID)
			if menu.ByKind == nil {
				menu.ByKind = map[string][]string{}
			}
			if !slices.Contains(menu.ByKind[kind], name) {
				menu.ByKind[kind] = append(menu.ByKind[kind], name)
			}
		}
	}
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
			continue
		}
		if s := shapeOf(lm); s.title == 1 && s.other == 0 && s.image+s.chart+s.table+len(s.bodies) == 0 && lm.Name != "" && !slices.Contains(menu.TitleOnly, lm.Name) {
			menu.TitleOnly = append(menu.TitleOnly, lm.Name)
		}
	}
	sort.Strings(menu.TitleOnly)
	return menu
}
