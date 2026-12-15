package main

import (
	"fmt"
	"sort"
	"strings"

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
	Budget  measuredTextBudget
	Layouts []string // layout ids, sorted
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
			b.Budget = b.Budget.tighter(m)
			b.Layouts = append(b.Layouts, l.LayoutID)
		}
		if b.Budget.MaxChars > 0 {
			sort.Strings(b.Layouts)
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

// applyBoundTitle lowers a kind's measured title budget to its bound layouts'
// when they hold less, and says which layouts and why.
func applyBoundTitle(k semantic.SlideKind, b slideKindBudget, measured templateTextBudgets) slideKindBudget {
	bound, ok := measured.Bound[string(k)]
	if !ok || b.MaxChars == 0 {
		return b
	}
	tight := (measuredTextBudget{MaxChars: b.MaxChars, PerLine: b.MaxCharsPerLine, Lines: b.MaxLines}).tighter(bound.Budget)
	if tight.MaxChars >= b.MaxChars {
		return b
	}
	b.MaxChars, b.MaxCharsPerLine, b.MaxLines = tight.MaxChars, tight.PerLine, tight.Lines
	ids := bound.Layouts
	more := ""
	if len(ids) > 3 {
		ids, more = ids[:3], fmt.Sprintf(" and %d more", len(ids)-3)
	}
	b.Note = fmt.Sprintf("tightest title frame of the layouts this kind binds (%s%s)", strings.Join(ids, ", "), more)
	return b
}
