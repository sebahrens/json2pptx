// Package layout provides layout selection logic for slides.
package layout

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// loggerFromContext returns a logger from context or the default logger.
func loggerFromContext(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return slog.Default()
	}
	// Check for logger in context (using standard approach)
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	return slog.Default()
}

// loggerKey is the context key for the logger.
type loggerKey struct{}

// SelectionRequest contains all information needed for layout selection.
type SelectionRequest struct {
	Slide   types.SlideDefinition  // From parser
	Layouts []types.LayoutMetadata // From template analyzer
	Context SelectionContext       // Presentation context
	// Theme is the template-level (primary master) theme. Ranking reads no
	// theme value today; a per-layout decision that needs colours or fonts
	// must use Theme.ForLayout(&candidate), not this theme, because a layout on
	// a second master resolves through its own theme (go-slide-creator-m6wue).
	Theme *types.ThemeInfo
}

// SelectionContext provides presentation-level context for selection.
type SelectionContext struct {
	Position     int            // Slide index (0-based)
	TotalSlides  int            // Total presentation length
	PreviousType string         // Type of previous slide layout
	Theme        string         // Presentation theme name
	UsedLayouts  map[string]int // Track layout usage counts for variety bonus (optional)
}

// SelectionResult contains the selected layout and associated metadata.
type SelectionResult struct {
	LayoutID   string           // Selected layout ID
	Confidence float64          // 0.0-1.0 confidence score
	Reasoning  string           // Explanation (for debugging)
	Mappings   []ContentMapping // How content maps to placeholders
	Warnings   []string         // Potential issues
}

// ContentMapping describes how slide content maps to layout placeholders.
type ContentMapping struct {
	ContentField  string // "title", "body", "bullets", "image", "chart"
	PlaceholderID string // Target placeholder
	Truncated     bool   // Content will be truncated
	TruncateAt    int    // Character position if truncated
}

// scoredLayout holds a layout and its computed score.
type scoredLayout struct {
	layout       *types.LayoutMetadata
	score        float64
	typeScore    float64
	capScore     float64
	balScore     float64
	consScore    float64
	varietyScore float64
	reasoning    string
}

// SelectLayout chooses the best layout for a slide using heuristic rules.
// This is a convenience wrapper around SelectLayoutWithContext for backward compatibility.
func SelectLayout(req SelectionRequest) (*SelectionResult, error) {
	return SelectLayoutWithContext(context.Background(), req)
}

// SelectLayoutWithContext chooses the best layout for a slide using heuristic rules.
// Accepts a context for logging. Use ContextWithLogger to include a custom logger.
func SelectLayoutWithContext(ctx context.Context, req SelectionRequest) (*SelectionResult, error) {
	logger := loggerFromContext(ctx)

	// Validate inputs
	if len(req.Layouts) == 0 {
		logger.Debug("layout selection failed: no layouts provided",
			slog.Int("slide_index", req.Context.Position),
			slog.String("slide_type", string(req.Slide.Type)),
		)
		return nil, fmt.Errorf("no layouts provided")
	}

	logger.Debug("layout selection started",
		slog.Int("slide_index", req.Context.Position),
		slog.String("slide_type", string(req.Slide.Type)),
		slog.String("slide_title", req.Slide.Title),
		slog.Int("layout_count", len(req.Layouts)),
	)

	// Score all layouts
	scored := make([]scoredLayout, 0, len(req.Layouts))
	for i := range req.Layouts {
		sl := scoreLayout(&req.Layouts[i], req)
		scored = append(scored, sl)

		// Log individual layout scores at debug level
		logger.Debug("layout scored",
			slog.String("layout_id", req.Layouts[i].ID),
			slog.String("layout_name", req.Layouts[i].Name),
			slog.Float64("total_score", sl.score),
			slog.Float64("type_score", sl.typeScore),
			slog.Float64("capacity_score", sl.capScore),
			slog.Float64("balance_score", sl.balScore),
			slog.Float64("consistency_score", sl.consScore),
			slog.Float64("variety_score", sl.varietyScore),
		)
	}

	// Find top two scores
	if len(scored) == 0 {
		return nil, fmt.Errorf("no layouts available")
	}

	// Sort layouts by score descending to find best suitable layout
	sortScoredLayouts(scored, req.Slide)

	// Find the best suitable layout. Layouts that can host every text block
	// (a title plus its body / subtitle) are preferred; a suitable layout
	// that would force two blocks into one placeholder is only a fallback.
	suitable := func(i int) bool {
		return isLayoutSuitable(*scored[i].layout, req.Slide) && hostsEveryTextBlock(*scored[i].layout, req.Slide)
	}
	if !slices.ContainsFunc(scored, func(sl scoredLayout) bool {
		return isLayoutSuitable(*sl.layout, req.Slide) && hostsEveryTextBlock(*sl.layout, req.Slide)
	}) {
		suitable = func(i int) bool { return isLayoutSuitable(*scored[i].layout, req.Slide) }
	}
	topIdx := pickTopLayout(scored, req, suitable)
	for i := 0; topIdx == -1 && i < len(scored); i++ {
		if suitable(i) {
			topIdx = i
			break
		}
		logger.Debug("layout unsuitable, trying next",
			slog.String("layout_id", scored[i].layout.ID),
			slog.String("layout_name", scored[i].layout.Name),
			slog.Float64("score", scored[i].score),
		)
	}

	if topIdx == -1 {
		logger.Info("layout selection failed: no suitable layout",
			slog.Int("slide_index", req.Context.Position),
			slog.String("slide_type", string(req.Slide.Type)),
			slog.String("required", requiredCapability(req.Slide)),
		)
		return nil, fmt.Errorf("no suitable layout found for slide type '%s': requires %s",
			req.Slide.Type, requiredCapability(req.Slide))
	}

	top := scored[topIdx]

	// Find second-best suitable layout for confidence calculation
	secondIdx := -1
	for i := topIdx + 1; i < len(scored); i++ {
		if suitable(i) {
			secondIdx = i
			break
		}
	}

	// Calculate confidence
	confidence := calculateConfidence(top.score, scored, secondIdx)

	// Build content mappings
	mappings, warnings := buildMappings(*top.layout, req.Slide)

	result := &SelectionResult{
		LayoutID:   top.layout.ID,
		Confidence: confidence,
		Reasoning:  top.reasoning,
		Mappings:   mappings,
		Warnings:   warnings,
	}

	// Log successful selection at info level
	logger.Info("layout selected",
		slog.Int("slide_index", req.Context.Position),
		slog.String("slide_type", string(req.Slide.Type)),
		slog.String("method", "heuristic"),
		slog.String("layout_id", result.LayoutID),
		slog.String("layout_name", top.layout.Name),
		slog.Float64("confidence", confidence),
		slog.Float64("score", top.score),
		slog.Int("warning_count", len(warnings)),
	)

	return result, nil
}

// pickTopLayout returns the index of the best suitable layout, -1 when none is.
// It stays on the primary master while that has a suitable layout, so a deck
// does not alternate between differently styled masters
// (go-slide-creator-ff73t); but a primary-master layout whose picture or busy
// background shows through the slide's content gives way to a plain layout of
// another master (go-slide-creator-1mvzr). Both passes walk the score order.
func pickTopLayout(scored []scoredLayout, req SelectionRequest, suitable func(int) bool) int {
	onPrimary := PrimaryMasterTest(req.Layouts)
	plain := func(i int) bool { return penalizeBusyContentCanvas(*scored[i].layout, req.Slide) == 0 }
	// A cover or divider that carries the template's artwork wins wherever its
	// master sits: a designer's multi-master template keeps its branded title
	// layouts on their own masters (go-slide-creator-qoirm).
	if req.Slide.Type == types.SlideTypeTitle || req.Slide.Type == types.SlideTypeSection {
		for i := range scored {
			if suitable(i) && plain(i) {
				if coverArtBonus(*scored[i].layout, req.Slide) > 0 {
					return i
				}
				break
			}
		}
	}
	for _, accept := range []func(int) bool{
		func(i int) bool { return onPrimary(*scored[i].layout) && plain(i) },
		plain,
		func(i int) bool { return onPrimary(*scored[i].layout) },
	} {
		for i := range scored {
			if suitable(i) && accept(i) {
				return i
			}
		}
	}
	return -1
}

// RankedResult contains a layout selection result with its runner-up alternatives.
type RankedResult struct {
	Primary    *SelectionResult   // Best layout
	Alternates []*SelectionResult // Runner-up layouts (for retry on overflow)
}

// SelectLayoutRanked returns the top-N layout candidates ranked by score.
// The primary result is the best layout; alternates are suitable fallbacks
// for retry when the primary layout causes text overflow.
func SelectLayoutRanked(req SelectionRequest, maxResults int) (*RankedResult, error) {
	if len(req.Layouts) == 0 {
		return nil, fmt.Errorf("no layouts provided")
	}
	if maxResults < 1 {
		maxResults = 2
	}

	// Score and sort all layouts
	scored := make([]scoredLayout, 0, len(req.Layouts))
	for i := range req.Layouts {
		scored = append(scored, scoreLayout(&req.Layouts[i], req))
	}
	sortScoredLayouts(scored, req.Slide)

	// Collect top-N suitable layouts, preferring those that host every text
	// block (see hostsEveryTextBlock) when at least one does.
	requireText := slices.ContainsFunc(scored, func(sl scoredLayout) bool {
		return isLayoutSuitable(*sl.layout, req.Slide) && hostsEveryTextBlock(*sl.layout, req.Slide)
	})
	var suitable []scoredLayout
	for i := range scored {
		if isLayoutSuitable(*scored[i].layout, req.Slide) && (!requireText || hostsEveryTextBlock(*scored[i].layout, req.Slide)) {
			suitable = append(suitable, scored[i])
			if len(suitable) >= maxResults {
				break
			}
		}
	}

	if len(suitable) == 0 {
		return nil, fmt.Errorf("no suitable layout found for slide type '%s': requires %s",
			req.Slide.Type, requiredCapability(req.Slide))
	}

	ranked := &RankedResult{}
	for i, sl := range suitable {
		mappings, warnings := buildMappings(*sl.layout, req.Slide)
		confidence := calculateConfidence(sl.score, scored, -1)
		result := &SelectionResult{
			LayoutID:   sl.layout.ID,
			Confidence: confidence,
			Reasoning:  sl.reasoning,
			Mappings:   mappings,
			Warnings:   warnings,
		}
		if i == 0 {
			ranked.Primary = result
		} else {
			ranked.Alternates = append(ranked.Alternates, result)
		}
	}

	return ranked, nil
}

