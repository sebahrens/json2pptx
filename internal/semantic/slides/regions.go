package slides

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Regions slides (go-slide-creator-fn2ka).
//
// One slide, one title, two or three typed regions side by side or stacked —
// the chart on the left with the margin KPI and the launch timeline on the
// right. Before this kind a DeckSpec slide carried exactly one kind, so the
// mixed slide every executive review has needed raw_json2pptx and left typed
// validation and semantic repair behind.
//
// The arrangement is bounded on purpose: four named arrangements over two or
// three regions with explicit proportions, not a layout optimizer. Every
// region compiles onto a primitive the raw engine already renders inside a
// shape_grid cell — an svggen diagram, a nested stat-hero / kpi-Nup /
// timeline-horizontal pattern, a native table, a picture or a text box — so
// there is no second layout engine, only a grid the compiler writes.

// Region kinds a regions slide can hold. Each one's fields are the ones the
// like-named slide kind uses (stat ↔ stat, table ↔ table, timeline ↔ timeline,
// kpis ↔ kpi_snapshot.kpis, chart ↔ chart_insight.chart, image ↔
// image_case.image).
const (
	RegionChart    = "chart"
	RegionStat     = "stat"
	RegionKPIs     = "kpis"
	RegionTable    = "table"
	RegionTimeline = "timeline"
	RegionImage    = "image"
	RegionText     = "text"
	RegionProcess  = "process"
	// RegionCycle is a loop, hub or nested rings: the cycle kind's fields.
	RegionCycle = "cycle"
)

// RegionKinds lists the region kinds in a stable order.
var RegionKinds = []string{RegionChart, RegionStat, RegionKPIs, RegionTable, RegionTimeline, RegionImage, RegionText, RegionCycle, RegionProcess, RegionOptionMatrix, RegionRiskHeatmap, RegionBridge}

// Region arrangements.
const (
	ArrangeQuad            = "quad"
	ArrangeMainLeft3       = "main_left_3"
	ArrangeMainTop3        = "main_top_3"
	ArrangeTilesOverPanels = "tiles_over_panels"
	ArrangeColumns         = "columns"     // 2–3 regions left to right; size_pct is each one's width
	ArrangeRows            = "rows"        // 2–3 regions top to bottom; size_pct is each one's height
	ArrangeMainLeft        = "main_left"   // regions[0] fills the left column; regions[1..2] stack on the right
	ArrangeMainRight       = "main_right"  // regions[0] fills the right column; regions[1..2] stack on the left
	ArrangeMainTop         = "main_top"    // regions[0] fills the top band; regions[1..2] sit side by side beneath it
	ArrangeMainBottom      = "main_bottom" // regions[0] fills the bottom band; regions[1..2] sit side by side above it
)

// RegionArrangements lists the arrangements in a stable order.
var RegionArrangements = []string{ArrangeColumns, ArrangeRows, ArrangeMainLeft, ArrangeMainRight, ArrangeMainTop, ArrangeMainBottom, ArrangeQuad, ArrangeMainLeft3, ArrangeMainTop3, ArrangeTilesOverPanels}

// Region bounds shared by validation and compile.
const (
	// RegionMinSizePct / RegionMaxSizePct bound one region's share: a sliver
	// below 15% cannot hold a chart or a number, and past 85% the others
	// cannot.
	RegionMinSizePct = 15
	RegionMaxSizePct = 85
	// RegionDefaultMainPct is the main region's share when it sets none.
	RegionDefaultMainPct = 60
	// RegionHeadingMax caps a region heading: one short line above the region.
	RegionHeadingMax = 60
	// RegionKPIMin / RegionKPIMax bound a kpis region: one number is a stat,
	// and past four cards a third of the slide holds no readable number.
	RegionKPIMin = 2
	RegionKPIMax = 4
	// RegionTextBodyMax / RegionTextBulletsMax bound a text region.
	RegionTextBodyMax    = 400
	RegionTextBulletsMax = 6
	// RegionTableMaxColumns / RegionTableMaxRows bound a table region: half a
	// slide holds fewer columns and rows than the whole one.
	RegionTableMaxColumns = 4
	RegionTableMaxRows    = 6
	// regionHeadingRowPt / regionCaptionRowPt are the fixed heights of a
	// region's heading and caption rows (one bold line; up to two italic
	// ones). An auto-height row's estimate was generous, and in a stacked
	// region it took the height the visual beneath it needed.
	regionHeadingRowPt = 20
	regionCaptionRowPt = 34
)

// RegionArrangementOf returns the payload's arrangement, defaulting to columns.
func RegionArrangementOf(body map[string]any) string {
	if a := strField(body, "arrangement"); a != "" {
		return a
	}
	return ArrangeColumns
}

// IsMainArrangement reports whether the arrangement has one main region and a
// two-region stack.
func IsMainArrangement(arrangement string) bool {
	switch arrangement {
	case ArrangeMainLeft, ArrangeMainRight, ArrangeMainTop, ArrangeMainBottom, ArrangeMainLeft3, ArrangeMainTop3, ArrangeTilesOverPanels:
		return true
	}
	return false
}

// RegionCountBounds returns the region count an arrangement takes.
func RegionCountBounds(arrangement string) (lo, hi int) {
	if arrangement == ArrangeQuad || arrangement == ArrangeMainLeft3 || arrangement == ArrangeMainTop3 {
		return 4, 4
	}
	switch arrangement {
	case ArrangeMainLeft, ArrangeMainRight, ArrangeMainTop, ArrangeMainBottom:
		// Two regions are a main pane and one side pane at the full side share.
		return 2, 3
	}
	if IsMainArrangement(arrangement) {
		return 3, 3
	}
	return 2, 3
}

// RegionCountWords phrases a region count bound: "exactly 3", "2–3".
func RegionCountWords(lo, hi int) string {
	if lo == hi {
		return fmt.Sprintf("exactly %d", lo)
	}
	return fmt.Sprintf("%d–%d", lo, hi)
}

// RegionCountAdvice names the arrangement an author who has the wrong number
// of regions probably wants: a two-pane split is columns or rows with size_pct.
func RegionCountAdvice(arrangement string, n int) string {
	switch {
	case n == 2 && (arrangement == ArrangeMainLeft3 || arrangement == ArrangeMainTop3 || arrangement == ArrangeQuad || arrangement == ArrangeTilesOverPanels):
		return "For a two-pane split use arrangement columns (side by side) or rows (stacked) with size_pct on each region, e.g. 65 and 35"
	case n == 4:
		return "Four regions fit quad, main_left_3 or main_top_3"
	case n == 3:
		return "Three regions fit columns, rows, main_left, main_right, main_top, main_bottom or tiles_over_panels"
	}
	return "Use columns/rows for 2–3 regions, quad/main_left_3/main_top_3 for four, tiles_over_panels for KPI tiles above two panels"
}

// RegionList returns the payload's regions in order. A non-object entry is
// returned as nil so indices stay aligned with the authored list.
func RegionList(body map[string]any) []map[string]any {
	raw, ok := body["regions"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, len(raw))
	for i, e := range raw {
		out[i], _ = e.(map[string]any)
	}
	return out
}

