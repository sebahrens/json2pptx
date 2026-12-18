package slides

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// Architecture slides (go-slide-creator-162os).
//
// A 10-slide product-launch deck needed raw_json2pptx for its platform
// architecture: the DeckSpec had no kind for a tiered stack, so the agent
// dropped to the raw pattern dialect — values-object vs values-array, label vs
// name — and lost every semantic_path diagnostic on the way. The payload here
// is the one an author would write ({tiers: [{label, items}], rails}), and the
// compiler maps it onto the arch-stack pattern.
//
// The pattern's budgets are real: 3–6 tiers, a 60-character label, a
// 240-character description (wrapped, with a warning, past the ~120 a line
// holds), at most 3 side rails. A payload outside them
// degrades to a bullet list rather than being truncated into the pattern —
// losing a tier's second half to a maxLength is worse than rendering the whole
// thing as text.

const (
	// archStackMinTiers / archStackMaxTiers mirror the pattern's own bounds.
	archStackMinTiers = 3
	archStackMaxTiers = 6
	// archStackLabelMax and archStackDescMax mirror the pattern's string budgets.
	archStackLabelMax = 60
	archStackDescMax  = 240
	// archStackMaxRails is how many cross-cutting rails the pattern draws.
	archStackMaxRails = 3
	// archStackMaxComponents and archStackComponentMax mirror the pattern's
	// per-tier component count and component-name budgets.
	archStackMaxComponents = 12
	archStackComponentMax  = 40
)

// archTier is one resolved tier of an architecture payload.
type archTier struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Components are the tier's items, each drawn as a block in the tier
	// band (go-slide-creator-6h1fy). A tier carries them or a description.
	Components []string `json:"components,omitempty"`
}

// detail is the tier's content as one line of text, for the bullet fallback.
func (t archTier) detail() string {
	if t.Description != "" {
		return t.Description
	}
	return strings.Join(t.Components, ", ")
}

// archStackValues is the arch-stack pattern's values object.
type archStackValues struct {
	Tiers     []archTier `json:"tiers"`
	SideRails []string   `json:"side_rails,omitempty"`
}

// CompileArchitecture compiles an architecture payload onto the arch-stack
// pattern, falling back to a bullet list when the payload does not fit the
// pattern's budgets.
func CompileArchitecture(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	tiers := ArchitectureTiers(in.Body)
	// layout: content is the kind's published native-bullets composition. It
	// validated clean and then compiled the pattern anyway, so the one
	// source-preserving way off an unreadable arch-stack did nothing
	// (go-slide-creator-b7qqg.4).
	if in.Layout == "content" || !archStackFits(tiers, architectureRails(in.Body)) {
		return compileArchitectureFallback(in, tiers)
	}

	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	var links []SourceLink
	links = append(links, titleLink(slide, in)...)

	values := archStackValues{Tiers: tiers, SideRails: architectureRails(in.Body)}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal arch-stack values: %w", err)
	}
	slide.Pattern = &deckinput.PatternInput{Name: "arch-stack", Values: encoded}
	links = append(links, SourceLink{
		RawPath:      in.rawSlide() + ".pattern.values.tiers",
		SemanticPath: in.semSlide() + ".tiers",
	})
	if len(values.SideRails) > 0 {
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.side_rails",
			SemanticPath: in.semSlide() + "." + architectureRailsField(in.Body),
		})
	}

	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// compileArchitectureFallback renders the stack as "Tier — detail" bullets, top
// tier first, so nothing is lost when the pattern cannot take the payload.
func compileArchitectureFallback(in Input, tiers []archTier) (*deckinput.SlideInput, []SourceLink, error) {
	bullets := make([]string, 0, len(tiers))
	for _, t := range tiers {
		if t.detail() == "" {
			bullets = append(bullets, t.Label)
			continue
		}
		bullets = append(bullets, t.Label+" — "+t.detail())
	}
	for _, rail := range architectureRails(in.Body) {
		bullets = append(bullets, "Across all tiers: "+rail)
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}

	return bulletFallback(in, "tiers", bullets)
}

