package generator

import (
	"fmt"
	"math"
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
	slideNum := slideIndex + ctx.calculateStartingSlideNum()
	if ctx.pictureInk == nil {
		ctx.pictureInk = map[int]map[int]*inkRegion{}
	}
	ctx.pictureInk[slideNum] = map[int]*inkRegion{}
	judge := &pictureTextJudge{ctx: ctx, images: images, themeColors: themeColors, slideNum: slideNum, excluded: excluded, judged: judged, regions: ctx.pictureInk[slideNum],
		pageHex: func() string { return ctx.slidePageHex(spec, themeColors) }}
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
// picture overlaps it, with the part of the frame that lies on it. Text over
// two pictures is left to visual review.
func sampleOverlappedImages(images []nativeImageFrame, text types.BoundingBox) (imageRegion, types.BoundingBox, bool) {
	var hit *nativeImageFrame
	for i := range images {
		if NativeImageOverlapsText(types.PlaceholderInfo{Bounds: text}, []types.BoundingBox{images[i].bounds}) {
			if hit != nil {
				return imageRegion{}, types.BoundingBox{}, false
			}
			hit = &images[i]
		}
	}
	if hit == nil {
		return imageRegion{}, types.BoundingBox{}, false
	}
	return sampleImageUnderText(hit.path, hit.fit, hit.focal, hit.bounds, text)
}

// enforceTextContrastOverPictures runs the contrast pass on shapes whose text
// sits on a picture, against the mean colour of the pixels under each. The
// picture is an author-chosen background, so the fix snaps to the template
// palette (go-slide-creator-soa4b). A shape with an entry in regions also has to
// read across all of it: its ink is kept only if it does and is otherwise the
// one the planner verified (go-slide-creator-0bjr3).
func enforceTextContrastOverPictures(slide *slideXML, judged map[int]svggen.Color, regions map[int]*inkRegion, themeColors []types.ThemeColor, slideIndex int, override map[string]string, styles *template.InheritedTextStyles, grounded ...map[int]bool) []ContrastSwap {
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
		env := contrastEnv{bg: bg, bgHex: bg.Hex(), theme: themeColors, override: override, authorBackground: true, region: regions[i]}
		swaps = append(swaps, enforceTextContrastInShapeOver(shape, env, slideIndex)...)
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
		env.bg, env.bgHex, env.region = bg, bg.Hex(), regions[i]
		env.grounded = len(grounded) > 0 && grounded[0][i]
		swaps = append(swaps, enforceInheritedTextContrastExcept(slide, styles, env, slideIndex, only)...)
	}
	return swaps
}

// pageShare is the part of a text frame that is not over the picture, and the
// colour of the page there: ink over the picture must read on that too.
type pageShare struct {
	frac  float64
	color svggen.Color
}

// pageMajority is the share of a text frame off the picture above which the
// text is on the page, not on the picture: it keeps its page-colour judgement
// and gets no panel (go-slide-creator-f6zsy).
const pageMajority = 0.4

// pageNoticeable is the share of a frame on the picture below which the
// overlap is a sliver and not worth a finding.
const pageNoticeable = 0.1

// join is r with the page part of the frame added to it.
func (s pageShare) join(r imageRegion) imageRegion {
	if s.frac <= 0 {
		return r
	}
	mix := func(a, b uint8) uint8 { return uint8(math.Round((1-s.frac)*float64(a) + s.frac*float64(b))) }
	out := imageRegion{
		Mean:    svggen.Color{R: mix(r.Mean.R, s.color.R), G: mix(r.Mean.G, s.color.G), B: mix(r.Mean.B, s.color.B), A: 1},
		DarkLum: r.DarkLum, LightLum: r.LightLum,
	}
	if s.frac >= pageNoticeable {
		l := s.color.Luminance()
		out.DarkLum, out.LightLum = math.Min(out.DarkLum, l), math.Max(out.LightLum, l)
	}
	return out
}

// pictureTextJudge decides, text shape by text shape, what text over a picture
// is judged against (go-slide-creator-zpmwi, soa4b).
type pictureTextJudge struct {
	ctx         *singlePassContext
	images      []nativeImageFrame
	themeColors []types.ThemeColor
	slideNum    int
	pageHex     func() string
	excluded    map[int]bool
	judged      map[int]svggen.Color
	// regions are the pixel regions the ink written over each judged text must
	// read across.
	regions map[int]*inkRegion
	// seen lists the readable regions that no panel was planned for, so a panel
	// planned for a later text can still dim them.
	seen []judgedRegion
}

type judgedRegion struct {
	index  int
	bounds types.BoundingBox
	region imageRegion
	share  pageShare
}