// RegionSizePct returns a region's authored size_pct, or 0 when unset.
func RegionSizePct(region map[string]any) float64 {
	switch v := region["size_pct"].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

// regionWeight is a region kind's claim on space a share was not authored
// for: a stat needs less than the timeline or table stacked with it, and a
// chart more than either (go-slide-creator-vae7f).
//
// It is a design constant, not a measurement: this package has no font
// metrics. The engine measures what it can when it expands the grid (a text
// row in a rows / main_* stack, a table's grown height, the width of a text or
// table column: cmd/json2pptx regions_stack.go, stack_balance.go,
// regions_columns.go) and these weights, regionColumnWeightOf and
// regionMinHeightPct seed only the shares of regions that are not measured:
// stacks with no text region, a chart's or a pattern's share, and any share an
// author wrote (go-slide-creator-2kee4).
var regionWeight = map[string]float64{RegionStat: 2, RegionChart: 4, RegionCycle: 4, RegionOptionMatrix: 4, RegionRiskHeatmap: 4, RegionBridge: 4}

func regionWeightOf(r map[string]any) float64 {
	if w, ok := regionWeight[strField(r, "kind")]; ok {
		return w
	}
	return 3
}

// Side-by-side columns (the columns arrangement) split the slide's WIDTH, and
// a text region needs width in proportion to its longest line: three short
// bullets beside a chart do not need the 43% the kind weights gave them, so
// the chart takes the slack (go-slide-creator-2kee4). The need is the longest
// line (bullet or body, capped where it wraps) at the body step the pane may
// grow to, over the content width; a longer line keeps the default claim.
const (
	// regionTextCharPt is the width of one character of a pane's text at
	// the 18pt growth ceiling, regionTextPadPt its bullet and inset, and
	// regionColumnsWidthPt a 13.33in slide's content width.
	regionTextCharPt     = 9.6
	regionTextPadPt      = 48.0
	regionColumnsWidthPt = 870.0
	// regionTextWrapChars is the line length from which the text wraps and
	// claims no more width.
	regionTextWrapChars = 40
	// regionTextMinShare is the least share of the width a text pane takes.
	regionTextMinShare = 0.32
)

// regionColumnWeightOf is regionWeightOf for a region in a side-by-side split.
func regionColumnWeightOf(r map[string]any) float64 {
	def := regionWeightOf(r)
	if strField(r, "kind") != RegionText {
		return def
	}
	longest := regionTextLongestLine(r)
	if longest <= 0 {
		return def
	}
	share := (float64(min(longest, regionTextWrapChars))*regionTextCharPt + regionTextPadPt) / regionColumnsWidthPt
	if share < regionTextMinShare {
		share = regionTextMinShare
	}
	// The weight that gives the text that share beside a chart (weight 4).
	w := regionWeight[RegionChart] * share / (1 - share)
	if w >= def {
		return def
	}
	return w
}

// regionTextLongestLine is the character count of the longest bullet or body
// line of a text region.
func regionTextLongestLine(r map[string]any) int {
	longest := len([]rune(strField(r, "body")))
	if bullets, ok := r["bullets"].([]any); ok {
		for _, b := range bullets {
			t, _ := scalarText(b)
			longest = max(longest, len([]rune(t)))
		}
	}
	return longest
}

// ResolveShares fills unset shares (0) with what the set ones leave, split in
// proportion to weights (nil: equally), so the group sums to 100. Authored
// shares are preferences: shares that do not sum to 100 are scaled to it, and
// set shares that leave an unset region under RegionMinSizePct are scaled down
// to make room (go-slide-creator-wod11). It errors only when the unset regions
// cannot each hold RegionMinSizePct.
func ResolveShares(shares, weights []float64) ([]float64, error) {
	out := append([]float64(nil), shares...)
	sum, unsetWeight := 0.0, 0.0
	weight := func(i int) float64 {
		if i < len(weights) && weights[i] > 0 {
			return weights[i]
		}
		return 1
	}
	for i, s := range shares {
		if s > 0 {
			sum += s
		} else {
			unsetWeight += weight(i)
		}
	}
	if unsetWeight == 0 {
		if math.Abs(sum-100) > 1 {
			// An authored share is a preference: shares that do not sum to
			// 100 are scaled to it, each kept inside its bounds
			// (go-slide-creator-wod11).
			return normaliseShares(out), nil
		}
		return out, nil
	}
	rest := 100 - sum
	unsetCount := 0
	for i := range out {
		if out[i] <= 0 {
			unsetCount++
		}
	}
	if rest < float64(unsetCount)*RegionMinSizePct {
		// The set shares leave the unset regions less than a readable
		// share: scale the set ones down to make room for them.
		keep := 100 - float64(unsetCount)*RegionMinSizePct*1.5
		if keep <= 0 || sum <= 0 {
			return nil, fmt.Errorf("%d regions without a size_pct cannot each hold %d%%", unsetCount, RegionMinSizePct)
		}
		for i := range out {
			if out[i] > 0 {
				out[i] = math.Round(math.Max(out[i]*keep/sum, RegionMinSizePct)*100) / 100
			}
		}
		sum = 0
		for _, v := range out {
			sum += v
		}
		rest = 100 - sum
	}
	for i := range out {
		if out[i] > 0 {
			continue
		}
		out[i] = math.Round(rest*weight(i)/unsetWeight*100) / 100
		if out[i] < RegionMinSizePct {
			return nil, fmt.Errorf("the set size_pct values sum to %g, leaving %g%% for the region(s) without one; each region needs at least %d%%", sum, math.Max(rest, 0), RegionMinSizePct)
		}
	}
	return out, nil
}

// normaliseShares scales fully authored shares to sum to 100 and keeps each
// inside RegionMinSizePct..RegionMaxSizePct.
func normaliseShares(shares []float64) []float64 {
	out := append([]float64(nil), shares...)
	for range 4 {
		sum := 0.0
		for _, v := range out {
			sum += v
		}
		if sum <= 0 {
			return out
		}
		for i := range out {
			out[i] = math.Min(math.Max(out[i]*100/sum, RegionMinSizePct), RegionMaxSizePct)
		}
	}
	for i := range out {
		out[i] = math.Round(out[i]*100) / 100
	}
	return out
}

// regionMinHeightPct is the least share of a vertical group — the rows of a
// rows arrangement, a main_left / main_right stack, the main row and the
// band beneath or above it in main_top / main_bottom — a region reads in on
// the shortest shipped content area (atlas-multimaster's Tall Title: about
// 217pt under a title and takeaway). The values are measured with validate_deck_spec on every
// shipped template (go-slide-creator-umev3): a stat needs 30% (35% with a
// context line), a three-stop timeline 45%, a table 15% per line including
// the header, a chart what its decoration leaves room for
// (regionChartMinPct), and a heading row another 10%. A stat weighted under a
// timeline or table must still clear these on that layout.
//
// With chartFloor a chart asks only the 30% floor it had before its
// decoration was counted: shares are raised to the floors first, and a chart
// then takes the rest of its need only from what the other regions hold above
// their own minimums. A text, stat or timeline squeezed below its minimum is
// refused, while a short chart is drawn and reported (chart.plot_area_collapsed
// with a side-by-side alternative), so the chart is the region that yields
// when the group cannot hold every minimum.
func regionMinHeightPct(r map[string]any, chartFloor bool) float64 {
	var pct float64
	switch strField(r, "kind") {
	case RegionStat:
		pct = 30
		if strField(r, "context") != "" {
			pct = 35
		}
	case RegionTimeline:
		// On the shortest area a three-stop timeline reads from 35% of a rows or
		// main_left stack (40% as a main_top band), and under a heading from
		// 50% (55% as a band); the other templates need 5–10% less. It
		// needed 55% while its fixed 47pt date row and inset stop text left
		// the labels nothing at 35–45% (go-slide-creator-wj8uz).
		pct = 45
	case RegionTable:
		rows, _ := r["rows"].([]any)
		pct = 15 * float64(len(rows)+1)
	case RegionKPIs:
		pct = 30
	case RegionChart:
		pct = 30
		if !chartFloor {
			pct = regionChartMinPct(r)
		}
	case RegionImage:
		pct = 25
	case RegionCycle:
		pct = cycleRegionMinHeightPct
	case RegionOptionMatrix, RegionRiskHeatmap, RegionBridge:
		pct = regionPatternMinHeightPct(r)
	default:
		pct = RegionMinSizePct
	}
	if RegionHeading(r) != "" {
		pct += 10
	}
	return math.Min(pct, RegionMaxSizePct)
}

// regionChartMinPct is the least height share a chart region's plot reads
// in. A vertical cartesian chart's title, x-axis labels, value-label headroom,
// value axis and legend take a fixed height that does not shrink with its
// region, and svggen reports chart.plot_area_collapsed under it (fewer than
// two label lines of labelled plot, or three ticks 1.6 lines apart on a value
// axis). The steps are measured with validate_deck_spec on the
// shortest shipped content area (atlas-multimaster's Tall Title) (go-slide-creator-9re9p, go-slide-creator-
// qpd9c): a single labelled bar series reads at 45%, a labelled line (its
// markers add headroom) 50%, a value axis adds 15% and a legend — a stacked
// chart, or more series than direct labels name — another 20%. A chart title
// adds a header line, and a region heading costs a chart 15% rather than 10%.
// Other charts keep the 30% they read in.
func regionChartMinPct(r map[string]any) float64 {
	return RegionChartSpecMinPct(chartSpec(r), RegionHeading(r) != "")
}

// RegionChartSpecMinPct is regionChartMinPct for a chart already in a grid
// cell: the share of the 215pt reference area (RegionReferenceFramePt) its plot
// reads in, with the heading's extra cost when the region has one. The engine
// converts it to points to give a chart in a short body its height first
// (go-slide-creator-vbs4p).
func RegionChartSpecMinPct(chart *types.DiagramSpec, headed bool) float64 {
	if chart == nil {
		return 30
	}
	kind := strings.TrimSuffix(chart.Type, "_chart")
	switch kind {
	case "bar", "column", "grouped_bar", "stacked_bar", "line", "area", "stacked_area", "waterfall":
	default:
		return 30
	}
	series := 1
	if s, ok := chart.Data["series"].([]any); ok && len(s) > 0 {
		series = len(s)
	}
	stacked := strings.HasPrefix(kind, "stacked")
	pct := 45.0
	if strings.HasSuffix(kind, "line") || strings.HasSuffix(kind, "area") {
		pct += 5
	}
	if series > 1 || stacked {
		pct += 15
	}
	if stacked || series > 4 {
		pct += 20
	}
	if chart.Title != "" {
		pct += 10
	}
	if headed {
		// On top of the 10% every heading adds: the measured cost of a
		// heading over a chart on the shortest area is 15%.
		pct += 5
	}
	return math.Max(pct, regionBarCategoriesPct(kind, chart))
}

// regionBarPitchPt is the height one horizontal bar and its label are given,
// and regionBarAreaPt the shortest content area they are measured on (the
// 215pt the minimums above are in).
const (
	regionBarPitchPt = 16.0
	regionBarAreaPt  = 215.0
	// RegionReferenceFramePt is the content-area height the percentage
	// minimums are measured on.
	RegionReferenceFramePt = regionBarAreaPt
)

// regionBarCategoriesPct is the share a horizontal bar chart needs for its
// categories alone: a bar per label at a readable pitch. Thirteen bars in the
// share a three-bar chart reads in were drawn about 8px each, with their
// labels overlapping (go-slide-creator-6u6ht), so the chart asks for the
// height its categories need before a text region keeps its own.
func regionBarCategoriesPct(kind string, chart *types.DiagramSpec) float64 {
	if (kind != "bar" && kind != "grouped_bar" && kind != "stacked_bar") || chart.Data["orientation"] != "horizontal" {
		return 0
	}
	cats, _ := chart.Data["categories"].([]any)
	return float64(len(cats)) * regionBarPitchPt / regionBarAreaPt * 100
}

// raiseToMinimums lifts every unset share below its minimum to it, taking
// the difference from the other unset shares in proportion to what they
// hold above their own minimums. Authored shares are kept. When the others
// cannot give enough, each short share gets the same fraction of its
// deficit, and validation reports the region that still does not read.
func raiseToMinimums(shares []float64, unset []bool, mins []float64) []float64 {
	out := append([]float64(nil), shares...)
	need, avail := 0.0, 0.0
	for i := range out {
		if !unset[i] {
			continue
		}
		if out[i] < mins[i] {
			need += mins[i] - out[i]
		} else {
			avail += out[i] - mins[i]
		}
	}
	if need == 0 || avail == 0 {
		return out
	}
	take := math.Min(need, avail)
	for i := range out {
		if !unset[i] {
			continue
		}
		if out[i] < mins[i] {
			out[i] += (mins[i] - out[i]) * take / need
		} else {
			out[i] -= (out[i] - mins[i]) * take / avail
		}
		out[i] = math.Round(out[i]*100) / 100
	}
	return out
}

// raiseToFloorsThenMinimums raises unset shares to every region's floor —
// minsOf(true), where a chart asks only its 30% floor — and then a chart to
// its decoration-sized minimum, minsOf(false), from what the others hold
// above theirs.
func raiseToFloorsThenMinimums(shares []float64, unset []bool, minsOf func(chartFloor bool) []float64) []float64 {
	return raiseToMinimums(raiseToMinimums(shares, unset, minsOf(true)), unset, minsOf(false))
}

// RegionGroupShares resolves the shares of the two size groups of a regions
// payload: the main axis (columns / rows: every region; main_*: the main
// region and the stack) and, for main_* arrangements, the stack's own split.
// Unset shares are split by region kind (see regionWeight), then any unset
// share of a vertical group is raised to its kind's readable minimum (see
// regionMinHeightPct; a chart's decoration-sized minimum yields to the others).
func RegionGroupShares(body map[string]any) (axis, stack []float64, err error) {
	regions := RegionList(body)
	arrangement := RegionArrangementOf(body)
	if arrangement == ArrangeQuad {
		return []float64{50, 50}, []float64{50, 50}, nil
	}
	if !IsMainArrangement(arrangement) {
		shares := make([]float64, len(regions))
		weights := make([]float64, len(regions))
		unset := make([]bool, len(regions))
		for i, r := range regions {
			shares[i] = RegionSizePct(r)
			weights[i] = regionWeightOf(r)
			if arrangement == ArrangeColumns {
				weights[i] = regionColumnWeightOf(r)
			}
			unset[i] = shares[i] <= 0
		}
		if arrangement == ArrangeColumns {
			if measured := regionColumnShares(regions, shares); measured != nil {
				shares = measured
			}
		}
		axis, err = ResolveShares(shares, weights)
		if err == nil && arrangement == ArrangeRows {
			axis = raiseToFloorsThenMinimums(axis, unset, func(chartFloor bool) []float64 {
				mins := make([]float64, len(regions))
				for i, r := range regions {
					mins[i] = regionMinHeightPct(r, chartFloor)
				}
				return mins
			})
		}
		return axis, nil, err
	}
	lo, hi := RegionCountBounds(arrangement)
	if len(regions) < lo || len(regions) > hi {
		return nil, nil, fmt.Errorf("%s takes %s regions", arrangement, RegionCountWords(lo, hi))
	}
	main := RegionSizePct(regions[0])
	mainUnset := main <= 0
	if mainUnset {
		main = RegionDefaultMainPct
		if arrangement == ArrangeTilesOverPanels {
			main = 30
		}
	}
	axis = []float64{main, 100 - main}
	stackShares, stackWeights, unset := make([]float64, len(regions)-1), make([]float64, len(regions)-1), make([]bool, len(regions)-1)
	for i, r := range regions[1:] {
		stackShares[i] = RegionSizePct(r)
		stackWeights[i] = regionWeightOf(r)
		unset[i] = stackShares[i] <= 0
	}
	stack, err = ResolveShares(stackShares, stackWeights)
	if err != nil {
		return axis, stack, fmt.Errorf("regions[1..] (the side panes; regions[0]'s size_pct is the main pane's own share and is not counted): %w", err)
	}
	switch arrangement {
	case ArrangeMainLeft, ArrangeMainRight, ArrangeMainLeft3:
		// The stack splits the column's height.
		stack = raiseToFloorsThenMinimums(stack, unset, func(chartFloor bool) []float64 {
			mins := make([]float64, len(regions)-1)
			for i, r := range regions[1:] {
				mins[i] = regionMinHeightPct(r, chartFloor)
			}
			return mins
		})
	default:
		// The main region and the band split the height; the band is as
		// tall as its taller-needing region.
		axis = raiseToFloorsThenMinimums(axis, []bool{mainUnset, mainUnset}, func(chartFloor bool) []float64 {
			band := 0.0
			for _, r := range regions[1:] {
				band = math.Max(band, regionMinHeightPct(r, chartFloor))
			}
			return []float64{regionMinHeightPct(regions[0], chartFloor), band}
		})
	}
	return axis, stack, err
}

// anyRegionSizeAuthored reports whether any region carries an authored size_pct.
func anyRegionSizeAuthored(regions []map[string]any) bool {
	for _, r := range regions {
		if RegionSizePct(r) > 0 {
			return true
		}
	}
	return false
}

// regionBuild is one region compiled to a grid cell, with the source links its
// content emitted relative to the cell (RawPath is a suffix such as
// ".pattern.values.value", "" for the cell itself).
type regionBuild struct {
	cell  *deckinput.GridCellInput
	links []SourceLink
}

// CompileRegions compiles a regions payload onto one blank-title slide whose
// shape_grid holds every region at its allocated share. It returns an error
// only for a payload validation already refuses (an unknown arrangement, a
// region count or share outside the bounds, an unknown region kind): a regions
// slide has no single-kind fallback to degrade to, so it never compiles a
// half-formed grid.
func CompileRegions(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	arrangement := RegionArrangementOf(in.Body)
	regions := alignSiblingCharts(RegionList(in.Body))
	lo, hi := RegionCountBounds(arrangement)
	if !slices.Contains(RegionArrangements, arrangement) {
		return nil, nil, fmt.Errorf("unknown arrangement %q", arrangement)
	}
	if len(regions) < lo || len(regions) > hi {
		return nil, nil, fmt.Errorf("arrangement %q takes %s regions; found %d. %s", arrangement, RegionCountWords(lo, hi), len(regions), RegionCountAdvice(arrangement, len(regions)))
	}
	axis, stack, err := RegionGroupShares(in.Body)
	if err != nil {
		return nil, nil, err
	}

	builds := make([]regionBuild, len(regions))
	anchors := regionAnchors(arrangement, regions)
	for i, r := range regions {
		b, berr := compileRegion(in, i, r, anchors[i])
		if berr == nil && anchors[i] != "" && strField(r, "kind") == RegionText {
			b, berr = regionTextBesideCycle(r, anchors[i])
		}
		if berr != nil {
			return nil, nil, fmt.Errorf("regions[%d]: %w", i, berr)
		}
		builds[i] = b
	}

	rebalance := !cycleLeadsStack(arrangement, regions)
	if arrangement == ArrangeRows || arrangement == ArrangeColumns {
		// A rows or columns slide keeps every authored size_pct as written.
		rebalance = rebalance && !anyRegionSizeAuthored(regions)
	}
	grid, cellPaths := regionGrid(arrangement, axis, stack, builds, rebalance)
	if err := applyRegionSeams(grid, builds, in.Body); err != nil {
		return nil, nil, err
	}
	stampCompilerSource(grid, regionsGridSource, 0)
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title", ShapeGrid: grid}
	links := titleLink(slide, in)
	for i, b := range builds {
		cellRaw := in.rawSlide() + ".shape_grid" + cellPaths[i]
		regionSem := fmt.Sprintf("%s.regions[%d]", in.semSlide(), i)
		links = append(links, SourceLink{RawPath: cellRaw, SemanticPath: regionSem})
		for _, l := range b.links {
			links = append(links, SourceLink{RawPath: cellRaw + l.RawPath, SemanticPath: regionSem + l.SemanticPath})
		}
	}

	if src, field := regionsSourceLine(in.Body); src != "" {
		slide.Source = src
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".source", SemanticPath: in.semSlide() + field})
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// regionsGridSource is the source stamp of the grids a regions slide is
// compiled to.
const regionsGridSource = jsonschema.CompilerSourcePrefix + "regions"

// stampCompilerSource marks grid and the grids nested in its cells as built
// by the compiler. Their heading rows, gaps and unsized text are points
// designed on the standard slide, so the engine scales them with a larger
// slide as it scales a pattern's (go-slide-creator-o9n8u); an authored
// raw_json2pptx grid carries no stamp and keeps its points. A nested grid
// that already names a source keeps it.
func stampCompilerSource(grid *deckinput.ShapeGridInput, source string, depth int) {
	if grid == nil || depth > 8 {
		return
	}
	if grid.Source == "" {
		grid.Source = source
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil {
				stampCompilerSource(cell.Grid, source, depth+1)
			}
		}
	}
}

