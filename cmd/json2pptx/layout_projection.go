// layout_projection.go holds the layout-level projection shared by
// examine_template and list_templates: a selector (layouts / tags /
// name_contains) and the fields:"index" row, so an agent can fetch one
// layout's detail, or an index of a 90-layout catalog, instead of the full
// 140-170 KB dump (go-slide-creator-iefpx).
package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/types"
)

// listFieldsIndex is the layout-index projection of examine_template and
// list_templates: id, name, tags and placeholder ids/types/idx per layout.
const listFieldsIndex = "index"

// layoutSelector narrows the layouts a response carries.
type layoutSelector struct {
	keys     map[string]bool // lower-cased ids or names
	tags     []string        // lower-cased; a layout matches when it has any
	contains string          // lower-cased substring of the layout name
}

// parseLayoutSelector reads the layouts, tags and name_contains arguments.
func parseLayoutSelector(request mcp.CallToolRequest) layoutSelector {
	args := request.GetArguments()
	var s layoutSelector
	for _, k := range layoutArgStrings(args["layouts"]) {
		if s.keys == nil {
			s.keys = map[string]bool{}
		}
		s.keys[strings.ToLower(k)] = true
	}
	for _, t := range layoutArgStrings(args["tags"]) {
		s.tags = append(s.tags, strings.ToLower(t))
	}
	if v, ok := args["name_contains"].(string); ok {
		s.contains = strings.ToLower(strings.TrimSpace(v))
	}
	return s
}

// layoutArgStrings accepts a JSON array of strings or one string.
func layoutArgStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case string:
		if s := strings.TrimSpace(x); s != "" {
			out = append(out, s)
		}
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		out = append(out, x...)
	}
	return out
}

func (s layoutSelector) active() bool {
	return len(s.keys) > 0 || len(s.tags) > 0 || s.contains != ""
}

// match reports whether a layout passes every given criterion.
func (s layoutSelector) match(id, name string, tags []string, alts ...string) bool {
	names := append([]string{name}, alts...)
	if len(s.keys) > 0 && !s.keys[strings.ToLower(id)] && !slices.ContainsFunc(names, func(n string) bool { return s.keys[strings.ToLower(n)] }) {
		return false
	}
	if s.contains != "" && !slices.ContainsFunc(names, func(n string) bool { return strings.Contains(strings.ToLower(n), s.contains) }) {
		return false
	}
	if len(s.tags) > 0 {
		found := false
		for _, t := range tags {
			for _, want := range s.tags {
				if strings.EqualFold(t, want) {
					found = true
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// layoutIndexEntry is one layout in the fields:"index" projection.
// Placeholders are "id:type:idx" strings to keep a 90-layout index small.
type layoutIndexEntry struct {
	ID string `json:"id"`
	// Name is the layout's description and id when its own name cannot label
	// it (see examine.LayoutReport.Name), else its name.
	Name          string   `json:"name"`
	OriginalName  string   `json:"original_name,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	CanonicalType string   `json:"canonical_type,omitempty"`
	Placeholders  []string `json:"placeholders,omitempty"`
}

func indexPlaceholder(id, typ string, idx int) string {
	return fmt.Sprintf("%s:%s:%d", id, typ, idx)
}

// indexFromReport projects an examine layout to its index row.
func indexFromReport(l *examine.LayoutReport) layoutIndexEntry {
	e := layoutIndexEntry{ID: l.ID, Name: l.Name, OriginalName: l.OriginalName, Tags: l.Tags, CanonicalType: l.CanonicalType}
	for _, p := range l.Placeholders {
		e.Placeholders = append(e.Placeholders, indexPlaceholder(p.ID, p.Type, p.Index))
	}
	return e
}

// indexFromMetadata projects a template-analysis layout to its index row.
func indexFromMetadata(l *types.LayoutMetadata, canonicalType string) layoutIndexEntry {
	e := layoutIndexEntry{ID: l.ID, Name: l.Name, Tags: l.Tags, CanonicalType: canonicalType}
	if layoutlabel.Described(l) {
		e.Name, e.OriginalName = layoutlabel.Label(l), l.Name
	}
	projected := examine.ProjectLayoutPlaceholders(l)
	for _, h := range examine.ReadingOrder(l.Placeholders) {
		p := projected[h.Index]
		e.Placeholders = append(e.Placeholders, indexPlaceholder(p.ID, p.Type, p.Index))
	}
	return e
}

// layoutPage describes the slice of layouts a paged response carries.
type layoutPage struct {
	Total      int    `json:"total"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// layoutAlts are the other spellings a layout selector matches a report layout
// by: the template's own name of a described layout and its aliases.
func layoutAlts(l *examine.LayoutReport) []string {
	alts := []string{l.OriginalName}
	if l.Catalog != nil {
		alts = append(alts, l.Catalog.Aliases...)
	}
	return alts
}

// metadataAlts is layoutAlts for a template-analysis layout.
func metadataAlts(l *types.LayoutMetadata) []string {
	alts := []string{l.Name}
	if l.Hint != nil {
		alts = append(alts, l.Hint.Aliases...)
	}
	return alts
}

// layoutShown is the name a listing shows for a layout: its description and id
// when its own name cannot label it (go-slide-creator-dgxkb), else its name.
func layoutShown(l *types.LayoutMetadata) string {
	if layoutlabel.Described(l) {
		return layoutlabel.Label(l)
	}
	return l.Name
}
