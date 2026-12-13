package generator

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

var (
	tableTcRe   = regexp.MustCompile(`(?s)<a:tc[ >].*?</a:tc>`)
	solidSideRe = map[string]*regexp.Regexp{
		"L": regexp.MustCompile(`<a:lnL w="[1-9]\d*"`),
		"R": regexp.MustCompile(`<a:lnR w="[1-9]\d*"`),
		"T": regexp.MustCompile(`<a:lnT w="[1-9]\d*"`),
		"B": regexp.MustCompile(`<a:lnB w="[1-9]\d*"`),
	}
)

// tableCellRules returns, for every <a:tc> that is not a merge continuation
// of a column span, the sides ("LRTB") drawn solid in its tcPr.
func tableCellRules(xml string) []string {
	var out []string
	for _, tc := range tableTcRe.FindAllString(xml, -1) {
		if strings.Contains(tc, `hMerge="1"`) {
			continue
		}
		var sides string
		for _, side := range []string{"L", "R", "T", "B"} {
			if solidSideRe[side].MatchString(tc) {
				sides += side
			}
		}
		out = append(out, sides)
	}
	return out
}

func bordersTable(style string, rows [][]types.TableCell, headers ...string) (*types.TableSpec, TableRenderConfig) {
	st := types.DefaultTableStyle
	st.Borders = style
	table := &types.TableSpec{Headers: headers, Rows: rows, Style: st}
	return table, TableRenderConfig{Bounds: types.BoundingBox{Width: 8229600, Height: 4572000}, Style: st}
}

func plainRow(vals ...string) []types.TableCell {
	var r []types.TableCell
	for _, v := range vals {
		r = append(r, types.TableCell{Content: v, ColSpan: 1, RowSpan: 1})
	}
	return r
}

// "outer" draws a frame round the table and nothing inside; "vertical" draws
// the rules between columns and nothing on the frame (go-slide-creator-ditmw).
func TestTableBordersOuterAndVertical(t *testing.T) {
	rows := [][]types.TableCell{plainRow("a", "b", "c"), plainRow("d", "e", "f")}
	cases := []struct {
		style string
		want  []string // header cells, then row 1, then row 2
	}{
		{"outer", []string{"LT", "T", "RT", "L", "", "R", "LB", "B", "RB"}},
		{"vertical", []string{"R", "LR", "L", "R", "LR", "L", "R", "LR", "L"}},
	}
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			table, config := bordersTable(tc.style, rows, "H1", "H2", "H3")
			res, err := GenerateTableXML(table, config)
			if err != nil {
				t.Fatal(err)
			}
			got := tableCellRules(res.XML)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("cell rules = %v, want %v", got, tc.want)
			}
		})
	}
}

// A cell spanning to the last column or row carries the frame's far edge.
func TestTableBordersOuterWithSpans(t *testing.T) {
	rows := [][]types.TableCell{
		{{Content: "wide", ColSpan: 2, RowSpan: 1}, {IsMerged: true, ColSpan: 0, RowSpan: 1}, {Content: "tall", ColSpan: 1, RowSpan: 2}},
		{{Content: "x", ColSpan: 1, RowSpan: 1}, {Content: "y", ColSpan: 1, RowSpan: 1}, {IsMerged: true, ColSpan: 1, RowSpan: 0}},
	}
	table, config := bordersTable("outer", rows, "H1", "H2", "H3")
	res, err := GenerateTableXML(table, config)
	if err != nil {
		t.Fatal(err)
	}
	// header; wide (cols 0-1: left edge); tall (right edge, bottom left to its
	// continuation); x (left, bottom); y (bottom); tall continuation (right, bottom).
	got := strings.Join(tableCellRules(res.XML), ",")
	want := "LT,T,RT,L,R,LB,B,RB"
	if got != want {
		t.Errorf("cell rules = %s, want %s", got, want)
	}
}

// tblPr children CT_TableProperties allows (ECMA-376 dml-main.xsd): the fill
// and effect groups, tableStyle / tableStyleId and extLst. tblBorders is a
// WordprocessingML element; PowerPoint may repair a file that carries it.
var allowedTblPrChildren = map[string]bool{
	"noFill": true, "solidFill": true, "gradFill": true, "blipFill": true, "pattFill": true, "grpFill": true,
	"effectLst": true, "effectDag": true, "tableStyle": true, "tableStyleId": true, "extLst": true,
}

var tblPrChildRe = regexp.MustCompile(`(?s)<a:tblPr[ >].*?</a:tblPr>`)
var tblPrTagRe = regexp.MustCompile(`<a:(\w+)[ />]`)

