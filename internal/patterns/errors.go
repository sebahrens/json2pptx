package patterns

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Error codes for structured validation errors.
const (
	ErrCodeRequired            = "required"
	ErrCodeMaxLength           = "max_length"
	ErrCodeOutOfRange          = "out_of_range"
	ErrCodeCountMismatch       = "count_mismatch"
	ErrCodeUnknownKey          = "unknown_key"
	ErrCodeMinItems            = "min_items"
	ErrCodeMaxItems            = "max_items"
	ErrCodeEmptyValue          = "empty_value"
	ErrCodeHexFillNonBrand     = "hex_fill_non_brand"
	ErrCodeUnknownLayoutID     = "unknown_layout_id"
	ErrCodeCalloutUnsupported  = "callout_unsupported"
	ErrCodeUnknownEnum         = "UNKNOWN_ENUM"
	ErrCodePlaceholderNotFound = "placeholder_not_found"
	ErrCodeUnknownTableStyleID = "unknown_table_style_id"
	ErrCodeWrongPattern        = "wrong_pattern"
	ErrCodeInvalidShape        = "invalid_shape"

	// ErrCodePatternUnknownField marks a key in a pattern's values / overrides
	// that the pattern's own decoder does not read, so the content written
	// under it never reaches the slide (go-slide-creator-20jm). Emitted only
	// when the content is demonstrably absent from the decoded value, so a
	// tolerated alias ({value, label} for a KPI cell's {big, small}) never
	// trips it.
	ErrCodePatternUnknownField = "PATTERN_UNKNOWN_FIELD"

	// Fit-report error codes.
	ErrCodeFitOverflow         = "fit_overflow"
	ErrCodeDensityExceeded     = "density_exceeded"
	ErrCodeStackedTables       = "stacked_tables"
	ErrCodeDividerTooThin      = "divider_too_thin"
	ErrCodeMixedFillScheme     = "mixed_fill_scheme"
	ErrCodePlaceholderOverflow = "placeholder_overflow"
	ErrCodeSlideBoundsOverflow = "slide_bounds_overflow"
	ErrCodeFooterCollision     = "footer_collision"
	ErrCodeTitleCollision      = "title_collision"
	ErrCodeTitleWraps          = "title_wraps"
	ErrCodeSparseLayout        = "sparse_layout"
	ErrCodePatternUnderfilled  = "pattern_underfilled"
	ErrCodePatternOvercrowded  = "pattern_overcrowded"
	ErrCodeCellUnderfilled     = "cell_underfilled"
	ErrCodeTakeawayMissing     = "takeaway_missing"
	ErrCodeChromeBandNoFit     = "chrome_band_no_fit"
	// ErrCodeTakeawayBesideNoFit is the info finding for a slide whose
	// takeaway_placement "beside" gave way to the band.
	ErrCodeTakeawayBesideNoFit = "takeaway_beside_no_fit"
	ErrCodeChromeCollision     = "CHROME_COLLISION"
	ErrCodeAccentOverload      = "accent_overload"

	// Layout-guard code — emitted when a single-row sequence pattern
	// (process-flow / timeline-horizontal "dots") with sparse per-cell text is
	// the slide's only content: the row is sized to its text, so most of the
	// slide stays empty. Advisory; never blocks render.
	ErrCodeSparseSingleRowFlow = "SPARSE_SINGLE_ROW_FLOW"

	// Pattern-choice QA heuristics (J2P-VQA-009) — visual-quality smells that a
	// rendered deck review caught but static validation passed. They flag a
	// "poor pattern choice" rather than a rendering bug (see FindingClass).
	// All advisory (action "review"); none block render.
	//
	//   - FlowDiamondNoContent: a standalone process-flow carries a decision
	//     diamond but has no supporting content zone to explain the branch.
	//   - TocFlowchartVocab: an agenda / table-of-contents slide is rendered with
	//     sequential flowchart vocabulary (process-flow / swimlane / timeline)
	//     instead of a list / agenda layout.
	ErrCodeFlowDiamondNoContent = "FLOW_DIAMOND_NO_CONTENT"
	ErrCodeTocFlowchartVocab    = "TOC_FLOWCHART_VOCAB"

	// Rendering-geometry QA heuristic (J2P-VQA-009) — a rotated text band (an
	// axis label rotated ~90°/270°) that spans rows/columns renders wide-short
	// or tall-narrow and intrudes into the adjacent quadrants/cells. This is a
	// rendering-geometry smell (see FindingClass → "rendering"), the J2P-MATRIX-005
	// anti-pattern; matrix-2x2 now uses vert270 text in an unrotated band, so the
	// check guards against regressions and hand-authored rotated bands. Advisory.
	ErrCodeMatrixAxisImbalance = "MATRIX_AXIS_IMBALANCE"

	// Content lint codes — emitted when slide text exceeds readability budgets
	// or bullet lists nest more than two levels. Advisory; never block render.
	ErrCodeHeadlineTooLong = "HEADLINE_TOO_LONG"
	ErrCodeBodyTooLong     = "BODY_TOO_LONG"
	// ErrCodeNodeLabelTooLong: a label set INSIDE a circle of a circular
	// pattern (a cycle-nodes node, a radial-hub satellite; overrides.labels
	// "inside") does not fit it at the readable floor, by measurement. Unlike
	// BODY_TOO_LONG it has a mechanical way out — the labels' default place
	// beside the ring — carried as an executable fix (OutsideLabelsFix).
	ErrCodeNodeLabelTooLong  = "NODE_LABEL_TOO_LONG"
	ErrCodeBulletNestingDeep = "BULLET_NESTING_DEEP"
	ErrCodeMissingAltText    = "MISSING_ALT_TEXT"
	ErrCodeDuplicateTitle    = "DUPLICATE_TITLE"
	// ErrCodeTitleNotAction flags a content-slide title that names a topic
	// ("Market Overview") instead of stating the slide's point: fewer than four
	// words with no number and no verb (go-slide-creator-d830i). Advisory.
	ErrCodeTitleNotAction = "TITLE_NOT_ACTION"
	// ErrCodeDataWithoutSource flags a slide that shows data — a chart, a
	// table, a KPI or stat pattern — with no source, so its numbers cannot be
	// traced (go-slide-creator-cuszt). Advisory.
	ErrCodeDataWithoutSource = "DATA_WITHOUT_SOURCE"
	// ErrCodeTitleTooLong flags a content-slide title that renders on more than
	// two lines at the size generation writes (go-slide-creator-d830i).
	// Advisory; the measured TITLE_OVERFLOW / title_wraps codes own fit.
	ErrCodeTitleTooLong    = "TITLE_TOO_LONG"
	ErrCodeTitleFragmented = "TITLE_FRAGMENTED"
	// ErrCodeLowContrastHighlight reports a pattern highlight the author chose
	// that does not read as a highlight against the structure it sits in
	// (go-slide-creator-ah5s).
	ErrCodeLowContrastHighlight = "LOW_CONTRAST_HIGHLIGHT"
	// ErrCodeSwimlaneFlowAmbiguous reports a swimlane whose lanes share a
	// step column while values.flow is unset: the arrows are derived column
	// by column and are unlikely to be the process (go-slide-creator-v786r).
	ErrCodeSwimlaneFlowAmbiguous = "SWIMLANE_FLOW_AMBIGUOUS"
	// ErrCodeFilledShapeOutlined reports an authored shape_grid shape with both
	// an opaque fill and a visible outline. Pattern expanders never outline a
	// filled shape; separation comes from gutters and neutral tints
	// (go-slide-creator-pgdkp). Advisory.
	ErrCodeFilledShapeOutlined = "FILLED_SHAPE_OUTLINED"
	// ErrCodeRotatedAccentUnreadable reports an automatic rotate slot that
	// could not carry the pattern's normal-size light text safely.
	ErrCodeRotatedAccentUnreadable = "ROTATED_ACCENT_UNREADABLE"
	// ErrCodeNumberedListNotApplied reports typed "N. " prefixes the renderer
	// could not turn into auto-numbering, which print beside the layout's own
	// bullet glyph as a double marker (go-slide-creator-6or2).
	ErrCodeNumberedListNotApplied = "NUMBERED_LIST_NOT_APPLIED"

	// Content-substance codes — what a slide SAYS rather than how it fits.
	// score_deck was a fit-findings aggregator, so a deck whose every slide
	// read "Lorem ipsum" / "Click to add title" / "XX%" scored 99 and passed
	// the gate (go-slide-creator-q7ar).
	// ErrCodeWeakContent is the raw-path twin of the semantic compiler's
	// SEMANTIC_WEAK_CONTENT: exemplar copy that reached a deck
	// (go-slide-creator-q7ar, go-slide-creator-7ucp).
	ErrCodeWeakContent  = "WEAK_CONTENT"
	ErrCodeMissingTitle = "MISSING_TITLE"
	// ErrCodeSectionNumberSequenceMismatch reports an authored numeric section
	// label that contradicts the divider's automatic sequence.
	ErrCodeSectionNumberSequenceMismatch = "SECTION_NUMBER_SEQUENCE_MISMATCH"
	ErrCodeSectionNumberRenumbered       = "SECTION_NUMBER_RENUMBERED"
	ErrCodeSlideNearlyEmpty              = "SLIDE_NEARLY_EMPTY"
	// ErrCodeInputControlCharsRemoved reports invisible bidi override /
	// isolate controls or BOMs removed from an authored string at decode time
	// (go-slide-creator-7oz3c).
	ErrCodeInputControlCharsRemoved = "INPUT_CONTROL_CHARS_REMOVED"
	ErrCodeDeckMonotony             = "DECK_MONOTONY"
	ErrCodeChartOverloaded          = "CHART_OVERLOADED"

	// PATTERN_CONTENT_MISMATCH: the pattern is not the shape of its content —
	// KPIs drawn as a timeline, a four-month plan drawn as a 2x2
	// (go-slide-creator-h339i).
	ErrCodePatternContentMismatch = "PATTERN_CONTENT_MISMATCH"

	// Shared content-drop diagnostic — emitted from any path that fails to place
	// author-provided content (a dropped slide, an unplaced content block, a
	// truncated column, etc.). Turns silent content loss into one consistent,
	// machine-actionable signal. Advisory; never blocks render.
	ErrCodeContentDropped = "CONTENT_DROPPED"

	// Custom-color drop diagnostic — emitted in constrained design mode when a
	// diagram's data payload carries raw hex colors (e.g. pyramid levels[].color)
	// that the engine ignores in favor of the template scheme. Advisory (info);
	// never blocks render. Tells the author to rerun with design_mode "free" to
	// honor the custom colors.
	ErrCodeCustomColorDropped = "CUSTOM_COLOR_DROPPED"

	// ErrCodeLayoutUnresolvable is emitted when no layout in the template can
	// host a slide's declared slide_type. Pattern / shape_grid / compose slides
	// then fall back to the template's blank canvas; other slides refuse.
	ErrCodeLayoutUnresolvable = "LAYOUT_UNRESOLVABLE"
	// ErrCodeLayoutDerived reports that an asymmetric two-column variant was
	// derived from the template's native Two Content layout.
	ErrCodeLayoutDerived = "LAYOUT_DERIVED"

	// ErrCodeUnsupportedInlineMarkup is emitted when authored text carries an
	// inline tag the run builder does not render, which therefore prints
	// literally on the slide.
	ErrCodeUnsupportedInlineMarkup = "UNSUPPORTED_INLINE_MARKUP"

	// ErrCodeDesignModeViolation is emitted when a slide uses a raw hex color,
	// an absolute font size, or another free-mode-only construct while the deck
	// runs in constrained design mode (the default). It blocks generation.
	ErrCodeDesignModeViolation = "design_mode_violation"

	// Chart data diagnostic codes (emitted during chart data validation).
	ErrCodeChartValueCoerced     = "chart_value_coerced"
	ErrCodeChartShapeInferred    = "chart_shape_inferred"
	ErrCodeChartDataEmpty        = "chart_data_empty"
	ErrCodeChartPlaceholderEmpty = "CHART_PLACEHOLDER_EMPTY"
	// ErrCodeChartNativeFallback: chart_output "native" kept a chart as a
	// picture because it carries an option a native chart cannot express
	// (go-slide-creator-x6csu).
	ErrCodeChartNativeFallback = "chart_native_fallback"
	// ErrCodeTimelineDateUnparseable reports a gantt-style timeline stop whose
	// date or end_date could not be read, so no bar is drawn for it
	// (go-slide-creator-o34er).
	ErrCodeTimelineDateUnparseable = "TIMELINE_DATE_UNPARSEABLE"
	// ErrCodeTimelineSpacingEven reports a dots timeline whose dates are too
	// uneven for even columns but whose stops cannot be placed by date at a
	// readable size, so it is drawn evenly (go-slide-creator-6dgbv).
	ErrCodeTimelineSpacingEven = "TIMELINE_SPACING_EVEN"

	// Grid visual cell finding codes (emitted for diagram/icon/image grid cells).
	ErrCodeGridDiagramNarrow     = "grid_diagram_narrow"
	ErrCodeDiagramAspectMismatch = "diagram_aspect_mismatch"

	// Render-time finding codes (emitted during generation, not pre-flight).
	ErrCodePlaceholderRemapped = "placeholder_remapped"
	ErrCodeTextTrimmed         = "text_trimmed"
	ErrCodeTextOverflow        = "text_overflow"
	ErrCodeReadabilityTrimmed  = "readability_trimmed"
	ErrCodeNoAutofitOverflow   = "no_autofit_overflow"
	ErrCodeTableRowsTruncated  = "table_rows_truncated"
	ErrCodeTableFontScaled     = "table_font_scaled"
	ErrCodeDiagramClamped      = "diagram_clamped"
	ErrCodeDiagramRenderFailed = "diagram_render_failed"
	// ErrCodeDiagramRegionTooSmall refuses a native diagram placed in a
	// shape_grid cell or compose segment too small for its text to stay
	// readable (go-slide-creator-3grgs).
	ErrCodeDiagramRegionTooSmall = "DIAGRAM_REGION_TOO_SMALL"
	ErrCodeColumnWidthDeficit    = "column_width_deficit"
	// ErrCodeTableTextLowContrast reports a table cell whose authored text_color
	// cannot be read on the surface under it; the colour is kept
	// (go-slide-creator-afk4r).
	ErrCodeTableTextLowContrast = "table_text_low_contrast"

	// Preflight predictions for render-time behaviour. These mirror the
	// render-time codes but are emitted from collectFitFindings using only
	// template geometry, theme colors, and JSON content — no rendering.
	ErrCodeContrastPredicted  = "contrast_predicted"
	ErrCodeContrastUnresolved = "contrast_unresolved"

	// ErrCodeTextOverImageUnverified marks a slide whose background is a photo
	// with no scrim over it. The contrast pass reads a solid background fill;
	// an image has no single colour, so no verdict about the text on top of it
	// is possible — the template's dark title can land on the dark half of the
	// picture and nothing reports it (go-slide-creator-uy5s). Advisory: the
	// deck renders, and only the author knows whether the photo is dark enough
	// under the text.
	ErrCodeTextOverImageUnverified = "TEXT_OVER_IMAGE_UNVERIFIED"

	// ErrCodeFontSubstitutedInPreview marks a template whose typeface is not
	// installed for the renderer that makes the previews: the preview shows a
	// stand-in face and PowerPoint shows the real one. Once per deck, info: it
	// describes the preview, not the deck (go-slide-creator-5fap4).
	ErrCodeFontSubstitutedInPreview = "FONT_SUBSTITUTED_IN_PREVIEW"

	// ErrCodeImageAssetUnavailable marks an authored picture (image_case /
	// pattern image, shape_grid image cell at any nesting depth, content
	// image_value, slide background image) that generation could not embed:
	// the file is missing, outside the allowed image roots, unreadable, or
	// not a recognisable image. The slide renders with an empty frame, so the
	// finding is refuse-class: it blocks deterministic readiness and the
	// quality gate (go-slide-creator-b7qqg.2).
	ErrCodeImageAssetUnavailable = "IMAGE_ASSET_UNAVAILABLE"

	// ErrCodePlaceholderImage marks a picture written as "placeholder:<name>":
	// the engine drew a neutral stand-in sized to the box. Refuse-class so a
	// deck that still holds one is never approved as final
	// (go-slide-creator-gic39).
	ErrCodePlaceholderImage = "PLACEHOLDER_IMAGE"

	// ErrCodeImageHeavyCrop marks a picture placed with cover whose frame
	// aspect discards more than 30% of either image axis — a portrait photo
	// cover-cropped into a wide frame keeps a horizontal band of the subject
	// (go-slide-creator-dk5sk). Advisory.
	ErrCodeImageHeavyCrop = "IMAGE_HEAVY_CROP"

	// ErrCodePlaceholderUnfilled marks a picture / chart / table / media /
	// clip-art / diagram placeholder of the chosen layout that no content
	// item fills. The empty slot is dropped from the slide (its layout
	// prompt text must not ship), so the slide has a hole where the
	// layout's design expected content (go-slide-creator-rlzgv). Advisory.
	ErrCodePlaceholderUnfilled = "PLACEHOLDER_UNFILLED"

	// ErrCodeStickerDropped marks a slide `sticker` the chosen layout has no
	// room for above its title; the sticker is omitted and the deck still
	// renders (go-slide-creator-8vuc3). Advisory.
	ErrCodeStickerDropped = "STICKER_DROPPED"

	// ErrCodeOverlayTargetCropped marks an overlay endpoint on an image
	// cell's source picture (anchor_image) that the picture's cover crop
	// trims away. The engine omits the arrow / line / callout leader rather
	// than pointing it at a different part of the picture, and keeps the
	// label wording (go-slide-creator-kkc5t). Review.
	ErrCodeOverlayTargetCropped = "OVERLAY_TARGET_CROPPED"

	// ErrCodeChromeOverImage marks a slide whose footer band (footer text,
	// page number, date) would sit on an inserted picture. The engine omits
	// that chrome rather than drawing it unverified over photo pixels
	// (go-slide-creator-3bph8). Advisory.
	ErrCodeChromeOverImage = "CHROME_OVER_IMAGE"

	// ErrCodeLayoutTextDuplicated marks authored text that equals a static
	// text shape of the slide's layout (a closing page's printed web address),
	// so the slide would show it twice (go-slide-creator-pew5q). Advisory.
	ErrCodeLayoutTextDuplicated = "LAYOUT_TEXT_DUPLICATED"

	// ErrCodeChromeTruncated marks a deck whose left footer line (the chrome
	// fields, footer.left_text and any section crumb) is wider than the
	// template's footer slot. The engine drops the lowest-priority segment
	// first (project_code, then footer_date) and only then ellipsizes; either
	// way the loss is reported (go-slide-creator-m2tlt). Review.
	ErrCodeChromeTruncated = "CHROME_TRUNCATED"

	// ErrCodeSubtitleWraps marks a title / closing subtitle that still wraps
	// after the engine widened its placeholder to the title width
	// (go-slide-creator-9bmaz). Advisory.
	ErrCodeSubtitleWraps = "SUBTITLE_WRAPS"

	// ErrCodeCoverBylineNotPlaced marks a title-slide byline the engine could
	// not set clear of the layout: it was dropped (no room under the subtitle,
	// or it would overprint another text box) or left overprinting the
	// subtitle (go-slide-creator-4gpoz). Review.
	ErrCodeCoverBylineNotPlaced = "COVER_BYLINE_NOT_PLACED"

	// ErrCodeComparisonPreferPattern points a slide_type "comparison" slide
	// at the designed comparison patterns: the slide type renders two plain
	// bullet columns under bold option headers (go-slide-creator-gndpw). Info.
	ErrCodeComparisonPreferPattern = "COMPARISON_PREFER_PATTERN"
)

