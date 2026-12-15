package fitfindings

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

type LayoutReviewText struct {
	Path              string
	GridGap           float64
	Pattern           string
	Figure            bool
	Geometry          string
	Anchor            string
	Frame, Ink        pptx.RectEmu
	Paragraphs        []geomParagraph
	Baseline, widthPt float64
}
type layoutReviewVisual struct {
	path     string
	frame    pptx.RectEmu
	portrait bool
}
type LayoutReviewPane struct {
	Path  string
	Frame pptx.RectEmu
}

func (a *GeomAccumulator) recordLayoutText(cell shapegrid.ResolvedCell, path string, txt geomText, in [4]int64, widthPt float64) {
	if len(txt.Paragraphs) == 0 || widthPt <= 0 || txt.Rotated() || cell.Layer {
		return
	}
	if cell.AutofitScale > 0 && cell.AutofitScale < 1 {
		txt.Paragraphs = append([]geomParagraph(nil), txt.Paragraphs...)
		for i := range txt.Paragraphs {
			txt.Paragraphs[i].SizePt *= cell.AutofitScale
		}
	}
	w, h := a.M.TextBlockPt(txt, widthPt)
	frame := cell.Bounds
	y := float64(frame.Y+in[1]) / types.EMUPerPoint
	available := float64(frame.CY-in[1]-in[3]) / types.EMUPerPoint
	switch txt.VAlign {
	case "top", "t":
	case "bottom", "b":
		y += math.Max(available-h, 0)
	default:
		y += math.Max((available-h)/2, 0)
	}
	x := frame.X + in[0]
	if txt.Align == "ctr" || txt.Align == "center" || txt.Align == "" {
		x += int64(math.Max((widthPt-w)/2, 0) * types.EMUPerPoint)
	}
	if txt.Align == "right" || txt.Align == "r" {
		x += int64(math.Max(widthPt-w, 0) * types.EMUPerPoint)
	}
	a.ReviewText = append(a.ReviewText, LayoutReviewText{Path: path, GridGap: a.reviewGridGap, Pattern: a.reviewPattern, Figure: reviewFigureText(cell), Geometry: cell.ShapeSpec.Geometry, Anchor: txt.VAlign, Frame: frame, Ink: pptx.RectEmu{X: x, Y: int64(y * types.EMUPerPoint), CX: int64(w * types.EMUPerPoint), CY: int64(h * types.EMUPerPoint)}, Paragraphs: txt.Paragraphs, Baseline: y + txt.Paragraphs[0].SizePt*0.8, widthPt: widthPt})
}

func (a *GeomAccumulator) layoutReviewFindings(safe pptx.RectEmu) []patterns.FitFinding {
	out := a.BaselineReviewFindings()
	out = append(out, a.PaneFillReviewFindings()...)
	var exhibits []layoutReviewVisual
	for _, visual := range a.reviewVisuals {
		if !visual.portrait {
			exhibits = append(exhibits, visual)
		}
	}
	if len(exhibits) == 1 && safe.CX > 0 && safe.CY > 0 {
		v := exhibits[0]
		box := intersectRect(v.frame, safe)
		share := float64(box.CX) * float64(box.CY) / (float64(safe.CX) * float64(safe.CY))
		if share > 0 && share < 0.35 {
			out = append(out, LayoutReviewFinding(patterns.ErrCodeExhibitTooSmall, v.path, "review", "The only evidence visual occupies less than 35% of the content area; enlarge its pane or give it a dedicated slide.", map[string]any{"visual_area_share": round1(share*100) / 100, "min_area_share": 0.35}))
		}
	}
	for _, text := range a.ReviewText {
		// A heading cell a pattern draws (a pyramid tier label) is the
		// pattern's text to set, not a title the agent can respace: the finding
		// carries no suggested_title and nothing in the agent's input to edit.
		if LayoutReviewIsHeading(text) && text.Pattern == "" {
			if reason := headingOrphanReason(a.M, text.Paragraphs[0], text.widthPt); reason != "" {
				out = append(out, LayoutReviewFinding(patterns.ErrCodeTitleOrphan, text.Path+"/shape/text", "info", reason+"; rewrite the heading or use a non-breaking space between a number and its unit.", nil))
			}
		}
	}
	out = append(out, a.DetachedLabelFindings()...)
	out = append(out, a.GridHierarchyFindings()...)
	return out
}

