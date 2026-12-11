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
	ErrCodeTitleTooLong = "TITLE_TOO_LONG"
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
	// ErrCodeTimelineDateUnparseable reports a gantt-style timeline stop whose
	// date or end_date could not be read, so no bar is drawn for it
	// (go-slide-creator-o34er).
	ErrCodeTimelineDateUnparseable = "TIMELINE_DATE_UNPARSEABLE"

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
	ErrCodePaginationDefault     = "pagination_default_threshold"
	ErrCodeColumnWidthDeficit    = "column_width_deficit"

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

	// ErrCodeImageAssetUnavailable marks an authored picture (image_case /
	// pattern image, shape_grid image cell at any nesting depth, content
	// image_value, slide background image) that generation could not embed:
	// the file is missing, outside the allowed image roots, unreadable, or
	// not a recognisable image. The slide renders with an empty frame, so the
	// finding is refuse-class: it blocks deterministic readiness and the
	// quality gate (go-slide-creator-b7qqg.2).
	ErrCodeImageAssetUnavailable = "IMAGE_ASSET_UNAVAILABLE"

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

	// ErrCodeComparisonPreferPattern points a slide_type "comparison" slide
	// at the designed comparison patterns: the slide type renders two plain
	// bullet columns under bold option headers (go-slide-creator-gndpw). Info.
	ErrCodeComparisonPreferPattern = "COMPARISON_PREFER_PATTERN"
)

