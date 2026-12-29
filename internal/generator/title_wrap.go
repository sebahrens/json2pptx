package generator

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Content titles wrap, they never block (go-slide-creator-soiwq).
//
// A content-slide title that overruns its template's title box takes, in this
// order: a second line, a few points of height downward into the gap the
// content zone leaves under the title, then a smaller type size, down to a
// 20pt floor. Every content title in the deck then shares the smallest size any
// of them needed (equalizeContentTitles), so the headlines read as one system.
// Only a title that overflows even at the floor is reported, as a warning; the
// text is still drawn in full.
//
// Generation and the validate-time measurement (fitfindings.TitleMeasurement)
// both call FitContentTitle, so the finding a title gets is the fit it is
// written with.

const (
	// TitleWrapFloorHPt is the smallest size a content title is set at: 20pt,
	// the readable floor for titles in the default viewing mode.
	TitleWrapFloorHPt = 2000
	// TitleSideWordFloorHPt is how far a title in a side rail shrinks, below
	// the floor, so that its longest word stays whole: 11pt.
	TitleSideWordFloorHPt = 1100
	// titleChromeGapPt mirrors gridgeom.GridChromeGapPt (generator cannot import
	// it): the gap a drawn content zone leaves under the title box.
	titleChromeGapPt = 9.0
	// titleGrowReservePt is the part of that gap a grown title box leaves clear.
	titleGrowReservePt = 3.0
)

// TitleGrowRoomEMU is how far a title box may grow downward: the gap the
// content zone leaves under it (9pt, or less where a content placeholder starts
// closer), minus a small reserve. topsBelowEMU holds the top edge of every
// content placeholder that overlaps the title horizontally and starts at or
// below the title's own top; one starting inside the title box leaves no room.
func TitleGrowRoomEMU(titleBottomEMU int64, topsBelowEMU []int64) int64 {
	gap := int64(titleChromeGapPt * types.EMUPerPoint)
	for _, top := range topsBelowEMU {
		if d := top - titleBottomEMU; d < gap {
			gap = d
		}
	}
	room := gap - int64(titleGrowReservePt*types.EMUPerPoint)
	return max(room, 0)
}

// sideTitleSlide is the slide size a layout's title edge is classified at when
// the caller has none: the classification compares proportions only.
const (
	sideTitleSlideWidth  int64 = 12192000
	sideTitleSlideHeight int64 = 6858000
)

// IsSideTitle reports whether layout's title stands in a column at the left or
// right of the slide (a rail), not in a band across the top or bottom.
func IsSideTitle(layout *types.LayoutMetadata) bool {
	_, edge, ok := template.LayoutTitle(layout, sideTitleSlideWidth, sideTitleSlideHeight)
	return ok && (edge == template.TitleEdgeLeft || edge == template.TitleEdgeRight)
}

// SideTitleRoomEMU is how far a title in a side column may grow downward: down
// to the nearest thing under it in its own column (a placeholder, a footer, a
// mark in the rail) less the usual gap, or to the footer line when nothing is
// there. The body sits beside such a title, not under it, so the gap rule
// (TitleGrowRoomEMU) would leave a headline of seven lines six points of room
// in a column built for them. A title that does not stand in a side column
// reports false.
func SideTitleRoomEMU(layout *types.LayoutMetadata, title types.BoundingBox) (int64, bool) {
	if !IsSideTitle(layout) {
		return 0, false
	}
	bottom := title.Y + title.Height
	limit := sideTitleSlideHeight - sideTitleSlideHeight*290/10000
	if ft, ok := template.FooterTop(layout, sideTitleSlideHeight); ok && ft > bottom {
		limit = min(limit, ft)
	}
	under := func(x, y, cx int64) {
		if y >= bottom && x < title.X+title.Width && x+cx > title.X {
			limit = min(limit, y)
		}
	}
	for i := range layout.Placeholders {
		o := &layout.Placeholders[i]
		if o.Type == types.PlaceholderTitle || o.Bounds.Width <= 0 {
			continue
		}
		under(o.Bounds.X, o.Bounds.Y, o.Bounds.Width)
	}
	for _, d := range layout.DecorRegions {
		under(d.X, d.Y, d.Width)
	}
	room := limit - bottom - int64(titleChromeGapPt*types.EMUPerPoint)
	return max(room, 0), true
}

