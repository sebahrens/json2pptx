package fitfindings

import (
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

type nativeLayoutReviewStats struct {
	body, caption, title float64
	visuals              int
	visualPath           string
	visualArea           float64
}

func CollectNativeLayoutReviewFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, w, h int64) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	predicted := PredictSlideLayouts(input, layouts)
	var out []patterns.FitFinding
	for si, slide := range input.Slides {
		if !SlideCarriesArgument(slide, layouts...) || si >= len(predicted) || predicted[si] == nil {
			continue
		}
		out = append(out, nativeSlideLayoutReview(si, slide, predicted[si], layouts, w, h)...)
	}
	return out
}

func nativeSlideLayoutReview(si int, slide deckinput.SlideInput, layout *types.LayoutMetadata, layouts []types.LayoutMetadata, w, h int64) []patterns.FitFinding {
	var stats nativeLayoutReviewStats
	var out []patterns.FitFinding
	for ci := range slide.Content {
		item := &slide.Content[ci]
		ph := slideinfer.FindPlaceholderByID(item.PlaceholderID, layout.Placeholders)
		if ph == nil {
			continue
		}
		path := slidepath.ContentIndex(si, ci)
		if ph.Type == types.PlaceholderTitle || slideinfer.IsTitlePlaceholderID(item.PlaceholderID) {
			size, finding := nativeTitleLayoutReview(item, ph, path, generator.IsSideTitle(layout))
			stats.title = size
			if finding != nil {
				out = append(out, *finding)
			}
			continue
		}
		stats.record(item, ph, path)
	}
	if stats.title > 0 && stats.body > 0 && stats.title <= stats.body+2 || stats.caption > 0 && stats.body > 0 && stats.caption >= stats.body {
		out = append(out, LayoutReviewFinding(patterns.ErrCodeTypeHierarchyFlat, slidepath.Slide(si), "review", fmt.Sprintf("The resolved type hierarchy is flat or inverted (title %.0fpt, body %.0fpt, caption %.0fpt) on layout %q: use a layout whose title is at least %.0fpt, or shorten the body so it renders smaller; captions must stay below body.", stats.title, stats.body, stats.caption, layout.ID, stats.body+3), map[string]any{"title_pt": stats.title, "body_pt": stats.body, "caption_pt": stats.caption, "template_layout": layout.ID}))
	}
	if stats.visuals == 1 && slide.ShapeGrid == nil && slide.Pattern == nil && slide.Compose == nil {
		geom := gridgeom.ResolveGridGeometry(slide, layouts, w, h)
		safe := gridgeom.ContentRelativeBoundsBase(geom.OverrideBounds, geom.Zone, w, h)
		area := float64(safe.CX) * float64(safe.CY)
		if area > 0 && stats.visualArea/area < 0.35 {
			out = append(out, LayoutReviewFinding(patterns.ErrCodeExhibitTooSmall, stats.visualPath, "review", fmt.Sprintf("The evidence visual occupies %.0f%% of the content area; enlarge it or give it a dedicated slide.", 100*stats.visualArea/area), map[string]any{"visual_area_share": stats.visualArea / area, "min_area_share": 0.35}))
		}
	}
	return out
}

func (s *nativeLayoutReviewStats) record(item *deckinput.ContentInput, ph *types.PlaceholderInfo, path string) {
	switch item.Type {
	case "image", "chart", "diagram":
		s.visuals++
		s.visualPath = path
		s.visualArea = float64(ph.Bounds.Width) * float64(ph.Bounds.Height)
	}
	switch item.Type {
	case "text", "bullets", "body_and_bullets", "bullet_groups":
	default:
		return
	}
	if types.IsNonBodyTextRole(ph.Role) {
		return // a display numeral is not body text (go-slide-creator-fp84f)
	}
	size := float64(ph.FontSize) / 100
	if item.FontSize != nil && *item.FontSize > 0 {
		size = *item.FontSize
	}
	if strings.Contains(item.PlaceholderID, "caption") || strings.Contains(item.PlaceholderID, "sublabel") {
		s.caption = math.Max(s.caption, size)
	} else if strings.HasPrefix(item.PlaceholderID, "body") {
		s.body = math.Max(s.body, size)
	}
}

func nativeTitleLayoutReview(item *deckinput.ContentInput, ph *types.PlaceholderInfo, path string, sideTitle bool) (float64, *patterns.FitFinding) {
	text := strings.Join(ExtractContentParagraphs(item), " ")
	if text == "" {
		return 0, nil
	}
	effective := AuthoredTitlePlaceholder(ph, item)
	measurement := MeasureTitleInPlaceholder(text, effective)
	size := float64(measurement.RenderedSizeHPt(effective.FontSize)) / 100
	m := NewGeomMeasurer(&types.ThemeInfo{BodyFont: ph.FontFamily})
	if effective.TextCaps {
		text = strings.ToUpper(text)
	}
	// The usable width is the box less the title's own insets (a layout with
	// lIns/rIns 0 gives the text the whole box), and the weight is the one
	// generation writes: ph.TextBold is already regular where generation forces
	// b="0" on the layout's lstStyle (template.applyInheritedTitleText), so
	// the measure is the render's (go-slide-creator-io1nm, 7iznd: nine
	// one-line iowa-32 titles were reported, a lone word on a bold tracked title
	// was not).
	width := float64(ph.Bounds.Width-2*ph.TextInsetLeftEMU) / types.EMUPerPoint
	// The title's letter spacing (spc) widens every glyph: a 3pt tracking
	// moves a wrap that the bare face widths put a word later.
	para := GeomParagraph{Text: text, SizePt: size, Bold: effective.TextBold, TrackingPt: float64(ph.CharSpacingHPt) / 100}
	reason := HeadingOrphanReason(m, para, width)
	if measurement.OK {
		// With the title's own metrics a one-word last line is judged on the
		// title generation writes: its measure, and no finding when its line
		// balancing repairs it.
		if widow, balanced, ok := generator.PredictTitleWidow(measurement.input, measurement.result); ok {
			if reason == "A heading ends with one word on its final line" {
				reason = ""
			}
			if widow && !balanced && reason == "" {
				reason = "A heading ends with one word on its final line"
			}
		}
	}
	// A title in a rail column wraps down it by design, a few words a line: a
	// short last line there is the column's rhythm, not an orphan. A number
	// parted from its unit still is one.
	if sideTitle && reason == "A heading ends with one word on its final line" {
		reason = ""
	}
	if reason == "" {
		return size, nil
	}
	hint := reason + "; rewrite the title or keep number/unit pairs together with a non-breaking space."
	var params map[string]any
	if !effective.TextCaps {
		// One step an agent can apply: the title with the non-breaking space
		// already where the wrap went wrong (verified to repair the wrap).
		if fixed := HeadingOrphanSuggestion(m, para, width); fixed != "" {
			params = map[string]any{"suggested_title": fixed}
			hint = reason + "; set the title to the suggested_title param (a non-breaking space joins the words), or rewrite it."
		}
	}
	f := LayoutReviewFinding(patterns.ErrCodeTitleOrphan, path, "info", hint, params)
	return size, &f
}
