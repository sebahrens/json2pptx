// Package diagnostics — error code taxonomy.
//
// Every code emitted via MCPSimpleError / MCPDiagnosticsError MUST be declared
// here as a typed constant. Inline string literals are prohibited in new code.
// Codes are SCREAMING_SNAKE_CASE, grouped by family.
package diagnostics

// Code is a machine-readable error identifier. All codes MUST be
// SCREAMING_SNAKE_CASE and declared in this file.
type Code = string

// Input family — problems with request parameters or JSON payloads.
const (
	CodeMissingParameter  Code = "MISSING_PARAMETER"
	CodeInvalidParameter  Code = "INVALID_PARAMETER"
	CodeInvalidJSON       Code = "INVALID_JSON"
	CodeInvalidKey        Code = "INVALID_KEY"
	CodeInvalidGrid       Code = "INVALID_GRID"
	CodeInvalidSlide      Code = "INVALID_SLIDE"
	CodeInvalidSlideIndex Code = "INVALID_SLIDE_INDEX"
	CodeInvalidPath       Code = "INVALID_PATH"
	CodeAmbiguousInput    Code = "AMBIGUOUS_INPUT"
	CodeUnsupported       Code = "UNSUPPORTED"

	// CodeIdempotencyConflict is emitted when a caller reuses an idempotency_key
	// for a request whose normalized fingerprint differs from the cached one —
	// replaying would return a deck for the wrong content.
	CodeIdempotencyConflict Code = "IDEMPOTENCY_CONFLICT"

	// CodeUnknownParameter is emitted when an MCP tool call carries an
	// argument the tool's input schema does not declare (strict argument
	// decoding). The diagnostic carries a did_you_mean suggestion.
	CodeUnknownParameter Code = "UNKNOWN_PARAMETER"
)

// Template family — template lookup, parsing, and metadata-validation failures.
const (
	CodeTemplateNotFound Code = "TEMPLATE_NOT_FOUND"
	CodeTemplateError    Code = "TEMPLATE_ERROR"
	// CodeTemplateCheckWarning: a template-check WARN folded into the
	// validate-template findings. The template still works; TEMPLATE_ERROR is
	// kept for failures (go-slide-creator-y8zu0).
	CodeTemplateCheckWarning Code = "TEMPLATE_CHECK_WARNING"
	CodeTemplatesDir         Code = "TEMPLATES_DIR"

	// Deployment warnings emitted by `json2pptx config show`.
	CodeTemplatesDirMissing    Code = "TEMPLATES_DIR_MISSING"
	CodeDefaultTemplateMissing Code = "DEFAULT_TEMPLATE_NOT_FOUND"

	// Template-metadata validation findings emitted by validate-template.
	CodeTemplateMetadataParse       Code = "TEMPLATE_METADATA_PARSE"
	CodeTemplateMetadataVersion     Code = "TEMPLATE_METADATA_VERSION"
	CodeTemplateAspectRatioInvalid  Code = "TEMPLATE_ASPECT_RATIO_INVALID"
	CodeTemplateLayoutHintInvalid   Code = "TEMPLATE_LAYOUT_HINT_INVALID"
	CodeTemplateGridInvalid         Code = "TEMPLATE_GRID_INVALID"
	CodeTemplateSectionNumberNaming Code = "TEMPLATE_SECTION_NUMBER_NAMING"
	// CodeTemplateLayoutmapStale: a <template>.layoutmap.json sidecar exists
	// but is ignored (it describes another version of the file, or cannot be
	// read), so the never-list and stored layout map are not in force.
	CodeTemplateLayoutmapStale Code = "TEMPLATE_LAYOUTMAP_STALE"
	// CodeTemplateCanvasRescaled: the template's masters and layouts were drawn
	// for a canvas far smaller than its slide size and were scaled to the slide.
	CodeTemplateCanvasRescaled Code = "TEMPLATE_CANVAS_RESCALED"
)

