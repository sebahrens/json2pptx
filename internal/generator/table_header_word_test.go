package generator

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

var (
	headerGridColRe = regexp.MustCompile(`<a:gridCol w="(\d+)"`)
	headerSzRe      = regexp.MustCompile(`sz="(\d+)" b="1"`)
)

// A header word never breaks across lines: every header column is at least as
// wide as its longest word at the size and weight the header is drawn in, even
// when the authored column widths are equal and the type has grown to fill the
// frame (go-slide-creator-fasjy, a responsibility matrix whose "Owner" column
// header broke as "Owne r").
func TestTableHeaderWordsNeverBreakAcrossColumns(t *testing.T) {
	headers := []string{"Activity", "Board", "Executive", "Owner", "Control", "Delegate", "Chair", "Treasurer", "Secretary", "Auditor"}
	widths := make([]float64, len(headers))
	for i := range widths {
		widths[i] = 1
	}
	widths[0] = 2.2
	row := make([]types.TableCell, len(headers))
	for i := range row {
		row[i] = types.TableCell{Content: "R"}
	}
	row[0].Content = "Setting risk appetite"
	table := &types.TableSpec{Headers: headers, Rows: [][]types.TableCell{row, row}, ColumnWidths: widths, Style: types.DefaultTableStyle}
	res, err := GenerateTableXML(table, TableRenderConfig{
		Bounds:      types.BoundingBox{Width: 5600000, Height: 3500000},
		Style:       table.Style,
		GrowMaxFont: 2000,
	})
	if err != nil {
		t.Fatal(err)
	}
	cols := headerGridColRe.FindAllStringSubmatch(res.XML, -1)
	sz := headerSzRe.FindStringSubmatch(res.XML)
	if len(cols) != len(headers) || sz == nil {
		t.Fatalf("columns=%d header size=%v", len(cols), sz)
	}
	pt, _ := strconv.Atoi(sz[1])
	for i, h := range headers {
		w, _ := strconv.ParseInt(cols[i][1], 10, 64)
		for _, word := range strings.Fields(h) {
			need, err := textfit.MeasureStyledLineWidth(word, defaultFontFamily, float64(pt)/100, true)
			if err != nil {
				t.Skip("no font metrics")
			}
			if avail := w - 2*cellMargin; avail < need {
				t.Errorf("header %q at %.1fpt needs %d EMU, column %d offers %d: the word would break", word, float64(pt)/100, need, i, avail)
			}
		}
	}
}
