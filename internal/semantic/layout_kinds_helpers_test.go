package semantic

import "github.com/sebahrens/json2pptx/internal/semantic/slides"

// slidesCatalog is a one-layout team catalog with the given slots.
func slidesCatalog(slots map[string]int) slides.KindLayouts {
	return slides.KindLayouts{"team": {{LayoutID: "custom-team", Slots: slots}}}
}
