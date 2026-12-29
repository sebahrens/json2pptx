package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

func init() {
	for _, p := range consultingMatrixPatterns() {
		Default().Register(p)
	}
}
func consultingMatrixPatterns() []*consultingPattern {
	raciRow := visualObject(map[string]*Schema{"activity": visualString(70), "scores": visualArray(EnumSchema("R", "A", "C", "I", "-", "R/A", "A/R", ""), 1, raciMaxRoles)}, "activity", "scores")
	statusRow := visualObject(map[string]*Schema{"workstream": visualString(70), "statuses": visualArray(EnumSchema("red", "amber", "green", "grey"), 1, 5), "value": StringSchema(40), "values": visualArray(StringSchema(0), 1, 3), "emphasis": BooleanSchema(), "trend": EnumSchema("up", "flat", "down"), "comment": StringSchema(120)}, "workstream", "statuses")
	labels := visualObject(map[string]*Schema{"red": StringSchema(16), "amber": StringSchema(16), "green": StringSchema(16), "grey": StringSchema(16)})
	colors := visualObject(map[string]*Schema{"red": StringSchema(16), "amber": StringSchema(16), "green": StringSchema(16), "grey": StringSchema(16)})
	return []*consultingPattern{
		{name: "raci-matrix", useWhen: "Prefer this for assigning R/A/C/I responsibilities with one accountable role per activity; use status-board instead to report delivery health.", category: "data-display", exemplar: raciMatrixExemplar, keywords: []string{"raci", "responsibility matrix", "responsibility assignment"}, rationale: "Activities × roles with validated R/A/C/I letters and at most one accountable role per activity", description: "3–10 activities × 2–12 roles, R/A/C/I responsibilities, at most one accountable role per activity (R/A in one cell; a blank cell draws as the – no-role mark), and a legend (legend: false drops it) that never covers the last row", valuesSchema: visualObject(map[string]*Schema{"roles": visualArray(visualString(28), 2, raciMaxRoles), "activities": visualArray(raciRow, 3, 10), "legend": BooleanSchema()}, "roles", "activities"), example: map[string]any{"roles": []any{"Lead", "Sponsor", "Team"}, "activities": []any{map[string]any{"activity": "Agree scope", "scores": []any{"R", "A", "C"}}, map[string]any{"activity": "Deliver", "scores": []any{"A", "I", "R"}}, map[string]any{"activity": "Approve", "scores": []any{"R", "A", "I"}}}}, check: checkRACI, draw: drawRACI},
		{name: "status-board", useWhen: "Prefer this for workstream RAG states with trends and comments; use option_matrix instead for scoring alternatives against decision criteria.", category: "data-display", exemplar: statusBoardExemplar, keywords: []string{"status board", "rag", "steerco", "workstream status"}, rationale: "RAG dots by workstream and dimension, with trend arrows and comments", description: "3–10 workstreams × 1–5 RAG status columns (grey = not assessed), optional value column (value_header + rows[].value), status_labels words beside the dots, rows[].emphasis tint, up/flat/down trend and comment, with measured status ink", valuesSchema: visualObject(map[string]*Schema{"columns": visualArray(visualString(28), 1, 5), "value_header": visualString(28), "value_headers": visualArray(StringSchema(28), 1, 3), "first_header": StringSchema(28), "comment_header": StringSchema(28), "status_labels": labels, "rows": visualArray(statusRow, 3, 10), "rag_colors": colors, "legend": BooleanSchema()}, "columns", "rows"), example: map[string]any{"columns": []any{"Scope", "Delivery"}, "rows": []any{map[string]any{"workstream": "Platform", "statuses": []any{"green", "amber"}, "trend": "up", "comment": "Test next week"}, map[string]any{"workstream": "Operations", "statuses": []any{"amber", "green"}, "trend": "flat"}, map[string]any{"workstream": "Controls", "statuses": []any{"red", "amber"}, "trend": "down", "comment": "Owner needed"}}}, check: checkStatusBoard, draw: drawStatusBoard},
	}
}

