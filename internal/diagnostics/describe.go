// Package diagnostics — describe-finding registry.
//
// describe-finding is the single read surface an agent uses to resolve the
// meaning of any finding code emitted anywhere in the pipeline, in one extra
// tool call, without scanning docs. This file backs it from the shared
// diagnostics taxonomy so the metadata covers the dotted-namespace codes
// (TPL/FIT/GRID/RENDER/POLICY/INPUT) emitted by MCP, CLI, HTTP generation,
// validation, repair, render, inspect, palette audit, and output validation —
// not just the patterns-only fit findings.
//
// Lookup is unified through Describe: the patterns.FindingMeta registry owns the
// lowercase fit/chart/pattern codes (and the few SCREAMING_SNAKE codes it
// already documents, e.g. the TEMPLATE_METADATA_* warnings and UNKNOWN_ENUM),
// and codeMetaRegistry below owns the remaining diagnostics.AllCodes() codes.
// TestDescribeCoversAllDiagnosticCodes asserts that every declared code resolves,
// so adding a code to codes.go without a describe entry fails CI.
package diagnostics

import (
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Severity ranks reused from the describe_finding output schema. Diagnostics
// codes are MCP error / warning results, so they map onto "refuse" (the engine
// refused to proceed) or "review" (advisory; the run continued).
const (
	describeSeverityRefuse = "refuse"
	describeSeverityReview = "review"
)

// Describe returns the agent-facing metadata for a finding code, or
// (nil, false) when no entry exists. The code may be a bare legacy code
// ("MISSING_PARAMETER", "placeholder_overflow", "chart.zero_sum_pie") or a
// dotted namespaced code from a finding envelope ("INPUT.MISSING_PARAMETER",
// "FIT.placeholder_overflow") — the namespace prefix is stripped before lookup
// so the describe_command examples emitted on the wire are runnable verbatim.
func Describe(code string) (*patterns.FindingMeta, bool) {
	legacy := stripNamespacePrefix(code)
	if m, ok := patterns.GetFindingMeta(legacy); ok {
		return m, true
	}
	if m, ok := codeMetaRegistry[legacy]; ok {
		out := m
		return &out, true
	}
	// Callers often copy a code from a screenshot or type it in a different
	// case. Preserve the canonical spelling in the returned metadata.
	for _, canonical := range AllDescribableCodes() {
		if strings.EqualFold(legacy, canonical) {
			if m, ok := patterns.GetFindingMeta(canonical); ok {
				return m, true
			}
			out := codeMetaRegistry[canonical]
			return &out, true
		}
	}
	return nil, false
}

// AllDescribableCodes returns the sorted union of every code that Describe can
// resolve: the patterns fit/chart/pattern codes plus the diagnostics codes
// declared here. describe_finding advertises this list on the unknown-code
// error path.
func AllDescribableCodes() []string {
	set := make(map[string]struct{}, len(codeMetaRegistry)+64)
	for _, c := range patterns.AllFindingMetaCodes() {
		set[c] = struct{}{}
	}
	for c := range codeMetaRegistry {
		set[c] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// StripNamespace is the code as render_deck_spec and generate report it: the
// finding code without its "<NS>." prefix. validate_deck_spec reports the same
// code, so one finding has one name on every surface; describe_finding
// resolves the prefixed form as well.
func StripNamespace(code string) string { return stripNamespacePrefix(code) }

// stripNamespacePrefix removes a leading "<NS>." when NS is one of the declared
// finding namespaces. Non-namespace dotted prefixes (e.g. "chart.") are left
// intact so they reach the patterns registry verbatim.
func stripNamespacePrefix(code string) string {
	for _, ns := range AllNamespaces() {
		if len(code) > len(ns) && strings.EqualFold(code[:len(ns)+1], ns+".") {
			return code[len(ns)+1:]
		}
	}
	return code
}

func briefMeta(code, summary, when, remedy, severity string) patterns.FindingMeta {
	return patterns.FindingMeta{
		Code: code, Summary: summary, Severity: severity,
		WhenEmitted: when, RemediationSteps: []string{remedy},
	}
}

// codeMetaRegistry documents every diagnostics.AllCodes() code that the
// patterns registry does not already own. Keep it in sync with codes.go:
// TestDescribeCoversAllDiagnosticCodes fails the build when a declared code has
// no entry here or in the patterns registry.
var codeMetas = []patterns.FindingMeta{
	briefMeta("navigation_requires_authoring", "Bullet continuation cannot safely shift numeric slide destinations.", "split_bullets would expand a deck containing internal numeric slide links, or navigation cannot be inspected safely.", "Author sibling slides explicitly and update numeric destinations for every internal slide link; preserve all source text and render every resulting page. Do not bypass the navigation refusal.", describeSeverityRefuse),
	briefMeta("RENDER_EVIDENCE_INCOMPLETE", "Render-time scoring evidence is incomplete.", "The score, repair, or make-deck render pass fails; only static findings are available.", "Inspect render_evidence.stage and detail, fix the render failure, and rerun the score before trusting the quality gate.", describeSeverityRefuse),
	briefMeta("LAYOUT.MISSING_ROLE", "The template has no layout for one of the four canonical content families (title slide, section divider, one-content, Q&A / closing).", "examine_template reports TPL.LAYOUT.MISSING_ROLE once per absent family, with details.family and details.expected_layout_type; the finding is a warning, not a refusal.", "Slide kinds that need the missing family cannot resolve a native layout: title, section and closing slides fall back to synthesis where supported, otherwise pick another kind. Add a layout of that family to the template (the get_started(task=onboard-template) sequence lists the required roles) and re-run examine_template.", describeSeverityReview),
	briefMeta("LAYOUT.STATIC_TEXT", "A layout or master draws static text on every slide that uses it.", "examine_template finds text in a non-placeholder shape of a layout or master (a third-party logo word, a confidentiality footer, a promotional card); decorative glyphs without a letter or digit are not counted. One finding per template lists the parts and their text, also on layouts[].static_text and masters[].static_text.", "Avoid layouts whose static text does not belong in the deck, or ask the template owner to remove the shape; it cannot be overridden from a slide. A footer that fits the deck (a copyright line) needs no action.", describeSeverityReview),
	briefMeta("LAYOUT.PLACEHOLDER_OFF_SLIDE", "A text placeholder's frame lies partly outside the slide.", "examine_template finds a title, subtitle, body or content placeholder whose frame extends past a slide edge by more than 1 percent of that side while still overlapping the slide, or a title frame wholly off the slide (its text cannot be seen); other frames wholly off the slide are treated as parked and skipped.", "Do not target the listed layouts for slides whose text matters: the part outside the slide is clipped. Fix the placeholder frame in the template.", describeSeverityReview),
	briefMeta("palette_drift", "Rendered colors drift from the template theme palette.", "The palette audit finds a rendered color outside its allowed theme-color tolerance.", "Inspect the reported color pair and replace the drifting color with the nearest intended theme color.", describeSeverityReview),
	briefMeta("UNSUPPORTED_INLINE_MARKUP", "A text field contains inline markup the renderer does not support.", "Input validation encounters unsupported markup in authored text. Advisory (action review, info in the envelope): the deck still renders and the tag prints literally on the slide.", "Remove or convert the markup to supported plain text or rich-text fields.", describeSeverityReview),
	briefMeta("OOXML_ZERO_EXTENT", "An output shape has zero width or height.", "Structural output validation finds a zero-sized DrawingML extent.", "Give the affected shape positive width and height, then regenerate and validate the PPTX.", describeSeverityRefuse),
	briefMeta("RESUME_TOKEN_MISMATCH", "The resume token does not match the current deck or loop state.", "An auto-repair or make-deck continuation receives a stale or unrelated token.", "Restart the loop with the current deck and its matching resume token.", describeSeverityRefuse),
	briefMeta("STALE_REVISION", "The deck changed since this call loaded it, so the request was not applied.", "A deck_id patch loses a race with another call on the same handle, repair_slide gets an expected_revision that is no longer current, a stored deck expires mid-call, or generate_presentation replays an idempotency_key cached for an earlier revision.", "Reload the deck by deck_id (no patch) to get its current revision, re-apply the edit, and retry; for generate_presentation use a fresh idempotency_key.", describeSeverityRefuse),
	briefMeta("RESUME_TOKEN_NOT_FOUND", "The resume_token is unknown or has expired.", "An auto-repair or make-deck continuation passes a resume_token the server has no live session for (never issued, expired, or evicted).", "Start a fresh run without resume_token; resumable sessions are short-lived, so resume promptly.", describeSeverityRefuse),
	briefMeta("UNSUPPORTED_MODE", "The requested score_deck mode is not implemented.", "score_deck receives mode 'with_heuristics' (reserved) or an unrecognized mode.", "Omit mode to use 'deterministic'; for vision-based visual QA render thumbnails and call inspect_slide_images.", describeSeverityRefuse),
	briefMeta("INVALID_DECK_SPEC", "The DeckSpec stored under deck_id could not be parsed or compiled.", "A raw-deck tool (generate, validate, repair) is given a semantic deck_id whose stored DeckSpec no longer parses, fails semantic compilation, or compiles to a presentation that cannot be encoded.", "Run validate_deck_spec on the deck_id, fix the reported semantic diagnostics with a patch, and retry the raw-deck tool.", describeSeverityRefuse),
	briefMeta("MULTIPLE_CURRENT_STAGES", "More than one journey stage is marked current.", "A journey-maturity pattern has multiple stages with current=true.", "Mark exactly one stage current so the progress marker is unambiguous.", describeSeverityReview),
	briefMeta("COMPOSE_HORIZONTAL_TRUNCATION", "A compose segment lost cells beyond its allocated width.", "Horizontal compose merging encounters a row wider than the segment's column allocation.", "Reduce the row's cells or increase that segment's size_pct, then preview again.", describeSeverityReview),
	briefMeta("COMPOSE_SEGMENT_BOUNDS_IGNORED", "A compose segment's own bounds are ignored.", "A segment sets bounds or max_height_pct although compose direction and size_pct govern placement.", "Remove the segment-level bounds and control its space with compose.size_pct.", describeSeverityReview),
	briefMeta("diagram.text_overlap", "Rendered diagram labels overlap.", "Diagram preflight or SVG generation detects intersecting text bounds.", "Shorten the labels, reduce item count, or give the diagram more room.", describeSeverityReview),
	briefMeta("diagram.text_below_readable_min", "Diagram text is below the readable size floor.", "Native diagram preflight predicts text too small to read at presentation size.", "Shorten labels, reduce diagram density, or increase its bounds.", describeSeverityReview),
	briefMeta("diagram.label_truncated", "A diagram label was shortened to fit.", "The diagram renderer truncates a label in its assigned box. A timeline label block is cut only after the other side of the axis, a further lane, sliding and narrowing the block have failed, and then blocks (shrink_or_split).", "Shorten the source label or give that diagram item more space; on a timeline, use fewer events or spread their dates.", describeSeverityReview),
	briefMeta("diagram.org_chart_depth_pruned", "Org-chart levels were omitted to fit.", "The diagram renderer prunes hierarchy depth to preserve readable remaining boxes.", "Split the organization chart or reduce its depth so all required levels render.", describeSeverityReview),
	briefMeta("chart.plot_area_collapsed", "Axis labels leave too little room for the chart plot.", "Long or dense category labels consume most of the chart canvas.", "Shorten category labels or split the chart across slides.", describeSeverityReview),
	briefMeta("chart.negative_pie_slice", "A pie/donut chart received negative slice values, which were excluded.", "Chart rendering drops slices below zero because a part-to-whole chart cannot show a negative share.", "Remove or correct the negative values, or use a bar or waterfall chart for signed data.", describeSeverityReview),
	briefMeta("chart.flat_range", "A narrow line trend is compressed into less than 15% of its plotted axis.", "A nonconstant line series occupies under 15% of the axis span and a tighter axis bound can preserve all values.", "Consider setting the suggested data.y_min or data.y_max to fix.params.value; retain the current scale when a zero comparison is intentional.", describeSeverityReview),
	briefMeta("chart.axis_not_zero", "An authored y_min starts the value axis above zero and hides more than half of the smallest bar.", "Chart rendering finds data.y_min above zero on a bar, stacked, area or waterfall chart, hiding over half of the shortest bar drawn from the baseline; the chart is drawn as authored and keeps its value axis.", "Remove data.y_min for a zero baseline, or keep the zoom when the steps rather than the totals are the point.", "info"),
	briefMeta("chart.waterfall_total_mismatch", "A waterfall total or subtotal does not equal the running sum before it.", "Chart rendering finds an authored total/subtotal that differs from the sum of the preceding bars by more than 0.5%; the bar is drawn at the authored value.", "Correct the total, or add the missing increase/decrease step so the walk adds up.", describeSeverityReview),
	briefMeta("chart.point_out_of_range", "A plotted value lies outside the configured axis range.", "Chart rendering clamps a point beyond the axis minimum or maximum.", "Correct the value or extend the explicit axis range to include it.", describeSeverityReview),
	briefMeta("ACCENT_OVERLOAD", "Too many accent hues are visible on one slide.", "Visual QA finds more than two distinct accent hues in the rendered slide.", "Limit accent fills to the one or two hues that carry the slide's argument.", describeSeverityReview),
	briefMeta("BASELINE_MISALIGN", "Sibling panel text baselines do not align.", "Resolved same-role peer text differs by more than 2pt; visual QA may also identify raster misalignment.", "Align text boxes and use consistent top insets across sibling panels.", describeSeverityReview),
	briefMeta("MISSING_TAKEAWAY", "The rendered chart or matrix lacks a visible takeaway.", "Visual QA finds no distinct so-what band on an evidence slide.", "Add or make visible a concise takeaway band that states the slide's conclusion.", "info"),
	briefMeta("CHART_BORDER", "The chart plot has an unnecessary outer border.", "Visual QA sees a visible enclosing chart border.", "Remove the plot or chart-area outline.", describeSeverityReview),
	briefMeta("CHART_VERTICAL_GRIDLINES", "The chart has distracting vertical gridlines.", "An authored style requests vertical gridlines on a bar/line-family chart; visual QA may also see them.", "Remove vertical gridlines unless they materially aid reading values.", describeSeverityReview),
	briefMeta("REDUNDANT_LEGEND", "A single-series chart has a redundant legend.", "An authored style forces a one-series legend; visual QA may also identify a redundant legend.", "Hide the legend and label the series directly if needed.", describeSeverityReview),
	briefMeta("NON_TABULAR_NUMS", "Numeric labels do not align consistently.", "Visual QA sees ragged figures in KPI cards, labels, or table columns.", "Right-align numeric columns and use tabular figures.", describeSeverityReview),
	briefMeta("EYEBROW_NO_CAPS", "An eyebrow label looks like body text.", "Visual QA sees an eyebrow without caps or another clear typographic distinction.", "Use an all-caps or otherwise distinct eyebrow style.", "info"),
	briefMeta("AMBIGUOUS_CANONICAL_ROLE", "Two template layouts tie for a canonical role.", "Template profiling assigns equal confidence to multiple layouts for one role.", "Inspect the competing layouts and set an explicit canonical role binding.", describeSeverityReview),
	briefMeta("LAYOUT_RELATIONSHIP_INVALID", "A template layout has an invalid master or theme relationship.", "Template profiling cannot resolve a layout's relationships.", "Repair the layout's OOXML relationship targets or use a conforming template.", describeSeverityRefuse),
	briefMeta("UNUSABLE_GEOMETRY", "A template body placeholder has no usable bounds.", "Template profiling resolves zero or negative body-placeholder dimensions.", "Give the body placeholder positive dimensions in the template.", describeSeverityRefuse),
	briefMeta("OOXML_LOW_FALLBACK_DPI", "An SVG fallback image is below 96 DPI at display size.", "Output validation measures a low-resolution PNG fallback for an SVG picture.", "Regenerate the fallback PNG at 96 DPI or higher for its displayed size.", describeSeverityReview),
	briefMeta("invalid_color", "A pattern override or theme_override has an invalid color.", "Validation rejects a pattern fill/line color, or a theme_override.colors value that is not six hex digits.", "Use a six-digit hex color (#RRGGBB); pattern overrides also accept a supported theme scheme color name.", describeSeverityRefuse),
	briefMeta("invalid_enum", "A pattern field has an unsupported enum value.", "Pattern validation finds an unknown style, border, accent mode, or chart type.", "Use one of the allowed values named in the finding's message.", describeSeverityRefuse),
	briefMeta("layout_synthesized", "A missing template layout was synthesized.", "Template analysis creates a fallback layout from a base layout.", "Review the generated slide for brand fidelity or add the missing native layout to the template.", describeSeverityReview),
	briefMeta("length_mismatch", "Chart categories and values have different lengths.", "Pattern validation finds a secondary chart whose category count differs from its value count.", "Supply one category for each value or omit categories.", describeSeverityRefuse),
	briefMeta("INVALID_ARG", "A tool argument is missing or invalid.", "An MCP argument-error path receives no more specific diagnostic code.", "Correct the field named in the finding and retry with the expected type or value.", describeSeverityRefuse),
	briefMeta("INVALID_COLOR", "An OOXML color value is invalid.", "OOXML validation finds a malformed direct color value.", "Use a valid six-digit RGB color or a supported theme color.", describeSeverityRefuse),
	briefMeta("MISSING_PART", "A required PPTX package part is missing.", "OPC validation cannot find a referenced package part.", "Regenerate the deck or restore the missing part and its relationship.", describeSeverityRefuse),
	briefMeta("DANGLING_REL", "A PPTX relationship points to a missing part.", "OPC validation resolves a relationship target that does not exist.", "Repair the relationship target or regenerate the affected slide.", describeSeverityRefuse),
	briefMeta("DUPLICATE_REL_ID", "A PPTX relationships file reuses an ID.", "OPC validation finds two relationships with the same identifier.", "Assign unique relationship IDs or regenerate the package.", describeSeverityRefuse),
	briefMeta("MISSING_ELEMENT", "A required OOXML element is absent.", "PPTX package validation cannot find a mandatory XML element.", "Regenerate the affected part with the required element.", describeSeverityRefuse),
	briefMeta("MALFORMED_XML", "A PPTX XML part is malformed.", "OPC validation cannot parse a package XML part.", "Regenerate or repair the malformed XML part.", describeSeverityRefuse),
	briefMeta("MISSING_CONTENT_TYPE", "A PPTX part has no content type.", "OPC validation finds a part without a matching content-type declaration.", "Add the correct content-type declaration or regenerate the package.", describeSeverityRefuse),
	briefMeta("MISSING_CONTENT_TYPE_OVERRIDE", "A required PPTX content-type override is absent.", "OPC validation finds a part that needs an explicit override.", "Add the missing override to [Content_Types].xml or regenerate the package.", describeSeverityRefuse),
	briefMeta("FONT_SUBSTITUTED", "A template font is not installed on this host.", "Raw generation finds a theme or layout font that fit measurement must substitute; LibreOffice renders substitute their own fallback.", "Install the named font (or a metric-compatible one), map it with font_map (config or template metadata), or trust rendered images over fit findings for wrapping.", describeSeverityReview),
	briefMeta("DUPLICATE_SLIDE_ID", "presentation.xml repeats a slide id.", "OPC validation finds two <p:sldId> entries with the same id.", "Give every <p:sldId> a unique id or regenerate the package.", describeSeverityRefuse),
	briefMeta("DUPLICATE_LAYOUT_ID", "A slide master or layout id is used more than once.", "Output validation finds one id on two <p:sldMasterId> / <p:sldLayoutId> entries.", "Give every master and layout entry a unique id or regenerate the package.", describeSeverityRefuse),
	briefMeta("TEMPLATE_MAIN_CONTENT_TYPE", "The deck declares its presentation part as a template.", "Output validation finds /ppt/presentation.xml declared with a .potx / .potm template content type.", "Declare the part as presentation.main+xml in [Content_Types].xml or regenerate the deck.", describeSeverityRefuse),
	briefMeta("SLIDE_SIZE_INVALID", "The deck's slide size is outside the OOXML range.", "Output validation finds a p:sldSz zero, negative or outside 914400..51206400 EMU, which PowerPoint does not open.", "Use a template with a valid slide size.", describeSeverityRefuse),
	briefMeta("STRICT_NAMESPACE", "The deck still carries ISO 29500 Strict namespaces.", "Output validation finds a purl.oclc.org namespace or relationship type in a part, so the package mixes Strict and Transitional vocabularies and PowerPoint cannot be expected to open it.", "Regenerate the deck with this engine version, which converts a Strict template to Transitional, or re-save the template as Transitional.", describeSeverityRefuse),
	briefMeta("CHROME_OFF_SLIDE", "A footer, date or slide-number box lies outside the slide.", "Output validation finds a dt / ftr / sldNum placeholder written with an explicit box that reaches beyond the slide's edges, so the page number is clipped or missing.", "Regenerate the deck; if the template's own footer geometry is the cause, fix its footer placeholders.", describeSeverityReview),
	briefMeta("DUPLICATE_ID", "A slide repeats a shape identifier.", "OOXML validation finds duplicate non-visual property IDs.", "Assign unique shape IDs or regenerate the slide.", describeSeverityRefuse),
	briefMeta("EMPTY_REQUIRED_ATTR", "A required OOXML attribute is empty.", "OOXML validation finds a mandatory attribute with no value.", "Supply the required value or regenerate the affected shape.", describeSeverityRefuse),
	briefMeta("ILLEGAL_XML_CHAR", "Slide text contains an illegal XML character.", "OOXML validation finds a character forbidden by XML 1.0.", "Remove or replace the control character in the source text.", describeSeverityRefuse),
	briefMeta("INVALID_SCHEME", "A color references an invalid theme scheme slot.", "OOXML validation finds an unknown scheme color name.", "Use a valid theme scheme color such as accent1 or dk1.", describeSeverityRefuse),
	briefMeta("INVALID_TABLE", "A table has invalid OOXML structure.", "OOXML validation finds a malformed table grid, row, or cell.", "Correct table dimensions or regenerate the table.", describeSeverityRefuse),
	briefMeta("SLIDE_COUNT_MISMATCH", "Slide references and slide files disagree in count.", "OOXML validation compares presentation slide IDs with package slide parts.", "Regenerate the presentation or repair the slide list and relationships.", describeSeverityRefuse),
	briefMeta("ZERO_EXTENT", "A shape has zero width or height.", "OOXML validation finds a zero-sized shape extent.", "Give the shape positive dimensions.", describeSeverityRefuse),
	briefMeta("title_collision", "Authored content overlaps the title area.", "Fit analysis finds a shape-grid element intruding into the title zone.", "Move or resize the content to clear the title area.", describeSeverityReview),
	// ---- Codes emitted as bare string literals by cmd/json2pptx ----
	//
	// describe_finding — the documented "use after any tool returns a finding
	// you do not recognize" recovery path — must not answer
	// UNKNOWN_FINDING_CODE for them (go-slide-creator-7zrt). TestDescribeFindingCoversCodesEmittedInCmd keeps
	// the set closed: a new Code string literal in cmd/json2pptx fails the build
	// until it is described here.

	{
		Code:        "REQUIRED",
		Summary:     "A required field of the request payload is absent or empty.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Payload validation (preview, patch, repair, dry-run) finds a required field missing — e.g. a presentation with no template, or with an empty slides array.",
		RemediationSteps: []string{
			"Supply the field named in the finding's path.",
			"For \"template\", call list_templates to pick a valid name; for \"slides\", supply at least one slide object.",
		},
		ExampleBefore: `{"slides": [...]}  // no "template"`,
		ExampleAfter:  `{"template": "midnight-blue", "slides": [...]}`,
		RelatedCodes:  []string{CodeMissingParameter, CodeInvalidParameter},
	},

	{
		Code:        "FILE_READ_ERROR",
		Summary:     "An input file named on the command line could not be read.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The CLI validate path cannot open or read the deck JSON it was given (missing path, wrong permissions, a directory).",
		RemediationSteps: []string{
			"Check the path exists and is a readable file, not a directory.",
			"Prefer an absolute path; a relative one resolves against the process working directory.",
		},
		RelatedCodes: []string{CodeInvalidPath},
	},

	{
		Code:        "PATCH_ERROR",
		Summary:     "A deck patch could not be applied to the presentation.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "apply_deck_patch / the dry-run patch path fails while applying an operation — usually a path that does not exist in the target deck, or an operation shape the patch format does not accept.",
		RemediationSteps: []string{
			"Re-read the target deck and confirm every patch path resolves against it (slide indices are 0-based).",
			"Apply the operations one at a time to find which one fails; the message carries the underlying error.",
		},
		RelatedCodes: []string{CodeInvalidPath, CodeInvalidSlideIndex},
	},

	{
		Code:        "INVALID_STRUCTURE",
		Summary:     "The deck-level \"structure\" envelope could not be expanded into a slide sequence.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A deck uses the top-level \"structure\" field (cover / closing / sections / auto_agenda) and its shape is invalid — e.g. a section with no slides, or a malformed cover block.",
		RemediationSteps: []string{
			"Fix the structure block named in the message; each section needs a title and at least one slide.",
			"Call get_input_schema for the structure envelope's exact shape, or drop to a flat top-level \"slides\" array instead.",
		},
		RelatedCodes: []string{"STRUCTURE_AND_SLIDES", CodeInvalidSlide},
	},

	{
		Code:        "STRUCTURE_AND_SLIDES",
		Summary:     "The deck sets both \"structure\" and \"slides\", which are mutually exclusive.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A presentation carries the top-level \"structure\" envelope AND a top-level \"slides\" array. structure expands INTO a slide sequence, so supplying both is ambiguous.",
		RemediationSteps: []string{
			"Keep \"structure\" and remove \"slides\" to let the envelope generate the sequence (cover, sections, dividers, closing).",
			"Or keep \"slides\" and remove \"structure\" to author the flat sequence yourself.",
		},
		ExampleBefore: `{"structure": {...}, "slides": [...]}`,
		ExampleAfter:  `{"structure": {...}}`,
		RelatedCodes:  []string{"INVALID_STRUCTURE"},
	},

	{
		Code:        "COMPOSE_SEGMENT_EXPAND_FAILED",
		Summary:     "One segment of a slide's compose envelope failed to expand into a shape grid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "preview / validate expands each compose segment's pattern; a segment whose pattern name is unknown or whose values fail the pattern's value schema reports this, naming the slide.",
		RemediationSteps: []string{
			"Read the message for the underlying pattern error — it is the same one generate_presentation would report.",
			"Call show_pattern for the segment's pattern to check its value schema, then fix that segment's values.",
			"Confirm the segment count and directions are within the compose caps reported by get_capabilities.",
		},
		RelatedCodes: []string{CodePatternError, CodeUnknownPattern},
	},

	{
		Code:        "no_emoji_violation",
		Summary:     "Deck content contains an emoji codepoint, which is rejected everywhere in the input.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The boundary validator in validate_input / generate_presentation finds an emoji or pictographic character in any authored string — icon fields, pattern values, shape text, titles, bullets, headers, captions, table cells.",
		RemediationSteps: []string{
			"Remove the emoji from the field named in the finding's path.",
			"For an icon, use a bundled SVG icon name instead (call list_icons), or supply path / url / svg_data.",
			"Plain Unicode symbols outside the emoji range (arrows like → and ←) are still allowed in text, but not in icon fields.",
		},
		ExampleBefore: `{"header": "🚀 Launch"}`,
		ExampleAfter:  `{"header": "Launch", "icon": {"name": "rocket"}}`,
		RelatedCodes:  []string{CodeIconBundledNameUnknown},
	},

	{
		Code:        "grid_violation",
		Summary:     "Rendered slide content does not start on the deck's grid lines (title baseline, content top, left edge).",
		Severity:    describeSeverityReview,
		WhenEmitted: "Preflight checks the content each content slide actually renders — the title and body placeholders it fills, its shape_grid / pattern block and its takeaway band — against the template's content frame (the reference one-content layout's title bottom, body top and left edge, plus the template metadata grid margin). It runs on every deck at info weight; when the deck sets a top-level grid, the deck grid is the frame and findings are review. Title, section and closing slides and blank canvases are exempt.",
		RemediationSteps: []string{
			"Drop explicit bounds / vertical_align so the block takes the default placement on the body line, or snap the bounds to the target the fix names (fix.params.target_emu).",
			"A slide on a layout whose placeholders sit off the frame reads as a jump when flipping through the deck: pin the deck's content slides to one layout family.",
			"When an off-grid position is deliberate (an offset hero element), the finding is advisory and can be left.",
		},
		RelatedCodes: []string{patterns.ErrCodeSlideBoundsOverflow},
	},

	{
		Code:        "style_collision",
		Summary:     "Two style sources set the same property on one element, so one silently loses.",
		Severity:    describeSeverityReview,
		WhenEmitted: "Validation finds an explicit per-element style that collides with a deck-level default or a table style — e.g. a cell_style default and an inline cell style setting the same fill.",
		RemediationSteps: []string{
			"Decide which source should own the property and remove it from the other.",
			"Prefer the deck-level \"defaults\" block for deck-wide choices and inline styles only for genuine exceptions.",
		},
		RelatedCodes: []string{"redundant_field"},
	},

	{
		Code:        "redundant_field",
		Summary:     "Both a typed content field and the legacy \"value\" field are set; the typed field wins and \"value\" is ignored.",
		Severity:    describeSeverityReview,
		WhenEmitted: "A content item carries e.g. both text_value and value. The engine uses the typed field, so the \"value\" content never renders.",
		RemediationSteps: []string{
			"Remove the \"value\" field and keep the typed one named in the message (text_value, bullets_value, table_value, chart_value, …).",
			"If the \"value\" content is the one you wanted, move it into the typed field.",
		},
		ExampleBefore: `{"type": "text", "text_value": "New", "value": "Old"}`,
		ExampleAfter:  `{"type": "text", "text_value": "New"}`,
		RelatedCodes:  []string{"legacy_authoring_form"},
	},

	{
		Code:        "legacy_authoring_form",
		Summary:     "A content item uses the legacy \"value\" field instead of the typed field for its content type.",
		Severity:    describeSeverityReview,
		WhenEmitted: "Validation finds \"value\" on a content item whose type has a dedicated typed field. It still works, but the typed field is the supported authoring form.",
		RemediationSteps: []string{
			"Rename \"value\" to the typed field the message names for this content type.",
		},
		ExampleBefore: `{"type": "bullets", "value": ["a", "b"]}`,
		ExampleAfter:  `{"type": "bullets", "bullets_value": ["a", "b"]}`,
		RelatedCodes:  []string{"redundant_field"},
	},

	{
		Code:        "kind_not_supported",
		Summary:     "repair_slide was asked for a fix kind that does not exist.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A repair request names a fix kind in neither vocabulary (get_capabilities.vocabularies.repair_fix_kinds / advisory_fix_kinds). The response's supported_kinds lists what repair_slide can apply.",
		RemediationSteps: []string{
			"Pick a kind from the response's supported_kinds field.",
			"Check the spelling against get_capabilities.vocabularies.repair_fix_kinds.",
		},
		RelatedCodes: []string{"semantic_review_required", "advisory_fix_kind", "wrong_kind_for_target"},
	},

	{
		Code:        "advisory_fix_kind",
		Summary:     "The fix kind is real, but its remedy is an authoring decision rather than a mechanical edit.",
		Severity:    describeSeverityReview,
		WhenEmitted: "repair_slide was given a registered ADVISORY kind (add_detail_or_resize, grow_pattern, review, truncation_summary, … — see get_capabilities.vocabularies.advisory_fix_kinds). These are legitimately emitted by findings; no edit can execute them, so the response carries the decision to make in message and executable alternatives in alternatives[].",
		RemediationSteps: []string{
			"Read the response's message: it states what you have to decide (add detail, merge slides, rewrite the line, pick another pattern).",
			"Or apply one of the response's alternatives[], which are all executable kinds addressing the same defect.",
			"Do not re-send the same kind; it is not a caller mistake and the answer will not change.",
		},
		RelatedCodes: []string{"kind_not_supported", "wrong_kind_for_target"},
	},

	{
		Code:        "wrong_kind_for_target",
		Summary:     "The fix kind cannot reach the text it was aimed at; another kind can.",
		Severity:    describeSeverityReview,
		WhenEmitted: "A repair targets content the kind does not edit — typically reduce_text on a slide whose text lives in shape_grid cells, which only reduce_cell_text can change. The response names the right kind in did_you_mean and carries a ready-to-send directive in next_tool_call.",
		RemediationSteps: []string{
			"Submit the response's next_tool_call verbatim: it carries the corrected kind and the cell_path.",
			"When targeting a grid cell yourself, use reduce_cell_text with cell_path \"/slides/N/shape_grid/rows/R/cells/C\" and max_chars.",
		},
		RelatedCodes: []string{"kind_not_supported", "advisory_fix_kind", "fit_overflow"},
	},

	{
		Code:        "semantic_review_required",
		Summary:     "A text-shortening repair was refused because it would have removed meaning.",
		Severity:    describeSeverityReview,
		WhenEmitted: "reduce_text / shorten_title detect that the truncation point would drop a number, unit, negation, or qualifier — changing what the sentence claims — so the fix is reported un-applied rather than silently altering the meaning.",
		RemediationSteps: []string{
			"Rewrite the text yourself so it fits without losing the number, unit, or negation.",
			"Or split the content across two slides / cells so the full sentence survives.",
			"Do not re-request the same automatic truncation; it will refuse again for the same reason.",
		},
		ExampleBefore: `"Margin did not improve in FY24 (-2.1pp)"  // truncating drops "-2.1pp"`,
		ExampleAfter:  `"Margin fell 2.1pp in FY24"`,
		RelatedCodes:  []string{"kind_not_supported"},
	},

	{
		Code:        "missing_title_budget",
		Summary:     "A title-shortening repair needs a measured or explicit character budget.",
		Severity:    describeSeverityReview,
		WhenEmitted: "repair_slide receives shorten_title without max_chars, max_length, or max_words. The former 50-character default could leave a short but wrapped title unchanged, creating a repair loop.",
		RemediationSteps: []string{
			"Use max_chars from the title_wraps or TITLE_OVERFLOW finding's fix.params.",
			"Or supply an explicit max_length after reviewing the title and its placeholder.",
			"Do not retry the same parameterless fix; it will not change the title.",
		},
		RelatedCodes: []string{"title_wraps", "TITLE_OVERFLOW", "semantic_review_required"},
	},

	{
		Code:        "duplicate_title",
		Summary:     "Two or more slides carry the same title.",
		Severity:    describeSeverityReview,
		WhenEmitted: "score_deck's composition pass finds repeated slide titles, which makes the deck hard to navigate and suggests an unsplit topic.",
		RemediationSteps: []string{
			"Differentiate the titles with a subtopic suffix (\"Pricing — Plans\", \"Pricing — Margins\").",
			"If the slides genuinely duplicate each other, merge them.",
		},
		RelatedCodes: []string{patterns.ErrCodeDuplicateTitle},
	},

	{
		Code:        "pattern_run",
		Summary:     "The same pattern repeats across several consecutive slides, flattening the deck's rhythm.",
		Severity:    describeSeverityReview,
		WhenEmitted: "score_deck finds a run of consecutive slides using one pattern. The message names the pattern, the run length, and the slide index range.",
		RemediationSteps: []string{
			"Swap one slide in the run to a different pattern; call recommend_visual for the slide's intent to rank alternatives.",
			"An emphasis slide (stat-hero, pull-quote) in the middle of a run breaks it effectively.",
		},
		RelatedCodes: []string{"density_monotony"},
	},

	{
		Code:        "density_monotony",
		Summary:     "Every slide carries a similar content density, so the deck has no visual pacing.",
		Severity:    describeSeverityReview,
		WhenEmitted: "score_deck's density coefficient of variation across slides is low — content-heavy and content-light slides are not mixed.",
		RemediationSteps: []string{
			"Alternate dense slides with light ones: follow a table or dense grid with a stat-hero, pull-quote, or section divider.",
			"Call analyze_deck_rhythm for the per-slide density figures behind this score.",
		},
		RelatedCodes: []string{"pattern_run"},
	},

	{
		Code:        "accent_dominance",
		Summary:     "One accent color is used on nearly every accented slide, so accent carries no signal.",
		Severity:    describeSeverityReview,
		WhenEmitted: "score_deck finds a single accent dominating the share of accented slides. The message names the accent and its share.",
		RemediationSteps: []string{
			"On a chaptered deck set the deck-level \"accent_strategy\" to \"section-keyed\"; inside grid slides vary cells with overrides.cell_accent_mode.",
			"Use \"rotate\" only when the template's safe-accent set is large: it cycles through the accents light text reads on, and validation reports the excluded ones once (ROTATED_ACCENT_UNREADABLE).",
			"Or set per-slide accents deliberately, reserving one accent for emphasis.",
		},
		RelatedCodes: []string{patterns.ErrCodeAccentOverload},
	},

	// ---- Input family — request / JSON-payload problems ----

	{
		Code:        CodeMissingParameter,
		Summary:     "A required tool or CLI argument was not supplied.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Argument validation finds a required parameter absent or empty.",
		RemediationSteps: []string{
			"Supply the parameter named in evidence.path.",
			"Replay the call in next_tool_call with the missing field filled in; example_value shows a valid value.",
		},
		ExampleBefore: `repair_slide({"slide": {...}})  // "fixes" omitted`,
		ExampleAfter:  `repair_slide({"slide": {...}, "fixes": [{"kind": "reduce_text"}]})`,
		RelatedCodes:  []string{CodeInvalidParameter},
	},
	{
		Code:        CodeInvalidParameter,
		Summary:     "A supplied argument has the wrong type or an illegal value.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Argument validation finds a parameter present but malformed (wrong JSON type or out-of-range value).",
		RemediationSteps: []string{
			"Correct the value at evidence.path to match evidence.expected_type.",
			"Consult get_input_schema for the parameter's accepted shape.",
		},
		RelatedCodes: []string{CodeMissingParameter, CodeInvalidJSON, CodeUnknownEnum},
	},
	{
		Code:        CodeUnknownParameter,
		Summary:     "A tool call supplied an argument the tool does not accept.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Every MCP tool call is checked against the tool's input schema before the handler runs; an argument name the schema does not declare is rejected instead of being silently ignored (e.g. plan_deck slide_count, whose real name is slide_budget).",
		RemediationSteps: []string{
			"Rename the argument at evidence.path to fix.params.did_you_mean (also named in the message), or remove it.",
			"The message lists every accepted argument; tools/list carries the full input schema.",
		},
		ExampleBefore: `plan_deck({"brief": "...", "slide_count": 8})`,
		ExampleAfter:  `plan_deck({"brief": "...", "slide_budget": 8})`,
		RelatedCodes:  []string{CodeInvalidParameter, CodeMissingParameter},
	},
	{
		Code:        CodeInvalidGrid,
		Summary:     "A shape_grid is structurally invalid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Dry-run / preflight finds a shape_grid whose rows, columns, or cell spans do not form a valid grid.",
		RemediationSteps: []string{
			"Fix the grid's rows/cols and cell row_span/col_span so cells tile the grid without gaps or overlaps.",
			"Start from a known-good skeleton via expand_pattern, then edit values.",
		},
		RelatedCodes: []string{CodePatternError, patterns.ErrCodeInvalidShape},
	},
	{
		Code:        CodeInvalidJSON,
		Summary:     "The JSON payload could not be parsed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The deck JSON or request body is not syntactically valid JSON.",
		RemediationSteps: []string{
			"Fix the syntax error at the reported offset (unbalanced braces, trailing commas, unquoted keys).",
			"Validate the document with a JSON linter before resubmitting.",
		},
		RelatedCodes: []string{CodeInvalidKey, CodeInvalidParameter},
	},
	{
		Code:        CodeInvalidKey,
		Summary:     "An object contains a key the schema does not allow.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Strict key checking finds an unknown or misspelled field on a slide, content item, or value object.",
		RemediationSteps: []string{
			"Remove or rename the offending key at evidence.path.",
			"Check get_input_schema for the allowed field names at that level.",
		},
		RelatedCodes: []string{CodeInvalidParameter, patterns.ErrCodeUnknownKey},
	},
	{
		Code:        CodeInvalidSlide,
		Summary:     "A slide object is structurally invalid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A slide cannot be interpreted — e.g. it has no resolvable layout_id/slide_type or malformed content.",
		RemediationSteps: []string{
			"Give the slide a valid layout_id or slide_type and well-formed content[].",
			"Compare the slide against get_input_schema.",
		},
		RelatedCodes: []string{CodeInvalidSlideIndex, CodeValidationFailed},
	},
	{
		Code:        CodeInvalidSlideIndex,
		Summary:     "A slide index argument is out of range.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A tool references a slide index that does not exist in the deck.",
		RemediationSteps: []string{
			"Use a 0-based index inside [0, slide_count).",
			"Read the deck length first if you are unsure how many slides exist.",
		},
		RelatedCodes: []string{CodeInvalidPath, CodeInvalidSlide},
	},
	{
		Code:        CodeInvalidPath,
		Summary:     "A JSON path or file path argument is malformed or unresolvable.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A path argument cannot be parsed or does not resolve to a node/file.",
		RemediationSteps: []string{
			"Supply a valid path; for files prefer an absolute path.",
			"For JSON pointers, confirm each segment exists in the document.",
		},
		RelatedCodes: []string{CodeFileNotFound, CodeInvalidSlideIndex},
	},
	{
		Code:        CodeAmbiguousInput,
		Summary:     "The request could be interpreted more than one way.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Two mutually exclusive inputs were supplied (e.g. both inline JSON and a file path for the same argument).",
		RemediationSteps: []string{
			"Supply exactly one of the conflicting inputs.",
			"Check the message for which inputs collided.",
		},
		RelatedCodes: []string{CodeInvalidParameter},
	},
	{
		Code:        CodeUnsupported,
		Summary:     "The requested operation or option is not supported.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A tool receives an operation or feature it does not implement (e.g. an unknown deck-patch op kind).",
		RemediationSteps: []string{
			"Use one of the supported values listed in fix.params.allowed.",
			"Check get_capabilities for the supported operation set.",
		},
		RelatedCodes: []string{CodeInvalidParameter, CodeUnknownEnum},
	},
	{
		Code:        CodeIdempotencyConflict,
		Summary:     "An idempotency_key was reused for a request whose content changed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "generate_presentation, auto_repair, or make_deck receives an idempotency_key that already cached a successful response, but the new request's normalized fingerprint differs from the original. Replaying would return a deck for the wrong content, so the server refuses.",
		RemediationSteps: []string{
			"Use a fresh idempotency_key when the deck/outline or any other argument changes — the key is a retry token, not a request id.",
			"To replay the original result, restore the exact input that produced it (evidence.original_fingerprint identifies it).",
		},
		ExampleBefore: `generate_presentation({"presentation": {/* edited */}, "idempotency_key": "turn-7"})  // key already used for different content`,
		ExampleAfter:  `generate_presentation({"presentation": {/* edited */}, "idempotency_key": "turn-8"})  // new key for new content`,
		RelatedCodes:  []string{CodeInvalidParameter},
	},

	// ---- Template family — template lookup / parsing failures ----

	{
		Code:        CodeTemplateNotFound,
		Summary:     "The named template could not be found in the templates directory.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Template resolution cannot find a .pptx matching the requested template name.",
		RemediationSteps: []string{
			"Call list_templates and pick a listed name.",
			"Confirm --templates-dir points at the directory holding the .pptx files.",
		},
		RelatedCodes: []string{CodeTemplatesDir, CodeTemplateError},
	},
	{
		Code:        CodeTemplateError,
		Summary:     "The template could not be parsed or is structurally invalid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Template parsing fails — corrupt archive, missing theme, or unreadable slide layouts.",
		RemediationSteps: []string{
			"Run validate-template to see the structural problem.",
			"Re-export the template, or fall back to a bundled template.",
		},
		RelatedCodes: []string{CodeTemplateNotFound, CodeTemplateMetadataParse},
	},
	{
		Code:        CodeTemplateCheckWarning,
		Summary:     "A template-check WARN: the template works, but a convention or quality check did not pass.",
		Severity:    describeSeverityReview,
		WhenEmitted: "validate-template folds each template-check WARN into its findings (message prefixed template-check WARN:); a FAIL stays TEMPLATE_ERROR.",
		RemediationSteps: []string{
			"Read the check named in details.check and fix the template if the behaviour it describes matters.",
			"Silence an accepted warning with validate-template --allow; --strict fails on any warning left.",
		},
		RelatedCodes: []string{CodeTemplateError},
	},
	{
		Code:        CodeTemplatesDir,
		Summary:     "The templates directory is missing or unreadable.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The configured templates directory does not exist or cannot be listed.",
		RemediationSteps: []string{
			"Pass a valid --templates-dir (MCP: templates_dir).",
			"Confirm the directory exists and contains .pptx files.",
		},
		RelatedCodes: []string{CodeTemplateNotFound},
	},
	{
		Code:        CodeTemplatesDirMissing,
		Summary:     "A templates directory named by the operator's configuration does not exist.",
		Severity:    describeSeverityReview,
		WhenEmitted: "`json2pptx config show` finds a templates directory set by a flag, an environment variable or the config file that is not on disk; templates in it are not offered. A directory chosen by the OS layout is not reported.",
		RemediationSteps: []string{
			"Create the directory, or correct the --templates-dir flag, the environment variable or the config-file entry that names it.",
			"Run `json2pptx config show` again to confirm the warning is gone.",
		},
		RelatedCodes: []string{CodeTemplatesDir, CodeDefaultTemplateMissing},
	},
	{
		Code:        CodeDefaultTemplateMissing,
		Summary:     "The configured default template resolves in no templates directory.",
		Severity:    describeSeverityReview,
		WhenEmitted: "`json2pptx config show` finds a default_template that matches no template in any configured templates directory or the bundled set.",
		RemediationSteps: []string{
			"Name a template that list_templates offers, or add the missing .pptx to a templates directory.",
			"Run `json2pptx config show` again to confirm the warning is gone.",
		},
		RelatedCodes: []string{CodeTemplateNotFound, CodeTemplatesDirMissing},
	},

	// ---- Resource family — file and asset lookup failures ----

	{
		Code:        CodeFileNotFound,
		Summary:     "A referenced file does not exist.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A file path argument (deck JSON or an asset) cannot be opened.",
		RemediationSteps: []string{
			"Check the path; prefer an absolute path.",
			"Confirm the file exists and is readable by the process.",
		},
		RelatedCodes: []string{CodeInvalidPath, CodeReadFailed},
	},
	{
		Code:        CodeStyleNotFound,
		Summary:     "A referenced named style is not defined.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A table/cell style_id or named style cannot be resolved against the template.",
		RemediationSteps: []string{
			"List the template's styles via list_templates and pick one.",
			"Or drop the style reference to fall back to the template default.",
		},
		RelatedCodes: []string{CodeUnknownTableStyleID},
	},
	{
		Code:        CodeUnknownTableStyleID,
		Summary:     "A table references a style_id the template does not define.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Table generation cannot find the requested style_id in the template's table_styles registry.",
		RemediationSteps: []string{
			"Pick a style_id from list_templates → table_styles.",
			"Or omit style_id to use the template default.",
		},
		RelatedCodes: []string{CodeStyleNotFound, patterns.ErrCodeUnknownTableStyleID},
	},
	{
		Code:        CodeUnknownThemeColor,
		Summary:     "A semantic color name is not part of the template theme.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Color resolution receives a scheme name outside the accent1..accent6 / lt1 / dk1 / lt2 / dk2 set.",
		RemediationSteps: []string{
			"Use a valid scheme name; run resolve-theme to inspect the template's palette.",
			"Avoid raw hex unless the template's brand allowlist permits it.",
		},
		RelatedCodes: []string{CodeUnknownEnum, patterns.ErrCodeHexFillNonBrand},
	},
	{
		Code:        CodeUnknownPattern,
		Summary:     "A pattern name is not registered.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Pattern expansion receives a name not present in the pattern registry.",
		RemediationSteps: []string{
			"Call list_patterns and pick a registered name.",
			"Use recommend_pattern to find a pattern that fits the content.",
		},
		RelatedCodes: []string{CodePatternError},
	},
	{
		Code:        CodeIconPath,
		Summary:     "An icon path argument is invalid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon path cannot be used (a general path failure not covered by a more specific ICON_PATH_* code).",
		RemediationSteps: []string{
			"Supply a valid icon path, or use a bundled icon name instead.",
			"List bundled icons via the icons command.",
		},
		RelatedCodes: []string{CodeIconNotFound, CodeIconPathExtInvalid},
	},
	{
		Code:        CodeIconNotFound,
		Summary:     "The requested icon could not be found.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon name or path does not resolve to a bundled icon or a readable file.",
		RemediationSteps: []string{
			"List icons and use a known name; check evidence.suggestions for near matches.",
			"For a file icon, confirm the path exists.",
		},
		RelatedCodes: []string{CodeIconAmbiguous, CodeIconBundledNameUnknown},
	},
	{
		Code:        CodeIconPathExtInvalid,
		Summary:     "An icon path has an unsupported file extension.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon path's extension is not one of the allowed image/SVG types.",
		RemediationSteps: []string{
			"Use a .svg or .png asset.",
			"Convert the source asset to a supported format.",
		},
		RelatedCodes: []string{CodeIconPath},
	},
	{
		Code:        CodeIconPathTraversal,
		Summary:     "An icon path attempts directory traversal outside the allowed root.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon path contains \"..\" segments that escape the asset root.",
		RemediationSteps: []string{
			"Place the asset under the allowed asset root.",
			"Reference it with a relative path that does not contain \"..\".",
		},
		RelatedCodes: []string{CodeIconPathSymlinkEscape, CodeIconPath},
	},
	{
		Code:        CodeIconPathSymlinkEscape,
		Summary:     "An icon path resolves through a symlink that escapes the allowed root.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Symlink resolution of an icon path lands outside the asset root.",
		RemediationSteps: []string{
			"Store the asset directly under the asset root rather than behind a symlink.",
			"Reference the real file location.",
		},
		RelatedCodes: []string{CodeIconPathTraversal, CodeIconPath},
	},
	{
		Code:        CodeIconAmbiguous,
		Summary:     "An icon name matches more than one bundled icon.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon name resolves to multiple bundled icons across icon sets.",
		RemediationSteps: []string{
			"Use the fully-qualified icon name from fix.params / evidence.suggestions.",
			"Disambiguate by prefixing the icon set.",
		},
		RelatedCodes: []string{CodeIconNotFound},
	},
	{
		Code:        CodeIconMissing,
		Summary:     "An icon reference is empty.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon entry supplies none of name, path, or svg_data.",
		RemediationSteps: []string{
			"Supply exactly one of name, path, or svg_data on the icon entry.",
		},
		RelatedCodes: []string{CodeIconNotFound},
	},
	{
		Code:        CodeIconList,
		Summary:     "Listing the available icons failed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The bundled icon catalog cannot be enumerated.",
		RemediationSteps: []string{
			"Retry the request.",
			"If it persists, report the failure with the input_sha256.",
		},
		RelatedCodes: []string{CodeIconNotFound},
	},
	{
		Code:        CodeIconBundledNameUnknown,
		Summary:     "A bundled icon name is not in the catalog.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon name does not match any bundled icon.",
		RemediationSteps: []string{
			"List icons and pick a known name.",
			"Check evidence.suggestions for the closest valid names.",
		},
		RelatedCodes: []string{CodeIconNotFound, CodeIconAmbiguous},
	},
	{
		Code:        CodeIconFillIgnoredInline,
		Summary:     "An icon `fill` was ignored because inline `svg_data` is set.",
		Severity:    describeSeverityReview,
		WhenEmitted: "An icon supplies both inline svg_data and a fill color; the engine cannot recolor pre-rendered SVG markup, so fill is dropped.",
		RemediationSteps: []string{
			"Pre-color the inline svg_data markup directly.",
			"Or remove svg_data and use name/path with fill instead.",
		},
		ExampleBefore: `{"icon": {"svg_data": "<svg>...</svg>", "fill": "accent1"}}`,
		ExampleAfter:  `{"icon": {"name": "rocket", "fill": "accent1"}}`,
	},
	{
		Code:        CodeImagePath,
		Summary:     "An image path is invalid or unresolvable.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An image_value path cannot be opened or is an unsupported format.",
		RemediationSteps: []string{
			"Check the path and use a supported image format (PNG/JPG).",
			"Confirm the file is readable by the process.",
		},
		RelatedCodes: []string{CodeFileNotFound, CodeBackgroundImagePath},
	},
	{
		Code:        CodeBackgroundImagePath,
		Summary:     "A slide background image path is invalid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A slide's background image path cannot be opened or is an unsupported format.",
		RemediationSteps: []string{
			"Check the background image path and format.",
			"Confirm the file is readable.",
		},
		RelatedCodes: []string{CodeImagePath},
	},
	{
		Code:        CodeAssetPathEnvUnset,
		Summary:     "An asset path requires an environment variable that is not set.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An asset is referenced via an env-rooted path but the named environment variable is unset.",
		RemediationSteps: []string{
			"Set the environment variable named in the message.",
			"Or reference the asset with a direct path instead of an env-rooted one.",
		},
		RelatedCodes: []string{CodeImagePath, CodeIconPath},
	},
	{
		Code:        CodeAssetTooLarge,
		Summary:     "An asset exceeds the maximum allowed size.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An icon or image asset's byte size exceeds the configured cap (see get_capabilities for the limit).",
		RemediationSteps: []string{
			"Recompress or downscale the asset to fit under the limit.",
			"Use a vector (SVG) icon instead of a large raster image.",
		},
		RelatedCodes: []string{CodeImagePath},
	},
	{
		Code:        CodeURLFetchFailed,
		Summary:     "A remote asset URL could not be fetched.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An http(s) asset fetch fails — network error, non-200 status, or timeout.",
		RemediationSteps: []string{
			"Check the URL and network reachability.",
			"Download the asset and reference it by local path instead.",
		},
		RelatedCodes: []string{CodeURLResolverInit},
	},
	{
		Code:        CodeURLResolverInit,
		Summary:     "The URL asset resolver failed to initialize.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The remote-asset resolver cannot start (e.g. cache directory or configuration problem).",
		RemediationSteps: []string{
			"Check the resolver's cache directory and permissions.",
			"Retry; reference assets locally if remote fetch is unavailable.",
		},
		RelatedCodes: []string{CodeURLFetchFailed},
	},
	{
		Code:        CodeSVGInvalidRoot,
		Summary:     "Inline SVG data has an invalid root element.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "svg_data does not begin with a valid <svg> root element.",
		RemediationSteps: []string{
			"Ensure the markup is a well-formed SVG document with an <svg> root.",
		},
		RelatedCodes: []string{CodeSVGParseError, CodeSVGUnsafeXML},
	},
	{
		Code:        CodeSVGUnsafeXML,
		Summary:     "Inline SVG contains unsafe XML (DTD, entities, or external references).",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The SVG safety scan finds disallowed XML constructs that could trigger entity expansion or external fetches.",
		RemediationSteps: []string{
			"Remove DOCTYPE/entity declarations and external references from the SVG.",
			"Sanitize the SVG with a trusted tool before embedding.",
		},
		RelatedCodes: []string{CodeSVGParseError, CodeSVGInvalidRoot},
	},
	{
		Code:        CodeSVGParseError,
		Summary:     "Inline SVG data could not be parsed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "SVG XML parsing fails on the supplied svg_data.",
		RemediationSteps: []string{
			"Fix the SVG markup; validate it with an SVG tool.",
		},
		RelatedCodes: []string{CodeSVGInvalidRoot, CodeSVGUnsafeXML},
	},

	// ---- Render family — generation and rendering failures ----

	{
		Code:        CodeGenerationFailed,
		Summary:     "Deck generation failed before output was written.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The generation pipeline returns an error prior to producing the .pptx.",
		RemediationSteps: []string{
			"Read the message for the failing stage.",
			"Run validate / preflight on the deck to isolate the cause, then retry.",
		},
		RelatedCodes: []string{CodeRenderFailed, CodeValidationFailed},
	},
	{
		Code:        CodeReadFailed,
		Summary:     "The input deck or a referenced file could not be read.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Reading the deck JSON or a referenced file fails (I/O error or permissions).",
		RemediationSteps: []string{
			"Check the path and file permissions.",
			"Confirm the deck JSON is present and well-formed.",
		},
		RelatedCodes: []string{CodeFileNotFound, CodeInvalidJSON},
	},
	{
		Code:        CodeRenderFailed,
		Summary:     "Rendering the deck to PPTX or images failed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A render step (OOXML assembly or image conversion) returns an error.",
		RemediationSteps: []string{
			"Read the message for the failing render stage.",
			"For image output, confirm LibreOffice and ImageMagick are available.",
			"If the message says LibreOffice produced no PDF, the deck is not the problem: close any open LibreOffice window and retry the call.",
		},
		RelatedCodes: []string{CodeGenerationFailed, CodeLibreOfficeUnavailable},
	},
	{
		Code:        CodeCancelled,
		Summary:     "The caller cancelled an in-progress render.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The MCP request context is cancelled while preparing or returning slide images.",
		RemediationSteps: []string{
			"Retry the render if slide images are still needed.",
		},
		RelatedCodes: []string{CodeRenderFailed},
	},
	{
		Code:        CodeLibreOfficeUnavailable,
		Summary:     "LibreOffice is required for this operation but is not available.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A PPTX→image step needs LibreOffice and it is not installed or not on PATH.",
		RemediationSteps: []string{
			"Install LibreOffice and ensure the soffice binary is on PATH.",
			"Skip image conversion if only the .pptx is needed.",
		},
		RelatedCodes: []string{CodeImageMagickUnavailable, CodeRenderFailed},
	},
	{
		Code:        CodeImageMagickUnavailable,
		Summary:     "ImageMagick is required for this operation but is not available.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An image conversion step needs ImageMagick and it is not installed or not on PATH.",
		RemediationSteps: []string{
			"Install ImageMagick and ensure convert/magick is on PATH.",
			"Skip image conversion if only the .pptx is needed.",
		},
		RelatedCodes: []string{CodeLibreOfficeUnavailable, CodeRenderFailed},
	},
	{
		Code:        CodeLibreOfficeTimeout,
		Summary:     "LibreOffice exceeded its render deadline and was killed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A PPTX→PDF conversion subprocess ran past its bounded deadline; its process group was terminated so it could not hold the render lock indefinitely.",
		RemediationSteps: []string{
			"Retry the render (pass force=true) — a single wedged conversion is often transient.",
			"If it recurs, the LibreOffice environment is likely stuck: restart it, or skip image rendering and ship the .pptx without thumbnails.",
		},
		RelatedCodes: []string{CodeImageMagickTimeout, CodeLibreOfficeUnavailable, CodeRenderFailed},
	},
	{
		Code:        CodeImageMagickTimeout,
		Summary:     "ImageMagick exceeded its render deadline and was killed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A PDF→PNG conversion subprocess ran past its bounded deadline and its process group was terminated.",
		RemediationSteps: []string{
			"Retry the render (pass force=true).",
			"If it recurs, lower the render density or skip image rendering and ship the .pptx without thumbnails.",
		},
		RelatedCodes: []string{CodeLibreOfficeTimeout, CodeImageMagickUnavailable, CodeRenderFailed},
	},
	{
		Code:        CodeOutputDir,
		Summary:     "The output directory is missing or not writable.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "The engine cannot create or write to the requested output directory.",
		RemediationSteps: []string{
			"Pass a writable --output directory.",
			"Check directory permissions and available disk space.",
		},
		RelatedCodes: []string{CodeRenderFailed},
	},
	{
		Code:        CodePatternError,
		Summary:     "A pattern failed to expand.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Pattern expansion returns an error from bad values or an internal failure.",
		RemediationSteps: []string{
			"Validate the pattern values with validate_pattern.",
			"Inspect the contract via show_pattern and correct the values.",
		},
		RelatedCodes: []string{CodeUnknownPattern, CodeInvalidGrid},
	},
	{
		Code:        CodeStrictFit,
		Summary:     "Strict-fit mode refused the deck because content overflows.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "generate runs with strict_fit enabled and a fit finding carries a refuse-level action.",
		RemediationSteps: []string{
			"Fix the underlying fit finding (split or shorten the offending content).",
			"Or lower strict-fit to warn to allow the engine's shrink/truncate fallback.",
		},
		RelatedCodes: []string{patterns.ErrCodeFitOverflow, patterns.ErrCodePlaceholderOverflow, patterns.ErrCodeDensityExceeded},
	},
	{
		Code:        CodeValidationFailed,
		Summary:     "Input validation failed with at least one error-severity finding.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "validate_input (or the validate gate before generation) reports an error-severity problem.",
		RemediationSteps: []string{
			"Read each finding in the envelope and fix it.",
			"Re-run validate until ok is true, then generate.",
		},
		RelatedCodes: []string{CodeGenerationFailed, CodeInvalidSlide},
	},
	{
		Code:        CodeOutputValidationError,
		Summary:     "The generated PPTX failed structural output validation.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Post-generation validate-output finds the produced .pptx structurally invalid.",
		RemediationSteps: []string{
			"Report the failure with the offending deck for diagnosis.",
			"Re-run with a simpler deck to isolate the slide that triggers it.",
		},
		RelatedCodes: []string{CodeRenderFailed},
	},
	{
		Code:        CodeOverlayFailed,
		Summary:     "Rendering an annotated overlay failed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A preview/examine overlay (the annotated SVG/PNG) could not be produced.",
		RemediationSteps: []string{
			"Retry; the underlying report is still produced without the overlay.",
			"Check that the overlay inputs (layout geometry) resolved.",
		},
		RelatedCodes: []string{CodeRenderFailed},
	},

	// ---- Settings family — template settings operations ----

	{
		Code:        CodeSettingsError,
		Summary:     "A template-settings operation failed.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Reading or writing template settings returns an error.",
		RemediationSteps: []string{
			"Check the settings store path and permissions.",
			"Retry the operation.",
		},
		RelatedCodes: []string{CodeSettingsWriteDisabled},
	},
	{
		Code:        CodeSettingsWriteDisabled,
		Summary:     "Writing template settings is disabled.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A write to template settings is attempted while settings writes are disabled by configuration.",
		RemediationSteps: []string{
			"Enable settings writes in the server configuration.",
			"Run in an environment that permits settings writes.",
		},
		RelatedCodes: []string{CodeSettingsError},
	},

	// ---- Inspect family — visual QA failures ----

	{
		Code:        CodeInvalidImage,
		Summary:     "An image supplied for inspection is invalid.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "inspect_slide_images receives an unreadable or malformed image.",
		RemediationSteps: []string{
			"Supply a valid PNG/JPG image.",
			"Re-render the slide to images before inspecting.",
		},
		RelatedCodes: []string{CodeInspectDisabled},
	},
	{
		Code:        CodeInspectDisabled,
		Summary:     "Visual inspection is disabled.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "inspect is invoked while the visual-QA backend is disabled or unconfigured.",
		RemediationSteps: []string{
			"Enable and configure the inspect backend.",
			"Skip inspection if the visual-QA agent is unavailable.",
		},
		RelatedCodes: []string{CodeInvalidImage},
	},
	{
		Code:        CodeVisionTimeout,
		Summary:     "A vision inspection API call exceeded its deadline.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A Claude vision request during inspect_slide_images (or the visual_qa loop) ran past its per-request or total inspection deadline.",
		RemediationSteps: []string{
			"Retry the inspection — a single stalled API call is usually transient.",
			"If it recurs, reduce parallelism or fall back to the heuristic inspector (unset ANTHROPIC_API_KEY) to degrade gracefully.",
		},
		RelatedCodes: []string{CodeInspectDisabled, CodeInvalidImage},
	},
	{
		Code:        CodeVisionInspectionFailed,
		Summary:     "A slide's vision inspection failed, so it produced no findings.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "A Claude vision call during inspect_slide_images (or the visual_qa loop) returned an API error, a transport/decode failure, or malformed output for that slide. The slide was NOT inspected — zero findings here means the inspection failed, not that the slide is clean.",
		RemediationSteps: []string{
			"Treat the inspection as inconclusive for the affected slide(s) named in inspection_status / failed_slide_count — do not ship on the basis of zero findings.",
			"Retry the inspection; if it recurs, fall back to the heuristic inspector (unset ANTHROPIC_API_KEY) to degrade gracefully.",
		},
		RelatedCodes: []string{CodeVisionTimeout, CodeHeuristicInspectionFailed, CodeInspectDisabled},
	},
	{
		Code:        CodeHeuristicInspectionFailed,
		Summary:     "A slide's heuristic inspection could not run (e.g. the image failed to decode).",
		Severity:    describeSeverityReview,
		WhenEmitted: "The pure-Go heuristic inspector (used when ANTHROPIC_API_KEY is unset) could not decode a slide image, so it produced no findings for that slide. The result is degraded — absence of findings does not mean the slide is clean.",
		RemediationSteps: []string{
			"Re-render the slide to a valid PNG/JPG and re-inspect.",
			"For a full vision-backed inspection, set ANTHROPIC_API_KEY.",
		},
		RelatedCodes: []string{CodeVisionInspectionFailed, CodeInvalidImage},
	},

	// ---- Semantic family — compact semantic deck-spec validation gates ----

	{
		Code:        CodeSemanticRequired,
		Summary:     "A required field is missing from the semantic deck spec.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "semantic validation finds a required field absent — e.g. meta.title, a slide's kind-specific required payload, or a chart_insight series.",
		RemediationSteps: []string{
			"Add the field named in missing_path to the semantic spec (path is the object it belongs in).",
			"Consult the semantic schema (json2pptx semantic schema) for the required fields of each slide kind.",
		},
		ExampleBefore: `{"meta": {}, "slides": [...]}`,
		ExampleAfter:  `{"meta": {"title": "Q2 Board Update"}, "slides": [...]}`,
		RelatedCodes:  []string{CodeSemanticUnknownKind, CodeSemanticUnknownField},
	},
	{
		Code:        CodeSemanticUnknownKind,
		Summary:     "A slide declares a kind that is not in the semantic vocabulary.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "semantic validation finds a slide whose kind is missing or not one of the registered slide kinds.",
		RemediationSteps: []string{
			"Set the slide's kind at path to remediation.primary.params.did_you_mean when it is given; hosted_type says the name was a chart or diagram type and that kind hosts it. Otherwise choose from evidence.available.",
			"List the registered kinds via json2pptx semantic schema.",
		},
		ExampleBefore: `{"kind": "bogus_kind", "title": "Oops"}`,
		ExampleAfter:  `{"kind": "title", "title": "Hello"}`,
		RelatedCodes:  []string{CodeSemanticRequired, CodeSemanticUnknownArchetype},
	},
	{
		Code:        CodeSemanticUnknownField,
		Summary:     "A field in the semantic deck spec is not recognized (top-level, meta, slide payload, list entry, or chart object).",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "semantic parsing finds a top-level key other than meta or slides (most often a stale spec using deck instead of meta), or validation finds a slide payload key, list-entry key (e.g. slides[i].kpis[j].valeu), or chart key that the kind's compiler never reads. This is a blocking error at every strictness level because the content would otherwise be dropped silently. The path names the dropped key; fix.params.did_you_mean names the likely intended key.",
		RemediationSteps: []string{
			"Rename the unknown field to the suggested key (fix.params.did_you_mean, e.g. deck -> meta, takeawy -> takeaway), or remove it.",
			"A semantic deck spec has exactly two top-level fields: meta and slides; each slide kind accepts exactly the fields in list_slide_kinds item_schema (see json2pptx semantic schema).",
		},
		ExampleBefore: `{"deck": {"title": "Q2 Review"}, "slides": [...]}`,
		ExampleAfter:  `{"meta": {"title": "Q2 Review"}, "slides": [...]}`,
		RelatedCodes:  []string{CodeSemanticRequired, CodeSemanticUnknownKind},
	},
	{
		Code:        CodeSemanticUnknownArchetype,
		Summary:     "meta.archetype is not one of the registered deck archetypes.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "semantic validation finds meta.archetype set to a value outside the registered archetype vocabulary.",
		RemediationSteps: []string{
			"Set meta.archetype to a registered archetype, or remove it.",
			"List the registered archetypes via json2pptx semantic schema.",
		},
		RelatedCodes: []string{CodeSemanticUnknownKind},
	},
	{
		Code:        CodeSemanticTakeawayPlacement,
		Summary:     "A slide's takeaway_placement or takeaway_anchor cannot be used as written.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "semantic validation finds a takeaway_placement that is not band, beside or annotation; annotation on a slide with no chart that takes one (only a chart_insight with a bar or line chart does); or a takeaway_anchor naming a category or series the chart does not have. fix.params.did_you_mean / allowed list what the slide accepts.",
		RemediationSteps: []string{
			"Set takeaway_placement to one of fix.params.allowed: beside (a callout next to the exhibit) or band (the line under it) on a slide without a chart.",
			"For takeaway_anchor, name one of the chart's categories (and, as {category, series}, one of its series), or drop it to point at the last category.",
		},
		ExampleBefore: `{"kind": "table", "title": "Unit costs fell in every region", "takeaway": "EMEA is now the cheapest region to serve.", "takeaway_placement": "annotation"}`,
		ExampleAfter:  `{"kind": "table", "title": "Unit costs fell in every region", "takeaway": "EMEA is now the cheapest region to serve.", "takeaway_placement": "beside"}`,
		RelatedCodes:  []string{CodeSemanticTakeawayPlacementFallback, CodeSemanticTakeawayRepetitive},
	},
	{
		Code:        CodeSemanticTakeawayPlacementFallback,
		Summary:     "An authored takeaway_placement would not fit, so the slide uses another placement.",
		Severity:    describeSeverityReview,
		WhenEmitted: "a slide asks for takeaway_placement beside or annotation and the conclusion would not fit there: the exhibit needs its full width (a wide table, a long bridge or roadmap), the takeaway is too long for a side callout or a chart callout, or the chart_insight panel already carries an insight callout. details.requested and details.used name the two placements, details.reason says why. Info only: the slide renders with the placement in details.used.",
		RemediationSteps: []string{
			"Shorten the takeaway (details.max_chars when given) or narrow the exhibit to keep the requested placement.",
			"Or set takeaway_placement to details.used to accept it and clear the note.",
		},
		RelatedCodes: []string{CodeSemanticTakeawayPlacement, CodeSemanticTakeawayRepetitive},
	},
	{
		Code:        CodeSemanticTakeawayRepetitive,
		Summary:     "The deck's takeaways read as one repeated device.",
		Severity:    describeSeverityReview,
		WhenEmitted: "once per deck, when more than half of its content slides carry a takeaway drawn as the bottom band (details.band_slides of details.content_slides), or when a takeaway repeats its slide's title nearly verbatim (details.restating lists those slides). The verdict of a comparison, option_matrix, pillars, matrix_2x2, risk_heatmap or framework slide is one per exhibit and is not counted. Info only. No kind requires a takeaway: the action title carries the point.",
		RemediationSteps: []string{
			"Apply details.patch (remove ops for /slides/N/takeaway) or fix.params.paths: it drops each takeaway that repeats its title, then enough band takeaways to leave at most half the content slides with one. Keep one only where the exhibit needs a \"so what\" the title does not state.",
			"Vary what is left: takeaway_placement beside puts the conclusion next to the exhibit, annotation draws it on a chart.",
		},
		RelatedCodes: []string{CodeSemanticTakeawayPlacement, CodeSemanticDuplicateCallout},
	},
	{
		Code:        CodeSemanticDensity,
		Summary:     "A slide's item count falls outside its recommended density range, but the slide keeps its visual.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds a count or shape outside the advisory range for the slide kind WITHOUT losing the planned visual — e.g. a table wider or taller than the renderer lays out, a row with fewer cells than the header, an unbalanced comparison that a card-grid still draws, or a dropped table-highlight badge. When the count or budget costs the slide its visual, SEMANTIC_PATTERN_DEGRADED is emitted instead. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Adjust the item count at path into the recommended range.",
			"Split overflowing content across multiple slides, or merge sparse slides.",
		},
		RelatedCodes: []string{CodeSemanticPatternDegraded, CodeSemanticRequired},
	},
	{
		Code:        CodeSemanticPatternDegraded,
		Summary:     "A slide's content will not fit the visual its kind promised, so it renders as bullets or a plain content slide instead.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds a count or a text budget the planned pattern cannot take, and the compiler will silently fall back — e.g. kpi_snapshot kpis not in 2–6 or a KPI value past the card's character budget, executive_summary points not in 3–5 or a lead over 90 characters, agenda sections not in 2–10, process steps, roadmap phases, architecture tiers, timeline milestones, a 2x2 short of four headed quadrants, a team-bios roster past its budgets, a comparison that no comparison pattern can hold, a table-highlight matrix outside 2–6 x 2–6 or carrying a score its scale cannot read, a chart_insight with no chart data or more insights than the split renders. The slide still renders, which is why the fallback used to go unnoticed. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Read fix.params: from is the pattern that was refused, to is what renders instead (content-bullets, content-slide, native-two-column, native-table), and reason is why (count_out_of_range, budget_exceeded, columns_unbalanced, scores_incomplete, score_unreadable, chart_data_missing).",
			"For count_out_of_range, bring the list at path into the pattern's range — drop, merge or split items.",
			"For budget_exceeded, shorten the over-budget text the message names rather than changing the count.",
			"Or accept the fallback: the content is never lost, only the visual.",
		},
		ExampleBefore: `{"kind": "kpi_snapshot", "kpis": [{"value": "1", "label": "a"}]}`,
		ExampleAfter:  `{"kind": "kpi_snapshot", "kpis": [{"value": "1", "label": "a"}, {"value": "2", "label": "b"}]}`,
		RelatedCodes:  []string{CodeSemanticDensity, CodeSemanticRequired},
	},
	{
		Code:        CodeSemanticWeakContent,
		Summary:     "A field still contains placeholder or filler text.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds placeholder markers (TBD, lorem ipsum, TODO, FIXME, placeholder) in a text field: a warning, promoted to an error under strict validation. Placeholder copy the product itself emitted — a plan draft's __FILL__, a recommend_visual recipe's \"Replace with the action title …\", alt text or sample source, a suggested patch's \"<…>\" hint — is a blocking error in any text field, meta included; evidence.placeholder names the marker and render_deck_spec leads deterministic_blocking_reasons with \"exemplar_content\".",
		RemediationSteps: []string{
			"Replace the placeholder text at path (every entry of paths, when given) with real content.",
		},
		ExampleBefore: `{"kind": "section", "title": "TBD"}`,
		ExampleAfter:  `{"kind": "section", "title": "Financial Review"}`,
		RelatedCodes:  []string{CodeSemanticRequired},
	},
	{
		Code:        CodeSemanticDuplicateCallout,
		Summary:     "The takeaway competes with this slide's own conclusion band.",
		Severity:    describeSeverityReview,
		WhenEmitted: "An executive_summary takeaway sits beside bottom_line (or recommendation), or a decision takeaway beside recommendation. A slide has one conclusion band: a repeated takeaway is shown once, and on the exec-summary / numbered-option visuals a distinct takeaway is moved to the speaker notes instead of rendering as a second stacked band. Also emitted across slides: a slide whose takeaway or title repeats the takeaway (or bottom_line) of the slide right before it; the path is the repeating field. Also emitted when a content slide's list (items, points or bullets) shares two or more lines, or at least 60% of its words, with the list of the slide right before it (a plain list that restates the executive summary); details.patch removes the later slide.",
		RemediationSteps: []string{
			"Drop the takeaway: the bottom line or recommendation is the slide's conclusion.",
			"Or merge what the takeaway adds into the bottom line / recommendation.",
		},
	},
	{
		Code:        CodeSemanticImageMissing,
		Summary:     "An image_case slide has no image, so a dashed placeholder box renders where the picture belongs.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "semantic validation finds an image_case with none of image / photo / screenshot (a path, URL, or {path|url, alt} object) regardless of image_label or placeholder labels. Draft rendering is allowed under warn/off, but DeckSpec delivery surfaces report a blocking error; strict validation refuses it.",
		RemediationSteps: []string{
			"Set image (or photo / screenshot) to the picture's path or URL.",
			"Or change to a text-only slide kind. image_label only describes a draft placeholder and does not clear the blocker.",
		},
		ExampleBefore: `{"kind": "image_case", "heading": "Two clearers migrated in one weekend", "body": "..."}`,
		ExampleAfter:  `{"kind": "image_case", "heading": "Two clearers migrated in one weekend", "body": "...", "image": "images/cutover-room.jpg"}`,
		RelatedCodes:  []string{CodeSemanticWeakContent},
	},
	{
		Code:        CodeSemanticLayoutRoute,
		Summary:     "Says whether a slide of a layout-bindable kind rendered on a template layout or on its pattern.",
		Severity:    describeSeverityReview,
		WhenEmitted: "the template's layout_hints bind a layout to the slide's kind (team, stat, quote, kpi_snapshot, image_case, big_statement, photo_grid, title, closing, chart_insight, table, comparison, executive_summary). raised only when the slide stays on its pattern (details.route \"pattern\"; details.reason says why): info, or a warning when one field short (details.drop_fields: the fields to drop). A slide a bound layout takes, with its fields folded into the slots it has, loses nothing and raises nothing. A process slide gets one only when its steps fall back to bullets (details.shape \"bullets\"); a slide that draws arrow steps, numbered rows, a flow diagram or a swimlane raises nothing, since the author cannot act on a note that it drew as expected. Templates that bind no kind emit it for process only.",
		RemediationSteps: []string{
			"To use the layout, bring the slide within it: its member / kpi / item count, a field it has a slot for, text within the slot's max_chars.",
			"To keep the pattern on a slide a layout would take, set the slide's pattern or layout override. A pattern-drawn slide that names a template layout with a title sits on it whatever the size of its content zone (the pattern fills the zone, unfilled body placeholders are not emitted; a zone under 55% x 30% of the slide is a warning that gives its measured size, and text that cannot reach the readable floor there is refused by measurement); a layout with a picture, chart or table placeholder is refused with a warning naming layouts that fit (details.fits). A layout the author named (`layout` or meta.layout_map) is never refused over its title: the title wraps or shrinks, and an info at `/slides/N/title` says it does not fit the layout's title frame.",
		},
		RelatedCodes: []string{CodeSemanticPatternDegraded},
	},
	{
		Code:        CodeSemanticExhibitAvailable,
		Summary:     "A table or list has the structure of a kind that draws it; fix.params.value is that slide.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds a table or list with a clear structural signature: R/A/C/I cells by role (raci), likelihood and impact columns (risk_heatmap), a reports-to column (org), two named poles with positions (spectrum), or a question over sub-questions (issue_tree); a table of figures over periods (chart_insight, a line chart); a likelihood/impact table with long names or mitigation columns (names shortened, the other columns move to notes); pillars whose lines read role plus accountable, responsible, consulted or informed (raci); and a roadmap whose phases are one short sentence each (drawn as a light strip; fix.params.value adds `items` deliverables to earn the chevron-and-box design). Fires for the table and list signatures only when the replacement slide itself validates. Info only: never blocks, not promoted by strict validation.",
		RemediationSteps: []string{
			"To draw it, replace the slide at the path with fix.params.value (edit the labels and title first).",
			"To keep the table or list, ignore the finding.",
		},
		RelatedCodes: []string{CodeSemanticPatternDegraded},
	},
	{
		Code:        CodeSemanticReferenceLineAvailable,
		Summary:     "A chart_insight names a benchmark, target or budget figure in its text that its chart does not draw; fix.params.value is the reference line to add.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds a chart_insight whose insights, insight or takeaway name a figure within 28 characters of \"benchmark\", \"target\", \"budget\", \"goal\", \"threshold\", \"industry average\", \"peer average\", \"best-in-class\" or \"plan:\" / \"plan of\", the figure lies between a third of the chart's lowest value and three times its highest and is not one of its values, the chart is an upright bar or line chart, and chart.data.annotations holds no reference_line. At most two per deck. Info only: never blocks, never lowers the score or the gate, not promoted by strict validation.",
		RemediationSteps: []string{
			"To draw the line, set the chart's `data.annotations` (fix.params.path) to fix.params.value, a `reference_line` {value, label}; edit the label first if it reads badly.",
			"To keep the figure as text, ignore the finding.",
		},
		RelatedCodes: []string{CodeSemanticSplitAvailable},
	},
	{
		Code:        CodeSemanticSplitAvailable,
		Summary:     "A slide's content proves one message with two views; the compiler draws a table or KPI slide with a takeaway over 280 characters as a regions slide (details.applied), and offers the other cases as fix.params.value.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds (a) a chart, bridge, kpi_snapshot or stat slide followed by a plain_list or executive_summary slide that quotes two or more of its figures; (b) a kpi_snapshot of one to three KPIs under a takeaway of 90 characters or more; (c) a plain_list that quotes two or more figures; (d) a table of three rows or fewer under a takeaway of 90 characters or more. Cases (b) and (d) with a takeaway over 280 characters, a table of at most 4 columns and cells of at most 40 characters are applied by the compiler itself (details.applied true, details.opt_out: takeaway_placement band keeps the slide as written); the rest are offered. Offers fire only when the replacement slide itself validates, and at most three times per deck. Info only: never blocks, never lowers the score or the gate, not promoted by strict validation.",
		RemediationSteps: []string{
			"To draw the split, replace the slide at fix.params.path with fix.params.value (edit the stat label and the lines first); when fix.params.remove is set, delete that following slide, whose content the replacement carries.",
			"To keep the slides as they are, ignore the finding: a second conclusion belongs on its own slide.",
		},
		RelatedCodes: []string{CodeSemanticExhibitAvailable},
	},
	{
		Code:        CodeSemanticTitleCount,
		Summary:     "A count word in the title differs from the number of items in the list it names.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds a count word or numeral in a slide title (\"Three decisions\", \"5 risks\") followed by the name of one of the slide's own lists whose length differs. Skips \"top three\", \"three of\", ordinals like \"Phase 2\" and names matching no list. Info only: never blocks, not promoted by strict validation.",
		RemediationSteps: []string{
			"Change the count in the title to the number of items shown, or add or remove items so the slide matches the title.",
			"If the title counts a subset on purpose (\"the three that matter\"), ignore the finding.",
		},
		RelatedCodes: []string{CodeSemanticWeakContent},
	},
	{
		Code:        CodeSemanticClaimMismatch,
		Summary:     "A figure cited in a title, takeaway or insight disagrees with the exhibit data beside it, or with a labelled figure elsewhere in the deck.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation reads the figures with a unit (percent, points, multiples, money) from a slide's title, subtitle, takeaway, insight(s), bottom_line and recommendation, and finds one that (a) names a KPI tile, stat or table figure of the same slide, or a chart's own change (growth between two points, compound annual growth, multiple), and states a different number; or (b) names a labelled figure of another slide for the same period, or repeats another slide's claim with a different number. Rounding is tolerated (the less precise figure's last digit plus 2%). Years, bare counts and page numbers carry no unit and are never read; a figure that names nothing the deck shows is left alone. details.claim, details.evidence_path, details.evidence and details.evidence_value point at both sides; details.scope is slide or deck. Also read: executive_summary points and bullets as claims; bridge columns (values, running totals, total-to-total change) and option_matrix details as evidence; a highest, lowest, best or worst claim about categories of a chart with one labelled series, which must name the extreme categories of that series (best and worst only when the series name settles whether more is better; the basis is never guessed). details.unit is ranking for these. At most 8 per deck. Info only: never blocks, not promoted by strict validation.",
		RemediationSteps: []string{
			"Check the claim against details.evidence_path and correct whichever side is wrong: the number in the text, or the data.",
			"If the two figures measure different things (another basis or period), say so in the text or relabel the exhibit, then ignore the finding.",
		},
		RelatedCodes: []string{CodeSemanticTitleCount, CodeSemanticBridgeTotalMismatch},
	},
	{
		Code:        CodeSemanticFieldType,
		Summary:     "A payload field is present but has the wrong JSON type for its slide kind.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "Either a warning (the generic notice that the compiler drops a wrong-typed value) or an error (the kind's own check, e.g. \"bridge unit must be a string\", a sticker over 20 characters, a malformed column_widths); both can appear at one path and the error blocks. semantic validation finds a field whose value is not the type its kind's compiler reads — e.g. a numeric or boolean title, or points/steps/columns supplied as a scalar instead of an array. The compiler silently drops wrong-typed values, so the content would otherwise vanish without a finding. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Give the field at path the expected type: a string for title/subtitle/takeaway/insight/source/recommendation, an array for points/steps/phases/columns/options/insights/kpis.",
			"For list fields, wrap a single value in an array (e.g. \"points\": [\"one point\"] rather than \"points\": \"one point\").",
		},
		ExampleBefore: `{"kind": "executive_summary", "title": "Q3", "points": "single point"}`,
		ExampleAfter:  `{"kind": "executive_summary", "title": "Q3", "points": ["single point"]}`,
		RelatedCodes:  []string{CodeSemanticRequired, CodeSemanticDensity},
	},
	{
		Code:        CodeChartSeriesLengthMismatch,
		Summary:     "A chart series has a different number of values than the chart has categories.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "chart validation finds a series whose values array is shorter or longer than categories. The renderer plots the values it has and leaves the rest of the categories empty, so a truncated array — the most likely slip after editing a chart by hand — used to ship as a confidently wrong chart that every gate called clean.",
		RemediationSteps: []string{
			"Give every series exactly one value per category.",
			"Use zero only for a measured zero. For a missing observation, use a line chart gap or omit the category.",
		},
		ExampleBefore: `{"categories": ["Q1","Q2","Q3","Q4"], "series": [{"name": "Revenue", "values": [10]}]}`,
		ExampleAfter:  `{"categories": ["Q1","Q2","Q3","Q4"], "series": [{"name": "Revenue", "values": [10, 12, 15, 18]}]}`,
		RelatedCodes:  []string{CodeChartValueNotNumeric, CodeSemanticFieldType},
	},
	{
		Code:        CodeChartScopedPlanObservations,
		Summary:     "A quarter-specific plan series contains numeric observations in other quarters.",
		Severity:    describeSeverityReview,
		WhenEmitted: "A series named for a single quarter, such as Q4 Plan, includes numeric values, including zero, in other quarters. Strict validation promotes this review to an error.",
		RemediationSteps: []string{
			"For a single-quarter target, put the target with its period and units in a visible insight and remove the scoped series from the multi-quarter chart. Keep the remaining series as a native editable chart.",
			"For a plan or benchmark that genuinely applies across periods, use a label that describes that scope and retain the measured zeros.",
		},
	},
	{
		Code:        CodeChartValueNotNumeric,
		Summary:     "A chart value is not a number.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "chart validation finds a quoted figure (\"10\"), a null, or an object where a number belongs. The chart then renders as an empty plot with a format-error label.",
		RemediationSteps: []string{
			"Write the values unquoted: [10, 20, 30], not [\"10\", \"20\", \"30\"].",
			"Supply the measured value, omit the category, or use a line chart gap.",
		},
		ExampleBefore: `{"categories": ["A","B"], "series": [{"name": "Revenue", "values": ["1", "two"]}]}`,
		ExampleAfter:  `{"categories": ["A","B"], "series": [{"name": "Revenue", "values": [1, 2]}]}`,
		RelatedCodes:  []string{CodeChartSeriesLengthMismatch},
	},
	{
		Code:        CodeSemanticBridgeTotalMismatch,
		Summary:     "A bridge total contradicts the running sum of the columns before it.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation walks a bridge's columns and finds a \"total\" column after deltas whose value differs from the running sum by more than rounding (0.5% of the larger magnitude). The waterfall draws the authored total, so the walk visibly does not add up. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Correct the total at path, or the deltas before it, so the walk adds up.",
			"Use a \"subtotal\" column with no value to have the engine compute the running total.",
		},
		ExampleBefore: `{"columns": [{"label": "Start", "type": "total", "value": 100}, {"label": "Cost", "type": "delta", "value": -10}, {"label": "End", "type": "total", "value": 999}]}`,
		ExampleAfter:  `{"columns": [{"label": "Start", "type": "total", "value": 100}, {"label": "Cost", "type": "delta", "value": -10}, {"label": "End", "type": "total", "value": 90}]}`,
		RelatedCodes:  []string{CodeSemanticFieldType},
	},
	{
		Code:        CodeSemanticComparisonMarkerPolarity,
		Summary:     "A two-column comparison puts crosses on the highlighted right column.",
		Severity:    describeSeverityReview,
		WhenEmitted: "A comparison-2col slide combines tick-cross markers with a highlight resolved to the right column.",
		RemediationSteps: []string{
			"Apply details.patch to remove the markers and keep the column emphasis.",
		},
	},
	{
		Code:        CodeSemanticPatternNotAvailable,
		Summary:     "A slide's pattern / layout override names a composition its kind cannot compile to, so the override is ignored.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds a \"pattern\" or \"layout\" on a slide whose value is not one of that kind's compositions. A `layout` that names a layout of the template is honoured for every kind whose layout has a title and a content zone (the unused body placeholders are dropped), so the finding stays only where the layout cannot host the slide: its message then says why and names the template layouts that can (fix.params.allowed). Otherwise the compiler keeps its own choice and the override does nothing; before this code it did nothing SILENTLY, so an agent varying a monotonous run (analyze_deck_rhythm's \"break this run\") could not tell its attempt had been dropped. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Use one of the values in fix.params.allowed, which is the list for this kind.",
			"Call list_slide_kinds and read the kind's compositions[] to see every pattern / layout it accepts and why each exists.",
			"Or remove the override and let the compiler choose — that is what is happening either way.",
		},
		ExampleBefore: `{"kind": "comparison", "pattern": "table-highlight", "columns": [...]}`,
		ExampleAfter:  `{"kind": "comparison", "pattern": "card-grid", "columns": [...]}`,
		RelatedCodes:  []string{CodeSemanticRhythmMonotony},
	},
	{
		Code:        CodeSemanticReferenceUnresolved,
		Summary:     "A slide field names an option, criterion, or section that does not exist on the slide, so its highlight or marker is not drawn.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds an option_matrix recommended / decisive_criterion (or their aliases) that matches no option name or criterion label and is not an in-range 0-based index, or an agenda current section that is neither an in-range 1-based number nor a section title. The slide still renders, without the highlight. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Use the exact option name / criterion label / section title (case-insensitive), or an in-range index.",
			"Or remove the reference if nothing should be highlighted.",
		},
		ExampleBefore: `{"kind": "agenda", "current": 9, "sections": ["Context", "Options", "Plan"]}`,
		ExampleAfter:  `{"kind": "agenda", "current": 2, "sections": ["Context", "Options", "Plan"]}`,
		RelatedCodes:  []string{CodeSemanticFieldType},
	},
	{
		Code:        CodeSemanticRecommendationOutscored,
		Summary:     "An option matrix's recommended option scores below another option, so the slide argues against its own recommendation.",
		Severity:    describeSeverityReview,
		WhenEmitted: "semantic validation finds an option_matrix whose recommended option's total score (Harvey 0–4 or RAG red/amber/green, summed across criteria) is below another option's. Text-scale matrices and rows with an unreadable score are not compared. The slide still renders. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Check the scores: a recommendation normally leads the matrix it closes.",
			"If it wins on one decisive criterion, set decisive_criterion so the highlighted column says why.",
			"Otherwise recommend the option that scores highest.",
		},
		RelatedCodes: []string{CodeSemanticReferenceUnresolved},
	},
	{
		Code:        CodeSemanticRhythmMonotony,
		Summary:     "Three or more consecutive slides share the same visual family.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds a run of 3+ adjacent slides that compile to the same visual family (e.g. three KPI slides back-to-back), which reads as monotonous. A table, a card grid (team) and numbered action rows (next_steps) are families of their own, not text. The parts of a continued exhibit (titles ending (1/2), (2/2) or (cont.)) count once, so a table split across two slides is not a run of two. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Vary the slide kinds across the run, or move a section divider into the middle of it.",
			"Reorder slides so similar treatments are not adjacent.",
		},
		RelatedCodes: []string{CodeSemanticRhythmDensity, CodeSemanticRhythmSectioning},
	},
	{
		Code:        CodeSemanticRhythmDensity,
		Summary:     "Three or more consecutive slides are content-dense.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds a run of 3+ adjacent heavy-density slides, which fatigues the audience. The message and evidence.run name the slides of the run; evidence.insert_before is the slide to break it in front of (the run's third). A run whose slides are all evidence (tables, charts, regions), the last possibly the recommendation they support, is one argument: the message says to keep the order and lighten the heaviest exhibit and carries no evidence.insert_before. A table of at most 20 cells (header included), a regions slide of at most 70 words, and an option_matrix of at most 12 cells and 80 words count as medium, not heavy; the message names the heaviest exhibit with its word count. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Insert a lighter slide (a section divider, a single statistic, or a pull quote) before the slide evidence.insert_before names, or move a lighter slide there.",
			"Split a dense slide's content across two slides so each carries less.",
		},
		RelatedCodes: []string{CodeSemanticRhythmMonotony, CodeSemanticDensity},
	},
	{
		Code:        CodeSemanticRhythmSectioning,
		Summary:     "A long deck has no section dividers to break it into chapters.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds a deck of more than 12 body slides (cover, agenda, closing and other structural slides not counted) with no section/transition slide (a raw_json2pptx slide with slide_type section, or on a layout named for a section, counts). Not emitted when meta.chrome sets tracker: false. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Add one or more `section` slides to group the deck into chapters.",
			"Or set meta.chrome.tracker: false when the deck is meant to run without chapters.",
		},
		RelatedCodes: []string{CodeSemanticRhythmMonotony},
	},
	{
		Code:        CodeSemanticRhythmContinuationSplit,
		Summary:     "Another slide sits between the parts of a continued exhibit.",
		Severity:    describeSeverityReview,
		WhenEmitted: "two slides whose titles mark them as parts of one exhibit (\"Savings by lever (1/2)\" and \"(2/2)\", or a trailing \"(cont.)\") are separated by up to three other slides, typically a section divider inserted to break a run. The parts are one unit of the argument, and a divider between them labels the second part with the wrong section. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Move the slide in between before the first part or after the last part.",
			"Continuation parts never count as a monotony run, so no divider is needed between them.",
		},
		RelatedCodes: []string{CodeSemanticRhythmMonotony, CodeSemanticDensity},
	},
	{
		Code:        CodeSemanticRhythmThinSlides,
		Summary:     "Adjacent thin slides make one idea and could be one slide.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds two or more adjacent text-led content slides that each carry under 40 words of body (title, source and notes excluded) and make one idea: the same kind, or a shared topic word in their titles. Covers, dividers, the ask, one-statement slides, charts, tables and slides that already compose several views never count. The message and evidence.run name the slides. A warning, never blocking, and the engine never merges slides. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Merge the named slides into one `regions` slide: the exhibit wide, a 'what it means' text region narrow.",
			"Or keep them apart only if each makes its own claim; then give each a fuller body.",
		},
		RelatedCodes: []string{CodeSemanticRhythmDensity, CodeSemanticSplitAvailable},
	},
	{
		Code:        CodeSemanticRhythmSynthesis,
		Summary:     "An executive deck carries no synthesis or decision slide.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds an executive-archetype deck (e.g. board_update, qbr, strategy_proposal) with no executive_summary or decision slide to land the message. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Add an `executive_summary` slide near the front or a `decision` slide near the end.",
		},
		RelatedCodes: []string{CodeSemanticRhythmSectioning},
	},
	{
		Code:        CodeSemanticEvidenceVisualMissing,
		Summary:     "A market-analysis deck has no data-bearing evidence visual.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds a market_analysis deck of at least five slides with no chart_insight, table, kpi_snapshot, bridge, or sourced stat. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Add a chart_insight, table, kpi_snapshot, bridge, or sourced stat that supports a claim in the narrative.",
			"Use source on the slide so readers can assess the evidence.",
		},
		RelatedCodes: []string{CodeSemanticVisualFamilyNarrow},
	},
	{
		Code:        CodeSemanticVisualFamilyNarrow,
		Summary:     "A longer deck uses too few non-structural visual families.",
		Severity:    describeSeverityReview,
		WhenEmitted: "deck-rhythm analysis finds a deck of at least seven slides with fewer than three distinct non-structural visual families. Structural and raw passthrough slides do not count. Promoted to an error under strict validation.",
		RemediationSteps: []string{
			"Use compatible semantic kinds from another family, such as chart_insight, timeline, process, comparison, or kpi_snapshot.",
			"Choose the family because it expresses the slide's evidence or relationship, rather than adding decoration.",
		},
		RelatedCodes: []string{CodeSemanticEvidenceVisualMissing, CodeSemanticRhythmMonotony},
	},
	{
		Code:        CodeSemanticLayoutBreadthNarrow,
		Summary:     "A deck sits on one or two template layouts while the template has several unused content layouts that fit its slides.",
		Severity:    describeSeverityReview,
		WhenEmitted: "template-aware compile on a template the caller brought (never one shipped in the binary) finds a deck of at least six body slides on at most two distinct layouts, with at least three unused content-bearing layouts (a title and a body, picture, chart or table placeholder) on the template's primary master. details.slides names up to three slides, the layout each would take (a layout its kind binds to, else a layout a drawn slide can sit on) and the field to add (`missing_path`); details.field is `layout`; details.slides[].current_layout is the layout the slide sits on now; when the template has layouts no kind reaches, fix.params.value is a ready meta.layout_map (also details.layout_map) to add at /meta/layout_map, kept to the deck's own layout family. Info only: never blocks, not promoted by strict validation.",
		RemediationSteps: []string{
			"Set the named slide's `layout` to the layout details.slides[].layout names, when the slide's content fits it.",
			"Or paste fix.params.value as meta.layout_map (drop the entries you will not use) so the kinds land on the template's own page designs.",
			"Ignore the finding when one layout is the deck's design on purpose.",
		},
		RelatedCodes: []string{CodeSemanticVisualFamilyNarrow, CodeSemanticLayoutRoute},
	},
	{
		Code:             CodeSemanticRequiredLayoutUnknown,
		Summary:          "meta.required_layouts contains an unknown canonical layout ID.",
		Severity:         describeSeverityRefuse,
		WhenEmitted:      "semantic validation finds a required_layouts value outside the canonical layout vocabulary.",
		RemediationSteps: []string{"Use one of the canonical layout IDs listed in the finding."},
	},
	{
		Code:             CodeSemanticRequiredLayoutDuplicate,
		Summary:          "meta.required_layouts lists the same canonical layout more than once.",
		Severity:         describeSeverityRefuse,
		WhenEmitted:      "semantic validation normalizes canonical layout IDs and finds a duplicate.",
		RemediationSteps: []string{"Remove the duplicate value; one constraint covers the whole deck."},
	},
	{
		Code:        CodeSemanticRequiredLayoutMissing,
		Summary:     "A required layout lacks a compatible slide or is unavailable in the selected template.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "layout-coverage planning cannot assign a required canonical layout safely, or template analysis cannot resolve that canonical layout.",
		RemediationSteps: []string{
			"Add a semantic slide compatible with the missing layout, then re-run semantic explain.",
			"If the template lacks the layout, choose a compatible template or remove that requirement.",
			"Keep the story outline intact; do not replace it with one generated slide per layout.",
		},
		RelatedCodes: []string{CodeSemanticRequiredLayoutUnknown},
	},

	// ---- Internal family — unexpected server-side failures ----

	{
		Code:        CodeInternal,
		Summary:     "An unexpected internal error occurred.",
		Severity:    describeSeverityRefuse,
		WhenEmitted: "An unhandled server-side failure surfaces; the operation could not complete.",
		RemediationSteps: []string{
			"Retry the request.",
			"If it persists, report the failure with the input_sha256 for correlation.",
		},
	},
}