// sentinelTable is the one list of fit-finding codes and the text of the
// sentinel error each ValidationError wraps. codeSentinel is built from it, so a
// code and its sentinel cannot drift apart; a duplicate code panics at start-up.
var sentinelTable = []struct{ code, text string }{
	{ErrCodeRequired, "required field missing"},
	{ErrCodeMaxLength, "value exceeds maximum length"},
	{ErrCodeOutOfRange, "value out of range"},
	{ErrCodeCountMismatch, "item count mismatch"},
	{ErrCodeUnknownKey, "unknown key"},
	{ErrCodeMinItems, "too few items"},
	{ErrCodeMaxItems, "too many items"},
	{ErrCodeEmptyValue, "empty value"},
	{ErrCodeHexFillNonBrand, "hex fill color is not in brand allowlist"},
	{ErrCodeUnknownLayoutID, "layout_id not found in template"},
	{ErrCodeCalloutUnsupported, "pattern does not support callout"},
	{ErrCodeUnknownEnum, "unknown enum value"},
	{ErrCodePlaceholderNotFound, "placeholder_id not found in layout"},
	{ErrCodeUnknownTableStyleID, "style_id not found in template table styles"},
	{ErrCodeWrongPattern, "content shape matches a different pattern"},
	{ErrCodeInvalidShape, "value has wrong structure"},
	{ErrCodePatternUnknownField, "pattern does not read this field; its content is dropped"},
	{ErrCodeFitOverflow, "text exceeds cell dimensions"},
	{ErrCodeDensityExceeded, "table density exceeds TDR ceiling"},
	{ErrCodeStackedTables, "stacked tables with insufficient gap"},
	{ErrCodeDividerTooThin, "divider shape too thin"},
	{ErrCodeMixedFillScheme, "slide mixes hex and semantic fill colors"},
	{ErrCodePlaceholderOverflow, "placeholder text overflows frame"},
	{ErrCodeSlideBoundsOverflow, "shape center falls outside slide bounds"},
	{ErrCodeFooterCollision, "shape intrudes into footer reserved area"},
	{ErrCodeTitleWraps, "title text wraps to multiple lines"},
	{ErrCodeSparseLayout, "content occupies less than 40% of bounds height"},
	{ErrCodePatternUnderfilled, "pattern grid less than 50% filled"},
	{ErrCodePatternOvercrowded, "pattern grid exceeds recommended cell count"},
	{ErrCodeCellUnderfilled, "cell content is well below capacity"},
	{ErrCodeTakeawayMissing, "slide is missing a takeaway / so-what headline"},
	{ErrCodeChromeBandNoFit, "takeaway/source band does not fit the layout"},
	{ErrCodeTakeawayBesideNoFit, "takeaway does not fit beside the exhibit; drawn as the band"},
	{ErrCodeChromeCollision, "authored content intersects opaque template artwork"},
	{ErrCodeAccentOverload, "slide uses more than two distinct accent hues"},
	{ErrCodeFilledShapeOutlined, "filled shape also carries an outline"},
	{ErrCodeSparseSingleRowFlow, "single-row flow pattern with sparse per-cell text is the slide's only content"},
	{ErrCodeFlowDiamondNoContent, "process-flow decision diamond has no supporting content zone"},
	{ErrCodeTocFlowchartVocab, "agenda / table-of-contents slide uses sequential flowchart vocabulary"},
	{ErrCodeMatrixAxisImbalance, "rotated axis band spans rows/columns and intrudes after rotation"},
	{ErrCodeHeadlineTooLong, "headline exceeds word count budget"},
	{ErrCodeBodyTooLong, "body text block exceeds word count budget"},
	{ErrCodeNodeLabelTooLong, "label set inside a circle does not fit it"},
	{ErrCodeBulletNestingDeep, "bullet list nests more than two levels deep"},
	{ErrCodeMissingAltText, "image or icon asset is missing alt text"},
	{ErrCodeDuplicateTitle, "slide title duplicates another content slide's title"},
	{ErrCodeTitleNotAction, "content slide title names a topic instead of stating a point"},
	{ErrCodeDataWithoutSource, "slide shows data but cites no source"},
	{ErrCodeTitleTooLong, "content slide title renders on more than two lines"},
	{ErrCodeTitleFragmented, "rail headline wraps into fragments"},
	{ErrCodeSlideContinued, "slide did not fit one frame and continues on a (cont.) page"},
	{ErrCodeContentDropped, "author-provided content was dropped without being placed"},
	{ErrCodeChartValueCoerced, "non-numeric chart value coerced to zero"},
	{ErrCodeChartShapeInferred, "chart data shape inferred from flat input"},
	{ErrCodeChartDataEmpty, "chart data is empty; output will be blank"},
	{ErrCodeChartPlaceholderEmpty, "chart placeholder rendered without chart spec"},
	{ErrCodeChartNativeFallback, "chart stays a picture: native chart cannot express an option"},
	{ErrCodeTimelineDateUnparseable, "gantt timeline date could not be placed on the time axis"},
	{ErrCodeTimelineSpacingEven, "uneven timeline dates drawn at equal spacing"},
	{ErrCodePlaceholderRemapped, "placeholder remapped to fallback target"},
	{ErrCodeTextTrimmed, "trailing paragraphs trimmed to fit placeholder"},
	{ErrCodeTextOverflow, "text overflows placeholder even after trimming"},
	{ErrCodeReadabilityTrimmed, "paragraphs trimmed for readability"},
	{ErrCodeNoAutofitOverflow, "text overflows placeholder with noAutofit"},
	{ErrCodeTableRowsTruncated, "table rows truncated to fit height"},
	{ErrCodeTableFontScaled, "table font scaled to minimum floor"},
	{ErrCodeDiagramClamped, "diagram placeholder dimensions clamped to minimum"},
	{ErrCodeDiagramRenderFailed, "diagram rendering failed, placeholder image inserted"},
	{ErrCodeDiagramRegionTooSmall, "native diagram region too small for readable text"},
	{ErrCodeColumnWidthDeficit, "column widths fell back to global floor"},
	{ErrCodeTableTextLowContrast, "authored table text colour does not read on its cell"},
	{ErrCodeContrastPredicted, "text color is predicted to be auto-replaced for WCAG AA contrast"},
	{ErrCodeContrastUnresolved, "placeholder text contrast cannot be verified or safely auto-fixed"},
	{ErrCodeTextOverImageUnverified, "text sits on a background image with no scrim, so its contrast cannot be checked"},
	{ErrCodeFontSubstitutedInPreview, "a template font is not installed for the preview renderer; previews show a stand-in, PowerPoint the real face"},
	{ErrCodeImageAssetUnavailable, "authored image could not be embedded; its frame renders empty"},
	{ErrCodePlaceholderImage, "picture is a placeholder stand-in, not a real image"},
	{ErrCodeImageHeavyCrop, "cover fit discards a large share of the picture"},
	{ErrCodePlaceholderUnfilled, "layout picture / chart / table slot left unfilled and dropped"},
	{ErrCodeStickerDropped, "sticker omitted: the layout has no room for it above the title"},
	{ErrCodeOverlayTargetCropped, "overlay image target is cropped out of the visible picture"},
	{ErrCodeChromeOverImage, "footer chrome omitted because a picture covers the footer band"},
	{ErrCodeLayoutTextDuplicated, "authored text repeats a text the layout already prints"},
	{ErrCodeChromeTruncated, "footer line does not fit the template's footer slot"},
	{ErrCodeContentOverChrome, "drawn content crosses the template's footer band, logo or other artwork"},
	{ErrCodeSubtitleWraps, "title-slide subtitle wraps onto a second line"},
	{ErrCodeCoverBylineNotPlaced, "cover byline dropped or left overprinting the subtitle"},
	{ErrCodeComparisonPreferPattern, "slide_type comparison renders plain columns; a comparison pattern is designed for it"},
	{ErrCodeDiagramAspectMismatch, "diagram cell aspect differs from rendered SVG aspect"},
	{ErrCodeVerticalImbalance, "slide content leaves a large empty band on one side"},
	{ErrCodeSparsePlaceholder, "body text fills a small share of its placeholder"},
	{ErrCodeHorizontalImbalance, "slide content leaves a wide empty band on one side"},
	{ErrCodeTextWrapsNarrow, "text wraps into a tall column of very short lines"},
	{ErrCodeSiblingSizeMismatch, "sibling cells render at different font sizes"},
	{ErrCodeExhibitFloating, "exhibit floats between two empty bands in the content frame"},
	{ErrCodeExhibitTextSmall, "exhibit text is far smaller than the content frame would carry"},
	{ErrCodeTextExceedsShape, "text is wider than the shape's text area"},
	{ErrCodeSparseFill, "large filled shape is mostly empty"},
	{ErrCodeSlideUnderused, "slide content covers too little of the safe area"},
	{ErrCodeStencilLowContrast, "stencil slot text has low contrast against its fill"},
	{ErrCodeNoExecutiveSummary, "deck has no executive summary"},
	{ErrCodeClosingWithoutNextSteps, "deck closes on a thank-you slide without next steps"},
	{ErrCodeSlideTextDense, "slide carries more body text than an audience can read at a glance"},
	{ErrCodeTitleOverflow, "title does not fit its placeholder at the minimum autofit size"},
	{ErrCodeTitleTruncated, "section title cannot fit its divider at the readable floor"},
	{ErrCodeTextBelowReadableMin, "text renders below the viewing-mode readability minimum"},
	{ErrCodeTextSizeOffTarget, "body text size differs from its density target"},
}

