package svggen

import (
	"fmt"
	"strings"
	"time"
)

// =============================================================================
// Timeline Diagram (Activities + Milestones)
// =============================================================================

// TimelineActivityType identifies the type of timeline item.
type TimelineActivityType string

const (
	// TimelineActivityTypeActivity represents a duration-based activity (bar).
	TimelineActivityTypeActivity TimelineActivityType = "activity"

	// TimelineActivityTypeMilestone represents a point-in-time milestone (diamond).
	TimelineActivityTypeMilestone TimelineActivityType = "milestone"

	// TimelineActivityTypePhase represents a phase grouping (background band).
	TimelineActivityTypePhase TimelineActivityType = "phase"
)

// TimelineActivity represents a single item on the timeline.
type TimelineActivity struct {
	// ID is a unique identifier for this activity.
	ID string

	// Label is the display text for the activity.
	Label string

	// Description is optional additional text.
	Description string

	// Type determines how this item is rendered.
	Type TimelineActivityType

	// StartDate is the start date/time (for activities and phases).
	StartDate time.Time

	// EndDate is the end date/time (for activities and phases).
	EndDate time.Time

	// Date is the date for milestones.
	Date time.Time

	// Color overrides the default color for this item.
	Color *Color

	// Icon is an optional icon: URL, data URI, inline SVG, file path, or
	// bundled SVG name. Emoji and plain text are not supported.
	Icon string

	// Row specifies which row this activity appears on (0-indexed).
	// If -1, it will be auto-assigned based on overlap.
	Row int

	// Progress is the completion percentage (0-100) for activities.
	Progress float64

	// field is the request path of the item ("data.items[2]"), for findings.
	field string

	// dateText is the item's authored "date" string when it parsed as a
	// date; the milestone track prints a date written in words as written.
	dateText string
	// dateOnly is set when "date" is the item's only date field: the item is
	// a moment, even where the string names a period ("Mar 2026").
	dateOnly bool
	// undated is set when the item carried no date and was given a
	// placeholder position; no date is printed for it.
	undated bool
}

// TimelineData represents the data for a timeline diagram.
type TimelineData struct {
	// Title is the diagram title.
	Title string

	// Subtitle is the diagram subtitle.
	Subtitle string

	// Activities are the timeline items.
	Activities []TimelineActivity

	// Footnote is an optional footnote.
	Footnote string

	// StartDate overrides the auto-calculated start date.
	StartDate time.Time

	// EndDate overrides the auto-calculated end date.
	EndDate time.Time

	// ShowToday draws a vertical line at today's date.
	ShowToday bool

	// TodayLabel is the label for the today line.
	TodayLabel string

	// TimeUnit is the display unit: "day", "week", "month", "quarter", "year".
	// Default: auto-detected based on date range.
	TimeUnit string

	// SyntheticDates is set when no activity carried a parseable date, so
	// every position came from autoAssignDatelessActivities. The events are
	// then spaced in authored order and no date axis, grid or today line is
	// drawn: the dates behind them are placeholders, not data.
	SyntheticDates bool

	// InvalidDates lists authored "date" strings that did not parse and were
	// not used as the item's label (e.g. {"date": "soon", "title": "A"}).
	InvalidDates []string
}

// syntheticTimelineEpoch anchors placeholder dates for a timeline whose items
// carry none. It used to be the current month, so the same input rendered
// differently every month and the axis printed invented dates.
var syntheticTimelineEpoch = time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)

// TimelineConfig holds configuration for timeline diagrams.
type TimelineConfig struct {
	ChartConfig

	// RowHeight is the height of each activity row.
	RowHeight float64

	// RowSpacing is the vertical spacing between rows.
	RowSpacing float64

	// BarHeight is the height of activity bars.
	BarHeight float64

	// BarCornerRadius is the corner radius for activity bars.
	BarCornerRadius float64

	// MilestoneSize is the size of milestone diamonds.
	MilestoneSize float64

	// ActivityFillColor is the default fill color for activities.
	ActivityFillColor Color

	// MilestoneFillColor is the default fill color for milestones.
	MilestoneFillColor Color

	// PhaseFillColor is the default fill color for phases.
	PhaseFillColor Color

	// TodayLineColor is the color of the "today" line.
	TodayLineColor Color

	// ShowLabels enables labels on activities.
	ShowLabels bool

	// LabelPosition is where labels appear: "inside", "left", "right", "above", "below".
	LabelPosition string

	// ShowProgress enables progress bar rendering on activities.
	ShowProgress bool

	// ProgressColor is the color for the progress fill.
	ProgressColor Color

	// TimeAxisHeight is the height of the time axis area.
	TimeAxisHeight float64

	// ShowTimeGrid enables vertical grid lines at time intervals.
	ShowTimeGrid bool

	// TimeGridColor is the color for time grid lines.
	TimeGridColor Color

	// LegacyLayout selects the former row-and-grid layout (bars on rows
	// over a ruled date axis) instead of the milestone track. Set when the
	// author supplies label_position; progress shading, phase bands,
	// explicit rows and icons select it as well (timelineNeedsLegacy).
	LegacyLayout bool
}

