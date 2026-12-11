package svggen

import (
	"fmt"
	"strings"
	"time"
)

// =============================================================================
// Timeline Diagram Type (for Registry)
// =============================================================================

// Timeline implements the Diagram interface for timeline diagrams.
type Timeline struct{ BaseDiagram }

// Validate checks that the request data is valid for timeline diagrams.
func (d *Timeline) Validate(req *RequestEnvelope) error {
	if req.Data == nil {
		return fmt.Errorf("timeline requires data. Expected format: {\"activities\": [{\"name\": \"Phase 1\", \"start\": \"2024-01\", \"end\": \"2024-03\"}]}")
	}

	// Accept "events" as alias for "activities"
	if _, hasEvents := req.Data["events"]; hasEvents {
		if _, hasActivities := req.Data["activities"]; !hasActivities {
			req.Data["activities"] = req.Data["events"]
		}
	}

	// Check that at least one of the known activity keys exists
	// Use toAnySlice to handle both []any and []map[string]any
	_, hasActivities := toAnySlice(req.Data["activities"])
	_, hasItems := toAnySlice(req.Data["items"])
	_, hasPhases := toAnySlice(req.Data["phases"])
	_, hasMilestones := toAnySlice(req.Data["milestones"])
	if !hasActivities && !hasItems && !hasPhases && !hasMilestones {
		return fmt.Errorf("timeline requires 'activities', 'events', 'items', 'phases', or 'milestones' in data. Expected: {\"activities\": [{\"name\": \"Phase 1\", \"start\": \"2024-01\", \"end\": \"2024-03\"}]} or {\"milestones\": [{\"name\": \"Launch\", \"date\": \"2024-06\"}]}")
	}
	return validateTimelineDates(req.Data)
}

// validateTimelineDates rejects explicit start/end dates that do not parse
// (they were silently dropped and the bar drawn from a zero date) and an end
// before its start (drawn off-canvas). Descriptive text in "date" and dateless
// entries stay allowed: they are auto-spaced (go-slide-creator-csclk.9).
func validateTimelineDates(data map[string]any) error {
	for _, key := range []string{"activities", "items", "phases", "milestones"} {
		entries, ok := toAnySlice(data[key])
		if !ok {
			continue
		}
		for i, raw := range entries {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			what := fmt.Sprintf("timeline %s %d", key, i+1)
			startKey, start, err := ganttDateField(entry, what, "start_date", "start")
			if err != nil {
				return err
			}
			endKey, end, err := ganttDateField(entry, what, "end_date", "end")
			if err != nil {
				return err
			}
			if endKey != "" && startKey == "" {
				if _, hasDate := entry["date"]; !hasDate {
					return fmt.Errorf("%s has %s but no start_date", what, endKey)
				}
			}
			if startKey != "" && endKey != "" && end.Before(start) {
				return fmt.Errorf("%s %s is before %s", what, endKey, startKey)
			}
		}
	}
	return nil
}

// Render generates an SVG document from the request envelope.
func (d *Timeline) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder renders the diagram and returns both the builder and SVG document.
// This allows callers to generate PNG/PDF output from the same builder.
func (d *Timeline) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelperDimensions(req, 800, 400, func(builder *SVGBuilder, req *RequestEnvelope) error {
		// Dense date labels and task bars need compact typography
		builder.StyleGuide().Typography = CompactTypography().ScaleForDimensions(builder.Width(), builder.Height())

		data, err := parseTimelineData(req)
		if err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultTimelineConfig(width, height)

		// Apply custom settings from data
		if showToday, ok := req.Data["show_today"].(bool); ok {
			data.ShowToday = showToday
		}
		if todayLabel, ok := req.Data["today_label"].(string); ok {
			data.TodayLabel = todayLabel
		}
		if timeUnit, ok := req.Data["time_unit"].(string); ok {
			data.TimeUnit = timeUnit
		}
		if showProgress, ok := req.Data["show_progress"].(bool); ok {
			config.ShowProgress = showProgress
		}
		if showLabels, ok := req.Data["show_labels"].(bool); ok {
			config.ShowLabels = showLabels
		}
		if labelPos, ok := req.Data["label_position"].(string); ok {
			config.LabelPosition = labelPos
			config.LegacyLayout = true
		}
		if !NewTimelineChart(builder, config).timelineNeedsLegacy(data) {
			// The track sets every text at the slide's body size or above.
			assumeSlidePlacement(builder, req)
		}

		chart := NewTimelineChart(builder, config)
		if err := chart.Draw(data); err != nil {
			return err
		}
		return nil
	})
}

