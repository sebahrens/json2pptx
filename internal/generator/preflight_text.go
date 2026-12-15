// This file holds the preflight predictors for text-autofit render-time
// findings (text_trimmed, readability_trimmed).
//
// These detectors mirror the trimming logic in applySmartAutofitWithOptions
// without rendering. Given a placeholder's geometry, font, and the paragraphs
// to be populated, they predict whether the engine would trim trailing
// paragraphs to meet the readability floor (62.5%) or to fit the placeholder —
// and, when the text fits but only by shrinking under the readable minimum for
// its role, that too (TEXT_BELOW_READABLE_MIN).

package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// readabilityMinScale matches text_autofit.go: 62.5% (62500/1000) — below
// this scale, trimForReadability removes trailing paragraphs.
const readabilityMinScale = 62500

// readabilityTrimMinParas matches trimForReadability: needs > 6 paragraphs to
// consider readability trimming.
const readabilityTrimMinParas = 6

// overflowTrimMinParas matches trimOverflowParagraphs: needs > 2 paragraphs
// to consider trimming trailing content.
const overflowTrimMinParas = 2

// TextAutofitPreflightInput describes a placeholder text body whose
// render-time autofit behaviour should be predicted.
type TextAutofitPreflightInput struct {
	// Path is the JSON pointer to the populated placeholder.
	Path string
	// Paragraphs is the list of paragraph strings that will populate the placeholder.
	Paragraphs []string
	// WidthEMU is the placeholder width in EMU.
	WidthEMU int64
	// HeightEMU is the placeholder height in EMU.
	HeightEMU int64
	// FontSizeHPt is the font size in hundredths of a point (e.g. 2000 = 20pt).
	FontSizeHPt int
	// NormalizeBody predicts the same density-aware template correction as
	// generated regular body placeholders. Explicit author sizes opt out.
	NormalizeBody bool
	// TypeScale is the deck type_scale the render-time body policy reads
	// (BodySizeForScale); "" leaves the density policy as it is.
	TypeScale string
	// FontName is the font family name.
	FontName string
	// ViewingMode and TextRole select the readability policy the predicted
	// size is judged against — the same pair the render-time autofit tags its
	// text with. Without them the prediction still reports trimming, but not
	// that the text lands under the readable floor (go-slide-creator-nlrg).
	ViewingMode tokens.ViewingMode
	TextRole    tokens.TextRole
	// ExtraSpacingPt is the inherited per-paragraph space-before in points.
	// The renderer budgets it whenever the shape carries no explicit size, so
	// a preflight that ignores it under-counts the height a dense list needs:
	// fourteen bullets on a 10pt spcBef predicted a 70% font scale where the
	// render applied 50% (go-slide-creator-nlrg).
	ExtraSpacingPt float64
	// Frame is the slide's frame scale (shapegrid.FrameScaleFor; 0 and 1 are
	// the standard frame): the body policy's sizes and the readable floor
	// scale with it, as at render time (go-slide-creator-cm96b).
	Frame float64
	// NoAutofit is a placeholder whose layout declares noAutofit: the
	// renderer neither shrinks nor trims its text (handleNoAutofitDirective),
	// so no shrink, trim or readability prediction applies; the density
	// correction of the template's size still does.
	NoAutofit bool
	// InsetsEMU are the bodyPr insets the layout declares (left, top, right,
	// bottom; nil: the OOXML defaults), and GrowsWithText marks an spAutoFit
	// layout body, whose box grows with a single line of text.
	InsetsEMU     *[4]int64
	GrowsWithText bool
	// LeftMarginPt is the first-level marL of the layout's list style: the
	// render measures every paragraph inside it.
	LeftMarginPt float64
	// LineSpacingPct is the inherited line spacing (percent; 0 unknown), which
	// the render measures the text with.
	LineSpacingPct int
}

// AutofitDensityPolicy returns the readability floor (font scale ×1000) and the
// minimum font scale percent the renderer applies to a bullet list of n
// paragraphs. One definition, used by the render path and by the preflight, so
// the prediction cannot drift from the behaviour it predicts.
func AutofitDensityPolicy(paragraphs int) (readabilityMinScalePct, minFontScalePct int) {
	switch {
	case paragraphs >= denseBulletCount:
		return 45000, 45
	case paragraphs >= moderateBulletCount:
		return 50000, 50
	}
	return readabilityMinScale, 0
}

const (
	// denseBulletCount and moderateBulletCount are the list lengths at which
	// the renderer lowers its readability floor rather than trimming: a dense
	// list is better small than short.
	denseBulletCount    = 12
	moderateBulletCount = 10
)

