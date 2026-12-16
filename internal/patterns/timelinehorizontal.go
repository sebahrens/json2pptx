package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/svggen"
)

// ---------------------------------------------------------------------------
// timeline-horizontal pattern — linear timeline with N stops (3–10; 8–10 are
// label-and-date dots with tight side margins)
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&timelineHorizontal{})
}

type timelineHorizontal struct{}

func (th *timelineHorizontal) Name() string        { return "timeline-horizontal" }
func (th *timelineHorizontal) Description() string { return "Linear horizontal timeline with stops" }
func (th *timelineHorizontal) UseWhen() string {
	return "Linear sequence of 3-10 date-based or ordered milestones; prefer roadmap-phased when multiple parallel workstreams exist, process-flow when steps are actions not events"
}
func (th *timelineHorizontal) NotWhen() string {
	return "Multiple parallel workstreams across time (use roadmap-phased), steps are actions/decisions not milestones (use process-flow), or events belong to different actors (use swimlane)"
}
func (th *timelineHorizontal) Version() int      { return 1 }
func (th *timelineHorizontal) CellsHint() string { return "3-10" }
func (th *timelineHorizontal) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:           "structural",
		NarrativeRole:      []string{"frame", "evidence"},
		PairsWith:          []string{"kpi-3up", "roadmap-phased", "card-grid"},
		DensityClass:       "medium",
		AccentWeight:       "normal",
		SparseThresholdPct: 15,
	}
}

func (th *timelineHorizontal) ExemplarValues() any {
	v := TimelineHorizontalValues{
		{Label: "Discovery", Date: "Q1 2025", Body: "Baseline costs and interview 40 stakeholders"},
		{Label: "Pilot", Date: "Q2 2025", Body: "Run the new model in two regions"},
		{Label: "Scale-up", Date: "Q3 2025", Body: "Roll out to all twelve markets"},
	}
	return &v
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// TimelineStop is a single stop on the timeline: a label, optional date, optional body.
type TimelineStop struct {
	Label   string `json:"label"`
	Date    string `json:"date,omitempty"`
	EndDate string `json:"end_date,omitempty"` // Only used in gantt style: the bar ends at the end of this period
	// Phase groups gantt rows: consecutive stops with one phase sit under a phase
	// row carrying its name and a summary bar over their dates. Gantt only.
	Phase string `json:"phase,omitempty"`
	Body  string `json:"body,omitempty"`
}

// TimelineHorizontalValues is the values type: 3–10 timeline stops.
type TimelineHorizontalValues = []TimelineStop

// TimelineHorizontalOverrides contains pattern-level overrides for timeline-horizontal.
type TimelineHorizontalOverrides struct {
	Accent         string  `json:"accent,omitempty"`
	SemanticAccent string  `json:"semantic_accent,omitempty"`
	LabelSize      float64 `json:"label_size,omitempty"`
	DateSize       float64 `json:"date_size,omitempty"`
	BodySize       float64 `json:"body_size,omitempty"`
	Style          string  `json:"style,omitempty"` // "dots" (default), "chevron", or "gantt"
	// Spacing places dots-style stops: "" lets uneven, readable dates decide,
	// "time" always places by date, "even" keeps equal columns.
	Spacing string `json:"spacing,omitempty"`
}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (th *timelineHorizontal) NewValues() any       { return &TimelineHorizontalValues{} }
func (th *timelineHorizontal) NewOverrides() any    { return &TimelineHorizontalOverrides{} }
func (th *timelineHorizontal) NewCellOverride() any { return &CellOverride{} }

// Measured against the written size (no run stored below its role floor) on
// every shipped template at default text sizes, every shape keeping the
// uniform 0.5 cm text margin (go-slide-creator-n1muf). Label wrapping consumes
// room in the same text shape as the body.
type timelineBudgetBand struct {
	maxLabel, body int
}

var timelineBodyBudgetBands = map[string]map[int][]timelineBudgetBand{
	"dots": {
		3: {{35, 200}, {60, 161}},
		4: {{20, 150}, {40, 118}, {60, 77}},
		5: {{15, 101}, {30, 81}, {45, 60}, {60, 40}},
		6: {{15, 75}, {20, 61}, {30, 45}, {60, 40}},
		7: {{10, 52}, {20, 42}, {40, 40}, {50, 15}, {60, 0}},
		// Eight to ten stops are label-and-date dots: a stop column is under
		// 90pt wide, so none holds a readable body.
		8:  {{60, 0}},
		9:  {{60, 0}},
		10: {{60, 0}},
	},
}

// timelineMaxStopCount is the most stops the dots style draws; the chevron and
// gantt styles stop at timelineWideStopCount.
const (
	timelineMaxStopCount  = 10
	timelineWideStopCount = 7
	// timelineGanttStopCount is the most rows a gantt draws: one row per task or
	// milestone, measured against the content area (go-slide-creator-v2vu8).
	timelineGanttStopCount = 14
	timelinePhaseMax       = 40
	// Past timelineWideStopCount stops a stop is a label and a date.
	timelineWideLabelMax = 40
	timelineWideDateMax  = 20
	// timelineTightInsetLRPt is the side text margin of the stop and date cells
	// past timelineWideStopCount stops: the 14pt default would leave a 10-stop
	// column 52pt of text (go-slide-creator-ijhzk).
	timelineTightInsetLRPt = 3.0
)

// timelineStopLimit is the most stops a style draws.
func timelineStopLimit(style string) int {
	if style == "gantt" {
		return timelineGanttStopCount
	}
	if style == "" || style == "dots" {
		return timelineMaxStopCount
	}
	return timelineWideStopCount
}

// timelineInsetLR is the side margin of a dots-style stop or date cell.
func timelineInsetLR(stops int) float64 {
	if stops > timelineWideStopCount {
		return timelineTightInsetLRPt
	}
	return defaultShapeInsetLRPt
}

// Gantt bars hold a shorter label, and the start / end dates share one row.
const (
	timelineGanttLabelBudget     = 36
	timelineGanttDateRangeBudget = 32
)

func timelineBodyBudget(style string, stops, labelChars int) int {
	bands := timelineBodyBudgetBands[style][stops]
	for _, band := range bands {
		if labelChars <= band.maxLabel {
			return band.body
		}
	}
	if len(bands) > 0 {
		return bands[len(bands)-1].body
	}
	return 200
}

func (th *timelineHorizontal) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[TimelineHorizontalValues](values)
	if v == nil {
		return nil
	}
	style := "dots"
	var ovr *TimelineHorizontalOverrides
	if o := asPtr[TimelineHorizontalOverrides](overrides); o != nil {
		ovr = o
		if o.Style != "" {
			style = o.Style
		}
	}
	dateSize := timelineChevronDateSize(ovr)
	contentW, _ := contentAreaPt(ctx)
	dateTextW := math.Max(equalColumnWidthPt(contentW, len(*v), 0)-2*defaultShapeInsetLRPt, 1)
	var warnings []string
	for i, stop := range *v {
		if style == "gantt" {
			if strings.TrimSpace(stop.Body) != "" {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].body is not rendered in gantt style — move the detail into the label, choose dots or chevron style, or remove the body", ErrCodeContentDropped, i))
			}
			if n := runeLen(stop.Label); n > timelineGanttLabelBudget {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].label is %d characters; a gantt bar holds about %d readable label characters — shorten the label", ErrCodeBodyTooLong, i, n, timelineGanttLabelBudget))
			}
			if n := runeLen(stop.Date) + runeLen(stop.EndDate); stop.EndDate != "" && n > timelineGanttDateRangeBudget {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].date/end_date use %d characters; a gantt date range holds about %d readable characters — shorten the dates", ErrCodeBodyTooLong, i, n, timelineGanttDateRangeBudget))
			}
		} else if style == "chevron" {
			lines, capacity := timelineChevronBodyCapacity(ctx, *v, i, ovr)
			if lines > capacity {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].body needs %d lines but this %d-stop chevron holds %d below its label — shorten the body or label, use fewer stops, or choose dots style", ErrCodeBodyTooLong, i, lines, len(*v), capacity))
			}
		} else {
			budget := timelineBodyBudget(style, len(*v), runeLen(stop.Label))
			if n := runeLen(stop.Body); n > 0 && budget == 0 {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].body is %d characters; %d-stop %s style with a %d-character label holds no readable body — shorten the label, drop the body, or use fewer stops", ErrCodeBodyTooLong, i, n, len(*v), style, runeLen(stop.Label)))
			} else if n > budget {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].body is %d characters; %d-stop %s style with a %d-character label holds about %d readable body characters — shorten the body or label, or use fewer stops", ErrCodeBodyTooLong, i, n, len(*v), style, runeLen(stop.Label), budget))
			}
		}
		if style == "chevron" {
			if lines := measuredLines(stop.Date, ctx.Theme.BodyFont, false, dateSize, dateTextW); lines > 1 {
				warnings = append(warnings, fmt.Sprintf("%s: timeline-horizontal values[%d].date needs %d lines at %gpt but this %d-stop chevron date row holds 1 — shorten the date or use fewer stops", ErrCodeBodyTooLong, i, lines, dateSize, len(*v)))
			}
		}
	}
	// A gantt bar is placed by its dates; one that cannot be read is not
	// drawn to scale, and says so (go-slide-creator-o34er).
	budgetWarned := len(warnings) > 0
	warnings = append(warnings, timelineGanttDateWarnings(style, *v)...)
	if style == "dots" {
		warnings = append(warnings, timelineScaledWarnings(ctx, *v, ovr)...)
	}
	// The budgets assume a typical content area; with the template's own area
	// the rows are also measured against it (go-slide-creator-n1muf).
	if budgetWarned {
		return warnings
	}
	if w := th.measuredWarning(ctx, v, ovr, style); w != "" {
		warnings = append(warnings, w)
	}
	return warnings
}

