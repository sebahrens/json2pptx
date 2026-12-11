package svggen

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/sebahrens/json2pptx/svggen/core"
)

// Draw renders the timeline diagram.
func (tc *TimelineChart) Draw(data TimelineData) error {
	if len(data.Activities) == 0 {
		return fmt.Errorf("timeline has no activities to render")
	}

	// Normalize point-in-time events (start date only) into milestones before
	// any layout or date-range work depends on activity types. Operates on a
	// copy, so the caller's data is untouched.
	data.Activities = normalizeTimelineActivities(data.Activities)

	if !tc.timelineNeedsLegacy(data) {
		return tc.drawTrack(data)
	}

	b := tc.builder
	style := b.StyleGuide()

	tc.applyThemeColors(style)

	// Calculate plot area
	plotArea := tc.config.PlotArea()

	// Adjust for title
	headerHeight := 0.0
	if tc.config.ShowTitle && data.Title != "" {
		headerHeight = style.Typography.SizeTitle + style.Spacing.MD
		if data.Subtitle != "" {
			headerHeight += style.Typography.SizeSubtitle + style.Spacing.XS
		}
	}

	// Adjust for footnote
	footerHeight := 0.0
	if data.Footnote != "" {
		footerHeight = FootnoteReservedHeight(style)
	}

	// Adjust for time axis at bottom
	timeAxisHeight := tc.config.TimeAxisHeight

	// Check if any activities have descriptions — if so, reserve
	// extra vertical space above the time axis so description text
	// below centered bars doesn't collide with the axis labels.
	hasDescriptions := timelineHasDescriptions(data.Activities)
	descBuffer := 0.0
	if hasDescriptions {
		// The description rect is positioned below the centered bar and
		// can extend past the row boundary. Reserve enough buffer to
		// prevent overlap with the time axis labels (4 lines to match
		// the desc rect height in drawActivityDescription).
		descBuffer = style.Typography.SizeBody*4*style.Typography.LineHeight + style.Spacing.SM
	}

	plotArea.Y += headerHeight
	plotArea.H -= headerHeight + footerHeight + timeAxisHeight + descBuffer
	plotTop := plotArea.Y // top of the plot before the rows are centred in it

	// Calculate date range
	dateRange := tc.calculateDateRange(data)

	// Detect time unit if not specified
	timeUnit := data.TimeUnit
	if timeUnit == "" {
		timeUnit = tc.detectTimeUnit(dateRange)
	}
	timeUnit = coarsenTimeUnit(tc.builder, dateRange, timeUnit)

	tc.milestoneBand = timelineHasBandMilestones(data.Activities)

	// Assign rows to activities
	rowAssignments := tc.assignRows(data.Activities, dateRange, plotArea)

	// Label budgets and above/below staggering depend only on x positions,
	// so they are settled before the vertical layout, which needs to know
	// whether the marker band carries one label line or two.
	activityBudgets := tc.computePerActivityBudgets(data.Activities, rowAssignments, dateRange, plotArea, nil)
	tc.descSpans = tc.planDescriptionSpans(data.Activities, rowAssignments, dateRange, plotArea)
	planned := tc.timelineLabelsPlanned()
	var labelBelow map[int]bool
	if planned {
		// Whole labels first: one line, staggered, wrapped, then smaller.
		// The budgets above still size the descriptions.
		tc.labelPlans, tc.labelFontSize = tc.planEventLabels(data.Activities, rowAssignments, dateRange, plotArea, nil)
	} else {
		labelBelow = tc.computeLabelStagger(data.Activities, rowAssignments, dateRange, plotArea, activityBudgets)
		activityBudgets = tc.computePerActivityBudgets(data.Activities, rowAssignments, dateRange, plotArea, labelBelow)
		tc.labelFontSize = tc.uniformLabelSize(data.Activities, activityBudgets, dateRange, plotArea)
	}

	bandH := tc.layoutMilestoneBand(data, labelBelow, planned, &plotArea)

	// Count non-phase activities to determine space requirements.
	numNonPhase := 0
	for _, act := range data.Activities {
		if act.Type != TimelineActivityTypePhase {
			numNonPhase++
		}
	}

	// When the vertical space is too tight to render both bars and
	// descriptions legibly, drop descriptions to reclaim the descBuffer
	// height. This happens frequently in narrow two-column placeholders
	// where the 2:1 timeline aspect ratio produces a very short SVG.
	const minHeightPerBarWithDesc = 30.0 // minimum height per activity for bars + descriptions
	if hasDescriptions && plotArea.H < float64(numNonPhase)*minHeightPerBarWithDesc {
		plotArea.H += descBuffer
		descBuffer = 0
		hasDescriptions = false
	}
	tc.showDescriptions = hasDescriptions

	// Remember original plot bottom for time axis placement.
	// The time axis is placed after the plot area + description buffer.
	timeAxisY := plotArea.Y + plotArea.H + descBuffer + bandH
	if tc.milestoneBand {
		tc.bandRect = Rect{X: plotArea.X, Y: timeAxisY - bandH, W: plotArea.W, H: bandH}
	}

	numRows, overflowCount := tc.sizeTimelineRows(rowAssignments, hasDescriptions, &plotArea)

	// With the rows sized, a wrapped label is checked against the room its
	// row really has; labels are re-planned on one line where it has none.
	if planned {
		tc.fitPlannedLabels(data, rowAssignments, dateRange, plotArea, plotTop, timeAxisY, bandH, numRows)
	}

	// Grid lines span from content top to time axis
	gridArea := Rect{X: plotArea.X, Y: plotArea.Y, W: plotArea.W, H: timeAxisY - plotArea.Y}
	if tc.config.ShowTimeGrid && !data.SyntheticDates {
		tc.drawTimeGrid(dateRange, timeUnit, gridArea)
	}
	tc.reportInvalidDates(data)

	tc.drawActivities(data, rowAssignments, activityBudgets, labelBelow, dateRange, plotArea, numRows)

	// Draw overflow indicator when events were capped
	if overflowCount > 0 {
		tc.drawOverflowIndicator(overflowCount, plotArea)
	}

	// Collect activity dates so the axis can prioritise labelling months
	// where milestones/activities actually occur.
	activityDates := timelineActivityDates(data.Activities)

	// Draw time axis at original bottom position. Placeholder dates are not
	// data, so a dateless timeline gets no date axis.
	if !data.SyntheticDates {
		tc.drawTimeAxis(dateRange, timeUnit, Rect{
			X: plotArea.X,
			Y: timeAxisY,
			W: plotArea.W,
			H: timeAxisHeight,
		}, activityDates)
	}

	tc.drawHeaderFooter(data, headerHeight, footerHeight)

	return nil
}

