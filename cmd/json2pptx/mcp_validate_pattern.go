package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// patternWarningFieldRE extracts a pattern-relative cell path from a
// PostExpandWarnings message, such as card-grid's "cells[3].body".
var patternWarningFieldRE = regexp.MustCompile(`\b([a-z][a-z0-9_]*\[\d+\](?:\.[a-z][a-z0-9_]*)+)`)

// handleValidatePattern assesses the same input and template context as
// expand_pattern, but returns diagnostics rather than the expanded grid.
func (mc *mcpConfig) handleValidatePattern(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	reg := patterns.Default()
	pi, errResult := patternInputFromRequest("validate_pattern", request, reg, true)
	if errResult != nil {
		return errResult, nil
	}

	templateName, _ := request.RequireString("theme_template")
	expandCtx, boundsSource, err := resolveExpandContext(templateName, mc.templatesDir)
	if err != nil {
		return api.MCPSimpleError("TEMPLATE_NOT_FOUND", fmt.Sprintf("template %q: %v", templateName, err)), nil
	}

	ds := patternValidationDiagnostics(pi, expandCtx, boundsSource, reg)
	inputJSON, _ := json.Marshal(request.GetArguments())
	envelope := diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
		Subcommand:  "validate_pattern",
		Template:    templateName,
		InputSHA256: diagnostics.ComputeInputSHA256(inputJSON),
	}, ds)
	return mcpOK(ctx, envelope)
}

func patternValidationDiagnostics(pi *PatternInput, expandCtx patterns.ExpandContext, boundsSource string, reg *patterns.Registry) []diagnostics.Diagnostic {
	result, expandErr := buildPatternExpansionResult(pi, expandCtx, boundsSource, reg)
	var ds []diagnostics.Diagnostic
	if expandErr != nil {
		ds = patternInputDiagnostics(expandErr, "", "")
		if len(ds) == 0 {
			ds = diagnostics.FromJoinedError(expandErr, diagnostics.CodeValidationFailed)
		}
	} else {
		ds = patternExpansionDiagnostics(pi.Name, result)
	}
	return ds
}

// unknownPatternResult is the UNKNOWN_PATTERN tool error for name: a
// replace_value fix when the registry has a near match, use_one_of otherwise.
// withAllowed adds the full list of pattern names to the fix params.
func unknownPatternResult(reg *patterns.Registry, name string, withAllowed bool) *mcp.CallToolResult {
	var allowed []string
	if withAllowed {
		list := reg.List()
		allowed = make([]string, len(list))
		for i, p := range list {
			allowed[i] = p.Name()
		}
	}
	msg := fmt.Sprintf("unknown pattern %q", name)
	fix := &diagnostics.Fix{Kind: "use_one_of"}
	if withAllowed {
		fix.Params = map[string]any{"allowed": allowed}
	}
	if suggestion, ok := reg.Suggest(name); ok {
		msg += fmt.Sprintf("; did you mean %q?", suggestion)
		fix = &diagnostics.Fix{Kind: "replace_value", Params: map[string]any{"suggestion": suggestion}}
		if withAllowed {
			fix.Params["allowed"] = allowed
		}
	}
	return mcpParseErrorWithFix("UNKNOWN_PATTERN", "name", msg, fix)
}

// patternInputFromRequest parses the request shape shared by expand_pattern
// and validate_pattern: name, values and the optional overrides, cell_overrides,
// bounds and max_height_pct. strict (validate_pattern) also parses callout and
// rejects cell_overrides keys that are not integers; expand_pattern ignores
// callout and passes keys through.
func patternInputFromRequest(tool string, request mcp.CallToolRequest, reg *patterns.Registry, strict bool) (*PatternInput, *mcp.CallToolResult) {
	name, err := request.RequireString("name")
	if err != nil {
		return nil, argRequired(request, tool, "name", "string", "kpi-3up", nextCallListPatterns())
	}
	valuesStr, paramErr := objectParamAsJSON(request, "values")
	if paramErr != nil {
		return nil, paramErr
	}
	if valuesStr == "" {
		return nil, argRequired(request, tool, "values", "object", map[string]any{
			"items": []any{map[string]any{"label": "Revenue", "value": "$1.2M"}},
		}, nil)
	}
	if _, ok := reg.Get(name); !ok {
		return nil, unknownPatternResult(reg, name, false)
	}

	pi := &PatternInput{Name: name, Values: json.RawMessage(valuesStr)}
	fields := []string{"overrides", "cell_overrides", "bounds"}
	if strict {
		fields = []string{"overrides", "cell_overrides", "callout", "bounds"}
	}
	for _, field := range fields {
		raw, result := objectParamAsJSON(request, field)
		if result != nil {
			return nil, result
		}
		if raw == "" {
			continue
		}
		if result := applyPatternInputField(pi, tool, field, raw, strict); result != nil {
			return nil, result
		}
	}
	if raw, ok := request.GetArguments()["max_height_pct"]; ok && raw != nil {
		if pct, ok := raw.(float64); ok && pct > 0 {
			pi.MaxHeightPct = pct
		}
	}
	return pi, nil
}

