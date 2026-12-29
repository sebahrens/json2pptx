package main

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/templates"
)

// list_slide_kinds budgets (go-slide-creator-iubjb).
//
// The kind catalogue said "past its text budgets it degrades" without stating
// them, and the budgets that depend on the template — how long a title or a
// takeaway can be — were learned one refusal at a time: a 40-character closing
// title the catalogue allowed wrapped on a template whose closing title holds
// 20. A budgets request returns, per kind, every authored field's budget: the
// title, subtitle and takeaway measured on the named template (or the
// tightest of the shipped templates when none is named), and the fixed
// budgets the compiler enforces on every template.

// slideKindBudget is one authored field's text budget.
type slideKindBudget struct {
	// Field is the payload path under the slide; "[]" marks a list entry and
	// "+" joins fields that share one budget.
	Field string `json:"field"`
	// MaxChars is the most characters the field holds.
	MaxChars int `json:"max_chars,omitempty"`
	// MaxCharsPerLine is an approximate one-line writing budget.
	MaxCharsPerLine int `json:"max_chars_per_line,omitempty"`
	// MaxLines is the line count MaxChars assumes.
	MaxLines int `json:"max_lines,omitempty"`
	// EditorialTargetChars is the writing target used by the density advisory.
	EditorialTargetChars int `json:"editorial_target_chars,omitempty"`
	// MinItems / MaxItems bound a list field.
	MinItems int `json:"min_items,omitempty"`
	MaxItems int `json:"max_items,omitempty"`
	// Basis is "measured" (from the template's own placeholders and chrome
	// band) or "fixed" (the same on every template).
	Basis string `json:"basis"`
	Note  string `json:"note,omitempty"`
}

// slideKindBudgetBasis says which template(s) the measured budgets describe.
type slideKindBudgetBasis struct {
	// Template is the template the budgets were measured on.
	Template string `json:"template,omitempty"`
	// Templates lists the shipped templates whose tightest budget is reported
	// when no template was named.
	Templates []string `json:"templates,omitempty"`
	Note      string   `json:"note"`
}

// measuredTextBudget is one measured field: total characters, characters per
// line (titles) and the line count the total assumes.
type measuredTextBudget struct {
	MaxChars, PerLine, Lines int
	// Ordinary is a content title's length in ordinary words that still
	// validates clean, above MaxChars, which holds for any wording.
	Ordinary int
	Rail     bool
}

func (b measuredTextBudget) tighter(o measuredTextBudget) measuredTextBudget {
	// Keep the full measurement from the limiting placement. A narrow rail
	// and a horizontal title band can hold similar totals on different lines.
	if b.MaxChars == 0 || (o.MaxChars > 0 && o.MaxChars < b.MaxChars) {
		return o
	}
	return b
}

// Layout roles a kind's title is measured on.
const (
	budgetRoleCover   = "cover"
	budgetRoleSection = "section"
	budgetRoleClosing = "closing"
	budgetRoleContent = "content"
)

// templateTextBudgets are one template's measured budgets.
type templateTextBudgets struct {
	Title    map[string]measuredTextBudget // by layout role
	Subtitle map[string]measuredTextBudget // cover and closing
	Takeaway measuredTextBudget
	// KPIValue is the digits one kpi_snapshot value holds on one line, by KPI
	// count (2–6): the card narrows with the count and the theme face sets
	// the digit width (go-slide-creator-6xgxm).
	KPIValue map[int]int
	// ContentRail marks a template whose canonical content title is a vertical
	// rail (taller than wide): its budget is its own, and no other template's
	// should be capped by it (go-slide-creator-1m99q).
	ContentRail bool
	// RailMoves marks a rail template that also has horizontal (top-title)
	// content layouts: its content title budget is their two-line budget, and a
	// longer headline moves off the rail onto one of them (go-slide-creator-f6sxh).
	RailMoves bool
	// Bound is the title budget of the layouts the template binds to a kind, by
	// kind; set only for a named template (go-slide-creator-e9p5o).
	Bound map[string]boundTitleBudget
}

// kpiBudgetCounts are the KPI counts a kpi_snapshot slide renders as cards.
var kpiBudgetCounts = []int{2, 3, 4, 5, 6}

