package generator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// NativeImageOverlapsText checks possible image coverage, not image pixels or
// contrast. Contain can leave whitespace inside a frame: a positive result
// requires visual review, not an assertion that the text is unreadable.
func NativeImageOverlapsText(text types.PlaceholderInfo, images []types.BoundingBox) bool {
	if opaquePlaceholderFill(text) {
		return false
	}
	a := text.Bounds
	if a.Width <= 0 || a.Height <= 0 {
		return false
	}
	for _, b := range images {
		if b.Width > 0 && b.Height > 0 && a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height {
			return true
		}
	}
	return false
}

func opaquePlaceholderFill(ph types.PlaceholderInfo) bool {
	if (!ph.FillSolid && !ph.FillGradient) || len(ph.FillStops) == 0 {
		return false
	}
	for _, stop := range ph.FillStops {
		if stop.Ref == "" || (stop.Mods.HasAlpha && stop.Mods.Alpha < 100000) {
			return false
		}
	}
	return true
}

func NativeImageContrastFinding(path, placeholderID string) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path, Code: patterns.ErrCodeTextOverImageUnverified,
			Message: fmt.Sprintf("text in placeholder %q overlaps an authored native picture frame without an opaque text fill; image coverage and colors require rendered visual review, so canvas contrast cannot verify or safely recolor this text", placeholderID),
			Fix: &patterns.FixSuggestion{Kind: "review", Params: map[string]any{
				"hint": "Use a layout with separate text and image regions for required diagrams/screenshots. For photos, inspect the actual pixels under the text. Do not dim or cover required source labels with a scrim.",
			}},
		},
		Action: "review",
	}
}

// nativeImageFrame is one authored native picture on a slide: its final frame
// and what is needed to read its pixels.
type nativeImageFrame struct {
	path   string
	fit    string
	focal  *types.ImageFocalPoint
	bounds types.BoundingBox
}

// nativeImageMixedRegionFinding is NativeImageContrastFinding for text whose
// picture pixels were read and no single ink reads across them: a real
// legibility problem, so a warning with the ways out (go-slide-creator-soa4b).
func nativeImageMixedRegionFinding(path, placeholderID string, r imageRegion) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path, Code: patterns.ErrCodeTextOverImageUnverified,
			Message: fmt.Sprintf("text in placeholder %q sits on a picture whose pixels under it run from dark to light (luminance %.2f to %.2f), so no single text colour reads across all of it", placeholderID, r.DarkLum, r.LightLum),
			Fix: &patterns.FixSuggestion{Kind: "review", Params: map[string]any{
				"hint": "Pick a layout that keeps the text on a plain panel or a calm part of the picture, or crop the photo so the area under the text is even.",
			}},
		},
		Action: "shrink_or_split",
	}
}

// nativeImageScrimFinding reports that a translucent panel was added under text
// whose picture pixels run from dark to light, so the ink reads (go-slide-
// creator-zpmwi). Info: the text is legible; the picture under the frame is dimmed.
func nativeImageScrimFinding(path, placeholderID string, s textScrim, r imageRegion) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path, Code: patterns.ErrCodeTextOverImageUnverified,
			Message: fmt.Sprintf("text in placeholder %q sits on a picture whose pixels under it run from dark to light (luminance %.2f to %.2f); a %s panel at %.0f%% opacity was added under it so one ink reads", placeholderID, r.DarkLum, r.LightLum, s.hex, s.alpha*100),
			Fix: &patterns.FixSuggestion{Kind: "review", Params: map[string]any{
				"scrim_color": s.hex, "scrim_alpha": s.alpha,
				"hint": "Accept the panel, or pick a layout that keeps the text on a calm part of the picture, or crop the photo so the area under the text is even.",
			}},
		},
		Action: "info",
	}
}

