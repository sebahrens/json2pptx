package fitfindings

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

func chartDeck(t *testing.T, output, chart string) *deckinput.PresentationInput {
	t.Helper()
	raw := `{"template":"midnight-blue","chart_output":"` + output + `","slides":[{"slide_type":"chart","content":[` +
		`{"placeholder_id":"title","type":"text","text_value":"Segment z holds most of the margin"},` +
		`{"placeholder_id":"body","type":"chart","chart_value":` + chart + `}]}]}`
	var in deckinput.PresentationInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	return &in
}

func chartFindingCodes(findings []patterns.FitFinding) string {
	var codes []string
	for _, f := range findings {
		if strings.HasPrefix(f.Code, "chart.") || strings.HasPrefix(f.Code, "diagram.") {
			codes = append(codes, f.Code)
		}
	}
	return strings.Join(codes, ",")
}

// go-slide-creator-h4jqf: with chart_output native, a chart written as an
// editable part is not analysed as the picture it is not; one that stays a
// picture still is.
func TestNativeChartsAreNotAnalysedAsPictures(t *testing.T) {
	longBars := `{"type":"bar","data":{"categories":["Region number 0 north","Region number 1 north","Region number 2 north","Region number 3 north","Region number 4 north","Region number 5 north","Region number 6 north","Region number 7 north","Region number 8 north","Region number 9 north","Region number 10 north","Region number 11 north","Region number 12 north","Region number 13 north","Region number 14 north","Region number 15 north","Region number 16 north","Region number 17 north","Region number 18 north","Region number 19 north","Region number 20 north","Region number 21 north","Region number 22 north","Region number 23 north","Region number 24 north","Region number 25 north","Region number 26 north","Region number 27 north","Region number 28 north","Region number 29 north","Region number 30 north","Region number 31 north","Region number 32 north","Region number 33 north","Region number 34 north","Region number 35 north","Region number 36 north","Region number 37 north","Region number 38 north","Region number 39 north","Region number 40 north","Region number 41 north","Region number 42 north","Region number 43 north","Region number 44 north","Region number 45 north","Region number 46 north","Region number 47 north","Region number 48 north","Region number 49 north","Region number 50 north","Region number 51 north","Region number 52 north","Region number 53 north","Region number 54 north","Region number 55 north","Region number 56 north","Region number 57 north","Region number 58 north","Region number 59 north","Region number 60 north","Region number 61 north","Region number 62 north","Region number 63 north","Region number 64 north","Region number 65 north","Region number 66 north","Region number 67 north","Region number 68 north","Region number 69 north","Region number 70 north","Region number 71 north","Region number 72 north","Region number 73 north","Region number 74 north","Region number 75 north","Region number 76 north","Region number 77 north","Region number 78 north","Region number 79 north","Region number 80 north","Region number 81 north","Region number 82 north","Region number 83 north","Region number 84 north","Region number 85 north","Region number 86 north","Region number 87 north","Region number 88 north","Region number 89 north"],"series":[{"name":"Rev","values":[1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6,7,1,2,3,4,5,6]}],"data_labels":true}}`
	negPie := `{"type":"pie","data":{"labels":["x","y","z"],"values":[0,-3,20]}}`

	t.Run("a bar chart", func(t *testing.T) {
		if got := chartFindingCodes(CollectChartDryRenderFindingsWithConverter(chartDeck(t, "picture", longBars), true)); got == "" {
			t.Skip("the picture analysis raises nothing for this chart on this platform")
		}
		if got := chartFindingCodes(CollectChartDryRenderFindingsWithConverter(chartDeck(t, "native", longBars), true)); got != "" {
			t.Errorf("native bar chart carries picture findings: %s", got)
		}
	})
	t.Run("a native pie with a negative slice keeps the finding that holds for it", func(t *testing.T) {
		got := chartFindingCodes(CollectChartDryRenderFindingsWithConverter(chartDeck(t, "native", negPie), true))
		if !strings.Contains(got, "chart.negative_pie_slice") {
			t.Errorf("findings = %q, want chart.negative_pie_slice (the native chart drops the slice too)", got)
		}
	})
}
