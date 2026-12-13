package layout

import (
	"github.com/sebahrens/json2pptx/internal/types"
)

// PredictRoleLayout names the layout the scorer gives a divider ("section") or
// the last page ("closing") when the template has no layout it resolves for the
// role, so template validation can say which layout a slide will really get
// (go-slide-creator-lt3vw). The probe slide carries a title and, for the
// closing, a subtitle line; false when no layout can host it.
func PredictRoleLayout(role string, layouts []types.LayoutMetadata) (string, bool) {
	slide := types.SlideDefinition{Title: "Title", Type: types.SlideTypeSection}
	ctx := SelectionContext{Position: 2, TotalSlides: 5}
	if role == "closing" {
		slide.Type = types.SlideTypeTitle
		slide.Content.Body = "Subtitle"
		ctx.Position = 4
	}
	res, err := SelectLayout(SelectionRequest{Slide: slide, Layouts: layouts, Context: ctx})
	if err != nil || res == nil || res.LayoutID == "" {
		return "", false
	}
	return res.LayoutID, true
}
