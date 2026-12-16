package main

import (
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
)

// computeTextBudgetGuide computes on-demand text budgets for a pattern that
// implements BudgetConfigProvider. Returns nil for non-grid patterns.
func computeTextBudgetGuide(pat patterns.Pattern) *textcapacity.TextBudgetGuide {
	bcp, ok := pat.(patterns.BudgetConfigProvider)
	if !ok {
		return nil
	}
	patConfigs := bcp.BudgetConfigurations()
	if len(patConfigs) == 0 {
		return nil
	}

	// Use default 16:9 slide dimensions and layout bounds (same as
	// resolveExpandContext fallback) so budgets are template-independent.
	const (
		slideWidth  int64 = 9144000
		slideHeight int64 = 5143500
	)
	layoutBounds := pptx.RectEmu{
		X:  457200,
		Y:  457200,
		CX: 8229600,
		CY: 4229100,
	}

	// The guide states the budgets at the pattern's standard sizes: a compact
	// scale takes no growth step, which would move them with the content.
	expandCtx := patterns.ExpandContext{
		TypeScale:   "compact",
		SlideWidth:  slideWidth,
		SlideHeight: slideHeight,
		LayoutBounds: patterns.LayoutBounds{
			X:      layoutBounds.X,
			Y:      layoutBounds.Y,
			Width:  layoutBounds.CX,
			Height: layoutBounds.CY,
		},
	}

	configs := make([]textcapacity.GridBudgetConfig, len(patConfigs))
	for i, c := range patConfigs {
		configs[i] = textcapacity.GridBudgetConfig{Columns: c.Columns, Rows: c.Rows}
	}

	expandFn := func(cols, rows int) (*jsonschema.ShapeGridInput, error) {
		values := syntheticValues(pat, cols, rows)
		if values == nil {
			return nil, nil
		}
		grid, err := pat.Expand(expandCtx, values, budgetOverrides(pat), nil)
		patterns.ApplyGridDefaults(grid)
		return grid, err
	}

	bounds := shapegrid.DefaultBounds(slideWidth, slideHeight)

	guide := textcapacity.ComputeBudgetGuide(configs, expandFn, bounds, slideWidth, slideHeight)
	if pat.Name() == "strategy-house" && guide != nil {
		// The house is judged per bullet, not per grid cell: the guide states
		// the figure BODY_TOO_LONG names, for three bullets a pillar, so six
		// pillars read the same number in the contract as in the finding
		// (go-slide-creator-4o5sf).
		for i := range guide.Configurations {
			c := &guide.Configurations[i]
			c.BodyMaxChars = patterns.StrategyHouseBulletBudget(c.Columns, patterns.StrategyHouseGuideBullets, false)
		}
	}
	return guide
}

// budgetOverrides are the overrides a pattern's budget guide is measured
// with. card-grid's guide reads one text cell per card (header over body),
// which is the filled card: the open default splits a card into a heading
// row and a body row on a slightly narrower column and sets it in the largest
// type the grid holds, so the tile's budget is the figure an author can rely
// on in either style.
func budgetOverrides(pat patterns.Pattern) any {
	if pat.Name() == "card-grid" {
		return &patterns.CardGridOverrides{Style: "filled"}
	}
	return nil
}