// measuredWarning reports a timeline whose text needs more height than the
// template's content area holds even with every row at its written fit and
// the type at the readable minimum. Without LayoutBounds it reports nothing.
func (th *timelineHorizontal) measuredWarning(ctx ExpandContext, v *TimelineHorizontalValues, ovr *TimelineHorizontalOverrides, style string) string {
	if ctx.LayoutBounds.Width <= 0 || ctx.LayoutBounds.Height <= 0 {
		return ""
	}
	if ovr == nil {
		ovr = &TimelineHorizontalOverrides{}
	}
	switch style {
	case "gantt":
		if _, fit := th.ganttFit(ctx, *v, ovr, nil); !fit.fits {
			return fmt.Sprintf("%s: timeline-horizontal gantt rows need %.0fpt for their wrapped labels but the content area holds about %.0fpt — shorten the labels to one line or use fewer stops", ErrCodeBodyTooLong, fit.totalPt, fit.availPt)
		}
	case "chevron":
		grid, err := th.expandChevron(ctx, v, ovr, nil)
		if err != nil || len(grid.Rows) == 0 {
			return ""
		}
		if fit := timelineChevronRowFit(ctx, grid.Rows[0].Cells, timelineChevronDateRowPt(timelineChevronDateSize(ovr))); fit.needPt > fit.availPt+1 {
			return fmt.Sprintf("%s: timeline-horizontal chevrons need %.0fpt for their labels and bodies but the content area holds about %.0fpt — shorten the longest labels or bodies, use fewer stops, or choose dots style", ErrCodeBodyTooLong, fit.needPt, fit.availPt)
		}
	default:
		if fit := measureTimelineDots(ctx, *v, ovr, nil, "accent1"); !fit.fits() {
			return fmt.Sprintf("%s: timeline-horizontal stops need %.0fpt below the axis at the readable minimum but the content area leaves about %.0fpt — shorten the longest labels or bodies, or use fewer stops", ErrCodeBodyTooLong, fit.stopNeedPt, fit.stopAvailPt)
		}
	}
	return ""
}

func timelineChevronDateSize(ovr *TimelineHorizontalOverrides) float64 {
	if ovr == nil {
		return shapegrid.MinTextSizePt
	}
	return shapegrid.EffectiveTextSizePt(ResolveSize(ovr.DateSize, sizeDenseCaptionPt))
}

// timelineChevronBodyCapacity measures the actual line budget beneath one
// stop's label. The homePlate preset's pointed right quarter is not usable
// text width; measuring the full rectangular cell undercounts wrapping.
func timelineChevronBodyCapacity(ctx ExpandContext, stops TimelineHorizontalValues, i int, ovr *TimelineHorizontalOverrides) (lines, capacity int) {
	stop := stops[i]
	if stop.Body == "" {
		return 0, 0
	}
	labelSize, bodySize := timelineChevronTextSizes(ovr)
	contentW, contentH := contentAreaPt(ctx)
	textW := math.Max(equalColumnWidthPt(contentW, len(stops), 0)*0.75-2*defaultShapeInsetLRPt, 1)
	font := ctx.Theme.BodyFont
	labelLines := measuredLines(stop.Label, font, true, labelSize, textW)
	lines = measuredLines(stop.Body, font, false, bodySize, textW)
	rowH := math.Round(contentH * timelineChevronMaxHeightFrac)
	availableH := rowH - 2*defaultShapeInsetTBPt - 4 - float64(labelLines)*labelSize*contentLineHeight
	if availableH <= 0 {
		return lines, 0
	}
	capacity = int(math.Floor(availableH / (bodySize * contentLineHeight)))
	return lines, capacity
}

// timelineChevronTextSizes matches the sizes the shape-grid renderer emits.
// A small label cannot pull its body below the renderer's readable 12pt floor;
// an explicit body_size wins over the derived default.
func timelineChevronTextSizes(ovr *TimelineHorizontalOverrides) (labelSize, bodySize float64) {
	labelSize = scaleBodyPt
	if ovr != nil {
		labelSize = ResolveSize(ovr.LabelSize, labelSize)
		bodySize = ResolveSize(ovr.BodySize, labelSize-2)
	} else {
		bodySize = labelSize - 2
	}
	return shapegrid.EffectiveTextSizePt(labelSize), shapegrid.EffectiveTextSizePt(bodySize)
}

