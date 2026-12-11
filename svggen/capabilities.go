package svggen

import (
	"slices"
	"sync"
)

// ChartCapability describes the rendering limits and behavior for a chart type.
// Values are derived from the actual renderer constants and adaptive strategies
// in svggen/core/limits.go, charts.go, waterfall.go, funnel.go, gauge.go, treemap.go.
type ChartCapability struct {
	Type              string  `json:"type"`
	MaxSeries         *int    `json:"max_series"`
	MaxPoints         *int    `json:"max_points"`
	MaxCategories     *int    `json:"max_categories"`
	SupportsNegatives *bool   `json:"supports_negatives"`
	SupportsLogScale  *bool   `json:"supports_log_scale"`
	LabelStrategy     *string `json:"label_strategy"`
	DensityBehavior   *string `json:"density_behavior"`
	Status            string  `json:"status"`
	// AuthoringSurface is the pipeline that owns this type's implementation:
	// "svggen" (rendered through the svggen registry) or "native_ooxml"
	// (rendered through internal/generator as grouped OOXML shapes). All chart
	// types currently render via svggen.
	AuthoringSurface *string `json:"authoring_surface,omitempty"`
	// Aliases lists other accepted names for this chart type. svggen's
	// registry resolves any of these to the same underlying renderer (e.g.,
	// "bar" and "bar_chart" both produce a bar chart). The value in Type is
	// the form documented in this capabilities response; Aliases enumerates
	// the equivalents agents may also send.
	Aliases []string `json:"aliases,omitempty"`
}

// DiagramPlacement describes a supported placement context and its render pipeline.
type DiagramPlacement struct {
	// Context is "placeholder" (standard content placeholder) or "shape_grid" (grid cell).
	Context string `json:"context"`
	// Pipeline is the render strategy: "native_ooxml" (grouped shapes) or "svg" (SVG/PNG raster).
	Pipeline string `json:"pipeline"`
}

// DiagramCapability describes the rendering limits and behavior for a diagram type.
// Values are derived from the actual pattern validators, shape generators,
// and SVG renderers across internal/patterns/, internal/generator/, and svggen/.
type DiagramCapability struct {
	Type             string             `json:"type"`
	MaxNodes         *int               `json:"max_nodes"`
	MaxDepth         *int               `json:"max_depth"`
	OverflowBehavior *string            `json:"overflow_behavior"`
	RequiredFields   []string           `json:"required_fields"`
	OptionalFields   []string           `json:"optional_fields"`
	Status           string             `json:"status"`
	Placements       []DiagramPlacement `json:"placements,omitempty"`
	GridCellSupport  *bool              `json:"grid_cell_support,omitempty"`
	AuthoringSurface *string            `json:"authoring_surface,omitempty"`
	// Aliases lists other accepted names for this diagram type registered in
	// svggen (e.g., "org" / "orgchart" both resolve to "org_chart"). Omitted
	// for native_ooxml types that don't go through the svggen registry.
	Aliases []string `json:"aliases,omitempty"`
}

// clonePtr returns a pointer to a copy of *p, or nil.
func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// cloneChartCapabilities deep-copies the cached table so callers may mutate
// the result without touching it.
func cloneChartCapabilities(src []ChartCapability) []ChartCapability {
	out := make([]ChartCapability, len(src))
	for i, c := range src {
		c.MaxSeries = clonePtr(c.MaxSeries)
		c.MaxPoints = clonePtr(c.MaxPoints)
		c.MaxCategories = clonePtr(c.MaxCategories)
		c.SupportsNegatives = clonePtr(c.SupportsNegatives)
		c.SupportsLogScale = clonePtr(c.SupportsLogScale)
		c.LabelStrategy = clonePtr(c.LabelStrategy)
		c.DensityBehavior = clonePtr(c.DensityBehavior)
		c.AuthoringSurface = clonePtr(c.AuthoringSurface)
		c.Aliases = slices.Clone(c.Aliases)
		out[i] = c
	}
	return out
}