// Sentinel errors for matching with errors.Is. Each ValidationError wraps the
// sentinel corresponding to its Code, so callers can write:
//
//	if errors.Is(err, patterns.ErrRequired) { ... }
var (
	ErrRequired            = errors.New("required field missing")
	ErrMaxLength           = errors.New("value exceeds maximum length")
	ErrOutOfRange          = errors.New("value out of range")
	ErrCountMismatch       = errors.New("item count mismatch")
	ErrUnknownKey          = errors.New("unknown key")
	ErrMinItems            = errors.New("too few items")
	ErrMaxItems            = errors.New("too many items")
	ErrEmptyValue          = errors.New("empty value")
	ErrHexFillNonBrand     = errors.New("hex fill color is not in brand allowlist")
	ErrUnknownLayoutID     = errors.New("layout_id not found in template")
	ErrCalloutUnsupported  = errors.New("pattern does not support callout")
	ErrUnknownEnum         = errors.New("unknown enum value")
	ErrPlaceholderNotFound = errors.New("placeholder_id not found in layout")
	ErrUnknownTableStyleID = errors.New("style_id not found in template table styles")
	ErrWrongPattern        = errors.New("content shape matches a different pattern")
	ErrInvalidShape        = errors.New("value has wrong structure")
	ErrPatternUnknownField = errors.New("pattern does not read this field; its content is dropped")

	ErrFitOverflow          = errors.New("text exceeds cell dimensions")
	ErrDensityExceeded      = errors.New("table density exceeds TDR ceiling")
	ErrStackedTables        = errors.New("stacked tables with insufficient gap")
	ErrDividerTooThin       = errors.New("divider shape too thin")
	ErrMixedFillScheme      = errors.New("slide mixes hex and semantic fill colors")
	ErrPlaceholderOverflow  = errors.New("placeholder text overflows frame")
	ErrSlideBoundsOverflow  = errors.New("shape center falls outside slide bounds")
	ErrFooterCollision      = errors.New("shape intrudes into footer reserved area")
	ErrTitleWraps           = errors.New("title text wraps to multiple lines")
	ErrSparseLayout         = errors.New("content occupies less than 40% of bounds height")
	ErrPatternUnderfilled   = errors.New("pattern grid less than 50% filled")
	ErrPatternOvercrowded   = errors.New("pattern grid exceeds recommended cell count")
	ErrCellUnderfilled      = errors.New("cell content is well below capacity")
	ErrTakeawayMissing      = errors.New("slide is missing a takeaway / so-what headline")
	ErrChromeBandNoFit      = errors.New("takeaway/source band does not fit the layout")
	ErrChromeCollision      = errors.New("authored content intersects opaque template artwork")
	ErrAccentOverload       = errors.New("slide uses more than two distinct accent hues")
	ErrFilledShapeOutlined  = errors.New("filled shape also carries an outline")
	ErrSparseSingleRowFlow  = errors.New("single-row flow pattern with sparse per-cell text is the slide's only content")
	ErrFlowDiamondNoContent = errors.New("process-flow decision diamond has no supporting content zone")
	ErrTocFlowchartVocab    = errors.New("agenda / table-of-contents slide uses sequential flowchart vocabulary")
	ErrMatrixAxisImbalance  = errors.New("rotated axis band spans rows/columns and intrudes after rotation")

	ErrHeadlineTooLong   = errors.New("headline exceeds word count budget")
	ErrBodyTooLong       = errors.New("body text block exceeds word count budget")
	ErrNodeLabelTooLong  = errors.New("label set inside a circle does not fit it")
	ErrBulletNestingDeep = errors.New("bullet list nests more than two levels deep")
	ErrMissingAltText    = errors.New("image or icon asset is missing alt text")
	ErrDuplicateTitle    = errors.New("slide title duplicates another content slide's title")
	ErrTitleNotAction    = errors.New("content slide title names a topic instead of stating a point")
	ErrDataWithoutSource = errors.New("slide shows data but cites no source")
	ErrTitleTooLong      = errors.New("content slide title renders on more than two lines")
	ErrContentDropped    = errors.New("author-provided content was dropped without being placed")

	ErrChartValueCoerced       = errors.New("non-numeric chart value coerced to zero")
	ErrChartShapeInferred      = errors.New("chart data shape inferred from flat input")
	ErrChartDataEmpty          = errors.New("chart data is empty; output will be blank")
	ErrChartPlaceholderEmpty   = errors.New("chart placeholder rendered without chart spec")
	ErrTimelineDateUnparseable = errors.New("gantt timeline date could not be placed on the time axis")

	ErrPlaceholderRemapped   = errors.New("placeholder remapped to fallback target")
	ErrTextTrimmed           = errors.New("trailing paragraphs trimmed to fit placeholder")
	ErrTextOverflow          = errors.New("text overflows placeholder even after trimming")
	ErrReadabilityTrimmed    = errors.New("paragraphs trimmed for readability")
	ErrNoAutofitOverflow     = errors.New("text overflows placeholder with noAutofit")
	ErrTableRowsTruncated    = errors.New("table rows truncated to fit height")
	ErrTableFontScaled       = errors.New("table font scaled to minimum floor")
	ErrDiagramClamped        = errors.New("diagram placeholder dimensions clamped to minimum")
	ErrDiagramRenderFailed   = errors.New("diagram rendering failed, placeholder image inserted")
	ErrDiagramRegionTooSmall = errors.New("native diagram region too small for readable text")
	ErrPaginationDefault     = errors.New("pagination using default threshold, no template capacity")
	ErrColumnWidthDeficit    = errors.New("column widths fell back to global floor")

	ErrContrastPredicted  = errors.New("text color is predicted to be auto-replaced for WCAG AA contrast")
	ErrContrastUnresolved = errors.New("placeholder text contrast cannot be verified or safely auto-fixed")

	ErrTextOverImageUnverified = errors.New("text sits on a background image with no scrim, so its contrast cannot be checked")

	ErrImageAssetUnavailable = errors.New("authored image could not be embedded; its frame renders empty")

	ErrImageHeavyCrop = errors.New("cover fit discards a large share of the picture")

	ErrPlaceholderUnfilled = errors.New("layout picture / chart / table slot left unfilled and dropped")

	ErrOverlayTargetCropped = errors.New("overlay image target is cropped out of the visible picture")
	ErrChromeOverImage      = errors.New("footer chrome omitted because a picture covers the footer band")
	ErrChromeTruncated      = errors.New("footer line does not fit the template's footer slot")
	ErrSubtitleWraps        = errors.New("title-slide subtitle wraps onto a second line")

	ErrComparisonPreferPattern = errors.New("slide_type comparison renders plain columns; a comparison pattern is designed for it")

	ErrDiagramAspectMismatch = errors.New("diagram cell aspect differs from rendered SVG aspect")
)

