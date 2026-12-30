package semantic

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Layout breadth (go-slide-creator-nkp17). A memo deck whose slides all sit on
// one "Title Only" layout wastes a template that offers a two-column body, a
// picture-and-text layout and a chart layout. SEMANTIC_LAYOUT_BREADTH_NARROW is
// the info finding that says so when the deck rests on one or two layouts while
// the template has several unused content-bearing ones that fit its slides.
const (
	// LayoutBreadthMinSlides is the fewest body slides a deck needs before
	// "one or two layouts" is a habit and not a short deck.
	LayoutBreadthMinSlides = 6
	// layoutBreadthMaxLayouts is the most distinct layouts a deck may rest on
	// and still be reported.
	layoutBreadthMaxLayouts = 2
	// layoutBreadthMinUnused is the fewest unused content-bearing layouts the
	// template must offer for the finding to be worth raising.
	layoutBreadthMinUnused = 3
	// LayoutBreadthMinUnusedShipped is that floor for a template shipped with
	// the binary: a plain seven-layout template has a few unused pages that are
	// variations of one another, so only a designer template with a real family
	// of unused content pages is reported (go-slide-creator-53a7v).
	LayoutBreadthMinUnusedShipped = 8
	// layoutBreadthNamedSlides is how many slides the finding names.
	layoutBreadthNamedSlides = 3
)

// layoutBreadthDefault stands for a slide whose layout the engine still picks.
const layoutBreadthDefault = "(default)"

// NoteNarrowLayoutBreadth adds SEMANTIC_LAYOUT_BREADTH_NARROW to the compile
// result when the deck draws on at most two layouts while the template has
// several unused content-bearing layouts, naming up to three slides, the
// layout each would take and the field to set (`layout`). It needs the
// template, so it runs where the layouts are known; input holds the slides'
// layout ids after the kind and named-layout binders ran.
func NoteNarrowLayoutBreadth(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) {
	noteNarrowLayoutBreadth(result, input, analysis, layoutBreadthMinUnused)
}

// NoteShippedLayoutBreadth is NoteNarrowLayoutBreadth for a shipped template:
// it is raised only when at least LayoutBreadthMinUnusedShipped content-bearing
// layouts of the primary master are unused.
func NoteShippedLayoutBreadth(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) {
	noteNarrowLayoutBreadth(result, input, analysis, LayoutBreadthMinUnusedShipped)
}

func noteNarrowLayoutBreadth(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis, minUnused int) {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return
	}
	used := map[string]bool{}
	var body []int
	for i := range result.IR.Slides {
		si := &result.IR.Slides[i]
		if si.Visual.Family == FamilyStructural || si.Appendix {
			continue
		}
		body = append(body, i)
		id := input.Slides[i].LayoutID
		if resolved, ok := layout.ResolveCanonicalLayoutID(id, analysis.Layouts); ok && id != "" {
			id = resolved // a canonical name ("blank-title") is the template's layout it resolves to
		}
		if id == "" {
			id = layoutBreadthDefault
		}
		used[id] = true
	}
	if len(body) < LayoutBreadthMinSlides || len(used) > layoutBreadthMaxLayouts {
		return
	}
	unused := unusedContentLayouts(analysis, used)
	if len(unused) < minUnused {
		return
	}
	named := proposeLayouts(result, input, body, analysis, used)
	if len(named) == 0 {
		return
	}
	d := layoutBreadthDiagnostic(result.IR, len(body), used, len(unused), named, currentLayoutNames(input, analysis))
	// Name the layouts, not only count them: "6 more" on a 126-layout template
	// read as the whole menu, and the agent put nearly every slide on one
	// layout (go-slide-creator-8lvt3).
	addBreadthLayoutNames(&d, analysis, used, unused)
	// The deck-wide remedy as a paste-ready value, so the agent does not have
	// to find meta.layout_map elsewhere (go-slide-creator-5fap4).
	if draft := FamilyLayoutMapDraft(analysis); len(draft) > 0 {
		d.Details["layout_map"] = draft
		d.Message += "; fix.params.value is a ready meta.layout_map to paste"
		d.Fix = &diagnostics.Fix{Kind: "add_layout_map", Params: map[string]any{"path": "/meta/layout_map", "value": draft}}
	}
	result.Diagnostics = append(result.Diagnostics, d)
}

