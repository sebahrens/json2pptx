package template

import (
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// specCheckNames reads the check names from the first column of the checks
// table in docs/TEMPLATE_SPEC.md (the rows under "The checker reports").
func specCheckNames(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/TEMPLATE_SPEC.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(data), "The checker reports the checks below")
	if !ok {
		t.Fatal("TEMPLATE_SPEC.md lost its conformance checks table")
	}
	var names []string
	cell := regexp.MustCompile("`([^`]+)`")
	for _, line := range strings.Split(table, "\n") {
		if !strings.HasPrefix(line, "| `") {
			if len(names) > 0 && !strings.HasPrefix(line, "|") && strings.TrimSpace(line) != "" {
				break
			}
			continue
		}
		first := strings.Split(line, "|")[1]
		for _, m := range cell.FindAllStringSubmatch(first, -1) {
			names = append(names, m[1])
		}
	}
	return names
}

// normalizeCheckName maps a concrete check name from a report onto its
// documented pattern.
func normalizeCheckName(name string) string {
	roles := make([]string, 0, len(CanonicalLayoutNames))
	for role := range CanonicalLayoutNames {
		roles = append(roles, regexp.QuoteMeta(role))
	}
	// Longest first so "Blank + Title" is not read as "Blank".
	sort.Slice(roles, func(i, j int) bool { return len(roles[i]) > len(roles[j]) })
	role := "(" + strings.Join(roles, "|") + ")"
	for _, r := range []struct{ re, repl string }{
		{"^" + role + `: has (title|subtitle|body) placeholder$`, "<Role>: has <type> placeholder"},
		{"^" + role + `: minimum \d+ body placeholders$`, "<Role>: minimum <N> body placeholders"},
		{"^Mandatory layout: " + role + "$", "Mandatory layout: <Role>"},
		{"^Layout name matches canonical role: " + role + "$", "Layout name matches canonical role: <Role>"},
		{`^Theme: (dk1|dk2|lt1|lt2) is`, "Theme: <slot> is"},
	} {
		name = regexp.MustCompile(r.re).ReplaceAllString(name, r.repl)
	}
	return name
}

// Checks that only appear on a finding (a shipped template passes every one
// of them silently), so a sweep of the corpus cannot observe them.
var findingOnlyCheckNames = []string{
	"Content title larger than body",
	"Duplicate layout signature",
	"Footer placeholders at the page bottom",
	"Layout name matches canonical role: <Role>",
	"Metadata: data_palette neighbours distinguishable", // every shipped palette now passes (go-slide-creator-mo6sm)
	"Metadata: surface_tints defines all four roles",
	"Theme: all slide masters share one theme",
	"Theme: slide master theme relationship resolves",
	"Theme: theme part present",
	"Theme: theme part parses",
}

// Each TEMPLATE_SPEC check row maps one-to-one to a check name the code emits
// (go-slide-creator-vt3sm).
func TestTemplateSpecChecksTableMatchesCode(t *testing.T) {
	files := testutil.AllPaths()
	if len(files) == 0 {
		t.Fatal("no templates found")
	}
	observed := map[string]bool{}
	for _, f := range files {
		report, err := CheckConformance(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, c := range report.Checks {
			observed[normalizeCheckName(c.Check)] = true
		}
	}
	for _, n := range findingOnlyCheckNames {
		observed[n] = true
	}

	documented := specCheckNames(t)
	sort.Strings(documented)
	if dup := slices.Compact(slices.Clone(documented)); len(dup) != len(documented) {
		t.Errorf("TEMPLATE_SPEC lists a check name twice: %v", documented)
	}
	docSet := map[string]bool{}
	for _, n := range documented {
		docSet[n] = true
	}
	for n := range observed {
		if !docSet[n] {
			t.Errorf("check %q is emitted by the code but missing from the TEMPLATE_SPEC checks table", n)
		}
	}
	for n := range docSet {
		if !observed[n] {
			t.Errorf("TEMPLATE_SPEC documents check %q but the code does not emit it", n)
		}
	}
}