func (a *GeomAccumulator) BaselineReviewFindings() []patterns.FitFinding {
	groups := map[string][]LayoutReviewText{}
	var keys []string
	for _, text := range a.ReviewText {
		cut := strings.LastIndex(text.Path, "/cells/")
		if cut < 0 || len(text.Paragraphs) == 0 || !layoutReviewSharedBaseline(text) {
			continue
		}
		p := text.Paragraphs[0]
		if isIndexMarker(p.Text) {
			continue
		}
		key := fmt.Sprintf("%s|%.1f|%t|%s|%s|%.0f", text.Path[:cut], p.SizePt, p.Bold, layoutReviewRole(text), text.Geometry, float64(text.Frame.CX)/types.EMUPerPoint)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], text)
	}
	var out []patterns.FitFinding
	for _, key := range keys {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		reference := peerTextAlignmentReference(group)
		for i := range group {
			group[i].Baseline = peerTextAlignmentPosition(group[i], reference)
		}
		low, high := group[0], group[0]
		for _, text := range group[1:] {
			if text.Baseline < low.Baseline {
				low = text
			}
			if text.Baseline > high.Baseline {
				high = text
			}
		}
		// Different row spans are different regions, not first-line peers.
		if math.Abs(float64(low.Frame.Y-high.Frame.Y))/types.EMUPerPoint > 2 || math.Abs(float64(low.Frame.CY-high.Frame.CY))/types.EMUPerPoint > 2 || high.Baseline-low.Baseline <= 2 {
			continue
		}
		f := LayoutReviewFinding(patterns.ErrCodeBaselineMisalign, high.Path+"/shape/text", "review", "Peer text alignment points differ by more than 2pt; align the peers' text anchors and insets.", map[string]any{"cells": []string{low.Path, high.Path}, "baseline_spread_pt": round1(high.Baseline - low.Baseline), "alignment_reference": reference})
		f.Fix = &patterns.FixSuggestion{Kind: "align_top_insets", Params: f.Fix.Params}
		out = append(out, f)
	}
	return out
}

func (a *GeomAccumulator) PaneFillReviewFindings() []patterns.FitFinding {
	type fill struct {
		pane  LayoutReviewPane
		ratio float64
	}
	groups := map[string][]fill{}
	var keys []string
	for _, pane := range a.ReviewPanes {
		area := float64(pane.Frame.CX) * float64(pane.Frame.CY)
		if area <= 0 {
			continue
		}
		ratio, comparable := a.prosePaneFill(pane)
		if !comparable {
			continue
		}
		cut := strings.LastIndex(pane.Path, "/cells/")
		if cut < 0 {
			continue
		}
		key := pane.Path[:cut]
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], fill{pane, ratio})
	}
	var out []patterns.FitFinding
	for _, key := range keys {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		low, high := group[0], group[0]
		for _, x := range group[1:] {
			if x.ratio < low.ratio {
				low = x
			}
			if x.ratio > high.ratio {
				high = x
			}
		}
		if high.ratio-low.ratio > 0.4 {
			out = append(out, LayoutReviewFinding(patterns.ErrCodePaneFillImbalance, low.pane.Path, "review", "Sibling prose panes differ in measured fill by more than 0.4; rebalance size_pct or distribute the text between the panes.", map[string]any{"cells": []string{low.pane.Path, high.pane.Path}, "fill_ratios": []float64{low.ratio, high.ratio}}))
		}
	}
	return out
}

