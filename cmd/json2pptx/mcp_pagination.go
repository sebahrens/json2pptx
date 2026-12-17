package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// listFieldsParam is the canonical "fields" projection parameter accepted by
// the discovery tools (list_templates, list_patterns, list_icons). It picks
// between a slim default ("compact" — only the identity + the few fields an
// agent needs to choose) and the legacy full payload ("full"). Tools accept
// an empty / missing value for backward compatibility and emit a deprecation
// hint nudging callers to be explicit.
const (
	listFieldsCompact = "compact"
	listFieldsFull    = "full"
	// listFieldsNames is list_templates' smallest projection.
	listFieldsNames   = "names"
	listFieldsOmitted = "When fields is omitted, compact is used without a warning."
)

// listFieldsParam parses the optional "fields" argument. It returns the
// canonical mode (compact|full), whether the caller explicitly set it, and
// an error message tuple when the value is invalid.
func listFieldsParam(request mcp.CallToolRequest) (mode string, explicit bool, errField, errMsg string) {
	v, ok := request.GetArguments()["fields"]
	if !ok {
		return "", false, "", ""
	}
	s, ok := v.(string)
	if !ok {
		return "", false, "fields", "fields must be a string (compact|full)"
	}
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return "", false, "", ""
	}
	switch s {
	case listFieldsCompact, listFieldsFull:
		return s, true, "", ""
	default:
		return "", false, "fields", fmt.Sprintf("invalid fields %q: must be compact or full", s)
	}
}

// listFilterParam returns the optional "filter" argument, normalized to a
// lower-cased trimmed substring. Empty when not set.
func listFilterParam(request mcp.CallToolRequest) string {
	s, _ := request.RequireString("filter")
	return strings.ToLower(strings.TrimSpace(s))
}

// There is no "fields parameter omitted" hint: the default IS compact, so
// list_templates{} is cheap and there is nothing to warn about
// (go-slide-creator-dykl).

// Pagination defaults for MCP list-style tools. The opaque cursor is an
// integer-offset string; callers should treat it as opaque and pass it
// back verbatim on the next call.
const (
	paginationDefaultPageSize = 50
	paginationMaxPageSize     = 200
)

// templatePaginationParams enforces the integer schema while accepting integer
// strings and clamping out-of-range integers for existing callers.
func templatePaginationParams(request mcp.CallToolRequest) (int, int, string, string) {
	if value, has := request.GetArguments()["page_size"]; has {
		switch n := value.(type) {
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
				return 0, 0, "page_size", "page_size must be an integer"
			}
		case int, string:
		default:
			return 0, 0, "page_size", "page_size must be an integer"
		}
	}
	return paginationParams(request)
}

// paginationParams parses cursor and page_size from an MCP request.
// Returns offset (0 if absent), clamped pageSize, and an error message
// string for invalid input (empty when no error). An empty cursor maps
// to offset 0. page_size is clamped to [1, paginationMaxPageSize].
func paginationParams(request mcp.CallToolRequest) (offset, pageSize int, errField, errMsg string) {
	pageSize = paginationDefaultPageSize
	if v, ok := request.GetArguments()["page_size"]; ok {
		switch x := v.(type) {
		case float64:
			pageSize = int(min(max(x, 1), paginationMaxPageSize))
		case int:
			pageSize = x
		case string:
			if x != "" {
				n, err := strconv.Atoi(x)
				if err != nil {
					return 0, 0, "page_size", fmt.Sprintf("page_size must be an integer, got %q", x)
				}
				pageSize = n
			}
		}
	}
	if pageSize < 1 {
		pageSize = 1
	}
	if pageSize > paginationMaxPageSize {
		pageSize = paginationMaxPageSize
	}

	offset, errField, errMsg = paginationOffset(request)
	return offset, pageSize, errField, errMsg
}

func paginationOffset(request mcp.CallToolRequest) (int, string, string) {
	if c, err := request.RequireString("cursor"); err == nil && c != "" {
		n, parseErr := strconv.Atoi(c)
		if parseErr != nil || n < 0 {
			return 0, "cursor", fmt.Sprintf("invalid cursor %q: must be a non-negative integer string", c)
		}
		return n, "", ""
	}
	return 0, "", ""
}

func templatePageSize(description string) mcp.ToolOption {
	return mcp.WithNumber("page_size", mcp.Description(description), mcp.Min(1), mcp.Max(paginationMaxPageSize),
		func(schema map[string]any) { schema["type"] = "integer" })
}

// paginationSlice returns the [start, end) slice indices and the next
// cursor for a list of total items, given an offset and pageSize.
// nextCursor is "" when there is no next page.
func paginationSlice(total, offset, pageSize int) (start, end int, nextCursor string) {
	if offset >= total {
		return total, total, ""
	}
	start = offset
	end = offset + pageSize
	if end > total {
		end = total
	}
	if end < total {
		nextCursor = strconv.Itoa(end)
	}
	return start, end, nextCursor
}
