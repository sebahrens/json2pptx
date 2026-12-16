package semantic

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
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
		kinds := slides.HintKinds(hint.Kind)
		if len(kinds) == 0 || hint.Deprecated || hint.Selection == types.LayoutSelectionNever {
			continue
		}
		for _, kind := range kinds {
			l := slides.KindLayout{
				LayoutID: key, Slots: make(map[string]int, len(hint.Slots)), Names: append([]string{key}, hint.Aliases...),
				Variant: hint.VariantOf != "" || hint.Selection == types.LayoutSelectionExplicitOnly,
			}
			if len(hint.Aliases) > 0 {
				l.LayoutID = hint.Aliases[0]
			}
			for name, slot := range hint.Slots {
				canonical := slides.CanonicalSlot(kind, name)
				if canonical != name {
					if _, declared := hint.Slots[canonical]; !declared {
						if l.Actual == nil {
							l.Actual = map[string]string{}
						}
						l.Actual[canonical] = name
						name = canonical
					}
				}
				l.Slots[name] = slot.MaxChars
			}
			if cat == nil {
				cat = slides.KindLayouts{}
			}
			cat[kind] = append(cat[kind], l)
		}
	}
	slides.SortedKindLayouts(cat)
	return cat
}

// KindLayoutCatalogFor is KindLayoutCatalog for an analysed template: each
// bound layout also answers to its display name ("Picture Left"), so a slide's
// `layout` override can name it.
func KindLayoutCatalogFor(analysis *types.TemplateAnalysis) slides.KindLayouts {
	if analysis == nil {
		return nil
	}
	cat := KindLayoutCatalog(analysis.Metadata)
	for _, ls := range cat {
		for i := range ls {
			for _, lm := range analysis.Layouts {
				if lm.Name != "" && (ls[i].Matches(lm.ID) || ls[i].Matches(lm.Name)) {
					ls[i].Names = append(ls[i].Names, layoutNames(&lm)...)
				}
			}
		}
	}
	return MergeKindCatalogs(cat, ImplicitKindCatalog(analysis))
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
	return BindKindLayoutsOn(result, input, cat, nil)
}