// Resource family — file and asset lookup failures.
const (
	CodeFileNotFound           Code = "FILE_NOT_FOUND"
	CodeStyleNotFound          Code = "STYLE_NOT_FOUND"
	CodeUnknownTableStyleID    Code = "UNKNOWN_TABLE_STYLE_ID"
	CodeUnknownThemeColor      Code = "UNKNOWN_THEME_COLOR"
	CodeUnknownPattern         Code = "UNKNOWN_PATTERN"
	CodeUnknownEnum            Code = "UNKNOWN_ENUM"
	CodeIconPath               Code = "ICON_PATH"
	CodeIconNotFound           Code = "ICON_NOT_FOUND"
	CodeIconPathExtInvalid     Code = "ICON_PATH_EXT_INVALID"
	CodeIconPathTraversal      Code = "ICON_PATH_TRAVERSAL"
	CodeIconPathSymlinkEscape  Code = "ICON_PATH_SYMLINK_ESCAPE"
	CodeIconAmbiguous          Code = "ICON_AMBIGUOUS"
	CodeIconMissing            Code = "ICON_MISSING"
	CodeIconList               Code = "ICON_LIST"
	CodeIconBundledNameUnknown Code = "ICON_BUNDLED_NAME_UNKNOWN"
	CodeIconFillIgnoredInline  Code = "ICON_FILL_IGNORED_ON_INLINE"
	CodeImagePath              Code = "IMAGE_PATH"
	CodeBackgroundImagePath    Code = "BACKGROUND_IMAGE_PATH"
	CodeAssetPathEnvUnset      Code = "ASSET_PATH_ENV_UNSET"
	CodeAssetTooLarge          Code = "ASSET_TOO_LARGE"
	CodeURLFetchFailed         Code = "URL_FETCH_FAILED"
	CodeURLResolverInit        Code = "URL_RESOLVER_INIT"
	CodeSVGInvalidRoot         Code = "SVG_INVALID_ROOT"
	CodeSVGUnsafeXML           Code = "SVG_UNSAFE_XML"
	CodeSVGParseError          Code = "SVG_PARSE_ERROR"
)

// Render family — generation and rendering failures.
const (
	CodeGenerationFailed       Code = "GENERATION_FAILED"
	CodeReadFailed             Code = "READ_FAILED"
	CodeRenderFailed           Code = "RENDER_FAILED"
	CodeCancelled              Code = "CANCELLED"
	CodeLibreOfficeUnavailable Code = "LIBREOFFICE_UNAVAILABLE"
	CodeImageMagickUnavailable Code = "IMAGEMAGICK_UNAVAILABLE"
	CodeLibreOfficeTimeout     Code = "LIBREOFFICE_TIMEOUT"
	CodeImageMagickTimeout     Code = "IMAGEMAGICK_TIMEOUT"
	CodeOutputDir              Code = "OUTPUT_DIR"
	CodePatternError           Code = "PATTERN_ERROR"
	CodeStrictFit              Code = "STRICT_FIT"
	CodeValidationFailed       Code = "VALIDATION_FAILED"
	CodeOutputValidationError  Code = "OUTPUT_VALIDATION_ERROR"
	CodeOverlayFailed          Code = "OVERLAY_FAILED"
)

// Settings family — template settings operations.
const (
	CodeSettingsError         Code = "SETTINGS_ERROR"
	CodeSettingsWriteDisabled Code = "SETTINGS_WRITE_DISABLED"
)

// Inspect family — visual QA failures.
const (
	CodeInvalidImage    Code = "INVALID_IMAGE"
	CodeInspectDisabled Code = "INSPECT_DISABLED"
	CodeVisionTimeout   Code = "VISION_TIMEOUT"

	// CodeVisionInspectionFailed marks a per-slide vision inspection that did not
	// produce findings because the Claude vision backend failed: an API error
	// (non-200 status), a transport/decode error, or malformed model output. It
	// is distinct from a clean inspection with zero defects, so an agent never
	// mistakes a backend failure for a passing slide.
	CodeVisionInspectionFailed Code = "VISION_INSPECTION_FAILED"

	// CodeHeuristicInspectionFailed marks a per-slide heuristic inspection that
	// could not run (e.g. the image bytes failed to decode). It stays clearly
	// labeled heuristic/degraded so it is never mixed with vision-backed defects.
	CodeHeuristicInspectionFailed Code = "HEURISTIC_INSPECTION_FAILED"
)