// scoreLayout computes a weighted score for a layout.
func scoreLayout(layout *types.LayoutMetadata, req SelectionRequest) scoredLayout {
	typeScore := scoreTypeMatch(*layout, req.Slide, req.Context)
	capScore := scoreCapacity(*layout, req.Slide)
	balScore := scoreVisualBalance(*layout, req.Slide)
	consScore := scoreConsistency(*layout, req.Context)
	varietyScore := scoreVariety(*layout, req.Context)
	if req.Slide.Type == types.SlideTypeSection {
		// Every divider of a deck wears one layout: the variety rotation that
		// spreads content slides moved a template's dividers across its cover,
		// chart and table layouts (go-slide-creator-w0irx).
		consScore, varietyScore = 1.0, 1.0
	}

	// Apply semantic bonus if content matches layout's semantic tags
	semanticBonus := scoreSemanticMatch(*layout, req.Slide)

	// Weighted scoring formula from spec, with semantic bonus and variety bonus
	// Variety bonus helps prevent repetitive use of the same layouts
	total := typeScore*0.35 + capScore*0.25 + balScore*0.15 + consScore*0.1 + varietyScore*0.05 + semanticBonus*0.1

	// Penalize layouts that would place complex diagrams in narrow placeholders.
	// Applied as a post-scoring penalty to override type/capacity preferences.
	narrowPenalty := penalizeNarrowDiagramSlot(*layout, req.Slide)
	total -= narrowPenalty

	// A cover, closing or divider binds to the title-type layout that carries
	// the template's artwork (go-slide-creator-qoirm).
	total += coverArtBonus(*layout, req.Slide)

	// A divider or title layout is chrome: it has no place to put content, and
	// on modern-template a two-column slide landed on "Section Divider" whose
	// "Section Number" placeholder then held eight insights at 54pt, running
	// off the slide (go-slide-creator-ujya). Capacity metadata cannot express
	// that — the divider's looser bullet ceiling actually scored BETTER than the
	// correct two-column layout — so it is a direct structural penalty.
	total -= penalizeChromeLayoutForContent(*layout, req.Slide)

	// A content layout with a picture / chart / table slot the slide has nothing
	// for would keep that slot empty on the slide (go-slide-creator-h2hdr).
	total -= penalizeUnfilledMediaSlot(*layout, req.Slide)

	// ... and a text column the slide leaves empty, or a body too narrow for
	// its table or prose, is as visible (go-slide-creator-dg9k3).
	total -= penalizeUnfilledTextColumns(*layout, req.Slide)

	// ... and a picture or busy background shows through the table, chart or
	// text the slide puts on it (go-slide-creator-1mvzr).
	total -= penalizeBusyContentCanvas(*layout, req.Slide)

	// Clamp total to [0, 1]
	if total < 0.0 {
		total = 0.0
	}
	if total > 1.0 {
		total = 1.0
	}

	reasoning := fmt.Sprintf("Type:%.2f Cap:%.2f Bal:%.2f Cons:%.2f Var:%.2f Sem:%.2f = %.2f",
		typeScore, capScore, balScore, consScore, varietyScore, semanticBonus, total)

	return scoredLayout{
		layout:       layout,
		score:        total,
		typeScore:    typeScore,
		capScore:     capScore,
		balScore:     balScore,
		consScore:    consScore,
		varietyScore: varietyScore,
		reasoning:    reasoning,
	}
}

// coverArtBonusWeight scales the artwork of a title-type layout into a score
// bonus. It outweighs the capacity and balance differences between the title
// layouts of one template, and applies to title layouts only, so it never
// lifts a non-title layout over a title one.
const coverArtBonusWeight = 0.12

// nonSolidGroundArt is the artwork credited to a layout whose page is a
// measured gradient or picture that the share of its shapes does not show.
const nonSolidGroundArt = 0.6

// layoutArtwork is how much visible template artwork a layout carries, 0..1:
// the share its pictures and graphic blocks cover, or nonSolidGroundArt for a
// gradient or picture page. It is 0 when the page is unreadable: a non-solid
// ground whose tones could not be measured, with no artwork to judge.
func layoutArtwork(layout types.LayoutMetadata) float64 {
	art := math.Min(layout.ArtShare, 1)
	if layout.BackgroundUnknown && len(layout.BackgroundBands) == 0 && art == 0 {
		return 0
	}
	if len(layout.BackgroundBands) > 0 {
		art = math.Max(art, nonSolidGroundArt)
	}
	return art
}

// coverArtBonus favours, for a title slide or a section divider, the title-type
// layout with the most artwork. A layout with no title box is refused
// elsewhere; a layout whose ground cannot be read gets no bonus.
func coverArtBonus(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	switch slide.Type {
	case types.SlideTypeTitle:
		if !isTitleSlideLayout(layout) {
			return 0
		}
	case types.SlideTypeSection:
		if !slices.Contains(layout.Tags, "section-header") {
			return 0
		}
	default:
		return 0
	}
	return coverArtBonusWeight * layoutArtwork(layout)
}

// busyCanvasPenalty outweighs the variety and consistency terms (at most 0.15
// together) so a plain layout of the same capability wins, yet stays a penalty:
// a template whose content layouts are all photo-backed still selects one.
const busyCanvasPenalty = 0.2

// penalizeBusyContentCanvas penalises a layout whose background is a picture or
// busy artwork, or that carries a designer's sample graphics, when the slide
// puts running content (text, a table, a chart or a diagram) on it. Image,
// section, title and closing slides are exempt: they want such layouts.
func penalizeBusyContentCanvas(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	switch slide.Type {
	case types.SlideTypeContent, types.SlideTypeTwoColumn, types.SlideTypeComparison,
		types.SlideTypeChart, types.SlideTypeDiagram:
	default:
		return 0
	}
	if layout.BackgroundUnknown || layout.CanvasUnfitness() >= types.CanvasUnfit {
		return busyCanvasPenalty
	}
	return 0
}

// unfilledMediaSlotPenalty outweighs the variety and consistency terms (at most
// 0.15 together) so a plain text slide never rotates onto a picture layout.
const unfilledMediaSlotPenalty = 0.5

// penalizeUnfilledMediaSlot penalises a layout whose picture, chart or table
// placeholder the plain content slide has no content for. Only standard content
// slides are judged: image, chart, diagram and slotted slides address their
// media slots on purpose, so photo layouts stay reachable for them.
func penalizeUnfilledMediaSlot(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	if slide.Type != types.SlideTypeContent || slide.HasSlots() {
		return 0
	}
	hasImage := slide.Content.ImagePath != ""
	hasChart := slide.Content.DiagramSpec != nil
	hasTable := slide.Content.Table != nil || slide.Content.TableRaw != ""
	for _, ph := range layout.Placeholders {
		switch ph.Type {
		case types.PlaceholderImage:
			if !hasImage {
				return unfilledMediaSlotPenalty
			}
		case types.PlaceholderChart:
			if !hasChart {
				return unfilledMediaSlotPenalty
			}
		case types.PlaceholderTable:
			if !hasTable {
				return unfilledMediaSlotPenalty
			}
		}
	}
	return 0
}

// narrowBodyShare is the share of the widest text frame below which the widest
// body of a layout is too narrow for a table or prose.
const narrowBodyShare = 0.55

// penalizeUnfilledTextColumns penalises a layout that gives a plain content
// slide more text columns than it fills (a one-paragraph slide on "Three
// Content" leaves two thirds of the page empty) and a layout whose widest body
// is a fraction of the template's body frame when the slide carries a table
// or prose. Slotted slides and slides with bullet groups address columns on
// purpose.
func penalizeUnfilledTextColumns(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	if slide.Type != types.SlideTypeContent || slide.HasSlots() || len(slide.Content.BulletGroups) > 0 {
		return 0
	}
	texts, ok := textColumnPanes(layout)
	if !ok || len(texts) == 0 {
		return 0
	}
	columns, widest := 0, int64(0)
	for _, ph := range texts {
		if verticallyOverlap(texts[0].Bounds, ph.Bounds) {
			columns++
		}
		widest = max(widest, ph.Bounds.Width)
	}
	if columns > 2 {
		return unfilledMediaSlotPenalty // more than one column left empty
	}
	prose := slide.Content.Body != "" || slide.Content.Table != nil || slide.Content.TableRaw != ""
	if span := layout.BodySpanRight - layout.BodySpanLeft; prose && span > 0 && widest > 0 &&
		float64(widest) < narrowBodyShare*float64(span) {
		return unfilledMediaSlotPenalty
	}
	return 0
}

// Score constants for type matching.
const (
	scorePerfectMatch = 1.0 // Perfect match for layout type
	scoreGoodMatch    = 0.9 // Good alternative match
	scoreAcceptable   = 0.8 // Acceptable fallback (raised from 0.7 to reduce generic fallbacks)
	scorePartialMatch = 0.5 // Partial compatibility
	scorePoorMatch    = 0.4 // Low compatibility
	scoreMinimalMatch = 0.3 // Minimal compatibility
	scoreNoMatch      = 0.0 // Incompatible
)

// SemanticMatcher defines the interface for semantic pattern matching.
// Each implementation matches a specific layout pattern (quote, agenda, timeline, etc.).
type SemanticMatcher interface {
	// Tag returns the layout tag this matcher handles.
	Tag() string
	// Match checks if the slide content matches this semantic pattern.
	// Returns the score and true if the pattern matches.
	Match(title, body string, slide types.SlideDefinition) (float64, bool)
}

// semanticMatchers is the registry of all semantic matchers.
// New patterns can be added by appending to this slice.
var semanticMatchers = []SemanticMatcher{
	&quoteMatcher{},
	&sectionHeaderMatcher{},
	&agendaMatcher{},
	&timelineMatcher{},
	&bigNumberMatcher{},
	&statementMatcher{},
}

// quoteMatcher matches quote-style slides.
type quoteMatcher struct{}

func (m *quoteMatcher) Tag() string { return "quote" }

func (m *quoteMatcher) Match(title, body string, _ types.SlideDefinition) (float64, bool) {
	if strings.Contains(title, "quote") || strings.Contains(body, "\"") ||
		strings.Contains(body, "\u201C") || strings.Contains(body, "\u2014") {
		return scorePerfectMatch, true
	}
	return scoreNoMatch, false
}

// sectionHeaderMatcher matches section header slides.
type sectionHeaderMatcher struct{}

func (m *sectionHeaderMatcher) Tag() string { return "section-header" }

func (m *sectionHeaderMatcher) Match(title, _ string, _ types.SlideDefinition) (float64, bool) {
	if strings.HasPrefix(title, "section") || strings.HasPrefix(title, "part ") ||
		strings.Contains(title, "overview") || strings.Contains(title, "introduction") {
		return scorePerfectMatch, true
	}
	return scoreNoMatch, false
}

// agendaMatcher matches agenda/outline slides.
type agendaMatcher struct{}

func (m *agendaMatcher) Tag() string { return "agenda" }

func (m *agendaMatcher) Match(title, _ string, _ types.SlideDefinition) (float64, bool) {
	if strings.Contains(title, "agenda") || strings.Contains(title, "outline") ||
		strings.Contains(title, "table of contents") || strings.Contains(title, "topics") {
		return scorePerfectMatch, true
	}
	return scoreNoMatch, false
}

// timelineMatcher matches timeline/roadmap slides.
type timelineMatcher struct{}

func (m *timelineMatcher) Tag() string { return "timeline-capable" }