// regionsSourceLine joins the slide's own source and each region's, dropping
// repeats, into the one attribution line the slide renders. The field is the
// semantic path suffix of the first source.
func regionsSourceLine(body map[string]any) (string, string) {
	var parts []string
	field := ""
	add := func(s, f string) {
		if s == "" {
			return
		}
		for _, p := range parts {
			if strings.EqualFold(p, s) {
				return
			}
		}
		if field == "" {
			field = f
		}
		parts = append(parts, s)
	}
	add(strField(body, "source"), ".source")
	for i, r := range RegionList(body) {
		add(strField(r, "source"), fmt.Sprintf(".regions[%d].source", i))
	}
	return strings.Join(parts, "; "), field
}

// regionGrid lays the compiled regions out for the arrangement. It returns the
// grid and each region's cell path relative to the grid
// (".rows[0].cells[1].grid.rows[0].cells[0]").
func regionGrid(arrangement string, axis, stack []float64, builds []regionBuild, rebalanceStack bool) (*deckinput.ShapeGridInput, []string) {
	paths := make([]string, len(builds))
	cellAt := func(r, c int) string { return fmt.Sprintf(".rows[%d].cells[%d]", r, c) }
	switch arrangement {
	case ArrangeQuad:
		grid := &deckinput.ShapeGridInput{Columns: shareColumns([]float64{50, 50})}
		for row := 0; row < 2; row++ {
			grid.Rows = append(grid.Rows, deckinput.GridRowInput{Height: 50, Cells: []*deckinput.GridCellInput{builds[2*row].cell, builds[2*row+1].cell}})
			paths[2*row] = cellAt(row, 0)
			paths[2*row+1] = cellAt(row, 1)
		}
		return grid, paths
	case ArrangeRows:
		g := &deckinput.ShapeGridInput{Columns: json.RawMessage("1")}
		for i, b := range builds {
			g.Rows = append(g.Rows, deckinput.GridRowInput{Height: axis[i], Cells: []*deckinput.GridCellInput{b.cell}})
			paths[i] = cellAt(i, 0)
		}
		// With no share authored, the engine measures the text rows and lets
		// the chart / image / pattern rows absorb the rest (go-slide-creator-2kee4).
		if rebalanceStack {
			g.Source = jsonschema.CompilerRegionsStackSource
		}
		return g, paths
	case ArrangeMainLeft, ArrangeMainRight, ArrangeMainLeft3:
		// The stack's stamp lets the engine re-split it by the measured need
		// of a text region when it expands the stack (go-slide-creator-18dqh).
		// Beside a cycle the two regions meet at the stack's seam instead
		// (regionAnchors), which a re-split would move to the column's foot.
		side := &deckinput.ShapeGridInput{Columns: json.RawMessage("1")}
		for i, build := range builds[1:] {
			side.Rows = append(side.Rows, deckinput.GridRowInput{Height: stack[i], Cells: []*deckinput.GridCellInput{build.cell}})
		}
		if rebalanceStack {
			side.Source = jsonschema.CompilerRegionsStackSource
		}
		mainCol, sideCol := 0, 1
		cols := axis
		if arrangement == ArrangeMainRight {
			mainCol, sideCol = 1, 0
			cols = []float64{axis[1], axis[0]}
		}
		cells := make([]*deckinput.GridCellInput, 2)
		cells[mainCol] = builds[0].cell
		cells[sideCol] = &deckinput.GridCellInput{Grid: side}
		paths[0] = cellAt(0, mainCol)
		for i := 1; i < len(builds); i++ {
			paths[i] = cellAt(0, sideCol) + ".grid" + cellAt(i-1, 0)
		}
		return &deckinput.ShapeGridInput{Columns: shareColumns(cols), Rows: []deckinput.GridRowInput{{Cells: cells}}}, paths
	case ArrangeMainTop, ArrangeMainBottom, ArrangeMainTop3, ArrangeTilesOverPanels:
		cells := make([]*deckinput.GridCellInput, len(builds)-1)
		for i, build := range builds[1:] {
			cells[i] = build.cell
		}
		side := &deckinput.ShapeGridInput{Columns: shareColumns(stack), Rows: []deckinput.GridRowInput{{Cells: cells}}}
		mainRow, sideRow := 0, 1
		heights := axis
		if arrangement == ArrangeMainBottom {
			mainRow, sideRow = 1, 0
			heights = []float64{axis[1], axis[0]}
		}
		rows := make([]deckinput.GridRowInput, 2)
		rows[mainRow] = deckinput.GridRowInput{Height: heights[mainRow], Cells: []*deckinput.GridCellInput{builds[0].cell}}
		rows[sideRow] = deckinput.GridRowInput{Height: heights[sideRow], Cells: []*deckinput.GridCellInput{{Grid: side}}}
		paths[0] = cellAt(mainRow, 0)
		for i := 1; i < len(builds); i++ {
			paths[i] = cellAt(sideRow, 0) + ".grid" + cellAt(0, i-1)
		}
		return &deckinput.ShapeGridInput{Columns: json.RawMessage("1"), Rows: rows}, paths
	default: // columns
		cells := make([]*deckinput.GridCellInput, len(builds))
		for i, b := range builds {
			cells[i] = b.cell
			paths[i] = cellAt(0, i)
		}
		g := &deckinput.ShapeGridInput{Columns: shareColumns(axis), Rows: []deckinput.GridRowInput{{Cells: cells}}}
		// With no share authored, the engine measures the text and table
		// columns and re-splits the width (go-slide-creator-2kee4).
		if rebalanceStack {
			g.Source = jsonschema.CompilerRegionsColumnsSource
		}
		return g, paths
	}
}

