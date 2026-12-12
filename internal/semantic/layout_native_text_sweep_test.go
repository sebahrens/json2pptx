package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// textFixture is a Title + Content page whose body is bodyPt over a w x h pt
// frame: the p-style page is 20pt over 900x307, midnight-blue's 18pt over 860x340.
func textFixture(bodyPt int, w, h int64) *types.TemplateAnalysis {
	ph := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Index: 1, FontSize: bodyPt * 100, FontFamily: "Arial", MaxChars: 900,
		Bounds: types.BoundingBox{X: 40 * emu, Y: 150 * emu, Width: w * emu, Height: h * emu}}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: types.BoundingBox{X: 40 * emu, Y: 30 * emu, Width: w * emu, Height: 100 * emu}}
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{
		ID: "slideLayout2", Name: "Title and Content", Tags: []string{"content"}, BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{title, ph},
	}}}
}

// slotParagraphs are the paragraphs a bound content item puts in its frame.
func slotParagraphs(c deckinput.ContentInput) []string {
	switch {
	case c.BulletsValue != nil:
		return *c.BulletsValue
	case c.BodyAndBulletsValue != nil:
		return append([]string{c.BodyAndBulletsValue.Body}, c.BodyAndBulletsValue.Bullets...)
	case c.TextValue != nil:
		return []string{*c.TextValue}
	}
	return nil
}

func labelled(items []any) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = map[string]any{"label": s}
	}
	return out
}

