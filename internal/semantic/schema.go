package semantic

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// schemaDialect is the JSON Schema dialect emitted by Schema.
const schemaDialect = "https://json-schema.org/draft/2020-12/schema"

// Schema returns a JSON Schema (draft 2020-12) describing the semantic DeckSpec
// authoring format. The slide kind and archetype enums, and the per-kind
// payload-field variants, are derived from the canonical registries, so the
// schema stays in sync with the code.
//
// SlideSpec is a discriminated union: each registered kind contributes a
// Slide_<kind> variant in $defs (referenced from SlideSpec.oneOf) that pins
// `kind` with const and lists exactly the payload fields that kind's compiler
// reads (canonical names plus accepted aliases, see kindPayloadFields), with
// additionalProperties:false and closed list-entry / chart object schemas. An
// unknown key is therefore schema-invalid; the validator reports the same key
// as a blocking SEMANTIC_UNKNOWN_FIELD error instead of silently dropping it.
func Schema() map[string]any {
	defs := map[string]any{
		"DeckMeta":      deckMetaSchema(),
		"SlideSpec":     slideSpecSchema(),
		"DeckStructure": deckStructureSchema(),
	}
	for name, variant := range kindVariantSchemas() {
		defs[name] = variant
	}
	return map[string]any{
		"$schema":     schemaDialect,
		"title":       "DeckSpec",
		"description": "Compact semantic deck authoring format. A DeckSpec compiles into a json2pptx PresentationInput.",
		"type":        "object",
		"properties": map[string]any{
			"meta": map[string]any{"$ref": "#/$defs/DeckMeta"},
			"slides": map[string]any{
				"type":        "array",
				"minItems":    1,
				"description": "Ordered list of semantic slides.",
				"items":       map[string]any{"$ref": "#/$defs/SlideSpec"},
			},
			"structure": map[string]any{"$ref": "#/$defs/DeckStructure"},
		},
		"oneOf": []any{
			map[string]any{"required": []any{"slides"}, "not": map[string]any{"required": []any{"structure"}}},
			map[string]any{"required": []any{"structure"}, "not": map[string]any{"required": []any{"slides"}}},
		},
		"additionalProperties": false,
		"$defs":                defs,
	}
}

// SchemaJSON returns the indented JSON encoding of Schema.
func SchemaJSON() ([]byte, error) {
	out, err := json.MarshalIndent(Schema(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal semantic schema: %w", err)
	}
	return out, nil
}

func deckMetaSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Deck-level intent and presentation context.",
		"properties": map[string]any{
			"title":    map[string]any{"type": "string", "description": "Deck title."},
			"subtitle": map[string]any{"type": "string", "description": "Optional deck subtitle."},
			"archetype": map[string]any{
				"type":        "string",
				"description": "Overall purpose of the deck.",
				"enum":        archetypeEnum(),
			},
			"template": map[string]any{"type": "string", "description": "Optional json2pptx template name."},
			"audience": map[string]any{"type": "string", "description": "Intended audience (advisory)."},
			"author":   map[string]any{"type": "string", "description": "Deck author (advisory)."},
			"date":     map[string]any{"type": "string", "description": "Free-form date string (advisory); fills chrome.footer_date when that is not set."},
			"source":   map[string]any{"type": "string", "description": "Deck default source line. Every data slide (chart, figures table, KPI) with no own source renders it; source \"\" clears it; \"Illustrative\" is accepted."},
			"viewing_mode": map[string]any{
				"type":        "string",
				"description": "Readability policy: \"present\" (default, stricter minimum text sizes) or \"read\".",
				"enum":        []any{"present", "read"},
			},
			"type_scale": map[string]any{
				"type":        "string",
				"description": "Grow sparse shape-grid text after measuring its cell: compact (off), comfortable (semantic default), or presentation (up to 80% of usable height; body 18pt, caption 14pt, KPI value 48pt caps).",
				"enum":        []any{"compact", "comfortable", "presentation"},
			},
			"accent_strategy": map[string]any{
				"type":        "string",
				"description": "Accent colour rotation across the deck.",
				"enum":        []any{"primary", "rotate", "section-keyed"},
			},
			"design_mode": map[string]any{
				"type": "string",
				"description": "\"constrained\" (default: the template owns sizes and colours) or \"free\". " +
					"Only a raw_json2pptx slide that hand-sets them needs \"free\"; otherwise it is refused as design_mode_violation.",
				"enum": []any{"constrained", "free"},
			},
			"chart_output": map[string]any{
				"type":        "string",
				"description": "\"native\" makes bar, line and pie charts editable in PowerPoint; \"picture\" (default) draws SVG pictures.",
				"enum":        []any{"picture", "native"},
			},
			"allow_placeholder_text": map[string]any{
				"type":        "boolean",
				"description": "true: lorem ipsum and sample copy are review findings, not refusals. For a template's sample deck or a round trip, never a shipped deck.",
			},
			"navigator": map[string]any{
				"type":        "boolean",
				"description": "false turns off the framework navigator drawn above the titles of slides about a pillars, cycle, process or framework item.",
			},
			"chrome": chromeSchema(),
			"required_layouts": map[string]any{
				"type": "array", "uniqueItems": true,
				"items":       map[string]any{"type": "string", "enum": stringEnum(layout.CanonicalNames())},
				"description": "Canonical layout IDs the planned deck must cover.",
			},
			"layout_map": map[string]any{
				"type":        "array",
				"description": "Kind -> template layout, once: {kind, layout, slots{slot: box id}}; examine_template drafts it.",
				"items":       map[string]any{"type": "object"},
			},
			"waivers": map[string]any{
				"type": "array",
				"description": "Storyline and advice findings this deck waives on purpose; each becomes an advisory recorded under waivers. " +
					"A non-executive archetype (sales_pitch, project_roadmap, market_analysis) already waives NO_EXECUTIVE_SUMMARY.",
				"items": map[string]any{
					"type": "object", "required": []any{"code", "reason"},
					"properties": map[string]any{
						"code":   map[string]any{"type": "string", "description": "A storyline or advice finding code; a refusal lists them."},
						"reason": map[string]any{"type": "string", "minLength": 1, "description": "Why the rule does not apply to this deck."},
					},
					"additionalProperties": false,
				},
			},
		},
		"additionalProperties": false,
	}
}

