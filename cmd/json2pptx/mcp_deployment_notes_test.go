package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// withDeploymentNotes installs notes for one test and restores the previous
// ones. Budget tests call it with the zero value so they measure the engine
// only (go-slide-creator-4k38j).
func withDeploymentNotes(t *testing.T, n config.AgentNotesConfig) {
	t.Helper()
	prev := deploymentNotes()
	setDeploymentNotes(n)
	t.Cleanup(func() { setDeploymentNotes(prev) })
}

func toolDescription(t *testing.T, profile, name string) string {
	t.Helper()
	withToolProfile(t, profile)
	s := newJSON2PPTXMCPServer(newTestMC(t), profile)
	_, tools := listToolsOverWire(t, s)
	for _, tool := range tools {
		if tool.Name == name {
			return tool.Description
		}
	}
	t.Fatalf("%s is not listed in profile %s", name, profile)
	return ""
}

// A stock install carries no deployment text on any surface.
func TestDeploymentNotesDefaultAddsNothing(t *testing.T) {
	withDeploymentNotes(t, config.AgentNotesConfig{})
	if got := mcpInstructionsFor(true, nil); got != mcpQualityWorkflow() {
		t.Errorf("instructions changed without notes:\n%s", got)
	}
	for _, profile := range []string{toolProfileDeckSpec, toolProfileAll} {
		if d := toolDescription(t, profile, "plan_deck"); strings.Contains(d, "WIKI-NOTE") {
			t.Errorf("%s plan_deck carries a note", profile)
		}
	}
	for _, n := range buildGetStartedResponseOpts("revise", getStartedRuntime{RenderAvailable: true}, false).Notes {
		if strings.Contains(n, "wiki") {
			t.Errorf("revise notes name the wiki: %q", n)
		}
	}
}

// Deployment notes reach the initialize instructions, the plan_deck
// description in every profile and the get_started notes (go-slide-creator-m4p30).
func TestDeploymentNotesSurfaceOnEveryChannel(t *testing.T) {
	n := config.AgentNotesConfig{Instructions: "INSTR-NOTE use the house wiki.", PlanDeck: "PLAN-NOTE", GetStarted: "GS-NOTE"}
	withDeploymentNotes(t, n)

	got := mcpInstructionsFor(true, nil)
	if !strings.HasPrefix(got, mcpQualityWorkflow()) || !strings.HasSuffix(got, "\n"+n.Instructions) {
		t.Errorf("instructions must end with the note:\n%s", got)
	}

	n.InstructionsFirst = true
	setDeploymentNotes(n)
	first := mcpInstructionsFor(true, nil)
	if !strings.HasPrefix(first, mcpWorkflowTitle+"0. INSTR-NOTE") || !strings.Contains(first, "\n1. Call get_started first") {
		t.Errorf("instructions_first must make the note step 0:\n%s", first)
	}

	for _, profile := range []string{toolProfileDeckSpec, toolProfileAll} {
		if d := toolDescription(t, profile, "plan_deck"); !strings.HasSuffix(d, "\n\nPLAN-NOTE") {
			t.Errorf("%s plan_deck description does not end with the note: ...%q", profile, d[max(0, len(d)-60):])
		}
	}

	resp := buildGetStartedResponseOpts("brief", getStartedRuntime{RenderAvailable: true}, false)
	if len(resp.Notes) == 0 || resp.Notes[0] != "GS-NOTE" {
		t.Errorf("get_started notes must start with the deployment note, got %q", resp.Notes)
	}
}

// Without render tooling the warning still comes first, then the deployment
// note: a deployment cannot hide it.
func TestDeploymentNotesDoNotHideTheRenderWarning(t *testing.T) {
	withDeploymentNotes(t, config.AgentNotesConfig{GetStarted: "GS-NOTE", Instructions: "I-NOTE"})
	resp := buildGetStartedResponseOpts("brief", getStartedRuntime{RenderAvailable: false, MissingCommands: []string{"magick"}}, false)
	if len(resp.Notes) < 2 || !strings.HasPrefix(resp.Notes[0], "RENDER TOOLING MISSING") || resp.Notes[1] != "GS-NOTE" {
		t.Errorf("notes order wrong: %q", resp.Notes[:min(3, len(resp.Notes))])
	}
	if got := mcpInstructionsFor(false, []string{"magick"}); !strings.Contains(got, "I-NOTE") || !strings.Contains(got, "RENDER TOOLING MISSING") {
		t.Errorf("instructions lost a part:\n%s", got)
	}
}