// DetectTextAutofitPreflight predicts whether applySmartAutofitWithOptions
// would emit readability_trimmed or text_trimmed for the given placeholder
// content. Returns a slice with zero, one, or both findings.
//
// Prediction mirrors text_autofit.go:
//   - If textfit.Calculate reports Overflow=true AND paragraphs > 2, the
//     engine will trim trailing paragraphs (text_trimmed).
//   - Else if the resulting FontScale < 62500 AND paragraphs > 6, the engine
//     will trim for readability (readability_trimmed).
//
// When textfit.Calculate is unavailable (font cache miss) or any required
// dimension is zero, returns nil — these are conservative-no-finding paths
// in the renderer too.
func DetectTextAutofitPreflight(input TextAutofitPreflightInput) []patterns.FitFinding {
	if len(input.Paragraphs) == 0 || input.WidthEMU <= 0 || input.HeightEMU <= 0 {
		return nil
	}

	if preflightBodyTooNarrow(input) {
		return nil
	}

	paraCount := len(input.Paragraphs)
	readabilityFloor, minFontScalePct := AutofitDensityPolicy(paraCount)
	baseHPt := input.FontSizeHPt
	var bodyPolicy BodySizePolicy
	if input.NormalizeBody && input.FontSizeHPt <= 4000 {
		baseHPt, bodyPolicy = framedBodySize(input.FontSizeHPt, paraCount, input.TypeScale, input.Frame)
	}

	params := preflightFitParams(input, baseHPt, minFontScalePct)
	baseHPt, params = preflightBodySize(input, baseHPt, params, bodyPolicy)

	result, err := textfit.Calculate(params)
	if err != nil {
		return nil
	}
	var findings []patterns.FitFinding
	if input.GrowsWithText && growsOnOneLine(params) {
		result = textfit.FitResult{} // the box grows to its line: nothing shrinks
	}
	if input.NoAutofit {
		// The render path returns before any fit: full size, nothing shrunk
		// or trimmed. Its own no_autofit_overflow review (seven paragraphs or
		// more) is reported at render time.
		result = textfit.FitResult{}
	}
	var wordFinding *patterns.FitFinding
	if result, wordFinding = predictWholeWords(input, params, result); wordFinding != nil {
		findings = append(findings, *wordFinding)
	}
	if input.NormalizeBody && bodyPolicy.MinHPt > 0 {
		if raised := RaiseBodyForScale(baseHPt, bodyPolicy, input.TypeScale, params); raised != baseHPt && !input.NoAutofit {
			baseHPt, params.FontSizeHPt = raised, raised
			if result, err = textfit.Calculate(params); err != nil {
				return nil
			}
		}
		if f := bodyFinding(input.Path, input.TypeScale, input.FontSizeHPt, baseHPt, bodyPolicy, result.FontScale); f != nil {
			findings = append(findings, *f)
		}
	}

	// The readability verdict is independent of trimming: the renderer trims
	// AND then judges the size it ended up with, so both can be true of one
	// placeholder. Reporting only the trim is what left validate saying less
	// than generate about the same deck (go-slide-creator-nlrg).
	if f := readabilityPreflightFinding(input, params, result, paraCount); f != nil {
		findings = append(findings, *f)
	}

	if f := trimPreflightFinding(input.Path, result, paraCount, readabilityFloor); f != nil {
		return append(findings, *f)
	}

	return findings
}

// preflightBodySize is the size the render writes: the template's own when it
// holds the text, else the density raise stepped down to the largest size that
// holds without a shrink (the template's own at worst), as at render time.
func preflightBodySize(input TextAutofitPreflightInput, baseHPt int, params textfit.Params, bodyPolicy BodySizePolicy) (int, textfit.Params) {
	if input.NormalizeBody && input.TypeScale != bodyScaleCompact && input.FontSizeHPt > 0 && input.FontSizeHPt <= 4000 && TemplateSizeHolds(params, input.FontSizeHPt) {
		baseHPt = input.FontSizeHPt
		params.FontSizeHPt = baseHPt
	} else if baseHPt > input.FontSizeHPt && input.FontSizeHPt > 0 {
		baseHPt = SteppedBodyRaise(params, input.FontSizeHPt, baseHPt, bodyPolicy.MinHPt)
		params.FontSizeHPt = baseHPt
	}
	return baseHPt, params
}

// preflightBodyTooNarrow reports whether a body box is so narrow that the render
// drops its text and says so.
func preflightBodyTooNarrow(input TextAutofitPreflightInput) bool {
	if input.TextRole != tokens.TextRoleBody {
		return false
	}
	// The render drops text from a box this narrow and says so
	// (CONTENT_DROPPED, go-slide-creator-s1f4t); predicting a shrink for it
	// would contradict that.
	floorPt := float64(FramedMinReadableHPt(input.ViewingMode, input.TextRole, input.Frame)) / 100
	_, narrow := narrowTextBox(input.WidthEMU, 91440, 91440, floorPt, strings.Fields(strings.Join(input.Paragraphs, " ")), input.FontName)
	return narrow
}

