package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestNativeChartFromSpec(t *testing.T) {
	bar := &types.DiagramSpec{Type: "bar_chart", Title: "Rev", Data: map[string]any{
		"categories": []string{"A", "B"},
		"series":     []map[string]any{{"name": "v", "values": []float64{1, 2}}},
		"highlight":  []any{"B"},
	}}
	c, reason, ok := nativeChartFromSpec(bar)
	if !ok || c == nil || reason != "" {
		t.Fatalf("bar: ok=%v reason=%q", ok, reason)
	}
	if !c.HighlightSet || len(c.Highlight) != 1 || c.Highlight[0] != 1 || c.Series[0].Values[1] != 2 {
		t.Errorf("bar converted wrongly: %+v", c)
	}

	pie := &types.DiagramSpec{Type: "pie_chart", Data: map[string]any{"categories": []string{"A", "B"}, "values": []float64{3, 4}}}
	if c, _, ok := nativeChartFromSpec(pie); !ok || c == nil || c.Type != "pie" {
		t.Errorf("pie not converted: %+v", c)
	}

	// A supported type with an option the writer cannot draw falls back, with a reason.
	annotated := &types.DiagramSpec{Type: "line_chart", Data: map[string]any{
		"categories":  []string{"A"},
		"series":      []any{map[string]any{"name": "v", "values": []any{1.0}}},
		"annotations": []any{map[string]any{"kind": "reference_line"}},
	}}
	c, reason, ok = nativeChartFromSpec(annotated)
	if !ok || c != nil || !strings.Contains(reason, "annotations") {
		t.Errorf("annotated line: c=%v reason=%q ok=%v", c, reason, ok)
	}
	horizontal := &types.DiagramSpec{Type: "bar_chart", Data: map[string]any{
		"categories": []string{"A"}, "series": []any{map[string]any{"name": "v", "values": []any{1.0}}}, "orientation": "horizontal"}}
	if c, reason, _ := nativeChartFromSpec(horizontal); c != nil || reason == "" {
		t.Errorf("horizontal bar should fall back, got %v %q", c, reason)
	}

	// A chart type native output does not cover is not claimed at all.
	if _, _, ok := nativeChartFromSpec(&types.DiagramSpec{Type: "waterfall", Data: map[string]any{}}); ok {
		t.Error("waterfall must stay on the picture path silently")
	}
}

func nativeChartSlides() []SlideSpec {
	chart := func(title string, spec *types.DiagramSpec) SlideSpec {
		return SlideSpec{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: title},
			{PlaceholderID: "body", Type: ContentDiagram, Value: spec},
		}}
	}
	return []SlideSpec{
		chart("Bars", &types.DiagramSpec{Type: "bar_chart", Title: "Revenue", Data: map[string]any{
			"categories": []string{"Q1", "Q2", "Q3"},
			"series":     []map[string]any{{"name": "Revenue", "values": []float64{12, 14.5, 18}}},
		}}),
		chart("Pie", &types.DiagramSpec{Type: "pie_chart", Data: map[string]any{
			"categories": []string{"A", "B"}, "values": []float64{60, 40}}}),
		// Annotated line: supported type, unsupported option: stays a picture.
		chart("Line", &types.DiagramSpec{Type: "line_chart", Data: map[string]any{
			"categories":  []string{"Jan", "Feb"},
			"series":      []map[string]any{{"name": "v", "values": []float64{1, 2}}},
			"annotations": []any{map[string]any{"kind": "reference_line", "axis": "y", "value": 1.5, "label": "target"}},
		}}),
	}
}

func generateNativeChartDeck(t *testing.T, chartOutput string) (path string, res *GenerationResult) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "deck.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          testutil.StandardTemplatePath(t),
		OutputPath:            path,
		Slides:                nativeChartSlides(),
		ExcludeTemplateSlides: true,
		ChartOutput:           chartOutput,
	})
	if err != nil {
		t.Fatalf("Generate(chart_output=%q): %v", chartOutput, err)
	}
	return path, res
}

func readZipEntries(t *testing.T, path string) map[string][]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = b
	}
	return out
}