// shareColumns encodes percentage shares as a grid columns array.
func shareColumns(shares []float64) json.RawMessage {
	rounded := make([]float64, len(shares))
	for i, s := range shares {
		rounded[i] = math.Round(s*100) / 100
	}
	b, _ := json.Marshal(rounded)
	return b
}

// compileRegion builds one region's cell: its content, under its heading when
// it has one (and an image's caption beneath it).
//
// anchor is where a region that stands beside a cycle region places a visual
// that is only as tall as its content (see regionAnchors): "center", "bottom"
// or "top"; "" is the region's own placement. A ring is centred in its column
// and has no top edge, so a KPI row, a stat, a timeline or a table is set on
// the ring's centre line with its heading directly above it, instead of
// hanging from the top of the column as a thin band over white space
// (go-slide-creator-n3q0o; the text region's own case is
// regionTextBesideCycle). A chart or an image fills its cell and keeps its
// heading on top.
func compileRegion(in Input, idx int, r map[string]any, anchor string) (regionBuild, error) {
	if r == nil {
		return regionBuild{}, fmt.Errorf("a region must be an object")
	}
	kind := strField(r, "kind")
	content, err := compileRegionContent(in, idx, kind, r)
	if err != nil {
		return regionBuild{}, err
	}

	heading := RegionHeading(r)
	caption := ""
	if kind == RegionImage {
		caption = strField(r, "caption")
	}
	// bandPt is the height of the content row of a region anchored beside a
	// cycle; 0 leaves the content the rest of the cell.
	bandPt := 0.0
	if anchor != "" {
		bandPt = regionBandBesideCyclePt(r)
	}
	if bandPt > 0 && heading == "" && len(content.cell.Pattern) > 0 {
		// A pattern places its own content-sized block in the cell.
		if err := anchorPatternCell(content.cell, anchor); err != nil {
			return regionBuild{}, err
		}
		return content, nil
	}
	if heading == "" && caption == "" && bandPt == 0 {
		return content, nil
	}
	// A heading or caption is its own content-sized row, so the region's
	// visual keeps the rest of the cell instead of sharing a text box with it.
	g := &deckinput.ShapeGridInput{Columns: json.RawMessage("1"), RowGap: 4}
	if bandPt > 0 {
		// Heading and band are one block, placed in the cell as a whole.
		g.VerticalAlign = anchor
	}
	var links []SourceLink
	if heading != "" {
		g.Rows = append(g.Rows, deckinput.GridRowInput{MinHeight: regionHeadingRowPt, MaxHeight: regionHeadingRowPt, Cells: []*deckinput.GridCellInput{
			labelCell(regionParagraph{Content: heading, Bold: true}, "b"),
		}})
		links = append(links, SourceLink{RawPath: fmt.Sprintf(".grid.rows[%d].cells[0]", len(g.Rows)-1), SemanticPath: RegionHeadingField(r)})
	}
	contentRow := len(g.Rows)
	g.Rows = append(g.Rows, deckinput.GridRowInput{MaxHeight: bandPt, Cells: []*deckinput.GridCellInput{content.cell}})
	prefix := fmt.Sprintf(".grid.rows[%d].cells[0]", contentRow)
	links = append(links, SourceLink{RawPath: prefix, SemanticPath: ""})
	for _, l := range content.links {
		links = append(links, SourceLink{RawPath: prefix + l.RawPath, SemanticPath: l.SemanticPath})
	}
	if caption != "" {
		g.Rows = append(g.Rows, deckinput.GridRowInput{MinHeight: regionCaptionRowPt, MaxHeight: regionCaptionRowPt, Cells: []*deckinput.GridCellInput{
			labelCell(regionParagraph{Content: caption, Italic: true}, "t"),
		}})
		links = append(links, SourceLink{RawPath: fmt.Sprintf(".grid.rows[%d].cells[0]", len(g.Rows)-1), SemanticPath: ".caption"})
	}
	return regionBuild{cell: &deckinput.GridCellInput{Grid: g}, links: links}, nil
}