// applyThemeColors overrides the hardcoded config colors with the theme
// palette so diagrams respect the active template's color scheme.
func (tc *TimelineChart) applyThemeColors(style *StyleGuide) {
	// Override hardcoded config colors with theme palette so diagrams
	// respect the active template's color scheme.
	tc.config.ProgressColor = style.Palette.Success
	tc.config.TodayLineColor = style.Palette.Error
	tc.config.TimeGridColor = style.Palette.Border
	// One hue for the whole roadmap: every bar and phase band in accent1 and
	// every milestone in a deeper shade of it. Cycling the accents by event
	// index painted a four-event programme blue / red / yellow / green, which
	// implies categories the data does not have (go-slide-creator-a6sux). An
	// item's own color still wins.
	tc.config.PhaseFillColor = style.Palette.Accent1.WithAlpha(0.15)
	tc.config.ActivityFillColor = style.Palette.Accent1
	tc.config.MilestoneFillColor = style.Palette.Accent1.Darken(0.35)
}

// layoutMilestoneBand reserves the marker band for milestones when there are
// bars to collide with, shrinks plotArea by the band height and returns it.
func (tc *TimelineChart) layoutMilestoneBand(data TimelineData, labelBelow map[int]bool, planned bool, plotArea *Rect) float64 {
	if !tc.milestoneBand {
		return 0
	}
	b := tc.builder
	style := b.StyleGuide()
	labelSize := style.Typography.SizeBody
	if tc.labelFontSize > 0 {
		labelSize = tc.labelFontSize
	}
	tc.bandDiamond = tc.config.MilestoneSize
	b.Push()
	b.SetFontSize(labelSize)
	b.SetFontWeight(style.Typography.WeightMedium)
	_, lineH := b.MeasureText("Hg")
	b.Pop()
	tc.bandLabelLine = math.Max(lineH, labelSize) * style.Typography.LineHeight
	lines := 1.0
	for i, act := range data.Activities {
		if act.Type == TimelineActivityTypeMilestone && labelBelow[i] {
			lines = 2
			break
		}
	}
	if planned {
		// Each band lane is as tall as its tallest label.
		tc.bandLines = 1
		second := 0
		for i, act := range data.Activities {
			p, ok := tc.labelPlans[i]
			if !ok || act.Type != TimelineActivityTypeMilestone {
				continue
			}
			if p.below {
				second = max(second, len(p.lines))
			} else {
				tc.bandLines = max(tc.bandLines, len(p.lines))
			}
		}
		lines = float64(tc.bandLines + second)
	}
	// A top-anchored label's glyphs reach ~1.8 em below its anchor once
	// the renderer's baseline offset and descenders are counted, so the
	// band keeps 0.4 em beyond the line box clear of the axis rule.
	bandH := style.Spacing.SM + tc.bandDiamond + style.Spacing.XS + lines*tc.bandLabelLine + 0.4*labelSize + style.Spacing.SM
	plotArea.H -= bandH
	return bandH
}

// sizeTimelineRows scales the row dimensions to fill plotArea vertically,
// caps the rows that do not fit and centres the content in plotArea. It
// returns the visible row count and the number of rows hidden.
func (tc *TimelineChart) sizeTimelineRows(rowAssignments []int, hasDescriptions bool, plotArea *Rect) (numRows, overflowCount int) {
	style := tc.builder.StyleGuide()
	// Scale row dimensions to fill the plot area vertically
	maxRow := 0
	for _, r := range rowAssignments {
		if r > maxRow {
			maxRow = r
		}
	}
	numRows = maxRow + 1

	// --- Adaptive row sizing (proportional scaling like gantt charts) ---
	// Minimum bar height below which bars become unreadable.
	const minBarHeight = 8.0

	// Compute how many rows can physically fit at the minimum bar height.
	// Each row needs at least minBarHeight plus a small minimum spacing.
	minRowSpacing := math.Max(2, tc.config.RowSpacing*0.25)
	minRowUnit := minBarHeight + minRowSpacing
	if hasDescriptions {
		// Descriptions add roughly body-text height below each bar (up to 4 lines).
		minRowUnit += style.Typography.SizeBody*3 + style.Spacing.XS
	}
	maxVisibleRows := int(plotArea.H / minRowUnit)
	if maxVisibleRows < 1 {
		maxVisibleRows = 1
	}

	// Cap visible events when there are too many rows to fit.
	if numRows > maxVisibleRows {
		overflowCount = numRows - maxVisibleRows
		numRows = maxVisibleRows
	}

	// Proportionally scale row dimensions to fill the available area,
	// mirroring the gantt chart approach: compute total at defaults,
	// then uniformly scale to fit plotArea.H.
	totalHeight := float64(numRows)*tc.config.RowHeight + float64(numRows-1)*tc.config.RowSpacing
	if totalHeight > 0 {
		scale := plotArea.H / totalHeight
		tc.config.RowHeight *= scale
		tc.config.RowSpacing *= scale
		tc.config.BarHeight *= scale
		tc.config.MilestoneSize *= scale
	}

	// Cap bar height so charts with few tasks don't produce absurdly tall bars.
	const maxBarHeight = 60.0
	if tc.config.BarHeight > maxBarHeight {
		capScale := maxBarHeight / tc.config.BarHeight
		tc.config.RowHeight *= capScale
		tc.config.RowSpacing *= capScale
		tc.config.BarHeight = maxBarHeight
		tc.config.MilestoneSize *= capScale
	}

	// Floor bar height at the readability minimum.
	if tc.config.BarHeight < minBarHeight {
		tc.config.BarHeight = minBarHeight
	}

	// When descriptions exist, the row is taller than the bar.
	if hasDescriptions {
		descExtra := style.Typography.SizeBody*4 + style.Spacing.XS
		if tc.config.RowHeight < tc.config.BarHeight+descExtra {
			tc.config.RowHeight = tc.config.BarHeight + descExtra
		}
	} else if tc.config.RowHeight < tc.config.BarHeight {
		tc.config.RowHeight = tc.config.BarHeight
	}

	// Ensure milestone size stays reasonable relative to bar height.
	if tc.config.MilestoneSize > tc.config.BarHeight*0.8 {
		tc.config.MilestoneSize = tc.config.BarHeight * 0.8
	}
	if tc.config.MilestoneSize < 6 {
		tc.config.MilestoneSize = 6
	}

	// Ensure row spacing doesn't go below minimum.
	if tc.config.RowSpacing < minRowSpacing {
		tc.config.RowSpacing = minRowSpacing
	}

	// Center content vertically in the plot area so whitespace is
	// distributed evenly above and below, rather than clustering
	// bars at the top with all whitespace at the bottom.
	totalSpacing := float64(numRows-1) * tc.config.RowSpacing
	totalContentHeight := float64(numRows)*tc.config.RowHeight + totalSpacing
	if totalContentHeight < plotArea.H {
		verticalOffset := (plotArea.H - totalContentHeight) / 2
		plotArea.Y += verticalOffset
		plotArea.H = totalContentHeight
	}
	return numRows, overflowCount
}