// layoutBreadthNamedUnused is how many unused layouts the message names; the
// details list up to layoutBreadthListedUnused.
const (
	layoutBreadthNamedUnused  = 8
	layoutBreadthListedUnused = 40
)

// addBreadthLayoutNames puts the layouts the deck rests on and the unused
// content layouts of its master into the finding by display name, and counts
// the content layouts the template's other masters offer, which a `layout` on
// a slide can also name.
func addBreadthLayoutNames(d *diagnostics.Diagnostic, analysis *types.TemplateAnalysis, used map[string]bool, unused []*types.LayoutMetadata) {
	var usedNames []string
	for id := range used {
		if lm := templateLayoutByID(analysis, id); lm != nil && layoutRef(lm) != "" {
			usedNames = append(usedNames, layoutRef(lm))
		}
	}
	slices.Sort(usedNames)
	names := make([]string, 0, len(unused))
	for _, lm := range unused {
		if ref := layoutRef(lm); ref != "" {
			names = append(names, ref)
		}
	}
	other := otherMasterContentLayouts(analysis, used)
	d.Details["layouts_used_names"] = usedNames
	d.Details["layouts_unused_names"] = names[:min(len(names), layoutBreadthListedUnused)]
	d.Details["layouts_other_masters"] = other
	msg := d.Message
	if len(names) > 0 {
		listed := names[:min(len(names), layoutBreadthNamedUnused)]
		more := ""
		if len(names) > len(listed) {
			more = fmt.Sprintf(" and %d more (details.layouts_unused_names)", len(names)-len(listed))
		}
		msg = strings.Replace(msg, " content layouts unused;", fmt.Sprintf(" content layouts unused on the deck's master (%s%s);", quoteJoin(listed), more), 1)
	}
	if len(usedNames) > 0 {
		msg = strings.Replace(msg, " template layout(s) while", fmt.Sprintf(" template layout(s) (%s) while", quoteJoin(usedNames)), 1)
	}
	if other > 0 {
		msg += fmt.Sprintf("; the template's other masters add %d content layouts, which a slide's `layout` can also name", other)
	}
	d.Message = msg
}

func quoteJoin(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = strconv.Quote(n)
	}
	return strings.Join(q, ", ")
}

// otherMasterContentLayouts counts the content-bearing layouts that sit on
// masters other than the primary one: the layouts the unused count leaves out.
func otherMasterContentLayouts(analysis *types.TemplateAnalysis, used map[string]bool) int {
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	n := 0
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if used[lm.ID] || onPrimary(*lm) || layoutNeverChosen(lm) || lm.Synthesized || unverifiableBackground(lm) || framingLayout(lm) {
			continue
		}
		if s := shapeOf(lm); s.title == 1 && s.image+s.chart+s.table+len(s.bodies) > 0 {
			n++
		}
	}
	return n
}

// currentLayoutNames is the display name of the layout each slide sits on, by
// slide index, as the binders left it.
func currentLayoutNames(input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) []string {
	names := make([]string, len(input.Slides))
	for i := range input.Slides {
		id := input.Slides[i].LayoutID
		if resolved, ok := layout.ResolveCanonicalLayoutID(id, analysis.Layouts); ok && id != "" {
			id = resolved
		}
		if lm := templateLayoutByID(analysis, id); lm != nil && layoutRef(lm) != "" {
			names[i] = layoutRef(lm)
		}
	}
	return names
}

// breadthProposal is one slide the finding names with the layout it would take.
type breadthProposal struct {
	index  int
	layout string // display name, or the id when the layout has none
}

// unusedContentLayouts lists the content-bearing layouts (a title and a body,
// picture, chart or table placeholder) of the template's primary master that
// no body slide sits on, never the deprecated or never-selected ones.
func unusedContentLayouts(analysis *types.TemplateAnalysis, used map[string]bool) []*types.LayoutMetadata {
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	var out []*types.LayoutMetadata
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if used[lm.ID] || !onPrimary(*lm) || layoutNeverChosen(lm) || lm.Synthesized || unverifiableBackground(lm) {
			continue
		}
		if s := shapeOf(lm); s.title == 1 && s.image+s.chart+s.table+len(s.bodies) > 0 {
			out = append(out, lm)
		}
	}
	return out
}

