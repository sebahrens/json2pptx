package generator

import (
	"regexp"
	"strings"
)

// Unit case in all-caps titles (go-slide-creator-3rg5f).
//
// Several templates set their titles in capitals (cap="all" in the master's
// titleStyle or the layout's title / subtitle list style). That is a display
// transform, and for words it changes nothing but the look. For a number with
// a unit it changes the meaning: "€2.2m" becomes "€2.2M", "6 mo" becomes
// "6 MO", "3pp" becomes "3PP", "40 kWh" becomes "40 KWH" — and nothing told the
// author before the image was seen.
//
// Title and subtitle text is therefore written with its number-unit tokens in
// runs of their own that carry cap="none", so the unit keeps the case it was
// typed in on every template. On a template that does not capitalise titles
// the attribute changes nothing. Only tokens whose letters include a lower-case
// one are touched: "5G", "Q3" and "B2B" read the same either way.

// attachedUnitRe matches a number with a unit written against it: "€2.2m",
// "12bn", "40k", "3pp", "10x", "200ms", "15kWh", "1990s". The unit is one to
// four letters that end the word.
var attachedUnitRe = regexp.MustCompile(`[^\s\pL]*\d[\d.,]*(\pL{1,4})`)

// spacedUnitRe matches a number followed by a space and a unit: "6 mo",
// "2.2 bn", "40 kWh". Whether the word really is a unit is decided by
// spacedUnits, since most short words after a number are not ("3 of", "5 key").
var spacedUnitRe = regexp.MustCompile(`[^\s\pL]*\d[\d.,]*%?[ \x{00A0}](\pL{1,4})`)

// spacedUnits are the units recognised after a space, lower-cased. They are
// abbreviations that are not English words, so a title such as "6 in 10" or
// "3 min read" is not mistaken for a measurement.
var spacedUnits = map[string]bool{
	"m": true, "mn": true, "bn": true, "tn": true, "k": true,
	"mo": true, "mos": true, "yr": true, "yrs": true, "hr": true, "hrs": true, "ms": true,
	"pp": true, "ppt": true, "bp": true, "bps": true, "pt": true, "pts": true, "x": true,
	"g": true, "kg": true, "mg": true, "km": true, "cm": true, "mm": true,
	"kw": true, "kwh": true, "mwh": true, "gwh": true, "twh": true,
	"kb": true, "mb": true, "gb": true, "tb": true,
}

// ordinalSuffixes are not units: "1ST" in a capitalised title is the same word.
var ordinalSuffixes = map[string]bool{"st": true, "nd": true, "rd": true, "th": true}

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
