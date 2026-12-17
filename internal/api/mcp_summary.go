package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// A current-protocol MCP client receives structuredContent for the complete result and
// this small text synopsis for hosts that still display only content blocks.
const maxMCPTextSummaryBytes = 1024

func mcpResponseText(ctx context.Context, data any) ([]byte, error) {
	if includeTextFallback(ctx) {
		return MarshalMCPResponse(ctx, data)
	}
	return compactMCPTextSummary(data)
}

func compactMCPTextSummary(data any) ([]byte, error) {
	full, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var object map[string]json.RawMessage
	if len(full) > 0 && full[0] == '{' {
		if err := json.Unmarshal(full, &object); err != nil {
			return nil, err
		}
	}
	if object == nil {
		var array []json.RawMessage
		if json.Unmarshal(full, &array) == nil && array != nil {
			return json.Marshal(map[string]any{"summary": fmt.Sprintf("%d item(s) in structuredContent", len(array))})
		}
		return json.Marshal(map[string]any{"summary": "Result in structuredContent"})
	}

	summary := make(map[string]any)
	addSummaryScalars(summary, object)
	addSummaryFindings(summary, object)
	addSummaryWorkflow(summary, object)
	addSummaryLoop(summary, object)
	addSummaryScore(summary, object)
	addSummaryCatalogs(summary, object)
	if len(summary) == 0 {
		addGenericSummary(summary, object)
	}
	addRequestedRead(summary, object)
	return fitMCPTextSummary(summary, object)
}

func addSummaryScalars(summary map[string]any, object map[string]json.RawMessage) {
	for _, key := range []string{"ok", "success", "valid", "publishable", "deterministic_ready", "error", "summary", "message", "pptx_path", "output_path", "path", "output_filename", "deck_id", "stored", "revision", "content_hash", "task"} {
		if raw, ok := object[key]; ok {
			limit := 120
			if key == "pptx_path" || key == "output_path" || key == "path" || key == "output_filename" {
				limit = 320
			}
			if value, ok := summaryScalarLimit(raw, limit); ok {
				summary[key] = value
			}
		}
	}
}

const readDetailHint = "Full result in structuredContent. Text-only stdio clients can start json2pptx mcp --text-fallback always."

// addRequestedRead includes a small explicitly requested result as a unit.
// A truncated spec or schema could be mistaken for a complete document.
func addRequestedRead(summary map[string]any, object map[string]json.RawMessage) {
	keys := requestedReadKeys(object)
	if len(keys) == 0 {
		return
	}
	for _, key := range keys {
		if raw, exists := object[key]; exists {
			summary[key] = raw
		}
	}
	if encoded, err := json.Marshal(summary); err == nil && len(encoded) <= maxMCPTextSummaryBytes {
		return
	}
	for _, key := range keys {
		delete(summary, key)
	}
	summary["read_detail_hint"] = readDetailHint
}

func requestedReadKeys(object map[string]json.RawMessage) []string {
	if string(object["subcommand"]) == `"validate_deck_spec"` {
		return presentReadKeys(object, "spec", "slide", "slide_ref", "revisions", "slides", "diff", "hits", "hit_count")
	}
	var kinds []map[string]json.RawMessage
	if json.Unmarshal(object["slide_kinds"], &kinds) == nil {
		for _, kind := range kinds {
			if len(kind["item_schema"]) > 0 || len(kind["item_schema_full"]) > 0 {
				return []string{"slide_kinds"}
			}
		}
	}
	return nil
}

func presentReadKeys(object map[string]json.RawMessage, keys ...string) []string {
	var present []string
	for _, key := range keys {
		if _, ok := object[key]; ok {
			present = append(present, key)
		}
	}
	return present
}

func addSummaryFindings(summary map[string]any, object map[string]json.RawMessage) {
	if raw, ok := object["next_tool_call"]; ok {
		if call := summaryNextToolCall(raw); call != nil {
			summary["next_tool_call"] = call
		}
	}
	// fit_findings is the generate_presentation list (go-slide-creator-csclk.128).
	for _, key := range []string{"findings", "diagnostics", "fit_findings"} {
		if raw, ok := object[key]; ok {
			if count, first := summaryFindings(raw); count >= 0 {
				summary[key+"_count"] = count
				if len(first) > 0 {
					summary[key] = first
				}
			}
		}
	}
}