// fitPlannedLabels checks each wrapped label against the room its row really
// has and re-plans labels on one line where it has none.
func (tc *TimelineChart) fitPlannedLabels(data TimelineData, rowAssignments []int, dateRange timelineRange, plotArea Rect, plotTop, timeAxisY, bandH float64, numRows int) {
	style := tc.builder.StyleGuide()
	lineH := tc.labelLineHeight(tc.labelFontSize)
	barTop := func(row int) float64 {
		return plotArea.Y + float64(row)*(tc.config.RowHeight+tc.config.RowSpacing) + (tc.config.RowHeight-tc.config.BarHeight)/2
	}
	descH := 0.0
	if tc.showDescriptions {
		descH = style.Typography.SizeBody*4*style.Typography.LineHeight + style.Spacing.XS
	}
	rowHasBelow := map[int]bool{}
	for i, p := range tc.labelPlans {
		if p.below {
			rowHasBelow[rowAssignments[i]] = true
		}
	}
	room := func(row int, below bool) int {
		if row < 0 {
			return 2 // the marker band reserves its own label lines
		}
		var free float64
		switch {
		case !below && row == 0:
			free = barTop(0) - plotTop
		case !below:
			free = barTop(row) - (barTop(row-1) + tc.config.BarHeight) - descH
			if rowHasBelow[row-1] {
				free /= 2
			}
		case row >= numRows-1:
			free = (timeAxisY - bandH) - (barTop(row) + tc.config.BarHeight) - descH
		default:
			free = (barTop(row+1) - (barTop(row) + tc.config.BarHeight) - descH) / 2
		}
		return int((free - style.Spacing.XS) / lineH)
	}
	for i, p := range tc.labelPlans {
		if row := rowAssignments[i]; len(p.lines) > max(room(row, p.below), 1) {
			tc.labelPlans, tc.labelFontSize = tc.planEventLabels(data.Activities, rowAssignments, dateRange, plotArea, room)
			break
		}
	}
	tc.reportShortenedLabels(data.Activities, tc.labelPlans, tc.labelFontSize)
	// A staggered label shares the strip under the bars with the
	// descriptions, so every description of a row starts below the
	// row's tallest staggered label.
	tc.rowLabelBelow = map[int]float64{}
	lineH = tc.labelLineHeight(tc.labelFontSize)
	for i, p := range tc.labelPlans {
		if row := rowAssignments[i]; p.below && row >= 0 {
			tc.rowLabelBelow[row] = math.Max(tc.rowLabelBelow[row], float64(len(p.lines))*lineH+style.Spacing.XS)
		}
	}
}

// drawOverflowIndicator notes how many events were capped for lack of room.
func (tc *TimelineChart) drawOverflowIndicator(overflowCount int, plotArea Rect) {
	b := tc.builder
	style := b.StyleGuide()
	overflowText := fmt.Sprintf("+%d more event", overflowCount)
	if overflowCount > 1 {
		overflowText += "s"
	}
	b.Push()
	b.SetFontSize(style.Typography.SizeSmall)
	b.SetFontWeight(style.Typography.WeightMedium)
	b.SetTextColor(style.Palette.TextSecondary)
	// Place the overflow indicator just below the last visible row.
	overflowY := plotArea.Y + plotArea.H + style.Spacing.XS
	b.DrawText(overflowText, plotArea.X+plotArea.W/2, overflowY, TextAlignCenter, TextBaselineTop)
	b.Pop()

	b.AddFinding(Finding{
		Code:     FindingOverflowSuppressed,
		Message:  fmt.Sprintf("timeline: %d events hidden — canvas too small to display all activities", overflowCount),
		Severity: "warning",
		Fix: &FixSuggestion{
			Kind:   FixKindReduceItems,
			Params: map[string]any{"hidden_count": overflowCount, "diagram_type": "timeline"},
		},
	})
}

// drawHeaderFooter draws the title block and the footnote.
func (tc *TimelineChart) drawHeaderFooter(data TimelineData, headerHeight, footerHeight float64) {
	b := tc.builder
	// Draw title
	if tc.config.ShowTitle && data.Title != "" {
		titleConfig := DefaultTitleConfig()
		titleConfig.Text = data.Title
		titleConfig.Subtitle = data.Subtitle
		title := NewTitle(b, titleConfig)
		title.Draw(Rect{X: 0, Y: 0, W: tc.config.Width, H: headerHeight + tc.config.MarginTop})
	}

	// Draw footnote
	if data.Footnote != "" {
		footnoteConfig := DefaultFootnoteConfig()
		footnoteConfig.Text = data.Footnote
		footnote := NewFootnote(b, footnoteConfig)
		footnote.Draw(Rect{
			X: 0,
			Y: tc.config.Height - footerHeight,
			W: tc.config.Width,
			H: footerHeight,
		})
	}
}

