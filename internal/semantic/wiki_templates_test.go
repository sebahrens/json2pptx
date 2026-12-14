package semantic

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// The wiki ships to every installation, and an installation has the nine
// embedded templates and nothing else. A page that tells an agent to render on a
// gitignored local file (the maintainers' own p-style, say) sends it to a
// template that is not there, and a budget quoted for that file is wrong for the
// template the agent does have (go-slide-creator-vbim9). A page names a template
// only when it is one the binary embeds; a second-template pass is described by
// what differs, and the budgets are read from list_slide_kinds.
func TestWikiPagesNameOnlyEmbeddedTemplates(t *testing.T) {
	shipped, err := testutil.DiscoverBuiltinTemplates()
	if err != nil || len(shipped) == 0 {
		t.Fatalf("embedded templates: %v %v", shipped, err)
	}
	pages, err := filepath.Glob(filepath.Join("..", "..", "docs", "wiki", "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("no wiki pages: %v", err)
	}
	// Where a page puts a template name: a `template: x` / `template:"x"` key,
	// or a sentence that renders or authors "on `x`".
	named := []*regexp.Regexp{
		regexp.MustCompile("template:\\\\?\"([a-z][a-z0-9-]*)"),
		regexp.MustCompile("(?m)^\\s*template: ([a-z][a-z0-9-]*)\\s*$"),
		regexp.MustCompile("(?:rendered|authored|render) on `([a-z][a-z0-9-]*)`"),
	}
	// Local-only names that have leaked into pages before.
	local := regexp.MustCompile("`(p-style|corp-template)`|\\bp-style\\b")
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if m := local.FindString(text); m != "" {
			t.Errorf("%s names the local template %q: describe what differs on a second template instead", filepath.Base(page), m)
		}
		for _, re := range named {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				if !slices.Contains(shipped, m[1]) {
					t.Errorf("%s names template %q, which the binary does not embed (embedded: %s)",
						filepath.Base(page), m[1], strings.Join(shipped, ", "))
				}
			}
		}
	}
}
