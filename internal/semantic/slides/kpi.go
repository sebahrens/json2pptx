package slides

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// kpiCell is the raw kpi-Nup cell shape: a big number, a short caption, and an
// optional delta/trend annotation.
type kpiCell struct {
	Big        string `json:"big"`
	Small      string `json:"small"`
	Sub        string `json:"sub,omitempty"`
	Comparator string `json:"comparator,omitempty"`
	// Image is the figure's own picture (go-slide-creator-gusih); the pattern
	// has no place for it, so it stays out of the values.
	Image *imageCaseImage `json:"-"`
	Icon  string          `json:"-"`
}

// CompileKPISnapshot compiles a KPI-snapshot slide. With 2–6 metrics it emits a
// kpi-Nup pattern (the variant selected by metric count) under a title
// placeholder; with a count outside that range — or when a metric is too long
// or dense for the compact cards — it falls back to a content slide listing the
// metrics as bullets, so the slide always validates.
func CompileKPISnapshot(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	cells, srcField := kpiCells(in.Body)

	// One decision, shared with the explain planner and validation: a payload
	// that will not fit the compact cards degrades here, and both of those say
	// so up front rather than promising a visual this function will not emit
	// (go-slide-creator-5ok4).
	patternName, _ := kpiPatternPlan(in.Body)
	if row := kpiIconRow(cells); row != nil && !in.wantsContent() && in.Override.Pattern == "" {
		return compileIconRow(in, row, srcField, "kpi_snapshot")
	}
	if patternName == "" || in.wantsContent() {
		return compileKPIFallback(in, cells, srcField)
	}

	values, err := json.Marshal(cells)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal kpi values: %w", err)
	}

	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	var links []SourceLink

	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}

	slide.Pattern = &deckinput.PatternInput{
		Name:   patternName,
		Values: values,
	}
	// DeckSpec is a presentation-first surface: use readable hero type instead
	// of the smaller raw-pattern defaults. The pattern's measured fit may still
	// shrink a long value to avoid wrapping in a narrow 5–6-card row. 44 and
	// the caption size are start sizes, not pins: under the post-layout fit
	// pass (shapegrid.FitTree) they are scaled with the rest of the slide.
	slide.Pattern.Overrides, err = json.Marshal(patterns.KPIOverrides{BigSize: 44, SmallSize: kpiCaptionPt(len(cells)), Style: "cards"})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal kpi design defaults: %w", err)
	}
	for k := range cells {
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.pattern.values[%d]", in.rawSlide(), k),
			SemanticPath: fmt.Sprintf("%s.%s[%d]", in.semSlide(), srcField, k),
		})
	}

	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// KPIPattern returns the kpi-Nup pattern a payload will actually compile to, or
// "" when it degrades to the bullet fallback. The explain planner advertises
// this rather than the count alone, so plan and result agree.
func KPIPattern(body map[string]any) string {
	name, _ := kpiPatternPlan(body)
	return name
}

// KPIDegradeReason explains why a kpi_snapshot payload will compile to bullets
// instead of kpi-Nup cards, or "" when it compiles to the pattern. Validation
// quotes it so the author learns which value broke which budget before the
// render, rather than from the pixels (go-slide-creator-5ok4).
func KPIDegradeReason(body map[string]any) string {
	_, reason := kpiPatternPlan(body)
	return reason
}

// kpiPatternPlan is the single decision behind compile, explain and validate:
// the pattern a payload compiles to, or the reason it cannot.
func kpiPatternPlan(body map[string]any) (pattern, reason string) {
	cells, field := kpiCells(body)

	// kpi-Nup is registered only for N in 2..6. Outside that range there is no
	// matching pattern, so the slide degrades to a safe content slide. The count
	// rule reports this case itself, so it needs no reason of its own here.
	if len(cells) < 2 || len(cells) > 6 {
		return "", ""
	}

	values, err := json.Marshal(cells)
	if err != nil {
		return "", "the metrics cannot be encoded as pattern values"
	}
	name := fmt.Sprintf("kpi-%dup", len(cells))

	// A KPI value can be valid semantically yet too long for the compact cards
	// (e.g. "EUR 1,186.42 million" exceeds the big-number budget). Rather than
	// emit raw JSON the renderer will reject, the compiler degrades to the
	// bullet fallback, which always validates. This pre-empts the post-compile
	// raw preflight for the one kind that has a natural fallback (see
	// internal/semantic/preflight.go).
	if err := deckinput.ValidatePattern(&deckinput.PatternInput{Name: name, Values: values}, patterns.Default()); err != nil {
		return "", kpiBudgetReasonFor(name, field, err)
	}
	return name, ""
}

// kpiBudgetReason is kpiBudgetReasonFor for the kpis field.
func kpiBudgetReason(pattern string, err error) string {
	return kpiBudgetReasonFor(pattern, "kpis", err)
}