// codeSentinel maps error code strings to their sentinel errors.
var codeSentinel = buildCodeSentinel()

func buildCodeSentinel() map[string]error {
	m := make(map[string]error, len(sentinelTable))
	for _, row := range sentinelTable {
		if _, dup := m[row.code]; dup {
			panic("patterns: duplicate sentinel code " + row.code)
		}
		m[row.code] = errors.New(row.text)
	}
	return m
}

// Sentinel errors for matching with errors.Is. Each ValidationError wraps the
// sentinel corresponding to its Code, so callers can write:
//
//	if errors.Is(err, patterns.ErrRequired) { ... }
//
// Only the sentinels callers match on are exported; every other code's sentinel
// is reachable through ValidationError.Unwrap.
var (
	ErrAccentOverload     = codeSentinel[ErrCodeAccentOverload]
	ErrContentDropped     = codeSentinel[ErrCodeContentDropped]
	ErrCountMismatch      = codeSentinel[ErrCodeCountMismatch]
	ErrDividerTooThin     = codeSentinel[ErrCodeDividerTooThin]
	ErrEmptyValue         = codeSentinel[ErrCodeEmptyValue]
	ErrFitOverflow        = codeSentinel[ErrCodeFitOverflow]
	ErrMaxItems           = codeSentinel[ErrCodeMaxItems]
	ErrMaxLength          = codeSentinel[ErrCodeMaxLength]
	ErrMinItems           = codeSentinel[ErrCodeMinItems]
	ErrMixedFillScheme    = codeSentinel[ErrCodeMixedFillScheme]
	ErrOutOfRange         = codeSentinel[ErrCodeOutOfRange]
	ErrRequired           = codeSentinel[ErrCodeRequired]
	ErrStackedTables      = codeSentinel[ErrCodeStackedTables]
	ErrTableRowsTruncated = codeSentinel[ErrCodeTableRowsTruncated]
	ErrTextTrimmed        = codeSentinel[ErrCodeTextTrimmed]
	ErrUnknownEnum        = codeSentinel[ErrCodeUnknownEnum]
	ErrUnknownKey         = codeSentinel[ErrCodeUnknownKey]
	ErrWrongPattern       = codeSentinel[ErrCodeWrongPattern]
)

