package slides

import (
	"regexp"
	"strings"
)

// A package of approvals is not a set of competing options
// (go-slide-creator-uc919).
//
// A decision slide either asks the room to choose among alternatives (one wins,
// and carries the Recommended badge) or to approve a package: complementary
// resolutions that are all required, none preferred over another. The kind has
// one payload for both, so the engine tells them apart from what the author
// wrote: the title and the ask, and the verbs the options open with. A package
// renders with equal status: no option carries winner styling, and the ask
// band is the author's own sentence.

// decisionPackageCue marks a title or an ask that requests several approvals
// together. It is the strong cue: it overrides a recommended mark, which an
// agent tends to put on one of the resolutions out of habit.
var decisionPackageCue = regexp.MustCompile(`(?i)\b(?:resolutions?|approvals? (?:requested|sought|required|needed)|approve (?:all|each|both|the following|these|the package|the three|the four|the two)|(?:all|both|each of the) (?:two|three|four|five|six)? ?(?:resolutions|approvals|items|decisions|asks)|as a package|(?:three|four|five|two) (?:resolutions|approvals|decisions) (?:are )?(?:requested|required|needed))\b`)

// decisionAlternativeCue marks a title or an ask that asks for a choice.
var decisionAlternativeCue = regexp.MustCompile(`(?i)\b(?:which (?:option|path|route|approach)|choose|select between|either|alternatives?|versus|vs\.?|option [a-z0-9]\b|one of (?:the|these))\b`)

// decisionApprovalVerbs are the verbs a resolution opens with.
var decisionApprovalVerbs = map[string]bool{
	"approve": true, "authorise": true, "authorize": true, "endorse": true, "ratify": true,
	"adopt": true, "confirm": true, "appoint": true, "delegate": true, "sanction": true,
	"accept": true, "note": true, "mandate": true, "grant": true, "commission": true,
	"release": true, "establish": true, "constitute": true,
}

// DecisionIsPackage reports whether a decision slide asks for a package of
// approvals rather than a choice among alternatives. A real alternative set
// keeps its recommended option.
func DecisionIsPackage(body map[string]any, title string) bool {
	options := DecisionOptions(body)
	if len(options) < 2 {
		return false
	}
	asked := title + " " + strField(body, "recommendation") + " " + strField(body, "takeaway")
	if decisionAlternativeCue.MatchString(asked) {
		return false
	}
	if decisionPackageCue.MatchString(asked) {
		return true
	}
	// Without a cue in the title or the ask, every option opening with an
	// approval verb and none marked recommended is a package.
	if len(decisionRecommendedLabels(options)) > 0 {
		return false
	}
	for _, o := range options {
		first, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(o.Label)), " ")
		if !decisionApprovalVerbs[strings.Trim(first, ".,:;")] {
			return false
		}
	}
	return true
}

// decisionOptionsFor resolves the slide's options as it draws them: a package
// carries no recommended mark on any of them.
func decisionOptionsFor(in Input) []decisionOption {
	options := DecisionOptions(in.Body)
	if !DecisionIsPackage(in.Body, in.Title) {
		return options
	}
	out := make([]decisionOption, len(options))
	copy(out, options)
	for i := range out {
		out[i].Recommended = false
	}
	return out
}
