package semantic

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Status board and ordered-level suggestions (go-slide-creator-rzdmr).
//
// A table or list whose cells are red / amber / green words is a status board
// drawn as text; a list of ordered levels (Level 1 .. Level 4, or a known
// scale such as low .. high) is a spectrum drawn as bullets. Each gets the
// same one-info-finding prompt as the other exhibit upgrades, and only when the
// replacement validates.

// ragWords maps what an agent writes in a status cell to the board's colour.
var ragWords = map[string]string{
	"red": "red", "r": "red", "off track": "red", "off-track": "red", "blocked": "red", "late": "red", "critical": "red", "behind": "red",
	"amber": "amber", "yellow": "amber", "a": "amber", "at risk": "amber", "at-risk": "amber", "watch": "amber", "caution": "amber", "delayed": "amber",
	"green": "green", "g": "green", "on track": "green", "on-track": "green", "done": "green", "complete": "green", "completed": "green", "healthy": "green", "ok": "green",
	"grey": "grey", "gray": "grey", "not started": "grey", "not assessed": "grey", "n/a": "grey", "tbd": "grey", "-": "grey", "–": "grey", "—": "grey", "": "grey",
}

var ragCommentHeaders = []string{"comment", "note", "commentary", "action", "next step", "issue", "detail"}

// ragCell maps one status cell; ok is false for any other word.
func ragCell(cell string) (string, bool) {
	c, ok := ragWords[strings.ToLower(strings.TrimSpace(cell))]
	return c, ok
}

// upgradeStatusBoard: a workstream column, 1-5 columns of red / amber / green
// words, and at most a comment column.
func upgradeStatusBoard(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	if len(g.headers) < 2 || len(g.rows) < 3 || len(g.rows) > 10 {
		return nil
	}
	comment := g.headerIndex(ragCommentHeaders)
	var statusCols []int
	for i := 1; i < len(g.headers); i++ {
		if i == comment {
			continue
		}
		statusCols = append(statusCols, i)
	}
	if len(statusCols) < 1 || len(statusCols) > 5 {
		return nil
	}
	colours := map[string]bool{}
	rows := make([]any, 0, len(g.rows))
	for _, row := range g.rows {
		if row[0] == "" {
			return nil
		}
		statuses := make([]any, 0, len(statusCols))
		for _, i := range statusCols {
			c, ok := ragCell(row[i])
			if !ok {
				return nil
			}
			colours[c] = true
			statuses = append(statuses, c)
		}
		out := map[string]any{"workstream": row[0], "statuses": statuses}
		if comment > 0 && row[comment] != "" {
			out["comment"] = row[comment]
		}
		rows = append(rows, out)
	}
	if len(colours) < 2 || (!colours["red"] && !colours["amber"] && !colours["green"]) {
		return nil
	}
	cols := make([]any, len(statusCols))
	for k, i := range statusCols {
		if g.headers[i] == "" {
			return nil
		}
		cols[k] = g.headers[i]
	}
	body := carry(slide, map[string]any{"columns": cols, "rows": rows, "first_header": g.headers[0]})
	if comment > 0 {
		body["comment_header"] = g.headers[comment]
	}
	if g.headers[0] == "" {
		delete(body, "first_header")
	}
	return &exhibitUpgrade{kind: KindStatusBoard, reason: fmt.Sprintf("is a grid of red / amber / green words (%d workstreams, %d status columns)", len(rows), len(cols)),
		body: body}
}

var ragListLine = regexp.MustCompile(`(?i)^(.{2,70}?)\s*[:\-–—(]\s*(red|amber|yellow|green|on track|at risk|off track)\b\)?\s*[:,.\-–—]?\s*(.*)$`)

// upgradeStatusList: 3-10 lines "<workstream>: <status> [- comment]" in a plain
// list or an executive summary.
func upgradeStatusList(slide SlideSpec) *exhibitUpgrade {
	lines := explanationLines(slide)
	if len(lines) < 3 || len(lines) > 10 {
		return nil
	}
	rows := make([]any, 0, len(lines))
	colours := map[string]bool{}
	for _, l := range lines {
		m := ragListLine.FindStringSubmatch(l)
		if m == nil {
			return nil
		}
		c, _ := ragCell(m[2])
		colours[c] = true
		row := map[string]any{"workstream": strings.TrimSpace(m[1]), "statuses": []any{c}}
		if note := strings.Trim(strings.TrimSpace(m[3]), " .,;:-–—"); note != "" {
			row["comment"] = note
		}
		rows = append(rows, row)
	}
	if len(colours) < 2 {
		return nil
	}
	return &exhibitUpgrade{kind: KindStatusBoard, reason: fmt.Sprintf("lists %d workstreams with a red / amber / green status each", len(rows)),
		body: carry(slide, map[string]any{"columns": []any{"Status"}, "rows": rows})}
}

// scaleWords are ordered vocabularies an agent lists as levels, lowest first.
var scaleWords = [][]string{
	{"none", "low", "medium", "high"},
	{"averse", "minimal", "cautious", "open", "hungry"},
	{"zero", "low", "moderate", "high"},
	{"low", "medium", "high", "critical"},
	{"basic", "developing", "defined", "managed", "optimised"},
	{"initial", "repeatable", "defined", "managed", "optimising"},
}

var levelLine = regexp.MustCompile(`(?i)^(?:level|stage|tier|grade|step)\s*(\d+)\s*[:.\-–—)]?\s*(.*)$`)

// levelLabels reads the lines as ordered levels: numbered "Level N: label"
// lines in strictly rising order, or labels that all lead with words of one
// known scale in its order. nil when they are neither.
func levelLabels(lines []string) []string {
	if len(lines) < 3 || len(lines) > 6 {
		return nil
	}
	labels, prev := make([]string, 0, len(lines)), -1
	for _, l := range lines {
		m := levelLine.FindStringSubmatch(l)
		if m == nil {
			return scaleLabels(lines)
		}
		n, _ := strconv.Atoi(m[1])
		if n <= prev || strings.TrimSpace(m[2]) == "" {
			return nil
		}
		prev = n
		labels = append(labels, shortLine(strings.TrimSpace(m[2]), 40))
		if labels[len(labels)-1] == "" {
			return nil
		}
	}
	return labels
}

func scaleLabels(lines []string) []string {
	for _, scale := range scaleWords {
		pos, labels := -1, make([]string, 0, len(lines))
		for _, l := range lines {
			first := strings.ToLower(strings.Trim(strings.Fields(l + " ")[0], ":,.-–—"))
			at := -1
			for i, w := range scale {
				if w == first {
					at = i
				}
			}
			if at <= pos {
				labels = nil
				break
			}
			pos = at
			label := shortLine(strings.TrimSpace(l), 40)
			if label == "" {
				labels = nil
				break
			}
			labels = append(labels, label)
		}
		if labels != nil {
			return labels
		}
	}
	return nil
}

// upgradeLevelSpectrum: ordered levels listed as lines or as a one-column
// table, drawn as markers on one axis between the lowest and highest level.
func upgradeLevelSpectrum(slide SlideSpec) *exhibitUpgrade {
	labels := levelLabels(explanationLines(slide))
	if labels == nil {
		return nil
	}
	markers := make([]any, len(labels))
	for i, l := range labels {
		markers[i] = map[string]any{"label": l}
	}
	return &exhibitUpgrade{kind: KindSpectrum, reason: fmt.Sprintf("lists %d ordered levels", len(labels)),
		body: carry(slide, map[string]any{"left_label": labels[0], "right_label": labels[len(labels)-1], "markers": markers})}
}
