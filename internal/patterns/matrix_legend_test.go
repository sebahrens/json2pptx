package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// expandMatrix validates and expands one raci-matrix or status-board payload.
func expandMatrix(t *testing.T, name, raw string) (rows int, legend, typeScale string, grid *jsonschema.ShapeGridInput) {
	t.Helper()
	p, ok := Default().Get(name)
	if !ok {
		t.Fatalf("pattern %s not registered", name)
	}
	values := p.NewValues()
	if err := json.Unmarshal([]byte(raw), values); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(values, nil, nil); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	g := mustExpand(t, p, ExpandContext{Theme: types.ThemeInfo{BodyFont: "Arial"}}, values, nil)
	if len(g.Rows) > 1 {
		cell := g.Rows[1].Cells[0]
		var shapes []*jsonschema.ShapeSpecInput
		if cell.Shape != nil {
			shapes = append(shapes, cell.Shape)
		}
		// The status board's key is layered: a coloured dot, then its words.
		for _, layer := range cell.Layers {
			shapes = append(shapes, layer.Shape)
		}
		var words []string
		for _, shape := range shapes {
			if len(shape.Text) == 0 {
				continue
			}
			var box textBox
			if err := json.Unmarshal(shape.Text, &box); err != nil {
				t.Fatal(err)
			}
			words, typeScale = append(words, box.Paragraphs[0].Content), shape.TypeScale
		}
		legend = strings.Join(words, "   ")
	}
	return len(g.Rows), legend, typeScale, g
}

// The legend under a matrix is a caption: it names only the marks the table
// draws, holds its size beside the grown table, and an author can drop it
// (go-slide-creator-hb7z4).
func TestRACILegendListsOnlyMarksInUse(t *testing.T) {
	const used = `{"roles":["Board","CRO"],"activities":[{"activity":"One","scores":["A","C"]},{"activity":"Two","scores":["C","A"]},{"activity":"Three","scores":["A","C"]}]}`
	rows, legend, scale, _ := expandMatrix(t, "raci-matrix", used)
	if rows != 2 {
		t.Fatalf("want table and legend rows, got %d", rows)
	}
	if legend != "A Accountable (one per row)   C Consulted" {
		t.Fatalf("legend = %q, want only A and C", legend)
	}
	if scale != "compact" {
		t.Fatalf("legend type scale = %q, want compact so it holds caption size", scale)
	}
	const blank = `{"roles":["Board","CRO"],"activities":[{"activity":"One","scores":["R/A",""]},{"activity":"Two","scores":["I","A"]},{"activity":"Three","scores":["A","-"]}]}`
	_, legend, _, _ = expandMatrix(t, "raci-matrix", blank)
	for _, want := range []string{"R Responsible", "A Accountable", "I Informed", "– No role"} {
		if !strings.Contains(legend, want) {
			t.Fatalf("legend %q misses %q", legend, want)
		}
	}
	if strings.Contains(legend, "Consulted") {
		t.Fatalf("legend %q names C, which no cell uses", legend)
	}
}

func TestMatrixLegendCanBeTurnedOff(t *testing.T) {
	rows, _, _, _ := expandMatrix(t, "raci-matrix", `{"legend":false,"roles":["Board","CRO"],"activities":[{"activity":"One","scores":["A","C"]},{"activity":"Two","scores":["C","A"]},{"activity":"Three","scores":["A","C"]}]}`)
	if rows != 1 {
		t.Fatalf("raci legend:false must leave the table alone, got %d rows", rows)
	}
	rows, _, _, _ = expandMatrix(t, "status-board", `{"legend":false,"columns":["Scope"],"rows":[{"workstream":"A","statuses":["green"]},{"workstream":"B","statuses":["red"]},{"workstream":"C","statuses":["amber"]}]}`)
	if rows != 1 {
		t.Fatalf("status-board legend:false must leave the table alone, got %d rows", rows)
	}
}

