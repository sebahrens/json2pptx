package semantic

// This file is the closed per-kind payload-field contract: every key each slide
// kind's compiler actually reads (canonical names plus the aliases it accepts),
// including the keys of list-entry objects and of the chart object. It backs
// two surfaces so they cannot drift:
//
//   - Schema(): each Slide_<kind> variant lists exactly these properties with
//     additionalProperties:false (and closed item schemas), so the MCP input
//     schema for render_deck_spec / validate_deck_spec tells an agent the real
//     payload shape instead of an open object.
//   - validateUnknownFields: a payload key outside the contract would be dropped
//     silently by the compiler, so validation reports it as SEMANTIC_UNKNOWN_FIELD
//     (a warning; an error under strict) naming the dropped path, with a
//     did-you-mean rename when a known key is close.

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/textdist"
)

// payloadField describes one payload key a kind's compiler reads.
type payloadField struct {
	// typ is the JSON type the compiler reads ("string", "array", "object", "boolean").
	typ string
	// desc is a short authoring hint for the schema.
	desc string
	// itemStrings reports whether array entries may be plain strings.
	itemStrings bool
	// itemKeys lists the keys the compiler reads from object array entries.
	// Nil means object entries are not read (only strings are).
	itemKeys []string
	// itemKeySchemas overrides the default string schema for selected entry keys.
	itemKeySchemas map[string]any
	itemRequired   []string
	// objectKeys lists the keys the compiler reads from an object-valued field.
	// Nil for an object field means the object is open (validated elsewhere).
	objectKeys []string
	// enum restricts a string field to these values.
	enum []string
	// schema, when set, builds the field's whole JSON Schema (desc still
	// supplies its description): the regions list is a union of closed region
	// variants the generic item rendering cannot express.
	schema func() map[string]any
}

// objectTextKeys are the keys stringList reads from an object entry in a
// string-list field (label + detail, rendered as "label — detail").
var objectTextKeys = keyGroups(
	[]string{"title", "label", "name", "heading", "step", "phase", "text"},
	[]string{"description", "detail", "summary", "caption", "body"},
)

// execSummaryPointKeys are the keys execSummaryPoints reads from a point entry:
// the bold conclusion and its supporting sentence, plus the aliases the field
// actually accepts (go-slide-creator-ku6t).
var execSummaryPointKeys = keyGroups(
	[]string{"lead", "point", "statement", "title", "headline", "text"},
	[]string{"support", "detail", "description", "evidence", "body"},
)

// kpiItemKeys are the keys kpiCells reads from a KPI entry.
var kpiItemKeys = keyGroups(
	[]string{"value", "big"}, []string{"label", "small", "caption"},
	// trend is not an alias: beside a delta it is appended to it.
	[]string{"delta", "sub", "change"}, []string{"trend"},
	[]string{"comparator", "vs"},
	[]string{"image"}, []string{"icon"},
)

// riskHeatmapItemKeys are the keys riskHeatmapPayload reads from a risk.
var riskHeatmapItemKeys = []string{"name", "likelihood", "impact"}

// nextStepsActionKeys are the keys nextStepsPayload reads from an action.
var plainListItemKeys = keyGroups(
	[]string{"lead", "title"}, []string{"support"},
)

var nextStepsActionKeys = keyGroups(
	[]string{"action", "title", "label", "step", "text"}, []string{"owner", "who"}, []string{"date", "due", "when"},
)

// optionMatrixCriterionKeys are the keys optionMatrixCriteria reads from a
// criterion object; optionMatrixOptionKeys the keys an option row is read by
// (go-slide-creator-6o1r).
var optionMatrixCriterionKeys = keyGroups([]string{"label", "name", "title", "criterion"}, []string{"scale"})

var optionMatrixOptionKeys = keyGroups(
	[]string{"name", "option", "label", "title"}, []string{"detail", "description", "summary"}, []string{"scores", "values"},
)

func optionMatrixDetailKeySchemas() map[string]any {
	field := func() map[string]any {
		return map[string]any{"type": "string", "maxLength": 80,
			"description": "Descriptor under the option name: ≤80 chars in a matrix up to 4×4; ≤60 in a denser matrix."}
	}
	return map[string]any{"detail": field(), "description": field(), "summary": field()}
}

// comparisonColumnKeys are the keys a comparison column object is read by.
var comparisonColumnKeys = keyGroups([]string{"header", "title", "label", "name"}, []string{"items"}, []string{"pros"}, []string{"cons"})

// processStepKeys are the keys processSteps reads from a step object.
var processStepKeys = keyGroups(
	[]string{"label", "title", "name", "step", "text"}, []string{"description", "detail", "summary"}, []string{"type"}, []string{"lane", "actor"}, []string{"image"}, []string{"icon"},
)

// timelineStopKeys are the keys a timeline milestone object may carry.
var timelineStopKeys = keyGroups(
	[]string{"label", "title", "name", "milestone", "event"},
	[]string{"date", "date_label", "when", "start", "start_date"},
	[]string{"end_date", "end", "until"},
	[]string{"phase", "group", "workstream"},
	[]string{"body", "description", "detail", "summary"},
)

// tableHeaderGroupKeys are the keys a table header group may carry.
var tableHeaderGroupKeys = keyGroups([]string{"label", "title", "name"}, []string{"span"})

// matrixQuadrantKeys are the keys a 2x2 quadrant object may carry.
var matrixQuadrantKeys = keyGroups(
	[]string{"header", "title", "label", "name"},
	[]string{"body", "description", "detail", "summary"},
	[]string{"items", "bullets", "list"},
	[]string{"highlight"},
)

// imageCaseMetricKeys are the keys a result-metric object may carry.
var imageCaseMetricKeys = keyGroups([]string{"value", "number", "stat"}, []string{"label", "caption", "name"})

// imageCaseCalloutKeys are the keys a callout on the picture may carry.
var imageCaseCalloutKeys = []string{"label", "x", "y", "units"}

// imageCaseImageKeys are the keys the image object may carry.
var imageCaseImageKeys = []string{"path", "url", "alt", "fit", "focal_point"}

// decisionOptionKeys are the keys a decision option object may carry.
var decisionOptionKeys = keyGroups(
	[]string{"label", "title", "name", "option"},
	[]string{"detail", "description", "body", "summary"},
	[]string{"recommended"},
)

// archTierKeys are the keys ArchitectureTiers reads from a tier object.
// teamMemberKeys are the keys a team member object may carry.
var teamMemberKeys = keyGroups(
	[]string{"name", "title", "person"},
	[]string{"role", "position", "job_title"},
	[]string{"bio", "description", "summary"},
	[]string{"photo_label", "initials"}, []string{"photo"},
)

// photoGridItemKeys are the keys a photo grid item may carry.
var photoGridItemKeys = keyGroups(
	[]string{"image"}, []string{"heading"}, []string{"body"},
)

// agendaSectionKeys are the keys an agenda section object may carry.
var agendaSectionKeys = keyGroups(
	[]string{"title", "label", "name", "section"},
	[]string{"subtitle", "description", "detail"},
)

var quoteItemKeys = keyGroups([]string{"text", "quote"}, []string{"name", "attribution", "speaker", "author"}, []string{"role", "title"})
var bridgeColumnKeys = []string{"label", "value", "type"}
var panelBarsPanelKeys = []string{"title", "values", "unit", "suffix", "delta"}
var pillarItemKeys = []string{"title", "body", "image", "icon"}
var orgNodeKeys = []string{"id", "name", "title", "parent"}

