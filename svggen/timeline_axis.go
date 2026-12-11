package svggen

import (
	"fmt"
	"math"
	"time"
)

// drawTimeGrid draws vertical grid lines at time intervals.
func (tc *TimelineChart) drawTimeGrid(dateRange timelineRange, timeUnit string, plotArea Rect) {
	drawTimeGridLines(tc.builder, dateRange, timeUnit, plotArea, tc.config.TimeGridColor)
}

// drawTimeGridLines draws one vertical grid line per time tick across area.
// It is shared by the timeline and gantt charts.
func drawTimeGridLines(b *SVGBuilder, dateRange timelineRange, timeUnit string, area Rect, color Color) {
	style := b.StyleGuide()
	ticks := generateTimeTicks(dateRange, timeUnit)

	b.Push()
	b.SetStrokeColor(color)
	b.SetStrokeWidth(style.Strokes.WidthThin)

	for _, tick := range ticks {
		x := dateRange.dateToX(tick, area)
		b.DrawLine(x, area.Y, x, area.Y+area.H)
	}

	b.Pop()
}

// detectTimeUnit determines the appropriate time unit for the axis.
func detectTimeUnit(dateRange timelineRange) string {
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

// padDateRange widens [minDate, maxDate] by 5% on each side, at least 24h.
func padDateRange(minDate, maxDate time.Time) (time.Time, time.Time) {
	padding := time.Duration(float64(maxDate.Sub(minDate)) * 0.05)
	if padding < 24*time.Hour {
		padding = 24 * time.Hour
	}
	return minDate.Add(-padding), maxDate.Add(padding)
}

// drawTimeAxis draws the time axis with labels.
// activityDates are dates where activities/milestones occur. When label
// thinning is active (labelStep > 1), the axis will prioritise showing
// labels at these dates so the axis aligns with visible chart elements.
//
//nolint:gocognit,gocyclo // complex chart rendering logic
func (tc *TimelineChart) drawTimeAxis(dateRange timelineRange, timeUnit string, axisArea Rect, activityDates []time.Time) {
	b := tc.builder
	style := b.StyleGuide()

	ticks := generateTimeTicks(dateRange, timeUnit)

	// Draw axis line
	b.Push()
	b.SetStrokeColor(style.Palette.TextSecondary)
	b.SetStrokeWidth(style.Strokes.WidthNormal)
	b.DrawLine(axisArea.X, axisArea.Y, axisArea.X+axisArea.W, axisArea.Y)
	b.Pop()

	// Compute label step to prevent overlap on narrow canvases.
	// Measure the widest tick label and compare to available spacing.
	labelStep := 1
	fontSize := style.Typography.SizeSmall
	if len(ticks) >= 2 {
		// Measure widest label
		b.Push()
		b.SetFontSize(fontSize)
		var maxLabelW float64
		for _, tick := range ticks {
			label := formatTickLabel(tick, timeUnit)
			w, _ := b.MeasureText(label)
			if w > maxLabelW {
				maxLabelW = w
			}
		}
		b.Pop()

		// Add padding between labels (1.5x safety factor for font measurement)
		labelWidthWithPad := maxLabelW * 1.5
		// Average spacing between ticks
		avgSpacing := axisArea.W / float64(len(ticks))
		if avgSpacing > 0 && labelWidthWithPad > avgSpacing {
			// Need to thin: show every Nth label so they don't overlap
			labelStep = int(math.Ceil(labelWidthWithPad / avgSpacing))
			if labelStep < 1 {
				labelStep = 1
			}
		}
	}

	// Build the set of labels to show. When labelStep > 1 and we have
	// activity dates, prioritise axis labels at activity-aligned ticks.
	// This ensures milestone/bar dates are always readable on the axis.
	showLabel := make([]bool, len(ticks))

	if labelStep <= 1 {
		// No thinning needed — show all labels
		for i := range showLabel {
			showLabel[i] = true
		}
	} else {
		// Start with the default step-based labels
		for i := range ticks {
			if i%labelStep == 0 {
				showLabel[i] = true
			}
		}

		// Force-show labels at activity-aligned ticks and suppress
		// neighbouring regular labels to prevent overlap.
		if len(activityDates) > 0 {
			activityAligned := make([]bool, len(ticks))
			for i, tick := range ticks {
				for _, ad := range activityDates {
					if tickMatchesTimeUnit(tick, ad, timeUnit) {
						activityAligned[i] = true
						break
					}
				}
			}

			for i := range ticks {
				if !activityAligned[i] || showLabel[i] {
					continue // already shown or not a priority tick
				}
				showLabel[i] = true
				// Suppress the nearest non-activity labels within labelStep
				// distance on each side to make room.
				for delta := 1; delta < labelStep; delta++ {
					if j := i - delta; j >= 0 && showLabel[j] && !activityAligned[j] {
						showLabel[j] = false
					}
					if j := i + delta; j < len(ticks) && showLabel[j] && !activityAligned[j] {
						showLabel[j] = false
					}
				}
			}
		}
	}

	// Draw tick marks and labels
	b.Push()
	b.SetFontSize(fontSize)
	b.SetFontWeight(style.Typography.WeightNormal)

	for i, tick := range ticks {
		x := dateRange.dateToX(tick, Rect{X: axisArea.X, Y: 0, W: axisArea.W, H: 0})

		// Draw tick mark (always)
		b.SetStrokeColor(style.Palette.TextSecondary)
		b.DrawLine(x, axisArea.Y, x, axisArea.Y+6)

		// Draw label based on computed visibility
		if showLabel[i] {
			label := formatTickLabel(tick, timeUnit)
			b.DrawText(label, x, axisArea.Y+style.Spacing.SM, TextAlignCenter, TextBaselineTop)
		}
	}

	b.Pop()
}

// maxTimeAxisTicks bounds the time-axis tick count. An authored time_unit
// (e.g. "day") over a very long range produced one tick per step — millions of
// ticks, seconds of CPU and a multi-megabyte SVG (go-slide-creator-csclk.80).
const maxTimeAxisTicks = 200

// timeUnitApproxDays is the approximate length of one time unit in days.
var timeUnitApproxDays = map[string]float64{
	"day": 1, "week": 7, "month": 30.44, "quarter": 91.31, "year": 365.25,
}

// coarsenTimeUnit returns timeUnit, or the first coarser unit whose tick count
// over dateRange fits maxTimeAxisTicks. When it changes the unit it records a
// chart.tick_thinned finding on b. Ranges too long even for "year" are thinned
// further by generateTimeTicks.
func coarsenTimeUnit(b *SVGBuilder, dateRange timelineRange, timeUnit string) string {
	start, end := dateRange.start, dateRange.end
	if !dateRange.dataStart.IsZero() {
		start, end = dateRange.dataStart, dateRange.dataEnd
	}
	spanDays := end.Sub(start).Hours() / 24
	if end.Year()-start.Year() > 250 {
		// time.Duration saturates at ~292 years; use calendar years.
		spanDays = float64(end.Year()-start.Year()) * 365.25
	}
	order := []string{"day", "week", "month", "quarter", "year"}
	idx := -1
	for i, u := range order {
		if u == timeUnit {
			idx = i
		}
	}
	if idx < 0 {
		// Unknown units advance one day per tick (advanceTimeUnit default).
		if spanDays <= maxTimeAxisTicks {
			return timeUnit
		}
		idx = 0
	}
	chosen := timeUnit
	for i := idx; i < len(order); i++ {
		chosen = order[i]
		if spanDays/timeUnitApproxDays[chosen] <= maxTimeAxisTicks {
			break
		}
	}
	if chosen != timeUnit && b != nil {
		b.AddFinding(Finding{
			Field:    "time_unit",
			Code:     FindingTickThinned,
			Message:  fmt.Sprintf("time_unit %q would draw more than %d axis ticks over this date range; coarsened to %q", timeUnit, maxTimeAxisTicks, chosen),
			Severity: "info",
			Fix: &FixSuggestion{
				Kind:   FixKindReduceItems,
				Params: map[string]any{"requested_time_unit": timeUnit, "applied_time_unit": chosen, "max_ticks": maxTimeAxisTicks},
			},
		})
	}
	return chosen
}

// generateTimeTicks generates tick marks for the time axis.
// Ticks are limited to the unpadded data range so padding doesn't
// introduce extra labels beyond the actual data boundaries.
func generateTimeTicks(dateRange timelineRange, timeUnit string) []time.Time {
	var ticks []time.Time

	// Use the unpadded data range for tick boundaries if available
	tickStart := dateRange.start
	tickEnd := dateRange.end
	if !dateRange.dataStart.IsZero() {
		tickStart = dateRange.dataStart
		tickEnd = dateRange.dataEnd
	}

	// Years per tick: only >1 for a "year" axis whose range still exceeds
	// maxTimeAxisTicks after coarsenTimeUnit.
	yearStride := 1
	if timeUnit == "year" {
		if years := tickEnd.Year() - tickStart.Year() + 1; years > maxTimeAxisTicks {
			yearStride = (years + maxTimeAxisTicks - 1) / maxTimeAxisTicks
		}
	}

	current := roundToTimeUnit(tickStart, timeUnit)
	for current.Before(tickEnd) || current.Equal(tickEnd) {
		if current.After(tickStart) || current.Equal(tickStart) {
			ticks = append(ticks, current)
		}
		if yearStride > 1 {
			current = current.AddDate(yearStride, 0, 0)
			continue
		}
		current = advanceTimeUnit(current, timeUnit)
	}

	return ticks
}

// roundToTimeUnit rounds a time down to the nearest time unit.
func roundToTimeUnit(t time.Time, timeUnit string) time.Time {
	switch timeUnit {
	case "day":
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	case "week":
		// Round to Monday
		weekday := int(t.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		return time.Date(t.Year(), t.Month(), t.Day()-weekday+1, 0, 0, 0, 0, t.Location())
	case "month":
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	case "quarter":
		quarter := (int(t.Month()) - 1) / 3
		return time.Date(t.Year(), time.Month(quarter*3+1), 1, 0, 0, 0, 0, t.Location())
	case "year":
		return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, t.Location())
	default:
		return t
	}
}

// advanceTimeUnit advances a time by one time unit.
func advanceTimeUnit(t time.Time, timeUnit string) time.Time {
	switch timeUnit {
	case "day":
		return t.AddDate(0, 0, 1)
	case "week":
		return t.AddDate(0, 0, 7)
	case "month":
		return t.AddDate(0, 1, 0)
	case "quarter":
		return t.AddDate(0, 3, 0)
	case "year":
		return t.AddDate(1, 0, 0)
	default:
		return t.AddDate(0, 0, 1)
	}
}

// tickMatchesTimeUnit reports whether two times fall in the same time unit.
// For example, with timeUnit "month", two dates in June 2026 match regardless
// of their day values.
func tickMatchesTimeUnit(a, b time.Time, timeUnit string) bool {
	switch timeUnit {
	case "day":
		return a.Year() == b.Year() && a.YearDay() == b.YearDay()
	case "week":
		ay, aw := a.ISOWeek()
		by, bw := b.ISOWeek()
		return ay == by && aw == bw
	case "month":
		return a.Year() == b.Year() && a.Month() == b.Month()
	case "quarter":
		return a.Year() == b.Year() && (int(a.Month())-1)/3 == (int(b.Month())-1)/3
	case "year":
		return a.Year() == b.Year()
	default:
		return a.Equal(b)
	}
}

// formatTickLabel formats a tick mark label.
func formatTickLabel(t time.Time, timeUnit string) string {
	switch timeUnit {
	case "day":
		return t.Format("Jan 2")
	case "week":
		return t.Format("Jan 2")
	case "month":
		return t.Format("Jan '06")
	case "quarter":
		quarter := (int(t.Month())-1)/3 + 1
		return fmt.Sprintf("Q%d '%02d", quarter, t.Year()%100)
	case "year":
		return t.Format("2006")
	default:
		return t.Format("Jan 2")
	}
}
