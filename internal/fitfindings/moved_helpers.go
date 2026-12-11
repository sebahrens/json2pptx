package fitfindings

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Small helpers the collectors share with cmd/json2pptx; they moved here with
// the collectors so cmd calls them through its fit_shims.go names.

// HasNestedCellPattern reports whether any cell of grid (or of a grid nested in
// one) carries a pattern block.
func HasNestedCellPattern(grid *jsonschema.ShapeGridInput) bool {
	if grid == nil {
		return false
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil && (len(cell.Pattern) > 0 || HasNestedCellPattern(cell.Grid)) {
				return true
			}
		}
	}
	return false
}

// ResolvePatternBounds returns a GridBoundsInput from PatternInput's bounds
// fields, applying the max_height_pct convenience alias. Returns nil if no
// bounds override was specified.
func ResolvePatternBounds(p *PatternInput) (*jsonschema.GridBoundsInput, bool) {
	if p.Bounds != nil {
		// Explicit bounds take priority — use as-is.
		return p.Bounds, false
	}
	if p.Name == "image-hero" && p.MaxHeightPct == 0 {
		return &jsonschema.GridBoundsInput{Width: 100, Height: 100}, false
	}
	if p.MaxHeightPct > 0 && p.MaxHeightPct < 100 {
		// Convenience alias: constrain height while preserving full width.
		// X/Y/Width default to the layout content area (0,0 = top-left of layout).
		return &jsonschema.GridBoundsInput{
			X:      0,
			Y:      0,
			Width:  100,
			Height: p.MaxHeightPct,
		}, true
	}
	return nil, false
}

// NormalizeColor normalizes a color string for comparison by lowercasing and
// stripping leading "#".
func NormalizeColor(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	c = strings.TrimPrefix(c, "#")
	return c
}

// ResolveColorRefToHexMapped normalizes a color reference (scheme name,
// "#RRGGBB", or bare "RRGGBB") to a "#RRGGBB" string, applying the slide
// master's <p:clrMap> to scheme names (nil = identity; go-slide-creator-xuqbu).
// Returns empty for "none" / empty.
func ResolveColorRefToHexMapped(s string, themeColors []types.ThemeColor, clrMap map[string]string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "none") {
		return ""
	}
	if strings.HasPrefix(s, "#") {
		return s
	}
	if hex, ok := types.ThemeColorHex(s, themeColors, clrMap); ok {
		return hex
	}
	// Bare hex without '#'.
	if len(s) == 6 || len(s) == 8 {
		return "#" + s
	}
	return ""
}

// CloneDiagramSpecForCell returns a shallow clone of spec with an independent
// Style so callers can mutate render-time fields (Style.ThemeColors,
// Style.DataPalette, Width, Height) without altering the caller's struct.
// Data/Warnings slices are shared by reference because they are read-only
// inside the cell rendering path.
func CloneDiagramSpecForCell(spec *types.DiagramSpec) *types.DiagramSpec {
	specCopy := *spec
	if spec.Style != nil {
		styleCopy := *spec.Style
		specCopy.Style = &styleCopy
	} else {
		specCopy.Style = &types.DiagramStyle{}
	}
	return &specCopy
}

// ValueMatch is one pattern-values string that matches a cell's text.
type ValueMatch struct {
	Path  string // dotted/indexed path within pattern.values
	Value string
}

// FindValueStrings returns every string in a pattern-values tree equal to want
// (after trimming), with its path.
func FindValueStrings(v any, path, want string) []ValueMatch {
	var out []ValueMatch
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == want {
			out = append(out, ValueMatch{Path: path, Value: t})
		}
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			next := k
			if path != "" {
				next = path + "." + k
			}
			out = append(out, FindValueStrings(t[k], next, want)...)
		}
	case []any:
		for i, e := range t {
			out = append(out, FindValueStrings(e, fmt.Sprintf("%s[%d]", path, i), want)...)
		}
	}
	return out
}

// SlideSectionIndices is shared by rendering and preflight pattern expansion;
// section-keyed accents must not depend on which path asks for the slide.
func SlideSectionIndices(slides []deckinput.SlideInput, layouts []types.LayoutMetadata) []int {
	indices := make([]int, len(slides))
	section := 0
	for i := range slides {
		if i > 0 && slideinfer.IsSectionSlideInput(slides[i], layouts) {
			section++
		}
		indices[i] = section
	}
	return indices
}

// DeclaredFindingAction returns the action a finding code declares in the
// finding-meta registry, or "review" when the code has no entry. An emitter that
// has no better information should use it rather than picking an action, so one
// code means one severity wherever it is raised (go-slide-creator-7xyy).
func DeclaredFindingAction(code string) string {
	if meta, ok := patterns.GetFindingMeta(code); ok && meta.Severity != "" {
		return meta.Severity
	}
	return "review"
}

// ResolvedCellPath is the JSON pointer of a resolved cell under base (a grid's
// path), by its resolved row and column: the cell itself, or the layer of it
// the entry stands for (".../cells/<c>/layers/<i>").
func ResolvedCellPath(base string, rc shapegrid.ResolvedCell) string {
	return fmt.Sprintf("%s/rows/%d/cells/%d%s", base, rc.RowIdx, rc.ColIdx, rc.PathSuffix())
}