var archTierKeys = keyGroups(
	[]string{"label", "name", "title", "tier", "layer"},
	[]string{"description", "detail", "summary", "text"},
	[]string{"items", "components", "services", "elements"},
)

// cyclePhaseKeys are the keys a cycle phase object may carry.
var cyclePhaseKeys = keyGroups([]string{"label", "name", "title"}, []string{"description", "detail"}, []string{"highlight", "status"})

// cycleIntakeKeys are the keys a cycle intake step may carry.
var cycleIntakeKeys = keyGroups([]string{"label", "name", "title"}, []string{"description", "detail"})

// cycleShapeFields are the fields a cycle slide and a cycle region share: the
// phases, the style that picks the picture and what the styles add to it. The
// names ride in every tools/list, so the contract keeps to one spelling per
// field beyond the phases' two aliases.
func cycleShapeFields() map[string]payloadField {
	phases := func(desc string) payloadField {
		return payloadField{typ: "array", desc: desc, itemStrings: true, itemKeys: cyclePhaseKeys,
			itemKeySchemas: map[string]any{"highlight": map[string]any{"type": "boolean"}, "status": map[string]any{"type": "string", "enum": []string{"done", "planned"}}}}
	}
	return map[string]payloadField{
		"phases": phases("The phases in order: strings or {label, description?, highlight?, status?}. status done|planned fills or outlines ring/figure_eight segments independently of highlight. ring 4–8 (label ≤28 chars, description ≤90), nodes 3–8 (≤28, ≤70), intake 3–8 (≤26, ≤70, less as steps and phases add up: about 30 with 2 intake steps and 6 phases), figure_eight 4–8 (≤26, ≤60; ≤40 once a loop holds four), radial 4–8 items around the center (≤26, ≤60), concentric 3–5 layers, innermost first (≤24, ≤70)."),
		"steps":  phases("Alias for phases."),
		"items":  phases("Alias for phases."),
		"intake": {typ: "array", itemStrings: true, itemKeys: cycleIntakeKeys,
			desc: "intake: the 1–3 one-off steps that feed the loop, in order: strings or {label (≤24 chars), description? (≤60)}. Naming them selects style intake."},
		"style": {typ: "string", enum: slides.CycleStyles,
			desc: "The picture. One ordered loop: ring (default) or nodes; one-off steps feeding a loop: intake; two coupled loops on a full-width slide: figure_eight; peers around a center: radial; things that contain one another: concentric. Unset, a loop of 3 is drawn as nodes."},
		"center": {typ: "object", schema: cycleCenterSchema, objectKeys: []string{"label", "sublabel"},
			desc: "The text in the middle: a string, or {label (≤24 chars), sublabel? (≤32)}. Optional on ring, nodes and intake (only ring draws a sublabel; intake holds ≤20 chars), required on radial (the hub); figure_eight and concentric have none."},
		"highlight": {typ: "string", schema: agendaCurrentSchema,
			desc: "The one phase drawn in solid accent: its label or 1-based position (or phases[].highlight: true). concentric highlights its core unless told otherwise."},
		"left_label":  strField("figure_eight: title inside the left loop (≤16 chars)."),
		"right_label": strField("figure_eight: title inside the right loop (≤16 chars)."),
		"left_count":  {typ: "number", desc: "figure_eight: how many phases sit on the left loop (2–4; default half, rounded up)."},
	}
}

// cycleRegionFields is a cycle region's contract: the shape fields under
// their canonical names — a region takes no aliases.
func cycleRegionFields() map[string]payloadField {
	fields := cycleShapeFields()
	delete(fields, "steps")
	delete(fields, "items")
	return fields
}

// cycleFields is the cycle slide's payload contract.
func cycleFields() map[string]payloadField {
	return withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
	}, cycleShapeFields())
}

// cycleCenterSchema is a cycle's centre: its label, or {label, sublabel}.
func cycleCenterSchema() map[string]any {
	return map[string]any{"anyOf": []any{
		map[string]any{"type": "string"},
		map[string]any{"type": "object", "properties": objectKeySchemas([]string{"label", "sublabel"}), "additionalProperties": false},
	}}
}

// roadmapPhaseKeys are the keys roadmapPhases reads from a phase object.
var roadmapPhaseKeys = keyGroups(
	[]string{"name", "title", "label", "phase"}, []string{"date_label", "dates", "date", "period"},
	[]string{"description", "detail", "summary"}, []string{"items", "bullets"}, []string{"active"}, []string{"milestone"}, []string{"milestone_at"},
)

// chartObjectKeys are the keys chartSpec reads from the chart object.
var chartObjectKeys = []string{"type", "title", "data", "alt", "value_format"}

// entryKeyAliases records, per closed entry object, which of its keys are
// aliases: the key set (sorted, comma-joined) maps to alias → canonical. The
// compact item schema lists a canonical key once and names its aliases
// (go-slide-creator-l6mcj).
var entryKeyAliases = map[string]map[string]string{}

// keyGroups declares an entry object's keys as groups — the canonical key
// first, then the aliases the compiler reads for the same value — and returns
// the flat key list the contract and the validator use.
func keyGroups(groups ...[]string) []string {
	var keys []string
	aliases := map[string]string{}
	for _, g := range groups {
		keys = append(keys, g...)
		for _, alias := range g[1:] {
			aliases[alias] = g[0]
		}
	}
	entryKeyAliases[keySetID(keys)] = aliases
	return keys
}

// keySetID identifies a key set regardless of order.
func keySetID(keys []string) string {
	sorted := append([]string(nil), keys...)
	sort.Strings(sorted)
	return strings.Join(sorted, ",")
}

func strField(desc string) payloadField { return payloadField{typ: "string", desc: desc} }

func textList(desc string) payloadField {
	return payloadField{typ: "array", desc: desc, itemStrings: true, itemKeys: objectTextKeys}
}

// compositionFields are the optional per-slide composition overrides the
// planner reads for kinds that offer alternatives (see compositionCandidates).
func compositionFields() map[string]payloadField {
	return map[string]payloadField{
		"pattern": strField("Optional composition override: one of this kind's alternative patterns (list_slide_kinds fields:[compositions]). Anything else is ignored and reported as SEMANTIC_PATTERN_NOT_AVAILABLE."),
		"layout":  strField("Layout override: one of this kind's compositions (list_slide_kinds fields:[compositions]) or a template layout name (list_slide_kinds template). Else SEMANTIC_PATTERN_NOT_AVAILABLE."),
	}
}

// universalFields are accepted on EVERY kind: a speaker-notes block and a
// source/footnote line. They are per-slide strings with no layout impact, and
// before go-slide-creator-zmjs only chart_insight could carry a source, so an
// option matrix or financial case had nowhere to cite its numbers.
//
// id is the slide's stable handle (go-slide-creator-1w3uo): it is never
// rendered, and a deck_id patch may use it in place of the slide's index.
func universalFields() map[string]payloadField {
	return map[string]payloadField{
		"sticker": {typ: "string", desc: "Optional slide status sticker (Preliminary, Illustrative, For discussion); at most20 characters."},
		"id":      strField("Optional stable handle for this slide (a letter, then letters, digits, _ or -; unique in the deck). Never rendered. A stored deck assigns s1, s2, … to slides without one; deck_id patches may address a slide by it (/slides/<id>/title)."),
		"notes":   strField("Speaker notes for this slide (rendered into the PPTX notes slide, never shown on the slide)."),
		"source":  strField("Source / footnote line shown under the slide content."),
	}
}

func withFields(base map[string]payloadField, extra map[string]payloadField) map[string]payloadField {
	for k, v := range extra {
		base[k] = v
	}
	return base
}

