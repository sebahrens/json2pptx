package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAgentNotesDefaultEmpty(t *testing.T) {
	testutil.IsolateUserDirs(t)
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AgentNotes.IsZero() {
		t.Fatalf("stock install must carry no agent notes, got %+v", cfg.AgentNotes)
	}
}

func TestAgentNotesInlineAndFileReference(t *testing.T) {
	testutil.IsolateUserDirs(t)
	dir := t.TempDir()
	writeFile(t, dir, "plan.txt", "  plan from file \n")
	cfgPath := writeFile(t, dir, "config.yaml", `agent_notes:
  instructions: "Consult the wiki first."
  instructions_first: true
  plan_deck: "file:plan.txt"
  get_started: "gs"
`)
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	n := cfg.AgentNotes
	if n.Instructions != "Consult the wiki first." || !n.InstructionsFirst || n.PlanDeck != "plan from file" || n.GetStarted != "gs" || n.Skill != "" {
		t.Fatalf("unexpected notes %+v", n)
	}
}

func TestAgentNotesEnvFileReplacesConfigBlock(t *testing.T) {
	testutil.IsolateUserDirs(t)
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "agent_notes:\n  instructions: from config\n  skill: kept?\n")
	notes := writeFile(t, dir, "notes.yaml", "instructions: from env file\nget_started: \"file:gs.txt\"\n")
	writeFile(t, dir, "gs.txt", "gs text")
	t.Setenv(EnvAgentNotesFile, notes)
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	n := cfg.AgentNotes
	if n.Instructions != "from env file" || n.GetStarted != "gs text" || n.Skill != "" {
		t.Fatalf("env file must replace the config block, got %+v", n)
	}
}

func TestAgentNotesCapTruncatesOnRuneBoundary(t *testing.T) {
	testutil.IsolateUserDirs(t)
	dir := t.TempDir()
	long := strings.Repeat("é", 400) // 800 bytes
	cfgPath := writeFile(t, dir, "config.yaml", "agent_notes:\n  instructions: \""+long+"\"\n  skill: \""+long+"\"\n")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(cfg.AgentNotes.Instructions); got > MaxAgentNoteBytes || got < MaxAgentNoteBytes-1 {
		t.Fatalf("instructions length %d, want about %d", got, MaxAgentNoteBytes)
	}
	if got := len(cfg.AgentNotes.Skill); got != 800 {
		t.Fatalf("skill note under its 2 KiB cap must stay whole, got %d", got)
	}
}

func TestAgentNotesMissingFileReferenceIsSkipped(t *testing.T) {
	testutil.IsolateUserDirs(t)
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "agent_notes:\n  plan_deck: \"file:nope.txt\"\n")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("a missing note file must not fail startup: %v", err)
	}
	if cfg.AgentNotes.PlanDeck != "" {
		t.Fatalf("got %q", cfg.AgentNotes.PlanDeck)
	}
}

func TestSkillOverlayDiscoveryAndCap(t *testing.T) {
	testutil.IsolateUserDirs(t)
	if got := DiscoverSkillOverlay(); got != "" {
		t.Fatalf("no overlay expected, got %q", got)
	}
	cfgDir := t.TempDir()
	t.Setenv("JSON2PPTX_CONFIG_DIR", cfgDir)
	p := writeFile(t, cfgDir, SkillOverlayFileName, strings.Repeat("x", 3000))
	if got := DiscoverSkillOverlay(); got != p {
		t.Fatalf("DiscoverSkillOverlay = %q, want %q", got, p)
	}
	text, err := ReadSkillOverlay(p)
	if err != nil || len(text) != MaxSkillNoteBytes {
		t.Fatalf("overlay %d bytes, err %v; want cap %d", len(text), err, MaxSkillNoteBytes)
	}
}