func (m *timelineMatcher) Match(title, _ string, _ types.SlideDefinition) (float64, bool) {
	if strings.Contains(title, "timeline") || strings.Contains(title, "roadmap") ||
		strings.Contains(title, "milestone") || strings.Contains(title, "process") ||
		strings.Contains(title, "journey") {
		return scorePerfectMatch, true
	}
	return scoreNoMatch, false
}

// bigNumberMatcher matches KPI/metrics slides with prominent numbers.
type bigNumberMatcher struct{}

func (m *bigNumberMatcher) Tag() string { return "big-number" }

func (m *bigNumberMatcher) Match(title, _ string, slide types.SlideDefinition) (float64, bool) {
	// Look for KPI-style content: short body with prominent numbers
	if len(slide.Content.Bullets) <= 3 && len(slide.Content.Body) < 100 {
		if containsProminentNumber(slide.Content.Body) ||
			strings.Contains(title, "metric") || strings.Contains(title, "kpi") ||
			strings.Contains(title, "result") || strings.Contains(title, "stats") {
			return scorePerfectMatch, true
		}
	}
	return scoreNoMatch, false
}

// statementMatcher matches single statement/impact slides.
type statementMatcher struct{}

func (m *statementMatcher) Tag() string { return "statement" }

func (m *statementMatcher) Match(_, _ string, slide types.SlideDefinition) (float64, bool) {
	if len(slide.Content.Bullets) == 0 && len(slide.Content.Body) > 0 &&
		len(slide.Content.Body) < 200 && slide.Content.ImagePath == "" {
		return scoreGoodMatch, true
	}
	return scoreNoMatch, false
}

// scoreSemanticMatch scores a layout based on semantic content-to-tag matching.
// Detects patterns in slide title/content that suggest a specific semantic layout.
// Uses registered SemanticMatcher implementations for extensibility.
func scoreSemanticMatch(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	title := strings.ToLower(slide.Title)
	body := strings.ToLower(slide.Content.Body)

	for _, matcher := range semanticMatchers {
		if slices.Contains(layout.Tags, matcher.Tag()) {
			if score, matched := matcher.Match(title, body, slide); matched {
				return score
			}
		}
	}

	return scoreNoMatch
}

// containsProminentNumber checks if text contains numbers that suggest metrics/KPIs.
func containsProminentNumber(text string) bool {
	// Look for percentages, large numbers, currency
	for _, r := range text {
		if r == '%' || r == '$' || r == '€' || r == '£' {
			return true
		}
	}
	// Check for digit sequences (simple heuristic)
	digitCount := 0
	for _, r := range text {
		if r >= '0' && r <= '9' {
			digitCount++
			if digitCount >= 2 {
				return true
			}
		} else {
			digitCount = 0
		}
	}
	return false
}

// hasVisualContent reports whether the slide carries author-provided visual
// content (image, diagram/chart, or table) either at the top level or inside a
// slot. Such content needs a placeholder that can host a full-area visual; a
// layout without one drops it silently, so layout scoring must never steer a
// slide with visual content toward a title-only layout.
func hasVisualContent(slide types.SlideDefinition) bool {
	if slide.Content.ImagePath != "" ||
		slide.Content.DiagramSpec != nil ||
		slide.Content.Table != nil ||
		slide.Content.TableRaw != "" {
		return true
	}
	for _, slot := range slide.Slots {
		if slot == nil {
			continue
		}
		if slot.ImagePath != "" || slot.DiagramSpec != nil || slot.Table != nil {
			return true
		}
	}
	return false
}

// needsFullContentArea reports whether a slide must land on a layout with a
// full-area body / picture placeholder, which disqualifies it from the
// last-slide "closing layout" bonus. Closing layouts carry a centred title and
// subtitle only, so anything larger than a short sign-off is dropped or
// crushed.
//
// Visual content (image / chart / diagram / table) and slot-addressed content
// qualify whatever the declared slide type: a `content` slide that carries an
// image is still an image slide as far as placement is concerned, and scoring
// it by slide.Type alone silently dropped the image (go-slide-creator-lhq6).
func needsFullContentArea(slide types.SlideDefinition) bool {
	hasTable := slide.Content.TableRaw != "" || slide.Content.Table != nil
	hasDenseContent := hasTable ||
		len(slide.Content.BulletGroups) > 0 ||
		len(slide.Content.Bullets) > 4 ||
		(slide.Content.Body != "" && len(slide.Content.Bullets) > 0)

	switch slide.Type {
	case types.SlideTypeChart, types.SlideTypeDiagram, types.SlideTypeImage,
		types.SlideTypeTwoColumn, types.SlideTypeComparison:
		return true
	case types.SlideTypeContent:
		if hasDenseContent {
			return true
		}
	}
	return hasVisualContent(slide) || slide.HasSlots()
}

// scoreTypeMatch checks if layout tags match slide type and position.
func scoreTypeMatch(layout types.LayoutMetadata, slide types.SlideDefinition, ctx SelectionContext) float64 {
	// Blank is an explicit canvas request, not an invitation to use the deck's
	// cover or closing chrome. Those position bonuses can otherwise outrank the
	// only layout that preserves a blank slide's authored title.
	if slide.Type == types.SlideTypeBlank {
		return scoreBlankSlide(layout, slide)
	}
	// Position-based bonus for first slide
	if ctx.Position == 0 && isTitleSlideLayout(layout) {
		return scorePerfectMatch
	}

	// Position-based bonus for last slide (AC13: Last Slide Closing Layout)
	// Prefer layouts tagged with "closing" or "thank-you" for the final slide,
	// but ONLY when the slide's content type is compatible. Chart, diagram, and
	// image slides need full-area placeholders that closing layouts don't provide.
	isLastSlide := ctx.TotalSlides > 0 && ctx.Position == ctx.TotalSlides-1
	if isLastSlide {
		if !needsFullContentArea(slide) {
			isClosing := slices.Contains(layout.Tags, "closing") || slices.Contains(layout.Tags, "thank-you")
			isTitleSlide := slices.Contains(layout.Tags, "title-slide")
			if slide.Type == types.SlideTypeTitle {
				// Title-type slides need ctrTitle + subTitle placeholders. Only
				// give the closing bonus to layouts that ALSO have "title-slide"
				// tag; closing/section layouts without it lack ctrTitle and the
				// body text overwrites the title in a single placeholder.
				if isClosing && isTitleSlide {
					return scorePerfectMatch
				}
				if isTitleSlide && !isClosing {
					return scoreGoodMatch // demote plain title-slide so closing+title-slide wins
				}
			} else {
				if isClosing {
					return scorePerfectMatch
				}
				// Demote generic title-slide layouts on the last slide when we could have closing/thank-you
				if isTitleSlide && !isClosing {
					return scoreGoodMatch // 0.9 instead of 1.0, giving closing layouts priority
				}
			}
		}
	}

	return scoreSlideTypeMatch(layout, slide)
}

// scoreSlideTypeMatch scores a layout based on slide type compatibility.
func scoreSlideTypeMatch(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	switch slide.Type {
	case types.SlideTypeTitle:
		return scoreTitleSlide(layout)
	case types.SlideTypeChart, types.SlideTypeDiagram:
		return scoreChartSlide(layout)
	case types.SlideTypeImage:
		return scoreImageSlide(layout)
	case types.SlideTypeComparison:
		return scoreComparisonSlide(layout)
	case types.SlideTypeTwoColumn:
		return scoreTwoColumnSlide(layout)
	case types.SlideTypeContent:
		return scoreContentSlide(layout, slide)
	case types.SlideTypeBlank:
		return scoreBlankSlide(layout, slide)
	case types.SlideTypeSection:
		return scoreSectionSlide(layout)
	default:
		return scorePartialMatch
	}
}

// isTitleSlideLayout reports whether a layout is a genuine cover/title-slide
// layout. It accepts a layout that either carries the structural "title-slide"
// tag OR classifies into the title-slide canonical family — the latter covers
// real-world templates whose Title Slide layout fails the strict tag heuristic
// (e.g. it also carries a stray body placeholder) yet is unambiguously a cover
// per the authoritative canonical classifier.
//
// The "blank-title" and "closing" layouts are excluded: a bare title canvas
// (title placeholder only, used to host a shape_grid below a heading) also
// earns the structural "title-slide" tag but is a content canvas, not a cover;
// and a Closing layout is the deck's last slide, not its first. This mirrors
// the canonicalNames["title"] rule in canonical.go, which requires the
// "title-slide" tag while excluding both "blank-title" and "closing".
func isTitleSlideLayout(layout types.LayoutMetadata) bool {
	if slices.Contains(layout.Tags, "blank-title") {
		return false
	}
	// A Closing / "Thank you" layout is never the cover, even when it also
	// carries the structural "title-slide" tag (centred title + subtitle makes
	// the two structurally identical). Without this, a template whose Closing
	// layout precedes its Title Slide in master order wins the position-0 tie
	// and the deck opens on its closing slide (go-slide-creator-g5sb). This
	// mirrors canonicalNames["title"] in canonical.go, which excludes
	// "closing" for the same reason.
	if slices.Contains(layout.Tags, "closing") {
		return false
	}
	if slices.Contains(layout.Tags, "title-slide") {
		return true
	}
	return layout.CanonicalType.Family() == types.LayoutFamilyTitleSlide
}

func scoreTitleSlide(layout types.LayoutMetadata) float64 {
	if isTitleSlideLayout(layout) {
		return scorePerfectMatch
	}
	return scoreNoMatch
}

func scoreChartSlide(layout types.LayoutMetadata) float64 {
	if layout.Capacity.HasChartSlot {
		return scorePerfectMatch
	}
	// Closing and section-header layouts have body placeholders designed for
	// short text (thin strips), not full-area chart/diagram content. Demote them
	// so content layouts with full-area body placeholders are preferred.
	if slices.Contains(layout.Tags, "closing") || slices.Contains(layout.Tags, "section-header") {
		return scorePoorMatch
	}
	// Charts fall back to body placeholders (rendered as embedded images).
	// Even when the slide has body text, prefer single-body-placeholder layouts
	// so the chart renders full-width. The body paragraph is supplementary
	// (intro/caption) — splitting into two columns wastes space.
	// Use <!-- type: two-column --> explicitly for side-by-side text+chart.
	bodyPH := findPlaceholder(layout, types.PlaceholderBody)
	if bodyPH != nil {
		return scoreAcceptable
	}
	return scoreNoMatch // Charts require chart or body capability
}

// scoreImageSlide prefers a real picture frame, then a template's full-image
// layout, then the single full-width body of a content layout. Nine of ten
// shipped templates have no picture placeholder, and before this ranking
// every layout scored minimal so variety noise routed a hero photo into one
// column of Two Content or the title-less Statement layout
// (go-slide-creator-f0l85). Two-column / divider / cover layouts are rejected
// outright in isLayoutSuitable; this keeps the remaining order deliberate.
func scoreImageSlide(layout types.LayoutMetadata) float64 {
	if layout.Capacity.HasImageSlot {
		return scorePerfectMatch
	}
	if slices.Contains(layout.Tags, "full-image") {
		return scoreGoodMatch
	}
	if slices.Contains(layout.Tags, "two-column") || slices.Contains(layout.Tags, "statement") || slices.Contains(layout.Tags, "quote") {
		return scoreMinimalMatch
	}
	if slices.Contains(layout.Tags, "content") && len(findBodyPlaceholders(layout)) == 1 {
		return scoreAcceptable
	}
	return scoreMinimalMatch
}

