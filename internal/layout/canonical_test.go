package layout

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Sample template layouts for testing
var consultingLayouts = []types.LayoutMetadata{
	{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}},
	{ID: "slideLayout2", Name: "Section Header", Tags: []string{"content", "title-at-bottom", "section-header"}},
	{ID: "slideLayout3", Name: "One Content", Tags: []string{"content"}},
	{ID: "slideLayout4", Name: "Blank", Tags: []string{"title-slide", "blank-title"}},
	{ID: "slideLayout5", Name: "Conclusion 2", Tags: []string{"title-slide", "closing"}},
	{ID: "content-2-50-50", Name: "Two Column 50/50", Tags: []string{"content", "two-column", "comparison"}},
	{ID: "content-2-60-40", Name: "Two Column 60/40", Tags: []string{"content", "two-column", "comparison"}},
	{ID: "content-2-40-60", Name: "Two Column 40/60", Tags: []string{"content", "two-column", "comparison"}},
}

var warmCoralLayouts = []types.LayoutMetadata{
	{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}},
	{ID: "slideLayout2", Name: "Title and Content", Tags: []string{"content"}},
	{ID: "slideLayout3", Name: "Two Content", Tags: []string{"content", "two-column", "comparison"}},
	{ID: "slideLayout4", Name: "Section Header", Tags: []string{"section-header"}},
	{ID: "slideLayout5", Name: "End Slide", Tags: []string{"closing"}},
	{ID: "slideLayout6", Name: "Blank", Tags: []string{"blank-title"}},
}

var modernLayouts = []types.LayoutMetadata{
	{ID: "slideLayout1", Name: "Content", Tags: []string{"content"}},
	{ID: "slideLayout2", Name: "Closing", Tags: []string{"closing"}},
	{ID: "slideLayout3", Name: "Title Slide", Tags: []string{"title-slide"}},
	{ID: "slideLayout4", Name: "Section Header", Tags: []string{"section-header"}},
	{ID: "slideLayout5", Name: "Agenda", Tags: []string{"content", "agenda"}},
}

// midnightBlueLayouts mirrors the bundled midnight-blue template, which ships both
// a true Blank layout (tag "blank", no content placeholders) and a Blank + Title
// layout (tag "blank-title", title only). It exercises the two distinct blank
// roles that legacy layout_id:"blank" cannot disambiguate.
var midnightBlueLayouts = []types.LayoutMetadata{
	{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}},
	{ID: "slideLayout2", Name: "One Content", Tags: []string{"content"}},
	{ID: "slideLayout3", Name: "Two Content", Tags: []string{"content", "two-column", "comparison"}},
	{ID: "slideLayout4", Name: "Section Divider", Tags: []string{"section-header"}},
	{ID: "slideLayout5", Name: "Closing", Tags: []string{"title-slide", "closing"}},
	{ID: "slideLayout6", Name: "Blank", Tags: []string{"blank"}},
	{ID: "slideLayout7", Name: "Blank + Title", Tags: []string{"title-slide", "blank-title"}},
}

// With no layout named like a cover, the title role resolves to the layout
// that carries a subtitle, not to a section divider that has fewer slots
// (go-slide-creator-sa1q0).
func TestResolveTitleRolePrefersCoverOverSectionDivider(t *testing.T) {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 100, Width: 10, Height: 10}}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{title, {ID: "subtitle", Type: types.PlaceholderSubtitle}}},
		{ID: "slideLayout5", Name: "Section Header", Tags: []string{"title-slide", "section-header"}, Placeholders: []types.PlaceholderInfo{title}},
	}
	if got, ok := ResolveCanonicalLayoutID("title", layouts); !ok || got != "slideLayout1" {
		t.Errorf("title resolved to %q (%v), want slideLayout1", got, ok)
	}
	// The divider stays the title layout when it is all the template has.
	if got, ok := ResolveCanonicalLayoutID("title", layouts[1:]); !ok || got != "slideLayout5" {
		t.Errorf("title resolved to %q (%v), want slideLayout5", got, ok)
	}
}