// RailDividerTitleBox is where a divider title stands when its rail box cannot
// hold its longest word at the 28pt floor ("Append / ix"): past the rail, in
// the open field, up to whatever the layout puts there (the section number).
// false when the layout's title is not in a left rail, every word fits where
// it is, or the field is no wider than the rail (go-slide-creator-vb65n).
func RailDividerTitleBox(layout *types.LayoutMetadata, ph *types.PlaceholderInfo, title string) (types.BoundingBox, bool) {
	if ph == nil || !IsSideTitle(layout) {
		return types.BoundingBox{}, false
	}
	slideW := layout.SlideWidth
	if slideW <= 0 {
		slideW = sideTitleSlideWidth
	}
	box := ph.Bounds
	if box.X+box.Width > slideW/4 || SectionTitleWordBrokenAtFloor(TitleFitInputForPlaceholder(title, ph)) == "" {
		return types.BoundingBox{}, false
	}
	left := box.X + box.Width + 2*box.X
	right := slideW - box.X
	for i := range layout.Placeholders {
		o := layout.Placeholders[i]
		if o.Type == types.PlaceholderTitle || o.Bounds.Width <= 0 || o.Bounds.X < left ||
			o.Bounds.Y >= box.Y+box.Height || o.Bounds.Y+o.Bounds.Height <= box.Y {
			continue
		}
		right = min(right, o.Bounds.X-box.X/2)
	}
	if right-left <= box.Width {
		return types.BoundingBox{}, false
	}
	box.X, box.Width = left, right-left
	return box, true
}

// titleYieldShare is the share of a stacked body box's height it may give up to
// a title that grows past the gap: the body is top-anchored and its own fit
// absorbs the lost height.
const titleYieldShare = 0.30

// TitleBelow is a content placeholder sitting under a title: where it starts,
// how tall it is, and whether it is a text body.
type TitleBelow struct {
	Top, Height int64
	Body        bool
}

// TitleYieldRoomEMU is how far the body stacked directly under a title may be
// pushed down so the title grows past the gap (go-slide-creator-m92x9): the
// designer drew a one-line title box and lets a longer title run on into the
// body's free height. Only when every placeholder that starts within the gap
// under the title is a text body; the smallest of them sets the room.
func TitleYieldRoomEMU(titleBottomEMU int64, below []TitleBelow) int64 {
	gap := int64(titleChromeGapPt * types.EMUPerPoint)
	room := int64(-1)
	for _, b := range below {
		d := b.Top - titleBottomEMU
		if d < 0 || d > gap {
			continue
		}
		if !b.Body {
			return 0
		}
		if r := int64(float64(b.Height) * titleYieldShare); room < 0 || r < room {
			room = r
		}
	}
	return max(room, 0)
}

// TitleYieldApplies reports whether a title box is drawn for about one line at
// its size (less than a line and a half plus insets): the designer expects a
// longer title to overflow it, so the body yields. A box of two or more lines
// keeps the shrink regime.
func TitleYieldApplies(boxHeightEMU int64, sizeHPt int) bool {
	if boxHeightEMU <= 0 || sizeHPt <= 0 {
		return false
	}
	limit := (1.5*1.2*float64(sizeHPt)/100 + 7.2) * types.EMUPerPoint
	return float64(boxHeightEMU) < limit
}

// TitleRoomWithYield is the title's growth room in a box of boxHeightEMU at
// sizeHPt: the gap room, plus the body's yield where the box is one line high.
func TitleRoomWithYield(gapRoomEMU, yieldRoomEMU, boxHeightEMU int64, sizeHPt int) int64 {
	if TitleYieldApplies(boxHeightEMU, sizeHPt) {
		return gapRoomEMU + yieldRoomEMU
	}
	return gapRoomEMU
}

// ContentTitleFit is the verdict for one content title.
type ContentTitleFit struct {
	// Fit is the autofit result the title is written with: FontScale in
	// thousandths of a percent (0 = the template size), Overflow when it does not
	// fit even at the floor.
	Fit textfit.FitResult
	// Params are the params Fit was measured with (the wrap params when the title
	// needed them).
	Params textfit.Params
	// GrowEMU is how much taller than the template's box the title box is drawn.
	GrowEMU int64
	// Wrapped is true when the single-box fit would have flagged the title (it
	// overflowed or fell below the comfort size) and the wrap regime fitted it:
	// the title is autofixed.
	Wrapped bool
	// Lines is the number of lines the title sets on at the size it is written.
	Lines int
}