// share is the part of the frame off the picture and the page colour there. The
// page colour is unknown on a layout that draws a picture: then the whole frame
// is taken as on the picture.
func (j *pictureTextJudge) share(bounds, overlap types.BoundingBox) pageShare {
	area := float64(bounds.Width) * float64(bounds.Height)
	if area <= 0 {
		return pageShare{}
	}
	off := 1 - float64(overlap.Width)*float64(overlap.Height)/area
	if off <= 0.02 {
		return pageShare{}
	}
	c, err := svggen.ParseColor(j.pageHex())
	if err != nil {
		return pageShare{}
	}
	return pageShare{frac: off, color: c}
}

// text judges one populated text frame that overlaps an authored picture.
// Text mostly off the picture stays on the page: page-colour judgement, no
// panel, and a review finding. Text mostly on it reads across the pixels under
// it plus whatever of the frame is off the picture: one ink that does is chosen
// against their mean; else a panel of the theme's own colour, over the part on
// the picture only, narrows what it must read across; only text on a picture no
// panel calms is judged against the mean and warned about. Pixels that cannot
// be read leave the text to visual review.
func (j *pictureTextJudge) text(index int, bounds types.BoundingBox, path, placeholderID string) {
	region, overlap, ok := sampleOverlappedImages(j.images, bounds)
	if !ok {
		j.excluded[index] = true
		j.ctx.emitFitFinding(NativeImageContrastFinding(path, placeholderID))
		return
	}
	if area := float64(bounds.Width) * float64(bounds.Height); area > 0 {
		on := float64(overlap.Width) * float64(overlap.Height) / area
		if 1-on > pageMajority {
			if on >= pageNoticeable {
				j.ctx.emitFitFinding(NativeImageContrastFinding(path, placeholderID))
			}
			return
		}
	}
	j.excluded[index] = true // the layout-background passes skip it
	share := j.share(bounds, overlap)
	joined := share.join(region)
	if inkReadsAcross(pickThemeTextColor(joined.Mean, j.themeColors, svggen.WCAGAANormal).Color, joined) {
		j.judged[index] = joined.Mean
		j.regions[index] = &inkRegion{imageRegion: joined}
		j.seen = append(j.seen, judgedRegion{index, bounds, region, share})
		return
	}
	if scrim, seenThrough, planned := planTextScrim(region, share, j.themeColors); planned {
		scrim.bounds = overlap
		j.ctx.addTextScrim(j.slideNum, scrim)
		j.ctx.emitFitFinding(nativeImageScrimFinding(path, placeholderID, scrim, joined))
		j.judged[index] = seenThrough.Mean
		j.regions[index] = &inkRegion{imageRegion: seenThrough, margin: scrimReadMargin}
		return
	}
	j.judged[index] = joined.Mean
	j.ctx.emitFitFinding(nativeImageMixedRegionFinding(path, placeholderID, joined))
}

// dimByPlannedScrims re-judges the text that sits under a panel planned for
// another text: its ink is chosen against the picture as seen through the panel.
func (j *pictureTextJudge) dimByPlannedScrims() {
	for _, s := range j.seen {
		region := s.region
		dimmed := false
		for _, p := range j.ctx.textScrims[j.slideNum] {
			if !boxesOverlap(s.bounds, p.bounds) {
				continue
			}
			if panel, err := svggen.ParseColor(p.hex); err == nil {
				region = scrimmedRegion(region, panel, p.alpha)
				dimmed = true
			}
		}
		if !dimmed {
			continue
		}
		joined := s.share.join(region)
		j.judged[s.index] = joined.Mean
		delete(j.regions, s.index)
		if inkReadsAcross(pickThemeTextColor(joined.Mean, j.themeColors, svggen.WCAGAANormal).Color, joined) {
			j.regions[s.index] = &inkRegion{imageRegion: joined}
		}
	}
}

func boxesOverlap(a, b types.BoundingBox) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// slidePageHex is the colour the slide shows where no picture is: its own
// background, else the layout's. Empty when the layout paints a picture there.
func (ctx *singlePassContext) slidePageHex(spec SlideSpec, themeColors []types.ThemeColor) string {
	if hex := EffectiveSlideBackgroundHex(spec.Background, themeColors); hex != "" {
		return hex
	}
	if ctx.templateIndex == nil && ctx.syntheticFiles[LayoutPath(spec.LayoutID)] == nil {
		return ""
	}
	layoutData, err := ctx.readLayoutFile(spec.LayoutID)
	if err != nil {
		return ""
	}
	return inheritedTemplateBackgroundHex(layoutData, ctx.masterXMLForLayout(spec.LayoutID), themeColors, ctx.slideWidth, ctx.slideHeight)
}