// MCP-only hosts that drop the skill still learn about the companion wiki, in
// one short generic line of the brief notes (go-slide-creator-e26f9).
func TestGetStartedBriefNamesTheCompanionWiki(t *testing.T) {
	withDeploymentNotes(t, config.AgentNotesConfig{})
	if len(wikiCompanionNote) >= 160 {
		t.Errorf("the wiki line is %d bytes, want under 160", len(wikiCompanionNote))
	}
	for _, task := range []string{"brief", ""} {
		notes := buildGetStartedResponseOpts(task, getStartedRuntime{RenderAvailable: true}, false).Notes
		if len(notes) == 0 || notes[0] != wikiCompanionNote {
			t.Errorf("task %q: notes must lead with the wiki line, got %q", task, notes)
		}
	}
	for _, task := range []string{"revise", "validate-only"} {
		for _, n := range buildGetStartedResponseOpts(task, getStartedRuntime{RenderAvailable: true}, false).Notes {
			if n == wikiCompanionNote {
				t.Errorf("task %q carries the wiki line", task)
			}
		}
	}
	if !strings.Contains(wikiCompanionNote, "wiki_search") || !strings.Contains(wikiCompanionNote, "json2pptx-wiki") {
		t.Errorf("the line must name the tool and the server: %q", wikiCompanionNote)
	}
}

// templateWithNotes copies a shipped template into a fresh templates directory
// and gives it a metadata sidecar carrying agent_notes.
func templateWithNotes(t *testing.T, notes string) (dir, name string) {
	t.Helper()
	testutil.IsolateUserDirs(t)
	dir = t.TempDir()
	data, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "house.pptx"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	sidecar, _ := json.Marshal(map[string]any{"agent_notes": notes})
	if err := os.WriteFile(filepath.Join(dir, "house"+template.MetadataSidecarSuffix), sidecar, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, "house"
}

// agent_notes set in the sidecar reaches examine_template and
// get_started(template:), and stays out of the compact list_templates
// (go-slide-creator-ko64n).
func TestTemplateAgentNotesReachExamineAndGetStarted(t *testing.T) {
	withDeploymentNotes(t, config.AgentNotesConfig{})
	const note = "House template: 91 layouts, address them by name; icons live in set X."
	dir, name := templateWithNotes(t, note)
	s := newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir)))

	res := callToolViaServer(t, s, "examine_template", map[string]any{"template_name": name})
	if res.IsError {
		t.Fatalf("examine_template: %s", resultText(res))
	}
	var report struct {
		AgentNotes string `json:"agent_notes"`
	}
	if err := json.Unmarshal(structuredBytes(t, res), &report); err != nil || report.AgentNotes != note {
		t.Errorf("examine_template agent_notes = %q (err %v), want %q", report.AgentNotes, err, note)
	}

	res = callToolViaServer(t, s, "get_started", map[string]any{"task": "brief", "template": name})
	var gs getStartedResponse
	if err := json.Unmarshal(structuredBytes(t, res), &gs); err != nil || len(gs.Notes) == 0 || gs.Notes[0] != note {
		t.Errorf("get_started(template) notes must lead with the template note, got %q (err %v)", gs.Notes, err)
	}

	res = callToolViaServer(t, s, "get_started", map[string]any{"task": "brief", "template": "no-such-template"})
	if res.IsError {
		t.Errorf("an unknown template must not fail get_started: %s", resultText(res))
	}

	res = callToolViaServer(t, s, "list_templates", map[string]any{})
	if strings.Contains(resultText(res)+string(structuredBytes(t, res)), "91 layouts") {
		t.Error("the compact list_templates must not carry agent_notes")
	}
}

// A note over the limit is cut by the engine and reported by validate-template.
func TestTemplateAgentNotesOverLimitIsReportedAndCut(t *testing.T) {
	long := strings.Repeat("é", types.MaxAgentNotesBytes) // 2 bytes a rune: twice the limit
	dir, name := templateWithNotes(t, long)
	reader, err := template.OpenTemplate(filepath.Join(dir, name+".pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	vr := template.ValidateTemplateMetadata(reader, false)
	found := false
	for _, w := range vr.Warnings {
		found = found || strings.Contains(w, "agent_notes")
	}
	if !found {
		t.Errorf("validate-template did not warn about the long agent_notes: %v", vr.Warnings)
	}
	if got := vr.Metadata.AgentNotesText(); len(got) > types.MaxAgentNotesBytes || len(got) < types.MaxAgentNotesBytes-1 {
		t.Errorf("AgentNotesText is %d bytes, want the %d-byte limit", len(got), types.MaxAgentNotesBytes)
	}
}
