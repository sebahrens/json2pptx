package generator

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-ygrsz: a chart callout's x written as a category name is
// anchored on that category, and a name that matches none stops the render
// with a message naming the callout, instead of landing the callout on the
// first bar.
func TestChartCalloutXAsCategoryName(t *testing.T) {
	render := func(x any) ([]byte, error) {
		spec := &types.DiagramSpec{Type: "bar_chart", Width: 828, Height: 342, Data: map[string]any{
			"categories": []string{"1995-99", "2000-04", "2005-10", "2011-16"},
			"series":     []map[string]any{{"name": "Revenue", "values": []float64{22, 41, 60, 64}}},
			"annotations": []map[string]any{
				{"kind": "callout", "x": x, "y": 64, "text": "+42"},
			},
		}}
		res, err := renderDiagramSpecFull(spec, nil, 0, true, "", tokens.ViewingModePresentation, nil)
		if err != nil {
			return nil, err
		}
		return res.SVG, nil
	}
	byIndex, err := render(3)
	if err != nil {
		t.Fatal(err)
	}
	byName, err := render("2011-16")
	if err != nil {
		t.Fatalf("callout x naming a category must render: %v", err)
	}
	if !bytes.Equal(byIndex, byName) {
		t.Error("callout x \"2011-16\" is not anchored where category index 3 is")
	}
	first, err := render(0)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, byName) {
		t.Fatal("the callout position does not depend on x; the test proves nothing")
	}
	_, err = render("2031")
	if err == nil || !strings.Contains(err.Error(), "data.annotations[0].x") {
		t.Errorf("a callout x that names no category must be refused at data.annotations[0].x, got %v", err)
	}
}