func deckStructureSchema() map[string]any {
	section := map[string]any{
		"type": "object", "required": []any{"title", "slides"},
		"properties": map[string]any{
			"title":    map[string]any{"type": "string", "minLength": 1},
			"slides":   map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/$defs/SlideSpec"}},
			"appendix": map[string]any{"type": "boolean", "description": "Back matter: the divider is unnumbered, the section is left out of auto_agenda, and its slides' tracker / crumb read \"Appendix\"."},
		},
		"additionalProperties": false,
	}
	return map[string]any{
		"type": "object", "required": []any{"sections"},
		"properties": map[string]any{
			"cover":       map[string]any{"$ref": "#/$defs/SlideSpec"},
			"auto_agenda": map[string]any{"type": "boolean"},
			"sections":    map[string]any{"type": "array", "minItems": 1, "items": section},
			"closing":     map[string]any{"$ref": "#/$defs/SlideSpec"},
		},
		"additionalProperties": false,
	}
}

// chromeSchema describes the deck furniture block: confidentiality stamp,
// client name, project code, footer date and page numbers
// (go-slide-creator-zmjs).
func chromeSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Deck chrome rendered into every slide's footer band.",
		"properties": map[string]any{
			"sticker":         map[string]any{"type": "string", "maxLength": 20, "description": "Top-right status tag: Preliminary, Illustrative, For discussion, or custom text up to20characters."},
			"confidentiality": map[string]any{"type": "string", "description": "Classification stamp, e.g. \"Strictly confidential\"."},
			"client_name":     map[string]any{"type": "string", "description": "Client or company name."},
			"project_code":    map[string]any{"type": "string", "description": "Project identifier (e.g. \"Aurora\"); rendered as \"Project <code>\" in the footer unless it already starts with \"Project\"."},
			"footer_date":     map[string]any{"type": []any{"string", "boolean"}, "description": "Date shown in the footer; defaults to meta.date. false shows no date."},
			"section_crumb":   map[string]any{"type": "boolean", "description": "Show the running section title in the footer: structure.sections, or the preceding section slide on a flat deck."},
			"tracker":         map[string]any{"type": "boolean", "description": "Set the current section name above each content slide's title (9pt accent caps). Needs sections: structure.sections or section slides."},
			"page_numbers": map[string]any{
				"type":        "object",
				"description": "Slide numbering.",
				"properties": map[string]any{
					"enabled": map[string]any{"type": "boolean", "description": "Default: true when chrome is set."},
					"format":  map[string]any{"type": "string", "description": "Supports {current} and {total}, e.g. \"{current} / {total}\"."},
					"skip":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Slide types that show no page number. Default: [\"title\", \"closing\"]."},
				},
				"additionalProperties": false,
			},
		},
		"additionalProperties": false,
	}
}

func slideSpecSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "A single semantic slide: a kind discriminator plus kind-specific payload fields.\n\n" + kindDescriptions(),
		"required":    []any{"kind"},
		"properties": map[string]any{
			"kind": map[string]any{
				"type":        "string",
				"description": "Selects the slide payload shape.",
				"enum":        kindEnum(),
			},
		},
		// Discriminated union: exactly one Slide_<kind> variant applies,
		// selected by `kind`. Each variant is closed (additionalProperties:
		// false) over the fields that kind's compiler reads, so the wrapper
		// itself stays open and defers to the variant.
		"oneOf":                kindVariantRefs(),
		"additionalProperties": true,
	}
}

// kindDefName returns the $defs key for a slide kind's payload variant.
func kindDefName(k SlideKind) string {
	return "Slide_" + string(k)
}

// kindVariantRefs returns the SlideSpec.oneOf list, one $ref per registered
// kind variant, in stable (sorted) order.
func kindVariantRefs() []any {
	kinds := AllSlideKinds()
	out := make([]any, len(kinds))
	for i, k := range kinds {
		out[i] = map[string]any{"$ref": "#/$defs/" + kindDefName(k)}
	}
	return out
}

// kindVariantSchemas builds the per-kind payload variant sub-schemas keyed by
// their $defs name, sourced from the slide-kind registry.
func kindVariantSchemas() map[string]any {
	defs := map[string]any{}
	for _, k := range AllSlideKinds() {
		if info, ok := LookupKind(k); ok {
			defs[kindDefName(k)] = kindVariantSchema(info)
		}
	}
	return defs
}

// payloadFieldSchema renders the JSON Schema for one payload field from the
// closed payload contract (kindPayloadFields): its type, an authoring hint, and
// for lists / objects the closed entry / key schema the compiler reads.
func payloadFieldSchema(f payloadField, role string) map[string]any {
	s := map[string]any{"type": f.typ}
	if f.schema != nil {
		s = f.schema()
	}
	desc := f.desc
	if role != "" {
		desc = strings.TrimSpace(role + " " + desc)
	}
	if desc != "" {
		s["description"] = desc
	}
	if f.schema != nil {
		return s
	}
	if len(f.enum) > 0 {
		s["enum"] = stringEnum(f.enum)
	}
	switch f.typ {
	case "array":
		if item := payloadItemSchema(f); item != nil {
			s["items"] = item
		}
	case "object":
		if len(f.objectKeys) > 0 {
			s["properties"] = objectKeySchemas(f.objectKeys)
			s["additionalProperties"] = false
		}
	}
	return s
}

// payloadItemSchema renders the entry schema for a list field: a string, a
// closed object over the keys the compiler reads, or either.
func payloadItemSchema(f payloadField) map[string]any {
	var obj map[string]any
	if len(f.itemKeys) > 0 {
		props := objectKeySchemas(f.itemKeys)
		// itemKeySchemas live in the package-level contract table: hand each
		// caller its own copy, because KindItemSchemaCompact folds aliases into
		// the property maps in place and would otherwise grow the shared one on
		// every call (the listing then read differently alone and in a package
		// run).
		for key, schema := range f.itemKeySchemas {
			props[key] = cloneSchemaValue(schema)
		}
		obj = map[string]any{
			"type":                 "object",
			"properties":           props,
			"additionalProperties": false,
		}
		if len(f.itemRequired) > 0 {
			obj["required"] = f.itemRequired
		}
	}
	switch {
	case f.itemStrings && obj != nil:
		return map[string]any{"anyOf": []any{map[string]any{"type": "string"}, obj}}
	case obj != nil:
		return obj
	case f.itemStrings:
		return map[string]any{"type": "string"}
	default:
		return nil
	}
}

// cloneSchemaValue deep-copies the maps and slices of a schema fragment.
func cloneSchemaValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = cloneSchemaValue(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = cloneSchemaValue(e)
		}
		return out
	case []string:
		return append([]string(nil), t...)
	default:
		return v
	}
}

// objectKeyTypes pins the JSON type of well-known entry / chart keys. Keys not
// listed are strings.
var objectKeyTypes = map[string]string{
	"items": "array", "pros": "array", "cons": "array", "bullets": "array",
	"active": "boolean", "data": "object",
	// option_matrix option scores: one per criterion, a number (Harvey 0–4)
	// or a word (half, green, "-"). They were typed string, so the kind's own
	// example ([1, 1, 3, 2]) failed its schema (go-slide-creator-ppned).
	"scores": "array", "values": "array",
}

