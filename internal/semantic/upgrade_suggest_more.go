package semantic

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// More exhibit upgrades (go-slide-creator-rzdmr). Round two of the agent runs
// still shipped numeric tables where a chart reads faster, risk tables with
// likelihood and impact words, and RACI as bullet lines. Each detector below
// builds the replacement slide from the agent's own content; exhibitValidates
// keeps any that the target kind would refuse.

// shortenLabel cuts s to at most max runes at a clause or word boundary,
// without an ellipsis: "Workforce transition: 310 roles change" becomes
// "Workforce transition". It returns "" when nothing sensible fits.
func shortenLabel(s string, max int) string {
	s = strings.TrimSpace(s)
	if runeLen(s) <= max {
		return s
	}
	for _, sep := range []string{":", " – ", " — ", " - ", ";", ","} {
		if i := strings.Index(s, sep); i > 0 && runeLen(strings.TrimSpace(s[:i])) <= max {
			return strings.TrimSpace(s[:i])
		}
	}
	cut := []rune(s)[:max]
	for i := len(cut) - 1; i > max/2; i-- {
		if unicode.IsSpace(cut[i]) {
			return strings.TrimRight(strings.TrimSpace(string(cut[:i])), ",;:-–—")
		}
	}
	return ""
}

// riskNoteColumns joins the cells of the columns the heat map does not draw
// into speaker notes, so the mitigations survive the upgrade.
func riskNoteColumns(g exhibitGrid, skip ...int) string {
	var lines []string
	for _, row := range g.rows {
		var parts []string
		for i, cell := range row {
			if !containsInt(skip, i) && cell != "" {
				parts = append(parts, g.headers[i]+": "+cell)
			}
		}
		if len(parts) > 0 {
			lines = append(lines, row[skip[0]]+" — "+strings.Join(parts, "; "))
		}
	}
	return strings.Join(lines, "\n")
}

var numberCell = regexp.MustCompile(`^[-−–+]?[$€£]?\s*\d[\d,]*(?:\.\d+)?\s*(?:%|[kKmMbB]|bn|pp|x)?$`)

func numericCell(c string) (float64, bool) {
	c = strings.TrimSpace(c)
	if !numberCell.MatchString(c) {
		return 0, false
	}
	clean := strings.NewReplacer("−", "-", "–", "-", "$", "", "€", "", "£", "", ",", "", "%", "", " ", "", "pp", "", "bn", "", "x", "").Replace(c)
	clean = strings.TrimRight(clean, "kKmMbB")
	v, err := strconv.ParseFloat(clean, 64)
	return v, err == nil
}

var periodLabel = regexp.MustCompile(`^(?:(?:FY|CY)?\s?(?:19|20)\d\d(?:\s?[EFAP])?|Q[1-4](?:\s?(?:FY|CY)?\s?\d{2,4})?|H[12](?:\s?\d{2,4})?|(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*(?:\s?\d{2,4})?)$`)

// upgradeNumericTable: a label column and one to four all-numeric columns over
// 3 to 12 rows. Periods make a line chart, categories a bar chart.
func upgradeNumericTable(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	if len(g.rows) < 3 || len(g.rows) > 12 || len(g.headers) < 2 || len(g.headers) > 5 {
		return nil
	}
	periods := true
	categories := make([]any, len(g.rows))
	for i, row := range g.rows {
		if row[0] == "" {
			return nil
		}
		categories[i] = row[0]
		periods = periods && periodLabel.MatchString(row[0])
	}
	series := make([]any, 0, len(g.headers)-1)
	for c := 1; c < len(g.headers); c++ {
		if g.headers[c] == "" {
			return nil
		}
		values := make([]any, len(g.rows))
		for i, row := range g.rows {
			v, ok := numericCell(row[c])
			if !ok {
				return nil
			}
			values[i] = v
		}
		series = append(series, map[string]any{"name": g.headers[c], "values": values})
	}
	// One short series is an ordinary table; a chart earns its place from
	// four rows or a second series.
	if !periods || (len(g.rows) < 4 && len(series) < 2) {
		return nil
	}
	kind := "bar"
	if periods {
		kind = "line"
	}
	chart := map[string]any{"type": kind, "data": map[string]any{"categories": categories, "series": series}}
	body := carry(slide, map[string]any{"chart": chart})
	delete(body, "takeaway")
	if t := slide.String("takeaway"); t != "" {
		body["insight"] = t
	}
	if src := slide.String("source"); src != "" {
		body["source"] = src
	}
	return &exhibitUpgrade{kind: KindChartInsight, reason: fmt.Sprintf("is a %d-row table of %d numeric series over %s; a %s chart shows the shape at a glance (the figures stay in the chart data)", len(g.rows), len(series), map[bool]string{true: "periods", false: "categories"}[periods], kind),
		body: body}
}