// compileRegionContent builds the visual a region's kind draws, before any
// heading, caption or anchoring is wrapped around it.
func compileRegionContent(in Input, idx int, kind string, r map[string]any) (regionBuild, error) {
	switch kind {
	case RegionChart:
		return regionChart(in, r)
	case RegionStat:
		return regionStat(r)
	case RegionKPIs:
		return regionKPIs(r)
	case RegionTable:
		return regionTable(in, r)
	case RegionTimeline:
		return regionTimeline(r)
	case RegionProcess:
		return regionProcess(in, idx, r)
	case RegionImage:
		return regionImage(r)
	case RegionText:
		return regionTextUnder(r, RegionHeading(r) != "")
	case RegionCycle:
		return regionCycle(r)
	case RegionOptionMatrix:
		return regionOptionMatrix(r)
	case RegionRiskHeatmap:
		return regionRiskHeatmap(r)
	case RegionBridge:
		return regionBridge(r)
	}
	return regionBuild{}, fmt.Errorf("unknown region kind %q", kind)
}

// RegionHeading returns a region's heading line: its heading, with a chart's
// unit appended ("Quarterly revenue (€m)"), or the unit alone.
func RegionHeading(r map[string]any) string {
	heading := strField(r, "heading")
	if strField(r, "kind") == RegionChart {
		if unit := strField(r, "unit"); unit != "" {
			if heading == "" {
				return "Values in " + unit
			}
			return heading + " (" + unit + ")"
		}
	}
	return heading
}

