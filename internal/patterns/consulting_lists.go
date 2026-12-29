package patterns

import (
	"encoding/json"
	"fmt"
	"github.com/sebahrens/json2pptx/svggen"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

func init() {
	for _, p := range consultingListPatterns() {
		Default().Register(p)
	}
}
func consultingListPatterns() []*consultingPattern {
	item := visualObject(map[string]*Schema{"label": visualString(120), "state": EnumSchema("done", "open", "blocked"), "detail": StringSchema(180)}, "label")
	column := visualObject(map[string]*Schema{"heading": StringSchema(60), "paragraphs": visualArray(visualString(700), 1, 4)}, "paragraphs")
	box := visualObject(map[string]*Schema{"heading": visualString(60), "bullets": visualArray(visualString(180), 2, 5)}, "heading", "bullets")
	horizon := visualObject(map[string]*Schema{"title": visualString(60), "timeframe": visualString(40), "items": visualArray(visualString(140), 1, 4)}, "title", "timeframe", "items")
	source := visualObject(map[string]*Schema{"text": visualString(220), "url": StringSchema(300)}, "text")
	return []*consultingPattern{
		{name: "checklist", useWhen: "Prefer this for a list of requirements, each optionally done/open/blocked; use status-board instead when each workstream needs several status dimensions.", category: "narrative", exemplar: checklistExemplar, keywords: []string{"checklist", "tick list", "requirements checklist"}, rationale: "Done/open/blocked requirements retain explicit state and supporting text", description: "3–10 requirements, each with an optional done/open/blocked state (no state: a plain marker and no status text; state_labels rename the words, show_state_words false drops them) and optional detail, at 12pt or refused when the frame is too short", valuesSchema: visualObject(map[string]*Schema{"items": visualArray(item, 3, 10), "state_labels": visualObject(map[string]*Schema{"done": StringSchema(16), "open": StringSchema(16), "blocked": StringSchema(16)}), "show_state_words": BooleanSchema()}, "items"), example: map[string]any{"items": []any{map[string]any{"label": "Owners agreed", "state": "done"}, map[string]any{"label": "Test results", "state": "open"}, map[string]any{"label": "Approval", "state": "blocked"}}}, draw: drawConsultingChecklist},
		{name: "prose-2col", useWhen: "Prefer this for running paragraphs in two columns; use comparison-2col instead for aligned pairs of comparable facts.", category: "narrative", exemplar: prose2colExemplar, keywords: []string{"running prose", "memo", "two column prose"}, rationale: "Two readable prose columns with optional headings", description: "Two balanced columns of 1–4 running prose paragraphs, with optional headings and a measured 12pt floor", valuesSchema: visualObject(map[string]*Schema{"columns": visualArray(column, 2, 2)}, "columns"), example: map[string]any{"columns": []any{map[string]any{"heading": "What changed", "paragraphs": []any{"Demand has shifted toward managed services."}}, map[string]any{"heading": "What follows", "paragraphs": []any{"Build delivery capacity before adding new markets."}}}}, draw: drawConsultingProse},
		{name: "ipo-flow", useWhen: "Prefer this for exactly three input, process and output boxes; use process-flow instead for a longer sequence of individual steps.", category: "structural", keywords: []string{"input process output", "ipo flow", "inputs and outputs"}, rationale: "Three headed boxes with supporting bullet lists and connecting arrows", description: "Input → process → output: exactly three headed boxes, each with 2–5 bullets and native arrow connectors", valuesSchema: visualObject(map[string]*Schema{"boxes": visualArray(box, 3, 3)}, "boxes"), example: map[string]any{"boxes": []any{map[string]any{"heading": "Input", "bullets": []any{"Requests", "Evidence"}}, map[string]any{"heading": "Process", "bullets": []any{"Assess", "Decide"}}, map[string]any{"heading": "Output", "bullets": []any{"Owner", "Next action"}}}}, draw: drawConsultingIPO},
		{name: "three-horizons", useWhen: "Prefer this for core, adjacent and future growth initiatives across three horizons; use timeline-vertical instead for dated milestones.", category: "structural", keywords: []string{"three horizons", "growth horizons", "s curve"}, rationale: "Three ascending growth bands, each with a timeframe and initiatives", description: "Three ascending strategy bands, each with title, timeframe and 1–4 initiatives", valuesSchema: visualObject(map[string]*Schema{"horizons": visualArray(horizon, 3, 3)}, "horizons"), example: map[string]any{"horizons": []any{map[string]any{"title": "Horizon 1", "timeframe": "Now", "items": []any{"Protect the core"}}, map[string]any{"title": "Horizon 2", "timeframe": "Next", "items": []any{"Scale adjacencies"}}, map[string]any{"title": "Horizon 3", "timeframe": "Future", "items": []any{"Create new engines"}}}}, draw: drawConsultingHorizons},
		{name: "sources-list", useWhen: "Prefer this for a numbered appendix bibliography; use each slide's source field instead for attribution tied to one visual.", category: "narrative", exemplar: sourcesListExemplar, keywords: []string{"bibliography", "sources appendix", "reference list"}, rationale: "Numbered sources with optional URLs at appendix density", description: "4–16 numbered appendix sources with optional URLs, set at 12–14pt", valuesSchema: visualObject(map[string]*Schema{"entries": visualArray(source, 4, 16)}, "entries"), example: map[string]any{"entries": []any{map[string]any{"text": "Management interviews"}, map[string]any{"text": "Finance plan, FY26"}, map[string]any{"text": "Customer survey"}, map[string]any{"text": "Market statistics", "url": "https://example.org/research"}}}, draw: drawConsultingSources},
	}
}
func drawConsultingChecklist(c *consultingCanvas, v map[string]any) error {
	var err error
	// The larger body size when every row holds its text, else the 12pt floor.
	// Under a growing type scale the label takes the lead step over a body-step
	// detail (the 18/14 ladder) before the written 14pt pair
	// (go-slide-creator-jbugk).
	pairs := [][2]float64{{scaleSubheadPt, scaleSubheadPt}, {scaleBodyPt, scaleBodyPt}}
	if c.ctx.growsType() {
		pairs = append([][2]float64{{scaleLeadPt, scaleSubheadPt}}, pairs...)
	}
	// A list long enough for two columns tries one column too before it steps down:
	// a short list reads larger in a single column than at the smaller step in
	// two, which left half a slide empty (go-slide-creator-z6929).
	natural := 1
	if len(visualItems(v, "items")) > 6 {
		natural = 2
	}
	for _, pair := range pairs {
		for columns := natural; columns >= 1; columns-- {
			c.layers = nil
			if err = drawChecklistAt(c, v, pair[0], pair[1], columns); err == nil {
				return nil
			}
		}
	}
	return err
}
func drawChecklistAt(c *consultingCanvas, v map[string]any, labelPt, detailPt float64, columns int) error {
	items := visualItems(v, "items")
	rows := (len(items) + columns - 1) / columns
	rowH := c.h / float64(rows)
	width := c.w
	if columns == 2 {
		width = (c.w - 20) / 2
	}
	showWords := true
	if b, ok := v["show_state_words"].(bool); ok {
		showWords = b
	}
	colors := map[string]string{"done": statusPalette.Green, "open": statusPalette.Neutral, "blocked": statusPalette.Red}
	for i, raw := range items {
		item := visualObj(raw)
		row, column := i%rows, i/rows
		x := float64(column) * (width + 20)
		y := float64(row) * rowH
		state := visualStr(item, "state")
		diam := 10.0
		// A state draws a coloured dot and is named in words; no state, no
		// status: a plain square marker and the label alone.
		marker, label := "rect", visualStr(item, "label")
		fill := treeFill("accent1", 50000, 50000)
		word := ""
		if state != "" {
			marker = "ellipse"
			if showWords {
				word = checklistStateWord(v, state)
			}
			fill = visualRaw(colors[state])
		}
		if err := c.shapeFill(x+5, y+rowH/2-diam/2, diam, diam, marker, fill, nil); err != nil {
			return err
		}
		lines := []textPara{visualP(label, labelPt, true)}
		if detail := visualStr(item, "detail"); detail != "" {
			lines = append(lines, visualP(detail, detailPt, false))
		}
		labelW := width - 20
		if word != "" {
			// The state is a column of its own at the row's right edge, the
			// coloured marker's word, not a dash trailing the label: every
			// row's status reads down one line (go-slide-creator-m273o).
			statusW := checklistStatusWidth(word, detailPt, labelW)
			labelW -= statusW
			status := visualP(word, detailPt, false)
			if err := c.textAligned(x+20+labelW, y, statusW, rowH, "r", []textPara{status}); err != nil {
				return err
			}
		}
		if err := c.textTight(x+20, y, labelW, rowH, lines); err != nil {
			return err
		}
		if row > 0 {
			if err := c.rule(x+20, y, width-20, .5, "dk1"); err != nil {
				return err
			}
		}
	}
	return nil
}

// checklistStatusWidth is the width of the status column for word at sizePt:
// its estimated advance plus the frame insets, at most a third of the row.
func checklistStatusWidth(word string, sizePt, rowW float64) float64 {
	w := float64(len([]rune(word)))*sizePt*0.62 + 2*defaultShapeInsetLRPt + 6
	return math.Min(w, rowW/3)
}

// checklistStateWord is the word set after a labelled item: the author's
// state_labels entry, or the state's own name.
func checklistStateWord(v map[string]any, state string) string {
	if w, _ := visualObj(v["state_labels"])[state].(string); w != "" {
		return w
	}
	return state
}
func drawConsultingProse(c *consultingCanvas, v map[string]any) error {
	// The largest (heading, body) pair whose columns the frame holds; the
	// written 14/12pt pair is the floor (go-slide-creator-yuw4b). The height
	// estimate runs above the rendered height, so a grown pair may take the
	// whole frame: held to 90% of it, running prose stopped a step early and
	// left the lower third empty (go-slide-creator-runcd). A grown pair keeps
	// its paragraph space; only the floor gives it up. A compact deck keeps
	// the written pair.
	pairs := [][2]float64{{scaleSubheadPt, scaleBodyPt}}
	if c.ctx.growsType() {
		pairs = [][2]float64{{scaleLeadPt, proseMidBodyPt}, {scaleLeadPt, scaleSubheadPt}, {scaleSubheadPt, scaleBodyPt}}
		if c.ctx.typeScaleMode() == typeScalePresentation {
			// Sparse prose reaches body size (18pt) before the slide is
			// reported as underused (go-slide-creator-oqo1s).
			pairs = append([][2]float64{{scaleLeadPt, scaleLeadPt}}, pairs...)
		}
	}
	var err error
	for i, pair := range pairs {
		c.layers = nil
		if err = drawProseAt(c, v, pair[0], pair[1], c.h, i == len(pairs)-1); err == nil {
			return nil
		}
	}
	return err
}

// proseMidBodyPt is the body step between the 14pt subhead and the 18pt lead.
const proseMidBodyPt = 16.0

// listGrowFill is the share of the frame a source list may take at a larger
// step than the written one.
const listGrowFill = 0.9

// proseColumn is one prose-2col column as drawn: its heading box (nil without
// a heading) and its body box.
type proseColumn struct{ head, body json.RawMessage }

// proseColumns sets the columns at one type step with gapPt between two
// paragraphs, and returns the heights the heading row and the body row need.
func proseColumns(c *consultingCanvas, v map[string]any, headingPt, bodyPt, gapPt, width float64) (out []proseColumn, headH, bodyH float64) {
	textW := width - 2*defaultShapeInsetLRPt
	// The heading box and the body box meet: each gives up most of its margin
	// on that edge, and the unfilled body box gives up its bottom margin too,
	// which buys the columns a line of room.
	need := func(raw json.RawMessage, insets float64) float64 {
		return shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, textW) + insets
	}
	for _, raw := range visualItems(v, "columns") {
		col := visualObj(raw)
		var column proseColumn
		if heading := visualStr(col, "heading"); heading != "" {
			column.head = withTextInsetSides(textOf("l", "t", visualP(heading, headingPt, true)), proseHeadInsetPt, "inset_bottom")
			headH = max(headH, need(column.head, defaultShapeInsetTBPt+proseHeadInsetPt))
		}
		var lines []textPara
		paras := visualStrings(col, "paragraphs")
		for i, para := range paras {
			line := visualP(para, bodyPt, false)
			// Off the type scale, so marked for the render to keep it.
			line.Figure = bodyPt == proseMidBodyPt
			if i < len(paras)-1 {
				line.SpaceAfter = gapPt
			}
			lines = append(lines, line)
		}
		column.body = withTextInsetSides(textOf("l", "t", lines...), proseHeadInsetPt, "inset_bottom")
		top := defaultShapeInsetTBPt
		if column.head != nil {
			column.body = withTextInsetSides(column.body, proseHeadInsetPt, "inset_top")
			top = proseHeadInsetPt
		}
		// The estimate does not count space_after.
		bodyH = max(bodyH, need(column.body, top+proseHeadInsetPt)+gapPt*float64(max(len(paras)-1, 0)))
		out = append(out, column)
	}
	return out, headH, bodyH
}