// BindKindLayoutsOn is BindKindLayouts for a template whose analysis is known:
// a slide whose `layout` names a template layout the catalog does not bind (one
// on another master, or a second page of text) binds to that layout when its
// placeholders hold the slide's kind, by the same rules as a bound one
// (go-slide-creator-0asdh).
func BindKindLayoutsOn(result *CompileResult, input *deckinput.PresentationInput, cat slides.KindLayouts, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	ir := result.IR
	claimed := map[int]bool{}
	for _, a := range ir.LayoutCoverage.Assigned {
		claimed[a.SlideIndex] = true
	}
	moved := 0
	var boundPaths []string
	defer func() { dropDegradeOnBoundSlides(result, boundPaths) }()
	for i := range ir.Slides {
		si := &ir.Slides[i]
		kind := bindingKind(si, cat)
		// A closing slide's asks are drawn as rows when the template has no
		// content layout to bind them to (go-slide-creator-uov2r).
		requested := requestedTemplateLayout(si, kind, cat, analysis)
		if (len(cat[kind]) == 0 && requested == nil && kind != closingAsksKind) || si.Override != (slides.Composition{}) || claimed[i] {
			continue
		}
		slideCat, ok := slideKindCatalog(ir, si, kind, cat)
		if requested != nil {
			slideCat, ok = maps.Clone(cat), true
			slideCat[kind] = requested
		}
		if !ok {
			result.noteLayoutMiss(i, "a chart in a layout's body needs meta.chart_output: native")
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
		// An author who names a bound layout in `layout` asks for that one.
		named, only := namedKindLayout(si, slideCat[kind])
		out := slides.BindOnLayout(kind, in, slideCat, only)
		if kind == closingAsksKind && out.Slide == nil {
			if drawn, links, ok := slides.CompileClosingAsksDrawn(in); ok {
				finishCompiledSlide(ir, si, drawn, links, i)
				input.Slides[i] = *drawn
				moved++
			}
			continue
		}
		path := si.SourcePath
		if path == "" {
			path = fmt.Sprintf("slides[%d]", si.SourceIndex)
		}
		d := diagnostics.Diagnostic{Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path, Severity: diagnostics.SeverityInfo}
		if out.Slide == nil {
			result.noteLayoutMiss(i, outcomeReason(out))
		}
		if out.Slide == nil && named == "" && onlyImplicit(slideCat[kind]) {
			// Only layouts derived without a hint were tried: the author did
			// nothing wrong and cannot act on a miss, so the pattern stays silent.
			continue
		}
		if out.Slide == nil {
			result.Diagnostics = append(result.Diagnostics, layoutMissDiagnostic(d, kind, named, out, slideCat[kind]))
			continue
		}
		finishCompiledSlide(ir, si, out.Slide, out.Links, i)
		input.Slides[i] = *out.Slide
		moved++
		// Only a layout the author named: a slide the engine bound on its own
		// keeps the advisory, which is the cause of its fallback findings and
		// carries their repair (an over-long executive summary).
		if named != "" {
			boundPaths = append(boundPaths, path)
		}
		appendBindNotes(result, si, kind, path, out.Folded, input.Slides[i].LayoutID, analysis)
		if out.TitleNote != "" {
			result.Diagnostics = append(result.Diagnostics, titleNoteDiagnostic(kind, in, cat, analysis, out, path, input.Slides[i].LayoutID))
		}
		// A bind that loses nothing is no finding: an info the author cannot
		// act on keeps a repair journey from ending clean. Content a layout
		// would drop is reported on the miss path above.
	}
	return moved
}

// appendBindNotes adds the redirect and merged-metrics findings of a slide a
// template layout took.
func appendBindNotes(result *CompileResult, si *SlideIR, kind, path string, folded []string, landed string, analysis *types.TemplateAnalysis) {
	if d, ok := layoutRedirectDiagnostic(si, kind, path, landed, analysis); ok {
		result.Diagnostics = append(result.Diagnostics, d)
	}
	if d, ok := mergedMetricsDiagnostic(kind, path, folded, landed, analysis); ok {
		result.Diagnostics = append(result.Diagnostics, d)
	}
}

// dropDegradeOnBoundSlides removes SEMANTIC_PATTERN_DEGRADED from the slides a
// template layout took: the advisory says the slide will render as bullets
// because the drawn pattern refused it, and a slide on its own layout does not
// (go-slide-creator-zxf5a). Paths are the slide's source path or slides[i].
func dropDegradeOnBoundSlides(result *CompileResult, bound []string) {
	if len(bound) == 0 {
		return
	}
	kept := result.Diagnostics[:0]
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticPatternDegraded) && slices.ContainsFunc(bound, func(p string) bool {
			return d.Path == p || strings.HasPrefix(d.Path, p+".") || strings.HasPrefix(d.Path, p+"[")
		}) {
			continue
		}
		kept = append(kept, d)
	}
	result.Diagnostics = kept
}

// layoutRedirectDiagnostic is the finding of a slide that names a template
// layout and was bound to another: the author asked for one layout and must be
// told where the slide went (go-slide-creator-zxf5a).
func layoutRedirectDiagnostic(si *SlideIR, kind, path, landed string, analysis *types.TemplateAnalysis) (diagnostics.Diagnostic, bool) {
	name, _ := si.Body["layout"].(string)
	name = strings.TrimSpace(name)
	if analysis == nil || name == "" || layout.IsCanonicalName(strings.ToLower(name)) {
		return diagnostics.Diagnostic{}, false
	}
	asked := namedLayoutPreferPrimary(analysis, name)
	if asked == nil || asked.ID == landed || sameNamedLayout(analysis, asked, landed) {
		return diagnostics.Diagnostic{}, false
	}
	where := landed
	if lm := templateLayoutByID(analysis, landed); lm != nil && lm.Name != "" {
		where = fmt.Sprintf("%q", layoutRef(lm))
	}
	return diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path + ".layout", Severity: diagnostics.SeverityWarning,
		Message: fmt.Sprintf("%s slide not placed on the requested layout %q, which has no boxes for it; it went to layout %s instead (set `layout` to %s, or drop it)", kind, name, where, where),
		Details: map[string]any{"route": "layout", "requested": name, "layout_id": landed},
	}, true
}

