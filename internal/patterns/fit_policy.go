package patterns

import (
	"encoding/json"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// Fit policies (shapegrid.FitTree opt-outs). Every other pattern is FitFull.
//
//	stat-hero             FitFull   hero figure scales; the pass caps it at 60pt
//	pull-quote            FitNone   the white space is the composition
//	spectrum              FitNone   supporting band
//	kpi-inline            FitNone   supporting band
//	before-after-compact  FitNone   supporting band
//	process-flow-compact  FitFull   alone on a slide its three or four labels
//	                                are the slide; nested it is FitNone
//	                                (FitPolicyForNested)
//
// A pattern with author bounds (bounds_override) is FitNone whatever it asks
// for (cmd/json2pptx/pattern_resolve.go).

// FitPolicy: a hero statement's white space is the composition.
func (pq *pullQuote) FitPolicy() shapegrid.FitPolicy { return shapegrid.FitNone }

// FitPolicy: a hero figure is scaled as a whole (figure cap 60pt).
func (sh *statHero) FitPolicy() shapegrid.FitPolicy { return shapegrid.FitFull }

// FitPolicy: a supporting band stays a band.
func (k *kpiInline) FitPolicy() shapegrid.FitPolicy { return shapegrid.FitNone }

// FitPolicy: a supporting band stays a band.
func (b *beforeAfterCompact) FitPolicy() shapegrid.FitPolicy { return shapegrid.FitNone }

// FitPolicy: alone on a slide the flow's labels are the slide.
func (p *processFlowCompact) FitPolicy() shapegrid.FitPolicy { return shapegrid.FitFull }

// peerPinnedPatterns are the patterns that pinned a run of peer text with
// TypeScale "compact" only to keep the peers at one size (the per-cell grow
// would have sized each on its own spare height). Under FitTree one global
// scale keeps peers equal, so the pin becomes a preferred start size.
var peerPinnedPatterns = map[string]bool{
	"exec-summary": true, "next-steps": true, "phase-roadmap": true,
	"kpi-2up": true, "kpi-3up": true, "kpi-4up": true, "kpi-5up": true, "kpi-6up": true,
	"table-highlight": true, "arch-stack": true, "strategy-house": true,
}

// ReleasePeerPins drops the peer-uniformity "compact" pin from every shape of
// grid (and its nested grids) when the grid is fitted by FitTree. A compact the
// author asked for (overrides.type_scale or meta.type_scale) stays; with
// FitTree off nothing changes.
func ReleasePeerPins(ctx ExpandContext, name string, grid *jsonschema.ShapeGridInput) {
	if !ctx.FitTree || !deferToFit || ctx.TypeScale == "compact" || !peerPinnedPatterns[name] {
		return
	}
	releasePeerPins(grid, 0)
}

func releasePeerPins(grid *jsonschema.ShapeGridInput, depth int) {
	if grid == nil || depth > 8 {
		return
	}
	for ri := range grid.Rows {
		for _, cell := range grid.Rows[ri].Cells {
			if cell == nil {
				continue
			}
			if cell.Shape != nil && cell.Shape.TypeScale == "compact" {
				cell.Shape.TypeScale = ""
			}
			releasePeerPins(cell.Grid, depth+1)
		}
	}
}

// PinAuthoredSizes marks as pinned ("pin": true on the paragraph, which the
// fit pass never scales) every paragraph of grid set at a size the author
// wrote in overrides (header_size, body_size; the KPI big_size/small_size are the compiler start sizes, not pins). A no-op
// unless the grid is fitted by FitTree, so today's output is unchanged.
func PinAuthoredSizes(ctx ExpandContext, overrides any, grid *jsonschema.ShapeGridInput) {
	if !ctx.FitTree || overrides == nil || grid == nil {
		return
	}
	raw, err := json.Marshal(overrides)
	if err != nil {
		return
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return
	}
	var authored []float64
	for _, k := range []string{"header_size", "body_size"} {
		var f float64
		if json.Unmarshal(fields[k], &f) == nil && f > 0 {
			authored = append(authored, f)
		}
	}
	if len(authored) > 0 {
		pinSizes(grid, authored, 0)
	}
}

func pinSizes(grid *jsonschema.ShapeGridInput, authored []float64, depth int) {
	if grid == nil || depth > 8 {
		return
	}
	for ri := range grid.Rows {
		for _, cell := range grid.Rows[ri].Cells {
			if cell == nil {
				continue
			}
			if cell.Shape != nil && len(cell.Shape.Text) > 0 {
				cell.Shape.Text = pinTextSizes(cell.Shape.Text, authored)
			}
			pinSizes(cell.Grid, authored, depth+1)
		}
	}
}

// pinTextSizes sets "pin": true on each paragraph of a shape's text object
// whose size is one of authored; text it cannot read is returned unchanged.
func pinTextSizes(text json.RawMessage, authored []float64) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(text, &obj) != nil {
		return text
	}
	var paras []map[string]json.RawMessage
	if json.Unmarshal(obj["paragraphs"], &paras) != nil || len(paras) == 0 {
		return text
	}
	changed := false
	for _, para := range paras {
		var size float64
		if json.Unmarshal(para["size"], &size) != nil {
			continue
		}
		for _, a := range authored {
			if size == a {
				para["pin"] = json.RawMessage("true")
				changed = true
				break
			}
		}
	}
	if !changed {
		return text
	}
	obj["paragraphs"], _ = json.Marshal(paras)
	out, err := json.Marshal(obj)
	if err != nil {
		return text
	}
	return out
}

// deferToFit says patterns leave their own growth steps (and release their
// peer pins) to the fit pass. It is false: a pattern keeps the sizes it chose,
// the pass scales only what is left over, and a slide the pass declines or
// would not improve falls back to the per-grid mechanisms, which need the
// pattern's own steps to have been taken (go-slide-creator-3871a).
var deferToFit = false