// variantField is the cover-family `variant` field: the template's dark twin of
// the layout the slide would sit on (go-slide-creator-efyk9).
var variantField = payloadField{typ: "string", desc: "dark: the template's dark cover, divider or closing layout.", enum: []string{"dark"}}

// kindPayloadFields is the closed payload contract per kind.
var kindPayloadFields = map[SlideKind]map[string]payloadField{
	KindTitle: withFields(map[string]payloadField{
		"title":     strField("Headline."),
		"subtitle":  strField("Subtitle line."),
		"eyebrow":   strField("Small kicker text above the title."),
		"audience":  strField("Byline: who it is for."),
		"presenter": strField("Byline: who presents."),
		"date":      strField("Byline: date."),
		"variant":   variantField,
		"image":     {typ: "object", desc: "Optional cover picture: a path/url string or {path|url, alt}. Fills the layout's picture slot.", objectKeys: imageCaseImageKeys},
	}, universalFields()),
	KindSection: withFields(map[string]payloadField{
		"show_chapters": {typ: "boolean", desc: "Show the deck chapter list beside the current section, with the current chapter emphasized."},
		"title":         strField("Section name. For supporting copy, use a content slide: section layouts reserve body slots for decorative numbering."),
		"question":      strField("Full question shown below the divider title. Use this field to preserve verbatim wording alongside a short title. With show_chapters it may go to speaker notes."),
		"variant":       variantField,
		"appendix":      {typ: "boolean", desc: "true marks an appendix / backup divider: no chapter number, and later sections are not renumbered. Dividers titled Appendix, Backup, Annex, Q&A or Thank you are unnumbered automatically."},
	}, universalFields()),
	KindExecutiveSummary: withFields(withFields(map[string]payloadField{
		"title": strField("Slide title."),
		"points": {
			typ: "array", itemStrings: true, itemKeys: execSummaryPointKeys,
			desc: "3–5 key messages, most important first. A string is the conclusion alone; {lead, support} adds the evidence sentence under it (lead ≤90 chars, support ≤200). Outside 3–5 the slide degrades to bullets.",
		},
		"takeaways": {
			typ: "array", itemStrings: true, itemKeys: execSummaryPointKeys,
			desc: "Alias for points.",
		},
		"bottom_line": strField("Optional recommendation / ask rendered as a tinted bar under the points. ≤160 chars."),
		"takeaway":    strField("Optional so-what line."),
	}, compositionFields()), universalFields()),
	KindKPISnapshot: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"kpis":     {typ: "array", desc: "2–6 KPI objects {value, label, delta?, comparator?, image?, icon?}; value ≤16 chars with 2–3 KPIs (measured fit at ≥18pt), ≤12 with 4–6; label ≤80; delta ≤40 (with 6 KPIs a value holds about 6 digits on one line on the narrowest template). comparator (alias vs, ≤40 chars) is the reference the number is read against, e.g. \"vs plan +4 pts\".", itemKeys: kpiItemKeys, itemKeySchemas: map[string]any{"image": itemPictureSchema, "icon": itemIconSchema}},
		"metrics":  {typ: "array", desc: "Alias for kpis.", itemKeys: kpiItemKeys, itemKeySchemas: map[string]any{"image": itemPictureSchema, "icon": itemIconSchema}},
	}, compositionFields()), universalFields()),
	KindChartInsight: withFields(withFields(map[string]payloadField{
		"title":          strField("Slide title."),
		"takeaway":       strField("Optional so-what line."),
		"source":         strField("Data source note."),
		"insight":        strField("Single implication rendered as a so-what callout; when insights bullets are present, keep it distinct from them."),
		"insights":       textList("1–6 insight bullets rendered beside the chart; the fit check measures their length against the column."),
		"insights_title": strField("Label above the insight bullets (default \"Key Insights\"), ≤40 chars."),
		"chart": {typ: "object", desc: "Chart: {type, title?, data}. For bar/line/area charts data is {categories:[…], series:[{name, values:[…]}]}; for pie/donut {categories:[…], values:[…]}; for waterfall {points:[{label, value, type}]}. The value axis starts at zero unless a value is negative; data.y_min / data.y_max zoom it (the axis is then kept visible; a y_min that would cut a bar is rejected). Emphasis in data: highlight (bars: category names or 0-based indexes; multi-series: series; [] none), sort (desc|asc|none; a single-series bar chart of non-period categories sorts desc, accenting its largest bar, unless set — charts over one category list on a slide should share one), orientation (horizontal for rankings), data_labels (true or {format}), annotations [{kind: reference_line, value, label} (benchmark), {kind: callout, x, y, text}, {kind: trendline, series}, {kind: reference_band, axis, from, to, label} (shaded range), {kind: marker, x, y, label}, {kind: bracket, from, to, label} (bars)]; stacked_bar/area data.normalize \"percent\" = 100% stack; line series style dashed, null = gap.",
			objectKeys: chartObjectKeys},
	}, compositionFields()), universalFields()),
	KindComparison: withFields(withFields(map[string]payloadField{
		"title":            strField("Slide title."),
		"takeaway":         strField("Optional so-what line."),
		"columns":          {typ: "array", desc: "Exactly 2 balanced columns {header, items[]} (or {header, pros[], cons[]}) for the row-aligned comparison-2col; 3–5 columns are panels, 6–12 cards.", itemKeys: comparisonColumnKeys},
		"markers":          {typ: "string", enum: []string{"tick-cross"}, desc: "Two-column comparison: ticks on the left, crosses on the right. By meaning: use pros / cons."},
		"connectors":       {typ: "boolean", desc: "Per-row accent connector badge between the columns (today → target). Two columns only."},
		"highlight_column": strField("The column the comparison argues for: \"left\", \"right\" or a header; solid accent header, tinted rows (3–5 columns: the panel header takes the accent). Not with highlight_row."),
		"highlight_row": {typ: "string", schema: rowRefSchema,
			desc: "The row the comparison turns on (0-based index or a cell's text); tinted. Two columns only; not with highlight_column."},
	}, compositionFields()), universalFields()),
	KindOptionMatrix: withFields(withFields(map[string]payloadField{
		"title": strField("Slide title."),
		"criteria": {
			typ: "array", itemStrings: true, itemKeys: optionMatrixCriterionKeys,
			desc: "2–6 evaluation criteria (table columns): a string label, or {label, scale?} to override the scale for that column.",
		},
		"columns": {
			typ: "array", itemStrings: true, itemKeys: optionMatrixCriterionKeys,
			desc: "Alias for criteria.",
		},
		"options": {
			typ: "array", itemKeys: optionMatrixOptionKeys, itemKeySchemas: optionMatrixDetailKeySchemas(),
			desc: "2–6 options (table rows): {name, detail?, scores[]} with one score per criterion. detail/description/summary ≤80 chars for up to 4 options × 4 criteria, ≤60 in denser matrices.",
		},
		"rows": {
			typ: "array", itemKeys: optionMatrixOptionKeys, itemKeySchemas: optionMatrixDetailKeySchemas(),
			desc: "Alias for options.",
		},
		"scale": strField("Score vocabulary: harvey (0–4 or none/quarter/half/three-quarter/full, the default), rag (red/amber/green), or text (wraps; past ~26-48 chars by criteria count the slide becomes a native table). Use \"-\" for n/a."),
		"recommended": {typ: "string", schema: recommendedSchema,
			desc: "The recommended option, named (matched against options[].name) or as a 0-based row index — its row is highlighted. A list recommends several options together: each row is highlighted and, with no takeaway, the band reads \"Recommended: A and B\" (not when highlight_label flags them, e.g. \"Breached\")."},
		"recommended_option": {typ: "string", schema: recommendedSchema, desc: "Alias for recommended."},
		"decisive_criterion": strField("The criterion that decides it, named (matched against criteria[].label) or as a column index — its column is highlighted."),
		"highlight_label":    strField("Badge on the highlighted row (e.g. \"Recommended\", \"Breached\"). ≤24 chars."),
		"corner_label":       strField("Label for the table's empty top-left corner cell. ≤24 chars."),
		"takeaway":           strField("Optional so-what line."),
	}, compositionFields()), universalFields()),
	KindTable: withFields(withFields(map[string]payloadField{
		"title":   strField("Slide title."),
		"headers": textList("Column headers (up to 6). The table's first row."),
		"columns": textList("Alias for headers."),
		"rows": {
			typ:  "array",
			desc: "Data rows (up to 9; 10 logical rows with the header). A row is a list of cell values, or an object keyed by header label. A cell is text (**bold** renders bold) or {content, bold?, emphasis?: good|bad|neutral, text_color?, fill?}. Short rows render blank cells.",
		},
		"header_groups":     {typ: "array", itemStrings: true, itemKeys: tableHeaderGroupKeys, desc: "A group header row above headers: {label, span?} cells whose spans add up to the header count (a bare label spans one column; an empty label is a blank cell). Repeats on every page of a continued table."},
		"column_groups":     {typ: "array", desc: "Alias for header_groups.", itemStrings: true, itemKeys: tableHeaderGroupKeys},
		"column_widths":     {typ: "array", schema: tableColumnWidthsSchema, desc: "Positive relative widths, one per header; e.g. [1,3] for term/meaning."},
		"column_alignments": textList("Per-column alignment: left / center / right (the engine's l / ctr / r are accepted too). Right-align numeric columns."),
		"column_types":      textList("Per-column type hint for the renderer's number formatting, e.g. text / number / currency / percent."),
		"highlight_column":  strField("The column to emphasise, named (matched against a header) or as a 0-based index."),
		"totals_row":        {typ: "boolean", desc: "Set true to style the row labelled Total/Sum; a plain last row is left alone."},
		"highlight_rows":    {typ: "array", schema: tableHighlightRowsSchema, desc: "Rows to tint: 0-based index or cell text (first column). Unset = the row the title names; [] = none."},
		"takeaway":          strField("Optional so-what line."),
	}, compositionFields()), universalFields()),
	KindArchitecture: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"tiers": {
			typ:         "array",
			desc:        "3–6 tiers, top layer first: strings or {label, description?|items?}. items (1–12, each ≤40 chars) are drawn as one block each inside the tier band; description wraps (≤240 chars). Label ≤60 chars.",
			itemStrings: true,
			itemKeys:    archTierKeys,
		},
		"layers":     {typ: "array", desc: "Alias for tiers.", itemStrings: true, itemKeys: archTierKeys},
		"rails":      textList("Up to 3 cross-cutting concerns drawn as rails beside the stack, ≤30 chars each."),
		"side_rails": textList("Alias for rails."),
	}, compositionFields()), universalFields()),
	KindCycle: withFields(cycleFields(), universalFields()),
	KindAgenda: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title (optional; defaults to \"Agenda\")."),
		"takeaway": strField("Optional so-what line."),
		"sections": {
			typ:         "array",
			desc:        "The deck's sections in order: strings, or {title, subtitle?}. Subtitles render as a muted line under each title in the numbered list (2–10 sections; title ≤100, subtitle ≤120); a longer subtitle (≤160, 3–6 sections, title ≤80) switches to the agenda-with-images rows.",
			itemStrings: true,
			itemKeys:    agendaSectionKeys,
		},
		"items":           {typ: "array", desc: "Alias for sections.", itemStrings: true, itemKeys: agendaSectionKeys},
		"agenda":          {typ: "array", desc: "Alias for sections.", itemStrings: true, itemKeys: agendaSectionKeys},
		"current":         {typ: "string", schema: agendaCurrentSchema, desc: "The section the deck is at: its 1-based position or its title. Highlights that row."},
		"current_section": {typ: "string", schema: agendaCurrentSchema, desc: "Alias for current."},
		"highlight":       {typ: "string", schema: agendaCurrentSchema, desc: "Alias for current."},
		"active":          {typ: "string", schema: agendaCurrentSchema, desc: "Alias for current."},
	}, compositionFields()), universalFields()),
	KindQuote: withFields(withFields(map[string]payloadField{
		"title":        strField("Slide title."),
		"takeaway":     strField("Optional so-what line."),
		"quotes":       {typ: "array", itemStrings: true, itemKeys: quoteItemKeys, desc: "2–8 attributed quotes for quote-cluster, or one for pull-quote. Each item is {text, name, role?}; un-attributed items use a content fallback."},
		"testimonials": {typ: "array", itemStrings: true, itemKeys: quoteItemKeys, desc: "Alias for quotes."},
		"voices":       {typ: "array", itemStrings: true, itemKeys: quoteItemKeys, desc: "Alias for quotes."},
		"quote":        strField("One-quote shorthand: quotation text."),
		"text":         strField("Alias for quote."),
		"attribution":  strField("Speaker name for the one-quote shorthand."),
		"name":         strField("Alias for attribution."),
		"speaker":      strField("Alias for attribution."),
		"author":       strField("Alias for attribution."),
		"role":         strField("Speaker role for the one-quote shorthand."),
	}, compositionFields()), universalFields()),
	KindBridge: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"columns": {typ: "array", desc: "3–10 ordered {label, type, value?} bars (label ≤40 chars). type is total, delta, or subtotal; subtotal may omit value to use the running total.", itemKeys: bridgeColumnKeys, itemRequired: []string{"label", "type"}, itemKeySchemas: map[string]any{
			"value": map[string]any{"type": "number", "minimum": -1e12, "maximum": 1e12},
			"type":  map[string]any{"type": "string", "enum": []any{"total", "delta", "subtotal"}},
		}},
		"unit":    strField("Short value-label unit, at most 8 characters (for example $m)."),
		"caption": strField("Scale note above the bars, at most 60 characters."),
	}, compositionFields()), universalFields()),
	KindPillars: withFields(withFields(map[string]payloadField{
		"title":     strField("Slide title."),
		"takeaway":  strField("Optional so-what line."),
		"pillars":   {typ: "array", desc: "3–12 named elements; each {title ≤60 chars, body?: [string] — an array, never one string; ≤5 items of ≤120 chars, image?, icon?}; a bare name is fine, no filler; one pillar per independent theme.", itemKeys: pillarItemKeys, itemRequired: []string{"title"}, itemKeySchemas: map[string]any{"body": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "image": itemPictureSchema, "icon": itemIconSchema}},
		"objective": strField("Strategy-house objective (≤140 chars), drawn in the gabled roof; supply with foundation."),
		"beam":      strField("Optional cross-cutting band between the roof and the pillars of a strategy house (something every pillar shares)."),
		"foundation": {typ: "string", schema: pillarsFoundationSchema,
			desc: "Strategy-house foundation; supply with objective. A string is one band. A list is 1–3 levels, top to bottom — one level per kind of enabler — where each level is a string (a full-width band) or a list of 2–5 short strings (a row of cells), e.g. [\"Shared platform\", [\"People\", \"Data\", \"Controls\"]]. Separate enablers belong in a split level, not joined into one string."},
		"roof_badges": {typ: "array", itemStrings: true, desc: "Up to three short string badges inside the roof of a strategy house."},
	}, compositionFields()), universalFields()),
	KindOrg: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"nodes":    {typ: "array", desc: "Up to 16 reporting nodes, in any order. Each has id, name, optional title (name and title ≤80 chars) and parent id; a node with no parent is a root (several allowed), 5 levels, 8 reports each.", itemKeys: orgNodeKeys, itemRequired: []string{"id", "name"}},
	}, compositionFields()), universalFields()),
	KindTeam: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"members": {
			typ:         "array",
			desc:        "1–8 people: strings (a bare name) or {name, role, bio?, photo?, photo_label?}. Every card needs a role. Name ≤60 chars, role ≤80, bio ≤220 (~2 lines); photo is a headshot (a path/url string or {path|url, alt}); photo_label is the initials badge shown when there is no photo, ≤8 chars.",
			itemStrings: true,
			itemKeys:    teamMemberKeys,
		},
		"people": {typ: "array", desc: "Alias for members.", itemStrings: true, itemKeys: teamMemberKeys},
		"team":   {typ: "array", desc: "Alias for members.", itemStrings: true, itemKeys: teamMemberKeys},
	}, compositionFields()), universalFields()),
	KindStat: withFields(withFields(withFields(map[string]payloadField{
		"title":       strField("Slide title."),
		"takeaway":    strField("Optional so-what line."),
		"value":       strField("The number itself, formatted as it should read (e.g. \"$2.4B\", \"118%\"). ≤20 chars."),
		"stat":        strField("Alias for value."),
		"number":      strField("Alias for value."),
		"metric":      strField("Alias for value."),
		"label":       strField("The words beneath the number — what it measures. ≤80 chars; defaults to the slide title."),
		"caption":     strField("Alias for label."),
		"subtitle":    strField("Alias for label."),
		"unit":        strField("Short suffix beside the number (e.g. \"TAM\", \"MRR\"), set at 40% of the number's size. ≤10 chars."),
		"suffix":      strField("Alias for unit."),
		"detail":      strField("Alias for context."),
		"description": strField("Alias for context."),
	}, compositionFields()), universalFields()), map[string]payloadField{
		// After the universal fields: the stat's source line has its own budget.
		"source":  strField("Source footnote. ≤80 chars."),
		"context": strField("One line of context beneath the label. ≤120 chars; label, context and source together hold about 120 before the text shrinks."),
	}),
	KindTimeline: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"milestones": {
			typ:         "array",
			desc:        "3–10 milestones: strings (a bare label) or {label, date?, end_date?, phase?, body?}. Label ≤60 chars, date ≤30, body ≤200; 8–10 are label ≤40 and date ≤20 only, 3–7 take a body. An end_date makes a Gantt (≤14 rows; no end_date = diamond); a shared phase (≤40) adds a phase row.",
			itemStrings: true,
			itemKeys:    timelineStopKeys,
		},
		"stops":    {typ: "array", desc: "Alias for milestones.", itemStrings: true, itemKeys: timelineStopKeys},
		"events":   {typ: "array", desc: "Alias for milestones.", itemStrings: true, itemKeys: timelineStopKeys},
		"timeline": {typ: "array", desc: "Alias for milestones.", itemStrings: true, itemKeys: timelineStopKeys},
	}, compositionFields()), universalFields()),
	// risk_heatmap reads no aliases and takes no composition override: its
	// schema rides in every tools/list, which is within bytes of its budget.
	KindRiskHeatmap: withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"items": {
			typ:      "array",
			desc:     "1–20 risks {name (≤40 chars), likelihood, impact}; a level is low / medium / high, 1–size, or one of the level labels.",
			itemKeys: riskHeatmapItemKeys,
		},
		"size":              {typ: "number", desc: "Grid size: 3 (default) or 5."},
		"likelihood_label":  strField("Horizontal axis title (default Likelihood)."),
		"impact_label":      strField("Vertical axis title (default Impact)."),
		"likelihood_levels": textList("Level labels, lowest first; one per level, ≤14 chars."),
		"impact_levels":     textList("Level labels, lowest first."),
	}, universalFields()),
	KindMatrix2x2: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"quadrants": {
			typ:         "array",
			desc:        "Exactly 4, CLOCKWISE: top-left, top-right, bottom-right, bottom-left (or use the corner fields): strings (\"Header\" or \"Header: body\") or {header, body?}. Header ≤80, body ≤200, items ≤4 × ≤40 (bullets).",
			itemStrings: true,
			itemKeys:    matrixQuadrantKeys,
		},
		"cells":        {typ: "array", desc: "Alias for quadrants.", itemStrings: true, itemKeys: matrixQuadrantKeys},
		"boxes":        {typ: "array", desc: "Alias for quadrants.", itemStrings: true, itemKeys: matrixQuadrantKeys},
		"top_left":     {typ: "object", desc: "One quadrant by position, instead of the quadrants list.", itemKeys: matrixQuadrantKeys},
		"top_right":    {typ: "object", desc: "One quadrant by position.", itemKeys: matrixQuadrantKeys},
		"bottom_left":  {typ: "object", desc: "One quadrant by position.", itemKeys: matrixQuadrantKeys},
		"bottom_right": {typ: "object", desc: "One quadrant by position.", itemKeys: matrixQuadrantKeys},
		"x_axis":       strField("The horizontal axis's name (e.g. \"Effort\"). ≤16 chars."),
		"x_axis_label": strField("Alias for x_axis."),
		"y_axis":       strField("The vertical axis's name (e.g. \"Impact\"). ≤60 chars."),
		"y_axis_label": strField("Alias for y_axis."),
		"x_low":        strField("Label for the left end of the horizontal axis (default \"Low\"). ≤11 chars."),
		"x_high":       strField("Label for the right end of the horizontal axis (default \"High\"). ≤11 chars."),
		"y_low":        strField("Label for the bottom end of the vertical axis (default \"Low\"). ≤11 chars."),
		"y_high":       strField("Label for the top end of the vertical axis (default \"High\"). ≤11 chars."),
	}, compositionFields()), universalFields()),
	KindFramework: withFields(withFields(map[string]payloadField{
		"title":     strField("Slide title."),
		"takeaway":  strField("Optional so-what line."),
		"framework": strField("Which framework: \"swot\", \"porters_five_forces\", \"bmc\", or \"parts\" for your own named parts."),
		"type":      strField("Alias for framework."),
		"model":     strField("Alias for framework."),
		"sections": {
			typ: "object",
			desc: "The framework's parts, keyed by name, each a list of short items (≤10 per part, ≤200 chars each). " +
				"swot: strengths, weaknesses, opportunities, threats. " +
				"porters_five_forces: rivalry, new_entrants, substitutes, suppliers, buyers. " +
				"bmc: key_partners, key_activities, key_resources, value_propositions, customer_relations, channels, customer_segments, cost_structure, revenue_streams. " +
				"Every part is required; a framework missing one degrades to grouped bullets.",
		},
		"parts": {
			typ:         "array",
			desc:        "framework: parts only: 2–6 parts, each {name (≤24 chars), description (≤300 chars, about 100 at 5–6 parts)} or \"Name: description\"; drawn as one labeled row each.",
			itemStrings: true,
			itemKeys:    []string{"name", "description"},
		},
	}, compositionFields()), universalFields()),
	KindImageCase: withFields(withFields(map[string]payloadField{
		"title":       strField("Slide title."),
		"takeaway":    strField("Optional so-what line."),
		"image":       {typ: "object", desc: "The picture: a path, url or <pack>:<name> string, or {path|url, alt, fit}. \"placeholder:photo\" draws a stand-in (PLACEHOLDER_IMAGE blocks). fit \"cover\" (default) crops to fill; \"contain\" keeps a whole screenshot. Omitted: draft frame, SEMANTIC_IMAGE_MISSING blocks.", schema: imageCasePictureSchema, objectKeys: imageCaseImageKeys},
		"eyebrow":     strField("Small kicker above the heading (e.g. \"Case study\"). ≤30 chars."),
		"heading":     strField("The story's headline. ≤80 chars."),
		"body":        strField("The story itself. ≤300 chars; give this or at least one bullet."),
		"text":        strField("Alias for body."),
		"story":       strField("Alias for body."),
		"description": strField("Alias for body."),
		"bullets":     {typ: "array", desc: "Up to 5 supporting points, ≤140 chars each.", itemStrings: true},
		"metrics":     {typ: "array", desc: "Up to 3 result figures: {value (≤10 chars), label (≤40)}. Both are required — a figure with no words is half a claim.", itemKeys: imageCaseMetricKeys},
		"caption":     strField("Italic line under the picture. ≤120 chars."),
		"callouts": {typ: "array", itemKeys: imageCaseCalloutKeys, itemRequired: []string{"label", "x", "y"},
			itemKeySchemas: map[string]any{
				"x":     map[string]any{"type": "number", "minimum": 0},
				"y":     map[string]any{"type": "number", "minimum": 0},
				"units": map[string]any{"type": "string", "enum": []any{"fraction", "px"}},
			},
			desc: "Up to 6 callouts on the picture: {label (≤40 chars), x, y, units?}. x / y are the point the label points at, as fractions of the image (0–1 from its top-left corner) or, with units \"px\", its own pixels; the label is placed beside the point and stays on it under any crop or template. A point the crop hides reports OVERLAY_TARGET_CROPPED at callouts[i] — use image.fit \"contain\"."},
		"image_side":      strField("Which side the picture sits on: \"left\" (default) or \"right\"."),
		"image_width_pct": {typ: "number", desc: "Picture column width as % of the content width, 30–60 (default 45). A wide contain screenshot wants 55–60; a portrait photo 30–40."},
		"image_label":     strField("Label for a draft placeholder when no picture is given; does not clear SEMANTIC_IMAGE_MISSING. ≤40 chars."),
		"placeholder":     strField("Alias for image_label."),
		"photo":           {typ: "object", schema: imageCasePictureSchema, objectKeys: imageCaseImageKeys, desc: "Alias for image."},
		"screenshot":      {typ: "object", schema: imageCasePictureSchema, objectKeys: imageCaseImageKeys, desc: "Alias for image."},
	}, compositionFields()), universalFields()),
	KindProcess: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"steps": {
			typ: "array",
			desc: "Steps: strings or {label, description?, type?, image?}. A step with a description renders as a chevron with its detail under it (3–4 short ones) or a numbered row (5–6; label ≤60 chars, description ≤180, about 100 at six); " +
				"bare labels and branching steps (type: decision) render as the flow diagram (3–8 steps, ≤80 chars per box — a description there is appended to the label). " +
				"lane (the actor) on EVERY step draws a swimlane instead: 2–6 lanes, 2–8 steps, one column each, no decisions.",
			itemStrings: true,
			itemKeys:    processStepKeys, itemKeySchemas: map[string]any{"image": itemPictureSchema, "icon": itemIconSchema},
		},
		"lanes": {typ: "array", itemStrings: true,
			desc: "Optional actors in drawing order (swimlane, 2–6). A role that only supports steps owns none, so name it here and it is still drawn as an empty lane."},
	}, compositionFields()), universalFields()),
	KindRoadmap: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"phases": {typ: "array", itemStrings: true, itemKeys: roadmapPhaseKeys,
			desc: "3–6 phases on one timeline bar: strings or {name (≤40 chars), date_label? (≤30), description? (≤160 together with its items, which render as bullets under it), items?, active?, milestone? (≤60, about 40/30/21/16 readable with 3/4/5/6 phases; a diamond on the band), milestone_at? (start|end: the phase's left edge or its boundary with the next phase)}."},
		"parallel_tracks": {typ: "array", itemStrings: true,
			desc: "0–4 workstreams running alongside every phase (training, governance), each ≤90 chars, drawn as full-width bars under the phases."},
		"workstreams":    {typ: "array", itemStrings: true, desc: "Alias for parallel_tracks."},
		"parallel_label": strField("Label at the left of the parallel-track bars (default \"In parallel\"). ≤24 chars."),
	}, compositionFields()), universalFields()),
	KindDecision: withFields(withFields(map[string]payloadField{
		"title":          strField("Slide title."),
		"takeaway":       strField("Optional so-what line."),
		"recommendation": strField("The ask, rendered in the callout band beneath the options (or as the lead-in paragraph on the content fallback)."),
		"recommended": {typ: "string", schema: recommendedSchema,
			desc: "The recommended option(s) by label or 0-based index, instead of options[].recommended: one value, or a list to recommend several together."},
		"options": {
			typ: "array",
			desc: "2–6 options: strings (\"Label\", or \"Label | detail\") or {label, detail?}. " +
				"3–6 become numbered boxes (label ≤60 chars, detail ≤180); exactly 2, each WITH a detail, become numbered cards side by side (label ≤80, detail ≤300); 7–12, each WITH a detail, become a card grid (label ≤80, detail ≤160; 7 as 4 + 3). " +
				"Mark the recommended option with recommended: true; it gets an accent-filled Recommended badge. Mark two or more to recommend them together: each gets the badge and, with no recommendation text, the band reads \"Recommended: A and B\". Anything else renders as the recommendation plus option bullets.",
			itemStrings:    true,
			itemKeys:       decisionOptionKeys,
			itemKeySchemas: map[string]any{"recommended": map[string]any{"type": "boolean"}},
		},
		"choices":      {typ: "array", desc: "Alias for options.", itemStrings: true, itemKeys: decisionOptionKeys, itemKeySchemas: map[string]any{"recommended": map[string]any{"type": "boolean"}}},
		"alternatives": {typ: "array", desc: "Alias for options.", itemStrings: true, itemKeys: decisionOptionKeys, itemKeySchemas: map[string]any{"recommended": map[string]any{"type": "boolean"}}},
	}, compositionFields()), universalFields()),
	KindPlainList: withFields(withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"items":    {typ: "array", desc: "3–8 items: string or {lead, support?}. 3–5 with support draw as numbered ruled rows.", itemStrings: true, itemKeys: plainListItemKeys},
	}, compositionFields()), universalFields()),
	KindNextSteps: withFields(withFields(map[string]payloadField{
		"title": strField("Slide title, e.g. \"Three actions start the pilot in October\"."),
		"actions": {
			typ:         "array",
			desc:        "2–6 actions in order: strings or {action (≤90 chars), owner? (≤40), date? (≤20)}. Owner and date columns drop when no action has one; never invent them. Optional when decisions lead.",
			itemStrings: true, itemKeys: nextStepsActionKeys,
		},
		"next_steps":          {typ: "array", desc: "Alias for actions.", itemStrings: true, itemKeys: nextStepsActionKeys},
		"steps":               {typ: "array", desc: "Alias for actions.", itemStrings: true, itemKeys: nextStepsActionKeys},
		"decisions":           textList("0–5 decisions requested (≤200 chars each; \"Title — supporting line\" or {title, description} adds a line). Rendered as the numbered rows, with the actions in a band beneath, when decisions lead (see lead); else as a band under the actions."),
		"lead":                {typ: "string", enum: []string{"actions", "decisions"}, desc: "decisions: the decisions are the main element (default when there are decisions and at most one action, as many decisions as actions, or over three); actions keeps the action table first."},
		"decisions_requested": textList("Alias for decisions."),
		"asks":                textList("Alias for decisions."),
		"decisions_label":     strField("Label over the decision cards (default \"Decisions requested\"); empty hides it."),
		"actions_label":       strField("Header of the action table (default \"Action\"); empty hides it."),
		"takeaway":            strField("Optional so-what line."),
	}, compositionFields()), universalFields()),
	KindClosing: withFields(map[string]payloadField{
		"title":    strField("Closing headline."),
		"subtitle": strField("Subtitle line."),
		"contact":  strField("Byline: who to ask or where to reply."),
		"date":     strField("Byline: the next date (review, decision, deadline)."),
		"bullets":  textList("Optional closing bullets (renders a content slide)."),
		"points":   textList("Alias for bullets."),
		"variant":  variantField,
		"image":    {typ: "object", desc: "Optional picture: a path/url string or {path|url, alt}. Fills the layout's picture slot.", objectKeys: imageCaseImageKeys},
	}, universalFields()),
	KindRegions: withFields(map[string]payloadField{
		"gap":      {typ: "number", desc: "Nonnegative finite gap between regions, in points."},
		"divider":  {typ: "boolean", desc: "Draw native vertical dividers at region column seams; row-only arrangements have no column seam."},
		"title":    strField("Slide title: the one claim the regions argue together."),
		"takeaway": strField("Optional so-what line."),
		"arrangement": {typ: "string", enum: slides.RegionArrangements,
			desc: "columns (default) or rows: 2–3 regions. main_left / main_right / main_top / main_bottom: 3, first main and two adjacent. quad: 4. main_left_3 / main_top_3: 4, first main and three adjacent. tiles_over_panels: 3, first kpis and two below. size_pct sets axis shares; main defaults to60%, tiles strip30%."},
		"regions": {typ: "array", schema: regionsSchema,
			desc: "2–4 typed regions in reading order: {kind, size_pct?, heading?, source?, …kind fields}. Unset size_pct values share what the set ones leave; every region gets 15–85%."},
	}, universalFields()),
	KindBigStatement: withFields(map[string]payloadField{
		"title":     strField("Slide title."),
		"takeaway":  strField("Optional so-what line."),
		"statement": strField("The sentence, set large. ≤220 chars."),
		"context":   strField("Plain line under the sentence (not a quote attribution; use the quote kind for a person). ≤140 chars."),
		"image":     {typ: "object", desc: "Optional picture beside the statement: a path/url string or {path|url, alt}."},
	}, universalFields()),
	KindPhotoGrid: withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"items": {
			typ:      "array",
			desc:     "2–4 entries {image, heading, body?}: image is a path/url string or {path|url, alt}; heading ≤60 chars, body ≤160.",
			itemKeys: photoGridItemKeys,
		},
	}, universalFields()),
	KindPanelBars: withFields(map[string]payloadField{
		"title":      strField("Slide title."),
		"takeaway":   strField("Optional so-what line."),
		"categories": {typ: "array", itemStrings: true, desc: "2–6 row names shared by every panel (≤40 chars), drawn once down the left; each row keeps one colour across the panels."},
		"panels": {typ: "array", desc: "2–5 panels {title (the measure, ≤40), values (one number ≥0 per category, in order; bars start at zero on the panel's own scale), unit? (≤30, under the title), suffix? (≤8, on each value, e.g. \"%\"), delta? (≤10, the pill: \"+8pp\", \"2.3x\")}.",
			itemKeys: panelBarsPanelKeys, itemRequired: []string{"title", "values"},
			itemKeySchemas: map[string]any{"values": map[string]any{"type": "array", "items": map[string]any{"type": "number", "minimum": 0}}}},
	}, universalFields()),
	KindLayoutPage: withFields(withFields(map[string]payloadField{}, universalFields()), map[string]payloadField{
		"layout":   strField("Template layout, by name or id as examine_template lists it."),
		"title":    strField("Fills the layout's title box; slots.title overrides it."),
		"subtitle": strField("Fills the layout's subtitle box; slots.subtitle overrides it."),
		"takeaway": strField("Optional so-what line."),
		"slots":    {typ: "object", desc: "Boxes by placeholder id (examine_template; list_slide_kinds template: type, budget): text string (**bold** renders), list = bullets (a list inside = sub-bullets), {lead?, bullets, plain?} (plain:true = no glyphs), {path|url, alt} picture, {type, data} chart, {headers, rows} table."},
	}),
	KindStencil: withFields(map[string]payloadField{
		"title":    strField("Slide title."),
		"takeaway": strField("Optional so-what line."),
		"stencil":  strField("Stencil id from the template's stencil pack; an unknown id is refused with the available ids."),
		"values":   {typ: "object", desc: "Slot values by path: {steps:[{heading, body}]}; item counts follow the stencil's slot schema."},
	}, universalFields()),
	KindRawJSON2pptx: withFields(map[string]payloadField{
		"slide": {typ: "object", desc: "A raw json2pptx slide object (validated strictly as PresentationInput.slides[])."},
	}, universalFields()),
}

