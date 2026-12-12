package patterns

// Exhibit scale (go-slide-creator-5q717, go-slide-creator-rvdsy). Slides an
// expert grades C scored 100: a panel floating mid-slide between two empty
// bands, an org chart whose text is a fraction of what its room would carry.
// Both are measured on the resolved geometry (the ink's bounding box against
// the layout's content frame), not looked up by pattern name.
//
//   - ExhibitFloating: the drawn content occupies a small share of the content
//     frame with a wide empty band both above and below it.
//   - ExhibitTextSmall: the exhibit's typical text is far smaller than the
//     frame would carry: it could grow by a third and stay inside the frame
//     and the deck's type ceiling.
const (
	ErrCodeExhibitFloating  = "EXHIBIT_FLOATING"
	ErrCodeExhibitTextSmall = "EXHIBIT_TEXT_SMALL"
)

func init() {
	patternChoiceCodes[ErrCodeExhibitFloating] = true
	patternChoiceCodes[ErrCodeExhibitTextSmall] = true

	findingMetaRegistry[ErrCodeExhibitFloating] = FindingMeta{
		Code:        ErrCodeExhibitFloating,
		Summary:     "The drawn exhibit occupies a small share of the content frame and floats between two empty bands.",
		Severity:    "review",
		WhenEmitted: "Preflight measures the bounding box of the slide's visible content (filled shapes, text blocks, images, charts) against the layout's content frame. The finding fires when the box is no more than 45% of the frame's height and leaves at least 18% of the frame's height empty above it and at least 18% below it (so the exhibit is neither hung from the top nor sitting on the bottom: it floats). Slides with body placeholder content, compose slides, hero statements (stat-hero, pull-quote) and supporting bands are skipped. fix.params carries content_share_pct (the box's area as a share of the frame), content_height_pct, empty_above_in and empty_below_in. Costs 25 points on its slide and counts toward the gate's problem-slide share.",
		RemediationSteps: []string{
			"Choose an exhibit that fills the frame at this item count (recommend_visual lists candidates) instead of one that keeps its content height.",
			"Or merge the slide with its neighbour, or set the exhibit beside the text or chart that argues from it (the regions kind / compose).",
			"Or add the item that completes the exhibit; never pad it with filler.",
		},
		RelatedCodes: []string{ErrCodeSlideUnderused, ErrCodeVerticalImbalance, ErrCodeExhibitTextSmall},
	}
	findingMetaRegistry[ErrCodeExhibitTextSmall] = FindingMeta{
		Code:        ErrCodeExhibitTextSmall,
		Summary:     "The exhibit's text is far smaller than its content frame would carry.",
		Severity:    "review",
		WhenEmitted: "Preflight takes the typical text size of the slide's drawn shapes (the median by characters, at the size the writer stores) and the room around the exhibit: how much the whole drawing could be scaled up inside the content frame. The finding fires when text scaled by that room, capped at the deck's type ceiling (the type scale and the template's body size), would be at least a third larger than it is. Slides with body placeholder content, compose slides and supporting bands are skipped. fix.params carries text_pt (the typical size), could_be_pt (what the room carries), content_share_pct and type_ceiling_pt. Costs 15 points on its slide and counts toward the gate's problem-slide share.",
		RemediationSteps: []string{
			"Use fewer or shorter items so the exhibit's boxes grow into the frame.",
			"Or choose an exhibit built for this content that spans the frame (recommend_visual).",
			"Or put the exhibit beside the text that explains it so both share the frame at readable sizes.",
		},
		RelatedCodes: []string{ErrCodeExhibitFloating, ErrCodeSlideUnderused, ErrCodeTextBelowReadableMin},
	}
}