// drawProseAt draws the two columns at one type step inside h. The headings
// share one row, so both bodies start on one line however many lines a heading
// wraps to, and paragraphs stand apart (go-slide-creator-ddwvm). A column that
// would not fit with its paragraph space takes half of it, then (at the floor
// step only) none, before it is refused.
func drawProseAt(c *consultingCanvas, v map[string]any, headingPt, bodyPt, h float64, floor bool) error {
	gap := 20.0
	width := (c.w - gap) / 2
	var (
		cols         []proseColumn
		headH, bodyH float64
	)
	space := math.Round(bodyPt * proseParaGapEm)
	gaps := []float64{space, math.Floor(space / 2)}
	if floor {
		gaps = append(gaps, 0)
	}
	for _, gapPt := range gaps {
		cols, headH, bodyH = proseColumns(c, v, headingPt, bodyPt, gapPt, width)
		if headH+bodyH <= h+.1 {
			break
		}
	}
	need := headH + bodyH
	if need > h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", need, h))
	}
	tallest := math.Min(c.h, need*1.06+4) // slack: see drawSourcesAt
	// Both columns start on one line, set at the composition policy's optical
	// centre of the frame instead of hung from its top.
	y := shapegrid.ComposeOpticalTop * (c.h - tallest)
	for i, col := range cols {
		x := float64(i) * (width + gap)
		if col.head != nil {
			if err := c.shape(x, y, width, headH, "rect", "none", col.head); err != nil {
				return err
			}
		}
		if err := c.shape(x, y+headH, width, tallest-headH, "rect", "none", col.body); err != nil {
			return err
		}
	}
	return nil
}