// Every kind takes a layout override (go-slide-creator-wqy69): a kind that
// lists compositions describes it with them; any other names a template layout.
// The raw escape hatch carries its layout in the slide.
func init() {
	for kind, fields := range kindPayloadFields {
		if _, has := fields["layout"]; !has && kind != KindRawJSON2pptx {
			fields["layout"] = strField("Layout override: a template layout name or id (examine_template). Else SEMANTIC_PATTERN_NOT_AVAILABLE.")
		}
		// A content kind (one with a takeaway and no subtitle of its own) takes
		// the lead line under its title (go-slide-creator-f99vp).
		if _, has := fields["takeaway"]; has && kind != KindStencil {
			if _, own := fields["subtitle"]; !own {
				fields["subtitle"] = leadLineField
				leadLineKinds[kind] = true
				if shapes := kindFieldShapes[kind]; shapes != nil {
					shapes["subtitle"] = shapeString
				}
			}
		}
	}
}

// leadLineField is the `subtitle` of a content kind: the lead line, drawn in
// the layout's subtitle box when it has one, else under the title.
var leadLineField = strField("Optional lead line under the title: one sentence or unit line (≤140 chars). Fills the layout's subtitle box, else is drawn under the title and takes its height from the body.")

// leadLineKinds are the kinds whose `subtitle` is the lead line (set by init):
// the others (title, section, closing, layout_page) already read their own.
var leadLineKinds = map[SlideKind]bool{}

