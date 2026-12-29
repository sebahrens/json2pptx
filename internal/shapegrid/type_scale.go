package shapegrid

import (
	"encoding/json"
	"math"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// minGrowScale is the smallest growth worth writing: under 2% the text keeps
// the size it was given.
const minGrowScale = 1.02

// shapeGrowScale measures how far a shape's text may grow under the type-scale
// policy mode: the largest scale, at most the policy's cap for the text's
// role, at which the block still fits the policy's share of the shape and no
// word breaks. It returns 1 and no paragraphs when the text does not grow.
// The scale is the shape's OWN answer; peers share the smallest of theirs
// (sharePeerGrowth).
func shapeGrowScale(spec *ShapeSpec, bounds pptx.RectEmu, overlay [4]int64, mode string, wide bool, bodyPt float64, keepSizes bool) (float64, []scaleParagraph) {
	if spec == nil || len(spec.Text) == 0 {
		return 1, nil
	}
	tb, err := ResolveTextInput(spec.Text)
	if err != nil || len(tb.Paragraphs) == 0 {
		return 1, nil
	}
	paras := scaleParagraphs(tb, spec.ThemeFonts)
	if len(paras) == 0 {
		return 1, nil
	}
	// Text grows inside the preset's own text rectangle: an ellipse holds it
	// in the inscribed square, so a hub label grown against the whole circle
	// broke a word that fitted at the size the pattern measured it at.
	width, height := scaledTextRect(presetTextBounds(spec, bounds), tb, overlay)
	if width <= 0 || height <= 0 {
		return 1, nil
	}
	target, caps := typeScalePolicy(mode, wide, bodyPt)
	if target == 0 {
		return 1, nil
	}
	maxScale := math.Inf(1)
	for i := range paras {
		cap := caps[paras[i].role]
		if ratio := cap / paras[i].fontPt; ratio < maxScale {
			maxScale = ratio
		}
	}
	maxScale = math.Min(maxScale, tokenGrowthCap(paras, width, marginedWidth(spec.Geometry, presetTextBounds(spec, bounds), tb, overlay)))
	if maxScale <= 1.01 {
		return 1, nil
	}
	availablePt := float64(height) / types.EMUPerPoint
	if !scaleBlockFits(paras, width, availablePt*target, 1) {
		return 1, nil
	}
	lo, hi := 1.0, maxScale
	// Grown text settles onto a scale step (snapShapeTextToScale) unless the
	// grid keeps its sizes, so the fit is measured at the sizes it will be
	// written at (Wave 20, go-slide-creator-1hdn1): a 14pt / 12pt pair that
	// grows 8% lands on 14 / 12 whatever 15 / 13pt would have needed.
	fits := func(scale float64) bool {
		return scaleBlockFitsAt(paras, width, availablePt*target, scale, !keepSizes)
	}
	if fits(maxScale) {
		lo = maxScale
	} else {
		for i := 0; i < 12; i++ {
			mid := (lo + hi) / 2
			if fits(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
	}
	// OOXML sizes are hundredths of a point. Rounding downward keeps the
	// measured <=80% fit promise even at a wrap boundary.
	if lo < minGrowScale {
		return 1, nil
	}
	return lo, paras
}

// presetTextBounds is bounds narrowed to the text rectangle of the shape's
// preset geometry (bounds itself for a rectangle).
func presetTextBounds(spec *ShapeSpec, bounds pptx.RectEmu) pptx.RectEmu {
	switch spec.Geometry {
	case "", "rect":
		return bounds
	}
	adj := make(map[string]int64, len(spec.Adjustments))
	for k, v := range spec.Adjustments {
		adj[k] = v
	}
	w, h := pptx.PresetTextRect(spec.Geometry, adj, bounds)
	if w <= 0 || h <= 0 || w > bounds.CX || h > bounds.CY {
		return bounds
	}
	return pptx.RectEmu{X: bounds.X, Y: bounds.Y, CX: w, CY: h}
}

// writeGrownText returns a private copy of spec with every paragraph grown by
// scale; spec itself when the scale is not worth writing. Both OOXML
// generation and preflight consume that copy, so they cannot disagree about
// the font that occupies the cell. Authored input is untouched.
func writeGrownText(spec *ShapeSpec, paras []scaleParagraph, scale float64) *ShapeSpec {
	if spec == nil || len(paras) == 0 || scale < minGrowScale {
		return spec
	}
	text, ok := writeScaledText(spec.Text, paras, scale)
	if !ok {
		return spec
	}
	copySpec := *spec
	copySpec.Text = text
	return &copySpec
}

type scaleParagraph struct {
	text       string
	fontPt     float64
	spaceAfter float64
	marginL    int64
	role       string
	bold       bool
	// face is the face the paragraph's fit is measured in; exact reports
	// that it is the face the paragraph renders in (pptx.ParagraphFitFace)
	// rather than the Liberation Sans stand-in.
	face  string
	exact bool
}

// exactTokenShare is the share of its line a token that must not break may
// take when it is measured in the face it renders in: the line less the
// rounding a renderer's own layout may differ by. A stand-in face keeps
// textfit.AtomicTokenWidthPct (go-slide-creator-5x4w4).
const exactTokenShare = 0.98

// tokenShare is the share of its line a must-not-break token may take.
func (p scaleParagraph) tokenShare() float64 {
	if p.exact {
		return exactTokenShare
	}
	return float64(textfit.AtomicTokenWidthPct) / 100
}

// tokenLine is the line a token w EMU wide at the pattern's size is held to as
// its text grows: the one inside the shape margin when it sat there, else the
// whole line the writer's inset clamp opens for a word wider than that. The
// clamp rescues a narrow box; it is not room to grow into — a heading grown
// into the margins sat edge to edge and the renderer broke "managemen / t"
// (go-slide-creator-jc65y).
func (p scaleParagraph) tokenLine(w float64, width, margined int64) float64 {
	if inner := float64(margined - p.marginL); w <= inner {
		return inner
	}
	return float64(width - p.marginL)
}

// marginedWidth is the text width inside the shape's unclamped margins. The
// text rectangle of a pointed step (homePlate, chevron) already stops short of
// the arrow's point, so a word there may take up to half of each margin: held
// to the whole margin, "Milestone" kept a chevron timeline and its dates at
// 12pt.
func marginedWidth(geometry string, bounds pptx.RectEmu, tb *pptx.TextBody, overlay [4]int64) int64 {
	insets := tb.Insets[0] + tb.Insets[2]
	if geometry == "homePlate" || geometry == "chevron" {
		insets /= 2
	}
	return bounds.CX - insets - overlay[0] - overlay[2]
}

// tokenWidth measures tok at pt in the paragraph's face and weight.
func (p scaleParagraph) tokenWidth(tok string, pt float64) (float64, bool) {
	w, err := textfit.MeasureStyledLineWidth(tok, p.face, pt, p.bold)
	return float64(w), err == nil
}

// tokenGrowthCap is the largest scale at which every token that fits its line
// at the pattern's size still fits: a word, or a whole KPI value ("12 days").
// Growth only ever fills spare height, so it must not be what breaks a label
// mid-word ("PRODUCTI / ON") or a value from its unit ("$4.2" / "M") — the
// pattern measured those whole and growth measures by line count alone. The
// token keeps textfit.AtomicTokenWidthPct of the width where the grower
// measures a stand-in face, not the template font (go-slide-creator-b7qqg.14 /
// .15), and exactTokenShare where it measures the template's own. A token
// between that share and the full line keeps its size; tokens already wider
// than their line at scale 1 do not cap growth.
func tokenGrowthCap(paras []scaleParagraph, width, margined int64) float64 {
	limit := math.Inf(1)
	for _, p := range paras {
		tokens := strings.Fields(p.text)
		if p.role == "kpi-value" {
			tokens = []string{strings.TrimSpace(p.text)}
		}
		for _, tok := range tokens {
			w, ok := p.tokenWidth(tok, p.fontPt)
			if !ok || w <= 0 {
				continue
			}
			line := p.tokenLine(w, width, margined)
			allowed := line * p.tokenShare()
			if allowed <= 0 || w > line {
				continue
			}
			limit = math.Min(limit, math.Max(allowed, w)/w)
		}
	}
	return limit
}

// scaleParagraphs lists a body's paragraphs for a fit decision. fonts are the
// theme typefaces the shape's text was sized in (ShapeSpec.ThemeFonts); zero
// for an authored grid, whose paragraphs measure in the stand-in face.
func scaleParagraphs(tb *pptx.TextBody, fonts pptx.ThemeFonts) []scaleParagraph {
	paras := make([]scaleParagraph, 0, len(tb.Paragraphs))
	hasKPI := false
	for _, p := range tb.Paragraphs {
		for _, run := range p.Runs {
			if float64(run.FontSize)/100 >= 28 && strings.IndexFunc(run.Text, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 {
				hasKPI = true
			}
		}
	}
	for _, p := range tb.Paragraphs {
		var text strings.Builder
		fontPt := 0.0
		bold := false
		for _, run := range p.Runs {
			text.WriteString(run.Text)
			if pt := float64(run.FontSize) / 100; pt > fontPt {
				fontPt = pt
			}
			bold = bold || run.Bold
		}
		if strings.TrimSpace(text.String()) == "" || fontPt <= 0 {
			return nil
		}
		face, exact := pptx.ParagraphFitFace(p, fonts)
		paras = append(paras, scaleParagraph{
			face: face, exact: exact,
			text: text.String(), fontPt: fontPt,
			spaceAfter: float64(p.SpaceAfter) / 100,
			marginL:    p.MarginL,
			role:       inferScaleRole(text.String(), fontPt, bold, len(tb.Paragraphs), hasKPI),
			bold:       bold,
		})
	}
	return paras
}

func inferScaleRole(text string, fontPt float64, bold bool, paragraphCount int, hasKPI bool) string {
	if fontPt >= 28 && len([]rune(text)) <= 25 && strings.IndexFunc(text, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 {
		return "kpi-value"
	}
	if (paragraphCount == 1 || hasKPI) && !bold && len([]rune(text)) <= 40 {
		return "caption"
	}
	return "body"
}

// wideGridEMU is the grid width from which the ceilings take the wide step:
// 10.5in. A 10in slide keeps a content area under it, a 13.33in slide's is
// about 11.5-12in, so the ceiling follows the template's own slide size rather
// than a constant (go-slide-creator-jbugk): a title at 40pt over body copy that
// stops at 14pt reads small on a wide slide.
const wideGridEMU = 9601200

// comfortableGrowFill is the share of a shape's room grown text may fill under
// "comfortable". Wave 20 (go-slide-creator-1hdn1): 0.85, up from 0.70, because
// grown text settles onto a scale step (snapShapeTextToScale) and peers share
// the smallest growth: at 0.70 one cell whose 14pt text took a third line held
// a whole row of pillars at 12pt.
const comfortableGrowFill = 0.85

// typeScalePolicy is the fill target and the per-role size caps of a scale
// mode. On a wide grid the comfortable caps take the next scale step (body
// 18pt, caption 14pt), the step presentation already allows on a narrow one.
//
// bodyPt is the template's own body size (ContentZone.BodyPt, 0 when unknown):
// the body cap is raised to the scale step at or below it, so a template that
// sets body text at 18pt or more is not held to 14pt on a narrower slide
// (tokens.GrowBodyCeilingPt, go-slide-creator-jbugk).
func typeScalePolicy(mode string, wide bool, bodyPt float64) (float64, map[string]float64) {
	switch mode {
	// Caps sit on the type scale (tokens.TypeScale*): grown text settles onto
	// a step through snapShapeTextToScale, so a cap between steps only adds
	// growth that the snap would take back.
	case "comfortable":
		body := tokens.GrowBodyCeilingPt(mode, wide, bodyPt)
		return comfortableGrowFill, map[string]float64{"body": body, "caption": tokens.GrowCaptionCeilingPt(body), "kpi-value": 40}
	case "presentation":
		body := tokens.GrowBodyCeilingPt(mode, wide, bodyPt)
		return 0.80, map[string]float64{"body": body, "caption": tokens.GrowCaptionCeilingPt(body), "kpi-value": 48}
	default:
		return 0, nil
	}
}

// TextGrowPolicy is the share of a shape a grown text block may fill and the
// body size it grows to, for a grid gridWidthEMU wide under a scale mode and a
// template body size of bodyPt: what a caller that sizes a cell for the text
// it will hold (a regions stack) needs to know in advance. Both are 0 when the
// mode does not grow text.
func TextGrowPolicy(mode string, gridWidthEMU int64, bodyPt float64) (fill, bodyCeilingPt float64) {
	fill, caps := typeScalePolicy(mode, gridWidthEMU >= wideGridEMU, bodyPt)
	return fill, caps["body"]
}

// GrownTextRowPt is the height of the shape that holds the text at sizePt
// (its largest run scaled to it) the way the growth policy accepts it: the
// block fills at most the policy's share of the room inside the vertical
// insets. width is the shape's width in EMU. ok is false when the text cannot
// be measured.
func GrownTextRowPt(text json.RawMessage, width int64, sizePt, fill float64) (float64, bool) {
	tb, err := ResolveTextInput(text)
	if err != nil || tb == nil || len(tb.Paragraphs) == 0 || fill <= 0 {
		return 0, false
	}
	paras := scaleParagraphs(tb, pptx.ThemeFonts{})
	if len(paras) == 0 {
		return 0, false
	}
	largest := 0.0
	for _, p := range paras {
		largest = math.Max(largest, p.fontPt)
	}
	const tall = int64(1) << 40
	inner, innerH := scaledTextRect(pptx.RectEmu{CX: width, CY: tall}, tb, [4]int64{})
	if inner <= 0 || largest <= 0 {
		return 0, false
	}
	scale := sizePt / largest
	height := 0.0
	for _, p := range paras {
		usable := inner - p.marginL
		if usable <= 0 {
			return 0, false
		}
		pt := p.fontPt * scale
		m, err := textfit.MeasureRun(p.text, p.face, pt, usable, 0)
		if err != nil {
			return 0, false
		}
		height += float64(m.Lines)*pt*textLineHeightFactor + p.spaceAfter
	}
	insets := float64(tall-innerH) / types.EMUPerPoint
	return height/fill + insets, true
}

// scaledTextRect is the text area the writer leaves inside bounds: the body's
// insets plus any icon-overlay reservation, clamped exactly as the writer
// clamps a degenerate shape (pptx.EffectiveTextInsets).
func scaledTextRect(bounds pptx.RectEmu, tb *pptx.TextBody, overlay [4]int64) (int64, int64) {
	body := *tb
	for i := range body.Insets {
		body.Insets[i] += overlay[i]
	}
	insets := pptx.EffectiveTextInsets(&body, bounds)
	return bounds.CX - insets[0] - insets[2], bounds.CY - insets[1] - insets[3]
}

func scaleBlockFits(paras []scaleParagraph, width int64, targetHeightPt, scale float64) bool {
	return scaleBlockFitsAt(paras, width, targetHeightPt, scale, false)
}

// scaleBlockFitsAt is scaleBlockFits with the grown sizes settled onto the type
// scale when snap is set; a display figure keeps its size, as the snap leaves it.
func scaleBlockFitsAt(paras []scaleParagraph, width int64, targetHeightPt, scale float64, snap bool) bool {
	height := 0.0
	for _, p := range paras {
		usableWidth := width - p.marginL
		if usableWidth <= 0 {
			return false
		}
		pt := p.fontPt * scale
		if snap && p.role != "kpi-value" && !isDisplayFigure(p.text) {
			pt = float64(tokens.SnapTextHPt(int(math.Round(pt*100)))) / 100
		}
		m, err := textfit.MeasureRun(p.text, p.face, pt, usableWidth, 0)
		if err != nil {
			return false
		}
		height += float64(m.Lines)*pt*textLineHeightFactor + p.spaceAfter
		if height > targetHeightPt {
			return false
		}
	}
	return true
}

func writeScaledText(raw json.RawMessage, paras []scaleParagraph, scale float64) (json.RawMessage, bool) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		out, err := json.Marshal(map[string]any{"content": text, "size": scaledSize(paras[0].fontPt, scale)})
		return out, err == nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil, false
	}
	if rawParas, ok := obj["paragraphs"]; ok {
		var defs []map[string]json.RawMessage
		if json.Unmarshal(rawParas, &defs) != nil || len(defs) != len(paras) {
			return nil, false
		}
		for i := range defs {
			defs[i]["size"], _ = json.Marshal(scaledSize(paras[i].fontPt, scale))
			// A suffix run (a unit beside its figure) keeps its proportion.
			var suffixSize float64
			if json.Unmarshal(defs[i]["suffix_size"], &suffixSize) == nil && suffixSize > 0 {
				defs[i]["suffix_size"], _ = json.Marshal(scaledSize(suffixSize, scale))
			}
		}
		obj["paragraphs"], _ = json.Marshal(defs)
	} else {
		obj["size"], _ = json.Marshal(scaledSize(paras[0].fontPt, scale))
	}
	out, err := json.Marshal(obj)
	return out, err == nil
}

func scaledSize(fontPt, scale float64) float64 {
	return math.Floor(fontPt*scale*100+1e-8) / 100
}

// snapShapeTextToScale settles every sized paragraph of a resolved shape onto
// the type scale (go-slide-creator-30471): off-scale pattern sizes such as
// 13/15/16/17/20/22pt become the step at or below them (12/14/14/14/18/18pt).
// Display figures — a short run containing a digit at 18pt or more, such as a
// step numeral, or a paragraph its pattern marks "figure" at FigureMinSizePt
// or more, such as a KPI value — keep their measured size, as does text under
// the caption step (footnotes) or at the display step and above. Snapping only
// shrinks, so fit and readability floors (which sit on scale steps) hold.
// Like writeGrownText it rewrites a private copy consumed by both OOXML
// generation and preflight; the authored input is untouched. keepPt, when
// set, is a size the composition policy stepped a heading to and that stays
// as written (compose.go composeZoomHeadingPt); keep is the set of sizes the
// FitTree pass wrote that stay as written (Grid.fitKeep).
func snapShapeTextToScale(spec *ShapeSpec, keepPt float64, keep map[float64]bool) *ShapeSpec {
	if spec == nil || len(spec.Text) == 0 {
		return spec
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(spec.Text, &obj) != nil {
		return spec // string shorthand renders at the 14pt default, a scale step
	}
	changed := false
	snap := func(size float64, marked bool, texts ...string) (float64, bool) {
		if size <= 0 || keepsFigureSize(size, marked) || (keepPt > 0 && size == keepPt) || keep[size] {
			return size, false
		}
		for _, t := range texts {
			if size >= 18 && isDisplayFigure(t) {
				return size, false
			}
		}
		hpt := int(math.Round(size * 100))
		snapped := tokens.SnapTextHPt(hpt)
		if snapped == hpt {
			return size, false
		}
		return float64(snapped) / 100, true
	}
	if rawParas, ok := obj["paragraphs"]; ok {
		var defs []map[string]json.RawMessage
		if json.Unmarshal(rawParas, &defs) != nil {
			return spec
		}
		for i := range defs {
			var size float64
			var content string
			var marked bool
			_ = json.Unmarshal(defs[i]["size"], &size)
			_ = json.Unmarshal(defs[i]["content"], &content)
			_ = json.Unmarshal(defs[i]["figure"], &marked)
			if s, ok := snap(size, marked, content); ok {
				defs[i]["size"], _ = json.Marshal(s)
				changed = true
			}
		}
		if !changed {
			return spec
		}
		obj["paragraphs"], _ = json.Marshal(defs)
	} else {
		var size float64
		var content string
		_ = json.Unmarshal(obj["size"], &size)
		_ = json.Unmarshal(obj["content"], &content)
		s, ok := snap(size, false, strings.Split(content, "\n")...)
		if !ok {
			return spec
		}
		obj["size"], _ = json.Marshal(s)
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return spec
	}
	copySpec := *spec
	copySpec.Text = out
	return &copySpec
}

// FigureMinSizePt is the smallest size a paragraph marked "figure" keeps as
// measured: the floor a KPI value is fitted down to. Below it the mark is
// ignored and the text settles onto the scale like any other.
const FigureMinSizePt = 16.0

// keepsFigureSize reports whether a paragraph its pattern marked as a display
// figure is written at its measured size.
func keepsFigureSize(size float64, marked bool) bool {
	return marked && size >= FigureMinSizePt
}

// isDisplayFigure reports a short run that states a figure or numeral. A
// phrase with two or more long words is a heading that happens to carry a
// number ("FY26 management accounts"): scaled as a figure it grew apart from
// its sibling headings (go-slide-creator-jc65y).
func isDisplayFigure(text string) bool {
	text = strings.TrimSpace(text)
	hasDigit := func(t string) bool { return strings.IndexFunc(t, unicode.IsDigit) >= 0 }
	if text == "" || len([]rune(text)) > 25 || !hasDigit(text) {
		return false
	}
	long := 0
	for _, w := range strings.Fields(text) {
		if !hasDigit(w) && len([]rune(strings.TrimFunc(w, unicode.IsPunct))) >= figurePhraseWordRunes {
			long++
		}
	}
	return long < 2
}

// figurePhraseWordRunes is the length from which a word without digits counts
// as prose beside a figure.
const figurePhraseWordRunes = 5
