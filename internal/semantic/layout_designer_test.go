package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func shippedAnalysis(t *testing.T, name string) *types.TemplateAnalysis {
	t.Helper()
	a, err := template.Analyze("../../templates/"+name+".pptx", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// The designer templates declare no layout_hints: their picture and two-content
// pages are bound from the placeholders (go-slide-creator-4z16h). A kicker
// joins the heading line, and a column's running paragraphs count toward the
// fill of its box.
func TestDesignerTemplatesTakePictureAndProsePages(t *testing.T) {
	para := "Customers increasingly buy managed outcomes rather than individual products and expect one accountable team to coordinate service quality, resolve incidents and explain performance across the relationship. "
	column := map[string]any{"heading": "Demand is changing", "paragraphs": []any{strings.Repeat(para, 1), para}}
	cases := []struct {
		kind SlideKind
		body map[string]any
		want []string
	}{
		{KindImageCase, map[string]any{
			"title": "How we shipped", "eyebrow": "Case study", "heading": "Two waves in a weekend", "body": para,
			"image": map[string]any{"path": "hero.jpg", "alt": "Room"},
		}, []string{"Picture and Content", "Content and Picture"}},
		{KindProse2Col, map[string]any{"title": "Capacity first", "columns": []any{column, column}},
			[]string{"Two Content", "Two Content Equal", "Two Content Narrow", "Two Content Sidebar", "Two Content Right Band", "Two Content Corner", "Two Content Unequal"}},
	}
	for _, name := range []string{"atlas-multimaster", "harbor-artwork"} {
		a := shippedAnalysis(t, name)
		cat := KindLayoutCatalogFor(a)
		for _, tc := range cases {
			input, result := compileOne(t, tc.kind, tc.body)
			if BindKindLayoutsOn(result, input, cat, a) != 1 {
				t.Errorf("%s %s not bound: %+v", name, tc.kind, routeFinding(result))
				continue
			}
			lm := templateLayoutByID(a, input.Slides[0].LayoutID)
			got := lm.Name
			ok := false
			for _, w := range tc.want {
				ok = ok || strings.HasPrefix(got, w) || strings.HasPrefix(got, "Picture ") && tc.kind == KindImageCase
			}
			if !ok {
				t.Errorf("%s %s bound to %q, want one of %v", name, tc.kind, got, tc.want)
			}
		}
	}
}

// The breadth note names a designer template's unused pages and stays quiet on
// a seven-layout one (go-slide-creator-53a7v).
func TestShippedLayoutBreadthFloor(t *testing.T) {
	for name, want := range map[string]bool{"atlas-multimaster": true, "studio-rail": true, "midnight-blue": false, "warm-coral": false} {
		a := shippedAnalysis(t, name)
		kinds := make([]SlideKind, LayoutBreadthMinSlides)
		fams := make([]VisualFamily, len(kinds))
		for i := range kinds {
			kinds[i], fams[i] = KindTable, FamilyTable
		}
		res, in := drawnDeck(kinds, fams)
		NoteShippedLayoutBreadth(res, in, a)
		got := false
		for _, d := range res.Diagnostics {
			got = got || d.Code == string(diagnostics.CodeSemanticLayoutBreadthNarrow)
		}
		if got != want {
			t.Errorf("%s: breadth note raised = %v, want %v", name, got, want)
		}
	}
}

// A designer template's side-title page is its contents page: a drawn agenda
// sits there; a template without one keeps the agenda on its canvas
// (go-slide-creator-4z16h).
func TestAgendaRailPage(t *testing.T) {
	for name, want := range map[string]string{
		"atlas-multimaster": "Content Side Title",
		"studio-rail":       "Content Tall Rail",
		"harbor-artwork":    "",
		"midnight-blue":     "",
		"warm-coral":        "",
	} {
		a := shippedAnalysis(t, name)
		_, looks, _, ok := defaultNativeLooks(a)
		if !ok || len(looks) == 0 {
			t.Fatalf("%s: no canvas", name)
		}
		got := ""
		if lm := agendaRailPage(a, defaultNativeHome(looks)); lm != nil {
			got = lm.Name
		}
		if got != want {
			t.Errorf("%s: agenda page = %q, want %q", name, got, want)
		}
	}
}
