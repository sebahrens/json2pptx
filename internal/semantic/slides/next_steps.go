package slides

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Next-steps slides (go-slide-creator-7lzdh).
//
// A consulting deck closes on what happens next and what the room is asked to
// decide, not on "Thank you". The payload is what an author writes — actions
// with an owner and a date, and the decisions requested — and the compiler maps
// it onto the next-steps pattern. Outside the pattern's bounds the actions and
// decisions become bullets, so nothing is lost.

// nextStepsAction is one resolved action row, in the pattern's own shape.
type nextStepsAction struct {
	Action string `json:"action"`
	Owner  string `json:"owner,omitempty"`
	Date   string `json:"date,omitempty"`
}

// nextStepsValues is the next-steps pattern's values object.
type nextStepsValues struct {
	Actions   []nextStepsAction `json:"actions"`
	Decisions []string          `json:"decisions,omitempty"`
	// The labels are pointers: an authored empty string hides the header.
	DecisionsLabel *string `json:"decisions_label,omitempty"`
	ActionsLabel   *string `json:"actions_label,omitempty"`
	// DecisionDetails is the supporting line of each decision, by position.
	DecisionDetails []string `json:"decision_details,omitempty"`
}

// nextStepsOverrides is the next-steps pattern's overrides object.
type nextStepsOverrides struct {
	Lead string `json:"lead,omitempty"`
	// Zones "side" sets decisions and actions side by side.
	Zones string `json:"zones,omitempty"`
}

// nextStepsActionFields / nextStepsDecisionFields are the payload fields the
// actions and decisions are read from, canonical first.
var (
	nextStepsActionFields   = []string{"actions", "next_steps", "steps"}
	nextStepsDecisionFields = []string{"decisions", "decisions_requested", "asks"}
)

// CompileNextSteps compiles a next-steps slide onto the next-steps pattern,
// falling back to bullets when it does not fit.
func CompileNextSteps(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	values := nextStepsPayload(in.Body)
	if in.wantsContent() || NextStepsPattern(in.Body) == "" {
		return compileNextStepsFallback(in, values)
	}
	for i := range values.Actions {
		// The rows number the steps (01, 02 ...): a number the author typed
		// would print beside it (go-slide-creator-3om4i).
		values.Actions[i].Action = withoutStepMarker(values.Actions[i].Action)
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal next-steps values: %w", err)
	}
	slide, links := patternSlide(in, "next-steps", encoded)
	if overrides := nextStepsOverridesFor(in.Body, values); overrides != (nextStepsOverrides{}) {
		// The requested decisions are the slide when the payload is
		// decision-led (go-slide-creator-v1yc5); a slide with both decisions and
		// several items sets them in two zones side by side.
		raw, err := json.Marshal(overrides)
		if err != nil {
			return nil, nil, fmt.Errorf("marshal next-steps overrides: %w", err)
		}
		slide.Pattern.Overrides = raw
	}
	if len(values.Actions) > 0 {
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.actions",
			SemanticPath: in.semSlide() + "." + NextStepsActionsField(in.Body),
		})
	}
	if len(values.Decisions) > 0 {
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.values.decisions",
			SemanticPath: in.semSlide() + "." + NextStepsDecisionsField(in.Body),
		})
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// nextStepsOverridesFor is the pattern overrides a payload compiles with.
func nextStepsOverridesFor(body map[string]any, v nextStepsValues) nextStepsOverrides {
	var o nextStepsOverrides
	if NextStepsDecisionLed(body) {
		o.Lead = "decisions"
	}
	if len(v.Actions) > 0 && len(v.Decisions) > 0 && len(v.Actions)+len(v.Decisions) > 2 {
		o.Zones = "side"
	}
	return o
}

// compileNextStepsFallback lists the actions (with owner and date) and the
// decisions as bullets on a content slide.
func compileNextStepsFallback(in Input, v nextStepsValues) (*deckinput.SlideInput, []SourceLink, error) {
	bullets := make([]string, 0, len(v.Actions)+len(v.Decisions))
	for _, a := range v.Actions {
		line := a.Action
		meta := strings.Join(nonBlank(a.Owner, a.Date), ", ")
		if meta != "" {
			line += " — " + meta
		}
		bullets = append(bullets, line)
	}
	label := firstNonEmpty(ptrString(v.DecisionsLabel), "Decision requested")
	for i, d := range v.Decisions {
		if i < len(v.DecisionDetails) && v.DecisionDetails[i] != "" {
			d += " — " + v.DecisionDetails[i]
		}
		bullets = append(bullets, label+": "+d)
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}
	return contentFallback(in, NextStepsActionsField(in.Body), bullets)
}