// applyPatternInputField parses one optional object field of the request into
// pi, returning the tool error for a malformed value.
func applyPatternInputField(pi *PatternInput, tool, field, raw string, strict bool) *mcp.CallToolResult {
	switch field {
	case "overrides":
		pi.Overrides = json.RawMessage(raw)
	case "cell_overrides":
		if err := json.Unmarshal([]byte(raw), &pi.CellOverrides); err != nil {
			return argInvalidJSON(field, fmt.Sprintf("invalid %s JSON: %v", field, err), "object", nil, nil)
		}
		if !strict {
			return nil
		}
		for key := range pi.CellOverrides {
			if _, err := strconv.Atoi(key); err != nil {
				return argInvalidValue(tool, "INVALID_KEY", "cell_overrides."+key,
					fmt.Sprintf("cell_overrides key %q is not an integer", key), "integer", 0, nil)
			}
		}
	case "callout":
		var callout patterns.PatternCallout
		if err := json.Unmarshal([]byte(raw), &callout); err != nil {
			return argInvalidJSON(field, fmt.Sprintf("invalid %s JSON: %v", field, err), "object", nil, nil)
		}
		pi.Callout = &callout
	case "bounds":
		var bounds jsonschema.GridBoundsInput
		if err := json.Unmarshal([]byte(raw), &bounds); err != nil {
			return argInvalidJSON(field, fmt.Sprintf("invalid %s JSON: %v", field, err), "object", nil, nil)
		}
		pi.Bounds = &bounds
	}
	return nil
}

func patternExpansionDiagnostics(name string, result patternExpansionResult) []diagnostics.Diagnostic {
	var ds []diagnostics.Diagnostic
	for _, warning := range result.Warnings {
		match := patternWarningRE.FindStringSubmatch(warning)
		code, message := diagnostics.CodeValidationFailed, warning
		if len(match) == 3 {
			code, message = match[1], match[2]
		}
		path := "/values"
		if field := patternWarningFieldRE.FindStringSubmatch(message); len(field) == 2 {
			path += "/" + dottedPathToPointer(field[1])
		}
		severity := diagnostics.SeverityWarning
		if code == patterns.ErrCodeBodyTooLong || code == patterns.ErrCodeNodeLabelTooLong || code == patterns.ErrCodeTextExceedsShape || code == patterns.ErrCodeChartPlaceholderEmpty {
			severity = diagnostics.SeverityError
		}
		var fix *diagnostics.Fix
		if f := patternWarningFix(code); f != nil {
			fix = &diagnostics.Fix{Kind: f.Kind, Params: f.Params}
		}
		ds = append(ds, diagnostics.Diagnostic{
			Code: code, Message: message, Path: path, Severity: severity, Fix: fix,
			Details: map[string]any{"pattern": name},
		})
	}
	for _, warning := range result.DensityWarnings {
		var fix *diagnostics.Fix
		if warning.Fix != nil {
			fix = &diagnostics.Fix{Kind: warning.Fix.Kind, Params: warning.Fix.Params}
		}
		ds = append(ds, diagnostics.Diagnostic{
			Code: warning.Code, Message: warning.Message, Path: "/values",
			Severity: diagnostics.SeverityError, Fix: fix,
			Details: map[string]any{"pattern": name, "expanded_field": warning.Field},
		})
	}
	for _, warning := range result.CapacityWarnings {
		severity := diagnostics.SeverityInfo
		code := patterns.ErrCodeCellUnderfilled
		switch warning.Status {
		case "overflow":
			code = patterns.ErrCodeFitOverflow
			severity = diagnostics.SeverityError
		case "sparse_layout":
			code = patterns.ErrCodeSparseLayout
		case "density_class_divergence":
			code = patterns.ErrCodePatternUnderfilled
		case "underfilled_ink":
			code = patterns.ErrCodePatternUnderfilled
		}
		var nextToolCall *patterns.ToolCallSuggestion
		if warning.NextToolCall != nil {
			nextToolCall = warning.NextToolCall
		}
		message := fmt.Sprintf("cell %d is %s (%d characters, budget %d)", warning.CellIndex, warning.Status, warning.Actual, warning.Budget)
		details := map[string]any{"pattern": name, "cell_index": warning.CellIndex, "cell_field": warning.Field, "status": warning.Status, "actual_chars": warning.Actual, "budget_chars": warning.Budget}
		if warning.Status == "underfilled_ink" {
			message = fmt.Sprintf("pattern ink fills %d%% of its height (review below %d%%)", warning.Actual, warning.Budget)
			details = map[string]any{"pattern": name, "status": warning.Status, "ink_height_pct": warning.Actual, "threshold_pct": warning.Budget}
		}
		ds = append(ds, diagnostics.Diagnostic{
			Code: code, Message: message,
			Path: "/values", Severity: severity, NextToolCall: nextToolCall,
			Details: details,
		})
	}
	return ds
}