// objectKeySchemas renders the property schemas for a closed entry / chart
// object from its key list.
func objectKeySchemas(keys []string) map[string]any {
	props := make(map[string]any, len(keys))
	for _, k := range keys {
		t, ok := objectKeyTypes[k]
		if !ok {
			t = "string"
		}
		p := map[string]any{"type": t}
		switch k {
		case "items", "pros", "cons", "bullets":
			p["items"] = map[string]any{"type": "string"}
		case "scores", "values":
			p["items"] = map[string]any{"type": []any{"number", "string"}}
		case "data":
			p = chartDataSchema()
			p["description"] = "Chart data. Bar/line/area: {categories:[…], series:[{name, values:[…]}]}. Pie/donut: {categories:[…], values:[…]}. Emphasis: highlight, sort, annotations (reference_line, callout), data_labels, orientation."
		case "value_format":
			p = chartValueFormatSchema()
		case "focal_point":
			p = imageFocalPointSchema()
		case "type":
			p["description"] = "Chart type, e.g. bar, line, pie, donut, stacked_bar, funnel (recommend_visual names the type for an intent). The \"_chart\" spellings (bar_chart, line_chart) are accepted aliases."
		}
		props[k] = p
	}
	return props
}

// kindVariantSchema renders the discriminated-union variant for one slide kind:
// a const-pinned `kind`, every payload field the kind's compiler reads (from
// kindPayloadFields) as a typed property, and required set to {kind} ∪
// RequiredFields. A required field that has registered aliases is expressed as
// required-one-of (an anyOf over the canonical name and each alias) rather than
// a flat required entry, so a spec using only an alias is schema-valid —
// matching the validator and compiler, which read the aliases interchangeably.
// additionalProperties is false: a key outside the contract would be dropped by
// the compiler, so it is schema-invalid (and a SEMANTIC_UNKNOWN_FIELD finding).
func kindVariantSchema(info KindInfo) map[string]any {
	props := map[string]any{
		"kind": map[string]any{"const": string(info.Kind)},
	}
	fields := kindPayloadFields[info.Kind]
	roles := map[string]string{}
	for _, f := range info.TypicalFields {
		roles[f] = "Typical (optional) payload field."
	}
	for canonical, aliases := range info.RequiredAliases {
		for _, a := range aliases {
			roles[a] = fmt.Sprintf("Accepted alias for the required %q field.", canonical)
		}
	}
	for _, f := range info.RequiredFields {
		roles[f] = "Required payload field."
	}
	for _, name := range PayloadFieldNames(info.Kind) {
		props[name] = payloadFieldSchema(fields[name], roles[name])
	}

	required := []any{"kind"}
	var oneOfGroups []any
	for _, f := range info.RequiredFields {
		aliases := info.RequiredAliases[f]
		if len(aliases) == 0 {
			required = append(required, f)
			continue
		}
		// required-one-of: the canonical field or any alias satisfies the
		// requirement.
		opts := []any{map[string]any{"required": []any{f}}}
		for _, a := range aliases {
			opts = append(opts, map[string]any{"required": []any{a}})
		}
		oneOfGroups = append(oneOfGroups, map[string]any{"anyOf": opts})
	}
	variant := map[string]any{
		"type":                 "object",
		"title":                string(info.Kind) + " slide",
		"description":          info.Summary,
		"required":             required,
		"properties":           props,
		"additionalProperties": false,
	}
	// Each alias group becomes its own anyOf; all groups must hold, so they are
	// combined under allOf.
	if len(oneOfGroups) > 0 {
		variant["allOf"] = oneOfGroups
	}
	return variant
}

// KindItemSchema returns the closed JSON Schema for one slide of the given kind
// (the Slide_<kind> variant), or nil for an unknown kind. list_slide_kinds
// publishes it as item_schema.
func KindItemSchema(k SlideKind) map[string]any {
	info, ok := LookupKind(k)
	if !ok {
		return nil
	}
	return refKindAliases(info, kindVariantSchema(info), "#")
}

// refKindAliases replaces each alias property whose schema only repeats its
// canonical field's (apart from the description) with a local $ref to that
// field. list_slide_kinds published every alias as a full copy — option_matrix
// carried criteria/columns and options/rows twice each, ~5KB per kind
// (go-slide-creator-ppned). The accepted payload is unchanged: the $ref
// resolves to the identical schema. An alias whose schema differs keeps its
// own copy.
func refKindAliases(info KindInfo, variant map[string]any, base string) map[string]any {
	props, _ := variant["properties"].(map[string]any)
	if props == nil {
		return variant
	}
	canonicalOf := map[string]string{}
	for canonical, aliases := range info.RequiredAliases {
		for _, a := range aliases {
			canonicalOf[a] = canonical
		}
	}
	for name, f := range kindPayloadFields[info.Kind] {
		if rest, ok := strings.CutPrefix(f.desc, "Alias for "); ok {
			if canonical, _, found := strings.Cut(rest, "."); found {
				canonicalOf[name] = canonical
			}
		}
	}
	for alias, canonical := range canonicalOf {
		aliasSchema, _ := props[alias].(map[string]any)
		canonicalSchema, _ := props[canonical].(map[string]any)
		if aliasSchema == nil || canonicalSchema == nil || !sameSchemaIgnoringDescription(aliasSchema, canonicalSchema) {
			continue
		}
		reference := map[string]any{"$ref": base + "/properties/" + canonical}
		if _, annotated := aliasSchema["description"]; annotated {
			reference["description"] = "Alias for " + canonical + "."
		}
		props[alias] = reference
	}
	return variant
}