// assignRows assigns row numbers to activities, avoiding overlap.
func (tc *TimelineChart) assignRows(activities []TimelineActivity, dateRange timelineRange, plotArea Rect) []int {
	rows := make([]int, len(activities))
	rowEndTimes := make([]time.Time, 0) // tracks when each row becomes free

	// Sort activities by start date for consistent assignment
	indices := make([]int, len(activities))
	for i := range indices {
		indices[i] = i
	}
	slices.SortFunc(indices, func(a, b int) int {
		aa, ab := activities[a], activities[b]
		startA := aa.StartDate
		if aa.Type == TimelineActivityTypeMilestone {
			startA = aa.Date
		}
		startB := ab.StartDate
		if ab.Type == TimelineActivityTypeMilestone {
			startB = ab.Date
		}
		return startA.Compare(startB)
	})

	for _, idx := range indices {
		activity := activities[idx]

		// Milestones on the marker band take no activity row.
		if tc.milestoneBand && activity.Type == TimelineActivityTypeMilestone {
			rows[idx] = timelineBandRow
			continue
		}

		// If row is pre-assigned, use it
		if activity.Row >= 0 {
			rows[idx] = activity.Row
			// Extend rowEndTimes if needed
			for len(rowEndTimes) <= activity.Row {
				rowEndTimes = append(rowEndTimes, time.Time{})
			}
			if activity.Type == TimelineActivityTypeMilestone {
				if activity.Date.After(rowEndTimes[activity.Row]) {
					rowEndTimes[activity.Row] = activity.Date.Add(time.Hour)
				}
			} else if activity.EndDate.After(rowEndTimes[activity.Row]) {
				rowEndTimes[activity.Row] = activity.EndDate
			}
			continue
		}

		// Find a free row
		var actStart, actEnd time.Time
		if activity.Type == TimelineActivityTypeMilestone {
			actStart = activity.Date
			actEnd = activity.Date.Add(time.Hour) // Milestones have minimal width
		} else {
			actStart = activity.StartDate
			actEnd = activity.EndDate
		}

		assignedRow := -1
		for r, endTime := range rowEndTimes {
			if endTime.IsZero() || actStart.After(endTime) || actStart.Equal(endTime) {
				assignedRow = r
				break
			}
		}

		if assignedRow == -1 {
			assignedRow = len(rowEndTimes)
			rowEndTimes = append(rowEndTimes, time.Time{})
		}

		rows[idx] = assignedRow
		rowEndTimes[assignedRow] = actEnd
	}

	return rows
}

// drawActivityBar draws an activity bar.
// labelBudget is the horizontal space allocated per activity for label sizing.
// labelBelow overrides the label position to "below" when staggering is needed
// to prevent horizontal overlap with adjacent activities on the same row.
func (tc *TimelineChart) drawActivityBar(activity TimelineActivity, index, row int, dateRange timelineRange, plotArea Rect, labelBudget float64, labelBelow bool) {
	b := tc.builder

	// Calculate position
	startX, barWidth := tc.barSpan(activity, dateRange, plotArea)

	rowY := plotArea.Y + float64(row)*(tc.config.RowHeight+tc.config.RowSpacing)
	barY := rowY + (tc.config.RowHeight-tc.config.BarHeight)/2

	// One fill for every bar (an item's own color wins).
	fillColor := tc.config.ActivityFillColor
	if activity.Color != nil {
		fillColor = *activity.Color
	}

	rect := Rect{
		X: startX,
		Y: barY,
		W: barWidth,
		H: tc.config.BarHeight,
	}

	// Flat, unoutlined bar, inset so back-to-back phases of one colour stay
	// distinguishable (the gap shows whatever is behind the diagram).
	const inset = 1.5
	drawn := rect
	if drawn.W > 6*inset {
		drawn.X += inset
		drawn.W -= 2 * inset
	}
	b.Push()
	b.SetFillColor(fillColor)
	b.SetStrokeWidth(0)
	b.DrawRect(drawn)
	b.Pop()

	// Draw progress if enabled
	if tc.config.ShowProgress && activity.Progress > 0 {
		progressWidth := barWidth * (activity.Progress / 100.0)
		progressRect := Rect{
			X: startX,
			Y: barY,
			W: progressWidth,
			H: tc.config.BarHeight,
		}
		b.Push()
		b.SetFillColor(tc.config.ProgressColor)
		b.SetStrokeWidth(0)
		b.DrawRect(progressRect)
		b.Pop()
	}

	// Draw icon inside the bar (left side) if present.
	if activity.Icon != "" {
		tc.drawTimelineIcon(activity.Icon, activity.Label, fillColor,
			startX+tc.config.BarHeight/2, barY+tc.config.BarHeight/2,
			tc.config.BarHeight*0.4)
	}

	// Draw label
	labelBelowHeight := 0.0
	if p, ok := tc.labelPlans[index]; ok {
		tc.drawPlannedLabel(p, rect.Y, rect.Y+rect.H)
		labelBelowHeight = tc.rowLabelBelow[row]
	} else if tc.config.ShowLabels && activity.Label != "" {
		labelBelowHeight = tc.drawActivityLabel(activity.Label, rect, row, plotArea, fillColor, labelBudget, labelBelow)
	}

	// Draw description below the bar (if present and space permits).
	// Descriptions are disabled by Draw() when vertical space is too tight
	// (e.g., narrow two-column placeholders) to prevent illegible text.
	if tc.showDescriptions && activity.Description != "" {
		// The description wraps in the slot between the neighbouring
		// described bars, not in the label's budget.
		descRect := rect
		if span, ok := tc.descSpans[index]; ok {
			descRect.X, descRect.W = span[0], span[1]
		}
		tc.drawActivityDescription(activity.Description, descRect, labelBelowHeight)
	}
}

