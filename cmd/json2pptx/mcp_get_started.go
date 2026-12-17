package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// ---------------------------------------------------------------------------
// get_started — first-call discovery tool
//
// Surfaces a recommended DeckSpec fast path plus an ordered, task-keyed
// sequence of raw MCP primitives so agents do not have to
// reverse-engineer the workflow from the flat tool catalog returned by
// get_capabilities. Each step pairs an MCP tool name with a one-line
// "when to call" hint, in the order an agent should invoke them.
// ---------------------------------------------------------------------------

// canonicalWorkflowStatement is copied into the three author-facing guides
// between workflow-contract markers. TestCanonicalWorkflowDocs keeps those
// copies identical to the runtime contract.
const canonicalWorkflowStatement = "Default for content-bearing decks: author real content as a DeckSpec; call `list_slide_kinds` → `validate_deck_spec` → `render_deck_spec`. Revise a DeckSpec with `deck_id` + `patch` on `validate_deck_spec` / `render_deck_spec`. Use the raw PresentationInput path only when the spec cannot express a needed feature or the source deck is already raw; on that path, inspect chosen patterns with `show_pattern` / `expand_pattern`, then call `validate_input` (with `fit_report: true`) before `generate_presentation`. `make_deck` creates an exemplar skeleton, never a publishable deck. On either path, render every slide of the final revision and inspect its image before approval."

// getStartedStep is a single step in the recommended call sequence.
type getStartedStep struct {
	Tool       string `json:"tool"`
	WhenToCall string `json:"when_to_call"`
	// CLI is the equivalent json2pptx command. A step with a CLI and no Tool
	// is CLI-only (needs filesystem access; no MCP tool exists for it).
	CLI string `json:"cli,omitempty"`
	// ArgsTemplate shows the arguments worth sending with this step —
	// token-relevant projections (fields:"compact"), the flags a gate is weak
	// without (fit_report), and "<…>" placeholders naming where a path or hash
	// comes from. Filled once in handleGetStarted from getStartedArgTemplates,
	// so a tool reads the same way in every sequence and a step added later
	// cannot ship without its hint (go-slide-creator-bxve).
	ArgsTemplate map[string]any `json:"args_template,omitempty"`
}

// withArgs fills each step's ArgsTemplate from the shared table.
func withArgs(steps []getStartedStep) []getStartedStep {
	for i := range steps {
		if steps[i].ArgsTemplate == nil {
			steps[i].ArgsTemplate = argsTemplateFor(steps[i].Tool)
		}
	}
	return steps
}

// getStartedFastPath names the recommended workflow an agent should reach for
// first, before falling back to the raw primitive Sequence. The DeckSpec path
// has a short validation/render/inspection chain, not a single-call facade.
type getStartedFastPath struct {
	Tool       string `json:"tool"`
	WhenToCall string `json:"when_to_call"`
	// Steps is the short ordered call chain around Tool (brief:
	// list_slide_kinds → validate_deck_spec → render_deck_spec →
	// render_deck_thumbnails). Omitted when the fast path is a single call.
	Steps []getStartedStep `json:"steps,omitempty"`
	// FallsBackTo is the manual raw-primitive workflow — always
	// the tool names in this response's Sequence — so an agent knows exactly which
	// controllable path to drop to when it needs per-step control.
	FallsBackTo []string `json:"falls_back_to"`
}

// getStartedResponse is the JSON envelope for get_started.
type getStartedResponse struct {
	Task               string `json:"task"`
	SkillSchemaVersion string `json:"skill_schema_version"`
	// SkillWarning tells a host its installed skill predates this server.
	SkillWarning string `json:"skill_warning,omitempty"`
	// TaskWarning is set when the caller asked for a task this tool does not
	// know. The response still carries the "brief" workflow — blocking an
	// agent's first call helps nobody — but it says so rather than letting a
	// typo look deliberate (go-slide-creator-bxve).
	TaskWarning string `json:"task_warning,omitempty"`
	// FastPath is the recommended fast path for this task — the DeckSpec path
	// ending in render_deck_spec for both brief (author it) and revise (patch the
	// deck_id the server already holds). Omitted for validate-only (pure
	// diagnostics). Sequence remains
	// the controllable manual path agents drop to when they need per-step control.
	FastPath *getStartedFastPath `json:"fast_path,omitempty"`
	Sequence []getStartedStep    `json:"sequence"`
	// RawSequence is the raw PresentationInput chain for task=brief, where
	// Sequence is the DeckSpec path. SKILL.md makes DeckSpec the default, so
	// the numbered steps an agent follows author a DeckSpec (go-slide-creator-waft9).
	RawSequence    []getStartedStep `json:"raw_sequence,omitempty"`
	AvailableTasks []string         `json:"available_tasks"`
	Notes          []string         `json:"notes,omitempty"`
	// Template is what the brief task says about the template asked for: its
	// paste-ready layout_map and the brand text it draws (go-slide-creator-5fap4).
	Template *getStartedTemplate `json:"template,omitempty"`
	// CutDetail is where detail that does not fit a slide goes (task=brief).
	CutDetail string `json:"cut_detail,omitempty"`
	// HiddenTools names the tools this response mentions that the active
	// profile's tools/list does not carry: callable by name, not listed
	// (go-slide-creator-7bdn6).
	HiddenTools *hiddenToolsNote   `json:"hidden_tools,omitempty"`
	Completion  completionProtocol `json:"completion_protocol"`
	// QualityWorkflow is the server's MCP `instructions` text, echoed verbatim
	// (same Go const) so MCP clients that do not surface instructions still see
	// the quality workflow.
	QualityWorkflow string `json:"quality_workflow,omitempty"`
	// Runtime is what this server can actually do, in ~200 bytes: whether it can
	// render (the completion rule depends on it), and the directories it reads
	// and writes. It rides the FIRST call because the alternative was learning it
	// from get_capabilities, 183KB into the session, or from the mandatory
	// completion step failing (go-slide-creator-a7fh).
	Runtime getStartedRuntime `json:"runtime"`
}

