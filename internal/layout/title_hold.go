package layout

import "github.com/sebahrens/json2pptx/internal/types"

// TitleHolds reports whether title sits cleanly in the title of layout l: no
// overflow, no rescue by the wrap regime and no third line, the same checks
// validation reports a long title by and the title budget shown to authors is
// measured with. The layout package cannot measure text itself (the measuring
// code imports it), so the binary that does sets it; nil means no layout is
// judged by its title.
var TitleHolds func(l *types.LayoutMetadata, title string) bool

// unholdableTitlePenalty outweighs the variety and consistency terms (at most
// 0.15 together) so a layout whose title frame holds the slide's title wins
// over one that would draw it on a third line, yet stays a penalty: a title no
// layout holds still lands on the best one.
const unholdableTitlePenalty = 0.2

// penalizeUnholdableTitle penalises a layout whose title frame cannot hold the
// slide's title cleanly. Cover, section and blank slides carry their own title
// rules and are exempt.
func penalizeUnholdableTitle(layout types.LayoutMetadata, slide types.SlideDefinition) float64 {
	if TitleHolds == nil || slide.Title == "" {
		return 0
	}
	switch slide.Type {
	case types.SlideTypeTitle, types.SlideTypeSection, types.SlideTypeBlank:
		return 0
	}
	if TitleHolds(&layout, slide.Title) {
		return 0
	}
	return unholdableTitlePenalty
}