// A content role prefers a layout whose artwork is not spread over the page; a
// busy layout stays the answer when it is all the template has
// (go-slide-creator-vp9ll).
func TestResolveContentRolePrefersPlainLayoutOverBusyOne(t *testing.T) {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 100, Width: 10, Height: 10}}
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody}
	busy := types.LayoutMetadata{ID: "slideLayout2", Name: "One Content", Tags: []string{"content"}, BusyBackground: true, Placeholders: []types.PlaceholderInfo{title, body}}
	plain := types.LayoutMetadata{ID: "slideLayout3", Name: "Plain Content", Tags: []string{"content"}, Placeholders: []types.PlaceholderInfo{title, body}}
	if got, ok := ResolveCanonicalLayoutID("content", []types.LayoutMetadata{busy, plain}); !ok || got != "slideLayout3" {
		t.Errorf("content resolved to %q (%v), want the plain slideLayout3", got, ok)
	}
	if got, ok := ResolveCanonicalLayoutID("content", []types.LayoutMetadata{busy}); !ok || got != "slideLayout2" {
		t.Errorf("content resolved to %q (%v), want slideLayout2 when it is the only one", got, ok)
	}
}

func TestResolveCanonicalLayoutID_Passthrough(t *testing.T) {
	// slideLayoutN passes through unchanged
	id, ok := ResolveCanonicalLayoutID("slideLayout3", consultingLayouts)
	if !ok || id != "slideLayout3" {
		t.Errorf("slideLayoutN passthrough: got (%q, %v), want (\"slideLayout3\", true)", id, ok)
	}

	// Generated layout IDs pass through unchanged
	id, ok = ResolveCanonicalLayoutID("content-2-50-50", consultingLayouts)
	if !ok || id != "content-2-50-50" {
		t.Errorf("generated layout passthrough: got (%q, %v), want (\"content-2-50-50\", true)", id, ok)
	}

	id, ok = ResolveCanonicalLayoutID("grid-2x2", consultingLayouts)
	if !ok || id != "grid-2x2" {
		t.Errorf("grid layout passthrough: got (%q, %v), want (\"grid-2x2\", true)", id, ok)
	}
}

func TestFullImageCapabilityDoesNotBecomeCanonicalLayoutName(t *testing.T) {
	if IsCanonicalName("full-image") {
		t.Fatal("full-image is a capability, not a semantic canonical layout name")
	}
	if got, ok := ResolveCanonicalLayoutID("full-image", consultingLayouts); ok || got != "full-image" {
		t.Fatalf("capability name = (%q, %v), want (full-image, false)", got, ok)
	}
}

func TestResolveCanonicalLayoutID_Aliases(t *testing.T) {
	// Layout aliases resolve to generated IDs (no template layouts needed)
	id, ok := ResolveCanonicalLayoutID("2-col", nil)
	if !ok || id != "content-2-50-50" {
		t.Errorf("alias 2-col: got (%q, %v), want (\"content-2-50-50\", true)", id, ok)
	}

	id, ok = ResolveCanonicalLayoutID("sidebar-right", nil)
	if !ok || id != "content-2-70-30" {
		t.Errorf("alias sidebar-right: got (%q, %v), want (\"content-2-70-30\", true)", id, ok)
	}
}

