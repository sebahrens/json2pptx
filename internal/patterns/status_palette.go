package patterns

// statusPalette is the one definition of the conventional status / RAG colours
// every status-bearing pattern draws with: checklist (done / open / blocked),
// stakeholder-map (supporter / neutral / blocker), status-board and the
// table-highlight RAG scale.
//
// The values are fixed hex, not the template's semantic accents, on purpose.
// A template's positive / negative accents are brand hues, not status hues
// (forest-green's positive is purple and its negative orange, warm-coral's
// negative is brown, modern's positive is orange), and p-style declares none,
// so routing red / amber / green through them would not read as red / amber /
// green on every template. risk-heatmap can ramp the negative accent because
// intensity, not hue, carries its meaning; a RAG dot cannot.
//
// Each colour is a mark or glyph on the page, never a text fill, and clears
// 4:1 against white and 3:1 against every shipped template's lt2 surface
// (TestStatusPaletteContrast). The patterns' overrides swap any of them for
// scheme names or other hex values (go-slide-creator-ikm1u: one palette, no
// per-site variants).
var statusPalette = struct {
	Green, Red, Amber, Neutral string
}{
	Green:   "#2E7D32",
	Red:     "#B71C1C",
	Amber:   "#AD6700",
	Neutral: "#6B7280",
}

// StatusColor returns the conventional status colour for a semantic role
// ("good", "bad", "neutral"), for table cell emphasis and other consumers
// outside this package that must read as green / red / grey on any template.
// Unknown roles return "".
func StatusColor(role string) string {
	switch role {
	case "good":
		return statusPalette.Green
	case "bad":
		return statusPalette.Red
	case "neutral":
		return statusPalette.Neutral
	}
	return ""
}
