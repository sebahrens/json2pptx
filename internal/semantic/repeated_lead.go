package semantic

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// validateRepeatedLead flags a slide whose lead restates the lead of the slide
// right before it: an executive summary whose bottom line is the next slide's
// takeaway or title says the same sentence twice in a row
// (go-slide-creator-uczkh). The lead is the takeaway, or for an executive
// summary the bottom line; the repeat is read against the next slide's takeaway
// and title. Structural slides carry no lead and break the pairing.
func validateRepeatedLead(sources []sourcedSlide, s *semDiags) {
	lead := func(slide SlideSpec) string {
		switch slide.Kind {
		case KindTitle, KindSection, KindAgenda, KindClosing, KindRawJSON2pptx:
			return ""
		}
		if v := slide.String("takeaway"); v != "" {
			return v
		}
		return slide.String("bottom_line")
	}
	for i := 1; i < len(sources); i++ {
		prev := lead(sources[i-1].Slide)
		if prev == "" {
			continue
		}
		cur := sources[i].Slide
		switch cur.Kind {
		case KindTitle, KindSection, KindAgenda, KindClosing, KindRawJSON2pptx:
			continue
		}
		for _, field := range []string{"takeaway", "title"} {
			if slides.DuplicateConclusion(prev, cur.String(field)) {
				s.advisory(sources[i].SourcePath+"."+field, diagnostics.CodeSemanticDuplicateCallout,
					fmt.Sprintf("this %s repeats the previous slide's lead (%s): say it once, and let this slide add what follows from it", field, sources[i-1].SourcePath))
				break
			}
		}
	}
}
