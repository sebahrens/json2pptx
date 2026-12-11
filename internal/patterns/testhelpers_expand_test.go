package patterns

import (
	"reflect"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// mustExpand expands p and fails the test (t.Fatalf) on error. It does not
// call Validate: tests that need the validated path use expandFor or
// mustExpandTyped.
func mustExpand(t *testing.T, p Pattern, ctx ExpandContext, values, overrides any) *jsonschema.ShapeGridInput {
	t.Helper()
	grid, err := p.Expand(ctx, values, overrides, nil)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	return grid
}

// expandFor looks the pattern up by registered name, validates, then expands.
func expandFor(t *testing.T, name string, ctx ExpandContext, values, overrides any) *jsonschema.ShapeGridInput {
	t.Helper()
	p, ok := Default().Get(name)
	if !ok {
		t.Fatalf("%s not registered", name)
	}
	if err := p.Validate(values, overrides, nil); err != nil {
		t.Fatalf("%s: validate: %v", name, err)
	}
	grid, err := p.Expand(ctx, values, overrides, nil)
	if err != nil {
		t.Fatalf("%s: expand: %v", name, err)
	}
	return grid
}

// untypedNil turns a typed nil pointer into an untyped nil so a pattern sees
// "no overrides" rather than a nil *Overrides inside a non-nil interface.
func untypedNil(o any) any {
	if rv := reflect.ValueOf(o); rv.Kind() == reflect.Ptr && rv.IsNil() {
		return nil
	}
	return o
}

// mustExpandTyped validates then expands typed values and overrides (a nil
// overrides pointer means none), failing the test on either error.
func mustExpandTyped(t *testing.T, p Pattern, ctx ExpandContext, v, ovr any) *jsonschema.ShapeGridInput {
	t.Helper()
	overrides := untypedNil(ovr)
	if err := p.Validate(v, overrides, nil); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return mustExpand(t, p, ctx, v, overrides)
}

// mustExpandTypedRaw is mustExpandTyped without the Validate step, for the
// families whose tests deliberately expand values Validate would refuse.
func mustExpandTypedRaw(t *testing.T, p Pattern, ctx ExpandContext, v, ovr any) *jsonschema.ShapeGridInput {
	t.Helper()
	return mustExpand(t, p, ctx, v, untypedNil(ovr))
}