// RegionHeadingField names the semantic field a region's heading row came from.
func RegionHeadingField(r map[string]any) string {
	if strField(r, "heading") == "" {
		return ".unit"
	}
	return ".heading"
}

// regionParagraph is one paragraph of a compiled text cell. No size is set:
// the deck's type scale sizes compiled text, and a constrained deck refuses
// hand-set sizes.
type regionParagraph struct {
	Content string `json:"content"`
	Bold    bool   `json:"bold,omitempty"`
	Italic  bool   `json:"italic,omitempty"`
	Bullet  bool   `json:"bullet,omitempty"`
}

// textCell builds an unfilled, left-aligned text box cell.
func textCell(paras []regionParagraph, vAlign string) *deckinput.GridCellInput {
	return textCellInset(paras, vAlign, nil)
}

// labelCell is a one-line heading / caption cell with no vertical inset, so
// its fixed row is spent on the text rather than on padding.
func labelCell(p regionParagraph, vAlign string) *deckinput.GridCellInput {
	zero := 0.0
	return textCellInset([]regionParagraph{p}, vAlign, &zero)
}

func textCellInset(paras []regionParagraph, vAlign string, vInset *float64) *deckinput.GridCellInput {
	text, _ := json.Marshal(struct {
		Paragraphs    []regionParagraph `json:"paragraphs"`
		Align         string            `json:"align"`
		VerticalAlign string            `json:"vertical_align"`
		InsetTop      *float64          `json:"inset_top,omitempty"`
		InsetBottom   *float64          `json:"inset_bottom,omitempty"`
	}{paras, "l", vAlign, vInset, vInset})
	return &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{
		Geometry: "rect",
		Fill:     json.RawMessage(`"none"`),
		Text:     text,
	}}
}

func regionChart(in Input, r map[string]any) (regionBuild, error) {
	chart := chartSpec(r)
	if chart == nil {
		return regionBuild{}, fmt.Errorf("chart region needs chart {type, data}")
	}
	chart.Alt = firstNonEmpty(strField(r, "alt"), chart.Alt, RegionHeading(r), chart.Title, visualAltText(in))
	return regionBuild{
		cell:  &deckinput.GridCellInput{Diagram: chart},
		links: []SourceLink{{RawPath: ".diagram", SemanticPath: ".chart"}},
	}, nil
}

func regionStat(r map[string]any) (regionBuild, error) {
	v := statValues(r)
	if v.Value == "" {
		return regionBuild{}, fmt.Errorf("stat region needs a value")
	}
	// The region's source joins the slide's attribution line; stat-hero would
	// print it a second time inside the region.
	v.Source = ""
	encoded, err := json.Marshal(v)
	if err != nil {
		return regionBuild{}, fmt.Errorf("marshal stat-hero values: %w", err)
	}
	// No size overrides: stat-hero sizes its figure, label and context to
	// the region's cell (go-slide-creator-hidji). A fixed 36/16/14pt set
	// would be shrunk below the 12pt floor in a short region.
	return regionBuild{
		cell: patternCell(deckinput.PatternInput{Name: "stat-hero", Values: encoded}),
		links: []SourceLink{
			{RawPath: ".pattern.values.value", SemanticPath: "." + statValueField(r)},
			{RawPath: ".pattern.values.label", SemanticPath: ".label"},
			{RawPath: ".pattern.values.unit", SemanticPath: ".unit"},
			{RawPath: ".pattern.values.context", SemanticPath: ".context"},
		},
	}, nil
}

func regionKPIs(r map[string]any) (regionBuild, error) {
	cells, field := kpiCells(r)
	if len(cells) < RegionKPIMin || len(cells) > RegionKPIMax {
		return regionBuild{}, fmt.Errorf("kpis region takes %d–%d metrics, got %d", RegionKPIMin, RegionKPIMax, len(cells))
	}
	encoded, err := json.Marshal(cells)
	if err != nil {
		return regionBuild{}, fmt.Errorf("marshal kpi values: %w", err)
	}
	b := regionBuild{cell: patternCell(deckinput.PatternInput{Name: fmt.Sprintf("kpi-%dup", len(cells)), Values: encoded})}
	for k := range cells {
		b.links = append(b.links, SourceLink{RawPath: fmt.Sprintf(".pattern.values[%d]", k), SemanticPath: fmt.Sprintf(".%s[%d]", field, k)})
	}
	return b, nil
}

func regionTable(in Input, r map[string]any) (regionBuild, error) {
	headers := tableHeaders(r)
	rows := tableRows(r, len(headers))
	if len(headers) == 0 || len(rows) == 0 {
		return regionBuild{}, fmt.Errorf("table region needs headers and at least one row")
	}
	table := &jsonschema.TableInput{Headers: headers, Rows: rows, ColumnWidths: TableColumnWidths(r), Alt: firstNonEmpty(RegionHeading(r), visualAltText(in))}
	if alignments := tableColumnAlignments(r, len(headers)); len(alignments) > 0 {
		table.ColumnAlignments = alignments
	}
	if style := tableStyle(r, headers); style != nil {
		table.Style = style
	}
	b := regionBuild{
		cell: &deckinput.GridCellInput{Table: table},
		links: []SourceLink{
			{RawPath: ".table.headers", SemanticPath: "." + tableHeadersField(r)},
			{RawPath: ".table.rows", SemanticPath: ".rows"},
		},
	}
	if len(table.ColumnWidths) > 0 {
		b.links = append(b.links, SourceLink{RawPath: ".table.column_widths", SemanticPath: ".column_widths"})
	}
	return b, nil
}

