package semantic

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/textdist"
	"github.com/sebahrens/json2pptx/svggen/safeyaml"
	"gopkg.in/yaml.v3"
)

// maxSpecSize bounds a semantic source document. It is generous relative to the
// safeyaml chart/diagram default because a full deck spec is larger than a
// single chart definition, while still guarding against runaway input.
const maxSpecSize = 1 << 20 // 1 MiB

// rawDeck is the lenient decode target. Slides are decoded as generic values
// (not maps) so that a slide element which is not an object — as well as an
// unknown or malformed slide kind — surfaces as a path-scoped semantic
// diagnostic rather than an opaque decoder error that leaks internal Go types.
type rawDeck struct {
	Meta      DeckMeta      `json:"meta" yaml:"meta"`
	Slides    []any         `json:"slides" yaml:"slides"`
	Structure *rawStructure `json:"structure" yaml:"structure"`
}

type rawStructure struct {
	Cover      map[string]any `json:"cover" yaml:"cover"`
	AutoAgenda bool           `json:"auto_agenda" yaml:"auto_agenda"`
	Sections   []rawSection   `json:"sections" yaml:"sections"`
	Closing    map[string]any `json:"closing" yaml:"closing"`
}

type rawSection struct {
	Title    string `json:"title" yaml:"title"`
	Slides   []any  `json:"slides" yaml:"slides"`
	Appendix bool   `json:"appendix" yaml:"appendix"`
}

// Parse decodes a semantic deck document, dispatching on the filename
// extension: ".json" is parsed as JSON, everything else (including ".yaml" and
// ".yml") as YAML. It returns a best-effort DeckSpec together with any
// diagnostics; callers should check Diagnostics.HasErrors before using the spec.
func Parse(filename string, data []byte) (*DeckSpec, Diagnostics) {
	if strings.HasSuffix(strings.ToLower(filename), ".json") {
		return ParseJSON(data)
	}
	return ParseYAML(data)
}

// ParseYAML decodes a semantic deck document from YAML.
func ParseYAML(data []byte) (*DeckSpec, Diagnostics) {
	limits := safeyaml.DefaultLimits()
	limits.MaxSize = maxSpecSize

	// Decode generically first so malformed top-level container shapes (a
	// non-object root, a non-object meta, a non-array slides) fail fast with
	// path-scoped diagnostics instead of leaking the YAML decoder's internal
	// Go type names through a typed-struct decode error.
	var root any
	if err := safeyaml.UnmarshalWithLimits(data, &root, limits); err != nil {
		return nil, parseErrorDiagnostics(err)
	}
	if kept, changed := keepYAMLScalarText(data); changed {
		data = kept
		root = nil
		if err := safeyaml.UnmarshalWithLimits(data, &root, limits); err != nil {
			return nil, parseErrorDiagnostics(err)
		}
	}
	if ds := validateContainerShapes(root); ds.HasErrors() {
		return nil, ds
	}

	var raw rawDeck
	if err := safeyaml.UnmarshalWithLimits(data, &raw, limits); err != nil {
		return nil, typedDecodeDiagnostics(root, err)
	}
	top, _ := root.(map[string]any)
	return buildDeckSpec(raw, top)
}

// keepYAMLScalarText re-tags as strings the plain YAML scalars whose typed
// decode loses the author's literal and has no JSON equivalent: timestamps
// (which otherwise print as "2024-03-01 00:00:00 +0000 UTC") and integers
// written in hex, octal or with a leading zero ("0x1F", "0o17", "007"). No
// DeckSpec position reads these as dates or non-decimal numbers, so the source
// text is what the author meant (go-slide-creator-csclk.44). It returns the
// re-encoded document and whether anything changed.
func keepYAMLScalarText(data []byte) ([]byte, bool) {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return data, false
	}
	changed := false
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode && n.Style == 0 && keepScalarSourceText(n) {
			n.Tag = "!!str"
			changed = true
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&node)
	if !changed {
		return data, false
	}
	out, err := yaml.Marshal(&node)
	if err != nil {
		return data, false
	}
	return out, true
}

// keepScalarSourceText reports whether a plain scalar's typed value would lose
// its literal: a timestamp, or a non-decimal / zero-padded integer.
func keepScalarSourceText(n *yaml.Node) bool {
	switch n.ShortTag() {
	case "!!timestamp":
		return true
	case "!!int":
		v := strings.TrimLeft(n.Value, "+-")
		return len(v) > 1 && v[0] == '0'
	}
	return false
}

