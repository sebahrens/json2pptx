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
	// Stored says per kind which layout and boxes the template's stored layout
	// map binds it to (go-slide-creator-bmuwc).
	Stored map[string]string `json:"-"`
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
				return layoutRef(&analysis.Layouts[i])
			}
		}
		return id
	}
	catalog := KindLayoutCatalogFor(analysis)
	for kind, layouts := range catalog {
		if mapped, ok := catalogKindNames[kind]; ok {
			kind = mapped
		}
		for _, l := range layouts {
			menu.addKindLayout(kind, nameOf(l.LayoutID))
		}
	}
	// The layouts outside the deck's own master family take kinds too when an
	// author names one: they join the listing by their own placeholders.
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Name == "" || layoutInCatalog(catalog, lm) {
			continue
		}
		for _, kind := range namedLayoutKinds(analysis, catalog, lm) {
			menu.addKindLayout(kind, layoutRef(lm))
		}
	}
	menu.addQuoteLayouts(analysis)
	menu.TitleOnly = titleOnlyLayoutNames(analysis)
	return menu
}

// addQuoteLayouts lists a template's own quote and statement layouts under both
// quote and big_statement: a big statement is set on the quote layout the
// template draws for one sentence, and an agent finds it here instead of
// through examine_template (go-slide-creator-8lvt3).
func (m *TemplateLayoutMenu) addQuoteLayouts(analysis *types.TemplateAnalysis) {
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Name == "" || lm.Synthesized || !(hasTag(lm, "quote") || hasTag(lm, "statement")) {
			continue
		}
		if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
			continue
		}
		for _, kind := range []string{string(KindQuote), string(KindBigStatement)} {
			m.addKindLayout(kind, layoutRef(lm))
		}
	}
}

func (m *TemplateLayoutMenu) addKindLayout(kind, name string) {
	if m.ByKind == nil {
		m.ByKind = map[string][]string{}
	}
	if !slices.Contains(m.ByKind[kind], name) {
		m.ByKind[kind] = append(m.ByKind[kind], name)
	}
}

// titleOnlyLayoutNames are the layouts that hold a title and nothing else.
func titleOnlyLayoutNames(analysis *types.TemplateAnalysis) []string {
	var names []string
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
			continue
		}
		name := layoutRef(lm)
		if s := shapeOf(lm); s.title == 1 && s.other == 0 && s.image+s.chart+s.table+len(s.bodies) == 0 && name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// layoutInCatalog reports whether the catalog binds the layout to any kind.
func layoutInCatalog(cat slides.KindLayouts, lm *types.LayoutMetadata) bool {
	for _, layouts := range cat {
		for _, l := range layouts {
			if l.Matches(lm.ID) || (lm.Name != "" && l.Matches(lm.Name)) {
				return true
			}
		}
	}
	return false
}

// NamedLayoutCatalog is what one template layout earns from its placeholders,
// as a catalog of that layout alone: the bindings an author gets by naming it
// in a slide's `layout`, on any master (go-slide-creator-0asdh). Nil when the
// layout takes no kind.
func NamedLayoutCatalog(analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) slides.KindLayouts {
	if analysis == nil || lm == nil {
		return nil
	}
	id := lm.ID
	return ImplicitKindCatalogWithin(analysis, func(x types.LayoutMetadata) bool { return x.ID == id })
}

// NamedLayoutKinds lists the DeckSpec kinds a slide takes on one layout of the
// template, derived from the layout's placeholders, sorted. A layout the deck's
// catalog binds lists the kinds it is bound to.
func NamedLayoutKinds(analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) []string {
	return namedLayoutKinds(analysis, KindLayoutCatalogFor(analysis), lm)
}

func namedLayoutKinds(analysis *types.TemplateAnalysis, catalog slides.KindLayouts, lm *types.LayoutMetadata) []string {
	var kinds []string
	note := func(kind string) {
		if mapped, ok := catalogKindNames[kind]; ok {
			kind = mapped
		}
		if !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	if layoutInCatalog(catalog, lm) {
		for kind, layouts := range catalog {
			if slices.ContainsFunc(layouts, func(l slides.KindLayout) bool { return l.Matches(lm.ID) || (lm.Name != "" && l.Matches(lm.Name)) }) {
				note(kind)
			}
		}
	}
	// Naming the layout also takes every kind its boxes hold that the deck's own
	// catalog leaves drawn (pillars on a layout bound to comparison).
	for kind, layouts := range NamedLayoutCatalog(analysis, lm) {
		if len(layouts) > 0 {
			note(kind)
		}
	}
	sort.Strings(kinds)
	return kinds
}

// LayoutKinds maps each template layout id to the DeckSpec kinds a slide takes
// on it, derived from the layout's placeholders (and the template's hints), so
// every layout of every master is listed, not only the deck's own family
// (go-slide-creator-0asdh).
func LayoutKinds(analysis *types.TemplateAnalysis) map[string][]string {
	if analysis == nil {
		return nil
	}
	catalog := KindLayoutCatalogFor(analysis)
	out := make(map[string][]string, len(analysis.Layouts))
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if kinds := namedLayoutKinds(analysis, catalog, lm); len(kinds) > 0 {
			out[lm.ID] = kinds
		}
	}
	return out
}
