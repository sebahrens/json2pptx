package shapegrid

import (
	"encoding/json"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

type siblingParagraph struct {
	bounds         pptx.RectEmu
	index, sibling int
	role           string
	size           float64
	fitted         float64
}

// Body copy and captions can share a reading size even in compact mode.
// Headings, figures and bold labels are separate roles and never participate.
//
// With shared set (the regions of one slide, go-slide-creator-6u6ht) the peers
// share one size per role whatever it is: a region whose text is already
// small is not a reason to leave its neighbours at another size, and the
// one-line headings of the regions are a role of their own, so they read at
// one size too.
func siblingBodyTargets(siblings []*ResolveResult, shared bool) map[pptx.RectEmu]map[int]float64 {
	var paras []siblingParagraph
	least := map[string]float64{}
	owners := map[string]map[int]bool{}
	invalid := map[string]bool{}
	for si, sib := range siblings {
		if sib == nil {
			continue
		}
		for _, c := range sib.Cells {
			for _, p := range siblingCellParagraphs(c, si, shared) {
				floor := 12.0
				if p.role == "caption" {
					floor = 10
				}
				if p.fitted < floor && !shared {
					invalid[p.role] = true
					continue
				}
				if owners[p.role] == nil {
					owners[p.role] = map[int]bool{}
				}
				owners[p.role][si] = true
				if value, ok := least[p.role]; !ok || p.fitted < value {
					least[p.role] = p.fitted
				}
				paras = append(paras, p)
			}
		}
	}
	out := map[pptx.RectEmu]map[int]float64{}
	for _, p := range paras {
		target := least[p.role]
		if invalid[p.role] || len(owners[p.role]) < 2 || target >= p.size {
			continue
		}
		if out[p.bounds] == nil {
			out[p.bounds] = map[int]float64{}
		}
		out[p.bounds][p.index] = target
	}
	return out
}
func (s *PeerScope) shareBodySizes(cells []ResolvedCell) {
	if s == nil || len(s.bodySizes) == 0 {
		return
	}
	for i := range cells {
		c := &cells[i]
		targets := s.bodySizes[c.Bounds]
		if len(targets) == 0 || c.ShapeSpec == nil {
			continue
		}
		raw := c.ShapeSpec.Text
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			var text string
			if json.Unmarshal(raw, &text) != nil {
				continue
			}
			value, _ := json.Marshal(text)
			obj = map[string]json.RawMessage{"content": value}
		}
		shrink := 1.0
		// below returns the size to write for a target: the renderer draws no
		// text under MinTextSizePt, so a smaller target is written as the floor
		// and the cell is held at the matching stored shrink (holdPeerShrink).
		below := func(size float64) float64 {
			if size < MinTextSizePt {
				shrink = math.Min(shrink, size/MinTextSizePt)
				return MinTextSizePt
			}
			return size
		}
		var paras []map[string]json.RawMessage
		if json.Unmarshal(obj["paragraphs"], &paras) == nil && len(paras) > 0 {
			for index, size := range targets {
				if index < len(paras) {
					paras[index]["size"], _ = json.Marshal(below(size))
				}
			}
			obj["paragraphs"], _ = json.Marshal(paras)
		} else if size, ok := targets[0]; ok {
			obj["size"], _ = json.Marshal(below(size))
		}
		text, err := json.Marshal(obj)
		if err != nil {
			continue
		}
		spec := *c.ShapeSpec
		spec.Text = text
		c.ShapeSpec = &spec
		if shrink < 1 {
			c.peerShrink = shrink
		}
	}
}

// holdPeerShrink stores on each cell the shrink its peers share below the
// size floor: the smallest scale any sibling region needed, so regions that
// cannot be written at a smaller size still read at one size
// (go-slide-creator-6u6ht). A cell already held lower keeps its scale.
func holdPeerShrink(cells []ResolvedCell) {
	for i := range cells {
		c := &cells[i]
		if c.peerShrink > 0 && c.peerShrink < 1 && (c.AutofitScale == 0 || c.AutofitScale > c.peerShrink) {
			c.AutofitScale = c.peerShrink
		}
	}
}

func siblingCellParagraphs(c ResolvedCell, sibling int, shared bool) []siblingParagraph {
	if c.Layer || c.Kind != CellKindShape || c.ShapeSpec == nil {
		return nil
	}
	tb, err := ResolveTextInput(c.ShapeSpec.Text)
	if err != nil || tb == nil {
		return nil
	}
	measured := scaleParagraphs(tb, c.ShapeSpec.ThemeFonts)
	if len(measured) != len(tb.Paragraphs) {
		return nil
	}
	if shared && slices.ContainsFunc(measured, func(p scaleParagraph) bool { return p.fontPt >= 24 }) {
		return nil // a figure and its label scale together; they are not body copy
	}
	if shared {
		// Measured as the writer measures it: in the face the text renders in,
		// inside the insets the cell adds.
		tb.ThemeFonts = c.ShapeSpec.ThemeFonts
		for j := range tb.Insets {
			tb.Insets[j] += c.TextInsets[j]
		}
	}
	fit := pptx.AutofitScaleFor(tb, c.Bounds)
	var out []siblingParagraph
	for pi, p := range measured {
		role := p.role
		wholeBold := p.bold && (!shared || paragraphAllBold(tb.Paragraphs[pi]))
		if shared && wholeBold && len(measured) == 1 && oneLineBox(c.Bounds, p.fontPt) {
			role = "region-heading"
		} else if wholeBold {
			continue
		}
		if role == "kpi-value" || p.fontPt >= 24 || strings.TrimSpace(p.text) == "" {
			continue
		}
		out = append(out, siblingParagraph{bounds: c.Bounds, index: pi, sibling: sibling, role: role, size: p.fontPt, fitted: math.Floor(p.fontPt*fit*100) / 100})
	}
	return out
}

// oneLineBox reports whether a box is about one line of text at pt tall: a
// heading row, not a card.
func oneLineBox(b pptx.RectEmu, pt float64) bool {
	return float64(b.CY) <= 2.2*pt*types.EMUPerPoint
}

// paragraphAllBold reports whether every run of p is bold: a paragraph that
// only emphasises a phrase is still body copy.
func paragraphAllBold(p pptx.Paragraph) bool {
	for _, run := range p.Runs {
		if strings.TrimSpace(run.Text) != "" && !run.Bold {
			return false
		}
	}
	return true
}
