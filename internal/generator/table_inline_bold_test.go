package generator

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

var tableRunRe = regexp.MustCompile(`(?s)<a:r><a:rPr ([^>]*?)/?>.*?<a:t>(.*?)</a:t></a:r>`)

// tableBodyRuns renders a table and returns each run of the data row at rowIdx
// (header row excluded) as "b=<0|1>:<text>".
func tableBodyRuns(t *testing.T, table *types.TableSpec) []string {
	t.Helper()
	res, err := GenerateTableXML(table, TableRenderConfig{
		Bounds: types.BoundingBox{Width: 10000000, Height: 4000000},
		Style:  table.Style,
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := trRegexp.FindAllString(res.XML, -1)
	var out []string
	for _, m := range tableRunRe.FindAllStringSubmatch(rows[1], -1) {
		b := "0"
		if strings.Contains(m[1], `b="1"`) {
			b = "1"
		}
		out = append(out, "b="+b+":"+m[2])
	}
	return out
}

func inlineBoldTable(rows ...[]types.TableCell) *types.TableSpec {
	return &types.TableSpec{
		Headers: []string{"Region", "Finding", "Note"},
		Rows:    rows,
		Style:   types.DefaultTableStyle,
	}
}

// Inline **bold** in a table cell bolds the marked span only, never the whole
// cell, and prints no asterisk; a bold span followed by a footnote star keeps
// the star (REPROTEXT, r12, r14).
func TestTableCellInlineBoldMarksOnlyTheSpan(t *testing.T) {
	plain, markup := pptx.SplitEmphasis("Growth **doubled*** in 2023, plain tail")
	table := inlineBoldTable([]types.TableCell{
		{Content: "Row", ColSpan: 1, RowSpan: 1, NotBold: true},
		{Content: plain, Markup: markup, ColSpan: 1, RowSpan: 1},
		{Content: "x", ColSpan: 1, RowSpan: 1},
	})
	got := strings.Join(tableBodyRuns(t, table), "|")
	want := "b=0:Row|b=0:Growth |b=1:doubled|b=0:* in 2023, plain tail|b=0:x"
	if got != want {
		t.Errorf("runs = %s\nwant   %s", got, want)
	}
	if strings.Contains(got, "**") {
		t.Errorf("literal asterisks printed: %s", got)
	}
}

// The engine bolds the first column as a row label only when it is a label
// column: explicit bold:false wins, and a column of lists is not labels
// (REPROTEXT, r9).
func TestTableFirstColumnBoldOnlyForLabels(t *testing.T) {
	label := inlineBoldTable([]types.TableCell{
		{Content: "Europe", ColSpan: 1, RowSpan: 1},
		{Content: "a", ColSpan: 1, RowSpan: 1},
		{Content: "b", ColSpan: 1, RowSpan: 1},
	})
	if got := tableBodyRuns(t, label)[0]; got != "b=1:Europe" {
		t.Errorf("label column = %s, want bold", got)
	}
	optOut := inlineBoldTable([]types.TableCell{
		{Content: "Europe", ColSpan: 1, RowSpan: 1, NotBold: true},
		{Content: "a", ColSpan: 1, RowSpan: 1},
		{Content: "b", ColSpan: 1, RowSpan: 1},
	})
	if got := tableBodyRuns(t, optOut)[0]; got != "b=0:Europe" {
		t.Errorf("bold:false first column = %s, want not bold", got)
	}
	list := inlineBoldTable([]types.TableCell{
		{Content: "• one\n• two\n• three", ColSpan: 1, RowSpan: 1},
		{Content: "a", ColSpan: 1, RowSpan: 1},
		{Content: "b", ColSpan: 1, RowSpan: 1},
	})
	if got := tableBodyRuns(t, list)[0]; !strings.HasPrefix(got, "b=0:") {
		t.Errorf("bulleted first column = %s, want not bold", got)
	}
}

// An authored column_widths split never leaves a column narrower than its
// longest header word: "Population," would otherwise wrap its comma onto a
// line of its own (REPROTEXT, r8, r9).
func TestAuthoredColumnWidthsKeepHeaderWordsWhole(t *testing.T) {
	table := &types.TableSpec{
		Headers:      []string{"Archetype", "CAGR, 1965–2016 %", "GDP 2016 % share", "Population, 2016 % share"},
		ColumnWidths: []float64{2.4, 1, 1, 1},
		Style:        types.DefaultTableStyle,
	}
	for _, text := range []string{"China", "Long-term outperformers (e.g. Indonesia, Malaysia)"} {
		table.Rows = append(table.Rows, []types.TableCell{{Content: text}, {Content: "7.3"}, {Content: "13"}, {Content: "19"}})
	}
	const width = int64(3900000) // a 45% region of the slide
	authored := types.ResolveTableColumnWidths(table.ColumnWidths, len(table.Headers), width)
	widths, _ := tableSpecColumnWidths(table, width, engineDefaultRowFontSize)
	_, minimum, _, ok := measureTableColumns(len(table.Headers), table.Headers, table.Rows, engineDefaultRowFontSize, tableMeasureFont(nil))
	if !ok {
		t.Skip("text not measurable here")
	}
	t.Logf("authored %v minimum %v widened %v", authored, minimum, widths)
	var sum, authoredSum int64
	for i, w := range widths {
		sum += w
		authoredSum += authored[i]
		if w < minimum[i] {
			t.Errorf("column %d is %d EMU, narrower than its longest word (%d EMU)", i, w, minimum[i])
		}
	}
	if sum != authoredSum {
		t.Errorf("widening changed the table width: %d, authored %d", sum, authoredSum)
	}
	if authored[3] >= minimum[3] {
		t.Logf("authored widths already hold every word at this size")
	}
}

// A takeaway printed literal **asterisks** around its marked span (REPROTEXT).
func TestTakeawayPlainTextDropsEmphasisMarkers(t *testing.T) {
	cases := map[string]string{
		"Takeaway **TAKEBOLD*** end": "Takeaway TAKEBOLD* end",
		"**All of it**":              "All of it",
		"No markers, ~1.1x*":         "No markers, ~1.1x*",
	}
	for in, want := range cases {
		if got := takeawayPlainText(in); got != want {
			t.Errorf("takeawayPlainText(%q) = %q, want %q", in, got, want)
		}
	}
}
