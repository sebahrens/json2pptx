package semantic

import (
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// FieldBudget is one authored field's fixed text budget — the limit the
// compiler holds the field to on every template. See slides.Budget.
type FieldBudget = slides.Budget

// KindFieldBudgets returns the fixed text budgets of a slide kind, in the
// order its fields are authored, or nil when it states none. The title,
// subtitle and takeaway are not here: they depend on the template and are
// measured (list_slide_kinds budgets).
//
// The hand-written table (slides.Budgets) carries the budgets that tighten
// with the item count and so need a note. Every other limit the closed schema
// enforces (maxLength, minItems, maxItems) follows it, derived from the same
// schema validate_deck_spec checks, so no limit is found only by failing
// (go-slide-creator-zyqn6).
func KindFieldBudgets(k SlideKind) []FieldBudget {
	table := slides.Budgets(string(k))
	known := make(map[string]int, len(table))
	for i, b := range table {
		known[b.Field] = i
	}
	for _, d := range schemaBudgets(k) {
		if note := schemaBudgetNotes[string(k)+"/"+d.Field]; note != "" {
			d.Note = note
		}
		if i, ok := known[d.Field]; ok {
			// The table states the field's tightest or conditional limit; a
			// bound it leaves out comes from the schema.
			if table[i].MinItems == 0 {
				table[i].MinItems = d.MinItems
			}
			if table[i].MaxItems == 0 {
				table[i].MaxItems = d.MaxItems
			}
			if table[i].MaxChars == 0 {
				table[i].MaxChars = d.MaxChars
			}
			continue
		}
		known[d.Field] = len(table)
		table = append(table, d)
	}
	return table
}

// schemaBudgetNotes states, for a schema-derived budget, the limit that is
// tighter than the schema's maxLength where it depends on the slide.
var schemaBudgetNotes = map[string]string{
	"raci/roles[]": "a role header breaks only between words, so its longest word must fit the column: about 7-9 characters with 8-12 roles on a narrow-column template (BODY_TOO_LONG names the word, the maximum and yours)",
}

// schemaBudgetSkip are payload fields every kind takes or that are measured
// per template, not budgets of the kind's own content.
var schemaBudgetSkip = map[string]bool{
	"id": true, "kind": true, "layout": true, "notes": true, "source": true, "sticker": true,
	"title": true, "subtitle": true, "takeaway": true, "takeaway_placement": true,
}

// schemaBudgets reads the length and count limits of a kind's item schema, in
// field order (sorted by path for a stable catalogue).
func schemaBudgets(k SlideKind) []FieldBudget {
	schema := KindItemSchemaCompact(k) // canonical fields once, aliases folded
	props, _ := schema["properties"].(map[string]any)
	names := make([]string, 0, len(props))
	for name := range props {
		if !schemaBudgetSkip[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var out []FieldBudget
	for _, name := range names {
		prop, _ := props[name].(map[string]any)
		out = appendSchemaBudgets(out, name, prop)
	}
	return out
}

func appendSchemaBudgets(out []FieldBudget, path string, schema map[string]any) []FieldBudget {
	if schema == nil {
		return out
	}
	if ref, ok := schema["$ref"].(string); ok && strings.HasPrefix(ref, "#/properties/") {
		// An alias of a canonical field carries that field's budget there.
		return out
	}
	b := FieldBudget{Field: path}
	if n, ok := schemaInt(schema["maxLength"]); ok {
		b.MaxChars = n
	}
	if n, ok := schemaInt(schema["minItems"]); ok {
		b.MinItems = n
	}
	if n, ok := schemaInt(schema["maxItems"]); ok {
		b.MaxItems = n
	}
	if b.MaxChars > 0 || b.MinItems > 0 || b.MaxItems > 0 {
		out = append(out, b)
	}
	if items, ok := schema["items"].(map[string]any); ok {
		out = appendSchemaBudgets(out, path+"[]", items)
	}
	// A field that takes a string or an object states the object's limits in
	// its anyOf variant.
	if variants, ok := schema["anyOf"].([]any); ok {
		for _, v := range variants {
			if variant, ok := v.(map[string]any); ok {
				out = appendSchemaBudgets(out, path, variant)
			}
		}
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			child, _ := props[name].(map[string]any)
			out = appendSchemaBudgets(out, path+"."+name, child)
		}
	}
	return out
}

func schemaInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	}
	return 0, false
}