func (th *timelineHorizontal) Schema() *Schema {
	stopSchema := ObjectSchema(
		map[string]*Schema{
			"label":    StringSchema(60).WithDescription("Stop label (e.g. \"Q1 2025\", \"Launch\"); about 36 readable characters in gantt style"),
			"date":     StringSchema(30).WithDescription("Optional date or time annotation. Chevron dates have a one-line row at the effective font size (12pt minimum); BODY_TOO_LONG reports wrapping for the chosen template width. Dots and gantt retain the 30-character schema limit."),
			"phase":    StringSchema(timelinePhaseMax).WithDescription("Gantt only: groups consecutive rows under a phase row with a summary bar over their dates"),
			"end_date": StringSchema(30).WithDescription("End date for gantt style: the bar runs from the start of date to the end of end_date on a shared time axis (a stop without end_date is a diamond marker at its date). Write both as 2026-03-15, 2026-03, Mar 2026, Q1 2026, H1 2026 or 2026 — every stop with a year, or every stop without; a value that is not a date gets no bar and reports TIMELINE_DATE_UNPARSEABLE. date and end_date together hold about 32 readable characters"),
			"body":     StringSchema(200).WithDescription("Optional body for dots and chevron stops; gantt does not render body and emits CONTENT_DROPPED if set. Dots readable chars for short/long labels by stop count: 3: 200/161, 4: 150/77, 5: 101/40, 6: 75/40, 7: 52/0 (a 7-stop label over 50 characters leaves no body); 8-10 stops hold no body. Chevron body capacity is measured from its actual width, height, label wrapping, and font sizes; BODY_TOO_LONG reports the line limit for the chosen layout. Shorten descriptions or use fewer stops when warned."),
		},
		[]string{"label"},
	).WithAdditionalProperties(false)

	return ObjectSchema(
		map[string]*Schema{
			"values": ArraySchema(stopSchema, 3, timelineMaxStopCount).WithDescription("3–10 timeline stops (8–10 only in dots style, label and date only)"),
			"overrides": ObjectSchema(
				map[string]*Schema{
					"accent":          accentSchema(),
					"semantic_accent": semanticAccentSchema(),
					"label_size":      NumberSchema(6, 120).WithDescription("Font size for stop labels in points"),
					"date_size":       NumberSchema(6, 120).WithDescription("Font size for dates in points; chevron style uses the shape-grid 12pt rendering floor for row height and wrap warnings"),
					"body_size":       NumberSchema(6, 120).WithDescription("Font size for body text in points; chevron style honors this override and applies the shape-grid 12pt readable floor"),
					"spacing":         EnumSchema("even", "time").WithDescription("Dots style spacing: unset places stops by date when every date is readable (a year, quarter, half, month or day) and the gaps are uneven, else evenly; time always places by date; even keeps equal columns"),
					"style":           EnumSchema("dots", "chevron", "gantt").WithDescription("Visual style: dots (default: horizontal axis with accent dots, dates above, label/body below), chevron (connected arrow shapes with gradient), gantt (one row per stop on a labelled time axis: bars positioned and sized by date / end_date, diamond markers for stops without end_date)").WithDefault("dots"),
				},
				nil,
			).WithAdditionalProperties(false),
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Linear horizontal timeline with stops")
}

func (th *timelineHorizontal) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(th, overrides, th.validate(values, overrides, cellOverrides))
}

func (th *timelineHorizontal) validate(values, overrides any, cellOverrides map[int]any) error {
	stops := asPtr[TimelineHorizontalValues](values)
	if stops == nil {
		return fmt.Errorf("timeline-horizontal: values must be []TimelineStop, got %T", values)
	}

	const name = "timeline-horizontal"
	var errs []error

	// Enforce 3–10 range with sibling-pattern hints
	if len(*stops) < 3 {
		errs = append(errs, newValidationError(name, "values", ErrCodeMinItems,
			fmt.Sprintf("timeline-horizontal: values must contain at least 3 stops, got %d (hint: use pattern icon-row for fewer items with icons)", len(*stops)),
			AddItemsFix("values", 3)))
	}
	// Determine style for context-sensitive validation
	style := "dots"
	if overrides != nil {
		if ovr, ok := overrides.(*TimelineHorizontalOverrides); ok && ovr.Style != "" {
			style = ovr.Style
		}
	}
	// Eight to ten stops are dots: chevron and gantt columns or rows hold seven.
	if limit := timelineStopLimit(style); len(*stops) > limit {
		errs = append(errs, newValidationError(name, "values", ErrCodeMaxItems,
			fmt.Sprintf("timeline-horizontal: %s style must contain at most %d stops, got %d (hint: consider splitting across two slides)", style, limit, len(*stops)),
			ReduceItemsFix("values", limit)))
	}

	// Per-stop validation
	for i, stop := range *stops {
		labelPath := fmt.Sprintf("values[%d].label", i)
		labelMax, dateMax, bodyMax := 60, 30, 200
		if len(*stops) > timelineWideStopCount && style != "gantt" {
			// Past seven stops a column is under 90pt wide: a label and a
			// date, no body (go-slide-creator-ijhzk).
			labelMax, dateMax, bodyMax = timelineWideLabelMax, timelineWideDateMax, 0
		}
		checkText(&errs, name, labelPath, stop.Label, labelMax, textRequired)
		checkText(&errs, name, fmt.Sprintf("values[%d].date", i), stop.Date, dateMax, textOptional)
		checkText(&errs, name, fmt.Sprintf("values[%d].end_date", i), stop.EndDate, 30, textOptional)
		if stop.EndDate != "" && style != "gantt" {
			errs = append(errs, newValidationError(name, fmt.Sprintf("values[%d].end_date", i), ErrCodeUnknownEnum,
				"end_date is only valid with style \"gantt\"",
				RemoveFieldFix(fmt.Sprintf("values[%d].end_date", i))))
		}
		checkText(&errs, name, fmt.Sprintf("values[%d].body", i), stop.Body, bodyMax, textOptional)
		checkText(&errs, name, fmt.Sprintf("values[%d].phase", i), stop.Phase, timelinePhaseMax, textOptional)
		if stop.Phase != "" && style != "gantt" {
			errs = append(errs, newValidationError(name, fmt.Sprintf("values[%d].phase", i), ErrCodeUnknownEnum,
				"phase is only valid with style \"gantt\"",
				RemoveFieldFix(fmt.Sprintf("values[%d].phase", i))))
		}
	}

	// Validate cell_overrides keys (D15 whitelist)
	if coErr := validateCellOverrideKeys(name, cellOverrides, len(*stops), ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

func (th *timelineHorizontal) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	stops, err := expandValuesAsNamed[TimelineHorizontalValues]("timeline-horizontal", "TimelineHorizontalValues", values)
	if err != nil {
		return nil, err
	}
	ovr, err := expandOverridesAs[TimelineHorizontalOverrides]("timeline-horizontal", overrides)
	if err != nil {
		return nil, err
	}

	style := ovr.Style
	if style == "" {
		style = "dots"
	}

	switch style {
	case "chevron":
		return th.expandChevron(ctx, stops, ovr, cellOverrides)
	case "gantt":
		return th.expandGantt(ctx, stops, ovr, cellOverrides)
	default:
		// Stops whose dates are readable and uneven are placed by date.
		if _, scaled := timelineDrawsToScale(*stops, ovr); scaled {
			if grid, err := th.expandScaled(ctx, *stops, ovr, cellOverrides); err == nil {
				return grid, nil
			}
		}
		return th.expandDots(ctx, stops, ovr, cellOverrides)
	}
}

func (th *timelineHorizontal) expandDots(ctx ExpandContext, stops *TimelineHorizontalValues, ovr *TimelineHorizontalOverrides, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	accent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	fit := measureTimelineDots(ctx, *stops, ovr, cellOverrides, accent)
	n := len(*stops)

	fit, dotPt, liftGap := timelineSparseLift(ctx, fit, ovr)
	// A real timeline (go-slide-creator-7km8): an optional date row above a
	// horizontal axis of accent dots joined by connector lines, with the stop
	// label + body below each dot. Every row is content-sized and the block
	// is centred vertically, instead of full-height filled pillars.
	dotCells := make([]*jsonschema.GridCellInput, n)
	for i := range dotCells {
		dotCells[i] = &jsonschema.GridCellInput{
			Fit: "contain",
			// The dot keeps its size when a max_height_pct / bounds cap
			// stretches the rows to fill the capped area: it grew with its
			// row, 16pt dots drawn 55pt across (go-slide-creator-r684y).
			MaxHeight: dotPt,
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "ellipse",
				Fill:     json.RawMessage(fmt.Sprintf(`"%s"`, accent)),
				Line:     noFill,
			},
		}
	}

	var rows []jsonschema.GridRowInput
	if fit.dateRowPt > 0 {
		rows = append(rows, jsonschema.GridRowInput{Cells: fit.dateCells, MinHeight: fit.dateRowPt, MaxHeight: fit.dateRowPt})
	}
	rows = append(rows, jsonschema.GridRowInput{
		Cells:     dotCells,
		MinHeight: dotPt,
		MaxHeight: dotPt,
		Connector: &jsonschema.ConnectorSpecInput{Style: "line", Color: accent, Width: timelineRulePt},
	})
	stopRow := jsonschema.GridRowInput{Cells: fit.stopCells, MaxHeight: fit.stopRowPt}
	if fit.stopNeedPt > fit.modelStopPt || fit.trim != timelineTrimNone {
		// The row is held at its written fit (go-slide-creator-n1muf). A
		// trimmed row that does not fit is scaled with the others rather than
		// given what they leave, which on a short area was nothing: the
		// labels were written into a zero-height box (go-slide-creator-wj8uz).
		stopRow.MinHeight = math.Min(fit.stopNeedPt, fit.stopRowPt)
	}
	rows = append(rows, stopRow)

	// A timeline that does not fit even trimmed is scaled as a whole, its row
	// gaps with its rows. Kept whole, the gaps took an area as short as they
	// are and the rows were laid out in nothing — no text written, so nothing
	// reported (go-slide-creator-wj8uz).
	rowGap := math.Max(ctx.Gap(timelineDotsRowGapPt), liftGap)
	if !fit.fits() {
		_, contentH := contentAreaPt(ctx)
		gaps := rowGap * float64(len(rows)-1)
		if total := fit.dateRowPt + timelineDotSizePt + fit.stopNeedPt + gaps; total > contentH {
			rowGap = math.Max(rowGap*math.Max(contentH, 0)/total, timelineDotsMinRowGapPt)
		}
	}

	return &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(fmt.Sprintf(`%d`, n)),
		ColGap:        timelineDotsColGap(ctx, *stops),
		RowGap:        rowGap,
		Rows:          rows,
		VerticalAlign: GridVerticalAlignDefault,
	}, nil
}