// DefaultTimelineConfig returns default configuration for timeline diagrams.
func DefaultTimelineConfig(width, height float64) TimelineConfig {
	return TimelineConfig{
		ChartConfig:        DefaultChartConfig(width, height),
		RowHeight:          40,
		RowSpacing:         8,
		BarHeight:          24,
		BarCornerRadius:    4,
		MilestoneSize:      16,
		ActivityFillColor:  MustParseColor(DefaultThemeAccent1Hex),
		MilestoneFillColor: MustParseColor(DefaultThemeAccent3Hex),
		PhaseFillColor:     MustParseColor(DefaultThemeAccent1Hex).WithAlpha(0.15),
		TodayLineColor:     MustParseColor(DefaultThemeAccent3Hex),
		ShowLabels:         true,
		LabelPosition:      "inside",
		ShowProgress:       false,
		ProgressColor:      MustParseColor(DefaultThemeAccent5Hex),
		TimeAxisHeight:     30,
		ShowTimeGrid:       true,
		TimeGridColor:      MustParseColor(DefaultThemeTimeGridHex),
	}
}

// TimelineChart renders timeline diagrams.
type TimelineChart struct {
	builder          *SVGBuilder
	config           TimelineConfig
	showDescriptions bool // false when vertical space is too tight for descriptions

	// labelFontSize is the one size every event label is drawn at: the
	// smallest size any label needs to fit its budget. Fitting each label on
	// its own drew the first bar's label smaller than its neighbours
	// (go-slide-creator-a6sux). 0 means "use each label's own fit".
	labelFontSize float64

	// milestoneBand is set when the timeline has both activity bars and
	// milestones: the milestones then sit on their own marker band between
	// the bars and the time axis instead of on the activity rows, where they
	// overprinted bar ends (go-slide-creator-a6sux).
	milestoneBand bool
	bandRect      Rect    // marker band geometry (valid when milestoneBand)
	bandDiamond   float64 // diamond size on the marker band
	bandLabelLine float64 // height of one label line on the marker band
	bandLines     int     // label lines on the band's first lane (planned labels)

	// labelPlans holds the planned label of each activity when the label
	// position is one the planner lays out (see timeline_labels.go).
	labelPlans map[int]timelineLabelPlan
	// rowLabelBelow is the height the staggered labels of a row take below
	// its bars; the row's descriptions start under it.
	rowLabelBelow map[int]float64
	// descSpans is the x and width each bar's description is wrapped in.
	descSpans map[int][2]float64
}

// timelineBandRow is the row sentinel for milestones drawn on the marker band.
const timelineBandRow = -1

// NewTimelineChart creates a new timeline chart renderer.
func NewTimelineChart(builder *SVGBuilder, config TimelineConfig) *TimelineChart {
	return &TimelineChart{
		builder: builder,
		config:  config,
	}
}

// timelineRange holds the calculated date range for the timeline.
type timelineRange struct {
	start    time.Time
	end      time.Time
	duration time.Duration
	// dataStart/dataEnd are the unpadded data boundaries, used to
	// filter axis ticks so padding doesn't introduce extra labels.
	dataStart time.Time
	dataEnd   time.Time
}

// dateToX converts a date to an X coordinate.
func (tr timelineRange) dateToX(date time.Time, plotArea Rect) float64 {
	if tr.duration == 0 {
		return plotArea.X + plotArea.W/2
	}
	elapsed := date.Sub(tr.start)
	ratio := float64(elapsed) / float64(tr.duration)
	return plotArea.X + ratio*plotArea.W
}

// normalizeTimelineActivities returns a copy of the activities with point-in-time
// events normalized to milestones. An event that carries only a start date (no
// end date and no explicit milestone date) is semantically a milestone — a
// moment in time, not a duration — so it is retyped as one with its Date set to
// that start. Without this, such items would render as zero-length bars and, when
// every item lacks an end date, collapse the computed date range (see
// calculateDateRange). Phases and real duration activities are left untouched.
// The input slice is never mutated.
func normalizeTimelineActivities(activities []TimelineActivity) []TimelineActivity {
	out := make([]TimelineActivity, len(activities))
	copy(out, activities)
	for i := range out {
		act := &out[i]
		if act.Type == TimelineActivityTypePhase {
			continue
		}
		if act.Date.IsZero() && act.EndDate.IsZero() && !act.StartDate.IsZero() {
			act.Type = TimelineActivityTypeMilestone
			act.Date = act.StartDate
		}
	}
	return out
}