// cloneDiagramCapabilities deep-copies the cached table.
func cloneDiagramCapabilities(src []DiagramCapability) []DiagramCapability {
	out := make([]DiagramCapability, len(src))
	for i, c := range src {
		c.MaxNodes = clonePtr(c.MaxNodes)
		c.MaxDepth = clonePtr(c.MaxDepth)
		c.OverflowBehavior = clonePtr(c.OverflowBehavior)
		c.RequiredFields = slices.Clone(c.RequiredFields)
		c.OptionalFields = slices.Clone(c.OptionalFields)
		c.Placements = slices.Clone(c.Placements)
		c.GridCellSupport = clonePtr(c.GridCellSupport)
		c.AuthoringSurface = clonePtr(c.AuthoringSurface)
		c.Aliases = slices.Clone(c.Aliases)
		out[i] = c
	}
	return out
}

// helpers to create pointers for literal values.
func intPtr(v int) *int       { return &v }
func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

// ChartCapabilities returns capability metadata for all known chart types.
// Limits reflect core/limits.go constants (MaxSeries=50, MaxCategories=200,
// MaxPoints=5000) and per-chart renderer behavior.
//
// Every entry has AuthoringSurface set to "svggen" — chart rendering lives in
// the svggen registry. Use this metadata to predict whether a chart type is
// reachable without round-tripping through render.
func ChartCapabilities() []ChartCapability {
	caps := cloneChartCapabilities(chartCapabilityTable())
	for i := range caps {
		caps[i].AuthoringSurface = strPtr("svggen")
		if a := Aliases(caps[i].Type); len(a) > 0 {
			caps[i].Aliases = a
		}
	}
	return caps
}

