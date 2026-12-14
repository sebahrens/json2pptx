package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/config"
)

func TestConfigShowReportsAgentNotes(t *testing.T) {
	t.Setenv(config.EnvAgentNotesFile, "")
	if got := deploymentAgentNotes(config.Config{}); got.Source != "none" {
		t.Fatalf("no notes: source = %q, want none", got.Source)
	}
	cfg := config.Config{File: "/etc/json2pptx/config.yaml"}
	cfg.AgentNotes.PlanDeck = "use the wiki"
	cfg.AgentNotes.Skill = "overlay"
	got := deploymentAgentNotes(cfg)
	if got.Source != "file:/etc/json2pptx/config.yaml" || got.Value != "plan_deck,skill" || !got.Exists {
		t.Fatalf("notes report = %+v", got)
	}
}