// ParseJSON decodes a semantic deck document from JSON.
func ParseJSON(data []byte) (*DeckSpec, Diagnostics) {
	if len(data) > maxSpecSize {
		return nil, parseErrorDiagnostics(fmt.Errorf("document exceeds maximum size of %d bytes", maxSpecSize))
	}
	// Decode generically first so malformed top-level container shapes fail
	// fast with path-scoped diagnostics rather than leaking decoder internals
	// (see validateContainerShapes and ParseYAML).
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, parseErrorDiagnostics(describeJSONSyntaxError(data, err))
	}
	if ds := validateContainerShapes(root); ds.HasErrors() {
		return nil, ds
	}

	var raw rawDeck
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, typedDecodeDiagnostics(root, err)
	}
	top, _ := root.(map[string]any)
	return buildDeckSpec(raw, top)
}

// describeJSONSyntaxError names the line and column of a JSON syntax error and
// quotes a short excerpt around it, so an agent that slipped on an unescaped
// quote or a missing comma can find the spot (go-slide-creator-a6r0q). Other
// errors pass through unchanged.
func describeJSONSyntaxError(data []byte, err error) error {
	var syn *json.SyntaxError
	if !errors.As(err, &syn) {
		return err
	}
	// Offset counts the bytes read before the error: the bad byte is at off-1.
	pos := min(max(int(syn.Offset)-1, 0), len(data))
	line, col := 1, 1
	for _, r := range string(data[:pos]) {
		if r == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	excerpt := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").
		Replace(string(data[max(pos-30, 0):min(pos+30, len(data))]))
	return fmt.Errorf("invalid JSON at line %d, column %d: %s (near %q)", line, col, syn.Error(), excerpt)
}

// validateContainerShapes checks the generic decode of a deck document for the
// top-level container shapes the semantic model requires: an object root with an
// optional object "meta", optional object "structure", and optional array "slides". It returns path-scoped
// diagnostics so a malformed container fails fast with an actionable message
// instead of leaking the decoder's internal Go/YAML type names to the agent.
//
// Per-slide element shapes are intentionally left to the slide-element decode
// path; this gate covers only the root/meta/slides containers.
func validateContainerShapes(root any) Diagnostics {
	var ds Diagnostics
	m, ok := root.(map[string]any)
	if !ok {
		ds.add("", CodeInvalidRoot,
			fmt.Sprintf("deck spec root must be an object with %s, got %s",
				strings.Join(knownTopLevelKeys, " and "), jsonShapeName(root)))
		return ds
	}
	if meta, present := m["meta"]; present {
		if _, isMap := meta.(map[string]any); !isMap {
			ds.add("meta", CodeInvalidMeta,
				fmt.Sprintf("meta must be an object, got %s", jsonShapeName(meta)))
		}
	}
	if slides, present := m["slides"]; present {
		if _, isSlice := slides.([]any); !isSlice {
			ds.add("slides", CodeInvalidSlides,
				fmt.Sprintf("slides must be an array, got %s", jsonShapeName(slides)))
		}
	}
	if structure, present := m["structure"]; present {
		structureMap, isMap := structure.(map[string]any)
		if !isMap {
			ds.add("structure", CodeInvalidSlides,
				fmt.Sprintf("structure must be an object, got %s", jsonShapeName(structure)))
		} else {
			validateStructureContainerShapes(structureMap, &ds)
		}
	}
	return ds
}

func validateStructureContainerShapes(structure map[string]any, ds *Diagnostics) {
	for _, key := range []string{"cover", "closing"} {
		if value, present := structure[key]; present {
			if _, ok := value.(map[string]any); !ok {
				ds.add("structure."+key, CodeInvalidSlide,
					fmt.Sprintf("%s must be an object, got %s", key, jsonShapeName(value)))
			}
		}
	}
	value, present := structure["sections"]
	if !present {
		return
	}
	sections, ok := value.([]any)
	if !ok {
		ds.add("structure.sections", CodeInvalidSlides,
			fmt.Sprintf("sections must be an array, got %s", jsonShapeName(value)))
		return
	}
	for i, value := range sections {
		path := fmt.Sprintf("structure.sections[%d]", i)
		section, ok := value.(map[string]any)
		if !ok {
			ds.add(path, CodeInvalidSlide,
				fmt.Sprintf("section must be an object, got %s", jsonShapeName(value)))
			continue
		}
		if slides, present := section["slides"]; present {
			if _, ok := slides.([]any); !ok {
				ds.add(path+".slides", CodeInvalidSlides,
					fmt.Sprintf("section slides must be an array, got %s", jsonShapeName(slides)))
			}
		}
	}
}

// jsonShapeName returns a friendly name for the JSON/YAML shape of v, used in
// container-shape diagnostics so messages stay free of internal Go type names.
func jsonShapeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "a boolean"
	case string:
		return "a string"
	case float64, int, int64:
		return "a number"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	default:
		return "a non-object value"
	}
}