// timelineDotsFit is the measured layout of a dots-style timeline.
type timelineDotsFit struct {
	labelSize   float64
	trim        timelineTrim
	dateCells   []*jsonschema.GridCellInput
	stopCells   []*jsonschema.GridCellInput
	dateRowPt   float64 // 0 when no stop has a date
	modelStopPt float64 // the theme-font estimate, capped at timelineStopMaxHeightFrac
	stopNeedPt  float64 // written fit of the tallest stop cell
	stopAvailPt float64 // height left below the axis
	stopRowPt   float64 // the stop row height handed to the grid
}

// fits reports whether the stops, written at their fit, fit below the date
// row and the axis.
func (f timelineDotsFit) fits() bool { return f.stopNeedPt <= f.stopAvailPt }

// timelineTrim is how much of the top and bottom text inset of the unfilled
// date and stop cells a stage of measureTimelineDots gives up.
type timelineTrim int

const (
	// timelineTrimNone keeps the inset all round, and 4pt more.
	timelineTrimNone timelineTrim = iota
	// timelineTrimOuter drops the inset above the date and below the stop
	// text: the rows hug their text and the space around the axis stays.
	timelineTrimOuter
	// timelineTrimAll drops every top and bottom inset: the date and the
	// label sit a row gap from their dot.
	timelineTrimAll
)

// measureTimelineDots builds the date and stop cells and sizes their rows.
// The stop row was pinned to the theme-font estimate, capped at 40% of the
// content height, and on the short template areas the documented budgets were
// written shrunk to 9–11.8pt. The row now grows to the written fit of its
// tallest cell at the real column width; when that leaves no room the default
// 14pt label steps to 12pt, and a stop that still does not fit is left to
// the measured BODY_TOO_LONG in PostExpandWarnings (go-slide-creator-n1muf).
//
// A short area (a regions cell, a compose segment) then gets the trimmed
// stages: the date row — 47pt of inset and padding around a 12pt date —
// shrinks to its line, and the stop row to its text. The stages run from
// roomiest to tightest and the first that fits wins, so more height never
// turns a fitting timeline into one that does not; the whole content area
// fits the first stage, so a full-slide timeline is unchanged
// (go-slide-creator-wj8uz).
func measureTimelineDots(ctx ExpandContext, stops TimelineHorizontalValues, ovr *TimelineHorizontalOverrides, cellOverrides map[int]any, accent string) timelineDotsFit {
	if ovr == nil {
		ovr = &TimelineHorizontalOverrides{}
	}
	label := ResolveSize(ovr.LabelSize, scaleSubheadPt)
	type stage struct {
		label float64
		trim  timelineTrim
	}
	stages := []stage{{label: label}}
	if ovr.LabelSize == 0 {
		label = shapegrid.MinTextSizePt
		stages = append(stages, stage{label: label})
	}
	stages = append(stages, stage{label, timelineTrimOuter}, stage{label, timelineTrimAll})
	// A sparse timeline — a few stops with one-line descriptions — promotes
	// its date and body to the label's size: three stops at 12pt under their
	// dots left most of the slide to the axis (go-slide-creator-yhzxt). The
	// promotion is taken only when the promoted block needs no more than
	// timelineSparseMaxFrac of the area, so a timeline that carries real copy,
	// or sits in a short cell, keeps the sizes its budgets are measured at.
	if ovr.LabelSize == 0 && ovr.BodySize == 0 && ovr.DateSize == 0 {
		// The lead size is tried first: four short stops at 14pt are still a
		// thin axis over an empty slide (go-slide-creator-yuw4b).
		// The sparse step between them (24pt label over 20pt bodies) is tried
		// after the display step: a few short stops take the room before the
		// slide is left half empty (go-slide-creator-m273o).
		for _, size := range []float64{scaleDisplayPt, sparseHeadPt, scaleLeadPt, scaleSubheadPt} {
			promoted := *ovr
			// The body stays a step under the label and the date when they
			// take the lead step: a bold 18pt label over an 18pt description
			// is a flat hierarchy (INPUT.TYPE_HIERARCHY_FLAT).
			promoted.BodySize, promoted.DateSize = size, size
			if size >= scaleLeadPt {
				promoted.BodySize = scaleSubheadPt
			}
			if size == sparseHeadPt {
				promoted.BodySize, promoted.DateSize = sparseBodyMidPt, sparseHeadPt
			}
			labelPt := size
			if size == scaleDisplayPt {
				// The display step is the date's alone (a sparse timeline's
				// date is its figure); the label keeps the lead step.
				labelPt, promoted.BodySize = scaleLeadPt, scaleSubheadPt
				if !timelineDatesHoldDisplay(ctx, stops) {
					continue
				}
				// Stops of a word or two take the display step too: four
				// one-word milestones are the whole slide, and a lead-step
				// label under a display date reads as a caption
				// (go-slide-creator-yuw4b).
				if timelineLabelsHoldDisplay(ctx, stops) {
					labelPt, promoted.BodySize = scaleDisplayPt, scaleLeadPt
				}
			}
			fit := measureTimelineDotsAt(ctx, stops, &promoted, cellOverrides, accent, labelPt, timelineTrimNone)
			_, contentH := contentAreaPt(ctx)
			block := fit.dateRowPt + timelineDotSizePt + math.Max(fit.stopNeedPt, fit.modelStopPt) + 2*ctx.Gap(timelineDotsRowGapPt)
			if fit.fits() && block <= contentH*timelineSparseMaxFrac && timelineStopsHoldLeadStep(ctx, stops) && (size != sparseHeadPt || timelineStopsHoldSparseStep(ctx, stops)) {
				fit.stopRowPt = math.Max(fit.modelStopPt, fit.stopNeedPt)
				return fit
			}
		}
	}
	var fit timelineDotsFit
	for _, st := range stages {
		if fit = measureTimelineDotsAt(ctx, stops, ovr, cellOverrides, accent, st.label, st.trim); fit.fits() {
			break
		}
	}
	fit.stopRowPt = fit.modelStopPt
	if fit.stopNeedPt > fit.modelStopPt {
		fit.stopRowPt = math.Max(fit.modelStopPt, math.Min(fit.stopNeedPt, fit.stopAvailPt))
	}
	return fit
}

