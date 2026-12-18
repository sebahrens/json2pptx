package semantic

// This file implements the semantic validation gates: the layer that, given a
// parsed DeckSpec, enforces the MVP authoring rules and emits agent-facing
// diagnostics. The diagnostics are produced directly as transport-neutral
// internal/diagnostics.Diagnostic values so a caller can wrap them with
// diagnostics.BuildEnvelope without an intermediate adapter. The parser's own
// path-scoped semantic.Diagnostics are bridged into the same shape via
// Diagnostics.ToDiagnostics, so a CLI/MCP surface can present parse and
// validation findings in one envelope.

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/policy/placeholder"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/textdist"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// Strictness controls how strictly the advisory semantic rules are enforced.
// Hard structural rules (missing required fields, unknown kinds/archetypes) are
// always errors regardless of strictness.
type Strictness string

const (
	// StrictnessOff suppresses advisory findings entirely; only hard structural
	// errors are emitted.
	StrictnessOff Strictness = "off"
	// StrictnessWarn (the default) emits advisory findings as warnings.
	StrictnessWarn Strictness = "warn"
	// StrictnessStrict promotes advisory findings to errors.
	StrictnessStrict Strictness = "strict"
)

// weakSubstringMarkers are distinctive enough (multi-word or sentinel-shaped)
// that any case-insensitive substring match reliably indicates placeholder text.
var weakSubstringMarkers = []string{"lorem ipsum", "__fill__", "placeholder"}

// weakTokenRE matches the short alpha filler markers (tbd, todo, fixme) only as
// whole words. Matching them as substrings false-positives on ordinary words
// (e.g. "Mastodon" contains "todo"). Word boundaries keep "TODO:" or "(tbd)"
// tripping while embedded occurrences do not.
var weakTokenRE = regexp.MustCompile(`\b(tbd|todo|fixme)\b`)

// shapeKind names the JSON type a kind's compiler expects for a payload field.
// A field present with a different type is silently dropped by the per-kind
// compilers (strField/stringList/mapList all skip wrong-typed values), so
// validation flags the mismatch instead of letting the content vanish.
type shapeKind int

const (
	shapeString shapeKind = iota
	shapeBoolean
	shapeStringOrInteger
	shapeArray
	shapeObject
	// shapeStringOrObject is for a field whose compiler reads either — an
	// image_case picture is a path string or a {path, alt} object.
	shapeStringOrObject
	// shapeNumber is a JSON number (an image_case picture width).
	shapeNumber
)

// label returns the human-readable expected-type phrase for a finding message.
func (k shapeKind) label() string {
	switch k {
	case shapeBoolean:
		return "a boolean"
	case shapeNumber:
		return "a number"
	case shapeStringOrInteger:
		return "a string or an integer"
	case shapeArray:
		return "an array"
	case shapeObject:
		return "an object"
	case shapeStringOrObject:
		return "a string or an object"
	default:
		return "a string"
	}
}

// kindFieldShapes is the per-kind payload-shape contract: for each slide kind it
// lists the payload fields whose compiler reads a fixed JSON type, mapping each
// to that expected type. A field present with a mismatching type compiles to
// nothing (the extractors drop it), so validation emits a SEMANTIC_FIELD_TYPE
// finding rather than shipping an empty/incomplete slide. Fields a kind does not
// read are absent here and left untouched (a later phase may interpret them).
// raw_json2pptx's "slide" is validated structurally by validateRawEscapeHatch.
var kindFieldShapes = map[SlideKind]map[string]shapeKind{
	KindTitle:            {"title": shapeString, "subtitle": shapeString, "eyebrow": shapeString, "audience": shapeString, "presenter": shapeString, "date": shapeString, "image": shapeStringOrObject, "variant": shapeString},
	KindSection:          {"title": shapeString, "subtitle": shapeString, "question": shapeString, "show_chapters": shapeBoolean, "variant": shapeString},
	KindExecutiveSummary: {"title": shapeString, "points": shapeArray, "takeaways": shapeArray, "takeaway": shapeString, "bottom_line": shapeString},
	KindKPISnapshot:      {"title": shapeString, "kpis": shapeArray, "metrics": shapeArray, "takeaway": shapeString},
	KindChartInsight:     {"title": shapeString, "chart": shapeObject, "insights": shapeArray, "insight": shapeString, "source": shapeString, "takeaway": shapeString},
	KindComparison: {
		"title": shapeString, "columns": shapeArray, "takeaway": shapeString,
		"markers": shapeString, "connectors": shapeBoolean, "highlight_column": shapeString, "highlight_row": shapeStringOrInteger,
	},
	KindOptionMatrix: {
		"title": shapeString, "criteria": shapeArray, "columns": shapeArray,
		"options": shapeArray, "rows": shapeArray, "scale": shapeString,
		"decisive_criterion": shapeString, "highlight_label": shapeString,
		"corner_label": shapeString, "takeaway": shapeString,
	},
	KindTable: {
		"title": shapeString, "headers": shapeArray, "columns": shapeArray, "rows": shapeArray,
		"column_widths": shapeArray, "column_alignments": shapeArray, "column_types": shapeArray, "takeaway": shapeString, "totals_row": shapeBoolean, "highlight_column": shapeStringOrInteger,
	},
	KindArchitecture: {
		"title": shapeString, "tiers": shapeArray, "layers": shapeArray,
		"rails": shapeArray, "side_rails": shapeArray, "takeaway": shapeString,
	},
	KindAgenda: {
		"title": shapeString, "sections": shapeArray, "items": shapeArray,
		"agenda": shapeArray, "takeaway": shapeString,
		"current": shapeStringOrInteger, "current_section": shapeStringOrInteger, "highlight": shapeStringOrInteger, "active": shapeStringOrInteger,
	},
	KindQuote: {
		"title": shapeString, "quotes": shapeArray, "testimonials": shapeArray,
		"voices": shapeArray, "quote": shapeString, "text": shapeString,
		"attribution": shapeString, "name": shapeString, "speaker": shapeString,
		"author": shapeString, "role": shapeString, "takeaway": shapeString,
	},
	KindBridge: {"title": shapeString, "columns": shapeArray, "unit": shapeString, "caption": shapeString, "takeaway": shapeString},
	// foundation is a string or a list of levels; the pillars resolver types it.
	KindPillars: {"title": shapeString, "pillars": shapeArray, "objective": shapeString, "beam": shapeString, "roof_badges": shapeArray, "takeaway": shapeString},
	KindOrg:     {"title": shapeString, "nodes": shapeArray, "takeaway": shapeString},
	KindTeam: {
		"title": shapeString, "members": shapeArray, "people": shapeArray,
		"team": shapeArray, "takeaway": shapeString,
	},
	KindStencil:    {"title": shapeString, "stencil": shapeString, "values": shapeObject, "takeaway": shapeString},
	KindLayoutPage: {"title": shapeString, "subtitle": shapeString, "layout": shapeString, "slots": shapeObject, "takeaway": shapeString},
	KindBigStatement: {
		"title": shapeString, "statement": shapeString, "context": shapeString, "takeaway": shapeString,
		"image": shapeStringOrObject,
	},
	KindPhotoGrid: {"title": shapeString, "items": shapeArray, "takeaway": shapeString},
	KindPanelBars: {"title": shapeString, "categories": shapeArray, "panels": shapeArray, "takeaway": shapeString},
	KindStat: {
		"title": shapeString, "value": shapeString, "stat": shapeString, "number": shapeString,
		"metric": shapeString, "label": shapeString, "caption": shapeString, "subtitle": shapeString,
		"unit": shapeString, "suffix": shapeString, "context": shapeString, "detail": shapeString,
		"description": shapeString, "source": shapeString, "takeaway": shapeString,
	},
	KindTimeline: {
		"title": shapeString, "milestones": shapeArray, "stops": shapeArray,
		"events": shapeArray, "timeline": shapeArray, "takeaway": shapeString,
	},
	KindRiskHeatmap: {
		"title": shapeString, "items": shapeArray, "size": shapeNumber,
		"likelihood_label": shapeString, "impact_label": shapeString,
		"likelihood_levels": shapeArray, "impact_levels": shapeArray,
		"takeaway": shapeString,
	},
	KindMatrix2x2: {
		"title": shapeString, "quadrants": shapeArray, "cells": shapeArray, "boxes": shapeArray,
		"top_left": shapeObject, "top_right": shapeObject, "bottom_left": shapeObject, "bottom_right": shapeObject,
		"x_axis": shapeString, "x_axis_label": shapeString,
		"y_axis": shapeString, "y_axis_label": shapeString,
		"x_low": shapeString, "x_high": shapeString, "y_low": shapeString, "y_high": shapeString,
		"takeaway": shapeString,
	},
	KindFramework: {
		"title": shapeString, "framework": shapeString, "type": shapeString,
		"model": shapeString, "sections": shapeObject, "takeaway": shapeString,
	},
	KindImageCase: {
		"title": shapeString, "image": shapeStringOrObject, "eyebrow": shapeString, "heading": shapeString,
		"body": shapeString, "text": shapeString, "story": shapeString, "description": shapeString,
		"bullets": shapeArray, "metrics": shapeArray, "callouts": shapeArray, "caption": shapeString,
		"image_side": shapeString, "image_label": shapeString, "takeaway": shapeString,
		"placeholder": shapeString, "photo": shapeStringOrObject, "screenshot": shapeStringOrObject,
		"image_width_pct": shapeNumber,
	},
	KindProcess: {"title": shapeString, "steps": shapeArray, "lanes": shapeArray, "takeaway": shapeString},
	KindCycle: {
		"title": shapeString, "phases": shapeArray, "steps": shapeArray, "items": shapeArray,
		"intake": shapeArray, "style": shapeString, "center": shapeStringOrObject, "highlight": shapeStringOrInteger,
		"left_label": shapeString, "right_label": shapeString, "left_count": shapeNumber, "takeaway": shapeString,
	},
	KindRoadmap: {
		"title": shapeString, "phases": shapeArray, "takeaway": shapeString,
		"parallel_tracks": shapeArray, "workstreams": shapeArray, "parallel_label": shapeString,
	},
	KindDecision: {
		"title": shapeString, "options": shapeArray, "choices": shapeArray, "alternatives": shapeArray,
		"recommendation": shapeString, "takeaway": shapeString,
	},
	KindNextSteps: {
		"title": shapeString, "actions": shapeArray, "next_steps": shapeArray, "steps": shapeArray,
		"decisions": shapeArray, "decisions_requested": shapeArray, "asks": shapeArray,
		"decisions_label": shapeString, "actions_label": shapeString, "lead": shapeString, "takeaway": shapeString,
	},
	KindPlainList: {"title": shapeString, "items": shapeArray, "takeaway": shapeString},
	KindClosing:   {"title": shapeString, "subtitle": shapeString, "contact": shapeString, "date": shapeString, "image": shapeStringOrObject, "variant": shapeString},
	KindRegions:   {"gap": shapeNumber, "divider": shapeBoolean, "title": shapeString, "arrangement": shapeString, "regions": shapeArray, "takeaway": shapeString},
}

// shapeMatches reports whether v has the JSON type the shape expects.
func shapeMatches(v any, k shapeKind) bool {
	switch k {
	case shapeBoolean:
		_, ok := v.(bool)
		return ok
	case shapeStringOrInteger:
		switch n := v.(type) {
		case string, int:
			return true
		case float64:
			return !math.IsInf(n, 0) && !math.IsNaN(n) && n == math.Trunc(n)
		}
		return false
	case shapeString:
		_, ok := v.(string)
		return ok
	case shapeArray:
		_, ok := v.([]any)
		return ok
	case shapeObject:
		_, ok := v.(map[string]any)
		return ok
	case shapeStringOrObject:
		switch v.(type) {
		case string, map[string]any:
			return true
		}
		return false
	case shapeNumber:
		switch n := v.(type) {
		case int, int64, json.Number:
			return true
		case float64:
			return !math.IsInf(n, 0) && !math.IsNaN(n)
		}
		return false
	}
	return false
}

// jsonTypeName returns the article+name of a decoded JSON value's type, for
// finding messages. JSON numbers decode to float64 under the lenient decoder.
func jsonTypeName(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	case bool:
		return "a boolean"
	case float64, int, int64:
		return "a number"
	default:
		return "an unexpected type"
	}
}

// semDiags accumulates validation diagnostics, applying the strictness policy to
// advisory findings as they are added.
type semDiags struct {
	strict Strictness
	out    []diagnostics.Diagnostic
}

// hard appends an always-error structural diagnostic.
func (s *semDiags) hard(path, code, msg string) {
	s.out = append(s.out, diagnostics.Diagnostic{
		Code:     code,
		Message:  msg,
		Path:     path,
		Severity: diagnostics.SeverityError,
	})
}

// cap appends a content-budget finding as a warning: the slide still renders,
// because a text length or item count over the budget is a density question the
// fitters answer by growing, wrapping or shrinking to the readable floor. Only
// measured overflow or text below that floor refuses (go-slide-creator-evhyx).
// It is suppressed under StrictnessOff like any advisory.
func (s *semDiags) cap(path, code, msg string) {
	if s.strict == StrictnessOff {
		return
	}
	s.out = append(s.out, diagnostics.Diagnostic{
		Code:     code,
		Message:  msg,
		Path:     path,
		Severity: diagnostics.SeverityWarning,
	})
}

// advisory appends a finding whose severity follows the strictness policy:
// suppressed under off, a warning under warn, an error under strict.
func (s *semDiags) advisory(path, code, msg string) {
	if s.strict == StrictnessOff {
		return
	}
	sev := diagnostics.SeverityWarning
	if s.strict == StrictnessStrict {
		sev = diagnostics.SeverityError
	}
	s.out = append(s.out, diagnostics.Diagnostic{
		Code:     code,
		Message:  msg,
		Path:     path,
		Severity: sev,
	})
}

// advisoryFix is advisory with an attached fix suggestion.
func (s *semDiags) advisoryFix(path, code, msg string, fix *diagnostics.Fix) {
	n := len(s.out)
	s.advisory(path, code, msg)
	if len(s.out) > n {
		s.out[len(s.out)-1].Fix = fix
	}
}

