package main

// cliOnly reports a step that is a shell command with no MCP tool.
func (s getStartedStep) cliOnly() bool { return s.Tool == "" && s.CLI != "" }

// onboardTemplateSteps is the get_started sequence of task=onboard-template,
// shared by both tool profiles (go-slide-creator-q0agj). A step with a CLI
// command and no Tool is CLI-only: it needs filesystem access and has no MCP
// tool, so an agent holding only the .pptx skips it (the MCP steps cover the
// same ground less deeply). smoke is the profile's render step for the test
// deck; examine and list are the profile's own wording of the MCP steps.
func onboardTemplateSteps(examine, describe, list, smoke, thumbs getStartedStep) []getStartedStep {
	examine.WhenToCall += " From a shell, examine-template --gate exits non-zero on any violation (a build gate)."
	return []getStartedStep{
		{CLI: "json2pptx validate-template <template.pptx> (--allow <check> waives a WARN; --strict fails on warnings)", WhenToCall: "CLI only. First, the conformance gate: mandatory layouts and theme. Fix every FAIL in the template."},
		examine, describe, list,
		{CLI: "json2pptx onboard-template <template.pptx> --out onboarding", WhenToCall: "CLI only, for about 20 or more layouts: never hand-write layout_hints. It drafts aliases, families, variants, slot labels and a selection policy into onboarding/layout_hints.draft.json and renders a labelled contact sheet (onboarding/contact-sheet/index.html). Look at the sheet; set \"reviewed\": true on each entry you checked (re-runs keep them) and describe every unclassified layout."},
		{CLI: "json2pptx onboard-template <template.pptx> --out onboarding --apply [--output branded.pptx]", WhenToCall: "CLI only. Embed the reviewed catalog; it refuses while entries still need review (--accept-unreviewed embeds the draft as is). --output keeps the original untouched."},
		{CLI: "json2pptx onboard-template <branded.pptx> --check", WhenToCall: "CLI only. Exits non-zero while a layout is undescribed or a catalog key names a layout that is gone."},
		smoke, thumbs,
	}
}

// onboardTemplateNotes are the notes of task=onboard-template; the onboarding
// commands are steps, not notes. permanent is the profile's wording of the
// install note.
func onboardTemplateNotes(templatePathTools, permanent string) []string {
	return []string{
		"template_path is how a template that is NOT registered on the server reaches the engine. It is accepted by " + templatePathTools + ". The `template` argument takes a registered NAME only and will reject a path.",
		"CONTAINMENT: template_path is resolved against base_dir (the server's CWD when you omit it) and must stay inside it after ~/$ENV expansion and symlink evaluation. Pass base_dir as the directory holding the .pptx; a path outside it is refused with INVALID_PATH.",
		permanent,
		"A template missing a canonical family still renders — those slides take the layout their slide type selects — but the deck loses the family's design. Fix the template rather than working around it if you will reuse it.",
	}
}