// getStartedRuntime is the environment block every get_started response carries.
type getStartedRuntime struct {
	// RenderAvailable reports whether LibreOffice and ImageMagick are on PATH.
	// When false the render_* tools and the visual-approval step cannot run.
	RenderAvailable bool `json:"render_available"`
	// MissingCommands names what is absent, e.g. ["libreoffice/soffice", "magick"].
	MissingCommands []string `json:"missing_commands,omitempty"`
	// TemplatesDir and OutputDir are where this server reads templates and
	// writes decks.
	TemplatesDir string `json:"templates_dir"`
	OutputDir    string `json:"output_dir"`
	// SettingsWriteEnabled reports whether the gated write tools are allowed.
	SettingsWriteEnabled bool `json:"settings_write_enabled"`
	// Deployment is one line: the config file, template directories and default
	// template this server picked up (get_capabilities has the detail).
	Deployment string `json:"deployment,omitempty"`
}

type completionProtocol struct {
	DraftStatus    string `json:"draft_status"`
	CompleteStatus string `json:"complete_status"`
	Rule           string `json:"rule"`
}

// The thumbnails wording both profiles share, written to match what the
// server sends: render_deck_spec's next_tool_call after a re-render is
// render_deck_thumbnails {pptx_path, known_hashes} over the whole deck (see
// nextCallRenderThumbnails), and a thumbnails response below the delivery
// width carries larger_render. The raw-profile texts named neither, and the
// revise step's args_template showed slide_indices while the live call
// carried known_hashes (go-slide-creator-px402).
const (
	getStartedLargerRenderHint = "Text too small to judge? Send the response's larger_render (that slide, density:100)."
	getStartedKnownHashesHint  = "the re-render's next_tool_call carries known_hashes, so only changed slides return an image."
	getStartedReviseThumbnails = "Send render_deck_spec's next_tool_call as given: one pass over the whole revision whose known_hashes (the content_hash values you already hold) return an image only for slides whose pixels changed — the slides changed_slides names (0-based); an empty list means nothing looks different. With no earlier thumbnails it names them as slide_indices instead; then make one full-deck pass over the revision you ship. " + getStartedLargerRenderHint
)

// getStartedReviseThumbnailArgs is the revise thumbnails step's args_template:
// the keys of the live next_tool_call.
func getStartedReviseThumbnailArgs() map[string]any {
	return map[string]any{
		"pptx_path":    "<pptx_path from render_deck_spec>",
		argKnownHashes: "<known_hashes from render_deck_spec's next_tool_call>",
	}
}

