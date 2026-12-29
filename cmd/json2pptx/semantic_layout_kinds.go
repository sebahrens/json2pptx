package main

import (
	"bytes"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/templates"
)

// bindSemanticKindLayouts moves the DeckSpec slides whose kind the template's
// layout_hints bind to a layout onto that layout (go-slide-creator-w5h5k). It
// runs where the template is known, just before generation; a deck with no
// slide of a bindable kind, or a template that binds none, is left untouched
// and the template is not even opened.
func bindSemanticKindLayouts(input *PresentationInput, cr *semantic.CompileResult, opts RenderOptions) {
	bindSemanticKindLayoutsMoved(input, cr, opts)
}

// bindSemanticKindLayoutsMoved is bindSemanticKindLayouts that also returns the
// slides the default native binder moved (0-based index to the layout each was
// on), so a render the move makes fail can put them back.
func bindSemanticKindLayoutsMoved(input *PresentationInput, cr *semantic.CompileResult, opts RenderOptions) map[int]string {
	if input == nil || cr == nil || cr.IR == nil || !(hasBindableKind(cr.IR) || hasNamedLayout(cr.IR) || len(cr.IR.LayoutMap) > 0 || len(cr.IR.Slides) >= semantic.LayoutBreadthMinSlides || hasDrawnInput(input) || hasCoverPicture(cr.IR, input)) {
		return nil
	}
	path, cleanup, err := runnerTemplatePath(input.Template, opts)
	if err != nil {
		return nil // generation reports the missing template
	}
	defer cleanup()
	analysis, err := analyzeAndInstallFonts(path, opts.TemplateCache)
	if err != nil || analysis == nil {
		if err != nil {
			slog.Debug("layout-native kinds skipped: template analysis failed", "err", err)
		}
		return nil
	}
	return bindSemanticAnalyzedLayouts(input, cr, analysis, path)
}

func bindSemanticAnalyzedLayouts(input *PresentationInput, cr *semantic.CompileResult, analysis *types.TemplateAnalysis, path string) map[int]string {
	semantic.BindLayoutPages(cr, input, analysis, generator.ReportedMaxChars)
	semantic.ApplyStoredLayoutMap(cr, path)
	catalog := semantic.ApplyLayoutMap(cr, semantic.KindLayoutCatalogFor(analysis), analysis)
	semantic.BindKindLayoutsOn(cr, input, catalog, analysis)
	semantic.BindNamedLayouts(cr, input, analysis)
	semantic.BindCoverPictures(cr, input, analysis)
	before := make([]string, len(input.Slides))
	for i := range input.Slides {
		before[i] = input.Slides[i].LayoutID
	}
	semantic.BindDefaultNativeLayoutsFit(cr, input, analysis, nativePageFit(input, analysis))
	moved := map[int]string{}
	for i := range input.Slides {
		if input.Slides[i].LayoutID != before[i] {
			moved[i] = before[i]
		}
	}
	semantic.UnifyDeckGround(cr, input, analysis)
	semantic.BindDarkStatements(cr, input, analysis)
	semantic.BindCoverVariants(cr, input, analysis)
	// A bound slide replaces the drawn one applyDefaults already filled.
	applyDeckSourceDefault(input)
	fitRailHeadlines(input, cr, analysis, moved)
	fitDefaultBesideTakeaways(input, cr, analysis)
	semantic.DropAcceptedLayoutAdvisories(cr, input, analysis)
	semantic.NoteRoleLayouts(cr, input, analysis)
	semantic.NoteLayoutHosts(cr, input, analysis)
	// A shipped designer template has as much depth to offer as one the caller
	// brought; a shipped seven-layout template has too little to name.
	if isShippedTemplateFile(path) {
		semantic.NoteShippedLayoutBreadth(cr, input, analysis)
	} else {
		semantic.NoteNarrowLayoutBreadth(cr, input, analysis)
	}
	return moved
}

// hasCoverPicture reports a title or closing slide that carries a picture: it
// may need a cover layout with a picture slot (go-slide-creator-miywk).
func hasCoverPicture(ir *semantic.DeckIR, input *PresentationInput) bool {
	if len(ir.Slides) != len(input.Slides) {
		return false
	}
	for i := range ir.Slides {
		if k := ir.Slides[i].Kind; k != semantic.KindTitle && k != semantic.KindClosing {
			continue
		}
		for _, c := range input.Slides[i].Content {
			if c.Type == "image" {
				return true
			}
		}
	}
	return false
}

// hasDrawnInput reports a slide a pattern, shape grid or composition draws.
func hasDrawnInput(input *PresentationInput) bool {
	for i := range input.Slides {
		if s := &input.Slides[i]; s.Pattern != nil || s.ShapeGrid != nil || s.Compose != nil {
			return true
		}
	}
	return false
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

// isShippedTemplateFile reports whether the template at path is one of the
// templates embedded in the binary, byte for byte. The name alone does not
// say: the shipped files also sit in templates dirs, where a caller may keep
// an edited file under a shipped name.
func isShippedTemplateFile(path string) bool {
	embedded, err := fs.ReadFile(templates.Embedded, trimTemplateExt(filepath.Base(path))+".pptx")
	if err != nil {
		return false
	}
	onDisk, err := os.ReadFile(path) // #nosec G304 G703 -- the template path generation already resolved and base_dir-checked
	return err == nil && bytes.Equal(onDisk, embedded)
}