// drawActivityLabel draws the label for an activity.
// labelBudget is the horizontal space allocated per activity for label sizing.
// labelBelow overrides the label position to "below" when staggering is needed
// to prevent horizontal overlap with adjacent activities on the same row.
func (tc *TimelineChart) drawActivityLabel(label string, barRect Rect, row int, plotArea Rect, bgColor Color, labelBudget float64, labelBelow bool) float64 {
	b := tc.builder
	style := b.StyleGuide()

	b.Push()
	b.SetFontWeight(style.Typography.WeightMedium)

	// Compute available width for the label.
	availW := barRect.W
	if labelBudget > availW {
		availW = labelBudget
	}
	maxLabelW := availW * 0.85

	// Use shared LabelFitStrategy for consistent sizing across diagram types.
	fit := tc.fitEventLabel(label, maxLabelW)
	tc.applyUniformLabelSize(&fit, label, maxLabelW)
	displayLabel := fit.DisplayText

	labelY := barRect.Y + barRect.H/2

	// Determine effective position, applying stagger override.
	pos := tc.config.LabelPosition
	if labelBelow && (pos == "" || pos == "inside" || pos == "above") {
		pos = "below"
	}

	switch pos {
	case "inside":
		b.SetTextColor(style.Palette.TextPrimary)
		labelX := clampCenterLabelX(b, displayLabel, barRect.X+barRect.W/2, plotArea)
		b.DrawText(displayLabel, labelX, barRect.Y-style.Spacing.XS, TextAlignCenter, TextBaselineBottom)

	case "right":
		// Draw to the right of the bar; budget is the remaining width.
		rightBudget := (plotArea.X + plotArea.W) - (barRect.X + barRect.W + style.Spacing.SM)
		if rightBudget > 0 {
			rFit := tc.fitEventLabel(label, rightBudget*0.95)
			tc.applyUniformLabelSize(&rFit, label, rightBudget*0.95)
			displayLabel = rFit.DisplayText
		}
		labelX := barRect.X + barRect.W + style.Spacing.SM
		b.DrawText(displayLabel, labelX, labelY, TextAlignLeft, TextBaselineMiddle)

	case "above":
		b.SetTextColor(style.Palette.TextPrimary)
		labelX := clampCenterLabelX(b, displayLabel, barRect.X+barRect.W/2, plotArea)
		labelY = barRect.Y - style.Spacing.XS
		b.DrawText(displayLabel, labelX, labelY, TextAlignCenter, TextBaselineBottom)

	case "below":
		labelX := clampCenterLabelX(b, displayLabel, barRect.X+barRect.W/2, plotArea)
		labelY = barRect.Y + barRect.H + style.Spacing.XS
		b.DrawText(displayLabel, labelX, labelY, TextAlignCenter, TextBaselineTop)

	default: // "left"
		// Draw to the left of the bar (in margin)
		leftBudget := barRect.X - plotArea.X
		if leftBudget > 0 {
			lFit := tc.fitEventLabel(label, leftBudget*0.95)
			tc.applyUniformLabelSize(&lFit, label, leftBudget*0.95)
			displayLabel = lFit.DisplayText
		}
		labelX := plotArea.X - style.Spacing.SM
		b.DrawText(displayLabel, labelX, labelY, TextAlignRight, TextBaselineMiddle)
	}

	b.Pop()
	if pos == "below" {
		return fit.FontSize*style.Typography.LineHeight + style.Spacing.XS
	}
	return 0
}

// drawActivityDescription draws the description text below an activity bar,
// wrapped in the horizontal span of slot and starting labelBelowHeight under
// the bar.
func (tc *TimelineChart) drawActivityDescription(desc string, slot Rect, labelBelowHeight float64) {
	b := tc.builder
	style := b.StyleGuide()

	b.Push()
	maxDescW := slot.W * 0.95

	// Use shared LabelFitStrategy for consistent sizing across diagram types.
	// Descriptions use SizeBody with wrapping for readability.
	strat := DescriptionLabelFit(style.Typography)
	descH := strat.PreferredSize*float64(strat.MaxLines)*style.Typography.LineHeight + style.Spacing.XS
	fit := strat.Fit(b, desc, maxDescW, descH)

	b.SetFontSize(fit.FontSize)
	b.SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextSecondary)

	descRect := Rect{
		X: slot.X + slot.W/2 - maxDescW/2,
		Y: slot.Y + slot.H + style.Spacing.XS + labelBelowHeight,
		W: maxDescW,
		H: descH,
	}
	b.DrawWrappedText(desc, descRect, AlignTopCenter)
	b.Pop()
}

// computePerActivityBudgets calculates label width budgets for each non-phase
// activity based on actual X-position spacing to neighbors on the same row.
// This prevents labels from being sized wider than the gap between adjacent
// activities, which causes overlap when activities cluster in a narrow date range.
func (tc *TimelineChart) computePerActivityBudgets(activities []TimelineActivity, rowAssignments []int, dateRange timelineRange, plotArea Rect, below map[int]bool) map[int]float64 {
	type actInfo struct {
		idx int
		x   float64 // center X of the activity
	}
	rowActs := make(map[int][]actInfo)

	for i, act := range activities {
		if act.Type == TimelineActivityTypePhase {
			continue
		}
		x := tc.markerCenterX(act, dateRange, plotArea)
		// A staggered milestone label shares its line only with the other
		// labels on that line, so its budget runs to those neighbours.
		lane := rowAssignments[i] * 2
		if act.Type == TimelineActivityTypeMilestone && below[i] {
			lane++
		}
		rowActs[lane] = append(rowActs[lane], actInfo{idx: i, x: x})
	}

	budgets := make(map[int]float64)
	for _, acts := range rowActs {
		if len(acts) == 1 {
			budgets[acts[0].idx] = plotArea.W
			continue
		}
		slices.SortFunc(acts, func(a, b actInfo) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})

		for j, a := range acts {
			var leftGap, rightGap float64
			if j == 0 {
				leftGap = a.x - plotArea.X
			} else {
				leftGap = (a.x - acts[j-1].x) / 2
			}
			if j == len(acts)-1 {
				rightGap = (plotArea.X + plotArea.W) - a.x
			} else {
				rightGap = (acts[j+1].x - a.x) / 2
			}
			budget := leftGap + rightGap
			budgets[a.idx] = budget
		}
	}

	return budgets
}

