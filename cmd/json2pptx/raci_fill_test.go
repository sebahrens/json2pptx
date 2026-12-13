package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-py3pu: a responsibility matrix of a few rows used a third
// of the body and read small. Its rows now share the frame (the table row is
// weighted against the legend so the grid does not pin it at its minimum, and
// the generator spends the room on row pitch even when the pattern already
// took the type ceiling), and a full matrix still fits at the 12pt floor.
func TestRACIMatrixFillsTheBodyAndKeepsItsType(t *testing.T) {
	for _, tpl := range []string{"midnight-blue", "p-style"} {
		if _, err := os.Stat(filepath.Join("..", "..", "templates", tpl+".pptx")); err != nil {
			t.Logf("template %s not present; skipped", tpl)
			continue
		}
		geom := loadSchemaMaximaGeometry(t, tpl)
		a := loadTemplateAnalysis(t, tpl)
		for _, tc := range []struct {
			rows, roles int
			minFill     float64
			minPt       int
		}{{5, 4, 0.65, 1200}, {6, 5, 0.65, 1200}, {10, 5, 0.65, 1200}} {
			t.Run(fmt.Sprintf("%s/%dx%d", tpl, tc.rows, tc.roles), func(t *testing.T) {
				var roles, acts []any
				for r := 0; r < tc.roles; r++ {
					roles = append(roles, fmt.Sprintf("Role %d", r+1))
				}
				for i := 0; i < tc.rows; i++ {
					scores := make([]any, tc.roles)
					for r := range scores {
						scores[r] = "-"
					}
					scores[i%tc.roles] = "A"
					scores[(i+1)%tc.roles] = "R"
					acts = append(acts, map[string]any{"activity": fmt.Sprintf("Activity number %d", i+1), "scores": scores})
				}
				values := map[string]any{"roles": roles, "activities": acts}
				p, _ := patterns.Default().Get("raci-matrix")
				slide := titledPatternSlide("raci-matrix", nil)
				slide.LayoutID = "blank-title"
				_, bounds := patternExpansionGeometry(slide, geom.layouts, geom.width, geom.height, nil)
				grid, err := p.Expand(patterns.ExpandContext{Theme: a.Theme, LayoutBounds: patterns.LayoutBounds{Width: bounds.CX, Height: bounds.CY}}, &values, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				grid.TypeScale = "comfortable"
				res, err := resolveShapeGridAs(grid, pptx.NewShapeIDAllocator(nil), &bounds, nil, geom.width, geom.height, nil, true)
				if err != nil || res == nil {
					t.Fatalf("resolve: %v", err)
				}
				checked := false
				for _, cell := range res.Cells {
					if cell.Kind != shapegrid.CellKindTable || cell.TableSpec == nil {
						continue
					}
					out, err := generator.GenerateTableXML(cell.TableSpec, generator.TableRenderConfig{
						Bounds:      types.BoundingBox{X: cell.Bounds.X, Y: cell.Bounds.Y, Width: cell.Bounds.CX, Height: cell.Bounds.CY},
						Style:       cell.TableSpec.Style,
						GrowMaxFont: generator.TableGrowCeilingFor(cell.TypeScale, cell.BodyPt),
					})
					if err != nil {
						t.Fatal(err)
					}
					checked = true
					for _, f := range out.Findings {
						if f.Code == patterns.ErrCodeTableRowsTruncated {
							t.Errorf("the table lost rows: %s", f.Message)
						}
					}
					if fill := float64(out.Height) / float64(bounds.CY); fill < tc.minFill {
						t.Errorf("the table takes %.0f%% of the %dpt body, want at least %.0f%%", 100*fill, bounds.CY/12700, 100*tc.minFill)
					}
					for _, m := range regexp.MustCompile(`\bsz="(\d+)"`).FindAllStringSubmatch(out.XML, -1) {
						if sz, _ := strconv.Atoi(m[1]); sz < tc.minPt {
							t.Errorf("table text at %.2fpt, want at least %.0fpt", float64(sz)/100, float64(tc.minPt)/100)
						}
					}
				}
				if !checked {
					t.Fatal("no table cell resolved")
				}
			})
		}
	}
}