func TestResolveCanonicalLayoutID_ConsultingTemplate(t *testing.T) {
	tests := []struct {
		name      string
		canonical string
		wantID    string
		wantOK    bool
	}{
		{"title", "title", "slideLayout1", true},
		{"content", "content", "slideLayout3", true},
		{"section", "section", "slideLayout2", true},
		{"closing", "closing", "slideLayout5", true},
		{"blank", "blank", "slideLayout4", true},
		{"two-column", "two-column", "content-2-50-50", true},
		{"two-column-wide-narrow", "two-column-wide-narrow", "content-2-50-50", true},
		{"two-column-narrow-wide", "two-column-narrow-wide", "content-2-50-50", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := ResolveCanonicalLayoutID(tt.canonical, consultingLayouts)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("ResolveCanonicalLayoutID(%q) = (%q, %v), want (%q, %v)",
					tt.canonical, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestResolveCanonicalLayoutID_WarmCoral(t *testing.T) {
	tests := []struct {
		name      string
		canonical string
		wantID    string
		wantOK    bool
	}{
		{"title", "title", "slideLayout1", true},
		{"content", "content", "slideLayout2", true},
		{"section", "section", "slideLayout4", true},
		{"closing", "closing", "slideLayout5", true},
		{"blank", "blank", "slideLayout6", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := ResolveCanonicalLayoutID(tt.canonical, warmCoralLayouts)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("ResolveCanonicalLayoutID(%q) = (%q, %v), want (%q, %v)",
					tt.canonical, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestResolveCanonicalLayoutID_Modern(t *testing.T) {
	tests := []struct {
		name      string
		canonical string
		wantID    string
		wantOK    bool
	}{
		{"title", "title", "slideLayout3", true},
		{"content", "content", "slideLayout1", true},
		{"section", "section", "slideLayout4", true},
		{"closing", "closing", "slideLayout2", true},
		{"agenda", "agenda", "slideLayout5", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := ResolveCanonicalLayoutID(tt.canonical, modernLayouts)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("ResolveCanonicalLayoutID(%q) = (%q, %v), want (%q, %v)",
					tt.canonical, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

// TestResolveCanonicalLayoutID_BlankRoles verifies that the two distinct blank
// template roles can be targeted unambiguously, and that legacy layout_id:"blank"
// keeps resolving to the title-bearing Blank + Title canvas.
func TestResolveCanonicalLayoutID_BlankRoles(t *testing.T) {
	tests := []struct {
		name      string
		canonical string
		wantID    string
		wantOK    bool
	}{
		// Legacy alias: Blank + Title preferred via the "title" nameHint.
		{"legacy blank → blank+title", "blank", "slideLayout7", true},
		// Unambiguous explicit roles.
		{"blank-canvas → true blank", "blank-canvas", "slideLayout6", true},
		{"blank-title → blank+title", "blank-title", "slideLayout7", true},
		{"blank+title spelling", "blank+title", "slideLayout7", true},
		// Case-insensitive, like every other canonical name.
		{"uppercase blank-canvas", "Blank-Canvas", "slideLayout6", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := ResolveCanonicalLayoutID(tt.canonical, midnightBlueLayouts)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("ResolveCanonicalLayoutID(%q) = (%q, %v), want (%q, %v)",
					tt.canonical, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

// TestResolveCanonicalLayoutID_BlankCanvasUnavailable verifies that "blank-canvas"
// does not silently resolve to a Blank + Title layout when the template has no
// truly empty Blank layout — it reports a non-resolution instead.
func TestResolveCanonicalLayoutID_BlankCanvasUnavailable(t *testing.T) {
	// warmCoral has only a blank-title layout (slideLayout6), no true blank.
	id, ok := ResolveCanonicalLayoutID("blank-canvas", warmCoralLayouts)
	if ok || id != "blank-canvas" {
		t.Errorf("blank-canvas without a true Blank layout: got (%q, %v), want (\"blank-canvas\", false)", id, ok)
	}

	// blank-title still resolves on warmCoral.
	id, ok = ResolveCanonicalLayoutID("blank-title", warmCoralLayouts)
	if !ok || id != "slideLayout6" {
		t.Errorf("blank-title on warmCoral: got (%q, %v), want (\"slideLayout6\", true)", id, ok)
	}
}

func TestResolveCanonicalLayoutID_CaseInsensitive(t *testing.T) {
	id, ok := ResolveCanonicalLayoutID("Title", consultingLayouts)
	if !ok || id != "slideLayout1" {
		t.Errorf("case insensitive: got (%q, %v), want (\"slideLayout1\", true)", id, ok)
	}

	id, ok = ResolveCanonicalLayoutID("CLOSING", consultingLayouts)
	if !ok || id != "slideLayout5" {
		t.Errorf("case insensitive: got (%q, %v), want (\"slideLayout5\", true)", id, ok)
	}
}

func TestResolveCanonicalLayoutID_Unknown(t *testing.T) {
	id, ok := ResolveCanonicalLayoutID("nonexistent", consultingLayouts)
	if ok || id != "nonexistent" {
		t.Errorf("unknown name: got (%q, %v), want (\"nonexistent\", false)", id, ok)
	}
}

func TestResolveCanonicalLayoutID_NoMatchInTemplate(t *testing.T) {
	// Minimal template with only content — no closing layout
	minimal := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Content", Tags: []string{"content"}},
	}

	id, ok := ResolveCanonicalLayoutID("closing", minimal)
	if ok || id != "closing" {
		t.Errorf("no match: got (%q, %v), want (\"closing\", false)", id, ok)
	}
}

func TestMatchesTags(t *testing.T) {
	tests := []struct {
		name        string
		layoutTags  []string
		requireTags []string
		excludeTags []string
		want        bool
	}{
		{"content matches content", []string{"content"}, []string{"content"}, nil, true},
		{"two-column excluded from content", []string{"content", "two-column"}, []string{"content"}, []string{"two-column"}, false},
		{"closing matches closing", []string{"title-slide", "closing"}, []string{"closing"}, nil, true},
		{"no required tag", []string{"content"}, []string{"title-slide"}, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchesTags(tt.layoutTags, tt.requireTags, tt.excludeTags)
			if got != tt.want {
				t.Errorf("matchesTags(%v, %v, %v) = %v, want %v",
					tt.layoutTags, tt.requireTags, tt.excludeTags, got, tt.want)
			}
		})
	}
}

func TestResolveAllCanonicalLayouts(t *testing.T) {
	got := ResolveAllCanonicalLayouts(warmCoralLayouts)

	// warmCoral has title, content, section, closing, blank, two-column
	expect := map[string]string{
		"title":   "slideLayout1",
		"content": "slideLayout2",
		"section": "slideLayout4",
		"closing": "slideLayout5",
		"blank":   "slideLayout6",
	}
	for name, wantID := range expect {
		if got[name] != wantID {
			t.Errorf("canonical %q: got %q, want %q", name, got[name], wantID)
		}
	}

	// Should not include names that have no matching layout
	if _, ok := got["agenda"]; ok {
		t.Error("warmCoral should not resolve 'agenda' (no agenda layout)")
	}

	// Verify two-column resolves
	if _, ok := got["two-column"]; !ok {
		t.Error("warmCoral should resolve 'two-column'")
	}
}

// TestResolveAllCanonicalLayouts_BlankRoles verifies the resolved map (the source
// of the agent-facing canonical_layout_ids) exposes both blank roles when the
// template ships both, and only blank-title when there is no true Blank layout.
func TestResolveAllCanonicalLayouts_BlankRoles(t *testing.T) {
	// midnight-blue ships both a true Blank and a Blank + Title.
	got := ResolveAllCanonicalLayouts(midnightBlueLayouts)
	for name, wantID := range map[string]string{
		"blank":        "slideLayout7", // legacy alias → Blank + Title
		"blank-title":  "slideLayout7",
		"blank+title":  "slideLayout7",
		"blank-canvas": "slideLayout6",
	} {
		if got[name] != wantID {
			t.Errorf("midnight-blue canonical %q: got %q, want %q", name, got[name], wantID)
		}
	}

	// warmCoral has no true Blank — blank-canvas must be absent.
	gotWarm := ResolveAllCanonicalLayouts(warmCoralLayouts)
	if id, ok := gotWarm["blank-canvas"]; ok {
		t.Errorf("warmCoral should not resolve 'blank-canvas' (no true Blank layout), got %q", id)
	}
	if gotWarm["blank-title"] != "slideLayout6" {
		t.Errorf("warmCoral canonical 'blank-title': got %q, want %q", gotWarm["blank-title"], "slideLayout6")
	}
}

func TestResolveAllCanonicalLayouts_Empty(t *testing.T) {
	got := ResolveAllCanonicalLayouts(nil)
	if len(got) != 0 {
		t.Errorf("expected empty map for nil layouts, got %v", got)
	}
}

func TestCanonicalAliasesPreferNativeHostsAndKeepSafeFallbacks(t *testing.T) {
	native := []types.LayoutMetadata{{ID: "native-two", Tags: []string{"two-column"}}}
	for _, alias := range []string{"2-col", "2col", "split", "sidebar-right", "sidebar-left", "main-sidebar", "sidebar-main"} {
		if id, ok := ResolveCanonicalLayoutID(alias, native); !ok || id != "native-two" {
			t.Errorf("%s ignored native host: %q %v", alias, id, ok)
		}
		if id, ok := ResolveCanonicalLayoutID(alias, nil); !ok || !strings.HasPrefix(id, "content-2-") {
			t.Errorf("%s lost generated fallback: %q %v", alias, id, ok)
		}
	}
	for _, alias := range []string{"agenda", "contents", "outline", "toc", "3-col", "4-col", "5-col"} {
		if id, ok := ResolveCanonicalLayoutID(alias, nil); ok {
			t.Errorf("%s invented missing host %q", alias, id)
		}
	}
	agenda := []types.LayoutMetadata{{ID: "agenda"}}
	for _, alias := range []string{"agenda", "contents", "outline", "toc"} {
		if id, ok := ResolveCanonicalLayoutID(alias, agenda); !ok || id != "agenda" {
			t.Errorf("%s failed real host: %q %v", alias, id, ok)
		}
	}
	for name, id := range ResolveAllCanonicalLayouts(native) {
		if id != "native-two" {
			t.Errorf("discovery invents %s: %s", name, id)
		}
	}
}

func TestCanonicalAgendaAliasesResolveOnlyRealHosts(t *testing.T) {
	native := types.LayoutMetadata{ID: "slideLayout8", Tags: []string{"agenda"}}
	literal := types.LayoutMetadata{ID: "agenda"}
	cases := []struct {
		name    string
		layouts []types.LayoutMetadata
		want    string
		ok      bool
	}{
		{name: "native", layouts: []types.LayoutMetadata{native}, want: "slideLayout8", ok: true},
		{name: "literal", layouts: []types.LayoutMetadata{literal}, want: "agenda", ok: true},
		{name: "native_preferred", layouts: []types.LayoutMetadata{literal, native}, want: "slideLayout8", ok: true},
		{name: "nil"},
		{name: "empty", layouts: []types.LayoutMetadata{}},
		{name: "unrelated", layouts: []types.LayoutMetadata{{ID: "slideLayout2", Tags: []string{"content"}}}},
		{name: "untagged", layouts: []types.LayoutMetadata{{ID: "slideLayout8"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, alias := range []string{"agenda", "contents", "outline", "toc"} {
				for _, input := range []string{alias, strings.ToUpper(alias), " \t" + strings.ToUpper(alias) + " \n"} {
					id, ok := ResolveCanonicalLayoutID(input, tc.layouts)
					want := tc.want
					if !tc.ok {
						want = input
					}
					if id != want || ok != tc.ok {
						t.Errorf("%q resolved%q,%v; want%q,%v", input, id, ok, want, tc.ok)
					}
				}
			}
		})
	}
}
