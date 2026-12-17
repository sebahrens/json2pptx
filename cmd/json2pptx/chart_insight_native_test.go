package main

import (
	"archive/zip"
	"fmt"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/utils"
)

func TestRenderDeckSpecNativeChartInsight(t *testing.T) {
	const commentary = "Cases grew each week."
	const spec = `meta:
  title: Weekly case review
  template: %s
  chart_output: native
slides:
  - kind: chart_insight
    title: Weekly case volume
    chart: &cases
      type: bar
      data:
        categories: [W1, W2, W3, W4]
        series:
          - name: Cases
            values: [42, 48, 51, 63]
  - kind: chart_insight
    title: Weekly case counts increased
    chart: *cases
    insight: Cases grew each week.
  - kind: chart_insight
    title: Cases increased from 42 to 63
    chart: *cases
    insights: [Cases grew each week.]
  - kind: chart_insight
    title: Weekly cases in a horizontal chart
    insights: [Cases grew each week.]
    chart:
      type: bar
      data:
        orientation: horizontal
        categories: [W1, W2, W3, W4]
        series:
          - name: Cases
            values: [42, 48, 51, 63]
`
	chartTarget := regexp.MustCompile(`Target="\.\./charts/(chart[0-9]+\.xml)"`)
	workbookTarget := regexp.MustCompile(`Target="\.\./embeddings/([^"]+\.xlsx)"`)
	for _, template := range []string{"studio-rail", "atlas-multimaster", "midnight-blue"} {
		t.Run(template, func(t *testing.T) {
			render := renderDeckSpec(t, newTestMC(t), map[string]any{"spec": fmt.Sprintf(spec, template)})
			z, err := zip.OpenReader(render.PptxPath)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			index := utils.BuildZipIndex(&z.Reader)
			read := func(name string) string {
				t.Helper()
				b, err := utils.ReadFileFromZipIndex(index, name)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			for i := 1; i <= 4; i++ {
				name := fmt.Sprintf("slide%d.xml", i)
				slide := read(path.Join("ppt/slides", name))
				if i > 1 && !strings.Contains(strings.ReplaceAll(slide, "\u00a0", " "), commentary) {
					t.Errorf("%s is missing its visible commentary", name)
				}
				rels := read(path.Join("ppt/slides/_rels", name+".rels"))
				chart := chartTarget.FindStringSubmatch(rels)
				if i == 4 {
					if len(chart) != 0 || !strings.Contains(slide, "<p:pic") {
						t.Error("horizontal chart should fall back to a picture")
					}
					continue
				}
				if len(chart) == 0 || !strings.Contains(slide, "<c:chart") {
					t.Errorf("%s is missing its editable chart or chart relationship", name)
					continue
				}
				chartXML := read(path.Join("ppt/charts", chart[1]))
				if !strings.Contains(chartXML, ">Cases<") || !strings.Contains(chartXML, ">63<") {
					t.Errorf("%s chart is missing the case data", name)
				}
				chartRels := read(path.Join("ppt/charts/_rels", chart[1]+".rels"))
				workbook := workbookTarget.FindStringSubmatch(chartRels)
				if len(workbook) == 0 {
					t.Errorf("%s chart is missing its workbook relationship", name)
					continue
				}
				if !strings.HasPrefix(read(path.Join("ppt/embeddings", workbook[1])), "PK") {
					t.Errorf("%s workbook is missing its ZIP signature", name)
				}
			}
			for _, d := range render.Diagnostics {
				if d.Code == "chart_native_fallback" {
					return
				}
			}
			t.Error("horizontal bar chart did not report chart_native_fallback")
		})
	}
}
