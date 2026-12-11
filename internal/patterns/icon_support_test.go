package patterns

import (
	"reflect"
	"testing"
)

// hasIconRef reports whether the type graph rooted at t contains an *IconRef.
func hasIconRef(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	if t == reflect.TypeOf(IconRef{}) {
		return true
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return hasIconRef(t.Elem(), seen)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if hasIconRef(t.Field(i).Type, seen) {
				return true
			}
		}
	}
	return false
}

// A pattern whose values take an icon must say how it renders it; the MCP
// show_pattern rendering_capabilities derives from this, not a name switch.
func TestPatternsWithIconFieldReportIconSupport(t *testing.T) {
	for _, p := range Default().List() {
		v := p.NewValues()
		if v == nil {
			continue
		}
		takesIcon := hasIconRef(reflect.TypeOf(v), map[reflect.Type]bool{})
		got := p.Taxonomy().IconSupportOrNone()
		if takesIcon && got == "none" {
			t.Errorf("%s: values carry an icon field but Taxonomy().IconSupport is empty", p.Name())
		}
		if !takesIcon && got != "none" {
			t.Errorf("%s: reports icon support %q but its values carry no icon field", p.Name(), got)
		}
	}
}
