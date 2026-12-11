package stencil

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Shape-name prefixes that mark a stencil's slots and droppable item groups.
const (
	SlotPrefix = "slot:"
	ItemPrefix = "item:"
)

var (
	segmentRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\[(\d+)\])?$`)
	itemRe    = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\[(\d+)\]$`)
	idRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// segment is one step of a slot path: a key and an optional array index.
type segment struct {
	Key   string
	Index int // -1 when the segment has no index
}

// parsePath parses "steps[2].heading" into segments.
func parsePath(path string) ([]segment, error) {
	if path == "" {
		return nil, fmt.Errorf("empty slot path")
	}
	var segs []segment
	for _, part := range strings.Split(path, ".") {
		m := segmentRe.FindStringSubmatch(part)
		if m == nil {
			return nil, fmt.Errorf("invalid slot path segment %q (want name or name[index])", part)
		}
		seg := segment{Key: m[1], Index: -1}
		if m[2] != "" {
			i, err := strconv.Atoi(m[2])
			if err != nil {
				return nil, fmt.Errorf("invalid index in %q", part)
			}
			seg.Index = i
		}
		segs = append(segs, seg)
	}
	return segs, nil
}

// itemOf returns the item group a slot path belongs to ("steps[2]") and its
// collection and index, or ok=false when the path has no indexed segment.
func itemOf(segs []segment) (collection string, index int, ok bool) {
	for _, s := range segs {
		if s.Index >= 0 {
			return s.Key, s.Index, true
		}
	}
	return "", 0, false
}

// itemKey formats a collection and index as "steps[2]".
func itemKey(collection string, index int) string {
	return fmt.Sprintf("%s[%d]", collection, index)
}

// lookup resolves a path against decoded JSON values. It returns the value
// and whether the path exists.
func lookup(values map[string]any, segs []segment) (any, bool) {
	var cur any = values
	for _, s := range segs {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok := m[s.Key]
		if !ok {
			return nil, false
		}
		cur = v
		if s.Index >= 0 {
			arr, ok := cur.([]any)
			if !ok || s.Index >= len(arr) {
				return nil, false
			}
			cur = arr[s.Index]
		}
	}
	return cur, true
}

// slotText converts a supplied value to slot text. Strings pass through,
// numbers and booleans are formatted, arrays of scalars join with newlines
// (one paragraph each).
func slotText(v any) (string, error) {
	switch t := v.(type) {
	case string:
		return t, nil
	case bool:
		return strconv.FormatBool(t), nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	case int:
		return strconv.Itoa(t), nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	case []any:
		parts := make([]string, 0, len(t))
		for _, e := range t {
			s, err := slotText(e)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, "\n"), nil
	case []string:
		return strings.Join(t, "\n"), nil
	case nil:
		return "", nil
	default:
		return "", fmt.Errorf("want text, got %T", v)
	}
}

// flatten lists the leaf value paths of values, treating any path that is
// itself a slot as a leaf. It is used to reject value keys no slot consumes.
func flatten(prefix string, v any, isSlot func(string) bool, out *[]string) {
	if prefix != "" && isSlot(prefix) {
		*out = append(*out, prefix)
		return
	}
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 && prefix != "" {
			*out = append(*out, prefix)
		}
		for k, e := range t {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			flatten(p, e, isSlot, out)
		}
	case []any:
		if len(t) == 0 && prefix != "" {
			*out = append(*out, prefix)
		}
		for i, e := range t {
			flatten(fmt.Sprintf("%s[%d]", prefix, i), e, isSlot, out)
		}
	default:
		if prefix != "" {
			*out = append(*out, prefix)
		}
	}
}
