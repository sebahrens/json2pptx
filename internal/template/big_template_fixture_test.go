package template

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The large designer-template fixture (go-slide-creator-34943): 66 layouts on
// two masters, built in memory by internal/testutil/bigtemplate. These tests
// pin analysis, conformance and layout resolution/addressing over it. Each
// assertion that a still-open bead breaks goes through bigtemplate.KnownDefect,
// which skips that one subtest with the bead id until the fix lands.

type bigAnalysis struct {
	fx       *bigtemplate.Fixture
	path     string
	analysis *types.TemplateAnalysis
	byID     map[string]types.LayoutMetadata
}

func analyzeBig(t *testing.T, opts bigtemplate.Options) *bigAnalysis {
	t.Helper()
	fx := bigtemplate.MustBuild(t, opts)
	path := fx.WriteFile(t, "big.pptx")
	analysis, err := Analyze(path, nil, false)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	b := &bigAnalysis{fx: fx, path: path, analysis: analysis, byID: map[string]types.LayoutMetadata{}}
	for _, l := range analysis.Layouts {
		b.byID[l.ID] = l
	}
	return b
}

var (
	defaultBigOnce sync.Once
	defaultBig     *bigAnalysis
)

// sharedBig analyses the default fixture once for the whole package run.
func sharedBig(t *testing.T) *bigAnalysis {
	t.Helper()
	defaultBigOnce.Do(func() { defaultBig = analyzeBig(t, bigtemplate.DefaultOptions()) })
	if defaultBig == nil {
		t.Fatal("default big template analysis failed in an earlier test")
	}
	return defaultBig
}

func (b *bigAnalysis) layout(t *testing.T, key string) types.LayoutMetadata {
	t.Helper()
	spec := b.fx.ByKey(key)
	l, ok := b.byID[spec.ID]
	if !ok {
		t.Fatalf("analysis has no layout %s (%s)", spec.ID, key)
	}
	return l
}

