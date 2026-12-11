package main

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// A slide on a second-master layout renders in THAT master's theme
// (go-slide-creator-m6wue): the fixture's second theme has accent1 8E2E50 and
// the first master's 2E5090. The same chart on a first-master and a
// second-master layout must draw in each layout's accent, and the generated
// deck must keep both themes intact.
func TestBigTemplateSecondMasterSlideRendersInSecondTheme(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	chart := func() map[string]any {
		return map[string]any{"placeholder_id": "body", "type": "chart", "chart_value": map[string]any{
			"type": "bar", "alt": "Bars a and b", "data": map[string]any{"a": 1, "b": 2},
		}}
	}
	slides := []map[string]any{
		{"layout_id": fx.ByKey("one-content").ID, "content": []any{bigText("title", "First master"), chart()}},
		{"layout_id": fx.ByKey("one-content-m2").ID, "content": []any{bigText("title", "Second master"), chart()}},
	}
	_, pkg := renderBig(t, fx, slides, nil)
	assertCleanBigPackage(t, fx, pkg)

	// Each slide's chart image names the accent colour it was drawn with.
	imageColours := func(slide int) string {
		rels := string(pkg.files["ppt/slides/_rels/slide"+strconv.Itoa(slide)+".xml.rels"])
		var all strings.Builder
		for _, m := range regexp.MustCompile(`Target="\.\./media/([^"]+\.svg)"`).FindAllStringSubmatch(rels, -1) {
			all.Write(pkg.files["ppt/media/"+m[1]])
		}
		return strings.ToUpper(all.String())
	}
	first, second := imageColours(1), imageColours(2)
	if first == "" || second == "" {
		var names []string
		for n := range pkg.files {
			if strings.Contains(n, "media") || strings.Contains(n, "slides/_rels") {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		t.Fatalf("no chart SVG found on both slides; parts: %v", names)
	}
	if !strings.Contains(first, "2E5090") || strings.Contains(first, "8E2E50") {
		t.Errorf("first-master chart is not drawn in the first theme's accent1 2E5090 (has 8E2E50: %v)", strings.Contains(first, "8E2E50"))
	}
	t.Logf("second colours: %v", regexp.MustCompile(`#[0-9A-F]{6}`).FindAllString(second, -1))
	t.Logf("first colours: %v", regexp.MustCompile(`#[0-9A-F]{6}`).FindAllString(first, -1))
	if !strings.Contains(second, "8E2E50") || strings.Contains(second, "2E5090") {
		t.Errorf("second-master chart is not drawn in the second theme's accent1 8E2E50 (has 2E5090: %v)", strings.Contains(second, "2E5090"))
	}
	// Both theme parts survive generation untouched.
	for part, want := range map[string]string{"ppt/theme/theme1.xml": "2E5090", "ppt/theme/theme2.xml": "8E2E50"} {
		if !strings.Contains(strings.ToUpper(string(pkg.files[part])), want) {
			t.Errorf("%s lost its accent1 %s", part, want)
		}
	}
}