// titleWrapParams is p in the wrap regime: real placeholder insets, the box
// extended by room, and the 20pt floor in place of the comfort size.
func titleWrapParams(p textfit.Params, roomEMU int64) textfit.Params {
	p.PlaceholderInsets = true
	p.HeightEMU += roomEMU
	p.MinFontScalePct = 100
	if p.FontSizeHPt > TitleWrapFloorHPt {
		p.MinFontScalePct = int(math.Ceil(float64(TitleWrapFloorHPt) / float64(p.FontSizeHPt) * 100))
	}
	return p
}

// FitContentTitle fits a content title. A title the single-box fit leaves
// comfortable keeps exactly that fit, so every title that reads well today is
// untouched. Otherwise the wrap regime applies: the largest size, down to the
// floor, at which the title sets in the box plus roomEMU of growth, without
// squeezing the leading.
func FitContentTitle(p textfit.Params, roomEMU int64) (ContentTitleFit, error) {
	orig, err := textfit.Calculate(p)
	if err != nil {
		return ContentTitleFit{}, err
	}
	if !orig.Overflow && !TitleNeedsShortening(orig, p.FontSizeHPt) {
		return ContentTitleFit{Fit: orig, Params: p, Lines: titleLines(p, orig)}, nil
	}
	return fitContentTitleWrapped(p, roomEMU)
}

// fitContentTitleWrapped is the wrap regime of FitContentTitle.
func fitContentTitleWrapped(p textfit.Params, roomEMU int64) (ContentTitleFit, error) {
	w := titleWrapParams(p, roomEMU)
	res, err := textfit.Calculate(w)
	if err != nil {
		return ContentTitleFit{}, err
	}
	if res.LnSpcReduction > 0 {
		res.Overflow = true // a title squeezed into its lines is not a fit
	}
	fit := ContentTitleFit{Fit: res, Params: w, Wrapped: true}
	if res.Overflow {
		fit.GrowEMU = roomEMU
	} else {
		fit.GrowEMU = titleGrowNeededEMU(w, p.HeightEMU, roomEMU, scaleHPt(w.FontSizeHPt, res.FontScale))
	}
	fit.Lines = titleLines(w, res)
	return fit, nil
}

// titleGrowNeededEMU is the height the title box must gain to hold the title at
// sizeHPt (0 = the params' own size), within roomEMU.
func titleGrowNeededEMU(p textfit.Params, boxHeightEMU, roomEMU int64, sizeHPt int) int64 {
	if sizeHPt > 0 {
		p.FontSizeHPt = sizeHPt
	}
	h, err := textfit.MeasureHeight(p)
	if err != nil || h <= 0 {
		return 0
	}
	vInsets := int64(2 * 45720)
	if in := p.InsetsEMU; in != nil {
		vInsets = in[1] + in[3]
	}
	return min(max(h+vInsets-boxHeightEMU, 0), roomEMU)
}

// titleLines is how many lines the title sets on at the size res fits it to.
func titleLines(p textfit.Params, res textfit.FitResult) int {
	if len(p.Paragraphs) == 0 {
		return 0
	}
	hpt := p.FontSizeHPt
	if res.FontScale > 0 {
		hpt = scaleHPt(hpt, res.FontScale)
	}
	m, err := textfit.MeasureRun(p.Paragraphs[0], p.FontName, float64(hpt)/100, p.WidthEMU, 0)
	if err != nil {
		return 0
	}
	return m.Lines
}

// MaxTitleCharsWrapped is the longest word-prefix of the title that still fits
// in the wrap regime: the shorten_title target for a title that overflows even
// at the floor.
func MaxTitleCharsWrapped(in TitleFitInput, roomEMU int64) int {
	w := titleWrapParams(titleFitParams(in), roomEMU)
	return longestFittingPrefix(w, func(r textfit.FitResult) bool {
		return !r.Overflow && r.LnSpcReduction == 0
	})
}