func addSummaryWorkflow(summary map[string]any, object map[string]json.RawMessage) {
	if raw, ok := object["sequence"]; ok {
		if tools := summaryToolSequence(raw); len(tools) > 0 {
			summary["next_tools"] = tools
		}
	}
	if raw, ok := object["fast_path"]; ok {
		var path map[string]json.RawMessage
		if json.Unmarshal(raw, &path) == nil {
			if tool, ok := summaryScalar(path["tool"]); ok {
				summary["fast_path_tool"] = tool
			}
			if tools := summaryToolSequence(path["steps"]); len(tools) > 0 {
				summary["next_tools"] = tools
			}
		}
	}
}

// addSummaryTemplateConflict keeps the warning that a template argument
// overrode the spec's own meta.template: it sat only in structuredContent, so a
// host that shows the text block validated and rendered on the other template
// without a word.
func addSummaryTemplateConflict(summary map[string]any, object map[string]json.RawMessage) {
	var warnings []string
	if json.Unmarshal(object["warnings"], &warnings) != nil {
		return
	}
	for _, w := range warnings {
		if strings.Contains(w, "overrides meta.template") {
			summary["template_conflict"] = summaryString(w, 260)
			return
		}
	}
}

// addSummaryLoop keeps the fields a render/repair loop needs to take its next
// step on hosts that show only the text block: why the deck is not done, which
// slides to re-pull, and which fixes did not apply (go-slide-creator-z3pbp).
// content_hash (the submit_visual_review pptx_revision) is a scalar above.
func addSummaryLoop(summary map[string]any, object map[string]json.RawMessage) {
	addSummaryTemplateConflict(summary, object)
	var reasons []string
	if json.Unmarshal(object["blocking_reasons"], &reasons) == nil && len(reasons) > 0 {
		if len(reasons) > 3 {
			summary["blocking_reasons_count"] = len(reasons)
			reasons = reasons[:3]
		}
		summary["blocking_reasons"] = reasons
	}
	var changed []int
	if json.Unmarshal(object["changed_slides"], &changed) == nil && len(changed) > 0 {
		if len(changed) > 20 {
			changed = changed[:20]
		}
		summary["changed_slides"] = changed
	}
	var fixes []map[string]json.RawMessage
	if json.Unmarshal(object["applied_fixes"], &fixes) != nil {
		return
	}
	failed := make([]map[string]any, 0, 3)
	for _, fix := range fixes {
		if applied, ok := summaryScalar(fix["applied"]); !ok || applied != false || len(failed) == 3 {
			continue
		}
		entry := map[string]any{}
		for _, key := range []string{"kind", "code", "did_you_mean"} {
			if value, ok := summaryScalarLimit(fix[key], 60); ok {
				entry[key] = value
			}
		}
		if call := summaryNextToolCall(fix["next_tool_call"]); call != nil {
			entry["next_tool"] = call["tool"]
		}
		failed = append(failed, entry)
	}
	if len(failed) > 0 {
		summary["failed_fixes"] = failed
	}
}

// addSummaryScore carries the verdict a score_deck or render reader needs on a
// host that shows only the text block: the score, whether the gate passed with
// every reason in full, the deck-level roll-up of findings, and the three
// costliest findings with the points each cost (the same list the gate's
// reason names, with its fix there).
func addSummaryScore(summary map[string]any, object map[string]json.RawMessage) {
	if raw, ok := object["diagnostics_summary"]; ok {
		var counts map[string]int
		if json.Unmarshal(raw, &counts) == nil && len(counts) > 0 {
			summary["diagnostics_summary"] = counts
		}
	}
	scoreOwner := object
	if raw, ok := object["quality_summary"]; ok {
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw, &nested) == nil {
			scoreOwner = nested
		}
	}
	for _, key := range []string{"overall_score", "score"} {
		if value, ok := summaryScalar(scoreOwner[key]); ok {
			summary["score"] = value
			break
		}
	}
	var gate struct {
		Passed  bool     `json:"passed"`
		Reasons []string `json:"reasons"`
	}
	if json.Unmarshal(scoreOwner["quality_gate"], &gate) == nil && (gate.Passed || len(gate.Reasons) > 0) {
		summary["gate_passed"] = gate.Passed
		if len(gate.Reasons) > 0 {
			summary["gate_reasons"] = gate.Reasons
		}
	}
	if costly := summaryCostliest(object["per_slide"]); len(costly) > 0 {
		summary["costliest"] = costly
	}
}

