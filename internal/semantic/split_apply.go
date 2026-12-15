package semantic

import (
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Split applied by default (go-slide-creator-gh5tj).
//
// A weak author never takes the SEMANTIC_SPLIT_AVAILABLE patch (the finding
// was raised for 16 decks and acted on rarely), so the compiler applies the
// ones that cannot lose anything: a table of up to three rows, or one to three
// KPIs, under a takeaway that is a paragraph too long for the side panel
// (BesideMaxChars; a shorter one is drawn in the panel, which reads better
// than a sentence in a text region) becomes the regions slide the finding
// offers, the exhibit on the wide side and the paragraph beside it. The
// slide keeps its place in the deck, so every path an author knows still
// points at it. The compile reports it as an info finding that says what was
// done and how to opt out: takeaway_placement "band" keeps the slide as
// written.
//
// It applies only when nothing the author wrote is dropped (every field is
// one the regions slide carries), the exhibit still reads at its region size
// (a table of at most splitApplyMaxColumns columns whose cells are short),
// and the replacement validates. A split that merges two slides, one that
// reshapes a chart_insight (already an exhibit beside a panel) or a plain list
// stays a suggestion.

const (
	// splitApplyMaxColumns is the widest table the split sets in 58% of the
	// slide: more columns leave cells under the readable size.
	splitApplyMaxColumns = 4
	// splitApplyMaxCellRunes is the longest cell the narrowed table keeps on
	// two lines.
	splitApplyMaxCellRunes = 40
)

// splitApplyConsumed lists, per kind, the content fields the split carries
// into its regions slide; title, takeaway and the universal fields travel too.
var splitApplyConsumed = map[SlideKind][]string{
	KindTable:       {"headers", "columns", "rows", "column_widths", "column_alignments"},
	KindKPISnapshot: {"kpis", "metrics"},
}

// autoSplit returns spec with every split that is safe to apply applied, and
// an info finding for each. spec itself is not modified; it is returned as is
// when nothing applies.
func autoSplit(spec *DeckSpec, strict Strictness) (*DeckSpec, []diagnostics.Diagnostic) {
	if spec == nil || strict == StrictnessOff {
		return spec, nil
	}
	var notes []diagnostics.Diagnostic
	apply := func(list []SlideSpec, pathFor func(int) string) []SlideSpec {
		var out []SlideSpec
		for i, slide := range list {
			up := autoSplitFor(slide)
			if up == nil {
				continue
			}
			if out == nil {
				out = slices.Clone(list)
			}
			replacement := SlideSpec{Kind: KindRegions, Body: up.body}
			for _, key := range []string{"id", "notes", "speaker_notes", "sticker"} {
				if v, ok := slide.Body[key]; ok {
					replacement.Body[key] = v
				}
			}
			out[i] = replacement
			notes = append(notes, splitAppliedNote(pathFor(i), slide, up))
		}
		if out == nil {
			return list
		}
		return out
	}
	out := *spec
	out.Slides = apply(spec.Slides, func(i int) string { return fmt.Sprintf("slides[%d]", i) })
	if spec.Structure != nil {
		structure := *spec.Structure
		structure.Sections = slices.Clone(spec.Structure.Sections)
		for s := range structure.Sections {
			structure.Sections[s].Slides = apply(structure.Sections[s].Slides, func(i int) string {
				return fmt.Sprintf("structure.sections[%d].slides[%d]", s, i)
			})
		}
		out.Structure = &structure
	}
	if len(notes) == 0 {
		return spec, nil
	}
	return &out, notes
}

// autoSplitFor is the split to apply to slide, or nil when none is safe.
func autoSplitFor(slide SlideSpec) *splitUpgrade {
	consumed, ok := splitApplyConsumed[slide.Kind]
	if !ok || slide.Body == nil {
		return nil
	}
	// An authored placement is a choice: band opts out, beside asked for the
	// callout instead.
	if slide.String("takeaway_placement") != "" {
		return nil
	}
	known := map[string]bool{"title": true, "takeaway": true}
	for k := range universalFields() {
		known[k] = true
	}
	for _, k := range consumed {
		known[k] = true
	}
	for k := range slide.Body {
		if !known[k] {
			return nil
		}
	}
	// A takeaway the side panel holds is better placed there than in a text
	// region: a lead and its points beside the exhibit read as a designed
	// panel, a sentence in a region leaves the slide half empty. The split
	// is for the paragraph the panel cannot hold.
	if placement, _ := TakeawayPlacement(slide); placement == slides.PlacementBeside {
		return nil
	}
	var up *splitUpgrade
	switch slide.Kind {
	case KindTable:
		if !tableSurvivesSplit(slide) {
			return nil
		}
		up = splitTableWithProse(slide)
	case KindKPISnapshot:
		up = splitKPIsWithProse(slide)
	}
	if up == nil || up.remove != "" || !splitValidates(up) {
		return nil
	}
	// The region copies the fields it carries; do not share the author's maps.
	up.body = maps.Clone(up.body)
	return up
}

// tableSurvivesSplit reports whether the table still reads at the split's
// region size: few columns, short cells.
func tableSurvivesSplit(slide SlideSpec) bool {
	g, ok := tableGridOf(slide.Body)
	if !ok || len(g.headers) > splitApplyMaxColumns {
		return false
	}
	for _, row := range g.rows {
		if len(row) > splitApplyMaxColumns {
			return false
		}
		for _, cell := range row {
			if utf8.RuneCountInString(cell) > splitApplyMaxCellRunes {
				return false
			}
		}
	}
	for _, h := range g.headers {
		if utf8.RuneCountInString(h) > splitApplyMaxCellRunes {
			return false
		}
	}
	return true
}

func splitAppliedNote(path string, slide SlideSpec, up *splitUpgrade) diagnostics.Diagnostic {
	return diagnostics.Diagnostic{
		Code:     string(diagnostics.CodeSemanticSplitAvailable),
		Severity: diagnostics.SeverityInfo,
		Path:     path,
		Message: fmt.Sprintf("this %s slide %s, so it is drawn as a regions slide: the exhibit on the wide side and the takeaway beside it as text; to keep the slide as written, set takeaway_placement to %q on it",
			slide.Kind, up.reason, slides.PlacementBand),
		Details: map[string]any{"from": string(slide.Kind), "kind": string(KindRegions), "applied": true, "opt_out": map[string]any{"path": path + ".takeaway_placement", "value": slides.PlacementBand}},
	}
}