// contentTitleRecord is one fitted content title, kept so every title in the
// deck can be set at the same size once all are fitted.
type contentTitleRecord struct {
	slideNum int
	shapeID  uint32
	sizeHPt  int
	// startHPt is the size the layout declares for the title; titles with the
	// same start size are one family and share a size (go-slide-creator-0amle).
	startHPt int
	// sideTitle marks a rail title: its column is its own geometry, so it is
	// outside every family.
	sideTitle bool
	boxCY     int64 // the template box height, before any growth
	room      int64
	gapRoom   int64
	yield     bodyYield
	used      textfit.Params
	wrapped   bool
	overflow  bool
	cfg       autofitConfig
}

// contentTitleWrapConfig is the wrap-regime configuration of the content title
// item is written to, or nil when the title is not a content-slide title: a
// cover, divider or closing title, a title with an authored size, a text that
// is not a title, or a layout the template tags as one of those.
func (ctx *singlePassContext) contentTitleWrapConfig(slide *slideXML, shape *shapeXML, item ContentItem, layoutID string, slideIndex int) *contentTitleCfg {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	t := shape.ShapeProperties.Transform
	if item.Type != ContentText || item.FontSize > 0 || ph == nil || ph.Type != "title" || t == nil || t.Extent.CY <= 0 || hiddenTitleShape(shape) {
		return nil
	}
	if !ContentTitleLayoutEligible(template.EffectiveCanonicalType(ctx.profile.Layout(layoutID))) {
		return nil
	}
	cleared := clearTitleShape(ctx.profile.Layout(layoutID), t)
	// With no title style anywhere the size is written out, so it is fitted and
	// shared like any other (go-slide-creator-32fzf).
	drawnHPt := 0
	if _, ok := ctx.inheritedTitleStyle(layoutID); !ok && !titleHasSize(shape) {
		drawnHPt = ctx.drawnTitleSizeHPt(layoutID)
	}
	var tops []int64
	var below []TitleBelow
	sideTitle := false
	yield := bodyYield{}
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		other := &slide.CommonSlideData.ShapeTree.Shapes[i]
		o := other.ShapeProperties.Transform
		op := other.NonVisualProperties.NvPr.Placeholder
		if other == shape || o == nil || op == nil || isTitleShape(other) {
			continue
		}
		switch op.Type {
		case "ftr", "dt", "sldNum":
			continue
		}
		if o.Offset.Y >= t.Offset.Y && o.Offset.X < t.Offset.X+t.Extent.CX && o.Offset.X+o.Extent.CX > t.Offset.X {
			tops = append(tops, o.Offset.Y)
			below = append(below, TitleBelow{Top: o.Offset.Y, Height: o.Extent.CY, Body: op.Type == "body"})
			if op.Type == "body" && o.Offset.Y >= t.Offset.Y+t.Extent.CY && yield.id == 0 {
				yield = bodyYield{id: other.NonVisualProperties.ConnectionNonVisual.ID, y: o.Offset.Y, cy: o.Extent.CY}
			}
		}
	}
	bottom := t.Offset.Y + t.Extent.CY
	roomEMU, yieldEMU := TitleGrowRoomEMU(bottom, tops), TitleYieldRoomEMU(bottom, below)
	// A rail title grows down its own column (go-slide-creator-40rym).
	if room, ok := SideTitleRoomEMU(ctx.profile.Layout(layoutID), types.BoundingBox{X: t.Offset.X, Y: t.Offset.Y, Width: t.Extent.CX, Height: t.Extent.CY}); ok {
		roomEMU, yieldEMU = room, 0
		sideTitle = true
	}
	if cleared {
		// The art under the box is why it was cut: it grows back into none of it.
		roomEMU, yieldEMU = 0, 0
	}
	return &contentTitleCfg{
		cleared:   cleared,
		drawnHPt:  drawnHPt,
		sideTitle: sideTitle,
		roomEMU:   roomEMU,
		yieldEMU:  yieldEMU,
		yield:     yield,
		slide:     slide,
		record:    ctx.recordContentTitle,
		shapeID:   shape.NonVisualProperties.ConnectionNonVisual.ID,
		slideNum:  ctx.calculateStartingSlideNum() + slideIndex,
	}
}

