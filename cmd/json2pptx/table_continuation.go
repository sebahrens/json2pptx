package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// continuationSuffix marks the slide a table continues on.
const continuationSuffix = " (cont.)"

// maxTableContinuations bounds how many continuation slides one deck gets, so
// a table that no frame can hold ends as a refusal and not as a loop.
const maxTableContinuations = 24

// tableContinuation is one table that did not fit its frame and continues on a
// slide of its own (go-slide-creator-vbs4p).
type tableContinuation struct {
	// Slide is the authored slide address ("/slides/3") of the table's frame.
	Slide string
	// Rows is the number of rows moved to the continuation slide.
	Rows int
}

// gridTablePathRE matches a refusal path to a grid cell's table:
// /slides/N/shape_grid/rows/R/cells/C[/grid/rows/R/cells/C]*/table.
var gridTablePathRE = regexp.MustCompile(`^/slides/\d+/shape_grid((?:/rows/\d+/cells/\d+(?:/grid)?)+)/table$`)

var gridStepRE = regexp.MustCompile(`/rows/(\d+)/cells/(\d+)`)

// tableAtGridPath finds the grid cell whose table the refusal path names.
func tableAtGridPath(slide *SlideInput, path string) *jsonschema.GridCellInput {
	m := gridTablePathRE.FindStringSubmatch(path)
	if m == nil || slide.ShapeGrid == nil {
		return nil
	}
	grid := slide.ShapeGrid
	var cell *jsonschema.GridCellInput
	for _, step := range gridStepRE.FindAllStringSubmatch(m[1], -1) {
		r, _ := strconv.Atoi(step[1])
		c, _ := strconv.Atoi(step[2])
		if grid == nil || r >= len(grid.Rows) || c >= len(grid.Rows[r].Cells) {
			return nil
		}
		cell = grid.Rows[r].Cells[c]
		if cell == nil {
			return nil
		}
		grid = cell.Grid
	}
	if cell == nil || cell.Table == nil {
		return nil
	}
	return cell
}

// balancedPageRows is the rows the first page keeps when total rows continue
// over pages that each hold at most fit: the pages are made equal, so a 14-row
// table on a 12-row frame draws 7 + 7 and not 12 + 2 (a last page of two rows
// reads as an accident). It never exceeds fit, so the balanced page still
// fits the frame that held fit rows.
func balancedPageRows(total, fit int) int {
	if fit < 1 || total <= fit {
		return fit
	}
	pages := (total + fit - 1) / fit
	return (total + pages - 1) / pages
}

// keptRowsFor is how many rows the frame holds, from the refusal's own
// guidance, backed up to a row boundary no row_span crosses.
func keptRowsFor(loss *patterns.ValidationError, rows [][]jsonschema.TableCellInput) int {
	kept := 0
	if loss.Fix != nil {
		kept = intParam(loss.Fix.Params, "visible_rows")
	}
	kept = min(kept, len(rows)-1)
	if kept < 0 {
		kept = 0
	}
	kept = balancedPageRows(len(rows), kept)
	for ; kept > 0; kept-- {
		crossed := false
		for r := 0; r < kept && !crossed; r++ {
			for _, c := range rows[r] {
				if c.RowSpan > 1 && r+c.RowSpan > kept {
					crossed = true
					break
				}
			}
		}
		if !crossed {
			break
		}
	}
	return kept
}

// tableContinuationPlan is what continueTable would do for a refusal: the
// table, the rows its frame keeps and where the rest goes.
type tableContinuationPlan struct {
	slide     *SlideInput
	table     *jsonschema.TableInput
	kept      int
	gridCell  *jsonschema.GridCellInput
	moveWhole bool
	// splitRow is set when the frame holds no whole row and the first row is
	// a stack of lines (a bulleted cell): its lines are dealt over two pages.
	splitRow bool
	place    func(*jsonschema.TableInput)
}

// canContinueTable reports whether continueTable would continue the refused
// table, without changing the deck. Validation uses it to give the verdict
// generation reaches: a table that continues is not a table that is lost.
func canContinueTable(input *PresentationInput, inputIdx int, loss *patterns.ValidationError) bool {
	_, ok := planTableContinuation(input, inputIdx, loss)
	return ok
}