// RACIAccountableCount counts the accountable cells in one RACI row; a combined
// R/A (or A/R) cell holds the accountable party. A row with none is a finding
// about the organisation, reported by the semantic layer as a warning.
func RACIAccountableCount(scores []string) int {
	n := 0
	for _, score := range scores {
		if score == "A" || score == "R/A" || score == "A/R" {
			n++
		}
	}
	return n
}
func checkRACI(v map[string]any) error {
	roles := visualItems(v, "roles")
	// Every problem of the matrix is reported at once, so one call clears them.
	var problems []string
	for i, raw := range visualItems(v, "activities") {
		scores := visualStrings(visualObj(raw), "scores")
		// A score list shorter than the roles leaves the trailing roles blank
		// (the no-role mark); more scores than roles has no column to land in.
		if len(scores) > len(roles) {
			problems = append(problems, fmt.Sprintf("raci-matrix activities[%d].scores: has %d scores for %d roles; give one responsibility per role (blank or - for none)", i, len(scores), len(roles)))
		}
		if n := RACIAccountableCount(scores); n > 1 {
			problems = append(problems, fmt.Sprintf("raci-matrix activities[%d].scores: allows at most one A, got %d", i, n))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
func drawRACI(c *consultingCanvas, v map[string]any) error {
	roles := visualStrings(v, "roles")
	headers := append([]string{"Activity"}, roles...)
	// The activity column takes about a third of the width, so a sentence-length
	// activity wraps once rather than three times as the roles grow in number.
	activityWeight := max(2.2, .5625*float64(len(roles)))
	// A role column is never narrower than its longest word, so a header does not
	// break mid-word as the roles multiply.
	widest := 0.0
	for _, role := range roles {
		for _, word := range strings.Fields(role) {
			if w, err := textfit.MeasureStyledLineWidth(word, c.ctx.Theme.BodyFont, 12, true); err == nil {
				widest = max(widest, float64(w)*1.15+100000)
			}
		}
	}
	if total := c.w * types.EMUPerPoint; widest > total/(activityWeight+float64(len(roles))) {
		activityWeight = max(1.5, total/widest-float64(len(roles)))
	}
	table := &jsonschema.TableInput{Headers: headers, ColumnWidths: []float64{activityWeight}, ColumnAlignments: []string{"left"}}
	for range roles {
		table.ColumnWidths = append(table.ColumnWidths, 1)
		table.ColumnAlignments = append(table.ColumnAlignments, "center")
	}
	oneEach := true
	for _, raw := range visualItems(v, "activities") {
		row := visualObj(raw)
		cells := []jsonschema.TableCellInput{{Content: visualStr(row, "activity")}}
		scores := visualStrings(row, "scores")
		oneEach = oneEach && RACIAccountableCount(scores) == 1
		for len(scores) < len(roles) {
			scores = append(scores, "")
		}
		for _, score := range scores {
			// A blank cell is the no-role mark: an empty run renders at the
			// renderer's 18pt default and stretches its row past the frame.
			if score == "" || score == "-" {
				score = "–"
			}
			cells = append(cells, jsonschema.TableCellInput{Content: score})
		}
		table.Rows = append(table.Rows, cells)
	}
	c.table = table
	c.tableLegend = raciLegend(v, oneEach)
	return nil
}

// legendOff reports an author's legend: false, which drops the caption under a
// responsibility matrix or status board.
func legendOff(v map[string]any) bool {
	on, set := v["legend"].(bool)
	return set && !on
}

// raciLegend names only the letters the matrix uses (a combined R/A cell
// counts as both) and the no-role mark only when a cell is blank: a legend
// entry for a mark that is not drawn is noise. It is "" when the author turned
// the legend off.
func raciLegend(v map[string]any, oneEach bool) string {
	if legendOff(v) {
		return ""
	}
	used := map[string]bool{}
	blank := false
	for _, raw := range visualItems(v, "activities") {
		scores := visualStrings(visualObj(raw), "scores")
		if len(scores) < len(visualItems(v, "roles")) {
			blank = true
		}
		for _, score := range scores {
			if score == "" || score == "-" {
				blank = true
			}
			for _, letter := range strings.Split(score, "/") {
				used[letter] = true
			}
		}
	}
	var parts []string
	for _, e := range [][2]string{{"R", "R Responsible"}, {"A", "A Accountable"}, {"C", "C Consulted"}, {"I", "I Informed"}} {
		if !used[e[0]] {
			continue
		}
		if e[0] == "A" && oneEach {
			e[1] += " (one per row)"
		}
		parts = append(parts, e[1])
	}
	if blank {
		parts = append(parts, "– No role")
	}
	return strings.Join(parts, "   ")
}

// statusBoardValueHeaders are the value columns' headers: value_headers, or the
// one value_header.
func statusBoardValueHeaders(v map[string]any) []string {
	if hs := visualStrings(v, "value_headers"); len(hs) > 0 {
		return hs
	}
	if h := visualStr(v, "value_header"); h != "" {
		return []string{h}
	}
	return nil
}

// raciMaxRoles is the widest responsibility matrix drawn: a governance memo
// names up to nine roles (go-slide-creator-9y66e).
const raciMaxRoles = 12

func checkStatusBoard(v map[string]any) error {
	if n := len(visualStrings(v, "value_headers")); n > 0 {
		for i, raw := range visualItems(v, "rows") {
			if got := len(visualStrings(visualObj(raw), "values")); got != n {
				return fmt.Errorf("status-board rows[%d].values requires one value per value_headers entry (%d), got %d", i, n, got)
			}
		}
	}
	for i, raw := range visualItems(v, "rows") {
		if len(visualItems(visualObj(raw), "statuses")) != len(visualItems(v, "columns")) {
			return fmt.Errorf("status-board rows[%d].statuses requires one status per column", i)
		}
	}
	for key, raw := range visualObj(v["rag_colors"]) {
		s, _ := raw.(string)
		if !isCardGridColor(s) {
			return fmt.Errorf("status-board rag_colors.%s must be a theme reference or hex colour", key)
		}
	}
	return nil
}
func drawStatusBoard(c *consultingCanvas, v map[string]any) error {
	columns := visualStrings(v, "columns")
	first := "Workstream"
	if h := visualStr(v, "first_header"); h != "" {
		first = h
	}
	table := &jsonschema.TableInput{Headers: []string{first}, ColumnWidths: []float64{2}, ColumnAlignments: []string{"left"}}
	valueHeaders := statusBoardValueHeaders(v)
	value := len(valueHeaders) > 0
	for _, h := range valueHeaders {
		table.Headers = append(table.Headers, h)
		table.ColumnWidths = append(table.ColumnWidths, 1.6)
		table.ColumnAlignments = append(table.ColumnAlignments, "center")
	}
	table.Headers = append(table.Headers, columns...)
	for range columns {
		table.ColumnWidths = append(table.ColumnWidths, 1)
		table.ColumnAlignments = append(table.ColumnAlignments, "center")
	}
	trend, comment := false, false
	for _, raw := range visualItems(v, "rows") {
		r := visualObj(raw)
		trend = trend || visualStr(r, "trend") != ""
		comment = comment || visualStr(r, "comment") != ""
	}
	if trend {
		table.Headers = append(table.Headers, "Trend")
		table.ColumnWidths = append(table.ColumnWidths, .8)
		table.ColumnAlignments = append(table.ColumnAlignments, "center")
	}
	if comment {
		table.Headers = append(table.Headers, "Comment")
		if h := visualStr(v, "comment_header"); h != "" {
			table.Headers[len(table.Headers)-1] = h
		}
		table.ColumnWidths = append(table.ColumnWidths, 2.5)
		table.ColumnAlignments = append(table.ColumnAlignments, "left")
	}
	words, wordy := visualObj(v["status_labels"]), v["status_labels"] != nil
	for _, raw := range visualItems(v, "rows") {
		cells, err := statusBoardRow(c, v, visualObj(raw), words, wordy, len(valueHeaders), trend, comment)
		if err != nil {
			return err
		}
		table.Rows = append(table.Rows, cells)
	}
	c.table = table
	if wordy || value {
		c.tablePreferPt = 14
	}
	// A worded rating names itself, so only the trend arrows need a key; a
	// board of dots alone keys the colours in use.
	switch {
	case legendOff(v):
	case wordy && trend:
		c.tableLegend = "↑ Improving  → Stable  ↓ Deteriorating"
	case wordy:
	default:
		c.tableLegend = statusBoardLegend(v, trend)
		if err := c.setStatusKey(v, trend); err != nil {
			return err
		}
	}
	return nil
}

// statusBoardLegend names only the ratings and trend arrows the board
// draws: a legend entry for an unused colour or arrow is noise.
func statusBoardLegend(v map[string]any, trend bool) string {
	used := map[string]bool{}
	for _, raw := range visualItems(v, "rows") {
		for _, s := range visualStrings(visualObj(raw), "statuses") {
			used[s] = true
		}
	}
	var parts []string
	for _, e := range statusKeyEntries {
		if used[e[0]] {
			parts = append(parts, "● "+e[1])
		}
	}
	if len(parts) == 0 {
		for _, e := range statusKeyEntries[:3] {
			parts = append(parts, "● "+e[1])
		}
	}
	legend := strings.Join(parts, "   ")
	if trend {
		legend += "   " + statusTrendKey
	}
	return legend
}

// statusKeyEntries are the key's ratings, worst first.
var statusKeyEntries = [][2]string{{"red", "Red: off track"}, {"amber", "Amber: at risk"}, {"green", "Green: on track"}, {"grey", "Grey: not assessed"}}

const statusTrendKey = "↑ Improving  → Stable  ↓ Deteriorating"

// statusKey is one rating of the key: its dot colour and words.
type statusKey struct{ ink, words string }

// setStatusKey names the ratings the board's key draws, each in its own
// colour: a key of black dots does not say which dot is which
// (go-slide-creator-73kyc).
func (c *consultingCanvas) setStatusKey(v map[string]any, trend bool) error {
	legend := c.tableLegend
	for _, e := range statusKeyEntries {
		if !strings.Contains(legend, "● "+e[1]) {
			continue
		}
		ink, err := consultingStatusInk(c.ctx, e[0], visualObj(v["rag_colors"]))
		if err != nil {
			return err
		}
		c.statusKeys = append(c.statusKeys, statusKey{ink: ink, words: e[1]})
	}
	if trend {
		c.statusKeys = append(c.statusKeys, statusKey{words: statusTrendKey})
	}
	return nil
}

// statusKeyRow draws the key as coloured dots beside their words. It reports
// false when there is no coloured key or one line cannot hold it, and the
// plain text legend is drawn instead.
func (c *consultingCanvas) statusKeyRow(legendH float64) (jsonschema.GridRowInput, bool) {
	const dot, dotGap, itemGap, topPt = 10.0, 3.0, 8.0, 3.6
	if len(c.statusKeys) == 0 {
		return jsonschema.GridRowInput{}, false
	}
	// The key holds the renderer's 12pt floor; each box keeps slack for a
	// renderer whose face runs wider.
	const widthSlack = 1.2
	lineH := scaleBodyPt * contentLineHeight
	var layers []jsonschema.LayerInput
	add := func(x, y, w, h float64, geometry string, fill, text json.RawMessage) {
		layers = append(layers, jsonschema.LayerInput{Name: fmt.Sprintf("%s-key-%d", c.name, len(layers)), Frame: jsonschema.LayerFrameInput{X: x / c.w, Y: y / legendH, W: w / c.w, H: h / legendH}, Shape: &jsonschema.ShapeSpecInput{Geometry: geometry, Fill: fill, Text: text, TypeScale: "compact"}})
	}
	x := 0.0
	for _, k := range c.statusKeys {
		if k.ink != "" {
			add(x, topPt+(lineH-dot)/2, dot, dot, "ellipse", visualRaw(k.ink), nil)
			x += dot + dotGap
		}
		w := c.raciWordWidth(k.words, scaleBodyPt, false) / types.EMUPerPoint * widthSlack
		if x+w > c.w {
			return jsonschema.GridRowInput{}, false
		}
		text := textBox{Paragraphs: []textPara{visualP(k.words, scaleBodyPt, false)}, Align: "l", VerticalAlign: "t"}.withInsets(topPt).json()
		add(x, 0, w, lineH+2*topPt, "rect", visualRaw("none"), text)
		x += w + itemGap
	}
	return jsonschema.GridRowInput{MinHeight: legendH, MaxHeight: legendH, Cells: []*jsonschema.GridCellInput{{Layers: layers}}}, true
}

// statusBoardRow is one workstream's table row: its name, optional value,
// one rating cell per status, then the optional trend and comment cells.
func statusBoardRow(c *consultingCanvas, v, row, words map[string]any, wordy bool, valueCols int, trend, comment bool) ([]jsonschema.TableCellInput, error) {
	cells := []jsonschema.TableCellInput{{Content: visualStr(row, "workstream")}}
	values := visualStrings(row, "values")
	if len(values) == 0 {
		values = []string{visualStr(row, "value")}
	}
	for i := 0; i < valueCols; i++ {
		cell := ""
		if i < len(values) {
			cell = values[i]
		}
		cells = append(cells, jsonschema.TableCellInput{Content: cell})
	}
	worst := "grey"
	for _, status := range visualStrings(row, "statuses") {
		ink, err := consultingStatusInk(c.ctx, status, visualObj(v["rag_colors"]))
		if err != nil {
			return nil, err
		}
		mark := "●"
		if wordy {
			mark += " " + statusWord(words, status)
		}
		cells = append(cells, jsonschema.TableCellInput{Content: mark, TextColor: ink})
		if statusSeverity(status) > statusSeverity(worst) {
			worst = status
		}
	}
	if trend {
		symbol := map[string]string{"up": "↑", "flat": "→", "down": "↓"}[visualStr(row, "trend")]
		cells = append(cells, jsonschema.TableCellInput{Content: symbol})
	}
	if comment {
		cells = append(cells, jsonschema.TableCellInput{Content: visualStr(row, "comment")})
	}
	if emphasis, _ := row["emphasis"].(bool); emphasis {
		tint, err := statusRowTint(c.ctx, worst, visualObj(v["rag_colors"]))
		if err != nil {
			return nil, err
		}
		for i := range cells {
			cells[i].Conditional = &jsonschema.ConditionalFormatInput{Rule: "always", Fill: tint}
		}
	}
	return cells, nil
}

// statusSeverity orders the ratings for an emphasised row's tint: red worst,
// then amber, then green; grey (not assessed) is the neutral floor.
func statusSeverity(status string) int {
	switch status {
	case "red":
		return 3
	case "amber":
		return 2
	case "green":
		return 1
	}
	return 0
}

// statusWord is the word set beside a rating dot: the author's status_labels
// entry, or the colour name.
func statusWord(labels map[string]any, status string) string {
	if w, _ := labels[status].(string); w != "" {
		return w
	}
	if status == "grey" {
		return "Not assessed"
	}
	return strings.ToUpper(status[:1]) + status[1:]
}

// statusRowTint is a pale wash of the row's worst status colour (12% ink over
// the table paper) so an emphasised row stands out while the dark row text
// and the status ink keep their contrast.
func statusRowTint(ctx ExpandContext, status string, overrides map[string]any) (string, error) {
	hex, err := consultingStatusInk(ctx, status, overrides)
	if err != nil {
		return "", err
	}
	ink, err := svggen.ParseColor(hex)
	if err != nil {
		return "", err
	}
	paper, err := svggen.ParseColor(thHex(ctx, "lt1", "#FFFFFF"))
	if err != nil {
		return "", err
	}
	mix := func(a, b uint8) uint8 { return uint8(float64(a)*.12 + float64(b)*.88 + .5) }
	return fmt.Sprintf("#%02X%02X%02X", mix(ink.R, paper.R), mix(ink.G, paper.G), mix(ink.B, paper.B)), nil
}
func consultingStatusInk(ctx ExpandContext, status string, overrides map[string]any) (string, error) {
	palette := map[string]string{"red": statusPalette.Red, "amber": statusPalette.Amber, "green": statusPalette.Green, "grey": statusPalette.Neutral}
	color := palette[status]
	if raw, ok := overrides[status].(string); ok && raw != "" {
		color = raw
	}
	ink, err := svggen.ParseColor(thHex(ctx, color, palette[status]))
	if err != nil {
		return "", err
	}
	paper, err := svggen.ParseColor(thHex(ctx, "lt1", "#FFFFFF"))
	if err != nil {
		return "", err
	}
	if ink.ContrastWith(paper) < 3 {
		return "", fmt.Errorf("status-board rag_colors.%s (%s) does not clear 3:1 against the table paper; choose a darker distinguishable status colour", status, color)
	}
	return "#" + strings.TrimPrefix(ink.Hex(), "#"), nil
}