// fastPathFor returns the recommended fast path for a task, or nil when the
// task has no fast path. FallsBackTo is the tool names in seq, so the
// recommended and manual paths stay in lockstep automatically.
func fastPathFor(task string, seq []getStartedStep) *getStartedFastPath {
	tools := make([]string, len(seq))
	for i, s := range seq {
		tools[i] = s.Tool
	}
	switch task {
	case "brief":
		return &getStartedFastPath{
			Tool:       "render_deck_spec",
			WhenToCall: "RECOMMENDED PATH for a new deck from a brief — write a compact DeckSpec ({meta:{title, archetype}, slides:[{kind, …}]}) carrying the user's real content, then render it in one call. Follow `steps`: list_slide_kinds (kind summaries; kinds:[chosen] returns copy-ready examples) → validate_deck_spec → render_deck_spec → render_deck_thumbnails (look at every slide). The compiler picks patterns, layouts and rhythm. make_deck is NOT this path: it is a skeleton/wireframe only (exemplar placeholder copy, gate always fails). `sequence` is this same path with plan_deck (format:\"deckspec\") in front and submit_visual_review at the end. Drop to the raw primitives in `raw_sequence` (recommend_visual → … → generate_presentation) only when you need a feature outside the DeckSpec schema.",
			Steps: []getStartedStep{
				{Tool: "list_slide_kinds", WhenToCall: fmt.Sprintf("Pick a kind per slide from the catalog, then call list_slide_kinds again with kinds:[chosen kinds] and copy each example. For fields beyond the example add fields:[brief] (signatures and budgets) or fields:[item_schema] (descriptions and aliases); fields:[compositions] lists the pattern/layout overrides a kind takes (anything outside that list is ignored and reported as SEMANTIC_PATTERN_NOT_AVAILABLE). To use a specific page design of the template, use kind layout_page: layout (name or id from examine_template) plus slots by box name. A kind reaches %d of the %d patterns; for one of the other %d (scqa-summary, driver-tree, roadmap-phased and the rest) use kind raw_json2pptx and carry the pattern block verbatim, as its example shows; recommend_visual returns that slide ready to run.", len(semantic.ReachablePatterns()), len(semantic.ReachablePatterns())+len(semantic.UnreachablePatterns()), len(semantic.UnreachablePatterns()))},
				{Tool: "validate_deck_spec", WhenToCall: "Check the DeckSpec on the template you will render on (pass template, or set meta.template); the response echoes it. Fix every finding with blocking:true (severity error) at its path; warnings and infos never block."},
				{Tool: "render_deck_spec", WhenToCall: "Compile and render the DeckSpec to a .pptx with the same template; it reports the same findings validate did, each at its path in the spec."},
				{Tool: "render_deck_thumbnails", WhenToCall: "Render ALL slides and inspect every returned image; repair the spec and re-render until every slide looks right."},
			},
			FallsBackTo: tools,
		}
	case "revise":
		// The revise fast path is the spec the agent already holds, in its
		// cheapest form: a deck_id and a patch (go-slide-creator-voxp).
		return &getStartedFastPath{
			Tool:       "render_deck_spec",
			WhenToCall: "RECOMMENDED PATH when the deck was authored as a DeckSpec (task=brief) — you do not resend it. Every validate_deck_spec / render_deck_spec response carries a deck_id: the spec this server is holding. Send deck_id INSTEAD of spec, with patch:[{op:\"replace\", path:\"/slides/3/title\", value:\"…\"}] — op is replace | add | remove | move | copy, path is a JSON Pointer into the spec (/meta/template to restyle the deck, /slides/6 with add to insert a slide, /slides/2 with remove to drop one, {op:\"move\", from:\"/slides/5\", path:\"/slides/7\"} to reorder). Every stored slide has an id (yours, or s1, s2, … assigned on first store) that survives inserts, removals and moves: /slides/s4/title addresses the same slide whatever its index. Findings' next_tool_call offers a semantic patch when a single text field can be identified. A four-edit revision is one call of a few hundred bytes instead of a full spec re-upload. The response's changed_slides names the 0-based slides that LOOK different from the last render, so render_deck_thumbnails them as slide_indices instead of pulling the whole deck again; slide_changes classifies every affected slide (edited | inserted | restyled | moved | renumbered | notes_only | removed). stored:false means the patch was not kept: a refused render stores nothing, and dry_run:true never does. validate_deck_spec also reads the stored deck back (read:\"spec\" | \"history\" | a slide id), finds or replaces a figure everywhere (find, replace), and restores a revision (restore); fork:true keeps this deck and stores the result under a new deck_id. score_deck and analyze_deck_rhythm also accept deck_id. repair_slide accepts deck_id only as a raw escape hatch: it returns patched raw JSON and does NOT update the stored semantic spec; use deck_id + patch for durable DeckSpec repairs. Handles live 1 hour per server process; if one expires, send the spec again. Still holding the spec and no handle? Edit it and call render_deck_spec — findings come back at their path in the spec, so you fix the field the finding names. The raw chain in `sequence` is for a deck authored as raw json2pptx JSON, not as a DeckSpec.",
			Steps: []getStartedStep{
				{Tool: "validate_deck_spec", WhenToCall: "Send deck_id + patch to check an edit before rendering it; the patch is applied to the stored deck, so the next call sees it."},
				{Tool: "render_deck_spec", WhenToCall: "Render the revision (deck_id + patch, or the edited spec). Omit template: the deck_id keeps the template it is bound to, and changes it only by a patch to /meta/template."},
				{Tool: "render_deck_thumbnails", WhenToCall: getStartedReviseThumbnails, ArgsTemplate: getStartedReviseThumbnailArgs()},
			},
			FallsBackTo: tools,
		}
	default:
		return nil
	}
}

// getStartedAvailableTasks is the canonical list of accepted task keys.
// Keep sorted; the response echoes this list verbatim.
func getStartedAvailableTasks() []string {
	tasks := make([]string, 0, len(getStartedTaskScopes))
	for k := range getStartedTaskScopes {
		tasks = append(tasks, k)
	}
	sort.Strings(tasks)
	return tasks
}

// getStartedTaskScopes maps each accepted task to its one-line scope: the
// single source of the task list and of the CLI --task help
// (go-slide-creator-q0agj).
var getStartedTaskScopes = map[string]string{
	"brief":            "new deck (default)",
	"revise":           "modify an existing deck",
	"validate-only":    "validate JSON without generating",
	"onboard-template": "vet and catalogue your own .pptx template (validate-template, examine, onboard-template draft/--apply/--check)",
}

// getStartedTaskHelp renders getStartedTaskScopes for the --task flag help.
func getStartedTaskHelp() string {
	parts := make([]string, 0, len(getStartedTaskScopes))
	for _, t := range getStartedAvailableTasks() {
		parts = append(parts, t+" ("+getStartedTaskScopes[t]+")")
	}
	return "Task scope: " + strings.Join(parts, ", ")
}

