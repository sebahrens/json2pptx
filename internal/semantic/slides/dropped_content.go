package slides

import "fmt"

// DroppedContent is authored content the compiler cannot read: a value of the
// wrong type under a key it does read, or an entry with no usable label. The
// compiler skips both without a word, so validation names each one at its path
// (go-slide-creator-9gk34).
type DroppedContent struct {
	Field   string // path relative to the payload, e.g. "phases[1].milestone"
	Message string
}

func jsonKind(v any) string {
	switch v.(type) {
	case []any:
		return "a list"
	case map[string]any:
		return "an object"
	case bool:
		return "a boolean"
	case nil:
		return "null"
	}
	return "a number"
}

// entryDropped reports the keys of one entry object whose non-string value is
// ignored, and whether the entry has no label at all (so the whole entry is
// skipped).
func entryDropped(t map[string]any, field, what string, labelKeys []string, textKeys ...string) []DroppedContent {
	var out []DroppedContent
	for _, k := range append(append([]string{}, labelKeys...), textKeys...) {
		if v, ok := t[k]; ok && v != nil {
			if _, isString := v.(string); !isString {
				out = append(out, DroppedContent{Field: field + "." + k,
					Message: fmt.Sprintf("%s's %q is %s but takes one string; it is DROPPED when drawn (put several points in the description or split them into separate entries)", what, k, jsonKind(v))})
			}
		}
	}
	return out
}

// RoadmapDroppedContent lists what a roadmap phase carries that the phase
// roadmap does not draw: a milestone, date or description that is not a
// string (a list of milestones passed silently and vanished at render).
func RoadmapDroppedContent(body map[string]any) []DroppedContent {
	raw, _ := body["phases"].([]any)
	var out []DroppedContent
	for i, e := range raw {
		t, ok := e.(map[string]any)
		if !ok {
			continue
		}
		field := fmt.Sprintf("phases[%d]", i)
		out = append(out, entryDropped(t, field, fmt.Sprintf("phase %d", i+1),
			[]string{"name", "title", "label", "phase"}, "date_label", "dates", "date", "period", "description", "detail", "summary", "milestone")...)
	}
	return out
}

// TimelineDroppedContent lists what a timeline's milestones carry that the
// timeline does not draw: an entry with no label (skipped whole) or a value
// that is not a string.
func TimelineDroppedContent(body map[string]any) []DroppedContent {
	key := timelineStopsField(body)
	raw, _ := body[key].([]any)
	var out []DroppedContent
	for i, e := range raw {
		t, ok := e.(map[string]any)
		if !ok {
			continue
		}
		field := fmt.Sprintf("%s[%d]", key, i)
		what := fmt.Sprintf("milestone %d", i+1)
		out = append(out, entryDropped(t, field, what,
			[]string{"label", "title", "name", "milestone", "event"},
			"date", "date_label", "when", "start", "start_date", "end_date", "end", "until", "body", "description", "detail", "summary")...)
		if firstNonEmpty(strField(t, "label"), strField(t, "title"), strField(t, "name"), strField(t, "milestone"), strField(t, "event")) == "" {
			out = append(out, DroppedContent{Field: field,
				Message: what + " has no label (a string under label, title or name); the whole milestone, with its date and description, is DROPPED when drawn"})
		}
	}
	return out
}
