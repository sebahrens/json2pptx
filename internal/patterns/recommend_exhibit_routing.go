package patterns

// Exhibit intents the second agent round got wrong (go-slide-creator-rzdmr).
// An agent that asked for "six elements, each with a named owner" was given a
// table at 0.94, "a grid of named tiles" a pyramid at 0.90, a RACI request a
// card grid at 0.50, and a RAG board of workstreams a rated table. Each intent
// below names the exhibit that draws it; the rules lift that exhibit over the
// keyword matches that misled the ranking.

// intentIsRACI reports a who-does-what grid in RACI terms.
func intentIsRACI(words []string) bool {
	if intentHasAny(words, "raci", "raci matrix", "responsibility matrix", "responsibility assignment", "who does what", "who decides what", "who owns what", "one accountable owner") {
		return true
	}
	n := 0
	for _, w := range []string{"responsible", "accountable", "consulted", "informed"} {
		if intentHasAny(words, w) {
			n++
		}
	}
	return n >= 3
}

// intentIsLevelSpectrum reports ordered stances or appetite levels along one
// axis: a spectrum, not a pyramid of tiers.
func intentIsLevelSpectrum(words []string) bool {
	if intentHasAny(words, "spectrum", "continuum", "zero tolerance", "appetite levels", "levels of appetite", "risk appetite levels", "appetite ranges", "appetite runs") {
		return true
	}
	return intentHasAny(words, "appetite") && intentHasAny(words, "levels", "level", "from", "ranges", "runs")
}

// intentIsLinesOfDefence reports the three lines model: first, second and third
// lines as stacked tiers (the architecture kind), not a grid of cards.
func intentIsLinesOfDefence(words []string) bool {
	return intentHasAny(words, "lines of defence", "lines of defense", "three lines", "three lines model", "first line", "second line", "third line")
}

// intentIsEscalationPath reports an escalation chain with a timetable or a
// destination: steps in order (a process), even when the words "outside
// appetite" would make it a status board. Governance forums keep their tree.
func intentIsEscalationPath(words []string) bool {
	if intentIsGovernanceTree(words) {
		return false
	}
	return intentHasAny(words, "escalate", "escalates", "escalation", "escalated") &&
		intentHasAny(words, "same day", "timetable", "chain", "path", "ladder", "reaching", "up to", "within", "hours", "days", "steps")
}

// intentNamesAnExhibit reports an intent one of the exhibit rules above names:
// the later status and option-matrix rules do not outrank it.
func intentNamesAnExhibit(words []string) bool {
	return intentIsRACI(words) || intentIsLevelSpectrum(words) || intentIsLinesOfDefence(words) || intentIsEscalationPath(words)
}

// intentIsWorkstreamStatus reports workstreams or projects rated red, amber or
// green: the status_board kind. A status beside a metric and a limit is a
// rated table and stays with intentIsStatusBoard.
func intentIsWorkstreamStatus(words []string) bool {
	if !intentHasAny(words, "workstream", "workstreams", "project", "projects", "programme", "programmes", "program", "programs", "initiatives") {
		return false
	}
	if intentHasAny(words, "limit", "limits", "threshold", "thresholds", "metric", "metrics") {
		return false
	}
	return intentHasAny(words, "rag", "red amber green", "traffic light", "traffic lights", "status", "statuses")
}

// intentIsTileGrid reports named tiles or a grid of categories: a card grid.
// A pyramid, tiers or a hierarchy keep their own exhibit.
func intentIsTileGrid(words []string) bool {
	if intentHasAny(words, "pyramid", "tier", "tiers", "tiered", "hierarchy", "layer", "layers", "layered", "funnel", "maslow") {
		return false
	}
	return intentHasAny(words, "tiles", "tile", "grid of", "simple grid", "named tiles", "grid of named")
}

// intentIsGovernanceTree reports governance forums or a board-down structure:
// the org tree, not a table of owners or a team grid.
func intentIsGovernanceTree(words []string) bool {
	return intentHasAny(words, "governance structure", "governance forums", "governance set-up", "governance setup", "governance and team set-up",
		"governance and team setup", "forums from the board", "from the board down", "board down to", "committee structure", "steering committee structure",
		"up to the board", "owners up to the board")
}

// intentNamesOwnersOfRisks reports a risk register's owner column: several
// risks (plural) or a register, with owners. "A risk management framework with
// a named owner per element" is a framework, not a register.
func intentNamesOwnersOfRisks(words []string) bool {
	plural := false
	for _, w := range words {
		plural = plural || w == "risks" // intentHasAny stems "risks" to "risk"
	}
	return (plural || intentHasAny(words, "risk register")) && intentHasAny(words, "owner", "owners")
}