// timelineDatesHoldDisplay reports whether every date of the stops is on one
// line at the display step and at least one stop carries one: the date is the
// figure of a sparse timeline, and a date that wraps is not.
func timelineDatesHoldDisplay(ctx ExpandContext, stops TimelineHorizontalValues) bool {
	contentW, _ := contentAreaPt(ctx)
	textW := equalColumnWidthPt(contentW, len(stops), timelineDotsColGap(ctx, stops)) - 2*timelineInsetLR(len(stops))
	font := ctx.Theme.BodyFont
	dated := false
	for _, stop := range stops {
		if stop.Date == "" {
			continue
		}
		dated = true
		if measuredLines(stop.Date, font, true, scaleDisplayPt, textW*0.9) > 1 {
			return false
		}
	}
	return dated && timelineStopsHoldLeadStep(ctx, stops)
}

// timelineLabelsHoldDisplay reports whether every stop is a short label (a
// description, if any, of a few words) that sits on one line at the display
// step in its column.
func timelineLabelsHoldDisplay(ctx ExpandContext, stops TimelineHorizontalValues) bool {
	contentW, _ := contentAreaPt(ctx)
	textW := equalColumnWidthPt(contentW, len(stops), timelineDotsColGap(ctx, stops)) - 2*timelineInsetLR(len(stops))
	font := ctx.Theme.BodyFont
	for _, stop := range stops {
		if stop.Body != "" || measuredLines(stop.Label, font, true, scaleDisplayPt, textW*0.9) > 1 {
			return false
		}
	}
	return true
}

// timelineStopsHoldLeadStep reports whether every date stays on one line and
// every label word stays whole in its stop column at the lead step — the size
// the placement policy may step a promoted timeline to. Narrow stop columns
// (many stops, a regions cell) keep the pattern's own sizes.
func timelineStopsHoldLeadStep(ctx ExpandContext, stops TimelineHorizontalValues) bool {
	contentW, _ := contentAreaPt(ctx)
	textW := equalColumnWidthPt(contentW, len(stops), timelineDotsColGap(ctx, stops)) - 2*timelineInsetLR(len(stops))
	font := ctx.Theme.BodyFont
	for _, stop := range stops {
		if stop.Date != "" && measuredLines(stop.Date, font, true, scaleLeadPt, textW*0.9) > 1 {
			return false
		}
		for _, word := range strings.Fields(stop.Label) {
			if measuredLines(word, font, true, scaleLeadPt, textW*0.9) > 1 {
				return false
			}
		}
		// A description short enough to be a label stays on one line: the
		// step refuses to wrap one (shapegrid.ComposeLabelMaxWords), and the
		// promoted timeline would then be left unstepped.
		if len(strings.Fields(stop.Body)) <= shapegrid.ComposeLabelMaxWords && measuredLines(stop.Body, font, false, scaleSubheadPt, textW) == 1 &&
			measuredLines(stop.Body, font, false, scaleLeadPt, textW*0.9) > 1 {
			return false
		}
	}
	return true
}

// timelineStopsHoldSparseStep reports whether the stops stay short at the
// sparse step: every body in at most timelineSparseBodyLines lines at 20pt and
// every label word whole at 24pt. A stop that wraps further keeps the lead
// step, where the written fit holds.
func timelineStopsHoldSparseStep(ctx ExpandContext, stops TimelineHorizontalValues) bool {
	contentW, _ := contentAreaPt(ctx)
	textW := equalColumnWidthPt(contentW, len(stops), timelineDotsColGap(ctx, stops)) - 2*timelineInsetLR(len(stops))
	font := ctx.Theme.BodyFont
	for _, stop := range stops {
		if measuredLines(stop.Body, font, false, sparseBodyMidPt, textW*0.9) > timelineSparseBodyLines {
			return false
		}
		for _, word := range strings.Fields(stop.Label) {
			if measuredLines(word, font, true, sparseHeadPt, textW*0.9) > 1 {
				return false
			}
		}
	}
	return true
}

// timelineSparseBodyLines is the longest body, in lines, a sparse-step stop
// carries.
const timelineSparseBodyLines = 5

// timelineDotsColGap is the gap between the stop columns of the dots style:
// timelineDotsColGapPt, or timelineDotsTightColGapPt when a word of a date or
// a label would not stay whole in its column at the wide gap. Four stops in a
// third of the slide spend 48pt on gaps while "November" is a point short of
// its column (go-slide-creator-k2tid). The words are measured at the sizes the
// pattern falls back to (a 12pt date and label), so the gap depends on the
// copy and the area alone and every stage of the measurement sees the same
// columns.
func timelineDotsColGap(ctx ExpandContext, stops TimelineHorizontalValues) float64 {
	gap, tight := ctx.Gap(timelineDotsColGapPt), ctx.Gap(timelineDotsTightColGapPt)
	if tight >= gap || len(stops) < 2 {
		return gap
	}
	dateSize, labelSize := scaleBodyPt, shapegrid.MinTextSizePt
	contentW, _ := contentAreaPt(ctx)
	textW := (equalColumnWidthPt(contentW, len(stops), gap) - 2*timelineInsetLR(len(stops))) / pptx.StandInWordFitSlack
	font := ctx.Theme.BodyFont
	for _, stop := range stops {
		for _, word := range strings.Fields(stop.Date) {
			if measuredLines(word, font, true, dateSize, textW) > 1 {
				return tight
			}
		}
		for _, word := range strings.Fields(stop.Label) {
			if measuredLines(word, font, true, labelSize, textW) > 1 {
				return tight
			}
		}
	}
	return gap
}