func TestTableBordersWriteNoTblBordersForExplicitModes(t *testing.T) {
	rows := [][]types.TableCell{plainRow("a", "b", "c"), plainRow("d", "e", "f")}
	for _, style := range []string{"all", "horizontal", "vertical", "outer", "none"} {
		t.Run(style, func(t *testing.T) {
			table, config := bordersTable(style, rows, "H1", "H2", "H3")
			res, err := GenerateTableXML(table, config)
			if err != nil {
				t.Fatal(err)
			}
			tblPr := tblPrChildRe.FindString(res.XML)
			if tblPr == "" {
				t.Fatal("no a:tblPr in table XML")
			}
			inner := strings.TrimSuffix(tblPr[strings.Index(tblPr, ">")+1:], "</a:tblPr>")
			for _, m := range tblPrTagRe.FindAllStringSubmatch(inner, -1) {
				if !allowedTblPrChildren[m[1]] {
					t.Errorf("a:tblPr holds <a:%s>, which CT_TableProperties does not allow", m[1])
				}
			}
		})
	}
}

// "horizontal" draws top and bottom rules on every cell and no vertical ones;
// "all" draws all four; "none" draws nothing.
func TestTableBordersHorizontalAllNonePerCell(t *testing.T) {
	rows := [][]types.TableCell{plainRow("a", "b"), plainRow("c", "d")}
	cases := map[string]string{
		"horizontal": "TB,TB,TB,TB,TB,TB",
		"all":        "LRTB,LRTB,LRTB,LRTB,LRTB,LRTB",
		"none":       ",,,,,",
	}
	for style, want := range cases {
		table, config := bordersTable(style, rows, "H1", "H2")
		res, err := GenerateTableXML(table, config)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(tableCellRules(res.XML), ","); got != want {
			t.Errorf("%s: cell rules = %s, want %s", style, got, want)
		}
	}
}

// Every other writer path of GenerateTableXML (the engine-default look with a
// total row, stripes, header and body merges, a template style, a totals row
// style) keeps a:tblPr to the children CT_TableProperties allows: the default
// look used to carry an all-noFill tblBorders (go-slide-creator-rcsk0).
func TestTableTblPrAllowListCoversDefaultLookAndEveryWriterPath(t *testing.T) {
	striped := true
	body := [][]types.TableCell{plainRow("Revenue", "1", "2"), plainRow("Total", "3", "4")}
	merged := [][]types.TableCell{
		{{Content: "wide", ColSpan: 2, RowSpan: 1}, {Content: "", ColSpan: 0, RowSpan: 1, IsMerged: true}, {Content: "x", ColSpan: 1, RowSpan: 1}},
		{{Content: "tall", ColSpan: 1, RowSpan: 2}, {Content: "a", ColSpan: 1, RowSpan: 1}, {Content: "b", ColSpan: 1, RowSpan: 1}},
		{{Content: "", ColSpan: 1, RowSpan: 0, IsMerged: true}, {Content: "c", ColSpan: 1, RowSpan: 1}, {Content: "d", ColSpan: 1, RowSpan: 1}},
	}
	cases := map[string]func(*types.TableSpec, *TableRenderConfig){
		"default":      func(*types.TableSpec, *TableRenderConfig) {},
		"striped":      func(tb *types.TableSpec, c *TableRenderConfig) { tb.Style.Striped = &striped; c.Style = tb.Style },
		"header_cells": func(tb *types.TableSpec, _ *TableRenderConfig) { tb.HeaderCells = plainRow("H1", "H2", "H3") },
		"merged_body":  func(tb *types.TableSpec, _ *TableRenderConfig) { tb.Rows = merged },
		"template_style": func(tb *types.TableSpec, c *TableRenderConfig) {
			tb.Style.UseTableStyle = true
			c.Style = tb.Style
			c.templateStyle = true
		},
		"template_totals": func(tb *types.TableSpec, c *TableRenderConfig) {
			tb.Style.UseTableStyle, tb.Style.TotalsRow = true, true
			c.Style = tb.Style
			c.templateStyle = true
		},
		"style_id": func(tb *types.TableSpec, c *TableRenderConfig) {
			tb.Style.StyleID = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
			c.Style = tb.Style
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			table, config := bordersTable("", body, "H1", "H2", "H3")
			mutate(table, &config)
			res, err := GenerateTableXML(table, config)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(res.XML, "tblBorders") {
				t.Error("table XML holds tblBorders")
			}
			tblPr := tblPrChildRe.FindString(res.XML)
			if tblPr == "" {
				t.Fatal("no a:tblPr in table XML")
			}
			inner := strings.TrimSuffix(tblPr[strings.Index(tblPr, ">")+1:], "</a:tblPr>")
			for _, m := range tblPrTagRe.FindAllStringSubmatch(inner, -1) {
				if !allowedTblPrChildren[m[1]] {
					t.Errorf("a:tblPr holds <a:%s>, which CT_TableProperties does not allow", m[1])
				}
			}
		})
	}
}