// summaryCostliest lists the three findings that cost the most points in a
// score_deck per_slide list.
func summaryCostliest(raw json.RawMessage) []map[string]any {
	var slides []struct {
		Index    int `json:"index"`
		Findings []struct {
			Code   string `json:"code"`
			Points int    `json:"points"`
			Fix    *struct {
				Kind string `json:"kind"`
			} `json:"fix"`
		} `json:"findings"`
	}
	if json.Unmarshal(raw, &slides) != nil {
		return nil
	}
	var all []map[string]any
	for _, sl := range slides {
		for _, f := range sl.Findings {
			if f.Points > 0 {
				entry := map[string]any{"slide": sl.Index + 1, "code": f.Code, "points": f.Points}
				if f.Fix != nil && f.Fix.Kind != "" {
					entry["fix"] = f.Fix.Kind
				}
				all = append(all, entry)
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		pi, _ := all[i]["points"].(int)
		pj, _ := all[j]["points"].(int)
		return pi > pj
	})
	if len(all) > 3 {
		all = all[:3]
	}
	return all
}

func addSummaryCatalogs(summary map[string]any, object map[string]json.RawMessage) {
	for _, key := range []string{"slide_kinds", "templates", "patterns"} {
		if raw, ok := object[key]; ok {
			if count, names := summaryCatalogNames(raw); count >= 0 {
				summary[key+"_count"] = count
				if len(names) > 0 {
					summary[key+"_names"] = names
				}
			}
		}
	}
}

func addGenericSummary(summary map[string]any, object map[string]json.RawMessage) {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) > 4 {
		keys = keys[:4]
	}
	for _, key := range keys {
		if value, ok := summaryScalar(object[key]); ok {
			summary[key] = value
		}
	}
	if len(summary) == 0 {
		summary["fields"] = keys
	}
}

func fitMCPTextSummary(summary map[string]any, object map[string]json.RawMessage) ([]byte, error) {
	encoded, err := json.Marshal(summary)
	if err != nil {
		return nil, err
	}
	// If a result contains every optional field, preserve its status and the
	// first actionable finding before dropping lower-priority detail.
	for len(encoded) > maxMCPTextSummaryBytes {
		if !trimOneSummaryPart(summary, len(encoded)) {
			return minimalMCPTextSummary(object, summary)
		}
		encoded, err = json.Marshal(summary)
		if err != nil {
			return nil, err
		}
	}
	return encoded, nil
}

// trimOneSummaryPart drops or shortens the lowest-priority part of the summary
// and reports false when nothing is left to trim.
func trimOneSummaryPart(summary map[string]any, encodedLen int) bool {
	if findings, ok := summary["findings"].([]map[string]any); ok && len(findings) > 1 {
		summary["findings"] = findings[:len(findings)-1]
	} else if findings, ok := summary["diagnostics"].([]map[string]any); ok && len(findings) > 1 {
		summary["diagnostics"] = findings[:len(findings)-1]
	} else if findings, ok := summary["fit_findings"].([]map[string]any); ok && len(findings) > 1 {
		summary["fit_findings"] = findings[:len(findings)-1]
	} else if reasons, ok := summary["blocking_reasons"].([]string); ok && len(reasons) > 1 {
		summary["blocking_reasons"] = reasons[:len(reasons)-1]
	} else if failed, ok := summary["failed_fixes"].([]map[string]any); ok && len(failed) > 1 {
		summary["failed_fixes"] = failed[:len(failed)-1]
	} else if _, ok := summary["costliest"]; ok {
		delete(summary, "costliest")
	} else if _, ok := summary["next_tools"]; ok {
		delete(summary, "next_tools")
	} else if _, ok := summary["message"]; ok {
		delete(summary, "message")
	} else if _, ok := summary["template_conflict"]; ok && encodedLen > maxMCPTextSummaryBytes+200 {
		delete(summary, "template_conflict")
	} else if _, ok := summary["deck_id"]; ok {
		delete(summary, "deck_id")
	} else if names, ok := summary["slide_kinds_names"].([]string); ok && len(names) > 3 {
		summary["slide_kinds_names"] = names[:len(names)-1]
	} else if names, ok := summary["templates_names"].([]string); ok && len(names) > 3 {
		summary["templates_names"] = names[:len(names)-1]
	} else if names, ok := summary["patterns_names"].([]string); ok && len(names) > 3 {
		summary["patterns_names"] = names[:len(names)-1]
	} else {
		return false
	}
	return true
}

// The last-resort synopsis still preserves status and a usable recovery clue.
// It is deliberately built from a fixed small set of bounded fields, so the
// one-kilobyte cap cannot erase an error into a generic "see structured" line.
func minimalMCPTextSummary(object map[string]json.RawMessage, summary map[string]any) ([]byte, error) {
	minimal := minimalSummaryFields(object, summary)
	encoded, err := json.Marshal(minimal)
	if err != nil {
		return nil, err
	}
	for len(encoded) > maxMCPTextSummaryBytes {
		if !shrinkMinimalSummary(minimal) {
			break
		}
		encoded, err = json.Marshal(minimal)
		if err != nil {
			return nil, err
		}
	}
	return encoded, nil
}