func regionTimeline(r map[string]any) (regionBuild, error) {
	stops := TimelineStops(r)
	if issue := RegionTimelineIssue(r); issue != "" {
		return regionBuild{}, fmt.Errorf("timeline region %s", issue)
	}
	if strField(r, "orientation") == "vertical" {
		return regionVerticalTimeline(stops)
	}
	if !timelineFits(stops) {
		return regionBuild{}, fmt.Errorf("timeline region %s", firstNonEmpty(TimelineOverBudget(r), "needs 3–7 milestones"))
	}
	encoded, err := json.Marshal(stops)
	if err != nil {
		return regionBuild{}, fmt.Errorf("marshal timeline-horizontal values: %w", err)
	}
	p := deckinput.PatternInput{Name: "timeline-horizontal", Values: encoded}
	if timelineHasRanges(stops) {
		p.Overrides, err = json.Marshal(timelineOverrides{Style: "gantt"})
		if err != nil {
			return regionBuild{}, fmt.Errorf("marshal timeline-horizontal overrides: %w", err)
		}
	}
	return regionBuild{
		cell:  patternCell(p),
		links: []SourceLink{{RawPath: ".pattern.values", SemanticPath: "." + timelineStopsField(r)}},
	}, nil
}

func regionImage(r map[string]any) (regionBuild, error) {
	img := imageCaseImageFrom(r)
	if img == nil {
		return regionBuild{}, fmt.Errorf("image region needs image {path|url}")
	}
	return regionBuild{
		cell: &deckinput.GridCellInput{Image: &deckinput.GridImageInput{
			Path: img.Path, URL: img.URL, Alt: firstNonEmpty(img.Alt, strField(r, "caption"), strField(r, "heading")), Fit: img.Fit, FocalPoint: img.FocalPoint,
		}},
		links: []SourceLink{{RawPath: ".image", SemanticPath: ".image"}},
	}, nil
}

// Heights (points on the standard slide) of the content row of a region
// centred in a column beside a cycle region. The band is as tall as the
// region's visual draws itself in a column of a full-height content area, so
// heading and visual read as one block; the compiler knows no font metrics, so
// these are the measured heights of the patterns' own bands
// (go-slide-creator-n3q0o).
const (
	regionKPIBandPt      = 110.0 // a kpi-Nup row: the figure, a two-line caption and the dividers
	regionStatBandPt     = 150.0 // a stat-hero figure with its label and context line
	regionTimelineBandPt = 130.0 // dates, the line and two-line stop labels
	regionTableRowPt     = 34.0  // one table line, the header included, with the cell margins a nested table loses
)

// regionBandBesideCyclePt is the height of a region's content row when the
// region stands in a column beside a cycle region, or 0 for a region whose
// visual fills the column (a chart, an image) or is placed by its own rule (a
// text region, see regionTextBesideCycle; the cycle itself).
func regionBandBesideCyclePt(r map[string]any) float64 {
	switch strField(r, "kind") {
	case RegionKPIs:
		return regionKPIBandPt
	case RegionStat:
		return regionStatBandPt
	case RegionTimeline:
		return regionTimelineBandPt
	case RegionTable:
		rows, _ := r["rows"].([]any)
		return regionTableRowPt * float64(len(rows)+1)
	}
	return 0
}

// Anchors of a region beside a cycle region: the shape grid's vertical_align
// values.
const (
	regionAnchorCenter = "center"
	regionAnchorBottom = "bottom"
	regionAnchorTop    = "top"
	// regionAnchorTopLine is a text column hung from the top line of the
	// columns it stands in, beside an exhibit that is not a cycle.
	regionAnchorTopLine = "top-line"
)

// regionAnchors is each region's anchor beside a cycle region ("" where the
// region keeps its own placement):
//
//   - columns holding a cycle: every other region is centred on the ring's
//     centre line;
//   - main_left / main_right led by a cycle: the upper region of the stack
//     sits on the stack's seam and the lower one hangs from it, so the two
//     read as one group beside the ring instead of a band at the top of the
//     column and a few lines at its foot (go-slide-creator-tgfdn).
func regionAnchors(arrangement string, regions []map[string]any) []string {
	out := make([]string, len(regions))
	switch {
	case arrangement == ArrangeColumns && hasRegionCycle(regions):
		for i, r := range regions {
			if strField(r, "kind") != RegionCycle {
				out[i] = regionAnchorCenter
			}
		}
	case cycleLeadsStack(arrangement, regions):
		out[1], out[2] = regionAnchorBottom, regionAnchorTop
	}
	// A text column beside an exhibit hangs from the same top line as the
	// exhibit and its neighbours, wherever it ends: centred on the exhibit it
	// started lower or higher than its peers' headings (go-slide-creator-6u6ht,
	// which reverses the centring of go-slide-creator-2kee4). Only a cycle,
	// which has no top edge, is a centre line to set a column on. Heading and
	// text stay one block, so the heading grows with the text it names.
	if arrangement == ArrangeColumns && len(regions) > 1 && !hasRegionCycle(regions) {
		for i, r := range regions {
			if strField(r, "kind") == RegionText && out[i] == "" && !textColumnsOnly(regions) {
				out[i] = regionAnchorTopLine
			}
		}
	}
	return out
}

// textColumnsOnly reports whether every region is a text region.
func textColumnsOnly(regions []map[string]any) bool {
	for _, r := range regions {
		if strField(r, "kind") != RegionText {
			return false
		}
	}
	return true
}

// cycleLeadsStack reports whether the arrangement is a main region beside a
// two-region stack and the main region is a cycle.
func cycleLeadsStack(arrangement string, regions []map[string]any) bool {
	return (arrangement == ArrangeMainLeft || arrangement == ArrangeMainRight) &&
		len(regions) == 3 && strField(regions[0], "kind") == RegionCycle
}

// anchorPatternCell sets vertical_align on a cell's nested pattern, so the
// engine places the pattern's content-sized block in the cell.
func anchorPatternCell(cell *deckinput.GridCellInput, anchor string) error {
	var p deckinput.PatternInput
	if err := json.Unmarshal(cell.Pattern, &p); err != nil {
		return fmt.Errorf("decode nested pattern: %w", err)
	}
	p.VerticalAlign = anchor
	raw, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode nested pattern: %w", err)
	}
	cell.Pattern = raw
	return nil
}

// hasRegionCycle reports whether any region is a cycle.
func hasRegionCycle(regions []map[string]any) bool {
	for _, r := range regions {
		if strField(r, "kind") == RegionCycle {
			return true
		}
	}
	return false
}