func planTableContinuation(input *PresentationInput, inputIdx int, loss *patterns.ValidationError) (tableContinuationPlan, bool) {
	if input == nil || loss == nil || inputIdx < 0 || inputIdx >= len(input.Slides) || loss.Code != patterns.ErrCodeTableRowsTruncated {
		return tableContinuationPlan{}, false
	}
	slide := &input.Slides[inputIdx]
	var table *jsonschema.TableInput
	var place func(*jsonschema.TableInput)
	var gridCell *jsonschema.GridCellInput
	switch cell := tableAtGridPath(slide, loss.Path); {
	case cell != nil:
		table = cell.Table
		gridCell = cell
		place = func(t *jsonschema.TableInput) { cell.Table = t }
	default:
		idx, t := contentTableAtPath(slide, loss.Path)
		if t == nil {
			return tableContinuationPlan{}, false
		}
		table = t
		place = func(t *jsonschema.TableInput) { slide.Content[idx].TableValue = t }
	}
	if len(table.Rows) < 1 {
		return tableContinuationPlan{}, false
	}
	kept := keptRowsFor(loss, table.Rows)
	// A frame that holds no row at all hands the whole table to the next slide
	// and says so in its place, when something else shares the slide; a table
	// that is the whole slide has nowhere to go.
	moveWhole := kept < 1 && gridCell != nil && gridCellCount(slide.ShapeGrid) > 1
	splitRow := kept < 1 && !moveWhole && splittableRow(table.Rows[0])
	if kept < 1 && !moveWhole && !splitRow {
		return tableContinuationPlan{}, false
	}
	return tableContinuationPlan{slide: slide, table: table, kept: kept, gridCell: gridCell, moveWhole: moveWhole, splitRow: splitRow, place: place}, true
}

// tableCellLines is the lines of a cell that are separate paragraphs.
func tableCellLines(c jsonschema.TableCellInput) []string {
	return strings.Split(c.Content, "\n")
}

// splittableRow reports whether a row can be dealt over two pages by its
// lines: some cell holds at least two, and no cell spans rows or columns that
// a cut would tear.
func splittableRow(row []jsonschema.TableCellInput) bool {
	multi := false
	for _, c := range row {
		if c.RowSpan > 1 || c.ColSpan > 1 {
			return false
		}
		multi = multi || len(tableCellLines(c)) >= 2
	}
	return multi
}

// splitRowLines deals a row's lines over two rows, each cell cut at the middle
// of its own lines, so a row too tall for any page continues on the next one
// with every line kept and in order. A cell of one line stays on the first.
func splitRowLines(row []jsonschema.TableCellInput) (top, bottom []jsonschema.TableCellInput) {
	top = make([]jsonschema.TableCellInput, len(row))
	bottom = make([]jsonschema.TableCellInput, len(row))
	for i, c := range row {
		lines := tableCellLines(c)
		cut := (len(lines) + 1) / 2
		top[i], bottom[i] = c, c
		top[i].Content = strings.Join(lines[:cut], "\n")
		bottom[i].Content = strings.Join(lines[cut:], "\n")
	}
	return top, bottom
}

// continueTable moves the rows a table cannot hold onto a continuation slide
// right after the table's own, repeating the header row, and trims the table
// to the rows its frame holds. It reports false when the refusal is not a
// table this can continue (a table that holds no row at all and is the whole
// slide has nowhere to go). The authored slides keep their address: every
// slide carries a SlideOrigin from here on.
func continueTable(input *PresentationInput, inputIdx int, loss *patterns.ValidationError) (tableContinuation, bool) {
	plan, ok := planTableContinuation(input, inputIdx, loss)
	if !ok {
		return tableContinuation{}, false
	}
	slide, table, kept, gridCell, moveWhole, place := plan.slide, plan.table, plan.kept, plan.gridCell, plan.moveWhole, plan.place
	rest := *table
	rest.Rows = append([][]jsonschema.TableCellInput(nil), table.Rows[kept:]...)
	head := *table
	head.Rows = append([][]jsonschema.TableCellInput(nil), table.Rows[:kept]...)
	if plan.splitRow {
		top, bottom := splitRowLines(table.Rows[0])
		head.Rows = [][]jsonschema.TableCellInput{top}
		rest.Rows = append([][]jsonschema.TableCellInput{bottom}, table.Rows[1:]...)
	}

	next := continuationSlide(slide, &rest)
	deckinput.KeepSlideAddresses(input.Slides)
	address := "/slides/" + strconv.Itoa(inputIdx)
	if o := input.Slides[inputIdx].Origin; o != nil && o.Pointer != "" {
		address = o.Pointer
	}
	next.Origin = &deckinput.SlideOrigin{Pointer: address, Generated: true, Continuation: true}
	if moveWhole {
		gridCell.Table = nil
		gridCell.Shape = tableMovedNote()
	} else {
		place(&head)
	}

	slides := make([]SlideInput, 0, len(input.Slides)+1)
	slides = append(slides, input.Slides[:inputIdx+1]...)
	slides = append(slides, next)
	slides = append(slides, input.Slides[inputIdx+1:]...)
	input.Slides = slides
	return tableContinuation{Slide: address, Rows: len(rest.Rows)}, true
}

