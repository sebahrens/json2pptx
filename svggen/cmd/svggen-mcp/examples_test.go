package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/svggen"
)

// TestExampleSchemasValidate checks that every embedded example names a
// registered diagram type and that its minimal and realistic payloads pass
// that type's own validation.
func TestExampleSchemasValidate(t *testing.T) {
	examples := loadExampleSchemas()
	if len(examples) == 0 {
		t.Fatal("no embedded examples")
	}
	reg := svggen.DefaultRegistry()
	for name, s := range examples {
		d := reg.Get(name)
		if d == nil {
			t.Errorf("examples/%s.json: not a registered diagram type", name)
			continue
		}
		if d.Type() != name {
			t.Errorf("examples/%s.json: registered under canonical name %q", name, d.Type())
		}
		if s.description == "" {
			t.Errorf("examples/%s.json: empty description", name)
		}
		for label, ex := range map[string]any{"minimal": s.minimal, "realistic": s.realistic} {
			data, ok := ex.(map[string]any)
			if !ok {
				t.Errorf("examples/%s.json: %s is not an object", name, label)
				continue
			}
			if err := d.Validate(&svggen.RequestEnvelope{Type: name, Data: data}); err != nil {
				t.Errorf("examples/%s.json: %s example fails validation: %v", name, label, err)
			}
		}
	}
}

// TestGetSchemaForTypeFallback keeps the generic description for types without
// an embedded example.
func TestGetSchemaForTypeFallback(t *testing.T) {
	s := getSchemaForType("no_such_type")
	if s.description == "" || s.minimal != nil || s.realistic != nil {
		t.Errorf("unexpected fallback schema: %+v", s)
	}
}
