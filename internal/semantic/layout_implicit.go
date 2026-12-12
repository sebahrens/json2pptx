package semantic

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Implicit layout bindings (go-slide-creator-x6csu).
//
// A template that carries no layout_hints entry for a kind still has layouts
// whose placeholders say what they hold: a title with a chart placeholder is a
// chart layout, a title with two bodies is a two-column layout. The catalog
// below derives the bindings onboard-template would write, from the
// placeholders alone, for the kinds listed in implicitKinds. A kind is listed
// only where its content then lands in a real placeholder with the template's
// own type sizes and the render reads at least as well as the drawn pattern.
// An explicit hint for a kind always wins: implicit layouts are added only for
// a kind the hints leave without a layout.

// implicitKinds is the set of kinds that bind without hints.
var implicitKinds = map[string]bool{
	// comparison stays drawn: its header rules and highlight read as an
	// exhibit, the plain two-column body does not (x6csu renders).
	"comparison":        false,
	"executive_summary": true,
	"chart_insight":     true,
	"table":             true,
	"image_case":        true,
}

// implicitShape counts the content placeholders of one layout.
type implicitShape struct {
	title, image, chart, table int
	bodies                     []types.PlaceholderInfo
	other                      int
}

func shapeOf(lm *types.LayoutMetadata) implicitShape {
	var s implicitShape
	for _, ph := range lm.Placeholders {
		switch {
		case ph.Type == types.PlaceholderOther, ph.Role == types.PlaceholderRoleFooter,
			ph.Role == types.PlaceholderRolePageNumber, ph.Role == types.PlaceholderRoleDate:
			continue
		case ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle:
			s.title++
		case ph.Type == types.PlaceholderImage || ph.Role == types.PlaceholderRoleImage:
			s.image++
		case ph.Type == types.PlaceholderChart || ph.Role == types.PlaceholderRoleChart:
			s.chart++
		case ph.Type == types.PlaceholderTable:
			s.table++
		case ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent:
			if ph.Role == "" || ph.Role == types.PlaceholderRoleBody {
				s.bodies = append(s.bodies, ph)
			} else {
				s.other++
			}
		default:
			s.other++
		}
	}
	sort.SliceStable(s.bodies, func(a, b int) bool { return s.bodies[a].Index < s.bodies[b].Index })
	return s
}

// variantName reports a display name that marks an alternate of another
// layout; such layouts are tried after the base ones.
func variantName(name string) bool {
	n := " " + strings.ToLower(name) + " "
	for _, w := range []string{" dark ", " alt ", " alternate ", " inverse ", " inverted ", " variant ", " light "} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// ImplicitKindCatalog derives kind bindings from the layouts' placeholders. It
// returns nil when the analysis holds none.
func ImplicitKindCatalog(analysis *types.TemplateAnalysis) slides.KindLayouts {
	if analysis == nil {
		return nil
	}
	var cat slides.KindLayouts
	add := func(kind string, l slides.KindLayout) {
		if !implicitKinds[kind] {
			return
		}
		if cat == nil {
			cat = slides.KindLayouts{}
		}
		cat[kind] = append(cat[kind], l)
	}
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
			continue
		}
		switch lm.CanonicalType {
		case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing, types.CanonicalLayoutBlank:
			continue
		}
		s := shapeOf(lm)
		if s.title != 1 || s.other > 0 {
			continue
		}
		kinds, l := implicitBinding(lm, s)
		for _, kind := range kinds {
			add(kind, l)
		}
	}
	if cat != nil {
		slides.SortedKindLayouts(cat)
	}
	return cat
}

// implicitBinding is the kind bindings one layout earns from its placeholder
// shape: the kinds it serves and the layout entry they share. It returns no
// kinds when the shape matches none.
func implicitBinding(lm *types.LayoutMetadata, s implicitShape) ([]string, slides.KindLayout) {
	base := slides.KindLayout{
		LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: []string{lm.ID, lm.Name},
		Variant: variantName(lm.Name), Implicit: true,
	}
	with := func(slots ...string) slides.KindLayout {
		l := base
		l.Slots = map[string]int{"title": 0}
		for _, n := range slots {
			l.Slots[n] = 0
		}
		return l
	}
	switch {
	case s.chart == 1 && s.table == 0 && s.image == 0 && len(s.bodies) <= 1:
		l := with("chart")
		if len(s.bodies) == 1 {
			l.Slots["body"] = s.bodies[0].MaxChars
			l.Actual = map[string]string{"body": s.bodies[0].ID}
		}
		l = actualSlot(l, "chart", firstID(lm, types.PlaceholderChart))
		return []string{"chart_insight"}, l
	case s.table == 1 && s.chart == 0 && s.image == 0 && len(s.bodies) <= 1:
		return []string{"table"}, actualSlot(with("table"), "table", firstID(lm, types.PlaceholderTable))
	case s.image == 1 && s.chart == 0 && s.table == 0 && len(s.bodies) == 1:
		l := with("image", "body")
		l.Slots["body"] = s.bodies[0].MaxChars
		l.Actual = map[string]string{"body": s.bodies[0].ID}
		l = actualSlot(l, "image", firstID(lm, types.PlaceholderImage))
		return []string{"image_case"}, l
	case s.image+s.chart+s.table == 0 && len(s.bodies) >= 2:
		l := with()
		for c, ph := range s.bodies {
			slot := "body"
			if c > 0 {
				slot = "body_" + strconv.Itoa(c+1)
			}
			l.Slots[slot] = ph.MaxChars
			if slot != ph.ID {
				if l.Actual == nil {
					l.Actual = map[string]string{}
				}
				l.Actual[slot] = ph.ID
			}
		}
		return []string{"comparison", "executive_summary"}, l
	}
	return nil, base
}

func actualSlot(l slides.KindLayout, slot, id string) slides.KindLayout {
	if id == "" || id == slot {
		return l
	}
	if l.Actual == nil {
		l.Actual = map[string]string{}
	}
	l.Actual[slot] = id
	return l
}

func firstID(lm *types.LayoutMetadata, t types.PlaceholderType) string {
	for _, ph := range lm.Placeholders {
		if ph.Type == t {
			return ph.ID
		}
	}
	for _, ph := range lm.Placeholders {
		if string(ph.Role) == string(t) {
			return ph.ID
		}
	}
	return ""
}

// MergeKindCatalogs adds the implicit layouts of every kind the explicit
// catalog leaves without one.
func MergeKindCatalogs(explicit, implicit slides.KindLayouts) slides.KindLayouts {
	for kind, ls := range implicit {
		if len(explicit[kind]) > 0 {
			continue
		}
		if explicit == nil {
			explicit = slides.KindLayouts{}
		}
		explicit[kind] = slices.Clone(ls)
	}
	return explicit
}
