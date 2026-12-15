package semantic

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Every content-bearing layout of a shipped or portability template is reached
// by a kind, a plain text slide or a named layout; a layout nothing reaches is
// one an agent can use only as raw JSON (go-slide-creator-5ncpx).
func TestEveryContentLayoutOfShippedTemplatesIsReachable(t *testing.T) {
	paths := testutil.AllPaths()
	portability, err := filepath.Glob(filepath.Join("..", "..", "tests", "quality", "fixtures", "portability", "templates", "*.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, portability...)
	if len(paths) < 12 {
		t.Fatalf("found %d templates, want the nine shipped and four portability ones", len(paths))
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			analysis, err := template.Analyze(path, nil, false)
			if err != nil {
				t.Fatalf("analyze: %v", err)
			}
			if unreached := UnreachedLayouts(analysis); len(unreached) > 0 {
				t.Errorf("content-bearing layouts no kind reaches: %v", unreached)
			}
		})
	}
}

// A layout with a box signature no binding reads is listed by name; a layout a
// kind binds, a plain page of text and a vertical-text page are not.
func TestUnreachedLayoutsListsOnlyTheLayoutsNoKindTakes(t *testing.T) {
	bodyAt := func(id string, idx int, x int64) types.PlaceholderInfo {
		return sigPH(id, types.PlaceholderBody, idx, x, 160, 200, 300, 400)
	}
	odd := types.LayoutMetadata{ID: "slideLayout20", Name: " Odd four ", Placeholders: []types.PlaceholderInfo{sigTitle(),
		bodyAt("a", 1, 32), bodyAt("b", 2, 250), bodyAt("c", 3, 470), sigPH("d", types.PlaceholderBody, 4, 690, 420, 200, 300, 400), // staggered: not a row of steps

		sigPH("pic", types.PlaceholderImage, 5, 32, 60, 100, 60, 0)}}
	plain := types.LayoutMetadata{ID: "slideLayout21", Name: "One Content", Placeholders: []types.PlaceholderInfo{sigTitle(), bodyAt("a", 1, 32)}}
	vertical := types.LayoutMetadata{ID: "slideLayout22", Name: "Title and Vertical Text", VerticalText: true, Placeholders: []types.PlaceholderInfo{sigTitle(), bodyAt("a", 1, 32), bodyAt("b", 2, 250)}}
	a := leadAndPictureFixture()
	a.Layouts = append(a.Layouts, odd, plain, vertical)
	got := UnreachedLayouts(a)
	if len(got) != 1 || got[0] != "Odd four" {
		t.Errorf("unreached = %q, want [Odd four]", got)
	}
}