// imageSlideLayoutUnsuitable reports layouts that cannot present a single
// hero image: two-column layouts (half-width column, empty other half),
// section dividers, covers, closers and title-less statement/quote layouts.
// A layout with a genuine picture placeholder is always acceptable; a layout
// with neither picture nor body slot stays suitable but scores minimal, so a
// template with no better choice still renders (with a mapping warning).
func imageSlideLayoutUnsuitable(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	if layout.Capacity.HasImageSlot || slices.Contains(layout.Tags, "full-image") {
		return false
	}
	if slices.Contains(layout.Tags, "two-column") && !slide.HasSlots() {
		return true
	}
	for _, tag := range []string{"section-header", "closing", "thank-you", "title-slide", "statement", "quote"} {
		if slices.Contains(layout.Tags, tag) {
			return true
		}
	}
	return false
}

func scoreComparisonSlide(layout types.LayoutMetadata) float64 {
	if slices.Contains(layout.Tags, "comparison") || slices.Contains(layout.Tags, "two-column") {
		if !isPlainTextColumnHost(layout) {
			// The side-by-side tag also fires on an agenda, a stat row, a team or
			// an image grid (go-slide-creator-dg9k3).
			return scorePartialMatch
		}
		return scorePerfectMatch
	}
	return scorePoorMatch
}

func scoreTwoColumnSlide(layout types.LayoutMetadata) float64 {
	if slices.Contains(layout.Tags, "two-column") && !isPlainTextColumnHost(layout) {
		return scorePartialMatch
	}
	if slices.Contains(layout.Tags, "two-column") {
		// Penalize unbalanced two-column layouts where one column is much wider
		// than the other (e.g., 1/3 + 2/3 split). Content intended for equal
		// columns renders poorly when proportions are severely skewed.
		penalty := penalizeUnbalancedColumns(layout)
		score := scorePerfectMatch - penalty
		if score < scoreAcceptable {
			score = scoreAcceptable
		}
		return score
	}
	// Content layout with a body placeholder can serve as single-column fallback
	// (left/right content will be merged). This is better than section/title layouts.
	if slices.Contains(layout.Tags, "content") {
		return scoreAcceptable
	}
	return scorePartialMatch
}

// penalizeUnbalancedColumns returns a penalty (0.0–0.2) when a two-column layout
// has body placeholders with severely different widths. Layouts where the narrower
// column is less than 60% of the wider column's width receive a proportional penalty.
// A perfectly balanced (50/50) layout returns 0.0; a 1/3+2/3 layout returns ~0.13.
func penalizeUnbalancedColumns(layout types.LayoutMetadata) float64 {
	bodyPHs := findBodyPlaceholders(layout)
	if len(bodyPHs) < 2 {
		return 0.0
	}
	w1 := bodyPHs[0].Bounds.Width
	w2 := bodyPHs[1].Bounds.Width
	if w1 <= 0 || w2 <= 0 {
		return 0.0 // No bounds data; can't judge balance
	}
	wider := w1
	narrower := w2
	if w2 > w1 {
		wider = w2
		narrower = w1
	}
	ratio := float64(narrower) / float64(wider) // 0.0–1.0
	// Balanced threshold: narrower >= 60% of wider → no penalty.
	// Below 60%: linear penalty up to 0.2 at 0% ratio.
	const balanceThreshold = 0.60
	const maxPenalty = 0.20
	if ratio >= balanceThreshold {
		return 0.0
	}
	// Linear interpolation: 0.60 → 0.0 penalty, 0.0 → 0.20 penalty
	return maxPenalty * (1.0 - ratio/balanceThreshold)
}

func scoreContentSlide(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	hasTable := slide.Content.TableRaw != ""
	// Dense content (tables, bullet groups, long bullet lists) needs a
	// full-size body placeholder. Constrained layouts (closing, section-header)
	// cause text truncation with "..." when dense content doesn't fit.
	isDense := hasTable ||
		len(slide.Content.BulletGroups) > 0 ||
		len(slide.Content.Bullets) > 4 ||
		(slide.Content.Body != "" && len(slide.Content.Bullets) > 0)

	if slices.Contains(layout.Tags, "content") {
		// Section dividers tagged "content" can host content but have limited
		// text area designed for short section titles. Demote them so true
		// content layouts (One Content, Two Content) are preferred for dense
		// content like bullet_groups and long bullet lists.
		if slices.Contains(layout.Tags, "section-header") {
			if isDense {
				return scorePoorMatch
			}
			return scoreGoodMatch
		}
		// Closing/thank-you layouts have minimal body areas designed for
		// "Questions?" or "Thank you" text, not dense content. Without
		// this penalty, variety scoring can push content-heavy slides into
		// closing layouts that lack adequate space, causing text truncation.
		if isDense && (slices.Contains(layout.Tags, "closing") || slices.Contains(layout.Tags, "thank-you")) {
			return scorePoorMatch
		}
		// Two-column layouts tagged "content" should only be preferred when
		// the slide explicitly uses slot markers (::slot1::, ::slot2::).
		// Without slots, single-body-placeholder layouts are better because
		// they give content (tables, text, diagrams) the full slide width.
		// Without this penalty, variety scoring can push non-slot content
		// into two-column layouts, squeezing tables to half-width.
		if slices.Contains(layout.Tags, "two-column") && !slide.HasSlots() {
			return scorePartialMatch
		}
		return scorePerfectMatch
	}
	// Semantic layouts can also work for content but with lower priority.
	// Layouts without the "content" tag (e.g., standalone section-header)
	// have narrow or oddly-positioned placeholders unsuitable for dense content.
	semanticTags := []string{"quote", "statement", "big-number", "section-header", "agenda", "timeline-capable", "icon-grid"}
	for _, tag := range semanticTags {
		if slices.Contains(layout.Tags, tag) {
			if isDense {
				return scoreMinimalMatch
			}
			return scoreAcceptable // Usable but not preferred for generic content
		}
	}
	// Closing/thank-you layouts without the "content" tag have minimal body
	// areas unsuitable for dense content.
	if isDense && (slices.Contains(layout.Tags, "closing") || slices.Contains(layout.Tags, "thank-you")) {
		return scoreMinimalMatch
	}
	// Any non-special layout can work for content
	if !slices.Contains(layout.Tags, "title-slide") && !slices.Contains(layout.Tags, "blank") {
		return scoreAcceptable
	}
	return scoreNoMatch
}

func scoreBlankSlide(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	if slide.Title != "" {
		if slices.Contains(layout.Tags, "blank-title") {
			return scorePerfectMatch
		}
		return scorePartialMatch
	}
	if slices.Contains(layout.Tags, "blank") {
		return scorePerfectMatch
	}
	return scorePartialMatch
}

func scoreSectionSlide(layout types.LayoutMetadata) float64 {
	if slices.Contains(layout.Tags, "section-header") {
		return scorePerfectMatch
	}
	// Title-slide layouts work as fallback for section dividers, but with a
	// substantial penalty so that section-header layouts are strongly preferred.
	// A scoreGoodMatch (0.9) fallback would leave only a 0.035 weighted gap,
	// easily overcome by capacity/balance/variety scoring, so section slides
	// would select title-slide layouts.
	if slices.Contains(layout.Tags, "title-slide") {
		return scorePartialMatch
	}
	return scoreNoMatch
}

// scoreCapacity checks if content fits in the layout.
func scoreCapacity(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	score := 1.0

	// Structural sufficiency comes first: a layout with fewer content
	// placeholders than the slide needs cannot host it at all, and no amount of
	// bullet-capacity credit should let it outrank one that can. On
	// modern-template a two-column slide (diagram + 8 bullets) scored Two
	// Content at 0.15 — LAST, because 8 bullets overflow its 3-per-column
	// capacity — while Section Divider (one body) scored 0.68 and Title Slide
	// (no body at all) 0.82, so the insights landed in a "Section Number"
	// placeholder and ran off the slide (go-slide-creator-ujya).
	if required := requiredContentPlaceholders(slide); required > 0 {
		if have := countContentPlaceholders(layout); have < required {
			missing := float64(required - have)
			score -= missing * 0.7
			if score < 0.0 {
				score = 0.0
			}
			return score
		}
	}

	// Slot-aware scoring: when a slide uses ::slot1::/::slot2:: markers,
	// it needs at least as many content placeholders as slots.
	// Without this, single-placeholder layouts can win and silently drop content.
	if slide.HasSlots() {
		// Sufficiency was checked above; reaching here means enough
		// placeholders exist. Skip bullet overflow
		// scoring below because slide.Content.Bullets is populated from slot
		// content (AST lower leaks bullets from slots into the main Content
		// struct for backward compatibility). Counting these bullets against
		// the layout's MaxBullets capacity incorrectly penalizes two-column
		// layouts with small per-column bullet limits (e.g., maxBullets=3),
		// causing single-column layouts to outscore them and silently drop
		// the second slot's content (charts, diagrams, etc.).
		return math.Min(score, mappedTextCapacity(layout, slide))
	}

	bulletCount := len(slide.Content.Bullets)
	if len(slide.Content.Left) > 0 || len(slide.Content.Right) > 0 {
		bulletCount = max(len(slide.Content.Left), len(slide.Content.Right))
	}

	// If no bullets, capacity is perfect
	if bulletCount == 0 {
		return math.Min(score, mappedTextCapacity(layout, slide))
	}

	maxBullets := layout.Capacity.MaxBullets
	if maxBullets == 0 {
		maxBullets = 6 // Default assumption
	}

	// Perfect fit
	if bulletCount <= maxBullets {
		return math.Min(score, mappedTextCapacity(layout, slide))
	}

	// Penalize overflow, but never below capacityOverflowFloor: the layout has
	// the placeholders this slide needs, and too much text in the right
	// structure beats the right amount of text in the wrong one (the text-fit
	// findings report the overflow separately).
	overflow := float64(bulletCount - maxBullets)
	penalty := overflow / float64(maxBullets)
	score = math.Max(capacityOverflowFloor, score-penalty)

	return math.Min(score, mappedTextCapacity(layout, slide))
}

// capacityOverflowFloor is the lowest capacity score a structurally sufficient
// layout can receive from bullet overflow alone.
const capacityOverflowFloor = 0.35

