package fitfindings

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/types"
)

// FindLayoutForSlide resolves the layout metadata for a slide input.
func FindLayoutForSlide(slide *deckinput.SlideInput, layouts []types.LayoutMetadata) *types.LayoutMetadata {
	if slide.LayoutID == "" {
		return nil
	}
	for i := range layouts {
		if layouts[i].ID == slide.LayoutID {
			return &layouts[i]
		}
	}
	return nil
}

// FindPlaceholderByID finds a placeholder by its ID within a layout.
func FindPlaceholderByID(id string, phs []types.PlaceholderInfo) *types.PlaceholderInfo {
	for i := range phs {
		if _, ok := PlaceholderByID(phs[i:i+1], id); ok {
			return &phs[i]
		}
	}
	return nil
}

// ExtractContentParagraphs extracts text paragraphs from a content input.
func ExtractContentParagraphs(c *deckinput.ContentInput) []string {
	switch c.Type {
	case "text":
		if c.TextValue != nil && *c.TextValue != "" {
			return []string{*c.TextValue}
		}
	case "bullets":
		if c.BulletsValue != nil {
			return *c.BulletsValue
		}
	case "body_and_bullets":
		if c.BodyAndBulletsValue != nil {
			var paras []string
			if c.BodyAndBulletsValue.Body != "" {
				paras = append(paras, c.BodyAndBulletsValue.Body)
			}
			paras = append(paras, c.BodyAndBulletsValue.Bullets...)
			if c.BodyAndBulletsValue.TrailingBody != "" {
				paras = append(paras, c.BodyAndBulletsValue.TrailingBody)
			}
			return paras
		}
	case "body_and_lead":
		if c.BodyAndLeadValue != nil {
			var paras []string
			if c.BodyAndLeadValue.Lead != "" {
				paras = append(paras, c.BodyAndLeadValue.Lead)
			}
			return append(paras, c.BodyAndLeadValue.Bullets...)
		}
	case "bullet_groups":
		if c.BulletGroupsValue != nil {
			var paras []string
			if c.BulletGroupsValue.Body != "" {
				paras = append(paras, c.BulletGroupsValue.Body)
			}
			for _, g := range c.BulletGroupsValue.Groups {
				if g.Header != "" {
					paras = append(paras, g.Header)
				}
				paras = append(paras, g.Bullets...)
			}
			if c.BulletGroupsValue.TrailingBody != "" {
				paras = append(paras, c.BulletGroupsValue.TrailingBody)
			}
			return paras
		}
	}
	return nil
}

func AuthoredOrTemplateFontSizeHPt(content *deckinput.ContentInput, templateHPt int) int {
	if content.FontSize != nil && *content.FontSize > 0 {
		return int(*content.FontSize * 100)
	}
	return templateHPt
}

func ContentUsesBodyTypography(content *deckinput.ContentInput, ph *types.PlaceholderInfo) bool {
	if content.FontSize != nil && *content.FontSize > 0 || ph.FontSize > 4000 {
		return false
	}
	id := strings.ToLower(content.PlaceholderID)
	if id == "title" || strings.HasPrefix(id, "title_") || strings.Contains(id, "subtitle") {
		return false
	}
	switch content.Type {
	case "text", "bullets", "body_and_bullets", "body_and_lead", "bullet_groups":
		return true
	default:
		return false
	}
}

func EffectivePlaceholderFontSizeHPt(content *deckinput.ContentInput, ph *types.PlaceholderInfo, paragraphs int) int {
	if ContentUsesBodyTypography(content, ph) {
		size, _ := generator.BodySizeForDensity(ph.FontSize, paragraphs)
		return size
	}
	return AuthoredOrTemplateFontSizeHPt(content, ph.FontSize)
}

// LocalFinding is a single fit-report entry written as NDJSON. It extends
// ValidationError with measurement-specific fields for agent consumption.
type LocalFinding struct {
	Code             string                  `json:"code"`
	Path             string                  `json:"path"`
	Severity         string                  `json:"severity,omitempty"`
	Message          string                  `json:"message"`
	Fix              *patterns.FixSuggestion `json:"fix,omitempty"`
	BindingDimension string                  `json:"binding_dimension,omitempty"`
	RequiredPt       float64                 `json:"required_pt,omitempty"`
	AllocatedPt      float64                 `json:"allocated_pt,omitempty"`
	WrapLines        int                     `json:"wrap_lines,omitempty"`
	Action           string                  `json:"action,omitempty"`
	// SlideNumber is the 1-based number of the rendered slide; Path is the
	// authored pointer, whose index it need not match (authoredPaths).
	SlideNumber int `json:"slide_number,omitempty"`
}

