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
	o, err := expandOverridesAs[O](pattern, overrides)
	if err != nil {
		return nil, nil, err
	}
	return v, o, nil
}

// expandTypedNonNil is expandTyped for patterns whose Expand also rejects a
// typed-nil values pointer.
func expandTypedNonNil[V, O any](pattern string, values, overrides any) (*V, *O, error) {
	v, err := valuesAs[V](pattern, values)
	if err != nil {
		return nil, nil, err
	}
	o, err := expandOverridesAs[O](pattern, overrides)
	if err != nil {
		return nil, nil, err
	}
	return v, o, nil
}

// expandOverridesAs is the Expand shape for overrides: nil yields a zero O, a
// *O passes through (a typed nil too, as it always did), anything else is an
// error.
func expandOverridesAs[O any](pattern string, overrides any) (*O, error) {
	if overrides == nil {
		return new(O), nil
	}
	o, ok := overrides.(*O)
	if !ok {
		return nil, errWrongType[O](pattern, "overrides", overrides)
	}
	return o, nil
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

// asPtr returns x as a *T, or nil when x is another type or a typed nil.
func asPtr[T any](x any) *T {
	p, _ := x.(*T)
	return p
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
