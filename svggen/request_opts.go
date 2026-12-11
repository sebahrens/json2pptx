package svggen

// opt copies m[key] into *dst when it is present and has exactly type T, and
// reports whether it did. Absent keys and values of any other type leave *dst
// untouched, so option reads keep the strict acceptance of a hand-written type
// assertion (a JSON number is float64; ints and json.Number are not widened).
func opt[T any](m map[string]any, key string, dst *T) bool {
	v, ok := m[key].(T)
	if ok {
		*dst = v
	}
	return ok
}

// optNum copies m[key] into *dst when it is a float64 or an int, and reports
// whether it did.
func optNum(m map[string]any, key string, dst *float64) bool {
	switch v := m[key].(type) {
	case float64:
		*dst = v
	case int:
		*dst = float64(v)
	default:
		return false
	}
	return true
}

// optFirstStr copies the first of keys that holds a string into *dst
// (the key order is the precedence order) and reports whether one did.
func optFirstStr(m map[string]any, dst *string, keys ...string) bool {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			*dst = v
			return true
		}
	}
	return false
}

// optColor sets *dst to the colour parsed from the string m[key]. A missing,
// non-string or unparseable value leaves *dst untouched.
func optColor(m map[string]any, key string, dst *Color) {
	if s, ok := m[key].(string); ok {
		if c, err := ParseColor(s); err == nil {
			*dst = c
		}
	}
}

// optColorPtr is optColor for an optional colour field: *dst is pointed at the
// parsed colour only when m[key] is a string that parses.
func optColorPtr(m map[string]any, key string, dst **Color) {
	s, ok := m[key].(string)
	if !ok {
		return
	}
	if c, err := ParseColor(s); err == nil {
		*dst = &c
	}
}
