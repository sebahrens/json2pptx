package patterns

// Measured-fit finding codes. These are emitted from real font-metric
// measurement against the resolved (inherited) placeholder geometry and text
// style, not from character-count heuristics. They live in their own file so
// the code, sentinel, and metadata stay together.
const (
	// ErrCodeTitleOverflow fires when a title does not fit its resolved title
	// placeholder even at the minimum autofit font scale and line-spacing
	// reduction (go-slide-creator-6cjs).
	ErrCodeTitleOverflow = "TITLE_OVERFLOW"
	// ErrCodeTitleTruncated refuses a divider title that cannot fit at 28pt.
	ErrCodeTitleTruncated = "TITLE_TRUNCATED"

	// ErrCodeTextBelowReadableMin fires when text renders (after autofit or
	// predicted renderer shrink) below the deck viewing_mode's readability
	// floor for its text role (go-slide-creator-vbic).
	ErrCodeTextBelowReadableMin = "TEXT_BELOW_READABLE_MIN"
	// ErrCodeTextSizeOffTarget reports template body-size normalization or a
	// fitted result outside the range selected for the content density.
	ErrCodeTextSizeOffTarget = "TEXT_SIZE_OFF_TARGET"
)

func init() {
	findingMetaRegistry[ErrCodeTextSizeOffTarget] = FindingMeta{
		Code:             ErrCodeTextSizeOffTarget,
		Summary:          "Body text inherited from a template was normalised to a density target, or autofit shrank it outside that target range.",
		Severity:         "review",
		WhenEmitted:      "Generation and fit-report preflight: after template body size is resolved and content-aware autofit is measured or predicted.",
		RemediationSteps: []string{"For a review finding, shorten or split the body content so it fits within the reported size range.", "An info finding documents an automatic template-size correction; no action is needed."},
		ExampleBefore:    `{"code":"TEXT_SIZE_OFF_TARGET","action":"review","fix":{"kind":"reduce_text","params":{"strategy":"split","actual_pt":13,"min_pt":16}}}`,
		ExampleAfter:     "Split the dense slide until the body text fits at 16pt or larger.",
		RelatedCodes:     []string{ErrCodeTextBelowReadableMin, ErrCodeTextTrimmed},
	}

	findingMetaRegistry[ErrCodeTextBelowReadableMin] = FindingMeta{
		Code:        ErrCodeTextBelowReadableMin,
		Summary:     "Text renders below the readability floor for its role in the deck's viewing_mode (present: 12pt body, 10pt captions, 20pt titles).",
		Severity:    "review",
		WhenEmitted: "Generation or fit-report preflight: a placeholder or native shape_grid cell shrinks below the viewing-mode floor, or an embedded SVG diagram has text below that floor at its physical PPTX cell size.",
		RemediationSteps: []string{
			"Shorten the text (fix.params.strategy=shorten) or split the content across slides/cells (strategy=split).",
			"For a diagram, remove low-priority labels or nodes, enlarge its grid cell, or choose a roomier layout; inspect fix.params.actual_pt and min_pt.",
			"Use a pattern with larger cells, or fewer items per slide.",
			"Set viewing_mode: \"read\" only if the deck is read on screen or printed, not projected.",
		},
		ExampleBefore: `{"code":"TEXT_BELOW_READABLE_MIN","path":"/slides/2/shape_grid/rows/0/cells/1/shape/text","fix":{"kind":"reduce_text","params":{"strategy":"shorten","role":"caption","actual_pt":6.5,"min_pt":10,"viewing_mode":"present"}}}`,
		ExampleAfter:  `Shorten the cell text until the predicted size is at or above min_pt.`,
		RelatedCodes:  []string{ErrCodeFitOverflow, ErrCodeTextTrimmed, ErrCodeReadabilityTrimmed},
	}

	findingMetaRegistry[ErrCodeTitleOverflow] = FindingMeta{
		Code:        ErrCodeTitleOverflow,
		Summary:     "A content-slide title is longer than its placeholder holds at the template size. Info when it was autofixed (wrapped to two lines, the box grown down where the content zone has room, the type shrunk to one size shared by the deck's titles); a non-blocking warning when it still overflows at the 20pt floor.",
		Severity:    "shrink_or_split",
		WhenEmitted: "Generation and validate --fit-report measure the title with the template's inherited title style (master font size, all-caps) in the resolved placeholder. A title that wraps and fits is reported as an info with no fix. One that overflows even at the 20pt floor is a warning; it never blocks the deck.",
		RemediationSteps: []string{
			"Only for the warning: shorten the title (repair_slide kind=shorten_title); fix.params.max_chars estimates a length that fits at the floor.",
			"Move supporting detail into the body or a takeaway line.",
		},
		ExampleBefore: `{"code":"TITLE_OVERFLOW","path":"/slides/1/content/title","fix":{"kind":"shorten_title","params":{"current_chars":104,"max_chars":70,"font_pt":45,"min_font_pt":27}}}`,
		ExampleAfter:  `Set the title text_value to at most fix.params.max_chars characters.`,
		RelatedCodes:  []string{ErrCodeTitleWraps, ErrCodeHeadlineTooLong},
	}
	findingMetaRegistry[ErrCodeTitleTruncated] = FindingMeta{
		Code:             ErrCodeTitleTruncated,
		Summary:          "A section-divider title cannot fit at the 28pt readability floor without losing text.",
		Severity:         "shrink_or_split",
		WhenEmitted:      "A warning that never blocks. Generation and title-fit preflight measure a section title against its divider box at a 28pt floor and normal line spacing.",
		RemediationSteps: []string{"Shorten the title to about fix.params.max_chars characters, or use a divider with a larger title box."},
		ExampleBefore:    `{"code":"TITLE_TRUNCATED","action":"shrink_or_split","fix":{"kind":"shorten_title","params":{"max_chars":36,"min_font_pt":28}}}`,
		ExampleAfter:     "Use a shorter section title that fits at 28pt or larger.",
		RelatedCodes:     []string{ErrCodeTitleOverflow, ErrCodeTitleWraps},
	}
}