// ArchitectureTiers resolves an architecture payload's tiers. A tier is a
// string, or an object carrying a label and either a description or a list of
// items. Items pass through as the tier's components — one block each in the
// tier band — when they sit inside the pattern's component budgets; a longer
// list, or one with an over-long name, is joined with ", " into a description
// instead. Tiers with no usable label are dropped.
func ArchitectureTiers(body map[string]any) []archTier {
	raw, ok := firstList(body, "tiers", "layers")
	if !ok {
		return nil
	}
	var out []archTier
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			if s := strings.TrimSpace(t); s != "" {
				label, detail := splitTierDetail(s)
				out = append(out, archTier{Label: label, Description: detail})
			}
		case map[string]any:
			label := firstNonEmpty(strField(t, "label"), strField(t, "name"), strField(t, "title"), strField(t, "tier"), strField(t, "layer"))
			if label == "" {
				continue
			}
			tier := archTier{Label: label}
			if len(archTierItems(t)) == 0 && firstNonEmpty(strField(t, "description"), strField(t, "detail"), strField(t, "summary"), strField(t, "text")) == "" {
				tier.Label, tier.Description = splitTierDetail(label)
				out = append(out, tier)
				continue
			}
			if d := firstNonEmpty(strField(t, "description"), strField(t, "detail"), strField(t, "summary"), strField(t, "text")); d != "" {
				tier.Description = d
			} else if items := archTierItems(t); archComponentsFit(items) {
				tier.Components = items
			} else {
				tier.Description = strings.Join(items, ", ")
			}
			out = append(out, tier)
		}
	}
	return out
}

// tierLabelMaxWords is the longest a tier's name is when an author wrote the
// name and its description as one "Name: description" string.
const tierLabelMaxWords = 6

// splitTierDetail splits a tier written as "Name: what it does" into its name
// and its description, so the description is drawn as one instead of
// becoming a 60-character bold label (go-slide-creator-y6wo8). A string with
// no colon, a long or empty side, or a name of more than tierLabelMaxWords
// words stays one label.
func splitTierDetail(s string) (label, detail string) {
	i := strings.Index(s, ": ")
	if i < 0 {
		return s, ""
	}
	label, detail = strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
	if label == "" || detail == "" || len(strings.Fields(label)) > tierLabelMaxWords {
		return s, ""
	}
	return label, detail
}

// archComponentsFit reports whether a tier's items can be drawn as component
// blocks: at least one, no more than the pattern holds, none over-long.
func archComponentsFit(items []string) bool {
	if len(items) == 0 || len(items) > archStackMaxComponents {
		return false
	}
	for _, item := range items {
		if runeLen(item) > archStackComponentMax {
			return false
		}
	}
	return true
}

// archTierItems resolves a tier's items to their names.
func archTierItems(tier map[string]any) []string {
	items, ok := firstList(tier, "items", "components", "services", "elements")
	if !ok {
		return nil
	}
	var parts []string
	for _, item := range items {
		if s, ok := scalarText(item); ok {
			if s != "" {
				parts = append(parts, s)
			}
			continue
		}
		switch v := item.(type) {
		case map[string]any:
			if s := firstNonEmpty(strField(v, "label"), strField(v, "name"), strField(v, "title"), strField(v, "text")); s != "" {
				parts = append(parts, s)
			}
		}
	}
	return parts
}

