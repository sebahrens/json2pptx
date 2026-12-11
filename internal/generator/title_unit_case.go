package generator

import "strings"

// Authored case in all-caps titles (go-slide-creator-3rg5f, rq3c7).
//
// Several templates set their titles in capitals (cap="all" in the master's
// titleStyle or the layout's title / subtitle list style). That is a display
// transform: for a number with a unit it changes the meaning ("€2.2m" becomes
// "€2.2M", "6 mo" becomes "6 MO"), so every title and subtitle run pins
// cap="none" and keeps the case it was typed in on every template.

// authoredCaseRuns pins cap="none" on every run that declares no capitalisation
// of its own, so a title or subtitle renders in the case it was authored in
// even when the template's master or layout sets cap="all" or cap="small"
// (go-slide-creator-rq3c7).
func authoredCaseRuns(runs []runXML) []runXML {
	for i := range runs {
		if runs[i].RunProperties == nil {
			runs[i].RunProperties = &runPropertiesXML{Lang: "en-US"}
		}
		if runs[i].RunProperties.Caps == "" {
			runs[i].RunProperties.Caps = "none"
		}
	}
	return runs
}

// isHeadlineShape reports whether a shape is a title or subtitle — the
// placeholders templates set in capitals.
func isHeadlineShape(shape *shapeXML, placeholderID string) bool {
	if isTitleShape(shape) || isTitlePlaceholder(placeholderID) {
		return true
	}
	id := strings.ToLower(strings.TrimSpace(placeholderID))
	if id == "subtitle" || strings.HasPrefix(id, "subtitle_") {
		return true
	}
	ph := shape.NonVisualProperties.NvPr.Placeholder
	return ph != nil && ph.Type == "subTitle"
}