// measureTimelineDotsAt measures one stage of measureTimelineDots.
func measureTimelineDotsAt(ctx ExpandContext, stops TimelineHorizontalValues, ovr *TimelineHorizontalOverrides, cellOverrides map[int]any, accent string, labelSize float64, trim timelineTrim) timelineDotsFit {
	dateSize := ResolveSize(ovr.DateSize, scaleBodyPt)
	bodySize := ResolveSize(ovr.BodySize, scaleBodyPt)
	n := len(stops)
	font := ctx.Theme.BodyFont
	contentW, contentH := contentAreaPt(ctx)
	colW := equalColumnWidthPt(contentW, n, timelineDotsColGap(ctx, stops))
	textW := colW - 2*timelineInsetLR(n)
	pad := 2*defaultShapeInsetTBPt + 4

	fit := timelineDotsFit{labelSize: labelSize, trim: trim, dateCells: make([]*jsonschema.GridCellInput, n)}
	hasDates := false
	var dateH, dateNeed float64
	for i, stop := range stops {
		if stop.Date != "" {
			hasDates = true
		}
		text := buildTimelineDotsText([]timelineDotsPara{{stop.Date, dateSize, true, accent}}, "b", trim >= timelineTrimOuter, trim == timelineTrimAll, n)
		fit.dateCells[i] = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     noFill,
			Text:     text,
		}}
		dateH = math.Max(dateH, sizedTextHeightPt(font, textW, textParagraph{text: stop.Date, size: dateSize, bold: true}))
		if stop.Date != "" {
			dateNeed = math.Max(dateNeed, writtenFitHeightPt(ctx.themeFonts(), text, colW, 0))
		}
	}
	fit.stopAvailPt = contentH - timelineDotSizePt - ctx.Gap(timelineDotsRowGapPt)
	if hasDates {
		fit.dateRowPt = dateNeed
		if trim == timelineTrimNone {
			fit.dateRowPt = math.Max(math.Round(dateH+pad), dateNeed)
		}
		fit.stopAvailPt -= fit.dateRowPt + ctx.Gap(timelineDotsRowGapPt)
	}
	fit.stopAvailPt = math.Floor(fit.stopAvailPt)

	fit.stopCells = make([]*jsonschema.GridCellInput, n)
	var labelH float64
	for i, stop := range stops {
		paras := []timelineDotsPara{{stop.Label, labelSize, true, "dk1"}}
		if stop.Body != "" {
			paras = append(paras, timelineDotsPara{stop.Body, bodySize, false, "dk1"})
		}
		cell := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     noFill,
			Text:     buildTimelineDotsText(paras, "t", trim == timelineTrimAll, trim >= timelineTrimOuter, n),
		}}
		applyCellOverride(cell, cellOverrides, i, accent, "top", 4)
		fit.stopCells[i] = cell
		labelH = math.Max(labelH, sizedTextHeightPt(font, textW,
			textParagraph{text: stop.Label, size: labelSize, bold: true},
			textParagraph{text: stop.Body, size: bodySize}))
		fit.stopNeedPt = math.Max(fit.stopNeedPt, writtenFitHeightPt(ctx.themeFonts(), cell.Shape.Text, colW, 0))
	}
	if trim != timelineTrimNone {
		// A trimmed stop row is its written fit: no estimate, no padding.
		fit.modelStopPt = fit.stopNeedPt
	} else {
		stopH := math.Min(labelH+pad, contentH*timelineStopMaxHeightFrac)
		fit.modelStopPt = math.Round(math.Max(stopH, labelSize*contentLineHeight+pad))
	}
	return fit
}

const (
	// timelineRulePt is the thickness of a timeline / roadmap spine: a 3pt
	// rule, not a band (go-slide-creator-7z5we). phase-roadmap's timeline row
	// and the dots-style axis connectors both use it.
	timelineRulePt = 3.0
	// timelineDotSizePt is the axis-row height and therefore the dot diameter.
	timelineDotSizePt = 18.0
	// timelineDotsColGapPt separates stop columns in dots style.
	timelineDotsColGapPt = 16.0
	// timelineDotsTightColGapPt is the gap the columns fall back to when a
	// date or label word does not fit its column at timelineDotsColGapPt.
	timelineDotsTightColGapPt = 8.0
	// timelineDotsRowGapPt separates the date, axis and stop rows.
	timelineDotsRowGapPt = 6.0
	// timelineDotsMinRowGapPt is the least a scaled row gap gets: a grid's
	// row gap of 0 means the shape-grid default.
	timelineDotsMinRowGapPt = 0.1
	// timelineStopMaxHeightFrac caps the label/body zone under each dot.
	timelineStopMaxHeightFrac = 0.4
	// timelineSparseMaxFrac is the share of the content height a dots
	// timeline may need at its promoted sizes and still count as sparse.
	timelineSparseMaxFrac = 0.75
	// timelineChevronMaxHeightFrac caps the chevron row in chevron style.
	timelineChevronMaxHeightFrac = 0.25
)

// timelineDotsPara is one paragraph of dots-style stop text.
type timelineDotsPara struct {
	content string
	size    float64
	bold    bool
	color   string
}

// buildTimelineDotsText renders centred paragraphs anchored at vAlign,
// without the top and / or bottom text inset when asked.
func buildTimelineDotsText(paras []timelineDotsPara, vAlign string, noTopInset, noBottomInset bool, stops int) json.RawMessage {
	out := make([]textPara, 0, len(paras))
	for _, p := range paras {
		content := p.content
		if content == "" {
			content = " "
		}
		out = append(out, textPara{Content: content, Size: p.size, Bold: p.bold, Color: p.color, Align: "ctr", Figure: isSparseStepPt(p.size)})
	}
	obj := textBox{Paragraphs: out, Align: "ctr", VerticalAlign: vAlign}
	zero := 0.0
	if side := timelineInsetLR(stops); side != defaultShapeInsetLRPt {
		obj.InsetLeft, obj.InsetRight = &side, &side
	}
	if noTopInset {
		obj.InsetTop = &zero
	}
	if noBottomInset {
		obj.InsetBottom = &zero
	}
	return obj.json()
}