// clearTitleShape moves a title frame onto the part of it the layout's art
// leaves clear (template.TitleClearBounds) and reports whether it moved.
func clearTitleShape(layout *types.LayoutMetadata, t *transformXML) bool {
	b := types.BoundingBox{X: t.Offset.X, Y: t.Offset.Y, Width: t.Extent.CX, Height: t.Extent.CY}
	c := template.TitleClearBounds(layout, b)
	if c == b {
		return false
	}
	t.Offset.Y, t.Extent.CY = c.Y, c.Height
	return true
}

// bodyYield identifies the body placeholder under a title and its template
// frame, so the body can be pushed down by what the title grew past the gap.
type bodyYield struct {
	id    uint32
	y, cy int64
}

// apply moves the body's top edge down by push EMU from its template frame.
func (b bodyYield) apply(slide *slideXML, push int64) {
	if b.id == 0 || slide == nil {
		return
	}
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		sp := &slide.CommonSlideData.ShapeTree.Shapes[i]
		if sp.NonVisualProperties.ConnectionNonVisual.ID != b.id || sp.ShapeProperties.Transform == nil {
			continue
		}
		t := sp.ShapeProperties.Transform
		t.Offset.Y, t.Extent.CY = b.y+push, b.cy-push
		return
	}
}

// recordContentTitle remembers a fitted content title for equalizeContentTitles.
func (ctx *singlePassContext) recordContentTitle(rec contentTitleRecord) {
	ctx.contentTitles = append(ctx.contentTitles, rec)
}

// equalizeContentTitles sets the content titles of one family (the same
// layout title size) at the smallest size any of them was fitted to, when at
// least one of them shrank or needed the wrap regime, and then balances the
// lines of each at its final size. A family whose titles all fitted at the
// layout size keeps it. The shared size is the largest size every title of the
// family fits at, and no title was fitted below the floor, so none goes under
// it. Rail titles stay out: their column is their own geometry.
func (ctx *singlePassContext) equalizeContentTitles() {
	type family struct {
		engaged bool
		size    int
	}
	families := map[int]*family{}
	for _, r := range ctx.contentTitles {
		if r.sideTitle {
			continue
		}
		f := families[r.startHPt]
		if f == nil {
			f = &family{size: math.MaxInt}
			families[r.startHPt] = f
		}
		f.engaged = f.engaged || r.wrapped || r.sizeHPt < r.startHPt
		f.size = min(f.size, r.sizeHPt)
	}
	for _, r := range ctx.contentTitles {
		shape := ctx.contentTitleShape(r)
		if shape == nil {
			continue
		}
		size := r.sizeHPt
		if f := families[r.startHPt]; !r.sideTitle && f != nil && f.engaged && f.size < size {
			size = f.size
			setTitleRunSizes(shape, size)
			if t := shape.ShapeProperties.Transform; t != nil {
				grow := titleGrowNeededEMU(r.used, r.boxCY, r.room, size)
				t.Extent.CY = r.boxCY + grow
				r.yield.apply(ctx.templateSlideData[r.slideNum], max(grow-r.gapRoom, 0))
			}
		}
		p := r.used
		p.FontSizeHPt = size
		cfg := r.cfg
		balanceTitleLines(shape, p, textfit.FitResult{Overflow: r.overflow}, &cfg)
	}
}

// contentTitleShape finds the title shape a record stands for.
func (ctx *singlePassContext) contentTitleShape(r contentTitleRecord) *shapeXML {
	slide := ctx.templateSlideData[r.slideNum]
	if slide == nil {
		return nil
	}
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		if shape.NonVisualProperties.ConnectionNonVisual.ID == r.shapeID && isTitleShape(shape) {
			return shape
		}
	}
	return nil
}

// setTitleRunSizes writes one size on every run of a title.
func setTitleRunSizes(shape *shapeXML, hpt int) {
	if shape.TextBody == nil {
		return
	}
	sz := strconv.Itoa(hpt)
	for i := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[i]
		for j := range para.Runs {
			run := &para.Runs[j]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{Lang: "en-US"}
			} else {
				rp := *run.RunProperties // copy: rPr pointers may be shared
				run.RunProperties = &rp
			}
			run.RunProperties.FontSize = sz
		}
	}
}