// exhibitRoutingCandidates adds the exhibits the intent names outright, when
// the keyword rules did not produce them.
func exhibitRoutingCandidates(all []VisualCandidate, words []string, addMissing bool) []VisualCandidate {
	ensure := func(name string, score float64, rationale string) {
		for i := range all {
			if all[i].Category == VisualCategoryPattern && all[i].Name == name {
				if all[i].Score < score {
					setCandidateScore(&all[i], score, "")
					all[i].Rationale = rationale
				}
				return
			}
		}
		if addMissing {
			all = append(all, VisualCandidate{Category: VisualCategoryPattern, Name: name, Score: score, Rationale: rationale, ConfidenceBand: confidenceBand(score)})
		}
	}
	switch {
	case intentIsRACI(words):
		ensure("raci-matrix", 0.97, "Who does what per activity: a RACI grid of activities by roles with R / A / C / I cells, the raci kind, not a table of letters")
	case intentIsLinesOfDefence(words):
		ensure("arch-stack", 0.95, "Lines of defence are stacked tiers, each with a role: the architecture kind (arch-stack), not a grid of cards")
	case intentIsEscalationPath(words):
		ensure("process-flow", 0.95, "An escalation runs in steps with a destination and a timetable: the process kind, not a rated table")
	case intentIsLevelSpectrum(words):
		ensure("spectrum", 0.95, "Ordered stances or appetite levels on one axis with named endpoints: the spectrum kind, not bullet columns or a pyramid of tiers")
	case intentIsWorkstreamStatus(words):
		ensure("status-board", 0.97, "Workstreams down the side and a red / amber / green status per column: the status_board kind, one row per workstream")
	case intentIsTileGrid(words):
		ensure("card-grid", 0.95, "A grid of named tiles: up to 6 cards fill the content area, each with a title and a short body")
	}
	return all
}

// adjustExhibitIntents puts the named exhibit over the keyword matches that
// misled the ranking.
func (cs candidateSet) adjustExhibitIntents(words []string) {
	switch {
	case intentIsRACI(words):
		cs.makeTop(cs.find(VisualCategoryPattern, "raci-matrix"), "who is responsible, accountable, consulted or informed per activity is a RACI grid")
	case intentIsLinesOfDefence(words):
		cs.makeTop(cs.find(VisualCategoryPattern, "arch-stack"), "three lines of defence are stacked tiers with a role each")
	case intentIsEscalationPath(words):
		cs.demote(VisualCategoryPattern, "table-highlight", "an escalation chain is a sequence of steps, not a rated table")
		cs.makeTop(cs.find(VisualCategoryPattern, "process-flow"), "an escalation with a destination and a timetable is a process")
	case intentIsLevelSpectrum(words):
		cs.demote(VisualCategoryPattern, "pyramid", "levels of appetite are positions on one axis, not tiers of a pyramid")
		cs.demote(VisualCategoryDiagram, "pyramid", "levels of appetite are positions on one axis, not tiers of a pyramid")
		cs.makeTop(cs.find(VisualCategoryPattern, "spectrum"), "ordered levels between two named endpoints are a spectrum")
	case intentIsWorkstreamStatus(words):
		cs.makeTop(cs.find(VisualCategoryPattern, "status-board"), "a status per workstream is a RAG board")
	case intentIsTileGrid(words):
		cs.demote(VisualCategoryPattern, "pyramid", "named tiles are a grid, not tiers")
		cs.demote(VisualCategoryDiagram, "pyramid", "named tiles are a grid, not tiers")
		cs.makeTop(cs.find(VisualCategoryPattern, "card-grid"), "a grid of named tiles is cards")
	}
	if intentIsGovernanceTree(words) {
		cs.demote(VisualCategoryPattern, "team-bios", "forums and reporting lines are a tree, not a people grid")
		cs.demote(VisualCategoryPlaceholder, "table", "forums and reporting lines are a tree, not a table")
		cs.makeTop(cs.find(VisualCategoryDiagram, "org_chart"), "forums from the board down are an org chart")
	}
}

// demote lowers a candidate below 0.5 so it leaves the leading places.
func (cs candidateSet) demote(cat VisualCategory, name, note string) {
	if c := cs.find(cat, name); c != nil && c.Score >= 0.5 {
		setCandidateScore(c, 0.49, note)
	}
}