// expandChevron renders connected homePlate shapes with a gradient tint across the chain.
// Label inside chevron, date below in a second row.
func (th *timelineHorizontal) expandChevron(ctx ExpandContext, stops *TimelineHorizontalValues, ovr *TimelineHorizontalOverrides, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	accent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	labelSize, bodySize := timelineChevronTextSizes(ovr)
	dateSize := timelineChevronDateSize(ovr)

	n := len(*stops)

	// Chevron row: homePlate shapes on a gradient that runs from the darkest
	// link at the first stop to the lightest at the last.
	chain := timelineGradientChain(ctx, accent, n)
	chevronCells := make([]*jsonschema.GridCellInput, n)
	for i, stop := range *stops {
		// Label (and optionally body) inside the chevron, in the text colour
		// measured to read on this link's own tone.
		tone, ink := chain[i].tone, chain[i].ink
		textContent := buildChevronTextContent(stop, labelSize, bodySize, ink)

		shape := &jsonschema.ShapeSpecInput{
			Geometry: "homePlate",
			Fill:     tone.fillJSON(),
			Text:     textContent,
		}

		gc := &jsonschema.GridCellInput{
			Shape: shape,
		}

		applyCellOverride(gc, cellOverrides, i, accent, "top", 4)

		chevronCells[i] = gc
	}

	// Date row: text labels below each chevron
	dateCells := make([]*jsonschema.GridCellInput, n)
	for i, stop := range *stops {
		dateText := stop.Date
		if dateText == "" {
			dateText = " "
		}
		textContent := textOf("ctr", "top", textPara{Content: dateText, Size: dateSize, Align: "ctr"})

		shape := &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     noFill,
			Text:     textContent,
		}
		dateCells[i] = &jsonschema.GridCellInput{Shape: shape}
	}

	// Content-sized rows (go-slide-creator-7km8): the chevron row is capped
	// at timelineChevronMaxHeightFrac of the content height and the date row
	// hugs its text; the grid centres the block vertically. A chevron whose
	// text needs more than the cap grows to its written fit, up to the height
	// the date row leaves (go-slide-creator-n1muf).
	dateRowH := timelineChevronDateRowPt(dateSize)
	fit := timelineChevronRowFit(ctx, chevronCells, dateRowH)
	chevronRow := jsonschema.GridRowInput{Cells: chevronCells, MaxHeight: fit.rowPt}
	if fit.needPt > fit.capPt {
		chevronRow.MinHeight = fit.rowPt
	}
	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(fmt.Sprintf(`%d`, n)),
		Gap:     0,
		Rows: []jsonschema.GridRowInput{
			chevronRow,
			{Cells: dateCells, MinHeight: dateRowH, MaxHeight: dateRowH},
		},
		VerticalAlign: GridVerticalAlignDefault,
	}

	return grid, nil
}

// timelineChevronResolvedGapPt is the gap a chevron grid's Gap 0 resolves to
// (the shape-grid default).
const timelineChevronResolvedGapPt = 8.0

// timelineChevronDateRowPt is the one-line date row below the chevrons.
func timelineChevronDateRowPt(dateSize float64) float64 {
	return math.Round(dateSize*contentLineHeight + 2*defaultShapeInsetTBPt + 4)
}

// timelineRowFit sizes a timeline row against the written fit of its cells.
type timelineRowFit struct {
	capPt   float64 // the pattern's own height cap for the row
	needPt  float64 // written fit of the tallest cell
	availPt float64 // the most the row can take
	rowPt   float64 // the height handed to the grid
}

// timelineChevronRowFit measures the chevron row: at least its cap, grown to
// the written fit of its tallest chevron (at the full cell width, the box the
// writer's autofit measures) but never past the height the date row leaves.
func timelineChevronRowFit(ctx ExpandContext, cells []*jsonschema.GridCellInput, dateRowPt float64) timelineRowFit {
	contentW, contentH := contentAreaPt(ctx)
	// The grid's Gap 0 resolves to the shape-grid default gap between the
	// links and above the date row.
	colW := equalColumnWidthPt(contentW, len(cells), ctx.Gap(timelineChevronResolvedGapPt))
	fit := timelineRowFit{capPt: math.Round(contentH * timelineChevronMaxHeightFrac), availPt: math.Floor(contentH - dateRowPt - ctx.Gap(timelineChevronResolvedGapPt))}
	for _, c := range cells {
		if c != nil && c.Shape != nil {
			fit.needPt = math.Max(fit.needPt, writtenFitHeightPt(ctx.themeFonts(), c.Shape.Text, colW, 0))
		}
	}
	fit.rowPt = fit.capPt
	if fit.needPt > fit.capPt {
		fit.rowPt = math.Max(fit.capPt, math.Min(fit.needPt, fit.availPt))
	}
	return fit
}

// The gradient chain's endpoints, as OOXML thousandths of a percent. Both
// a:shade and a:tint give the share of the colour KEPT (the rest is black or
// white), so 100000 is the plain accent and a smaller value is a stronger
// modifier.
const (
	// timelineGradientDarkKeep is the a:shade of the first (darkest) link.
	timelineGradientDarkKeep = 70000
	// timelineGradientLightKeep is the a:tint of the last (lightest) link.
	timelineGradientLightKeep = 40000
	// timelineGradientMinTint is the palest a link is lightened to when no
	// theme ink reads on it: still a visible tint of the accent.
	timelineGradientMinTint = 10000
	// gradientFullKeep is the modifier value that leaves the colour as it is.
	gradientFullKeep = 100000
)

// chevronGradientTone produces the nominal fill tone for one link of a
// gradient chain: the first link is the darkest (shade 70000), the midpoint is
// the plain accent and the last link is the lightest (tint 40000), with every
// link between interpolated so the chain gets lighter at each step, never
// folding back at the midpoint (go-slide-creator-c22bn). It returns the tone
// rather than the JSON so the caller can ask which text colour reads on it;
// lt1 on the lightest bar measures 1.5:1 (go-slide-creator-5qotm).
func chevronGradientTone(accent string, index, total int) fillTone {
	tone := fillTone{Color: accent}
	if total <= 1 {
		return tone
	}
	ratio := float64(index) / float64(total-1)
	switch {
	case ratio < 0.5:
		span := float64(gradientFullKeep - timelineGradientDarkKeep)
		tone.Shade = timelineGradientDarkKeep + int(math.Round(span*2*ratio))
	case ratio > 0.5:
		span := float64(gradientFullKeep - timelineGradientLightKeep)
		tone.Tint = gradientFullKeep - int(math.Round(span*(2*ratio-1)))
	}
	return tone
}

// timelineGradientTextColor uses measured theme contrast when available. An
// expand_pattern call without a template has no theme to measure, but the
// gradient modifier still tells us tinted links are light surfaces. Choosing
// dark ink there prevents a portable expansion from baking in white-on-pale
// text before the eventual rendering template is known.
func timelineGradientTextColor(ctx ExpandContext, tone fillTone) string {
	fallback := "lt1"
	if tone.Tint > 0 {
		fallback = "dk2"
	}
	return readableTextOn(ctx, tone, fallback)
}

// timelineInkMinContrast is the bar the 12pt body inside a chevron link or a
// gantt bar must clear: WCAG AA for normal text.
const timelineInkMinContrast = svggen.WCAGAANormal

// timelineGradientLink is one link of a gradient chain: its fill and the text
// colour measured to read on that fill.
type timelineGradientLink struct {
	tone fillTone
	ink  string
}