// requireUsableContent reports whether a required content-bearing list field
// yields at least one entry the compiler can render. When the field cleared the
// raw presence gate (so the required-field loop stayed silent) but every entry
// is blank or labelless — extracting to zero usable content — it emits a
// blocking error: the silent content-drop that otherwise compiles to a
// title-only slide. The error is always-hard (independent of strictness) because
// it is a missing-content condition, matching the required-field gate. It
// returns true only when usable > 0, so callers can gate density/range
// advisories on real content.
func (s *semDiags) requireUsableContent(path string, kind SlideKind, field string, body map[string]any, usable int) bool {
	if usable > 0 {
		return true
	}
	// Report against whichever key the author actually supplied (the canonical
	// field or an accepted alias), so the path points at real payload content.
	present := field
	if !hasNonEmpty(body, field) {
		for _, a := range slideKindRegistry[kind].RequiredAliases[field] {
			if hasNonEmpty(body, a) {
				present = a
				break
			}
		}
	}
	if hasNonEmpty(body, present) {
		s.hard(path+"."+present, diagnostics.CodeSemanticRequired,
			fmt.Sprintf("%q is present but every entry is blank; provide at least one entry with usable content", present))
	}
	return false
}

// Validate enforces the MVP semantic authoring rules over a parsed DeckSpec and
// returns transport-neutral diagnostics. The result is always non-nil-safe to
// pass to diagnostics.BuildEnvelope; an empty slice means the spec is clean at
// the given strictness. An unrecognized strict value is treated as warn.
func Validate(spec *DeckSpec, strict Strictness) []diagnostics.Diagnostic {
	switch strict {
	case StrictnessOff, StrictnessWarn, StrictnessStrict:
	default:
		strict = StrictnessWarn
	}
	// The splits the compiler applies by default are validated as drawn, and
	// reported (go-slide-creator-gh5tj).
	applied, notes := autoSplit(spec, strict)
	return append(validateSpec(applied, strict), notes...)
}

// validateSpec is Validate on a spec whose default splits are already applied.
func validateSpec(spec *DeckSpec, strict Strictness) []diagnostics.Diagnostic {
	s := &semDiags{strict: strict}
	if spec == nil {
		s.hard("", diagnostics.CodeSemanticRequired, "semantic deck spec is empty")
		return s.out
	}
	validateMeta(spec, s)
	if spec.Structure != nil && (len(spec.Slides) > 0 || spec.slidesPresent) {
		s.hard("structure", "STRUCTURE_AND_SLIDES", "structure and slides are mutually exclusive — use one or the other")
	}
	if spec.Structure != nil {
		if len(spec.Structure.Sections) == 0 {
			s.hard("structure.sections", diagnostics.CodeSemanticRequired, "structured deck must contain at least one section")
		}
		for i, section := range spec.Structure.Sections {
			path := fmt.Sprintf("structure.sections[%d]", i)
			if strings.TrimSpace(section.Title) == "" {
				s.hard(path+".title", diagnostics.CodeSemanticRequired, "section title is required")
			}
			if len(section.Slides) == 0 {
				s.hard(path+".slides", diagnostics.CodeSemanticRequired, "section must contain at least one semantic slide")
			}
		}
	}
	// The slides array or structured form is required and must produce at least one slide. The lenient
	// decoder turns an absent or empty slides field into a zero-length slice, so
	// both the missing-array case and an explicit empty array land here. Blocking
	// early keeps a zero-slide deck from compiling to a null/empty deck behind a
	// green validate gate.
	if len(spec.Slides) == 0 && spec.Structure == nil {
		s.hard("slides", diagnostics.CodeSemanticRequired,
			"deck must contain at least one slide; the required \"slides\" array is missing or empty")
	}
	sources := expandedSlides(spec)
	for _, source := range sources {
		validateSlideAt(source.SourcePath, source.Slide, s)
	}
	validateTakeawayRepetition(sources, s)
	validateRepeatedLead(sources, s)
	validateRepeatedItems(sources, s)
	validateClaims(sources, s)
	suggestSplits(sources, s)
	suggestReferenceLines(sources, s)
	capSuggestions(s)
	validateSlideIDs(spec, s)
	return s.out
}

// slideIDPattern is the shape of a slide id: it starts with a letter so it can
// never be mistaken for an array index in a patch path (/slides/3 vs
// /slides/risk), and stays short enough to type.
var slideIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,39}$`)

// ValidSlideID reports whether id is usable as a slide handle.
func ValidSlideID(id string) bool { return slideIDPattern.MatchString(id) }

// validateSlideIDs checks the optional per-slide id: a patch addresses a slide
// by it, so it must be well-formed and name exactly one slide
// (go-slide-creator-1w3uo).
func validateSlideIDs(spec *DeckSpec, s *semDiags) {
	seen := map[string]string{}
	for _, source := range expandedSlides(spec) {
		raw, present := source.Slide.Body["id"]
		if !present {
			continue
		}
		path := source.SourcePath + ".id"
		id, ok := raw.(string)
		if !ok {
			s.hard(path, diagnostics.CodeSemanticFieldType, fmt.Sprintf("slide id must be a string, got %T", raw))
			continue
		}
		if !ValidSlideID(id) {
			s.hard(path, diagnostics.CodeSemanticFieldType, fmt.Sprintf(
				"slide id %q is not usable: start with a letter, then letters, digits, _ or - (at most 40 characters)", id))
			continue
		}
		if first, dup := seen[id]; dup {
			s.hard(path, diagnostics.CodeSemanticFieldType, fmt.Sprintf(
				"slide id %q is already used by %s; ids must be unique so a patch can address one slide", id, first))
			continue
		}
		seen[id] = source.SourcePath
	}
}

// Check parses a semantic document and validates the resulting spec, returning
// the parse and validation diagnostics together as one transport-neutral slice
// ready for diagnostics.BuildEnvelope.
func Check(filename string, data []byte, strict Strictness) []diagnostics.Diagnostic {
	spec, parseDiags := Parse(filename, data)
	out := parseDiags.ToDiagnostics()
	if spec != nil {
		out = append(out, Validate(spec, strict)...)
		// Deck-rhythm advisories are computed from the normalized IR so `semantic
		// validate` surfaces the same monotony/structure findings the compile and
		// render paths emit. Compile gathers these itself (it does not call Check),
		// so there is no double-emit.
		out = append(out, rhythmDiagnostics(Normalize(spec), strict)...)
	}
	// The parse and validate passes both report an unregistered, non-empty kind
	// at the same code+path+message (parse: CodeUnknownKind→SEMANTIC_UNKNOWN_KIND;
	// validateSlide: SEMANTIC_UNKNOWN_KIND), so an unknown kind surfaces twice in
	// the merged slice. Each pass must keep emitting standalone — the parser feeds
	// callers that never validate, and Validate runs without a parse pass on the
	// compile path — so collapse exact duplicates here, where both passes meet.
	return dedupExact(out)
}

// dedupExact drops findings that are byte-identical to an earlier one
// (code+path+message+severity), preserving first-occurrence order. Two findings
// indistinguishable on all four fields carry no extra signal for the consuming
// agent, so collapsing them removes double-emit noise without losing diagnostics
// that differ in any field (e.g. the same path with a different message).
func dedupExact(in []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	if len(in) < 2 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := in[:0]
	for _, d := range in {
		key := string(d.Severity) + "\x00" + d.Code + "\x00" + d.Path + "\x00" + d.Message
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, d)
	}
	return out
}

// validateMeta enforces deck-level rules: a title is required and a present
// archetype must be registered. Every meta string a reader sees (title,
// subtitle, date, source, author, audience, chrome furniture) is scanned for
// placeholder content.
func validateMeta(spec *DeckSpec, s *semDiags) {
	validateSectionChapters(spec, s)
	if spec.Meta.Chrome != nil && runeLen(spec.Meta.Chrome.Sticker) > 20 {
		s.hard("meta.chrome.sticker", diagnostics.CodeSemanticFieldType, "sticker holds at most 20 characters")
	}
	if v := spec.Meta.TypeScale; v != "" && v != "compact" && v != "comfortable" && v != "presentation" {
		s.hard("meta.type_scale", diagnostics.CodeSemanticRequired, "type_scale must be compact, comfortable, or presentation")
	}
	// The same enums the DeckSpec schema and the raw validator enforce, so an
	// invalid value cannot pass semantic validate and then render with the
	// engine default (go-slide-creator-csclk.46).
	if v := spec.Meta.AccentStrategy; v != "" && v != "primary" && v != "rotate" && v != "section-keyed" {
		s.hard("meta.accent_strategy", diagnostics.CodeSemanticRequired, "accent_strategy must be primary, rotate, or section-keyed")
	}
	if v := spec.Meta.ViewingMode; v != "" && v != "present" && v != "read" {
		s.hard("meta.viewing_mode", diagnostics.CodeSemanticRequired, "viewing_mode must be present or read")
	}
	validateMetaLanguage(s, spec.Meta.Language)
	if v := spec.Meta.DesignMode; v != "" && v != "constrained" && v != "free" {
		s.hard("meta.design_mode", diagnostics.CodeSemanticRequired, "design_mode must be constrained or free")
	}
	if v := spec.Meta.ChartOutput; v != "" && v != "picture" && v != "native" {
		s.hard("meta.chart_output", diagnostics.CodeSemanticRequired, "chart_output must be picture or native")
	}
	if strings.TrimSpace(spec.Meta.Title) == "" {
		s.hard("meta.title", diagnostics.CodeSemanticRequired, "deck title (meta.title) is required")
	} else {
		scanWeak("meta.title", spec.Meta.Title, s)
	}
	scanWeak("meta.subtitle", spec.Meta.Subtitle, s)
	// Every other meta string a reader sees is scanned too: a plan_deck draft
	// ships meta.date "__FILL__", the footer date of every content slide, and
	// validation must not pass it (go-slide-creator-hf8tf).
	scanWeak("meta.date", spec.Meta.Date, s)
	scanWeak("meta.source", spec.Meta.Source, s)
	scanWeak("meta.author", spec.Meta.Author, s)
	scanWeak("meta.audience", spec.Meta.Audience, s)
	if c := spec.Meta.Chrome; c != nil {
		scanWeak("meta.chrome.confidentiality", c.Confidentiality, s)
		scanWeak("meta.chrome.client_name", c.ClientName, s)
		scanWeak("meta.chrome.project_code", c.ProjectCode, s)
		scanWeak("meta.chrome.footer_date", c.FooterDate, s)
	}

	if spec.Meta.Archetype != "" && !spec.Meta.Archetype.Valid() {
		s.hard("meta.archetype", diagnostics.CodeSemanticUnknownArchetype,
			fmt.Sprintf("unknown archetype %q; expected one of %s", spec.Meta.Archetype, joinStrings(AllArchetypes())))
	}
	validateMetaWaivers(spec, s)
	validateMetaRequiredLayouts(spec, s)
	validateMetaLayoutMap(spec, s)
}

// validateMetaLanguage rejects a meta.language that is not a BCP 47 tag.
func validateMetaLanguage(s *semDiags, v string) {
	if v == "" {
		return
	}
	if _, ok := types.NormalizeLanguage(v); !ok {
		s.hard("meta.language", diagnostics.CodeSemanticRequired, "language must be a BCP 47 tag such as en-US, de-CH or fr-FR")
	}
}

// validateMetaWaivers checks meta.waivers: each names a waivable finding once
// and says why the rule does not apply.
func validateMetaWaivers(spec *DeckSpec, s *semDiags) {
	seenWaivers := map[string]bool{}
	for i, w := range spec.Meta.Waivers {
		path := fmt.Sprintf("meta.waivers[%d]", i)
		code, waivable := CanonicalWaivableCode(w.Code)
		switch {
		case !waivable:
			s.hard(path+".code", diagnostics.CodeSemanticRequired,
				fmt.Sprintf("finding %q cannot be waived; meta.waivers accepts %s, each as {\"code\":\"<one of them>\",\"reason\":\"<why>\"}", w.Code, strings.Join(append(WaivableFindingCodes(), WaivableAdvisoryCodes()...), ", ")))
		case seenWaivers[code]:
			s.hard(path+".code", diagnostics.CodeSemanticRequired, fmt.Sprintf("finding %q is waived more than once", code))
		}
		seenWaivers[code] = true
		if strings.TrimSpace(w.Reason) == "" {
			s.hard(path+".reason", diagnostics.CodeSemanticRequired, "a waiver needs a reason: say why the rule does not apply to this deck")
		}
	}
}

// validateMetaRequiredLayouts checks meta.required_layouts: canonical names,
// each listed once.
func validateMetaRequiredLayouts(spec *DeckSpec, s *semDiags) {
	seenLayouts := map[string]bool{}
	for i, requested := range spec.Meta.RequiredLayouts {
		normalized := strings.ToLower(strings.TrimSpace(requested))
		path := fmt.Sprintf("meta.required_layouts[%d]", i)
		if !layout.IsCanonicalName(normalized) {
			s.hard(path, diagnostics.CodeSemanticRequiredLayoutUnknown,
				fmt.Sprintf("unknown canonical layout %q; expected one of %s", requested, strings.Join(layout.CanonicalNames(), ", ")))
			continue
		}
		if seenLayouts[normalized] {
			s.hard(path, diagnostics.CodeSemanticRequiredLayoutDuplicate,
				fmt.Sprintf("canonical layout %q is listed more than once", normalized))
		}
		seenLayouts[normalized] = true
	}
}

