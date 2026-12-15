package semantic

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Exhibit upgrade (go-slide-creator-0g26g).
//
// Agents that fetched the org and raci examples still shipped tables, and the
// planner's routing was ignored, so the prompt has to arrive where agents
// already look: the validate result. A table or list with the structure of a
// kind that draws it gets one info finding naming the kind, with the
// replacement slide in fix.params.value. It fires only on a clear structural
// signature, and only when the replacement itself validates (so it never
// offers a slide the kind would refuse or degrade). Info never blocks, under
// strict validation too.

// exhibitUpgrade is one proposed replacement of a table or list slide.
type exhibitUpgrade struct {
	kind   SlideKind
	body   map[string]any
	reason string
}

// suggestExhibit emits SEMANTIC_EXHIBIT_AVAILABLE for a table or list slide
// whose structure is that of a kind which draws it.
func suggestExhibit(path string, slide SlideSpec, s *semDiags) {
	if s.strict == StrictnessOff {
		return
	}
	var up *exhibitUpgrade
	switch slide.Kind {
	case KindTable:
		g, ok := tableGridOf(slide.Body)
		if !ok {
			return
		}
		for _, detect := range []func(SlideSpec, exhibitGrid) *exhibitUpgrade{upgradeRACI, upgradeStatusBoard, upgradeRiskHeatmap, upgradeOrg, upgradeSpectrum, upgradeIssueTreeTable, upgradeNumericTable} {
			if up = detect(slide, g); up != nil && exhibitValidates(up) {
				break
			}
			up = nil
		}
	case KindExecutiveSummary, KindPlainList:
		for _, detect := range []func(SlideSpec) *exhibitUpgrade{upgradeIssueTreeList, upgradeStatusList, upgradeLevelSpectrum} {
			if up = detect(slide); up != nil && exhibitValidates(up) {
				break
			}
			up = nil
		}
	case KindPillars:
		if up = upgradeRACIBullets(slide); up != nil && !exhibitValidates(up) {
			up = nil
		}
	}
	if up == nil {
		return
	}
	value := map[string]any{"kind": string(up.kind)}
	for k, v := range up.body {
		value[k] = v
	}
	s.info(path, string(diagnostics.CodeSemanticExhibitAvailable),
		fmt.Sprintf("this %s %s: the %s kind draws it as an exhibit; fix.params.value is the replacement slide (edit the labels and title, or ignore this to keep the %s)",
			slide.Kind, up.reason, up.kind, slide.Kind),
		map[string]any{"from": string(slide.Kind), "kind": string(up.kind)})
	s.out[len(s.out)-1].Fix = &diagnostics.Fix{Kind: "provide_value", Params: map[string]any{
		"path":  path,
		"value": value,
		"hint":  "replaces this slide with the " + string(up.kind) + " kind",
	}}
}

// exhibitValidates reports whether the replacement slide passes validation
// with no finding above info: no missing field, no degrade to bullets.
func exhibitValidates(up *exhibitUpgrade) bool {
	probe := &semDiags{strict: StrictnessWarn}
	validateSlideAt("probe", SlideSpec{Kind: up.kind, Body: up.body}, probe)
	for _, d := range probe.out {
		if d.Severity != diagnostics.SeverityInfo && !authoredGap(up, d) {
			return false
		}
	}
	return true
}

// authoredGap reports a finding about the organisation the author described, not
// about the replacement: a RACI activity with no accountable party stays as
// written and keeps its own finding (go-slide-creator-kf2yy).
func authoredGap(up *exhibitUpgrade, d diagnostics.Diagnostic) bool {
	return up.kind == KindRACI && d.Code == diagnostics.CodeSemanticDensity && strings.Contains(d.Message, "no accountable party")
}

// exhibitGrid is a table payload as trimmed text.
type exhibitGrid struct {
	headers []string
	rows    [][]string
}

func tableGridOf(body map[string]any) (exhibitGrid, bool) {
	var g exhibitGrid
	for _, field := range []string{"headers", "columns"} {
		raw, ok := body[field].([]any)
		if !ok || len(raw) == 0 {
			continue
		}
		for _, h := range raw {
			g.headers = append(g.headers, exhibitCell(h))
		}
		break
	}
	rows, _ := body["rows"].([]any)
	if len(g.headers) == 0 || len(rows) == 0 {
		return g, false
	}
	for _, r := range rows {
		cells := make([]string, len(g.headers))
		switch t := r.(type) {
		case []any:
			for i := range cells {
				if i < len(t) {
					cells[i] = exhibitCell(t[i])
				}
			}
		case map[string]any:
			for i, h := range g.headers {
				cells[i] = exhibitCell(t[h])
			}
		default:
			return g, false
		}
		g.rows = append(g.rows, cells)
	}
	return g, true
}