// requiredContentPlaceholders returns how many content placeholders a slide
// needs to be laid out without dropping content: two for a side-by-side slide,
// one for any other slide that carries content, zero when there is nothing to
// place (the layout's own chrome decides).
func requiredContentPlaceholders(slide types.SlideDefinition) int {
	if slide.HasSlots() {
		return len(slide.Slots)
	}
	switch slide.Type {
	case types.SlideTypeTwoColumn, types.SlideTypeComparison:
		return 2
	}
	if len(slide.Content.Left) > 0 && len(slide.Content.Right) > 0 {
		return 2
	}
	c := slide.Content
	if len(c.Bullets) > 0 || len(c.BulletGroups) > 0 || c.Body != "" ||
		c.DiagramSpec != nil || c.Table != nil || c.TableRaw != "" || c.ImagePath != "" {
		return 1
	}
	return 0
}

// countContentPlaceholders counts placeholders that can serve as slot targets.
// This mirrors generator.FilterContentPlaceholders logic to avoid cross-package dependency.
func countContentPlaceholders(layout types.LayoutMetadata) int {
	return types.CountContentPlaceholders(layout)
}

// scoreVisualBalance prefers layouts matching content density.
func scoreVisualBalance(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	// Count total content elements
	contentCount := len(slide.Content.Bullets)
	if len(slide.Content.Left) > 0 {
		contentCount += len(slide.Content.Left)
	}
	if len(slide.Content.Right) > 0 {
		contentCount += len(slide.Content.Right)
	}
	if slide.Content.Body != "" {
		contentCount += 1
	}
	if slide.Content.ImagePath != "" {
		contentCount += 1
	}
	if slide.Content.DiagramSpec != nil {
		contentCount += 1
	}

	// Categorize density
	isDense := contentCount > 5
	isSparse := contentCount <= 2

	// Match layout characteristics
	if isDense && layout.Capacity.TextHeavy {
		return 1.0
	}
	if isSparse && layout.Capacity.VisualFocused {
		return 1.0
	}
	if !isDense && !isSparse {
		return 0.8 // Medium density is flexible
	}

	return 0.5
}

// scoreConsistency penalizes repeating the same layout.
func scoreConsistency(layout types.LayoutMetadata, ctx SelectionContext) float64 {
	if ctx.PreviousType == "" {
		return 1.0
	}

	// Penalty for using same layout consecutively
	if layout.ID == ctx.PreviousType {
		return 0.5
	}

	return 1.0
}

// scoreVariety rewards layouts that have been used less frequently.
// Returns 1.0 for unused layouts, scaling down based on usage count.
func scoreVariety(layout types.LayoutMetadata, ctx SelectionContext) float64 {
	// If no usage tracking, return neutral score
	if len(ctx.UsedLayouts) == 0 {
		return 1.0
	}

	// Get usage count for this layout
	usageCount := ctx.UsedLayouts[layout.ID]

	// Calculate max usage to normalize the score
	maxUsage := 0
	for _, count := range ctx.UsedLayouts {
		if count > maxUsage {
			maxUsage = count
		}
	}

	// Unused layout gets perfect variety score
	if usageCount == 0 {
		return 1.0
	}

	// Score decreases based on relative usage
	// If maxUsage is 3 and this layout has been used 3 times, score = 0.4
	// If maxUsage is 3 and this layout has been used 1 time, score = 0.8
	if maxUsage > 0 {
		relativeUsage := float64(usageCount) / float64(maxUsage)
		return 1.0 - (relativeUsage * 0.6) // Range: 0.4 to 1.0
	}

	return 1.0
}

// calculateConfidence computes confidence based on score gap.
func calculateConfidence(topScore float64, scored []scoredLayout, secondIdx int) float64 {
	if secondIdx == -1 {
		// Only one layout
		return topScore
	}

	secondScore := scored[secondIdx].score
	gap := topScore - secondScore
	confidence := gap + (topScore * 0.5)

	// Clamp to [0, 1]
	if confidence > 1.0 {
		confidence = 1.0
	}
	if confidence < 0.0 {
		confidence = 0.0
	}

	return confidence
}

// isLayoutSuitable checks if layout can handle required content types.
func isLayoutSuitable(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	if layoutRejectedForSlide(layout, slide) {
		return false
	}
	switch slide.Type {
	case types.SlideTypeChart, types.SlideTypeDiagram:
		return chartLayoutSuitable(layout)
	case types.SlideTypeImage:
		// Images need a picture slot or one full-width body; never a column
		// of a two-column layout or a divider / cover / closer (go-slide-creator-f0l85).
		if imageSlideLayoutUnsuitable(layout, slide) {
			return false
		}
		return layout.Capacity.HasImageSlot || len(layout.Placeholders) > 0
	case types.SlideTypeTwoColumn:
		return twoColumnLayoutSuitable(layout, slide)
	case types.SlideTypeContent:
		return contentLayoutSuitable(layout, slide)
	default:
		return true
	}
}

// layoutRejectedForSlide reports the rejections that hold whatever the slide
// type: layouts that are not auto-selectable, title-less layouts for slides
// that need a title, and layouts with special-purpose title positioning.
func layoutRejectedForSlide(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	// Deprecated layouts and those whose metadata makes them explicit-only or
	// never are chosen by naming them, not by auto selection (dm4g5, r4afr).
	if !layout.AutoSelectable() {
		return true
	}
	// A layout that draws a designer's sample chart or table (kent-126's
	// "Purple - Charts" / "Purple - Table") shows fake content under any text
	// routed to it: never choose it automatically (go-slide-creator-w0irx).
	if layout.StaticGraphicFrames > 0 {
		return true
	}
	// Visual slides need a real title slot as well as a media/body slot.
	// Statement and quote layouts may have generous body bounds but are
	// intentionally title-less, so they cannot host an automatically selected
	// chart, diagram, or table layout.
	visual := slide.Type == types.SlideTypeChart || slide.Type == types.SlideTypeDiagram ||
		slide.Content.DiagramSpec != nil || slide.Content.TableRaw != "" || slide.Content.Table != nil
	if visual && (findPlaceholder(layout, types.PlaceholderTitle) == nil ||
		slices.Contains(layout.Tags, "statement") || slices.Contains(layout.Tags, "quote")) {
		return true
	}
	// A titled image slide on a title-less layout loses its headline: the
	// title falls back to the only body shape, which the picture then
	// replaces (go-slide-creator-2hkgy). Never choose such a layout.
	if (slide.Type == types.SlideTypeImage || slide.Content.ImagePath != "") && slide.Title != "" &&
		findPlaceholder(layout, types.PlaceholderTitle) == nil {
		return true
	}
	// A section divider's body-shaped slots are decorative (often a large
	// section number), even when the template accidentally labels them content.
	// Never route an ordinary slide into one merely because it has body capacity.
	if slices.Contains(layout.Tags, "section-header") && slide.Type != types.SlideTypeSection {
		return true
	}
	if (slide.Type == types.SlideTypeBlank || slide.Type == types.SlideTypeTitle) && slide.Title != "" && findPlaceholder(layout, types.PlaceholderTitle) == nil {
		// A cover or closing whose variety-scored pick fell on a title-less
		// layout (Blank) dropped its title (go-slide-creator-angf5).
		return true
	}
	return layoutRejectedForSectionTitle(layout, slide)
}

// layoutRejectedForSectionTitle holds the rejections for a divider's or a
// titled slide's title slot: no title slot at all, or a title positioned off
// the standard title-above-content place.
func layoutRejectedForSectionTitle(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	// A divider on a layout with no title slot at all (a "Thank You" layout that
	// is only artwork) drops its title and refuses the deck. A layout tagged
	// title-hidden / title-at-bottom does have a title, placed by design, and a
	// section-header layout may carry its title in the body slot unless that is
	// only the section-number frame (go-slide-creator-w0irx, -lt3vw).
	if slide.Type == types.SlideTypeSection && slide.Title != "" && findPlaceholder(layout, types.PlaceholderTitle) == nil &&
		!slices.Contains(layout.Tags, "title-hidden") && !slices.Contains(layout.Tags, "title-at-bottom") && !(slices.Contains(layout.Tags, "section-header") && HasHeadingSlot(layout, false)) {
		return true
	}
	// Reject layouts with non-standard title positioning when slide has a title.
	// These layouts have title placeholders positioned either:
	// - Off-screen (negative Y) - "title-hidden" tag
	// - At the bottom of the slide (Y > 50% of slide height) - "title-at-bottom" tag
	// Such layouts are designed for special purposes (quotes, statements) and cannot
	// properly display standard title-above-content slides.
	//
	// Exception: Section divider slides (SlideTypeSection) are exempt from this
	// rejection because section-header layouts commonly use title-at-bottom or
	// title-hidden positioning by design (e.g., some templates' Section Header layout has
	// the title in the lower half of the slide as an intentional design choice).
	if slide.Title != "" && slide.Type != types.SlideTypeSection {
		if slices.Contains(layout.Tags, "title-hidden") || slices.Contains(layout.Tags, "title-at-bottom") {
			return true
		}
	}
	return false
}

// chartLayoutSuitable reports whether a layout can host a chart or diagram
// slide.
func chartLayoutSuitable(layout types.LayoutMetadata) bool {
	// Charts/diagrams need full-area placeholders. Section-header, closing,
	// and two-column layouts have narrow or off-center body placeholders that
	// squeeze charts into a fraction of the slide. Reject them outright so
	// variety scoring cannot override the preference for full-width content
	// layouts. Two-column layouts are designed for side-by-side content and
	// their body placeholders are 40-60% of slide width, producing
	// thumbnail-sized charts when a full-width chart is placed in one column.
	if slices.Contains(layout.Tags, "section-header") || slices.Contains(layout.Tags, "closing") || slices.Contains(layout.Tags, "two-column") {
		return false
	}
	// Charts/diagrams can use chart slots or body/content placeholders (rendered as embedded images)
	if layout.Capacity.HasChartSlot {
		return true
	}
	// Fall back to body placeholder for chart/diagram embedding.
	// Reject layouts whose body placeholder is too small for visual content.
	// Check both height (thin text strips < 2 inches) and width (narrow
	// columns < 55% of slide width). Without these guards, a layout with
	// a tiny body placeholder can outscore full-size content layouts and
	// render charts at thumbnail scale.
	//
	// Also reject placeholders with zero bounds (Width==0 or Height==0).
	// Zero bounds indicate unresolved master inheritance — the placeholder's
	// true size is unknown. Allowing such placeholders produces thumbnail
	// charts rendered at (0,0) with no visible area, which was the root
	// cause of SVG thumbnailing bugs on non-standard templates.
	bodyPH := findPlaceholder(layout, types.PlaceholderBody)
	if bodyPH == nil {
		return false
	}
	if bodyPH.Bounds.Height == 0 || bodyPH.Bounds.Width == 0 {
		return false
	}
	if bodyPH.Bounds.Height < minChartPlaceholderHeight {
		return false
	}
	if bodyPH.Bounds.Width < minChartPlaceholderWidth {
		return false
	}
	return true
}