func validateSlideAt(path string, slide SlideSpec, s *semDiags) {
	if runeLen(strPayloadField(slide.Body, "sticker")) > 20 {
		s.hard(path+".sticker", diagnostics.CodeSemanticFieldType, "sticker holds at most 20 characters")
	}

	// Kind discriminator must be present and registered before the payload can
	// be interpreted.
	if slide.Kind == "" {
		s.hard(path+".kind", diagnostics.CodeSemanticUnknownKind,
			fmt.Sprintf("slide is missing the required \"kind\" field; expected one of %s", joinStrings(AllSlideKinds())))
		scanWeakBody(path, slide.Body, s)
		return
	}
	info, ok := LookupKind(slide.Kind)
	if !ok {
		s.hard(path+".kind", diagnostics.CodeSemanticUnknownKind, unknownKindMessage(string(slide.Kind)))
		scanWeakBody(path, slide.Body, s)
		return
	}

	// A pattern / layout override that names something this kind cannot compile
	// to is a no-op: normalizeSlide keeps its own choice. Saying nothing meant
	// an agent following analyze_deck_rhythm's "break this run" advice watched
	// its variation vanish into a clean validate (go-slide-creator-u5az).
	validateCompositionOverride(path, slide, s)

	// Every kind-specific required payload field must be present and non-empty.
	// A field with registered aliases is satisfied when the canonical name OR any
	// alias carries content (required-one-of): the compiler reads the aliases
	// interchangeably, so requiring only the canonical name would block an
	// otherwise-compileable spec (e.g. kpi_snapshot's "metrics" alias for "kpis").
	for _, field := range info.RequiredFields {
		if fieldOrAliasPresent(slide.Body, field, info.RequiredAliases[field]) {
			continue
		}
		s.hard(path+"."+field, diagnostics.CodeSemanticRequired,
			fmt.Sprintf("%s slide requires a %s field", slide.Kind, requiredFieldPhrase(field, info.RequiredAliases[field])))
	}

	// Flag payload fields present with the wrong JSON type for the kind. The
	// compilers silently drop wrong-typed values, so without this the content
	// disappears behind a green validate gate (a numeric title, points given as a
	// string). This is advisory (warn/error by strictness); a required list that
	// extracts to zero usable content is separately blocked by requireUsableContent.
	validateFieldShapes(path, slide, s)

	// Flag payload keys the compiler never reads (typos, invented fields, chart
	// data in the wrong place) instead of silently dropping their content.
	validateUnknownFields(path, decisionApprovalFields(path, slide, s), s)
	validateItemIcons(path, slide, s)

	validateKindRules(path, slide, s)
	suggestExhibit(path, slide, s)
	checkTitleCount(path, slide, s)
	validateTakeawayPlacement(path, slide, s)

	scanWeakBody(path, slide.Body, s)
}

// kindConclusionPresent reports whether the slide already carries its kind's
// own conclusion callout: an executive summary's bottom_line (or its
// recommendation alias) or a decision's recommendation. That callout IS the
// slide's one-line takeaway, so asking for another one would only nudge agents into
// authoring a second conclusion that runs on into the same band
// (go-slide-creator-8w4rb).
func kindConclusionPresent(slide SlideSpec) bool {
	switch slide.Kind {
	case KindExecutiveSummary:
		return slide.String("bottom_line") != "" || slide.String("recommendation") != ""
	case KindDecision:
		return slide.String("recommendation") != ""
	}
	return false
}

// validateFieldShapes emits a SEMANTIC_FIELD_TYPE advisory for each payload
// field present with a JSON type the kind's compiler cannot read. It consults
// kindFieldShapes, the per-kind payload-shape contract, and walks the body in
// sorted key order for deterministic diagnostics. A null value is treated as
// absent (presence is the required-field loop's job); only a present, wrong-
// typed value is flagged. The finding is advisory so it warns under warn and
// errors under strict, matching the other authoring advisories; total content
// loss on a required list is separately blocked by requireUsableContent.
func validateFieldShapes(path string, slide SlideSpec, s *semDiags) {
	shapes, ok := kindFieldShapes[slide.Kind]
	if !ok {
		return
	}
	for _, field := range slices.Sorted(maps.Keys(slide.Body)) {
		want, governed := shapes[field]
		if !governed {
			continue
		}
		v := slide.Body[field]
		if v == nil || shapeMatches(v, want) {
			continue
		}
		s.advisory(path+"."+field, diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("%q must be %s but is %s; a %q slide drops the wrong-typed value, losing this content",
				field, want.label(), jsonTypeName(v), slide.Kind))
	}
}

// validateKindRules applies the density and richness rules that are specific to
// individual slide kinds.
func validateKindRules(path string, slide SlideSpec, s *semDiags) {
	if spec := kindSpecs[slide.Kind]; spec.validate != nil {
		spec.validate(path, slide, s)
	}
}

// validateAgenda reports which agenda visual a section list is losing. An
// agenda with one section is a heading, not a contents page; with eleven it is
// a wall. Both still render — as a numbered bullet list — so the rule says what
// is lost rather than blocking (go-slide-creator-3rvk).
func validateAgenda(path string, slide SlideSpec, s *semDiags) {
	n := slides.UsableAgendaSectionCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "sections", slide.Body, n) {
		return
	}
	if over := slides.AgendaOverBudget(slide.Body); over != "" {
		why := degradeBudgetExceeded
		if !slides.AgendaCountInRange(slide.Body) {
			why = degradeCountOutOfRange
		}
		s.degrade(path+".sections",
			fmt.Sprintf("agenda %s (otherwise it degrades to a bullet list)", over),
			"agenda", degradeToBullets, why)
	}
	if field := slides.AgendaUnresolvedCurrent(slide.Body); field != "" {
		s.advisory(path+"."+field, diagnostics.CodeSemanticReferenceUnresolved,
			fmt.Sprintf("%s names no section (use a 1-based number up to %d or a section title), so the current-section marker is not drawn", field, n))
	}
}

// validatePlainList reports a list outside 3–8 items, which is set at body
// size all the same: fewer reads as a sentence, more is a wall and wants a
// table or a split (go-slide-creator-4r14g).
func validatePlainList(path string, slide SlideSpec, s *semDiags) {
	items := slides.PlainListItems(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "items", slide.Body, len(items)) {
		return
	}
	if n := len(items); n < slides.PlainListMinItems || n > slides.PlainListMaxItems {
		s.advisory(path+".items", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("a plain list holds %d–%d items at body size; this one has %d: merge or split the content", slides.PlainListMinItems, slides.PlainListMaxItems, n))
	}
}

// validateNextSteps reports a next-steps payload that will not render as the
// next-steps visual (go-slide-creator-7lzdh). It still renders — as bullets —
// so the rule says what is lost rather than blocking.
func validateNextSteps(path string, slide SlideSpec, s *semDiags) {
	field := slides.NextStepsActionsField(slide.Body)
	if !hasNonEmpty(slide.Body, field) && slides.NextStepsDecisionLed(slide.Body) {
		field = slides.NextStepsDecisionsField(slide.Body)
	}
	n := slides.UsableNextStepsActionCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, field, slide.Body, n) {
		return
	}
	reason := slides.NextStepsDegradeReason(slide.Body)
	if reason == "" {
		return
	}
	why := degradeBudgetExceeded
	if n < 2 || n > 6 || strings.Contains(reason, "decisions must contain") || strings.Contains(reason, "decisions: ") {
		why = degradeCountOutOfRange
	}
	s.degrade(path+"."+field,
		fmt.Sprintf("next_steps renders 2–6 actions (action ≤90, owner ≤40, date ≤20 chars) and 0–5 decisions (≤160 chars) as the next-steps visual, or 1–5 decisions with up to 6 actions beneath them when decisions lead; %s, so it degrades to a bullet list", reason),
		"next-steps", degradeToBullets, why)
}

func validateBridge(path string, slide SlideSpec, s *semDiags) {
	field, problem := slides.BridgeProblem(slide.Body)
	if problem == "" {
		if at, running, total, bad := slides.BridgeTotalMismatch(slide.Body); bad {
			s.advisory(path+"."+at, string(diagnostics.CodeSemanticBridgeTotalMismatch),
				fmt.Sprintf("bridge total %s does not match the running sum %s of the columns before it; correct the total or the deltas",
					strconv.FormatFloat(total, 'f', -1, 64), strconv.FormatFloat(running, 'f', -1, 64)))
		}
		return
	}
	if field == "columns" && !hasNonEmpty(slide.Body, "columns") {
		return
	} // required-field gate
	fullPath := path + "." + field
	budget := strings.Contains(problem, "exceed")
	if budget {
		reason := degradeBudgetExceeded
		if field == "columns" {
			reason = degradeCountOutOfRange
		}
		s.degrade(fullPath, "bridge "+problem+"; columns are preserved as bullets", "waterfall-bridge", degradeToBullets, reason)
		return
	}
	s.hard(fullPath, string(diagnostics.CodeSemanticFieldType), "bridge "+problem)
}

func validatePillars(path string, slide SlideSpec, s *semDiags) {
	field, problem, hard := slides.PillarsIssue(slide.Body)
	if problem == "" || (field == "pillars" && !hasNonEmpty(slide.Body, "pillars")) {
		return
	}
	if hard {
		s.hard(path+"."+field, string(diagnostics.CodeSemanticFieldType), "pillars "+problem)
		return
	}
	s.degrade(path+"."+field, "pillars "+problem+"; all content is preserved as bullets", slides.PillarsWantedPattern(slide.Body), degradeToBullets, degradeBudgetExceeded)
}

func validateOrg(path string, slide SlideSpec, s *semDiags) {
	field, problem, hard := slides.OrgIssue(slide.Body)
	if problem == "" {
		for _, lone := range slides.OrgLoneRoots(slide.Body) {
			s.advisory(fmt.Sprintf("%s.nodes[%d].parent", path, lone.Index), string(diagnostics.CodeSemanticFieldType),
				fmt.Sprintf("org node %q has no parent and no reports, so it is drawn as a box beside the tree joined to nothing: set parent to the node it reports to, or give it reports", lone.Name))
		}
	}
	if problem == "" || (field == "nodes" && !hasNonEmpty(slide.Body, "nodes")) {
		return
	}
	if hard {
		s.hard(path+"."+field, string(diagnostics.CodeSemanticFieldType), "org "+problem)
		return
	}
	s.degrade(path+"."+field, "org "+problem+"; all named nodes are preserved as bullets", "org_chart", degradeToBullets, degradeBudgetExceeded)
}

func validateQuote(path string, slide SlideSpec, s *semDiags) {
	field := slides.QuoteFieldName(slide.Body)
	var sources []string
	for _, key := range []string{"quotes", "testimonials", "voices", "quote", "text"} {
		if hasNonEmpty(slide.Body, key) {
			sources = append(sources, key)
		}
	}
	if len(sources) > 1 {
		s.hard(path+"."+sources[1], string(diagnostics.CodeAmbiguousInput),
			fmt.Sprintf("quote has competing content sources %s; use one list or one shorthand field", strings.Join(sources, ", ")))
	}
	validateQuoteItems(path, field, slide.Body[field], s)
	n := slides.UsableQuoteCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "quotes", slide.Body, n) {
		return
	}
	if over := slides.QuoteOverBudget(slide.Body); over != "" {
		reason := degradeBudgetExceeded
		if n == 2 || n > 8 {
			reason = degradeCountOutOfRange
		}
		s.degrade(path+"."+field,
			fmt.Sprintf("quote %s (otherwise it degrades to quote bullets)", over),
			quoteVisual(n), degradeToBullets, reason)
	}
}

func validateQuoteItems(path, field string, raw any, s *semDiags) {
	if field != "quotes" && field != "testimonials" && field != "voices" {
		return
	}
	entries, ok := raw.([]any)
	if !ok {
		return // The top-level field-shape validator reports the wrong type.
	}
	for i, item := range entries {
		validateQuoteItem(fmt.Sprintf("%s.%s[%d]", path, field, i), item, s)
	}
}

func validateQuoteItem(path string, item any, s *semDiags) {
	switch v := item.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			s.hard(path, string(diagnostics.CodeSemanticRequired), "quote text must not be blank")
		}
	case map[string]any:
		usable := false
		for _, key := range []string{"text", "quote"} {
			if value, has := v[key]; has {
				if str, isString := value.(string); isString {
					usable = usable || strings.TrimSpace(str) != ""
				} else {
					s.hard(path+"."+key, string(diagnostics.CodeSemanticFieldType), "quote text must be a string")
				}
			}
		}
		if !usable {
			s.hard(path+".text", string(diagnostics.CodeSemanticRequired), "quote item needs non-empty text or quote")
		}
	default:
		s.hard(path, string(diagnostics.CodeSemanticFieldType), "quote item must be a string or object")
	}
}

// budgetRule describes a kind whose required list must hold usable content and
// whose pattern budgets, once exceeded, degrade the slide to a text fallback
// that keeps every entry. The advisory names what broke rather than blocking.
type budgetRule struct {
	field      string // the required list, as the author writes it
	usable     func(map[string]any) int
	overBudget func(map[string]any) string
	label      string // names the kind in the advisory
	pattern    string // the visual the slide loses
	tail       string // what it degrades to, for "otherwise it degrades to ..."
	// items, when set, lists every over-budget item at its own field; they are
	// reported in one pass in place of the first-offender sentence.
	items func(map[string]any) []slides.BudgetItem
}

var (
	// team: the team-bios budgets (go-slide-creator-13lj).
	teamBudget = budgetRule{"members", slides.UsableTeamMemberCount, slides.TeamOverBudget, "team", "team-bios", "a bullet list", nil}
	// architecture: the arch-stack budgets (go-slide-creator-162os).
	architectureBudget = budgetRule{"tiers", slides.UsableTierCount, slides.ArchitectureOverBudget, "architecture", "arch-stack", "a bullet list", slides.ArchitectureBudgetItems}
	// timeline: the timeline-horizontal bounds (go-slide-creator-wrsb).
	timelineBudget = budgetRule{"milestones", slides.UsableTimelineStopCount, slides.TimelineOverBudget, "timeline", "timeline-horizontal", "a dated bullet list", nil}
	// matrix: the quadrant visual needs four headed quadrants and two named
	// axes (go-slide-creator-ykjh).
	matrixBudget = budgetRule{"quadrants", slides.UsableMatrixQuadrantCount, slides.MatrixOverBudget, "matrix", "matrix-2x2", "a bullet list", nil}
	// framework: a named thing with fixed parts, so a missing part is named
	// rather than drawn as an empty quadrant (go-slide-creator-anzx).
	frameworkBudget = budgetRule{"sections", slides.UsableFrameworkSectionCount, slides.FrameworkOverBudget, "framework", "", "grouped bullets", nil}
)

// validateBudgetRule requires usable content in the rule's list, then reports
// a payload over the pattern's budgets as a degrade.
func validateBudgetRule(r budgetRule, path string, slide SlideSpec, s *semDiags) {
	if !s.requireUsableContent(path, slide.Kind, r.field, slide.Body, r.usable(slide.Body)) {
		return
	}
	if over := r.overBudget(slide.Body); over != "" {
		if r.items != nil {
			if items := r.items(slide.Body); len(items) > 0 {
				s.degradeItems(path, items, "otherwise it degrades to "+r.tail, r.pattern, degradeToBullets)
				return
			}
		}
		s.degrade(path+"."+r.field,
			fmt.Sprintf("%s %s (otherwise it degrades to %s)", r.label, over, r.tail),
			r.pattern, degradeToBullets, degradeBudgetExceeded)
	}
}