func nonBlank(vals ...string) []string {
	var out []string
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// nextStepsPayload resolves the payload into the pattern's values. An action
// is a string or an object {action|title|label|step|text, owner|who,
// date|due|when}; entries with no action text are dropped. If text accompanies
// another action field, it can supply detail and is preserved.
func nextStepsPayload(body map[string]any) nextStepsValues {
	var v nextStepsValues
	if raw, ok := firstList(body, nextStepsActionFields...); ok {
		for _, e := range raw {
			switch t := e.(type) {
			case string:
				if s := strings.TrimSpace(t); s != "" {
					v.Actions = append(v.Actions, nextStepsAction{Action: s})
				}
			case map[string]any:
				action := strings.TrimSpace(firstNonEmpty(strField(t, "action"), strField(t, "title"), strField(t, "label"), strField(t, "step")))
				text := strings.TrimSpace(strField(t, "text"))
				switch {
				case action == "" || strings.HasPrefix(text, action+" "):
					action = text
				case text != "" && text != action:
					action += " — " + text
				}
				if action == "" {
					continue
				}
				v.Actions = append(v.Actions, nextStepsAction{
					Action: action,
					Owner:  strings.TrimSpace(firstNonEmpty(strField(t, "owner"), strField(t, "who"))),
					Date:   strings.TrimSpace(firstNonEmpty(strField(t, "date"), strField(t, "due"), strField(t, "when"))),
				})
			}
		}
	}
	v.Decisions = decisionTexts(body)
	if NextStepsDecisionLed(body) {
		// A decision drawn as a row is a title over a supporting line: written
		// "Title — supporting line" or as an object {title, description}.
		for i, d := range v.Decisions {
			if title, detail, found := strings.Cut(d, " — "); found && strings.TrimSpace(title) != "" {
				v.Decisions[i] = strings.TrimSpace(title)
				v.DecisionDetails = append(v.DecisionDetails, strings.TrimSpace(detail))
			} else {
				v.DecisionDetails = append(v.DecisionDetails, "")
			}
		}
	}
	v.DecisionsLabel = labelField(body, "decisions_label")
	v.ActionsLabel = labelField(body, "actions_label")
	return v
}

func ptrString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// labelField reads a header label: nil when the key is absent, a pointer to
// the text (possibly empty, which hides the header) when it is a string.
func labelField(body map[string]any, key string) *string {
	raw, ok := body[key].(string)
	if !ok {
		return nil
	}
	raw = strings.TrimSpace(raw)
	return &raw
}

// nextStepsDecisionsLabel is the decisions header of a bulleted list: the
// authored label, or "Decisions requested" when none was written.
func nextStepsDecisionsLabel(v nextStepsValues) string {
	if v.DecisionsLabel != nil && *v.DecisionsLabel != "" {
		return *v.DecisionsLabel
	}
	return "Decisions requested"
}

// NextStepsPattern returns "next-steps" when the payload compiles to the
// pattern and "" when it degrades to bullets; explain and validation read it
// so neither promises a visual compile will not emit.
func NextStepsPattern(body map[string]any) string {
	if NextStepsDegradeReason(body) != "" {
		return ""
	}
	return "next-steps"
}

// NextStepsDegradeReason explains why a payload will not render as the
// next-steps pattern, or "" when it will.
func NextStepsDegradeReason(body map[string]any) string {
	v := nextStepsPayload(body)
	led := NextStepsDecisionLed(body)
	if len(v.Actions) == 0 && !led {
		return "no usable actions"
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return "the actions cannot be encoded as pattern values"
	}
	pattern := &deckinput.PatternInput{Name: "next-steps", Values: encoded}
	if o := nextStepsOverridesFor(body, v); o != (nextStepsOverrides{}) {
		pattern.Overrides, _ = json.Marshal(o)
	}
	if err := deckinput.ValidatePattern(pattern, patterns.Default()); err != nil {
		first := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
		return strings.TrimSpace(strings.TrimPrefix(first, "next-steps:"))
	}
	return ""
}

// UsableNextStepsActionCount returns how many actions and decisions survive
// extraction: either one is a usable closing.
func UsableNextStepsActionCount(body map[string]any) int {
	v := nextStepsPayload(body)
	return len(v.Actions) + len(v.Decisions)
}

// NextStepsDecisionLed reports whether the requested decisions are the slide's
// main element (go-slide-creator-v1yc5): the payload says lead: decisions, or
// it carries decisions and no more than one action, or at least as many
// decisions as actions, or more than the three the band holds. lead: actions
// keeps the actions-led slide. The actions then become a band under the
// decisions, and owner and date are optional.
func NextStepsDecisionLed(body map[string]any) bool {
	switch strField(body, "lead") {
	case "actions":
		return false
	case "decisions":
		return len(decisionTexts(body)) > 0
	}
	decisions := len(decisionTexts(body))
	if decisions == 0 {
		return false
	}
	actions := 0
	if raw, ok := firstList(body, nextStepsActionFields...); ok {
		actions = len(raw)
	}
	return actions < 2 || decisions >= actions || decisions > 3
}

// decisionTexts reads the decisions list as written.
func decisionTexts(body map[string]any) []string {
	for _, key := range nextStepsDecisionFields {
		if list, ok := stringList(body, key); ok {
			return list
		}
	}
	return nil
}

// NextStepsActionsField names the payload field the actions came from.
func NextStepsActionsField(body map[string]any) string {
	for _, key := range nextStepsActionFields {
		if _, ok := body[key]; ok {
			return key
		}
	}
	return "actions"
}

func NextStepsDecisionsField(body map[string]any) string {
	for _, key := range nextStepsDecisionFields {
		if _, ok := body[key]; ok {
			return key
		}
	}
	return "decisions"
}