// twoColumnLayoutSuitable reports whether a layout can host a two-column slide.
func twoColumnLayoutSuitable(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	// Two-column slides with explicit ::slot1::/::slot2:: markers need layouts
	// with enough content placeholders to host each slot's content. Accepting
	// a 1-placeholder layout would silently merge or drop slot content.
	if slide.HasSlots() {
		if countContentPlaceholders(layout) < len(slide.Slots) {
			return false
		}
		// Apply minimum-height guard for chart/diagram slots (same logic as
		// SlideTypeChart suitability check). Two-column layouts can have body
		// placeholders with tiny inherited heights that produce thumbnail charts.
		contentPHs := contentPlaceholdersFromLayout(layout)
		for _, slot := range slide.Slots {
			if slot == nil || slot.DiagramSpec == nil {
				continue
			}
			phIdx := slot.SlotNumber - 1
			if phIdx >= 0 && phIdx < len(contentPHs) {
				ph := contentPHs[phIdx]
				if ph.Bounds.Height > 0 && ph.Bounds.Height < minChartPlaceholderHeight {
					return false
				}
			}
		}
		return true
	}
	// Legacy two-column slides (Left/Right fields without slot markers):
	// accept 1-placeholder layouts as a fallback — buildMappings will
	// merge left/right content into a single column.
	bodyPHs := findBodyPlaceholders(layout)
	return len(bodyPHs) >= 1
}

// contentLayoutSuitable reports whether a layout can host a plain content
// slide (table, bullets, body text or media).
func contentLayoutSuitable(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	// Tables need full-width body placeholders. Only layouts tagged
	// "content" have proper body areas; section-header and closing
	// layouts have narrow or off-center placeholders that misalign tables.
	if slide.Content.TableRaw != "" {
		return slices.Contains(layout.Tags, "content")
	}
	// Content slides with body text or bullets need a layout with usable
	// body/content placeholder. Layouts tagged only as title-slide/closing
	// but NOT "content" lack body placeholders and cannot display bullet content.
	hasBodyContent := len(slide.Content.Bullets) > 0 || len(slide.Content.BulletGroups) > 0 || slide.Content.Body != ""
	if hasBodyContent {
		// Bullet groups require an actual body/content placeholder for
		// buildMappings to create a bullets mapping. Without one, the
		// bullet_groups content is silently skipped, producing a blank slide.
		// Verify the placeholder exists even for "content"-tagged layouts to
		// guard against templates where the body placeholder was removed or
		// reclassified (e.g., as image).
		if len(slide.Content.BulletGroups) > 0 {
			bodyPH := findPlaceholder(layout, types.PlaceholderBody)
			return bodyPH != nil
		}
		// Need a layout with content capability
		if slices.Contains(layout.Tags, "content") {
			return true
		}
		// Also accept layouts with adequate bullet capacity
		return layout.Capacity.MaxBullets > 0
	}
	// Content slide with media (chart/diagram) but no body text — needs a
	// layout with an adequate body/content placeholder. Title-slide,
	// section-header, and closing layouts have tiny subtitle placeholders
	// that squeeze media to unusable thumbnail size.
	if slide.Content.DiagramSpec != nil {
		if slices.Contains(layout.Tags, "title-slide") || slices.Contains(layout.Tags, "section-header") || slices.Contains(layout.Tags, "closing") {
			return false
		}
		// Need a body placeholder to embed the media
		bodyPH := findPlaceholder(layout, types.PlaceholderBody)
		return bodyPH != nil
	}
	// Content slide without body content or media can use any layout
	return true
}

// hostsEveryTextBlock reports whether a layout has a separate slot for the
// slide's title and for its body text (body / bullets / bullet groups, or a
// title slide's subtitle). A title-less Statement layout or a title-only
// "Blank + Title" layout would resolve both blocks to one placeholder and the
// renderer would have to drop one of them (go-slide-creator-k3lyz). Section
// dividers are exempt: their body-shaped slots are decorative and the
// section path handles subtitles itself.
func hostsEveryTextBlock(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	if slide.Title == "" || slide.Type == types.SlideTypeSection {
		return true
	}
	hasText := slide.Content.Body != "" || len(slide.Content.Bullets) > 0 || len(slide.Content.BulletGroups) > 0
	if !hasText {
		return true
	}
	if findPlaceholder(layout, types.PlaceholderTitle) == nil {
		return false
	}
	for _, ph := range layout.Placeholders {
		if types.IsDisclosurePlaceholder(ph) {
			continue
		}
		switch ph.Type {
		case types.PlaceholderSubtitle, types.PlaceholderBody, types.PlaceholderContent:
			return true
		}
	}
	return false
}

// requiredCapability returns a description of what's needed for a slide.
func requiredCapability(slide types.SlideDefinition) string {
	switch slide.Type {
	case types.SlideTypeChart, types.SlideTypeDiagram:
		return "chart or body placeholder"
	case types.SlideTypeImage:
		return "image placeholder"
	case types.SlideTypeTwoColumn:
		return "two body/content placeholders"
	default:
		return "text placeholders"
	}
}

// mappingBuilder accumulates content mappings and warnings.
type mappingBuilder struct {
	mappings []ContentMapping
	warnings []string
}

// addTextMapping maps a text content field to a placeholder with truncation check.
// If placeholder is nil and warnIfMissing is true, a warning is added.
func (mb *mappingBuilder) addTextMapping(field, content string, ph *types.PlaceholderInfo, warnIfMissing bool, missingMsg string) {
	if content == "" {
		return
	}
	if ph == nil {
		if warnIfMissing {
			mb.warnings = append(mb.warnings, missingMsg)
		}
		return
	}
	truncated, truncateAt := checkTruncation(content, ph.MaxChars)
	mb.mappings = append(mb.mappings, ContentMapping{
		ContentField:  field,
		PlaceholderID: ph.ID,
		Truncated:     truncated,
		TruncateAt:    truncateAt,
	})
}

// addWarning adds a warning message.
func (mb *mappingBuilder) addWarning(msg string) {
	mb.warnings = append(mb.warnings, msg)
}

// addBulletMapping adds a bullet (or bullet groups) mapping with truncation check.
// If maxBullets > 0 and bulletCount exceeds it, a warning is added.
func (mb *mappingBuilder) addBulletMapping(field string, totalLen int, ph *types.PlaceholderInfo, bulletCount, maxBullets int) {
	if ph == nil {
		return
	}
	truncated, truncateAt := checkTruncation(strings.Repeat("x", totalLen), ph.MaxChars)
	mb.mappings = append(mb.mappings, ContentMapping{
		ContentField:  field,
		PlaceholderID: ph.ID,
		Truncated:     truncated,
		TruncateAt:    truncateAt,
	})
	if maxBullets > 0 && bulletCount > maxBullets {
		mb.addWarning(fmt.Sprintf("Slide has %d bullets but layout supports %d", bulletCount, maxBullets))
	}
}

// buildMappings creates content-to-placeholder mappings.
func buildMappings(layout types.LayoutMetadata, slide types.SlideDefinition) ([]ContentMapping, []string) {
	mb := &mappingBuilder{
		mappings: []ContentMapping{},
		warnings: []string{},
	}

	// Find placeholders by type
	titlePH := findPlaceholder(layout, types.PlaceholderTitle)
	imagePH := findPlaceholder(layout, types.PlaceholderImage)
	chartPH := findPlaceholder(layout, types.PlaceholderChart)

	mb.mapTitle(layout, slide, titlePH)

	// Check if this is a two-column slide with left/right content
	hasTwoColumnContent := len(slide.Content.Left) > 0 || len(slide.Content.Right) > 0
	if hasTwoColumnContent {
		mb.mapTwoColumnBody(layout, slide)
	} else {
		mb.mapStandardBody(layout, slide, titlePH)
	}

	mb.mapImage(layout, slide, imagePH)
	mb.mapChart(layout, slide, chartPH, hasTwoColumnContent)

	return mb.mappings, mb.warnings
}

// mapTitle maps the slide title to the title placeholder, or to a
// body/subtitle/content placeholder on layouts that have none.
func (mb *mappingBuilder) mapTitle(layout types.LayoutMetadata, slide types.SlideDefinition, titlePH *types.PlaceholderInfo) {
	// Map title — fall back to body/subtitle placeholder for section divider layouts
	// that have no title placeholder (e.g. template_2's "Section Devider" layout
	// uses a body placeholder at idx 13 for the section title text).
	if titlePH == nil && slide.Title != "" {
		bodyPH := findPlaceholder(layout, types.PlaceholderBody)
		if bodyPH == nil {
			bodyPH = findPlaceholder(layout, types.PlaceholderSubtitle)
		}
		if bodyPH == nil {
			bodyPH = findPlaceholder(layout, types.PlaceholderContent)
		}
		if bodyPH != nil {
			mb.addTextMapping("title", slide.Title, bodyPH, false, "")
		} else {
			mb.addWarning("No title placeholder found")
		}
	} else {
		mb.addTextMapping("title", slide.Title, titlePH, true, "No title placeholder found")
	}
}

// mapTwoColumnBody maps left/right content onto the layout's body placeholders.
func (mb *mappingBuilder) mapTwoColumnBody(layout types.LayoutMetadata, slide types.SlideDefinition) {
	// Two-column content: find multiple body placeholders
	bodyPlaceholders := findBodyPlaceholders(layout)
	if len(bodyPlaceholders) >= 2 {
		// Map left content to first body placeholder (typically positioned on left)
		// Use unique placeholder identifier (index preferred over name to handle duplicates)
		if len(slide.Content.Left) > 0 {
			mb.mappings = append(mb.mappings, ContentMapping{
				ContentField:  "left",
				PlaceholderID: bodyPlaceholders[0].ID,
				Truncated:     false,
			})
		}
		// Map right content to second body placeholder (typically positioned on right)
		if len(slide.Content.Right) > 0 {
			mb.mappings = append(mb.mappings, ContentMapping{
				ContentField:  "right",
				PlaceholderID: bodyPlaceholders[1].ID,
				Truncated:     false,
			})
		}
	} else if len(bodyPlaceholders) == 1 {
		// Only one body placeholder - combine left and right content
		mb.addWarning("Two-column content but only one body placeholder found; content will be combined")
		combined := append(slide.Content.Left, slide.Content.Right...)
		if len(combined) > 0 {
			mb.mappings = append(mb.mappings, ContentMapping{
				ContentField:  "bullets",
				PlaceholderID: bodyPlaceholders[0].ID,
				Truncated:     false,
			})
		}
	} else {
		mb.addWarning("No body placeholders found for two-column content")
	}
}