func TestBigTemplateCatalog(t *testing.T) {
	b := sharedBig(t)
	if got := len(b.analysis.Layouts); got != 66 {
		t.Fatalf("analysed %d layouts, want 66", got)
	}
	if len(b.fx.Bytes) > 200<<10 {
		t.Errorf("fixture is %d bytes; keep the in-memory template small", len(b.fx.Bytes))
	}

	t.Run("every layout is analysed with its display name and placeholders", func(t *testing.T) {
		for _, spec := range b.fx.Layouts {
			l, ok := b.byID[spec.ID]
			if !ok {
				t.Errorf("%s (%s) missing from analysis", spec.ID, spec.Key)
				continue
			}
			if l.Name != spec.Name {
				t.Errorf("%s name = %q, want %q", spec.ID, l.Name, spec.Name)
			}
			if len(l.Placeholders) != len(spec.Placeholders) {
				t.Errorf("%s (%s): %d placeholders, want %d", spec.ID, spec.Key, len(l.Placeholders), len(spec.Placeholders))
			}
		}
	})

	t.Run("placeholder ids are unique and canonical despite duplicated and empty names", func(t *testing.T) {
		for _, spec := range b.fx.Layouts {
			l := b.byID[spec.ID]
			seen := map[string]bool{}
			counts := map[string]int{}
			for _, p := range l.Placeholders {
				if p.ID == "" || seen[p.ID] {
					t.Errorf("%s (%s): empty or duplicate placeholder id %q in %v", spec.ID, spec.Key, p.ID, placeholderIDs(l))
				}
				seen[p.ID] = true
				// Canonical ids: title, subtitle, body[_N], image[_N], table, chart.
				base := p.ID
				if i := strings.LastIndex(base, "_"); i > 0 {
					base = base[:i]
				}
				switch p.Type {
				case types.PlaceholderTitle:
					if p.ID != "title" {
						t.Errorf("%s (%s): title placeholder id %q", spec.ID, spec.Key, p.ID)
					}
				case types.PlaceholderBody, types.PlaceholderImage, types.PlaceholderTable, types.PlaceholderChart:
					if base != string(p.Type) {
						t.Errorf("%s (%s): %s placeholder id %q is not a canonical %q id", spec.ID, spec.Key, p.Type, p.ID, p.Type)
					}
					counts[string(p.Type)]++
				}
			}
			if counts["table"] > 1 || counts["chart"] > 1 {
				t.Errorf("%s: more than one table/chart slot is not part of this fixture", spec.ID)
			}
		}
	})

	t.Run("layout_hints reach the analysed layouts", func(t *testing.T) {
		for _, spec := range b.fx.Layouts {
			if spec.Alias == "" {
				continue
			}
			l := b.byID[spec.ID]
			if l.Hint == nil || !slices.Contains(l.Hint.Aliases, spec.Alias) {
				t.Errorf("%s (%s) lost its alias %q: hint %+v", spec.ID, spec.Key, spec.Alias, l.Hint)
			}
		}
		if l := b.layout(t, "variant-01"); !slices.Contains(l.Tags, "deprecated") || l.AutoSelectable() {
			t.Errorf("Content Variant 01 is deprecated in the metadata but tags=%v autoSelectable=%v", l.Tags, l.AutoSelectable())
		}
		if l := b.layout(t, "variant-02"); l.AutoSelectable() {
			t.Error("Content Variant 02 has selection never but is auto-selectable")
		}
		dark := b.layout(t, "title-only-bgref")
		if dark.Hint == nil || dark.Hint.VariantOf != "plain-title" || dark.AutoSelectable() {
			t.Errorf("Title Only Dark should be an explicit-only variant of plain-title: %+v", dark.Hint)
		}
		stat := b.layout(t, "stat-3")
		if stat.Hint == nil || stat.Hint.Kind != "stat" || stat.Hint.Slots["stat_1.value"].Idx != 10 {
			t.Errorf("Stat 3-up lost its kind/slots hint: %+v", stat.Hint)
		}
	})

	t.Run("backgrounds: bgRef, gradient, photo and a clrMapOvr-inverted layout", func(t *testing.T) {
		if l := b.layout(t, "one-content"); l.BackgroundHex != "#FFFFFF" || l.BackgroundUnknown {
			t.Errorf("plain layout background = %q unknown=%v", l.BackgroundHex, l.BackgroundUnknown)
		}
		for _, key := range []string{"title-only-bgref", "statement"} {
			if l := b.layout(t, key); l.BackgroundHex != "#1B2A4A" || l.BackgroundRef != "dk2" {
				t.Errorf("%s bgRef background = %q ref %q, want #1B2A4A dk2", key, l.BackgroundHex, l.BackgroundRef)
			}
		}
		for _, key := range []string{"title-only-gradient", "photo-background"} {
			if l := b.layout(t, key); !l.BackgroundUnknown || l.BackgroundHex != "" {
				t.Errorf("%s has no single canvas colour but reports %q unknown=%v", key, l.BackgroundHex, l.BackgroundUnknown)
			}
		}
		if l := b.layout(t, "title-only-clrmap"); l.BackgroundHex != "#000000" {
			t.Errorf("bg1 under overrideClrMapping bg1=dk1 resolves to %q (%q), want #000000", l.BackgroundHex, l.BackgroundRef)
		}
		t.Run("full-bleed dark shape behind the placeholders", func(t *testing.T) {
			l := b.layout(t, "title-only-bleed")
			if l.BackgroundHex == "#FFFFFF" && !l.BackgroundUnknown {
				t.Errorf("a full-slide dk2 rectangle covers the white canvas but the layout is judged against %q", l.BackgroundHex)
			}
		})
	})
}

func placeholderIDs(l types.LayoutMetadata) []string {
	ids := make([]string, 0, len(l.Placeholders))
	for _, p := range l.Placeholders {
		ids = append(ids, p.ID)
	}
	return ids
}