func templateLayoutByID(analysis *types.TemplateAnalysis, id string) *types.LayoutMetadata {
	for i := range analysis.Layouts {
		if analysis.Layouts[i].ID == id {
			return &analysis.Layouts[i]
		}
	}
	return nil
}

// bindingKind is the kind a slide binds as: its own, except that a closing
// slide's asks and an agenda's subtitled sections bind as the kind of the
// template's content layout when the catalog has no layout of their own.
func bindingKind(si *SlideIR, cat slides.KindLayouts) string {
	kind := string(si.Kind)
	if kind == string(KindClosing) && (len(cat[kind]) == 0 || onlyImplicit(cat[kind])) && slides.ClosingHasBullets(si.Body) {
		// A closing slide's asks on the template's content layout, or as
		// the drawn numbered rows when that layout would leave the page
		// empty (go-slide-creator-rb3e5).
		return closingAsksKind
	}
	if kind == string(KindAgenda) && len(cat[kind]) == 0 && slides.AgendaSubtitledOverDrawn(si.Body) {
		// Subtitled sections the drawn rows cannot hold go to the
		// template's content layout rather than lose their subtitles
		// (go-slide-creator-1m4sv).
		return slides.AgendaSubtitledKind
	}
	return kind
}

// namedKindLayout is the bound layout an author names in `layout` and its
// layout id; both empty when none is named or the name is not among layouts.
func namedKindLayout(si *SlideIR, layouts []slides.KindLayout) (named, only string) {
	s, isString := si.Body["layout"].(string)
	if !isString {
		return "", ""
	}
	if l, found := findKindLayout(layouts, s); found {
		return s, l.LayoutID
	}
	return "", ""
}

// slideKindCatalog is the catalog a slide binds against. A chart in a body
// placeholder is an editable chart only when the deck asks for native output
// and the chart is one that can be, so otherwise the native layouts are left
// out; false when none remain.
func slideKindCatalog(ir *DeckIR, si *SlideIR, kind string, cat slides.KindLayouts) (slides.KindLayouts, bool) {
	if kind != string(KindChartInsight) || (ir.ChartOutput == "native" && slides.NativeChartSlide(si.Body)) {
		return cat, true
	}
	slideCat := maps.Clone(cat)
	slideCat[kind] = slides.WithoutNativeChart(cat[kind])
	return slideCat, len(slideCat[kind]) > 0
}

