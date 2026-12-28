package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A card heading is never set at a size whose longest word is wider than its
// column (go-slide-creator-jc65y), measured in each shipped template's face.
func TestCardGridNeverBreaksAWord(t *testing.T) {
	values := &CardGridValues{Cells: []CardGridCell{
		{Header: "FY26 management accounts", Body: "Audited revenue and margin by segment."},
		{Header: "Customer churn study, Q3", Body: "Interviews with 40 lapsed SMB accounts."},
		{Header: "Competitor pricing scan", Body: "List prices of the six nearest rivals."},
		{Header: "Partner capacity review", Body: "Onboarding throughput by region."},
		{Header: "Board risk register", Body: "Open items rated high or critical."},
	}}
	// The shipped templates' body (minor) faces.
	faces := map[string]string{"atlas-multimaster": "Arial", "harbor-artwork": "Poppins", "midnight-blue": "Calibri", "studio-rail": "Poppins", "warm-coral": "Calibri"}
	for name, face := range faces {
		t.Run(name, func(t *testing.T) {
			ctx := ExpandContext{Theme: types.ThemeInfo{BodyFont: face}, LayoutBounds: LayoutBounds{Width: 10515600, Height: 4432300}}
			p, _ := Default().Get("card-grid")
			grid, err := p.Expand(ctx, values, &CardGridOverrides{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var cols int
			if err := json.Unmarshal(grid.Columns, &cols); err != nil {
				t.Fatal(err)
			}
			contentW, _ := contentAreaPt(ctx)
			for _, row := range grid.Rows {
				for _, cell := range row.Cells {
					if cell == nil || cell.Shape == nil || len(cell.Shape.Text) == 0 {
						continue
					}
					span := max(cell.ColSpan, 1)
					width := equalColumnWidthPt(contentW, cols/span, ctx.Gap(cardGridOpenColGapPt)) - 2*defaultShapeInsetLRPt
					var box textBox
					if err := json.Unmarshal(cell.Shape.Text, &box); err != nil {
						t.Fatal(err)
					}
					paras := box.Paragraphs
					if len(paras) == 0 {
						var flat struct {
							Content string  `json:"content"`
							Size    float64 `json:"size"`
							Bold    bool    `json:"bold"`
						}
						if err := json.Unmarshal(cell.Shape.Text, &flat); err != nil {
							t.Fatal(err)
						}
						paras = []textPara{{Content: flat.Content, Size: flat.Size, Bold: flat.Bold}}
					}
					for _, para := range paras {
						for _, word := range strings.Fields(para.Content) {
							if measuredLines(word, ctx.Theme.BodyFont, para.Bold, para.Size, width) > 1 {
								t.Errorf("%q at %.0fpt breaks in a %.0fpt column", word, para.Size, width)
							}
						}
					}
				}
			}
		})
	}
}