// Output validation exposes stable OPC_/OOXML_ codes while the low-level
// validators retain their short codes. Both forms can appear in diagnostics.
func init() {
	for _, family := range []struct {
		prefix string
		codes  []string
	}{
		{"OPC_", []string{"MISSING_PART", "DANGLING_REL", "DUPLICATE_REL_ID", "MISSING_ELEMENT", "MALFORMED_XML", "MISSING_CONTENT_TYPE", "MISSING_CONTENT_TYPE_OVERRIDE", "DUPLICATE_SLIDE_ID", "DUPLICATE_LAYOUT_ID", "TEMPLATE_MAIN_CONTENT_TYPE", "SLIDE_SIZE_INVALID", "STRICT_NAMESPACE"}},
		{"OOXML_", []string{"INVALID_COLOR", "INVALID_SCHEME", "DUPLICATE_ID", "INVALID_TABLE", "ZERO_EXTENT", "ILLEGAL_XML_CHAR", "SLIDE_COUNT_MISMATCH", "EMPTY_REQUIRED_ATTR", "CHROME_OFF_SLIDE"}},
	} {
		for _, base := range family.codes {
			meta, ok := codeMetaRegistry[base]
			if !ok {
				continue
			}
			meta.Code = family.prefix + base
			codeMetaRegistry[meta.Code] = meta
		}
	}
}

// codeMetaRegistry indexes codeMetas by Code; a duplicate code panics.
var codeMetaRegistry = indexCodeMetas(codeMetas)

func indexCodeMetas(metas []patterns.FindingMeta) map[string]patterns.FindingMeta {
	m := make(map[string]patterns.FindingMeta, len(metas))
	for _, meta := range metas {
		if _, dup := m[meta.Code]; dup {
			panic("diagnostics: duplicate describe entry for code " + meta.Code)
		}
		m[meta.Code] = meta
	}
	return m
}
