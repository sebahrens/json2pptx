package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// get_input_schema — returns the authoritative JSON Schema for PresentationInput
// ---------------------------------------------------------------------------

// inputSchemaResponse is the JSON envelope for get_input_schema.
type inputSchemaResponse struct {
	Digest      string         `json:"digest"`
	NotModified bool           `json:"not_modified,omitempty"`
	Schema      map[string]any `json:"schema,omitempty"`
}

func mcpGetInputSchemaTool() mcp.Tool {
	return mcp.NewTool("get_input_schema",
		mcp.WithDescription(`Returns the authoritative JSON Schema for the PresentationInput object accepted by generate_presentation and validate_input.

Includes all nested types (SlideInput, ContentInput, ShapeGridInput, PatternInput, etc.) as $defs, with inline enum values and x-field-scope annotations (deck, slide, content, shape) indicating where each field belongs in the hierarchy.

Use this to discover field names, types, allowed values, and correct nesting — eliminates field-scope confusion (e.g., putting contrast_check on content instead of slide).

Supports digest-based caching: pass a previous digest to get a not_modified response when the schema hasn't changed.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaGetInputSchema)),
		mcp.WithString("digest",
			mcp.Description("Digest from a previous get_input_schema response. If it matches the current schema, a not_modified response is returned instead of the full schema."),
		),
	)
}

func handleGetInputSchema(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	schema := buildInputSchema()
	digest := computeInputSchemaDigest(schema)

	// If the caller already has this digest, return a short not_modified response.
	if d, err := request.RequireString("digest"); err == nil && d == digest {
		resp := inputSchemaResponse{
			Digest:      digest,
			NotModified: true,
		}
		return mcpOK(ctx, resp)
	}

	resp := inputSchemaResponse{
		Digest: digest,
		Schema: schema,
	}
	return mcpOK(ctx, resp)
}

// computeInputSchemaDigest returns a short hex digest of the serialized schema.
func computeInputSchemaDigest(schema map[string]any) string {
	data, _ := json.Marshal(schema)
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])[:16]
}

// ---------------------------------------------------------------------------
// Schema builder — reflection-based with field_scope and enum annotations
// ---------------------------------------------------------------------------

// fieldScopeMap defines which struct fields belong to which scope level.
// Only non-obvious or top-level fields need explicit annotation; nested
// structs inherit their parent's scope by context.
var fieldScopeMap = map[string]map[string]string{
	"PresentationInput": {
		"template":               "deck",
		"template_path":          "deck",
		"output_filename":        "deck",
		"design_mode":            "deck",
		"accent_strategy":        "deck",
		"viewing_mode":           "deck",
		"type_scale":             "deck",
		"chart_output":           "deck",
		"allow_placeholder_text": "deck",
		"footer":                 "deck",
		"chrome":                 "deck",
		"theme_override":         "deck",
		"defaults":               "deck",
		"grid":                   "deck",
		"structure":              "deck",
		"slides":                 "deck",
	},
	"SlideInput": {
		"layout_id":          "slide",
		"slide_type":         "slide",
		"eyebrow":            "slide",
		"byline":             "slide",
		"cover_accent":       "slide",
		"section_line":       "slide",
		"subtitle":           "slide",
		"background":         "slide",
		"content":            "slide",
		"shape_grid":         "slide",
		"pattern":            "slide",
		"compose":            "slide",
		"stencil":            "slide",
		"speaker_notes":      "slide",
		"source":             "slide",
		"takeaway":           "slide",
		"takeaway_placement": "slide",
		"transition":         "slide",
		"transition_speed":   "slide",
		"build":              "slide",
		"contrast_check":     "slide",
		"section_title":      "slide",
		"section_number":     "slide",
		"appendix":           "slide",
	},
	"SplitSlideInput": {
		"type":  "slide",
		"base":  "slide",
		"split": "slide",
	},
	"SplitConfig": {
		"by":             "split",
		"group_size":     "split",
		"title_suffix":   "split",
		"repeat_headers": "split",
	},
	"ContentInput": {
		"placeholder_id":         "content",
		"type":                   "content",
		"value":                  "content",
		"text_value":             "content",
		"bullets_value":          "content",
		"body_and_bullets_value": "content",
		"body_and_lead_value":    "content",
		"bullet_groups_value":    "content",
		"table_value":            "content",
		"chart_value":            "content",
		"diagram_value":          "content",
		"image_value":            "content",
		"font_size":              "content",
	},
	"ShapeSpecInput": {
		"geometry":    "shape",
		"fill":        "shape",
		"line":        "shape",
		"text":        "shape",
		"rotation":    "shape",
		"adjustments": "shape",
		"flip_h":      "shape",
	},
}

// enumMap defines inline enum values for specific struct fields.
//
// Slide- and deck-level field vocabularies come from enums.go (the canonical
// source consumed by the validator, capabilities, and docs). Schema-only
// vocabularies (connector style/dash, compose direction, split_slide type
// and by) stay inline because they describe shapes peculiar to the JSON
// envelope, not slide-level enums published across surfaces.
var enumMap = map[string]map[string][]string{
	"PresentationInput": {
		"design_mode":     canonicalDesignModes,
		"accent_strategy": canonicalAccentStrategies,
		"viewing_mode":    canonicalViewingModes,
		"type_scale":      canonicalTypeScales,
		"chart_output":    canonicalChartOutputs,
	},
	"SlideInput": {
		"slide_type":         canonicalSlideTypes,
		"transition":         canonicalTransitions(),
		"transition_speed":   canonicalTransitionSpeeds,
		"build":              canonicalBuilds,
		"takeaway_placement": canonicalTakeawayPlacements,
	},
	"ShapeGridInput": {
		"type_scale": canonicalTypeScales,
	},
	"ShapeSpecInput": {
		"type_scale": canonicalTypeScales,
	},
	"ContentInput": {
		// Content types include "chart" because the contentTypeDiscriminator
		// allOf branches pair type:"chart" with chart_value; the engine still
		// accepts that branch. Capabilities advertises the slimmer
		// generator.AllContentTypes() — alignment of these two surfaces is
		// tracked as a separate task.
		"type": deckinput.ContentTypes(),
	},
	"GridImageInput": {
		"geometry": {"rect", "ellipse"},
		"fit":      {"cover", "contain"},
	},
	"ImageInput": {"fit": generator.ValidImageFits()},
	"BackgroundInput": {
		"fit": canonicalBackgroundFits,
	},
	"GridRowInput": {
		"rule": {"above", "below", "both", "sides"},
	},
	"ConnectorSpecInput": {
		"style": {"arrow", "line"},
		"dash":  {"solid", "dash", "dot", "lgDash", "dashDot"},
		"head":  {"sm", "med", "lg"},
	},
	"ComposeInput": {
		"direction": {"vertical", "horizontal"},
	},
	"SplitSlideInput": {
		"type": {"split_slide"},
	},
	"ValueFormatSpec": {
		"style":       {"plain", "compact", "percent", "currency"},
		"input_scale": {"auto", "fraction", "percentage_points"},
	},
	"SplitConfig": {
		"by": {"table.rows"},
	},
	"TableStyleInput": {
		"borders": {"all", "horizontal", "vertical", "outer", "none"},
	},
}

// propertyOverrides allows specific (typeName, jsonName) pairs to replace the
// reflection-derived property schema wholesale. Use for fields that need
// discriminator-style oneOf branches or other shapes reflection cannot infer.
var propertyOverrides = map[string]map[string]map[string]any{
	"ContentInput":   {"heading": {"type": "string", "maxLength": deckinput.MaxHeadingRunes}},
	"ChromeInput":    {"sticker": {"type": "string", "maxLength": 20}},
	"SegmentInput":   {"size": {"type": "string", "enum": []any{"content"}}, "heading": {"type": "string", "maxLength": deckinput.MaxHeadingRunes}, "caption": {"type": "string", "maxLength": 120}},
	"ShapeGridInput": {"col_rule": {"oneOf": []any{map[string]any{"type": "string", "enum": []any{"all"}}, map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0}}}}},
	"ChartSpec": {
		// go-slide-creator-sdxii: a single-series bar chart paints its bars
		// neutral and only the highlighted ones in accent1.
		"highlight": {
			"type":        "array",
			"description": "Bars a single-series bar chart paints in accent1; every other bar is neutral (dk1 at 38%). Each entry is a 0-based category index or a category name. Omit it and a time series (years, quarters, months) accents its last bar, any other chart its largest; [] accents none. Ignored by multi-series charts.",
			"items": map[string]any{
				"oneOf": []any{
					map[string]any{"type": "integer", "minimum": 0},
					map[string]any{"type": "string"},
				},
			},
		},
	},
	"SlideInput": {
		"sticker": {"type": "string", "maxLength": 20},
		// slide_type is a HINT for layout auto-selection; layout_id PINS a
		// layout. "closing" (and "quote", "agenda", "image-left", …) are
		// canonical LAYOUT names, so they belong in layout_id — which the
		// schema had no way of saying, and the UNKNOWN_ENUM only listed the
		// nine slide types (go-slide-creator-ejh5u).
		"slide_type": {
			"type":        "string",
			"description": "Hint for layout auto-selection. NOT the same vocabulary as layout_id: a canonical layout name such as \"closing\", \"quote\", \"agenda\" or \"image-left\" pins a layout and belongs in layout_id (call list_templates for the template's canonical_layout_ids). Passing one here is reported as UNKNOWN_ENUM with a rename_field fix pointing at layout_id.",
		},
		// go-slide-creator-7ldh9: per-divider override of the automatic
		// chapter number.
		"section_number": {
			"description": "Section dividers only. false suppresses the automatic chapter number (the divider is not counted); a short label (≤4 chars, e.g. \"A\", \"02\") renders verbatim, and a numeric label restarts the count from it. Omitted, dividers titled Appendix / Backup / Annex / Q&A / Questions / Thank you are unnumbered and the rest are numbered 01, 02, …",
			"oneOf": []any{
				map[string]any{"type": "boolean"},
				map[string]any{"type": "string", "minLength": 1, "maxLength": 4},
			},
		},
		// go-slide-creator-khzni: appendix back matter page numbering.
		"appendix": {
			"type":        "boolean",
			"description": "Section dividers only. true opens appendix back matter: the slides after it (up to the next ordinary divider) show page labels A1, A2, … instead of continuing the main deck's numbers, and are exempt from the deck-rhythm checks. Dividers titled Appendix / Backup / Annex, or a single-letter section_number such as \"A\" after numbered chapters, open back matter without it.",
		},
	},
	"PresentationInput": {
		"slides": {
			"type":        "array",
			"description": "Ordered list of slides. Each item is either a regular SlideInput or a SplitSlideInput envelope (discriminated by the optional \"type\": \"split_slide\" field). split_slide expands at parse time into N regular slides by windowing a base slide's table rows across pages.",
			"items": map[string]any{
				"oneOf": []any{
					map[string]any{
						"title":       "split_slide",
						"description": "Declarative envelope that windows a table-bearing slide across N pages. Discriminator: type == \"split_slide\".",
						"$ref":        "#/$defs/SplitSlideInput",
					},
					map[string]any{
						"title":       "regular_slide",
						"description": "Standard slide. Must NOT set type to \"split_slide\".",
						"$ref":        "#/$defs/SlideInput",
					},
				},
			},
		},
	},
}

// typeOverrides applies whole-object schema additions to specific $defs
// entries (descriptions, type-level anyOf/allOf/oneOf constraints). These
// express semantics that reflection cannot infer, like required-alternative
// groups or mutually exclusive branches.
var typeOverrides = map[string]map[string]any{
	"SlideInput": {
		"description": "A regular slide. For table-windowing slides, use the SplitSlideInput branch of slides[] instead.\n\nAlternatives:\n- layout_id (pins a specific template layout) OR slide_type (hint for auto-selection) — at least one is required.\n- pattern, shape_grid, compose — at most one of these visual-envelope fields may be set (mutually exclusive). content[] may coexist with any of them or stand alone.",
		"anyOf": []any{
			map[string]any{"required": []any{"layout_id"}},
			map[string]any{"required": []any{"slide_type"}},
		},
		"allOf": []any{
			map[string]any{"not": map[string]any{"required": []any{"pattern", "shape_grid"}}},
			map[string]any{"not": map[string]any{"required": []any{"pattern", "compose"}}},
			map[string]any{"not": map[string]any{"required": []any{"shape_grid", "compose"}}},
		},
	},
	"SplitSlideInput": {
		"description": "Declarative envelope that expands into N regular slides by windowing the base slide's table rows. Only \"table.rows\" splitting is supported. Use this for the one painful case — large tables that need identical chrome (title, headers, footer) repeated on each page. For heterogeneous multi-slide narratives, author sibling SlideInput entries directly.",
	},
	"SplitConfig": {
		"description": "Configures how a split_slide base table is windowed across pages.",
	},
	"ContentInput": contentInputOverride(),
	"ValueFormatSpec": {
		"description": "One number format for a chart, applied to the value-axis ticks, the data labels and any in-mark label alike. Omit it and the renderer picks: grouped digits with enough decimals to keep the labels distinct, switching to compact notation on a value axis once the numbers pass 9,999.",
	},
}

// contentTypeDiscriminator pairs each ContentInput "type" enum value with the
// typed *_value field that must accompany it. Keep these aligned with the
// ContentInput struct definition in json_schema.go and the enum in enumMap.
var contentTypeDiscriminator = []struct {
	typeName string
	valueKey string
}{
	{"text", "text_value"},
	{"bullets", "bullets_value"},
	{"body_and_bullets", "body_and_bullets_value"},
	{"body_and_lead", "body_and_lead_value"},
	{"bullet_groups", "bullet_groups_value"},
	{"table", "table_value"},
	{"chart", "chart_value"},
	{"diagram", "diagram_value"},
	{"image", "image_value"},
}

// contentInputOverride builds the type-level schema constraints that encode
// the ContentInput discriminator rules: for each "type" value, the matching
// typed *_value field is required and the other typed *_value fields are
// forbidden. The legacy "value" (json.RawMessage) field is intentionally
// left unconstrained for backward compatibility.
func contentInputOverride() map[string]any {
	allValueKeys := make([]string, 0, len(contentTypeDiscriminator))
	for _, e := range contentTypeDiscriminator {
		allValueKeys = append(allValueKeys, e.valueKey)
	}

	branches := make([]any, 0, len(contentTypeDiscriminator))
	for _, e := range contentTypeDiscriminator {
		forbidden := map[string]any{}
		for _, k := range allValueKeys {
			if k == e.valueKey {
				continue
			}
			// JSON Schema draft 2020-12: a property schema of `false`
			// rejects any value, which forbids the property entirely
			// when it is present in the instance.
			forbidden[k] = false
		}
		branch := map[string]any{
			"if": map[string]any{
				"properties": map[string]any{
					"type": map[string]any{"const": e.typeName},
				},
				"required": []any{"type"},
			},
			"then": map[string]any{
				"required":   []any{e.valueKey},
				"properties": forbidden,
			},
		}
		branches = append(branches, branch)
	}
	return map[string]any{
		"description": "Discriminated content item. The \"type\" field selects which typed *_value field must be set: type \"text\" requires text_value (and forbids bullets_value, table_value, etc.); type \"bullets\" requires bullets_value; and so on for body_and_bullets, body_and_lead, bullet_groups, table, chart, diagram, image. The legacy \"value\" (raw JSON) field is still accepted for backward compatibility and is unconstrained by the discriminator.",
		"allOf":       branches,
	}
}

// buildInputSchema builds a complete JSON Schema for PresentationInput
// with all nested types as $defs.
func buildInputSchema() map[string]any {
	defs := map[string]any{}

	// Register all types that should appear as $defs.
	typeRegistry := []struct {
		name string
		typ  reflect.Type
	}{
		{"PresentationInput", reflect.TypeOf(PresentationInput{})},
		{"SlideInput", reflect.TypeOf(SlideInput{})},
		{"SplitSlideInput", reflect.TypeOf(SplitSlideInput{})},
		{"SplitConfig", reflect.TypeOf(SplitConfig{})},
		{"ContentInput", reflect.TypeOf(ContentInput{})},
		{"BackgroundInput", reflect.TypeOf(BackgroundInput{})},
		{"BackgroundOverlayInput", reflect.TypeOf(BackgroundOverlayInput{})},
		{"ChromeInput", reflect.TypeOf(ChromeInput{})},
		{"PageNumbersInput", reflect.TypeOf(PageNumbersInput{})},
		{"StructureInput", reflect.TypeOf(StructureInput{})},
		{"SectionInput", reflect.TypeOf(SectionInput{})},
		{"DefaultsInput", reflect.TypeOf(DefaultsInput{})},
		{"GridConfig", reflect.TypeOf(GridConfig{})},
		{"ThemeInput", reflect.TypeOf(ThemeInput{})},
		{"JSONFooter", reflect.TypeOf(JSONFooter{})},
		{"PatternInput", reflect.TypeOf(PatternInput{})},
		{"ComposeInput", reflect.TypeOf(ComposeInput{})},
		{"SegmentInput", reflect.TypeOf(SegmentInput{})},
		{"BodyAndBulletsInput", reflect.TypeOf(BodyAndBulletsInput{})},
		{"BodyAndLeadInput", reflect.TypeOf(BodyAndLeadInput{})},
		{"BulletGroupsInput", reflect.TypeOf(BulletGroupsInput{})},
		{"BulletGroupInput", reflect.TypeOf(BulletGroupInput{})},
		{"ImageInput", reflect.TypeOf(ImageInput{})},
		{"ImageFocalPoint", reflect.TypeOf(types.ImageFocalPoint{})},
		{"ShapeGridInput", reflect.TypeOf(jsonschema.ShapeGridInput{})},
		{"GridBoundsInput", reflect.TypeOf(jsonschema.GridBoundsInput{})},
		{"GridRowInput", reflect.TypeOf(jsonschema.GridRowInput{})},
		{"GridCellInput", reflect.TypeOf(jsonschema.GridCellInput{})},
		{"LayerInput", reflect.TypeOf(jsonschema.LayerInput{})},
		{"LayerFrameInput", reflect.TypeOf(jsonschema.LayerFrameInput{})},
		{"ConnectorSpecInput", reflect.TypeOf(jsonschema.ConnectorSpecInput{})},
		{"AccentBarInput", reflect.TypeOf(jsonschema.AccentBarInput{})},
		{"GridImageInput", reflect.TypeOf(jsonschema.GridImageInput{})},
		{"GridOverlayInput", reflect.TypeOf(jsonschema.GridOverlayInput{})},
		{"GridImageTextInput", reflect.TypeOf(jsonschema.GridImageTextInput{})},
		{"IconInput", reflect.TypeOf(jsonschema.IconInput{})},
		{"ShapeSpecInput", reflect.TypeOf(jsonschema.ShapeSpecInput{})},
		{"ShapeFillInput", reflect.TypeOf(jsonschema.ShapeFillInput{})},
		{"TableInput", reflect.TypeOf(jsonschema.TableInput{})},
		{"TableCellInput", reflect.TypeOf(jsonschema.TableCellInput{})},
		{"TableStyleInput", reflect.TypeOf(jsonschema.TableStyleInput{})},
		{"PatternCallout", reflect.TypeOf(patterns.PatternCallout{})},
		{"BannerSpec", reflect.TypeOf(patterns.BannerSpec{})},
		{"ChartSpec", reflect.TypeOf(types.ChartSpec{})}, //nolint:staticcheck // ChartSpec is deprecated but still part of the input contract
		{"DiagramSpec", reflect.TypeOf(types.DiagramSpec{})},
		// The style blocks were published as a bare {"type":"object"}, so the
		// keys that work were invisible and the ones that do not went
		// unreported (go-slide-creator-z72f).
		{"ChartStyle", reflect.TypeOf(types.ChartStyle{})},
		{"ChartStyleOverrides", reflect.TypeOf(types.ChartStyleOverrides{})},
		// value_format published as a bare {"type":"object"} would hide the four
		// keys that work and let a typo through additionalProperties
		// (go-slide-creator-e2ck9).
		{"ValueFormatSpec", reflect.TypeOf(types.ValueFormatSpec{})},
	}

	for _, entry := range typeRegistry {
		defs[entry.name] = reflectStructSchema(entry.name, entry.typ)
	}
	defs["ImageFocalPoint"] = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"x", "y"}, "properties": map[string]any{
		"x": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "y": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
	}}

	if tableDef, ok := defs["TableInput"].(map[string]any); ok {
		if props, ok := tableDef["properties"].(map[string]any); ok {
			props["column_widths"] = map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "number", "exclusiveMinimum": 0}, "description": "Positive relative column widths, one per header."}
		}
	}

	// Apply type-level overrides (descriptions, anyOf/allOf/oneOf constraints).
	for typeName, overrides := range typeOverrides {
		def, ok := defs[typeName].(map[string]any)
		if !ok {
			continue
		}
		for k, v := range overrides {
			def[k] = v
		}
	}

	applyFieldDescriptions(defs)

	// Root schema references PresentationInput.
	return map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"title":       "PresentationInput",
		"description": "JSON input schema for generate_presentation and validate_input. Field annotations include x-field-scope (deck/slide/content/shape) and enum values.",
		"$ref":        "#/$defs/PresentationInput",
		"$defs":       defs,
	}
}

// reflectStructSchema generates a JSON Schema object for a Go struct type.
func reflectStructSchema(typeName string, t reflect.Type) map[string]any { //nolint:gocognit // one branch per reflect.Kind, kept together
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return map[string]any{"type": "object"}
	}

	properties := map[string]any{}
	var required []string

	scopes := fieldScopeMap[typeName]
	enums := enumMap[typeName]
	overrides := propertyOverrides[typeName]

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}

		parts := strings.Split(tag, ",")
		jsonName := parts[0]
		if jsonName == "" {
			continue
		}

		isOmitempty := false
		for _, p := range parts[1:] {
			if p == "omitempty" {
				isOmitempty = true
			}
		}

		var prop map[string]any
		if overrides != nil {
			if ov, ok := overrides[jsonName]; ok {
				// Clone to avoid mutating the shared override map.
				prop = make(map[string]any, len(ov))
				for k, v := range ov {
					prop[k] = v
				}
			}
		}
		if prop == nil {
			prop = reflectFieldSchema(f.Type)
		}

		// Add field_scope annotation (preserve override if it set one).
		if scopes != nil {
			if scope, ok := scopes[jsonName]; ok {
				if _, exists := prop["x-field-scope"]; !exists {
					prop["x-field-scope"] = scope
				}
			}
		}

		// Add enum annotation.
		if enums != nil {
			if vals, ok := enums[jsonName]; ok {
				if _, exists := prop["enum"]; !exists {
					prop["enum"] = vals
				}
			}
		}

		// Add description from struct tag if available.
		if desc := extractDescription(f); desc != "" {
			if _, exists := prop["description"]; !exists {
				prop["description"] = desc
			}
		}

		properties[jsonName] = prop

		// Fields without omitempty are required.
		if !isOmitempty {
			required = append(required, jsonName)
		}
	}

	sort.Strings(required)

	result := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		result["required"] = required
	}
	return result
}

// reflectFieldSchema maps a Go type to a JSON Schema type descriptor.
// For known struct types, it emits a $ref to $defs.
func reflectFieldSchema(t reflect.Type) map[string]any {
	// Unwrap pointer.
	isPtr := false
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
		isPtr = true
	}

	// Special case: json.RawMessage is untyped JSON.
	if t == reflect.TypeOf(json.RawMessage{}) {
		return map[string]any{}
	}

	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		if isPtr {
			return map[string]any{"type": "boolean"}
		}
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice:
		items := reflectFieldSchema(t.Elem())
		return map[string]any{
			"type":  "array",
			"items": items,
		}
	case reflect.Map:
		if t.Key().Kind() == reflect.String {
			values := reflectFieldSchema(t.Elem())
			return map[string]any{
				"type":                 "object",
				"additionalProperties": values,
			}
		}
		return map[string]any{"type": "object"}
	case reflect.Struct:
		ref := knownTypeRef(t)
		if ref != "" {
			return map[string]any{"$ref": ref}
		}
		// Inline unknown structs.
		return map[string]any{"type": "object"}
	case reflect.Interface:
		return map[string]any{}
	default:
		return map[string]any{}
	}
}

// knownTypeRef returns a $ref path if the type matches a registered $defs entry.
var knownTypeRefMap = map[reflect.Type]string{
	reflect.TypeOf(PresentationInput{}):             "#/$defs/PresentationInput",
	reflect.TypeOf(SlideInput{}):                    "#/$defs/SlideInput",
	reflect.TypeOf(SplitSlideInput{}):               "#/$defs/SplitSlideInput",
	reflect.TypeOf(SplitConfig{}):                   "#/$defs/SplitConfig",
	reflect.TypeOf(ContentInput{}):                  "#/$defs/ContentInput",
	reflect.TypeOf(BackgroundInput{}):               "#/$defs/BackgroundInput",
	reflect.TypeOf(BackgroundOverlayInput{}):        "#/$defs/BackgroundOverlayInput",
	reflect.TypeOf(ChromeInput{}):                   "#/$defs/ChromeInput",
	reflect.TypeOf(PageNumbersInput{}):              "#/$defs/PageNumbersInput",
	reflect.TypeOf(StructureInput{}):                "#/$defs/StructureInput",
	reflect.TypeOf(SectionInput{}):                  "#/$defs/SectionInput",
	reflect.TypeOf(DefaultsInput{}):                 "#/$defs/DefaultsInput",
	reflect.TypeOf(GridConfig{}):                    "#/$defs/GridConfig",
	reflect.TypeOf(ThemeInput{}):                    "#/$defs/ThemeInput",
	reflect.TypeOf(JSONFooter{}):                    "#/$defs/JSONFooter",
	reflect.TypeOf(PatternInput{}):                  "#/$defs/PatternInput",
	reflect.TypeOf(ComposeInput{}):                  "#/$defs/ComposeInput",
	reflect.TypeOf(SegmentInput{}):                  "#/$defs/SegmentInput",
	reflect.TypeOf(BodyAndBulletsInput{}):           "#/$defs/BodyAndBulletsInput",
	reflect.TypeOf(BodyAndLeadInput{}):              "#/$defs/BodyAndLeadInput",
	reflect.TypeOf(BulletGroupsInput{}):             "#/$defs/BulletGroupsInput",
	reflect.TypeOf(BulletGroupInput{}):              "#/$defs/BulletGroupInput",
	reflect.TypeOf(ImageInput{}):                    "#/$defs/ImageInput",
	reflect.TypeOf(types.ImageFocalPoint{}):         "#/$defs/ImageFocalPoint",
	reflect.TypeOf(jsonschema.ShapeGridInput{}):     "#/$defs/ShapeGridInput",
	reflect.TypeOf(jsonschema.GridBoundsInput{}):    "#/$defs/GridBoundsInput",
	reflect.TypeOf(jsonschema.GridRowInput{}):       "#/$defs/GridRowInput",
	reflect.TypeOf(jsonschema.GridCellInput{}):      "#/$defs/GridCellInput",
	reflect.TypeOf(jsonschema.LayerInput{}):         "#/$defs/LayerInput",
	reflect.TypeOf(jsonschema.LayerFrameInput{}):    "#/$defs/LayerFrameInput",
	reflect.TypeOf(jsonschema.ConnectorSpecInput{}): "#/$defs/ConnectorSpecInput",
	reflect.TypeOf(jsonschema.AccentBarInput{}):     "#/$defs/AccentBarInput",
	reflect.TypeOf(jsonschema.GridImageInput{}):     "#/$defs/GridImageInput",
	reflect.TypeOf(jsonschema.GridOverlayInput{}):   "#/$defs/GridOverlayInput",
	reflect.TypeOf(jsonschema.GridImageTextInput{}): "#/$defs/GridImageTextInput",
	reflect.TypeOf(jsonschema.IconInput{}):          "#/$defs/IconInput",
	reflect.TypeOf(jsonschema.ShapeSpecInput{}):     "#/$defs/ShapeSpecInput",
	reflect.TypeOf(jsonschema.ShapeFillInput{}):     "#/$defs/ShapeFillInput",
	reflect.TypeOf(jsonschema.TableInput{}):         "#/$defs/TableInput",
	reflect.TypeOf(jsonschema.TableCellInput{}):     "#/$defs/TableCellInput",
	reflect.TypeOf(jsonschema.TableStyleInput{}):    "#/$defs/TableStyleInput",
	reflect.TypeOf(patterns.PatternCallout{}):       "#/$defs/PatternCallout",
	reflect.TypeOf(patterns.BannerSpec{}):           "#/$defs/BannerSpec",
	reflect.TypeOf(types.ChartSpec{}):               "#/$defs/ChartSpec", //nolint:staticcheck // ChartSpec is still part of the input contract
	reflect.TypeOf(types.DiagramSpec{}):             "#/$defs/DiagramSpec",
	reflect.TypeOf(types.ChartStyle{}):              "#/$defs/ChartStyle",
	reflect.TypeOf(types.ChartStyleOverrides{}):     "#/$defs/ChartStyleOverrides",
	reflect.TypeOf(types.ValueFormatSpec{}):         "#/$defs/ValueFormatSpec",
}

func knownTypeRef(t reflect.Type) string {
	return knownTypeRefMap[t]
}

// extractDescription returns a description from the Go struct field comment
// embedded in the struct tag (if any). Since Go struct tags don't carry comments
// at runtime, we return an empty string. The doc is instead conveyed by the
// field_scope and enum annotations.
func extractDescription(_ reflect.StructField) string {
	return ""
}

// fieldDescriptions are the one-line meanings of raw fields whose names do not
// explain themselves. They live here, in get_input_schema, rather than in the
// capped generate_presentation description (go-slide-creator-frjks): a field
// that already has a description keeps it.
var fieldDescriptions = map[string]map[string]string{
	"PresentationInput": {
		"accent_strategy": "Accent colour rotation: primary (default; every accent is accent1), rotate (accents cycle slide by slide), section-keyed (one accent per section, so a chapter reads as one colour).",
	},
	"SlideInput": {
		"transition":       "Slide transition on entering the slide: cut, fade, push, wipe, dissolve, cover, uncover or none (default none).",
		"transition_speed": "Speed of the transition: slow, medium or fast. Ignored without transition.",
		"build":            "Entrance animation: \"bullets\" reveals the slide's bullets one click at a time.",
	},
	"ShapeGridInput": {
		"gap":            "Gap between cells in points, both directions (default 8).",
		"col_gap":        "Column gap in points; overrides gap for columns.",
		"row_gap":        "Row gap in points; overrides gap for rows.",
		"vertical_align": "Where the row block sits when it is shorter than the bounds: stretch (default for raw grids; rows are scaled to fill), top, center, bottom, or auto (top when the block fills at most 60% of the bounds, else centred; named patterns default to auto).",
	},
	"GridCellInput": {
		"inset_top":    "Points the shape's top edge is pulled in from the cell's top edge.",
		"inset_bottom": "Points the shape's bottom edge is pulled in from the cell's bottom edge.",
	},
	"ShapeSpecInput": {
		"text": "A string, or {content, size, bold, italic, align (l|ctr|r), vertical_align (t|ctr|b), color, font, inset_left, inset_right, inset_top, inset_bottom}: insets are the text's margins inside the shape, in points.",
	},
}

// applyFieldDescriptions adds fieldDescriptions to the matching properties.
func applyFieldDescriptions(defs map[string]any) {
	for typeName, fields := range fieldDescriptions {
		def, _ := defs[typeName].(map[string]any)
		props, _ := def["properties"].(map[string]any)
		for field, desc := range fields {
			if prop, ok := props[field].(map[string]any); ok {
				if _, has := prop["description"]; !has {
					prop["description"] = desc
				}
			}
		}
	}
}