// parseErrorDiagnostics wraps a decode error as a root-scoped diagnostic.
func parseErrorDiagnostics(err error) Diagnostics {
	var ds Diagnostics
	msg := err.Error()
	// The YAML decoder leaves the position out when the fault is on the first
	// line (a one-line flow mapping), so the author gets no spot at all.
	if rest, ok := strings.CutPrefix(msg, "invalid YAML: yaml: "); ok && !strings.HasPrefix(rest, "line ") && !strings.Contains(rest, " line ") {
		msg = "invalid YAML: yaml: line 1: " + rest
	}
	ds.add("", CodeParseError, msg)
	return ds
}

// knownTopLevelKeys are the only top-level fields a semantic deck spec carries.
var knownTopLevelKeys = []string{"meta", "slides", "structure"}

// topLevelMigrations maps a common stale top-level key onto the field it should
// be. These are checked before the generic fuzzy suggestion so well-known
// migration mistakes get an exact, actionable hint.
var topLevelMigrations = map[string]string{
	"deck":         "meta",
	"presentation": "meta",
	"title":        "meta.title",
	"subtitle":     "meta.subtitle",
}

// knownMetaKeys are the only fields the meta object carries. They mirror
// DeckMeta's json tags and the schema's DeckMeta.additionalProperties:false, so
// unknown meta keys are reported rather than silently dropped by the struct
// decode of rawDeck.Meta.
var knownMetaKeys = []string{"title", "subtitle", "archetype", "template", "audience", "author", "date", "source", "chrome", "viewing_mode", "type_scale", "accent_strategy", "design_mode", "chart_output", "allow_placeholder_text", "navigator", "required_layouts", "layout_map", "waivers"}

var knownStructureKeys = []string{"cover", "auto_agenda", "sections", "closing"}
var knownSectionKeys = []string{"title", "slides", "appendix"}

// metaMigrations maps a common stale/alias meta key onto the field it should be,
// checked before the generic fuzzy suggestion (mirrors topLevelMigrations).
var metaMigrations = map[string]string{
	"name":      "title",
	"heading":   "title",
	"type":      "archetype",
	"category":  "archetype",
	"theme":     "template",
	"presenter": "author",
	// Deck furniture lives in the meta block; point the top-level
	// spellings there rather than rejecting them outright (go-slide-creator-zmjs).
	"footer":          "chrome",
	"confidentiality": "chrome",
	"page_numbers":    "chrome",
	"client":          "chrome",
	"client_name":     "chrome",
}