func (t templateTextBudgets) tighter(o templateTextBudgets) templateTextBudgets {
	out := templateTextBudgets{Title: map[string]measuredTextBudget{}, Subtitle: map[string]measuredTextBudget{}}
	for _, role := range []string{budgetRoleCover, budgetRoleSection, budgetRoleClosing, budgetRoleContent} {
		out.Title[role] = t.Title[role].tighter(o.Title[role])
		out.Subtitle[role] = t.Subtitle[role].tighter(o.Subtitle[role])
	}
	out.Takeaway = t.Takeaway.tighter(o.Takeaway)
	out.KPIValue = map[int]int{}
	for _, n := range kpiBudgetCounts {
		a, b := t.KPIValue[n], o.KPIValue[n]
		switch {
		case a == 0:
			out.KPIValue[n] = b
		case b == 0:
			out.KPIValue[n] = a
		default:
			out.KPIValue[n] = min(a, b)
		}
	}
	return out
}

// budgetLayoutRoles maps a layout's canonical type to the title role it
// carries. Content kinds render on the template's One Content layout or, for a
// pattern, its Blank + Title layout; the tighter title of the two is reported.
var budgetLayoutRoles = map[types.CanonicalLayoutType]string{
	types.CanonicalLayoutTitleSlide:     budgetRoleCover,
	types.CanonicalLayoutSectionDivider: budgetRoleSection,
	types.CanonicalLayoutClosing:        budgetRoleClosing,
	types.CanonicalLayoutOneContent:     budgetRoleContent,
	types.CanonicalLayoutBlankTitle:     budgetRoleContent,
}

// contentTitleBudget is the budget of a content headline on ph, judged by the
// validator's own title checks: what they leave clean. One number: the line
// width is the total over the lines it assumes, not the placeholder's full-size
// width beside a total that is fitted by shrinking. A line width in the band
// where a title wraps with a lone word on its last line is not clean: the
// longest one that is is shown, and the total over two such lines.
func contentTitleBudget(ph *types.PlaceholderInfo, l *types.LayoutMetadata, m measuredTextBudget) measuredTextBudget {
	// A title in a side rail sets on as many lines as its column holds: the budget
	// is where validation reports it, an overflow of that column.
	if l != nil && generator.IsSideTitle(l) {
		if n, lines := fitfindings.SideTitleBudget(ph, l); n > 0 && lines > 0 {
			return measuredTextBudget{MaxChars: n, PerLine: (n + lines - 1) / lines, Lines: lines, Rail: true}
		}
	}
	n := fitfindings.TitleBudgetChars(ph)
	if n == 0 {
		return m
	}
	m.MaxChars, m.Lines, m.PerLine = n, 2, (n+1)/2
	m.Ordinary = fitfindings.TitleOrdinaryChars(ph)
	// A one-line title strip holds one line: the total is the line width, and
	// no second line is advertised (go-slide-creator-gpsyz).
	if fitfindings.TitleLinesHeld(ph) < 2 {
		m.Lines, m.PerLine = 1, n
		return m
	}
	if l := fitfindings.TitleLineBudgetChars([]*types.PlaceholderInfo{ph}, m.PerLine); l > 0 && l < m.PerLine {
		// The total is the line width over its lines, to the rounding that
		// width leaves (a total of 2l-1 or 2l+1 wraps on lines of l): the
		// longest of them that validates clean is shown.
		m.PerLine, m.MaxChars = l, min(n, 2*l+m.Lines)
	}
	return m
}

// cleanOnEveryLayout lowers a content title budget that is the tightest of
// several layouts to a length no layout draws a one-word last line on: a title
// of the shown total goes onto whichever content layout the kind binds.
func cleanOnEveryLayout(b measuredTextBudget, phs []*types.PlaceholderInfo) measuredTextBudget {
	if b.MaxChars == 0 || b.Rail || len(phs) < 2 {
		return b
	}
	if n := fitfindings.TitleLineBudgetChars(phs, b.MaxChars); n > 0 && n < b.MaxChars {
		b.MaxChars = n
		if b.PerLine > (n+1)/2 {
			b.PerLine = (n + 1) / 2
		}
	}
	return b
}