// timelineGradientChain returns the fill and ink of every link of a gradient
// chain of n links, darkest first.
//
// On a theme where some ink reads on every tone (any theme with a black dk1)
// the chain is exactly the nominal ramp of chevronGradientTone. On a theme
// with soft darks there is a band of mid tones neither lt1 nor the dark inks
// read on at body size — the plain accent of a mid-tone orange is in it
// (go-slide-creator-pr5bx). A link that lands in the band is moved out of it,
// and the rest of its half follows so the chain still gets lighter at every
// step:
//
//   - a shaded or plain link is first lightened toward the next link, when a
//     dark ink reads before it gets there; otherwise it is deepened until lt1
//     reads (never below shadeMinKeep) and the links before it keep their
//     proportion to it, so the dark half stays a ramp rather than a flat block;
//   - a tinted link is lightened until a dark ink reads (never past
//     timelineGradientMinTint) and the links after it keep their proportion.
//
// Without a theme nothing can be measured and the nominal ramp is returned.
func timelineGradientChain(ctx ExpandContext, accent string, n int) []timelineGradientLink {
	links := make([]timelineGradientLink, n)
	for i := range links {
		links[i].tone = chevronGradientTone(accent, i, n)
	}

	// Dark half, from the midpoint outwards (lightest link first).
	scale, upper := 1.0, gradientFullKeep
	for i := n - 1; i >= 0; i-- {
		tone := links[i].tone
		if tone.Tint > 0 {
			continue
		}
		nominal := gradientFullKeep
		if tone.Shade > 0 {
			nominal = tone.Shade
		}
		keep := int(math.Round(float64(nominal) * scale))
		keep = max(keep, int(shadeMinKeep*gradientFullKeep))
		keep = min(keep, upper)
		tone = gradientShaded(tone, keep)
		if !timelineGradientInkReads(ctx, tone) {
			if raised, ok := gradientRaisedToDarkInk(ctx, tone, keep, upper); ok {
				tone = raised
			} else if shaded, ok := shadeForLightInk(ctx, tone, timelineInkMinContrast); ok {
				tone = shaded
				if shaded.Shade > 0 {
					scale = float64(shaded.Shade) / float64(nominal)
				}
			}
		}
		if tone.Shade > 0 {
			upper = tone.Shade
		}
		links[i].tone = tone
	}

	// Light half, from the midpoint outwards (darkest tint first).
	scale, upper = 1.0, gradientFullKeep
	for i := range links {
		tone := links[i].tone
		if tone.Tint <= 0 {
			continue
		}
		nominal := tone.Tint
		tint := int(math.Round(float64(nominal) * scale))
		tint = max(tint, timelineGradientMinTint)
		tone.Tint = min(tint, upper)
		if !timelineGradientInkReads(ctx, tone) {
			for t := tone.Tint - shadeStep; t >= timelineGradientMinTint; t -= shadeStep {
				cand := tone
				cand.Tint = t
				if timelineGradientInkReads(ctx, cand) {
					tone = cand
					scale = float64(t) / float64(nominal)
					break
				}
			}
		}
		upper = tone.Tint
		links[i].tone = tone
	}

	for i := range links {
		links[i].ink = timelineGradientTextColor(ctx, links[i].tone)
	}
	return links
}

// gradientShaded returns tone with the given a:shade share kept; the full
// share is the plain colour, written without a modifier.
func gradientShaded(tone fillTone, keep int) fillTone {
	tone.Shade = keep
	if keep >= gradientFullKeep {
		tone.Shade = 0
	}
	return tone
}

// gradientRaisedToDarkInk lightens a shaded link, in shadeStep steps and no
// further than upper (the link after it), until a theme ink reads on it.
func gradientRaisedToDarkInk(ctx ExpandContext, tone fillTone, keep, upper int) (fillTone, bool) {
	for k := keep + shadeStep; k <= upper; k += shadeStep {
		if cand := gradientShaded(tone, k); timelineGradientInkReads(ctx, cand) {
			return cand, true
		}
	}
	return fillTone{}, false
}

// timelineGradientInkReads reports whether the ink chosen for tone clears
// timelineInkMinContrast on it. A tone that cannot be measured (no theme, an
// unresolvable colour) is reported as reading: there is nothing to correct
// it against.
func timelineGradientInkReads(ctx ExpandContext, tone fillTone) bool {
	fill, ok := effectiveFillColor(ctx, tone)
	if !ok {
		return true
	}
	ink, ok := resolveThemeColor(ctx, timelineGradientTextColor(ctx, tone))
	if !ok {
		return true
	}
	return ink.ContrastWith(fill) >= timelineInkMinContrast
}

// buildChevronTextContent creates text for inside a chevron shape (label +
// optional body, no date), in the given text colour.
func buildChevronTextContent(stop TimelineStop, labelSize, bodySize float64, textColor string) json.RawMessage {
	paras := []textPara{
		{Content: stop.Label, Size: labelSize, Bold: true, Color: textColor, Align: "ctr"},
	}
	if stop.Body != "" {
		paras = append(paras, textPara{Content: stop.Body, Size: bodySize, Color: textColor, Align: "ctr"})
	}
	return textOf("ctr", "ctr", paras...)
}

const (
	// timelineSparseDotPt is the dot diameter of a sparse timeline: a few
	// short stops set the axis as the slide's figure, not a hairline.
	timelineSparseDotPt = 48.0
	// timelineSparseFillFrac is the share of the content height a sparse
	// timeline's block (dates, axis, stops, and the air between them) takes.
	timelineSparseFillFrac = 0.55
	// timelineSparseMaxGapPt caps the air between two rows of it: further
	// apart, a date stops reading as the label of its dot.
	timelineSparseMaxGapPt = 64.0
)

// timelineSparseLift is the dot size and row gap of a promoted sparse dots
// timeline (measureTimelineDots took the lead step for it): the dot grows to
// timelineSparseDotPt and the rows take the air that brings the block to
// timelineSparseFillFrac of the content height, so a few short stops read as
// an exhibit of the slide's own instead of a thin axis. Every other timeline
// keeps timelineDotSizePt and the pattern's row gap.
func timelineSparseLift(ctx ExpandContext, fit timelineDotsFit, ovr *TimelineHorizontalOverrides) (lifted timelineDotsFit, dotPt, gapPt float64) {
	dotPt, gapPt = timelineDotSizePt, ctx.Gap(timelineDotsRowGapPt)
	if !ctx.growsType() || ovr.LabelSize != 0 || ovr.BodySize != 0 || ovr.DateSize != 0 || fit.labelSize < scaleSubheadPt || !fit.fits() {
		return fit, dotPt, gapPt
	}
	orig := fit
	// The stop row hugs its text: the air goes between the rows, where it
	// reads as the timeline's own spacing, not under the labels.
	fit.stopRowPt = math.Ceil(fit.stopNeedPt) + 4
	fit.modelStopPt = fit.stopRowPt
	_, contentH := contentAreaPt(ctx)
	rows := 2.0
	if fit.dateRowPt > 0 {
		rows = 3.0
	}
	block := fit.dateRowPt + timelineSparseDotPt + fit.stopRowPt
	air := (timelineSparseFillFrac*contentH - block) / (rows - 1)
	if air <= gapPt {
		// No air to add, but the dot still takes its sparse size: the zoom
		// the placement policy applies next scales the rows around it.
		if orig.dateRowPt+timelineSparseDotPt+orig.stopRowPt+(rows-1)*gapPt > timelineSparseMaxFrac*contentH {
			return orig, dotPt, gapPt
		}
		return orig, timelineSparseDotPt, gapPt
	}
	// Gaps follow the template's gutter like every pattern gap (Gap).
	return fit, timelineSparseDotPt, math.Floor(math.Min(air, timelineSparseMaxGapPt) * ctx.GapScale())
}