// Semantic family — compact semantic deck-spec validation gates.
//
// These are emitted by internal/semantic.Validate when a semantic DeckSpec
// violates an authoring rule (missing required field, unknown kind/archetype,
// out-of-range density, placeholder/weak content). They live
// in the INPUT namespace (see classifyMap in envelope.go).
const (
	CodeSemanticRequired         Code = "SEMANTIC_REQUIRED"
	CodeSemanticUnknownKind      Code = "SEMANTIC_UNKNOWN_KIND"
	CodeSemanticUnknownField     Code = "SEMANTIC_UNKNOWN_FIELD"
	CodeSemanticUnknownArchetype Code = "SEMANTIC_UNKNOWN_ARCHETYPE"
	CodeSemanticDensity          Code = "SEMANTIC_DENSITY"
	CodeSemanticWeakContent      Code = "SEMANTIC_WEAK_CONTENT"
	// CodeSemanticDuplicateCallout warns when the authored takeaway repeats the
	// kind's own conclusion, which the compiler renders only once.
	CodeSemanticDuplicateCallout Code = "SEMANTIC_DUPLICATE_CALLOUT"
	// CodeSemanticTakeawayPlacement is the error for a takeaway_placement the
	// slide cannot take: an unknown value, or "annotation" on a slide with no
	// chart to draw it on (go-slide-creator-7m8fu).
	CodeSemanticTakeawayPlacement Code = "SEMANTIC_TAKEAWAY_PLACEMENT"
	// CodeSemanticTakeawayPlacementFallback is the info finding saying an
	// authored takeaway_placement was not used because it would not fit, and
	// which placement the slide took instead.
	CodeSemanticTakeawayPlacementFallback Code = "SEMANTIC_TAKEAWAY_PLACEMENT_FALLBACK"
	// CodeSemanticTakeawayRepetitive is the one-per-deck info finding for a
	// deck whose takeaways read as one repeated device: more than half of the
	// content slides carry a bottom band, or a takeaway restates its title.
	CodeSemanticTakeawayRepetitive Code = "SEMANTIC_TAKEAWAY_REPETITIVE"
	// CodeSemanticPatternDegraded flags a slide whose content will not fit the
	// visual its kind promised, so the compiler renders it as bullets or a plain
	// content slide instead. Split out of SEMANTIC_DENSITY, which was a misnomer
	// for the text-budget cases and gave an agent no way to tell a fallback from
	// a count suggestion without reading the message (go-slide-creator-kjc8l).
	CodeSemanticPatternDegraded Code = "SEMANTIC_PATTERN_DEGRADED"
	// CodeSemanticFieldType flags a payload field that is present but carries the
	// wrong JSON type for its kind (e.g. a numeric title, or points given as a
	// string instead of an array). The compiler silently drops wrong-typed values,
	// so without this finding the content vanishes behind a green validate gate.
	CodeSemanticFieldType Code = "SEMANTIC_FIELD_TYPE"
	// CodeChartSeriesLengthMismatch flags a chart series carrying a different
	// number of values than the chart has categories. The renderer draws the
	// values it has and leaves the remaining categories empty, so a truncated
	// array — the most likely hand-authoring slip — would otherwise ship as a
	// confidently wrong chart (go-slide-creator-pcrp).
	CodeChartSeriesLengthMismatch Code = "CHART_SERIES_LENGTH_MISMATCH"
	// CodeChartScopedPlanObservations flags observations outside a named quarter plan.
	CodeChartScopedPlanObservations Code = "CHART_SCOPED_PLAN_OBSERVATIONS"
	// CodeChartValueNotNumeric flags a chart value that is not a number: a
	// quoted figure ("10"), a null, or an object. The chart then renders as an
	// empty plot with a format-error label (go-slide-creator-pcrp).
	CodeChartValueNotNumeric Code = "CHART_VALUE_NOT_NUMERIC"
	// CodeSemanticBridgeTotalMismatch flags a bridge whose explicit total
	// column contradicts the running sum of the columns before it (Start 100,
	// delta -10, End 999). The waterfall draws the authored total, so the walk
	// is visibly wrong (go-slide-creator-csclk.47).
	CodeSemanticBridgeTotalMismatch Code = "SEMANTIC_BRIDGE_TOTAL_MISMATCH"
	// CodeSemanticComparisonMarkerPolarity flags ticks on the left when the right column is highlighted.
	CodeSemanticComparisonMarkerPolarity Code = "SEMANTIC_COMPARISON_MARKER_POLARITY"

	// CodeSemanticPatternNotAvailable flags a slide's pattern / layout override
	// that names something the kind cannot compile to. The override is a no-op
	// — the compiler keeps its own choice — and before this code said so the
	// deck validated clean and an agent's variation attempt vanished
	// (go-slide-creator-u5az).
	CodeSemanticPatternNotAvailable Code = "SEMANTIC_PATTERN_NOT_AVAILABLE"
	// CodeSemanticReferenceUnresolved flags a slide field that refers to another
	// part of the same slide by name or index — an option matrix's recommended
	// option or decisive criterion, an agenda's current section — and matches
	// nothing. The highlight or marker silently vanished before this code.
	CodeSemanticReferenceUnresolved Code = "SEMANTIC_REFERENCE_UNRESOLVED"
	// CodeSemanticRecommendationOutscored flags an option matrix whose
	// recommended option scores below another option on the matrix's own
	// numeric scale (Harvey or RAG), so the slide argues against its own ask
	// (go-slide-creator-n83ml).
	CodeSemanticRecommendationOutscored Code = "SEMANTIC_RECOMMENDATION_OUTSCORED"
	// CodeSemanticImageMissing flags an image_case with no image, even with a
	// deliberate placeholder label: the slide would ship a dashed placeholder
	// box where the picture belongs (go-slide-creator-zj4yq).
	CodeSemanticImageMissing Code = "SEMANTIC_IMAGE_MISSING"
	// CodeSemanticLayoutRoute is the info finding saying which route a slide
	// of a layout-bindable kind took: a template layout, or the pattern
	// (go-slide-creator-w5h5k).
	CodeSemanticLayoutRoute Code = "SEMANTIC_LAYOUT_ROUTE"
	// CodeSemanticExhibitAvailable is the info finding saying a table or list
	// has the structure of a kind that draws it, with the slide as fix.params.
	CodeSemanticExhibitAvailable Code = "SEMANTIC_EXHIBIT_AVAILABLE"
	// CodeSemanticSplitAvailable is the info finding saying a slide's content
	// proves one message with two views, with the regions slide as fix.params
	// (go-slide-creator-lfvmz).
	CodeSemanticSplitAvailable Code = "SEMANTIC_SPLIT_AVAILABLE"
	// CodeSemanticReferenceLineAvailable is the info finding saying a
	// chart_insight names a benchmark or target figure in its text that the
	// chart does not draw, with the annotation as fix.params.value
	// (go-slide-creator-pe5c2).
	CodeSemanticReferenceLineAvailable Code = "SEMANTIC_REFERENCE_LINE_AVAILABLE"
	// CodeSemanticTitleCount is the info finding saying a count word in a
	// title differs from the length of the slide list it names.
	CodeSemanticTitleCount Code = "SEMANTIC_TITLE_COUNT"
	// CodeSemanticClaimMismatch is the info finding saying a figure cited in a
	// title, takeaway or insight disagrees with the exhibit data beside it or a
	// labelled figure elsewhere in the deck (go-slide-creator-atrj6).
	CodeSemanticClaimMismatch Code = "SEMANTIC_CLAIM_MISMATCH"
	// Deck-rhythm advisories — emitted by internal/semantic rhythm analysis over
	// the normalized DeckIR (not per-slide authoring rules). They flag monotony
	// and missing narrative structure before a deck is rendered.
	// CONTINUATION_SPLIT flags a continued exhibit ("(1/2)", "(2/2)") with
	// another slide between its parts (go-slide-creator-xy51l).
	CodeSemanticRhythmMonotony          Code = "SEMANTIC_RHYTHM_MONOTONY"
	CodeSemanticRhythmDensity           Code = "SEMANTIC_RHYTHM_DENSITY"
	CodeSemanticRhythmSectioning        Code = "SEMANTIC_RHYTHM_SECTIONING"
	CodeSemanticRhythmSynthesis         Code = "SEMANTIC_RHYTHM_SYNTHESIS"
	CodeSemanticRhythmContinuationSplit Code = "SEMANTIC_RHYTHM_CONTINUATION_SPLIT"
	// THIN_SLIDES advises merging adjacent thin slides that make one idea
	// (go-slide-creator-nbnb0).
	CodeSemanticRhythmThinSlides      Code = "SEMANTIC_RHYTHM_THIN_SLIDES"
	CodeSemanticEvidenceVisualMissing Code = "SEMANTIC_EVIDENCE_VISUAL_MISSING"
	CodeSemanticVisualFamilyNarrow    Code = "SEMANTIC_VISUAL_FAMILY_NARROW"
	// CodeSemanticLayoutBreadthNarrow is the info finding saying a deck rests
	// on one or two template layouts while the template has several unused
	// ones that fit its slides (go-slide-creator-nkp17).
	CodeSemanticLayoutBreadthNarrow     Code = "SEMANTIC_LAYOUT_BREADTH_NARROW"
	CodeSemanticRequiredLayoutUnknown   Code = "SEMANTIC_REQUIRED_LAYOUT_UNKNOWN"
	CodeSemanticRequiredLayoutDuplicate Code = "SEMANTIC_REQUIRED_LAYOUT_DUPLICATE"
	CodeSemanticRequiredLayoutMissing   Code = "SEMANTIC_REQUIRED_LAYOUT_MISSING"
)