// budgetValidator is the kindSpec validator for a budgetRule.
func budgetValidator(r budgetRule) func(string, SlideSpec, *semDiags) {
	return func(path string, slide SlideSpec, s *semDiags) { validateBudgetRule(r, path, slide, s) }
}

// validateTeam applies the team budgets and flags a stand-in name ("Consultant
// 1") as placeholder content: a roster of them passes every budget and draws a
// slide of invented people (go-slide-creator-jy4s9).
func validateTeam(path string, slide SlideSpec, s *semDiags) {
	validateBudgetRule(teamBudget, path, slide, s)
	for _, p := range slides.TeamPlaceholderNames(slide.Body) {
		s.advisory(path+"."+p, diagnostics.CodeSemanticWeakContent,
			"this name is a stand-in, not a person; name the team member, or drop the team slide until the people are known")
	}
}

// validateStat reports a number or its words outside the stat-hero budgets.
// Past them the slide still renders, as a content slide, so the advisory names
// the budget that broke rather than blocking. A missing value is the
// required-field gate's business (value, with its stat / number / metric
// aliases), so this rule speaks only to budgets (go-slide-creator-2hkc).
func validateStat(path string, slide SlideSpec, s *semDiags) {
	for _, issue := range slides.StatBudgetIssues(slide.Body) {
		s.degrade(path+"."+issue.Field,
			fmt.Sprintf("stat %s (otherwise it degrades to a content slide)", issue.Message),
			"stat-hero", degradeToContent, degradeBudgetExceeded)
	}
}

// validateCycle reports a loop its style cannot draw (go-slide-creator-53v5u).
// An unknown style and a field the style does not draw are errors: the first
// has no picture to fall back to and the second loses authored text. Anything
// else — a count outside the style's range, an over-long label, a radial with
// no center — still renders, as a numbered list, so each is reported at the
// field to edit with where the content belongs.
func validateCycle(path string, slide SlideSpec, s *semDiags) {
	if style := strPayloadField(slide.Body, "style"); !slides.CycleStyleKnown(style) {
		s.hard(path+".style", diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("unknown style %q; expected one of %s", style, joinQuoted(slides.CycleStyles)))
		return
	}
	n := slides.UsableCyclePhaseCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "phases", slide.Body, n) {
		return
	}
	for _, d := range slides.CycleDroppedFields(slide.Body) {
		s.hard(path+"."+d.Field, diagnostics.CodeSemanticUnknownField, d.Message)
	}
	visual := slides.CycleVisual(slide.Body)
	const tail = " (otherwise it degrades to a numbered list)"
	for _, issue := range slides.CycleIssues(slide.Body) {
		at := path + "." + issue.Field
		switch {
		case issue.Invalid:
			s.hard(at, diagnostics.CodeSemanticFieldType, issue.Message)
		case issue.Max > 0:
			s.degradeCount(at, "cycle "+issue.Message+tail, visual, degradeToBullets, issue.Min, issue.Max)
		case issue.Allowed > 0:
			before := len(s.out)
			s.degradeFix(at, issue.Message+tail,
				&diagnostics.Fix{Kind: "restore_visual", Params: map[string]any{"max_chars": issue.Allowed}},
				visual, degradeToBullets, degradeBudgetExceeded)
			if len(s.out) > before {
				s.out[before].Details = map[string]any{"measured": issue.Measured, "allowed": issue.Allowed}
			}
		default:
			s.degrade(at, "cycle "+issue.Message+tail, visual, degradeToBullets, degradeBudgetExceeded)
		}
	}
}

// validateRiskHeatmap reports a risk heat map the grid cannot place
// (go-slide-creator-ec74l). It still renders — as bullets that keep each
// risk's two ratings — so the rule says what broke rather than blocking.
func validateRiskHeatmap(path string, slide SlideSpec, s *semDiags) {
	const field = "items"
	n := slides.UsableRiskHeatmapItemCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, field, slide.Body, n) {
		return
	}
	reason := slides.RiskHeatmapDegradeReason(slide.Body)
	if reason == "" {
		return
	}
	why := degradeBudgetExceeded
	if n > 20 {
		why = degradeCountOutOfRange
	}
	s.degrade(path+"."+field,
		fmt.Sprintf("risk_heatmap places 1–20 risks (name ≤40 chars) whose likelihood and impact are levels of the grid; %s, so it degrades to a bullet list", reason),
		"risk-heatmap", degradeToBullets, why)
}

// validateImageCase reports a case study the split cannot take. An image with
// nothing said about it is a plain image slide, which the pattern refuses too
// (go-slide-creator-q31s).
func validateImageCase(path string, slide SlideSpec, s *semDiags) {
	if fit := slides.ImageCaseFit(slide.Body); fit != "" && fit != "cover" && fit != "contain" {
		s.hard(path+".image.fit", diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("image.fit %q is not a fit; use \"cover\" (default, crops to fill the frame) or \"contain\" (keeps a whole screenshot or exhibit)", fit))
	}
	if raw, set := slide.Body["image_width_pct"]; set && raw != nil && shapeMatches(raw, shapeNumber) {
		if pct, ok := slides.ImageCaseImageWidthPct(slide.Body); !ok {
			s.hard(path+".image_width_pct", diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("image_width_pct %v is outside %d–%d, the share of the content width the picture column can take (default 45; a wide screenshot wants 55–60)",
					pct, slides.ImageCaseMinWidthPct, slides.ImageCaseMaxWidthPct))
		}
	}
	validateImageCaseCallouts(path, slide, s)
	// Missing assets remain visible under strictness off. Drafts may render,
	// but delivery surfaces promote this finding to a readiness blocker.
	if !slides.ImageCaseHasImage(slide.Body) {
		sev := diagnostics.SeverityWarning
		if s.strict == StrictnessStrict {
			sev = diagnostics.SeverityError
		}
		s.out = append(s.out, diagnostics.Diagnostic{
			Code: diagnostics.CodeSemanticImageMissing, Path: path + ".image", Severity: sev,
			Message: "image case is missing its picture; labels only describe a draft placeholder. Set image (or photo / screenshot) to a path or URL, or use a text-only slide kind before delivery",
		})
	}
	if over := slides.ImageCaseOverBudget(slide.Body); over != "" {
		s.degrade(path+".body",
			fmt.Sprintf("image case %s (otherwise it degrades to a content slide)", over),
			"image-text-split", degradeToContent, degradeBudgetExceeded)
	}
}

// validateImageCaseCallouts reports callouts the picture cannot carry. A
// callout that cannot be drawn would vanish, so each problem is an error at
// the entry that has it (go-slide-creator-n3j96).
func validateImageCaseCallouts(path string, slide SlideSpec, s *semDiags) {
	raw, _ := slide.Body["callouts"].([]any)
	if len(raw) == 0 {
		return
	}
	if !slides.ImageCaseHasImage(slide.Body) {
		s.hard(path+".callouts", diagnostics.CodeSemanticRequired,
			"callouts point at the picture, and this image case has none; set image (a path or URL) or remove callouts")
		return
	}
	if len(raw) > slides.ImageCaseMaxCallouts {
		s.hard(path+".callouts", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("image case has %d callouts; a picture holds %d before the labels crowd it — keep the points the story needs", len(raw), slides.ImageCaseMaxCallouts))
	}
	read := map[int]slides.ImageCaseCallout{}
	for _, c := range slides.ImageCaseCallouts(slide.Body) {
		read[c.Index] = c
	}
	for i := range raw {
		cpath := fmt.Sprintf("%s.callouts[%d]", path, i)
		c, isObject := read[i]
		switch {
		case !isObject:
			s.hard(cpath, diagnostics.CodeSemanticFieldType, "a callout must be an object {label, x, y, units?}")
		case c.Label == "":
			s.hard(cpath+".label", diagnostics.CodeSemanticRequired, "a callout needs a label")
		case len([]rune(c.Label)) > slides.ImageCaseCalloutLabelMax:
			s.cap(cpath+".label", diagnostics.CodeSemanticDensity,
				fmt.Sprintf("callout label is %d characters; a callout holds %d — keep it to a tag and put the explanation in bullets", len([]rune(c.Label)), slides.ImageCaseCalloutLabelMax))
		case !c.HasPoint:
			s.hard(cpath, diagnostics.CodeSemanticRequired, "a callout needs numeric x and y: the point on the image it points at")
		case c.Units != "" && c.Units != "fraction" && c.Units != "px":
			s.hard(cpath+".units", diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("callout units %q is not a unit; use \"fraction\" (default, 0–1 from the image's top-left corner) or \"px\" (the file's own pixels)", c.Units))
		case !c.Usable():
			s.hard(cpath, diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("callout point (%g, %g) is outside the image; fractions run 0–1 from its top-left corner (set units \"px\" for pixel coordinates)", c.X, c.Y))
		}
	}
}

// ClosingTitleEditorialTargetChars keeps the ask on a closing slide concise.
const ClosingTitleEditorialTargetChars = 40

// validateClosing flags verbose display copy on a plain closing slide.
// Closings with bullets use the content layout and its normal title guidance.
func validateClosing(path string, slide SlideSpec, s *semDiags) {
	if slides.ClosingHasBullets(slide.Body) {
		return
	}
	if n := len([]rune(strings.TrimSpace(slide.String("title")))); n > ClosingTitleEditorialTargetChars {
		s.advisoryFix(path+".title", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("closing title is %d characters. Keep the ask within the %d-character editorial target and move owner, date and rationale to the subtitle.", n, ClosingTitleEditorialTargetChars),
			&diagnostics.Fix{Kind: "shorten_title", Params: map[string]any{
				"current_chars":          n,
				"max_chars":              ClosingTitleEditorialTargetChars,
				"editorial_target_chars": ClosingTitleEditorialTargetChars,
			}})
	}
}

// decisionApprovalFields reports an approval with assigned follow-up as a kind
// mismatch. Exclude its two fields from the typo scan so an assignment cannot
// be reinterpreted as an alternative or discarded by an unknown-field patch.
func decisionApprovalFields(path string, slide SlideSpec, s *semDiags) SlideSpec {
	if slide.Kind != KindDecision || strings.TrimSpace(slide.String("decision")) == "" || len(slides.DecisionOptions(slide.Body)) > 0 {
		return slide
	}
	actions, _ := slide.Body["actions"].([]any)
	if len(actions) == 0 {
		return slide
	}
	s.hard(path+".actions", diagnostics.CodeInvalidParameter,
		"This slide asks for approval and assigns follow-up work. Use kind \"next_steps\", put the existing decision text in the decisions array, and keep the actions with their action text, owners and due dates.")
	slide.Body = maps.Clone(slide.Body)
	delete(slide.Body, "decision")
	delete(slide.Body, "actions")
	return slide
}

// validateDecision reports options that cannot take a numbered visual. They
// still render, as the content slide this kind has always produced, so the
// advisory says which visual is lost rather than blocking
// (go-slide-creator-4ndv).
func validateDecision(path string, slide SlideSpec, s *semDiags) {
	validateDuplicateConclusion(path, slide.String("recommendation"), slide.String("takeaway"), "the recommendation", slides.DecisionPattern(slide.Body) != "", s)
	for _, field := range []string{"options", "choices", "alternatives"} {
		raw, ok := slide.Body[field].([]any)
		if !ok {
			continue
		}
		for i, entry := range raw {
			if option, ok := entry.(map[string]any); ok {
				validateDecisionOptionFlag(fmt.Sprintf("%s.%s[%d]", path, field, i), option, s)
			}
		}
		// Recommending is optional: a decision can be a set of asks the room
		// takes together, none preferred. One recommended option is a
		// recommendation, two or more a combined one, marked on each or listed
		// in the slide's recommended field (go-slide-creator-3hcw6, dlwn6).
		break // Match DecisionOptions' first-list alias precedence.
	}
	for _, ref := range slides.DecisionUnresolvedRecommended(slide.Body) {
		s.advisory(path+"."+ref, diagnostics.CodeSemanticReferenceUnresolved,
			fmt.Sprintf("%s matches no option label and is not an in-range 0-based index, so that option is not marked recommended", ref))
	}
	validateDecisionVisual(path, slide, s)
}

// validateDecisionVisual reports why a decision's options cannot take a
// numbered visual: every label or detail over budget at its own path, or the
// one structural reason (a count, a missing detail).
func validateDecisionVisual(path string, slide SlideSpec, s *semDiags) {
	if items := slides.DecisionBudgetItems(slide.Body); len(items) > 0 {
		s.degradeItems(path, items, "otherwise the slide degrades to a content slide", "", degradeToContent)
		return
	}
	if over := slides.DecisionOverBudget(slide.Body); over != "" {
		s.degrade(path+".options",
			fmt.Sprintf("decision %s (otherwise it degrades to a content slide)", over),
			"", degradeToContent, degradeBudgetExceeded)
	}
}

// validateDecisionOptionFlag checks one option's recommended flag: it must be
// a boolean, and a recommended option needs a label to be recommended by.
func validateDecisionOptionFlag(path string, option map[string]any, s *semDiags) {
	value, present := option["recommended"]
	if !present {
		return
	}
	flag, valid := value.(bool)
	if !valid {
		s.hard(path+".recommended", diagnostics.CodeSemanticFieldType, "recommended must be a boolean")
		return
	}
	if !flag {
		return
	}
	for _, key := range []string{"label", "title", "name", "option"} {
		if label, ok := option[key].(string); ok && strings.TrimSpace(label) != "" {
			return
		}
	}
	s.hard(path, diagnostics.CodeSemanticRequired, "recommended option needs a non-empty label")
}

// validateDuplicateConclusion reports a takeaway authored beside the kind's own
// conclusion. A repeat is shown once; a distinct takeaway on a slide whose
// visual draws the conclusion band (oneBand) is moved to the speaker notes,
// because a slide carries one conclusion band, not two stacked near-duplicates
// (go-slide-creator-zvu7c).
func validateDuplicateConclusion(path, conclusion, takeaway, label string, oneBand bool, s *semDiags) {
	if strings.TrimSpace(conclusion) == "" || strings.TrimSpace(takeaway) == "" {
		return
	}
	switch {
	case slides.DuplicateConclusion(conclusion, takeaway):
		s.advisory(path+".takeaway", diagnostics.CodeSemanticDuplicateCallout,
			"takeaway repeats "+label+"; the conclusion band shows it once")
	case oneBand:
		s.advisory(path+".takeaway", diagnostics.CodeSemanticDuplicateCallout,
			"a slide has one conclusion band and "+label+" is it; the takeaway is moved to the speaker notes — drop the takeaway, or merge it into "+label)
	}
}