// sameSchemaIgnoringDescription reports whether a and b are the same schema
// once their top-level descriptions are set aside.
func sameSchemaIgnoringDescription(a, b map[string]any) bool {
	strip := func(m map[string]any) map[string]any {
		out := make(map[string]any, len(m))
		for k, v := range m {
			if k != "description" {
				out[k] = v
			}
		}
		return out
	}
	return reflect.DeepEqual(strip(a), strip(b))
}

// InlineSchema returns Schema() with every local "#/$defs/..." reference
// replaced by the referenced definition and $defs / $schema removed, so the
// DeckSpec schema can be embedded as a nested property (e.g. an MCP tool's
// `spec` input) where root-relative references would not resolve.
func InlineSchema() map[string]any {
	root := Schema()
	defs, _ := root["$defs"].(map[string]any)
	out, _ := inlineRefs(root, defs).(map[string]any)
	delete(out, "$defs")
	delete(out, "$schema")
	return out
}

// CompactInlineSchema returns InlineSchema() without annotation keywords
// (description, title, examples, $comment). It keeps every structural
// constraint and supplies the meta portion used by OutlineInlineSchema.
func CompactInlineSchema() map[string]any {
	out, _ := stripAnnotations(InlineSchema(), false).(map[string]any)
	return out
}

// CompactSchemaAt keeps the schema's shared definitions and rewrites local
// references for embedding at a nested JSON-Schema path. This avoids four
// inlined copies of the complete SlideSpec union while preserving the closed
// payload contract for flat and structured slides.
func CompactSchemaAt(base string) map[string]any {
	out, _ := stripAnnotations(Schema(), false).(map[string]any)
	delete(out, "$schema")
	compactSchemaDefinitions(out)
	hoistRepeatedItemSchemas(out)
	hoistRepeatedValueSchemas(out)
	minifySchemaDefinitionNames(out)
	rewriteSchemaRefs(out, strings.TrimSuffix(base, "/"))
	return out
}

// hoistRepeatedValueSchemas shares repeated closed object-valued fields,
// including focal points and chart number formats. List entries have already
// been shared above; traversing their definitions also covers nested photos.
func hoistRepeatedValueSchemas(root map[string]any) {
	defs, _ := root["$defs"].(map[string]any)
	if defs == nil {
		return
	}
	type site struct {
		properties map[string]any
		key        string
		value      map[string]any
	}
	groups := map[string][]site{}
	var collect func(any)
	collect = func(node any) {
		switch node := node.(type) {
		case map[string]any:
			properties, _ := node["properties"].(map[string]any)
			for key, raw := range properties {
				value, _ := raw.(map[string]any)
				if value["type"] == "object" && value["additionalProperties"] == false {
					encoded, err := json.Marshal(value)
					if err == nil && len(encoded) > 120 {
						groups[string(encoded)] = append(groups[string(encoded)], site{properties, key, value})
					}
				}
			}
			for _, child := range node {
				collect(child)
			}
		case []any:
			for _, child := range node {
				collect(child)
			}
		}
	}
	collect(root)
	keys := make([]string, 0, len(groups))
	for key, sites := range groups {
		if len(sites) > 1 {
			keys = append(keys, key)
		}
	}
	// Share children before parents, retaining references inside shared parents.
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) < len(keys[j])
		}
		return keys[i] < keys[j]
	})
	for i, key := range keys {
		name := fmt.Sprintf("O%d", i)
		defs[name] = groups[key][0].value
		for _, site := range groups[key] {
			site.properties[site.key] = map[string]any{"$ref": "#/$defs/" + name}
		}
	}
}

