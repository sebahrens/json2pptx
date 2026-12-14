package main

import (
	"os"
	"path/filepath"
	"testing"
)

// get_started reads the template file for its agent_notes and brief hints, so
// it takes template_path + base_dir as every other template-reading tool does
// (TestEveryTemplateToolTakesTemplatePath): a bring-your-own template is no
// less deserving of its notes than a registered one.
func TestGetStartedTakesTemplatePath(t *testing.T) {
	repoRoot, _ := filepath.Abs("../..")
	src, err := os.ReadFile(filepath.Join(repoRoot, byoFixture))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tpl.pptx"), src, 0o600); err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t, withDeckHandles())

	ok := mustCall(t, mc.handleGetStarted, map[string]any{"task": "brief", "template_path": "tpl.pptx", "base_dir": dir})
	if ok.IsError {
		t.Fatalf("a template_path inside base_dir is refused: %s", resultText(ok))
	}

	missing := mustCall(t, mc.handleGetStarted, map[string]any{"task": "brief", "template_path": "absent.pptx", "base_dir": dir})
	if !missing.IsError {
		t.Errorf("a template_path that does not exist is accepted silently")
	}

	both := mustCall(t, mc.handleGetStarted, map[string]any{"task": "brief", "template": "midnight-blue", "template_path": "tpl.pptx", "base_dir": dir})
	if !both.IsError {
		t.Errorf("template and template_path together are accepted; want an ambiguity error")
	}
}