// buildDeckSpec converts the lenient rawDeck into a DeckSpec, validating the
// archetype and each slide's kind discriminator and emitting path-scoped
// diagnostics for anything unrecognized. top is the same document decoded into a
// generic map (nil if the root is not a mapping) and is used to flag unknown
// top-level keys with targeted suggestions.
func buildDeckSpec(raw rawDeck, top map[string]any) (*DeckSpec, Diagnostics) {
	var ds Diagnostics

	normalizeDeckText(&raw)
	checkUnknownTopLevel(top, &ds)
	checkUnknownMeta(top, &ds)
	checkUnknownStructure(top, &ds)

	_, slidesPresent := top["slides"]
	spec := &DeckSpec{Meta: raw.Meta, slidesPresent: slidesPresent}
	if spec.Meta.Chrome != nil {
		meta, _ := top["meta"].(map[string]any)
		chrome, _ := meta["chrome"].(map[string]any)
		if tracker, set := chrome["tracker"].(bool); set && !tracker {
			declined := *spec.Meta.Chrome
			declined.TrackerDeclined = true
			spec.Meta.Chrome = &declined
		}
	}

	if raw.Meta.Archetype != "" && !raw.Meta.Archetype.Valid() {
		ds.add("meta.archetype", CodeUnknownArchetype,
			fmt.Sprintf("unknown archetype %q; expected one of %s",
				raw.Meta.Archetype, joinStrings(AllArchetypes())))
	}

	spec.Slides = make([]SlideSpec, 0, len(raw.Slides))
	for i, elem := range raw.Slides {
		path := fmt.Sprintf("slides[%d]", i)
		m, ok := elem.(map[string]any)
		if !ok {
			// A non-object slide element (string, number, array, null) is not a
			// usable slide. Report it path-scoped and keep validating the rest so
			// the agent sees every problem at once, instead of aborting the whole
			// decode with an opaque type error.
			ds.add(path, CodeInvalidSlide,
				fmt.Sprintf("slide must be an object, got %s", jsonShapeName(elem)))
			continue
		}
		slide := buildSlideSpec(path, m, &ds)
		spec.Slides = append(spec.Slides, slide)
	}
	if raw.Structure != nil {
		st := &DeckStructure{AutoAgenda: raw.Structure.AutoAgenda}
		if raw.Structure.Cover != nil {
			cover := buildSlideSpec("structure.cover", raw.Structure.Cover, &ds)
			st.Cover = &cover
		}
		for i, rawSection := range raw.Structure.Sections {
			section := DeckSection{Title: rawSection.Title, Appendix: rawSection.Appendix}
			for j, elem := range rawSection.Slides {
				path := fmt.Sprintf("structure.sections[%d].slides[%d]", i, j)
				m, ok := elem.(map[string]any)
				if !ok {
					ds.add(path, CodeInvalidSlide, fmt.Sprintf("slide must be an object, got %s", jsonShapeName(elem)))
					continue
				}
				section.Slides = append(section.Slides, buildSlideSpec(path, m, &ds))
			}
			st.Sections = append(st.Sections, section)
		}
		if raw.Structure.Closing != nil {
			closing := buildSlideSpec("structure.closing", raw.Structure.Closing, &ds)
			st.Closing = &closing
		}
		spec.Structure = st
	}

	return spec, ds
}

func checkUnknownStructure(top map[string]any, ds *Diagnostics) {
	structure, ok := top["structure"].(map[string]any)
	if !ok {
		return
	}
	checkUnknownKeysAt("structure", structure, knownStructureKeys, ds)
	sections, ok := structure["sections"].([]any)
	if !ok {
		return
	}
	for i, value := range sections {
		if section, ok := value.(map[string]any); ok {
			checkUnknownKeysAt(fmt.Sprintf("structure.sections[%d]", i), section, knownSectionKeys, ds)
		}
	}
}

func checkUnknownKeysAt(path string, object map[string]any, allowed []string, ds *Diagnostics) {
	known := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		known[key] = true
	}
	keys := make([]string, 0)
	for key := range object {
		if !known[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		message := fmt.Sprintf("unknown field %q; expected one of %s", key, strings.Join(allowed, ", "))
		if best, d := textdist.Within(strings.ToLower(key), allowed, 2); d >= 0 {
			message = fmt.Sprintf("unknown field %q; did you mean %q?", key, best)
		}
		ds.add(path+"."+key, CodeUnknownField, message)
	}
}