// layoutMissDiagnostic completes d, the route finding of a slide no bound
// layout took: an info for a plain miss, a warning when a layout is one field
// away or the author named the layout.
func layoutMissDiagnostic(d diagnostics.Diagnostic, kind, named string, out slides.BindOutcome, layouts []slides.KindLayout) diagnostics.Diagnostic {
	d.Message = fmt.Sprintf("%s slide rendered with its pattern: no layout bound to this kind fits (%s)", kind, out.Reason)
	d.Details = map[string]any{"route": "pattern", "reason": out.Reason}
	mapped := slices.ContainsFunc(layouts, func(l slides.KindLayout) bool { return l.Mapped })
	switch {
	case mapped && len(out.Refusals) > 1 && named == "":
		// Several layouts were mapped: each one's reason, not the nearest's
		// alone (go-slide-creator-9557r).
		d.Severity = diagnostics.SeverityWarning
		d.Message = fmt.Sprintf("%s slide rendered with its pattern: none of the %d layouts meta.layout_map gives this kind fits: %s", kind, len(out.Refusals), strings.Join(out.Refusals, "; "))
		d.Details["refusals"] = out.Refusals
	case out.Near != "" && !implicitLayout(layouts, out.Near):
		// The layout is one field away: say which, as a warning an
		// agent will read, not an info it will skim past.
		drop := strings.Join(out.Drop, ", ")
		d.Severity = diagnostics.SeverityWarning
		d.Message = fmt.Sprintf("%s slide rendered with its pattern: template layout %q has no slot for %s; drop %s to render the slide on that layout", kind, out.Near, drop, drop)
		d.Details["layout_id"] = out.Near
		d.Details["drop_fields"] = out.Drop
		if mapped {
			// A layout_map names slots (item_3.image), so the message does too.
			d.Message = fmt.Sprintf("%s slide rendered with its pattern: the layout meta.layout_map gives this kind (%q) has no box mapped to %s; map them in slots, or drop %s", kind, out.Near, strings.Join(out.DropSlots, ", "), drop)
			d.Details["drop_slots"] = out.DropSlots
		}
	case named != "":
		d.Severity = diagnostics.SeverityWarning
		d.Message = fmt.Sprintf("%s slide rendered with its pattern: the requested layout %q does not fit (%s)", kind, named, out.Reason)
	case mapped:
		d.Severity = diagnostics.SeverityWarning
		d.Message = fmt.Sprintf("%s slide rendered with its pattern: the layout meta.layout_map gives this kind does not fit (%s)", kind, out.Reason)
	}
	return d
}

// closingAsksKind is the catalog key of a closing slide's bullets on a content
// layout.
const closingAsksKind = "closing_asks"

// onlyImplicit reports whether every layout bound to the kind was derived
// without a hint.
func onlyImplicit(layouts []slides.KindLayout) bool {
	for _, l := range layouts {
		if !l.Implicit {
			return false
		}
	}
	return len(layouts) > 0
}

// implicitLayout reports whether the layout id names a layout derived without
// a hint: a near miss there is no author's mistake, so it stays an info.
func implicitLayout(layouts []slides.KindLayout, id string) bool {
	l, found := findKindLayout(layouts, id)
	return found && l.Implicit
}

// findKindLayout returns the layout of the list the name picks.
func findKindLayout(layouts []slides.KindLayout, name string) (slides.KindLayout, bool) {
	for _, l := range layouts {
		if l.Matches(name) {
			return l, true
		}
	}
	return slides.KindLayout{}, false
}

// requestedTemplateLayout is the one-layout catalog of a template layout the
// slide names in `layout` that the deck's catalog does not bind to its kind,
// when the layout's own placeholders hold the kind; nil otherwise.
func requestedTemplateLayout(si *SlideIR, kind string, cat slides.KindLayouts, analysis *types.TemplateAnalysis) []slides.KindLayout {
	name, _ := si.Body["layout"].(string)
	name = strings.TrimSpace(name)
	if analysis == nil || name == "" || layout.IsCanonicalName(strings.ToLower(name)) {
		return nil
	}
	if _, found := findKindLayout(cat[kind], name); found {
		return nil
	}
	lm := namedLayoutPreferPrimary(analysis, name)
	if lm == nil {
		return nil
	}
	layouts := groupEntriesOnly(kind, NamedLayoutCatalog(analysis, lm)[kind])
	for i := range layouts {
		// The layout answers to the spelling the author used: a display name
		// may carry stray spaces the lookup ignores.
		layouts[i].Names = append(layouts[i].Names, name)
	}
	return layouts
}