// parseTimelineData parses the request data into TimelineData.
func parseTimelineData(req *RequestEnvelope) (TimelineData, error) {
	if err := validateTimelineDates(req.Data); err != nil {
		return TimelineData{}, err
	}
	data := TimelineData{
		Title:    req.Title,
		Subtitle: req.Subtitle,
	}

	// Parse activities - also handle "items" and "phases" as aliases
	// Use toAnySlice to handle both []any and []map[string]any
	activitiesKey := "activities"
	activitiesRaw, ok := toAnySlice(req.Data["activities"])
	if events, isEvents := toAnySlice(req.Data["events"]); ok && isEvents && len(events) == len(activitiesRaw) {
		activitiesKey = "events" // Validate copies the "events" alias onto "activities"
	}
	if !ok {
		// Try "items" as an alias (markdown format uses items)
		activitiesKey = "items"
		activitiesRaw, ok = toAnySlice(req.Data["items"])
	}
	if !ok {
		// Try "phases" as an alias (common in generated/user data)
		activitiesKey = "phases"
		activitiesRaw, ok = toAnySlice(req.Data["phases"])
	}
	if ok {
		data.Activities = make([]TimelineActivity, 0, len(activitiesRaw))
		for i, aRaw := range activitiesRaw {
			activity := parseTimelineActivity(aRaw, i)
			activity.field = fmt.Sprintf("data.%s[%d]", activitiesKey, i)
			data.Activities = append(data.Activities, activity)
			data.InvalidDates = appendInvalidTimelineDate(data.InvalidDates, aRaw, activity, fmt.Sprintf("items[%d]", i))
		}
	}

	// Parse milestones (convenience alias)
	if milestonesRaw, ok := toAnySlice(req.Data["milestones"]); ok {
		for i, mRaw := range milestonesRaw {
			activity := parseTimelineActivity(mRaw, len(data.Activities)+i)
			activity.Type = TimelineActivityTypeMilestone
			activity.field = fmt.Sprintf("data.milestones[%d]", i)
			data.Activities = append(data.Activities, activity)
			data.InvalidDates = appendInvalidTimelineDate(data.InvalidDates, mRaw, activity, fmt.Sprintf("milestones[%d]", i))
		}
	}

	// Parse footnote
	if footnote, ok := req.Data["footnote"].(string); ok {
		data.Footnote = footnote
	}

	// Parse date range overrides
	if startStr, ok := req.Data["start_date"].(string); ok {
		if t, err := parseDate(startStr); err == nil {
			data.StartDate = t
		}
	}
	if endStr, ok := req.Data["end_date"].(string); ok {
		if t, err := parseDate(endStr); err == nil {
			data.EndDate = t
		}
	}

	// Auto-assign evenly spaced dates to dateless activities so they
	// render in a readable horizontal layout instead of collapsing to
	// a single point. This handles the common pattern where milestones
	// use descriptive text in the "date" field rather than real dates.
	data.SyntheticDates = len(data.Activities) > 0
	for _, act := range data.Activities {
		if hasDate(act) {
			data.SyntheticDates = false
			break
		}
	}
	data.Activities = autoAssignDatelessActivities(data.Activities)

	return data, nil
}

// appendInvalidTimelineDate records an authored "date" string that neither
// parsed nor became the item's label.
func appendInvalidTimelineDate(invalid []string, raw any, act TimelineActivity, where string) []string {
	m, ok := raw.(map[string]any)
	if !ok {
		return invalid
	}
	dateStr, ok := m["date"].(string)
	if !ok || strings.TrimSpace(dateStr) == "" || act.Label == dateStr {
		return invalid
	}
	if _, _, err := parseDateRange(dateStr); err == nil {
		return invalid
	}
	return append(invalid, fmt.Sprintf("%s.date %q", where, dateStr))
}