// buildSlideSpec validates and converts a single raw slide map.
func buildSlideSpec(path string, m map[string]any, ds *Diagnostics) SlideSpec {
	var slide SlideSpec

	kindRaw, ok := m["kind"]
	switch {
	case !ok:
		ds.add(path, CodeMissingKind,
			fmt.Sprintf("slide is missing the required \"kind\" field; expected one of %s", joinStrings(AllSlideKinds())))
	default:
		kindStr, isStr := kindRaw.(string)
		switch {
		case !isStr:
			ds.add(path+".kind", CodeInvalidKindType,
				fmt.Sprintf("kind must be a string, got %T", kindRaw))
		case strings.TrimSpace(kindStr) == "":
			// A present-but-blank kind ("" or whitespace-only) carries no usable
			// discriminator, so it is treated as absent and left for validateSlide
			// to report a single, canonical missing-kind finding. Emitting an
			// "unknown slide kind \"\"" diagnostic here as well would double up with
			// that finding under the same code and path with a contradictory message.
		default:
			slide.Kind = SlideKind(kindStr)
			if !slide.Kind.Valid() {
				ds.add(path+".kind", CodeUnknownKind, unknownKindMessage(kindStr))
			}
		}
	}

	// Retain the kind-specific payload (everything except the discriminator).
	if len(m) > 0 {
		body := make(map[string]any, len(m))
		for k, v := range m {
			if k == "kind" {
				continue
			}
			body[k] = blankToEmpty(v)
		}
		capSlideTitle(path, body, ds)
		if len(body) > 0 {
			slide.Body = body
		}
	}

	return slide
}

// maxSlideTitleRunes is the longest slide title the parser passes on. A title
// hundreds of times over any kind's budget (they publish 94-116 characters)
// is refused here by length, before any text measurement: measuring cost
// time per character, and a 600,000-character title held validate for two
// minutes (go-slide-creator-kwkdz). The kept text is cut to the limit so the
// rest of the evaluation stays fast.
const maxSlideTitleRunes = 1000

// Length caps for the other classes of measured text. Each is generous (the
// kinds budget tens to a few hundred characters); past it the text is refused
// by length before any measurement runs.
const (
	maxBodyTextRunes = 5000  // body paragraphs, cells, descriptions: any text not named below
	maxNotesRunes    = 20000 // speaker notes
	maxPayloadDepth  = 64    // nesting guard for the walk
)

// longTextExempt names fields whose value is data, not measured text.
var longTextExempt = map[string]bool{
	"image": true, "svg": true, "svg_data": true, "data": true, "src": true,
	"url": true, "path": true, "icon": true, "background": true, "source_path": true,
}

func capLimitFor(key string) int {
	switch key {
	case "title":
		return maxSlideTitleRunes
	case "notes", "speaker_notes":
		return maxNotesRunes
	}
	return maxBodyTextRunes
}

// capSlideTitle refuses, by length, every text field of a slide payload that
// is far over any budget (title 1000, notes 20000, other text 5000), reports
// the field's path, and cuts the kept text to the cap so the rest of the
// evaluation stays fast.
func capSlideTitle(path string, body map[string]any, ds *Diagnostics) {
	for k, v := range body {
		body[k] = capLongText(path+"."+k, k, v, 0, ds)
	}
}

func capLongText(path, key string, v any, depth int, ds *Diagnostics) any {
	if depth > maxPayloadDepth || longTextExempt[key] {
		return v
	}
	switch x := v.(type) {
	case string:
		limit := capLimitFor(key)
		if len(x) <= limit || strings.HasPrefix(x, "data:") {
			return x
		}
		runes := []rune(x)
		if len(runes) <= limit {
			return x
		}
		noun := "text field"
		if key == "title" {
			noun = "slide title"
		}
		ds.add(path, CodeInvalidSlide,
			fmt.Sprintf("%s is %d characters; a %s holds at most %d (the kinds budget far less): shorten it", key, len(runes), noun, limit))
		return string(runes[:limit])
	case map[string]any:
		for k, e := range x {
			x[k] = capLongText(path+"."+k, k, e, depth+1, ds)
		}
	case []any:
		for i, e := range x {
			x[i] = capLongText(fmt.Sprintf("%s[%d]", path, i), key, e, depth+1, ds)
		}
	}
	return v
}