// contentTableAtPath finds the content-level table a /slides/N/content/C
// refusal path names.
func contentTableAtPath(slide *SlideInput, path string) (int, *jsonschema.TableInput) {
	rest := strings.TrimPrefix(path, slidepath.Slide(slidepath.SlideIndex(path)))
	parts := strings.Split(strings.TrimPrefix(rest, "/"), "/")
	if len(parts) < 2 || parts[0] != "content" {
		return -1, nil
	}
	idx, err := strconv.Atoi(parts[1])
	if err != nil || idx < 0 || idx >= len(slide.Content) || slide.Content[idx].TableValue == nil {
		return -1, nil
	}
	return idx, slide.Content[idx].TableValue
}

// continuationSlide is the slide that carries the rest of a table: the
// original's title with the continuation marker, its layout, source and
// footer settings, and the remaining rows alone in the content frame.
func continuationSlide(orig *SlideInput, rest *jsonschema.TableInput) SlideInput {
	return continuationSlideOf(orig, &jsonschema.GridCellInput{Table: rest})
}

// continuationSlideOf is the slide that carries one grid cell alone in the
// content frame, under the original's title with the continuation marker.
func continuationSlideOf(orig *SlideInput, cell *jsonschema.GridCellInput) SlideInput {
	next := SlideInput{
		LayoutID:   orig.LayoutID,
		SlideType:  orig.SlideType,
		Eyebrow:    orig.Eyebrow,
		Headline:   continuedTitle(orig.Headline),
		Source:     orig.Source,
		NoSource:   orig.NoSource,
		SourceLink: orig.SourceLink,
		// The takeaway answers the whole exhibit: it stays on every part, in
		// the same place, so the rows that continue keep their "so what".
		Takeaway:          orig.Takeaway,
		TakeawayPlacement: orig.TakeawayPlacement,
		Transition:        orig.Transition,
		TransitionSpeed:   orig.TransitionSpeed,
		ContrastCheck:     orig.ContrastCheck,
		SectionTitle:      orig.SectionTitle,
		Background:        orig.Background,
		FullFrame:         orig.FullFrame,
		StackedSplit:      orig.StackedSplit,
		ColumnLeftPercent: orig.ColumnLeftPercent,
		SemanticKind:      orig.SemanticKind,
	}
	gridSource := ""
	if orig.ShapeGrid != nil {
		gridSource = orig.ShapeGrid.Source
	}
	for _, item := range orig.Content {
		if !isTitleContent(item) {
			continue
		}
		title := item
		if title.TextValue != nil {
			s := continuedTitle(*title.TextValue)
			title.TextValue = &s
		} else if len(title.Value) > 0 {
			var s string
			if json.Unmarshal(title.Value, &s) == nil {
				title.Value, _ = json.Marshal(continuedTitle(s))
			}
		}
		next.Content = append(next.Content, title)
	}
	next.ShapeGrid = &jsonschema.ShapeGridInput{
		Columns: json.RawMessage("1"),
		Rows:    []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{cell}}},
		Source:  gridSource,
	}
	if g := orig.ShapeGrid; g != nil {
		// The part keeps the grid's own settings (type scale, template body
		// size, frame step, fit policy), so every page of one table draws at
		// one size: the grow ceiling is the same on each.
		next.ShapeGrid.TypeScale = g.TypeScale
		next.ShapeGrid.BodyPt = g.BodyPt
		next.ShapeGrid.FrameStep = g.FrameStep
		next.ShapeGrid.FitPolicy = g.FitPolicy
		next.ShapeGrid.KeepTextSizes = g.KeepTextSizes
	}
	return next
}

func isTitleContent(item ContentInput) bool {
	return item.PlaceholderID == "title" && item.Type == "text"
}

