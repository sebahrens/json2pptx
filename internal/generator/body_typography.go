package generator

import (
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// BodySizePolicy is the presentation-size range for one body-text density.
// Sizes are in hundredths of a point. A template size inside the range is
// preserved; one outside it is normalised to TargetHPt before measured fit.
type BodySizePolicy struct {
	TargetHPt int
	MinHPt    int
	MaxHPt    int
}

// BodySizeForDensity returns the effective base font and allowed range for a
// body placeholder. Density counts visible paragraphs (including group heads).
func BodySizeForDensity(templateHPt, density int) (int, BodySizePolicy) {
	policy := BodySizePolicy{TargetHPt: 1800, MinHPt: 1600, MaxHPt: 2000}
	switch {
	case density >= 10:
		policy = BodySizePolicy{TargetHPt: 1400, MinHPt: 1200, MaxHPt: 1600}
	case density >= 7:
		policy = BodySizePolicy{TargetHPt: 1600, MinHPt: 1400, MaxHPt: 1800}
	}
	if templateHPt >= policy.MinHPt && templateHPt <= policy.MaxHPt {
		return templateHPt, policy
	}
	return policy.TargetHPt, policy
}

// The deck type scales (meta.type_scale) the body policy reads. An empty
// scale is the raw default and leaves the density policy as it is.
const (
	bodyScaleCompact      = "compact"
	bodyScalePresentation = "presentation"
)

// BodySizeForScale is BodySizeForDensity under the deck's type_scale: the
// target moves inside the density policy's range (go-slide-creator-a527w).
// "compact" sets the body at the range's low end, so more text holds;
// "presentation" asks for its high end, which RaiseBodyForScale takes only as
// far as the placeholder holds the text; "comfortable" and "" keep the
// policy's own choice.
func BodySizeForScale(templateHPt, density int, scale string) (int, BodySizePolicy) {
	base, policy := BodySizeForDensity(templateHPt, density)
	if scale == bodyScaleCompact && base > policy.MinHPt {
		base = policy.MinHPt
	}
	return base, policy
}

// RaiseBodyForScale is the presentation scale's half of BodySizeForScale:
// from the policy's top size down in 1pt steps, the largest size above base at
// which params (a measured placeholder, FontSizeHPt aside) hold the text with
// no shrink; base when none does or the scale is not "presentation".
func RaiseBodyForScale(base int, policy BodySizePolicy, scale string, params textfit.Params) int {
	if scale != bodyScalePresentation {
		return base
	}
	for size := policy.MaxHPt; size > base; size -= 100 {
		p := params
		p.FontSizeHPt = size
		if r, err := textfit.Calculate(p); err == nil && !r.Overflow && r.FontScale <= 0 && r.LnSpcReduction <= 0 {
			return size
		}
	}
	return base
}

// NewBodyScaleFinding reports a slide that cannot honour the deck's
// type_scale: "presentation" asks for the policy's top body size and the
// text renders at baseHPt after the measured fit's shrink (scale, thousandths).
// It reuses TEXT_SIZE_OFF_TARGET (info): the remedy is less text or a split,
// not a different scale. nil when honoured.
func NewBodyScaleFinding(path, scale string, baseHPt int, policy BodySizePolicy, fontScale int) *patterns.FitFinding {
	if scale != bodyScalePresentation || baseHPt <= 0 {
		return nil
	}
	if fontScale <= 0 {
		fontScale = 100000
	}
	effectiveHPt := baseHPt * fontScale / 100000
	if effectiveHPt >= policy.MaxHPt {
		return nil
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path, Code: patterns.ErrCodeTextSizeOffTarget,
			Message: fmt.Sprintf("type_scale presentation asks for %.0fpt body text; this slide holds it at %.1fpt (shorten the text or split the slide)", float64(policy.MaxHPt)/100, float64(effectiveHPt)/100),
		},
		Action: "info",
	}
}

// LeadStepHPt is the scale step between a body_and_lead lead paragraph and
// its supporting bullets; LeadMinHPt is the lead's floor.
const (
	LeadStepHPt = 200
	LeadMinHPt  = 1600
)

// LeadSizeFor returns the lead-paragraph size for a bullet base size.
func LeadSizeFor(bulletHPt int) int {
	lead := bulletHPt + LeadStepHPt
	if lead < LeadMinHPt {
		lead = LeadMinHPt
	}
	return lead
}