// A worded rating names itself: no "shown by colour and by word" caption, and
// no trend key when there is no trend.
func TestStatusBoardWordedRatingsNeedNoCaption(t *testing.T) {
	rows, _, _, _ := expandMatrix(t, "status-board", `{"columns":["Rating"],"status_labels":{"red":"Breached"},"rows":[{"workstream":"A","statuses":["green"]},{"workstream":"B","statuses":["red"]},{"workstream":"C","statuses":["amber"]}]}`)
	if rows != 1 {
		t.Fatalf("worded board without trend should draw no legend row, got %d rows", rows)
	}
	_, legend, scale, _ := expandMatrix(t, "status-board", `{"columns":["Rating"],"rows":[{"workstream":"A","statuses":["green"]},{"workstream":"B","statuses":["red"]},{"workstream":"C","statuses":["green"]}]}`)
	if strings.Contains(legend, "Amber") || !strings.Contains(legend, "Red") || scale != "compact" {
		t.Fatalf("dot board legend = %q (%s), want only the ratings in use at caption size", legend, scale)
	}
}

// A rating cell keeps its dot beside its word and a header word is never
// broken: the columns take the width of their widest unbreakable text
// (go-slide-creator-jy4s9, the Breached cell).
func TestStatusBoardColumnsHoldRatingsAndHeadersWhole(t *testing.T) {
	_, _, _, g := expandMatrix(t, "status-board", `{"columns":["Strategic","Financial","Operational","Compliance"],"status_labels":{"red":"Breached","amber":"Near limit","green":"Within"},"value_headers":["Exposure"],"rows":[{"workstream":"Credit risk","statuses":["red","amber","green","green"],"values":["4.1%"],"trend":"up","comment":"Limit review in Q1"},{"workstream":"Market risk","statuses":["amber","green","green","red"],"values":["2.2%"],"trend":"flat"},{"workstream":"Cyber","statuses":["green","green","red","amber"],"values":["n/a"],"trend":"down","comment":"Owner needed"}]}`)
	table := g.Rows[0].Cells[0].Table
	// Strategic (col 2 after Workstream, Exposure) holds "Breached"; a rating
	// column must be at least as wide as the widest header or whole first word.
	for col, h := range table.Headers {
		if h == "Financial" || h == "Strategic" {
			if table.ColumnWidths[col] <= 1 {
				t.Fatalf("column %q still has the default weight %.2f: it was not widened to hold its word", h, table.ColumnWidths[col])
			}
		}
	}
}

// A score list shorter than the roles leaves the trailing roles blank, drawn
// as the no-role mark; a list longer than the roles and a second accountable
// role are both reported in one error (go-slide-creator-zmqzb).
func TestRACIPartialScoresDrawTheNoRoleMark(t *testing.T) {
	_, legend, _, g := expandMatrix(t, "raci-matrix", `{"roles":["Board","CRO","Audit"],"activities":[{"activity":"One","scores":["A"]},{"activity":"Two","scores":[""]},{"activity":"Three","scores":["R","A"]}]}`)
	table := g.Rows[0].Cells[0].Table
	for i, row := range table.Rows {
		if len(row) != 4 {
			t.Fatalf("row %d has %d cells, want activity plus 3 roles", i, len(row))
		}
	}
	if got := table.Rows[1][1].Content; got != "–" {
		t.Fatalf("a blank score draws %q, want the no-role mark", got)
	}
	if !strings.Contains(legend, "– No role") {
		t.Fatalf("legend %q must name the no-role mark in use", legend)
	}
	p, _ := Default().Get("raci-matrix")
	values := p.NewValues()
	raw := `{"roles":["Board","CRO"],"activities":[{"activity":"One","scores":["A","A","C"]},{"activity":"Two","scores":["A","A"]},{"activity":"Three","scores":["A","C"]}]}`
	if err := json.Unmarshal([]byte(raw), values); err != nil {
		t.Fatal(err)
	}
	err := p.Validate(values, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "activities[0]") || !strings.Contains(err.Error(), "activities[1]") {
		t.Fatalf("both problems of the slide must come back at once, got %v", err)
	}
}