// buildGetStartedResponseOpts is the form the MCP handler uses, where verbose
// is false by default: an MCP client already received the same prose as the
// initialize instructions (go-slide-creator-bxve).
func buildGetStartedResponseOpts(task string, rt getStartedRuntime, verbose bool) getStartedResponse {
	// get_started is the first call an agent makes, so an unrecognised task
	// still answers with the brief workflow rather than blocking. What it must
	// not do is answer SILENTLY: the response carries a warning when the task
	// was not the one answered, so a mistyped task is not mistaken for a
	// deliberate one (go-slide-creator-bxve).
	normalized := task
	var taskWarning string
	switch normalized {
	case "":
		normalized = "brief"
	case "brief", "revise", "validate-only", "onboard-template":
		// valid
	default:
		taskWarning = fmt.Sprintf(
			"Unknown task %q — answering with %q. Valid tasks: %s.",
			task, "brief", strings.Join(getStartedAvailableTasks(), ", "))
		normalized = "brief"
	}

	var seq, rawSeq []getStartedStep
	var notes []string

	switch normalized {
	case "brief":
		seq = []getStartedStep{
			{Tool: "plan_deck", WhenToCall: "Draft the storyline as a DeckSpec: format:\"deckspec\" returns deck_spec (a kind per narrative slot — answer, problem, cause, evidence, plan, roadmap, ask) with __FILL__ titles, slot guidance and the brief's facts routed to each slot. Rewrite every title as a full-sentence action title within the title budget, number if any. Optional for decks of 1-4 slides.", ArgsTemplate: map[string]any{"brief": "<the user's brief>", "format": "deckspec"}},
			{Tool: "list_slide_kinds", WhenToCall: "Fill each drafted slide: the catalog gives every kind's summary and fields; kinds:[chosen] returns each kind's copy-ready example, fields:[brief] its field signatures and budgets, fields:[item_schema] descriptions and aliases."},
			{Tool: "validate_deck_spec", WhenToCall: "Check the DeckSpec on the template you will render on; fix every blocking finding (severity error) at its path. Keep the returned deck_id and revise with deck_id + patch."},
			{Tool: "render_deck_spec", WhenToCall: "Compile and render the DeckSpec; diagnostics name their path in the spec. deterministic_ready is a precondition for review, not approval."},
			{Tool: "render_deck_thumbnails", WhenToCall: "Render ALL slides of this revision and look at every image: action title of at most two lines, body proves the title, readable text, aligned edges, no orphans, balanced whitespace, meaningful accents, chart units and source. " + getStartedLargerRenderHint + " Repair at the finding's path and re-render, at most three rounds: " + getStartedKnownHashesHint},
			{Tool: "submit_visual_review", WhenToCall: "Record the verdict for every slide of the current revision with the image_path/image_sha256 you inspected and each open rubric failure as a finding (P0/P1 blocks approval). Only an all-slide, current-revision approval completes the deck."},
		}
		rawSeq = []getStartedStep{
			{Tool: "get_capabilities", WhenToCall: "First — detect schema_version drift and feature flags before doing anything else. The default sections ([runtime, features, deprecations], ~6 KB) are all you need; pass sections:[\"tools\"] only if you want the catalogue tools/list already sent."},
			{Tool: "list_templates", WhenToCall: "Pick a template; read canonical_layout_ids, color_roles, layout_summaries, table_styles."},
			{Tool: "plan_deck", WhenToCall: "Turn the user's brief into an ordered slide outline with per-slide patterns and narrative roles. Recommended for any deck > 4 slides."},
			{Tool: "recommend_visual", WhenToCall: "Per slide intent, rank candidate layouts/patterns/charts/diagrams before committing to one."},
			{Tool: "validate_input", WhenToCall: "Once the full deck JSON is assembled, run schema + fit checks (pass fit_report: true). Cheapest single gate before preview/generate, and a precondition for generate_presentation."},
			{Tool: "preview_presentation_plan", WhenToCall: "Dry-run the validated deck JSON to verify layout selection, placeholder mapping, and fit findings without rendering."},
			{Tool: "generate_presentation", WhenToCall: "Produce the PPTX once validate + preview are clean. Pass strict_fit: \"warn\" (default) or \"strict\" for refuse-on-overflow."},
			{Tool: "score_deck", WhenToCall: "Structural rules over the generated deck (0-100, basis=structural); no pixels, so this score cannot visually approve a deck."},
			{Tool: "render_deck_thumbnails", WhenToCall: "Render the current PPTX revision to pixels; every slide must have an image."},
			{Tool: "inspect_slide_images", WhenToCall: "Inspect every rendered slide with a configured provider or host/manual reviewer (a host/manual reviewer records its all-slide verdict with submit_visual_review against the current pptx_revision); repair findings, then render and inspect the new revision again."},
		}
		notes = []string{
			"`sequence` is the DeckSpec path: author the user's real content as a compact DeckSpec and render it. `raw_sequence` is the raw-primitive path you drop to only for features outside the DeckSpec schema; its steps add no requirement to the DeckSpec path.",
			"make_deck is a skeleton/wireframe tool, not a deck builder: it fills every slide with pattern exemplar placeholder copy, so it always reports gate_passed=false, uses_exemplar_content=true, and \"exemplar_content\" in blocking_reasons. Never ship its output.",
			"COMPLETION: " + mcpCompletionRule,
			"No vision provider? Look at every thumbnail yourself, then submit: " + reviewSubmitContract() + ". A complete, verified review with no P0/P1 findings marks the deck visually_reviewed_current_revision.",
			"ONE SLIDE OR TWO? Views that all prove the SAME title (a trend chart, the KPIs behind it, the dated plan) may share one slide as regions; an unrelated conclusion gets its own slide. A kind renders one visual, so for that slide only copy list_slide_kinds kinds:[\"raw_json2pptx\"] composed_example (a compose envelope) and keep the rest of the spec semantic.",
			"On the raw PresentationInput path, validate_input is mandatory before generate_presentation; the DeckSpec path uses validate_deck_spec instead.",
			"DECK CHROME AND SECTIONS. On the fast_path (DeckSpec): `meta.chrome` {confidentiality, client_name, project_code, footer_date, section_crumb, tracker, page_numbers:{enabled, format, skip}} (tracker sets the current section name above each content slide's title) — footer_date defaults to meta.date; with no `meta.chrome` the deck still gets page numbers (title and closing skipped), the meta.date footer and, with sections, the tracker, and `page_numbers.enabled: false` turns numbering off — plus `meta.viewing_mode`, `meta.type_scale` (compact|comfortable|presentation; comfortable default), and `meta.accent_strategy`; every slide kind also takes `notes` (speaker notes) and `source` (footnote line). Use `structure` ({cover, closing, auto_agenda, sections:[{title, slides[]}]}) instead of flat `slides` when chapters should generate an agenda, sequential dividers, and section crumbs. On the raw path (generate_presentation), the same block is top-level `chrome` and the same mutually exclusive `structure` form expands before rendering. See get_capabilities.features.{deck_chrome, page_numbers, section_structure, section_crumb}.",
		}
	case "revise":
		seq = []getStartedStep{
			{Tool: "get_capabilities", WhenToCall: "First — detect schema_version drift since the deck was authored. sections:[\"runtime\"] is enough for that (~0.4 KB)."},
		}
		if toolIsAdvertised("read_presentation") {
			seq = append(seq, getStartedStep{Tool: "read_presentation", WhenToCall: "Inspection-only: extract placeholders/shapes/tables from the existing PPTX to see what was rendered. Output is NOT a PresentationInput and cannot be fed into preview_presentation_plan, repair_slide, or generate_presentation — use it to diff against your authoritative deck JSON, not as a substitute for it."})
		}
		seq = append(seq, []getStartedStep{
			{Tool: "validate_input", WhenToCall: "Run schema + fit checks (fit_report: true) on the deck JSON you intend to revise. Catches drift between the authored deck and the current engine."},
			{Tool: "preview_presentation_plan", WhenToCall: "Dry-run the deck JSON, or use the raw deck_id from generate_presentation, to surface per-slide fit findings whose Fix.Kind directives feed repair_slide."},
			{Tool: "repair_slide", WhenToCall: "Apply targeted fixes using the raw deck_id and Fix.Kind directives. The stored deck updates and changed_slides names what to re-render; return_deck:true is optional. A stateless call may instead pass the full deck JSON."},
			{Tool: "generate_presentation", WhenToCall: "Regenerate with the raw deck_id if one exists; after a stateless repair, pass its patched_deck. This call returns a raw deck_id for later revisions."},
			{Tool: "score_deck", WhenToCall: "Confirm structural metrics improved; this is input-only evidence."},
			{Tool: "render_deck_thumbnails", WhenToCall: "Render every slide from the repaired current revision."},
			{Tool: "inspect_slide_images", WhenToCall: "Inspect all current-revision pixels and record unresolved findings or explicit approval."},
		}...)
		notes = []string{
			"TWO REVISE PATHS, and the one you want depends on how the deck was authored. (1) DeckSpec deck — fast_path: deck_id + patch on validate_deck_spec / render_deck_spec. The server holds the spec, you send the edit, changed_slides tells you which thumbnails to re-pull. (2) Raw json2pptx deck — validate_input on the authored JSON. If a prior generate_presentation returned a live raw deck_id, pass it to preview_presentation_plan, repair_slide, score_deck, analyze_deck_rhythm, and generate_presentation; repair_slide updates it and returns changed_slides without echoing the full deck unless return_deck:true. Without a live handle, pass JSON to stateless repair and generate once to obtain one. Do not use path 2 on a DeckSpec deck: repair_slide edits compiled slide JSON, so its fixes do not travel back into the spec and are lost on the next render_deck_spec.",
			"A deck_id is per server process and expires one hour after its last stored revision; reading it does not refresh the TTL. It is not storage: if the server restarts or the handle expires, send the authoritative JSON or spec again for a new one. Keep your own copy — the handle saves bytes, it is not the deck's home.",
			"COMPLETION: " + mcpCompletionRule + " A patch is not a review: a one-field edit still needs the changed slides rendered and looked at before the deck is complete.",
			"No vision provider? Look at every thumbnail yourself, then submit: " + reviewSubmitContract() + ". Submit the paths/content_hashes render_deck_thumbnails returned for THIS pptx (not images you saved): each image is checked against the server's own render of that slide; a recycled or foreign image is rejected. Only a complete, verified review of the current revision with no P0/P1 findings marks the deck visually_reviewed_current_revision; an unverifiable review is recorded as reviewed_unverified_images.",
			"Use this when modifying or repairing an existing PPTX deck.",
			"Supply the authoritative raw deck JSON to validate_input. After generation, a live raw deck_id can stand in for that JSON on preview_presentation_plan, repair_slide, score_deck, analyze_deck_rhythm, and generate_presentation. read_presentation is a verification aid only — it does not reconstruct a PresentationInput.",
			"If the original deck JSON is unavailable, re-author it from the brief (see task=brief) rather than trying to round-trip read_presentation through the editing tools.",
		}
		if !toolIsAdvertised("auto_repair") {
			notes = append(notes, "The full tool profile (`json2pptx mcp --tools all`, or JSON2PPTX_MCP_TOOLS=all) adds two raw-path conveniences this profile hides: auto_repair, a one-call server-side convergence loop over a raw deck, and apply_deck_patch, a pure slide-level transform of raw deck JSON. Neither is needed for either path above.")
		}
	case "onboard-template":
		// Bring-your-own template (go-slide-creator-ydbk); the CLI-only steps are
		// go-slide-creator-q0agj.
		seq = onboardTemplateSteps(
			getStartedStep{Tool: "examine_template", WhenToCall: "First — pass template_path (the .pptx) and base_dir (a directory containing it). Read canonical_coverage: the four content-bearing families (title-slide, section-divider, one-content, qa-closing) must be present, and derivable_layouts[].ready tells you which of the rest the engine can synthesize. Then read unreached_layouts and draft_layout_map: confirm each entry, fix the rest, set the list as meta.layout_map so those kinds land on those pages."},
			getStartedStep{Tool: "describe_finding", WhenToCall: "For each finding examine_template reports — TPL.LAYOUT.MISSING_ROLE above all — to learn what the missing role costs and how to fix the template. A missing family means slides of that type take the layout their slide type selects."},
			getStartedStep{Tool: "list_templates", WhenToCall: "Pass the same template_path to read the file's aspect_ratio, layout_count and table_styles in the same shape as a registered template, so the rest of your authoring is unchanged."},
			getStartedStep{Tool: "generate_presentation", WhenToCall: "Render one test slide per canonical layout, with presentation.template_path set to the .pptx and base_dir to its directory — the deck's own smoke test before you author real content."},
			getStartedStep{Tool: "render_deck_thumbnails", WhenToCall: "Render the test deck to pixels and LOOK at it: a template can pass every structural check and still put white text on a white band. Then start the brief workflow with the same template_path."},
		)
		notes = onboardTemplateNotes("examine_template, list_templates, validate_input, preview_presentation_plan, generate_presentation (as presentation.template_path) and render_deck_spec",
			"PERMANENT INSTALL: copying the .pptx into the server's templates directory (get_capabilities(sections:[\"runtime\"]).runtime.templates_dir) registers it live, with no restart — it is then addressable by file name without .pptx as a normal `template`. That needs filesystem access to that directory; template_path does not.")
	case "validate-only":
		seq = []getStartedStep{
			{Tool: "get_capabilities", WhenToCall: "First — detect schema_version drift before validating against possibly-stale assumptions. sections:[\"runtime\"] is enough for that (~0.4 KB)."},
			{Tool: "list_templates", WhenToCall: "Confirm the deck's template exists and matches expected canonical_layout_ids."},
			{Tool: "validate_input", WhenToCall: "Run schema + fit checks on the deck JSON. Pass fit_report: true for density/overflow findings."},
			{Tool: "preview_presentation_plan", WhenToCall: "Optional — dry-run the plan to inspect layout selection without rendering."},
		}
		notes = []string{
			"Use this when you only need to confirm a deck JSON is valid (no generation).",
			"validate_input is the cheapest single gate that catches the most errors.",
		}
	}

	fallback := seq
	if len(rawSeq) > 0 {
		fallback = rawSeq
	}
	fastPath := fastPathFor(normalized, fallback)
	if fastPath != nil {
		fastPath.Steps = withArgs(fastPath.Steps)
	}
	// The default profile lists no raw-path tool: it gets the workflow written
	// for the tools it has.
	var hidden *hiddenToolsNote
	if activeToolProfile() == toolProfileDeckSpec {
		if f, sq, n, h, ok := deckSpecProfileGetStarted(normalized); ok {
			fastPath, seq, rawSeq, notes, hidden = f, sq, nil, n, h
		}
	}

	resp := getStartedResponse{
		Task:               normalized,
		SkillSchemaVersion: SchemaVersion,
		TaskWarning:        taskWarning,
		FastPath:           fastPath,
		Sequence:           withArgs(seq),
		RawSequence:        withArgs(rawSeq),
		AvailableTasks:     getStartedAvailableTasks(),
		Notes:              withGetStartedNotes(normalized, notes),
		CutDetail:          cutDetailFor(normalized),
		HiddenTools:        hidden,
		Completion: completionProtocol{
			DraftStatus:    "draft_needs_visual_review",
			CompleteStatus: "visually_reviewed_current_revision",
			Rule:           mcpCompletionRule,
		},
		// quality_workflow repeats the MCP initialize instructions verbatim, and
		// completion_protocol repeats one of its lines in structured form. Every
		// MCP client already received the instructions, so sending 1.4 KB of the
		// same prose in the one response every agent reads first is pure weight
		// (go-slide-creator-bxve). The CLI passes verbose, because a CLI caller
		// never saw them.
		QualityWorkflow: qualityWorkflowFor(rt, verbose),
		Runtime:         rt,
	}
	if !rt.RenderAvailable {
		degradeForMissingRenderTooling(&resp, rt.MissingCommands)
	}
	return resp
}