// nativeImageContrastExclusions uses the same resolved shapes and final frames
// as media insertion, including explicit image bounds. Only populated text is
// affected; image-only slides and unfilled picture placeholders are excluded.
//
// Text over a raster picture is not guessed at: the pixels under the text frame
// are read, and when one theme ink reads across them (large-text bar at the
// darkest and lightest tenth) the shape is judged against their mean colour
// like text on any other author-chosen background, so the contrast pass picks
// the ink; it is returned in judged (and excluded from the layout-background
// passes, which would judge it against the wrong canvas). Text over a picture that
// cannot be read (SVG, unreadable file) stays excluded and reported for visual
// review; text over pixels no ink reads across is excluded and reported as a
// warning (go-slide-creator-soa4b).
func (ctx *singlePassContext) nativeImageContrastExclusions(slide *slideXML, spec SlideSpec, slideIndex int, themeColors []types.ThemeColor) (excluded map[int]bool, judged map[int]svggen.Color) {
	excluded = map[int]bool{}
	judged = map[int]svggen.Color{}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	resolver := newPlaceholderResolver(shapes, spec.LayoutID)
	textClaims := textClaimedShapes(shapes, spec.Content, spec.LayoutID)
	visualClaims := map[int]int{}
	var images []nativeImageFrame
	var frames []types.BoundingBox
	for ci, item := range spec.Content {
		image, ok := item.Value.(ImageContent)
		if item.Type != ContentImage || !ok || strings.TrimSpace(image.Path) == "" || ValidateImageFit(image.Fit) != nil {
			continue
		}
		index, _, found, _ := resolveImageShape(resolver, shapes, item.PlaceholderID, textClaims, visualClaims)
		if found {
			visualClaims[index] = ci
			bounds := getPlaceholderBounds(&shapes[index], image.Bounds)
			images = append(images, nativeImageFrame{path: image.Path, fit: image.Fit, focal: image.FocalPoint, bounds: bounds})
			frames = append(frames, bounds)
		}
	}
	if len(images) == 0 {
		return excluded, judged
	}
	resolver = newPlaceholderResolver(shapes, spec.LayoutID)
	layout := ctx.profile.Layout(spec.LayoutID)
	judge := &pictureTextJudge{ctx: ctx, images: images, themeColors: themeColors, slideNum: slideIndex + ctx.calculateStartingSlideNum(), excluded: excluded, judged: judged}
	for ci, item := range spec.Content {
		if item.Type == ContentImage || item.Type == ContentDiagram || item.Type == ContentTable || !contentItemHasText(item) {
			continue
		}
		index, _, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if !found || !shapeHasText(&shapes[index]) {
			continue
		}
		ph := types.PlaceholderInfo{ID: item.PlaceholderID, Bounds: getPlaceholderBounds(&shapes[index], nil)}
		if layout != nil {
			for _, metadata := range layout.Placeholders {
				if metadata.ID == shapes[index].NonVisualProperties.ConnectionNonVisual.Name {
					ph.FillSolid, ph.FillGradient, ph.FillStops = metadata.FillSolid, metadata.FillGradient, metadata.FillStops
					break
				}
			}
		}
		if !NativeImageOverlapsText(ph, frames) || excluded[index] || judged[index] != (svggen.Color{}) {
			continue
		}
		judge.text(index, ph.Bounds, slidepath.ContentIndex(slideIndex, ci), item.PlaceholderID)
	}
	judge.dimByPlannedScrims()
	return excluded, judged
}

// sampleOverlappedImages reads the picture under text when exactly one
// picture overlaps it. Text over two pictures is left to visual review.
func sampleOverlappedImages(images []nativeImageFrame, text types.BoundingBox) (imageRegion, bool) {
	var hit *nativeImageFrame
	for i := range images {
		if NativeImageOverlapsText(types.PlaceholderInfo{Bounds: text}, []types.BoundingBox{images[i].bounds}) {
			if hit != nil {
				return imageRegion{}, false
			}
			hit = &images[i]
		}
	}
	if hit == nil {
		return imageRegion{}, false
	}
	return sampleImageUnderText(hit.path, hit.fit, hit.focal, hit.bounds, text)
}