// AllFitFindingCodes returns the sorted list of all fit-finding error codes.
// Used by get_capabilities to expose the vocabulary programmatically.
func AllFitFindingCodes() []string {
	codes := make([]string, 0, len(codeSentinel))
	for code := range codeSentinel {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// FixSuggestion is a structured fix suggestion with a machine-readable kind
// and optional parameters. The kind identifies the category of remediation
// (e.g. "split_at_row", "shrink_text"), and params carry the specifics.
type FixSuggestion struct {
	Kind   string         `json:"kind"`             // e.g. "split_at_row", "shrink_text", "provide_value"
	Params map[string]any `json:"params,omitempty"` // kind-specific parameters
}

// ProvideValueFix creates a fix suggestion telling the agent to supply a value.
func ProvideValueFix(path string) *FixSuggestion {
	return &FixSuggestion{Kind: "provide_value", Params: map[string]any{"path": path}}
}

// ReduceTextFix creates a fix suggestion to shorten text to a max length.
func ReduceTextFix(path string, maxLength int) *FixSuggestion {
	return &FixSuggestion{Kind: "reduce_text", Params: map[string]any{"path": path, "max_length": maxLength}}
}

// ReplaceValueFix creates a fix suggestion to set a field within bounds.
func ReplaceValueFix(path string, min, max int) *FixSuggestion {
	return &FixSuggestion{Kind: "replace_value", Params: map[string]any{"path": path, "min": min, "max": max}}
}

// OutsideLabelsFix is the fix of a circular pattern whose labels were asked
// inside its circles (overrides.labels "inside") and do not fit there: remove
// the override, and the labels return to their default place beside the ring
// ("outside", or the legend the pattern takes by itself in a narrow area).
// repair_slide applies it as it stands (remove_key).
func OutsideLabelsFix() *FixSuggestion {
	return &FixSuggestion{Kind: "remove_key", Params: map[string]any{
		"key":  "labels",
		"path": "overrides.labels",
		"hint": "removes overrides.labels: the labels move to their default place outside the ring",
	}}
}

// RemoveKeyFix creates a fix suggestion to remove an unknown key.
func RemoveKeyFix(key, path string, allowed []string) *FixSuggestion {
	return &FixSuggestion{Kind: "remove_key", Params: map[string]any{"key": key, "path": path, "allowed": allowed}}
}

// ResizeListFix creates a fix suggestion to set a list to an exact count.
func ResizeListFix(path string, count int) *FixSuggestion {
	return &FixSuggestion{Kind: "resize_list", Params: map[string]any{"path": path, "count": count}}
}

// AddItemsFix creates a fix suggestion to add items to meet a minimum.
func AddItemsFix(path string, minItems int) *FixSuggestion {
	return &FixSuggestion{Kind: "add_items", Params: map[string]any{"path": path, "min_items": minItems}}
}

// ReduceItemsFix creates a fix suggestion to remove items to meet a maximum.
func ReduceItemsFix(path string, maxItems int) *FixSuggestion {
	return &FixSuggestion{Kind: "reduce_items", Params: map[string]any{"path": path, "max_items": maxItems}}
}

// UseOneOfFix creates a fix suggestion to replace a value with one of the allowed options.
func UseOneOfFix(path string, allowed []string) *FixSuggestion {
	return &FixSuggestion{Kind: "use_one_of", Params: map[string]any{"path": path, "allowed": allowed}}
}

// ReshapeValueFix creates a fix suggestion to restructure a value to the expected shape.
func ReshapeValueFix(path, expectedShape, example string) *FixSuggestion {
	return &FixSuggestion{Kind: "reshape_value", Params: map[string]any{
		"path":           path,
		"expected_shape": expectedShape,
		"example":        example,
	}}
}

// RemoveFieldFix creates a fix suggestion to remove a field entirely.
func RemoveFieldFix(path string) *FixSuggestion {
	return &FixSuggestion{Kind: "remove_field", Params: map[string]any{"path": path}}
}

// ValidationError is a structured validation error with a JSON path, error
// code, human-readable message, and optional fix suggestion. It implements the
// error interface so it can be used with errors.Join alongside plain errors.
type ValidationError struct {
	Pattern string         `json:"pattern"`       // e.g. "card-grid"
	Path    string         `json:"path"`          // JSON path, e.g. "cells[2].header"
	Code    string         `json:"code"`          // machine-readable code, e.g. "required"
	Message string         `json:"message"`       // human-readable, e.g. "card-grid: cells[2].header is required"
	Fix     *FixSuggestion `json:"fix,omitempty"` // optional structured fix suggestion

	// Source is the authored element behind a finding whose Path locates
	// something written at render time (a shape id): the engine pointer of
	// the grid cell or content block that produced the shape. It is where the
	// finding is reported to the author; Path stays the locator. Never
	// serialized.
	Source string `json:"-"`

	// Authored says Path is already a pointer into the deck the author sent:
	// the check read the authored JSON (unknown keys, control characters), or
	// the finding has been through the raw surfaces' translation
	// (authoredPaths in cmd/json2pptx). A path that is not is the engine's
	// locator in the expanded deck. Never serialized.
	Authored bool `json:"-"`
}

func (e *ValidationError) Error() string {
	return e.Message
}

// Unwrap returns the sentinel error for this validation error's Code,
// enabling errors.Is matching (e.g. errors.Is(err, patterns.ErrRequired)).
func (e *ValidationError) Unwrap() error {
	return codeSentinel[e.Code]
}

// --- Constructors ---

// errRequired creates a "required" validation error.
func errRequired(pattern, path string) *ValidationError {
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeRequired,
		Message: fmt.Sprintf("%s: %s is required", pattern, path),
		Fix:     ProvideValueFix(path),
	}
}

// runeLen counts the CHARACTERS in a string, which is what every maxLength
// budget in this package means and what errMaxLength's message claims.
// len() counts bytes, so "€186.4M" — 7 characters — measured 9 against the
// 8-character KPI budget and the whole slide silently degraded to a bullet
// list; every euro sign, umlaut or en-dash cost 2–3 units of a budget written
// in characters (go-slide-creator-5ok4). A pattern's budget is a proxy for how
// much fits in a box, and a box does not care how a character is encoded.
func runeLen(s string) int { return utf8.RuneCountInString(s) }

// errMaxLength creates a "max_length" validation error.
func errMaxLength(pattern, path string, maxLen, actualLen int) *ValidationError {
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeMaxLength,
		Message: fmt.Sprintf("%s: %s exceeds maxLength %d (%d chars)", pattern, path, maxLen, actualLen),
		Fix:     ReduceTextFix(path, maxLen),
	}
}