// kpiAuthoredFields maps the kpi-Nup cell fields a pattern validation names to
// the fields the DeckSpec author wrote.
var kpiAuthoredFields = map[string]string{"big": "value", "small": "label", "sub": "delta", "comparator": "comparator"}

var kpiCellPath = regexp.MustCompile(`values\[(\d+)\]\.(big|small|sub|comparator)`)

// kpiBudgetReasonFor turns a pattern validation failure into one readable
// clause: every budget that broke at once, not the first, each under the
// authored field name (kpis[0].delta, not values[0].sub), so one validate
// round fixes them all (go-slide-creator-zlrli).
func kpiBudgetReasonFor(pattern, field string, err error) string {
	var clauses []string
	for _, line := range strings.Split(err.Error(), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), pattern+":"))
		if line == "" {
			continue
		}
		line = kpiCellPath.ReplaceAllStringFunc(line, func(m string) string {
			sub := kpiCellPath.FindStringSubmatch(m)
			return fmt.Sprintf("%s[%s].%s", field, sub[1], kpiAuthoredFields[sub[2]])
		})
		clauses = append(clauses, line)
	}
	if len(clauses) == 0 {
		return fmt.Sprintf("the metrics do not fit %s", pattern)
	}
	return pattern + ": " + strings.Join(clauses, "; ")
}

// compileKPIFallback renders the metrics as "Big — Small" bullets on a content
// slide when the count is unsupported by the kpi-Nup family, or when a metric
// does not fit the compact cards.
func compileKPIFallback(in Input, cells []kpiCell, srcField string) (*deckinput.SlideInput, []SourceLink, error) {
	bullets := make([]string, len(cells))
	for i, c := range cells {
		if c.Sub != "" {
			bullets[i] = fmt.Sprintf("%s (%s) — %s", c.Big, c.Sub, c.Small)
		} else {
			bullets[i] = fmt.Sprintf("%s — %s", c.Big, c.Small)
		}
		if c.Comparator != "" {
			bullets[i] += " (" + c.Comparator + ")"
		}
	}
	return contentFallback(in, srcField, bullets)
}

// kpiCells extracts the KPI cells from the payload's "kpis" (or "metrics")
// list, accepting object forms {value,label} or {big,small}. The returned
// string is the semantic field name the cells came from.
func kpiCells(body map[string]any) ([]kpiCell, string) {
	field := "kpis"
	objs := mapList(body, field)
	if objs == nil {
		if alt := mapList(body, "metrics"); alt != nil {
			objs, field = alt, "metrics"
		}
	}
	out := make([]kpiCell, 0, len(objs))
	for _, o := range objs {
		big := firstNonEmpty(strField(o, "big"), strField(o, "value"))
		small := firstNonEmpty(strField(o, "small"), strField(o, "label"), strField(o, "caption"))
		sub := firstNonEmpty(strField(o, "sub"), strField(o, "delta"), strField(o, "trend"), strField(o, "change"))
		// delta and trend are usually aliases, but authors may supply both a
		// direction and a magnitude. Keep both rather than silently dropping
		// the direction. If the combined annotation exceeds the pattern's
		// 12-character budget, kpiPatternPlan safely degrades to bullets.
		if strField(o, "sub") == "" {
			delta, trend := strField(o, "delta"), strField(o, "trend")
			if delta != "" && trend != "" && delta != trend {
				switch strings.ToLower(trend) {
				case "up", "rising", "increasing":
					trend = "↑"
				case "down", "falling", "decreasing":
					trend = "↓"
				case "flat", "stable", "unchanged":
					trend = "→"
				}
				if len([]rune(trend)) == 1 {
					sub = trend + " " + delta
				} else {
					sub = trend + " / " + delta
				}
			}
		}
		if big == "" && small == "" {
			continue
		}
		comparator := firstNonEmpty(strField(o, "comparator"), strField(o, "vs"))
		if comparator == "" && sub == "" {
			if caption, cmp, ok := deriveKPIComparator(small); ok {
				small, comparator = caption, cmp
			}
		}
		out = append(out, kpiCell{Big: big, Small: small, Sub: sub, Comparator: comparator, Image: imageCaseImageFrom(o), Icon: itemIconFrom(o)})
	}
	return out, field
}

// kpiCaptionPt is the caption size of a kpi_snapshot row: a lone row of four
// metrics or fewer is the slide's whole exhibit, so its captions take the lead
// step and wrap in their columns instead of leaving 14pt text on a slide of
// air (go-slide-creator-v0q2z); five and six cards stay at the subhead step,
// where their columns hold a caption on two lines.
func kpiCaptionPt(n int) float64 {
	if n <= kpiLeadCaptionMaxCards {
		return tokens.TypeScaleLeadPt
	}
	return tokens.TypeScaleSubheadPt
}

const kpiLeadCaptionMaxCards = 4
