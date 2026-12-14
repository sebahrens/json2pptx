package diagnostics

// DiagnosticsSummary is the deck-level roll-up an agent reads before the list:
// how many findings ask for an edit and how many only inform. Actionable are
// the errors and warnings, the findings that block or cost score points;
// Informational are the infos, which never lower the score or fail the gate.
// An agent's attention goes to Actionable first.
type DiagnosticsSummary struct {
	Actionable    int `json:"actionable"`
	Informational int `json:"informational"`
}

// SummarizeSeverities counts severities into a DiagnosticsSummary. An empty
// severity is read as an error, the envelope's default for a diagnostic that
// states none.
func SummarizeSeverities(severities []string) *DiagnosticsSummary {
	s := &DiagnosticsSummary{}
	for _, sev := range severities {
		if sev == string(SeverityInfo) {
			s.Informational++
		} else {
			s.Actionable++
		}
	}
	return s
}
