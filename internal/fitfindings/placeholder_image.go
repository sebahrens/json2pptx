package fitfindings

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// placeholderValueRe is a complete picture stand-in value; a pattern's text
// fields are scanned too, so only the exact form counts there.
var placeholderValueRe = regexp.MustCompile(`^placeholder:[a-z][a-z0-9-]{0,23}$`)

// CollectPlaceholderImageFindings raises the refuse-class PLACEHOLDER_IMAGE
// finding for every picture written as "placeholder:<name>" in the authored
// input, so validate -fit-report and MCP validate_input report a stand-in
// before anything is rendered, at the field the author wrote (a content item's
// image_value, a shape_grid image cell). Pattern and compose slides reach this
// walk already expanded to grids; their cell paths are rerooted by the caller
// like every other grid finding (go-slide-creator-k8u2t).
func CollectPlaceholderImageFindings(input *deckinput.PresentationInput) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	var findings []patterns.FitFinding
	for si, slide := range input.Slides {
		for ci, c := range slide.Content {
			if c.Type == "image" && c.ImageValue != nil && types.IsPlaceholderImage(c.ImageValue.Path) {
				findings = append(findings, patterns.PlaceholderImage(slidepath.ContentField(si, ci, "image_value"), c.ImageValue.Path))
			}
		}
		findings = append(findings, placeholderGridFindings(slide.ShapeGrid, slidepath.ShapeGrid(si))...)
		if slide.Pattern != nil && slide.ShapeGrid == nil {
			findings = append(findings, placeholderPatternFindings(slide.Pattern.Values, slidepath.SlideField(si, "pattern/values"))...)
		}
	}
	return findings
}

// placeholderPatternFindings walks a pattern's authored values for
// "placeholder:<name>" strings and addresses each at the value's JSON pointer
// (/slides/1/pattern/values/image), the field the generator reports too.
func placeholderPatternFindings(values json.RawMessage, base string) []patterns.FitFinding {
	if len(values) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(values, &v) != nil {
		return nil
	}
	var findings []patterns.FitFinding
	var walk func(node any, path string)
	walk = func(node any, path string) {
		switch t := node.(type) {
		case string:
			if placeholderValueRe.MatchString(t) {
				findings = append(findings, patterns.PlaceholderImage(path, t))
			}
		case []any:
			for i, e := range t {
				walk(e, fmt.Sprintf("%s/%d", path, i))
			}
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(t)) {
				walk(t[k], path+"/"+k)
			}
		}
	}
	walk(v, base)
	return findings
}

func placeholderGridFindings(grid *jsonschema.ShapeGridInput, base string) []patterns.FitFinding {
	if grid == nil {
		return nil
	}
	var findings []patterns.FitFinding
	for ri, row := range grid.Rows {
		for ci, cell := range row.Cells {
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", base, ri, ci)
			if cell.Image != nil && types.IsPlaceholderImage(cell.Image.Path) {
				findings = append(findings, patterns.PlaceholderImage(cellPath+"/image", cell.Image.Path))
			}
			findings = append(findings, placeholderGridFindings(cell.Grid, cellPath+"/grid")...)
		}
	}
	return findings
}
