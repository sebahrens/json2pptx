package slides

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// Pattern-backed region kinds (go-slide-creator-qt3n6, x2b7z).
//
// option_matrix, risk_heatmap and bridge compile to the same named patterns as
// their slide kinds (table-highlight, risk-heatmap, waterfall-bridge); a
// region hosts the pattern in its cell exactly as a kpis or stat region does,
// so an exhibit and its evidence share one slide. A region has no content
// fallback to degrade to, so a payload the pattern refuses is reported by
// validation (see RegionPatternIssue) instead of becoming bullets.
const (
	// RegionOptionMatrix is an options x criteria evaluation (option_matrix).
	RegionOptionMatrix = "option_matrix"
	// RegionRiskHeatmap is a likelihood x impact grid (risk_heatmap).
	RegionRiskHeatmap = "risk_heatmap"
	// RegionBridge is a waterfall bridge of totals and deltas (bridge).
	RegionBridge = "bridge"
)

// IsPatternRegion reports whether a region kind is one of the pattern-backed
// exhibits (option_matrix, risk_heatmap, bridge).
func IsPatternRegion(kind string) bool { return regionPatternName(kind) != "" }

// regionPatternName is the pattern a pattern-backed region kind compiles to,
// or "" for any other kind.
func regionPatternName(kind string) string {
	switch kind {
	case RegionOptionMatrix:
		return "table-highlight"
	case RegionRiskHeatmap:
		return "risk-heatmap"
	case RegionBridge:
		return "waterfall-bridge"
	}
	return ""
}

// RegionPatternIssue explains why a pattern-backed region's payload cannot be
// drawn by its pattern, or "" when it can (or the kind is not pattern-backed).
func RegionPatternIssue(r map[string]any) string {
	switch strField(r, "kind") {
	case RegionOptionMatrix:
		if _, ok := optionMatrixValuesFrom(r); !ok {
			return "needs 2–6 criteria and 2–6 options"
		}
		if !OptionMatrixPatternFeasible(r) {
			return "does not fit the table-highlight pattern (2–6 criteria × 2–6 options, scores on the chosen scale, short details)"
		}
	case RegionRiskHeatmap:
		return RiskHeatmapDegradeReason(r)
	case RegionBridge:
		if path, msg := BridgeProblem(r); path != "" {
			return msg
		}
		if _, ok := bridgeValuesFrom(r); !ok {
			return "needs columns [{label, type, value?}]"
		}
	}
	return ""
}

func regionOptionMatrix(r map[string]any) (regionBuild, error) {
	values, ok := optionMatrixValuesFrom(r)
	if !ok {
		return regionBuild{}, fmt.Errorf("option_matrix region needs criteria and options")
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return regionBuild{}, fmt.Errorf("marshal table-highlight values: %w", err)
	}
	return regionBuild{
		cell: patternCell(deckinput.PatternInput{Name: "table-highlight", Values: encoded}),
		links: []SourceLink{
			{RawPath: ".pattern.values.criteria", SemanticPath: ".criteria"},
			{RawPath: ".pattern.values.options", SemanticPath: ".options"},
		},
	}, nil
}

func regionRiskHeatmap(r map[string]any) (regionBuild, error) {
	values := riskHeatmapPayload(r)
	if len(values.Items) == 0 {
		return regionBuild{}, fmt.Errorf("risk_heatmap region needs items [{name, likelihood, impact}]")
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return regionBuild{}, fmt.Errorf("marshal risk-heatmap values: %w", err)
	}
	return regionBuild{
		cell:  patternCell(deckinput.PatternInput{Name: "risk-heatmap", Values: encoded}),
		links: []SourceLink{{RawPath: ".pattern.values.items", SemanticPath: ".items"}},
	}, nil
}

func regionBridge(r map[string]any) (regionBuild, error) {
	values, ok := bridgeValuesFrom(r)
	if !ok {
		return regionBuild{}, fmt.Errorf("bridge region needs columns [{label, type, value?}]")
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return regionBuild{}, fmt.Errorf("marshal waterfall-bridge values: %w", err)
	}
	return regionBuild{
		cell:  patternCell(deckinput.PatternInput{Name: "waterfall-bridge", Values: encoded}),
		links: []SourceLink{{RawPath: ".pattern.values.columns", SemanticPath: ".columns"}},
	}, nil
}

// regionPatternMinHeightPct is the least share of a vertical group a
// pattern-backed region reads in (see regionMinHeightPct): a matrix needs a
// header row and a line per option, a heat map a roughly square grid, a
// bridge what a labelled waterfall chart does. First estimates; the look is
// checked by rendering.
func regionPatternMinHeightPct(r map[string]any) float64 {
	switch strField(r, "kind") {
	case RegionOptionMatrix:
		_, options := UsableOptionMatrixCounts(r)
		return 15*float64(max(options, 2)+1) + 5
	case RegionRiskHeatmap:
		return 55
	case RegionBridge:
		return 50
	}
	return RegionMinSizePct
}

// Table region bounds by the room the arrangement gives the region
// (go-slide-creator-x2b7z): the 4 x 6 a half slide holds, 6 columns where the
// region spans the slide's width, 9 lines where it spans its height.
const (
	regionTableWideColumns = 6
	regionTableTallLines   = 9
)

// RegionTableLimits returns the most columns and lines (header included) a
// table region holds, given the arrangement and the region's index: a region
// that spans the slide's width (a row of rows, the main band of main_top /
// main_bottom) takes more columns, one that spans its height (a column of
// columns, the main column of main_left / main_right) more lines.
func RegionTableLimits(arrangement string, index int) (columns, lines int) {
	columns, lines = RegionTableMaxColumns, RegionTableMaxRows
	switch arrangement {
	case ArrangeRows:
		columns = regionTableWideColumns
	case ArrangeColumns:
		lines = regionTableTallLines
	case ArrangeMainTop, ArrangeMainBottom:
		if index == 0 {
			columns = regionTableWideColumns
		}
	case ArrangeMainLeft, ArrangeMainRight:
		if index == 0 {
			lines = regionTableTallLines
		}
	}
	return columns, lines
}
