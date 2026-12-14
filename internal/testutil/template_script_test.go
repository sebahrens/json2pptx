package testutil

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// scripts/shipped-templates.sh --tier is how CI steps and the rebaseline script
// learn the core templates; it must say what builtinTemplateCoverage says, so a
// new template classified here reaches those places without editing them.
func TestShippedTemplatesScriptTiersMatchClassification(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	script := filepath.Join(RepoRoot(), "scripts", "shipped-templates.sh")
	run := func(args ...string) []string {
		out, err := exec.Command(bash, append([]string{script}, args...)...).Output() //nolint:gosec // bash resolved by LookPath; the script is the repo's own
		if err != nil {
			t.Fatalf("%s %v: %v", script, args, err)
		}
		return strings.Fields(string(out))
	}
	for tier, want := range map[string][]string{
		"core":  templateNamesByTier(TierCore),
		"smoke": templateNamesByTier(TierSmoke),
		"all":   AllBuiltinTemplateNames(),
	} {
		if got := run("--tier", tier); !slices.Equal(got, want) {
			t.Errorf("--tier %s = %v, want %v", tier, got, want)
		}
	}
	smoke := run("--smoke-template")
	if len(smoke) != 1 || !slices.Contains(templateNamesByTier(TierCore), smoke[0]) {
		t.Errorf("--smoke-template = %v, want one core template", smoke)
	}
}
