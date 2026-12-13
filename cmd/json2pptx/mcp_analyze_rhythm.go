package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/rhythm"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/types"
)

// --- Tool definition ---

func mcpAnalyzeDeckRhythmTool() mcp.Tool {
	return withPresentationOrDeckIDChoice(mcp.NewTool("analyze_deck_rhythm",
		mcp.WithDescription(`Analyze a presentation's visual rhythm — pattern repetition, density variation, and accent usage across slides.

Use this BEFORE calling generate_presentation to detect monotony and inform pattern choices. Unlike score_deck (which requires a full generation pass), this tool performs lightweight static analysis on the JSON input.

Returns per-slide fingerprints, pattern run detection, a density coefficient of variation, accent balance, and actionable recommendations for breaking repetitive runs.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaAnalyzeDeckRhythm)),
		mcp.WithObject("presentation",
			mcp.Description("Presentation definition. Same schema as generate_presentation."),
			mcp.Properties(map[string]any{
				"template": map[string]any{"type": "string", "description": "Template name"},
				"slides":   map[string]any{"type": "array", "description": "Array of slide definitions", "items": map[string]any{"type": "object"}},
			}),
		),
		mcp.WithString("deck_id", mcp.Description("Stored raw presentation handle from generate_presentation/repair_slide, or a DeckSpec handle. Alternative to presentation; analysis does not mutate either source.")),
	))
}

// --- Handler ---

func handleAnalyzeDeckRhythm(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return analyzeDeckRhythmCall(ctx, request, false, nil)
}

// analyzeDeckRhythmCall runs the analysis. sectionsDeclined reports a deck
// whose DeckSpec set meta.chrome.tracker: false; a raw presentation says the
// same with chrome.tracker: false (go-slide-creator-th6o9).
func analyzeDeckRhythmCall(ctx context.Context, request mcp.CallToolRequest, sectionsDeclined bool, layoutsFor func(template string) []types.LayoutMetadata) (*mcp.CallToolResult, error) {
	jsonStr, paramErr := objectParamAsJSON(request, "presentation")
	if paramErr != nil {
		return paramErr, nil
	}
	if jsonStr == "" {
		return argRequired(request, "analyze_deck_rhythm", "presentation", "object", map[string]any{
			"template": "<template-name>",
			"slides":   []any{},
		}, nextCallGetInputSchema()), nil
	}

	var input PresentationInput
	if err := strictUnmarshalJSON([]byte(jsonStr), &input); err != nil {
		return argInvalidJSON("presentation", fmt.Sprintf("invalid JSON: %v", err), "object", nil, nil), nil
	}

	if len(input.Slides) == 0 {
		return argRequired(request, "analyze_deck_rhythm", "presentation.slides", "array", []any{map[string]any{"layout_id": "title"}}, nextCallGetInputSchema()), nil
	}

	var declared struct {
		Chrome struct {
			Tracker *bool `json:"tracker"`
		} `json:"chrome"`
	}
	if json.Unmarshal([]byte(jsonStr), &declared) == nil && declared.Chrome.Tracker != nil && !*declared.Chrome.Tracker {
		sectionsDeclined = true
	}
	var layouts []types.LayoutMetadata
	if layoutsFor != nil && input.Template != "" {
		layouts = layoutsFor(input.Template)
	}
	result := analyzeDeckRhythmOnLayouts(input.Slides, input.AccentStrategy, rhythm.Options{SectionsDeclined: sectionsDeclined}, layouts)

	return mcpOK(ctx, result)
}

func (mc *mcpConfig) handleAnalyzeDeckRhythm(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	jsonStr, _, paramErr := mc.presentationForTool("analyze_deck_rhythm", request)
	if paramErr != nil {
		return paramErr, nil
	}
	var presentation any
	if err := json.Unmarshal([]byte(jsonStr), &presentation); err != nil {
		return argInvalidJSON("presentation", fmt.Sprintf("invalid JSON: %v", err), "object", nil, nil), nil
	}
	return analyzeDeckRhythmCall(ctx, mcpRequestWithArgs(map[string]any{"presentation": presentation}), mc.deckDeclinesSections(request), mc.rhythmLayouts)
}

// rhythmLayouts reads a template's layouts for the rhythm analysis; nil when
// the template cannot be resolved (the analysis then ignores layouts).
func (mc *mcpConfig) rhythmLayouts(templateName string) []types.LayoutMetadata {
	layouts, diag := semanticTemplateLayouts(templateName, mc.templatesDir, mc.cache)
	if diag != nil {
		return nil
	}
	return layouts
}

// deckDeclinesSections reports whether the call's deck_id names a DeckSpec
// whose meta.chrome sets tracker: false. The compiled presentation cannot
// say so: a false tracker is simply absent from it.
func (mc *mcpConfig) deckDeclinesSections(request mcp.CallToolRequest) bool {
	id, _ := request.GetArguments()["deck_id"].(string)
	handle, ok := mc.deckHandles.Load(strings.TrimSpace(id))
	if !ok || handle.RawPresentation != nil {
		return false
	}
	spec, _ := semantic.Parse(handle.Filename, handle.Spec)
	return spec != nil && spec.Meta.Chrome != nil && spec.Meta.Chrome.TrackerDeclined
}

// --- Adapter: SlideInput DTOs -> internal/rhythm engine ---

// analyzeDeckRhythm projects the JSON slide inputs into the package-local
// rhythm.Slide model and runs the extracted analysis engine. Both the
// analyze_deck_rhythm MCP tool and score_deck's composition axis go through
// this single adapter so they share one source of truth for composition
// analysis.
func analyzeDeckRhythm(slides []SlideInput) *rhythm.Result {
	return analyzeDeckRhythmWithStrategy(slides, "")
}

// analyzeDeckRhythmWithStrategy also resolves each pattern slide's accent from
// the deck's accent_strategy, so accent_balance is measured on decks built
// from patterns / DeckSpec (go-slide-creator-hl17m).
func analyzeDeckRhythmWithStrategy(slides []SlideInput, accentStrategy string) *rhythm.Result {
	return analyzeDeckRhythmWith(slides, accentStrategy, rhythm.Options{})
}

// analyzeDeckRhythmWith is analyzeDeckRhythmWithStrategy with the deck-level
// options the caller knows.
func analyzeDeckRhythmWith(slides []SlideInput, accentStrategy string, opts rhythm.Options) *rhythm.Result {
	return analyzeDeckRhythmOnLayouts(slides, accentStrategy, opts, nil)
}

// rhythmLayoutClasses names, per slide, the design of the layout the slide is
// drawn on: the explicit layout_id, else the layout the engine selects, reduced
// to its placeholder geometry (rhythm.LayoutClasses). Without the template's
// layouts every class is "" and no layout tells slides apart.
func rhythmLayoutClasses(slides []SlideInput, layouts []types.LayoutMetadata) []string {
	out := make([]string, len(slides))
	if len(layouts) == 0 {
		return out
	}
	classes := rhythm.LayoutClasses(layouts)
	titleClasses := rhythm.TitleClasses(layouts)
	for i, l := range predictSlideLayouts(&PresentationInput{Slides: slides}, layouts) {
		switch {
		case l == nil:
		case rhythm.FillsOneTextBody(slideBodyKinds(slides[i])):
			out[i] = "text-body, title like " + titleClasses[l.ID]
		default:
			out[i] = classes[l.ID]
		}
	}
	return out
}

// slideBodyKinds lists the content types of a slide's non-headline items.
func slideBodyKinds(s SlideInput) []string {
	var kinds []string
	for _, c := range s.Content {
		if slideinfer.IsHeadlinePlaceholderID(c.PlaceholderID) || c.Type == "" {
			continue
		}
		kinds = append(kinds, c.Type)
	}
	return kinds
}

// analyzeDeckRhythmOnLayouts is analyzeDeckRhythmWith given the template's
// layouts, so slides on layouts of one geometry read as one design whether the
// author named the layout or the engine chose it (go-slide-creator-rp0cu).
func analyzeDeckRhythmOnLayouts(slides []SlideInput, accentStrategy string, opts rhythm.Options, layouts []types.LayoutMetadata) *rhythm.Result {
	classes := rhythmLayoutClasses(slides, layouts)
	strategy := patterns.AccentStrategy(accentStrategy)
	sectionIndices := slideSectionIndices(slides, nil)
	backMatter := deckBackMatter(slides, nil)
	rhythmSlides := make([]rhythm.Slide, len(slides))
	for i, s := range slides {
		rhythmSlides[i] = toRhythmSlide(s)
		rhythmSlides[i].LayoutClass = classes[i]
		rhythmSlides[i].Appendix = backMatter[i]
		if s.Pattern != nil {
			rhythmSlides[i].PatternAccent = rhythmPatternAccent(s.Pattern, strategy, i, sectionIndices[i])
		}
	}
	return rhythm.AnalyzeWith(rhythmSlides, opts)
}

// rhythmPatternAccent is the accent a pattern slide renders in: its explicit
// overrides.accent, else the strategy's default for the slide.
func rhythmPatternAccent(p *PatternInput, strategy patterns.AccentStrategy, slideIndex, sectionIndex int) string {
	if len(p.Overrides) > 0 {
		var o struct {
			Accent string `json:"accent"`
		}
		if json.Unmarshal(p.Overrides, &o) == nil && isAccentColor(o.Accent) {
			return o.Accent
		}
	}
	return patterns.AccentForStrategy(strategy, slideIndex, sectionIndex)
}

// toRhythmSlide projects a single SlideInput into the analyzer's input model.
// It records the structural flags, content kinds, and accent hints the engine
// needs, and pre-builds a resolution-ready shape_grid for density measurement.
func toRhythmSlide(s SlideInput) rhythm.Slide {
	rs := rhythm.Slide{
		LayoutID: s.LayoutID, Takeaway: strings.TrimSpace(s.Takeaway),
		SlideType:    s.SlideType,
		HasPattern:   s.Pattern != nil,
		HasShapeGrid: s.ShapeGrid != nil,
		HasCompose:   s.Compose != nil,
		Compose:      rhythmCompose(s.Compose),
		Role:         rhythmRole(s),
		HasTakeaway:  strings.TrimSpace(s.Takeaway) != "",
		HasSource:    strings.TrimSpace(s.Source) != "" || s.SourceLink != nil,
	}
	_, rs.Title = extractTitleText(s)
	rs.Motif, rs.MotifVariant = rhythmMotif(s)
	var text []string
	if s.Pattern != nil {
		rs.PatternName = s.Pattern.Name
		vals := patternValueStrings(s.Pattern.Values)
		text = append(text, vals.text...)
		rs.HasTakeaway = rs.HasTakeaway || vals.takeaway
		rs.HasSource = rs.HasSource || vals.source
	}
	// Region text lets break suggestions follow what a composed slide says.
	text = append(text, composeValueText(s.Compose)...)
	if len(s.Content) > 0 {
		rs.ContentKinds = make([]string, len(s.Content))
		for i, c := range s.Content {
			rs.ContentKinds[i] = c.Type
		}
		text = append(text, contentBodyText(s.Content)...)
	}
	rs.Text = strings.Join(text, " ")
	if s.ShapeGrid != nil {
		projectGridAccents(&rs, s.ShapeGrid)
		rs.Grid = buildDensityGrid(s.ShapeGrid)
	}
	projectRhythmGeometry(s, &rs)
	return rs
}

// rhythmMotif resolves the visual motif a slide draws
// (go-slide-creator-rd7oj): the pattern's declared motif for its explicit
// style, or the chart / diagram / table / image the content carries. A
// hand-built shape_grid and a composed slide have no single motif; a slide of
// text and bullets is left to the analyzer, which knows the structural roles.
func rhythmMotif(s SlideInput) (motif, variant string) {
	switch {
	case s.Compose != nil, s.ShapeGrid != nil:
		return "", ""
	case s.Pattern != nil:
		return string(patterns.MotifFor(s.Pattern.Name, s.Pattern.Values, s.Pattern.Overrides)), patterns.Default().ResolveAlias(s.Pattern.Name)
	}
	for i := range s.Content {
		item := &s.Content[i]
		switch {
		case item.ChartValue != nil && item.ChartValue.Type != "":
			return string(patterns.MotifChart), string(item.ChartValue.Type)
		case item.DiagramValue != nil && item.DiagramValue.Type != "":
			if isChartishDiagramType(item.DiagramValue.Type) {
				return string(patterns.MotifChart), item.DiagramValue.Type
			}
			return string(patterns.MotifDiagram), item.DiagramValue.Type
		}
	}
	return "", ""
}

// rhythmCompose projects a compose envelope into the analyzer's region
// structure: direction, each segment's pattern (or chart / diagram class),
// its size_pct and nested envelopes (go-slide-creator-dzv7d).
func rhythmCompose(c *ComposeInput) *rhythm.Compose {
	if c == nil {
		return nil
	}
	out := &rhythm.Compose{Direction: c.Direction, Regions: make([]rhythm.ComposeRegion, len(c.Segments))}
	for i, seg := range c.Segments {
		region := rhythm.ComposeRegion{SizePct: seg.SizePct}
		switch {
		case seg.Compose != nil:
			region.Nested = rhythmCompose(seg.Compose)
		case seg.ShapeGrid != nil:
			region.Visual = "grid"
		case seg.Table != nil:
			region.Visual = "table"
		case seg.Text != nil:
			region.Visual = "text"
		case seg.Image != nil:
			region.Visual = "image"
		case seg.HasDiagram():
			region.Visual = "diagram"
			if isChartishDiagramType(seg.Diagram.Type) {
				region.Visual = "chart"
			}
		default:
			region.Visual = seg.Pattern.Name
		}
		out.Regions[i] = region
	}
	return out
}

// composeValueText is the pattern-value text of every region in c.
func composeValueText(c *ComposeInput) []string {
	if c == nil {
		return nil
	}
	var text []string
	for _, seg := range c.Segments {
		if seg.Compose != nil {
			text = append(text, composeValueText(seg.Compose)...)
			continue
		}
		if seg.Text != nil {
			text = append(text, seg.Text.Body)
			text = append(text, seg.Text.Bullets...)
		}
		text = append(text, patternValueStrings(seg.Pattern.Values).text...)
	}
	return text
}

// contentBodyText is the non-title text and bullets of a slide's content.
func contentBodyText(content []ContentInput) []string {
	var text []string
	for _, c := range content {
		if isTitlePlaceholderID(c.PlaceholderID) {
			continue
		}
		if c.TextValue != nil {
			text = append(text, *c.TextValue)
		}
		if c.BulletsValue != nil {
			text = append(text, *c.BulletsValue...)
		}
	}
	return text
}

// projectGridAccents counts the grid's cells and records its accent fills.
func projectGridAccents(rs *rhythm.Slide, sg *ShapeGridInput) {
	for _, row := range sg.Rows {
		// cellCount counts every slot (matching len(row.Cells)), including
		// nil/empty cells; accent hints only come from filled shape cells.
		rs.CellCount += len(row.Cells)
		for _, cell := range row.Cells {
			if cell == nil || cell.Shape == nil {
				continue
			}
			fill := extractAccentFromFill(cell.Shape.Fill)
			if fill == "" {
				continue
			}
			rs.CellAccents = append(rs.CellAccents, fill)
			if isSolidFill(cell.Shape.Fill) {
				rs.SolidAccentCells++
			}
		}
	}
}

// rhythmRole names a slide's structural role from its slide_type / layout_id
// hint and pattern; the analyzer has no template, so canonical layout names
// are matched by ID.
func rhythmRole(s SlideInput) string {
	hint := strings.ToLower(s.SlideType)
	layout := strings.ToLower(s.LayoutID)
	switch {
	case hint == "section" || layout == "section" || strings.Contains(layout, "section"):
		return "section"
	case layout == "closing" || strings.Contains(layout, "closing"):
		return "closing"
	case hint == "title" || layout == "title":
		return "title"
	case s.Pattern != nil && strings.HasPrefix(s.Pattern.Name, "agenda"), layout == "agenda":
		return "agenda"
	}
	return ""
}

// patternValueSignals are the strings a pattern's values carry, and whether
// a so-what / source rides in them (chart-insights-split's so_what,
// stat-hero's source, exec-summary's bottom_line …).
type patternValueSignals struct {
	text             []string
	takeaway, source bool
}

func patternValueStrings(raw json.RawMessage) patternValueSignals {
	var out patternValueSignals
	if len(raw) == 0 {
		return out
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return out
	}
	var walk func(key string, v any)
	walk = func(key string, v any) {
		switch t := v.(type) {
		case string:
			if strings.TrimSpace(t) == "" {
				return
			}
			switch key {
			case "takeaway", "so_what", "callout", "bottom_line", "insight":
				out.takeaway = true
			case "source":
				out.source = true
			}
			out.text = append(out.text, t)
		case []any:
			for _, e := range t {
				walk(key, e)
			}
		case map[string]any:
			for k, e := range t {
				walk(k, e)
			}
		}
	}
	walk("", v)
	return out
}

// isSolidFill reports an opaque fill: the string form, or an object without
// alpha (or alpha ≥ 80).
func isSolidFill(fill json.RawMessage) bool {
	var s string
	if json.Unmarshal(fill, &s) == nil {
		return true
	}
	var obj struct {
		Alpha *float64 `json:"alpha"`
	}
	if json.Unmarshal(fill, &obj) != nil {
		return false
	}
	return obj.Alpha == nil || *obj.Alpha >= 80
}

// buildDensityGrid converts a shape_grid DTO into a resolution-ready
// shapegrid.Grid for textcapacity density measurement, using default slide
// dimensions. Returns nil when the grid has no rows or its columns cannot be
// resolved, signaling the analyzer to skip the slide for density accounting.
func buildDensityGrid(sg *ShapeGridInput) *shapegrid.Grid {
	if sg == nil || len(sg.Rows) == 0 {
		return nil
	}

	colWidths, err := resolveColumnsDTO(sg.Columns, sg.Rows)
	if err != nil {
		return nil
	}

	colGap := sg.ColGap
	if colGap == 0 {
		colGap = sg.Gap
	}
	rowGap := sg.RowGap
	if rowGap == 0 {
		rowGap = sg.Gap
	}

	rows := convertGridRows(sg.Rows)

	// Use default slide dimensions for bounds resolution.
	bounds := pptx.RectEmu{
		X:  457200,  // 0.5in default
		Y:  1600200, // ~1.26in default
		CX: shapegrid.DefaultSlideWidthEMU - 2*457200,
		CY: shapegrid.DefaultSlideHeightEMU - 1600200 - 457200,
	}
	if sg.Bounds != nil {
		bounds = shapegrid.BoundsFromPercentages(
			sg.Bounds.X, sg.Bounds.Y,
			sg.Bounds.Width, sg.Bounds.Height,
			shapegrid.DefaultSlideWidthEMU, shapegrid.DefaultSlideHeightEMU,
		)
	}

	vAlign, _ := shapegrid.ParseVerticalAlign(sg.VerticalAlign)
	return &shapegrid.Grid{
		Bounds:   bounds,
		Columns:  colWidths,
		Rows:     rows,
		ColGap:   colGap,
		RowGap:   rowGap,
		VAlign:   vAlign,
		GrowFill: sg.GrowFill,
	}
}

// extractAccentFromFill checks if a fill json.RawMessage references an accent color.
// Fill can be a JSON string ("accent1") or object ({"color":"accent1","alpha":80}).
func extractAccentFromFill(fill json.RawMessage) string {
	if len(fill) == 0 {
		return ""
	}

	// Try string form first.
	var s string
	if err := json.Unmarshal(fill, &s); err == nil {
		if isAccentColor(s) {
			return s
		}
		return ""
	}

	// Try object form.
	var obj struct {
		Color string `json:"color"`
	}
	if err := json.Unmarshal(fill, &obj); err == nil && isAccentColor(obj.Color) {
		return obj.Color
	}
	return ""
}

// isAccentColor returns true if the color name is a scheme accent.
func isAccentColor(c string) bool {
	switch c {
	case "accent1", "accent2", "accent3", "accent4", "accent5", "accent6":
		return true
	}
	return false
}
