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
					},
					Action: "review",
				})
				break // one finding per authored content item
			}
		}
	}
	return findings
}

func SideArtworkOverlaps(bounds types.BoundingBox, decor types.DecorRegion, slideWidth int64) bool {
	return types.SideArtworkOverlaps(bounds, decor, slideWidth)
}