// errOutOfRange creates an "out_of_range" validation error for integer bounds.
func errOutOfRange(pattern, path string, min, max, actual int) *ValidationError {
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeOutOfRange,
		Message: fmt.Sprintf("%s: %s must be %d–%d, got %d", pattern, path, min, max, actual),
		Fix:     ReplaceValueFix(path, min, max),
	}
}

// errUnknownKey creates an "unknown_key" validation error for cell_overrides.
func errUnknownKey(pattern, path, key, allowedList string) *ValidationError {
	allowed := strings.Split(allowedList, ", ")
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeUnknownKey,
		Message: fmt.Sprintf("%s: %s contains unknown key %q; allowed keys per D15: %s", pattern, path, key, allowedList),
		Fix:     RemoveKeyFix(key, path, allowed),
	}
}

// errEmptyValue creates an "empty_value" validation error.
func errEmptyValue(pattern, path string) *ValidationError {
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeEmptyValue,
		Message: fmt.Sprintf("%s: %s must not be empty", pattern, path),
		Fix:     ProvideValueFix(path),
	}
}

// errCellOverrideOutOfRange creates an "out_of_range" error for cell_overrides keys.
func errCellOverrideOutOfRange(pattern string, idx, maxIdx int, hint string) *ValidationError {
	path := fmt.Sprintf("cell_overrides[%d]", idx)
	msg := fmt.Sprintf("%s: cell_overrides key %d out of range [0,%d]", pattern, idx, maxIdx)
	if hint != "" {
		msg += " " + hint
	}
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeOutOfRange,
		Message: msg,
		Fix:     ReplaceValueFix(path, 0, maxIdx),
	}
}