// chartCapabilityTable builds the static chart capability entries once; callers
// receive clones through ChartCapabilities.
var chartCapabilityTable = sync.OnceValue(func() []ChartCapability {
	caps := []ChartCapability{
		{
			Type:              "bar",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(true),
			LabelStrategy:     strPtr("labelled by default up to 16 bars: a value on every bar, no value axis or gridlines, a thin zero baseline (style.show_values:false or data.data_labels:false opts out); single-series non-time, non-ordinal categories sort descending (data.sort: desc|asc|none); category labels adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("category names over ~14 characters or a ranking read best as data.orientation \"horizontal\" (names in a left column, values past the bar ends); crowded categories recommend horizontal-bar-with-callouts or split; values spanning 1000x or more stay on a linear axis with value labels and report chart.wide_range_linear — log scale only when style.scale is \"log\", and a log axis is visibly titled \"log scale\""),
			Status:            "ready",
		},
		{
			Type:              "grouped_bar",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(true),
			LabelStrategy:     strPtr("labelled by default up to 16 bars (categories x series); data.highlight names the series the slide is about (others turn neutral grey); data.orientation \"horizontal\" and data.sort available; category labels adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("crowded categories recommend horizontal-bar-with-callouts or split; values spanning 1000x or more stay on a linear axis with value labels and report chart.wide_range_linear — log scale only when style.scale is \"log\", and a log axis is visibly titled \"log scale\""),
			Status:            "ready",
		},
		{
			Type:              "stacked_bar",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("segment labels (>=10pt, the chart value format, dropped when a segment cannot hold them) plus a bold total above each stack, on by default up to 16 segments; data.data_labels:false drops both; category labels adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("crowded categories recommend horizontal-bar-with-callouts or split; log-scale disabled for stacked"),
			Status:            "ready",
		},
		{
			Type:              "line",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("single-series lines up to 12 points carry value labels by default and then drop gridlines and value-axis ticks; data.highlight names the series the slide is about (accent1 2pt, labelled at its end; others dk1 38% 1pt without markers); markers drop when points x series > 12; category labels adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("crowded categories recommend horizontal-bar-with-callouts or split"),
			Status:            "ready",
		},
		{
			Type:              "area",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("single-series areas up to 12 points carry value labels by default and then drop gridlines and value-axis ticks; data.highlight names the series the slide is about; category labels adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("crowded categories recommend horizontal-bar-with-callouts or split"),
			Status:            "ready",
		},
		{
			Type:              "stacked_area",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("crowded categories recommend horizontal-bar-with-callouts or split; log-scale disabled for stacked"),
			Status:            "ready",
		},
		{
			Type:              "small_multiples",
			MaxSeries:         intPtr(SmallMultiplesMaxPanels),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("2–6 line panels, one per named series, over the shared categories; every panel has the same plot size and ONE y domain computed from all panels (equal values at equal heights, magnitudes compare), y tick labels on the left column only, one tick precision, category labels under every panel; data.y_scale \"independent\" gives each panel its own axis and prints \"Independent y-axes ... compare shapes, not levels\" under the title; data.highlight greys the other panels"),
			DensityBehavior:   strPtr("the grid (columns x rows) is chosen so every panel keeps a 3-tick plot height, category labels that fit their band and a panel title that fits its width; when no grid does, chart.plot_area_collapsed (shrink_or_split, fix truncate_or_split with max_panels_per_slide) — split the panels across slides or enlarge the chart; more than 6 panels or fewer than 2 fail validation"),
			Status:            "ready",
		},
		{
			Type:              "pie",
			MaxSeries:         intPtr(1),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(false),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("slices sorted largest-first clockwise from 12 o'clock (data.sort none keeps the authored order); up to 6 slices: direct \"Name NN%\" outside labels and no legend (style.show_legend forces it); above 6: legend plus outside pct labels; neighbouring outside labels are spread apart with leader lines so none overlap; data.highlight paints the named slices accent1 and the rest grey"),
			DensityBehavior:   strPtr("slices under 3% fold into one \"Other\" slice when two or more qualify (data.group_small_below_pct; 0 never folds); more than 7 slices raises CHART_OVERLOADED — use a bar chart; dynamic radius scaling for label fit; legend overflow capped at 45% height"),
			Status:            "ready",
		},
		{
			Type:              "donut",
			MaxSeries:         intPtr(1),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(false),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("slices sorted largest-first clockwise from 12 o'clock (data.sort none keeps the authored order); up to 6 slices: direct \"Name NN%\" outside labels and no legend (style.show_legend forces it); above 6: legend plus outside pct labels; neighbouring outside labels are spread apart with leader lines so none overlap; data.highlight paints the named slices accent1 and the rest grey"),
			DensityBehavior:   strPtr("slices under 3% fold into one \"Other\" slice when two or more qualify (data.group_small_below_pct; 0 never folds); more than 7 slices raises CHART_OVERLOADED — use a bar chart; dynamic radius scaling for label fit; legend overflow capped at 45% height"),
			Status:            "ready",
		},
		{
			Type:              "scatter",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("point labels placed around the point (right, above, left, below) against a chart-wide collision set; font and length reduced from 10 labelled points. ABOVE 15 LABELLED POINTS NO LABELS ARE DRAWN — the labels would cover the plot — and chart.scatter_label_skipped says how many were dropped; set style.show_values to force them"),
			DensityBehavior:   strPtr("labels clamped to viewBox; no truncation. Past 15 labelled points the labels are dropped rather than overlaid — label the points that matter"),
			Status:            "ready",
		},
		{
			Type:              "bubble",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("point labels placed around the bubble against a chart-wide collision set; font and length reduced from 10 labelled points. ABOVE 15 LABELLED POINTS NO LABELS ARE DRAWN and chart.scatter_label_skipped says how many were dropped; set style.show_values to force them"),
			DensityBehavior:   strPtr("bubble size range 4-20pt; labels clamped to viewBox. Past 15 labelled bubbles the labels are dropped rather than overlaid"),
			Status:            "ready",
		},
		{
			Type:              "radar",
			MaxSeries:         intPtr(50),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(false),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("radial axis labels; word-split; min 8pt font"),
			DensityBehavior:   strPtr("radius reduced at 8/12/16+ axes (80%/65%/60% of max)"),
			Status:            "ready",
		},
		{
			Type:              "waterfall",
			MaxSeries:         intPtr(1),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("value on every bar; increases accent1, decreases a tint of accent1, totals the neutral bar grey (dk1 38%); category labels adapt: shrink→two-line wrap→rotate up to 90°→bounded ellipsis; never thin nominal categories"),
			DensityBehavior:   strPtr("adaptive font 6+ points; axis starts at zero unless data.y_min zooms it (chart.axis_not_zero when that hides over half of a total); crowded categories recommend horizontal-bar-with-callouts or split"),
			Status:            "ready",
		},
		{
			Type:              "funnel",
			MaxSeries:         intPtr(1),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(false),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("stage name bold in a column on the left, value inside its bar (beside it when the bar is too narrow), stage-to-stage conversion (\"25% of Visitors\") in a column on the right level with the connector between two stages. show_conversion:false drops the conversions; style: tapered draws the earlier stacked trapezoids with inside labels"),
			DensityBehavior:   strPtr("centred bars of equal height joined by pale connectors; the widest bar is capped at 2.6x the funnel's height so a wide body does not stretch it. Stage width is CLAMPED by default — proportional, floored at the width that holds the stage's value — so a funnel spanning orders of magnitude keeps a labelled last stage; width_mode: proportional|equal|clamped. Stages take a single-hue ramp of accent1, not the categorical rotation, so no stage is painted in the template's alert red"),
			Status:            "ready",
		},
		{
			Type:              "gauge",
			MaxSeries:         intPtr(1),
			MaxPoints:         intPtr(1),
			MaxCategories:     intPtr(1),
			SupportsNegatives: boolPtr(true),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("large value (with unit, label beside it) over a horizontal bar from min to max; min, max and threshold bounds labelled under the bar, threshold labels under their bands"),
			DensityBehavior:   strPtr("single value display; value bar in the accent on a neutral track; thresholds are neutral bands behind a thinner value bar (their own color when given). style: dial (or start_angle / end_angle) draws the earlier speedometer arc"),
			Status:            "ready",
		},
		{
			Type:              "treemap",
			MaxSeries:         intPtr(1),
			MaxPoints:         intPtr(5000),
			MaxCategories:     intPtr(200),
			SupportsNegatives: boolPtr(false),
			SupportsLogScale:  boolPtr(false),
			LabelStrategy:     strPtr("name plus formatted value (with its share of the whole when values are not already shares of 100) centred in each cell by default, ink measured against the cell fill; style.show_values:false or data.data_labels:false shows names only; omitted if cell < LabelMinSize (12pt)"),
			DensityBehavior:   strPtr("squarify layout; labels hidden for small cells; recursive nesting supported"),
			Status:            "ready",
		},
	}
	for _, v := range []struct {
		typ                string
		series, categories int
	}{{"butterfly_chart", 2, 12}, {"mekko_chart", 6, 8}, {"combo_chart", 5, 12}} {
		caps = append(caps, ChartCapability{Type: v.typ, MaxSeries: intPtr(v.series), MaxCategories: intPtr(v.categories), SupportsNegatives: boolPtr(false), SupportsLogScale: boolPtr(false), LabelStrategy: strPtr("Explicit 12pt labels; measured fit or actionable refusal"), DensityBehavior: strPtr("Refuses crowded geometry; use fewer categories/series or a larger frame"), Status: "ready"})
	}
	return caps
})

// DiagramCapabilitiesReady returns capability metadata for diagram types with
// Status "ready". Stub/experimental types are excluded. Use this for
// agent-facing surfaces (MCP tools, skill-info) where advertising non-functional
// types erodes trust.
func DiagramCapabilitiesReady() []DiagramCapability {
	all := DiagramCapabilities()
	ready := make([]DiagramCapability, 0, len(all))
	for _, d := range all {
		if d.Status == "ready" {
			ready = append(ready, d)
		}
	}
	return ready
}

// diagramAuthoringSurface maps each known diagram type to the pipeline that
// owns its implementation. "svggen" types are registered in the svggen
// registry (svggen/init.go) and render as SVG. "native_ooxml" types are
// implemented in internal/generator/ as grouped OOXML shapes.
//
// Keep this map in sync with svggen/init.go (builtinDiagrams) and the native
// set in internal/generator/native_diagrams.go (placement metadata is derived
// from that dispatch in internal/generator/diagram_placement.go). The
// table-driven test in capabilities_test.go enforces the svggen side of this
// invariant: every "svggen" entry must resolve in DefaultRegistry().Get(); no
// "native_ooxml" entry may resolve there.
var diagramAuthoringSurface = map[string]string{
	"timeline":              "svggen",
	"venn":                  "svggen",
	"org_chart":             "svggen",
	"gantt":                 "svggen",
	"matrix_2x2":            "svggen",
	"fishbone":              "svggen",
	"process_flow":          "native_ooxml",
	"pyramid":               "native_ooxml",
	"swot":                  "native_ooxml",
	"porters_five_forces":   "native_ooxml",
	"house_diagram":         "native_ooxml",
	"business_model_canvas": "native_ooxml",
	"value_chain":           "native_ooxml",
	"nine_box_talent":       "native_ooxml",
	"kpi_dashboard":         "native_ooxml",
	"heatmap":               "native_ooxml",
	"pestel":                "native_ooxml",
	"panel_layout":          "native_ooxml",
	// icon_columns / icon_rows / stat_cards are layout-mode aliases for
	// panel_layout. Their implementation lives in internal/generator/panel_shapes.go.
	"icon_columns": "native_ooxml",
	"icon_rows":    "native_ooxml",
	"stat_cards":   "native_ooxml",
}

// DiagramCapabilities returns capability metadata for all known diagram types,
// including stubs. For agent-facing surfaces, prefer DiagramCapabilitiesReady.
//
// Every entry has AuthoringSurface populated from diagramAuthoringSurface; an
// unmapped entry triggers a panic at init time via the table-driven test, so
// adding a new diagram type forces a deliberate authoring-surface choice.
func DiagramCapabilities() []DiagramCapability {
	caps := cloneDiagramCapabilities(diagramCapabilityTable())
	for i := range caps {
		if surface, ok := diagramAuthoringSurface[caps[i].Type]; ok {
			s := surface
			caps[i].AuthoringSurface = &s
		}
		// Aliases only meaningful for svggen-registered types.
		if caps[i].AuthoringSurface != nil && *caps[i].AuthoringSurface == "svggen" {
			if a := Aliases(caps[i].Type); len(a) > 0 {
				caps[i].Aliases = a
			}
		}
	}
	return caps
}

// diagramCapabilityTable builds the static diagram capability entries once;
// callers receive clones through DiagramCapabilities.
var diagramCapabilityTable = sync.OnceValue(func() []DiagramCapability {
	caps := []DiagramCapability{
		{
			Type:     "timeline",
			MaxNodes: intPtr(7),
			MaxDepth: intPtr(1),
			// The renderer reads "activities" (alias "events") and has never
			// read "values"; it lays out whatever it is given rather than
			// refusing past the ceiling. Both halves of the old text were
			// wrong, and an agent building a payload from this entry got a
			// diagram with no data in it (go-slide-creator-umji).
			OverflowBehavior: strPtr("all stops are laid out; past max_nodes the stops compress and labels shorten — split across slides to keep them legible"),
			// "events" is the documented spelling (get_data_format_hints);
			// "activities" is the renderer's own key and is accepted too.
			RequiredFields: []string{"events"},
			OptionalFields: []string{"activities", "milestones", "show_today", "time_unit", "date", "body", "accent", "connector"},
			Status:         "ready",
		},
		{
			Type:             "process_flow",
			MaxNodes:         intPtr(50),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction for density"),
			RequiredFields:   []string{"steps"},
			OptionalFields:   []string{"description", "connections"},
			Status:           "ready",
		},
		{
			Type:             "pyramid",
			MaxNodes:         intPtr(20),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("error if >20 levels; font reduction at 8+"),
			RequiredFields:   []string{"levels"},
			OptionalFields:   []string{"description", "gap", "top_width_ratio"},
			Status:           "ready",
		},
		{
			Type:             "venn",
			MaxNodes:         intPtr(3),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("text wrapping and truncation within circles"),
			RequiredFields:   []string{"circles"},
			OptionalFields:   []string{"intersections", "circle_opacity", "overlap_ratio"},
			Status:           "ready",
		},
		{
			Type:             "swot",
			MaxNodes:         intPtr(4),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction for dense bullet lists"),
			RequiredFields:   []string{"strengths", "weaknesses", "opportunities", "threats"},
			OptionalFields:   []string{"footnote"},
			Status:           "ready",
		},
		{
			Type:     "org_chart",
			MaxNodes: intPtr(50),
			MaxDepth: intPtr(20),
			// The sibling limit is only half the story: when the tree is too deep
			// for the boxes to stay legible, the DEEPEST LEVEL is pruned entirely
			// — a 25-node, 3-level tree renders as 7 boxes. That is reported as
			// diagram.org_chart_depth_pruned, but the capability text said
			// nothing about it, so an agent budgeting against max_nodes:50 had no
			// idea the shape of the tree mattered (go-slide-creator-s5ur).
			OverflowBehavior: strPtr("siblings >9 collapsed to +N more indicator; deepest level pruned when boxes would fall below the legible minimum (reported as diagram.org_chart_depth_pruned, with the remaining parent showing '+N reports' under its own title) — max_nodes is a ceiling, not a guarantee, and a deep tree hits the depth prune well below it"),
			RequiredFields:   []string{"root"},
			OptionalFields:   []string{"title", "children", "node_width", "node_height", "max_visible_siblings"},
			Status:           "ready",
		},
		{
			Type:             "gantt",
			MaxNodes:         intPtr(50),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction; task name truncation with ellipsis"),
			RequiredFields:   []string{"tasks"},
			OptionalFields:   []string{"milestones", "time_unit", "show_progress", "footnote"},
			Status:           "ready",
		},
		{
			Type:             "matrix_2x2",
			MaxNodes:         intPtr(4),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("fixed 2x2 grid; body text truncated at 200 chars. In numeric points mode, quadrant captions reserve collision space; a point that would cover one is moved just below it with diagram.text_overlap warning, so check exact y-position evidence. For named items without numeric coordinates, use the native matrix-2x2 pattern or quadrant lists."),
			RequiredFields:   nil,
			OptionalFields:   []string{"points", "quadrants", "x_axis_label", "y_axis_label", "quadrant_labels", "highlight_quadrant"},
			Status:           "ready",
		},
		{
			Type:             "porters_five_forces",
			MaxNodes:         intPtr(5),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("fixed 5-force layout; text wrapping within force regions. A force with no intensity is drawn unscored — neutral surface, no intensity line — rather than defaulting to Medium (50%)"),
			RequiredFields:   nil,
			OptionalFields:   []string{"industry_name", "forces", "rivalry", "new_entrants", "substitutes", "suppliers", "buyers"},
			Status:           "ready",
		},
		{
			Type:             "house_diagram",
			MaxNodes:         intPtr(10),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("levels are sized from their text under a gabled roof; six or more sections in a row use the dense type sizes; more than 12 cells in a level, or a floors entry that is not a band or a row of cells, is refused"),
			RequiredFields:   nil,
			OptionalFields:   []string{"roof", "sections", "floors", "foundation", "footnote"},
			Status:           "ready",
		},
		{
			Type:             "business_model_canvas",
			MaxNodes:         intPtr(9),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("fixed 9-cell layout; 1-10 bullets per section; items >200 chars truncated"),
			RequiredFields:   []string{"key_partners", "key_activities", "key_resources", "value_propositions", "customer_relations", "channels", "customer_segments", "cost_structure", "revenue_streams"},
			OptionalFields:   nil,
			Status:           "ready",
		},
		{
			Type:             "value_chain",
			MaxNodes:         intPtr(20),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction for many items"),
			RequiredFields:   nil,
			OptionalFields:   []string{"primary", "support", "margin_label", "show_arrows"},
			Status:           "ready",
		},
		{
			Type:             "nine_box_talent",
			MaxNodes:         intPtr(50),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("dot collision; text truncation for overlapping badges"),
			// Either shape renders — a list of employees, or pre-placed cells —
			// so neither is required on its own (go-slide-creator-umji).
			RequiredFields: nil,
			OptionalFields: []string{"employees", "cells", "title", "x_label", "y_label", "x_axis_label", "y_axis_label", "x_axis_labels", "y_axis_labels"},
			Status:         "ready",
		},
		{
			Type:             "kpi_dashboard",
			MaxNodes:         intPtr(12),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("card grid layout; font reduction for many metrics. max_nodes IS enforced: metrics past it are dropped and reported as CONTENT_DROPPED naming how many"),
			RequiredFields:   []string{"metrics"},
			OptionalFields:   []string{"label", "value", "unit", "change", "trend", "good_direction"},
			Status:           "ready",
		},
		{
			Type:             "heatmap",
			MaxNodes:         intPtr(200),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("cell labels omitted when cells too small"),
			// Only the grid is required: the renderer draws an unlabelled
			// heatmap happily, and listing the labels as required sent agents
			// looking for data they did not have (go-slide-creator-umji).
			RequiredFields: []string{"values"},
			OptionalFields: []string{"row_labels", "col_labels", "color_scale"},
			Status:         "ready",
		},
		{
			Type:             "fishbone",
			MaxNodes:         intPtr(10),
			MaxDepth:         intPtr(2),
			OverflowBehavior: strPtr("categories >10 collapsed to overflow indicator"),
			RequiredFields:   []string{"effect"},
			OptionalFields:   []string{"categories"},
			Status:           "ready",
		},
		{
			Type:             "pestel",
			MaxNodes:         intPtr(6),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("fixed 6-segment layout"),
			RequiredFields:   nil,
			OptionalFields:   []string{"political", "economic", "social", "technological", "environmental", "legal"},
			Status:           "ready",
		},
		{
			Type:             "panel_layout",
			MaxNodes:         intPtr(12),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction for many panels"),
			RequiredFields:   []string{"panels"},
			OptionalFields:   []string{"layout", "title", "body", "icon", "color"},
			Status:           "ready",
		},
		{
			// Alias for panel_layout with layout="columns"; same panels[] schema.
			// Each panel accepts an icon (bundled name, inline svg_data, data URI,
			// or .svg file path) embedded as native SVG, with optional fill recolor.
			Type:             "icon_columns",
			MaxNodes:         intPtr(5),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction for many panels"),
			RequiredFields:   []string{"panels"},
			OptionalFields:   []string{"title", "body", "icon", "color"},
			Status:           "ready",
		},
		{
			// Alias for panel_layout with layout="rows".
			Type:             "icon_rows",
			MaxNodes:         intPtr(5),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("font reduction for many panels"),
			RequiredFields:   []string{"panels"},
			OptionalFields:   []string{"title", "body", "icon", "color"},
			Status:           "ready",
		},
		{
			// Alias for panel_layout with layout="stat_cards"; panels use a hero
			// "value" plus optional icon.
			Type:             "stat_cards",
			MaxNodes:         intPtr(4),
			MaxDepth:         intPtr(1),
			OverflowBehavior: strPtr("fixed 3-4 card layout"),
			RequiredFields:   []string{"panels"},
			OptionalFields:   []string{"title", "value", "icon", "color"},
			Status:           "ready",
		},
	}
	return caps
})

// naturalDiagramAspects maps non-chart diagram types to their natural width/height
// ratio (W/H) as defined by the renderer's intrinsic canvas. Only diagrams that
// declare fixed defaults via RenderWithHelperDimensions are listed; chart types
// that fit their container (via RenderWithHelper) intentionally have no entry.
//
// These are the proportions a caller gets when it asks for a diagram WITHOUT
// dimensions. When it supplies a box, the box wins.
//
// Values are sourced from the renderer constants:
//   - timeline:  RenderWithHelperDimensions(req, 800, 400, ...) → 2.0
//   - gantt:     RenderWithHelperDimensions(req, 900, 500, ...) → 1.8
//   - org_chart: RenderWithHelperDimensions(req, 1100, 700, ...) → ~1.57 (data adjusts)
//
// Keep this in sync with the per-diagram defaults in svggen/timeline.go,
// svggen/gantt.go, and svggen/org_chart.go.
var naturalDiagramAspects = map[string]float64{
	"timeline":  2.0,
	"gantt":     1.8,
	"org_chart": 1100.0 / 700.0,
}