// slideHasChartSoWhat recognizes the visible implication in this pattern.
// Its callout fulfills the same narrative role as the slide-level takeaway;
// malformed pattern values are not evidence of a visible callout.
func slideHasChartSoWhat(s deckinput.SlideInput) bool {
	if s.Pattern == nil || s.Pattern.Name != "chart-insights-split" {
		return false
	}
	var values struct {
		SoWhat string `json:"so_what"`
	}
	return json.Unmarshal(s.Pattern.Values, &values) == nil && strings.TrimSpace(values.SoWhat) != ""
}

// SlideRequiresTakeaway reports whether a slide argues from data, and so wants
// a takeaway / "so what" headline. True when any content item is a chart, when
// diagram_value is a chart-shaped diagram type, or when the slide's pattern is
// marked DataVisual in its own taxonomy.
//
// The pattern half used to be the name prefix "matrix-", which meant the nudge
// landed on exactly one pattern and never on chart-insights-split — the pattern
// that literally embeds a chart — nor on waterfall-bridge or
// horizontal-bar-with-callouts, which are charts drawn as shape grids
// (go-slide-creator-g2cy).
func SlideRequiresTakeaway(s deckinput.SlideInput) bool {
	for _, item := range s.Content {
		switch item.Type {
		case "chart":
			return true
		case "diagram":
			if item.DiagramValue != nil && IsChartishDiagramType(item.DiagramValue.Type) {
				return true
			}
		}
		if item.ChartValue != nil {
			return true
		}
	}
	if s.Pattern != nil {
		if p, ok := patterns.Default().Get(s.Pattern.Name); ok && p.Taxonomy().DataVisual {
			return true
		}
	}
	return false
}

// takeawayTitleMinWords is the length at which a title stops reading as a label
// ("Options matrix") and starts reading as a claim. Six words is the shortest
// full sentence that carries a subject, a verb and an object with anything to
// say ("Enterprise carried the year, SMB did not").
const takeawayTitleMinWords = 6

// SlideTitleStatesTakeaway reports whether the slide's title already makes the
// argument, in which case asking for a separate takeaway is noise: the one
// place the old lint fired was a matrix-2x2 titled "Prioritise the four
// initiatives in the top-right quadrant", which is the takeaway
// (go-slide-creator-g2cy).
//
// A title states the takeaway when it is long enough to be a sentence AND
// carries a verb. The test is deliberately biased toward false negatives — a
// title with a verb this does not know still gets the nudge, which is the
// status quo, while a wrong suppression silently removes the signal.
func SlideTitleStatesTakeaway(s deckinput.SlideInput) bool {
	_, title := slideinfer.ExtractTitleText(s)
	words := strings.Fields(title)
	if len(words) < takeawayTitleMinWords {
		return false
	}
	for i, w := range words {
		word := strings.ToLower(strings.Trim(w, `.,;:!?"'()[]`))
		if takeawayTitleVerbs[word] {
			return true
		}
		// An imperative is a verb only at the head of the title: "Fund the SMB
		// pod" argues, "Fund performance by vintage" labels.
		if i == 0 && takeawayTitleImperatives[word] {
			return true
		}
	}
	// A sentence-case title with a verb from the wider action-title lexicon
	// after its first word is a claim too ("Middle office and operations hold
	// the largest AI capacity unlock"); Title Case labels stay unconvinced.
	if titleInSentenceCase(words) {
		for _, w := range words[1:] {
			if titleWordIsVerb(w) {
				return true
			}
		}
	}
	return false
}

