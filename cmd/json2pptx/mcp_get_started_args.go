package main

import "maps"

// Argument templates for get_started steps (go-slide-creator-bxve)
//
// get_started is the first response every agent reads, and every step in it
// was {tool, when_to_call} with no arguments. Agents therefore called the
// tools exactly as the prose named them — list_templates{} at 153KB instead
// of 44KB with fields:"compact", get_capabilities{} at 183KB instead of the
// ~6KB default projection, list_patterns{} at 70KB instead of 31KB. The
// error-path next_tool_call blocks already carry args_template, so the shape
// existed; it was just missing from the one response that sets the tone.
//
// One map keyed by tool name, so a tool named in several sequences gets the
// same hint everywhere and there is one place to keep correct. Every key is
// checked against the tool's real input schema by
// TestGetStartedArgsTemplatesMatchToolSchemas.

// getStartedArgTemplates is the per-tool argument hint. Values are either a
// real default worth sending or a "<…>" placeholder naming what the agent must
// substitute — the point is to show the SHAPE, not to be copy-pasted blind.
var getStartedArgTemplates = map[string]map[string]any{
	// Token-relevant projections: the default for these three is the full
	// payload, and almost no first call needs it.
	"get_capabilities": {"sections": []string{"runtime", "features"}},
	"list_templates":   {"fields": "compact"},
	"list_patterns":    {"fields": "compact"},

	// Gates that are materially weaker without the flag.
	"validate_input": {"presentation": "<deck JSON>", "fit_report": true},
	// template: findings are measured on a template, so validate names the one
	// the deck will render on (go-slide-creator-2dit4).
	"validate_deck_spec": {"spec": "<DeckSpec>", "template": "<template id from list_templates>", "strict": "warn"},

	// The path-carrying steps: naming where the value comes from is the whole
	// hint, because the wrong path silently reviews the wrong deck.
	"render_deck_spec":          {"spec": "<DeckSpec>", "template": "<template id from list_templates>"},
	"render_deck_thumbnails":    {"pptx_path": "<path from the render/generate response>"},
	"render_slide_image":        {"pptx_path": "<path from the render/generate response>", "slide_index": 0},
	"generate_presentation":     {"presentation": "<deck JSON>", "strict_fit": "warn"},
	"preview_presentation_plan": {"presentation": "<deck JSON>"},
	"score_deck":                {"presentation": "<deck JSON>"},
	"inspect_slide_images":      {"slide_images": "<images from render_deck_thumbnails>"},
	"submit_visual_review": {
		"pptx_path":     "<path from the render/generate response>",
		"pptx_revision": "<content_hash from that same response>",
	},
	"read_presentation": {"pptx_path": "<path to the existing PPTX>"},
	"repair_slide":      {"presentation": "<deck JSON>", "slide_index": 0},
	"plan_deck":         {"brief": "<the user's brief>"},
	"recommend_visual":  {"intent": "<what this slide should show>"},
}

// argsTemplateFor returns the argument hint for a step's tool, or nil when the
// tool needs no argument for its first call (list_slide_kinds defaults to compact).
func argsTemplateFor(tool string) map[string]any {
	return getStartedArgTemplates[tool]
}

// bindGetStartedTemplate carries a template selection to tools that accept it.
// A revision's deck_id already names its template, so the revision workflow
// does not override that binding.
func bindGetStartedTemplate(resp *getStartedResponse, name, path, baseDir string) {
	if resp.Task == "revise" {
		return
	}
	bindGetStartedSteps(resp.Sequence, resp.Task, name, path, baseDir)
	bindGetStartedSteps(resp.RawSequence, resp.Task, name, path, baseDir)
	if resp.FastPath != nil {
		bindGetStartedSteps(resp.FastPath.Steps, resp.Task, name, path, baseDir)
	}
	if resp.Task == "brief" {
		resp.Notes = append([]string{"Use the supplied template arguments in the authoring steps. If you validate first, render with the returned deck_id alone to keep its template binding."}, resp.Notes...)
	}
}

func bindGetStartedSteps(steps []getStartedStep, task, name, path, baseDir string) {
	for i := range steps {
		bindGetStartedStep(&steps[i], task, name, path, baseDir)
	}
}

func bindGetStartedStep(step *getStartedStep, task, name, path, baseDir string) {
	nameArg := "template"
	switch step.Tool {
	case "plan_deck", "list_slide_kinds", "recommend_visual", "validate_deck_spec":
	case "list_templates":
		if task == "brief" {
			step.WhenToCall = "Inspect the selected template."
		}
	case "examine_template":
		nameArg = "template_name"
	case "render_deck_spec":
		if task == "brief" {
			step.ArgsTemplate = map[string]any{"deck_id": "<deck_id from the validate/render response>"}
			return
		}
	default:
		return
	}

	// Some steps use the shared argument templates. Copy before customizing a response.
	args := maps.Clone(step.ArgsTemplate)
	if args == nil {
		args = make(map[string]any)
	}
	delete(args, "template")
	delete(args, "template_path")
	delete(args, "base_dir")
	if path == "" {
		args[nameArg] = name
	} else {
		args["template_path"] = path
		if baseDir != "" {
			args["base_dir"] = baseDir
		}
	}
	step.ArgsTemplate = args
}