// validateProcess counts steps the compiler can render (blank entries are
// dropped), so a process of all-blank steps fails fast instead of compiling to
// a title-only slide, and the 3–8 process-flow range reflects real content.
func validateProcess(path string, slide SlideSpec, s *semDiags) {
	n := slides.UsableStepCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "steps", slide.Body, n) {
		return
	}
	if problem := slides.ProcessLaneProblem(slide.Body); problem != "" {
		s.degrade(path+".steps", "process lanes: "+problem+"; the steps draw without lanes, each keeping its actor in its text", "swimlane", "process-flow", degradeBudgetExceeded)
	}
	if items := slides.ProcessBudgetItems(slide.Body); len(items) > 0 {
		s.degradeItems(path, items, "otherwise the slide degrades to a bullet list", "process-flow", degradeToBullets)
	} else if over := slides.ProcessOverBudget(slide.Body); over != "" {
		s.degrade(path+".steps",
			fmt.Sprintf("process %s (otherwise it degrades to a bullet list)", over),
			"process-flow", degradeToBullets, degradeBudgetExceeded)
	}
}

// validateRoadmap applies the same usable-count rule to a roadmap's phases,
// then the pattern's text budgets and the parallel-track cap: past any of
// them the slide degrades to bullets, and each over-long field is reported
// at its own path (go-slide-creator-ptazs).
func validateRoadmap(path string, slide SlideSpec, s *semDiags) {
	for _, d := range slides.RoadmapDroppedContent(slide.Body) {
		s.hard(path+"."+d.Field, diagnostics.CodeSemanticFieldType, d.Message)
	}
	n := slides.UsablePhaseCount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "phases", slide.Body, n) {
		return
	}
	if n < 3 || n > 6 {
		s.degradeCount(path+".phases",
			fmt.Sprintf("roadmap has %d usable phases; 3–6 render as a phase-roadmap visual (otherwise it degrades to a bullet list)", n),
			"phase-roadmap", degradeToBullets, 3, 6)
		return
	}
	if problem := slides.RoadmapTrackCountProblem(slide.Body); problem != "" {
		s.degradeCount(path+"."+roadmapTracksField(slide.Body),
			fmt.Sprintf("roadmap %s (otherwise it degrades to a bullet list)", problem),
			"phase-roadmap", degradeToBullets, 0, slides.RoadmapMaxTracks)
	}
	if items := slides.RoadmapBudgetItems(slide.Body); len(items) > 0 {
		s.degradeItems(path, items, "otherwise the slide degrades to a bullet list", "phase-roadmap", degradeToBullets)
		return
	}
	suggestRoadmapDeliverables(path, slide, s)
}

// suggestRoadmapDeliverables notes a roadmap whose phases are one short
// sentence each: it is drawn as a light strip, and the chevron-and-box design
// needs deliverables per phase to fill its boxes. fix.params.value is the
// phases array with an `items` list added to each phase.
func suggestRoadmapDeliverables(path string, slide SlideSpec, s *semDiags) {
	if !slides.RoadmapDrawnAsStrip(slide.Body) {
		return
	}
	raw, _ := slide.Body["phases"].([]any)
	phases := make([]any, 0, len(raw))
	for _, e := range raw {
		t, ok := e.(map[string]any)
		if !ok {
			phases = append(phases, e)
			continue
		}
		ph := map[string]any{}
		for k, v := range t {
			ph[k] = v
		}
		name := "the phase"
		for _, k := range []string{"name", "title", "label", "phase"} {
			if v, ok := t[k].(string); ok && v != "" {
				name = v
				break
			}
		}
		ph["items"] = []any{"First deliverable of " + name, "Second deliverable of " + name}
		phases = append(phases, ph)
	}
	s.info(path+".phases", string(diagnostics.CodeSemanticExhibitAvailable),
		"each roadmap phase is one short sentence, so it is drawn as a light strip; give each phase 2-4 deliverables in `items` (and a date_label) to earn the chevron-and-box design, or keep the strip. fix.params.value is the phases array with items added: replace the placeholder deliverables",
		map[string]any{"from": "roadmap", "kind": "roadmap", "field": "items"})
	s.out[len(s.out)-1].Fix = &diagnostics.Fix{Kind: "provide_value", Params: map[string]any{
		"path":  path + ".phases",
		"value": phases,
		"hint":  "adds 2-4 deliverables per phase; the roadmap then draws boxes with rows",
	}}
}

// roadmapTracksField is the key the roadmap's parallel tracks were authored
// under, for a finding's path.
func roadmapTracksField(body map[string]any) string {
	if _, ok := body["parallel_tracks"].([]any); !ok {
		if _, alias := body["workstreams"].([]any); alias {
			return "workstreams"
		}
	}
	return "parallel_tracks"
}

// valuesChartTypes are chart types whose data is a flat {categories, values}
// list rather than {categories, series[]}.
var valuesChartTypes = map[string]bool{
	"pie_chart": true, "donut_chart": true, "pie": true, "donut": true, "funnel_chart": true, "funnel": true,
	"waterfall_chart": true, "waterfall": true,
}

// chartDataShape returns the expected chart.data shape (as a readable string)
// and a minimal example for a chart type.
func chartDataShape(chartType string) (string, map[string]any) {
	if valuesChartTypes[chartType] {
		return "{categories:[…], values:[…]}", map[string]any{
			"categories": []any{"Enterprise", "Mid-market", "SMB"},
			"values":     []any{55, 30, 15},
		}
	}
	return "{categories:[…], series:[{name, values:[…]}]}", map[string]any{
		"categories": []any{"Q1", "Q2", "Q3", "Q4"},
		"series":     []any{map[string]any{"name": "Revenue", "values": []any{34, 40, 44, 48}}},
	}
}

// validateChartData checks a chart_insight chart carries data in the shape the
// renderer reads: chart.data {categories, series[]} (or {categories, values}
// for pie/donut). Findings point at chart.data — the path the author edits —
// and carry the expected shape and an example in fix.params. The flat
// chart.series form is NOT read by the compiler (it only reads chart.data), so
// it no longer counts as data.
func validateChartData(chartPath string, chart map[string]any, s *semDiags) {
	validateChartValueFormat(chartPath, chart, s)
	chartType, _ := chart["type"].(string)
	shape, example := chartDataShape(chartType)
	dataPath := chartPath + ".data"
	fix := &diagnostics.Fix{Kind: "provide_value", Params: map[string]any{
		"path":           dataPath,
		"expected_shape": shape,
		"example":        example,
	}}

	data, ok := chart["data"].(map[string]any)
	if !ok || len(data) == 0 {
		s.degradeFix(dataPath,
			fmt.Sprintf("chart_insight chart has no data; the chart panel is dropped. Provide chart.data as %s", shape), fix,
			"chart-insights-split", degradeToInsightsOnly, degradeChartDataMissing)
		return
	}
	if chartType == "mekko_chart" || chartType == "combo_chart" || chartType == "butterfly_chart" {
		d := svggen.DefaultRegistry().Get(chartType)
		if err := d.Validate(&svggen.RequestEnvelope{Type: chartType, Data: data}); err != nil {
			s.hard(dataPath, diagnostics.CodeSemanticFieldType, err.Error())
		}
		return
	}
	if chartDataHasValues(data, chartType) {
		validateChartSeriesAlignment(dataPath, data, chartType, s)
		return
	}

	// A key that is PRESENT but the wrong JSON type is a different mistake from
	// a missing one, and the generic message contradicted itself on it:
	// "declares no data series (found keys \"categories\", \"series\")" for a
	// series given as a map. Name the key and the shape it has to take, so the
	// fix is to retype one field rather than replace the whole data block
	// (go-slide-creator-xp1x).
	if key, got, wrong := misshapedChartList(data, chartType); wrong {
		s.hard(dataPath+"."+key, diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("chart_insight chart.data.%s is %s; it must be %s", key, got, chartListShape(key)))
		return
	}

	s.degradeFix(dataPath,
		fmt.Sprintf("chart_insight chart.data declares no data series (found keys %s); expected chart.data as %s", joinQuoted(slices.Sorted(maps.Keys(data))), shape), fix,
		"chart-insights-split", degradeToInsightsOnly, degradeChartDataMissing)
}

// misshapedChartList reports the data list that is present but is not a JSON
// array, with a readable description of what it is instead.
func misshapedChartList(data map[string]any, chartType string) (key, got string, wrong bool) {
	keys := []string{"series"}
	if valuesChartTypes[chartType] {
		keys = []string{"values", "series"}
	}
	for _, k := range keys {
		v, present := data[k]
		if !present {
			continue
		}
		if _, isList := v.([]any); isList {
			continue
		}
		return k, describeJSONKind(v), true
	}
	return "", "", false
}

// chartListShape names the shape a chart data list must take.
func chartListShape(key string) string {
	if key == "values" {
		return "an array of numbers, e.g. [10, 20, 30]"
	}
	return "an array of objects, e.g. [{\"name\": \"Revenue\", \"values\": [10, 20, 30]}]"
}

// describeJSONKind names a decoded JSON value's kind for a message.
func describeJSONKind(v any) string {
	switch val := v.(type) {
	case nil:
		return "null"
	case map[string]any:
		if len(val) > 0 {
			return fmt.Sprintf("an object (keys %s)", joinQuoted(slices.Sorted(maps.Keys(val))))
		}
		return "an empty object"
	case string:
		return "a string"
	case bool:
		return "a boolean"
	case float64, int, int64, json.Number:
		return "a number"
	default:
		return fmt.Sprintf("a %T", v)
	}
}

// validateChartSeriesAlignment checks each series against the category count
// and rejects values that are not numbers.
//
// Both were accepted in silence: {categories: [Q1..Q4], series: [{values: [10]}]}
// validated clean and rendered one bar over four ticks, and ["1", "two"]
// rendered an empty plot with a format-error label — each with ok:true and a
// quality score of 100 (go-slide-creator-pcrp). They are errors, not
// advisories: svggen refuses both at render time, so a warning here would put
// validate and generate back in disagreement.
func validateChartSeriesAlignment(dataPath string, data map[string]any, chartType string, s *semDiags) {
	nullGap := strings.TrimSuffix(chartType, "_chart") == "line"
	categories := chartCategories(data)
	validateScopedQuarterPlanAnnotations(dataPath, data, categories, s)
	series, ok := data["series"].([]any)
	if !ok {
		return
	}
	for i, raw := range series {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		valuesPath := fmt.Sprintf("%s.series[%d].values", dataPath, i)
		values, ok := entry["values"].([]any)
		if !ok {
			continue // a missing or non-array values list is the shape check's job
		}
		if idx, desc, bad := firstNonNumericValue(values, nullGap); bad {
			message := fmt.Sprintf("chart series %s value %d is %s; chart values must be unquoted numbers, or the chart renders as an empty plot",
				chartSeriesLabel(entry, i), idx, desc)
			if values[idx] == nil {
				message = fmt.Sprintf("chart series %s value %d is null. Use a measured value or a picture line chart with gaps. Never fill missing periods with zeros. For editable output with a single-period target, chart the actuals natively and state the target and period in the visible slide insight.", chartSeriesLabel(entry, i), idx)
			}
			s.hard(fmt.Sprintf("%s[%d]", valuesPath, idx), diagnostics.CodeChartValueNotNumeric, message)
			continue
		}
		if categories != nil && len(values) != len(categories) {
			s.hard(valuesPath, diagnostics.CodeChartSeriesLengthMismatch,
				fmt.Sprintf("chart has %d categories but series %s has %d value(s); every series needs exactly one value per category, or the extra categories render empty",
					len(categories), chartSeriesLabel(entry, i), len(values)))
			continue
		}
		validateScopedQuarterPlan(valuesPath, entry, categories, values, s)
	}
}

// chartCategories returns the first category list used by the renderer.
func chartCategories(data map[string]any) []any {
	for _, key := range []string{"categories", "labels", "x_labels"} {
		if list, ok := data[key].([]any); ok {
			return list
		}
	}
	return nil
}

// chartSeriesLabel names a series for a message: its own name, else its index.
func chartSeriesLabel(entry map[string]any, idx int) string {
	if n, ok := entry["name"].(string); ok && strings.TrimSpace(n) != "" {
		return strconv.Quote(n)
	}
	return fmt.Sprintf("[%d]", idx)
}

// firstNonNumericValue finds the first element that is not a number, with a
// short description of what it is instead.
func firstNonNumericValue(values []any, nullOK bool) (int, string, bool) {
	for i, v := range values {
		switch val := v.(type) {
		case float64, int, int64, json.Number:
			continue
		case nil:
			if nullOK {
				continue
			}
			return i, "null", true
		case string:
			return i, fmt.Sprintf("the string %s", strconv.Quote(val)), true
		default:
			return i, fmt.Sprintf("a %T", v), true
		}
	}
	return 0, "", false
}

// chartDataHasValues reports whether chart.data carries a non-empty series
// list (or, for pie/donut-style charts, a non-empty values list).
func chartDataHasValues(data map[string]any, chartType string) bool {
	if n, ok := listLen(data, "series"); ok && n > 0 {
		return true
	}
	if valuesChartTypes[chartType] {
		if n, ok := listLen(data, "values"); ok && n > 0 {
			return true
		}
	}
	return false
}