// timelineItemSchema is the data contract of one timeline activity or
// milestone: the keys parseTimelineActivity reads. An item may also be a
// plain string (its label).
func timelineItemSchema(desc string) *DataSchema {
	return ArrayDataSchema(desc, ObjectDataSchema("A timeline item, or a plain string label", map[string]*DataSchema{
		"id":          StringDataSchema("Item id"),
		"label":       StringDataSchema("Item label (aliases: title, name, event)"),
		"title":       StringDataSchema("Alias for label"),
		"name":        StringDataSchema("Alias for label"),
		"event":       StringDataSchema("Alias for label"),
		"description": StringDataSchema("Detail line under the label"),
		"icon":        StringDataSchema("Icon name"),
		"type":        EnumDataSchema("Item kind", string(TimelineActivityTypeActivity), string(TimelineActivityTypeMilestone)),
		"color":       StringDataSchema("Hex color override"),
		"row":         NumberDataSchema("Row index (default: auto)"),
		"progress":    NumberDataSchema("Completion 0-100"),
		"start_date":  StringDataSchema("Start date, e.g. \"2024-01\" (alias: start)"),
		"start":       StringDataSchema("Alias for start_date"),
		"end_date":    StringDataSchema("End date (alias: end)"),
		"end":         StringDataSchema("Alias for end_date"),
		"date":        StringDataSchema("Point date or date range (\"Mar 2026\"); undated text becomes the label"),
	}, nil), 0)
}

// DataSchema returns the data contract for timeline diagrams.
func (d *Timeline) DataSchema() *DataSchema {
	return diagramDataSchema("Timeline of activities and milestones", map[string]*DataSchema{
		"activities":     timelineItemSchema("Activities (bars or points)"),
		"events":         timelineItemSchema("Alias for activities"),
		"items":          timelineItemSchema("Alias for activities"),
		"phases":         timelineItemSchema("Alias for activities"),
		"milestones":     timelineItemSchema("Milestones (diamonds)"),
		"show_today":     BooleanDataSchema("Draw a today marker"),
		"today_label":    StringDataSchema("Today marker label"),
		"time_unit":      StringDataSchema("Axis unit: day, week, month, quarter, year"),
		"show_progress":  BooleanDataSchema("Shade activity progress"),
		"show_labels":    BooleanDataSchema("Draw item labels"),
		"label_position": StringDataSchema("Label placement; selects the row-and-grid layout instead of the milestone track"),
		"footnote":       StringDataSchema("Footnote text"),
		"start_date":     StringDataSchema("Axis start override"),
		"end_date":       StringDataSchema("Axis end override"),
		// Listed by the capability metadata for the timeline pattern; the
		// svggen renderer does not draw them.
		"date":      ToleratedDataSchema("Not drawn by the svggen timeline"),
		"body":      ToleratedDataSchema("Not drawn by the svggen timeline"),
		"accent":    ToleratedDataSchema("Not drawn by the svggen timeline"),
		"connector": ToleratedDataSchema("Not drawn by the svggen timeline"),
	}, nil)
}

// parseTimelineActivity parses a single activity from map data.
//
//nolint:gocognit,gocyclo // complex chart rendering logic
func parseTimelineActivity(raw any, index int) TimelineActivity {
	activity := TimelineActivity{
		ID:   fmt.Sprintf("activity_%d", index),
		Type: TimelineActivityTypeActivity,
		Row:  -1, // Auto-assign
	}

	switch a := raw.(type) {
	case string:
		// Simple string form - just a label
		activity.Label = a
	case map[string]any:
		if id, ok := a["id"].(string); ok {
			activity.ID = id
		}
		// Handle "label", "title", and "name" aliases
		if label, ok := a["label"].(string); ok {
			activity.Label = label
		} else if title, ok := a["title"].(string); ok {
			activity.Label = title
		} else if name, ok := a["name"].(string); ok {
			activity.Label = name
		} else if event, ok := a["event"].(string); ok {
			activity.Label = event
		}
		if desc, ok := a["description"].(string); ok {
			activity.Description = desc
		}
		if icon, ok := a["icon"].(string); ok {
			activity.Icon = icon
		}
		if typ, ok := a["type"].(string); ok {
			activity.Type = TimelineActivityType(typ)
		}
		if colorStr, ok := a["color"].(string); ok {
			if c, err := ParseColor(colorStr); err == nil {
				activity.Color = &c
			}
		}
		if row, ok := a["row"].(float64); ok {
			activity.Row = int(row)
		}
		if progress, ok := a["progress"].(float64); ok {
			activity.Progress = progress
		}

		// Parse dates — accept both "start_date"/"end_date" and the
		// shorter "start"/"end" aliases used by the gantt format.
		if startStr, ok := a["start_date"].(string); ok {
			if t, err := parseDate(startStr); err == nil {
				activity.StartDate = t
			}
		}
		if activity.StartDate.IsZero() {
			if startStr, ok := a["start"].(string); ok {
				if t, err := parseDate(startStr); err == nil {
					activity.StartDate = t
				}
			}
		}
		if endStr, ok := a["end_date"].(string); ok {
			if t, err := parseDate(endStr); err == nil {
				activity.EndDate = t
			}
		}
		if activity.EndDate.IsZero() {
			if endStr, ok := a["end"].(string); ok {
				if t, err := parseDate(endStr); err == nil {
					activity.EndDate = t
				}
			}
		}
		if dateStr, ok := a["date"].(string); ok {
			if start, end, err := parseDateRange(dateStr); err == nil {
				activity.dateText = dateStr
				activity.dateOnly = activity.StartDate.IsZero() && activity.EndDate.IsZero()
				if start.Equal(end) {
					// Point-in-time date: use as StartDate for
					// activities when no explicit start_date was
					// provided.  This handles the common JSON
					// pattern {"date": "2026-01-01", "end_date":
					// "2026-06-30", "type": "activity"} where
					// "date" is the activity start.  For
					// milestones the Date field is also set.
					activity.Date = start
					if activity.StartDate.IsZero() {
						activity.StartDate = start
					}
				} else {
					// Range date (e.g. "Mar 2026" → Mar 1 to Mar 31):
					// fill in start/end when not already set.
					if activity.StartDate.IsZero() {
						activity.StartDate = start
					}
					if activity.EndDate.IsZero() {
						activity.EndDate = end
					}
					// For milestones, also set Date to the midpoint
					// of the range so they render at the correct
					// X position (milestones use Date, not StartDate).
					if activity.Date.IsZero() {
						mid := start.Add(end.Sub(start) / 2)
						activity.Date = mid
					}
				}
			} else if activity.Label == "" {
				// Date string is not a parseable date — use it as the
				// label. This handles the common pattern where
				// milestones use {"date": "Phase 1: Foundation", "event": "..."}
				// and "date" is really a phase name, not a date.
				activity.Label = dateStr
			}
		}
	}

	return activity
}

