package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"
	"time"
)

// Workbook returns the embedded .xlsx a native chart points at: one sheet
// ("Sheet1") with the categories in column A (from row 2), each series' name in
// row 1 and its values below, exactly the ranges the chart's formulas name.
// PowerPoint opens this workbook for "Edit Data". The archive is
// deterministic (fixed timestamps, fixed entry order).
func (c *NativeChart) Workbook() ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var sheet strings.Builder
	sheet.WriteString(xml.Header)
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	// Row 1: header.
	sheet.WriteString(`<row r="1">`)
	for i, s := range c.Series {
		sheet.WriteString(inlineStrCell(seriesCol(i)+"1", s.Name))
	}
	sheet.WriteString(`</row>`)
	for r, cat := range c.Categories {
		row := strconv.Itoa(r + 2)
		sheet.WriteString(`<row r="` + row + `">` + inlineStrCell("A"+row, cat))
		for i, s := range c.Series {
			sheet.WriteString(`<c r="` + seriesCol(i) + row + `"><v>` + fmtNum(s.Values[r]) + `</v></c>`)
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	files := []struct{ name, body string }{
		{"[Content_Types].xml", xml.Header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`},
		{"_rels/.rels", xml.Header + `<Relationships xmlns="` + NsPackageRels + `"><Relationship Id="rId1" Type="` + nsRel +
			`/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", xml.Header + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + nsRel +
			`"><sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", xml.Header + `<Relationships xmlns="` + NsPackageRels + `"><Relationship Id="rId1" Type="` + nsRel +
			`/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func inlineStrCell(ref, text string) string {
	return `<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">` + xmlText(text) + `</t></is></c>`
}