// preflightFitParams builds the textfit parameters the render measures a
// placeholder with.
func preflightFitParams(input TextAutofitPreflightInput, baseHPt, minFontScalePct int) textfit.Params {
	params := textfit.Params{
		WidthEMU:        input.WidthEMU,
		HeightEMU:       input.HeightEMU,
		FontSizeHPt:     baseHPt,
		FontName:        input.FontName,
		Paragraphs:      input.Paragraphs,
		ExtraSpacingPt:  input.ExtraSpacingPt,
		MinFontScalePct: minFontScalePct,
		// The render measures a placeholder with its real insets and no
		// space-before on the first paragraph; so does its prediction.
		PlaceholderInsets: true,
		InsetsEMU:         input.InsetsEMU,
	}
	if input.LineSpacingPct > 0 {
		params.LineSpacing = baseLineSpacing * float64(input.LineSpacingPct) / 100.0
	}
	if input.LeftMarginPt > 0 {
		params.LeftMarginsPt = make([]float64, len(input.Paragraphs))
		for i := range params.LeftMarginsPt {
			params.LeftMarginsPt[i] = input.LeftMarginPt
		}
	}
	return params
}

// trimPreflightFinding is the predicted trim, if any. The overflow path takes
// precedence: when content overflows even at maximum scaling, the engine trims
// first. The readability path applies when content fits but at a scale below
// the floor and with enough paragraphs that the engine proactively trims.
func trimPreflightFinding(path string, result textfit.FitResult, paraCount, readabilityFloor int) *patterns.FitFinding {
	if result.Overflow && paraCount > overflowTrimMinParas {
		return &patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: path,
				Code: patterns.ErrCodeTextTrimmed,
				Message: fmt.Sprintf(
					"predicted: trailing paragraphs will be trimmed to fit placeholder (%d paragraphs, overflow at max scaling); preserve every required paragraph on continuation slides or choose a suitable layout, then render every page; do not exceed a fixed slide count without authorization",
					paraCount,
				),
			},
			Action: "refuse",
		}
	}
	if result.FontScale > 0 && result.FontScale < readabilityFloor && paraCount > readabilityTrimMinParas {
		return &patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: path,
				Code: patterns.ErrCodeReadabilityTrimmed,
				Message: fmt.Sprintf(
					"predicted: paragraphs will be trimmed for readability (font would scale to %d%%, threshold %d%%); preserve every required paragraph on continuation slides or choose a suitable layout, then render every page; do not exceed a fixed slide count without authorization",
					result.FontScale/1000, readabilityMinScale/1000,
				),
			},
			Action: "refuse",
		}
	}
	return nil
}

// readabilityPreflightFinding judges the predicted size against the policy, the
// same call emitReadabilityFinding makes at render time.
func readabilityPreflightFinding(input TextAutofitPreflightInput, params textfit.Params, result textfit.FitResult, paraCount int) *patterns.FitFinding {
	if input.TextRole == "" || result.FontScale <= 0 {
		return nil
	}
	baseHPt := params.FontSizeHPt
	if baseHPt <= 0 {
		baseHPt = tokens.BodyDefaultHPt // the size Calculate assumed
	}
	check := textfit.CheckReadability(baseHPt, result.FontScale, input.ViewingMode, input.TextRole)
	return NewReadabilityFinding(ReadabilityFindingInput{
		Path:              input.Path,
		Mode:              input.ViewingMode,
		Role:              input.TextRole,
		EffectiveHPt:      check.EffectiveHPt,
		Paragraphs:        paraCount,
		MeasurementSource: "predicted",
		FrameScale:        input.Frame,
		Context:           fmt.Sprintf("predicted autofit %d%% of %.0fpt", result.FontScale/1000, float64(baseHPt)/100.0),
	})
}

// predictWholeWords mirrors keepBodyWordsWhole: a body keeps its words whole,
// shrinking to the readable floor and no further, and a token still wider than
// the box there breaks inside and is reported as placeholder_overflow. The same
// verdict for a pinned (noAutofit) box and an autofit one, as at render time.
func predictWholeWords(input TextAutofitPreflightInput, params textfit.Params, result textfit.FitResult) (textfit.FitResult, *patterns.FitFinding) {
	if input.TextRole != tokens.TextRoleBody || params.FontSizeHPt <= 0 {
		return result, nil
	}
	avail := input.WidthEMU - 2*91440
	if in := input.InsetsEMU; in != nil {
		avail = input.WidthEMU - in[0] - in[2]
	}
	scale := result.FontScale
	if scale == 0 {
		scale = 100000
	}
	floorPct := params.MinFontScalePct
	if floorPct <= 0 {
		floorPct = textfit.DefaultMinFontScalePct
	}
	floor := floorPct * 1000
	if rf := readableFloorScale(input.ViewingMode, input.TextRole, input.Frame, params.FontSizeHPt); rf > 0 {
		floor = rf
	}
	text := strings.Join(input.Paragraphs, " ")
	newScale, broken, changed := capWholeWordScale(text, params.FontSizeHPt, avail, params.FontName, titleWordStyle{segments: true}, scale, floor)
	if !changed {
		return result, nil
	}
	if newScale != scale {
		result.FontScale = newScale
	}
	if broken == "" {
		return result, nil
	}
	f := newWordBrokenFinding(input.Path, broken, params, result)
	return result, &f
}
