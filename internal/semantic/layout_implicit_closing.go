package semantic

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// closingLayoutWords mark a layout's display name as the deck's ending page.
var closingLayoutWords = []string{"ending", "closing", "thank", "goodbye", "farewell"}

// implicitClosingBindings binds a closing slide to the template's own ending
// layout (go-slide-creator-cppu2): a title-family layout (tagged closing, or
// tagged title-slide with a name that says it ends a deck; a title and at most
// one text placeholder). Without one the generator picks a body layout and the
// subtitle lands as a lone bullet under the title. The slide's subtitle keeps
// its slot name: where the layout has no subtitle placeholder the generator
// joins it to the title.
func implicitClosingBindings(analysis *types.TemplateAnalysis, onPrimary func(types.LayoutMetadata) bool, cat slides.KindLayouts) slides.KindLayouts {
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if !onPrimary(*lm) || (lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever)) {
			continue
		}
		tagged := hasTag(lm, "closing") || hasTag(lm, "thank-you")
		named := false
		lower := strings.ToLower(lm.Name)
		for _, w := range closingLayoutWords {
			named = named || strings.Contains(lower, w)
		}
		if !tagged && !(named && hasTag(lm, "title-slide")) {
			continue
		}
		s := shapeOf(lm)
		if s.title != 1 || s.other > 0 || s.image+s.chart+s.table > 0 || len(s.bodies) > 1 {
			continue
		}
		l := slides.KindLayout{
			LayoutID: lm.ID, Slots: map[string]int{"title": 0, "subtitle": 0}, Names: []string{lm.ID, lm.Name},
			Variant: variantName(lm.Name), Implicit: true,
		}
		if len(s.bodies) == 1 {
			l = actualSlot(l, "subtitle", s.bodies[0].ID)
		}
		if cat == nil {
			cat = slides.KindLayouts{}
		}
		cat["closing"] = append(cat["closing"], l)
	}
	return cat
}
