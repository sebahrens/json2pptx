package patterns

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Keep the static contributor catalog aligned with the live registry. The
// agent skill uses live list_patterns/show_pattern discovery instead.
func TestPatternDocumentationMatchesRegistry(t *testing.T) {
	want := make([]string, 0)
	for _, pattern := range Default().List() {
		want = append(want, pattern.Name())
	}
	slices.Sort(want)
	for _, tc := range []struct {
		name, path, heading string
	}{
		{"CLAUDE.md", filepath.Join("..", "..", "CLAUDE.md"), "### Named Patterns (registered in `internal/patterns/`)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			got := patternCatalogNames(t, string(data), tc.heading)
			if !slices.Equal(got, want) {
				t.Errorf("documented patterns differ from registry\nmissing from docs: %v\nnot registered: %v", patternNameDifference(want, got), patternNameDifference(got, want))
			}
		})
	}
}

func TestAgentPatternGuideUsesLiveCatalog(t *testing.T) {
	path := filepath.Join("..", "..", "skills", "generate-deck", "PATTERNS.md")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"list_patterns", "show_pattern", "text_budget_guide"} {
		if !strings.Contains(string(body), name) {
			t.Errorf("agent pattern guide does not route through %s", name)
		}
	}
	if strings.Contains(string(body), "### Registered Pattern Index") {
		t.Error("agent pattern guide reintroduced a static registry catalog")
	}
}

func patternCatalogNames(t *testing.T, doc, heading string) []string {
	t.Helper()
	lines := strings.Split(doc, "\n")
	start := slices.Index(lines, heading)
	if start < 0 {
		t.Fatalf("missing pattern catalog heading %q", heading)
	}
	// The catalog is a comma-separated list of backticked names; the first
	// backticked token after the heading that starts a list line is a name.
	var names []string
	seen := map[string]bool{}
	for _, line := range lines[start+1:] {
		if strings.HasPrefix(line, "#") {
			break
		}
		if !strings.HasPrefix(line, "`") {
			continue
		}
		for _, cell := range strings.Split(line, ",") {
			cell = strings.TrimSpace(cell)
			if !strings.HasPrefix(cell, "`") || !strings.HasSuffix(cell, "`") {
				t.Fatalf("pattern catalog entry is not a backticked name: %q", cell)
			}
			name := strings.Trim(cell, "`")
			if seen[name] {
				t.Errorf("duplicate pattern %q in catalog", name)
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatal("pattern catalog list is empty or missing")
	}
	slices.Sort(names)
	return names
}

func patternNameDifference(a, b []string) []string {
	var diff []string
	for _, name := range a {
		if !slices.Contains(b, name) {
			diff = append(diff, name)
		}
	}
	return diff
}