// Analysis must not depend on the order of the archive entries.
func TestBigTemplateAnalysisIgnoresZipOrder(t *testing.T) {
	sorted := bigtemplate.DefaultOptions()
	sorted.ShuffleZip = false
	a, b := sharedBig(t), analyzeBig(t, sorted)
	if a.fx.Hash() == b.fx.Hash() {
		t.Fatal("the two fixtures should differ in archive order")
	}
	for id, la := range a.byID {
		lb, ok := b.byID[id]
		if !ok {
			t.Errorf("%s missing from the sorted-archive analysis", id)
			continue
		}
		if la.Name != lb.Name || la.CanonicalType != lb.CanonicalType || !slices.Equal(la.Tags, lb.Tags) ||
			!slices.Equal(placeholderIDs(la), placeholderIDs(lb)) || la.BackgroundHex != lb.BackgroundHex {
			t.Errorf("%s (%q) analyses differently by archive order: %v/%v vs %v/%v", id, la.Name, la.Tags, placeholderIDs(la), lb.Tags, placeholderIDs(lb))
		}
	}
}

// The conformance report over the fixture, as counts of FAIL / WARN per check.
// A new check, or a check that changes status, is a deliberate edit here.
func TestBigTemplateConformanceSnapshot(t *testing.T) {
	b := sharedBig(t)
	report, err := CheckConformance(b.fx.WriteFile(t, "conformance.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	fails, warns := 0, 0
	for _, c := range report.Checks {
		switch c.Status {
		case ConformanceStatusFail:
			fails++
			got = append(got, "FAIL "+c.Category+": "+c.Check)
		case ConformanceStatusWarn:
			warns++
			got = append(got, "WARN "+c.Category+": "+c.Check)
		}
	}
	sort.Strings(got)
	want := []string{
		"WARN content: No fixed text in layout shapes",
		"WARN geometry: Content title geometry consistent",
		"WARN layout: Duplicate layout signature",
		"WARN layout: No conflicting structural tags",
		"WARN placeholder: Section Divider: has Section Number placeholder",
		"WARN theme: Theme: all slide masters share one theme",
	}
	if !slices.Equal(got, want) {
		t.Errorf("conformance FAIL/WARN checks changed (%d fail, %d warn):\n got  %s\n want %s", fails, warns, strings.Join(got, "\n      "), strings.Join(want, "\n      "))
	}
	if !report.Pass || fails != 0 {
		t.Errorf("the fixture must pass conformance: pass=%v fails=%d", report.Pass, fails)
	}
}

// Every canonical layout id resolves, deterministically, to a layout that
// really serves the role.
func TestBigTemplateCanonicalResolution(t *testing.T) {
	b := sharedBig(t)
	// The second master repeats Section Divider with no hint, so either
	// master's layout is a correct host for "section" (lowest slideLayoutN wins).
	wantKey := map[string][]string{
		"title": {"title-slide"}, "content": {"one-content"}, "section": {"section", "section-m2"}, "closing": {"closing"},
		"two-column": {"two-content"}, "blank-title": {"blank-title"}, "blank-canvas": {"blank"}, "agenda": {"agenda"},
	}
	// image-left / right resolve to a native picture host (the fixture has a
	// plain, a circle and a tilted one), so only the role is pinned.
	roleOnly := map[string]string{"image-left": "image-left", "image-right": "image-right", "quote": "quote"}

	for _, name := range layout.CanonicalNames() {
		t.Run(name, func(t *testing.T) {
			id, ok := layout.ResolveCanonicalLayoutID(name, b.analysis.Layouts)
			if !ok {
				t.Skipf("canonical id %q has no host in this fixture by design", name)
			}
			l, found := b.byID[id]
			if !found {
				t.Fatalf("%s resolved to %q, which is not a layout of the template", name, id)
			}
			if !l.AutoSelectable() {
				t.Errorf("%s resolved to %s (%q), which the metadata keeps out of canonical resolution", name, id, l.Name)
			}
			if keys, pinned := wantKey[name]; pinned {
				var wants []string
				for _, key := range keys {
					wants = append(wants, b.fx.ByKey(key).ID)
				}
				if !slices.Contains(wants, id) {
					t.Errorf("%s -> %s (%q), want one of %v", name, id, l.Name, wants)
				}
			}
			if tag, pinned := roleOnly[name]; pinned && !slices.Contains(l.Tags, tag) && !slices.Contains(l.Tags, "quote") && !slices.Contains(l.Tags, "statement") {
				t.Errorf("%s -> %s (%q) tags %v do not name the role", name, id, l.Name, l.Tags)
			}
		})
	}
}

// Resolution is a pure function of the layouts, not of archive entry order.
func TestBigTemplateResolutionIgnoresZipOrder(t *testing.T) {
	for _, hints := range []bool{true, false} {
		t.Run(fmt.Sprintf("hints=%v", hints), func(t *testing.T) {
			var runs [2]*bigAnalysis
			for i, shuffle := range []bool{true, false} {
				o := bigtemplate.DefaultOptions()
				o.Hints, o.ShuffleZip = hints, shuffle
				runs[i] = analyzeBig(t, o)
			}
			names := append(layout.CanonicalNames(), "image-left", "three-column", "four-column", "agenda", "2-col", "sidebar-right")
			for _, name := range names {
				a, aok := layout.ResolveCanonicalLayoutID(name, runs[0].analysis.Layouts)
				c, cok := layout.ResolveCanonicalLayoutID(name, runs[1].analysis.Layouts)
				if a != c || aok != cok {
					t.Errorf("resolution depends on archive order: %s: %s (%q) vs %s (%q)", name, a, runs[0].byID[a].Name, c, runs[1].byID[c].Name)
				}
			}
			// The plain N-column layout wins over stat / team layouts that
			// carry the same columns-N tag (go-slide-creator-kylqp).
			for name, want := range map[string]string{"three-column": "3 Columns", "four-column": "4 Columns"} {
				for _, r := range runs {
					id, ok := layout.ResolveCanonicalLayoutID(name, r.analysis.Layouts)
					if got := r.byID[id].Name; !ok || got != want {
						t.Errorf("%s resolves to %q (%s), want the plain %q layout", name, got, id, want)
					}
				}
			}
		})
	}
}

// layout_id forms: slideLayoutN, display name, metadata alias, case and
// whitespace variants, and the ambiguity a second master creates.
func TestBigTemplateLayoutAddressing(t *testing.T) {
	b := sharedBig(t)
	layouts := b.analysis.Layouts

	t.Run("slideLayoutN passes through for every layout, including stems 10 and 50", func(t *testing.T) {
		for _, spec := range b.fx.Layouts {
			if id, ok := layout.ResolveCanonicalLayoutID(spec.ID, layouts); !ok || id != spec.ID {
				t.Errorf("%s -> %q %v", spec.ID, id, ok)
			}
		}
		if got := b.fx.ByKey("comparison").ID; got != "slideLayout50" {
			t.Errorf("fixture pin: comparison is %s, want slideLayout50", got)
		}
	})

	t.Run("unique display names resolve, ignoring case and spacing", func(t *testing.T) {
		cases := map[string]string{
			"Picture Left": "picture-left", "picture   left": "picture-left", "STAT 3-UP": "stat-3",
			"Title Only Quiet": "title-only-space", "Title Only Quiet ": "title-only-space",
			"Content With Footer": "content-footers", "Team 4": "team-4", "Tilted Photo": "picture-rotated",
		}
		for name, key := range cases {
			id, ok := layout.ResolveCanonicalLayoutID(name, layouts)
			if want := b.fx.ByKey(key).ID; !ok || id != want {
				t.Errorf("%q -> %q %v, want %s", name, id, ok, want)
			}
		}
	})

	t.Run("a name shared by two masters is ambiguous with sorted candidates", func(t *testing.T) {
		id, candidates := layout.ResolveLayoutDisplayName("Stat Hero", layouts)
		want := []string{b.fx.ByKey("stat-hero").ID, b.fx.ByKey("stat-hero-m2").ID}
		sort.Slice(want, func(i, j int) bool { return layoutNumber(want[i]) < layoutNumber(want[j]) })
		if id != "" || !slices.Equal(candidates, want) {
			t.Errorf("Stat Hero -> %q %v, want ambiguity %v", id, candidates, want)
		}
		if got, ok := layout.ResolveCanonicalLayoutID("Stat Hero", layouts); ok {
			t.Errorf("ambiguous display name must not resolve, got %s", got)
		}
	})

	t.Run("metadata aliases", func(t *testing.T) {
		for _, spec := range b.fx.Layouts {
			if spec.Alias == "" {
				continue
			}
			for _, alias := range []string{spec.Alias, strings.ToUpper(spec.Alias), " " + spec.Alias + " "} {
				if id, ok := layout.ResolveCanonicalLayoutID(alias, layouts); !ok || id != spec.ID {
					t.Errorf("alias %q -> %q %v, want %s", alias, id, ok, spec.ID)
				}
			}
		}
	})

	t.Run("a layout named like a canonical id is reached by slideLayoutN, canonical wins by name", func(t *testing.T) {
		named := b.fx.ByKey("name-is-title")
		if id, _ := layout.ResolveCanonicalLayoutID("title", layouts); id == named.ID {
			t.Errorf("layout_id title resolved to the layout merely named %q", named.Name)
		}
		if id, ok := layout.ResolveCanonicalLayoutID(named.ID, layouts); !ok || id != named.ID {
			t.Errorf("%s not addressable by id", named.ID)
		}
	})

	t.Run("unknown names do not resolve", func(t *testing.T) {
		for _, name := range []string{"no such layout", "slide layout 3", "idx:3", ""} {
			if id, ok := layout.ResolveCanonicalLayoutID(name, layouts); ok {
				t.Errorf("%q resolved to %q", name, id)
			}
		}
	})

	t.Run("deprecated and never layouts stay addressable but are not chosen", func(t *testing.T) {
		for _, key := range []string{"variant-01", "variant-02"} {
			spec := b.fx.ByKey(key)
			if id, ok := layout.ResolveCanonicalLayoutID(spec.Name, layouts); !ok || id != spec.ID {
				t.Errorf("%q -> %q %v", spec.Name, id, ok)
			}
			for _, name := range layout.CanonicalNames() {
				if id, _ := layout.ResolveCanonicalLayoutID(name, layouts); id == spec.ID {
					t.Errorf("canonical %q chose %s (%s)", name, id, spec.Name)
				}
			}
		}
	})

	t.Run("canonical two-column is not drawn to slideLayout50", func(t *testing.T) {
		o := bigtemplate.DefaultOptions()
		o.Hints = false
		nb := analyzeBig(t, o)
		id, _ := layout.ResolveCanonicalLayoutID("two-column", nb.analysis.Layouts)
		if id == "slideLayout50" {
			t.Errorf("two-column resolved to slideLayout50 (%q) because its file stem contains 50", nb.byID[id].Name)
		}
	})
}

func layoutNumber(id string) int {
	var n int
	_, _ = fmt.Sscanf(id, "slideLayout%d", &n)
	return n
}

// A layout resolves colours and fonts through ITS master's theme
// (go-slide-creator-m6wue): the second master's theme has its own accent1, dk2
// and fonts, and analysis carries them on the second master's layouts while
// the first master's layouts keep the template-level theme.
func TestBigTemplateLayoutsResolveTheirMasterTheme(t *testing.T) {
	b := sharedBig(t)
	primary := b.analysis.Theme
	hex := func(th types.ThemeInfo, name string) string {
		for _, c := range th.Colors {
			if c.Name == name {
				return strings.ToUpper(strings.TrimPrefix(c.RGB, "#"))
			}
		}
		return ""
	}
	if hex(primary, "accent1") != "2E5090" || primary.BodyFont != "Calibri" {
		t.Fatalf("template theme = accent1 %s font %s, want the first master's 2E5090 / Calibri", hex(primary, "accent1"), primary.BodyFont)
	}
	var onSecond, onFirst int
	for _, spec := range b.fx.Layouts {
		l := b.byID[spec.ID]
		got := primary.ForLayout(&l)
		if spec.Master == 2 {
			onSecond++
			if hex(got, "accent1") != "8E2E50" || hex(got, "dk2") != "4A1B2A" || got.TitleFont != "Georgia" || got.BodyFont != "Verdana" || got.Name != "Second Master" {
				t.Errorf("%s (master 2): theme = accent1 %s dk2 %s fonts %s/%s name %q, want the second theme", spec.Key, hex(got, "accent1"), hex(got, "dk2"), got.TitleFont, got.BodyFont, got.Name)
			}
			if l.BodyFont != "Verdana" || !strings.HasSuffix(l.ThemePath, "theme2.xml") {
				t.Errorf("%s (master 2): layout BodyFont %q ThemePath %q", spec.Key, l.BodyFont, l.ThemePath)
			}
			continue
		}
		onFirst++
		if hex(got, "accent1") != "2E5090" || got.BodyFont != "Calibri" {
			t.Errorf("%s (master 1): theme = accent1 %s font %s, want the template theme", spec.Key, hex(got, "accent1"), got.BodyFont)
		}
		if l.ThemePath != "" {
			t.Errorf("%s (master 1) carries its own theme path %q though it shares the primary theme", spec.Key, l.ThemePath)
		}
	}
	if onSecond == 0 || onFirst == 0 {
		t.Fatalf("fixture has %d first-master and %d second-master layouts", onFirst, onSecond)
	}
	// The metadata the template theme carries is not replaced by a layout theme.
	for _, spec := range b.fx.Layouts {
		if spec.Master != 2 {
			continue
		}
		l := b.byID[spec.ID]
		withMeta := primary
		withMeta.SemanticAccents = map[string]string{"positive": "accent2"}
		if got := withMeta.ForLayout(&l); got.SemanticAccents["positive"] != "accent2" {
			t.Errorf("ForLayout dropped the template's semantic accents: %v", got.SemanticAccents)
		}
		break
	}
}

// A layout's own clrMapOvr reaches the theme its consumers read
// (go-slide-creator-m6wue): the inverted Title Only layout maps bg1 to dk1 and
// tx1 to lt1, every layout that inherits the master's identity map keeps the
// template theme's (nil) map.
func TestBigTemplateLayoutThemeCarriesEffectiveColorMap(t *testing.T) {
	b := sharedBig(t)
	primary := b.analysis.Theme
	inverted := b.byID[b.fx.ByKey("title-only-clrmap").ID]
	got := primary.ForLayout(&inverted)
	if got.ColorMap["bg1"] != "dk1" || got.ColorMap["tx1"] != "lt1" {
		t.Errorf("inverted layout colour map = %v, want bg1=dk1 tx1=lt1", got.ColorMap)
	}
	if primary.ColorMap != nil {
		t.Errorf("template-level colour map = %v, want identity", primary.ColorMap)
	}
	for _, key := range []string{"one-content", "one-content-m2"} {
		l := b.byID[b.fx.ByKey(key).ID]
		if l.HasColorMap || primary.ForLayout(&l).ColorMap != nil {
			t.Errorf("%s inherits the master's identity map but carries %v", key, l.ColorMap)
		}
	}
}

// The package-level view the generator uses names exactly the second master's
// layouts, and the profile agrees with analysis.
func TestBigTemplateLayoutThemesFromPackage(t *testing.T) {
	b := sharedBig(t)
	reader, err := OpenTemplate(b.fx.WriteFile(t, "themes.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	themes := LayoutThemes(&reader.zip.Reader)
	want := map[string]bool{}
	for _, spec := range b.fx.Layouts {
		if spec.Master == 2 {
			want[spec.ID] = true
		}
	}
	if len(themes) != len(want) {
		t.Errorf("LayoutThemes names %d layouts, want the %d on the second master", len(themes), len(want))
	}
	for id := range want {
		if themes[id].Name != "Second Master" {
			t.Errorf("LayoutThemes[%s] = %q, want the second master's theme", id, themes[id].Name)
		}
	}
	profile, err := BuildProfile(reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range profile.Layouts {
		_, second := want[l.ID]
		if got := l.Theme.Name == "Second Master"; got != second {
			t.Errorf("profile layout %s theme %q, second master = %v", l.ID, l.Theme.Name, second)
		}
		if second && l.Theme.BodyFont != "Verdana" {
			t.Errorf("profile layout %s lost its own theme: %+v", l.ID, l.Theme)
		}
	}
}