// computeLabelStagger determines which activities need their labels
// rendered below (instead of above) to prevent horizontal overlap.
// Works for both milestones and activity bars on the same row.
// Returns a map from activity index to true if the label should be below.
func (tc *TimelineChart) computeLabelStagger(activities []TimelineActivity, rowAssignments []int, dateRange timelineRange, plotArea Rect, budgets map[int]float64) map[int]bool {
	result := make(map[int]bool)
	style := tc.builder.StyleGuide()

	// Only stagger for label positions that render above (the default).
	pos := tc.config.LabelPosition
	if pos != "" && pos != "inside" && pos != "above" {
		return result
	}

	// Group all non-phase activity indices by row, sorted by X position.
	type actInfo struct {
		actIdx int
		x      float64
		labelW float64
	}
	rowItems := make(map[int][]actInfo)

	b := tc.builder
	for i, act := range activities {
		if act.Type == TimelineActivityTypePhase {
			continue
		}
		x := tc.markerCenterX(act, dateRange, plotArea)

		// Estimate label width using the per-activity budget. A milestone
		// label is judged at its natural width: squeezing it into a half-gap
		// budget first hid every overlap, so close milestones were never
		// staggered and their labels shrank or truncated instead.
		maxLabelW := budgets[i] * 0.85
		b.Push()
		b.SetFontWeight(style.Typography.WeightMedium)
		var labelW float64
		if act.Type == TimelineActivityTypeMilestone {
			b.SetFontSize(style.Typography.SizeBody)
			labelW, _ = b.MeasureText(act.Label)
		} else {
			fit := DefaultLabelFit(style.Typography).Fit(b, act.Label, maxLabelW, 0)
			labelW, _ = b.MeasureText(fit.DisplayText)
		}
		b.Pop()

		rowItems[rowAssignments[i]] = append(rowItems[rowAssignments[i]], actInfo{
			actIdx: i,
			x:      x,
			labelW: labelW,
		})
	}

	// For each row with multiple items, check for overlaps and stagger.
	for _, items := range rowItems {
		if len(items) < 2 {
			continue
		}
		// Sort by X position.
		slices.SortFunc(items, func(a, b actInfo) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})

		// Check if any consecutive pair overlaps. A label centered at x
		// with width w occupies [x-w/2, x+w/2].
		minGap := style.Spacing.SM
		hasOverlap := false
		for j := 1; j < len(items); j++ {
			prev := items[j-1]
			curr := items[j]
			rightEdgePrev := prev.x + prev.labelW/2
			leftEdgeCurr := curr.x - curr.labelW/2
			if leftEdgeCurr-rightEdgePrev < minGap {
				hasOverlap = true
				break
			}
		}

		// When overlap is detected, alternate every other item below.
		if hasOverlap {
			for j, m := range items {
				if j%2 == 1 {
					result[m.actIdx] = true
				}
			}
		}
	}

	return result
}

// drawMilestone draws a milestone diamond.
// labelBudget is the horizontal space allocated per activity for label sizing.
// labelBelow overrides the label position to "below" when staggering is needed
// to prevent horizontal overlap with adjacent milestones on the same row.
func (tc *TimelineChart) drawMilestone(activity TimelineActivity, index, row int, dateRange timelineRange, plotArea Rect, labelBudget float64, labelBelow bool) {
	b := tc.builder
	style := b.StyleGuide()

	// Calculate position
	x := dateRange.dateToX(activity.Date, plotArea)
	rowY := plotArea.Y + float64(row)*(tc.config.RowHeight+tc.config.RowSpacing)
	y := rowY + tc.config.RowHeight/2

	// Diamond half-size
	halfSize := tc.config.MilestoneSize / 2

	// One milestone color (an item's own color wins).
	fillColor := tc.config.MilestoneFillColor
	if activity.Color != nil {
		fillColor = *activity.Color
	}

	if row == timelineBandRow {
		tc.drawBandMilestone(activity, index, x, fillColor, plotArea, labelBudget, labelBelow)
		return
	}

	// Draw diamond
	points := []Point{
		{X: x, Y: y - halfSize}, // Top
		{X: x + halfSize, Y: y}, // Right
		{X: x, Y: y + halfSize}, // Bottom
		{X: x - halfSize, Y: y}, // Left
	}

	b.Push()
	b.SetFillColor(fillColor)
	b.SetStrokeColor(fillColor.Darken(0.2))
	b.SetStrokeWidth(style.Strokes.WidthNormal)
	b.DrawPolygon(points)
	b.Pop()

	// Draw icon centered on the diamond if present.
	if activity.Icon != "" {
		tc.drawTimelineIcon(activity.Icon, activity.Label, fillColor,
			x, y, halfSize*0.7)
	}

	// Draw label
	if p, ok := tc.labelPlans[index]; ok {
		tc.drawPlannedLabel(p, y-halfSize, y+halfSize)
	} else if tc.config.ShowLabels && activity.Label != "" {
		b.Push()
		b.SetFontWeight(style.Typography.WeightMedium)

		// Use shared LabelFitStrategy for consistent sizing across diagram types.
		maxLabelW := labelBudget * 0.85
		fit := tc.fitEventLabel(activity.Label, maxLabelW)
		tc.applyUniformLabelSize(&fit, activity.Label, maxLabelW)
		displayLabel := fit.DisplayText

		// Determine effective label position. When staggering is active
		// (labelBelow=true), override "inside"/"above" to "below" so
		// adjacent milestones alternate above/below to avoid overlap.
		pos := tc.config.LabelPosition
		if labelBelow && (pos == "inside" || pos == "above" || pos == "") {
			pos = "below"
		}

		switch pos {
		case "inside":
			// Milestones have no interior, so render the label above the
			// diamond (same approach as activity bars with "inside" labels).
			b.SetTextColor(style.Palette.TextPrimary)
			labelY := y - halfSize - style.Spacing.XS
			labelX := clampCenterLabelX(b, displayLabel, x, plotArea)
			b.DrawText(displayLabel, labelX, labelY, TextAlignCenter, TextBaselineBottom)
		case "above":
			labelY := y - halfSize - style.Spacing.XS
			labelX := clampCenterLabelX(b, displayLabel, x, plotArea)
			b.DrawText(displayLabel, labelX, labelY, TextAlignCenter, TextBaselineBottom)
		case "below":
			labelY := y + halfSize + style.Spacing.XS
			labelX := clampCenterLabelX(b, displayLabel, x, plotArea)
			b.DrawText(displayLabel, labelX, labelY, TextAlignCenter, TextBaselineTop)
		case "right":
			labelX := x + halfSize + style.Spacing.SM
			b.DrawText(displayLabel, labelX, y, TextAlignLeft, TextBaselineMiddle)
		default: // "left"
			labelX := plotArea.X - style.Spacing.SM
			b.DrawText(displayLabel, labelX, y, TextAlignRight, TextBaselineMiddle)
		}

		b.Pop()
	}
}