func (a *GeomAccumulator) DetachedLabelFindings() []patterns.FitFinding {
	var out []patterns.FitFinding
	for _, caption := range a.ReviewText {
		if !knownFigurePattern(caption.Pattern) || len(caption.Paragraphs) != 1 || caption.Paragraphs[0].Bold || caption.Paragraphs[0].SizePt > 14 {
			continue
		}
		var parent *LayoutReviewText
		for i := range a.ReviewText {
			candidate := &a.ReviewText[i]
			if reviewGridPath(candidate.Path) != reviewGridPath(caption.Path) || len(candidate.Paragraphs) == 0 || candidate.Paragraphs[0].SizePt < 18 || (!candidate.Figure && !isKPIValueText(candidate.Paragraphs[0].Text)) {
				continue
			}
			if candidate.Ink.Y+candidate.Ink.CY <= caption.Ink.Y && math.Abs(float64(candidate.Frame.X-caption.Frame.X))/types.EMUPerPoint < 2 && candidate.Frame.CX == caption.Frame.CX {
				if parent == nil || candidate.Ink.Y > parent.Ink.Y {
					parent = candidate
				}
			}
		}
		if parent == nil {
			continue
		}
		gap := float64(caption.Ink.Y-parent.Ink.Y-parent.Ink.CY) / types.EMUPerPoint
		limit := 1.5 * caption.GridGap
		if limit <= 0 {
			continue
		}
		for _, next := range a.ReviewText {
			if reviewGridPath(next.Path) == reviewGridPath(caption.Path) && next.Ink.Y >= caption.Ink.Y+caption.Ink.CY && next.Frame.X == caption.Frame.X && next.Frame.CX == caption.Frame.CX {
				limit = math.Min(limit, float64(next.Ink.Y-caption.Ink.Y-caption.Ink.CY)/types.EMUPerPoint)
			}
		}
		if gap > limit {
			out = append(out, LayoutReviewFinding(patterns.ErrCodeDetachedLabel, caption.Path, "review", "A caption is detached from its KPI or hero figure; move it closer to its parent.", map[string]any{"parent": parent.Path, "gap_pt": gap, "max_gap_pt": limit}))
		}
	}
	return out
}

func (a *GeomAccumulator) prosePaneFill(pane LayoutReviewPane) (float64, bool) {
	area := float64(pane.Frame.CX) * float64(pane.Frame.CY)
	if area <= 0 {
		return 0, false
	}
	prefix := pane.Path + "/grid/"
	for _, visual := range a.reviewVisuals {
		if strings.HasPrefix(visual.path, prefix) {
			return 0, false
		}
	}
	textArea, anyText := 0.0, false
	for _, text := range a.ReviewText {
		if !strings.HasPrefix(text.Path, prefix) {
			continue
		}
		for _, p := range text.Paragraphs {
			if p.SizePt >= 24 && isKPIValueText(p.Text) {
				return 0, false
			}
		}
		anyText = true
		box := intersectRect(text.Ink, pane.Frame)
		textArea += float64(box.CX) * float64(box.CY)
	}
	return math.Min(textArea/area, 1), anyText
}

func knownFigurePattern(name string) bool {
	return strings.HasPrefix(name, "kpi-") || name == "hero-detail" || name == "stat-hero"
}
func reviewGridPath(path string) string {
	i := strings.LastIndex(path, "/rows/")
	if i < 0 {
		return path
	}
	return path[:i]
}

// Compare measured heading and prose only within their native grid. KPI
// figures and card subheads are not slide titles or prose peers.
func (a *GeomAccumulator) GridHierarchyFindings() []patterns.FitFinding {
	type sizes struct {
		heading, body float64
		path          string
	}
	groups := map[string]sizes{}
	for _, text := range a.ReviewText {
		if knownFigurePattern(text.Pattern) {
			continue
		}
		key := reviewGridPath(text.Path)
		g := groups[key]
		for _, p := range text.Paragraphs {
			if isKPIValueText(p.Text) || isIndexMarker(p.Text) {
				continue
			}
			if p.Bold && p.SizePt >= 18 {
				if g.heading == 0 || p.SizePt < g.heading {
					g.heading = p.SizePt
					g.path = text.Path
				}
			} else if !p.Bold && p.SizePt >= 12 && p.SizePt < 24 {
				g.body = math.Max(g.body, p.SizePt)
			}
		}
		groups[key] = g
	}
	var out []patterns.FitFinding
	for _, g := range groups {
		if g.heading > 0 && g.body > 0 && g.heading <= g.body+2 {
			out = append(out, LayoutReviewFinding(patterns.ErrCodeTypeHierarchyFlat, g.path, "review", fmt.Sprintf("The grid heading renders at %.0fpt and its prose at %.0fpt, within 2pt of each other: set the heading to at least %.0fpt or the prose to at most %.0fpt (keep prose at 12pt or more).", g.heading, g.body, g.body+3, math.Max(12, g.heading-3)), map[string]any{"title_pt": g.heading, "body_pt": g.body}))
		}
	}
	return out
}