var racRoles = map[string]string{
	"responsible": "R", "accountable": "A", "consulted": "C", "informed": "I",
	"approves": "A", "approve": "A", "proposes": "R", "owns": "A", "reviews": "C",
}

// raciLine reads "Board approves" / "CRO accountable for escalation" as a role
// and its letter. ok is false for a line with no RACI word.
func raciLine(line string) (role, letter string, ok bool) {
	words := strings.Fields(strings.ToLower(line))
	for i, w := range words {
		w = strings.Trim(w, ".,;:")
		if l, hit := racRoles[w]; hit && i > 0 {
			orig := strings.Fields(line)[:i]
			return strings.TrimSpace(strings.Join(orig, " ")), l, true
		}
	}
	return "", "", false
}

type raciCell struct{ role, letter string }

// raciMaxRoles mirrors the raci-matrix pattern's widest matrix.
const raciMaxRoles = 12

// readRACIPillars reads each pillar as an activity title and its "<role>
// <letter word>" lines. ok is false when any pillar or line does not read so.
func readRACIPillars(raw []any) (titles []string, grid [][]raciCell, roleOrder []string, ok bool) {
	seen := map[string]bool{}
	grid = make([][]raciCell, len(raw))
	titles = make([]string, len(raw))
	for i, p := range raw {
		pm, isMap := p.(map[string]any)
		if !isMap {
			return nil, nil, nil, false
		}
		titles[i] = exhibitCell(pm["title"])
		lines, _ := pm["body"].([]any)
		if titles[i] == "" || len(lines) == 0 {
			return nil, nil, nil, false
		}
		for _, l := range lines {
			role, letter, hit := raciLine(exhibitCell(l))
			if !hit || role == "" || runeLen(role) > 24 {
				return nil, nil, nil, false
			}
			grid[i] = append(grid[i], raciCell{role, letter})
			if !seen[strings.ToLower(role)] {
				seen[strings.ToLower(role)] = true
				roleOrder = append(roleOrder, role)
			}
		}
	}
	return titles, grid, roleOrder, true
}

// raciScores lays one activity's cells over the role columns. One accountable
// role per activity: a lone responsible role carries it.
func raciScores(cells []raciCell, roleOrder []string) []any {
	scores := make([]any, len(roleOrder))
	for j := range scores {
		scores[j] = "-"
	}
	for _, c := range cells {
		for j, r := range roleOrder {
			if strings.EqualFold(r, c.role) {
				scores[j] = c.letter
			}
		}
	}
	hasA, rIdx, rCount := false, -1, 0
	for j, sc := range scores {
		hasA = hasA || sc == "A"
		if sc == "R" {
			rIdx, rCount = j, rCount+1
		}
	}
	if !hasA && rCount == 1 {
		scores[rIdx] = "R/A"
	}
	return scores
}

// upgradeRACIBullets: pillars (or a plain list) titled by activity whose lines
// all read "<role> <responsible|accountable|consulted|informed|approves>".
func upgradeRACIBullets(slide SlideSpec) *exhibitUpgrade {
	raw, _ := slide.Body["pillars"].([]any)
	if len(raw) < 3 || len(raw) > 10 {
		return nil
	}
	titles, grid, roleOrder, ok := readRACIPillars(raw)
	if !ok || len(roleOrder) < 2 || len(roleOrder) > raciMaxRoles {
		return nil
	}
	activities := make([]any, len(raw))
	for i, cells := range grid {
		activities[i] = map[string]any{"activity": titles[i], "scores": raciScores(cells, roleOrder)}
	}
	roles := make([]any, len(roleOrder))
	for i, r := range roleOrder {
		roles[i] = r
	}
	return &exhibitUpgrade{kind: KindRACI, reason: fmt.Sprintf("states who is responsible, accountable, consulted or informed for %d activities as bullet lines", len(raw)),
		body: carry(slide, map[string]any{"roles": roles, "activities": activities})}
}