// errItemCount creates a list-size validation error: msg is the pattern /
// path prefix plus the requirement ("must contain at least 3 items, got 2").
func errItemCount(pattern, path, code, requirement string, actual int, hint string, fix *FixSuggestion) *ValidationError {
	msg := fmt.Sprintf("%s: %s must contain %s items, got %d", pattern, path, requirement, actual)
	if hint != "" {
		msg += " " + hint
	}
	return &ValidationError{Pattern: pattern, Path: path, Code: code, Message: msg, Fix: fix}
}

// errCountMismatch creates a "count_mismatch" validation error.
func errCountMismatch(pattern, path string, expected, actual int, hint string) *ValidationError {
	return errItemCount(pattern, path, ErrCodeCountMismatch, fmt.Sprintf("exactly %d", expected), actual, hint, ResizeListFix(path, expected))
}

// errMinItems creates a "min_items" validation error.
func errMinItems(pattern, path string, minCount, actual int, hint string) *ValidationError {
	return errItemCount(pattern, path, ErrCodeMinItems, fmt.Sprintf("at least %d", minCount), actual, hint, AddItemsFix(path, minCount))
}

// errMaxItems creates a "max_items" validation error.
func errMaxItems(pattern, path string, maxCount, actual int, hint string) *ValidationError {
	return errItemCount(pattern, path, ErrCodeMaxItems, fmt.Sprintf("at most %d", maxCount), actual, hint, ReduceItemsFix(path, maxCount))
}

