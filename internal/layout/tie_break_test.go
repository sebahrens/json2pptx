package layout_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// tieBreakTemplates is every shipped template plus the local ones that joined
// the corpus (internal/testutil).
func tieBreakTemplates() []string { return testutil.AllTestTemplateNames() }

func loadTieBreakLayouts(t *testing.T, name string) []types.LayoutMetadata {
	t.Helper()
	path := testutil.TemplatePath(name)
	if _, err := os.Stat(path); err != nil {
		t.Skipf("template %s is not present: %v", name, err)
	}
	testutil.SkipIfTemplateExcepted(t, name)
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	return layouts
}

func selectLayoutID(t *testing.T, layouts []types.LayoutMetadata, slide types.SlideDefinition, position int) string {
	t.Helper()
	res, err := layout.SelectLayout(layout.SelectionRequest{
		Slide:   slide,
		Layouts: layouts,
		Context: layout.SelectionContext{Position: position, TotalSlides: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.LayoutID
}

// TestScoreTieBreakPrefersMatchingRole pins the selections that regressed when
// score ties started breaking on the numeric layout number alone: a title-only
// slide scores the same on its own layout and on the cover, and the layout
// whose role matches the slide type must win the tie.
func TestScoreTieBreakPrefersMatchingRole(t *testing.T) {
	cases := []struct {
		template string
		slide    types.SlideType
		want     string
	}{
		{"midnight-blue", types.SlideTypeContent, "slideLayout2"},
		{"midnight-blue", types.SlideTypeSection, "slideLayout4"},
		{"midnight-blue", types.SlideTypeImage, "slideLayout2"},
		{"warm-coral", types.SlideTypeContent, "slideLayout2"},
		{"warm-coral", types.SlideTypeSection, "slideLayout4"},
		{"atlas-multimaster", types.SlideTypeSection, "slideLayout4"},
		{"atlas-multimaster", types.SlideTypeImage, "slideLayout19"},
	}
	for _, tc := range cases {
		t.Run(tc.template+"/"+string(tc.slide), func(t *testing.T) {
			layouts := loadTieBreakLayouts(t, tc.template)
			slide := types.SlideDefinition{Type: tc.slide, Title: "Title"}
			if got := selectLayoutID(t, layouts, slide, 0); got != tc.want {
				t.Errorf("selected %s, want %s", got, tc.want)
			}
		})
	}
}

// TestSelectLayoutIgnoresLayoutInputOrder asserts the selection is the same
// whatever order the template lists its layouts in (go-slide-creator-y1vph).
func TestSelectLayoutIgnoresLayoutInputOrder(t *testing.T) {
	slideTypes := []types.SlideType{
		types.SlideTypeTitle, types.SlideTypeContent, types.SlideTypeTwoColumn, types.SlideTypeImage,
		types.SlideTypeChart, types.SlideTypeComparison, types.SlideTypeBlank, types.SlideTypeSection, types.SlideTypeDiagram,
	}
	contents := map[string]types.SlideContent{
		"empty":   {},
		"bullets": {Bullets: []string{"a", "b", "c"}},
		"body":    {Body: "Some body text."},
		"image":   {ImagePath: "x.png"},
	}
	for _, name := range tieBreakTemplates() {
		t.Run(name, func(t *testing.T) {
			layouts := loadTieBreakLayouts(t, name)
			orders := map[string][]types.LayoutMetadata{"reversed": slices.Clone(layouts)}
			slices.Reverse(orders["reversed"])
			for shift := 1; shift < len(layouts); shift++ {
				rot := append(slices.Clone(layouts[shift:]), layouts[:shift]...)
				orders["rotated"+string(rune('a'+shift))] = rot
			}
			for _, st := range slideTypes {
				for cname, content := range contents {
					for _, pos := range []int{0, 2, 4} {
						slide := types.SlideDefinition{Type: st, Title: "Title", Content: content}
						want := selectLayoutID(t, layouts, slide, pos)
						for oname, order := range orders {
							if got := selectLayoutID(t, order, slide, pos); got != want {
								t.Fatalf("%s/%s pos %d: %s order selected %s, want %s", st, cname, pos, oname, got, want)
							}
						}
					}
				}
			}
		})
	}
}

// layoutExpectation pins the layout a slide type selects on one template. It is
// keyed by the template's sha256, so an entry cannot apply to another template,
// and it comes from the file JSON2PPTX_TEST_ALLOWLIST names (section
// "layout_expectations"): a downstream template states what it expects without
// a pin in this file (go-slide-creator-x0zg8).
type layoutExpectation struct {
	Template string `json:"template"`
	SHA256   string `json:"sha256"`
	// SlideType is a types.SlideType ("content", "section", ...).
	SlideType string `json:"slide_type"`
	LayoutID  string `json:"layout_id"`
}

// TestScoreTieBreakExternalExpectations checks the layout expectations a
// downstream allow-list file carries. An entry that matches no template in the
// corpus is stale and fails, like every other sha256-keyed allow-list.
func TestScoreTieBreakExternalExpectations(t *testing.T) {
	entries := testutil.WithExtraAllowlist[layoutExpectation](t, testutil.AllowlistLayoutChoices, nil)
	if len(entries) == 0 {
		t.Skip("no layout_expectations in " + testutil.AllowlistEnv)
	}
	for _, problem := range checkLayoutExpectations(t, entries) {
		t.Error(problem)
	}
}

// checkLayoutExpectations returns what is wrong with each expectation: stale
// (no template in the corpus has its sha256) or a different layout selected.
func checkLayoutExpectations(t *testing.T, entries []layoutExpectation) []string {
	t.Helper()
	byHash := map[string]string{}
	for _, name := range tieBreakTemplates() {
		path := testutil.TemplatePath(name)
		if _, err := os.Stat(path); err == nil {
			byHash[testutil.FileSHA256(t, path)] = name
		}
	}
	var problems []string
	for _, e := range entries {
		name, ok := byHash[strings.ToLower(e.SHA256)]
		if !ok {
			problems = append(problems, "stale layout expectation for "+e.Template+" (sha256 "+e.SHA256+"): no template in the corpus has it")
			continue
		}
		layouts := loadTieBreakLayouts(t, name)
		slide := types.SlideDefinition{Type: types.SlideType(e.SlideType), Title: "Title"}
		if got := selectLayoutID(t, layouts, slide, 0); got != e.LayoutID {
			problems = append(problems, name+" "+e.SlideType+": selected "+got+", want "+e.LayoutID)
		}
	}
	return problems
}

// An expectation is keyed by sha256: it holds for the template that has it,
// reports a different layout, and a hash no template has is stale.
func TestLayoutExpectationsAreKeyedBySHA256(t *testing.T) {
	path := testutil.TemplatePath("midnight-blue")
	sha := testutil.FileSHA256(t, path)
	ok := layoutExpectation{Template: "midnight-blue.pptx", SHA256: sha, SlideType: "content", LayoutID: "slideLayout2"}
	if p := checkLayoutExpectations(t, []layoutExpectation{ok}); len(p) != 0 {
		t.Fatalf("a true expectation reported: %v", p)
	}
	wrong := ok
	wrong.LayoutID = "slideLayout99"
	if p := checkLayoutExpectations(t, []layoutExpectation{wrong}); len(p) != 1 || !strings.Contains(p[0], "selected slideLayout2") {
		t.Errorf("a wrong expectation: %v", p)
	}
	stale := ok
	stale.SHA256 = strings.Repeat("0", 64)
	if p := checkLayoutExpectations(t, []layoutExpectation{stale}); len(p) != 1 || !strings.Contains(p[0], "stale") {
		t.Errorf("an expectation for no template: %v", p)
	}
}
