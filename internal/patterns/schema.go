package patterns

import (
	"encoding/json"
	"sync"
)

// Schema holds a hand-authored JSON Schema (draft 2020-12) for a pattern's
// external contract. Used by discovery surfaces (skill-info, MCP show_pattern,
// HTTP GET /patterns/{name}). See design decision D13.
//
// Construct schemas using the helpers: ObjectSchema, ArraySchema,
// StringSchema, NumberSchema, EnumSchema, BooleanSchema, Const, Ref.

// SchemaType represents a JSON Schema type keyword.
type SchemaType string

const (
	TypeObject  SchemaType = "object"
	TypeArray   SchemaType = "array"
	TypeString  SchemaType = "string"
	TypeNumber  SchemaType = "number"
	TypeInteger SchemaType = "integer"
	TypeBoolean SchemaType = "boolean"
)

// schemaJSON is the serialization shape for JSON Schema draft 2020-12.
// We use a private struct so the public API is constructor-based, not
// field-assignment-based.
type schemaJSON struct {
	Schema               string             `json:"$schema,omitempty"`
	Type                 SchemaType         `json:"type,omitempty"`
	Description          string             `json:"description,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	MinItems             *int               `json:"minItems,omitempty"`
	MaxItems             *int               `json:"maxItems,omitempty"`
	MaxLength            *int               `json:"maxLength,omitempty"`
	MinLength            *int               `json:"minLength,omitempty"`
	Minimum              *float64           `json:"minimum,omitempty"`
	Maximum              *float64           `json:"maximum,omitempty"`
	ExclusiveMinimum     *float64           `json:"exclusiveMinimum,omitempty"`
	ExclusiveMaximum     *float64           `json:"exclusiveMaximum,omitempty"`
	Enum                 []string           `json:"enum,omitempty"`
	Const                *json.RawMessage   `json:"const,omitempty"`
	Ref                  string             `json:"$ref,omitempty"`
	Defs                 map[string]*Schema `json:"$defs,omitempty"`
	Default              *json.RawMessage   `json:"default,omitempty"`
	AdditionalProperties *bool              `json:"additionalProperties,omitempty"`
	PatternProperties    map[string]*Schema `json:"patternProperties,omitempty"`
	OneOf                []*Schema          `json:"oneOf,omitempty"`
}

// MarshalJSON implements json.Marshaler for Schema.
func (s *Schema) MarshalJSON() ([]byte, error) {
	return json.Marshal(&s.raw)
}

// UnmarshalJSON implements json.Unmarshaler for Schema.
func (s *Schema) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &s.raw)
}

// ---------------------------------------------------------------------------
// Constructors
// ---------------------------------------------------------------------------

// ObjectSchema creates an object schema with the given properties and required
// field names. Pass nil for properties or required if not needed.
func ObjectSchema(properties map[string]*Schema, required []string) *Schema {
	return &Schema{raw: schemaJSON{
		Type:       TypeObject,
		Properties: properties,
		Required:   required,
	}}
}

// ArraySchema creates an array schema. minItems/maxItems of 0 means no
// constraint (omitted from JSON output).
func ArraySchema(items *Schema, minItems, maxItems int) *Schema {
	s := &Schema{raw: schemaJSON{
		Type:  TypeArray,
		Items: items,
	}}
	if minItems > 0 {
		s.raw.MinItems = intPtr(minItems)
	}
	if maxItems > 0 {
		s.raw.MaxItems = intPtr(maxItems)
	}
	return s
}

// StringSchema creates a string schema. maxLen of 0 means no constraint.
func StringSchema(maxLen int) *Schema {
	s := &Schema{raw: schemaJSON{Type: TypeString}}
	if maxLen > 0 {
		s.raw.MaxLength = intPtr(maxLen)
	}
	return s
}

// NumberSchema creates a number schema with optional min/max bounds.
// Pass math.Inf(-1) or math.Inf(1) (or any NaN) for unbounded; however
// the simplest convention is: both 0 means "no constraint" only when
// that's contextually obvious. For explicit control use WithMinimum/WithMaximum.
func NumberSchema(min, max float64) *Schema {
	s := &Schema{raw: schemaJSON{Type: TypeNumber}}
	if min != 0 || max != 0 {
		s.raw.Minimum = float64Ptr(min)
		s.raw.Maximum = float64Ptr(max)
	}
	return s
}

// IntegerSchema creates an integer schema with optional min/max bounds.
func IntegerSchema(min, max float64) *Schema {
	s := &Schema{raw: schemaJSON{Type: TypeInteger}}
	if min != 0 || max != 0 {
		s.raw.Minimum = float64Ptr(min)
		s.raw.Maximum = float64Ptr(max)
	}
	return s
}

// EnumSchema creates a string enum schema with the given allowed values.
func EnumSchema(values ...string) *Schema {
	return &Schema{raw: schemaJSON{
		Type: TypeString,
		Enum: values,
	}}
}

// BooleanSchema creates a boolean schema.
func BooleanSchema() *Schema {
	return &Schema{raw: schemaJSON{Type: TypeBoolean}}
}

// OneOfSchema creates a schema that matches one of the given sub-schemas.
func OneOfSchema(schemas ...*Schema) *Schema {
	return &Schema{raw: schemaJSON{OneOf: schemas}}
}

// RefSchema creates a $ref schema pointing to a local definition.
// Example: RefSchema("cellOverride") produces {"$ref": "#/$defs/cellOverride"}.
func RefSchema(defName string) *Schema {
	return &Schema{raw: schemaJSON{Ref: "#/$defs/" + defName}}
}

// ---------------------------------------------------------------------------
// Fluent modifiers — return *Schema for chaining
// ---------------------------------------------------------------------------

// WithDescription sets the "description" keyword.
func (s *Schema) WithDescription(desc string) *Schema {
	s.raw.Description = desc
	return s
}

// WithDefault sets the "default" keyword from any JSON-serializable value.
func (s *Schema) WithDefault(v any) *Schema {
	data, err := json.Marshal(v)
	if err == nil {
		raw := json.RawMessage(data)
		s.raw.Default = &raw
	}
	return s
}

// WithDefs sets the "$defs" keyword for local schema definitions.
func (s *Schema) WithDefs(defs map[string]*Schema) *Schema {
	s.raw.Defs = defs
	return s
}

// WithAdditionalProperties sets "additionalProperties" to the given value.
func (s *Schema) WithAdditionalProperties(allowed bool) *Schema {
	s.raw.AdditionalProperties = boolPtr(allowed)
	return s
}

// WithPatternProperties sets the "patternProperties" keyword.
func (s *Schema) WithPatternProperties(pp map[string]*Schema) *Schema {
	s.raw.PatternProperties = pp
	return s
}

// AsRoot stamps "$schema": "https://json-schema.org/draft/2020-12/schema"
// onto the schema, marking it as a root schema document.
func (s *Schema) AsRoot() *Schema {
	s.raw.Schema = "https://json-schema.org/draft/2020-12/schema"
	return s
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// CellOverridesSchema creates a cell_overrides object schema using
// patternProperties with a $ref to a $defs entry, replacing the old approach
// of enumerating every cell index as a named property. The returned schema
// uses {"patternProperties": {"^[0-9]+$": {"$ref": "#/$defs/cellOverride"}}}
// which is semantically equivalent but dramatically smaller.
//
// The defName parameter is the key under $defs where the caller has placed
// the cellOverride schema (conventionally "cellOverride").
func CellOverridesSchema(defName string) *Schema {
	return ObjectSchema(nil, nil).
		WithPatternProperties(map[string]*Schema{
			`^[0-9]+$`: RefSchema(defName),
		}).
		WithAdditionalProperties(false)
}

// ---------------------------------------------------------------------------
// Schema JSON cache — precompute per pattern on first access
// ---------------------------------------------------------------------------

var schemaJSONCache sync.Map // map[string][]byte keyed by Pattern.Name()

// SchemaJSON returns the JSON-encoded schema for a pattern, caching the
// result so subsequent calls avoid re-building and re-marshaling the
// schema tree. Patterns are static singletons registered at init(),
// so their schemas never change.
func SchemaJSON(p Pattern) []byte {
	name := p.Name()
	if cached, ok := schemaJSONCache.Load(name); ok {
		return cached.([]byte) //nolint:errcheck // type assertion on known []byte
	}
	data, _ := json.Marshal(discoverySchema(p)) //nolint:errcheck // schema marshaling is infallible
	schemaJSONCache.Store(name, data)
	return data
}

// SchemaJSONIndent returns the indented JSON-encoded schema for a pattern,
// using the same underlying cache strategy as SchemaJSON but with a
// separate cache for the indented form.
var schemaJSONIndentCache sync.Map

func SchemaJSONIndent(p Pattern) []byte {
	name := p.Name()
	if cached, ok := schemaJSONIndentCache.Load(name); ok {
		return cached.([]byte) //nolint:errcheck // type assertion on known []byte
	}
	data, _ := json.MarshalIndent(discoverySchema(p), "", "  ") //nolint:errcheck // schema marshaling is infallible
	schemaJSONIndentCache.Store(name, data)
	return data
}

// discoverySchema completes the pattern's hand-authored value contract with
// the placement fields accepted by PatternInput. The decoder, not JSON Schema,
// remains authoritative for tolerated value aliases; only object value
// sections with declared properties can safely be marked closed.
func discoverySchema(p Pattern) *Schema {
	authored := p.Schema()
	if authored == nil || authored.raw.Type != TypeObject {
		return authored
	}
	root := *authored
	root.raw.Properties = make(map[string]*Schema, len(authored.raw.Properties)+2)
	for key, value := range authored.raw.Properties {
		root.raw.Properties[key] = value
	}
	root.raw.Properties["max_height_pct"] = (&Schema{raw: schemaJSON{
		Type:             TypeNumber,
		ExclusiveMinimum: float64Ptr(0),
		ExclusiveMaximum: float64Ptr(100),
	}}).WithDescription("Maximum grid height as a percentage of the content area; strictly between 0 and 100, including fractional values; ignored when bounds is set")
	root.raw.Properties["vertical_align"] = EnumSchema("auto", "top", "center", "bottom", "stretch").
		WithDescription("Placement of a content-sized block in the content area: auto (default) hangs a block filling under 60% of the area from its top, where native body text starts, and centres a fuller one; center / top / bottom force it; stretch fills the area")
	root.raw.Properties["bounds"] = ObjectSchema(map[string]*Schema{
		"x":      NumberSchema(0, 100),
		"y":      NumberSchema(0, 100),
		"width":  NumberSchema(0, 100),
		"height": NumberSchema(0, 100),
	}, []string{"x", "y", "width", "height"}).WithAdditionalProperties(false).
		WithDescription("Explicit rectangle as percentages of slide dimensions; takes priority over max_height_pct")
	// type_scale is a cross-pattern override consumed before each pattern's
	// typed decoder. Advertise it on every discovery schema, including patterns
	// that have no other overrides.
	mode := EnumSchema("compact", "comfortable", "presentation").WithDescription("Measured cell-text growth; compact preserves authored sizes, comfortable is the semantic default, presentation grows up to 80% of usable height")
	if authoredOverride := root.raw.Properties["overrides"]; authoredOverride != nil {
		base := authoredOverride.Deref(authored)
		copyOverride := *base
		copyOverride.raw.Properties = make(map[string]*Schema, len(base.raw.Properties)+1)
		for key, value := range base.raw.Properties {
			copyOverride.raw.Properties[key] = value
		}
		copyOverride.raw.Properties["type_scale"] = mode
		root.raw.Properties["overrides"] = &copyOverride
	} else {
		root.raw.Properties["overrides"] = ObjectSchema(map[string]*Schema{"type_scale": mode}, nil).WithAdditionalProperties(false)
	}
	if values := root.raw.Properties["values"]; values != nil && values.raw.Type == TypeObject && len(values.raw.Properties) > 0 && len(values.raw.PatternProperties) == 0 {
		closed := *values
		closed.WithAdditionalProperties(false)
		root.raw.Properties["values"] = &closed
	}
	return &root
}

func intPtr(v int) *int             { return &v }
func float64Ptr(v float64) *float64 { return &v }
func boolPtr(v bool) *bool          { return &v }

// semanticAccentSchema is the shared overrides.semantic_accent property.
func semanticAccentSchema() *Schema {
	return EnumSchema("positive", "negative", "neutral").WithDescription("Semantic accent role resolved via template metadata; ignored when accent is set")
}

// accentSchema is the shared overrides.accent property of the patterns that
// default to accent1.
func accentSchema() *Schema {
	return StringSchema(0).WithDescription("Accent scheme color (default accent1)").WithDefault("accent1")
}

// cellAccentModeSchema is the shared overrides.cell_accent_mode property of
// the grid-shaped patterns.
func cellAccentModeSchema() *Schema {
	return EnumSchema("uniform", "alternate", "progressive").WithDescription("Per-cell accent variation: uniform (default, all cells same accent), alternate (base/base+1), progressive (walks accent1-6)").WithDefault("uniform")
}
