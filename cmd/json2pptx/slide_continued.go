package main

import (
	"fmt"
	"sort"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// continuedSlideFindings reports each slide the author wrote that the renderer
// split onto "(cont.)" pages because its content did not fit one frame at the
// readable floor (go-slide-creator-hcwrh). The split is already measured by
// generation, so validate and render report the same finding: a warning that
// never blocks and names the remedy, and one the quality score and gate count,
// so a deck with an unintended split is not read as clean.
//
// A table that continues with its header repeated is the designed behaviour
// for a long table and is reported as a warning line only, not as a finding.
// input is the deck as rendered (continuation slides included); the findings
// sit at the authored slide's path.
func continuedSlideFindings(input *PresentationInput, ir *semantic.DeckIR) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	index, continuation := authoredSlideIndexes(input)
	pages := map[int]int{}
	for i := range input.Slides {
		if !continuation[i] || i == 0 || continuedTableSlide(&input.Slides[i]) {
			continue
		}
		pages[index[i]]++
	}
	authored := make([]int, 0, len(pages))
	for a := range pages {
		authored = append(authored, a)
	}
	sort.Ints(authored)
	out := make([]patterns.FitFinding, 0, len(authored))
	for _, a := range authored {
		total := pages[a] + 1
		remedy := continuationRemedy(ir, a)
		msg := fmt.Sprintf("this slide did not fit its frame at a readable size, so it is drawn as %d pages (the rest continues under the title + \"(cont.)\"); no text was dropped or shrunk below the floor, but one slide became %d. %s", total, total, remedy)
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Pattern: "slide", Code: patterns.ErrCodeSlideContinued, Path: slidepath.Slide(a), Message: msg,
				Fix: &patterns.FixSuggestion{Kind: "review_layout", Params: map[string]any{"pages": total, "remedy": remedy}},
			},
			Action: "review",
		})
	}
	return out
}

// continuedTableSlide reports a continuation page of a table: its rows carry
// on with the header repeated, which is the designed behaviour.
func continuedTableSlide(s *SlideInput) bool {
	g := s.ShapeGrid
	return g != nil && len(g.Rows) > 0 && len(g.Rows[0].Cells) > 0 && g.Rows[0].Cells[0] != nil && g.Rows[0].Cells[0].Table != nil
}

// continuationRemedy names what to change for the slide the author wrote: the
// kind's own lever where it has one, else the general ways to make it fit.
func continuationRemedy(ir *semantic.DeckIR, authored int) string {
	const general = "Cut the words or items the frame cannot hold, or move the detail to its own slide; meta.viewing_mode \"read\" lowers the floors (body 12pt to 10pt) if the deck is read on screen or printed rather than projected."
	if ir == nil || authored < 0 || authored >= len(ir.Slides) {
		return general
	}
	slide := ir.Slides[authored]
	switch slide.Kind {
	case semantic.KindRegions:
		if regionsHaveKind(slide.Body, "bridge") {
			return "A bridge drawn beside text in a regions slide does not get the room it needs: use the bridge kind with takeaway_placement \"beside\" (the exhibit keeps the wide side and the takeaway sits beside it), or draw the movement as a chart region."
		}
		return "Give the exhibit region a larger size_pct, drop a region, or shorten the text beside it; " + general
	case semantic.KindBridge:
		if p, _ := slide.Body["takeaway_placement"].(string); p == "beside" {
			return "The takeaway beside the bridge is too long for its column: shorten it, or set takeaway_placement \"band\" to put it under the exhibit."
		}
	}
	return general
}

// regionsHaveKind reports a regions slide with a region of the named kind.
func regionsHaveKind(body map[string]any, kind string) bool {
	list, _ := body["regions"].([]any)
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			if k, _ := m["kind"].(string); k == kind {
				return true
			}
		}
	}
	return false
}