// Internal family — unexpected server-side failures.
const (
	CodeInternal Code = "INTERNAL"
)

// AllCodes returns the complete list of declared error codes. Used by tests
// to verify no undeclared codes are emitted at runtime.
func AllCodes() []Code {
	return []Code{
		// Input
		CodeMissingParameter,
		CodeInvalidParameter,
		CodeUnknownParameter,
		CodeInvalidGrid,
		CodeInvalidJSON,
		CodeInvalidKey,
		CodeInvalidSlide,
		CodeInvalidSlideIndex,
		CodeInvalidPath,
		CodeAmbiguousInput,
		CodeUnsupported,
		CodeIdempotencyConflict,
		// Template
		CodeTemplateNotFound,
		CodeTemplateError,
		CodeTemplateCheckWarning,
		CodeTemplatesDir,
		CodeTemplatesDirMissing,
		CodeDefaultTemplateMissing,
		CodeTemplateMetadataParse,
		CodeTemplateMetadataVersion,
		CodeTemplateAspectRatioInvalid,
		CodeTemplateLayoutHintInvalid,
		CodeTemplateGridInvalid,
		CodeTemplateSectionNumberNaming,
		CodeTemplateLayoutmapStale,
		CodeTemplateCanvasRescaled,
		// Resource
		CodeFileNotFound,
		CodeStyleNotFound,
		CodeUnknownTableStyleID,
		CodeUnknownThemeColor,
		CodeUnknownPattern,
		CodeUnknownEnum,
		CodeIconPath,
		CodeIconNotFound,
		CodeIconPathExtInvalid,
		CodeIconPathTraversal,
		CodeIconPathSymlinkEscape,
		CodeIconAmbiguous,
		CodeIconMissing,
		CodeIconList,
		CodeIconBundledNameUnknown,
		CodeIconFillIgnoredInline,
		CodeImagePath,
		CodeBackgroundImagePath,
		CodeAssetPathEnvUnset,
		CodeAssetTooLarge,
		CodeURLFetchFailed,
		CodeURLResolverInit,
		CodeSVGInvalidRoot,
		CodeSVGUnsafeXML,
		CodeSVGParseError,
		// Render
		CodeGenerationFailed,
		CodeReadFailed,
		CodeRenderFailed,
		CodeCancelled,
		CodeLibreOfficeUnavailable,
		CodeImageMagickUnavailable,
		CodeLibreOfficeTimeout,
		CodeImageMagickTimeout,
		CodeOutputDir,
		CodePatternError,
		CodeStrictFit,
		CodeValidationFailed,
		CodeOutputValidationError,
		CodeOverlayFailed,
		// Settings
		CodeSettingsError,
		CodeSettingsWriteDisabled,
		// Inspect
		CodeInvalidImage,
		CodeInspectDisabled,
		CodeVisionTimeout,
		CodeVisionInspectionFailed,
		CodeHeuristicInspectionFailed,
		// Semantic
		CodeSemanticRequired,
		CodeSemanticUnknownKind,
		CodeSemanticUnknownField,
		CodeSemanticUnknownArchetype,
		CodeSemanticTakeawayPlacement,
		CodeSemanticTakeawayPlacementFallback,
		CodeSemanticTakeawayRepetitive,
		CodeSemanticDensity,
		CodeSemanticPatternDegraded,
		CodeSemanticWeakContent,
		CodeSemanticDuplicateCallout,
		CodeSemanticFieldType,
		CodeChartSeriesLengthMismatch,
		CodeChartScopedPlanObservations,
		CodeChartValueNotNumeric,
		CodeSemanticBridgeTotalMismatch,
		CodeSemanticPatternNotAvailable,
		CodeSemanticComparisonMarkerPolarity,
		CodeSemanticReferenceUnresolved,
		CodeSemanticRecommendationOutscored,
		CodeSemanticImageMissing,
		CodeSemanticLayoutRoute,
		CodeSemanticExhibitAvailable,
		CodeSemanticSplitAvailable,
		CodeSemanticReferenceLineAvailable,
		CodeSemanticTitleCount,
		CodeSemanticClaimMismatch,
		CodeSemanticRhythmMonotony,
		CodeSemanticRhythmDensity,
		CodeSemanticRhythmSectioning,
		CodeSemanticRhythmSynthesis,
		CodeSemanticRhythmContinuationSplit,
		CodeSemanticRhythmThinSlides,
		CodeSemanticEvidenceVisualMissing,
		CodeSemanticVisualFamilyNarrow,
		CodeSemanticLayoutBreadthNarrow,
		CodeSemanticRequiredLayoutUnknown,
		CodeSemanticRequiredLayoutDuplicate,
		CodeSemanticRequiredLayoutMissing,
		// Internal
		CodeInternal,
	}
}