// hoistRepeatedItemSchemas shares the closed list-entry objects that recur
// across slide kinds. Only the MCP-embedded compact schema uses these refs;
// Schema and KindItemSchema keep their readable, self-contained definitions.
func hoistRepeatedItemSchemas(root map[string]any) {
	defs, _ := root["$defs"].(map[string]any)
	if defs == nil {
		return
	}
	type site struct {
		parent map[string]any
		item   map[string]any
	}
	groups := map[string][]site{}
	collect := func(properties map[string]any) {
		for _, value := range properties {
			field, _ := value.(map[string]any)
			item, _ := field["items"].(map[string]any)
			if item == nil {
				continue
			}
			encoded, err := json.Marshal(item)
			if err == nil {
				groups[string(encoded)] = append(groups[string(encoded)], site{parent: field, item: item})
			}
		}
	}
	for _, kind := range AllSlideKinds() {
		variant, _ := defs[kindDefName(kind)].(map[string]any)
		properties, _ := variant["properties"].(map[string]any)
		collect(properties)
		if kind != KindRegions {
			continue
		}
		// A region reads the list entries of the like-named slide kind (a
		// kpis region's KPIs, a cycle region's phases): its variants share
		// those definitions instead of repeating them (go-slide-creator-53v5u).
		regions, _ := properties["regions"].(map[string]any)
		items, _ := regions["items"].(map[string]any)
		variants, _ := items["oneOf"].([]any)
		for _, v := range variants {
			region, _ := v.(map[string]any)
			regionProps, _ := region["properties"].(map[string]any)
			collect(regionProps)
		}
	}
	keys := make([]string, 0, len(groups))
	for key, sites := range groups {
		if len(sites) > 1 && len(key) > 80 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for i, key := range keys {
		name := fmt.Sprintf("I%d", i)
		sites := groups[key]
		defs[name] = sites[0].item
		for _, site := range sites {
			site.parent["items"] = map[string]any{"$ref": "#/$defs/" + name}
		}
	}
}

func minifySchemaDefinitionNames(root map[string]any) {
	defs, _ := root["$defs"].(map[string]any)
	if defs == nil {
		return
	}
	names := map[string]string{"DeckMeta": "M", "SlideSpec": "S", "DeckStructure": "T"}
	for i, kind := range AllSlideKinds() {
		names[kindDefName(kind)] = fmt.Sprintf("K%d", i)
	}
	minified := make(map[string]any, len(defs))
	for old, definition := range defs {
		name := names[old]
		if name == "" {
			name = old
		}
		minified[name] = definition
	}
	root["$defs"] = minified
	rewriteDefinitionNames(root, names)
}

func rewriteDefinitionNames(value any, names map[string]string) {
	switch typed := value.(type) {
	case map[string]any:
		if ref, ok := typed["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
			old, suffix, nested := strings.Cut(strings.TrimPrefix(ref, "#/$defs/"), "/")
			if name := names[old]; name != "" {
				reference := "#/$defs/" + name
				if nested {
					reference += "/" + suffix
				}
				typed["$ref"] = reference
			}
		}
		for _, child := range typed {
			rewriteDefinitionNames(child, names)
		}
	case []any:
		for _, child := range typed {
			rewriteDefinitionNames(child, names)
		}
	}
}

// compactSchemaDefinitions uses draft-2020-12 unevaluatedProperties at the
// SlideSpec union boundary. The full schema keeps each variant independently
// closed for readability; the nested MCP copy can state the shared object,
// kind type, and closure once while each selected variant evaluates its own
// payload fields. This preserves validation and saves enough repeated keywords
// to keep tools/list below its transport budget.
func compactSchemaDefinitions(root map[string]any) {
	defs, _ := root["$defs"].(map[string]any)
	slide, _ := defs["SlideSpec"].(map[string]any)
	if slide == nil {
		return
	}
	delete(slide, "additionalProperties")
	slide["unevaluatedProperties"] = false
	if properties, ok := slide["properties"].(map[string]any); ok {
		if kindProperty, ok := properties["kind"].(map[string]any); ok {
			// The selected oneOf variant already pins every supported kind with
			// const, so repeating the complete enum here adds bytes, not checks.
			delete(kindProperty, "enum")
		}
	}
	hoistTakeawayPlacement(slide, defs)
	hoistUniversalStrings(slide, defs)
	for _, kind := range AllSlideKinds() {
		variant, _ := defs[kindDefName(kind)].(map[string]any)
		if variant == nil {
			continue
		}
		// Alias fields share their canonical constraint in the embedded schema.
		// Keep references rooted at the variant as its definition name is minified.
		info, _ := LookupKind(kind)
		refKindAliases(info, variant, "#/$defs/"+kindDefName(kind))
		delete(variant, "type")
		delete(variant, "additionalProperties")
		if properties, ok := variant["properties"].(map[string]any); ok {
			if kindProperty, ok := properties["kind"].(map[string]any); ok {
				delete(kindProperty, "type")
			}
		}
		if required, ok := variant["required"].([]any); ok {
			filtered := required[:0]
			for _, field := range required {
				if field != "kind" {
					filtered = append(filtered, field)
				}
			}
			if len(filtered) == 0 {
				delete(variant, "required")
			} else {
				variant["required"] = filtered
			}
		}
	}
	compactRegionVariants(defs)
}

// compactRegionVariants closes the region union the way the slide union is
// closed: the object type, the fields every region carries (kind, size_pct,
// heading, source) and the closure are stated once at the union boundary, and
// each variant keeps only its own fields (go-slide-creator-53v5u). The accepted
// regions are unchanged by the compaction.
func compactRegionVariants(defs map[string]any) {
	variant, _ := defs[kindDefName(KindRegions)].(map[string]any)
	properties, _ := variant["properties"].(map[string]any)
	regions, _ := properties["regions"].(map[string]any)
	items, _ := regions["items"].(map[string]any)
	variants, _ := items["oneOf"].([]any)
	if len(variants) == 0 {
		return
	}
	common := map[string]any{}
	for name := range regionCommonFields() {
		if name == "kind" {
			continue
		}
		first, _ := variants[0].(map[string]any)
		firstProps, _ := first["properties"].(map[string]any)
		shared := firstProps[name]
		for _, v := range variants {
			region, _ := v.(map[string]any)
			regionProps, _ := region["properties"].(map[string]any)
			if !reflect.DeepEqual(regionProps[name], shared) {
				shared = nil
				break
			}
		}
		if shared != nil {
			common[name] = shared
		}
	}
	for _, v := range variants {
		region, _ := v.(map[string]any)
		regionProps, _ := region["properties"].(map[string]any)
		for name := range common {
			delete(regionProps, name)
		}
		delete(region, "type")
		delete(region, "additionalProperties")
		if required, ok := region["required"].([]any); ok {
			filtered := required[:0]
			for _, field := range required {
				if field != "kind" {
					filtered = append(filtered, field)
				}
			}
			if len(filtered) == 0 {
				delete(region, "required")
			} else {
				region["required"] = filtered
			}
		}
	}
	items["type"] = "object"
	items["properties"] = common
	items["required"] = []any{"kind"}
	items["unevaluatedProperties"] = false
}

func rewriteSchemaRefs(value any, base string) {
	switch typed := value.(type) {
	case map[string]any:
		if ref, ok := typed["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
			typed["$ref"] = base + "/$defs/" + strings.TrimPrefix(ref, "#/$defs/")
		}
		for _, child := range typed {
			rewriteSchemaRefs(child, base)
		}
	case []any:
		for _, child := range typed {
			rewriteSchemaRefs(child, base)
		}
	}
}

func stringEnum(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

// OutlineInlineSchema returns the DeckSpec's SHAPE without the per-kind payload
// contracts: meta as it is, and slides as an array of objects whose `kind` is
// the registered enum, open to whatever fields that kind takes.
//
// It exists because the full closed schema is 17KB and was embedded in FOUR
// tools — twice in the core listing alone — while saying the same thing each
// time (go-slide-creator-uhaq). The full contract stays on validate_deck_spec,
// the tool the workflow already says to call before rendering, and the other
// three carry this outline plus the pointer to list_slide_kinds. An unknown
// payload field is still rejected: that check is the compiler's
// (SEMANTIC_UNKNOWN_FIELD), not the input schema's.
func OutlineInlineSchema() map[string]any {
	full := CompactInlineSchema()
	meta := map[string]any{"type": "object"}
	if props, ok := full["properties"].(map[string]any); ok {
		if m, ok := props["meta"].(map[string]any); ok {
			meta = m
		}
	}
	slide := slideOutlineSchema()
	structure := map[string]any{
		"type": "object", "required": []any{"sections"},
		"properties": map[string]any{
			"auto_agenda": map[string]any{"type": "boolean"},
			"sections":    map[string]any{"type": "array", "minItems": 1},
		},
	}
	return map[string]any{
		"type": "object",
		"oneOf": []any{
			map[string]any{"required": []any{"slides"}, "not": map[string]any{"required": []any{"structure"}}},
			map[string]any{"required": []any{"structure"}, "not": map[string]any{"required": []any{"slides"}}},
		},
		"properties": map[string]any{
			"meta": meta,
			"slides": map[string]any{
				"type": "array", "minItems": 1, "items": slide,
			},
			"structure": structure,
		},
	}
}

func slideOutlineSchema() map[string]any {
	return slideKindShapeSchema(true)
}

func slideKindShapeSchema(withEnum bool) map[string]any {
	kinds := AllSlideKinds()
	enum := make([]any, 0, len(kinds))
	for _, k := range kinds {
		enum = append(enum, string(k))
	}
	kind := map[string]any{"type": "string"}
	if withEnum {
		kind["enum"] = enum
	}
	return map[string]any{
		"type":     "object",
		"required": []any{"kind"},
		"properties": map[string]any{
			"kind": kind,
		},
	}
}

// stripAnnotations drops annotation keywords from schema objects. inProps
// marks a "properties" map, whose keys are field names (a field may itself be
// called "title" or "description") and must be kept.
func stripAnnotations(v any, inProps bool) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			if !inProps {
				switch k {
				case "description", "title", "examples", "$comment":
					continue
				}
			}
			out[k] = stripAnnotations(e, !inProps && (k == "properties" || k == "patternProperties"))
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = stripAnnotations(e, false)
		}
		return out
	default:
		return v
	}
}