// PayloadFieldNames returns the sorted payload keys a kind's compiler reads
// (excluding the "kind" discriminator), or nil for an unknown kind.
func PayloadFieldNames(k SlideKind) []string {
	fields, ok := kindPayloadFields[k]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(fields))
	for name := range fields {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// PayloadVocabulary returns every key a kind's payload can carry: its fields
// and the keys of their list entries and objects. A finding that advises an
// author of that kind may name these and no other field (go-slide-creator-micna).
func PayloadVocabulary(k SlideKind) []string {
	fields, ok := kindPayloadFields[k]
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for name, f := range fields {
		seen[name] = true
		for _, key := range f.itemKeys {
			seen[key] = true
		}
		for key := range f.itemKeySchemas {
			seen[key] = true
		}
		for _, key := range f.objectKeys {
			seen[key] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// validateUnknownFields reports payload keys (and list-entry / chart keys) the
// kind's compiler never reads. Without it such content vanishes silently.
func validateUnknownFields(path string, slide SlideSpec, s *semDiags) {
	fields, ok := kindPayloadFields[slide.Kind]
	if !ok {
		return
	}
	known := PayloadFieldNames(slide.Kind)
	for _, key := range slices.Sorted(maps.Keys(slide.Body)) {
		f, ok := fields[key]
		if !ok {
			s.unknownSlideField(path, slide.Kind, key, known)
			continue
		}
		v := slide.Body[key]
		switch {
		case f.typ == "array" && len(f.itemKeys) > 0:
			list, _ := v.([]any)
			for i, e := range list {
				m, isMap := e.(map[string]any)
				if !isMap {
					continue
				}
				for _, ik := range slices.Sorted(maps.Keys(m)) {
					if !slices.Contains(f.itemKeys, ik) {
						s.unknownField(fmt.Sprintf("%s.%s[%d].%s", path, key, i, ik), ik, slices.Sorted(slices.Values(f.itemKeys)),
							fmt.Sprintf("%s.%s entry", slide.Kind, key))
					}
				}
			}
		case f.typ == "object" && len(f.objectKeys) > 0:
			m, _ := v.(map[string]any)
			if slices.Contains(f.objectKeys, "focal_point") {
				validateImageFocalPoint(path+"."+key, m, s)
			}
			for _, ck := range slices.Sorted(maps.Keys(m)) {
				if !slices.Contains(f.objectKeys, ck) {
					s.unknownField(path+"."+key+"."+ck, ck, slices.Sorted(slices.Values(f.objectKeys)),
						fmt.Sprintf("%s.%s object", slide.Kind, key))
				}
			}
		}
	}
}

func (s *semDiags) unknownSlideField(path string, kind SlideKind, key string, known []string) {
	if kind == KindProse2Col && slices.Contains([]string{"left_title", "left_body", "right_title", "right_body"}, key) {
		s.out = append(s.out, diagnostics.Diagnostic{
			Code: diagnostics.CodeSemanticUnknownField, Path: path + "." + key, Severity: diagnostics.SeverityError,
			Message: "prose_2col reads columns with heading and paragraphs. Preserve the left and right titles as headings and the bodies as paragraphs. If columns already exists, reconcile the text before removing the flat fields.",
			Fix:     &diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"destination": "prose_columns"}},
		})
		return
	}
	if key == "chart_output" {
		s.out = append(s.out, diagnostics.Diagnostic{
			Code: diagnostics.CodeSemanticUnknownField, Path: path + ".chart_output", Severity: diagnostics.SeverityError,
			Message: "chart_output is a deck-wide setting. Set meta.chart_output to native or picture and remove the slide field. If meta.chart_output already differs, choose which setting should apply across the deck.",
			Fix:     &diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"destination": "/meta/chart_output"}},
		})
		return
	}
	if kind == KindSection && key == "subtitle" {
		s.out = append(s.out, diagnostics.Diagnostic{
			Code: diagnostics.CodeSemanticUnknownField, Path: path + ".subtitle", Severity: diagnostics.SeverityError,
			Message: "section.subtitle is unsupported and its content is DROPPED: section body slots may hold decorative numbers; use a content slide or a raw shape_grid text box",
		})
		return
	}
	s.unknownField(path+"."+key, key, known, fmt.Sprintf("%s slide", kind))
	if kind == KindLayoutPage {
		// The slide renders without the guessed key. An error here made the
		// whole render look failed although the deck was drawn, so the author
		// could not tell what was lost (go-slide-creator-8lvt3): a warning on a
		// successful result says it, and says where the content belongs.
		d := &s.out[len(s.out)-1]
		d.Severity = diagnostics.SeverityWarning
		d.Message += "; the slide was drawn without it. layout_page fills a layout's boxes by name under slots, e.g. slots: {<box name>: \"text\"} (list_slide_kinds with template lists the box names)"
		return
	}
	if inFamily(strings.ToLower(key), layoutKeyFamily) {
		// Name where the candidates are (go-slide-creator-wqy69).
		d := &s.out[len(s.out)-1]
		d.Message += "; the layout override names a template layout (list_slide_kinds template lists them), and kind layout_page fills one's boxes by name"
	}
}

