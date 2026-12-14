package main

import (
	"strings"
	"sync/atomic"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/template"
)

// ---------------------------------------------------------------------------
// Deployment-supplied agent notes (go-slide-creator-m4p30, J2P-018)
//
// An operator who wants agents to consult an internal wiki, or to use an
// in-house template first, sets agent_notes in the deployment config (or
// JSON2PPTX_AGENT_NOTES_FILE). runMCP loads it once and hands it to
// setDeploymentNotes before the server is built. The text is opaque to the
// engine; every key is empty by default, so a stock install sends nothing
// extra and the byte budgets measure the engine only.
// ---------------------------------------------------------------------------

// wikiCompanionNote is the one generic line get_started's brief notes carry for
// hosts that connect the companion wiki (go-slide-creator-e26f9). The engine
// cannot know whether the wiki is connected, so the line is conditional.
const wikiCompanionNote = "If a wiki MCP (json2pptx-wiki) is connected, wiki_search it for the brief's archetype and playbook before plan_deck."

var deploymentNotesValue atomic.Pointer[config.AgentNotesConfig]

// deploymentNotes returns the notes the server was started with (zero when
// none).
func deploymentNotes() config.AgentNotesConfig {
	if n := deploymentNotesValue.Load(); n != nil {
		return *n
	}
	return config.AgentNotesConfig{}
}

// setDeploymentNotes installs the notes the server surfaces; tests that measure
// the engine's own payloads call it with the zero value.
func setDeploymentNotes(n config.AgentNotesConfig) {
	deploymentNotesValue.Store(&n)
}

const mcpWorkflowTitle = "json2pptx quality workflow:\n"

// withDeploymentInstructions adds the deployment's instructions note to the
// server instructions: appended, or as numbered step 0 under the title when
// instructions_first is set.
func withDeploymentInstructions(base string) string {
	n := deploymentNotes()
	if n.Instructions == "" {
		return base
	}
	if n.InstructionsFirst && strings.HasPrefix(base, mcpWorkflowTitle) {
		return mcpWorkflowTitle + "0. " + n.Instructions + "\n" + strings.TrimPrefix(base, mcpWorkflowTitle)
	}
	return base + "\n" + n.Instructions
}

// withDeploymentPlanDeck appends the deployment's plan_deck note to the tool
// description.
func withDeploymentPlanDeck(desc string) string {
	if p := deploymentNotes().PlanDeck; p != "" {
		return desc + "\n\n" + p
	}
	return desc
}

// templateAgentNotes returns the agent_notes of a registered template (its
// embedded metadata merged with any sidecar), "" when the template is unknown,
// unreadable or carries none: get_started never fails on its optional
// template argument (go-slide-creator-ko64n).
func (mc *mcpConfig) templateAgentNotes(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || mc == nil {
		return ""
	}
	path, cleanup, err := resolveTemplatePath(name, mc.templatesDir)
	if err != nil {
		return ""
	}
	defer cleanup()
	return templateAgentNotesAt(path)
}

// templateAgentNotesAt reads the agent_notes of the template file at path.
func templateAgentNotesAt(path string) string {
	reader, err := template.OpenTemplate(path)
	if err != nil {
		return ""
	}
	defer func() { _ = reader.Close() }()
	md, err := template.ParseMetadata(reader)
	if err != nil {
		return ""
	}
	return md.AgentNotesText()
}

// withGetStartedNotes puts the deployment's get_started note ahead of the
// built-in notes, and, for the brief task, the companion-wiki line first among
// the built-in ones.
func withGetStartedNotes(task string, notes []string) []string {
	var out []string
	if g := deploymentNotes().GetStarted; g != "" {
		out = append(out, g)
	}
	if task == "brief" {
		out = append(out, wikiCompanionNote)
	}
	if len(out) == 0 {
		return notes
	}
	return append(out, notes...)
}