// minimalSummaryFields picks the fixed small set of fields the last-resort
// synopsis keeps.
func minimalSummaryFields(object map[string]json.RawMessage, summary map[string]any) map[string]any {
	minimal := make(map[string]any)
	for _, key := range []string{"ok", "success", "valid", "publishable", "deterministic_ready", "deck_id", "stored", "revision", "content_hash", "score", "gate_passed", "diagnostics_summary", "read_detail_hint"} {
		if value, ok := summary[key]; ok {
			minimal[key] = value
		}
	}
	// Why the deck is not done comes before which finding came first: the
	// first blocking reason, whole.
	if reasons, ok := summary["blocking_reasons"].([]string); ok && len(reasons) > 0 && len(reasons[0]) <= 420 {
		minimal["blocking_reasons"] = reasons[:1]
	}
	for _, key := range []string{"error", "summary"} {
		if value, ok := summaryScalarLimit(object[key], 160); ok {
			minimal[key] = value
			break
		}
	}
	for _, key := range []string{"pptx_path", "output_path", "path", "output_filename"} {
		if value, ok := summaryScalarLimit(object[key], 320); ok {
			minimal[key] = value
			break
		}
	}
	for _, key := range []string{"findings", "diagnostics", "fit_findings"} {
		if findings, ok := summary[key].([]map[string]any); ok && len(findings) > 0 {
			first := make(map[string]any)
			for _, field := range []string{"code", "message"} {
				if value, ok := findings[0][field]; ok {
					first[field] = value
				}
			}
			minimal["first_finding"] = first
			break
		}
	}
	if call, ok := summary["next_tool_call"].(map[string]any); ok {
		minimal["next_tool_call"] = map[string]any{"tool": call["tool"]}
	}
	if len(minimal) == 0 {
		minimal["summary"] = "Result in structuredContent"
	}
	return minimal
}

// shrinkMinimalSummary removes or halves one part of the synopsis, least
// valuable first, and reports false when nothing is left to shrink.
func shrinkMinimalSummary(minimal map[string]any) bool {
	if first, ok := minimal["first_finding"].(map[string]any); ok {
		if _, exists := first["message"]; exists {
			delete(first, "message")
		} else {
			delete(minimal, "first_finding")
		}
		return true
	}
	if _, ok := minimal["blocking_reasons"]; ok {
		delete(minimal, "blocking_reasons")
		return true
	}
	if _, ok := minimal["next_tool_call"]; ok {
		delete(minimal, "next_tool_call")
		return true
	}
	for _, key := range []string{"pptx_path", "path", "output_filename", "error", "summary"} {
		if halveSummaryString(minimal, key) {
			return true
		}
	}
	return false
}

func halveSummaryString(summary map[string]any, key string) bool {
	value, ok := summary[key].(string)
	if !ok {
		return false
	}
	if len(value) <= 16 {
		delete(summary, key)
	} else {
		summary[key] = summaryString(value, len(value)/2)
	}
	return true
}

func summaryScalar(raw json.RawMessage) (any, bool) {
	return summaryScalarLimit(raw, 120)
}

func summaryScalarLimit(raw json.RawMessage, maxBytes int) (any, bool) {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return nil, false
	}
	switch v := value.(type) {
	case string:
		return summaryString(v, maxBytes), true
	case bool, float64:
		return v, true
	default:
		return nil, false
	}
}

func summaryString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	var truncated strings.Builder
	for _, r := range s {
		if truncated.Len()+utf8.RuneLen(r)+len("…") > maxBytes {
			break
		}
		truncated.WriteRune(r)
	}
	return truncated.String() + "…"
}

func summaryNextToolCall(raw json.RawMessage) map[string]any {
	var source map[string]json.RawMessage
	if json.Unmarshal(raw, &source) != nil {
		return nil
	}
	tool, ok := summaryScalar(source["tool"])
	if !ok {
		return nil
	}
	call := map[string]any{"tool": tool}
	if args, ok := source["args_template"]; ok && len(args) <= 220 {
		var decoded any
		if json.Unmarshal(args, &decoded) == nil {
			call["args_template"] = decoded
		}
	}
	return call
}

