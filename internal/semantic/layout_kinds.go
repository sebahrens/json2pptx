package semantic

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Layout-native kinds (go-slide-creator-w5h5k).
//
// A template's layout_hints may bind a layout to a DeckSpec kind
// (`kind`, with `slots` naming the placeholders the kind's fields fill). The
// compiler does not see the template: it emits each slide on its pattern, and
// the render step, which has loaded the template's metadata, calls
// BindKindLayouts to move the slides a bound layout fits onto that layout.
// Templates that bind no kind are untouched.

// KindLayoutCatalog lists the layouts a template binds to each kind, from its
// metadata. Deprecated and never-selected layouts are skipped; the layout_id
// emitted is the layout's first alias, else its hint key. It returns nil when
// no hint binds a kind.
func KindLayoutCatalog(md *types.TemplateMetadata) slides.KindLayouts {
	if md == nil || len(md.LayoutHints) == 0 {
		return nil
	}
	var cat slides.KindLayouts
	for key, hint := range md.LayoutHints {
		kind := slides.HintKind(hint.Kind)
		if kind == "" || hint.Deprecated || hint.Selection == types.LayoutSelectionNever {
			continue
		}
		l := slides.KindLayout{LayoutID: key, Slots: make(map[string]int, len(hint.Slots))}
		if len(hint.Aliases) > 0 {
			l.LayoutID = hint.Aliases[0]
		}
		for name, slot := range hint.Slots {
			l.Slots[name] = slot.MaxChars
		}
		if cat == nil {
			cat = slides.KindLayouts{}
		}
		cat[kind] = append(cat[kind], l)
	}
	slides.SortedKindLayouts(cat)
	return cat
}

// KindSlotVocabulary spells the slots a template layout bound to the kind
// declares, or "" when the kind cannot bind.
func KindSlotVocabulary(kind SlideKind) string { return slides.KindSlotVocabulary(string(kind)) }

// BindableKind reports whether slides of the kind can render onto a bound
// layout.
func BindableKind(kind string) bool { return slides.BindableKind(kind) }

// BindKindLayouts recompiles the slides of the compiled deck whose kind the
// catalog binds, onto the layout that fits each, and appends an info finding
// per bindable-kind slide saying which route it took. A slide the author gave
// a pattern or layout override, or that a required layout claims, keeps what
// it has. It returns the number of slides moved onto a layout.
func BindKindLayouts(result *CompileResult, input *deckinput.PresentationInput, cat slides.KindLayouts) int {
	if result == nil || result.IR == nil || input == nil || len(cat) == 0 || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	ir := result.IR
	claimed := map[int]bool{}
	for _, a := range ir.LayoutCoverage.Assigned {
		claimed[a.SlideIndex] = true
	}
	moved := 0
	for i := range ir.Slides {
		si := &ir.Slides[i]
		kind := string(si.Kind)
		if len(cat[kind]) == 0 || si.Override != (slides.Composition{}) || claimed[i] {
			continue
		}
		in := slides.Input{
			SourceIndex: si.SourceIndex,
			SourcePath:  si.SourcePath,
			OutputIndex: i,
			Title:       si.Title,
			Takeaway:    si.Takeaway,
			Pattern:     si.Visual.Pattern,
			Layout:      si.Visual.Layout,
			Body:        si.Body,
		}
		slide, links, layoutID, reason, ok := slides.CompileOnLayout(kind, in, cat)
		path := si.SourcePath
		if path == "" {
			path = fmt.Sprintf("slides[%d]", si.SourceIndex)
		}
		d := diagnostics.Diagnostic{Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path, Severity: diagnostics.SeverityInfo}
		if !ok {
			d.Message = fmt.Sprintf("%s slide rendered with its pattern: no layout bound to this kind fits (%s)", kind, reason)
			d.Details = map[string]any{"route": "pattern", "reason": reason}
			result.Diagnostics = append(result.Diagnostics, d)
			continue
		}
		finishCompiledSlide(ir, si, slide, links, i)
		input.Slides[i] = *slide
		moved++
		d.Message = fmt.Sprintf("%s slide rendered on template layout %q", kind, layoutID)
		d.Details = map[string]any{"route": "layout", "layout_id": layoutID}
		result.Diagnostics = append(result.Diagnostics, d)
	}
	return moved
}
