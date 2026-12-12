package semantic

import (
	"cmp"
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The column kinds (a comparison on a heading-over-text layout, prose_2col on
// two bodies) follow the same rule per column as the lists: the type at the
// template body step and at least half of each column frame filled, or the
// slide stays drawn (go-slide-creator-rb3e5).
func TestNativeColumnTextFillsOrStaysDrawn(t *testing.T) {
	comparison := func(n int) map[string]any {
		var items []any
		for i := 1; i <= n; i++ {
			items = append(items, fmt.Sprintf("Point %d with enough words to wrap on the line", i))
		}
		return map[string]any{"title": "Build or buy", "columns": []any{
			map[string]any{"header": "Build", "items": items},
			map[string]any{"header": "Buy", "items": items},
		}}
	}
	prose := map[string]any{"title": "Where we stand", "columns": []any{
		map[string]any{"heading": "Where we are", "paragraphs": plainLines("Three waves are delivered.", "Cutovers stayed inside the window.")},
		map[string]any{"heading": "What is left", "paragraphs": plainLines("The regulated waves need a longer rehearsal.")},
	}}
	cases := []struct {
		name string
		kind SlideKind
		body map[string]any
	}{
		{"comparison 4 items", KindComparison, comparison(4)},
		{"comparison 2 items", KindComparison, comparison(2)},
		{"prose 2 columns", KindProse2Col, prose},
	}
	for fname, fx := range map[string]*types.TemplateAnalysis{"two-body": implicitFixture(), "headed": headedFixture()} {
		cat := ImplicitKindCatalog(fx)
		for _, tc := range cases {
			t.Run(fname+"/"+tc.name, func(t *testing.T) {
				input, result := compileOne(t, tc.kind, tc.body)
				BindKindLayouts(result, input, cat)
				s := input.Slides[0]
				if s.Pattern != nil || s.ShapeGrid != nil {
					return // stays drawn
				}
				for _, c := range s.Content {
					for _, l := range cat[string(tc.kind)] {
						if l.LayoutID != s.LayoutID {
							continue
						}
						for slot, box := range l.Boxes {
							if cmp.Or(l.Actual[slot], slot) != c.PlaceholderID {
								continue
							}
							var fits bool
							var pt float64
							if c.BulletGroupsValue != nil {
								fits, pt = box.FitsGroups(c.BulletGroupsValue.Groups)
							} else {
								fits, pt = box.Fits(slotParagraphs(c))
							}
							if !fits || pt < 0.85*box.Pt {
								t.Errorf("column %q bound at %.0fpt (template %.0fpt), fits=%v", c.PlaceholderID, pt, box.Pt, fits)
							}
						}
					}
				}
			})
		}
	}
}