// validateComparison checks that a comparison has at least two columns and that
// the columns are balanced (equal item counts), when the column shape exposes an
// "items" list.
func validateComparison(path string, slide SlideSpec, s *semDiags) {
	cols, ok := slide.Body["columns"].([]any)
	if !ok {
		return
	}
	validateComparisonOverrides(path, slide, s)
	// Columns present but every column blank (no header, no items) compiles to a
	// title-only slide; fail fast on the dropped comparison instead of passing it.
	if slides.UsableComparisonColumnCount(slide.Body) == 0 {
		if hasNonEmpty(slide.Body, "columns") {
			s.hard(path+".columns", diagnostics.CodeSemanticRequired,
				"comparison \"columns\" carry no usable header or items; provide content for at least one column")
		}
		return
	}
	if len(cols) != 2 {
		// 3–5 columns are a visual now, not a degradation (go-slide-creator-3bgf):
		// stylish-panels gives each column its own titled panel and bullet list,
		// card-grid a titled card. Only a count or a shape neither can hold still
		// falls back to bullets, and only that case is worth a warning.
		if pattern := slides.ComparisonPattern(slide.Body); pattern != "" {
			return
		}
		s.degrade(path+".columns",
			fmt.Sprintf("a comparison renders as a visual with 2 columns (comparison-2col), 3–5 (stylish-panels / card-grid) or 6–12 short ones (card-grid, each column's items within 160 characters); found %d that fit none of them, so this slide degrades to a bullet list — shorten or split it, or use kind raw_json2pptx with a table-highlight pattern for a wider matrix", len(cols)),
			"comparison-2col", degradeToBullets, degradeCountOutOfRange)
		return
	}
	counts := make([]int, 0, len(cols))
	for _, c := range cols {
		m, ok := c.(map[string]any)
		if !ok {
			return
		}
		n, ok := comparisonColumnItemCount(m)
		if !ok {
			return
		}
		counts = append(counts, n)
	}
	for _, n := range counts {
		if n != counts[0] {
			// An unbalanced pair still gets a visual (card-grid) rather than
			// bullets, so say what it costs — the side-by-side row alignment —
			// instead of implying the content is lost.
			if slides.ComparisonPattern(slide.Body) == "" {
				s.degrade(path+".columns",
					"comparison columns are unbalanced; give each column the same number of items (otherwise this slide degrades to a bullet list)",
					"comparison-2col", degradeToBullets, degradeColumnsUnbalanced)
				return
			}
			// The pair still draws, as two lists, so this is alignment advice,
			// not a fallback.
			s.advisory(path+".columns", diagnostics.CodeSemanticDensity,
				"comparison columns are unbalanced, so they draw as two separate lists ("+slides.ComparisonPattern(slide.Body)+"), not row-aligned; give each column the same number of items to get the side-by-side comparison-2col visual")
			return
		}
	}
	if counts[0] <= slides.ComparisonMaxRows && slides.ComparisonPattern(slide.Body) != "comparison-2col" && slides.ComparisonPattern(slide.Body) != "" {
		// Equal totals, but a pros / cons split that differs: rows read across,
		// so a pro would face a con.
		s.advisory(path+".columns", diagnostics.CodeSemanticDensity,
			"the columns hold different numbers of pros and cons, so they draw as two separate lists ("+slides.ComparisonPattern(slide.Body)+"), not row-aligned; give both the same number of pros and of cons for comparison-2col")
		return
	}
	// Balanced two-column comparisons still degrade to a bullet list when a column
	// exceeds the comparison-2col row cap. Validation alone passes the raw shape,
	// so flag the over-cap count here (blocking under strict) to keep validate in
	// step with what compile emits.
	if counts[0] > slides.ComparisonMaxRows {
		pattern := slides.ComparisonPattern(slide.Body)
		tail := "otherwise it degrades to a bullet list"
		if pattern != "" {
			tail = "otherwise it renders as " + pattern
		}
		msg := fmt.Sprintf("comparison-2col renders 1–%d rows per column; found %d — split or shorten the comparison (%s)", slides.ComparisonMaxRows, counts[0], tail)
		if pattern != "" {
			// Another pattern takes the overflow, so the slide keeps a visual.
			s.advisory(path+".columns", diagnostics.CodeSemanticDensity, msg)
			return
		}
		s.degrade(path+".columns", msg, "comparison-2col", degradeToBullets, degradeCountOutOfRange)
	}
}

// validateComparisonOverrides checks the comparison-2col switches the kind
// exposes (go-slide-creator-ptazs): connectors, highlight_column and
// highlight_row. A reference that names no column or row is an error (the
// highlight would silently vanish); the row and column highlights together
// are refused by the pattern, so they are an error here; and on a comparison
// that is not the two-column visual the switches have nothing to act on, which
// is said rather than ignored.
func validateComparisonOverrides(path string, slide SlideSpec, s *semDiags) {
	body := slide.Body
	_, hasConnectors := body["connectors"].(bool)
	_, hasColumn := body["highlight_column"]
	_, hasRow := body["highlight_row"]
	_, hasMarkers := body["markers"]
	if hasMarkers && strPayloadField(body, "markers") != "tick-cross" {
		s.hard(path+".markers", diagnostics.CodeSemanticFieldType, "markers must be tick-cross")
	}
	if !hasConnectors && !hasColumn && !hasRow && !hasMarkers {
		return
	}
	pattern := slides.ComparisonPattern(body)
	if pattern != "comparison-2col" {
		outcome := "the slide degrades to a bullet list"
		if pattern != "" {
			outcome = "the slide renders as " + pattern
		}
		for _, field := range []string{"connectors", "highlight_column", "highlight_row", "markers"} {
			if _, set := body[field]; !set {
				continue
			}
			if field == "highlight_column" && pattern == "stylish-panels" {
				validatePanelHighlight(path, body, s)
				continue
			}
			s.advisory(path+"."+field, diagnostics.CodeSemanticPatternNotAvailable,
				fmt.Sprintf("%s applies to the two-column comparison-2col visual (2 balanced columns of up to %d rows); this payload has %d columns, so %s and %s is ignored",
					field, slides.ComparisonMaxRows, slides.UsableComparisonColumnCount(body), outcome, field))
		}
		return
	}
	cols, _ := body["columns"].([]any)
	choices := []string{"left", "right"}
	rows := 0
	for i, c := range cols {
		col, _ := c.(map[string]any)
		if h := strings.TrimSpace(firstNonEmptyString(col, "header", "title", "label", "name")); h != "" {
			choices = append(choices, h)
		}
		if i == 0 {
			rows, _ = comparisonColumnItemCount(col)
		}
	}
	columnOK := true
	side, ok := slides.ComparisonHighlightColumn(body)
	if hasColumn && !ok {
		columnOK = false
		s.hard(path+".highlight_column", diagnostics.CodeSemanticReferenceUnresolved,
			fmt.Sprintf("highlight_column %v names no column; use \"left\", \"right\" or a column header (%s)", body["highlight_column"], joinQuoted(choices)))
	} else if hasColumn && side == "" {
		// Present but not a string (the shape finding says so).
		columnOK = false
	}
	validateMarkerPolarity(path, side, body, s)
	if !hasRow {
		return
	}
	if _, ok := slides.ComparisonHighlightRow(body); !ok {
		s.hard(path+".highlight_row", diagnostics.CodeSemanticReferenceUnresolved,
			fmt.Sprintf("highlight_row %v names no row; use a 0-based index below %d or the text of a cell in the row", body["highlight_row"], rows))
		return
	}
	if hasColumn && columnOK {
		s.hard(path+".highlight_row", diagnostics.CodeSemanticFieldType,
			"highlight_row and highlight_column together: comparison-2col tints a row or a column, not both — keep the one the comparison turns on")
	}
}

func validateMarkerPolarity(path, side string, body map[string]any, s *semDiags) {
	if side == "right" && strPayloadField(body, "markers") == "tick-cross" {
		markerPath := path + ".markers"
		n := len(s.out)
		s.advisory(markerPath, diagnostics.CodeSemanticComparisonMarkerPolarity,
			"tick-cross marks the left column with ticks and the highlighted right column with crosses. Remove markers to keep the right-column emphasis.")
		if len(s.out) > n {
			s.out[n].Details = map[string]any{
				"patch": []map[string]any{{"op": "remove", "path": jsonPointer(markerPath)}},
			}
		}
	}
}

// validatePanelHighlight checks highlight_column on a 3–5 column comparison:
// the column to emphasise must be named by its header.
func validatePanelHighlight(path string, body map[string]any, s *semDiags) {
	if _, ok := slides.ComparisonPanelHighlight(body); ok {
		return
	}
	choices := slides.ComparisonColumnHeaders(body)
	s.hard(path+".highlight_column", diagnostics.CodeSemanticReferenceUnresolved,
		fmt.Sprintf("highlight_column %v names no column; use a column header (%s)", body["highlight_column"], joinQuoted(choices)))
}

// firstNonEmptyString returns the first of keys that carries a non-empty
// string in m.
func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// scanWeakBody scans a slide payload for placeholder/filler content.
func scanWeakBody(path string, body map[string]any, s *semDiags) {
	for _, k := range slices.Sorted(maps.Keys(body)) {
		scanWeak(path+"."+k, body[k], s)
	}
}

// scanWeak walks an arbitrary payload value, emitting a SEMANTIC_WEAK_CONTENT
// advisory for any string that looks like placeholder text. Maps are visited in
// sorted key order so diagnostics are deterministic.
func scanWeak(path string, v any, s *semDiags) {
	switch t := v.(type) {
	case string:
		if types.IsPlaceholderImage(t) { // a picture stand-in, flagged PLACEHOLDER_IMAGE, not copy
			return
		}
		if m, ok := placeholder.Detect(t); ok {
			s.productPlaceholder(path, m)
			return
		}
		if marker := weakMarker(t); marker != "" {
			s.advisory(path, diagnostics.CodeSemanticWeakContent,
				fmt.Sprintf("content looks like a placeholder (%q); replace it with real text", marker))
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			scanWeak(path+"."+k, t[k], s)
		}
	case []any:
		for i, e := range t {
			scanWeak(fmt.Sprintf("%s[%d]", path, i), e, s)
		}
	}
}

// PlaceholderDetail is the Details key a SEMANTIC_WEAK_CONTENT finding carries
// when the text is placeholder copy the product itself emitted (a plan draft's
// __FILL__, a recommend_visual recipe's "Replace with the action title …"). Its
// value is the registered marker's name. The DeckSpec surfaces report such a
// finding as a blocking error: scaffolding is never a finished deck.
const PlaceholderDetail = "placeholder"

// productPlaceholder reports placeholder copy from the registry in
// internal/policy/placeholder. It is not an authoring-style advisory, so
// strictness "off" does not silence it.
func (s *semDiags) productPlaceholder(path string, m placeholder.Marker) {
	sev := diagnostics.SeverityWarning
	if s.strict == StrictnessStrict {
		sev = diagnostics.SeverityError
	}
	s.out = append(s.out, diagnostics.Diagnostic{
		Code:     diagnostics.CodeSemanticWeakContent,
		Path:     path,
		Severity: sev,
		Message:  fmt.Sprintf("this is placeholder copy from %q, not content; replace it with real text", m.Source),
		Details:  map[string]any{PlaceholderDetail: m.Name},
	})
}

// weakMarker returns the first placeholder marker found in v, or "" if none.
func weakMarker(v string) string {
	l := strings.ToLower(v)
	for _, m := range weakSubstringMarkers {
		if strings.Contains(l, m) {
			return m
		}
	}
	if m := weakTokenRE.FindString(l); m != "" {
		return m
	}
	return ""
}

// fieldOrAliasPresent reports whether the canonical field or any of its aliases
// carries non-empty content. It backs required-one-of enforcement: the compiler
// reads aliases interchangeably, so any one of them satisfies the requirement.
func fieldOrAliasPresent(body map[string]any, field string, aliases []string) bool {
	if hasNonEmpty(body, field) {
		return true
	}
	for _, a := range aliases {
		if hasNonEmpty(body, a) {
			return true
		}
	}
	return false
}

// requiredFieldPhrase renders the field name for a missing-required message,
// listing accepted aliases so the agent learns both keys (e.g. `kpis` (or
// `metrics`)).
func requiredFieldPhrase(field string, aliases []string) string {
	if len(aliases) == 0 {
		return fmt.Sprintf("%q", field)
	}
	quoted := make([]string, len(aliases))
	for i, a := range aliases {
		quoted[i] = fmt.Sprintf("%q", a)
	}
	return fmt.Sprintf("%q (or %s)", field, strings.Join(quoted, ", "))
}

// hasNonEmpty reports whether body has a present, non-empty value for field. A
// string is empty when blank after trimming; a list/map is empty when it has no
// entries; nil is always empty.
func hasNonEmpty(body map[string]any, field string) bool {
	v, ok := body[field]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) != ""
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

// listLen returns the length of a list-valued field and whether it is a list.
func listLen(body map[string]any, field string) (int, bool) {
	if l, ok := body[field].([]any); ok {
		return len(l), true
	}
	return 0, false
}

// comparisonColumnItemCount reports the rendered row count for one comparison
// column, mirroring the slides compiler: an explicit "items" list is counted
// verbatim, otherwise "pros"/"cons" each collapse to a single rendered line.
// ok is false only when the column exposes none of these shapes.
func comparisonColumnItemCount(m map[string]any) (int, bool) {
	if n, ok := listLen(m, "items"); ok {
		return n, true
	}
	count, found := 0, false
	if n, ok := listLen(m, "pros"); ok {
		found = true
		count += n
	}
	if n, ok := listLen(m, "cons"); ok {
		found = true
		count += n
	}
	return count, found
}

// ToDiagnostics adapts the parser's path-scoped semantic.Diagnostics into the
// transport-neutral diagnostics.Diagnostic shape so parse findings can be
// wrapped by diagnostics.BuildEnvelope alongside validation findings. Parser
// codes map onto the SEMANTIC_* taxonomy; decode failures map onto INVALID_JSON.
func (ds Diagnostics) ToDiagnostics() []diagnostics.Diagnostic {
	if len(ds) == 0 {
		return nil
	}
	out := make([]diagnostics.Diagnostic, len(ds))
	for i, d := range ds {
		out[i] = diagnostics.Diagnostic{
			Code:     mapParseCode(d.Code),
			Message:  d.Message,
			Path:     d.Path,
			Severity: diagnostics.Severity(string(d.Severity)),
		}
		if d.Code == CodeUnknownField {
			attachParsedSuggestion(&out[i])
		}
	}
	return out
}

// didYouMeanRE reads the suggestion out of a parser message.
var didYouMeanRE = regexp.MustCompile(`did you mean "([^"]+)"\?$`)

// attachParsedSuggestion lifts a parser finding's "did you mean" onto the
// machine-readable fix every other unknown-field finding carries, so an agent
// reads did_you_mean in one place whichever pass found the key
// (go-slide-creator-t0c1m). A migration hint that is not a respelling (a
// top-level "footer" belongs under meta.chrome) is a pointer, not a rename.
func attachParsedSuggestion(d *diagnostics.Diagnostic) {
	m := didYouMeanRE.FindStringSubmatch(d.Message)
	if m == nil {
		return
	}
	key := d.Path
	if i := strings.LastIndexByte(key, '.'); i >= 0 {
		key = key[i+1:]
	}
	kind := "move_field"
	if textdist.Distance(strings.ToLower(key), m[1]) <= 2 {
		kind = "rename_field"
	}
	d.Fix = &diagnostics.Fix{Kind: kind, Params: map[string]any{"from": key, "to": m[1], "did_you_mean": m[1]}}
}

