package fitfindings

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// CollectChromeCollisionFindings reports template artwork that intrudes into
// a populated body placeholder. The renderer reserves tall side artwork, so
// this is a review signal that the authored content area was narrowed rather
// than a false claim that the final slide still overlaps.
func CollectChromeCollisionFindings(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth int64) []patterns.FitFinding {
	var findings []patterns.FitFinding
	for si, slide := range input.Slides {
		layout := findLayoutForSlide(&slide, layouts)
		if layout == nil {
			continue
		}
		for ci, content := range slide.Content {
			ph := findPlaceholderByID(content.PlaceholderID, layout.Placeholders)
			if ph == nil || (ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent && ph.Type != types.PlaceholderImage && ph.Type != types.PlaceholderChart && ph.Type != types.PlaceholderTable) {
				continue
			}
			for _, decor := range layout.DecorRegions {
				if !SideArtworkOverlaps(ph.Bounds, decor, slideWidth) {
					continue
				}
				findings = append(findings, patterns.FitFinding{
					ValidationError: patterns.ValidationError{
						Pattern: "template", Path: slidepath.ContentIndex(si, ci), Code: patterns.ErrCodeChromeCollision,
						Message: fmt.Sprintf("layout %q %s placeholder intersects %s artwork %q; review the template geometry (tall side artwork is reserved at render)", layout.Name, content.PlaceholderID, decor.Source, decor.Name),
						Fix:     chromeCollisionFix(layout, ph, decor, layouts, slideWidth),
					},
					Action: "review",
				})
				break // one finding per authored content item
			}
		}
	}
	return findings
}

// chromeCollisionFix names the instance: which placeholder of which layout
// meets which artwork, by how much and at which edge, and the layouts of this
// template whose same-role placeholder clears all side artwork
// (go-slide-creator-gpsyz). The agent's lever is the slide's layout.
func chromeCollisionFix(layout *types.LayoutMetadata, ph *types.PlaceholderInfo, decor types.DecorRegion, layouts []types.LayoutMetadata, slideWidth int64) *patterns.FixSuggestion {
	const emuPerIn = 914400.0
	left := max(ph.Bounds.X, decor.X)
	right := min(ph.Bounds.X+ph.Bounds.Width, decor.X+decor.Width)
	overlapIn := float64(right-left) / emuPerIn
	edge := "left"
	if decor.X+decor.Width/2 > ph.Bounds.X+ph.Bounds.Width/2 {
		edge = "right"
	}
	var clear []string
	for i := range layouts {
		if layouts[i].ID == layout.ID || len(clear) == 3 {
			continue
		}
		if layoutClearsSideArtwork(&layouts[i], ph.Type, slideWidth) {
			clear = append(clear, layouts[i].Name)
		}
	}
	hint := fmt.Sprintf("The %s placeholder of layout %q is %.1fin wide where it meets %s artwork %q on its %s edge: set this slide's layout to one whose body placeholder avoids that artwork", ph.ID, layout.Name, overlapIn, decor.Source, decor.Name, edge)
	if len(clear) > 0 {
		hint += fmt.Sprintf(" (for example %q)", clear)
	} else {
		hint += " (examine_template lists each layout's placeholders)"
	}
	return &patterns.FixSuggestion{Kind: "review_layout", Params: map[string]any{
		"hint": hint, "layout": layout.Name, "placeholder_id": ph.ID, "artwork": decor.Name, "overlap_in": overlapIn, "edge": edge,
	}}
}

// layoutClearsSideArtwork reports a layout that has a placeholder of type typ
// and none of its such placeholders meets any side artwork.
func layoutClearsSideArtwork(l *types.LayoutMetadata, typ types.PlaceholderType, slideWidth int64) bool {
	found := false
	for i := range l.Placeholders {
		ph := &l.Placeholders[i]
		if ph.Type != typ {
			continue
		}
		found = true
		for _, decor := range l.DecorRegions {
			if SideArtworkOverlaps(ph.Bounds, decor, slideWidth) {
				return false
			}
		}
	}
	return found
}

func SideArtworkOverlaps(bounds types.BoundingBox, decor types.DecorRegion, slideWidth int64) bool {
	return types.SideArtworkOverlaps(bounds, decor, slideWidth)
}
