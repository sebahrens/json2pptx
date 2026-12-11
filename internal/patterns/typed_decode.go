package patterns

import (
	"fmt"
	"reflect"
)

// Typed decode of a pattern's values and overrides (go-slide-creator-3dthi).
// Validate / Expand receive `any`; each pattern asserts its own pointer types.
// These helpers hold the assertion and the "must be *X, got %T" error once.
// The messages are the ones the hand-written blocks produced.

// typeNameOf is the bare type name of V, as the "must be *X" messages print it.
func typeNameOf[V any]() string { return reflect.TypeOf((*V)(nil)).Elem().Name() }

func errWrongType[T any](pattern, what string, got any) error {
	return fmt.Errorf("%s: %s must be *%s, got %T", pattern, what, typeNameOf[T](), got)
}

// valuesAs is the Validate shape: values must be a non-nil *V.
func valuesAs[V any](pattern string, values any) (*V, error) {
	v, ok := values.(*V)
	if !ok || v == nil {
		return nil, errWrongType[V](pattern, "values", values)
	}
	return v, nil
}

// expandValuesAs is the Expand shape: values must be a *V (a typed nil passes
// through, as it always did).
func expandValuesAs[V any](pattern string, values any) (*V, error) {
	v, ok := values.(*V)
	if !ok {
		return nil, errWrongType[V](pattern, "values", values)
	}
	return v, nil
}

// expandTyped decodes values (must be *V) and overrides (nil, or *O; nil
// yields a zero O) for Expand, reporting values first.
func expandTyped[V, O any](pattern string, values, overrides any) (*V, *O, error) {
	v, err := expandValuesAs[V](pattern, values)
	if err != nil {
		return nil, nil, err
	}
	if overrides == nil {
		return v, new(O), nil
	}
	o, ok := overrides.(*O)
	if !ok {
		return nil, nil, errWrongType[O](pattern, "overrides", overrides)
	}
	return v, o, nil
}

// overridesTypeError reports overrides that are neither nil nor a *O.
func overridesTypeError[O any](pattern string, overrides any) error {
	if overrides == nil {
		return nil
	}
	if _, ok := overrides.(*O); !ok {
		return errWrongType[O](pattern, "overrides", overrides)
	}
	return nil
}

// checkOverridesType appends overridesTypeError to errs.
func checkOverridesType[O any](errs *[]error, pattern string, overrides any) {
	if err := overridesTypeError[O](pattern, overrides); err != nil {
		*errs = append(*errs, err)
	}
}

// overridesOrZero returns overrides as a *O, or a zero O when it is nil, a
// typed nil or of another type (callers that must reject a wrong type check
// it first with checkOverridesType).
func overridesOrZero[O any](overrides any) *O {
	if o, _ := overrides.(*O); o != nil {
		return o
	}
	return new(O)
}