// unknownField appends a SEMANTIC_UNKNOWN_FIELD finding for a key the compiler
// drops. It is never suppressed (dropping content silently is exactly what it
// guards against): an error under every advisory strictness. A close
// known key yields a rename_field fix with did_you_mean.
func (s *semDiags) unknownField(path, key string, known []string, where string) {
	d := diagnostics.Diagnostic{
		Code:     diagnostics.CodeSemanticUnknownField,
		Path:     path,
		Severity: diagnostics.SeverityError,
		Message: fmt.Sprintf("unknown field %q on %s is ignored by the compiler and its content is DROPPED; expected one of %s",
			key, where, joinQuoted(known)),
	}
	if sug := suggestKey(key, known); sug != "" {
		d.Message = fmt.Sprintf("unknown field %q on %s is ignored by the compiler and its content is DROPPED; did you mean %q?", key, where, sug)
		d.Fix = &diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"from": key, "to": sug, "did_you_mean": sug}}
	}
	s.out = append(s.out, d)
}

// closestKey returns the known key nearest to key within a small edit
// distance, or "" when nothing is close.
func closestKey(key string, known []string) string {
	limit := 2
	if len(key) >= 8 {
		limit = 3
	}
	best, _ := textdist.Within(key, known, limit)
	return best
}

