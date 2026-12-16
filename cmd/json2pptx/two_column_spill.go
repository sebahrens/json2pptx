package main

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Two columns before a spill (go-slide-creator-eclv2). A dense executive_summary
// or plain_list that generation refuses for text below the readable floor was
// answered by a second slide (or, with three to five points, which no split can
// divide, by the refusal itself). On a projected deck the slide is first redrawn
// as two columns on one slide, its points dealt over the layout's body and
// body_2. Generation then measures it: if either column still falls below the
// floor the original slide is restored and the answer is the one it always was.

// twoColumnKinds are the DeckSpec kinds that try two columns before spilling.
var twoColumnKinds = map[string]bool{"executive_summary": true, "plain_list": true}

// twoColumnMeasuredCode reports whether code is the refusals of text that does not fit at the
// readable floor: the ones a second slide answers.
func twoColumnMeasuredCode(code string) bool {
	switch code {
	case patterns.ErrCodeTextBelowReadableMin, patterns.ErrCodeTextTrimmed, patterns.ErrCodeReadabilityTrimmed, patterns.ErrCodeBodyTooLong:
		return true
	}
	return false
}

// twoColumnBeforeSpill is called for a refused slide before it is split. It
// reports true when the deck changed and generation should run again: the slide
// was redrawn in two columns, or the two-column drawing it tried is restored
// because it did not hold (the caller's own answer then follows on the retry).
func twoColumnBeforeSpill(input *PresentationInput, inputIdx int, loss *patterns.ValidationError, layouts []types.LayoutMetadata) bool {
	if input == nil || loss == nil || inputIdx < 0 || inputIdx >= len(input.Slides) || !twoColumnMeasuredCode(loss.Code) {
		return false
	}
	slide := &input.Slides[inputIdx]
	if slide.TwoColumnFrom != nil {
		// The columns did not hold either: back to the slide as authored, which
		// is then split (or refused) as it always was.
		original := *slide.TwoColumnFrom
		original.TwoColumnTried = true
		*slide = original
		return true
	}
	if slide.TwoColumnTried || input.ViewingMode == "read" || !twoColumnKinds[slide.SemanticKind] {
		return false
	}
	two, ok := twoColumnSlide(slide)
	if !ok {
		slide.TwoColumnTried = true
		return false
	}
	// The deck's layout ids were resolved to concrete layouts before generation.
	resolveSlideCanonicalLayout(&two, layouts)
	original := *slide
	two.TwoColumnFrom = &original
	*slide = two
	return true
}

// twoColumnSlide is the exec-summary pattern slide redrawn as two columns: the
// first half of the points under their leads in body, the rest in body_2, the
// bottom line as the takeaway. It reports false for any other slide.
func twoColumnSlide(slide *SlideInput) (SlideInput, bool) {
	if slide.Pattern == nil || slide.Pattern.Name != "exec-summary" || len(slide.Pattern.Values) == 0 {
		return SlideInput{}, false
	}
	var values struct {
		Points []struct {
			Lead    string `json:"lead"`
			Support string `json:"support"`
		} `json:"points"`
		BottomLine string `json:"bottom_line"`
	}
	if json.Unmarshal(slide.Pattern.Values, &values) != nil || len(values.Points) < 2 {
		return SlideInput{}, false
	}
	next := *slide
	next.Pattern = nil
	next.SlideType = "two-column"
	next.LayoutID = "two-column"
	next.Content = nil
	for _, item := range slide.Content {
		if isTitleContent(item) {
			next.Content = append(next.Content, item)
		}
	}
	left := (len(values.Points) + 1) / 2
	for col, group := range [][]int{rangeOf(0, left), rangeOf(left, len(values.Points))} {
		groups := make([]deckinput.BulletGroupInput, 0, len(group))
		for _, i := range group {
			p := values.Points[i]
			groups = append(groups, deckinput.BulletGroupInput{
				Header:  pptx.ConvertMarkdownEmphasis(p.Lead),
				Body:    pptx.ConvertMarkdownEmphasis(p.Support),
				Bullets: []string{},
			})
		}
		id := "body"
		if col == 1 {
			id = "body_2"
		}
		next.Content = append(next.Content, ContentInput{
			PlaceholderID: id, Type: "bullet_groups",
			BulletGroupsValue: &deckinput.BulletGroupsInput{Groups: groups, Stacked: true},
		})
	}
	if values.BottomLine != "" && next.Takeaway == "" {
		next.Takeaway = values.BottomLine
	}
	return next, true
}

func rangeOf(lo, hi int) []int {
	out := make([]int, 0, hi-lo)
	for i := lo; i < hi; i++ {
		out = append(out, i)
	}
	return out
}

// twoColumnNotes names the slides drawn as two columns instead of continuing
// on a second slide, for the render's warnings.
func twoColumnNotes(input *PresentationInput) []string {
	var out []string
	index, _ := authoredSlideIndexes(input)
	for i := range input.Slides {
		if input.Slides[i].TwoColumnFrom != nil {
			out = append(out, fmt.Sprintf("slide %d: a dense summary that did not fit one column at the readable floor is drawn as two columns on one slide (both columns at or above the floor); no second slide was needed", index[i]+1))
		}
	}
	return out
}
