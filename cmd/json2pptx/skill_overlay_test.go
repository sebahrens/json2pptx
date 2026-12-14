package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func readInstalled(t *testing.T, dest, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The overlay is appended to the installed generate-deck SKILL.md under a fixed
// heading, its frontmatter description replaces the skill's, the snapshot copy
// stays as shipped, and `skill status` still reads the install as current
// (go-slide-creator-hwv8b).
func TestSkillInstallAppliesTheDeploymentOverlay(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "plain")
	if _, err := installSkills(plain); err != nil {
		t.Fatal(err)
	}
	ov := parseSkillOverlay("---\ndescription: Create decks with json2pptx, searching the house wiki first.\n---\nSearch the house wiki before planning.\nUse the house template.")
	if ov == nil || ov.Description == "" || !strings.HasPrefix(ov.Body, "Search the house wiki") {
		t.Fatalf("overlay parsed as %+v", ov)
	}
	dest := filepath.Join(t.TempDir(), "with")
	if _, err := installSkillsWith(dest, ov); err != nil {
		t.Fatal(err)
	}

	got := readInstalled(t, dest, installedSkillMD)
	if !strings.Contains(got, "\n"+skillOverlayHeading+"\n\nSearch the house wiki before planning.\nUse the house template.\n") {
		t.Errorf("overlay body missing under %q:\n...%s", skillOverlayHeading, got[max(0, len(got)-400):])
	}
	if !strings.Contains(got, "description: >-\n  Create decks with json2pptx, searching the house wiki first.\n") || strings.Contains(got, "Apply template-aware") {
		t.Errorf("frontmatter description not replaced:\n%s", got[:400])
	}
	if !strings.HasSuffix(got, skillStamp()+"\n") {
		t.Errorf("the version stamp must stay the last line")
	}
	// Everything but SKILL.md is byte-identical, snapshot copy included.
	snapshot := skillReferencesDir + "/skills/" + installedSkillMD
	for _, rel := range []string{snapshot, "generate-deck/DECKSPEC.md", "template-deck/SKILL.md"} {
		if readInstalled(t, dest, rel) != readInstalled(t, plain, rel) {
			t.Errorf("%s changed under an overlay", rel)
		}
	}
	if s := checkInstalledSkill(dest); !s.Current {
		t.Errorf("an overlaid install must read as current: %+v", s)
	}
}

func TestSkillInstallWithoutOverlayIsUnchanged(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	if _, err := installSkills(a); err != nil {
		t.Fatal(err)
	}
	if _, err := installSkillsWith(b, nil); err != nil {
		t.Fatal(err)
	}
	if readInstalled(t, a, installedSkillMD) != readInstalled(t, b, installedSkillMD) || strings.Contains(readInstalled(t, a, installedSkillMD), skillOverlayHeading) {
		t.Error("a nil overlay must leave SKILL.md as shipped")
	}
}

// The overlay comes from --overlay, else agent_notes.skill, else
// skill-overlay.md in the config directory, and is size-capped.
func TestResolveSkillOverlaySources(t *testing.T) {
	testutil.IsolateUserDirs(t)
	cfgDir := t.TempDir()
	t.Setenv("JSON2PPTX_CONFIG_DIR", cfgDir)
	if ov, _, err := resolveSkillOverlay(""); err != nil || ov != nil {
		t.Fatalf("no source configured: got %+v, %v", ov, err)
	}

	if err := os.WriteFile(filepath.Join(cfgDir, "skill-overlay.md"), []byte("from default file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ov, from, err := resolveSkillOverlay(""); err != nil || ov == nil || ov.Body != "from default file" || !strings.HasSuffix(from, "skill-overlay.md") {
		t.Fatalf("default file: %+v %q %v", ov, from, err)
	}

	cfgPath := filepath.Join(cfgDir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("agent_notes:\n  skill: from config key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ov, from, err := resolveSkillOverlay(""); err != nil || ov == nil || ov.Body != "from config key" || !strings.HasPrefix(from, "agent_notes.skill") {
		t.Fatalf("config key must beat the default file: %+v %q %v", ov, from, err)
	}

	flagFile := filepath.Join(t.TempDir(), "o.md")
	if err := os.WriteFile(flagFile, []byte(strings.Repeat("x", 5000)), 0o600); err != nil {
		t.Fatal(err)
	}
	ov, from, err := resolveSkillOverlay(flagFile)
	if err != nil || from != flagFile || ov == nil || len(ov.Body) != 2048 {
		t.Fatalf("--overlay must win and be capped at 2 KiB: %d bytes, from %q, err %v", len(ov.Body), from, err)
	}
	if _, _, err := resolveSkillOverlay(filepath.Join(t.TempDir(), "missing.md")); err == nil {
		t.Error("a missing --overlay file must be an error")
	}
}
