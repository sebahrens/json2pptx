package patterns

import (
	"encoding/json"
	"testing"
)

// go-slide-creator-ddwvm: both prose bodies start on one line under headings of
// different length, and paragraphs stand apart.
func TestProse2ColBodiesAlignAndParagraphsStandApart(t *testing.T) {
	p, _ := Default().Get("prose-2col")
	values := p.NewValues()
	raw := `{"columns":[{"heading":"Short","paragraphs":["One.","Two."]},{"heading":"A longer column heading wrapping onto two lines","paragraphs":["Three."]}]}`
	if err := json.Unmarshal([]byte(raw), values); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(ExpandContext{}, values, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	layers := grid.Rows[0].Cells[0].Layers
	if len(layers) != 4 {
		t.Fatalf("layers = %d, want heading and body per column", len(layers))
	}
	if layers[1].Frame.Y != layers[3].Frame.Y || layers[0].Frame.H != layers[2].Frame.H {
		t.Errorf("bodies start at %v and %v", layers[1].Frame.Y, layers[3].Frame.Y)
	}
	var body textBox
	if err := json.Unmarshal(layers[1].Shape.Text, &body); err != nil {
		t.Fatal(err)
	}
	if body.Paragraphs[0].SpaceAfter <= 0 || body.Paragraphs[1].SpaceAfter != 0 {
		t.Errorf("space_after = %v, %v", body.Paragraphs[0].SpaceAfter, body.Paragraphs[1].SpaceAfter)
	}
}
