package patterns

import (
	"math"
	"strings"
)

// Paired splits (go-slide-creator-lfvmz).
//
// Agents rarely reach the regions kind: it ranked only for an intent that
// spelled out several views and their positions. The commonest consulting split
// is never spelled out that way. It is a pairing: a number or a chart with what
// it means, a picture with its text, a table with its callout. This ranks the
// regions kind, with the arrangement that suits the pair, for those intents.

var (
	// splitExhibitWords name the evidence that takes the wide side.
	splitChartWords = []string{"chart", "graph", "trend", "plot", "waterfall", "bridge", "curve", "time series"}
	// splitNumberWords name a single figure that sits over the lines on the narrow side.
	splitNumberWords = []string{"number", "figure", "kpi", "metric", "stat", "headline", "big number", "percent", "total"}
	// splitImageWords name a picture.
	splitImageWords = []string{"image", "photo", "picture", "screenshot", "illustration", "photograph"}
	// splitTableWords name a table.
	splitTableWords = []string{"table", "matrix of figures", "comparison table"}
	// splitExplainWords name the words that say what the evidence means.
	splitExplainWords = []string{"explain", "explanation", "explains", "what it means", "what this means", "so what", "so-what",
		"implication", "implications", "commentary", "narrative", "interpretation", "interpret", "why it", "drivers", "driver of",
		"callout", "call-out", "takeaway", "highlight", "insight", "caption", "description", "next to the text", "with text", "with a few lines", "and what"}
)

func intentHasPhrase(intentLower string, phrases []string) bool {
	for _, p := range phrases {
		if strings.Contains(intentLower, p) {
			return true
		}
	}
	return false
}

// pairedSplit is one detected pairing and the composition that shows it.
type pairedSplit struct {
	arrangement string
	leaves      []VisualRegion // in the regions kind's order: the main region first
	why         string
}

// parsePairedSplit reads a pairing out of an intent: evidence (a chart, a
// figure, a picture, a table) with the words that say what it means. It
// returns nil for an intent that names the evidence alone.
func parsePairedSplit(intentLower string, hints *VisualHints) *pairedSplit {
	if !intentHasPhrase(intentLower, splitExplainWords) {
		return nil
	}
	chart := intentHasPhrase(intentLower, splitChartWords) || (hints != nil && hints.HasChart)
	number := intentHasPhrase(intentLower, splitNumberWords) || (hints != nil && hints.HasMetrics)
	text := VisualRegion{Category: VisualCategoryPattern, Name: textRegionPattern}
	stat := VisualRegion{Category: VisualCategoryPattern, Name: "stat-hero"}
	switch {
	case intentHasPhrase(intentLower, splitTableWords):
		table := VisualRegion{Category: VisualCategoryPlaceholder, Name: "table", SizePct: 60}
		text.SizePct = 40
		if number {
			table.SizePct = 62
			stat.SizePct, text.SizePct = 45, 55
			return &pairedSplit{arrangement: "main_left", leaves: []VisualRegion{table, stat, text},
				why: "a table with the number it proves and the lines that explain it"}
		}
		return &pairedSplit{arrangement: "columns", leaves: []VisualRegion{table, text},
			why: "a table beside the callout that says what it shows"}
	case intentHasPhrase(intentLower, splitImageWords):
		// Callouts pointing at parts of a picture are the image_case kind's;
		// an image region draws none.
		if strings.Contains(intentLower, "callout") || strings.Contains(intentLower, "call-out") {
			return nil
		}
		img := VisualRegion{Category: VisualCategoryPlaceholder, Name: "image", SizePct: 55}
		text.SizePct = 45
		return &pairedSplit{arrangement: "columns", leaves: []VisualRegion{img, text},
			why: "a picture beside the text that explains it"}
	case chart && number:
		c := VisualRegion{Category: VisualCategoryChart, Name: "bar", SizePct: 62}
		stat.SizePct, text.SizePct = 45, 55
		return &pairedSplit{arrangement: "main_left", leaves: []VisualRegion{c, stat, text},
			why: "the chart on the wide side, the headline number over the lines that explain it on the narrow side"}
	case chart:
		c := VisualRegion{Category: VisualCategoryChart, Name: "bar", SizePct: 62}
		text.SizePct = 38
		return &pairedSplit{arrangement: "columns", leaves: []VisualRegion{c, text},
			why: "the chart beside the lines that explain it"}
	case number:
		stat.SizePct = 40
		text.SizePct = 60
		return &pairedSplit{arrangement: "columns", leaves: []VisualRegion{stat, text},
			why: "the number beside the lines that explain it"}
	}
	return nil
}

// scorePairedSplit adds the regions kind, with the arrangement that suits the
// pairing, when the intent pairs evidence with its explanation. An explicit
// pair outranks every single visual, because the words that say what the
// evidence means are what make it a pair. An intent that already produced a regions candidate is left as
// it is.
func scorePairedSplit(intentLower string, hints *VisualHints, all []VisualCandidate) []VisualCandidate {
	for _, c := range all {
		if c.Category == VisualCategoryKind && c.Name == RegionsKindName {
			return all
		}
	}
	ps := parsePairedSplit(intentLower, hints)
	if ps == nil {
		return all
	}
	top := 0.0
	for _, c := range all {
		top = math.Max(top, c.Score)
	}
	score := roundScore(math.Min(1, math.Max(top, 0.8)+0.01))
	comp := &VisualComposition{Direction: "horizontal", Regions: pairedRegions(ps)}
	return append(all, VisualCandidate{
		Category: VisualCategoryKind,
		Name:     RegionsKindName,
		Score:    score,
		Rationale: "DeckSpec kind regions (arrangement " + ps.arrangement + "): one title, " + ps.why +
			". Two views that prove the same action title belong on one slide: the dominant evidence takes 60-67%, the narrow side one number and a few short lines.",
		ConfidenceBand: confidenceBand(score),
		Composition:    comp,
	})
}

// pairedRegions places the leaves as the composition RegionsArrangement reads:
// flat for columns, the main region beside a stacked pair for main_left.
func pairedRegions(ps *pairedSplit) []VisualRegion {
	if ps.arrangement != "main_left" {
		out := make([]VisualRegion, len(ps.leaves))
		copy(out, ps.leaves)
		out[0].Position, out[len(out)-1].Position = "left", "right"
		return out
	}
	main, top, bottom := ps.leaves[0], ps.leaves[1], ps.leaves[2]
	main.Position = "left"
	top.Position, bottom.Position = "upper-right", "lower-right"
	return []VisualRegion{
		main,
		{Category: VisualCategoryCompose, Position: "right", SizePct: 100 - main.SizePct, Compose: &VisualComposition{Direction: "vertical", Regions: []VisualRegion{top, bottom}}},
	}
}