// drawBandMilestone draws a milestone on the marker band between the bars and
// the time axis: the diamond at the top of the band, its label beneath it on
// the first label line, or on the second when labelBelow staggers it away
// from a neighbour. Nothing else is drawn in the band, so neither the diamond
// nor its label can touch a bar.
func (tc *TimelineChart) drawBandMilestone(activity TimelineActivity, index int, x float64, fillColor Color, plotArea Rect, labelBudget float64, labelBelow bool) {
	b := tc.builder
	style := b.StyleGuide()
	half := tc.bandDiamond / 2
	y := tc.bandRect.Y + style.Spacing.SM + half

	b.Push()
	b.SetFillColor(fillColor)
	b.SetStrokeWidth(0)
	b.DrawPolygon([]Point{{X: x, Y: y - half}, {X: x + half, Y: y}, {X: x, Y: y + half}, {X: x - half, Y: y}})
	b.Pop()

	if p, ok := tc.labelPlans[index]; ok {
		// Both band lanes hang under the diamond: the second starts below
		// the tallest label of the first.
		top := y + half
		if p.below {
			top += float64(tc.bandLines) * tc.bandLabelLine
		}
		p.below = true
		tc.drawPlannedLabel(p, top, top)
		return
	}
	if !tc.config.ShowLabels || activity.Label == "" {
		return
	}
	b.Push()
	b.SetFontWeight(style.Typography.WeightMedium)
	b.SetTextColor(style.Palette.TextPrimary)
	fit := tc.fitEventLabel(activity.Label, labelBudget*0.85)
	tc.applyUniformLabelSize(&fit, activity.Label, labelBudget*0.85)
	labelY := y + half + style.Spacing.XS
	if labelBelow {
		labelY += tc.bandLabelLine
	}
	labelX := clampCenterLabelX(b, fit.DisplayText, x, plotArea)
	b.DrawText(fit.DisplayText, labelX, labelY, TextAlignCenter, TextBaselineTop)
	b.Pop()
}

// uniformLabelSize returns the one font size all event labels share: the
// smallest size any of them needs within its own budget (the same budget the
// draw functions fit against). 0 when no label is drawn.
func (tc *TimelineChart) uniformLabelSize(activities []TimelineActivity, budgets map[int]float64, dateRange timelineRange, plotArea Rect) float64 {
	if !tc.config.ShowLabels {
		return 0
	}
	b := tc.builder
	style := b.StyleGuide()
	size := 0.0
	for i, act := range activities {
		if act.Type == TimelineActivityTypePhase || act.Label == "" {
			continue
		}
		avail := budgets[i]
		if avail <= 0 {
			avail = plotArea.W
		}
		if act.Type != TimelineActivityTypeMilestone {
			_, barW := tc.barSpan(act, dateRange, plotArea)
			avail = math.Max(avail, barW)
		}
		// The shrink step of LabelFitStrategy.Fit, without its truncation
		// finding: this only measures.
		strat := DefaultLabelFit(style.Typography)
		minSize := strat.effectiveMinSize(b)
		maxW := math.Max(avail*0.85, minSize*strat.MinCharWidth)
		b.Push()
		b.SetFontWeight(style.Typography.WeightMedium)
		fs := b.ClampFontSize(act.Label, maxW, strat.PreferredSize, minSize)
		b.Pop()
		if size == 0 || fs < size {
			size = fs
		}
	}
	// One cramped label must not take every label down to the 7pt fit
	// floor: below the small size the cramped label is shortened instead.
	if size > 0 && size < style.Typography.SizeSmall {
		size = math.Min(style.Typography.SizeSmall, style.Typography.SizeBody)
	}
	return size
}

// applyUniformLabelSize redraws a fitted label at the shared label size. A
// label that needed less than the shared size to fit is shortened at the
// shared size instead (its budget is unchanged, so it cannot reach a
// neighbour).
func (tc *TimelineChart) applyUniformLabelSize(fit *LabelFitResult, label string, maxW float64) {
	size := tc.labelFontSize
	if size <= 0 || fit.FontSize == size {
		return
	}
	b := tc.builder
	raised := fit.FontSize < size
	fit.FontSize = size
	b.SetFontSize(size)
	if !raised {
		return
	}
	maxW = math.Max(maxW, size*DefaultLabelFit(b.StyleGuide().Typography).MinCharWidth)
	shortened := b.TruncateToWidth(label, maxW)
	if shortened != label && fit.DisplayText == label {
		b.AddFinding(Finding{
			Code:     FindingLabelTruncated,
			Message:  fmt.Sprintf("timeline label truncated at the shared %.1fpt label size — original %d chars", size, len([]rune(label))),
			Severity: core.SeverityShrinkOrSplit,
			Fix: &FixSuggestion{
				Kind:   FixKindTruncateOrSplit,
				Params: map[string]any{"original": label, "truncated": shortened, "font_size": size},
			},
		})
	}
	fit.DisplayText = shortened
}