// regionTextBesideCycle is a text region next to a cycle region: heading and
// text are one block, centred on the ring's axis in a column and set against
// the seam in a stack (anchor, see regionAnchors). A ring is centred in its
// column and has no top edge to hang the text from, so the top-anchored
// heading row a chart's neighbour takes left the text above the ring and an
// empty band under it (go-slide-creator-7q1yc).
func regionTextBesideCycle(r map[string]any, anchor string) (regionBuild, error) {
	paras, links, err := regionTextParagraphs(r)
	if err != nil {
		return regionBuild{}, err
	}
	if heading := RegionHeading(r); heading != "" {
		paras = append([]regionParagraph{{Content: heading, Bold: true}}, paras...)
		links = append([]SourceLink{{RawPath: ".shape.text", SemanticPath: RegionHeadingField(r)}}, links...)
	}
	vAlign := "ctr"
	switch anchor {
	case regionAnchorBottom:
		vAlign = "b"
	case regionAnchorTop:
		vAlign = "t"
	case regionAnchorTopLine:
		inset := regionTextTopLineInsetPt
		return regionBuild{cell: textCellInset(paras, "t", &inset), links: links}, nil
	}
	return regionBuild{cell: textCell(paras, vAlign), links: links}, nil
}

func regionText(r map[string]any) (regionBuild, error) { return regionTextUnder(r, false) }

// regionTextHeadedInsetPt is the vertical inset of a text region's box under
// its own heading row: the heading row and the row gap already separate the
// two, and the default inset (a fifth of an inch) opened a band of air the
// heading hung over, far from the text it names (go-slide-creator-6u6ht).
const regionTextHeadedInsetPt = 2.0

// regionTextTopLineInsetPt is the inset of a text column hung from the top
// line beside an exhibit: its first line starts level with the heading line of
// the chart or table beside it, whose heading row sits 4pt under its top.
const regionTextTopLineInsetPt = 5.0

// regionTextUnder is a text region's cell; under a heading its box keeps only
// a thin vertical inset, so the heading sits tight to its body.
func regionTextUnder(r map[string]any, headed bool) (regionBuild, error) {
	paras, links, err := regionTextParagraphs(r)
	if err != nil {
		return regionBuild{}, err
	}
	if !headed {
		return regionBuild{cell: textCell(paras, "t"), links: links}, nil
	}
	inset := regionTextHeadedInsetPt
	return regionBuild{cell: textCellInset(paras, "t", &inset), links: links}, nil
}

// regionTextParagraphs is a text region's body and bullets as paragraphs, with
// the links from the text cell back to their fields. Inline markdown emphasis
// (**bold**, *italic*) becomes the inline tags the cell renders as runs, as it
// does in table cells and the markdown-aware patterns (go-slide-creator-q2s6d).
func regionTextParagraphs(r map[string]any) ([]regionParagraph, []SourceLink, error) {
	var paras []regionParagraph
	var links []SourceLink
	if body := strField(r, "body"); body != "" {
		for _, p := range strings.Split(body, "\n") {
			if p = strings.TrimSpace(p); p != "" {
				paras = append(paras, regionParagraph{Content: pptx.ConvertMarkdownEmphasis(p)})
			}
		}
		links = append(links, SourceLink{RawPath: ".shape.text", SemanticPath: ".body"})
	}
	bullets, _ := stringList(r, "bullets")
	for _, b := range bullets {
		paras = append(paras, regionParagraph{Content: pptx.ConvertMarkdownEmphasis(b), Bullet: true})
	}
	if len(bullets) > 0 && len(links) == 0 {
		links = append(links, SourceLink{RawPath: ".shape.text", SemanticPath: ".bullets"})
	}
	if len(paras) == 0 {
		return nil, nil, fmt.Errorf("text region needs a body or bullets")
	}
	return paras, links, nil
}

// patternCell hosts a named pattern in a grid cell; the engine expands it
// inside the cell's own rectangle.
func patternCell(p deckinput.PatternInput) *deckinput.GridCellInput {
	raw, _ := json.Marshal(p)
	return &deckinput.GridCellInput{Pattern: raw}
}

// RegionPatterns returns the named patterns a regions payload compiles to, in
// region order ("" for a region without one). The explain planner and the
// raw preflight read it.
func RegionPatterns(body map[string]any) []string {
	regions := RegionList(body)
	out := make([]string, len(regions))
	for i, r := range regions {
		switch strField(r, "kind") {
		case RegionStat:
			out[i] = "stat-hero"
		case RegionTimeline:
			out[i] = "timeline-horizontal"
			if strField(r, "orientation") == "vertical" {
				out[i] = "timeline-vertical"
			}
		case RegionKPIs:
			if cells, _ := kpiCells(r); len(cells) > 0 {
				out[i] = fmt.Sprintf("kpi-%dup", len(cells))
			}
		case RegionCycle:
			out[i] = CyclePattern(r)
		default:
			out[i] = regionPatternName(strField(r, "kind"))
		}
	}
	return out
}

// RegionKPIBudgetReason explains why a kpis region's metrics break the
// kpi-Nup budgets, or "" when they fit.
func RegionKPIBudgetReason(r map[string]any) string {
	cells, _ := kpiCells(r)
	if len(cells) < RegionKPIMin || len(cells) > RegionKPIMax {
		return ""
	}
	values, err := json.Marshal(cells)
	if err != nil {
		return "the metrics cannot be encoded as pattern values"
	}
	name := fmt.Sprintf("kpi-%dup", len(cells))
	if err := deckinput.ValidatePattern(&deckinput.PatternInput{Name: name, Values: values}, patterns.Default()); err != nil {
		return kpiBudgetReason(name, err)
	}
	return ""
}

// RegionKPICount returns the usable metric count of a kpis region.
func RegionKPICount(r map[string]any) int {
	cells, _ := kpiCells(r)
	return len(cells)
}

// RegionChartSpec returns a chart region's renderable chart, or nil.
func RegionChartSpec(r map[string]any) *types.DiagramSpec { return chartSpec(r) }

// RegionHasImage reports whether an image region names a picture.
func RegionHasImage(r map[string]any) bool { return imageCaseImageFrom(r) != nil }

// RegionTextCounts returns a text region's body length and bullet count.
func RegionTextCounts(r map[string]any) (bodyRunes, bullets int) {
	list, _ := stringList(r, "bullets")
	return runeLen(strField(r, "body")), len(list)
}

// RegionTimelineIssue validates orientation before compilation; regions never degrade.
func RegionTimelineIssue(r map[string]any) string {
	orientation := strField(r, "orientation")
	if orientation != "" && orientation != "horizontal" && orientation != "vertical" {
		return "orientation must be horizontal or vertical"
	}
	if issue := TimelineOverBudget(r); issue != "" {
		return issue
	}
	if n := len(TimelineStops(r)); n > timelineWideStops {
		return fmt.Sprintf("has %d milestones; a region holds at most %d", n, timelineWideStops)
	}
	if orientation == "vertical" {
		for _, stop := range TimelineStops(r) {
			if stop.Date == "" {
				return "vertical timeline requires a date for every milestone"
			}
			if stop.EndDate != "" {
				return "vertical timeline does not encode date ranges; use horizontal gantt"
			}
		}
	}
	return ""
}
func regionVerticalTimeline(stops []timelineStop) (regionBuild, error) {
	entries := make([]map[string]any, 0, len(stops))
	for _, stop := range stops {
		entries = append(entries, map[string]any{"date": stop.Date, "title": stop.Label, "detail": stop.Body})
	}
	encoded, err := json.Marshal(map[string]any{"stops": entries})
	if err != nil {
		return regionBuild{}, err
	}
	return regionBuild{cell: patternCell(deckinput.PatternInput{Name: "timeline-vertical", Values: encoded}), links: []SourceLink{{RawPath: ".pattern.values", SemanticPath: ".milestones"}}}, nil
}