// calculateDateRange determines the timeline's date range.
func (tc *TimelineChart) calculateDateRange(data TimelineData) timelineRange {
	var minDate, maxDate time.Time

	// Use explicit dates if provided
	if !data.StartDate.IsZero() {
		minDate = data.StartDate
	}
	if !data.EndDate.IsZero() {
		maxDate = data.EndDate
	}

	// Calculate from activities if not provided
	for _, activity := range data.Activities {
		var actStart, actEnd time.Time

		switch activity.Type {
		case TimelineActivityTypeMilestone:
			actStart = activity.Date
			actEnd = activity.Date
		default:
			actStart = activity.StartDate
			actEnd = activity.EndDate
		}

		if !actStart.IsZero() {
			if minDate.IsZero() || actStart.Before(minDate) {
				minDate = actStart
			}
		}
		if !actEnd.IsZero() {
			if maxDate.IsZero() || actEnd.After(maxDate) {
				maxDate = actEnd
			}
		}
	}

	// Defensive fallback: if no end date was found (e.g. every item is a
	// point-in-time event that escaped normalization), derive maxDate from the
	// latest start/date so the range doesn't collapse to the zero time and map
	// every real date to ~the same pixel. minDate likewise falls back so the
	// range stays well-formed.
	if maxDate.IsZero() {
		for _, activity := range data.Activities {
			for _, d := range []time.Time{activity.StartDate, activity.Date} {
				if !d.IsZero() && (maxDate.IsZero() || d.After(maxDate)) {
					maxDate = d
				}
			}
		}
	}
	if minDate.IsZero() {
		minDate = maxDate
	}

	// Store unpadded data boundaries for tick filtering
	dataStart := minDate
	dataEnd := maxDate

	// Add padding (5% on each side) for visual breathing room
	duration := maxDate.Sub(minDate)
	padding := time.Duration(float64(duration) * 0.05)
	if padding < 24*time.Hour {
		padding = 24 * time.Hour
	}

	minDate = minDate.Add(-padding)
	maxDate = maxDate.Add(padding)

	return timelineRange{
		start:     minDate,
		end:       maxDate,
		duration:  maxDate.Sub(minDate),
		dataStart: dataStart,
		dataEnd:   dataEnd,
	}
}

// detectTimeUnit determines the appropriate time unit for the axis.
func (tc *TimelineChart) detectTimeUnit(dateRange timelineRange) string {
	days := float64(dateRange.duration) / float64(24*time.Hour)

	switch {
	case days <= 14:
		return "day"
	case days <= 60:
		return "week"
	case days <= 365:
		return "month"
	case days <= 365*3:
		return "quarter"
	default:
		return "year"
	}
}

// reportInvalidDates emits FindingInvalidTimeFormat for authored date strings
// that did not parse. Such items used to be placed on dates derived from the
// current month with nothing reported (go-slide-creator-7w2ed).
func (tc *TimelineChart) reportInvalidDates(data TimelineData) {
	if len(data.InvalidDates) == 0 {
		return
	}
	placement := "placed between the dated items"
	if data.SyntheticDates {
		placement = "spaced evenly in authored order with no date axis"
	}
	tc.builder.AddFinding(Finding{
		Code: FindingInvalidTimeFormat,
		Message: fmt.Sprintf("timeline: %d date(s) could not be parsed (%s); those items are %s — use ISO dates (2026-03-15), months (2026-03, Mar 2026) or quarters (Q1 2026)",
			len(data.InvalidDates), strings.Join(data.InvalidDates, ", "), placement),
		Severity: "warning",
		Fix: &FixSuggestion{
			Kind:   FixKindReplaceValue,
			Params: map[string]any{"invalid_dates": data.InvalidDates, "diagram_type": "timeline"},
		},
	})
}

// drawTodayLine draws a vertical line at today's date.
func (tc *TimelineChart) drawTodayLine(label string, dateRange timelineRange, plotArea Rect) {
	b := tc.builder
	style := b.StyleGuide()

	now := time.Now().In(dateRange.start.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if today.Before(dateRange.start) || today.After(dateRange.end) {
		b.AddFinding(Finding{
			Code:     FindingPointOutOfRange,
			Message:  fmt.Sprintf("timeline: show_today requested, but today (%s) is outside the visible date range %s–%s; marker omitted rather than drawn off-canvas", today.Format("2006-01-02"), dateRange.start.Format("2006-01-02"), dateRange.end.Format("2006-01-02")),
			Severity: "warning",
			Fix: &FixSuggestion{
				Kind:   FixKindExplicitScale,
				Params: map[string]any{"show_today": false, "today": today.Format("2006-01-02")},
			},
		})
		return
	}
	x := dateRange.dateToX(today, plotArea)

	// Draw vertical line
	b.Push()
	b.SetStrokeColor(tc.config.TodayLineColor)
	b.SetStrokeWidth(style.Strokes.WidthThick)
	b.SetDashes(4, 4)
	b.DrawLine(x, plotArea.Y, x, plotArea.Y+plotArea.H)
	b.Pop()

	// Draw label
	if label == "" {
		label = "Today"
	}
	b.Push()
	b.SetFontSize(style.Typography.SizeSmall)
	b.SetFontWeight(style.Typography.WeightBold)
	b.SetTextColor(tc.config.TodayLineColor)
	b.DrawText(label, x, plotArea.Y-style.Spacing.XS, TextAlignCenter, TextBaselineBottom)
	b.Pop()
}