// degradeForMissingRenderTooling rewrites a response for a server that cannot
// render. Every path here ends in "render it and look at it", which on such a
// server is an instruction to do the impossible: the render steps are dropped,
// the step that now ends the path says to deliver the file and declare it
// unreviewed, and the completion rule is replaced with the one that CAN be
// honoured (go-slide-creator-a7fh).
func degradeForMissingRenderTooling(resp *getStartedResponse, missing []string) {
	resp.Sequence = closeWithDelivery(dropRenderSteps(resp.Sequence), len(resp.Sequence))
	if len(resp.RawSequence) > 0 {
		resp.RawSequence = closeWithDelivery(dropRenderSteps(resp.RawSequence), len(resp.RawSequence))
	}
	if resp.FastPath != nil {
		resp.FastPath.Steps = closeWithDelivery(dropRenderSteps(resp.FastPath.Steps), len(resp.FastPath.Steps))
		if len(resp.RawSequence) > 0 {
			resp.FastPath.FallsBackTo = stepTools(resp.RawSequence)
		} else {
			resp.FastPath.FallsBackTo = stepTools(resp.Sequence)
		}
	}
	resp.Completion = completionProtocol{
		DraftStatus:    "draft_needs_visual_review",
		CompleteStatus: "draft_needs_visual_review",
		Rule:           renderToolingWarning(missing),
	}
	resp.Notes = append([]string{"RENDER TOOLING MISSING (" + strings.Join(missing, ", ") + "): the render tools fail on this server, so the visual-approval step in the completion rule cannot be performed here. The deck can still be authored, validated and delivered — say it is unreviewed. Install LibreOffice and ImageMagick to restore it."}, resp.Notes...)
}

