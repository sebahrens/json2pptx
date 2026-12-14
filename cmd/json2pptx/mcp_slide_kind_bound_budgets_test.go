package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func titleBudgetOf(t *testing.T, k semantic.SlideKind, m templateTextBudgets) slideKindBudget {
	t.Helper()
	for _, b := range slideKindBudgets(k, m) {
		if b.Field == "title" {
			return b
		}
	}
	t.Fatalf("%s reports no title budget", k)
	return slideKindBudget{}
}

// A kind a template binds to a layout with a narrower title frame than its
// content layout reports that frame's budget, and names the layout
// (go-slide-creator-e9p5o); a kind with no bound layout, or one whose frames
// hold more, keeps the content layout's.
func TestSlideKindTitleBudgetFollowsTheBoundLayout(t *testing.T) {
	content := measuredTextBudget{MaxChars: 85, PerLine: 43, Lines: 2}
	m := templateTextBudgets{Title: map[string]measuredTextBudget{budgetRoleContent: content}}
	m.Bound = map[string]boundTitleBudget{
		string(semantic.KindAgenda):    {Budget: measuredTextBudget{MaxChars: 35, PerLine: 18, Lines: 2}, Layouts: []string{"slideLayout7", "slideLayout9"}},
		string(semantic.KindPlainList): {Budget: measuredTextBudget{MaxChars: 120, PerLine: 60, Lines: 2}, Layouts: []string{"slideLayout3"}},
	}
	got := titleBudgetOf(t, semantic.KindAgenda, m)
	if got.MaxChars != 35 || got.MaxCharsPerLine != 18 || !strings.Contains(got.Note, "slideLayout7, slideLayout9") {
		t.Errorf("agenda title budget = %+v, want the bound layouts' 35 chars and their ids", got)
	}
	if got := titleBudgetOf(t, semantic.KindPlainList, m); got.MaxChars != 85 || got.Note != "" {
		t.Errorf("a wider bound layout must not widen the budget: %+v", got)
	}
	if got := titleBudgetOf(t, semantic.KindComparison, m); got.MaxChars != 85 || got.Note != "" {
		t.Errorf("an unbound kind keeps the content layout's budget: %+v", got)
	}
	// Without a named template there is no Bound: the tightest-across-shipped
	// value is untouched.
	m.Bound = nil
	if got := titleBudgetOf(t, semantic.KindAgenda, m); got.MaxChars != 85 {
		t.Errorf("template-less budget = %+v, want 85", got)
	}
}

// On a shipped template the bound layouts hold at least what the content
// layout does, so naming the template changes no title budget there; the
// bound budgets are measured from the template's own title frames.
func TestBoundTitleBudgetsAreMeasuredFromTheTemplate(t *testing.T) {
	analysis, err := getOrAnalyzeTemplate(testutil.TemplatePath("midnight-blue"), newBudgetTemplateCache())
	if err != nil {
		t.Fatal(err)
	}
	plain := measureTemplateBudgets(analysis)
	bound := measureOnTemplate(analysis)
	if len(bound.Bound) == 0 {
		t.Fatal("midnight-blue binds kinds to layouts: expected bound title budgets")
	}
	for k, b := range bound.Bound {
		if b.Budget.MaxChars <= 0 || len(b.Layouts) == 0 {
			t.Errorf("%s: empty bound budget %+v", k, b)
		}
	}
	for _, k := range semantic.AllSlideKinds() {
		a, b := plain, bound
		if x, y := titleChars(k, a), titleChars(k, b); x != y {
			t.Errorf("%s: title budget %d on the canonical layout, %d with bound layouts: midnight-blue's bound layouts are not narrower", k, x, y)
		}
	}
}

func titleChars(k semantic.SlideKind, m templateTextBudgets) int {
	for _, b := range slideKindBudgets(k, m) {
		if b.Field == "title" {
			return b.MaxChars
		}
	}
	return 0
}