// mapParseCode maps a parser diagnostic code onto the shared diagnostics
// taxonomy.
func mapParseCode(code string) string {
	switch code {
	case CodeUnknownKind, CodeInvalidKindType:
		return diagnostics.CodeSemanticUnknownKind
	case CodeUnknownField:
		return diagnostics.CodeSemanticUnknownField
	case CodeMissingKind:
		return diagnostics.CodeSemanticRequired
	case CodeUnknownArchetype:
		return diagnostics.CodeSemanticUnknownArchetype
	case CodeParseError, CodeInvalidRoot, CodeInvalidMeta, CodeInvalidSlides, CodeInvalidSlide:
		return diagnostics.CodeInvalidJSON
	default:
		return diagnostics.CodeInvalidParameter
	}
}

// execSummaryPointCount counts the executive-summary points in whichever field
// carries them, so the density rule reads the same list the compiler does.
func execSummaryPointCount(body map[string]any) (int, bool) {
	if n, ok := listLen(body, "points"); ok {
		return n, true
	}
	return listLen(body, "takeaways")
}

// execSummaryPointsPath names the field the points came from, so the finding
// addresses what the author actually wrote.
func execSummaryPointsPath(body map[string]any) string {
	if _, ok := listLen(body, "points"); ok {
		return "points"
	}
	return "takeaways"
}

// validateOptionMatrix checks an option matrix against table-highlight's bounds
// (go-slide-creator-6o1r). A matrix outside them still renders — as a scored
// bullet list — so the rules are advisory, but they name the visual the author
// loses rather than only the number that is wrong.
func validateOptionMatrix(path string, slide SlideSpec, s *semDiags) {
	criteria, options := slides.UsableOptionMatrixCounts(slide.Body)
	criteriaField, optionsField := optionMatrixFieldNames(slide.Body)

	if !s.requireUsableContent(path, slide.Kind, "criteria", slide.Body, criteria) {
		return
	}
	if !s.requireUsableContent(path, slide.Kind, "options", slide.Body, options) {
		return
	}
	to, becomes := degradeToBullets, "degrades to a scored bullet list"
	if slides.OptionMatrixFallsBackToTable(slide.Body) {
		to, becomes = degradeToTable, "renders as a native table with the recommended row marked"
	}
	if criteria < 2 || criteria > 6 {
		s.degrade(path+"."+criteriaField,
			fmt.Sprintf("table-highlight scores 2–6 criteria; found %d — group them or split the matrix across two slides (otherwise this slide %s)", criteria, becomes),
			"table-highlight", to, degradeCountOutOfRange)
	}
	if options < 2 || options > 6 {
		s.degrade(path+"."+optionsField,
			fmt.Sprintf("table-highlight scores 2–6 options; found %d — shortlist them or split the matrix across two slides (otherwise this slide %s)", options, becomes),
			"table-highlight", to, degradeCountOutOfRange)
	}

	validateOptionScoreCounts(path, slide, optionsField, criteria, s)

	for _, field := range slides.OptionMatrixUnresolvedReferences(slide.Body) {
		s.advisory(path+"."+field, diagnostics.CodeSemanticReferenceUnresolved,
			fmt.Sprintf("%s matches no %s name and is not an in-range 0-based index, so the matrix renders without that highlight",
				field, map[bool]string{true: "option", false: "criterion"}[strings.HasPrefix(field, "recommended") || field == "highlight_row"]))
	}

	if rec, leader, found := slides.OptionMatrixOutscored(slide.Body); found {
		s.advisory(path+"."+slides.OptionMatrixRecommendedField(slide.Body), diagnostics.CodeSemanticRecommendationOutscored,
			fmt.Sprintf("recommended option %q scores below %q on this matrix's own scale; check the scores, set decisive_criterion to the column it wins on, or recommend the higher-scoring option",
				rec, leader))
	}

	for _, field := range []string{"highlight_label", "corner_label"} {
		if label := strPayloadField(slide.Body, field); label != "" && !slides.OptionMatrixLabelFits(label) {
			s.advisory(path+"."+field, diagnostics.CodeSemanticDensity,
				fmt.Sprintf("%s is %d characters; table-highlight renders at most 24, so this badge is dropped (the row it marks is still highlighted)", field, len(label)))
		}
	}

	if criteria >= 2 && criteria <= 6 && options >= 2 && options <= 6 {
		validateOptionMatrixBudgets(path, slide, optionsField, criteria, to, becomes, s)
	}
}

// validateOptionScoreCounts holds each option to one score per criterion: the
// matrix's own contract, since a row with fewer scores has columns the author
// never filled and the pattern refuses it.
func validateOptionScoreCounts(path string, slide SlideSpec, optionsField string, criteria int, s *semDiags) {
	rows, _ := slide.Body[optionsField].([]any)
	for i, raw := range rows {
		o, isMap := raw.(map[string]any)
		if !isMap {
			continue
		}
		scores, ok := optionScoreCount(o)
		if !ok {
			continue
		}
		if scores != criteria {
			s.degrade(fmt.Sprintf("%s.%s[%d].scores", path, optionsField, i),
				fmt.Sprintf("option %d has %d scores for %d criteria; give every option exactly one score per criterion (otherwise this slide degrades to a scored bullet list)", i+1, scores, criteria),
				"table-highlight", degradeToBullets, degradeScoresIncomplete)
		}
	}
}

// validateOptionMatrixBudgets covers a matrix inside every bound that can
// still fail on a score the scale does not read (a harvey column given "yes",
// a RAG column given 7). The compiler asks the pattern; so does this, so
// validate and compile agree.
func validateOptionMatrixBudgets(path string, slide SlideSpec, optionsField string, criteria int, to, becomes string, s *semDiags) {
	if i, field, actual, limit, exceeded := slides.OptionMatrixDetailBudgetIssue(slide.Body); exceeded {
		s.degradeFix(fmt.Sprintf("%s.%s[%d].%s", path, optionsField, i, field),
			fmt.Sprintf("option %d %s is %d characters, above the %d-character budget for this matrix; shorten the descriptor or split the matrix (otherwise it %s)", i+1, field, actual, limit, becomes),
			&diagnostics.Fix{Kind: "restore_visual", Params: map[string]any{"actual_chars": actual, "max_chars": limit}},
			"table-highlight", to, degradeBudgetExceeded)
		return
	}
	// Every score that keeps the matrix from its visual is named at its own
	// cell, with the length measured and the length that fits
	// (go-slide-creator-et3e3).
	issues := slides.OptionMatrixScoreIssues(slide.Body)
	for _, it := range issues {
		cell := fmt.Sprintf("%s.%s[%d].scores[%d]", path, optionsField, it.Option, it.Score)
		if it.Limit > 0 {
			s.degradeFix(cell,
				fmt.Sprintf("option %q, criterion %q: the text score is %d characters; the matrix's cells hold at most %d on two lines with %d criteria — shorten it (otherwise the slide %s)", it.OptionName, it.Criterion, it.Length, it.Limit, criteria, becomes),
				&diagnostics.Fix{Kind: "restore_visual", Params: map[string]any{"actual_chars": it.Length, "max_chars": it.Limit}},
				"table-highlight", to, degradeBudgetExceeded)
			continue
		}
		s.degradeFix(cell,
			fmt.Sprintf("option %q, criterion %q: %q is not readable on this matrix's scale (harvey: 0–4 or none/quarter/half/three-quarter/full; rag: red/amber/green; text: non-empty; \"-\" for n/a). Set scale: \"text\" once on the matrix to keep free-text scores — the slide %s", it.OptionName, it.Criterion, it.Text, becomes),
			&diagnostics.Fix{Kind: "restore_visual", Params: map[string]any{"scale": "text"}},
			"table-highlight", to, degradeScoreUnreadable)
	}
	if len(issues) == 0 && !slides.OptionMatrixPatternFeasible(slide.Body) {
		s.degrade(path+"."+optionsField,
			"the matrix is outside table-highlight's text budgets — the slide "+becomes,
			"table-highlight", to, degradeBudgetExceeded)
	}
}

// optionMatrixFieldNames reports which payload keys the matrix was authored
// with, so findings address what the author wrote rather than the canonical name.
func optionMatrixFieldNames(body map[string]any) (criteria, options string) {
	criteria, options = "criteria", "options"
	if !hasNonEmpty(body, "criteria") && hasNonEmpty(body, "columns") {
		criteria = "columns"
	}
	if !hasNonEmpty(body, "options") && hasNonEmpty(body, "rows") {
		options = "rows"
	}
	return criteria, options
}

// optionScoreCount returns the number of scores on an option row.
func optionScoreCount(option map[string]any) (int, bool) {
	for _, field := range []string{"scores", "values"} {
		if raw, ok := option[field].([]any); ok {
			return len(raw), true
		}
	}
	return 0, false
}

// strPayloadField reads a trimmed string payload field.
func strPayloadField(body map[string]any, key string) string {
	v, _ := body[key].(string)
	return strings.TrimSpace(v)
}

// validateTable checks a native table against the renderer's density rules
// (go-slide-creator-e4h1). A table past them still renders — the fit report
// reports density_exceeded on the compiled deck — but saying it at authoring
// time is cheaper than a render round trip, and a table with no header row does
// not render as a table at all.
func validateTable(path string, slide SlideSpec, s *semDiags) {
	columns, rows := slides.UsableTableCounts(slide.Body)
	validateTableColumnWidths(path, slide.Body, columns, s)
	headersField := "headers"
	if !hasNonEmpty(slide.Body, "headers") && hasNonEmpty(slide.Body, "columns") {
		headersField = "columns"
	}
	validateTableCells(path, slide.Body, s)

	if !s.requireUsableContent(path, slide.Kind, "headers", slide.Body, columns) {
		return
	}
	if !s.requireUsableContent(path, slide.Kind, "rows", slide.Body, rows) {
		return
	}
	if columns > slides.TableWideColumns {
		s.advisory(path+"."+headersField, diagnostics.CodeSemanticDensity,
			fmt.Sprintf("table has %d columns; the renderer lays out at most %d before the text is unreadable — drop a column or split the table across two slides", columns, slides.TableWideColumns))
	}
	// The density rule counts the header row too, so a table of N data rows
	// occupies N+1 of the budget.
	if logical := rows + 1; logical > slides.TableMaxRows {
		s.advisory(path+".rows", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("table has %d rows including the header; the renderer lays out about %d per slide (a few more where the template frame is tall) and continues the rest on following slides (title + \"(cont.)\", header repeated); to choose where the break falls and balance the pages, split it across two slides yourself", logical, slides.TableMaxRows))
	}

	if slides.TableTotalsRowUnmatched(slide.Body) {
		s.advisory(path+".totals_row", diagnostics.CodeSemanticReferenceUnresolved,
			"totals_row is set but no row's first cell reads Total, Subtotal or Sum, so no row is styled; add that row or use highlight_rows")
	}
	for _, ref := range slides.TableUnresolvedHighlightRows(slide.Body) {
		s.advisory(path+".highlight_rows", diagnostics.CodeSemanticReferenceUnresolved,
			fmt.Sprintf("highlight_rows entry %q matches no row's cell text and is not an in-range 0-based row index, so that row is not highlighted", ref))
	}

	// A row shorter than the header row leaves blank cells; a longer one has
	// values with no column to land in. Both are worth saying before the render.
	rawRows, _ := slide.Body["rows"].([]any)
	for i, raw := range rawRows {
		list, isList := raw.([]any)
		if !isList {
			continue
		}
		if len(list) != columns {
			s.advisory(fmt.Sprintf("%s.rows[%d]", path, i), diagnostics.CodeSemanticDensity,
				fmt.Sprintf("row %d has %d cells for %d columns; give every row one cell per header (short rows render blank cells)", i+1, len(list), columns))
		}
	}
}

// validateTableCells reports what a cell object carries that the compiler
// drops: a key outside slides.TableCellKeys (SEMANTIC_UNKNOWN_FIELD at its
// path) and an emphasis outside good / bad / neutral (go-slide-creator-lz9rz).
func validateTableCells(path string, body map[string]any, s *semDiags) {
	headers := slides.TableHeaderLabels(body)
	rows, _ := body["rows"].([]any)
	for i, row := range rows {
		validateTableRowCells(path, i, row, headers, s)
	}
}

// validateTableRowCells checks the cells of row i, a list of cells or an
// object keyed by column.
func validateTableRowCells(path string, i int, row any, headers []string, s *semDiags) {
	switch r := row.(type) {
	case []any:
		for j, cell := range r {
			checkTableCell(fmt.Sprintf("%s.rows[%d][%d]", path, i, j), cell, s)
		}
	case map[string]any:
		if tableRowLosesAllValues(r, headers) {
			s.hard(fmt.Sprintf("%s.rows[%d]", path, i), diagnostics.CodeInvalidParameter,
				fmt.Sprintf("Table row %d has no keys matching the headers (%s), so its values would render as blank cells. Keep the values in an array in header order or key them by their exact header labels.", i+1, joinQuoted(headers)))
			return
		}
		for _, k := range slices.Sorted(maps.Keys(r)) {
			if k != "cells" && k != "values" {
				checkTableCell(fmt.Sprintf("%s.rows[%d].%s", path, i, k), r[k], s)
			}
		}
		for _, k := range []string{"cells", "values"} {
			if list, ok := r[k].([]any); ok {
				for j, cell := range list {
					checkTableCell(fmt.Sprintf("%s.rows[%d].%s[%d]", path, i, k, j), cell, s)
				}
			}
		}
	}
}

// tableRowLosesAllValues reports a populated object row that will bind none of
// its values. List wrappers take precedence over keys named after headers.
func tableRowLosesAllValues(row map[string]any, headers []string) bool {
	if len(row) == 0 || len(headers) == 0 {
		return false
	}
	if _, ok := row["cells"].([]any); ok {
		return false
	}
	if _, ok := row["values"].([]any); ok {
		return false
	}
	for _, header := range headers {
		if _, present := row[header]; present {
			return false
		}
	}
	return true
}