// mapStandardBody maps body text, bullets, bullet groups and a standalone
// table onto the layout's single body placeholder.
func (mb *mappingBuilder) mapStandardBody(layout types.LayoutMetadata, slide types.SlideDefinition, titlePH *types.PlaceholderInfo) {
	// Standard content: use single body placeholder
	bodyPH := findPlaceholder(layout, types.PlaceholderBody)
	if slide.AutoSectionNumber {
		for i := range layout.Placeholders {
			if layout.Placeholders[i].Role == types.PlaceholderRoleSectionNumber {
				bodyPH = &layout.Placeholders[i]
				break
			}
		}
	}

	// For title-only layouts (like "Title Slide"), fall back to subtitle placeholder
	// when body placeholder is not available. This allows content like "Questions and
	// Discussion" on Thank You slides to render in the subtitle position.
	//
	// However, skip subtitle placeholders with very small fonts (< 14pt / 1400 hPt).
	// Some templates (e.g. closing layouts) use the subtitle as a legal
	// disclaimer area (11pt, bottom-right corner). Routing body content there
	// renders it in the wrong position with illegible font size.
	// In that case, fall back to the title placeholder so BuildContentItems can
	// combine title and body text in a single placeholder.
	if bodyPH == nil {
		subtitlePH := findPlaceholder(layout, types.PlaceholderSubtitle)
		if subtitlePH != nil && (subtitlePH.FontSize == 0 || subtitlePH.FontSize >= 1400) {
			// FontSize=0 means unresolved — assume usable; >= 14pt is adequate.
			bodyPH = subtitlePH
		} else if subtitlePH != nil && slide.Content.Body != "" && titlePH != nil {
			// Subtitle too small for body content — route body to title placeholder.
			// BuildContentItems merges title + body when they share a placeholder.
			bodyPH = titlePH
		}
	}

	hasBody := slide.Content.Body != ""
	hasTable := slide.Content.TableRaw != ""
	hasBullets := len(slide.Content.Bullets) > 0
	hasBulletGroups := len(slide.Content.BulletGroups) > 0

	// Standalone table: create a body mapping so BuildContentItems can
	// route it to ContentTable. The table replaces body content.
	if hasTable && !hasBody && bodyPH != nil {
		mb.mappings = append(mb.mappings, ContentMapping{
			ContentField:  "body",
			PlaceholderID: bodyPH.ID,
		})
	}

	// Prefer BulletGroups over flat bullets (hierarchical structure with section headers)
	if hasBulletGroups && bodyPH == nil {
		mb.addWarning("No body placeholder found for bullet_groups content; slide will render blank")
	}
	if hasBulletGroups && bodyPH != nil {
		// If there's also body text, add a body mapping first so that
		// BuildContentItems can combine it with the bullet groups
		if hasBody {
			mb.addTextMapping("body", slide.Content.Body, bodyPH, false, "")
		}
		totalLen := calculateBulletGroupsLength(slide.Content.BulletGroups)
		if hasBody {
			totalLen += len(slide.Content.Body)
		}
		mb.addBulletMapping("bullets", totalLen, bodyPH, len(slide.Content.Bullets), layout.Capacity.MaxBullets)
	} else if hasBody && hasBullets && bodyPH != nil {
		// When both body and bullets are present, combine them into a single mapping
		totalLen := len(slide.Content.Body) + calculateBulletLength(slide.Content.Bullets) + len(slide.Content.BodyAfterBullets)
		mb.addBulletMapping("body_and_bullets", totalLen, bodyPH, len(slide.Content.Bullets), layout.Capacity.MaxBullets)
	} else {
		// Map body text only if no bullets
		mb.addTextMapping("body", slide.Content.Body, bodyPH, false, "")
		// Map bullets only if no body
		if hasBullets && bodyPH != nil {
			totalLen := calculateBulletLength(slide.Content.Bullets)
			mb.addBulletMapping("bullets", totalLen, bodyPH, len(slide.Content.Bullets), layout.Capacity.MaxBullets)
		}
	}
}

// mapImage maps image content to the image placeholder, falling back to a
// body placeholder.
func (mb *mappingBuilder) mapImage(layout types.LayoutMetadata, slide types.SlideDefinition, imagePH *types.PlaceholderInfo) {
	// Map image
	// First try dedicated image placeholder, then fall back to body/content placeholder.
	// This prevents blank slides when a layout has no image placeholder but the slide has image content.
	if slide.Content.ImagePath != "" {
		if imagePH != nil {
			mb.mappings = append(mb.mappings, ContentMapping{
				ContentField:  "image",
				PlaceholderID: imagePH.ID,
				Truncated:     false,
			})
		} else {
			// Fall back to body placeholder for image rendering
			bodyPHs := findBodyPlaceholders(layout)
			if len(bodyPHs) >= 1 {
				mb.mappings = append(mb.mappings, ContentMapping{
					ContentField:  "image",
					PlaceholderID: bodyPHs[0].ID,
					Truncated:     false,
				})
				mb.addWarning("No image placeholder found; image placed in body placeholder")
			} else {
				mb.addWarning("No image placeholder found and no body placeholder available")
			}
		}
	}
}

// mapChart maps a chart or diagram to the chart placeholder, falling back to
// a body placeholder (the unused one on a two-column slide).
func (mb *mappingBuilder) mapChart(layout types.LayoutMetadata, slide types.SlideDefinition, chartPH *types.PlaceholderInfo, hasTwoColumnContent bool) {
	// Map chart or diagram
	// First try dedicated chart placeholder, then fall back to body/content placeholder.
	// For two-column slides with charts, route to the unused body placeholder.
	hasChart := slide.Content.DiagramSpec != nil
	if hasChart {
		if chartPH != nil {
			mb.mappings = append(mb.mappings, ContentMapping{
				ContentField:  "chart",
				PlaceholderID: chartPH.ID,
				Truncated:     false,
			})
		} else {
			// Fall back to body/content placeholder for chart embedding as image.
			// For two-column slides, find the unused body placeholder.
			hasBodyText := slide.Content.Body != ""
			bodyPHs := findBodyPlaceholders(layout)

			if hasTwoColumnContent && len(bodyPHs) >= 2 {
				// Two-column slide with chart: find the body placeholder NOT used
				// by left/right text content. Left maps to bodyPHs[0], Right to
				// bodyPHs[1]. Put the chart in whichever is unused.
				leftUsed := len(slide.Content.Left) > 0
				rightUsed := len(slide.Content.Right) > 0
				if leftUsed && !rightUsed {
					// Left text in bodyPHs[0], chart goes in bodyPHs[1]
					mb.mappings = append(mb.mappings, ContentMapping{
						ContentField:  "diagram",
						PlaceholderID: bodyPHs[1].ID,
						Truncated:     false,
					})
				} else if !leftUsed && rightUsed {
					// Right text in bodyPHs[1], chart goes in bodyPHs[0]
					mb.mappings = append(mb.mappings, ContentMapping{
						ContentField:  "diagram",
						PlaceholderID: bodyPHs[0].ID,
						Truncated:     false,
					})
				} else {
					// Both sides have text — chart must share a placeholder
					mb.mappings = append(mb.mappings, ContentMapping{
						ContentField:  "diagram",
						PlaceholderID: bodyPHs[0].ID,
						Truncated:     false,
					})
					mb.addWarning("No chart placeholder found; chart shares placeholder with two-column text")
				}
			} else if len(bodyPHs) >= 1 {
				mb.mappings = append(mb.mappings, ContentMapping{
					ContentField:  "diagram",
					PlaceholderID: bodyPHs[0].ID,
					Truncated:     false,
				})
				if hasBodyText {
					mb.addWarning("No chart placeholder found; chart overwrites body text in body placeholder")
				} else {
					mb.addWarning("No chart placeholder found; using body placeholder for chart/diagram")
				}
			} else {
				mb.addWarning("No chart or body placeholder found for chart content")
			}
		}
	}
}

// calculateBulletLength calculates the total character length of all bullets.
func calculateBulletLength(bullets []string) int {
	totalLen := 0
	for _, bullet := range bullets {
		totalLen += len(bullet)
	}
	return totalLen
}

// calculateBulletGroupsLength calculates the total character length of bullet groups.
func calculateBulletGroupsLength(groups []types.BulletGroup) int {
	totalLen := 0
	for _, group := range groups {
		totalLen += len(group.Header)
		for _, bullet := range group.Bullets {
			totalLen += len(bullet)
		}
	}
	return totalLen
}

// findPlaceholder returns the first placeholder of a given type.
// For PlaceholderBody, it also falls back to PlaceholderContent since many templates
// use non-standard placeholder types (e.g., type="unknown") that get classified as content.
func findPlaceholder(layout types.LayoutMetadata, phType types.PlaceholderType) *types.PlaceholderInfo {
	// First, try to find exact match
	for i := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(layout.Placeholders[i]) && layout.Placeholders[i].Type == phType {
			return &layout.Placeholders[i]
		}
	}

	// Fallback: PlaceholderBody can use PlaceholderContent as alternative
	// This handles templates with non-standard placeholder types (type="unknown", etc.)
	if phType == types.PlaceholderBody {
		for i := range layout.Placeholders {
			if !types.IsDisclosurePlaceholder(layout.Placeholders[i]) && layout.Placeholders[i].Type == types.PlaceholderContent {
				return &layout.Placeholders[i]
			}
		}
	}

	return nil
}

// findBodyPlaceholders returns body/content placeholders suitable for main content, sorted by X position.
// This is used for two-column layouts where multiple body placeholders are needed.
// Returns placeholders sorted left-to-right by their X coordinate.
// Prioritizes PlaceholderBody over PlaceholderContent, and filters out date/footer/slide number placeholders.
func findBodyPlaceholders(layout types.LayoutMetadata) []types.PlaceholderInfo {
	var bodyPHs []types.PlaceholderInfo

	// First pass: collect only PlaceholderBody (primary content areas)
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) && ph.Type == types.PlaceholderBody {
			bodyPHs = append(bodyPHs, ph)
		}
	}

	// If we found at least 2 body placeholders, use them
	if len(bodyPHs) >= 2 {
		sortPlaceholdersByX(bodyPHs)
		return bodyPHs
	}

	// Fallback: include PlaceholderContent, but filter out common non-content placeholders
	// by checking the ID contains keywords like "date", "footer", "slide number"
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) && ph.Type == types.PlaceholderContent {
			// Skip date, footer, and slide number placeholders
			lowerID := strings.ToLower(ph.ID)
			if strings.Contains(lowerID, "date") ||
				strings.Contains(lowerID, "footer") ||
				strings.Contains(lowerID, "slide number") ||
				strings.Contains(lowerID, "slidenumber") {
				continue
			}
			bodyPHs = append(bodyPHs, ph)
		}
	}

	sortPlaceholdersByX(bodyPHs)
	return bodyPHs
}

// sortPlaceholdersByX sorts placeholders by X position (left to right).
func sortPlaceholdersByX(phs []types.PlaceholderInfo) {
	slices.SortStableFunc(phs, func(a, b types.PlaceholderInfo) int {
		return cmp.Compare(a.Bounds.X, b.Bounds.X)
	})
}