func summaryFindings(raw json.RawMessage) (int, []map[string]any) {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		var envelope map[string]json.RawMessage
		if json.Unmarshal(raw, &envelope) != nil {
			return -1, nil
		}
		return summaryFindings(envelope["findings"])
	}
	// Errors and warnings first: the three the text block shows are the ones
	// that ask for an edit, not the first three infos in list order.
	type entry struct {
		finding    map[string]any
		actionable bool
	}
	var entries []entry
	for _, item := range items {
		var source map[string]json.RawMessage
		if json.Unmarshal(item, &source) != nil {
			continue
		}
		finding, actionable := summaryFinding(source)
		if len(finding) > 0 {
			entries = append(entries, entry{finding, actionable})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].actionable && !entries[j].actionable })
	first := make([]map[string]any, 0, 3)
	for _, e := range entries {
		if len(first) == 3 {
			break
		}
		first = append(first, e.finding)
	}
	return len(items), first
}

// summaryFinding projects one finding for the text block. An error or warning
// keeps its whole message: it is cut nowhere, because the half after the cut is
// the remedy. An info is cut at a sentence boundary. The remedy a finding
// carries in fix or remediation travels beside the message.
// A finding's message is kept whole up to these sizes; an info is cut earlier,
// at a sentence boundary, because nothing in it asks for an edit.
const (
	summaryActionableBytes = 480
	summaryInfoBytes       = 160
)

func summaryFinding(source map[string]json.RawMessage) (map[string]any, bool) {
	finding := make(map[string]any)
	for _, key := range []string{"code", "path", "severity", "action"} {
		if value, ok := summaryScalar(source[key]); ok {
			finding[key] = value
		}
	}
	actionable := true
	if sev, _ := finding["severity"].(string); sev == "info" {
		actionable = false
	}
	if value, ok := summaryScalarLimit(source["message"], 1<<20); ok {
		if text, isText := value.(string); isText {
			limit := summaryActionableBytes
			if !actionable {
				limit = summaryInfoBytes
			}
			value = summaryAtBoundary(text, limit)
		}
		finding["message"] = value
	}
	if fix := summaryRemedy(source); fix != "" {
		finding["fix"] = fix
	}
	if call := summaryNextToolCall(source["next_tool_call"]); call != nil {
		finding["next_tool_call"] = call
	}
	return finding, actionable
}

// summaryRemedy names the repair a finding offers: the primary remediation
// action or the fix kind.
func summaryRemedy(source map[string]json.RawMessage) string {
	var remediation struct {
		Primary struct {
			Action string `json:"action"`
		} `json:"primary"`
	}
	if json.Unmarshal(source["remediation"], &remediation) == nil && remediation.Primary.Action != "" {
		return remediation.Primary.Action
	}
	var fix struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(source["fix"], &fix) == nil {
		return fix.Kind
	}
	return ""
}

// summaryAtBoundary shortens an informational message to maxBytes at the last
// sentence or clause boundary within the limit, so it never ends mid-phrase.
// A message with no boundary inside the limit is kept whole up to twice the
// limit and cut at its first boundary after that.
func summaryAtBoundary(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	best := -1
	for _, sep := range []string{". ", "; ", ": ", " \u2014 "} {
		if i := strings.LastIndex(s[:maxBytes], sep); i > best {
			best = i
		}
	}
	if best > 0 {
		return strings.TrimRight(s[:best], " ;:") + "."
	}
	if len(s) <= 2*maxBytes {
		return s
	}
	for _, sep := range []string{". ", "; ", ": "} {
		if i := strings.Index(s, sep); i > 0 && i <= 2*maxBytes {
			return s[:i] + "."
		}
	}
	// No boundary at all in a very long run of text: the only cut left.
	return summaryString(s, maxBytes)
}

func summaryToolSequence(raw json.RawMessage) []string {
	var items []map[string]json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	tools := make([]string, 0, 4)
	for _, item := range items {
		if len(tools) == 4 {
			break
		}
		if value, ok := summaryScalar(item["tool"]); ok {
			if tool, ok := value.(string); ok {
				tools = append(tools, tool)
			}
		}
	}
	return tools
}

func summaryCatalogNames(raw json.RawMessage) (int, []string) {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return -1, nil
	}
	names := make([]string, 0, 20)
	for _, item := range items {
		if len(names) == 20 {
			break
		}
		if value, ok := summaryScalar(item); ok {
			if name, ok := value.(string); ok {
				names = append(names, name)
				continue
			}
		}
		var entry map[string]json.RawMessage
		if json.Unmarshal(item, &entry) != nil {
			continue
		}
		for _, key := range []string{"kind", "name", "id"} {
			if value, ok := summaryScalar(entry[key]); ok {
				if name, ok := value.(string); ok {
					names = append(names, name)
					break
				}
			}
		}
	}
	return len(items), names
}