// checkTableCell reports the unknown keys and the unreadable emphasis of one
// cell object.
func checkTableCell(cellPath string, cell any, s *semDiags) {
	m, ok := cell.(map[string]any)
	if !ok {
		return
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(slides.TableCellKeys, k) {
			s.unknownField(cellPath+"."+k, k, slides.TableCellKeys, "table cell")
		}
	}
	if e, ok := m["emphasis"].(string); ok && !slices.Contains(slides.TableEmphases, strings.ToLower(e)) {
		s.advisory(cellPath+".emphasis", diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("cell emphasis %q is not one of %s and is ignored", e, joinQuoted(slides.TableEmphases)))
	}
}

// validateExecutiveSummary applies the exec-summary count and budget rules. The
// count rule and the visual are the same rule: 3–5 points render as the
// exec-summary pattern (numbered conclusions with supporting lines), anything
// else degrades to a bullet list. Say which one the author is getting rather
// than only that the count is off (go-slide-creator-ku6t).
func validateExecutiveSummary(path string, slide SlideSpec, s *semDiags) {
	conclusion := slide.String("bottom_line")
	if conclusion == "" {
		conclusion = slide.String("recommendation")
	}
	validateDuplicateConclusion(path, conclusion, slide.String("takeaway"), "the bottom line", slides.ExecSummaryPatternFeasible(slide.Body), s)
	n, ok := execSummaryPointCount(slide.Body)
	if !ok {
		return
	}
	pointsPath := path + "." + execSummaryPointsPath(slide.Body)
	// Everything that keeps the summary from its visual is reported at once: the
	// point count and every lead or support over budget, each at its own field
	// with the length measured and the length that fits, rather than one sentence
	// naming three limits and no field (go-slide-creator-ipahe).
	countOff := n < 3 || n > 5
	if countOff {
		s.degradeCount(pointsPath,
			fmt.Sprintf("executive summary has %d points; exec-summary renders 3–5 as numbered conclusions (otherwise it degrades to a bullet list)", n),
			"exec-summary", degradeToBullets, 3, 5)
	}
	if !countOff && slides.ExecSummaryPatternFeasible(slide.Body) {
		return
	}
	items, _ := slides.ExecSummaryBudgetItems(slide.Body)
	if len(items) > 0 {
		s.degradeItems(path, items, "otherwise the slide degrades to a bullet list", "exec-summary", degradeToBullets)
		return
	}
	if !countOff {
		s.degrade(pointsPath,
			"executive summary exceeds an exec-summary text budget (lead ≤90, support ≤200, bottom line ≤160 characters); shorten it or the slide degrades to a bullet list",
			"exec-summary", degradeToBullets, degradeBudgetExceeded)
	}
}

// validateKPISnapshot applies the kpi-Nup count range and the compact cards'
// text budgets. Both decide the same thing — whether the slide renders as KPI
// cards or degrades to a bullet list — so both are reported here, and the
// budget rule asks the compiler rather than re-deriving the limits
// (go-slide-creator-5ok4).
func validateKPISnapshot(path string, slide SlideSpec, s *semDiags) {
	// Count KPIs the compiler can actually render, not raw list entries: a list
	// of blank/labelless cells passes the required-field gate but compiles to a
	// title-only slide. Below 1 usable cell is a blocking error; otherwise the
	// 2–6 density range is advisory.
	n := slides.UsableKPICount(slide.Body)
	if !s.requireUsableContent(path, slide.Kind, "kpis", slide.Body, n) {
		return
	}
	if n < 2 || n > 6 {
		s.degradeCount(path+".kpis",
			fmt.Sprintf("kpi snapshot has %d usable KPIs; 2–6 render as KPI cards (otherwise it degrades to a bullet list)", n),
			kpiVisual(n), degradeToBullets, 2, 6)
		return
	}
	// A metric can be valid semantically and still too long for the compact
	// cards, and the compiler silently swaps the whole slide for bullets. Say
	// which value broke which budget here, where the author can shorten it.
	if reason := slides.KPIDegradeReason(slide.Body); reason != "" {
		s.degrade(path+".kpis",
			fmt.Sprintf("kpi snapshot degrades to a bullet list — %s; shorten the value or drop a metric to keep the KPI cards", reason),
			kpiVisual(n), degradeToBullets, degradeBudgetExceeded)
	}
}

// validateCompositionOverride reports a pattern / layout override the kind has
// no candidate for, naming the ones it does have.
func validateCompositionOverride(path string, slide SlideSpec, s *semDiags) {
	if slide.Kind == KindLayoutPage {
		return // its layout is the page itself, checked against the template at render
	}
	// pattern / layout are pattern NAMES. An object (e.g. a raw-style
	// {overrides:{type_scale:...}}) is silently ignored by the planner, so say so.
	for _, key := range []string{"pattern", "layout"} {
		if v, present := slide.Body[key]; present && v != nil {
			if _, isString := v.(string); !isString {
				s.advisory(path+"."+key, diagnostics.CodeSemanticFieldType,
					fmt.Sprintf("%q must be a string naming one of this kind's alternatives but is %s; the value is ignored (per-slide pattern overrides such as type_scale are not supported — use meta.type_scale)",
						key, jsonTypeName(v)))
			}
		}
	}
	requestedPattern := slide.String("pattern")
	requestedLayout := slide.String("layout")
	if requestedPattern == "" && requestedLayout == "" {
		return
	}

	alternatives := SlideAlternatives(slide.Kind, slide.Body)
	var patterns, layouts []string
	for _, c := range alternatives {
		// Several candidates share a layout (blank-title) or a pattern: name
		// each once (go-slide-creator-0asdh).
		if c.Pattern != "" && !slices.Contains(patterns, c.Pattern) {
			patterns = append(patterns, c.Pattern)
		}
		if c.Layout != "" && !slices.Contains(layouts, c.Layout) {
			layouts = append(layouts, c.Layout)
		}
	}

	if requestedPattern != "" && !slices.Contains(patterns, requestedPattern) {
		s.advisoryFix(path+".pattern", diagnostics.CodeSemanticPatternNotAvailable,
			fmt.Sprintf("%q is not one of the patterns a %q slide compiles to, so the override is ignored and the compiler keeps its own choice; available: %s",
				requestedPattern, slide.Kind, joinOrNone(patterns)),
			&diagnostics.Fix{
				Kind:   "use_one_of",
				Params: map[string]any{"path": path + ".pattern", "allowed": patterns},
			})
	}
	if requestedLayout != "" && !slices.Contains(layouts, requestedLayout) {
		s.advisoryFix(path+".layout", diagnostics.CodeSemanticPatternNotAvailable,
			fmt.Sprintf("%q is not one of the layouts a %q slide compiles to, so the compiler keeps its own choice unless the template binds a layout of that name to the kind (layout_hints kind, or derived from its placeholders) or the name is one of its title-only layouts (list_slide_kinds template shows both); available: %s",
				requestedLayout, slide.Kind, joinOrNone(layouts)),
			&diagnostics.Fix{
				Kind:   "use_one_of",
				Params: map[string]any{"path": path + ".layout", "allowed": layouts},
			})
	}
	validateDeclinedOverride(path, slide, alternatives, s)
}

// validateDeclinedOverride reports a listed composition this payload cannot
// take. The compiler keeps its own choice for it, so without this the override
// would be a silent no-op, like an unlisted one
// (go-slide-creator-vj549).
func validateDeclinedOverride(path string, slide SlideSpec, alternatives []CompositionCandidate, s *semDiags) {
	planned := normalizeSlide(0, slide)
	if !planned.overrideDeclined {
		return
	}
	field, requested := "pattern", slide.String("pattern")
	if requested == "" || !candidateHasPattern(alternatives, requested) {
		field, requested = "layout", slide.String("layout")
	}
	want, _ := requestedComposition(slide, alternatives, planned.Visual.Pattern)
	got := compositionLabel(slides.Composition{Pattern: planned.Visual.Pattern, Layout: planned.Visual.Layout})
	// One sentence: what was asked for, why it cannot apply, what renders
	// instead (go-slide-creator-kc3h1). outcome is dropped when the reason
	// already names the composition the slide takes.
	reason := "it does not compile with the override"
	outcome := " and the slide compiles to " + got
	if forced, ok := trialComposition(planned, want); ok {
		reason = "its content compiles to " + compositionLabel(forced) + " even with the override"
		if compositionLabel(forced) == got {
			outcome = ""
		}
	}
	if slide.Kind == KindProcess && want.Pattern != "" {
		if p := slides.ProcessCompositionProblem(slide.Body, want.Pattern); p != "" {
			reason, outcome = p, " and the slide compiles to "+got
		}
	}
	// allowed holds the values of the overridden field that this payload does
	// compile to; fits names every such composition for the message.
	var fits, allowed []string
	for _, c := range alternatives {
		want := slides.Composition{Pattern: c.Pattern, Layout: c.Layout}
		if !compilesTo(planned, want) {
			continue
		}
		fits = append(fits, compositionLabel(want))
		switch {
		case field == "pattern" && c.Pattern != "":
			allowed = append(allowed, c.Pattern)
		case field == "layout" && c.Pattern == "" && !slices.Contains(allowed, c.Layout):
			allowed = append(allowed, c.Layout)
		}
	}
	// A pattern another kind compiles to is reached by that kind
	// (go-slide-creator-kq5rs).
	if owner := patternReach[requested]; field == "pattern" && owner != "" && owner != slide.Kind {
		outcome += "; kind " + string(owner) + " draws it"
	}
	s.advisoryFix(path+"."+field, diagnostics.CodeSemanticPatternNotAvailable,
		fmt.Sprintf("%s %q does not fit this %q payload: %s, so the override is ignored%s; this payload takes: %s",
			field, requested, slide.Kind, reason, outcome, joinOrNone(fits)),
		&diagnostics.Fix{
			Kind:   "use_one_of",
			Params: map[string]any{"path": path + "." + field, "allowed": allowed},
		})
}

// candidateHasPattern reports whether any candidate names the pattern.
func candidateHasPattern(alternatives []CompositionCandidate, pattern string) bool {
	for _, c := range alternatives {
		if c.Pattern == pattern {
			return true
		}
	}
	return false
}

// compositionLabel spells a composition the way an override names it.
func compositionLabel(c slides.Composition) string {
	if c.Pattern != "" {
		return "pattern " + c.Pattern
	}
	return "layout " + c.Layout
}

// joinOrNone renders a candidate list for a message, naming the empty case
// rather than trailing off after "available:".
func joinOrNone(list []string) string {
	if len(list) == 0 {
		return "none — this kind has no alternative composition"
	}
	return strings.Join(list, ", ")
}

// validateChartInsight applies the chart-data and insight-count rules.
func validateChartInsight(path string, slide SlideSpec, s *semDiags) {
	// A chart without usable data compiles to an insights-only slide (the chart
	// panel is dropped), so flag it at the path the author must edit —
	// chart.data — with the expected shape for the chart type.
	if chart, ok := slide.Body["chart"].(map[string]any); ok {
		validateChartData(path+".chart", chart, s)
	}
	// chart-insights-split renders 1–6 insights alongside the chart; beyond the
	// cap the compiler degrades to a native two-column slide (chart beside the
	// full insight list). Flag the over-cap count here (blocking under strict)
	// to keep validate in step with compile.
	if n := slides.ChartInsightInsightCount(slide.Body); n > slides.ChartInsightMaxInsights {
		s.degrade(path+".insights",
			fmt.Sprintf("chart-insights-split renders 1–%d insights alongside the chart; found %d — split or shorten the insights (otherwise it degrades to a native two-column slide: chart beside the full insight list)", slides.ChartInsightMaxInsights, n),
			"chart-insights-split", degradeToTwoColumn, degradeCountOutOfRange)
	}
}

// validateBigStatement reports a statement the large type cannot hold: it
// degrades to text rather than shrinking (go-slide-creator-e7e9k).
func validateBigStatement(path string, slide SlideSpec, s *semDiags) {
	if over := slides.BigStatementOverBudget(slide.Body); over != "" {
		s.degrade(path+".statement",
			fmt.Sprintf("big statement %s (otherwise it degrades to a content slide)", over),
			"big-statement", degradeToContent, degradeBudgetExceeded)
	}
}

// validatePanelBars reports a panel set the grid cannot draw: it degrades to
// one bullet per panel that keeps every value (go-slide-creator-566v3).
func validatePanelBars(path string, slide SlideSpec, s *semDiags) {
	field, why := slides.PanelBarsProblem(slide.Body)
	if field == "" {
		return
	}
	msg := fmt.Sprintf("panel_bars %s (otherwise it degrades to a content slide)", why)
	if field == "categories" || field == "panels" {
		min, max := slides.PanelBarsMinCategories, slides.PanelBarsMaxCategories
		if field == "panels" {
			min, max = slides.PanelBarsMinPanels, slides.PanelBarsMaxPanels
		}
		if _, listed := slide.Body[field].([]any); listed {
			s.degradeCount(path+"."+field, msg, "panel-bars", degradeToContent, min, max)
			return
		}
	}
	s.degrade(path+"."+field, msg, "panel-bars", degradeToContent, degradeBudgetExceeded)
}

// validatePhotoGrid reports items the grid cannot draw and pictures still
// missing (go-slide-creator-e7e9k).
func validatePhotoGrid(path string, slide SlideSpec, s *semDiags) {
	if field, why := slides.PhotoGridOverBudget(slide.Body); field != "" {
		msg := fmt.Sprintf("photo grid %s (otherwise it degrades to a content slide)", why)
		if field == "items" {
			s.degradeCount(path+"."+field, msg, "photo-grid", degradeToContent, slides.PhotoGridMin, slides.PhotoGridMax)
		} else {
			s.degrade(path+"."+field, msg, "photo-grid", degradeToContent, degradeBudgetExceeded)
		}
	}
	sev := diagnostics.SeverityWarning
	if s.strict == StrictnessStrict {
		sev = diagnostics.SeverityError
	}
	for _, i := range slides.PhotoGridMissingImages(slide.Body) {
		s.out = append(s.out, diagnostics.Diagnostic{
			Code: diagnostics.CodeSemanticImageMissing, Path: fmt.Sprintf("%s.items[%d].image", path, i), Severity: sev,
			Message: "photo grid item is missing its picture; the draft shows a pale block. Set image to a path or URL before delivery",
		})
	}
}
