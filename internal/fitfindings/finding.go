// Package fitfindings holds the fit-finding engine: collectors that inspect an
// authored deck and report content overflow, density and review diagnostics as
// patterns.FitFinding values. It depends only on internal packages, never on
// cmd/json2pptx; anything the CLI or MCP layer owns is passed in by the caller.
package fitfindings

import "github.com/sebahrens/json2pptx/internal/patterns"

// LayoutReviewFinding builds a review_layout finding with the hint copied into
// params and the message.
func LayoutReviewFinding(code, path, action, hint string, params map[string]any) patterns.FitFinding {
	if params == nil {
		params = map[string]any{}
	}
	params["hint"] = hint
	return patterns.FitFinding{ValidationError: patterns.ValidationError{Code: code, Path: path, Message: hint, Fix: &patterns.FixSuggestion{Kind: "review_layout", Params: params}}, Action: action}
}