// sortScoredLayouts sorts scored layouts by score descending (highest first).
// Equal scores are ordered by base layout before declared variant, then by
// layouts whose role matches the requested slide type (layoutRoleMatches),
// then by numeric layout number, so the choice never depends on the order the
// template archive happens to list its layouts (go-slide-creator-y1vph).
// Layouts without a number keep their input order after numbered ones.
func sortScoredLayouts(layouts []scoredLayout, slide types.SlideDefinition) {
	slices.SortStableFunc(layouts, func(a, b scoredLayout) int {
		if c := cmp.Compare(b.score, a.score); c != 0 { // descending
			return c
		}
		if av, bv := a.layout.IsVariant(), b.layout.IsVariant(); av != bv {
			if av {
				return 1
			}
			return -1
		}
		if ar, br := layoutRoleMatches(*a.layout, slide), layoutRoleMatches(*b.layout, slide); ar != br {
			if ar {
				return -1
			}
			return 1
		}
		switch na, nb := layoutNumber(a.layout.ID), layoutNumber(b.layout.ID); {
		case na >= 0 && nb >= 0:
			return cmp.Compare(na, nb)
		case na >= 0:
			return -1
		case nb >= 0:
			return 1
		}
		return 0
	})
}

// layoutRoleMatches reports whether a layout's canonical role or
// classification tags are the role the slide type asks for: a section slide a
// section-header layout, a content slide a content layout, an image slide a
// layout with a picture slot, a title slide the cover. It only orders layouts
// whose heuristic scores are already equal.
func layoutRoleMatches(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	slideType := slide.Type
	if slide.Content.ImagePath != "" && slideType != types.SlideTypeTitle {
		slideType = types.SlideTypeImage // a picture makes it an image slide whatever it is called
	}
	switch slideType {
	case types.SlideTypeTitle:
		return isTitleSlideLayout(layout)
	case types.SlideTypeSection:
		return slices.Contains(layout.Tags, "section-header") || layout.CanonicalType.Family() == types.LayoutFamilySectionDivider
	case types.SlideTypeImage:
		// A full-image layout is the cover-style fallback (scoreImageSlide ranks it
		// below a picture frame); a side picture frame is the image-slide role.
		return layout.Capacity.HasImageSlot && !slices.Contains(layout.Tags, "full-image")
	case types.SlideTypeChart, types.SlideTypeDiagram:
		return layout.Capacity.HasChartSlot || slices.Contains(layout.Tags, "content")
	case types.SlideTypeTwoColumn:
		return slices.Contains(layout.Tags, "two-column")
	case types.SlideTypeComparison:
		return slices.Contains(layout.Tags, "comparison") || slices.Contains(layout.Tags, "two-column")
	case types.SlideTypeContent:
		return slices.Contains(layout.Tags, "content") || layout.CanonicalType.Family() == types.LayoutFamilyOneContent
	}
	return false
}

// checkTruncation determines if content will be truncated.
func checkTruncation(content string, maxChars int) (bool, int) {
	if maxChars == 0 {
		return false, 0
	}

	if len(content) > maxChars {
		return true, maxChars
	}

	return false, 0
}

// narrowDiagramThreshold is the minimum placeholder width (in EMUs) for complex
// diagrams to remain legible. Matches generator.narrowPlaceholderThreshold.
// Approximately 50% of a standard 16:9 slide width (12,192,000 EMU).
// This threshold allows 60/40 splits (60% column ≈ 6.4M EMU) to pass while
// penalizing 50/50 and narrower splits for complex diagrams.
const narrowDiagramThreshold int64 = 6096000

// minChartPlaceholderHeight is the minimum placeholder height (in EMUs) for a
// layout to be considered suitable for chart/diagram content. Layouts with body
// placeholders shorter than this are thin text strips unsuitable for visual
// content. 1828800 EMU ≈ 2 inches (20% of a standard 16:9 slide height).
const minChartPlaceholderHeight int64 = 1828800

// minChartPlaceholderWidth is the minimum placeholder width (in EMUs) for a
// layout to be considered suitable for chart/diagram content. Layouts with body
// placeholders narrower than this produce compressed charts with illegible
// labels. 6705600 EMU ≈ 55% of standard 16:9 slide width (12192000 EMU),
// which rejects two-column and other narrow-body layouts.
const minChartPlaceholderWidth int64 = 6705600

// needsFullWidthDiagramTypes lists diagram types that become illegible when
// compressed into narrow (<55% slide width) placeholders. These have dense
// text labels, grid layouts, or hierarchical structures requiring full width.
// Matches and extends generator.complexDiagramTypes.
var needsFullWidthDiagramTypes = map[string]bool{
	// Grid/matrix layouts — many labeled cells
	"business_model_canvas": true,
	"nine_box_talent":       true,
	"pestel":                true,
	"swot":                  true,
	"heatmap":               true,
	"matrix_2x2":            true,
	// Hierarchical/flow layouts — labels truncate in narrow columns
	"org_chart":           true,
	"fishbone":            true,
	"process_flow":        true,
	"value_chain":         true,
	"porters_five_forces": true,
	// Timeline/Gantt — horizontal space critical for date labels
	"timeline": true,
	"gantt":    true,
	// Multi-element visual layouts
	"kpi_dashboard": true,
	"venn":          true,
	// Funnel — bottom segments too narrow for inside labels
	"funnel": true,
	// Panel layout — multiple side-by-side panels with icons, titles, and body text.
	// The icon_columns/icon_rows/stat_cards aliases resolve to panel_layout and
	// must share its full-width preference.
	"panel_layout": true,
	"icon_columns": true,
	"icon_rows":    true,
	"stat_cards":   true,
}

// chromeLayoutPenalty is subtracted from a divider/title layout's score when the
// slide actually carries content. It is large enough to outrank any capacity or
// variety credit such a layout can earn.
const chromeLayoutPenalty = 0.45

// penalizeChromeLayoutForContent returns chromeLayoutPenalty when a
// content-bearing slide is scored against a layout whose job is chrome: a
// section divider, a title slide, or any layout with no content placeholder at
// all. Section and title SLIDES are exempt — those belong on chrome layouts.
func penalizeChromeLayoutForContent(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	if requiredContentPlaceholders(slide) == 0 {
		return 0
	}
	switch slide.Type {
	case types.SlideTypeTitle, types.SlideTypeSection:
		return 0
	}
	if countContentPlaceholders(layout) == 0 {
		return chromeLayoutPenalty
	}
	if slices.Contains(layout.Tags, "section-header") || slices.Contains(layout.Tags, "title-slide") || slices.Contains(layout.Tags, "blank") {
		return chromeLayoutPenalty
	}
	switch layout.CanonicalType {
	case types.CanonicalLayoutSectionDivider, types.CanonicalLayoutTitleSlide,
		types.CanonicalLayoutBlank, types.CanonicalLayoutClosing:
		return chromeLayoutPenalty
	}
	return 0
}

// sideBySideByDesign reports a slide whose author asked for two columns.
func sideBySideByDesign(slide types.SlideDefinition) bool {
	switch slide.Type {
	case types.SlideTypeTwoColumn, types.SlideTypeComparison:
		return true
	}
	return false
}

// slideNeedsFullWidthDiagram reports whether any diagram on the slide is one of
// the types that cannot be read at half width.
func slideNeedsFullWidthDiagram(slide types.SlideDefinition) bool {
	if spec := slide.Content.DiagramSpec; spec != nil && needsFullWidthDiagramTypes[spec.Type] {
		return true
	}
	for _, slot := range slide.Slots {
		if slot != nil && slot.DiagramSpec != nil && needsFullWidthDiagramTypes[slot.DiagramSpec.Type] {
			return true
		}
	}
	return false
}

// penalizeNarrowDiagramSlot returns a penalty (0.0–0.5) when a chart/diagram
// would be placed in a placeholder narrower than narrowDiagramThreshold.
// This prevents layout selection from choosing layouts that compress charts and
// diagrams into a fraction of the slide when wider alternatives are available.
//
// Penalty levels:
//   - 0.5: Complex diagram types (SWOT, org_chart, heatmap, etc.) in narrow area
//   - 0.3: Any chart/diagram type in narrow area (bar_chart, pie_chart, etc.)
//   - 0.0: Content area is wide enough, or slide has no diagram
func penalizeNarrowDiagramSlot(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	// An explicit side-by-side slide asked for a narrow diagram: the author (or
	// the chart-insights fallback) put a diagram beside text on purpose, and
	// penalising the narrow column pushed the correct two-column layout below
	// single-column ones, which then drop the second column's content entirely
	// (go-slide-creator-ujya). Diagram types that genuinely need full width —
	// a business model canvas, an org chart — keep their penalty: no author
	// intent makes those readable at half width.
	if sideBySideByDesign(slide) && !slideNeedsFullWidthDiagram(slide) {
		return 0
	}

	// Case 1: Slotted slides — check each slot for diagram content
	if slide.HasSlots() && slotDiagramInNarrowPlaceholder(layout, slide) {
		return 0.5 // Heavy penalty — forces full-width layout to win
	}

	// Case 2: Non-slotted chart/diagram slides
	if slide.Content.DiagramSpec != nil {
		contentWidth := diagramHostWidth(layout)

		if contentWidth > 0 && contentWidth < narrowDiagramThreshold {
			if needsFullWidthDiagramTypes[slide.Content.DiagramSpec.Type] {
				return 0.5 // Heavy penalty for complex diagrams
			}
			return 0.3 // Moderate penalty for any chart in narrow area
		}
	}

	return 0.0
}

// slotDiagramInNarrowPlaceholder reports whether a slot holding a
// full-width-only diagram maps to a content placeholder narrower than
// narrowDiagramThreshold.
func slotDiagramInNarrowPlaceholder(layout types.LayoutMetadata, slide types.SlideDefinition) bool {
	contentPHs := contentPlaceholdersFromLayout(layout)
	for _, slot := range slide.Slots {
		if slot == nil || slot.DiagramSpec == nil {
			continue
		}
		if !needsFullWidthDiagramTypes[slot.DiagramSpec.Type] {
			continue
		}
		// Map slot number to content placeholder (1-indexed → 0-indexed)
		phIdx := slot.SlotNumber - 1
		if phIdx >= 0 && phIdx < len(contentPHs) {
			if contentPHs[phIdx].Bounds.Width > 0 && contentPHs[phIdx].Bounds.Width < narrowDiagramThreshold {
				return true
			}
		}
	}
	return false
}

// diagramHostWidth is the content width that would host a diagram. Charts use
// the chart slot when available (scored as perfect match by scoreChartSlide),
// otherwise the body placeholder is the fallback.
func diagramHostWidth(layout types.LayoutMetadata) int64 {
	contentWidth := int64(0)
	if layout.Capacity.HasChartSlot {
		chartPH := findPlaceholder(layout, types.PlaceholderChart)
		if chartPH != nil && chartPH.Bounds.Width > 0 {
			contentWidth = chartPH.Bounds.Width
		}
	}
	if contentWidth == 0 {
		bodyPH := findPlaceholder(layout, types.PlaceholderBody)
		if bodyPH != nil && bodyPH.Bounds.Width > 0 {
			contentWidth = bodyPH.Bounds.Width
		}
	}
	return contentWidth
}

// contentPlaceholdersFromLayout returns content placeholders sorted by index.
func contentPlaceholdersFromLayout(layout types.LayoutMetadata) []types.PlaceholderInfo {
	return types.ContentPlaceholders(layout.Placeholders)
}
