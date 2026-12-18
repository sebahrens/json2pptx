package main

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Budgets on the layout a kind binds (go-slide-creator-e9p5o).
//
// A kind's title budget is measured on the template's canonical content layout.
// A kind that binds a layout of the template (a designer's agenda or plain-list
// layout, whose title frame is narrower than the content layout's) is placed
// there when its title fits, so a title written to the content layout's budget
// wraps or drops the slide to the drawn route. When a template is named the
// title budget of such a kind is the tightest of its bound layouts' title
// frames and the canonical one; without a template it stays the tightest
// across the shipped templates.

// boundTitleBudget is a kind's title budget on the layouts it binds.
type boundTitleBudget struct {
	Budget   measuredTextBudget
	LayoutID string
}

// measureBoundTitleBudgets measures, per kind the template binds to layouts
// with a visible title frame, the title budget of those frames.
func measureBoundTitleBudgets(analysis *types.TemplateAnalysis) map[string]boundTitleBudget {
	out := map[string]boundTitleBudget{}
	for kind, layouts := range semantic.KindLayoutCatalogFor(analysis) {
		role := budgetRoleForKind(semantic.SlideKind(kind))
		if role == "" {
			continue
		}
		var b boundTitleBudget
		for _, l := range layouts {
			if l.Title == nil {
				continue
			}
			ph := l.Title.Ph
			m := measuredTextBudget{MaxChars: generator.ReportedMaxChars(&ph), PerLine: generator.ReportedMaxCharsPerLine(&ph)}
			if m.PerLine > 0 {
				m.Lines = max(1, m.MaxChars/m.PerLine)
			}
			if role == budgetRoleContent {
				m = contentTitleBudget(&ph, slideinfer.FindLayoutByID(analysis.Layouts, l.LayoutID), m)
			}
			if m.MaxChars == 0 {
				continue
			}
			if b.Budget.MaxChars == 0 || m.MaxChars < b.Budget.MaxChars ||
				(m.MaxChars == b.Budget.MaxChars && l.LayoutID < b.LayoutID) {
				b.Budget, b.LayoutID = m, l.LayoutID
			}
		}
		if b.Budget.MaxChars > 0 {
			out[kind] = b
		}
	}
	return out
}

// measureOnTemplate is measureTemplateBudgets plus the budgets of the layouts
// the template binds, for a call that names one template.
func measureOnTemplate(analysis *types.TemplateAnalysis) templateTextBudgets {
	m := measureTemplateBudgets(analysis)
	m.Bound = measureBoundTitleBudgets(analysis)
	return m
}

// applyBoundTitle returns the limiting placement and a note naming it.
func applyBoundTitle(k semantic.SlideKind, m measuredTextBudget, measured templateTextBudgets) (measuredTextBudget, string) {
	bound, ok := measured.Bound[string(k)]
	// On a rail template whose budget is its top-title layouts' (RailMoves) a
	// bound layout that holds as much still names itself.
	if !ok || bound.Budget.MaxChars > m.MaxChars || (bound.Budget.MaxChars == m.MaxChars && !measured.RailMoves) {
		return m, ""
	}
	return bound.Budget, fmt.Sprintf("measured on bound layout %s", bound.LayoutID)
}