func inlineRefs(v any, defs map[string]any) any {
	switch t := v.(type) {
	case map[string]any:
		if ref, ok := t["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
			if def, ok := defs[strings.TrimPrefix(ref, "#/$defs/")]; ok {
				return inlineRefs(def, defs)
			}
		}
		out := make(map[string]any, len(t))
		for k, e := range t {
			if k == "$defs" {
				continue
			}
			out[k] = inlineRefs(e, defs)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = inlineRefs(e, defs)
		}
		return out
	default:
		return v
	}
}

func kindEnum() []any {
	kinds := AllSlideKinds()
	out := make([]any, len(kinds))
	for i, k := range kinds {
		out[i] = string(k)
	}
	return out
}

func archetypeEnum() []any {
	arches := AllArchetypes()
	out := make([]any, len(arches))
	for i, a := range arches {
		out[i] = string(a)
	}
	return out
}

// kindDescriptions renders a per-kind summary block for the SlideSpec schema
// description, sourced from the kind registry.
func kindDescriptions() string {
	var b strings.Builder
	b.WriteString("Slide kinds:\n")
	for _, k := range AllSlideKinds() {
		if info, ok := LookupKind(k); ok {
			fmt.Fprintf(&b, "- %s: %s\n", k, info.Summary)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// hoistUniversalStrings states the plain string fields every kind carries
// (id, notes, sticker) once on the slide union instead of once per kind. A
// name is hoisted only when every kind lists it as a string (a variant that
// narrows it, e.g. with maxLength, keeps that narrowing), so the embedded schema
// accepts and rejects exactly what it did before; it costs the embedded
// schema about 4 KB less than sixty copies.
func hoistUniversalStrings(slide, defs map[string]any) {
	properties, _ := slide["properties"].(map[string]any)
	if properties == nil {
		return
	}
	for _, name := range []string{"id", "notes", "sticker", "source"} {
		var sites []map[string]any
		ok := true
		for _, kind := range AllSlideKinds() {
			variant, _ := defs[kindDefName(kind)].(map[string]any)
			variantProps, _ := variant["properties"].(map[string]any)
			prop, _ := variantProps[name].(map[string]any)
			if prop["type"] != "string" {
				ok = false
				break
			}
			sites = append(sites, variantProps)
		}
		if !ok || len(sites) == 0 {
			continue
		}
		for _, variantProps := range sites {
			// A variant that narrows the string (maxLength) keeps its own
			// property; both apply, so the narrowing still holds.
			if prop, _ := variantProps[name].(map[string]any); len(prop) == 1 {
				delete(variantProps, name)
			}
		}
		properties[name] = map[string]any{"type": "string"}
	}
}

// hoistTakeawayPlacement states takeaway_placement once on the slide union
// instead of once per kind: nearly every kind reads it, and fifty copies of
// the enum cost the embedded schema about 3 KB. The shared property lists
// every placement, so the embedded schema is looser than a variant's own
// (annotation on a kind with no chart passes it); semantic validation still
// reports that as SEMANTIC_TAKEAWAY_PLACEMENT with the placements the slide
// takes, and the field on a kind that reads no takeaway as an unknown field.
func hoistTakeawayPlacement(slide, defs map[string]any) {
	properties, _ := slide["properties"].(map[string]any)
	if properties == nil {
		return
	}
	hoisted := false
	for _, kind := range AllSlideKinds() {
		variant, _ := defs[kindDefName(kind)].(map[string]any)
		variantProps, _ := variant["properties"].(map[string]any)
		if _, ok := variantProps["takeaway_placement"]; ok {
			delete(variantProps, "takeaway_placement")
			hoisted = true
		}
	}
	if hoisted {
		placements := make([]any, len(slides.TakeawayPlacements))
		for i, p := range slides.TakeawayPlacements {
			placements[i] = p
		}
		properties["takeaway_placement"] = map[string]any{"enum": placements}
	}
}