func exhibitCell(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case map[string]any:
		for _, k := range []string{"text", "content", "value"} {
			if s, ok := t[k].(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// headerIndex returns the first column whose lower-cased header contains one
// of the words, skipping the columns in skip.
func (g exhibitGrid) headerIndex(words []string, skip ...int) int {
	for i, h := range g.headers {
		if containsInt(skip, i) {
			continue
		}
		low := strings.ToLower(h)
		for _, w := range words {
			if strings.Contains(low, w) {
				return i
			}
		}
	}
	return -1
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// carry copies the slide's own claim and so-what onto the replacement.
func carry(slide SlideSpec, body map[string]any) map[string]any {
	for _, k := range []string{"title", "takeaway"} {
		if v := slide.String(k); v != "" {
			body[k] = v
		}
	}
	return body
}

func blankCell(c string) bool {
	switch strings.ToLower(c) {
	case "", "-", "–", "—", "n/a", "none", "no", "nil":
		return true
	}
	return false
}

// upgradeRACI: one activity column, then 2–12 role columns holding only the
// letters R, A, C, I (or a blank / dash), with both an R and an A present.
func upgradeRACI(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	roles := len(g.headers) - 1
	if roles < 2 || roles > raciMaxRoles || len(g.rows) < 3 || len(g.rows) > 10 {
		return nil
	}
	letters, hasR, hasA := 0, false, false
	activities := make([]any, 0, len(g.rows))
	for _, row := range g.rows {
		if row[0] == "" {
			return nil
		}
		scores := make([]any, roles)
		for i, cell := range row[1:] {
			switch c := strings.ToUpper(cell); {
			case c == "R" || c == "A" || c == "C" || c == "I":
				scores[i] = c
				letters++
				hasR = hasR || c == "R"
				hasA = hasA || c == "A"
			case blankCell(cell):
				scores[i] = "-"
			default:
				return nil
			}
		}
		activities = append(activities, map[string]any{"activity": row[0], "scores": scores})
	}
	if !hasR || !hasA || letters < len(g.rows)*2 {
		return nil
	}
	rolesList := make([]any, roles)
	for i, h := range g.headers[1:] {
		if h == "" || len(h) == 1 {
			return nil
		}
		rolesList[i] = h
	}
	return &exhibitUpgrade{kind: KindRACI, reason: fmt.Sprintf("is a role-by-activity grid of R/A/C/I cells (%d activities, %d roles)", len(g.rows), roles),
		body: carry(slide, map[string]any{"roles": rolesList, "activities": activities})}
}

// upgradeRiskHeatmap: a likelihood column and an impact column beside a name.
func upgradeRiskHeatmap(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	li := g.headerIndex([]string{"likelihood", "probability"})
	ii := g.headerIndex([]string{"impact", "severity", "consequence"}, li)
	if li < 0 || ii < 0 || len(g.rows) < 3 {
		return nil
	}
	ni := g.headerIndex([]string{"risk", "name", "event", "scenario", "threat"}, li, ii)
	if ni < 0 {
		for i := range g.headers {
			if i != li && i != ii {
				ni = i
				break
			}
		}
	}
	if ni < 0 {
		return nil
	}
	items := make([]any, 0, len(g.rows))
	for _, row := range g.rows {
		if row[ni] == "" || row[li] == "" || row[ii] == "" {
			return nil
		}
		name := shortenLabel(row[ni], 40)
		if name == "" {
			return nil
		}
		items = append(items, map[string]any{"name": name, "likelihood": strings.ToLower(row[li]), "impact": strings.ToLower(row[ii])})
	}
	body := carry(slide, map[string]any{"items": items})
	if len(g.headers) > 3 {
		// The columns the grid does not draw (mitigation, owner) move to the notes.
		body["notes"] = riskNoteColumns(g, ni, li, ii)
	}
	return &exhibitUpgrade{kind: KindRiskHeatmap, reason: fmt.Sprintf("rates %d risks by likelihood and impact", len(items)), body: body}
}

// upgradeOrg: a name column and a reports-to column that names other rows,
// with exactly one row at the top.
func upgradeOrg(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	pi := g.headerIndex([]string{"reports to", "reports_to", "reporting to", "reporting line", "line manager", "manager", "supervisor", "parent"})
	if pi < 0 || len(g.rows) < 3 {
		return nil
	}
	ni := g.headerIndex([]string{"name", "person", "body", "forum", "unit", "team", "role", "position"}, pi)
	if ni < 0 {
		ni = 0
		if pi == 0 {
			ni = 1
		}
	}
	ti := g.headerIndex([]string{"title", "role", "position", "function", "remit"}, pi, ni)
	ids := map[string]string{}
	for i, row := range g.rows {
		key := strings.ToLower(row[ni])
		if key == "" || ids[key] != "" {
			return nil
		}
		ids[key] = "n" + strconv.Itoa(i+1)
	}
	roots := 0
	nodes := make([]any, 0, len(g.rows))
	for i, row := range g.rows {
		node := map[string]any{"id": "n" + strconv.Itoa(i+1), "name": row[ni]}
		if ti >= 0 && row[ti] != "" {
			node["title"] = row[ti]
		}
		if blankCell(row[pi]) {
			roots++
		} else {
			parent := ids[strings.ToLower(row[pi])]
			if parent == "" || parent == node["id"] {
				return nil
			}
			node["parent"] = parent
		}
		nodes = append(nodes, node)
	}
	if roots != 1 {
		return nil
	}
	return &exhibitUpgrade{kind: KindOrg, reason: fmt.Sprintf("lists %d units with who each reports to", len(nodes)),
		body: carry(slide, map[string]any{"nodes": nodes})}
}

var poleSplit = regexp.MustCompile(`\s*(?:↔|<->|<>|⟷)\s*|\s+(?:to|vs\.?|versus)\s+|\s+[–—-]\s+`)
var poleNote = regexp.MustCompile(`\s*[\(\[][^)\]]*[\)\]]\s*$`)

// upgradeSpectrum: a label column and a position column whose header names
// the two poles ("Centralised ↔ Distributed"), positions on 0–1 or 0–100.
func upgradeSpectrum(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	if len(g.headers) != 2 || len(g.rows) < 2 || len(g.rows) > 6 {
		return nil
	}
	parts := poleSplit.Split(poleNote.ReplaceAllString(g.headers[1], ""), -1)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return nil
	}
	values := make([]float64, len(g.rows))
	scale := strings.Contains(g.headers[1], "100") || strings.Contains(g.headers[1], "%")
	for i, row := range g.rows {
		raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(row[1]), "%"))
		if strings.HasSuffix(row[1], "%") {
			scale = true
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || row[0] == "" {
			return nil
		}
		values[i] = v
	}
	markers := make([]any, len(values))
	for i, v := range values {
		if scale || v > 1 {
			v /= 100
		}
		if v < 0 || v > 1 {
			return nil
		}
		markers[i] = map[string]any{"label": g.rows[i][0], "position": math.Round(v*1000) / 1000}
	}
	return &exhibitUpgrade{kind: KindSpectrum, reason: fmt.Sprintf("places %d items between two named poles", len(markers)),
		body: carry(slide, map[string]any{"left_label": strings.TrimSpace(parts[0]), "right_label": strings.TrimSpace(parts[1]), "markers": markers})}
}

// upgradeIssueTreeTable: a question column and a sub-question column under a
// slide title that is itself the question.
func upgradeIssueTreeTable(slide SlideSpec, g exhibitGrid) *exhibitUpgrade {
	root := slide.String("title")
	if !strings.HasSuffix(root, "?") || len(g.headers) != 2 {
		return nil
	}
	h0, h1 := strings.ToLower(g.headers[0]), strings.ToLower(g.headers[1])
	if !(strings.Contains(h0, "question") || strings.Contains(h0, "issue")) || !strings.HasPrefix(strings.ReplaceAll(h1, " ", ""), "sub") {
		return nil
	}
	nodes := []any{map[string]any{"id": "n1", "label": root}}
	parents := map[string]string{}
	last, next := "", 2
	for _, row := range g.rows {
		if row[0] != "" {
			last = strings.ToLower(row[0])
			if parents[last] == "" {
				id := "n" + strconv.Itoa(next)
				next++
				parents[last] = id
				nodes = append(nodes, map[string]any{"id": id, "parent": "n1", "label": row[0]})
			}
		}
		if last == "" {
			return nil
		}
		if row[1] != "" {
			id := "n" + strconv.Itoa(next)
			next++
			nodes = append(nodes, map[string]any{"id": id, "parent": parents[last], "label": row[1]})
		}
	}
	return &exhibitUpgrade{kind: KindIssueTree, reason: "breaks one question into questions and sub-questions",
		body: carry(slide, map[string]any{"nodes": nodes})}
}

// upgradeIssueTreeList: points that are one question followed by at least two
// sub-questions, every one of them a question.
func upgradeIssueTreeList(slide SlideSpec) *exhibitUpgrade {
	raw, ok := slide.Body["points"].([]any)
	if !ok || len(raw) < 3 || len(raw) > 15 {
		return nil
	}
	nodes := make([]any, 0, len(raw))
	for i, p := range raw {
		text, isText := p.(string)
		text = strings.TrimSpace(text)
		if !isText || !strings.HasSuffix(text, "?") {
			return nil
		}
		node := map[string]any{"id": "n" + strconv.Itoa(i+1), "label": text}
		if i > 0 {
			node["parent"] = "n1"
		}
		nodes = append(nodes, node)
	}
	return &exhibitUpgrade{kind: KindIssueTree, reason: "is one question followed by its sub-questions",
		body: carry(slide, map[string]any{"nodes": nodes})}
}