// enforceTextContrastOverPictures runs the contrast pass on shapes whose text
// sits on a picture, against the mean colour of the pixels under each. The
// picture is an author-chosen background, so the fix snaps to the template
// palette (go-slide-creator-soa4b).
func enforceTextContrastOverPictures(slide *slideXML, judged map[int]svggen.Color, themeColors []types.ThemeColor, slideIndex int, override map[string]string, styles *template.InheritedTextStyles) []ContrastSwap {
	if slide == nil || len(judged) == 0 {
		return nil
	}
	others := map[int]bool{}
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		if _, ok := judged[i]; !ok {
			others[i] = true
		}
	}
	order := make([]int, 0, len(judged))
	for i := range judged {
		order = append(order, i)
	}
	slices.Sort(order)
	var swaps []ContrastSwap
	for _, i := range order {
		bg := judged[i]
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		swaps = append(swaps, enforceTextContrastInShape(shape, bg, bg.Hex(), themeColors, slideIndex, override, true)...)
	}
	env := contrastEnv{bg: svggen.Color{}, theme: themeColors, override: override, authorBackground: true}
	for _, i := range order {
		bg := judged[i]
		only := map[int]bool{}
		for k := range others {
			only[k] = true
		}
		for k := range judged {
			if k != i {
				only[k] = true
			}
		}
		env.bg, env.bgHex = bg, bg.Hex()
		swaps = append(swaps, enforceInheritedTextContrastExcept(slide, styles, env, slideIndex, only)...)
	}
	return swaps
}

// pictureTextJudge decides, text shape by text shape, what text over a picture
// is judged against (go-slide-creator-zpmwi, soa4b).
type pictureTextJudge struct {
	ctx         *singlePassContext
	images      []nativeImageFrame
	themeColors []types.ThemeColor
	slideNum    int
	excluded    map[int]bool
	judged      map[int]svggen.Color
	// seen lists the readable regions that no panel was planned for, so a panel
	// planned for a later text can still dim them.
	seen []judgedRegion
}

type judgedRegion struct {
	index  int
	bounds types.BoundingBox
	region imageRegion
}

// text judges one populated text frame that overlaps an authored picture.
// One ink that reads across the pixels under it is chosen against their mean.
// No such ink: a panel of the theme's own colour under the text narrows what it
// must read across, and only text on a picture no panel calms is judged against
// the mean and warned about. Pixels that cannot be read leave the text to
// visual review.
func (j *pictureTextJudge) text(index int, bounds types.BoundingBox, path, placeholderID string) {
	region, ok := sampleOverlappedImages(j.images, bounds)
	if !ok {
		j.excluded[index] = true
		j.ctx.emitFitFinding(NativeImageContrastFinding(path, placeholderID))
		return
	}
	j.excluded[index] = true // the layout-background passes skip it
	if inkReadsAcross(pickThemeTextColor(region.Mean, j.themeColors, svggen.WCAGAANormal).Color, region) {
		j.judged[index] = region.Mean
		j.seen = append(j.seen, judgedRegion{index, bounds, region})
		return
	}
	if scrim, seenThrough, planned := planTextScrim(region, j.themeColors); planned {
		scrim.bounds = bounds
		j.ctx.addTextScrim(j.slideNum, scrim)
		j.ctx.emitFitFinding(nativeImageScrimFinding(path, placeholderID, scrim, region))
		j.judged[index] = seenThrough.Mean
		return
	}
	j.judged[index] = region.Mean
	j.ctx.emitFitFinding(nativeImageMixedRegionFinding(path, placeholderID, region))
}

// dimByPlannedScrims re-judges the text that sits under a panel planned for
// another text: its ink is chosen against the picture as seen through the panel.
func (j *pictureTextJudge) dimByPlannedScrims() {
	for _, s := range j.seen {
		region := s.region
		for _, p := range j.ctx.textScrims[j.slideNum] {
			if !boxesOverlap(s.bounds, p.bounds) {
				continue
			}
			if panel, err := svggen.ParseColor(p.hex); err == nil {
				region = scrimmedRegion(region, panel, p.alpha)
			}
		}
		j.judged[s.index] = region.Mean
	}
}

func boxesOverlap(a, b types.BoundingBox) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}