// groupEntriesOnly keeps, for a kind that binds item by item (a list, a
// process), the layout entries that carry its groups: the plain content-layout
// entry of a list is listed for the family catalogue but takes the slide as a
// page of text (BindNamedLayouts), not slot by slot.
func groupEntriesOnly(kind string, layouts []slides.KindLayout) []slides.KindLayout {
	first := map[string]string{"plain_list": "item_1.title", "process": "step_1.label"}[kind]
	if first == "" {
		return layouts
	}
	return slices.DeleteFunc(slices.Clone(layouts), func(l slides.KindLayout) bool {
		_, ok := l.Slots[first]
		return !ok
	})
}

// mergedMetricsDiagnostic is the warning of an image_case slide whose result
// metrics a bound layout took as plain lines of its text: the layout has no
// figure slot, so the numbers lose their tiles (go-slide-creator-04z57). It
// names the way out: the drawn kind without a pinned layout, or kpi_snapshot.
func mergedMetricsDiagnostic(kind, path string, folded []string, landed string, analysis *types.TemplateAnalysis) (diagnostics.Diagnostic, bool) {
	if kind != string(KindImageCase) || !slices.Contains(folded, "metrics") {
		return diagnostics.Diagnostic{}, false
	}
	where := landed
	if analysis != nil {
		if lm := templateLayoutByID(analysis, landed); lm != nil && lm.Name != "" {
			where = layoutRef(lm)
		}
	}
	return diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path + ".metrics", Severity: diagnostics.SeverityWarning,
		Message: fmt.Sprintf("image_case metrics are written as plain text lines on layout %q, which has no figure slot, so they lose their big-figure tiles; show the figures on a kpi_snapshot slide, or choose a layout with a metrics slot", where),
		Details: map[string]any{"route": "layout", "folded": "metrics", "layout_id": landed},
	}, true
}

// titleNoteDiagnostic reports that the title does not fit the title frame of
// the layout the author chose, which took the slide anyway. A measured
// mid-word break is a warning that names a layout with a wider title frame
// that can host the slide (go-slide-creator-i2z5m); a title that only wraps or
// shrinks stays an info.
func titleNoteDiagnostic(kind string, in slides.Input, cat slides.KindLayouts, analysis *types.TemplateAnalysis, out slides.BindOutcome, path, landed string) diagnostics.Diagnostic {
	d := diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path + ".title", Severity: diagnostics.SeverityInfo,
		Message: fmt.Sprintf("%s: the slide stays on the layout you chose, and the title wraps or shrinks to fit it; a shorter title or a layout with a wider title frame reads better", out.TitleNote),
		Details: map[string]any{"route": "layout", "layout_id": landed},
	}
	if !out.TitleBreaks {
		return d
	}
	d.Severity = diagnostics.SeverityWarning
	d.Message = fmt.Sprintf("%s: a word of the title is wider than that frame, so the renderer breaks it mid-word; the slide stays on the layout you chose", out.TitleNote)
	if alt := widerTitleLayout(kind, in, cat, analysis, landed); alt != nil {
		d.Message += fmt.Sprintf("; layout %q has a wider title frame and can host this slide (set `layout` to %q)", layoutRef(alt), layoutRef(alt))
		d.Details["suggested_layout_id"] = alt.ID
	} else {
		d.Message += "; shorten the long word or pick a layout with a wider title frame"
	}
	return d
}

// widerTitleLayout is a layout of the kind's catalog, other than the one the
// slide landed on, that takes the slide with its title unbroken (nil when
// none does).
func widerTitleLayout(kind string, in slides.Input, cat slides.KindLayouts, analysis *types.TemplateAnalysis, landed string) *types.LayoutMetadata {
	if analysis == nil {
		return nil
	}
	for _, l := range cat[kind] {
		if l.LayoutID == landed {
			continue
		}
		o := slides.BindOnLayout(kind, in, cat, l.LayoutID)
		if o.Slide != nil && !o.TitleBreaks && o.TitleNote == "" {
			if lm := templateLayoutByID(analysis, l.LayoutID); lm != nil {
				return lm
			}
		}
	}
	return nil
}