// closeWithDelivery turns the step a path now ends on into the delivery step,
// but only when the path lost its render tail: a validate-only path never
// produced a deck and has nothing to hand over or disclaim. before is the step
// count prior to dropping, so an unchanged path is left exactly as it was.
func closeWithDelivery(steps []getStartedStep, before int) []getStartedStep {
	if len(steps) == 0 || len(steps) == before {
		return steps
	}
	last := &steps[len(steps)-1]
	last.WhenToCall = last.WhenToCall +
		" LAST STEP ON THIS SERVER: rendering is unavailable, so hand back pptx_path (or read the json2pptx://deck/<name> resource) and state plainly that the deck is UNREVIEWED — no slide has been looked at. Do not claim the completion rule was met."
	return steps
}

// dropRenderSteps removes the steps that need the render toolchain.
func dropRenderSteps(steps []getStartedStep) []getStartedStep {
	out := make([]getStartedStep, 0, len(steps))
	for _, step := range steps {
		switch step.Tool {
		case "render_deck_thumbnails", "render_slide_image", "inspect_slide_images", "submit_visual_review":
			continue
		}
		out = append(out, step)
	}
	return out
}

// stepTools projects a step list to its tool names.
func stepTools(steps []getStartedStep) []string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = s.Tool
	}
	return out
}