// proseHeadInsetPt is the margin on each side of the seam between a heading
// and its paragraphs.
const proseHeadInsetPt = 4.0

// proseParaGapEm is the space between two prose paragraphs, in body sizes.
const proseParaGapEm = 0.6

// ipo-flow and three-horizons are sparse exhibits in large boxes, so their type
// grows with the room the box has, up to the 28pt display step, and each box is
// then sized to that text (go-slide-creator-i9qb1). The sparse steps (20 and
// 24pt) are marked "figure" so the render keeps the measured size.

// stageStepPt is one size step of a stage box: heading, the line under it
// (three-horizons' timeframe) and the list items.
type stageStepPt struct{ head, sub, item float64 }

// writtenStageStep is the step the two patterns are written at, the floor of the ladder.
var writtenStageStep = stageStepPt{scaleSubheadPt, scaleBodyPt, scaleBodyPt}

// stageSteps is the ladder for the deck's type scale, largest first. Compact
// keeps the written sizes.
func (c ExpandContext) stageSteps() []stageStepPt {
	if !c.growsType() {
		return []stageStepPt{writtenStageStep}
	}
	return []stageStepPt{
		{scaleDisplayPt, sparseBodyMidPt, sparseBodyTopPt},
		{sparseHeadPt, scaleLeadPt, sparseBodyMidPt},
		{sparseBodyMidPt, scaleSubheadPt, scaleLeadPt},
		{scaleLeadPt, scaleSubheadPt, scaleSubheadPt},
		writtenStageStep,
	}
}