// codeSentinel maps error code strings to their sentinel errors.
var codeSentinel = map[string]error{
	ErrCodeRequired:                ErrRequired,
	ErrCodeMaxLength:               ErrMaxLength,
	ErrCodeOutOfRange:              ErrOutOfRange,
	ErrCodeCountMismatch:           ErrCountMismatch,
	ErrCodeUnknownKey:              ErrUnknownKey,
	ErrCodeMinItems:                ErrMinItems,
	ErrCodeMaxItems:                ErrMaxItems,
	ErrCodeEmptyValue:              ErrEmptyValue,
	ErrCodeHexFillNonBrand:         ErrHexFillNonBrand,
	ErrCodeUnknownLayoutID:         ErrUnknownLayoutID,
	ErrCodeCalloutUnsupported:      ErrCalloutUnsupported,
	ErrCodeUnknownEnum:             ErrUnknownEnum,
	ErrCodePlaceholderNotFound:     ErrPlaceholderNotFound,
	ErrCodeUnknownTableStyleID:     ErrUnknownTableStyleID,
	ErrCodeWrongPattern:            ErrWrongPattern,
	ErrCodeInvalidShape:            ErrInvalidShape,
	ErrCodePatternUnknownField:     ErrPatternUnknownField,
	ErrCodeFitOverflow:             ErrFitOverflow,
	ErrCodeDensityExceeded:         ErrDensityExceeded,
	ErrCodeStackedTables:           ErrStackedTables,
	ErrCodeDividerTooThin:          ErrDividerTooThin,
	ErrCodeMixedFillScheme:         ErrMixedFillScheme,
	ErrCodePlaceholderOverflow:     ErrPlaceholderOverflow,
	ErrCodeSlideBoundsOverflow:     ErrSlideBoundsOverflow,
	ErrCodeFooterCollision:         ErrFooterCollision,
	ErrCodeTitleWraps:              ErrTitleWraps,
	ErrCodeSparseLayout:            ErrSparseLayout,
	ErrCodePatternUnderfilled:      ErrPatternUnderfilled,
	ErrCodePatternOvercrowded:      ErrPatternOvercrowded,
	ErrCodeCellUnderfilled:         ErrCellUnderfilled,
	ErrCodeTakeawayMissing:         ErrTakeawayMissing,
	ErrCodeChromeBandNoFit:         ErrChromeBandNoFit,
	ErrCodeChromeCollision:         ErrChromeCollision,
	ErrCodeAccentOverload:          ErrAccentOverload,
	ErrCodeFilledShapeOutlined:     ErrFilledShapeOutlined,
	ErrCodeSparseSingleRowFlow:     ErrSparseSingleRowFlow,
	ErrCodeFlowDiamondNoContent:    ErrFlowDiamondNoContent,
	ErrCodeTocFlowchartVocab:       ErrTocFlowchartVocab,
	ErrCodeMatrixAxisImbalance:     ErrMatrixAxisImbalance,
	ErrCodeHeadlineTooLong:         ErrHeadlineTooLong,
	ErrCodeBodyTooLong:             ErrBodyTooLong,
	ErrCodeNodeLabelTooLong:        ErrNodeLabelTooLong,
	ErrCodeBulletNestingDeep:       ErrBulletNestingDeep,
	ErrCodeMissingAltText:          ErrMissingAltText,
	ErrCodeDuplicateTitle:          ErrDuplicateTitle,
	ErrCodeTitleNotAction:          ErrTitleNotAction,
	ErrCodeDataWithoutSource:       ErrDataWithoutSource,
	ErrCodeTitleTooLong:            ErrTitleTooLong,
	ErrCodeContentDropped:          ErrContentDropped,
	ErrCodeChartValueCoerced:       ErrChartValueCoerced,
	ErrCodeChartShapeInferred:      ErrChartShapeInferred,
	ErrCodeChartDataEmpty:          ErrChartDataEmpty,
	ErrCodeChartPlaceholderEmpty:   ErrChartPlaceholderEmpty,
	ErrCodeTimelineDateUnparseable: ErrTimelineDateUnparseable,
	ErrCodePlaceholderRemapped:     ErrPlaceholderRemapped,
	ErrCodeTextTrimmed:             ErrTextTrimmed,
	ErrCodeTextOverflow:            ErrTextOverflow,
	ErrCodeReadabilityTrimmed:      ErrReadabilityTrimmed,
	ErrCodeNoAutofitOverflow:       ErrNoAutofitOverflow,
	ErrCodeTableRowsTruncated:      ErrTableRowsTruncated,
	ErrCodeTableFontScaled:         ErrTableFontScaled,
	ErrCodeDiagramClamped:          ErrDiagramClamped,
	ErrCodeDiagramRenderFailed:     ErrDiagramRenderFailed,
	ErrCodeDiagramRegionTooSmall:   ErrDiagramRegionTooSmall,
	ErrCodePaginationDefault:       ErrPaginationDefault,
	ErrCodeColumnWidthDeficit:      ErrColumnWidthDeficit,
	ErrCodeContrastPredicted:       ErrContrastPredicted,
	ErrCodeContrastUnresolved:      ErrContrastUnresolved,
	ErrCodeTextOverImageUnverified: ErrTextOverImageUnverified,
	ErrCodeImageAssetUnavailable:   ErrImageAssetUnavailable,
	ErrCodeImageHeavyCrop:          ErrImageHeavyCrop,
	ErrCodePlaceholderUnfilled:     ErrPlaceholderUnfilled,
	ErrCodeOverlayTargetCropped:    ErrOverlayTargetCropped,
	ErrCodeChromeOverImage:         ErrChromeOverImage,
	ErrCodeChromeTruncated:         ErrChromeTruncated,
	ErrCodeSubtitleWraps:           ErrSubtitleWraps,
	ErrCodeComparisonPreferPattern: ErrComparisonPreferPattern,
	ErrCodeDiagramAspectMismatch:   ErrDiagramAspectMismatch,
}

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

