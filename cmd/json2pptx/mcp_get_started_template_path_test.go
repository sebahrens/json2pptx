package main

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/template"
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

func TestGetStartedReplaysPrivateTemplateWorkflow(t *testing.T) {
	withToolProfile(t, toolProfileDeckSpec)
	src, err := os.ReadFile(filepath.Join("..", "..", byoFixture))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const filename = "unregistered-agent-template.pptx"
	if err := os.WriteFile(filepath.Join(dir, filename), src, 0o600); err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t, withDeckHandles())
	result := mustCall(t, mc.handleGetStarted, map[string]any{"task": "brief", "template_path": filename, "base_dir": dir})
	var guide getStartedResponse
	structuredInto(t, result.StructuredContent, &guide)
	steps := make(map[string]map[string]any)
	for _, step := range guide.Sequence {
		steps[step.Tool] = step.ArgsTemplate
	}

	checks := []struct {
		name string
		call func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
	}{
		{"list_templates", mc.handleListTemplates},
		{"plan_deck", mc.handlePlanDeck},
		{"validate_deck_spec", mc.handleValidateDeckSpec},
	}
	var deckID string
	for _, check := range checks {
		args := maps.Clone(steps[check.name])
		if args["template_path"] != filename || args["base_dir"] != dir || args["template"] != nil {
			t.Fatalf("%s lost the selected file: %v", check.name, args)
		}
		switch check.name {
		case "plan_deck":
			args["brief"] = "Describe our investment thesis"
		case "validate_deck_spec":
			args["spec"] = byoSpec(map[string]any{"kind": "title", "title": "Investment thesis", "subtitle": "Market outlook"})
		}
		result := mustCall(t, check.call, args)
		if result.IsError {
			t.Fatalf("%s failed: %s", check.name, resultText(result))
		}
		if check.name == "validate_deck_spec" {
			env := deckSpecEnvelope(t, result)
			if !env.OK || env.Template != filename || env.DeckID == "" {
				t.Fatalf("validate: %+v", env)
			}
			deckID = env.DeckID
		}
	}

	args := maps.Clone(steps["render_deck_spec"])
	if len(args) != 1 || args["deck_id"] == nil {
		t.Fatalf("render should take the bound handle alone: %v", args)
	}
	args["deck_id"] = deckID
	out := renderDeckSpec(t, mc, args)
	deck, err := template.OpenTemplate(out.PptxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = deck.Close() }()
	width, height := template.ParseSlideDimensions(deck)
	if height <= 0 || width*3 != height*4 {
		t.Fatalf("rendered slide is %d × %d, want the private template's 4:3 aspect ratio", width, height)
	}
}

func TestGetStartedBindsNamedTemplateInAllProfiles(t *testing.T) {
	for _, profile := range []string{toolProfileDeckSpec, toolProfileCore, toolProfileAll} {
		t.Run(profile, func(t *testing.T) {
			withToolProfile(t, profile)
			resp := buildGetStartedResponseOpts("brief", getStartedRuntime{RenderAvailable: true}, false)
			bindGetStartedTemplate(&resp, "studio-rail", "", "")
			for _, steps := range [][]getStartedStep{resp.Sequence, resp.RawSequence, resp.FastPath.Steps} {
				for _, step := range steps {
					switch step.Tool {
					case "list_slide_kinds":
						if len(step.ArgsTemplate) != 0 {
							t.Errorf("kind overview must have no selectors: %v", step.ArgsTemplate)
						}
					case "plan_deck", "list_templates", "recommend_visual", "validate_deck_spec":
						if step.ArgsTemplate["template"] != "studio-rail" {
							t.Errorf("%s lost the named template: %v", step.Tool, step.ArgsTemplate)
						}
					case "render_deck_spec":
						if step.ArgsTemplate["deck_id"] == nil || len(step.ArgsTemplate) != 1 {
							t.Errorf("render did not preserve the binding: %v", step.ArgsTemplate)
						}
					}
				}
			}
		})
	}
	if argsTemplateFor("validate_deck_spec")["template"] == "studio-rail" {
		t.Fatal("binding a template mutated the shared argument defaults")
	}
}