func mcpGetStartedTool() mcp.Tool {
	return mcp.NewTool("get_started",
		mcp.WithDescription(getStartedToolDescription()),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaGetStarted)),
		mcp.WithString("task",
			mcp.Description("brief (default) | revise | validate-only | onboard-template. Unknown values answer brief, with task_warning."),
			mcp.DefaultString("brief"),
		),
		mcp.WithBoolean("verbose",
			mcp.Description("true: adds quality_workflow (the initialize instructions)."),
		),
		mcp.WithString("skill_version",
			mcp.Description("schema_version of the installed generate-deck skill; if older than this server, skill_warning carries the refresh command."),
		),
		mcp.WithString("template",
			mcp.Description("Template name: its agent_notes lead."),
		),
		mcp.WithString("template_path"),
		mcp.WithString("base_dir"),
		mcp.WithString("tool",
			mcp.Description("Tool name: returns tool_detail (full description and schema) instead of a workflow."),
		),
	)
}

// getStartedToolDescription renders the description for the active tool profile.
// get_started is the tool an agent reads first, and its description names the
// tools the response recommends — so under a profile that hides auto_repair,
// make_deck and read_presentation it must not name them. Advertising a workflow
// built on tools absent from tools/list is what made the whole "revise" path
// uncallable in core mode (go-slide-creator-mvny).
func getStartedToolDescription() string {
	workflowStatement := canonicalWorkflowStatement
	sequence := `- sequence: DeckSpec steps for "brief" (raw_sequence: raw path); raw path otherwise.`
	if !toolIsAdvertised("make_deck") {
		// Profiles that hide make_deck must not name it; project only the
		// callable path.
		workflowStatement = "Default for content-bearing decks: author real content as a DeckSpec; call `list_slide_kinds` → `validate_deck_spec` → `render_deck_spec`, then render and inspect every slide. Use raw JSON only when DeckSpec cannot express the feature; call `validate_input` before `generate_presentation`."
	}
	if !toolIsAdvertised("generate_presentation") {
		// The default deckspec profile advertises no raw-path tool
		// (go-slide-creator-355t7): say where they are instead of naming them.
		return `The recommended workflow for a task, for the tools this server lists. Call it first.

Default for content-bearing decks: author real content as a DeckSpec; call ` + "`list_slide_kinds` → `validate_deck_spec` → `render_deck_spec`" + `, then render and inspect every slide (completion_protocol.rule): a passing gate is never completion.

task: "brief" (default, a new deck), "revise" (deck_id + patch), "validate-only", "onboard-template" (vet a user-supplied .pptx). sequence: ordered steps with when_to_call and args_template; hidden_tools: callable tools not listed here.`
	}
	return fmt.Sprintf(`The recommended workflow for a task. Call it first.

%[1]s

The response carries:
- fast_path: the recommended path — for "brief" the DeckSpec path (list_slide_kinds → validate_deck_spec → render_deck_spec → render_deck_thumbnails), for "revise" render_deck_spec with deck_id + patch. A passing deterministic gate is never completion: render all slides and inspect every image (completion_protocol.rule).
%[2]s

task:
- "brief" (default): a new deck — fast_path render_deck_spec (DeckSpec).
- "revise": modifying an existing PPTX — fast_path render_deck_spec (deck_id + patch for DeckSpec revisions).
- "validate-only": check a deck JSON (no fast_path).
- "onboard-template": vet a user-supplied .pptx.

Steps carry when_to_call hints.`, workflowStatement, sequence)
}

// compareSkillSchemaVersions compares strict major.minor.patch version stamps.
// A stale-skill warning must use numeric ordering: lexical comparison would
// incorrectly place 4.9.0 after 4.10.0.
func compareSkillSchemaVersions(installed, current string) (int, error) {
	parse := func(version string) ([3]int, error) {
		var parts [3]int
		fields := strings.Split(version, ".")
		if len(fields) != len(parts) {
			return parts, fmt.Errorf("skill_version %q must be major.minor.patch", version)
		}
		major, majorErr := strconv.Atoi(fields[0])
		minor, minorErr := strconv.Atoi(fields[1])
		patch, patchErr := strconv.Atoi(fields[2])
		if majorErr != nil || minorErr != nil || patchErr != nil || major < 0 || minor < 0 || patch < 0 {
			return parts, fmt.Errorf("skill_version %q must be major.minor.patch", version)
		}
		return [3]int{major, minor, patch}, nil
	}
	a, err := parse(installed)
	if err != nil {
		return 0, err
	}
	b, err := parse(current)
	if err != nil {
		return 0, err
	}
	for i := range a {
		if a[i] < b[i] {
			return -1, nil
		}
		if a[i] > b[i] {
			return 1, nil
		}
	}
	return 0, nil
}