// fitContentTitleShape fits a content title in the wrap regime and bakes the
// result. It reports false when the title could not be measured, so the caller
// falls back to the single-box fit.
func fitContentTitleShape(shape *shapeXML, params textfit.Params, texts []string, cfg *autofitConfig) bool {
	cc := cfg.contentTitle
	room := cc.roomEMU
	if t := shape.ShapeProperties.Transform; t != nil {
		room = TitleRoomWithYield(cc.roomEMU, cc.yieldEMU, t.Extent.CY, params.FontSizeHPt)
	}
	fit, err := FitContentTitle(params, room)
	if err != nil {
		return false
	}
	if fit.Fit.Overflow && room > cc.roomEMU {
		// Pushing the body down did not save the title: keep the body where it is.
		room = cc.roomEMU
		if fit, err = FitContentTitle(params, room); err != nil {
			return false
		}
	}
	result, brokenWord := capScaleForLongestWord(shape, fit.Params, fit.Fit, cfg)
	if (result.Overflow || brokenWord != "") && !fit.Wrapped {
		// A word wider than the comfort size allows needs the full wrap regime.
		if fit, err = fitContentTitleWrapped(params, room); err != nil {
			return false
		}
		result, brokenWord = capScaleForLongestWord(shape, fit.Params, fit.Fit, cfg)
	}
	if brokenWord != "" && cc.sideTitle {
		// A rail title is a narrow column: a word that does not fit it at the
		// floor shrinks the title on, down to TitleSideWordFloorHPt (11pt), instead of
		// breaking inside the word (go-slide-creator-40rym).
		lowered := fit.Params
		lowered.MinFontScalePct = max(int(math.Ceil(float64(TitleSideWordFloorHPt)/float64(max(lowered.FontSizeHPt, 1))*100)), 1)
		if r, w := capScaleForLongestWord(shape, lowered, fit.Fit, cfg); w == "" {
			result, brokenWord = r, w
			fit.Wrapped = true
		}
	}
	fit.Fit = result
	if cfg.findings != nil && fit.Wrapped && !(cc.sideTitle && !result.Overflow && brokenWord == "") {
		*cfg.findings = append(*cfg.findings, NewWrappedTitleFinding(cfg.findingPath, strings.Join(texts, " "), fit, brokenWord))
	}
	bp := shape.TextBody.BodyProperties
	bakeTitleFit(shape, fit.Params, result)
	growTitleBox(shape, fit.GrowEMU)
	cc.yield.apply(cc.slide, max(fit.GrowEMU-cc.roomEMU, 0))
	if !cc.sideTitle {
		// A rail title is a narrow column set at its own size: advice to shorten
		// it is TITLE_OVERFLOW's, not a readability floor's.
		emitReadabilityFinding(cfg, shape, fit.Params, result, len(shape.TextBody.Paragraphs))
	}
	bp.Inner += `<a:normAutofit/>`

	sizeHPt := fit.Params.FontSizeHPt
	if result.FontScale > 0 {
		sizeHPt = scaleHPt(sizeHPt, result.FontScale)
	}
	boxCY := int64(0)
	if t := shape.ShapeProperties.Transform; t != nil {
		boxCY = t.Extent.CY - fit.GrowEMU
	}
	cc.record(contentTitleRecord{
		slideNum: cc.slideNum, shapeID: cc.shapeID, sizeHPt: sizeHPt, startHPt: fit.Params.FontSizeHPt, sideTitle: cc.sideTitle, boxCY: boxCY, room: room, gapRoom: cc.roomEMU, yield: cc.yield,
		used: fit.Params, wrapped: fit.Wrapped, overflow: result.Overflow, cfg: *cfg,
	})
	return true
}

