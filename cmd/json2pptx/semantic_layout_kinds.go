package main

import (
	"log/slog"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/template"
)

// bindSemanticKindLayouts moves the DeckSpec slides whose kind the template's
// layout_hints bind to a layout onto that layout (go-slide-creator-w5h5k). It
// runs where the template is known, just before generation; a deck with no
// slide of a bindable kind, or a template that binds none, is left untouched
// and the template is not even opened.
func bindSemanticKindLayouts(input *PresentationInput, cr *semantic.CompileResult, opts RenderOptions) {
	if input == nil || cr == nil || cr.IR == nil || !(hasBindableKind(cr.IR) || hasNamedLayout(cr.IR) || len(cr.IR.Slides) >= semantic.LayoutBreadthMinSlides) {
		return
	}
	path, cleanup, err := runnerTemplatePath(input.Template, opts)
	if err != nil {
		return // generation reports the missing template
	}
	defer cleanup()
	analysis, err := template.Analyze(path, opts.TemplateCache, false)
	if err != nil || analysis == nil {
		if err != nil {
			slog.Debug("layout-native kinds skipped: template analysis failed", "err", err)
		}
		return
	}
	semantic.BindLayoutPages(cr, input, analysis, generator.ReportedMaxChars)
	semantic.BindKindLayoutsOn(cr, input, semantic.KindLayoutCatalogFor(analysis), analysis)
	semantic.BindNamedLayouts(cr, input, analysis)
	semantic.DropAcceptedLayoutAdvisories(cr, input, analysis)
	semantic.NoteNarrowLayoutBreadth(cr, input, analysis)
	// A bound slide replaces the drawn one applyDefaults already filled, so
	// the deck-level source default is applied to it here: a native table or
	// chart cites meta.source like the drawn exhibit it stands in for.
	applyDeckSourceDefault(input)
}

func hasBindableKind(ir *semantic.DeckIR) bool {
	for i := range ir.Slides {
		if semantic.BindableKind(string(ir.Slides[i].Kind)) {
			return true
		}
	}
	return false
}

// hasNamedLayout reports a slide that names a layout in its `layout` field.
func hasNamedLayout(ir *semantic.DeckIR) bool {
	for i := range ir.Slides {
		if name, _ := ir.Slides[i].Body["layout"].(string); name != "" {
			return true
		}
	}
	return false
}