// applyLeadParagraphSizes sizes the first cfg.leadParagraphs paragraphs one
// step above the size the bullets actually render at: their explicit run
// size (density-normalised or authored), else the shape list style's size
// for their level, else the density base or the inherited size.
func applyLeadParagraphSizes(shape *shapeXML, cfg *autofitConfig) {
	if cfg.leadParagraphs <= 0 || shape.TextBody == nil {
		return
	}
	rest := shape.TextBody.Paragraphs[min(cfg.leadParagraphs, len(shape.TextBody.Paragraphs)):]
	base := extractFontSizeFromParagraphs(rest)
	if base == 0 && len(rest) > 0 && shape.TextBody.ListStyle != nil {
		level := 0
		if rest[0].Properties != nil && rest[0].Properties.Level != nil {
			level = *rest[0].Properties.Level
		}
		base = listStyleLevelSize(shape.TextBody.ListStyle.Inner, level)
	}
	if base == 0 {
		base = cfg.bodyBaseHPt
	}
	if base == 0 {
		base = cfg.authoredFontSizeHPt
	}
	if base == 0 && cfg.inherited != nil {
		base = cfg.inherited.SizeHPt
	}
	if base == 0 {
		return
	}
	size := fmt.Sprint(LeadSizeFor(base))
	for i := 0; i < cfg.leadParagraphs && i < len(shape.TextBody.Paragraphs); i++ {
		para := &shape.TextBody.Paragraphs[i]
		for j := range para.Runs {
			if para.Runs[j].RunProperties == nil {
				para.Runs[j].RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			para.Runs[j].RunProperties.FontSize = size
		}
	}
}

// listStyleLevelSize returns the defRPr size declared for a 0-based level
// in a list style, or 0.
func listStyleLevelSize(inner string, level int) int {
	return parseSzAttr(listStyleLevelBlock(inner, level))
}

// extractFontSizeFromParagraphs returns the first explicit run size, or 0.
func extractFontSizeFromParagraphs(paras []paragraphXML) int {
	for _, p := range paras {
		for _, r := range p.Runs {
			if r.RunProperties != nil && r.RunProperties.FontSize != "" {
				var v int
				if _, err := fmt.Sscan(r.RunProperties.FontSize, &v); err == nil && v > 0 {
					return v
				}
			}
		}
	}
	return 0
}

func normalizeBodyTypography(shape *shapeXML, cfg *autofitConfig) {
	if !cfg.bodyTypography || shape.TextBody == nil || len(shape.TextBody.Paragraphs) == 0 {
		return
	}
	cfg.bodySourceHPt = extractFontSizeFromShape(shape)
	if cfg.bodySourceHPt == 0 && cfg.inherited != nil {
		cfg.bodySourceHPt = cfg.inherited.SizeHPt
	}
	// Display-size placeholders are deliberate design elements, not regular
	// body copy. Preserve their declared style and usual measured fit.
	if cfg.bodySourceHPt > 4000 {
		cfg.bodyTypography = false
		return
	}
	shape.bodySourceHPt = cfg.bodySourceHPt
	cfg.bodyBaseHPt, cfg.bodyPolicy = framedBodySize(cfg.bodySourceHPt, len(shape.TextBody.Paragraphs), cfg.typeScale, cfg.frame)
	holds := templateSizeHolds(shape, cfg)
	if holds {
		// The designer's own size is kept wherever the text fits it: the
		// density policy only steps in on measured overflow.
		cfg.bodyBaseHPt = cfg.bodySourceHPt
	} else if cfg.bodyBaseHPt > cfg.bodySourceHPt && cfg.bodySourceHPt > 0 {
		// A box drawn for 11pt labels does not take them at 18pt: the largest
		// size that holds stays, the template's own at worst
		// (go-slide-creator-bliax, s1f4t, 2iod1).
		cfg.bodyBaseHPt = raisedBodySize(shape, cfg)
	}
	if cfg.bodyBaseHPt != cfg.bodySourceHPt || bodyLevelSizeDiffers(shape, cfg.bodyPolicy, holds) {
		setBodyRunSizes(shape, cfg.bodyBaseHPt)
	}
	raiseBodyForScale(shape, cfg)
	raiseSparseBody(shape, cfg)
}

// templateSizeHolds reports whether the body text fits its placeholder at the
// size the template declares, measured in the font the layout uses with no
// shrink: then that size is the one to render. A size that is not declared, or
// a placeholder whose geometry is unknown, leaves the density policy in charge.
func templateSizeHolds(shape *shapeXML, cfg *autofitConfig) bool {
	if cfg.bodySourceHPt <= 0 || cfg.typeScale == bodyScaleCompact {
		return false
	}
	widthEMU, heightEMU := getShapeDimensions(shape)
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if widthEMU <= 0 || heightEMU <= 0 || len(texts) == 0 {
		return false
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	return TemplateSizeHolds(params, cfg.bodySourceHPt)
}

// raisedBodySize is the size the density policy's raise of the template's own
// size settles on: the largest size from the raised one down, in 1pt steps and
// inside the policy's target range, at which the body text still fits its
// placeholder without a shrink; the template's own size when none does. A
// placeholder whose size is unknown (no geometry) keeps the raise
// (go-slide-creator-2iod1: it was all or nothing, so a body that held at 16pt
// fell back to 14pt).
func raisedBodySize(shape *shapeXML, cfg *autofitConfig) int {
	widthEMU, heightEMU := getShapeDimensions(shape)
	if widthEMU <= 0 || heightEMU <= 0 {
		return cfg.bodyBaseHPt
	}
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if len(texts) == 0 {
		return cfg.bodyBaseHPt
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	return SteppedBodyRaise(params, cfg.bodySourceHPt, cfg.bodyBaseHPt, cfg.bodyPolicy.MinHPt)
}

// SteppedBodyRaise walks from the raised size down in 1pt steps to the policy's
// minimum (never to or below the template's own size) and returns the first at
// which params hold the text with no shrink; sourceHPt when none does. Text
// that cannot be measured keeps the raise.
func SteppedBodyRaise(params textfit.Params, sourceHPt, raisedHPt, minHPt int) int {
	for size := raisedHPt; size > sourceHPt && size >= minHPt; size -= 100 {
		p := params
		p.FontSizeHPt = size
		res, err := textfit.Calculate(p)
		if err != nil {
			return raisedHPt
		}
		if !res.Overflow && res.FontScale <= 0 {
			return size
		}
	}
	return sourceHPt
}

// RaisedBodyHolds reports whether text written at raisedHPt fits the box with no
// shrink: the raise as a whole, before it steps down.
func RaisedBodyHolds(widthEMU, heightEMU int64, fontName string, paragraphs []string, raisedHPt int) bool {
	res, err := textfit.Calculate(textfit.Params{WidthEMU: widthEMU, HeightEMU: heightEMU, FontSizeHPt: raisedHPt, FontName: fontName, Paragraphs: paragraphs, PlaceholderInsets: true})
	return err != nil || (!res.Overflow && res.FontScale <= 0)
}

// RaisedBodySize is raisedBodySize for a caller that holds the box and the
// text, not the generated shape (the fit report's placeholder check).
func RaisedBodySize(widthEMU, heightEMU int64, fontName string, paragraphs []string, sourceHPt, raisedHPt, minHPt, lineSpacingPct int) int {
	p := textfit.Params{WidthEMU: widthEMU, HeightEMU: heightEMU, FontName: fontName, Paragraphs: paragraphs, PlaceholderInsets: true}
	if lineSpacingPct > 0 {
		p.LineSpacing = baseLineSpacing * float64(lineSpacingPct) / 100.0
	}
	if sourceHPt > 0 && TemplateSizeHolds(p, sourceHPt) {
		return sourceHPt
	}
	return SteppedBodyRaise(p, sourceHPt, raisedHPt, minHPt)
}

// TemplateSizeHolds reports whether params (a measured placeholder,
// FontSizeHPt aside) hold the text at the template's own size with no shrink.
// Then the render keeps that size and the density policy does not raise or
// lower it.
func TemplateSizeHolds(params textfit.Params, sourceHPt int) bool {
	if sourceHPt <= 0 {
		return false
	}
	params.FontSizeHPt = sourceHPt
	res, err := textfit.Calculate(params)
	return err == nil && !res.Overflow && res.FontScale <= 0 && res.LnSpcReduction <= 0
}

// framedBodySize is BodySizeForScale on a slide of frame scale k: the density
// ranges are the standard slide's, so the template's size is mapped to the
// standard frame, normalised there and mapped back. On a 6.3in slide a body of
// 18pt under a 14pt title is the reference size left unscaled
// (go-slide-creator-cm96b). 0 and 1 are the standard frame.
func framedBodySize(templateHPt, density int, scale string, k float64) (int, BodySizePolicy) {
	if k <= 0 || k == 1 {
		return BodySizeForScale(templateHPt, density, scale)
	}
	up := func(v int) int { return int(math.Round(float64(v) * k)) }
	base, policy := BodySizeForScale(int(math.Round(float64(templateHPt)/k)), density, scale)
	return up(base), BodySizePolicy{TargetHPt: up(policy.TargetHPt), MinHPt: up(policy.MinHPt), MaxHPt: up(policy.MaxHPt)}
}

// bodyLevelSizeDiffers reports whether the paragraphs sit on a list level
// whose own size is not the base size: a layout that declares 20pt for its
// first level while the bullets are written on the master's third (the first
// level that carries a bullet) renders them at that level's 14pt, not at the
// size the density policy measured. A level the layout leaves undeclared, or
// declares outside the density range, then needs the sizes written
// (go-slide-creator-jbugk).
func bodyLevelSizeDiffers(shape *shapeXML, policy BodySizePolicy, templateHolds bool) bool {
	levelOf := func(p paragraphXML) int {
		if p.Properties != nil && p.Properties.Level != nil {
			return *p.Properties.Level
		}
		return 0
	}
	for _, p := range shape.TextBody.Paragraphs {
		level := levelOf(p)
		if level == 0 {
			continue // the first level is what the policy measured
		}
		declared := 0
		if shape.TextBody.ListStyle != nil {
			declared = listStyleLevelSize(shape.TextBody.ListStyle.Inner, level)
		}
		// A size the layout declares for the level is the template's own
		// hierarchy: kept when the text fits it, and inside the density range.
		if declared > 0 && templateHolds {
			continue
		}
		if declared < policy.MinHPt || declared > policy.MaxHPt {
			return true
		}
	}
	return false
}

// A short list used to stop below the template's own body size and leave the
// rest of its placeholder empty under a 40pt title. Under the comfortable and
// presentation scales it takes larger steps while the text fills no more than
// sparseBodyTargetFill of the placeholder, up to the template's own body size
// (go-slide-creator-a527w, jbugk): type stays within the template's sizes.
const (
	sparseBodyMaxParagraphs = 6
	sparseBodyTargetFill    = 0.62
	sparseBodyStepHPt       = 200
	sparseBodyHardCapHPt    = 2800
)

// SparseBodyCeilingHPt is the largest size a short list grows to: under
// presentation the top of the body range or the template's own body size (up to
// 28pt), whichever is larger; under comfortable the template's own size. 0 means no growth (compact, or the raw default scale).
func SparseBodyCeilingHPt(sourceHPt int, policy BodySizePolicy, scale string) int {
	if scale != "comfortable" && scale != bodyScalePresentation {
		return 0
	}
	if scale == bodyScalePresentation {
		return max(policy.MaxHPt, min(sourceHPt, sparseBodyHardCapHPt))
	}
	// The default scale never takes a list above the template's own body size:
	// a designer's 14pt text box is not grown to 20pt to fill its frame
	// (go-slide-creator-it378).
	return min(sourceHPt, sparseBodyHardCapHPt)
}

// SparseBodySizeHPt is the size a list of at most sparseBodyMaxParagraphs
// paragraphs takes in the measured placeholder p: the largest step above base,
// up to ceiling, at which the text holds with no shrink and fills at most
// sparseBodyTargetFill of the placeholder; base when none does.
func SparseBodySizeHPt(base, ceiling int, p textfit.Params) int {
	if ceiling <= base || len(p.Paragraphs) == 0 || len(p.Paragraphs) > sparseBodyMaxParagraphs || p.HeightEMU <= 0 {
		return base
	}
	for size := ceiling; size > base; size -= sparseBodyStepHPt {
		q := p
		q.FontSizeHPt = size
		r, err := textfit.Calculate(q)
		if err != nil || r.Overflow || r.FontScale > 0 || r.LnSpcReduction > 0 {
			continue
		}
		if h, err := textfit.MeasureHeight(q); err == nil && float64(h) <= sparseBodyTargetFill*float64(p.HeightEMU) {
			return size
		}
	}
	return base
}

// The share of its placeholder a short list fills under which it is centred
// instead of hung from the top: from SparseBodyCentreMinFill (a list that thin
// is SPARSE_PLACEHOLDER's, not an imbalance) up to SparseBodyCentreMaxFill.
const (
	SparseBodyCentreMinFill = 0.25
	SparseBodyCentreMaxFill = 0.50
)

// SparseBodyPlan is the size a short list takes in the measured placeholder p
// (base is the body size it starts from) and whether it is then centred in the
// placeholder: it still fills under half of it. fill is the measured share at
// the planned size.
func SparseBodyPlan(base, ceiling int, p textfit.Params) (sizeHPt int, fill float64, centred bool) {
	if ceiling <= 0 || len(p.Paragraphs) > sparseBodyMaxParagraphs {
		return base, 0, false
	}
	sizeHPt = SparseBodySizeHPt(base, ceiling, p)
	p.FontSizeHPt = sizeHPt
	h, err := textfit.MeasureHeight(p)
	if err != nil || h <= 0 || p.HeightEMU <= 0 {
		return sizeHPt, 0, false
	}
	fill = float64(h) / float64(p.HeightEMU)
	return sizeHPt, fill, fill >= SparseBodyCentreMinFill && fill < SparseBodyCentreMaxFill
}

// raiseSparseBody applies SparseBodyPlan to a populated body placeholder: the
// larger size, and a centred anchor where the list still fills under half of
// it and the template hangs its body from the top.
func raiseSparseBody(shape *shapeXML, cfg *autofitConfig) {
	ceiling := SparseBodyCeilingHPt(cfg.bodySourceHPt, cfg.bodyPolicy, cfg.typeScale)
	if ceiling <= 0 {
		return
	}
	widthEMU, heightEMU := getShapeDimensions(shape)
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if widthEMU <= 0 || heightEMU <= 0 || len(texts) == 0 || len(texts) > sparseBodyMaxParagraphs {
		return
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	size, _, centred := SparseBodyPlan(cfg.bodyBaseHPt, ceiling, params)
	if size != cfg.bodyBaseHPt {
		cfg.bodyBaseHPt = size
		setBodyRunSizes(shape, size)
	}
	if bp := shape.TextBody.BodyProperties; centred && bp != nil && (bp.Anchor == "" || bp.Anchor == "t") {
		bp.Anchor = "ctr"
	}
}

// raiseBodyForScale takes the presentation scale's larger body size when the
// placeholder holds the text at it.
func raiseBodyForScale(shape *shapeXML, cfg *autofitConfig) {
	if cfg.typeScale != bodyScalePresentation || cfg.bodyBaseHPt >= cfg.bodyPolicy.MaxHPt {
		return
	}
	widthEMU, heightEMU := getShapeDimensions(shape)
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if widthEMU <= 0 || heightEMU <= 0 || len(texts) == 0 {
		return
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	if raised := RaiseBodyForScale(cfg.bodyBaseHPt, cfg.bodyPolicy, cfg.typeScale, params); raised != cfg.bodyBaseHPt {
		cfg.bodyBaseHPt = raised
		setBodyRunSizes(shape, raised)
	}
}

func shouldNormalizeBodyTypography(shape *shapeXML, item ContentItem) bool {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if item.FontSize != 0 || ph == nil || (ph.Type != "" && ph.Type != "body" && ph.Type != "obj") ||
		classifyShapeRole(shape) == RoleDisclosure || isTitleShape(shape) || isTitlePlaceholder(item.PlaceholderID) || strings.Contains(strings.ToLower(item.PlaceholderID), "subtitle") {
		return false
	}
	switch item.Type {
	case ContentText, ContentBullets, ContentBodyAndBullets, ContentBodyAndLead, ContentBulletGroups:
		return true
	default:
		return false
	}
}

// setBodyRunSizes gives every populated run a concrete size so master and
// layout inheritance cannot reintroduce the off-target font at render time.
// Deeper bullet levels retain a 2pt hierarchy relative to the first level.
func setBodyRunSizes(shape *shapeXML, baseHPt int) {
	if shape.TextBody == nil {
		return
	}
	baseLevel := 0
	foundLevel := false
	for _, para := range shape.TextBody.Paragraphs {
		if para.Properties != nil && para.Properties.Level != nil {
			level := *para.Properties.Level
			if !foundLevel || level < baseLevel {
				baseLevel = level
				foundLevel = true
			}
		}
	}
	for i := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[i]
		size := baseHPt
		if foundLevel && para.Properties != nil && para.Properties.Level != nil && *para.Properties.Level > baseLevel {
			size -= (*para.Properties.Level - baseLevel) * 200
			if size < 1000 {
				size = 1000
			}
		}
		for j := range para.Runs {
			run := &para.Runs[j]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			run.RunProperties.FontSize = fmt.Sprint(size)
		}
		if para.Properties != nil && para.Properties.Inner != "" {
			para.Properties.Inner = szRegexp.ReplaceAllString(para.Properties.Inner, fmt.Sprintf(`sz="%d"`, size))
		}
	}
	// A list style with explicit sizes can size bullet glyphs independently of
	// their text. Bring it into the same range; individual runs above retain the
	// deeper-level hierarchy.
	if shape.TextBody.ListStyle != nil && strings.Contains(shape.TextBody.ListStyle.Inner, `sz="`) {
		shape.TextBody.ListStyle.Inner = szRegexp.ReplaceAllString(shape.TextBody.ListStyle.Inner, fmt.Sprintf(`sz="%d"`, baseHPt))
	}
}

// emitBodySizeFinding distinguishes an automatic template correction from a
// genuinely undersized result after content-aware autofit.
func emitBodySizeFinding(cfg *autofitConfig, scale int) {
	if cfg.findings == nil || !cfg.bodyTypography || cfg.bodyBaseHPt == 0 {
		return
	}
	if finding := bodyFinding(cfg.findingPath, cfg.typeScale, cfg.bodySourceHPt, cfg.bodyBaseHPt, cfg.bodyPolicy, scale); finding != nil {
		*cfg.findings = append(*cfg.findings, *finding)
	}
}

// bodyFinding is the one body-size finding of a placeholder: the actionable
// review of a size under the density range first, then the type_scale finding
// of a scale the slide cannot honour, then the info of a template correction.
func bodyFinding(path, typeScale string, sourceHPt, baseHPt int, policy BodySizePolicy, fontScale int) *patterns.FitFinding {
	f := NewBodySizeFinding(path, sourceHPt, baseHPt, policy, fontScale)
	if f != nil && f.Action == "review" {
		return f
	}
	if g := NewBodyScaleFinding(path, typeScale, baseHPt, policy, fontScale); g != nil {
		return g
	}
	return f
}

// NewBodySizeFinding is shared by render and preflight so a template-native
// outlier receives the same code, range, and remedy on either path.
func NewBodySizeFinding(path string, sourceHPt, baseHPt int, policy BodySizePolicy, scale int) *patterns.FitFinding {
	if baseHPt <= 0 {
		return nil
	}
	if scale <= 0 {
		scale = 100000
	}
	effectiveHPt := baseHPt * scale / 100000
	normalized := sourceHPt != baseHPt
	offTarget := effectiveHPt < policy.MinHPt || effectiveHPt > policy.MaxHPt
	if effectiveHPt <= sourceHPt && (effectiveHPt > policy.MaxHPt || (!normalized && scale >= 100000)) {
		// The template's own body size is the ceiling a short list grows to
		// under the comfortable / presentation scales (SparseBodyCeilingHPt),
		// and the size the engine leaves a box drawn for smaller text: a
		// layout that declares 24pt, or 12pt, for its body and keeps it
		// unshrunk is not off target (go-slide-creator-7kpcz). A size above
		// the template's, or one autofit shrank, still is.
		offTarget = false
	}
	if !normalized && !offTarget {
		return nil
	}
	action := "info"
	// Worded as what the slide gets, not as a change to the template: the
	// layout keeps its own body size, this slide's text is set for its content.
	message := fmt.Sprintf("body text normalised to %.1fpt for this slide's content density; the template's body size (%.1fpt) is unchanged and no edit is needed", float64(baseHPt)/100, float64(sourceHPt)/100)
	if sourceHPt == 0 {
		message = fmt.Sprintf("body text normalised to %.1fpt for this slide's content density; no edit is needed", float64(baseHPt)/100)
	}
	var fix *patterns.FixSuggestion
	if offTarget {
		action = "review"
		message = fmt.Sprintf("body text fits at %.1fpt, outside the %.1f–%.1fpt target range for content density", float64(effectiveHPt)/100, float64(policy.MinHPt)/100, float64(policy.MaxHPt)/100)
		fix = &patterns.FixSuggestion{Kind: "reduce_text", Params: map[string]any{
			"strategy": "split", "actual_pt": float64(effectiveHPt) / 100,
			"min_pt": float64(policy.MinHPt) / 100,
		}}
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path, Code: patterns.ErrCodeTextSizeOffTarget,
			Message: message, Fix: fix,
		},
		Action: action,
	}
}