func TestGenerate_NativeChartOutput(t *testing.T) {
	path, res := generateNativeChartDeck(t, ChartOutputNative)
	parts := readZipEntries(t, path)

	for _, name := range []string{
		"ppt/charts/chart1.xml", "ppt/charts/_rels/chart1.xml.rels", "ppt/embeddings/Microsoft_Excel_Sheet1.xlsx",
		"ppt/charts/chart2.xml", "ppt/charts/_rels/chart2.xml.rels", "ppt/embeddings/Microsoft_Excel_Sheet2.xlsx",
	} {
		if _, ok := parts[name]; !ok {
			t.Errorf("missing part %s", name)
		}
	}
	if _, ok := parts["ppt/charts/chart3.xml"]; ok {
		t.Error("the annotated line chart must stay a picture, but a third chart part exists")
	}

	ct := string(parts["[Content_Types].xml"])
	for _, want := range []string{
		`PartName="/ppt/charts/chart1.xml"`, `PartName="/ppt/charts/chart2.xml"`,
		`application/vnd.openxmlformats-officedocument.drawingml.chart+xml`, `Extension="xlsx"`,
	} {
		if !strings.Contains(ct, want) {
			t.Errorf("[Content_Types].xml lacks %s", want)
		}
	}

	slide1 := string(parts["ppt/slides/slide1.xml"])
	if !strings.Contains(slide1, "<p:graphicFrame>") || !strings.Contains(slide1, "drawingml/2006/chart") {
		t.Error("slide 1 carries no chart graphicFrame")
	}
	if strings.Contains(slide1, "<p:pic>") {
		t.Error("slide 1 still carries a picture beside the native chart")
	}
	rels1 := string(parts["ppt/slides/_rels/slide1.xml.rels"])
	if !strings.Contains(rels1, `relationships/chart"`) || !strings.Contains(rels1, `Target="../charts/chart1.xml"`) {
		t.Errorf("slide 1 rels lack the chart relationship: %s", rels1)
	}
	if !strings.Contains(string(parts["ppt/charts/_rels/chart1.xml.rels"]), "../embeddings/Microsoft_Excel_Sheet1.xlsx") {
		t.Error("chart 1 does not point at its workbook")
	}
	if !strings.Contains(string(parts["ppt/charts/chart1.xml"]), "<c:v>14.5</c:v>") {
		t.Error("chart 1 does not cache the series values")
	}
	if wb := parts["ppt/embeddings/Microsoft_Excel_Sheet1.xlsx"]; len(wb) == 0 {
		t.Error("empty workbook")
	} else if _, err := zip.NewReader(bytes.NewReader(wb), int64(len(wb))); err != nil {
		t.Errorf("workbook is not a zip: %v", err)
	}
	// Slide 3 (annotated line) keeps a picture.
	if !strings.Contains(string(parts["ppt/slides/slide3.xml"]), "<p:pic>") {
		t.Error("the fallback chart lost its picture")
	}

	found := false
	for _, f := range res.FitFindings {
		if f.Code == patterns.ErrCodeChartNativeFallback && strings.Contains(f.Message, "annotations") {
			found = true
		}
	}
	if !found {
		t.Errorf("no %s finding naming the annotations; findings: %+v", patterns.ErrCodeChartNativeFallback, res.FitFindings)
	}

	// Reproducible.
	path2, _ := generateNativeChartDeck(t, ChartOutputNative)
	a, _ := os.ReadFile(path)
	b, _ := os.ReadFile(path2)
	if !bytes.Equal(a, b) {
		t.Error("native chart output is not byte-reproducible")
	}
}

func TestGenerate_PictureChartOutputIsUnchanged(t *testing.T) {
	// The default and an explicit "picture" are the same deck, with no chart parts.
	defPath, _ := generateNativeChartDeck(t, "")
	picPath, _ := generateNativeChartDeck(t, "picture")
	a, _ := os.ReadFile(defPath)
	b, _ := os.ReadFile(picPath)
	if !bytes.Equal(a, b) {
		t.Error(`chart_output "picture" differs from the default`)
	}
	for name := range readZipEntries(t, defPath) {
		if strings.HasPrefix(name, "ppt/charts/") || strings.HasPrefix(name, "ppt/embeddings/") {
			t.Errorf("default output carries %s", name)
		}
	}
}

// A chart written with the short type name ("bar", "pie", "line") is the same
// chart as bar_chart: native output must honour chart_output for it (the
// semantic compiler's chart slots write the short form), and a chart native
// output cannot draw (donut) must say it stays a picture, not be ignored.
func TestNativeChart_ShortTypeNamesAndUncoveredWarning(t *testing.T) {
	for _, typ := range []string{"bar", "grouped_bar", "line", "pie"} {
		spec := &types.DiagramSpec{Type: typ, Data: map[string]any{
			"categories": []string{"A", "B"},
			"series":     []map[string]any{{"name": "v", "values": []float64{1, 2}}},
		}}
		if typ == "pie" {
			spec.Data = map[string]any{"categories": []string{"A", "B"}, "values": []float64{3, 4}}
		}
		if c, reason, ok := nativeChartFromSpec(spec); !ok || c == nil {
			t.Errorf("%s: not written natively (ok=%v reason=%q)", typ, ok, reason)
		}
	}

	path := filepath.Join(t.TempDir(), "deck.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: testutil.StandardTemplatePath(t),
		OutputPath:   path,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Share"},
			{PlaceholderID: "body", Type: ContentDiagram, Value: &types.DiagramSpec{Type: "donut", Data: map[string]any{
				"categories": []string{"A", "B"}, "values": []float64{60, 40}}}},
		}}},
		ExcludeTemplateSlides: true,
		ChartOutput:           ChartOutputNative,
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range res.FitFindings {
		if f.Code == patterns.ErrCodeChartNativeFallback && strings.Contains(f.Message, "donut") {
			found = true
		}
	}
	if !found {
		t.Errorf("a donut under chart_output native raised no %s finding: %+v", patterns.ErrCodeChartNativeFallback, res.FitFindings)
	}
}
