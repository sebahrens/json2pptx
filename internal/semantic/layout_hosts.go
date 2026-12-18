package semantic

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Layout hosts (go-slide-creator-esqnl). validate_deck_spec and
// render_deck_spec name, per slide, the template layout that holds the slide's
// content in its own boxes, or say the slide is drawn on a page and why no
// layout of the template hosts it, so an agent that wants a native layout knows
// which to name in `layout` instead of guessing.

// LayoutHost is where one slide landed.
type LayoutHost struct {
	Slide  int      `json:"slide"`           // 1-based
	Kind   string   `json:"kind"`            // the DeckSpec kind
	Layout string   `json:"layout"`          // the template layout the slide sits on
	Drawn  bool     `json:"drawn,omitempty"` // the layout is only the page: a pattern or grid draws the content
	Why    string   `json:"why,omitempty"`   // for a drawn slide: why no layout hosts it
	Hosts  []string `json:"hosts,omitempty"` // for a drawn slide: layouts that could host its kind
}

// String is the compact form an agent reads: `3 table: One Content` for a
// hosted slide, `4 kpi_snapshot: drawn on Title Only (why; hosts: A, B)`.
func (h LayoutHost) String() string {
	if !h.Drawn {
		return fmt.Sprintf("%d %s: %s", h.Slide, h.Kind, h.Layout)
	}
	var note []string
	if h.Why != "" {
		note = append(note, h.Why)
	}
	if len(h.Hosts) > 0 {
		// Each name is quoted exactly as `layout` takes it and the names are
		// listed, not piped: "One Content | Title Only" was typed back as one
		// name (go-slide-creator-i2djn).
		quoted := make([]string, len(h.Hosts))
		for i, name := range h.Hosts {
			quoted[i] = strconv.Quote(name)
		}
		note = append(note, "try layout: "+strings.Join(quoted, ", "))
	}
	s := fmt.Sprintf("%d %s: drawn on %s", h.Slide, h.Kind, h.Layout)
	if len(note) > 0 {
		s += " (" + strings.Join(note, "; ") + ")"
	}
	return s
}

// drawnFormBetter is the binder's reason when the drawn form is the better one
// (internal/semantic/slides/layout_bound.go): no layout is then a better host.
const drawnFormBetter = "the drawn form holds the slide better"

// layoutHostsNamed is how many layouts a drawn slide's note names.
const layoutHostsNamed = 2

// outcomeReason is the reason a bind outcome gives for the slide staying
// drawn, the nearest refusal's when it has one.
func outcomeReason(out slides.BindOutcome) string {
	if len(out.Refusals) > 0 {
		return out.Refusals[0]
	}
	return out.Reason
}

// noteLayoutMiss records why the layout binder left slide i on its pattern.
func (r *CompileResult) noteLayoutMiss(i int, why string) {
	if why == "" {
		return
	}
	if r.layoutMiss == nil {
		r.layoutMiss = map[int]string{}
	}
	r.layoutMiss[i] = why
}

// shortWhy is a binder refusal in one clause an agent reads at a glance: the
// layout id prefix and the explanation after the first semicolon are dropped.
func shortWhy(why string) string {
	if i := strings.Index(why, `": `); i >= 0 && strings.HasPrefix(why, "layout ") {
		why = why[i+3:]
	}
	if i := strings.Index(why, "; "); i >= 0 {
		why = why[:i]
	}
	return why
}

// distinctLayoutNames keeps the first n names of layouts that differ in their
// placeholders (a colour variant of the same layout adds nothing), never the
// layout the slide already sits on.
func distinctLayoutNames(analysis *types.TemplateAnalysis, names []string, curID string, n int, accepts func(name string, lm *types.LayoutMetadata) bool) []string {
	seen := map[string]bool{}
	var out []string
	for _, name := range names {
		lm := templateLayoutNamed(analysis, name)
		if lm == nil || lm.ID == curID || seen[layoutSignature(lm)] || !accepts(name, lm) {
			continue
		}
		seen[layoutSignature(lm)] = true
		out = append(out, shortLayoutName(analysis, lm, name))
		if len(out) == n {
			break
		}
	}
	return out
}