// drawTimelineIcon draws an icon image at the given center position.
// Loadable icons (URL, data URI, inline SVG, file path, bundled name) are
// rasterized. If the icon string is empty or not loadable, no fallback is
// drawn — the underlying bar/diamond shape serves as the visual marker.
func (tc *TimelineChart) drawTimelineIcon(icon, label string, accent Color, cx, cy, size float64) {
	b := tc.builder
	if size < 6 {
		return // too small to be legible
	}

	if ClassifyIcon(icon) == IconKindEmpty {
		return
	}
	if img := LoadIcon(icon, int(size*2)); img != nil {
		r := Rect{
			X: cx - size/2,
			Y: cy - size/2,
			W: size,
			H: size,
		}
		b.DrawImage(img, r)
	}
}

// clampCenterLabelX adjusts a center-aligned label's X position so the text
// stays within the plotArea bounds. Without this, labels near the left or right
// edge of the timeline can be clipped by the SVG viewport.
func clampCenterLabelX(b *SVGBuilder, text string, x float64, plotArea Rect) float64 {
	w, _ := b.MeasureText(text)
	halfW := w / 2
	minX := plotArea.X + halfW
	maxX := plotArea.X + plotArea.W - halfW
	if x < minX {
		return minX
	}
	if x > maxX {
		return maxX
	}
	return x
}

// drawPhase draws a phase background band.
func (tc *TimelineChart) drawPhase(activity TimelineActivity, dateRange timelineRange, plotArea Rect) {
	b := tc.builder
	style := b.StyleGuide()

	// Calculate position
	startX := dateRange.dateToX(activity.StartDate, plotArea)
	endX := dateRange.dateToX(activity.EndDate, plotArea)
	width := endX - startX

	// Every phase band in the same accent tint (an item's own color wins).
	accentColor := tc.config.ActivityFillColor
	fillColor := tc.config.PhaseFillColor
	if activity.Color != nil {
		fillColor = activity.Color.WithAlpha(0.2)
	}

	rect := Rect{
		X: startX,
		Y: plotArea.Y,
		W: width,
		H: plotArea.H,
	}

	// Draw phase background
	b.Push()
	b.SetFillColor(fillColor)
	b.SetStrokeWidth(0)
	b.DrawRect(rect)
	b.Pop()

	// Draw phase label at top, wrapping within the phase band width.
	// Use SM padding per side (instead of XS) so adjacent phase labels
	// have a visible gap even when SVG renderers use wider font metrics
	// than Go's text measurement.
	if activity.Label != "" {
		hPad := style.Spacing.SM // per-side horizontal padding
		labelW := width - 2*hPad
		if labelW >= style.Typography.SizeBody*2 { // skip if phase too narrow
			b.Push()
			b.SetFontSize(style.Typography.SizeBody)
			b.SetFontWeight(style.Typography.WeightBold)
			// Use the accent color (darkened) for phase label text for theme consistency
			b.SetTextColor(accentColor.Darken(0.3))
			if activity.Color != nil {
				b.SetTextColor(activity.Color.Darken(0.3))
			}
			labelRect := Rect{
				X: startX + hPad,
				Y: plotArea.Y + style.Spacing.SM,
				W: labelW,
				H: style.Typography.SizeBody * 3, // allow up to ~2 lines
			}
			b.DrawWrappedText(activity.Label, labelRect, AlignTopCenter)
			b.Pop()
		}
	}
}

// timelineHasDescriptions reports whether any non-phase activity carries a
// description.
func timelineHasDescriptions(activities []TimelineActivity) bool {
	for _, act := range activities {
		if act.Description != "" && act.Type != TimelineActivityTypePhase {
			return true
		}
	}
	return false
}

// timelineHasBandMilestones reports whether milestones move to a marker band
// of their own: when there are bars to collide with. A milestone-only timeline
// keeps them on the rows.
func timelineHasBandMilestones(activities []TimelineActivity) bool {
	hasBars, hasMilestones := false, false
	for _, act := range activities {
		switch act.Type {
		case TimelineActivityTypeMilestone:
			hasMilestones = true
		case TimelineActivityTypePhase:
		default:
			hasBars = true
		}
	}
	return hasBars && hasMilestones
}

// timelineActivityDates collects the dates of the activities.
func timelineActivityDates(activities []TimelineActivity) []time.Time {
	var dates []time.Time
	for _, activity := range activities {
		if !activity.Date.IsZero() {
			dates = append(dates, activity.Date)
		}
		if !activity.StartDate.IsZero() {
			dates = append(dates, activity.StartDate)
		}
	}
	return dates
}

// drawActivities draws the phases (background), the today line and then the
// activities, skipping the rows that overflowed.
func (tc *TimelineChart) drawActivities(data TimelineData, rowAssignments []int, activityBudgets map[int]float64, labelBelow map[int]bool, dateRange timelineRange, plotArea Rect, numRows int) {
	// Draw phases first (background)
	for _, activity := range data.Activities {
		if activity.Type == TimelineActivityTypePhase {
			tc.drawPhase(activity, dateRange, plotArea)
		}
	}

	// Draw today line if enabled (meaningless against placeholder dates)
	if data.ShowToday && !data.SyntheticDates {
		tc.drawTodayLine(data.TodayLabel, dateRange, plotArea)
	}

	// Draw activities (skip overflow rows)
	for i, activity := range data.Activities {
		if activity.Type != TimelineActivityTypePhase {
			row := rowAssignments[i]
			if row >= numRows {
				continue // skip activities in overflow rows
			}
			labelBudget := activityBudgets[i]
			if labelBudget <= 0 {
				labelBudget = plotArea.W
			}
			if activity.Type == TimelineActivityTypeMilestone {
				tc.drawMilestone(activity, i, row, dateRange, plotArea, labelBudget, labelBelow[i])
			} else {
				tc.drawActivityBar(activity, i, row, dateRange, plotArea, labelBudget, labelBelow[i])
			}
		}
	}
}