// continuedTitle marks a title as continued, once.
func continuedTitle(title string) string {
	if title == "" || strings.HasSuffix(title, continuationSuffix) {
		return title
	}
	return title + continuationSuffix
}

// isContinuationSlide reports a slide the renderer added for a table's rows.
func isContinuationSlide(s *SlideInput) bool {
	return s.Origin != nil && s.Origin.Continuation
}

// authoredView is the deck without its continuation slides: the slides the
// author wrote, index for index with the compiled DeckSpec, each with the rows
// its frame holds.
func authoredView(input *PresentationInput) *PresentationInput {
	if input == nil {
		return nil
	}
	has := false
	for i := range input.Slides {
		if isContinuationSlide(&input.Slides[i]) {
			has = true
			break
		}
	}
	if !has {
		return input
	}
	view := *input
	view.Slides = make([]SlideInput, 0, len(input.Slides))
	for i := range input.Slides {
		if !isContinuationSlide(&input.Slides[i]) {
			view.Slides = append(view.Slides, input.Slides[i])
		}
	}
	return &view
}

// authoredSlideIndexes maps each slide of the deck as rendered to the slide
// the author wrote: a continuation slide maps to the slide it continues, and
// authored is -1 for it only in the second result.
func authoredSlideIndexes(input *PresentationInput) (index []int, continuation []bool) {
	index = make([]int, len(input.Slides))
	continuation = make([]bool, len(input.Slides))
	authored := -1
	for i := range input.Slides {
		if isContinuationSlide(&input.Slides[i]) {
			continuation[i] = true
		} else {
			authored++
		}
		index[i] = max(authored, 0)
	}
	return index, continuation
}

// slideRefRE matches the leading /slides/N of a finding path.
var slideRefRE = regexp.MustCompile(`^/slides/(\d+)(/.*)?$`)

// remapToAuthoredSlides moves findings measured on the rendered deck (with its
// continuation slides) onto the slides the author wrote, so the source map and
// the DeckSpec paths built from them stay true. A finding on a continuation
// slide lands on the slide it continues, without a path below it.
func remapToAuthoredSlides(fit []patterns.FitFinding, input *PresentationInput) []patterns.FitFinding {
	index, continuation := authoredSlideIndexes(input)
	for i := range fit {
		m := slideRefRE.FindStringSubmatch(fit[i].Path)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n < 0 || n >= len(index) {
			continue
		}
		rest := m[2]
		if continuation[n] {
			rest = ""
		}
		fit[i].Path = slidepath.Slide(index[n]) + rest
	}
	return fit
}

// continuationWarnings names each continuation in the render result, by the
// slide numbers of the rendered deck.
func continuationWarnings(input *PresentationInput) []string {
	var out []string
	for i := range input.Slides {
		if !isContinuationSlide(&input.Slides[i]) || i == 0 {
			continue
		}
		rows := 0
		if g := input.Slides[i].ShapeGrid; g != nil && len(g.Rows) > 0 && len(g.Rows[0].Cells) > 0 && g.Rows[0].Cells[0] != nil && g.Rows[0].Cells[0].Table != nil {
			rows = len(g.Rows[0].Cells[0].Table.Rows)
		}
		if rows == 0 {
			out = append(out, fmt.Sprintf("slide %d: its content did not fit the frame at a readable size, so the rest continues on slide %d (title + \"(cont.)\"); no text was dropped or shrunk below the floor", i, i+1))
			continue
		}
		out = append(out, fmt.Sprintf("slide %d: the table did not fit its frame at a readable size; %d row(s) continue on slide %d (title + \"(cont.)\", header row repeated); no row was dropped", i, rows, i+1))
	}
	return out
}

// gridCellCount counts the leaf cells of a grid, sub-grids included.
func gridCellCount(g *jsonschema.ShapeGridInput) int {
	if g == nil {
		return 0
	}
	n := 0
	for _, row := range g.Rows {
		for _, c := range row.Cells {
			if c == nil {
				continue
			}
			if c.Grid != nil {
				n += gridCellCount(c.Grid)
				continue
			}
			n++
		}
	}
	return n
}

// tableMovedNote stands where a table was that moved whole to the next slide.
func tableMovedNote() *jsonschema.ShapeSpecInput {
	text, _ := json.Marshal(map[string]any{
		"paragraphs":     []map[string]any{{"content": "Table continues on the next slide.", "italic": true}},
		"align":          "l",
		"vertical_align": "t",
	})
	return &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: text}
}