func reviewFigureText(cell shapegrid.ResolvedCell) bool {
	if cell.ShapeSpec == nil {
		return false
	}
	var obj struct {
		Figure     bool `json:"figure"`
		Paragraphs []struct {
			Figure bool `json:"figure"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(cell.ShapeSpec.Text, &obj) != nil {
		return false
	}
	if obj.Figure {
		return true
	}
	for _, p := range obj.Paragraphs {
		if p.Figure {
			return true
		}
	}
	return false
}

func layoutReviewRole(text LayoutReviewText) string {
	if text.Figure {
		return "figure"
	}
	if text.Pattern == "text-sidebar" && len(text.Paragraphs) == 1 {
		return "message"
	}
	if text.Pattern == "state-shift-hub" && len(text.Paragraphs) == 1 {
		return "node_label"
	}
	if len(text.Paragraphs) > 0 && text.Paragraphs[0].Bold {
		if len(text.Paragraphs) > 1 {
			return "heading_and_body"
		}
		return "label"
	}
	return "prose"
}
func LayoutReviewIsHeading(text LayoutReviewText) bool {
	if len(text.Paragraphs) == 0 || !text.Paragraphs[0].Bold || text.Paragraphs[0].SizePt < 18 {
		return false
	}
	switch layoutReviewRole(text) {
	case "figure", "message", "node_label":
		return false
	default:
		return true
	}
}

// These native cells deliberately center independent blocks against a photo,
// node, or process lane. Their block centers, not text lines, are peers.
func layoutReviewSharedBaseline(text LayoutReviewText) bool {
	if text.Anchor == "top" || text.Anchor == "t" || text.Anchor == "bottom" || text.Anchor == "b" {
		return true
	}
	switch text.Pattern {
	case "contact-directory", "state-shift-hub", "swimlane":
		return false
	default:
		return true
	}
}

// LayoutReviewFindingsAtAuthoredPaths retains measured advisories while mapping
// generated pattern geometry to the nearest replaceable authored container.
func LayoutReviewFindingsAtAuthoredPaths(input *PresentationInput, findings []patterns.FitFinding) []patterns.FitFinding {
	findings = chartFindingsAtAuthoredPaths(input, findings)
	if len(findings) == 0 {
		return findings
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return findings
	}
	var document any
	if json.Unmarshal(raw, &document) != nil {
		return findings
	}
	for i := range findings {
		fix := findings[i].Fix
		if fix == nil {
			continue
		}
		for _, key := range []string{"cells", "parent"} {
			switch paths := fix.Params[key].(type) {
			case string:
				fix.Params[key] = deepestAuthoredPointer(document, paths)
			case []string:
				mapped := make([]string, len(paths))
				for j, path := range paths {
					mapped[j] = deepestAuthoredPointer(document, path)
				}
				fix.Params[key] = mapped
			}
		}
	}
	return findings
}

// Explicitly centered blocks and bottom-aligned labels share centers or final
// lines, not first lines. Compare the actual ink positions so unequal insets
// still surface. Implicit/default centering retains the first-line review.
func peerTextAlignmentReference(group []LayoutReviewText) string {
	reference := ""
	for _, text := range group {
		anchor := "first_baseline"
		switch text.Anchor {
		case "ctr", "center":
			anchor = "block_center"
		case "b", "bottom":
			anchor = "block_bottom"
		}
		if reference == "" {
			reference = anchor
		} else if reference != anchor {
			return "first_baseline"
		}
	}
	return reference
}
func peerTextAlignmentPosition(text LayoutReviewText, reference string) float64 {
	switch reference {
	case "block_center":
		return (float64(text.Ink.Y) + float64(text.Ink.CY)/2) / types.EMUPerPoint
	case "block_bottom":
		return float64(text.Ink.Y+text.Ink.CY) / types.EMUPerPoint
	default:
		return text.Baseline
	}
}