// autoAssignDatelessActivities detects activities/milestones with no parseable
// dates and assigns them evenly spaced synthetic dates so the timeline renders
// a clean horizontal layout. If some activities have real dates and others
// don't, the dateless ones are spaced across the existing date range.
func autoAssignDatelessActivities(activities []TimelineActivity) []TimelineActivity {
	// Find which activities are dateless
	var datelessIdx []int
	var minDate, maxDate time.Time
	for i, act := range activities {
		if hasDate(act) {
			d := effectiveDate(act)
			if minDate.IsZero() || d.Before(minDate) {
				minDate = d
			}
			e := effectiveEndDate(act)
			if maxDate.IsZero() || e.After(maxDate) {
				maxDate = e
			}
		} else {
			datelessIdx = append(datelessIdx, i)
		}
	}

	if len(datelessIdx) == 0 {
		return activities
	}

	// If ALL activities are dateless, create a synthetic range
	// spanning one month per activity for readable spacing.
	if minDate.IsZero() {
		minDate = syntheticTimelineEpoch
		maxDate = minDate.AddDate(0, len(datelessIdx), 0)
	}

	// Space dateless activities evenly across the range
	n := len(datelessIdx)
	duration := maxDate.Sub(minDate)
	if duration <= 0 {
		duration = time.Duration(n) * 30 * 24 * time.Hour
		// maxDate not updated here; only duration is needed for spacing below.
	}

	for j, idx := range datelessIdx {
		// Position at (j+1)/(n+1) to avoid placing on exact boundaries
		frac := float64(j+1) / float64(n+1)
		t := minDate.Add(time.Duration(float64(duration) * frac))
		act := &activities[idx]
		act.undated = true
		if act.Type == TimelineActivityTypeMilestone {
			act.Date = t
		} else {
			// For activities, give them a small duration window
			act.StartDate = t
			act.EndDate = t.AddDate(0, 0, 14)
		}
	}

	return activities
}

// hasDate returns true if the activity has any parseable date set.
func hasDate(act TimelineActivity) bool {
	return !act.Date.IsZero() || !act.StartDate.IsZero() || !act.EndDate.IsZero()
}

// effectiveDate returns the earliest date for an activity.
func effectiveDate(act TimelineActivity) time.Time {
	if !act.StartDate.IsZero() {
		return act.StartDate
	}
	return act.Date
}

// effectiveEndDate returns the latest date for an activity.
func effectiveEndDate(act TimelineActivity) time.Time {
	if !act.EndDate.IsZero() {
		return act.EndDate
	}
	if !act.Date.IsZero() {
		return act.Date
	}
	return act.StartDate
}

// =============================================================================
// Convenience Functions
// =============================================================================