func joinQuoted(keys []string) string {
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%q", k)
	}
	return out
}

// recommendedSchema is a recommendation reference: one option by name or
// 0-based index, or a list of them for a combined recommendation
// (go-slide-creator-3hcw6).
func recommendedSchema() map[string]any {
	ref := map[string]any{"type": []any{"string", "integer"}}
	return map[string]any{"oneOf": []any{
		ref,
		map[string]any{"type": "array", "minItems": 1, "items": ref},
	}}
}

// rowRefSchema is a reference to one row of a comparison: its 0-based index
// or the text of a cell in it (go-slide-creator-ptazs).
func rowRefSchema() map[string]any {
	return map[string]any{"type": []any{"string", "integer"}, "minimum": 0}
}

// pillarsFoundationSchema is the pillars foundation: one band, or a list of
// levels that are each a band or a row of cells.
func pillarsFoundationSchema() map[string]any {
	band := map[string]any{"type": "string", "maxLength": 140}
	cells := map[string]any{"type": "array", "minItems": 1, "maxItems": 5, "items": map[string]any{"type": "string", "maxLength": 40}}
	return map[string]any{"oneOf": []any{
		band,
		map[string]any{"type": "array", "minItems": 1, "maxItems": 3, "items": map[string]any{"oneOf": []any{band, cells}}},
	}}
}

// agendaCurrentSchema accepts a section title or a 1-based integer position.
func agendaCurrentSchema() map[string]any {
	return map[string]any{"type": []any{"string", "integer"}, "minimum": 1}
}

// itemPictureSchema is the compact schema of a per-item picture (a step,
// pillar or KPI): a path / url string or a {path|url, alt, fit, focal_point}
// object. It stays open, to keep the repeated item schemas small.
var itemPictureSchema = map[string]any{"type": []any{"string", "object"}}

// itemIconSchema is a bundled icon name (<name> or <set>:<name>).
var itemIconSchema = map[string]any{"type": "string"}

func imageCasePictureSchema() map[string]any {
	props := objectKeySchemas(imageCaseImageKeys)
	props["fit"] = map[string]any{"type": "string", "enum": []any{"cover", "contain"}}
	return map[string]any{"anyOf": []any{
		map[string]any{"type": "string"},
		map[string]any{"type": "object", "properties": props, "additionalProperties": false},
	}}
}