// takeawayTitleVerbs are the finite verb forms that turn a title into a claim
// wherever they appear. Auxiliaries and copulas carry most sentences; the rest
// are movement, causation and consequence verbs in forms that are not also
// common nouns — "grew", not "growth"; "climbs", not "climb". Noun-ambiguous
// forms ("costs", "drives", "needs", "wins") are left out on purpose: they
// head far more labels than claims.
var takeawayTitleVerbs = map[string]bool{
	// copulas and auxiliaries
	"is": true, "are": true, "was": true, "were": true, "be": true,
	"been": true, "being": true, "am": true,
	"has": true, "have": true, "had": true,
	"does": true, "do": true, "did": true,
	"will": true, "would": true, "can": true, "cannot": true, "could": true,
	"must": true, "should": true, "may": true, "might": true, "shall": true,
	// movement and magnitude
	"grew": true, "grows": true, "growing": true,
	"rose": true, "rises": true, "rising": true,
	"fell": true, "falling": true,
	"doubled": true, "doubles": true, "halved": true, "tripled": true,
	"outpaced": true, "outpaces": true, "lagged": true, "lags": true,
	"led": true, "trails": true, "beat": true, "beats": true,
	"held": true, "holds": true, "slipped": true, "slips": true,
	"added": true, "adds": true, "lost": true, "loses": true,
	"gained": true, "climbed": true, "climbs": true,
	"dropped": true, "improved": true, "improves": true,
	"worsened": true, "stalled": true, "widened": true, "narrowed": true,
	// causation and consequence
	"drove": true, "driving": true, "explains": true, "explained": true,
	"created": true, "creates": true, "delivered": true, "delivers": true,
	"protected": true, "protects": true, "threatens": true, "threatened": true,
	"requires": true, "required": true, "depends": true, "hinges": true,
	"makes": true, "made": true, "won": true, "bought": true, "sold": true,
	"funded": true, "chose": true, "shifted": true, "consolidated": true,
	"recommends": true, "recommended": true,
	"carried": true, "gave": true, "took": true, "kept": true,
	"brought": true, "turned": true, "cleared": true, "missed": true,
	"hit": true, "reached": true, "landed": true, "closed": true,
}

// MaxShortenedTitleWordLossFrac is the share of a title's words that truncation
// may drop. At or beyond it the remedy is rewriting, not cutting — losing half a
// headline leaves a fragment — so the fix refuses and reports
// semantic_review_required.
const MaxShortenedTitleWordLossFrac = 0.5

// HasBodyPlaceholderContent reports whether the slide puts content into a
// non-title placeholder; the grid then shares the content area and its
// bounding box alone does not describe slide usage.
func HasBodyPlaceholderContent(slide *deckinput.SlideInput) bool {
	for _, c := range slide.Content {
		switch c.PlaceholderID {
		case "title", "subtitle", "":
			continue
		default:
			return true
		}
	}
	return false
}

func IntersectRect(a, b pptx.RectEmu) pptx.RectEmu {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.CX, b.X+b.CX), min(a.Y+a.CY, b.Y+b.CY)
	if x1 <= x0 || y1 <= y0 {
		return pptx.RectEmu{}
	}
	return pptx.RectEmu{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0}
}

func Round1(v float64) float64 { return math.Round(v*10) / 10 }

// PlaceholderByID resolves a placeholder_id against a layout: an exact ID, or
// "idx:N" for the placeholder whose OOXML index is N (the form the generator's
// resolver accepts and its ambiguity warning recommends).
func PlaceholderByID(placeholders []types.PlaceholderInfo, id string) (types.PlaceholderInfo, bool) {
	if rest, ok := strings.CutPrefix(id, "idx:"); ok {
		if n, err := strconv.Atoi(rest); err == nil {
			for _, ph := range placeholders {
				if ph.Index == n {
					return ph, true
				}
			}
		}
		return types.PlaceholderInfo{}, false
	}
	for _, ph := range placeholders {
		if ph.ID == id {
			return ph, true
		}
	}
	return types.PlaceholderInfo{}, false
}

// takeawayTitleImperatives are verbs only at the head of a title. "Fund the
// SMB success pod in Q3" argues; "Fund performance by vintage" labels.
var takeawayTitleImperatives = map[string]bool{
	"prioritise": true, "prioritize": true, "focus": true,
	"choose": true, "pick": true, "fund": true, "invest": true,
	"stop": true, "start": true, "shift": true, "move": true, "keep": true,
	"cut": true, "accept": true, "reject": true, "approve": true,
	"recommend": true, "consolidate": true, "expand": true, "exit": true,
	"buy": true, "sell": true, "build": true, "double": true, "treat": true,
	"protect": true, "deliver": true, "act": true, "hold": true, "back": true,
}