// unverifiableBackground reports a layout on a picture or gradient page: its
// text contrast cannot be checked and a drawn exhibit lands on artwork, so it
// is no layout to offer an author who has a plain one (go-slide-creator-1mvzr).
func unverifiableBackground(lm *types.LayoutMetadata) bool {
	return lm.BackgroundUnknown || lm.BusyBackground
}

func layoutNeverChosen(lm *types.LayoutMetadata) bool {
	return lm.OffDesign || lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever)
}

// proposeLayouts names up to layoutBreadthNamedSlides body slides, each with a
// distinct unused layout its kind takes (the listing a slide's `layout` field
// accepts), else a distinct unused title-only layout a slide drawn on a canvas
// (a pattern, shape grid or composition, with no text of its own in a
// placeholder) can sit on. Only the template's own layouts are named: a layout
// the engine drew because the file lacked it (Blank + Title, Two Column) is not
// one of the layouts the finding counts, and a slide whose content sits in
// placeholders or slots would lose it on a title-only layout
// (go-slide-creator-wn006). A slide nothing fits is not named; when none is the
// finding is not raised.
func proposeLayouts(result *CompileResult, input *deckinput.PresentationInput, body []int, analysis *types.TemplateAnalysis, used map[string]bool) []breadthProposal {
	ir := result.IR
	menu := TemplateLayoutsFor(analysis)
	// A slide the layout binder looked at and kept on its pattern (it has a
	// SEMANTIC_LAYOUT_ROUTE finding saying why) does not fit that layout.
	declined := map[string]bool{}
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) {
			declined[d.Path] = true
		}
	}
	taken := map[string]bool{}
	takenShape := map[string]bool{}
	catalog := KindLayoutCatalogFor(analysis)
	var out []breadthProposal
	for _, i := range body {
		if len(out) == layoutBreadthNamedSlides {
			break
		}
		kind := string(ir.Slides[i].Kind)
		if kind == string(KindRawJSON2pptx) || declined[ir.slidePath(i)] {
			continue
		}
		cur := currentSlideLayout(input.Slides[i].LayoutID, analysis)
		pick := func(names []string, accepts func(name string) bool) (string, bool) {
			for _, name := range names {
				lm := templateLayoutNamed(analysis, name)
				if lm == nil || lm.Synthesized || used[lm.ID] || taken[lm.ID] || layoutNeverChosen(lm) || framingLayout(lm) || unverifiableBackground(lm) || !accepts(name) {
					continue
				}
				if !differsInRole(lm, cur, takenShape) {
					continue
				}
				taken[lm.ID] = true
				takenShape[layoutSignature(lm)] = true
				return name, true
			}
			return "", false
		}
		name, ok := pick(menu.ByKind[kind], func(name string) bool {
			return layoutAcceptsSlide(ir, &ir.Slides[i], kind, name, catalog, analysis)
		})
		if !ok && drawnOnCanvas(&input.Slides[i]) {
			name, ok = pick(menu.TitleOnly, func(string) bool { return true })
			if !ok {
				// A content layout takes a drawn slide too: the exhibit fills
				// its content zone (go-slide-creator-jrfnd).
				name, ok = pick(drawnLayoutNames(analysis, ""), func(string) bool { return true })
			}
		}
		if ok {
			out = append(out, breadthProposal{index: i, layout: name})
		}
	}
	return out
}

// currentSlideLayout is the template layout the slide sits on after the
// binders ran (a canonical name resolved), nil while the engine still picks.
func currentSlideLayout(id string, analysis *types.TemplateAnalysis) *types.LayoutMetadata {
	if id == "" {
		return nil
	}
	if resolved, ok := layout.ResolveCanonicalLayoutID(id, analysis.Layouts); ok {
		id = resolved
	}
	return templateLayoutByID(analysis, id)
}