// hostingLayouts are up to layoutHostsNamed layouts an agent can name in
// `layout` for a drawn slide and have taken: first those whose own boxes hold
// the slide's kind (the binder is run on a copy of the slide), then those the
// pattern can be drawn on (hostableLayout).
//
// A layout is offered only when it is better for this slide
// (go-slide-creator-i2djn): one whose own boxes hold the kind always is; a page
// to draw on is offered only when why says the layout the slide sits on is the
// problem, never when the drawn form is the better one or nothing is wrong.
func hostingLayouts(ir *DeckIR, si *SlideIR, sl *deckinput.SlideInput, analysis *types.TemplateAnalysis, catalog slides.KindLayouts, menu TemplateLayoutMenu, curID, why string) []string {
	kind := string(si.Kind)
	hosted := distinctLayoutNames(analysis, menu.ByKind[kind], curID, layoutHostsNamed, func(name string, _ *types.LayoutMetadata) bool {
		return layoutHoldsSlide(ir, si, kind, name, catalog)
	})
	if len(hosted) >= layoutHostsNamed || why == "" || strings.Contains(why, drawnFormBetter) {
		return hosted
	}
	drawn := distinctLayoutNames(analysis, drawnLayoutNames(analysis, curID), curID, layoutHostsNamed, func(_ string, lm *types.LayoutMetadata) bool {
		ok, _ := hostableLayout(lm, analysis, si.Kind, sl)
		return ok
	})
	for _, d := range drawn {
		if len(hosted) < layoutHostsNamed && !slices.Contains(hosted, d) {
			hosted = append(hosted, d)
		}
	}
	return hosted
}

// layoutHoldsSlide reports whether the kind's layout of that name takes the
// slide under the binder's own fit gates (a body far larger than the text is a
// miss), as it would by default: an author who names a layout waives the fill
// gate, but a layout offered as a host should not read as an empty page.
func layoutHoldsSlide(ir *DeckIR, si *SlideIR, kind, name string, catalog slides.KindLayouts) bool {
	slideCat, ok := slideKindCatalog(ir, si, kind, catalog)
	if !ok {
		return false
	}
	l, found := findKindLayout(slideCat[kind], name)
	if !found {
		return false
	}
	in := slides.Input{
		SourceIndex: si.SourceIndex, SourcePath: si.SourcePath, Title: si.Title, Takeaway: si.Takeaway,
		Pattern: si.Visual.Pattern, Layout: si.Visual.Layout, Body: si.Body,
	}
	return slides.BindOnLayout(kind, in, slides.KindLayouts{kind: {l}}, "").Slide != nil
}

// shortLayoutName is the plain display name of lm when `layout` resolves it
// alone, else name as the menu spells it.
func shortLayoutName(analysis *types.TemplateAnalysis, lm *types.LayoutMetadata, name string) string {
	if n := strings.TrimSpace(lm.Name); n != "" && templateLayoutNamed(analysis, n) == lm {
		return n
	}
	return name
}

// NoteLayoutHosts fills result.Hosts from where the binders left each slide.
// It runs after them, where the template is known.
func NoteLayoutHosts(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return
	}
	menu, catalog := TemplateLayoutsFor(analysis), KindLayoutCatalogFor(analysis)
	result.Hosts = result.Hosts[:0]
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if si.Kind == KindTitle {
			continue
		}
		name := sl.LayoutID
		if lm := currentSlideLayout(sl.LayoutID, analysis); lm != nil {
			name = layoutRef(lm)
		}
		h := LayoutHost{Slide: i + 1, Kind: string(si.Kind), Layout: name}
		if drawnSlide(sl) {
			h.Drawn = true
			h.Why = shortWhy(result.layoutMiss[i])
			curID := ""
			if lm := currentSlideLayout(sl.LayoutID, analysis); lm != nil {
				curID = lm.ID
			}
			h.Hosts = hostingLayouts(result.IR, si, sl, analysis, catalog, menu, curID, h.Why)
			if h.Why == "" && len(h.Hosts) == 0 {
				h.Why = "no layout of this template has boxes for this kind"
			}
		}
		result.Hosts = append(result.Hosts, h)
	}
}

// LayoutHostLines is Hosts in the compact one-string-per-slide form.
func (r *CompileResult) LayoutHostLines() []string {
	if r == nil || len(r.Hosts) == 0 {
		return nil
	}
	out := make([]string, len(r.Hosts))
	for i, h := range r.Hosts {
		out[i] = h.String()
	}
	return out
}