// measureTemplateBudgets measures a template's title, subtitle and takeaway
// budgets: the numbers examine_template reports for the same placeholders, and
// the takeaway band the takeaway fit finding measures.
func measureTemplateBudgets(analysis *types.TemplateAnalysis) templateTextBudgets {
	out := templateTextBudgets{Title: map[string]measuredTextBudget{}, Subtitle: map[string]measuredTextBudget{}}
	var contentTitles []*types.PlaceholderInfo
	for _, rl := range budgetLayoutsByRole(analysis.Layouts) {
		role, layout := rl.role, rl.layout
		title, subtitle, horizontal := out.measureLayoutTitles(role, layout)
		contentTitles = append(contentTitles, horizontal...)
		if role == budgetRoleCover || role == budgetRoleClosing {
			total, oneLine, lines := generator.SubtitleCapacity(subtitle, title, cmp.Or(layout.BodyFont, analysis.Theme.BodyFont))
			out.Subtitle[role] = out.Subtitle[role].tighter(measuredTextBudget{MaxChars: total, PerLine: oneLine, Lines: lines})
		}
		if role == budgetRoleContent {
			_, _, budget := takeawayBandBudget(SlideInput{LayoutID: layout.ID, Takeaway: "x"}, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
			out.Takeaway = out.Takeaway.tighter(measuredTextBudget{MaxChars: budget.MaxChars, Lines: budget.MaxLines})
		}
	}
	// A kind binds to any of the template's content layouts, not only the
	// canonical one the budget is measured on: the shown total is clean on all.
	var horizontal measuredTextBudget
	for i := range analysis.Layouts {
		if budgetLayoutRoles[template.EffectiveCanonicalType(&analysis.Layouts[i])] != budgetRoleContent || generator.IsSideTitle(&analysis.Layouts[i]) {
			continue
		}
		for j := range analysis.Layouts[i].Placeholders {
			if ph := &analysis.Layouts[i].Placeholders[j]; ph.Type == types.PlaceholderTitle {
				contentTitles = append(contentTitles, ph)
				if out.ContentRail && !titleIsRail(ph) {
					if m := contentTitleBudget(ph, &analysis.Layouts[i], measuredTextBudget{}); m.MaxChars > horizontal.MaxChars {
						horizontal = m
					}
				}
			}
		}
	}
	if out.Title[budgetRoleContent].Rail && horizontal.MaxChars > 0 {
		// The rail's stacked-line budget is not what a long headline gets: the
		// engine moves it to a top-title layout, so that layout's budget is the
		// one an author writes to.
		// The roomiest of them: a kind bound to a narrower layout takes that
		// layout's budget (applyBoundTitle).
		out.Title[budgetRoleContent], out.RailMoves = horizontal, true
	} else {
		out.Title[budgetRoleContent] = cleanOnEveryLayout(out.Title[budgetRoleContent], contentTitles)
	}
	// A KPI value is fitted to its card's width in the theme's body face: the
	// measure the BODY_TOO_LONG finding applies to it. kpi_snapshot draws
	// cards (W23FILL2), a card gap apart.
	ctx := patterns.ExpandContext{
		Theme:        analysis.Theme,
		SlideWidth:   analysis.SlideWidth,
		SlideHeight:  analysis.SlideHeight,
		LayoutBounds: patternSlideBounds(analysis),
	}
	out.KPIValue = map[int]int{}
	for _, n := range kpiBudgetCounts {
		out.KPIValue[n] = patterns.KPICardsValueLineBudget(ctx, n)
	}
	return out
}

// titleIsRail reports a title box taller than it is wide: a designer's vertical
// title rail, which holds a word or two per line however long the slide's
// headline is.
func titleIsRail(ph *types.PlaceholderInfo) bool {
	return ph.Bounds.Width > 0 && ph.Bounds.Height > ph.Bounds.Width
}

// budgetRoleLayout is a layout a title role is measured on.
type budgetRoleLayout struct {
	role   string
	layout *types.LayoutMetadata
}

// budgetCanonicalLayouts are the canonical layout ids each role's slides are
// compiled onto: a DeckSpec slide carries layout_id "blank-title" (every
// pattern-drawn kind) or "content" (native text kinds), and the validator
// measures the title on exactly the layout that id resolves to. Measuring the
// tightest of every layout tagged One Content or Blank + Title instead gave 9
// characters on a template whose slides then validated at 52
// (go-slide-creator-41zq1).
var budgetCanonicalLayouts = []struct {
	role  string
	names []string
}{
	{budgetRoleCover, []string{"title"}},
	{budgetRoleSection, []string{"section"}},
	{budgetRoleClosing, []string{"closing"}},
	{budgetRoleContent, []string{"blank-title", "content"}},
}

// budgetLayoutsByRole returns the layouts each role is measured on: the ones
// the canonical ids resolve to, or, for a role none resolves for, every
// layout of that role's canonical type.
func budgetLayoutsByRole(layouts []types.LayoutMetadata) []budgetRoleLayout {
	var out []budgetRoleLayout
	for _, r := range budgetCanonicalLayouts {
		seen := map[string]bool{}
		before := len(out)
		for _, name := range r.names {
			id, ok := layout.ResolveCanonicalLayoutID(name, layouts)
			if !ok || seen[id] {
				continue
			}
			if l := slideinfer.FindLayoutByID(layouts, id); l != nil {
				seen[id] = true
				out = append(out, budgetRoleLayout{role: r.role, layout: l})
			}
		}
		if len(out) > before {
			continue
		}
		for i := range layouts {
			if budgetLayoutRoles[template.EffectiveCanonicalType(&layouts[i])] == r.role {
				out = append(out, budgetRoleLayout{role: r.role, layout: &layouts[i]})
			}
		}
	}
	return out
}

// kpiValueBudget states the measured kpis[].value budget: the most a value
// holds (with the fewest KPIs) and, in the note, the counts that hold fewer.
func kpiValueBudget(perCount map[int]int) (slideKindBudget, bool) {
	most := 0
	for _, n := range kpiBudgetCounts {
		most = max(most, perCount[n])
	}
	if most == 0 {
		return slideKindBudget{}, false
	}
	var tighter []string
	for _, n := range kpiBudgetCounts {
		if c := perCount[n]; c > 0 && c < most {
			tighter = append(tighter, fmt.Sprintf("%d with %d KPIs", c, n))
		}
	}
	note := "digits on one line at any KPI count"
	if len(tighter) > 0 {
		note = "digits on one line; " + strings.Join(tighter, ", ")
	}
	note += " — capitals run wider. Past it the value is reported as BODY_TOO_LONG: shorten it or show fewer KPIs"
	return slideKindBudget{Field: "kpis[].value", MaxChars: most, MaxLines: 1, Basis: "measured", Note: note}, true
}

// budgetRoleForKind is the layout role a kind's title is measured on, or ""
// for the raw escape hatch, which authors its own slide.
func budgetRoleForKind(k semantic.SlideKind) string {
	switch k {
	case semantic.KindTitle:
		return budgetRoleCover
	case semantic.KindSection:
		return budgetRoleSection
	case semantic.KindClosing:
		return budgetRoleClosing
	case semantic.KindRawJSON2pptx, semantic.KindLayoutPage:
		return ""
	}
	return budgetRoleContent
}

// slideKindBudgets assembles a kind's budgets: the measured title, subtitle
// and takeaway for the fields the kind reads, then its fixed budgets.
func slideKindBudgets(k semantic.SlideKind, measured templateTextBudgets) []slideKindBudget {
	role := budgetRoleForKind(k)
	if role == "" {
		return nil
	}
	reads := map[string]bool{}
	for _, name := range semantic.PayloadFieldNames(k) {
		reads[name] = true
	}
	var out []slideKindBudget
	if m := measured.Title[role]; reads["title"] && m.MaxChars > 0 {
		m, note := applyBoundTitle(k, m, measured)
		tb := slideKindBudget{Field: "title", MaxChars: m.MaxChars, MaxCharsPerLine: m.PerLine,
			MaxLines: m.Lines, Basis: "measured", Note: note}
		if k == semantic.KindClosing {
			tb.EditorialTargetChars = semantic.ClosingTitleEditorialTargetChars
		}
		if m.Rail {
			tb.Note = joinBudgetNote(tb.Note, "side rail with short stacked lines. Characters per line are an average. Near-word-per-line titles can trigger TITLE_FRAGMENTED even when they fit")
		} else if role == budgetRoleContent && measured.RailMoves && note == "" {
			tb.Note = joinBudgetNote(tb.Note, "two lines on a top-title layout; a longer headline moves off the side rail onto one")
			if m.Ordinary > m.MaxChars {
				tb.Note = joinBudgetNote(tb.Note, fmt.Sprintf("ordinary wording can hold about %d characters", m.Ordinary))
			}
		} else if role == budgetRoleContent && m.Ordinary > m.MaxChars {
			tb.Note = joinBudgetNote(tb.Note, fmt.Sprintf("ordinary wording can hold about %d characters", m.Ordinary))
		}
		out = append(out, tb)
	}
	if m := measured.Subtitle[role]; reads["subtitle"] && k != semantic.KindStat && m.MaxChars > 0 {
		out = append(out, slideKindBudget{Field: "subtitle", MaxChars: m.MaxChars, MaxCharsPerLine: m.PerLine,
			MaxLines: m.Lines, Basis: "measured", Note: "Aim for max_chars_per_line to avoid SUBTITLE_WRAPS. Max_chars estimates fit when the subtitle wraps."})
	}
	if m := measured.Takeaway; reads["takeaway"] && m.MaxChars > 0 {
		out = append(out, slideKindBudget{Field: "takeaway", MaxChars: m.MaxChars, MaxLines: m.Lines, Basis: "measured"})
	}
	for _, b := range semantic.KindFieldBudgets(k) {
		// A KPI value's line depends on the template's face and the KPI count:
		// the measured budget replaces the fixed hard maximum.
		if k == semantic.KindKPISnapshot && b.Field == "kpis[].value" {
			if m, ok := kpiValueBudget(measured.KPIValue); ok {
				out = append(out, m)
				continue
			}
		}
		out = append(out, slideKindBudget{Field: b.Field, MaxChars: b.MaxChars, MinItems: b.MinItems, MaxItems: b.MaxItems, Basis: "fixed", Note: b.Note})
	}
	return out
}

func joinBudgetNote(note, detail string) string {
	if note == "" {
		return detail
	}
	return note + ". " + detail
}

// embeddedTemplateNames lists the templates embedded in the binary.
func embeddedTemplateNames() []string {
	entries, err := fs.ReadDir(templates.Embedded, ".")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".pptx") {
			names = append(names, strings.TrimSuffix(e.Name(), ".pptx"))
		}
	}
	sort.Strings(names)
	return names
}

