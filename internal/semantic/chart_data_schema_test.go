package semantic

import (
	"strings"
	"testing"
)

// go-slide-creator-ogkyc: the chart item schema declares the engine's emphasis
// options instead of an opaque data object.
func TestChartDataSchemaDeclaresEmphasisOptions(t *testing.T) {
	data := chartDataSchema()["properties"].(map[string]any)
	for _, key := range []string{"highlight", "sort", "annotations"} {
		if _, ok := data[key]; !ok {
			t.Errorf("chart data schema lacks %q", key)
		}
	}
	chart := objectKeySchemas(chartObjectKeys)["data"].(map[string]any)
	if props, _ := chart["properties"].(map[string]any); props["annotations"] == nil {
		t.Error("the chart object's data property is still opaque")
	}
	for _, key := range []string{"orientation", "data_labels"} {
		if !strings.Contains(chartFieldDescription(), key) {
			t.Errorf("the chart field description must name %q", key)
		}
	}
	example := KindExample(KindChartInsight)
	d := example["chart"].(map[string]any)["data"].(map[string]any)
	if d["highlight"] == nil || d["annotations"] == nil {
		t.Errorf("the chart_insight example must carry a highlight and a reference line: %v", d)
	}
}

func chartFieldDescription() string {
	return kindPayloadFields[KindChartInsight]["chart"].desc
}