func plainLines(items ...string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

// Every text kind that binds into a template body must not read worse than
// its drawn form (go-slide-creator-rb3e5): a bound slide runs its body at the
// template body step and fills at least half of the placeholder, or the slide
// keeps its drawn exhibit.
func TestNativeTextBindsReadAtTheBodyStepAndFillOrStayDrawn(t *testing.T) {
	longLines := plainLines(
		"Freeze the vendor scope before the first dress rehearsal starts",
		"Clear the data backlog the migration team inherited this quarter",
		"Run the full dress rehearsal with the regional operations leads",
		"Brief the regulator on the cutover plan and the rollback criteria",
	)
	shortLines := plainLines("Laptop and access ready", "A named buddy", "First-week plan shared", "Manager on day one", "Introductions booked")
	points := func(n int) []any {
		var out []any
		for i := 1; i <= n; i++ {
			out = append(out, map[string]any{
				"lead":    fmt.Sprintf("Point %d moves the programme forward", i),
				"support": "The pilot cut cycle time in wave one and wave two confirmed it.",
			})
		}
		return out
	}
	closing := func(subtitle string, bullets []any) map[string]any {
		b := map[string]any{"title": "Endorse, appoint, mandate", "bullets": bullets}
		if subtitle != "" {
			b["subtitle"] = subtitle
		}
		return b
	}
	cases := []struct {
		name string
		kind SlideKind
		body map[string]any
	}{
		{"summary 3 support", KindExecutiveSummary, map[string]any{"title": "T", "points": points(3)}},
		{"summary 4 support", KindExecutiveSummary, map[string]any{"title": "T", "points": points(4)}},
		{"summary 2 support", KindExecutiveSummary, map[string]any{"title": "T", "points": points(2)}},
		{"next steps short", KindNextSteps, map[string]any{"title": "T", "actions": shortLines}},
		{"next steps long", KindNextSteps, map[string]any{"title": "T", "actions": longLines}},
		{"checklist short", KindChecklist, map[string]any{"title": "T", "items": labelled(shortLines)}},
		{"checklist long", KindChecklist, map[string]any{"title": "T", "items": labelled(longLines)}},
		{"agenda short", KindAgenda, map[string]any{"title": "T", "sections": plainLines("Context", "Options", "Plan", "Ask")}},
		{"agenda long", KindAgenda, map[string]any{"title": "T", "sections": longLines}},
		{"closing short", KindClosing, closing("", plainLines("Endorse the design", "Appoint the owners", "Mandate the authority", "Fund the first wave"))},
		{"closing long", KindClosing, closing("", longLines)},
		{"closing subtitle", KindClosing, closing("The committee is asked for three decisions", longLines)},
	}
	fixtures := []struct {
		name string
		a    *types.TemplateAnalysis
	}{
		{"p-style 20pt", textFixture(20, 900, 307)},
		{"midnight-blue 18pt", textFixture(18, 860, 340)},
	}
	for _, fx := range fixtures {
		cat := ImplicitKindCatalog(fx.a)
		for _, tc := range cases {
			t.Run(fx.name+"/"+tc.name, func(t *testing.T) {
				input, result := compileOne(t, tc.kind, tc.body)
				BindKindLayouts(result, input, cat)
				s := input.Slides[0]
				if s.Pattern != nil || s.ShapeGrid != nil {
					return // stays drawn: the exhibit carries the slide
				}
				bound := false
				for _, c := range s.Content {
					if c.PlaceholderID == "title" {
						continue
					}
					var box slides.SlotBox
					var found bool
					for _, l := range cat[string(tc.kind)] {
						if b, ok := l.Boxes["body"]; ok && l.LayoutID == s.LayoutID {
							box, found = b, true
						}
					}
					if !found {
						continue // a compiled content slide no layout was bound to
					}
					bound = true
					var fits bool
					var pt float64
					if c.BulletGroupsValue != nil {
						fits, pt = box.FitsGroups(c.BulletGroupsValue.Groups)
					} else {
						fits, pt = box.Fits(slotParagraphs(c))
					}
					if !fits {
						t.Errorf("bound but fills under half of the placeholder (or overflows): %s", strings.Join(slotParagraphs(c), " | "))
					}
					// A bound list's widest line spans a real share of the frame: a
					// few short lines top-left read as an empty page.
					paras := slotParagraphs(c)
					if c.BulletGroupsValue != nil {
						paras = nil
						for _, g := range c.BulletGroupsValue.Groups {
							paras = append(paras, g.Header)
						}
					}
					widest := 0.0
					for _, p := range paras {
						if w, err := textfit.MeasureLineWidth(p, "Arial", pt); err == nil {
							widest = max(widest, float64(w))
						}
					}
					if share := widest / float64(box.WidthEMU); share < 0.3 {
						t.Errorf("bound but its widest line spans %.0f%% of the frame: %s", 100*share, strings.Join(paras, " | "))
					}
					if pt < 0.85*box.Pt {
						t.Errorf("body runs at %.0fpt, under the template step %.0fpt", pt, box.Pt)
					}
					if c.FontSize != nil && *c.FontSize > box.Pt+0.01 {
						t.Errorf("font_size %.0f above the template body %.0f", *c.FontSize, box.Pt)
					}
				}
				if !bound {
					t.Logf("compiled as a plain content slide (no bound layout)")
				}
			})
		}
	}
}

// A closing slide's subtitle is not dropped when the asks are bullets
// (go-slide-creator-rb3e5): it leads them, on the compiled slide and on a
// bound one.
func TestClosingAsksKeepTheirSubtitle(t *testing.T) {
	body := map[string]any{"title": "Endorse, appoint, mandate", "subtitle": "The committee is asked for three decisions",
		"bullets": plainLines("Endorse the five design principles and the three-layer operating model", "Appoint the four global process owners for the first wave", "Mandate the Finance Design Authority to run the transition")}
	input, result := compileOne(t, KindClosing, body)
	has := func() bool {
		for _, c := range input.Slides[0].Content {
			if c.BodyAndBulletsValue != nil && c.BodyAndBulletsValue.Body == "The committee is asked for three decisions" {
				return true
			}
		}
		return false
	}
	if !has() {
		t.Fatalf("compiled closing lost its subtitle: %+v", input.Slides[0].Content)
	}
	if BindKindLayouts(result, input, ImplicitKindCatalog(textFixture(20, 900, 307))) != 1 || !has() {
		t.Fatalf("bound closing lost its subtitle: %+v", input.Slides[0])
	}
}
