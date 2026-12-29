package slides

import (
	"math"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// SlotBox is the measured frame of one placeholder: the text a slide puts in
// it is measured against this box instead of judged by a character estimate.
// A slot derived from a layout's placeholders (implicit bindings) carries one;
// a slot a template's hints declare keeps its max_chars.
type SlotBox struct {
	WidthEMU, HeightEMU int64
	// FillEMU is the height the fill tests are judged against when the frame
	// was cut for a band (0 = HeightEMU): a list that leaves the page empty
	// does so whether or not a takeaway sits under it.
	FillEMU int64
	// YEMU is the frame's top edge; with HeightEMU it says how much of the
	// frame a takeaway or source band takes (KindLayout.BelowBand).
	YEMU int64
	// XEMU is the frame's left edge (an image case's composed text column).
	XEMU int64
	Font string
	// Pt is the placeholder's own type size; text may shrink to
	// slotShrinkFloor of it, never under slotMinPt.
	Pt float64
	// SingleLine marks a big-figure box (a stat value): the text must stay on
	// one line.
	SingleLine bool
	// ParaGap is the space before each further paragraph, as a fraction of
	// the type size; BulletIndentEMU narrows the measure for a list slot.
	ParaGap         float64
	BulletIndentEMU int64
	// MinFill is the share of the box height the text must reach: a short
	// list in a large frame leaves the page empty, which the drawn rows
	// avoid.
	MinFill float64
	// MinInk is the share of the frame the text's own box (widest line by
	// stacked height) must cover; 0 leaves it unjudged.
	MinInk float64
	// DensityPt makes the start size follow the generator's body policy for
	// the paragraph count (bodySizeForDensity) instead of Pt.
	DensityPt bool
	// NoShrink keeps the text at the placeholder's own size: a display
	// statement set at 70% of its size is body text.
	NoShrink bool
	// SpaceToFill lets a short list be spaced (paragraph_space) to fill its
	// frame; a column of lead and support lines keeps its own spacing.
	SpaceToFill bool
	// Insets are the left, top, right and bottom text insets the layout's own
	// bodyPr declares (nil: the 0.1in / 0.05in defaults). A heading frame cut to
	// one line is drawn for insets of zero: measuring it with the defaults
	// refuses the designer's own copy (go-slide-creator-86moj).
	Insets *[4]int64
}

const (
	// slotShrinkFloor is how far under the placeholder's size text may be
	// fitted. Past it the layout's type hierarchy is lost.
	slotShrinkFloor = 0.8
	// figureShrinkFloor is the same for a single-line big-figure box.
	figureShrinkFloor = 0.6
	// slotMinPt is the smallest size the fit accepts for any slot.
	slotMinPt = 12.0
	// slotInsetXEMU / slotInsetYEMU are the default text insets (0.1in, 0.05in).
	slotInsetXEMU, slotInsetYEMU = 91440, 45720
	// slotWidthSlack keeps a margin for glyphs the measurement has no bold for.
	slotWidthSlack = 0.95
	slotLineHeight = 1.2
)

// NewSlotBox returns the box of a placeholder, or false when its frame or type
// size is unknown (the caller then keeps an estimate).
func NewSlotBox(ph types.PlaceholderInfo, singleLine bool) (SlotBox, bool) {
	if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 {
		return SlotBox{}, false
	}
	return SlotBox{WidthEMU: ph.Bounds.Width, HeightEMU: ph.Bounds.Height, YEMU: ph.Bounds.Y, XEMU: ph.Bounds.X, Font: ph.FontFamily, Pt: float64(ph.FontSize) / 100, SingleLine: singleLine, Insets: ph.InsetsEMU}, true
}

// Fits reports whether the paragraphs fit the box at a size between the
// placeholder's own and slotShrinkFloor of it (never under slotMinPt), and
// that size. A measurement that cannot run (no font cache) fits: the render's
// own fit pass then decides.
func (b SlotBox) Fits(paragraphs []string) (bool, float64) {
	ok, pt, _ := b.plan(paragraphs)
	return ok, pt
}

const (
	// listTargetFill is the share of a list frame the paragraph spacing aims
	// for when the text at its size fills less (go-slide-creator-l5o31).
	listTargetFill = 0.7
	// listMaxSpace caps the space before a paragraph, as a share of the type
	// size: a designer's loose list, not a list drifting apart.
	listMaxSpace = 1.0
)

// plan is Fits with the space before each further paragraph that brings a
// short list up to listTargetFill of its frame (0 when the list fills it, or
// the box is no list).
func (b SlotBox) plan(paragraphs []string) (ok bool, ptSize, spacePt float64) {
	width := b.measure()
	n := 0
	for _, p := range paragraphs {
		if strings.TrimSpace(p) != "" {
			n++
		}
	}
	height := b.heightPt()
	used := func(pt, gap float64) (h, widest float64, unmeasured bool) {
		lines := 0
		for _, p := range paragraphs {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			m, err := textfit.MeasureRun(p, b.Font, pt, width, 0)
			if err != nil {
				return 0, 0, true
			}
			if b.SingleLine && m.Lines > 1 {
				return height + 1, 0, false
			}
			lines += m.Lines
			widest = max(widest, lineExtent(b, p, pt, m.Lines, width))
		}
		return float64(lines)*pt*slotLineHeight + float64(max(n-1, 0))*gap, widest, false
	}
	return b.planStack(n, n-1, func(pt float64) float64 { return pt * b.ParaGap }, used)
}

// groupSupportRatio is the size of a group's support lines against its lead:
// the template's own step from body to second-level text (20pt over 16pt).
const groupSupportRatio = 0.8

// planGroups is plan for a bullet_groups body (a bold lead over support
// lines): the lead at the body size, the support one step below it, a group
// gap that the generator draws as the space before each lead. The returned
// space is that gap when it must grow to fill the frame.
func (b SlotBox) planGroups(groups []deckinput.BulletGroupInput) (ok bool, ptSize, spacePt float64) {
	// A body placeholder is held to the body word budget (bodyWordBudget,
	// BODY_TOO_LONG): a column over it stays on its drawn
	// pattern, which has no such budget, rather than binding to a two-content
	// page that then reports it (go-slide-creator-4z16h).
	if groupWords(groups) > bodyWordBudget {
		return false, 0, 0
	}
	width := b.measure()
	n := groupParagraphs(groups)
	used := func(pt, gap float64) (h, widest float64, unmeasured bool) {
		for i, g := range groups {
			if i > 0 {
				h += gap
			}
			gh, gw, bad := b.measureGroup(g, pt, width)
			if bad {
				return 0, 0, true
			}
			h += gh
			widest = max(widest, gw)
		}
		return h, widest, false
	}
	return b.planStack(n, len(groups)-1, groupGapFor(len(groups)), used)
}

// measureGroup is the height and widest line of one bullet group set at pt:
// the lead at pt, running paragraphs at pt, support lines one step below.
func (b SlotBox) measureGroup(g deckinput.BulletGroupInput, pt float64, width int64) (h, widest float64, unmeasured bool) {
	line := func(t string, size, after float64) bool {
		m, err := textfit.MeasureRun(t, b.Font, size, width, 0)
		if err != nil {
			return false
		}
		h += float64(m.Lines)*size*slotLineHeight + after
		widest = max(widest, lineExtent(b, t, size, m.Lines, width))
		return true
	}
	if t := strings.TrimSpace(g.Header); t != "" && !line(t, pt, 0) {
		return 0, 0, true
	}
	// Running paragraphs under the lead (a prose column, a picture page's
	// story) are set at the body size: unmeasured, a column of prose read as
	// its heading alone and left every two-content page "mostly empty"
	// (go-slide-creator-4z16h).
	for _, para := range strings.Split(g.Body, "\n") {
		if para = strings.TrimSpace(para); para != "" && !line(para, pt, 4) {
			return 0, 0, true
		}
	}
	sup := pt * groupSupportRatio
	after := 2.0
	for _, bl := range g.Bullets {
		if bl = strings.TrimSpace(bl); bl == "" {
			continue
		}
		if !line(bl, sup, after) {
			return 0, 0, true
		}
		after = 4
	}
	return h, widest, false
}

// groupParagraphs counts the visible paragraphs of a bullet_groups body.
func groupParagraphs(groups []deckinput.BulletGroupInput) int {
	n := 0
	for _, g := range groups {
		if strings.TrimSpace(g.Header) != "" {
			n++
		}
		n += len(g.Bullets)
		for _, para := range strings.Split(g.Body, "\n") {
			if strings.TrimSpace(para) != "" {
				n++
			}
		}
	}
	return n
}

// groupGapFor mirrors the generator's space before a bullet group for n groups
// (bulletGroupSpacingFor): the space a paragraph_space then raises.
func groupGapFor(n int) func(float64) float64 {
	gap := 18.0
	switch {
	case n >= 5:
		gap = 6
	case n >= 3:
		gap = 12
	}
	return func(float64) float64 { return gap }
}

func (b SlotBox) measure() int64 {
	return int64(float64(b.WidthEMU-b.insetX()-b.BulletIndentEMU) * slotWidthSlack)
}

// insetX and insetY are the box's left plus right and top plus bottom text
// insets: the layout's own where it declares them, else the defaults.
func (b SlotBox) insetX() int64 {
	if b.Insets != nil {
		return b.Insets[0] + b.Insets[2]
	}
	return 2 * slotInsetXEMU
}

func (b SlotBox) insetY() int64 {
	if b.Insets != nil {
		return b.Insets[1] + b.Insets[3]
	}
	return 2 * slotInsetYEMU
}

func (b SlotBox) fillHeightPt() float64 {
	if b.FillEMU > 0 {
		return float64(b.FillEMU-b.insetY()) / types.EMUPerPoint
	}
	return b.heightPt()
}

func (b SlotBox) heightPt() float64 {
	return float64(b.HeightEMU-b.insetY()) / types.EMUPerPoint
}

// lineExtent is the width in EMU the text takes: the measure when it wraps,
// its own width when it stays on one line.
func lineExtent(b SlotBox, text string, pt float64, lines int, width int64) float64 {
	if lines > 1 {
		return float64(width)
	}
	w, err := textfit.MeasureLineWidth(text, b.Font, pt)
	if err != nil || w > width {
		return float64(width)
	}
	return float64(w)
}

// planStack finds the size a stack of paragraphs is set in (see plan) given
// used, the stack's height and widest line at a size and gap. gaps is the
// number of spaces the paragraph spacing can widen; base the gap the text has
// before any widening.
func (b SlotBox) planStack(n, gaps int, base func(pt float64) float64, used func(pt, gap float64) (h, widest float64, unmeasured bool)) (ok bool, ptSize, spacePt float64) {
	width := b.measure()
	height := b.heightPt()
	if width <= 0 {
		return false, 0, 0
	}
	start := b.Pt
	raiseFrom := 0.0
	if b.DensityPt {
		start = bodySizeForDensity(b.Pt, n)
		// A template that sets body copy above the density range keeps its own
		// size where the text fits at it; the bound slide then carries that size as
		// the item font_size (ListPlan), because the generator's own body
		// policy would set it back to the density range.
		raiseFrom = b.Pt
	}
	// finish judges the fill at pt and, for a short list, finds the spacing
	// that lifts it toward listTargetFill.
	finish := func(pt, h, widest float64) (bool, float64, float64) {
		gap := base(pt)
		reach := func(h float64) bool {
			fillH := b.fillHeightPt()
			if h < b.MinFill*fillH {
				return false
			}
			// The ink box (widest line by height) must cover a share of the
			// frame: five short lines in a wide frame read as an empty page.
			return b.MinInk <= 0 || widest/float64(width)*(h/fillH) >= b.MinInk
		}
		if b.SpaceToFill && b.MinFill > 0 && gaps > 0 && h < listTargetFill*height {
			gap = min(gap+(listTargetFill*height-h)/float64(gaps), max(pt*listMaxSpace, base(pt)))
			if gap > base(pt)+0.5 {
				gap = math.Round(gap)
				h2, _, _ := used(pt, gap)
				return reach(h2), pt, gap
			}
		}
		return reach(h), pt, 0
	}
	for pt := raiseFrom; pt > start+0.01; pt-- {
		h, widest, unmeasured := used(pt, base(pt))
		if unmeasured {
			return true, pt, 0
		}
		if h <= height {
			return finish(pt, h, widest)
		}
	}
	shrink := slotShrinkFloor
	if b.SingleLine {
		// A big figure in a narrow column is set smaller by the render's own fit
		// (go-slide-creator-fdjlj): it stays a headline figure down to this share.
		shrink = figureShrinkFloor
	}
	if b.NoShrink {
		shrink = 1
	}
	floor := max(start*shrink, slotMinPt)
	if floor > start {
		floor = start
	}
	for pt := start; pt >= floor-0.01; pt-- {
		h, widest, unmeasured := used(pt, base(pt))
		if unmeasured {
			return true, pt, 0
		}
		if h <= height {
			return finish(pt, h, widest)
		}
	}
	return false, 0, 0
}

// bodySizeForDensity mirrors generator.BodySizeForDensity: the size the
// generator sets body text in for n visible paragraphs. A template size inside
// the density's range is kept, any other becomes the range's target.
func bodySizeForDensity(templatePt float64, n int) float64 {
	target, lo, hi := 18.0, 16.0, 20.0
	switch {
	case n >= 10:
		target, lo, hi = 14, 12, 16
	case n >= 7:
		target, lo, hi = 16, 14, 18
	}
	if templatePt >= lo && templatePt <= hi {
		return templatePt
	}
	return target
}

// ListPlan is the type size and paragraph spacing a list slot's text is set
// in, when they differ from what the generator would choose (0 = no change).
// A template body size above the density range is kept where the text fits at
// it (go-slide-creator-xrsxv): the generator sets body text in the density
// range whatever the template says, so the bound slide names the size itself.
// A list that fills under listTargetFill of its frame is spaced to fill it
// (go-slide-creator-l5o31).
func (b SlotBox) ListPlan(paragraphs []string) (raisePt, spacePt float64) {
	if !b.DensityPt {
		return 0, 0
	}
	n := 0
	for _, p := range paragraphs {
		if strings.TrimSpace(p) != "" {
			n++
		}
	}
	fits, pt, space := b.plan(paragraphs)
	if !fits {
		return 0, 0
	}
	// Only a size at the layout's own is named: one below it is the render's to
	// choose (it keeps the designer's size where the text fits and shrinks it
	// where it does not), as for a slot filled by name.
	if pt > bodySizeForDensity(b.Pt, n)+0.01 && pt >= b.Pt-0.01 {
		raisePt = pt
	}
	return raisePt, space
}

// ListPlanGroups is ListPlan for a bullet_groups body.
func (b SlotBox) ListPlanGroups(groups []deckinput.BulletGroupInput) (raisePt, spacePt float64) {
	if !b.DensityPt {
		return 0, 0
	}
	fits, pt, space := b.planGroups(groups)
	if !fits {
		return 0, 0
	}
	if pt > bodySizeForDensity(b.Pt, groupParagraphs(groups))+0.01 {
		raisePt = pt
	}
	return raisePt, space
}

// FitsGroups is Fits for a bullet_groups body.
func (b SlotBox) FitsGroups(groups []deckinput.BulletGroupInput) (bool, float64) {
	ok, pt, _ := b.planGroups(groups)
	return ok, pt
}

// scriptWords counts the words of s as the fit findings do: whitespace-
// separated tokens, a run of Han, kana or full-width characters counting one
// word per two characters (go-slide-creator-o8okz).
func scriptWords(s string) int {
	n := 0
	for _, tok := range strings.Fields(s) {
		wide, other := 0, false
		for _, r := range tok {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0x3000 && r <= 0x303F) {
				wide++
			} else {
				other = true
			}
		}
		n += (wide + 1) / 2
		if other || wide == 0 {
			n++
		}
	}
	return n
}