// syntheticValues creates minimal valid values for a pattern at the given
// columns×rows configuration. Each pattern type needs its own synthetic
// generation; unknown types return nil.
func syntheticValues(pat patterns.Pattern, cols, rows int) any {
	if patterns.IsKPINupPattern(pat.Name()) {
		// cols = number of KPI cells, rows is always 1
		cells := make(patterns.KPINupValues, cols)
		for i := range cells {
			cells[i] = patterns.KPICell{Big: "$1.0M", Small: "Metric"}
		}
		return &cells
	}
	switch pat.Name() {
	case "card-grid":
		n := cols * rows
		cells := make([]patterns.CardGridCell, n)
		for i := range cells {
			cells[i] = patterns.CardGridCell{
				Header: "Header",
				Body:   "Body text placeholder",
			}
		}
		return &patterns.CardGridValues{
			Columns: cols,
			Rows:    rows,
			Cells:   cells,
		}
	case "hero-detail":
		// For hero-detail, cols = number of detail items, rows is always 2
		details := make([]patterns.HeroDetailItem, cols)
		for i := range details {
			details[i] = patterns.HeroDetailItem{
				Title: "Detail Title",
				Body:  "Supporting detail text",
			}
		}
		return &patterns.HeroDetailValues{
			Hero: patterns.HeroDetailHero{
				Value: "$1.0B",
				Label: "Metric label placeholder",
			},
			Details: details,
		}
	case "process-flow":
		// cols × rows steps: 3-6 on one row, 8 on two rows of four.
		steps := make([]patterns.ProcessFlowStep, cols*max(rows, 1))
		for i := range steps {
			steps[i] = patterns.ProcessFlowStep{
				Label: "Step",
				Type:  "step",
			}
		}
		return &patterns.ProcessFlowValues{Steps: steps}
	case "capability-heatmap":
		// cols = function columns; rows = grid rows (header + cells + legend).
		cells := max(rows-2, 1)
		v := &patterns.CapabilityHeatmapValues{Tiers: []patterns.CapabilityHeatmapTier{{Label: "High"}, {Label: "Medium"}, {Label: "Low"}}}
		for i := 0; i < cols; i++ {
			col := patterns.CapabilityHeatmapColumn{Header: "Function", Sublabel: "Up to 30% unlock"}
			for j := 0; j < cells; j++ {
				col.Cells = append(col.Cells, patterns.CapabilityHeatmapCell{Text: "Activity name", Tier: j % 3})
			}
			v.Columns = append(v.Columns, col)
		}
		return v
	case "framework-grid":
		// cols includes the row-label column; cards per row = cols - 1.
		cards := max(cols-1, 1)
		v := &patterns.FrameworkGridValues{}
		for i := 0; i < rows; i++ {
			row := patterns.FrameworkGridRow{Label: "Dimension"}
			for j := 0; j < cards; j++ {
				row.Cards = append(row.Cards, patterns.FrameworkGridCard{Title: "Lever", Body: "Short explanation"})
			}
			v.Rows = append(v.Rows, row)
		}
		return v
	case "process-grid-2row":
		// cols includes the row-label column; phases per row = cols - 1.
		n := cols - 1
		if n < 1 {
			n = 1
		}
		row1 := make([]string, n)
		row2 := make([]string, n)
		for i := range row1 {
			row1[i] = "Phase label"
			row2[i] = "Phase label"
		}
		return &patterns.ProcessGrid2RowValues{
			Row1Label:  "Row one",
			Row1Phases: row1,
			Row2Label:  "Row two",
			Row2Phases: row2,
		}
	case "numbered-step-strip":
		// cols = number of steps (3-6), rows is always 1 (chevron ribbon).
		steps := make([]patterns.NumberedStepStripStep, cols)
		for i := range steps {
			steps[i] = patterns.NumberedStepStripStep{
				Label: "Step",
				Body:  "Supporting detail text",
			}
		}
		return &patterns.NumberedStepStripValues{
			Style: "chevron",
			Steps: steps,
		}
	case "before-after":
		// Grid is always 3 columns × 2 rows; items fill the body cells
		return &patterns.BeforeAfterValues{
			Before: patterns.BeforeAfterColumn{Header: "Before", Items: []string{"Item one", "Item two", "Item three"}},
			After:  patterns.BeforeAfterColumn{Header: "After", Items: []string{"Item one", "Item two", "Item three"}},
		}
	case "stylish-panels":
		// cols = number of panels, rows is always 2 (header + body)
		items := make(patterns.StylishPanelsValues, cols)
		for i := range items {
			items[i] = patterns.StylishPanelsItem{
				Title: "Panel Title",
				Body:  []string{"Bullet one", "Bullet two", "Bullet three"},
			}
		}
		return &items
	case "strategy-house":
		// cols = number of pillar columns (3-6). Rows are roof?/banner/pillars/foundation.
		pillars := make([]patterns.StrategyHousePillar, cols)
		for i := range pillars {
			pillars[i] = patterns.StrategyHousePillar{
				Title: "Pillar Title",
				Body:  []string{"Bullet one", "Bullet two"},
			}
		}
		return &patterns.StrategyHouseValues{
			Objective:  "Strategic objective sentence",
			Pillars:    pillars,
			Foundation: "Foundation: people · technology · data",
		}
	default:
		return nil
	}
}