// applyGetStartedTemplate adds the template's agent_notes and brief hints to
// resp, and carries the selection into the recommended calls.
// A name that does not resolve stays silent (get_started never fails on its
// optional template argument); a bad template_path is reported.
func (mc *mcpConfig) applyGetStartedTemplate(request mcp.CallToolRequest, resp *getStartedResponse) *mcp.CallToolResult {
	args := request.GetArguments()
	name, _ := args["template"].(string)
	rawPath, _ := args["template_path"].(string)
	if strings.TrimSpace(rawPath) != "" {
		path, cleanup, d := mc.resolveTemplateSource(request, "get_started", "template", "template_path", name, rawPath)
		defer cleanup()
		if d != nil {
			return api.MCPDiagnosticsError([]diagnostics.Diagnostic{*d})
		}
		if n := templateAgentNotesAt(path); n != "" {
			resp.Notes = append([]string{n}, resp.Notes...)
		}
		if resp.Task == "brief" {
			resp.Template = mc.templateBriefHintsAt(filepath.Base(path), path)
		}
		baseDir, _ := args["base_dir"].(string)
		bindGetStartedTemplate(resp, "", rawPath, baseDir)
		return nil
	}
	if strings.TrimSpace(name) != "" {
		bindGetStartedTemplate(resp, name, "", "")
		if n := mc.templateAgentNotes(name); n != "" {
			resp.Notes = append([]string{n}, resp.Notes...)
		}
		if resp.Task == "brief" {
			resp.Template = mc.templateBriefHints(name)
		}
	}
	return nil
}

func (mc *mcpConfig) handleGetStarted(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// tool:"<name>" is the detail the default profile's abridged tools/list
	// leaves out (go-slide-creator-mvdt5).
	if raw, ok := request.GetArguments()["tool"]; ok && raw != nil {
		name, _ := raw.(string)
		detail, err := fullToolListing(strings.TrimSpace(name))
		if err != nil {
			listed := advertisedToolNames()
			return argInvalidValue("get_started", diagnostics.CodeInvalidParameter, "tool",
				fmt.Sprintf("tool must name a tool of this server; listed: %s", strings.Join(listed, ", ")),
				"string", "render_deck_spec", nil), nil
		}
		mcpResult, err := api.MCPSuccessResult(ctx, toolDetailResponse(detail))
		if err != nil {
			return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal get_started response: %v", err)), nil
		}
		return mcpResult, nil
	}

	task := ""
	if raw, ok := request.GetArguments()["task"]; ok && raw != nil {
		// A non-string task is an error, not an implicit "brief"
		// (go-slide-creator-6072). An unknown STRING still falls back to brief:
		// that is a documented default, not a mistake.
		t, isString := raw.(string)
		if !isString {
			return argInvalidValue("get_started", diagnostics.CodeInvalidParameter, "task",
				fmt.Sprintf("task must be a string, got %s; one of %s", jsonTypeName(raw), strings.Join(getStartedAvailableTasks(), ", ")),
				"string", "brief", nil), nil
		}
		task = t
	}

	verbose := request.GetArguments()["verbose"] == true
	resp := buildGetStartedResponseOpts(task, mc.getStartedRuntime(), verbose)
	if res := mc.applyGetStartedTemplate(request, &resp); res != nil {
		return res, nil
	}
	if raw, present := request.GetArguments()["skill_version"]; present {
		version, ok := raw.(string)
		if !ok {
			return argInvalidValue("get_started", diagnostics.CodeInvalidParameter, "skill_version",
				"skill_version must be a major.minor.patch string", "string", SchemaVersion, nil), nil
		}
		comparison, err := compareSkillSchemaVersions(version, SchemaVersion)
		if err != nil {
			return argInvalidValue("get_started", diagnostics.CodeInvalidParameter, "skill_version",
				err.Error(), "major.minor.patch", SchemaVersion, nil), nil
		}
		if comparison < 0 {
			resp.SkillWarning = fmt.Sprintf("skill is stale (%s < %s): run %s (from a source checkout: make install-skill)", version, SchemaVersion, skillRefreshCommand)
		}
	}

	mcpResult, err := api.MCPSuccessResult(ctx, resp)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal get_started response: %v", err)), nil
	}
	return mcpResult, nil
}

// renderDependencyStatus reports whether the render toolchain is installed. It
// is a variable so a test can pin the answer: without that, every workflow
// assertion depends on what happens to be on the runner's PATH — CI has no
// LibreOffice, so the degraded workflow would be the one under test there
// (go-slide-creator-a7fh).
var renderDependencyStatus = render.DependencyStatus

// getStartedRuntime reports what this server can do, for the runtime block.
func (mc *mcpConfig) getStartedRuntime() getStartedRuntime {
	available, missing := renderDependencyStatus()
	templatesDir, outputDir := "", ""
	if mc != nil {
		templatesDir, outputDir = resolveRuntimeDirs(mc.templatesDir, mc.outputDir)
	}
	rt := getStartedRuntime{
		RenderAvailable:      available,
		MissingCommands:      missing,
		TemplatesDir:         templatesDir,
		OutputDir:            outputDir,
		SettingsWriteEnabled: settingsWriteAllowed(),
	}
	if mc != nil && mc.templatesDir != "" {
		rt.Deployment = deploymentSummary(deploymentForWire(mc.templatesDir))
	}
	return rt
}

// qualityWorkflowFor returns the prose workflow narrative only when the caller
// asked for it. See the comment at its use site.
func qualityWorkflowFor(rt getStartedRuntime, verbose bool) string {
	if !verbose {
		return ""
	}
	return mcpInstructionsFor(rt.RenderAvailable, rt.MissingCommands)
}

// getStartedCutDetail gives detail that does not fit a slide a home, and sends
// slides that are lists to recommend_visual (go-slide-creator-zbsi4).
const getStartedCutDetail = "Cut detail: notes or appendix. Lists: recommend_visual. Figure and meaning: one regions slide."

// cutDetailFor is the cut-detail line for a task, empty outside task=brief.
func cutDetailFor(task string) string {
	if task == "brief" {
		return getStartedCutDetail
	}
	return ""
}
