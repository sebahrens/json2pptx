package generator

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

const (
	sectionLineInsetH int64 = 91440
	sectionLineInsetV int64 = 45720
	sectionLineGap    int64 = 101600 // 8pt
)

// fittingSectionLeadSlot keeps the layout's typography when the whole
// question fits in its unoccupied lead slot.
func (ctx *singlePassContext) fittingSectionLeadSlot(slide *slideXML, spec SlideSpec) string {
	if spec.SectionLine == "" {
		return ""
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	id := sectionLeadSlot(shapes)
	if id == "" {
		return ""
	}
	resolver := newPlaceholderResolver(shapes, spec.LayoutID)
	i, ok := resolver.Resolve(id)
	if !ok {
		return ""
	}
	for _, item := range spec.Content {
		if target, _, ok := resolver.ResolveWithFallback(item.PlaceholderID); ok && target == i {
			return ""
		}
	}
	s := &shapes[i]
	r := sectionShapeRect(*s.ShapeProperties.Transform)
	size := extractFontSizeFromShape(s)
	if size <= 0 {
		if layout, err := ctx.readLayoutFile(spec.LayoutID); err == nil {
			ph := s.NonVisualProperties.NvPr.Placeholder
			size = ctx.inheritedTextStylesForLayout(spec.LayoutID, layout).Level(ph.Type, ph.Index, 1).SizeHundredthsPt
		}
	}
	if size > maxLeadHPt {
		return ""
	}
	if size <= 0 {
		size = framedHPt(2400, ctx.slideFrameScale())
	}
	insetH, insetV := 2*sectionLineInsetH, 2*sectionLineInsetV
	if body := s.TextBody.BodyProperties; body != nil {
		insetH = sectionInset(body.LIns, sectionLineInsetH) + sectionInset(body.RIns, sectionLineInsetH)
		insetV = sectionInset(body.TIns, sectionLineInsetV) + sectionInset(body.BIns, sectionLineInsetV)
	}
	font := cmp.Or(extractFontNameFromShape(s), ctx.themeForLayout(spec.LayoutID).bodyFont)
	h := sectionQuestionHeight(spec.SectionLine, font, size, r.CX, insetH, insetV)
	if h <= 0 || h > r.CY || !sectionRectClear(ctx.sectionQuestionCanvas(), r, ctx.sectionQuestionObstacles(shapes, spec, -1)) {
		return ""
	}
	return id
}

func sectionInset(v *int64, fallback int64) int64 {
	if v != nil {
		return *v
	}
	return fallback
}

// reserveSectionLine plans the question and reserves title height before
// placeholder autofit runs. If the question cannot share the title column,
// use adjacent safe space and keep the title and numeral frames.
func (ctx *singlePassContext) reserveSectionLine(slide *slideXML, spec SlideSpec, slideNum, slideIndex int) []string {
	if spec.SectionLine == "" {
		return nil
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	for i := range shapes {
		title := &shapes[i]
		if isTitleShape(title) && title.ShapeProperties.Transform != nil {
			if ctx.planSectionQuestion(shapes, i, spec, slideNum, slideIndex) {
				return nil
			}
			break
		}
	}
	reason := "the divider has no clear room for the question at a readable size. Shorten the question or choose a section divider with more room"
	f := patterns.ContentDropped(slidepath.SlideField(slideIndex, "section_line"), "section question", reason)
	f.Action = "refuse"
	ctx.emitFitFinding(f)
	return []string{"section line dropped: " + reason}
}

func (ctx *singlePassContext) planSectionQuestion(shapes []shapeXML, titleIdx int, spec SlideSpec, slideNum, slideIndex int) bool {
	title := &shapes[titleIdx]
	box := *title.ShapeProperties.Transform
	titleRect := sectionShapeRect(box)
	size := framedHPt(2400, ctx.slideFrameScale())
	font := ctx.themeForLayout(spec.LayoutID).bodyFont
	heightAt := func(width int64) int64 {
		return sectionQuestionHeight(spec.SectionLine, font, size, width, 2*sectionLineInsetH, 2*sectionLineInsetV)
	}
	canvas := ctx.sectionQuestionCanvas()
	obstacles := ctx.sectionQuestionObstacles(shapes, spec, titleIdx)
	align := eyebrowAlignment(title, ctx.masterXMLForLayout(spec.LayoutID))
	// A numeral box that clips the title column's edge narrows the question
	// rather than sending it elsewhere on the page.
	width := sectionColumnWidth(titleRect, obstacles)
	h := heightAt(width)
	r := pptx.RectEmu{X: titleRect.X, Y: titleRect.Y + titleRect.CY - h, CX: width, CY: h}
	switch {
	case box.Extent.CY >= 2*(h+sectionLineGap) && sectionRectClear(canvas, r, obstacles):
		box.Extent.CY -= h + sectionLineGap
		title.ShapeProperties.Transform = &box
		if title.TextBody == nil {
			title.TextBody = &textBodyXML{}
		}
		if title.TextBody.BodyProperties == nil {
			title.TextBody.BodyProperties = &bodyPropertiesXML{}
		}
		title.TextBody.BodyProperties.Anchor = "b"
	default:
		r.Y = titleRect.Y + titleRect.CY + sectionLineGap
		if !sectionRectClear(canvas, r, obstacles) {
			obstacles = append(obstacles, sectionPaddedRect(titleRect, sectionLineGap))
			obstacles = append(obstacles, ctx.sectionSideRails(spec.LayoutID)...)
			r = sectionQuestionFreeRect(canvas, obstacles, titleRect, heightAt)
			if r.IsZero() && ctx.trimSectionNumber(shapes, spec, titleIdx) {
				// The numeral's box was most of the page: ask again with the
				// room under its one line free (go-slide-creator-wuls3).
				obstacles = append(ctx.sectionQuestionObstacles(shapes, spec, titleIdx), sectionPaddedRect(titleRect, sectionLineGap))
				obstacles = append(obstacles, ctx.sectionSideRails(spec.LayoutID)...)
				r = sectionQuestionFreeRect(canvas, obstacles, titleRect, heightAt)
			}
			if r.IsZero() {
				return false
			}
			align = "l"
		}
	}
	if ctx.coverPlans == nil {
		ctx.coverPlans = map[int]*coverPlan{}
	}
	ctx.coverPlans[slideNum] = &coverPlan{byline: &coverByline{
		rect: r, text: spec.SectionLine, sizeHPt: size, sectionLine: true, align: align,
		colorHex: strings.TrimPrefix(ctx.chromeTextColorForLayout(spec.LayoutID, slideIndex), "#"),
		insetL:   sectionLineInsetH, insetR: sectionLineInsetH,
	}}
	return true
}

// sectionColumnWidth is the title column's width, stopped short of an
// obstacle that only clips its right-hand part.
func sectionColumnWidth(title pptx.RectEmu, obstacles []pptx.RectEmu) int64 {
	width := title.CX
	for _, o := range obstacles {
		if o.X > title.X+title.CX*3/4 && o.X < title.X+width && o.Y < title.Y+title.CY && o.Y+o.CY > title.Y {
			width = o.X - title.X
		}
	}
	return width
}

// sectionNumberMaxRunes is the longest content text taken for a divider's
// numeral ("01", "IV").
const sectionNumberMaxRunes = 4

// trimSectionNumber cuts a placeholder that holds only the divider's numeral
// down to that one line, anchored at its top: a layout that has no divider of
// its own lends a body box covering the page. It reports whether any box was
// cut.
func (ctx *singlePassContext) trimSectionNumber(shapes []shapeXML, spec SlideSpec, titleIdx int) bool {
	resolver := newPlaceholderResolver(shapes, spec.LayoutID)
	layout, err := ctx.readLayoutFile(spec.LayoutID)
	if err != nil {
		return false
	}
	cut := false
	for _, item := range spec.Content {
		text, ok := item.Value.(string)
		i, _, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if !ok || !found || i == titleIdx || shapes[i].ShapeProperties.Transform == nil ||
			utf8.RuneCountInString(strings.TrimSpace(text)) > sectionNumberMaxRunes {
			continue
		}
		s := &shapes[i]
		size := cmp.Or(item.FontSize, extractFontSizeFromShape(s))
		if ph := s.NonVisualProperties.NvPr.Placeholder; size <= 0 && ph != nil {
			size = ctx.inheritedTextStylesForLayout(spec.LayoutID, layout).Level(ph.Type, ph.Index, 1).SizeHundredthsPt
		}
		box := *s.ShapeProperties.Transform
		font := cmp.Or(extractFontNameFromShape(s), ctx.themeForLayout(spec.LayoutID).bodyFont)
		h := sectionQuestionHeight(text, font, cmp.Or(size, framedHPt(3200, ctx.slideFrameScale())), box.Extent.CX, 2*sectionLineInsetH, 2*sectionLineInsetV)
		if h <= 0 || h >= box.Extent.CY {
			continue
		}
		box.Extent.CY = h
		s.ShapeProperties.Transform = &box
		if s.TextBody == nil {
			s.TextBody = &textBodyXML{}
		}
		if s.TextBody.BodyProperties == nil {
			s.TextBody.BodyProperties = &bodyPropertiesXML{}
		}
		s.TextBody.BodyProperties.Anchor = "t"
		cut = true
	}
	return cut
}

func sectionQuestionHeight(text, font string, size int, width, insetH, insetV int64) int64 {
	usable := width - insetH
	if usable <= 0 {
		return 0
	}
	// MeasureRun includes the ordinary horizontal insets. Account for the
	// actual insets and allow for wider glyphs in the output renderer.
	width = int64(float64(usable)/shapegrid.RenderFaceSlack) + 2*sectionLineInsetH
	m, err := textfit.MeasureRun(text, font, float64(size)/100, width, 0)
	if err != nil || !m.Fits || m.RequiredEMU <= 0 {
		return 0
	}
	return m.RequiredEMU + insetV
}

func (ctx *singlePassContext) sectionQuestionCanvas() pptx.RectEmu {
	margin := ctx.slideHeight / 20
	return pptx.RectEmu{CX: ctx.slideWidth, Y: margin, CY: ctx.slideHeight - 2*margin}
}

func sectionShapeRect(t transformXML) pptx.RectEmu {
	return pptx.RectEmu{X: t.Offset.X, Y: t.Offset.Y, CX: t.Extent.CX, CY: t.Extent.CY}
}

func sectionPaddedRect(r pptx.RectEmu, gap int64) pptx.RectEmu {
	return pptx.RectEmu{X: r.X - gap, Y: r.Y - gap, CX: r.CX + 2*gap, CY: r.CY + 2*gap}
}

func (ctx *singlePassContext) sectionQuestionObstacles(shapes []shapeXML, spec SlideSpec, excludeIdx int) []pptx.RectEmu {
	var obstacles []pptx.RectEmu
	for _, a := range ctx.footerObstaclesForLayout(spec.LayoutID) {
		r := sectionShapeRect(uprightBox(a.box))
		if a.kind == footerArtFill && r.CX*r.CY*3 > ctx.slideWidth*ctx.slideHeight {
			continue // the page's surface
		}
		obstacles = append(obstacles, sectionPaddedRect(r, 2*footerArtGap))
	}
	resolver := newPlaceholderResolver(shapes, spec.LayoutID)
	for _, item := range spec.Content {
		i, _, ok := resolver.ResolveWithFallback(item.PlaceholderID)
		if !ok || i == excludeIdx || shapes[i].ShapeProperties.Transform == nil {
			continue
		}
		obstacles = append(obstacles, sectionPaddedRect(sectionShapeRect(*shapes[i].ShapeProperties.Transform), sectionLineGap))
	}
	return obstacles
}

// sectionSideRails reserves the rails when searching the main canvas for a
// standalone question. In-layout text can use its own slot on the rail.
func (ctx *singlePassContext) sectionSideRails(layoutID string) []pptx.RectEmu {
	var obstacles []pptx.RectEmu
	// Footer obstacles omit tall color bands because footers can sit on
	// them. A section question needs to clear narrow rails and their rules.
	if layout := ctx.profile.Layout(layoutID); layout != nil {
		for _, ink := range layout.DecorRegions {
			if ink.Height*4 >= 3*ctx.slideHeight && ink.Width*3 < ctx.slideWidth {
				r := pptx.RectEmu{X: ink.X, Y: ink.Y, CX: ink.Width, CY: ink.Height}
				obstacles = append(obstacles, sectionPaddedRect(r, 2*footerArtGap))
			}
		}
	}
	return obstacles
}

func sectionRectClear(canvas, candidate pptx.RectEmu, obstacles []pptx.RectEmu) bool {
	if candidate.CX <= 0 || candidate.CY <= 0 || candidate.X < canvas.X || candidate.X+candidate.CX > canvas.X+canvas.CX ||
		candidate.Y < canvas.Y || candidate.Y+candidate.CY > canvas.Y+canvas.CY {
		return false
	}
	return !slices.ContainsFunc(obstacles, candidate.Intersects)
}

// sectionQuestionFreeRect tests horizontal spans bounded by the artwork or
// canvas. For each span, its open vertical bands can hold a question at the
// measured height for that width. Prefer bands nearest the divider title.
func sectionQuestionFreeRect(canvas pptx.RectEmu, obstacles []pptx.RectEmu, title pptx.RectEmu, heightAt func(int64) int64) pptx.RectEmu {
	// A question reads after its title: search the page from the title's top
	// down first, and above it only when nothing below holds it
	// (go-slide-creator-qcxei).
	below := canvas
	below.Y = max(canvas.Y, title.Y)
	below.CY = canvas.Y + canvas.CY - below.Y
	if r := sectionFreeRectIn(below, canvas.Y, obstacles, title, heightAt); !r.IsZero() {
		return r
	}
	return sectionFreeRectIn(canvas, canvas.Y, obstacles, title, heightAt)
}

func sectionFreeRectIn(canvas pptx.RectEmu, margin int64, obstacles []pptx.RectEmu, title pptx.RectEmu, heightAt func(int64) int64) pptx.RectEmu {
	// Keep the fallback inside the side margins as well as the top and bottom.
	canvas.X += margin
	canvas.CX -= 2 * margin
	right, bottom := canvas.X+canvas.CX, canvas.Y+canvas.CY
	xs := []int64{canvas.X, right}
	for _, o := range obstacles {
		if canvas.Intersects(o) {
			xs = append(xs, max(canvas.X, o.X), min(right, o.X+o.CX))
		}
	}
	slices.Sort(xs)
	xs = slices.Compact(xs)
	slices.SortFunc(obstacles, func(a, b pptx.RectEmu) int { return cmp.Compare(a.Y, b.Y) })
	var best pptx.RectEmu
	var bestDistance int64
	for i, x := range xs {
		for _, end := range xs[i+1:] {
			width := end - x
			h := heightAt(width)
			if h <= 0 || h > canvas.CY {
				continue
			}
			targetY := title.Y + (title.CY-h)/2
			consider := func(start, end int64) {
				if end-start < h {
					return
				}
				y := min(max(targetY, start), end-h)
				distance := max(y-targetY, targetY-y) + max(x-title.X, title.X-x)
				if best.IsZero() || distance < bestDistance || distance == bestDistance && width > best.CX {
					best = pptx.RectEmu{X: x, Y: y, CX: width, CY: h}
					bestDistance = distance
				}
			}
			y := canvas.Y
			for _, o := range obstacles {
				if o.X < end && o.X+o.CX > x && o.Y+o.CY > y {
					consider(y, min(o.Y, bottom))
					y = o.Y + o.CY
				}
			}
			consider(y, bottom)
		}
	}
	return best
}
