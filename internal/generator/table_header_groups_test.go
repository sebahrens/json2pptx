package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

func groupedTable() *jsonschema.TableInput {
	return &jsonschema.TableInput{
		Headers: []string{"Region", "Core", "Cloud", "Core", "Cloud"},
		HeaderGroups: []jsonschema.TableHeaderGroupInput{
			{Label: ""}, {Label: "H1 FY26", Span: 2}, {Label: "H2 FY26", Span: 2},
		},
		Rows: [][]jsonschema.TableCellInput{
			{{Content: "EMEA"}, {Content: "31"}, {Content: "12"}, {Content: "33"}, {Content: "16"}},
			{{Content: "APAC"}, {Content: "22"}, {Content: "9"}, {Content: "26"}, {Content: "13"}},
		},
	}
}

// A table with header_groups writes two header rows: the spanning group labels
// over the column headers, and the frame height is the rows' sum
// (go-slide-creator-v2vu8).
func TestTableHeaderGroupsWriteAGroupRowAboveTheHeaders(t *testing.T) {
	spec := groupedTable().ToTableSpec()
	if len(spec.HeaderGroups) != 5 || spec.HeaderGroups[1].ColSpan != 2 || !spec.HeaderGroups[2].IsMerged {
		t.Fatalf("group cells not expanded to the grid: %+v", spec.HeaderGroups)
	}
	res, err := GenerateTableXML(spec, TableRenderConfig{Bounds: types.BoundingBox{Width: 6000000, Height: 3000000}, Style: spec.Style})
	if err != nil {
		t.Fatal(err)
	}
	xml := res.XML
	if got := strings.Count(xml, "<a:tr "); got != 4 {
		t.Fatalf("rows = %d, want group row + header + 2 data rows", got)
	}
	group := xml[strings.Index(xml, "<a:tr "):]
	group = group[:strings.Index(group, "</a:tr>")]
	for _, want := range []string{`gridSpan="2"`, `hMerge="1"`, "H1 FY26", "H2 FY26"} {
		if !strings.Contains(group, want) {
			t.Errorf("group row lacks %s", want)
		}
	}
	body := xml[strings.Index(xml, "<a:tr "):]
	if strings.Index(body, "H1 FY26") > strings.Index(body, "Region") {
		t.Error("the group row must come before the column headers")
	}
	var sum int64
	for _, part := range strings.Split(xml, `<a:tr h="`)[1:] {
		var h int64
		for _, r := range part {
			if r < '0' || r > '9' {
				break
			}
			h = h*10 + int64(r-'0')
		}
		sum += h
	}
	if sum != res.Height {
		t.Errorf("row heights sum to %d, the frame is %d", sum, res.Height)
	}
}

// The preflight counts the group row, so a frame that holds the rows without
// it but not with it predicts the truncation.
func TestTablePreflightCountsTheGroupRow(t *testing.T) {
	spec := groupedTable().ToTableSpec()
	probe := func(groups []types.TableCell) int64 {
		return planTableRows(&types.TableSpec{Headers: spec.Headers, Rows: spec.Rows, HeaderGroups: groups},
			equalColumnWidths(len(spec.Headers), 6000000),
			TableRenderConfig{DefaultSize: 1200, DefaultFont: "Calibri"}).TotalHeight
	}
	with, without := probe(spec.HeaderGroups), probe(nil)
	if with <= without {
		t.Errorf("group row adds no height: with %d, without %d", with, without)
	}
}