// newBudgetTemplateCache is the template cache budgets are measured through
// when no server config supplies one (the CLI's `semantic kinds`).
func newBudgetTemplateCache() *template.MemoryCache { return template.NewMemoryCache(time.Hour) }

// analyzeTemplateBytes analyses an embedded template: the parser needs a file,
// so the bytes go to a temporary one named after the template.
func analyzeTemplateBytes(name string, data []byte, cache types.TemplateCache) (*types.TemplateAnalysis, error) {
	dir, err := os.MkdirTemp("", "json2pptx-budgets-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, name+".pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	return getOrAnalyzeTemplate(path, cache)
}

// shippedBudgets caches the tightest measured budgets across the shipped
// templates: they are embedded, so the answer cannot change while the process
// runs.
var shippedBudgets struct {
	once   sync.Once
	value  templateTextBudgets
	names  []string
	failed error
}

// tightestShippedBudgets measures every shipped template once and keeps, per
// field, the tightest budget: copy written to it fits all of them.
func tightestShippedBudgets() (templateTextBudgets, []string, error) {
	s := &shippedBudgets
	s.once.Do(func() {
		cache := newBudgetTemplateCache()
		for _, name := range embeddedTemplateNames() {
			data, err := fs.ReadFile(templates.Embedded, name+".pptx")
			if err != nil {
				s.failed = fmt.Errorf("read shipped template %s: %w", name, err)
				return
			}
			analysis, err := analyzeTemplateBytes(name, data, cache)
			if err != nil {
				s.failed = fmt.Errorf("analyze shipped template %s: %w", name, err)
				return
			}
			measured := measureTemplateBudgets(analysis)
			if measured.ContentRail {
				// A rail's own budget is shown for that template; the number
				// for "any shipped template" is the other templates' tightest.
				measured.Title[budgetRoleContent] = measuredTextBudget{}
			}
			if len(s.names) == 0 {
				s.value = measured
			} else {
				s.value = s.value.tighter(measured)
			}
			s.names = append(s.names, name)
		}
	})
	return s.value, s.names, s.failed
}

// patternSlideBounds is the rectangle a drawn kind's pattern expands in: the
// render's own geometry for a pattern slide (the layout's content zone under
// the deck's rhythm grid, less side art and corner art), not the template's
// virtual layout, which is wider on templates with margin decoration. A drawn
// kind compiles onto the canonical content layouts (budgetCanonicalLayouts),
// so the narrowest zone among those is the measure; a designer template's
// three-column or picture layouts are never a KPI row's home and must not
// set it.
func patternSlideBounds(analysis *types.TemplateAnalysis) patterns.LayoutBounds {
	out := layoutBoundsFromLayouts(analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	found := false
	for _, l := range patternHostLayouts(analysis.Layouts) {
		probe := SlideInput{LayoutID: l.ID, Pattern: &PatternInput{Name: "kpi-6up"}}
		rhythm := resolvedValidRhythmGrid(&PresentationInput{Slides: []SlideInput{probe}}, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
		_, b := patternExpansionGeometry(probe, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, rhythm)
		if b.CX <= 0 || b.CY <= 0 {
			continue
		}
		if !found || b.CX < out.Width {
			out = patterns.LayoutBounds{X: b.X, Y: b.Y, Width: b.CX, Height: b.CY}
			found = true
		}
	}
	return out
}

// patternHostLayouts are the layouts a pattern-drawn kind is expanded on: the
// "blank-title" layout every such slide compiles onto (a DeckSpec pattern slide
// carries layout_id blank-title), not "content", which only native text kinds
// bind. The narrower of the two (a designer template's rail-titled One Content)
// would state a width the pattern never draws in. A template that resolves no
// blank-title falls back to every content-role layout.
func patternHostLayouts(layouts []types.LayoutMetadata) []*types.LayoutMetadata {
	if id, ok := layout.ResolveCanonicalLayoutID("blank-title", layouts); ok {
		// Generation moves a pattern off a rail or a short body
		// (roomierCompositionHost): the budget reads the page it lands on.
		id = roomierCompositionHost(SlideInput{LayoutID: id, Pattern: &PatternInput{Name: "kpi-6up"}}, id, layouts)
		if l := slideinfer.FindLayoutByID(layouts, id); l != nil {
			return []*types.LayoutMetadata{l}
		}
	}
	var out []*types.LayoutMetadata
	for _, rl := range budgetLayoutsByRole(layouts) {
		if rl.role == budgetRoleContent {
			out = append(out, rl.layout)
		}
	}
	return out
}

func (t *templateTextBudgets) measureLayoutTitles(role string, layout *types.LayoutMetadata) (title, subtitle *types.PlaceholderInfo, contentTitles []*types.PlaceholderInfo) {

	for j := range layout.Placeholders {
		ph := &layout.Placeholders[j]
		switch ph.Type {
		case types.PlaceholderTitle:
			if title == nil {
				title = ph
			}
			perLine := generator.ReportedMaxCharsPerLine(ph)
			m := measuredTextBudget{MaxChars: generator.ReportedMaxChars(ph), PerLine: perLine}
			if perLine > 0 {
				m.Lines = max(1, m.MaxChars/perLine)
			}
			if role == budgetRoleContent {
				m = contentTitleBudget(ph, layout, m)
				if !m.Rail {
					contentTitles = append(contentTitles, ph)
				}
				t.ContentRail = t.ContentRail || titleIsRail(ph)
			}
			t.Title[role] = t.Title[role].tighter(m)
		case types.PlaceholderSubtitle:
			if subtitle == nil {
				subtitle = ph
			}
		}
	}
	return title, subtitle, contentTitles
}