// TextFix creates a FixSuggestion with kind "text" wrapping a free-form message.
// Deprecated: use structured fix kinds (provide_value, reduce_items, etc.) instead.
// Retained only for external callers; internal constructors use structured kinds.
func TextFix(msg string) *FixSuggestion {
	return &FixSuggestion{Kind: "text", Params: map[string]any{"message": msg}}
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

// errCountMismatch creates a "count_mismatch" validation error.
func errCountMismatch(pattern, path string, expected, actual int, hint string) *ValidationError {
	msg := fmt.Sprintf("%s: %s must contain exactly %d items, got %d", pattern, path, expected, actual)
	if hint != "" {
		msg += " " + hint
	}
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeCountMismatch,
		Message: msg,
		Fix:     ResizeListFix(path, expected),
	}
}

// errMinItems creates a "min_items" validation error.
func errMinItems(pattern, path string, minCount, actual int, hint string) *ValidationError {
	msg := fmt.Sprintf("%s: %s must contain at least %d items, got %d", pattern, path, minCount, actual)
	if hint != "" {
		msg += " " + hint
	}
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeMinItems,
		Message: msg,
		Fix:     AddItemsFix(path, minCount),
	}
}

// errMaxItems creates a "max_items" validation error.
func errMaxItems(pattern, path string, maxCount, actual int, hint string) *ValidationError {
	msg := fmt.Sprintf("%s: %s must contain at most %d items, got %d", pattern, path, maxCount, actual)
	if hint != "" {
		msg += " " + hint
	}
	return &ValidationError{
		Pattern: pattern,
		Path:    path,
		Code:    ErrCodeMaxItems,
		Message: msg,
		Fix:     ReduceItemsFix(path, maxCount),
	}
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