func stageP(text string, size float64, bold bool) textPara {
	p := visualP(text, size, bold)
	p.Figure = isSparseStepPt(size)
	return p
}

// stageBoxHeightPt is the height a top-anchored stage text needs in a box of
// width.
func (c *consultingCanvas) stageBoxHeightPt(width float64, lines []textPara) float64 {
	return shapeTextHeightPt(c.ctx.Theme.BodyFont, textOf("l", "t", lines...), width-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
}

// wordsFit reports whether every word of lines stays whole in a box of width:
// a grown size must never break a word.
func (c *consultingCanvas) wordsFit(width float64, lines []textPara) bool {
	room := (width - 2*defaultShapeInsetLRPt) * float64(types.EMUPerPoint)
	for _, line := range lines {
		for _, word := range strings.Fields(line.Content) {
			m, err := textfit.MeasureStyledLineWidth(word, c.ctx.Theme.BodyFont, line.Size, line.Bold)
			if err == nil && float64(m)*1.08 > room {
				return false
			}
		}
	}
	return true
}

const (
	// ipoMinBoxShare is the least of the frame's height an ipo-flow box takes
	// (above EXHIBIT_FLOATING's 46%), ipoGrowShare the most a grown step's text
	// and padding may take, and ipoTextFill the share of a box its text covers
	// when the frame has the room to set the box around it.
	ipoMinBoxShare = 0.58
	ipoGrowShare   = 0.85
	ipoTextFill    = 0.68
	ipoBoxPadPt    = 12.0
)

// drawConsultingIPO draws three boxes around the tallest one's text, centred on
// the frame's optical line: boxes stretched to the frame around two short
// bullets were mostly empty fill (go-slide-creator-j9uzo).
func drawConsultingIPO(c *consultingCanvas, v map[string]any) error {
	gap := 24.0
	width := (c.w - 2*gap) / 3
	boxes := visualItems(v, "boxes")
	var (
		lines   [][]textPara
		tallest float64
	)
	steps := c.ctx.stageSteps()
	for i, step := range steps {
		lines, tallest = lines[:0], 0
		whole := true
		for _, raw := range boxes {
			box := visualObj(raw)
			text := []textPara{stageP(visualStr(box, "heading"), step.head, true)}
			for _, item := range visualStrings(box, "bullets") {
				text = append(text, stageP("• "+item, step.item, false))
			}
			lines = append(lines, text)
			tallest = max(tallest, c.stageBoxHeightPt(width, text))
			whole = whole && c.wordsFit(width, text)
		}
		if i == len(steps)-1 || (whole && tallest*1.06+2*ipoBoxPadPt <= ipoGrowShare*c.h) {
			break
		}
	}
	if tallest > c.h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", tallest, c.h))
	}
	textH := math.Min(c.h, tallest*1.06+4) // slack: see drawSourcesAt
	boxH := math.Min(c.h, max(ipoMinBoxShare*c.h, textH/ipoTextFill, textH+2*ipoBoxPadPt))
	y := shapegrid.ComposeOpticalTop * (c.h - boxH)
	for i := range boxes {
		x := float64(i) * (width + gap)
		if err := c.shape(x, y, width, boxH, "rect", "lt2", nil); err != nil {
			return err
		}
		// Top-anchored in one shared block, so the three headings align.
		if err := c.textAnchored(x, y+(boxH-textH)/2, width, textH, "t", "l", lines[i]); err != nil {
			return err
		}
		if i < 2 {
			if err := c.shape(x+width+3, y+boxH/2-7, gap-6, 14, "rightArrow", c.ctx.DefaultAccent(), nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// Three horizons: a rising staircase that takes most of the frame, its type as
// large as the shortest step holds (go-slide-creator-ls5qd, -i9qb1). Title and
// initiatives hang from the top of each step; the timeframes stand on the
// shared base as a time axis, so a taller step is not empty below its text.
const (
	// horizonRiseFrac is each step's rise over the one before it: small enough
	// that the tallest step is not mostly empty under its text.
	horizonRiseFrac = 0.10
	// horizonTopFrac is the height of the tallest step.
	horizonTopFrac   = 0.84
	horizonTextTopPt = 8.0
)

func drawConsultingHorizons(c *consultingCanvas, v map[string]any) error {
	width := c.w / 3
	horizons := visualItems(v, "horizons")
	rise := c.h * horizonRiseFrac
	var (
		texts, times [][]textPara
		need         []float64
		top, timeH   float64
	)
	steps := c.ctx.stageSteps()
	for i, st := range steps {
		texts, times, need, top, timeH = texts[:0], times[:0], need[:0], c.h*horizonTopFrac, 0
		// Initiatives stay under the title: 20pt is their ceiling.
		itemPt := math.Min(st.item, sparseBodyMidPt)
		fits := true
		for _, raw := range horizons {
			h := visualObj(raw)
			lines := []textPara{stageP(visualStr(h, "title"), st.head, true)}
			for _, item := range visualStrings(h, "items") {
				lines = append(lines, stageP("• "+item, itemPt, false))
			}
			when := []textPara{stageP(visualStr(h, "timeframe"), st.sub, false)}
			texts, times = append(texts, lines), append(times, when)
			timeH = max(timeH, c.stageBoxHeightPt(width-8, when))
			fits = fits && c.wordsFit(width-8, lines) && c.wordsFit(width-8, when)
		}
		for j, lines := range texts {
			// Measured as textAnchored measures it, with the slack of
			// drawSourcesAt, the air above and the timeframe below.
			n := c.stageBoxHeightPt(width-8, lines)*1.04 + horizonTextTopPt + timeH
			need = append(need, n)
			above := float64(len(horizons)-1-j) * rise
			fits = fits && n <= c.h*horizonTopFrac-above
			// The tallest step must leave this one room for its text.
			top = max(top, n+above)
		}
		if fits || i == len(steps)-1 {
			break
		}
	}
	top = min(top, c.h)
	bottom := c.h - (c.h-top)/2
	for i := range texts {
		x := float64(i) * width
		stepH := top - float64(len(texts)-1-i)*rise
		y := bottom - stepH
		if need[i] > stepH+.1 {
			// A step too short for its text takes the whole frame below it.
			stepH = c.h - y
		}
		if err := c.shape(x, y, width-8, stepH, "rect", "lt2", nil); err != nil {
			return err
		}
		if ink, ok := accentInkOn(c.ctx, c.ctx.DefaultAccent(), fillTone{Color: "lt2"}, svggen.WCAGAANormal); ok && len(texts[i]) > 0 {
			texts[i][0].Color = ink
		}
		if err := c.textAnchored(x, y+horizonTextTopPt, width-8, stepH-horizonTextTopPt-timeH, "t", "l", texts[i]); err != nil {
			return err
		}
		if err := c.textAnchored(x, y+stepH-timeH, width-8, timeH, "b", "l", times[i]); err != nil {
			return err
		}
	}
	return nil
}
func drawConsultingSources(c *consultingCanvas, v map[string]any) error {
	// The written 10pt appendix size, or the largest step up from it whose
	// list fills at most listGrowFill of the frame (go-slide-creator-yuw4b).
	steps := []float64{scaleSubheadPt, scaleBodyPt, scaleCaptionPt}
	if !c.ctx.growsType() {
		steps = steps[2:]
	}
	var err error
	for i, pt := range steps {
		c.layers = nil
		h := c.h
		if i < len(steps)-1 {
			h = listGrowFill * c.h
		}
		if err = drawSourcesAt(c, v, pt, h, i == len(steps)-1); err == nil {
			return nil
		}
	}
	return err
}

// sourcesNumberColPt is the width of the numeral column of a source row, and
// sourcesRowPadPt / sourcesRowGapMaxPt the padding and widest breathing room a
// row takes around its text.
const (
	sourcesNumberColPt = 48.0
	sourcesRowPadPt    = 1.0
	sourcesRowGapMaxPt = 14.0
)

// drawSourcesAt draws the entries as a numbered list: an accent numeral in its
// own column, the source beside it, one hairline between rows. The rows share
// the spare height as breathing room (go-slide-creator-7aa56: the run-in block
// of 10pt lines read as an empty slide with a smudge).
func drawSourcesAt(c *consultingCanvas, v map[string]any, pt, h float64, last bool) error {
	rows := c.layers
	if err := drawSourceRows(c, v, pt, h); err != nil {
		if !last {
			return err // a smaller step may still hold the ruled rows
		}
		// A long list at the smallest step keeps the run-in block, which packs
		// tighter than ruled rows: the content is never refused for the design.
		c.layers = rows
		return drawSourcesRunIn(c, v, pt, h)
	}
	return nil
}

func drawSourceRows(c *consultingCanvas, v map[string]any, pt, h float64) error {
	items := visualItems(v, "entries")
	accent := c.ctx.DefaultAccent()
	ink := accentInkOnTone(c.ctx, accent, fillTone{Color: "lt1"}, ringInkContrastMin)
	textW := c.w - sourcesNumberColPt
	needs := make([]float64, len(items))
	total := 0.0
	for i, raw := range items {
		entry := visualObj(raw)
		text := visualStr(entry, "text")
		if url := visualStr(entry, "url"); url != "" {
			text += " — " + url
		}
		para := visualP(strings.TrimSpace(text), pt, false)
		needs[i] = shapeTextHeightPt(c.ctx.Theme.BodyFont, textOf("l", "ctr", para), textW-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt + 2*sourcesRowPadPt
		total += needs[i]
	}
	if total > h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", total, h))
	}
	// Spare height opens the rows a little, never past sourcesRowGapMaxPt each.
	extra := math.Min((h-total)/float64(len(items)), sourcesRowGapMaxPt)
	block := total + extra*float64(len(items))
	y := shapegrid.ComposeOpticalTop * (c.h - block)
	for i, raw := range items {
		entry := visualObj(raw)
		text := visualStr(entry, "text")
		if url := visualStr(entry, "url"); url != "" {
			text += " — " + url
		}
		rowH := needs[i] + extra
		num := textPara{Content: fmt.Sprintf("%d", i+1), Size: pt, Bold: true, Color: ink}
		if err := c.textTight(0, y, sourcesNumberColPt, rowH, []textPara{num}); err != nil {
			return err
		}
		if err := c.textTight(sourcesNumberColPt, y, textW, rowH, []textPara{visualP(strings.TrimSpace(text), pt, false)}); err != nil {
			return err
		}
		if i < len(items)-1 {
			if err := c.rule(0, y+rowH, c.w, 0.75, "lt2"); err != nil {
				return err
			}
		}
		y += rowH
	}
	return nil
}

// drawSourcesRunIn is the dense form of the list: one text block of numbered
// lines, as the appendix size has always drawn it.
func drawSourcesRunIn(c *consultingCanvas, v map[string]any, pt, h float64) error {
	var lines []textPara
	for i, raw := range visualItems(v, "entries") {
		entry := visualObj(raw)
		text := fmt.Sprintf("%d. %s", i+1, visualStr(entry, "text"))
		if url := visualStr(entry, "url"); url != "" {
			text += " — " + url
		}
		lines = append(lines, visualP(strings.TrimSpace(text), pt, false))
	}
	raw := textOf("l", "t", lines...)
	need := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, c.w-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
	if need > h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", need, h))
	}
	// Spare height opens the entries: one box per entry, each as tall as its
	// own text and the same gap between any two (never past
	// sourcesRowGapMaxPt), so the list reads as the slide's content on a tall
	// zone instead of a strip over an empty lower third. The boxes carry their
	// own small margins: measured as shares of one block, the first and last
	// box were taller and their gaps wider (go-slide-creator-runcd).
	if n := float64(len(lines)); n > 1 {
		boxes := make([]json.RawMessage, len(lines))
		heights := make([]float64, len(lines))
		sum := 0.0
		for i, line := range lines {
			boxes[i] = withTextInsetSides(textOf("l", "t", line), heatmapTextInsetPt, "inset_top", "inset_bottom")
			heights[i] = shapeTextHeightPt(c.ctx.Theme.BodyFont, boxes[i], c.w-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt
			sum += heights[i]
		}
		if sum <= h {
			gap := math.Max(math.Min((math.Min(h, 0.95*c.h)-sum)/(n-1), sourcesRowGapMaxPt), 0)
			block := sum + gap*(n-1)
			y := shapegrid.ComposeOpticalTop * (c.h - block)
			for i, box := range boxes {
				if err := c.shape(0, y, c.w, heights[i], "rect", "none", box); err != nil {
					return err
				}
				y += heights[i] + gap
			}
			return nil
		}
	}
	box := math.Min(c.h, need*1.06+4)
	return c.shape(0, shapegrid.ComposeOpticalTop*(c.h-box), c.w, box, "rect", "none", raw)
}