// differsInRole reports whether proposing lm to a slide on cur is worth saying
// (go-slide-creator-qslw4): the layout must be a plain light page like the one
// the slide sits on (a dark or tinted twin would break the deck's one ground),
// and its placeholders must differ in structure from the current layout and
// from every layout already proposed (a Title Only twin of a Title Only layout
// changes nothing the agent can see).
func differsInRole(lm, cur *types.LayoutMetadata, proposed map[string]bool) bool {
	if !groundIsPlainLight(lm) {
		return false
	}
	if cur != nil {
		if k := groundKey(cur); k != "" && groundKey(lm) != k {
			return false
		}
		if layoutSignature(lm) == layoutSignature(cur) {
			return false
		}
	}
	return !proposed[layoutSignature(lm)]
}

// framingLayout reports a cover, section divider or closing layout: it opens,
// divides or ends a deck, and no body slide is proposed onto it.
func framingLayout(lm *types.LayoutMetadata) bool {
	switch lm.CanonicalType {
	case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing:
		return true
	}
	return coverLayoutName(lm) || lm.SlideLayoutType == "secHead" ||
		hasTag(lm, "title-slide") || hasTag(lm, "section-header") || hasTag(lm, "closing")
}

// layoutAcceptsSlide reports whether the slide's `layout` field, set to name,
// would be taken: it runs the binder a named layout runs (the same catalog, the
// same one-layout restriction, the same capacity checks), on a copy of the slide.
func layoutAcceptsSlide(ir *DeckIR, si *SlideIR, kind, name string, cat slides.KindLayouts, analysis *types.TemplateAnalysis) bool {
	trial := *si
	trial.Body = maps.Clone(si.Body)
	if trial.Body == nil {
		trial.Body = map[string]any{}
	}
	trial.Body["layout"] = name
	slideCat, ok := slideKindCatalog(ir, &trial, kind, cat)
	if !ok {
		return false
	}
	if requested := requestedTemplateLayout(&trial, kind, cat, analysis); requested != nil {
		slideCat = maps.Clone(cat)
		slideCat[kind] = requested
	}
	_, only := namedKindLayout(&trial, slideCat[kind])
	if only == "" {
		return false
	}
	in := slides.Input{
		SourceIndex: si.SourceIndex, SourcePath: si.SourcePath, Title: si.Title, Takeaway: si.Takeaway,
		Pattern: si.Visual.Pattern, Layout: si.Visual.Layout, Body: trial.Body,
	}
	return slides.BindOnLayout(kind, in, slideCat, only).Slide != nil
}

// drawnOnCanvas reports a slide drawn by a pattern, shape grid or composition
// whose only placeholder text is its title: it moves to any layout that has a
// title without losing content. A slide with body text, a picture or slots in
// placeholders does not.
func drawnOnCanvas(in *deckinput.SlideInput) bool {
	if in.Pattern == nil && in.ShapeGrid == nil && in.Compose == nil {
		return false
	}
	for _, c := range in.Content {
		if c.PlaceholderID != "title" {
			return false
		}
	}
	return true
}

func layoutBreadthDiagnostic(ir *DeckIR, bodySlides int, used map[string]bool, unused int, named []breadthProposal, current []string) diagnostics.Diagnostic {
	slides := make([]any, 0, len(named))
	parts := make([]string, 0, len(named))
	for _, p := range named {
		path := dottedToPointer(ir.slidePath(p.index))
		entry := map[string]any{"path": path, "slide_number": p.index + 1, "layout": p.layout, "missing_path": path + "/layout"}
		slides = append(slides, entry)
		now := "another layout"
		if p.index < len(current) && current[p.index] != "" {
			now = strconv.Quote(current[p.index])
			entry["current_layout"] = current[p.index]
		}
		parts = append(parts, fmt.Sprintf("%s (slide %d, now on %s) could use %s", path, p.index+1, now, strconv.Quote(p.layout)))
	}
	return diagnostics.Diagnostic{
		Code:     string(diagnostics.CodeSemanticLayoutBreadthNarrow),
		Severity: diagnostics.SeverityInfo,
		Path:     ir.slideListPath(),
		Message: fmt.Sprintf("a %d-slide deck sits on %d template layout(s) while the template has %d more content layouts unused; set `layout` on a slide to use one: %s; meta.layout_map binds a kind to a layout for the whole deck",
			bodySlides, len(used), unused, strings.Join(parts, "; ")),
		Details: map[string]any{
			"layouts_used":   len(used),
			"layouts_unused": unused,
			"field":          "layout",
			"slides":         slides,
		},
	}
}
