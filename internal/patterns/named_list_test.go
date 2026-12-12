package patterns

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A list of names with no body is a valid card-grid: the names are tiles that
// share the content area, with no empty body paragraph under any of them
// (go-slide-creator-g8i1d, go-slide-creator-50d3e).
func TestCardGridNameOnlyCardsDrawAsTiles(t *testing.T) {
	p, _ := Default().Get("card-grid")
	values := p.NewValues()
	doc := `{"cells":["Strategic","Operational","Financial","Compliance","Technology","People","Reputation","Third party"]}`
	if err := json.Unmarshal([]byte(doc), values); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(values, nil, nil); err != nil {
		t.Fatalf("name-only cards refused: %v", err)
	}
	grid := mustExpand(t, p, ExpandContext{LayoutBounds: LayoutBounds{Width: 10500000, Height: 4300000}}, values, nil)
	cards := 0
	for _, row := range grid.Rows {
		if row.MinHeight <= 0 || row.MinHeight != row.MaxHeight {
			t.Fatalf("name-only row should hold its share of the area, got min %v max %v", row.MinHeight, row.MaxHeight)
		}
		for _, cell := range row.Cells {
			if cell == nil || cell.Shape == nil || cell.Shape.Text == nil {
				continue
			}
			cards++
			text := string(cell.Shape.Text)
			if strings.Count(text, `"content"`) != 1 {
				t.Fatalf("a name-only card carries exactly one paragraph: %s", text)
			}
			if !strings.Contains(text, `"ctr"`) {
				t.Fatalf("the name is centred in its tile: %s", text)
			}
		}
	}
	if cards != 8 {
		t.Fatalf("expected 8 tiles, got %d", cards)
	}
}

// Cards that do carry a body keep the open style.
func TestCardGridWithBodiesIsNotNameOnly(t *testing.T) {
	if cardGridNameOnly(&CardGridValues{Cells: []CardGridCell{{Header: "A", Body: "b"}, {Header: "C"}}}) {
		t.Fatal("one body makes the grid a body grid")
	}
	if !cardGridNameOnly(&CardGridValues{Cells: []CardGridCell{{Header: "A"}, {Header: "C"}}}) {
		t.Fatal("no body anywhere is a named list")
	}
}

// An ordinal scale needs no numbers: markers without a position sit in the
// order written at even spacing; a mix is refused (go-slide-creator-3n7at).
func TestSpectrumOrdinalMarkersNeedNoPosition(t *testing.T) {
	raw := `{"left_label":"Averse","right_label":"Seeking","markers":[{"label":"Averse"},{"label":"Cautious"},{"label":"Open"},{"label":"Seeking"}]}`
	layers, err := spectrumLayers(t, raw, 4572000)
	if err != nil {
		t.Fatalf("ordinal markers refused: %v", err)
	}
	var stems []float64
	for _, l := range layers {
		if l.Shape != nil && l.Shape.Geometry == "ellipse" {
			stems = append(stems, l.Frame.X)
		}
	}
	if len(stems) != 4 {
		t.Fatalf("expected 4 marker dots, got %d", len(stems))
	}
	d1, d2, d3 := stems[1]-stems[0], stems[2]-stems[1], stems[3]-stems[2]
	if math.Abs(d1-d2) > 1e-6 || math.Abs(d2-d3) > 1e-6 {
		t.Fatalf("markers should be evenly spaced, got gaps %v %v %v", d1, d2, d3)
	}
	_, err = spectrumLayers(t, `{"left_label":"A","right_label":"B","markers":[{"label":"x","position":0.2},{"label":"y"}]}`, 4572000)
	if err == nil || !strings.Contains(err.Error(), "on every marker or on none") {
		t.Fatalf("mixed positions should be refused with the rule, got %v", err)
	}
}

// A status board renames its first and comment columns and carries several
// value columns (go-slide-creator-jodr5).
func TestStatusBoardRenamedHeadersAndManyValueColumns(t *testing.T) {
	p, _ := Default().Get("status-board")
	values := p.NewValues()
	doc := `{"columns":["Result"],"first_header":"Domain","value_headers":["Tested","Exceptions"],"comment_header":"Note","rows":[{"workstream":"Access","statuses":["amber"],"values":["25","3"],"comment":"two open"},{"workstream":"Change","statuses":["green"],"values":["18","0"]},{"workstream":"Operations","statuses":["red"],"values":["12","5"]}]}`
	if err := json.Unmarshal([]byte(doc), values); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(values, nil, nil); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	grid := mustExpand(t, p, ExpandContext{}, values, nil)
	var table *jsonschema.TableInput = grid.Rows[0].Cells[0].Table
	if got := strings.Join(table.Headers, "|"); got != "Domain|Tested|Exceptions|Result|Note" {
		t.Fatalf("headers = %s", got)
	}
	if got := table.Rows[0][1].Content + "/" + table.Rows[0][2].Content; got != "25/3" {
		t.Fatalf("value cells = %s", got)
	}
	bad := p.NewValues()
	if err := json.Unmarshal([]byte(`{"columns":["R"],"value_headers":["A","B"],"rows":[{"workstream":"x","statuses":["red"],"values":["1"]},{"workstream":"y","statuses":["red"],"values":["1","2"]},{"workstream":"z","statuses":["red"],"values":["1","2"]}]}`), bad); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(bad, nil, nil); err == nil {
		t.Fatal("a row with too few values should be refused")
	}
}