// ErrCalloutUnsupportedFor creates a "callout_unsupported" validation error
// that names the pattern and suggests patterns that do support callout.
func ErrCalloutUnsupportedFor(pattern string, supportedPatterns []string) *ValidationError {
	return &ValidationError{
		Pattern: pattern,
		Path:    "callout", // pattern-relative; the harvester roots it at /slides/i/pattern
		Code:    ErrCodeCalloutUnsupported,
		Message: fmt.Sprintf("%s: does not support callout", pattern),
		Fix: &FixSuggestion{
			Kind: "remove_field_or_switch_pattern",
			Params: map[string]any{
				"supports_callout_patterns": supportedPatterns,
			},
		},
	}
}

// newValidationError creates a ValidationError with explicit message and fix.
// Use this when the canned constructors don't match the required message format.
func newValidationError(pattern, path, code, message string, fix *FixSuggestion) *ValidationError {
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    code,
		Message: message,
		Fix:     fix,
	}
}

// ErrWrongPatternFor creates a "wrong_pattern" validation error with a
// swap_pattern fix suggestion. suggestions carries the alternative patterns
// that accept the user's content shape.
func ErrWrongPatternFor(pattern string, itemCount int, suggestions []SwapSuggestion) *ValidationError {
	// Build target list for human-readable message.
	names := make([]string, len(suggestions))
	for i, s := range suggestions {
		names[i] = s.To
	}

	msg := fmt.Sprintf("%s: content shape (%d items) matches a different pattern; consider %s",
		pattern, itemCount, strings.Join(names, " or "))

	// Convert suggestions to []any for JSON serialisation.
	suggested := make([]any, len(suggestions))
	for i, s := range suggestions {
		m := map[string]any{"from": s.From, "to": s.To}
		if len(s.FieldMapping) > 0 {
			m["field_mapping"] = s.FieldMapping
		}
		if s.Rationale != "" {
			m["rationale"] = s.Rationale
		}
		suggested[i] = m
	}

	return &ValidationError{
		Pattern: pattern,
		Path:    "pattern",
		Code:    ErrCodeWrongPattern,
		Message: msg,
		Fix: &FixSuggestion{
			Kind: "swap_pattern",
			Params: map[string]any{
				"suggested": suggested,
			},
		},
	}
}

// SwapSuggestion describes an alternative pattern and how to map fields.
type SwapSuggestion struct {
	From         string            `json:"from"`
	To           string            `json:"to"`
	Rationale    string            `json:"rationale,omitempty"`
	FieldMapping map[string]string `json:"field_mapping,omitempty"`
}