// checkUnknownTopLevel emits a direct diagnostic for every top-level key that is
// not part of the semantic deck-spec vocabulary, attaching a targeted "did you
// mean" suggestion for common migration mistakes and near-miss typos. top is nil
// when the root is not a mapping, in which case there is nothing to check.
func checkUnknownTopLevel(top map[string]any, ds *Diagnostics) {
	if top == nil {
		return
	}
	known := make(map[string]bool, len(knownTopLevelKeys))
	for _, k := range knownTopLevelKeys {
		known[k] = true
	}
	keys := make([]string, 0, len(top))
	for k := range top {
		if !known[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		msg := fmt.Sprintf("unknown top-level field %q; expected one of %s",
			k, strings.Join(knownTopLevelKeys, ", "))
		if sug := suggestTopLevel(k); sug != "" {
			msg = fmt.Sprintf("unknown top-level field %q; did you mean %q?", k, sug)
		}
		ds.add(k, CodeUnknownField, msg)
	}
}

// suggestTopLevel returns the field an unknown top-level key was most likely
// meant to be: a known migration target, then the closest valid key within a
// small edit distance, or "" when nothing is close enough.
func suggestTopLevel(key string) string {
	lower := strings.ToLower(key)
	if hint, ok := topLevelMigrations[lower]; ok {
		return hint
	}
	best, _ := textdist.Within(lower, knownTopLevelKeys, 2)
	return best
}

// checkUnknownMeta emits a diagnostic for every key inside the meta object that
// is not a recognized DeckMeta field, mirroring the schema's
// DeckMeta.additionalProperties:false. Without this, unknown meta keys vanish in
// the struct decode of rawDeck.Meta, so a typo like "tilte" produces no hint.
//
// top is the generic decode of the document root (nil when the root is not a
// mapping). A present-but-non-object meta is reported separately as
// CodeInvalidMeta before this runs, so a failed type assertion here is simply a
// no-op.
func checkUnknownMeta(top map[string]any, ds *Diagnostics) {
	if top == nil {
		return
	}
	meta, ok := top["meta"].(map[string]any)
	if !ok {
		return
	}
	known := make(map[string]bool, len(knownMetaKeys))
	for _, k := range knownMetaKeys {
		known[k] = true
	}
	keys := make([]string, 0, len(meta))
	for k := range meta {
		if !known[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		msg := fmt.Sprintf("unknown meta field %q; expected one of %s",
			k, strings.Join(knownMetaKeys, ", "))
		if sug := suggestMeta(k); sug != "" {
			msg = fmt.Sprintf("unknown meta field %q; did you mean %q?", k, sug)
		}
		ds.add("meta."+k, CodeUnknownField, msg)
	}
	checkUnknownLayoutMapKeys(meta, ds)
}

// layoutMapEntryKeys are the keys a meta.layout_map entry carries.
var layoutMapEntryKeys = []string{"kind", "layout", "slots"}

// checkUnknownLayoutMapKeys reports a key of a layout_map entry that is none of
// its own: left alone, a typo such as "slot" would vanish in the struct decode
// and the mapping it was meant to carry with it.
func checkUnknownLayoutMapKeys(meta map[string]any, ds *Diagnostics) {
	entries, _ := meta["layout_map"].([]any)
	for i, raw := range entries {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		keys := make([]string, 0, len(entry))
		for k := range entry {
			if !slices.Contains(layoutMapEntryKeys, k) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			msg := fmt.Sprintf("unknown field %q in a layout_map entry; expected one of %s", k, strings.Join(layoutMapEntryKeys, ", "))
			if best, _ := textdist.Within(strings.ToLower(k), layoutMapEntryKeys, 2); best != "" {
				msg = fmt.Sprintf("unknown field %q in a layout_map entry; did you mean %q?", k, best)
			}
			ds.add(fmt.Sprintf("meta.layout_map[%d].%s", i, k), CodeUnknownField, msg)
		}
	}
}

// suggestMeta returns the meta field an unknown key was most likely meant to be:
// a known migration target, then the closest valid key within a small edit
// distance, or "" when nothing is close enough (mirrors suggestTopLevel).
func suggestMeta(key string) string {
	lower := strings.ToLower(key)
	if hint, ok := metaMigrations[lower]; ok {
		return hint
	}
	best, _ := textdist.Within(lower, knownMetaKeys, 2)
	return best
}

// joinStrings renders string-typed names (kinds, archetypes) for diagnostic
// messages.
func joinStrings[T ~string](vals []T) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = string(v)
	}
	return strings.Join(parts, ", ")
}

// blankToEmpty reads a whitespace-only string as the empty string, at any depth
// of a payload. The pattern value schemas guard a required label with
// minLength 1 and compare with "", so "   " passed them and drew an exhibit
// with no words while "" was refused (go-slide-creator-2yo9k): a blank label is
// an empty one. Maps and slices are copied, never edited in place.
func blankToEmpty(v any) any {
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return ""
		}
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = blankToEmpty(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = blankToEmpty(e)
		}
		return out
	}
	return v
}
