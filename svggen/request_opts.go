package svggen

// opt copies m[key] into *dst when it is present and has exactly type T.
// Absent keys and values of any other type leave *dst untouched, so option
// reads keep the strict acceptance of a hand-written type assertion (a JSON
// number is float64; ints and json.Number are not widened).
func opt[T any](m map[string]any, key string, dst *T) {
	if v, ok := m[key].(T); ok {
		*dst = v
	}
}

// optNum copies m[key] into *dst when it is a float64 or an int.
func optNum(m map[string]any, key string, dst *float64) {
	switch v := m[key].(type) {
	case float64:
		*dst = v
	case int:
		*dst = float64(v)
	}
}

// optFirstStr copies the first of keys that holds a string into *dst
// (the key order is the precedence order).
func optFirstStr(m map[string]any, dst *string, keys ...string) {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			*dst = v
			return
		}
	}
}