// NewWrappedTitleFinding is the TITLE_OVERFLOW finding of a title the single-box
// fit flagged: an info when the wrap regime fitted it (autofixed), a warning when
// even the floor overflows or a word is wider than the box. The warning's fix
// shortens the title; it never recommends another kind.
func NewWrappedTitleFinding(path, title string, fit ContentTitleFit, brokenWord string) patterns.FitFinding {
	p := fit.Params
	startPt := float64(p.FontSizeHPt) / 100
	sizePt := startPt
	if fit.Fit.FontScale > 0 {
		sizePt = float64(scaleHPt(p.FontSizeHPt, fit.Fit.FontScale)) / 100
	}
	current := len([]rune(title))
	f := patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    path,
			Code:    patterns.ErrCodeTitleOverflow,
		},
		Action:  "info",
		Allowed: &patterns.Extent{WidthEMU: p.WidthEMU, HeightEMU: p.HeightEMU},
	}
	if !fit.Fit.Overflow && brokenWord == "" {
		f.Message = fmt.Sprintf("title (%d chars) was autofixed: it wraps to %d lines at %gpt (template size %gpt) and shares that size with the deck's other content titles",
			current, fit.Lines, sizePt, startPt)
		return f
	}
	maxChars := longestFittingPrefix(p, func(r textfit.FitResult) bool { return !r.Overflow && r.LnSpcReduction == 0 })
	f.Action = "shrink_or_split"
	f.Message = fmt.Sprintf("title (%d chars) does not fit its %.1f\"x%.1f\" title placeholder even wrapped at the %gpt floor (template size %gpt); it is still drawn in full, shorten it to about %d chars",
		current, float64(p.WidthEMU)/types.EMUPerInch, float64(p.HeightEMU)/types.EMUPerInch, math.Min(sizePt, TitleWrapFloorHPt/100), startPt, maxChars)
	if brokenWord != "" {
		f.Message = fmt.Sprintf("title word %q is wider than its title placeholder at the %.0fpt floor; use a shorter word", brokenWord, float64(TitleWrapFloorHPt)/100)
	}
	f.Fix = &patterns.FixSuggestion{Kind: "shorten_title", Params: map[string]any{
		"current_chars": current, "max_chars": maxChars, "font_pt": startPt, "min_font_pt": float64(TitleWrapFloorHPt) / 100,
	}}
	return f
}

// growTitleBox draws the title box growEMU taller than the template's.
func growTitleBox(shape *shapeXML, growEMU int64) {
	if t := shape.ShapeProperties.Transform; t != nil && growEMU > 0 {
		t.Extent.CY += growEMU
	}
}

// FitContentTitleInput fits a content title measured as in against a box,
// as the validate-time preflight does: the single-box params of in, then the
// wrap regime with roomEMU of downward growth.
func FitContentTitleInput(in TitleFitInput, roomEMU int64) (ContentTitleFit, error) {
	if in.Title == "" || in.WidthEMU <= 0 || in.HeightEMU <= 0 {
		return ContentTitleFit{}, nil
	}
	return FitContentTitle(titleFitParams(in), roomEMU)
}

// DefaultTitleGrowRoomEMU is the growth room of a title with no content
// placeholder beneath it: what a drawn content zone leaves.
func DefaultTitleGrowRoomEMU() int64 { return TitleGrowRoomEMU(0, nil) }

// ContentTitleLayoutEligible reports whether a layout of the given canonical
// type carries content-slide titles: not a cover, divider, closing or blank.
func ContentTitleLayoutEligible(ct types.CanonicalLayoutType) bool {
	switch ct {
	case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing, types.CanonicalLayoutBlank:
		return false
	}
	return true
}

// contentTitleWrapOptions is the autofit option that puts a content title in
// the wrap regime, or nothing when the title is out of it.
func (ctx *singlePassContext) contentTitleWrapOptions(slide *slideXML, shape *shapeXML, item ContentItem, layoutID string, slideIndex int) []autofitOption {
	cc := ctx.contentTitleWrapConfig(slide, shape, item, layoutID, slideIndex)
	if cc == nil {
		return nil
	}
	opts := []autofitOption{withContentTitleWrap(cc)}
	if cc.drawnHPt > 0 {
		opts = append(opts, withAuthoredFontSize(cc.drawnHPt))
	}
	return opts
}

// titleHasSize reports a title whose runs or list style already name a size.
func titleHasSize(shape *shapeXML) bool {
	if shape.TextBody == nil {
		return false
	}
	if ls := shape.TextBody.ListStyle; ls != nil && runSizeRE.MatchString(ls.Inner) {
		return true
	}
	for _, p := range shape.TextBody.Paragraphs {
		for _, r := range p.Runs {
			if r.RunProperties != nil && r.RunProperties.FontSize != "" {
				return true
			}
		}
	}
	return false
}
