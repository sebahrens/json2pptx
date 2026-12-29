package main

import "testing"

// TestSchemaFingerprintMatchesVersion ensures that any change to the contract
// surfaces (PresentationInput fields, MCP tools, Fix.Kind vocab) is detected.
// If this test fails, you MUST:
//  1. Bump SchemaVersion in main.go (minor for additions, major for removals/renames).
//  2. Add a changelog entry in docs/SCHEMA_CHANGELOG.md.
//  3. Update wantFingerprint below to the new fingerprint value.
func TestSchemaFingerprintMatchesVersion(t *testing.T) {
	// Last advanced at SchemaVersion "4.41.0". The fingerprint covers
	// PresentationInput fields, MCP tool NAMES, and Fix.Kind vocab. The 4.41.0
	// addition of the examine_template MCP tool changes the tool-name set, so the
	// hash advanced from 873ef2aca515871c (4.40.0). 4.42.0 only added response
	// fields to the render tools (render.SlideImage), which are not part of the
	// fingerprint surface, so the hash is unchanged. 4.43.0 added the opt-in
	// visual_qa parameter + quality_mode/visual_qa response fields to
	// auto_repair / make_deck — input params and response fields, not tool names
	// or PresentationInput/Fix.Kind surfaces, so the hash is again unchanged.
	// 4.44.0 added the optional `template` input + `template_support` response
	// field to recommend_visual — again input params/response fields only, not
	// tool names or PresentationInput/Fix.Kind surfaces, so the hash is unchanged.
	// 4.45.0 added the same optional `template` input + `template_support`
	// response field to plan_deck (the shared helper reused from recommend_visual)
	// — once more input params/response fields only, not tool names or
	// PresentationInput/Fix.Kind surfaces, so the hash is unchanged.
	// 4.46.0 added the apply_deck_patch MCP tool, which changes the tool-name
	// set, so the hash advanced from e597f18f06d5bf07 (4.45.0).
	// 4.47.0 added tool classification metadata to get_capabilities (response
	// fields only) — not tool names or PresentationInput/Fix.Kind surfaces, so the
	// hash is unchanged. 4.48.0 added the get_started `fast_path` response field —
	// again a response field only, not a tool name or PresentationInput/Fix.Kind
	// surface, so the hash is unchanged.
	// 4.49.0 added the get_capabilities `cli_only_commands` response field (the
	// reverse CLI-to-MCP parity exceptions) — again a response field only, not a
	// tool name or PresentationInput/Fix.Kind surface, so the hash is unchanged.
	// 4.50.0 added the list_templates `read_only` input param + `side_effects`
	// response block (and flipped list_templates writes_files to true) — input
	// params / response fields / a classification flag only, not tool names or
	// PresentationInput/Fix.Kind surfaces, so the hash is again unchanged.
	// 4.51.0 added the `placeholder_policy` input param (validate_input /
	// generate_presentation) + the `unresolved_placeholder` POLICY finding code —
	// an input param and a finding code only, not tool names, PresentationInput
	// fields, or the Fix.Kind vocabulary, so the hash is again unchanged.
	// 4.52.0 reshaped the strict output-validation error envelope (next_tool_call
	// now points at describe_finding; added repairable / repair_unavailable_reason)
	// — an error-response shape only, not tool names, PresentationInput fields, or
	// the Fix.Kind vocabulary, so the hash is again unchanged.
	// 4.53.0 added the agent-native publishability status block (publishable,
	// manual_review_required, blocking_reasons, content_status,
	// uses_exemplar_content, artifact_status, validation_status) to the
	// auto_repair / make_deck responses — response fields only, not tool names,
	// PresentationInput fields, or the Fix.Kind vocabulary, so the hash is again
	// unchanged.
	// 4.54.0 projected visual-QA inspection failures into findings and added
	// failed_slide_count / inspection_status (inspect_slide_images) plus
	// inspection_complete / failed_slide_count / per-pass inspection_status
	// (auto_repair / make_deck visual_qa), plus the VISION_INSPECTION_FAILED /
	// HEURISTIC_INSPECTION_FAILED finding codes — response fields and finding
	// codes only, not tool names, PresentationInput fields, or the Fix.Kind
	// vocabulary, so the hash is again unchanged.
	// 4.55.0 added the guarded template_path + base_dir input params to the
	// existing examine_template tool (path-based inspection parity) and added
	// examine_template to the get_capabilities base_dir list — input params /
	// response fields only, not tool names, PresentationInput fields, or the
	// Fix.Kind vocabulary, so the hash is again unchanged.
	// 4.56.0 added next_state / resume_token to auto_repair / make_deck — input
	// params / response fields only, so the hash is unchanged.
	// 4.57.0 added the requested-vs-actual `quality` object to auto_repair /
	// make_deck (and made quality_mode an alias of quality.actual), plus
	// fail-fast INVALID_PARAMETER on malformed visual_qa — response fields and an
	// error-response behavior only, not tool names, PresentationInput fields, or
	// the Fix.Kind vocabulary, so the hash is again unchanged.
	// 4.58.0 added the six semantic-compiler MCP tools (validate_deck_spec,
	// compile_deck_spec, render_deck_spec, explain_deck_spec, list_deck_archetypes,
	// list_slide_kinds), which change the tool-name set, so the hash advanced from
	// 968385126256b966 (4.57.0).
	// 4.59.0 added the submit_visual_review MCP tool (host/manual visual review
	// completion path), which changes the tool-name set, so the hash advanced
	// from 24b985854165d81f (4.58.0).
	// 4.60.0 added the shape_grid `vertical_align` input field
	// (PresentationInput surface), so the hash advanced from 7f195236332af9cf
	// (4.59.0).
	// 4.65.0 adds the semantic DeckSpec quote kind. This changes an existing
	// tool's accepted schema and discovery response, not the raw PresentationInput
	// fields, MCP tool names, or Fix.Kind vocabulary, so the hash is unchanged.
	// 4.66.0 adds shape_grid cell max_height, so the PresentationInput hash advances.
	// 4.67.0 adds the DeckSpec bridge kind; the raw PresentationInput hash is unchanged.
	// 4.68.0 adds the DeckSpec pillars kind; the raw PresentationInput hash is unchanged.
	// 4.69.0 adds the DeckSpec org kind; the raw PresentationInput hash is unchanged.
	// 4.70.0 adds unsupported_visual to recommendation outputs; the raw input hash is unchanged.
	// 4.71.0 makes image-render MCP calls cancellable and adds progress notifications;
	// the raw input hash is unchanged.
	// 4.72.0 adds the export_deck MCP tool and advances the tool-name fingerprint.
	// 4.73.0 adds content/source and shape/badge hyperlink inputs.
	// 4.74.0 adds MCP prompts; the fingerprint does not include prompt names.
	// 4.75.0 adds MCP logging capability; the fingerprint is unchanged.
	// 4.76.0 adds MCP completions; the fingerprint is unchanged.
	// 4.77.0 classifies pull-quote cells at the body readability floor;
	// the fingerprint is unchanged.
	// 4.155.0 adds the deck-level `source` default and chart_value
	// `subtitle` / `footnote` inputs (go-slide-creator-mp2p4, -p0zs7), so the
	// PresentationInput hash advances.
	// 4.156.0 adds the raw slide-level `appendix` divider flag
	// (go-slide-creator-khzni), so the PresentationInput hash advances.
	// 4.157.0 adds overlay anchor_image endpoints, the overlay `callout` kind
	// and shape_grid image `fit` (go-slide-creator-kkc5t); those structs sit
	// outside the hashed set, so the hash is unchanged.
	// 4.158.0 adds the DeckSpec regions kind (go-slide-creator-fn2ka); the raw
	// PresentationInput hash is unchanged.
	// 4.159.0 adds plan_deck region planning (regions slot, composition role,
	// unsupported_regions; go-slide-creator-vae7f); the hash is unchanged.
	// 4.160.0 is the layout-nativeness and agent-journey wave (labels
	// layout-nativeness-20261003, agent-journey-20261003): new pattern values
	// and overrides (arch-stack components, roadmap-phased bars, driver-tree
	// nodes, open-style defaults, table-highlight highlight_rows), so the
	// PresentationInput hash advances.
	// 4.161.0 is the follow-up wave (label followup-20261004): process-flow
	// overrides.rows, render_deck_thumbnails known_hashes, template on
	// compile/explain; none of it is in the hashed set, so the hash is unchanged.
	// 4.162.0 is the second follow-up wave (label followup2-20261004): typed
	// CLI errors, known_hashes prefilled in next_tool_call, larger_render,
	// per-count KPI value budgets; the hash is unchanged.
	// 4.163.0 is the third follow-up wave (labels followup3-20261004,
	// followup4-20261004): shape `flip_h`, paragraph `figure`, and
	// `slide_number` / `debug` on fit findings, so the hash advances.
	// 4.164.0 (label followup5-20261004): `fix.params.from` on degraded
	// pillars / kpi_snapshot / quote slides names one registered pattern;
	// the hash is unchanged.
	// 4.165.0 corrects DeckSpec field types and missing-image readiness;
	// neither changes the hashed set.
	// 4.170.0 adds shape_grid cell `layers` (LayerInput / LayerFrameInput,
	// go-slide-creator-x1fjb): GridCellInput gains a field and the two layer
	// structs join the hashed set, so the hash advances.
	// If this fails, see file header comment.
	// 4.178.0 adds native compose leaves, gap/divider/heading slots, grid rules,
	// cell text ink and layout-review repair vocabulary.
	// 5.0.0 flattens validation responses and adds MCP transport aliases; the
	// hashed authoring structs and enums are unchanged.
	// 5.1.0 includes the shared image contracts and normalized focal point.
	// 5.2.0 adds the raw slide-level `stencil` block (go-slide-creator-s8toe)
	// and the list_assets MCP tool.
	// 5.3.0 adds the show_stencil MCP tool and the DeckSpec `stencil` kind; the
	// tool-name set changes.
	// 5.4.0 adds the DeckSpec kinds `big_statement` and `photo_grid`, template
	// layout_hints kind binding for rendering and the SEMANTIC_LAYOUT_ROUTE
	// finding; none of it is in the hashed set, so the hash is unchanged.
	// 5.5.0 also adds the grid cell field `bleed_right` (unreleased with the
	// takeaway change, so one version covers both).
	// 5.5.0 adds the raw slide field `takeaway_placement` and its enum
	// (go-slide-creator-7m8fu).
	// 5.6.0 adds raw chart_output, slide no_source, table cell bold / emphasis,
	// table style highlight_rows and the grid grow fields.
	// 5.7.0 adds DeckSpec vocabulary (kind maturity, process lanes, meta.chart_output,
	// optional card bodies, spectrum positions and checklist states), the
	// CONTENT_OVER_CHROME finding, response fields, and the content item field
	// `vertical_align`, which moved the hash from 9ad7b1b5362eb729.
	// The raw top-level field `language` (go-slide-creator-0ul3r) restamped the
	// 5.7.0 hash from ed6ecde9dcc7924e.
	// The raw slide fields `byline`, `cover_accent` and `section_line`
	// (go-slide-creator-zbsi4) restamped it from 293435c25d5ead69.
	// The raw top-level field `allow_placeholder_text` (go-slide-creator-en10b)
	// restamped it from b89bc7169469039c.
	// The raw slide field `subtitle` (go-slide-creator-f99vp) restamped it from
	// d3188623948a1a7e.
	// The raw table field `header_groups` and the timeline stop field `phase`
	// (go-slide-creator-v2vu8) restamped it from 2405f34d29169895.
	// The raw image field `caption` (go-slide-creator-qcxei) restamped it from
	// e6c4e1c07040b677.
	const wantFingerprint = "9aad039741127f55"

	got := schemaFingerprint()

	if wantFingerprint == "" {
		t.Logf("Schema fingerprint (pin this value): %s", got)
		t.Log("Set wantFingerprint in this test and commit alongside a SchemaVersion bump.")
		return
	}

	if got != wantFingerprint {
		t.Errorf("Schema fingerprint changed: got %q, want %q.\n"+
			"This means the contract surface changed. You MUST:\n"+
			"  1. Bump SchemaVersion in main.go\n"+
			"  2. Add entry to docs/SCHEMA_CHANGELOG.md\n"+
			"  3. Update wantFingerprint in this test to %q", got, wantFingerprint, got)
	}
}

func TestSchemaFingerprintStable(t *testing.T) {
	// Calling schemaFingerprint twice must produce the same result.
	a := schemaFingerprint()
	b := schemaFingerprint()
	if a != b {
		t.Errorf("fingerprint is non-deterministic: %q != %q", a, b)
	}
}

func TestFixKindVocabularySorted(t *testing.T) {
	kinds := fixKindVocabulary()
	for i := 1; i < len(kinds); i++ {
		if kinds[i] < kinds[i-1] {
			t.Errorf("fixKindVocabulary not sorted: %q before %q", kinds[i-1], kinds[i])
		}
	}
}
