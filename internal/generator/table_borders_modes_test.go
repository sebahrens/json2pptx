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

// "outer" and "vertical" write no table-level borders: the cell rules carry
// them, and a solid <a:tblBorders> paints the body black in LibreOffice.
func TestTableLevelBordersOuterAndVerticalAreEmpty(t *testing.T) {
	for _, style := range []string{"outer", "vertical"} {
		if got := generateTableLevelBorders(style); got != "" {
			t.Errorf("%s: table-level borders = %q, want none", style, got)
		}
	}
}
