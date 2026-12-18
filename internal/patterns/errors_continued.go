package patterns

// ErrCodeSlideContinued reports a slide the renderer split onto a "(cont.)"
// page because its content did not fit one frame at the readable floor
// (go-slide-creator-hcwrh). validate_deck_spec and render_deck_spec say the
// same thing: the split is a measured fact of the compiled deck, not a
// property of the render alone.
const ErrCodeSlideContinued = "SLIDE_CONTINUED"

func init() {
	patternChoiceCodes[ErrCodeSlideContinued] = true

	findingMetaRegistry[ErrCodeSlideContinued] = FindingMeta{
		Code:        ErrCodeSlideContinued,
		Summary:     "A slide did not fit its frame at a readable size, so the rest continues on the next page (title + \"(cont.)\").",
		Severity:    "review",
		WhenEmitted: "Generation measured the slide's content against its frame, lowered it step by step to the readable floor, and still did not fit it, so it split the content over two pages. No text is dropped or shrunk below the floor, but the author wrote one slide and the deck has two. A table that continues with its header row repeated is the designed behaviour for a long table and is not reported. fix.params carries pages (how many pages the slide became) and remedy (what to change). A warning that never blocks; it costs 25 points on the slide and counts toward the gate's problem-slide share, so a deck with an unintended split does not read as clean.",
		RemediationSteps: []string{
			"Give the exhibit its own space: for a bridge drawn beside text in a regions slide, use the bridge kind with takeaway_placement \"beside\", or a chart region, so the exhibit keeps the wide side.",
			"Cut the words or items the frame cannot hold, or move the detail to its own slide.",
			"If the deck is read on screen or printed rather than projected, meta.viewing_mode \"read\" lowers the floors (body 12pt to 10pt) and may keep the slide whole.",
		},
		RelatedCodes: []string{ErrCodeBodyTooLong, ErrCodeTextBelowReadableMin, ErrCodeSlideUnderused},
	}
}
