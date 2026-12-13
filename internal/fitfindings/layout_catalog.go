package fitfindings

import (
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

const (
	// layoutZoneMinHeightPct and layoutZoneMinWidthPct are the smallest share
	// of the slide a layout's content zone may span before pattern content on
	// it is reported as not fitting the layout (go-slide-creator-73zsf).
	layoutZoneMinHeightPct = 25
	layoutZoneMinWidthPct  = 40
)

// CollectLayoutCatalogFindings reports slides whose explicit layout is a poor
// host for composed content: a deprecated layout (LAYOUT_DEPRECATED, info), a vertical-text layout
// (LAYOUT_VERTICAL_TEXT, info) or
// one whose title leaves a degenerate content zone
// (LAYOUT_GEOMETRY_UNSUITABLE, review). Slides without a layout_id are skipped:
// auto selection never picks a deprecated layout, and the author did not
// choose the geometry.
func CollectLayoutCatalogFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []patterns.FitFinding {
	if input == nil || len(layouts) == 0 {
		return nil
	}
	var findings []patterns.FitFinding
	for i := range input.Slides {
		slide := input.Slides[i]
		if slide.LayoutID == "" {
			continue
		}
		resolved := slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
		l := slideinfer.FindLayoutByID(layouts, resolved)
		if l == nil {
			continue
		}
		path := slidepath.Slide(i) + "/layout_id"
		if l.Hint != nil && l.Hint.Deprecated {
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path:    path,
					Code:    patterns.ErrCodeLayoutDeprecated,
					Message: fmt.Sprintf("slide %d: layout %q (%s) is marked deprecated by the template; auto selection never picks it", i+1, l.Name, l.ID),
				},
				Action: "info",
			})
		}
		if l.IsVerticalText() {
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path:    path,
					Code:    patterns.ErrCodeLayoutVerticalText,
					Message: fmt.Sprintf("slide %d: layout %q (%s) sets vertical text, so its title or body renders rotated; auto selection never picks it", i+1, l.Name, l.ID),
				},
				Action: "info",
			})
		}
		if slide.Pattern == nil && slide.Compose == nil && slide.ShapeGrid == nil {
			continue
		}
		geom := gridgeom.ResolveGridGeometry(slide, layouts, slideWidth, slideHeight)
		z := geom.Zone
		if z == nil || geom.VirtualUsed || z.SlideWidth <= 0 || z.SlideHeight <= 0 {
			continue
		}
		h, w := z.FooterTop-z.TitleBottom, z.RightEdge-z.LeftMargin
		if h*100 >= z.SlideHeight*layoutZoneMinHeightPct && w*100 >= z.SlideWidth*layoutZoneMinWidthPct {
			continue
		}
		areaIn := func(v int64) float64 { return math.Round(float64(max(v, 0))/types.EMUPerInch*10) / 10 }
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    path,
				Code:    patterns.ErrCodeLayoutGeometryUnsuitable,
				Message: fmt.Sprintf("slide %d: layout %q (%s) leaves a %.1fin x %.1fin content area around its title, too small for pattern content — use a layout with a top title such as blank-title", i+1, l.Name, l.ID, areaIn(w), areaIn(h)),
				Fix: &patterns.FixSuggestion{
					Kind: "swap_layout",
					Params: map[string]any{
						"layout_id": "blank-title",
						"area_in":   fmt.Sprintf("%.1f x %.1f", areaIn(w), areaIn(h)),
					},
				},
			},
			Action: "review",
		})
	}
	return findings
}