// architectureRails resolves the cross-cutting concerns drawn as side rails.
func architectureRails(body map[string]any) []string {
	raw, ok := firstList(body, "rails", "side_rails", "cross_cutting")
	if !ok {
		return nil
	}
	var out []string
	for _, e := range raw {
		switch v := e.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				out = append(out, s)
			}
		case map[string]any:
			if s := firstNonEmpty(strField(v, "label"), strField(v, "name"), strField(v, "title")); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// architectureRailsField names the payload key the rails came from, for the
// source map: a diagnostic has to point at the field the author wrote.
func architectureRailsField(body map[string]any) string {
	for _, key := range []string{"rails", "side_rails", "cross_cutting"} {
		if _, ok := body[key]; ok {
			return key
		}
	}
	return "rails"
}

// ArchitecturePatternFeasible reports whether an architecture payload will
// actually compile to arch-stack. The plan projection calls it so explain and
// compile agree on the visual.
func ArchitecturePatternFeasible(body map[string]any) bool {
	return archStackFits(ArchitectureTiers(body), architectureRails(body))
}

// archStackFits reports whether tiers and rails sit inside the pattern's
// budgets.
func archStackFits(tiers []archTier, rails []string) bool {
	if len(tiers) < archStackMinTiers || len(tiers) > archStackMaxTiers {
		return false
	}
	if len(rails) > archStackMaxRails {
		return false
	}
	for _, t := range tiers {
		if runeLen(t.Label) > archStackLabelMax || runeLen(t.Description) > archStackDescMax {
			return false
		}
	}
	for _, r := range rails {
		if runeLen(r) > archStackRailMax {
			return false
		}
	}
	return true
}

// archStackRailMax mirrors the pattern's side-rail string budget.
const archStackRailMax = 30

// ArchitectureOverBudget describes the first budget an architecture payload
// breaks, for the validator's advisory. It returns "" when the payload fits.
func ArchitectureOverBudget(body map[string]any) string {
	tiers := ArchitectureTiers(body)
	rails := architectureRails(body)
	switch {
	case len(tiers) < archStackMinTiers || len(tiers) > archStackMaxTiers:
		return fmt.Sprintf("has %d usable tiers; %d–%d render as an arch-stack visual", len(tiers), archStackMinTiers, archStackMaxTiers)
	case len(rails) > archStackMaxRails:
		return fmt.Sprintf("has %d rails; arch-stack draws at most %d", len(rails), archStackMaxRails)
	}
	for i, t := range tiers {
		if n := runeLen(t.Label); n > archStackLabelMax {
			return fmt.Sprintf("tier %d's label is %d characters; arch-stack allows %d", i+1, n, archStackLabelMax)
		}
		if n := runeLen(t.Description); n > archStackDescMax {
			return fmt.Sprintf("tier %d's detail is %d characters; arch-stack allows %d", i+1, n, archStackDescMax)
		}
	}
	for i, r := range rails {
		if n := runeLen(r); n > archStackRailMax {
			return fmt.Sprintf("rail %d is %d characters; arch-stack allows %d", i+1, n, archStackRailMax)
		}
	}
	return ""
}

// ArchitectureBudgetItems lists every tier label, tier detail and rail over the
// arch-stack's hard text budgets, each at its own field, so one validate names
// them all instead of pointing at the whole tiers array
// (go-slide-creator-zlrli). Count problems are ArchitectureOverBudget's.
func ArchitectureBudgetItems(body map[string]any) []BudgetItem {
	var out []BudgetItem
	add := func(field, what string, measured, allowed int) {
		out = append(out, BudgetItem{Field: field, What: what, Measured: measured, Allowed: allowed, Holds: fmt.Sprintf("arch-stack allows %d", allowed)})
	}
	for i, t := range ArchitectureTiers(body) {
		if n := runeLen(t.Label); n > archStackLabelMax {
			add(fmt.Sprintf("tiers[%d].label", i), fmt.Sprintf("tier %d's label", i+1), n, archStackLabelMax)
		}
		if n := runeLen(t.Description); n > archStackDescMax {
			add(fmt.Sprintf("tiers[%d].description", i), fmt.Sprintf("tier %d's detail", i+1), n, archStackDescMax)
		}
	}
	railField := architectureRailsField(body)
	for i, r := range architectureRails(body) {
		if n := runeLen(r); n > archStackRailMax {
			add(fmt.Sprintf("%s[%d]", railField, i), fmt.Sprintf("rail %d", i+1), n, archStackRailMax)
		}
	}
	return out
}

// UsableTierCount is the count the validator reports on.
func UsableTierCount(body map[string]any) int {
	return len(ArchitectureTiers(body))
}

// firstList returns the first of the named keys holding a JSON array. An author
// writing "layers" instead of "tiers" or "side_rails" instead of "rails" gets
// the same slide rather than an empty one.
func firstList(body map[string]any, keys ...string) ([]any, bool) {
	if body == nil {
		return nil, false
	}
	for _, key := range keys {
		if list, ok := body[key].([]any); ok {
			return list, true
		}
	}
	return nil, false
}
