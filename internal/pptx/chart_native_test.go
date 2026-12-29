package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func wellFormed(t *testing.T, name string, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				return
			}
			t.Fatalf("%s is not well-formed: %v", name, err)
		}
	}
}

// chartCache decodes the cached categories and series of a chart part.
func chartCache(t *testing.T, data []byte) (cats []string, series map[string][]string) {
	t.Helper()
	type pt struct {
		Idx int    `xml:"idx,attr"`
		V   string `xml:"v"`
	}
	type cache struct {
		Pts []pt `xml:"pt"`
	}
	type ser struct {
		Name string `xml:"tx>strRef>strCache>pt>v"`
		Cat  cache  `xml:"cat>strRef>strCache"`
		Val  cache  `xml:"val>numRef>numCache"`
	}
	var doc struct {
		Sers []ser `xml:"chart>plotArea>barChart>ser"`
		Line []ser `xml:"chart>plotArea>lineChart>ser"`
		Pie  []ser `xml:"chart>plotArea>pieChart>ser"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	all := append(append(doc.Sers, doc.Line...), doc.Pie...)
	series = map[string][]string{}
	for _, s := range all {
		if cats == nil {
			for _, p := range s.Cat.Pts {
				cats = append(cats, p.V)
			}
		}
		for _, p := range s.Val.Pts {
			series[s.Name] = append(series[s.Name], p.V)
		}
	}
	return cats, series
}

func TestNativeChartRoundTrip(t *testing.T) {
	for _, typ := range []NativeChartType{NativeChartColumn, NativeChartLine} {
		c := &NativeChart{
			Type:       typ,
			Title:      "Revenue & margin",
			Categories: []string{"Q1", "Q2 <draft>", "Q3"},
			Series: []NativeChartSeries{
				{Name: "North", Values: []float64{1, 2.5, 3}},
				{Name: "South", Values: []float64{4, 5, 6.25}},
			},
			ShowValues: true,
		}
		part, err := c.PartXML()
		if err != nil {
			t.Fatal(err)
		}
		wellFormed(t, string(typ), part)
		cats, series := chartCache(t, part)
		if strings.Join(cats, "|") != "Q1|Q2 <draft>|Q3" {
			t.Errorf("%s categories = %v", typ, cats)
		}
		if strings.Join(series["North"], ",") != "1,2.5,3" || strings.Join(series["South"], ",") != "4,5,6.25" {
			t.Errorf("%s series = %v", typ, series)
		}
		s := string(part)
		for _, want := range []string{`<c:externalData r:id="rId1">`, `schemeClr val="accent1"`, `schemeClr val="accent2"`, `+mn-lt`, `<c:legend>`, `<c:showVal val="1"/>`} {
			if !strings.Contains(s, want) {
				t.Errorf("%s part lacks %s", typ, want)
			}
		}
		if strings.Contains(s, "srgbClr") {
			t.Errorf("%s part hardcodes a colour", typ)
		}
	}
}

func TestNativeChartPieAndHighlight(t *testing.T) {
	pie := &NativeChart{Type: NativeChartPie, Categories: []string{"A", "B", "C"}, Series: []NativeChartSeries{{Name: "Share", Values: []float64{50, 30, 20}}}}
	part, err := pie.PartXML()
	if err != nil {
		t.Fatal(err)
	}
	wellFormed(t, "pie", part)
	if n := strings.Count(string(part), "<c:dPt>"); n != 3 {
		t.Errorf("pie has %d data points styled, want 3", n)
	}
	if !strings.Contains(string(part), `<c:showPercent val="1"/>`) {
		t.Error("pie should label percentages by default")
	}

	col := &NativeChart{Type: NativeChartColumn, Categories: []string{"A", "B", "C"}, Series: []NativeChartSeries{{Name: "v", Values: []float64{1, 2, 3}}},
		Highlight: []int{1}, HighlightSet: true}
	part, err = col.PartXML()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(part), "<c:dPt>"); n != 1 {
		t.Errorf("highlighted column has %d dPt, want 1", n)
	}
}

func TestNativeChartValidate(t *testing.T) {
	bad := []*NativeChart{
		{Type: "radar", Categories: []string{"a"}, Series: []NativeChartSeries{{Name: "s", Values: []float64{1}}}},
		{Type: NativeChartColumn, Series: []NativeChartSeries{{Name: "s"}}},
		{Type: NativeChartColumn, Categories: []string{"a", "b"}, Series: []NativeChartSeries{{Name: "s", Values: []float64{1}}}},
		{Type: NativeChartPie, Categories: []string{"a"}, Series: []NativeChartSeries{{Name: "s", Values: []float64{1}}, {Name: "t", Values: []float64{1}}}},
	}
	for i, c := range bad {
		if _, err := c.PartXML(); err == nil {
			t.Errorf("case %d: expected a validation error", i)
		}
	}
}

func TestNativeChartWorkbookAndRels(t *testing.T) {
	c := &NativeChart{Type: NativeChartColumn, Categories: []string{"Q1", "Q2"},
		Series: []NativeChartSeries{{Name: "North", Values: []float64{1, 2}}, {Name: "South", Values: []float64{3, 4}}}}
	wb, err := c.Workbook()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(wb), int64(len(wb)))
	if err != nil {
		t.Fatal(err)
	}
	var sheet string
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		wellFormed(t, f.Name, data)
		if f.Name == "xl/worksheets/sheet1.xml" {
			sheet = string(data)
		}
	}
	for _, want := range []string{`r="B1"`, `North`, `r="C1"`, `South`, `r="A2"`, `Q1`, `<v>4</v>`} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %s: %s", want, sheet)
		}
	}
	wb2, _ := c.Workbook()
	if !bytes.Equal(wb, wb2) {
		t.Error("workbook is not deterministic")
	}

	rels := PartRelsXML("../embeddings/Microsoft_Excel_Sheet1.xlsx")
	wellFormed(t, "rels", rels)
	if !strings.Contains(string(rels), RelTypePackage) || !strings.Contains(string(rels), "Microsoft_Excel_Sheet1.xlsx") {
		t.Errorf("rels = %s", rels)
	}
}

func TestGenerateChartFrame(t *testing.T) {
	frame := GenerateChartFrame(ChartFrameOptions{ID: 7, Description: `a "chart"`, RelID: "rId3", OffsetX: 1, OffsetY: 2, ExtentCX: 3, ExtentCY: 4})
	wrapped := `<p:spTree xmlns:p="p" xmlns:a="a">` + string(frame) + `</p:spTree>`
	wellFormed(t, "frame", []byte(wrapped))
	for _, want := range []string{`r:id="rId3"`, `id="7"`, `<a:ext cx="3" cy="4"/>`, `drawingml/2006/chart`} {
		if !strings.Contains(string(frame), want) {
			t.Errorf("frame lacks %s", want)
		}
	}
}

// A single series takes the chart's accent; several keep the theme's cycle.
func TestNativeChartAccentOnSingleSeries(t *testing.T) {
	c := &NativeChart{Type: NativeChartColumn, Series: []NativeChartSeries{{}}, Accent: `<a:schemeClr val="accent2"/>`}
	if got := c.fill(0); got != c.Accent {
		t.Errorf("single series fill = %s", got)
	}
	c.Series = append(c.Series, NativeChartSeries{})
	if got := c.fill(0); got != schemeFill(0) {
		t.Errorf("multi series fill = %s", got)
	}
}
