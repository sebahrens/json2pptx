package patterns

// statusPalette is the one definition of the conventional status / RAG colours
// the consulting patterns and table-highlight draw with. Status semantics must
// read the same on every template, so these are literal hex values, not theme
// colours; the patterns' overrides swap any of them for scheme names or other
// hex values.
//
// Two reds and two ambers coexist on purpose for now: Red / Amber are the
// text- and dot-safe inks the consulting patterns measure against the paper
// colour, RedFill / AmberFill the brighter table-highlight dots. Routing them
// through the template's semantic accents (ctx.SemanticAccentOr("positive" /
// "negative")) or merging the pairs would change rendered colours on every
// template and needs a visual review of each, p-style included (ikm1u: decision
// deferred, values kept byte-neutral).
var statusPalette = struct {
	Green, Red, Amber, Neutral string // consulting patterns (done / open / blocked, RAG ink)
	RedFill, AmberFill         string // table-highlight RAG dots
}{
	Green:     "#2E7D32",
	Red:       "#B71C1C",
	Amber:     "#946200",
	Neutral:   "#6B7280",
	RedFill:   "#C62828",
	AmberFill: "#F2A900",
}
