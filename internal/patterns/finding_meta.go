package patterns

import "sort"

// FindingMeta is the agent-facing description of a single finding code. It
// answers, for one code, what an agent needs to fix the underlying problem
// in one extra tool call: a one-line summary, the severity action, when the
// engine emits it, ranked remediation steps, illustrative before/after
// snippets, and related codes the agent should consider together.
//
// The registry below is the single source of truth for these descriptions.
// TestFindingMetaCoversAllCodes asserts that every code emitted by the
// engine has an entry, so the data cannot silently drift away from the
// codes in errors.go.
type FindingMeta struct {
	Code             string   `json:"code"`
	Summary          string   `json:"summary"`
	Severity         string   `json:"severity"`
	WhenEmitted      string   `json:"when_emitted"`
	RemediationSteps []string `json:"remediation_steps"`
	ExampleBefore    string   `json:"example_before,omitempty"`
	ExampleAfter     string   `json:"example_after,omitempty"`
	RelatedCodes     []string `json:"related_codes,omitempty"`
}

// GetFindingMeta returns the FindingMeta for the given code, or (nil, false)
// when no entry exists. Callers that need to suggest alternatives can use
// AllFindingMetaCodes() to enumerate the known codes.
func GetFindingMeta(code string) (*FindingMeta, bool) {
	m, ok := findingMetaRegistry[code]
	if !ok {
		return nil, false
	}
	// Return a copy to keep the registry immutable from caller mutations.
	out := m
	return &out, true
}

// AllFindingMetaCodes returns the sorted list of codes that have metadata.
// Used by describe_finding to advertise the allowed code vocabulary on the
// unknown-code error path.
func AllFindingMetaCodes() []string {
	out := make([]string, 0, len(findingMetaRegistry))
	for code := range findingMetaRegistry {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

// findingMetaRegistry holds the metadata for every finding code the engine
// emits. Entries are grouped by category for readability. When a new code is
// added in errors.go or anywhere else, add an entry here too — the drift
// test will fail otherwise.
// findingMetas lists the metadata for every finding code the engine emits, in
// one slice keyed by each entry's own Code, so a code is typed once.
var findingMetas = []FindingMeta{
	// ---- Input validation codes (emitted by pattern.Validate / value unmarshalling) ----

	{
		Code:        ErrCodeRequired,
		Summary:     "A required field is missing from the value object.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate detects a missing required field on the values object.",
		RemediationSteps: []string{
			"Supply a value for the field at the reported path.",
			"Run show_pattern <name> to see which fields are required for the pattern.",
		},
		ExampleBefore: `{"pattern":{"name":"kpi-3up","values":[{"big":"$1.2M"},{"big":"94%","small":"Retention"},{"big":"38","small":"Markets"}]}}  // missing required "small"`,
		ExampleAfter:  `{"pattern":{"name":"kpi-3up","values":[{"big":"$1.2M","small":"ARR"},{"big":"94%","small":"Retention"},{"big":"38","small":"Markets"}]}}`,
		RelatedCodes:  []string{ErrCodeEmptyValue, ErrCodeInvalidShape},
	},
	{
		Code:        ErrCodeMaxLength,
		Summary:     "A string value exceeds the pattern's maxLength budget.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate measures a string length against the pattern's per-field char budget and finds it exceeds maxLength.",
		RemediationSteps: []string{
			"Shorten the text at the reported path to fit within maxLength.",
			"Consult show_pattern <name> for the field's max_length (or text_budget_guide).",
		},
		ExampleBefore: `{"label":"This pattern card label is way too long for the available cell width"}`,
		ExampleAfter:  `{"label":"Card label"}`,
		RelatedCodes:  []string{ErrCodeBodyTooLong, ErrCodeHeadlineTooLong},
	},
	{
		Code:        ErrCodeOutOfRange,
		Summary:     "A numeric value is outside the pattern's allowed [min,max] range.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate finds an integer field whose value falls outside the documented bounds for that field.",
		RemediationSteps: []string{
			"Replace the value at the reported path with a value inside [min,max] from the message.",
			"For cell_overrides keys, ensure the index references an existing cell.",
		},
		RelatedCodes: []string{ErrCodeCountMismatch, ErrCodeMaxItems, ErrCodeMinItems},
	},
	{
		Code:        ErrCodeCountMismatch,
		Summary:     "A list has a different number of items than the pattern requires.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate counts a fixed-arity list and finds the wrong number of items (e.g., bmc-canvas requires exactly 9 cells).",
		RemediationSteps: []string{
			"Resize the list at the reported path to the exact item count noted in the message.",
			"If a different count is intended, swap to a different pattern via recommend_pattern.",
		},
		RelatedCodes: []string{ErrCodeMinItems, ErrCodeMaxItems, ErrCodeWrongPattern},
	},
	{
		Code:        ErrCodeUnknownKey,
		Summary:     "A cell_overrides or values object contains an unknown key.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate (or strict unknown-key checking) finds a key not in the pattern's schema.",
		RemediationSteps: []string{
			"Remove the unknown key at the reported path.",
			"Check the message for the allowed key list; pick the closest legal key or drop the field.",
		},
		RelatedCodes: []string{ErrCodeInvalidShape},
	},
	{
		Code:        ErrCodeMinItems,
		Summary:     "A list has fewer items than the pattern's minimum.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate detects a list shorter than the documented minimum (e.g., kpi-3up requires 3 kpis).",
		RemediationSteps: []string{
			"Append items at the reported path until the list reaches the minimum count.",
			"If the content does not justify the minimum, swap to a smaller pattern via recommend_pattern.",
		},
		RelatedCodes: []string{ErrCodeCountMismatch, ErrCodePatternUnderfilled},
	},
	{
		Code:        ErrCodeMaxItems,
		Summary:     "A list has more items than the pattern's maximum.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate detects a list longer than the documented maximum (e.g., card-grid caps cells at 8).",
		RemediationSteps: []string{
			"Trim items at the reported path to the documented maximum.",
			"If the content needs more items, split across two slides or swap to a denser pattern.",
		},
		RelatedCodes: []string{ErrCodeCountMismatch, ErrCodePatternOvercrowded},
	},
	{
		Code:        ErrCodeEmptyValue,
		Summary:     "A required value is present but empty (empty string or whitespace).",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate detects a required field that is an empty/whitespace-only string.",
		RemediationSteps: []string{
			"Supply non-empty content at the reported path.",
			"If the field is genuinely optional, remove it; otherwise replace whitespace with real text.",
		},
		RelatedCodes: []string{ErrCodeRequired},
	},
	{
		Code:        ErrCodeHexFillNonBrand,
		Summary:     "A shape's hex fill color is outside the template's brand allowlist.",
		Severity:    "review",
		WhenEmitted: "Validation finds a `#RRGGBB` shape fill that does not match a theme color or brand-approved palette entry.",
		RemediationSteps: []string{
			"Replace the hex color with a semantic scheme name (accent1..accent6, lt1/dk1, lt2/dk2).",
			"Or add the hex to the template's brand allowlist via register_template_setting.",
		},
		RelatedCodes: []string{ErrCodeMixedFillScheme, ErrCodeAccentOverload},
	},
	{
		Code:        ErrCodeUnknownLayoutID,
		Summary:     "A slide references a layout_id that the template does not define.",
		Severity:    "refuse",
		WhenEmitted: "Validation cannot find the slide's `layout_id` in the resolved template's `canonical_layout_ids`.",
		RemediationSteps: []string{
			"Call list_templates to discover the template's canonical_layout_ids.",
			"Set slide.layout_id to one of the listed values.",
		},
		RelatedCodes: []string{ErrCodePlaceholderNotFound},
	},
	{
		Code:        ErrCodeCalloutUnsupported,
		Summary:     "A pattern's callout band was used on a pattern that does not support it.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate sees `pattern.callout` populated on a pattern whose taxonomy does not list callout support.",
		RemediationSteps: []string{
			"Remove the callout from the pattern values.",
			"Or switch to one of the patterns listed in the fix params (e.g., card-grid, comparison-2col).",
		},
	},
	{
		Code:        ErrCodeUnknownEnum,
		Summary:     "An enum field received a value outside the allowed set.",
		Severity:    "refuse",
		WhenEmitted: "Validation receives a string for an enum-typed field that does not match any allowed value.",
		RemediationSteps: []string{
			"Use one of the values listed in the fix.params.allowed array.",
			"Inspect get_capabilities vocabularies for the canonical enum set.",
		},
	},
	{
		Code:        ErrCodePlaceholderNotFound,
		Summary:     "A content item references a placeholder_id that the layout does not declare.",
		Severity:    "refuse",
		WhenEmitted: "Validation cannot match `content[].placeholder_id` to any placeholder on the slide's resolved layout.",
		RemediationSteps: []string{
			"Pick a placeholder_id from the layout — see list_templates → layout_summaries.",
			"Use portable aliases (title, subtitle, body, body_2) when possible.",
		},
		RelatedCodes: []string{ErrCodePlaceholderRemapped},
	},
	{
		Code:        ErrCodeUnknownTableStyleID,
		Summary:     "A table references a style_id the template does not define.",
		Severity:    "refuse",
		WhenEmitted: "Validation cannot find the requested style_id in the template's table_styles registry.",
		RemediationSteps: []string{
			"Pick a style_id from list_templates → table_styles for the chosen template.",
			"Or drop the style_id field to fall back to the template default.",
		},
	},
	{
		Code:        ErrCodeWrongPattern,
		Summary:     "The content's shape matches a different pattern than the one chosen.",
		Severity:    "refuse",
		WhenEmitted: "Pattern.Validate detects a content shape (e.g., item count) that fits another pattern better — the fix suggests swap targets.",
		RemediationSteps: []string{
			"Use recommend_pattern with the actual item count to confirm an alternative.",
			"Apply the suggested field_mapping from fix.params.suggested to remap fields.",
			"Or restructure the content to match the original pattern's contract.",
		},
		RelatedCodes: []string{ErrCodePatternOvercrowded, ErrCodePatternUnderfilled},
	},
	{
		Code:        ErrCodePatternUnknownField,
		Summary:     "A key in a pattern's values / overrides is never read, so its content is dropped.",
		Severity:    "refuse",
		WhenEmitted: "Pattern input inspection decodes values with the pattern's own decoder and finds text the caller wrote that is absent from the decoded value — a misnamed field (members[].title where the pattern reads role) or a wrapper key. Tolerated aliases survive the decode and are never reported.",
		RemediationSteps: []string{
			"Rename the key at the reported path to fix.params.did_you_mean.",
			"When no rename is suggested, pick a key from fix.params.allowed or show_pattern <name>.",
			"Or remove the key if the content belongs somewhere else on the slide.",
		},
		ExampleBefore: `{"members":[{"name":"Dana","title":"VP Finance"}]}`,
		ExampleAfter:  `{"members":[{"name":"Dana","role":"VP Finance"}]}`,
		RelatedCodes:  []string{ErrCodeInvalidShape, ErrCodeUnknownKey, ErrCodeRequired},
	},
	{
		Code:        ErrCodeTextOverImageUnverified,
		Summary:     "Text may overlap an image whose pixel contrast has not been verified.",
		Severity:    "review",
		WhenEmitted: "A slide sets background.image/url without an overlay, or populated text overlaps an authored native image frame without an opaque text fill. Frame overlap is conservative: contain may leave whitespace. At generation, text over a readable raster picture is judged against the pixels under it (the ink is chosen from the template palette) and, when no single ink reads across them, a translucent theme-colour panel is added under the text (reported as info, with fix.params.scrim_color and scrim_alpha); only a picture no panel calms is reported as a warning (shrink_or_split).",
		RemediationSteps: []string{
			"Inspect the current rendered slide at readable resolution; check actual pixels under every affected text region.",
			"For required diagrams/screenshots, prefer separate text and image regions. Do not dim or cover required source labels with a scrim.",
			"For background photos, an overlay may help, but its color/alpha alone does not prove composite contrast. Re-render and inspect it.",
			"Use contrast_check: false only after verifying image contrast; it suppresses checks, not the underlying risk.",
		},
		ExampleBefore: `{"background":{"image":"hero.jpg"}}`,
		ExampleAfter:  `{"background":{"image":"hero.jpg","overlay":{"color":"dk1","alpha":0.45}}}`,
		RelatedCodes:  []string{ErrCodeContrastPredicted},
	},
	{
		Code:        ErrCodeFontSubstitutedInPreview,
		Summary:     "A template font is not installed for the preview renderer; previews show a stand-in face, PowerPoint shows the real one.",
		Severity:    "review",
		WhenEmitted: "Once per deck, when a typeface of the template (a theme font or the face of a layout placeholder) is not installed on the host that renders the previews (render_deck_thumbnails, LibreOffice). The finding names up to three such fonts and the face the preview uses. It describes the preview only: the .pptx names the real font, so PowerPoint shows it. It never costs score points.",
		RemediationSteps: []string{
			"Do not treat the different face in a preview as a defect of the deck, and do not edit the template or the text because of it.",
			"Titles or body lines that wrap differently in the preview than in PowerPoint are the one visible effect: leave a little room on tight lines.",
			"To get faithful previews, install the font (json2pptx fonts, JSON2PPTX_FONT_DIRS or fonts.dirs) or map it to an installed face with font_map.",
		},
	},
	{
		Code:        ErrCodeImageAssetUnavailable,
		Summary:     "An authored picture could not be embedded, so its frame renders empty.",
		Severity:    "refuse",
		WhenEmitted: "Generation cannot embed an authored image — a pattern image (image_case, image-text-split, team-bios photo, …), a shape_grid image cell at any nesting depth, a content image_value, or a slide background image — because the file is missing, outside the allowed image roots, unreadable, or its bytes are not a recognisable image. The path names the authored field. It blocks deterministic_ready and the quality gate: a deck missing a required asset must not be approved.",
		RemediationSteps: []string{
			"Fix the file at the reported path: supply an existing PNG/JPEG/GIF/SVG/BMP/TIFF/WebP file (relative paths resolve against base_dir) or an http(s) url the server can fetch.",
			"If the picture is not available yet, remove the image field so the pattern renders its explicit placeholder frame instead of a silently empty one.",
			"Re-render and confirm the finding is gone before submitting a visual review.",
		},
		ExampleBefore: `{"image":{"path":"screens/missing.png"}}`,
		ExampleAfter:  `{"image":{"path":"screens/dashboard.png","alt":"Q3 dashboard"}}`,
		RelatedCodes:  []string{ErrCodeTextOverImageUnverified},
	},
	{
		Code:        ErrCodePlaceholderImage,
		Summary:     "A picture is the engine's placeholder stand-in, not a real image.",
		Severity:    "refuse",
		WhenEmitted: "Raw preflight (validate -fit-report, validate_input) or generation finds a picture whose path is \"placeholder:<name>\" (for example placeholder:photo) in a picture placeholder, a content image_value, a DeckSpec image field, a layout_page picture slot or a shape_grid image cell. The engine draws a neutral wireframe picture in the template's lt2 / dk2 colours at the exact size of the box (no crop, no network). It blocks deterministic_ready and the quality gate: a deck that still holds one is a draft.",
		RemediationSteps: []string{
			"Replace the placeholder with a real image: a file path, an https url or a <pack>:<name> reference from list_assets.",
			"Size the real picture to the box aspect ratio that examine_template reports for the picture placeholder, so cover does not crop it (IMAGE_HEAVY_CROP).",
			"Re-render and confirm the finding is gone before submitting a visual review.",
		},
		ExampleBefore: `{"image":"placeholder:photo"}`,
		ExampleAfter:  `{"image":{"path":"screens/dashboard.png","alt":"Q3 dashboard"}}`,
		RelatedCodes:  []string{ErrCodeImageAssetUnavailable, ErrCodeImageHeavyCrop},
	},
	{
		Code:        ErrCodeImageHeavyCrop,
		Summary:     "A cover-fit picture discards more than 30% of its width or height to fill its frame.",
		Severity:    "review",
		WhenEmitted: "Render-time placement of a content image_value with fit cover (explicit, or the default in a picture placeholder) whose frame aspect differs so much from the image that more than 30% of one axis is cropped away. fix.params.discarded_pct reports the share lost. Images in body/content placeholders with no fit are placed whole (contain, top-left anchored) and never trigger it.",
		RemediationSteps: []string{
			"Set image_value.fit to \"contain\" to keep the whole picture.",
			"Or supply a crop of the image whose aspect matches the frame, or pick a layout whose picture frame matches the photo's orientation.",
		},
		ExampleBefore: `{"type":"image","image_value":{"path":"portrait.jpg","fit":"cover"}}`,
		ExampleAfter:  `{"type":"image","image_value":{"path":"portrait.jpg","fit":"contain"}}`,
		RelatedCodes:  []string{ErrCodeTextOverImageUnverified},
	},
	{
		Code:        ErrCodePlaceholderUnfilled,
		Summary:     "A picture, chart, table or media slot of the chosen layout has no content and was dropped, leaving a hole in the slide.",
		Severity:    "review",
		WhenEmitted: "Generation finds a placeholder of type pic, chart, tbl, media, clipArt or dgm on the slide's layout that no content item fills (for example one image supplied for a two-picture layout). The slot is removed so the layout's prompt text (\"Click icon to add picture\") never ships. One finding per slide and slot kind: fix.params names the placeholder(s), the type, unfilled / slots counts and area_pct; with a sibling layout that has no such slot the fix is swap_layout. Also projected at validate time from the layout's slots.",
		RemediationSteps: []string{
			"Supply content for the slot (an image_value for a picture slot, a chart or table for the matching one).",
			"Or choose a layout with exactly as many picture / chart / table slots as you have content.",
		},
		RelatedCodes: []string{ErrCodeImageHeavyCrop},
	},
	{
		Code:        ErrCodeStickerDropped,
		Summary:     "The slide's sticker was omitted because the layout has no room for it above the title.",
		Severity:    "review",
		WhenEmitted: "Generation finds that the slide's sticker (a short status tag drawn above the title) does not fit between the layout's title and the template's safe area, for example a title that starts at the top edge. The sticker is left out and the deck renders; fix.params.path names the field to remove.",
		RemediationSteps: []string{
			"Remove the slide's sticker, or put the status in the title or eyebrow.",
			"Or choose a layout whose title leaves room above it.",
		},
		RelatedCodes: []string{ErrCodePlaceholderUnfilled},
	},
	{
		Code:        ErrCodeOverlayTargetCropped,
		Summary:     "An overlay endpoint targets a source-image point the picture's crop trims away, so its leader was omitted.",
		Severity:    "review",
		WhenEmitted: "Render-time resolution of a slide overlay whose from / to uses anchor_image on a shape_grid image cell, when the cover crop of that cell's frame hides the target. An arrow or line is omitted, a callout keeps its label (wording unchanged) without a leader, and a badge is placed at the nearest visible picture edge — never silently pointed at another region. fix.params.visible_x / visible_y give the source interval the frame shows.",
		RemediationSteps: []string{
			"Set the image cell's image.fit to \"contain\" so the whole picture (and every target) stays visible.",
			"Or give the image cell a frame closer to the picture's aspect (image.fit \"cover\" in a cell of matching shape), or move the target inside the reported visible interval.",
		},
		ExampleBefore: `{"kind":"callout","text":"1 Delayed queue","from":{"x":70,"y":30},"to":{"anchor_image":{"row":0,"col":0,"x":0.08,"y":0.4}}}`,
		ExampleAfter:  `{"image":{"path":"screens/queue.png","fit":"contain"}}`,
		RelatedCodes:  []string{ErrCodeImageHeavyCrop},
	},
	{
		Code:        ErrCodeChromeOverImage,
		Summary:     "Footer text / page number / date were omitted on a slide where a picture covers the footer band.",
		Severity:    "info",
		WhenEmitted: "Generation finds an inserted picture (content image_value) whose frame intersects the footer chrome band — typically a full-bleed picture layout. It samples the photo's pixels under the footer slots: chrome whose ink (the layout's own footer colour, else a theme text colour) clears WCAG AA against them is drawn and no finding is emitted. Only when no ink does, or the picture's pixels cannot be read (an SVG, a grid image the sampler cannot map), the chrome is dropped on that slide (like title and closing slides) instead of being drawn illegibly.",
		RemediationSteps: []string{
			"Accept the omission for a busy full-bleed photo slide, or use a layout whose picture frame stops above the footer band if the page number must show, or a photo that is calmer (or darker / lighter) under the footer.",
		},
		RelatedCodes: []string{ErrCodeTextOverImageUnverified},
	},
	{
		Code:        ErrCodeLayoutTextDuplicated,
		Summary:     "Authored text repeats a static text the slide's layout already prints, so the slide shows it twice.",
		Severity:    "info",
		WhenEmitted: "Generation finds a text content block whose normalised text (case and whitespace folded) equals a non-placeholder text shape of the slide's layout or of the master the layout shows: a closing layout that prints the company web address, a brand mark beside the footer. The block is drawn anyway; clear the field to show the text once. The same equality on footer.left_text is resolved without a finding: the footer line is not drawn a second time. A title-slide byline that states a date the cover layout already prints (\"March 2026\" baked into the artwork) is resolved by leaving that date out of the byline, with this finding (fix.params.path is the slide's byline, text the date).",
		RemediationSteps: []string{
			"Clear the content block (fix.params.placeholder_id) so the layout's own text is the only copy.",
			"Or keep the block and choose a layout that does not print the same words.",
		},
		RelatedCodes: []string{ErrCodeContentDropped},
	},
	{
		Code:        ErrCodeChromeTruncated,
		Summary:     "The left footer line is wider than the template's footer slot, so a segment was dropped or the line was cut.",
		Severity:    "review",
		WhenEmitted: "Pre-flight and generation measure the composed left footer line (chrome confidentiality / project_code / client_name / footer_date, footer.left_text and any section crumb) at the 8pt footer floor against the footer slot of every slide that carries it. When a slide's line does not fit, the engine drops project_code, then footer_date, on every slide that shares that footer slot, and re-measures; only a line that still does not fit is cut with an ellipsis. One deck-level finding per outcome (usually one) reports which happened: fix.params.dropped lists the dropped fields, truncated is true when an ellipsis remains, max_chars is how many characters of the full line fit, line_chars its length and slides the 1-based slides that share the slot.",
		RemediationSteps: []string{
			"Shorten the footer fields until the line is at most fix.params.max_chars characters, and every field renders again.",
			"Or choose what goes yourself: remove the field you can spare (chrome.project_code, chrome.footer_date, chrome.section_crumb) instead of the engine's default order.",
			"Accept the drop when the dropped field also appears elsewhere (the project name on the title slide).",
		},
		ExampleBefore: `"chrome":{"confidentiality":"Confidential","project_code":"Falcon","client_name":"Meridian Capital Partners","footer_date":"October 2026"}  // 72 characters, the slot holds 55`,
		ExampleAfter:  `"chrome":{"confidentiality":"Confidential","client_name":"Meridian Capital Partners","footer_date":"October 2026"}`,
		RelatedCodes:  []string{ErrCodeChromeOverImage, ErrCodeChromeBandNoFit},
	},
	{
		Code:        ErrCodeSubtitleWraps,
		Summary:     "A title-slide or closing subtitle wraps onto a second line even at the title's width.",
		Severity:    "info",
		WhenEmitted: "Generation widens a title / closing subtitle placeholder that is narrower than the title to the title's width, keeps date tokens together with non-breaking spaces, and the measured subtitle still needs more than one line.",
		RemediationSteps: []string{
			"Shorten the subtitle to one line (a dateline such as \"Steering committee | 1 October 2026\").",
		},
		RelatedCodes: []string{ErrCodeTitleWraps},
	},
	{
		Code:        ErrCodeCoverBylineNotPlaced,
		Summary:     "A title-slide byline was dropped, or left overprinting the subtitle, because the layout has no clear room for it.",
		Severity:    "review",
		WhenEmitted: "Generation places the slide's byline in the layout's byline slot or in a text box under the subtitle. It reports this code when there is no room under the subtitle (fix.params.cause no_room_below_subtitle), when the text box would overprint another text placeholder of the layout (overprints_sibling), or when the layout's byline slot sits under a wrapped subtitle and has no room to move (overprints_subtitle; the byline is kept in place). The first two drop the byline.",
		RemediationSteps: []string{
			"Shorten the subtitle so the byline fits below it, or put the byline text into the subtitle.",
			"Or choose a title layout with a byline slot or more room under the subtitle.",
		},
		RelatedCodes: []string{ErrCodeSubtitleWraps, ErrCodeLayoutTextDuplicated},
	},
	{
		Code:        ErrCodeComparisonPreferPattern,
		Summary:     "A slide_type comparison slide renders as two plain bullet columns; comparison-2col or before-after give a designed comparison.",
		Severity:    "info",
		WhenEmitted: "Preflight finds a slide with slide_type \"comparison\". It renders on the template's Two Content layout with the first bullet of body and body_2 promoted to a bold column header — no divider, no verdict row. The named patterns draw headers, rows and an optional connector or verdict.",
		RemediationSteps: []string{
			"Re-author the slide as layout_id blank-title with pattern comparison-2col (options side by side) or before-after (a change of state).",
			"Keep slide_type comparison only for a quick two-list contrast; open each column with the option name.",
		},
		RelatedCodes: []string{ErrCodePatternContentMismatch},
	},
	{
		Code:        ErrCodeInvalidShape,
		Summary:     "A value has the wrong structural shape (e.g., array where object expected).",
		Severity:    "refuse",
		WhenEmitted: "Pattern input inspection finds a JSON type the pattern cannot read at the reported path (a string where an object belongs, an object wrapping the array values IS), or a pattern's custom UnmarshalJSON rejects a value's shape. The expected shape is named in schema terms — never a Go type — with a copy-ready fix.params.example built from the value you sent, or fix.params.unwrap_key when the payload wraps the array the pattern wants.",
		RemediationSteps: []string{
			"Apply fix.params.example at the reported path, or unwrap fix.params.unwrap_key.",
			"Reshape the value to the expected shape named in the message.",
			"Compare against show_pattern.example_values for a working shape.",
		},
		RelatedCodes: []string{ErrCodePatternUnknownField, ErrCodeUnknownKey},
	},

	// ---- Fit-finding codes (emitted by collectFitFindings / preflight checks) ----

	{
		Code:        ErrCodeFitOverflow,
		Summary:     "Text exceeds the height available to it — in a table cell, a shape_grid cell, or a grid row.",
		Severity:    "shrink_or_split",
		WhenEmitted: "textfit.Calculate reports that a table cell's text would not fit at the resolved font size (headers and data cells), or the shape_grid density pass finds a cell over its character capacity, or a grid row's content exceeds its max_height.",
		RemediationSteps: []string{
			"For data cells: split the table at the suggested row using repair_slide(kind=split_at_row, params.row=<row>).",
			"For headers: shorten the header text via repair_slide(kind=reduce_text, params.max_chars=<budget>).",
			"For a shape_grid cell: apply the finding's fix verbatim — repair_slide(kind=reduce_cell_text, params={cell_path, max_chars}). reduce_text cannot reach grid text and answers with code wrong_kind_for_target and the corrected directive.",
			"For a grid row: trim its cells (each carries its own reduce_cell_text fix) or reshape the grid; the row itself is not a text target.",
		},
		ExampleBefore: `{"pattern":"table","path":"/slides/0/content/0/rows/3/1","code":"fit_overflow","fix":{"kind":"split_at_row","params":{"row":4}}}`,
		ExampleAfter:  `{"slides":[{"content":[{"type":"table","table_value":{"rows":[[..3 rows..]]}}]},{"title":"... (continued)","content":[{"type":"table","table_value":{"rows":[[..rest..]]}}]}]}`,
		RelatedCodes:  []string{ErrCodeDensityExceeded, ErrCodePlaceholderOverflow, ErrCodeTableRowsTruncated},
	},
	{
		Code:        ErrCodeDensityExceeded,
		Summary:     "A table has more cells than the TDR ceiling allows at the resolved font size.",
		Severity:    "shrink_or_split",
		WhenEmitted: "The pre-flight Table Density Ratio check sees a cell count exceeding the per-font-size ceiling (60@18pt, 80@14pt, 100@12pt, 120@10pt).",
		RemediationSteps: []string{
			"Split the table at the suggested row via repair_slide(kind=split_at_row, params.row=<row>).",
			"Or shrink the font size if the template allows.",
			"Or trim columns/rows to bring the cell count under the ceiling.",
		},
		ExampleBefore: `{"code":"density_exceeded","message":"table has 72 cells (8 rows × 9 cols) at 12pt; TDR ceiling is 60"}`,
		ExampleAfter:  `Splitting at row 4 yields two tables with ≤60 cells each.`,
		RelatedCodes:  []string{ErrCodeFitOverflow, ErrCodeTableRowsTruncated, ErrCodeTableFontScaled},
	},
	{
		Code:        ErrCodeStackedTables,
		Summary:     "Two tables are stacked vertically with insufficient gap between them.",
		Severity:    "review",
		WhenEmitted: "Validate/generate fit collection finds two consecutive rows of an authored shape_grid that both hold a table while the grid's row gap is below 4pt.",
		RemediationSteps: []string{
			"Raise the grid's row_gap (or gap) to at least 4pt.",
			"Or merge the two tables into one.",
			"Or move one table to a separate slide.",
		},
		RelatedCodes: []string{ErrCodeDensityExceeded, ErrCodeFitOverflow},
	},
	{
		Code:        ErrCodeDividerTooThin,
		Summary:     "Rows of an authored shape_grid are crushed together or a divider row is too thin.",
		Severity:    "review",
		WhenEmitted: "Validate/generate fit collection finds an authored shape_grid whose row gap is below 3pt, or a row whose explicit height is below 4% of the slide.",
		RemediationSteps: []string{
			"Raise the grid's row_gap (or gap) to at least 3pt.",
			"Or give the thin row at least 4% of the slide height, or drop it if it adds no structure.",
		},
	},
	{
		Code:        ErrCodeMixedFillScheme,
		Summary:     "The slide mixes raw hex fills with semantic scheme color fills.",
		Severity:    "review",
		WhenEmitted: "Validate/generate fit collection finds at least one non-black/white hex fill and at least one semantic scheme fill in the same authored shape_grid, which breaks theme/template overrides.",
		RemediationSteps: []string{
			"Convert hex fills to semantic scheme names (accent1..accent6, lt1, dk1).",
			"Or convert all semantic fills to hex if the slide must lock to a custom palette.",
		},
		RelatedCodes: []string{ErrCodeHexFillNonBrand, ErrCodeAccentOverload},
	},
	{
		Code:        ErrCodePlaceholderOverflow,
		Summary:     "Text in a body/content placeholder overflows its frame even at minimum autofit scale.",
		Severity:    "shrink_or_split",
		WhenEmitted: "Pre-flight finds significant overshoot (>15%), no autofit available, and overflow persists at the minimum font scale.",
		RemediationSteps: []string{
			"Apply repair_slide(kind=reduce_text) to shorten the body text.",
			"Or split the slide content across two slides.",
			"Or change the placeholder's autofit mode to normAutofit so PowerPoint shrinks text.",
		},
		ExampleBefore: `{"pattern":"placeholder","path":"/slides/0/content/body","code":"placeholder_overflow","overflow_ratio":1.42}`,
		ExampleAfter:  `Trim body_value or bullets_value so the measured height fits within the placeholder.`,
		RelatedCodes:  []string{ErrCodeTextOverflow, ErrCodeBodyTooLong, ErrCodeReadabilityTrimmed, ErrCodeNoAutofitOverflow},
	},
	{
		Code:        ErrCodeSlideBoundsOverflow,
		Summary:     "A shape's center falls outside the slide rectangle.",
		Severity:    "shrink_or_split",
		WhenEmitted: "Pre-flight finds a JSON-authored shape whose center coordinate is outside the slide bounds (decorative role shapes are excluded).",
		RemediationSteps: []string{
			"Reposition the shape so its center is inside the slide rectangle.",
			"Or mark it role='decor' if the off-slide placement is intentional.",
		},
		RelatedCodes: []string{ErrCodeFooterCollision},
	},
	{
		Code:        ErrCodeFooterCollision,
		Summary:     "A shape intrudes into the layout's footer-reserved area.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds the bottom edge of a JSON-authored shape inside the layout footer band (only fires when the layout declares a footer placeholder).",
		RemediationSteps: []string{
			"Move or shrink the shape so its bottom edge clears the footer area.",
			"Or swap to a layout without a footer placeholder.",
		},
		RelatedCodes: []string{ErrCodeSlideBoundsOverflow},
	},
	{
		Code:        ErrCodeChromeCollision,
		Summary:     "Authored content overlaps opaque artwork inherited from the template.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a populated content placeholder inside a filled master or layout decoration; rendering reserves tall side artwork but may narrow the content area.",
		RemediationSteps: []string{
			"Choose a layout whose content placeholder clears the artwork.",
			"Or repair the template so its body placeholder does not overlap its own decorative shapes.",
		},
		RelatedCodes: []string{ErrCodeFooterCollision},
	},
	{
		Code:        ErrCodeTitleWraps,
		Summary:     "Title needs more lines than the layout comfortably expects.",
		Severity:    "shrink_or_split",
		WhenEmitted: "Blocks (severity error) when the measured title only fits below the comfort scale of its placeholder; the pre-flight notice for a plain wrap is an info. Pre-flight finds three or more title lines, two lines in a one-line title box, or a measured title that needs a reduced comfort size. Two lines in a roomy box are silent.",
		RemediationSteps: []string{
			"For a fitting section title with preserve_text, inspect the rendered slide and keep the full wording.",
			"If required wording overflows, use a roomier layout or put the full question in the section question field.",
			"Use repair_slide(kind=shorten_title) only when paraphrasing is acceptable.",
		},
		ExampleBefore: `{"code":"title_wraps","message":"title wraps to multiple lines (36pt font, 9.1\" wide placeholder)"}`,
		ExampleAfter:  `Set the title text_value to ≤ ~50 characters.`,
		RelatedCodes:  []string{ErrCodeHeadlineTooLong},
	},
	{
		Code:        ErrCodeSparseLayout,
		Summary:     "Visible slide content covers less than 40% of the resolved grid area.",
		Severity:    "review",
		WhenEmitted: "Pre-flight measures filled cells, non-text visuals, and wrapped text ink against resolved grid bounds; native framework rendering measures diagram text ink against its allocated region. Both emit below 40% coverage.",
		RemediationSteps: []string{
			"Add more content to the grid (more cells, longer text, supporting bullets).",
			"Or swap to a smaller pattern via recommend_pattern with the current item count.",
			"Or set bounds.height to shrink the allocated region.",
			"For a native SWOT, PESTEL, KPI-dashboard or house diagram, add supporting detail or use a shorter diagram region; its sparse finding recommends add_detail_or_resize.",
		},
		RelatedCodes: []string{ErrCodePatternUnderfilled, ErrCodeCellUnderfilled},
	},
	{
		Code:        ErrCodePatternUnderfilled,
		Summary:     "A pattern grid has too few populated slots or too little measured content height.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds the pattern's grid populated below 50% of total slots (e.g., 1 of 3 KPIs), or validate_pattern finds text and visuals filling under 40% of the available height in a multi-cell pattern.",
		RemediationSteps: []string{
			"Add items or detail to make better use of the available space.",
			"Or reduce the pattern height with max_height_pct, or swap to a smaller pattern via recommend_pattern.",
		},
		RelatedCodes: []string{ErrCodeSparseLayout, ErrCodeCellUnderfilled},
	},
	{
		Code:        ErrCodePatternOvercrowded,
		Summary:     "A pattern grid exceeds its recommended maximum cell count.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds the pattern's grid populated above its recommended max (e.g., 12 cards in card-grid where max is 8).",
		RemediationSteps: []string{
			"Apply repair_slide(kind=split_pattern, params.first=<n>) to split across two slides.",
			"Or swap to a denser pattern via recommend_pattern.",
		},
		RelatedCodes: []string{ErrCodeMaxItems, ErrCodeDensityExceeded},
	},
	{
		Code:        ErrCodeCellUnderfilled,
		Summary:     "An authored raw shape grid's text cells use well under their character capacity — reported once per slide, not once per cell.",
		Severity:    "info",
		WhenEmitted: "Pre-flight finds authored raw-grid cells whose wrapped text fills under 35% of their box height (textcapacity measures each paragraph at its own font size) and folds them into ONE finding per slide, listing each in fix.params.cells[]. Named patterns and compose segments use visible-ink under-fill checks instead of expander-owned cell capacity. Metric values and short labels/captions are exempt: a KPI card holding \"$12.4M\" is correct, not underfilled. The finding is informational unless the grid as a whole carries under 30% of its text capacity across 3+ cells, in which case it escalates to review.",
		RemediationSteps: []string{
			"Check fix.params.slide_mostly_empty first — when false this is advisory and a deliberately airy layout is a fine reason to ignore it.",
			"When it is true, add detail to the cells listed in fix.params.cells[], or swap to a pattern with fewer/smaller cells.",
			"fix.params.slide_fill_pct is the grid's overall fill; min_density_pct locates the sparsest cell.",
		},
		RelatedCodes: []string{ErrCodeSparseLayout, ErrCodePatternUnderfilled},
	},
	{
		Code:        ErrCodeTakeawayMissing,
		Summary:     "A slide that argues from data lacks a `takeaway` headline.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a slide with a chart content item, a chart-shaped diagram, or a pattern marked `data_visual` in its taxonomy, whose `slide.takeaway` is empty and whose title is not itself a full-sentence takeaway.",
		RemediationSteps: []string{
			"Add a one-sentence `takeaway` to the slide stating the 'so what' of the data.",
			"Or make the slide title the argument — a six-word-or-longer sentence with a verb suppresses the finding.",
			"Apply via repair_slide(kind=provide_value, params.field='takeaway').",
		},
		ExampleBefore: `{"slides":[{"layout_id":"content","content":[{"type":"chart","chart_value":{...}}]}]}  // takeaway omitted`,
		ExampleAfter:  `{"slides":[{"layout_id":"content","takeaway":"Q4 revenue grew 18% YoY, driven by enterprise.","content":[{"type":"chart","chart_value":{...}}]}]}`,
	},
	{
		Code:        ErrCodeDataWithoutSource,
		Summary:     "A slide shows data (a chart, a table, a KPI or stat pattern) but cites no source.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a slide whose `source` is empty after pattern sources are lifted to the slide and the deck-level default (raw top-level `source`, DeckSpec `meta.source`) is applied, whose charts carry no `footnote`, and which carries a chart content item, a chart-shaped diagram, a native table, a pattern whose taxonomy marks it `data_visual` (chart-insights-split, waterfall-bridge, horizontal-bar-with-callouts, ...), a KPI / stat pattern (kpi-Nup, kpi-inline, stat-hero, hero-detail, metric-list), or a comparison that sets figures against each other (a comparison-2col row with a figure on both sides; a stylish-panels / card-grid with a figure in every column). Title, section and closing slides, and comparisons in words, are exempt. Review weight (5 points); feeds the quality gate's require_sources criterion. The deck renders unchanged.",
		RemediationSteps: []string{
			"Set the slide's `source` (DeckSpec: the slide's `source` field) to the data's origin and base, e.g. \"Company filings; n = 412 enterprises, 2025\". It renders once, 10pt, in the source zone above the footer, left-aligned to the content grid.",
			"A chart-insights-split or stat-hero `values.source` counts too: generation lifts it into the same zone. So does a chart_value `footnote`, which renders at the chart's bottom.",
			"When one data set feeds the whole deck, set the deck-level default once — raw top-level `source`, DeckSpec `meta.source` — and every data slide without its own source renders it.",
			"Apply via repair_slide(kind=provide_value, params.field='source').",
			"If the numbers are illustrative, say so in the source (\"Illustrative\") rather than leaving it empty.",
		},
		ExampleBefore: `{"layout_id":"content","pattern":{"name":"kpi-4up","values":[...]}}  // no source`,
		ExampleAfter:  `{"layout_id":"content","source":"Company filings, FY2025","pattern":{"name":"kpi-4up","values":[...]}}`,
		RelatedCodes:  []string{ErrCodeTakeawayMissing, ErrCodeChromeBandNoFit},
	},
	{
		Code:        ErrCodeChromeBandNoFit,
		Summary:     "The slide's takeaway/source band cannot be placed on its layout without overlapping chrome.",
		Severity:    "review",
		WhenEmitted: "Pre-flight resolves the layout-derived band stack (body column x-range, stacked above the dt/ftr/sldNum footer placeholders) and finds it would climb into the title or leave under 20% of the slide height for the layout's content placeholders. The band is skipped at render instead of overlapping.",
		RemediationSteps: []string{
			"Move the slide to a layout with more vertical room (e.g. One Content instead of a section divider).",
			"Or drop the `source` note, or fold the takeaway into the title / body text.",
		},
		RelatedCodes: []string{ErrCodeTakeawayMissing, ErrCodeFooterCollision},
	},
	{
		Code:        ErrCodeTakeawayBesideNoFit,
		Summary:     "A takeaway asked for beside the exhibit does not fit its side panel, so it is drawn as the band.",
		Severity:    "info",
		WhenEmitted: "A slide sets takeaway_placement \"beside\" and the layout's side panel (the content width the exhibit does not keep) is narrower than a 14pt bold line reads in, or the takeaway would wrap past 7 lines or the content height there. The slide renders with the band under the content instead.",
		RemediationSteps: []string{
			"Shorten the takeaway so it fits the side panel, or",
			"set takeaway_placement to \"band\" (or drop the field) to accept the band and clear the note.",
		},
		RelatedCodes: []string{ErrCodeChromeBandNoFit, ErrCodeBodyTooLong},
	},
	{
		Code:        ErrCodeAccentOverload,
		Summary:     "A slide's shape_grid uses more than two distinct accent hues.",
		Severity:    "review",
		WhenEmitted: "Validate/generate fit collection counts the distinct accent1..accent6 fills on an authored (non-pattern, non-compose) shape_grid and finds three or more.",
		RemediationSteps: []string{
			"Pick one base accent and use cell_accent_mode (alternate/progressive) for within-slide variety.",
			"Reserve a second accent only for paired comparisons (current vs proposed, before vs after).",
		},
		ExampleBefore: `cells use accent1, accent2, accent3, accent4 — 4 distinct hues`,
		ExampleAfter:  `cells all use accent1 with cell_accent_mode='progressive' (tint ladder)`,
		RelatedCodes:  []string{ErrCodeMixedFillScheme, ErrCodeHexFillNonBrand},
	},

	{
		Code:        ErrCodeFilledShapeOutlined,
		Summary:     "An authored shape_grid shape has both an opaque fill and a visible outline.",
		Severity:    "info",
		WhenEmitted: "Validate/generate fit collection walks an authored (non-pattern, non-compose) shape_grid, nested sub-grids included, and finds a shape whose fill is opaque (not \"none\", alpha >= 50) and whose line is not \"none\". One finding per shape, at the shape's line path. Advisory: the shape renders as authored.",
		RemediationSteps: []string{
			"Remove the shape's line (or set it to \"none\"); pattern expanders never outline a filled shape.",
			"Separate neighbouring filled shapes with the grid gap (4–6pt white gutters over a neutral field) or with two neutral tints ({\"color\":\"dk1\",\"lumMod\":4000,\"lumOff\":96000} and lumMod 8000 / lumOff 92000).",
			"Keep strokes for rules only: a 0.5pt row divider, a 1pt header underline, or a whole outline for the one emphasised cell.",
		},
		ExampleBefore: `{"shape":{"geometry":"rect","fill":"lt1","line":{"color":"dk1","width":0.75}}}`,
		ExampleAfter:  `{"shape":{"geometry":"rect","fill":{"color":"dk1","lumMod":4000,"lumOff":96000},"line":"none"}}`,
		RelatedCodes:  []string{ErrCodeAccentOverload, ErrCodeMixedFillScheme},
	},

	{
		Code:        ErrCodeSparseSingleRowFlow,
		Summary:     "A single row of short steps or stops is the slide's only content, so most of the slide stays empty.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a slide-level process-flow (or single-row \"dots\" timeline-horizontal) of 3–6 cells on one row whose average per-cell text is below the sparse threshold (~40 characters). Both patterns size the row to its text — process-flow steps are capped under a third of the content height — so the slide shows one short band of a few words and nothing else. Not emitted for a process-flow on two rows (overrides.rows 2), for a pattern the author placed with bounds / max_height_pct, or for compose segments and nested cell patterns (a second zone shares the slide).",
		RemediationSteps: []string{
			"Swap to numbered-step-strip via recommend_pattern and give each step a detail line — the strip uses the height the bare labels leave empty.",
			"Or swap to process-grid-2row when the steps split into two parallel tracks, or phase-roadmap for dated milestones with descriptions.",
			"Or keep the row and pair it with a second zone (a compose envelope: the flow above, the evidence or detail below). A height cap does not change a content-sized row.",
		},
		ExampleBefore: `{"pattern":{"name":"process-flow","values":{"steps":[{"label":"Plan"},{"label":"Build"},{"label":"Ship"}]}}}`,
		ExampleAfter:  `{"pattern":{"name":"numbered-step-strip","values":{"steps":[{"label":"Plan","body":"…"},{"label":"Build","body":"…"},{"label":"Ship","body":"…"}]}}}`,
		RelatedCodes:  []string{ErrCodeSparseLayout, ErrCodeCellUnderfilled, ErrCodeWrongPattern},
	},

	// ---- Pattern-choice / rendering QA heuristics (J2P-VQA-009) ----

	{
		Code:        ErrCodeFlowDiamondNoContent,
		Summary:     "A standalone process-flow carries a decision diamond but has no supporting zone to explain the branch outcomes.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a slide-level process-flow with at least one step of type \"decision\" (a diamond) and no second content zone. process-flow draws one path through its steps — on one row, or bent onto two rows from seven steps — and no branch, so the yes/no paths a decision implies are not shown. Compose envelopes and nested cell patterns are exempt (a second zone carries the explanation).",
		RemediationSteps: []string{
			"Switch to numbered-step-strip with per-step detail so each decision outcome is explained.",
			"Or pair the flow with an explanatory panel using a compose envelope so the branch outcomes are visible.",
			"Or remove the decision diamond if the step is not actually a branch.",
		},
		ExampleBefore: `{"pattern":{"name":"process-flow","values":{"steps":[{"label":"Request"},{"label":"Review","type":"decision"},{"label":"Deploy"}]}}}`,
		ExampleAfter:  `{"compose":{"direction":"vertical","segments":[{"pattern":{"name":"process-flow","values":{"steps":[…]}}},{"pattern":{"name":"card-grid","values":{…branch outcomes…}}}]}}`,
		RelatedCodes:  []string{ErrCodeSparseSingleRowFlow, ErrCodeWrongPattern},
	},
	{
		Code:        ErrCodeTocFlowchartVocab,
		Summary:     "An agenda / table-of-contents slide is drawn with sequential flowchart vocabulary (process-flow / swimlane / timeline).",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a slide whose title matches agenda / table-of-contents vocabulary while the slide's pattern is a sequential flow (process-flow, process-flow-compact, swimlane, timeline-horizontal). A contents list is not a sequence with arrows.",
		RemediationSteps: []string{
			"Switch to the agenda pattern — a numbered section list is the canonical table-of-contents layout.",
			"Or use numbered-step-strip in 'toc' style for a contents list without flowchart arrows.",
		},
		ExampleBefore: `{"content":[{"placeholder_id":"title","type":"text","text_value":"Agenda"}],"pattern":{"name":"process-flow","values":{"steps":[…]}}}`,
		ExampleAfter:  `{"content":[{"placeholder_id":"title","type":"text","text_value":"Agenda"}],"pattern":{"name":"agenda","values":{"items":[…]}}}`,
		RelatedCodes:  []string{ErrCodeSparseSingleRowFlow, ErrCodeWrongPattern},
	},
	{
		Code:        ErrCodeMatrixAxisImbalance,
		Summary:     "A spanning text band is rotated ~90°/270°, so it renders wide-short (or tall-narrow) and intrudes into adjacent cells.",
		Severity:    "review",
		WhenEmitted: "Pre-flight finds a shape_grid cell whose text-bearing shape is rotated within ~15° of 90° or 270° and spans rows or columns (an axis band). Rotating the whole band flips its width/height about its center (the J2P-MATRIX-005 anti-pattern). matrix-2x2 now uses vert270 text in an unrotated band, so the check guards against regressions and hand-authored rotated bands.",
		RemediationSteps: []string{
			"Set the band shape's rotation to 0 and rotate only the text via vert=\"vert270\" (vertical text direction) so the fill geometry is never transformed.",
			"Or use the matrix-2x2 pattern, which renders axis labels correctly.",
		},
		ExampleBefore: `{"shape":{"geometry":"rect","rotation":270,"text":{"content":"Market Growth"}}}  // row_span 2 band`,
		ExampleAfter:  `{"shape":{"geometry":"rect","text":{"content":"Market Growth","vert":"vert270"}}}`,
		RelatedCodes:  []string{ErrCodeDividerTooThin},
	},

	// ---- Content-lint codes (advisory text-budget checks) ----

	{
		Code:        ErrCodeHeadlineTooLong,
		Summary:     "A title placeholder carries more than 12 whitespace-separated words.",
		Severity:    "review",
		WhenEmitted: "Pre-flight word-counts the title text and finds >12 words — single-line titles at 36-40pt fit roughly 12 words.",
		RemediationSteps: []string{
			"Trim the title to 12 or fewer words.",
			"Apply via repair_slide(kind=shorten_title).",
		},
		RelatedCodes: []string{ErrCodeTitleWraps, ErrCodeBodyTooLong},
	},
	{
		Code:        ErrCodeWeakContent,
		Summary:     "A slide still carries exemplar copy instead of the deck's content.",
		Severity:    "refuse",
		WhenEmitted: "A slide's text matches known placeholder copy — lorem ipsum, \"Click to add title\", \"Presentation Title\", a masked number like \"XX%\" or \"$X.XM\", a whole value of \"TBD\" / \"N/A\" outside a table or matrix cell (where n/a, na, none, a dash and x are answers), or a pattern's own exemplar label (\"Card 1\", \"Description 2\"). Structural strings (placeholder IDs, geometry names) are exempt. A template sample deck or round trip sets allow_placeholder_text (DeckSpec meta.allow_placeholder_text) to make it a review finding; never for a shipped deck. It is the raw-deck twin of the semantic compiler's SEMANTIC_WEAK_CONTENT, which only ever saw DeckSpec input.",
		RemediationSteps: []string{
			"Replace the named strings with the deck's real message — the finding lists up to three samples per slide.",
			"A make_deck skeleton is exemplar by design: fill it in with repair_slide before shipping (it reports content_status: exemplar_skeleton for the same reason).",
		},
		ExampleBefore: `{"placeholder_id":"title","type":"text","text_value":"Click to add title"}`,
		ExampleAfter:  `{"placeholder_id":"title","type":"text","text_value":"Margin recovered to 68% in Q3"}`,
		RelatedCodes:  []string{ErrCodeSlideNearlyEmpty, ErrCodeMissingTitle},
	},
	{
		Code:        ErrCodeMissingTitle,
		Summary:     "A content slide has no title.",
		Severity:    "review",
		WhenEmitted: "A slide expected to make a point (not a title, section or blank slide) carries no non-empty title placeholder and no pattern title value.",
		RemediationSteps: []string{
			"Give the slide the one-line point it makes — a title is what the audience reads first and what makes the deck navigable.",
			"If the slide is deliberately chrome (a divider, a full-bleed image), set slide_type to \"section\" or \"blank\" so it is not judged as an argument slide.",
		},
		RelatedCodes: []string{ErrCodeDuplicateTitle, ErrCodeHeadlineTooLong},
	},
	{
		Code:        ErrCodeSectionNumberSequenceMismatch,
		Summary:     "An authored numeric section label contradicts the automatic divider sequence.",
		Severity:    "refuse",
		WhenEmitted: "A section-divider slide explicitly populates its section-number slot with digits whose numeric value differs from that divider's 1-based sequence. Leading zeroes are ignored for comparison; non-numeric labels remain supported as custom numbering.",
		RemediationSteps: []string{
			"Replace the authored label with the expected value reported in the finding.",
			"Or remove the authored section-number content and let json2pptx inject the sequence automatically.",
		},
	},
	{
		Code:        ErrCodeSectionNumberRenumbered,
		Summary:     "Warn-mode generation corrected an authored numeric section label to the divider sequence.",
		Severity:    "info",
		WhenEmitted: "A section-divider label conflicts with its 1-based sequence and generation runs with strict_fit=warn.",
		RemediationSteps: []string{
			"Update the authored label to the reported value so validation and the source deck agree.",
		},
	},
	{
		Code:        ErrCodeInputControlCharsRemoved,
		Summary:     "Invisible bidi override / isolate controls or byte-order marks were removed from an authored string.",
		Severity:    "info",
		WhenEmitted: "A JSON string value in the deck contained U+202A-U+202E, U+2066-U+2069 or U+FEFF; they are stripped at decode time before any measurement or rendering.",
		RemediationSteps: []string{
			"Remove the invisible characters from the source text (they usually arrive by copy-paste) so the source and the rendered slide agree.",
			"For right-to-left text rely on the script itself, or on the U+200E / U+200F directional marks, which are kept.",
		},
	},
	{
		Code:        ErrCodeSlideNearlyEmpty,
		Summary:     "A content slide carries almost no content.",
		Severity:    "review",
		WhenEmitted: "A text-only content slide carries fewer than 8 words of body content, or a deck's slides carry nothing the engine recognises at all (usually a DeckSpec handed to a PresentationInput tool).",
		RemediationSteps: []string{
			"Add the substance the slide promises, or merge it into a neighbouring slide.",
			"If the JSON is a DeckSpec (kind / points / takeaway), compile it with validate_deck_spec + render_deck_spec — those tools report on the spec itself.",
		},
		RelatedCodes: []string{ErrCodeSlideUnderused, ErrCodeWeakContent},
	},
	{
		Code:        ErrCodeDeckMonotony,
		Summary:     "Several consecutive slides are built the same way.",
		Severity:    "review",
		WhenEmitted: "Four or more consecutive argument slides share one shape (the same pattern, or the same content types on layouts of one placeholder geometry, whether layout_id is written or the engine chose it); six or more raises it to refuse — unless the run is chart / diagram slides of differing visual types (bar, line, pie…), which stays review. Title, section and blank slides never join a run.",
		RemediationSteps: []string{
			"Vary the visual family: call recommend_visual for the middle slides of the run and take a different pattern for some of them.",
			"Or merge the run — eight monthly KPI slides are usually one table or one trend chart.",
		},
		RelatedCodes: []string{ErrCodeDuplicateTitle},
	},
	{
		Code:        ErrCodePatternContentMismatch,
		Summary:     "The pattern is not the shape of the content in it.",
		Severity:    "review",
		WhenEmitted: "Every geometric check asks whether content fits; this one asks whether it belongs. Emitted when a timeline's stops are all measurements against labels that are not periods (metrics drawn as a sequence), when all four quadrants of a 2x2 are named after points in time (a plan drawn as a matrix), or when every step of a flow / tier of a pyramid is a short label carrying a figure (numbers drawn as an order of operations). Each rule needs EVERY item to match, so one date among three metrics does not trip it.",
		RemediationSteps: []string{
			"Take the swap_pattern fix: it names the pattern whose shape the content already has.",
			"Or keep the pattern and give it the content it is for — a timeline needs periods, a 2x2 needs two crossing dimensions, a flow needs stages that follow one another.",
		},
		RelatedCodes: []string{ErrCodeDeckMonotony},
	},
	{
		Code:        ErrCodeHouseShapeForced,
		Summary:     "A strategy house was pressed into the default shape instead of following its content.",
		Severity:    "info",
		WhenEmitted: "A strategy-house foundation band joins three or more short items with separators (\"People · Technology · Data\"), or one pillar has no body while another carries three or more bullets. The house renders; the shape is the default one-band, equal-pillar silhouette rather than the content's own.",
		RemediationSteps: []string{
			"For joined enablers, write foundation as a list with a split level — \"foundation\": [[\"People\", \"Technology\", \"Data\"]] — so each gets its own box; add a band level above or below when the house has two kinds of enabler.",
			"For an empty pillar, give it its own points, merge it into a neighbouring pillar, or move it to the beam or a foundation level; pillars need not carry the same number of bullets.",
			"Keep the band as written when the items are one idea; the finding is advisory.",
		},
		RelatedCodes: []string{ErrCodePatternContentMismatch, ErrCodeBodyTooLong},
	},
	{
		Code:        ErrCodeChartOverloaded,
		Summary:     "A chart has more categories than a reader can follow.",
		Severity:    "review",
		WhenEmitted: "A pie/donut carries more than 7 slices, or any other chart more than 12 categories — 8 when the labels average 24+ characters, because the renderer then rotates and truncates them into an unreadable band.",
		RemediationSteps: []string{
			"Keep the top N categories and group the rest into \"Other\".",
			"Or split the chart across two slides, or switch to a table when every row matters.",
		},
		RelatedCodes: []string{ErrCodeDensityExceeded},
	},
	{
		Code:        ErrCodeBodyTooLong,
		Summary:     "Body copy exceeds either the 80-word content limit or a pattern's shape-specific text budget.",
		Severity:    "review",
		WhenEmitted: "Content lint finds more than 80 whitespace-separated words in one text/bullet block, or a pattern's post-expand check finds text beyond its geometry-specific character, line, or measured-fit budget (card-grid reports its body-only limit per cell). At action refuse: one placeholder carries more than 200 paragraphs (fix.params.max_paragraphs).",
		RemediationSteps: []string{
			"Read the finding's path and message for the actual unit and target; do not assume that every BODY_TOO_LONG finding has an 80-word limit.",
			"For content-lint findings with fix.params.max_words, trim to that word limit or use repair_slide(kind=reduce_text, params={max_words}); preserve numbers, units, negations, and qualifiers.",
			"For pattern warnings, shorten the named field to the reported character/line budget, reduce the pattern's item density, or split the content across slides. A pattern warning does not supply max_words.",
			"For the paragraph-cap refusal (fix.params.max_paragraphs), split the block across slides; the renderer would otherwise drop the trailing paragraphs.",
		},
		RelatedCodes: []string{ErrCodePlaceholderOverflow, ErrCodeBulletNestingDeep},
	},
	{
		Code:        ErrCodeNodeLabelTooLong,
		Summary:     "A label set inside a circle of a circular pattern does not fit it at the readable size.",
		Severity:    "review",
		WhenEmitted: "A cycle-nodes step or a radial-hub spoke is labelled inside its circle (overrides.labels \"inside\") and the pattern's post-expand measurement finds that the label, at 12pt in the template's face, breaks a word or runs past the circle's text square. The character limit of an inside label (14) is necessary, not sufficient: one long word can be inside it and still wider than the circle.",
		RemediationSteps: []string{
			"Apply the finding's fix with repair_slide: fix.kind remove_key with params {key: \"labels\"} removes overrides.labels, so the labels return to their default place outside the ring (a legend beside it in a narrow area). The same text fits there.",
			"Or keep the labels inside and shorten the label at the finding's path to one or two short words (about 8 characters a word).",
			"A label in the centre of the ring (center.label) that does not fit is reported as BODY_TOO_LONG instead: it has no outside place.",
		},
		RelatedCodes: []string{ErrCodeBodyTooLong, ErrCodeTextExceedsShape},
	},
	{
		Code:        ErrCodeBulletNestingDeep,
		Summary:     "A bullet list nests more than two levels deep.",
		Severity:    "review",
		WhenEmitted: "Pre-flight measures per-bullet indent depth and finds at least one bullet at depth ≥3.",
		RemediationSteps: []string{
			"Flatten the bullet list to two levels or fewer.",
			"Apply via repair_slide(kind=reduce_text, params={max_items}) to drop the deepest items, or restructure them into bullet_groups.",
		},
		RelatedCodes: []string{ErrCodeBodyTooLong},
	},
	{
		Code:        ErrCodeNumberedListNotApplied,
		Summary:     "Bullets carry typed \"N. \" prefixes that are not an ordered list, so they print beside the layout's bullet glyph.",
		Severity:    "review",
		WhenEmitted: "A bullets list has at least one entry starting \"1. \" / \"2. \" but is not a complete ordered list counting up by one with no gaps — a partially numbered list, or one with a repeated or skipped number. A complete list from 1 is auto-numbered by OOXML and the typed prefixes are removed; a complete list from a later number (\"4. \", \"5. \", \"6. \") keeps its typed numbers in place of the glyph; anything else keeps the author's text verbatim, glyph included, which reads as a double marker.",
		RemediationSteps: []string{
			"Number every bullet consecutively with no gaps: from 1 the renderer supplies the numbers (the typed prefixes are stripped); from a later number the typed numbers replace the glyph.",
			"Or remove the \"N. \" prefixes entirely and let the list render as unordered bullets.",
			"A single line that merely starts with a number (\"2024. A big year\") is prose and is left alone — this finding does not apply to it.",
		},
		ExampleBefore: `{"bullets_value":["1. Freeze the schema","Replay the log","3. Cut traffic over"]}`,
		ExampleAfter:  `{"bullets_value":["1. Freeze the schema","2. Replay the log","3. Cut traffic over"]}`,
		RelatedCodes:  []string{ErrCodeBulletNestingDeep},
	},
	{
		Code:        ErrCodeMissingAltText,
		Summary:     "An image or icon asset sourced from path/url/svg_data is missing alt text.",
		Severity:    "review",
		WhenEmitted: "Accessibility lint pass detects an image_value, shape_grid image, or icon (cell- or shape-overlay) whose source is a file path, URL, or inline SVG markup but whose alt field is empty. Bundled built-in icons referenced by name are exempt because the name itself supplies an implicit caption.",
		RemediationSteps: []string{
			"Set the alt field on the affected image_value, grid image, or icon entry to a short caption describing the visual content.",
			"For decorative-only marks, supply a brief description (e.g., \"divider\") rather than leaving alt empty.",
			"Switch icons to a bundled name when possible — bundled icons carry implicit alt text from their qualified_name.",
		},
		ExampleBefore: `{"image_value": {"path": "team.png"}}`,
		ExampleAfter:  `{"image_value": {"path": "team.png", "alt": "Leadership team standing on stage"}}`,
		RelatedCodes:  []string{ErrCodeBodyTooLong},
	},
	{
		Code:        ErrCodeDuplicateTitle,
		Summary:     "Two or more content slides share the same title (case-insensitive, whitespace-normalized).",
		Severity:    "review",
		WhenEmitted: "Pre-flight duplicate-title pass groups title-placeholder text across non-title/section slides; emits the finding on the second and later occurrences of any normalized title. Title and section-divider slides are exempt because cover / Q&A / closing slides legitimately repeat phrasing.",
		RemediationSteps: []string{
			"Rename the headline so each content slide announces a distinct point.",
			"Apply via repair_slide(kind=shorten_title) with a new title text, or hand-edit the slide's title content item.",
			"If a section genuinely covers the same topic across multiple slides, prefix titles with subtopic differentiators (e.g., \"Pricing — Plans\", \"Pricing — Margins\").",
		},
		ExampleBefore: `slide 3 and slide 5 both titled "Next Steps"`,
		ExampleAfter:  `slide 3 titled "Next Steps — Q3 Pilot", slide 5 titled "Next Steps — Q4 Rollout"`,
		RelatedCodes:  []string{ErrCodeHeadlineTooLong, ErrCodeTitleWraps},
	},

	{
		Code:        ErrCodeContentDropped,
		Summary:     "Author-provided content could not be placed and was dropped (a skipped slide, an unplaced content block, a truncated column, or a dropped payload field).",
		Severity:    "review",
		WhenEmitted: "Any engine path that fails to place author-supplied content emits this shared signal instead of dropping silently — e.g. a slide skipped in partial mode, a content block with no available placeholder, or a column that did not fit. The drop has already happened; the finding makes it visible and repairable. Hard drops (fix.params.cause placeholder_not_found or placeholder_occupied) carry action refuse and fail strict output_validation.",
		RemediationSteps: []string{
			"Read the fix.params.locator and fix.params.reason to identify exactly what was dropped and why.",
			"Restructure the slide so the content fits: split it across two slides, move the dropped item to its own slide, or reduce the surrounding content.",
			"If the drop was caused by an invalid slide spec (partial mode), fix the underlying error so the slide is no longer skipped.",
		},
		ExampleBefore: `slide 4 silently omitted because its layout_id was invalid`,
		ExampleAfter:  `slide 4 fixed (or split out) so all author content renders`,
		RelatedCodes:  []string{ErrCodePlaceholderRemapped, ErrCodeTextTrimmed, ErrCodeTableRowsTruncated},
	},

	{
		Code:        ErrCodeLayoutDerived,
		Summary:     "An asymmetric two-column slide was derived from a template layout.",
		Severity:    "info",
		WhenEmitted: "A slide requests two-column-wide-narrow or two-column-narrow-wide. Generation keeps the native Two Content layout's styling and outer bounds but resizes its body columns to 65/35 or 35/65 with at least a 0.3-inch gutter.",
		RemediationSteps: []string{
			"No action is needed if the derived geometry fits the content.",
			"Use two-column for the template's native balanced column widths.",
		},
	},
	{
		Code:        ErrCodeLayoutUnresolvable,
		Summary:     "No layout in this template can host the slide's declared slide_type.",
		Severity:    "review",
		WhenEmitted: "Layout auto-selection finds no layout matching the slide's type — the template is missing that role entirely (e.g. only Title Slide and Blank are present). A pattern / shape_grid / compose slide then falls back to the template's blank canvas with a warning, since those need only a canvas; any other slide refuses, because there is nowhere to put its placeholders.",
		RemediationSteps: []string{
			"Set slide.layout_id explicitly to one of fix.params.candidates — the layouts this template actually declares.",
			"Or pick a template that declares the role: call list_templates and check canonical_layout_ids, or examine_template for the missing-role findings.",
			"For a pattern or shape_grid slide the canvas fallback is usually acceptable; the finding tells you the placement was not the engine's first choice.",
		},
		RelatedCodes: []string{ErrCodeContentDropped},
	},

	// ---- Design-mode codes ----

	{
		Code:        ErrCodeDesignModeViolation,
		Summary:     "The slide uses a free-mode-only construct — a raw hex color or an absolute font size — while the deck is in constrained design mode (the default), which blocks generation.",
		Severity:    "refuse",
		WhenEmitted: "validate_input / generate_presentation find a raw hex color on the documented override surface (diagram_value.style.colors, shape fills, text colors) or an explicit font size, and the deck's design_mode is \"constrained\" (the default when the field is absent). Unlike CUSTOM_COLOR_DROPPED — which is advisory and describes colors the engine ignores — this one refuses the deck.",
		RemediationSteps: []string{
			"Replace the raw hex color with a scheme color name (accent1-accent6, dk1, dk2, lt1, lt2). fix.params.value carries the nearest scheme color to the hex you used.",
			"Remove the explicit size field and let the template manage type scale; fix.kind \"remove_field\" names the exact path.",
			"If the raw value is genuinely required (a brand color the template does not carry), set the DECK-level \"design_mode\": \"free\" — it is a top-level field, not a slide field — or pass --design-mode=free to the CLI.",
		},
		ExampleBefore: `{"shape": {"fill": "#1F4E79"}}`,
		ExampleAfter:  `{"shape": {"fill": "accent1"}}`,
		RelatedCodes:  []string{ErrCodeCustomColorDropped},
	},

	{
		Code:        ErrCodeCustomColorDropped,
		Summary:     "A diagram's data payload embedded raw hex colors, which constrained design mode ignores — the diagram rendered with the template scheme instead.",
		Severity:    "info",
		WhenEmitted: "A diagram data payload carries raw hex colors in per-item fields (e.g. pyramid levels[].color) that are not part of the validated override surface. In constrained mode (the default) they are dropped rather than refused, so this finding makes the drop visible.",
		RemediationSteps: []string{
			"If the template scheme is acceptable, no action is needed — the drop is intended behaviour in constrained mode.",
			"To honor the custom colors, rerun with the deck-level \"design_mode\": \"free\".",
			"To keep constrained mode and still vary the colors, use scheme color names (accent1-accent6) in the data payload instead of hex; those are allowed and never dropped.",
		},
		ExampleBefore: `{"type": "pyramid", "data": {"levels": [{"label": "Vision", "color": "#FF0000"}]}}`,
		ExampleAfter:  `{"type": "pyramid", "data": {"levels": [{"label": "Vision", "color": "accent1"}]}}`,
		RelatedCodes:  []string{ErrCodeDesignModeViolation},
	},

	// ---- Chart data diagnostic codes ----

	{
		Code:        ErrCodeChartValueCoerced,
		Summary:     "A non-numeric value in the chart data map was coerced to zero.",
		Severity:    "review",
		WhenEmitted: "Chart data validation finds a non-numeric value (string, null, bool) in a numeric column and coerces it to 0.",
		RemediationSteps: []string{
			"Replace the value in chart_value.data with a numeric value.",
			"For genuinely missing values, decide whether 0, null-as-gap, or omitting the row is intended.",
		},
		RelatedCodes: []string{ErrCodeChartShapeInferred, ErrCodeChartDataEmpty},
	},
	{
		Code:        ErrCodeChartShapeInferred,
		Summary:     "Chart received flat data; engine inferred a structured shape (series, gauge, etc.).",
		Severity:    "review",
		WhenEmitted: "Chart validation receives flat key:value data for a chart type that expects structured input (multi-series, gauge, etc.) and infers a shape.",
		RemediationSteps: []string{
			"Restructure chart_value.data into the native format (e.g., series array, gauge {value, min, max}).",
			"See get_chart_capabilities for the expected shape per chart type.",
		},
		RelatedCodes: []string{ErrCodeChartValueCoerced, ErrCodeChartDataEmpty},
	},
	{
		Code:        "save_preview",
		Summary:     "The reviewed PowerPoint is a preview. Save a delivery copy before sharing it.",
		Severity:    "info",
		WhenEmitted: "submit_visual_review identifies a dry-run artifact, even if all its slides were approved.",
		RemediationSteps: []string{
			"Follow next_tool_call when available, or repeat the render with dry_run set to false.",
			"Review the saved artifact and confirm publishable is true before handoff.",
		},
	},
	{
		Code:        "chart_data_not_editable",
		Summary:     "The listed slides contain chart pictures without PowerPoint Edit Data.",
		Severity:    "info",
		WhenEmitted: "submit_visual_review finds a chart picture in the reviewed artifact. Slide indices start at zero.",
		RemediationSteps: []string{
			"If editability is required, set meta.chart_output to native. Move unsupported annotations into visible slide text and preserve the original data.",
			"Render again, check chart_exhibits for edit_data and review the new file. Disclose any charts that remain pictures.",
		},
		RelatedCodes: []string{ErrCodeChartNativeFallback},
	},
	{
		Code:        ErrCodeChartNativeFallback,
		Summary:     "chart_output native kept this chart as a picture: it carries an option a native chart cannot express.",
		Severity:    "info",
		WhenEmitted: "The deck sets chart_output \"native\" and a bar_chart, grouped_bar_chart, line_chart or pie_chart carries data keys, a series field, a highlight on several series or a label format the native chart writer cannot draw.",
		RemediationSteps: []string{
			"Accept the picture (it renders as before), or drop the named option to get an editable chart.",
			"fix.params.reason names the option.",
		},
		RelatedCodes: []string{ErrCodeChartShapeInferred},
	},
	{
		Code:        ErrCodeChartDataEmpty,
		Summary:     "The chart's data map is empty — output would be a blank chart.",
		Severity:    "refuse",
		WhenEmitted: "Chart validation receives an empty data map; rendering would produce a blank placeholder.",
		RemediationSteps: []string{
			"Populate chart_value.data with at least one numeric value.",
			"Or remove the chart content item entirely.",
		},
		RelatedCodes: []string{ErrCodeChartPlaceholderEmpty},
	},
	{
		Code:        ErrCodeChartPlaceholderEmpty,
		Summary:     "chart-insights-split expanded without a chart spec — left panel collapses.",
		Severity:    "review",
		WhenEmitted: "The chart-insights-split pattern's PostExpandWarnings hook fires when no chart spec was supplied.",
		RemediationSteps: []string{
			"Supply a chart spec in the pattern values.",
			"Or switch to an insights-only pattern (card-grid, pull-quote) via recommend_pattern.",
		},
		RelatedCodes: []string{ErrCodeChartDataEmpty},
	},
	{
		Code:        ErrCodeTimelineDateUnparseable,
		Summary:     "A gantt-style timeline stop has a date the engine cannot place on the time axis.",
		Severity:    "review",
		WhenEmitted: "timeline-horizontal in gantt style (and the DeckSpec timeline kind, which uses it when a milestone has an end_date) positions each bar from its date and end_date. A value that is not a date (\"Summer\", \"TBD\"), an end_date before its date, or a yearless date beside dated stops cannot be placed: that stop is drawn as its date text with no bar.",
		RemediationSteps: []string{
			"Write the dates as 2026-03-15, 2026-03, Mar 2026, Q1 2026, H1 2026 or 2026 — every stop with a year, or every stop without one.",
			"Or use dots or chevron style (drop end_date) when the stops are not dated.",
		},
		RelatedCodes: []string{ErrCodeContentDropped},
	},
	{
		Code:        ErrCodeTimelineSpacingEven,
		Summary:     "A dots timeline with very uneven dates is drawn with equal spacing, which says every interval is the same length.",
		Severity:    "review",
		WhenEmitted: "timeline-horizontal in dots style places stops by date when the gaps between them are uneven. When the stops cannot be placed by date at a readable size (for example 1990, 2024, 2025, 2026: the last three stand within two years of each other) it falls back to equal spacing, and the picture states that 1990 to 2024 took as long as 2024 to 2025.",
		RemediationSteps: []string{
			"Shorten the labels or bodies, or use fewer stops, so the stops fit when placed by date.",
			"Or group the close stops into one stop, or say in the title that the spacing is not to scale.",
		},
		RelatedCodes: []string{ErrCodeTimelineDateUnparseable},
	},

	{
		Code:        ErrCodeLowContrastHighlight,
		Summary:     "An authored pattern highlight does not read as a highlight against the structure it sits in.",
		Severity:    "review",
		WhenEmitted: "A pattern whose one semantic signal is a highlighted cell (value-chain) measures the authored highlight_color against the resolved fill of the other cells (value-chain steps are a neutral dk1 16% tint) and finds under 2:1 of lightness contrast — with an achromatic base a saturated accent also separates by hue, so 2:1 is the bar below which the highlighted step merges into the chain. Only an AUTHORED highlight draws this: the default is chosen by the same measurement, so it cannot fail.",
		RemediationSteps: []string{
			"Omit highlight_color and let the engine pick the first accent that clears 2:1 against the neutral step fill for this template.",
			"Or choose a different accent: contrast is template-dependent, so the slot that works on one template can vanish on another.",
		},
		ExampleBefore: `{"highlight_color": "accent2", "steps": [{"label": "Manufacturing", "highlight": true}]}`,
		ExampleAfter:  `{"steps": [{"label": "Manufacturing", "highlight": true}]}`,
	},
	{
		Code:        ErrCodeSwimlaneFlowAmbiguous,
		Summary:     "A swimlane has two steps in one column and no stated order, so its arrows are a guess.",
		Severity:    "review",
		WhenEmitted: "The swimlane pattern's PostExpandWarnings hook fires when a step column holds a step in more than one lane and values.flow is not set. The arrows are then derived: down each column, top lane first, then on to the next column — the process only when every column holds one step.",
		RemediationSteps: []string{
			"Give every step its own column: one non-empty entry per column, empty strings in the other lanes. The arrows then connect the columns left to right.",
			"Or keep the layout and state the order in values.flow as [lane, step] pairs (0-based), one per step in the order the process visits them.",
		},
		ExampleBefore: `{"lanes": [{"actor": "Customer", "steps": ["Submit", "Approve"]}, {"actor": "Support", "steps": ["Triage", "Resolve"]}]}`,
		ExampleAfter:  `{"lanes": [{"actor": "Customer", "steps": ["Submit", "Approve"]}, {"actor": "Support", "steps": ["Triage", "Resolve"]}], "flow": [[0, 0], [1, 0], [1, 1], [0, 1]]}`,
	},
	{
		Code:        ErrCodeRotatedAccentUnreadable,
		Summary:     "accent_strategy=rotate cycles through the template's safe accents only; some theme accents are excluded as unreadable under lt1 body text or reserved for negative meaning.",
		Severity:    "review",
		WhenEmitted: "A deck uses accent_strategy=rotate on a template where at least one theme accent cannot carry normal-size lt1 text (and no dark ink reads on it) or is the negative semantic accent. Reported once per deck at path /accent_strategy (semantic: meta.accent_strategy), listing the pattern slides that rotate and the safe set they cycle through.",
		RemediationSteps: []string{
			"Informational: rotation already spreads slides evenly over the safe set, so no fill is unreadable.",
			"If the safe set is too small to give real variety, use accent_strategy primary (or section-keyed for chaptered decks) instead of rotate.",
			"Supply an explicit accent/semantic_accent on a pattern when its colour carries meaning.",
		},
	},

	// ---- Grid visual cell codes ----

	{
		Code:        ErrCodeGridDiagramNarrow,
		Summary:     "A complex diagram is placed in a narrow grid cell (<50% of slide width).",
		Severity:    "review",
		WhenEmitted: "Generation-time check finds a complex diagram type (org_chart, fishbone, swot, heatmap, ...) in a grid cell whose width is below 50% of slide width.",
		RemediationSteps: []string{
			"Reshape the grid so the diagram cell spans ≥50% of slide width.",
			"Or move the diagram to a full-width layout via repair_slide(kind=reshape_grid).",
		},
		RelatedCodes: []string{ErrCodeDiagramAspectMismatch},
	},
	{
		Code:        ErrCodeDiagramAspectMismatch,
		Summary:     "A diagram's authored (explicit width×height) aspect differs from the post-fit render frame it is sized into by more than 25%.",
		Severity:    "review",
		WhenEmitted: "Pre-flight or render-time finds a diagram with BOTH explicit diagram.width and diagram.height whose authored aspect diverges from the post-fit render frame aspect by >25%. Unset or single-axis (width-only / height-only) diagrams adapt to the frame aspect and are not flagged (a natural-aspect type adapts too, because an explicit output box wins over its natural aspect). fix.params carry authored_*, effective_* (+ dimension_source), cell_* (pre-fit), and render_* (post-fit) aspect evidence plus fit_adjusted so an authoring mistake is distinguishable from a fit-driven mismatch.",
		RemediationSteps: []string{
			"Reshape the cell to match the diagram's pinned aspect ratio (apply repair_slide(kind=reshape_grid)).",
			"Or set cell.fit to 'contain' / 'fit-width' / 'fit-height'.",
			"Or change the explicit diagram.width / diagram.height to match the render frame.",
		},
		RelatedCodes: []string{ErrCodeGridDiagramNarrow},
	},
	// ---- Render-time codes ----

	{
		Code:        ErrCodePlaceholderRemapped,
		Summary:     "A placeholder_id was implicitly remapped to a different layout placeholder.",
		Severity:    "info",
		WhenEmitted: "Generation resolves an input placeholder_id that the layout does not declare to a usable fallback placeholder. Section subtitles with no real subtitle slot are rejected instead: body slots may hold decorative numbers.",
		RemediationSteps: []string{
			"Author the resolved placeholder_id directly (see fix.params.to) to avoid the implicit remap.",
			"Or swap to a layout that declares the original placeholder_id.",
		},
		RelatedCodes: []string{ErrCodePlaceholderNotFound},
	},
	{
		Code:        ErrCodeTextTrimmed,
		Summary:     "Trailing paragraphs were trimmed to fit inside the placeholder.",
		Severity:    "refuse",
		WhenEmitted: "Render-time text fitting drops trailing paragraphs because they would not fit at the minimum font scale.",
		RemediationSteps: []string{
			"Removed paragraphs are absent from the deck. Preserve required content by distributing it across continuation slides, then regenerate and inspect every page.",
			"Shorten upstream only when meaning and required facts remain complete; do not treat deletion of required paragraphs as a fit repair.",
		},
		RelatedCodes: []string{ErrCodePlaceholderOverflow, ErrCodeTextOverflow, ErrCodeReadabilityTrimmed},
	},
	{
		Code:        ErrCodeTextOverflow,
		Summary:     "Text overflows the placeholder even after trimming.",
		Severity:    "review",
		WhenEmitted: "Render-time text fitting cannot fit the text even after trimming trailing paragraphs.",
		RemediationSteps: []string{
			"Shorten the content via repair_slide(kind=reduce_text).",
			"Or split the slide across two slides.",
		},
		RelatedCodes: []string{ErrCodePlaceholderOverflow, ErrCodeTextTrimmed, ErrCodeNoAutofitOverflow},
	},
	{
		Code:        ErrCodeReadabilityTrimmed,
		Summary:     "Paragraphs were trimmed to keep the resulting font size readable.",
		Severity:    "refuse",
		WhenEmitted: "Render-time text fitting trims paragraphs to avoid shrinking text below the readability floor.",
		RemediationSteps: []string{
			"Removed paragraphs are absent from the deck. Split required content across continuation slides so all paragraphs fit at a readable font size, then regenerate and inspect every page.",
		},
		RelatedCodes: []string{ErrCodeTextTrimmed, ErrCodePlaceholderOverflow},
	},
	{
		Code:        ErrCodeNoAutofitOverflow,
		Summary:     "Text overflows a placeholder whose autofit mode is `noAutofit`.",
		Severity:    "review",
		WhenEmitted: "Render-time finds overflow on a placeholder where PowerPoint cannot shrink text because autofit is off.",
		RemediationSteps: []string{
			"Shorten the text via repair_slide(kind=reduce_text).",
			"Or change the layout to use a placeholder with normAutofit.",
		},
		RelatedCodes: []string{ErrCodePlaceholderOverflow, ErrCodeTextOverflow},
	},
	{
		Code:        ErrCodeTableRowsTruncated,
		Summary:     "Table rows were dropped to fit the available height — the hidden rows are absent from the deck.",
		Severity:    "refuse",
		WhenEmitted: "Table layout cannot fit every row in the placeholder height even at the minimum font scale, so trailing rows are replaced by an \"…and N more rows\" cell. This is content loss, not a styling nit: the rows' data is simply not in the deck, so it blocks rather than warns.",
		RemediationSteps: []string{
			"Split the table at the row named in fix.params.split_at_row via repair_slide(kind=split_at_row) — the split point is already computed for you.",
			"Or use the split_slide envelope (by: \"table.rows\") so the engine paginates the rows across slides.",
			"Or reduce the row count upstream, if the trailing rows are genuinely not needed.",
		},
		RelatedCodes: []string{ErrCodeDensityExceeded, ErrCodeFitOverflow, ErrCodeTableFontScaled},
	},
	{
		Code:        ErrCodeTableFontScaled,
		Summary:     "Table font was scaled to its minimum floor to fit content.",
		Severity:    "review",
		WhenEmitted: "Render-time table layout reduces font size to the minimum readable floor to make rows fit.",
		RemediationSteps: []string{
			"Trim columns or rows so the table fits at a larger font.",
			"Or accept the small font if readability is acceptable for the audience.",
		},
		RelatedCodes: []string{ErrCodeTableRowsTruncated, ErrCodeDensityExceeded},
	},
	{
		Code:        ErrCodeDiagramClamped,
		Summary:     "A diagram's width or height was below the minimum and was clamped up.",
		Severity:    "review",
		WhenEmitted: "Render-time finds a diagram placeholder dimension below the engine's minimum and clamps it to the floor.",
		RemediationSteps: []string{
			"Switch to a wider layout via repair_slide(kind=swap_layout).",
			"Or supply explicit diagram.width / diagram.height matching a wider cell.",
		},
		RelatedCodes: []string{ErrCodeGridDiagramNarrow, ErrCodeDiagramAspectMismatch},
	},
	{
		Code:        ErrCodeDiagramRenderFailed,
		Summary:     "The chart or diagram did not render — the slide carries a grey \"Data unavailable\" placeholder where the visual should be.",
		Severity:    "refuse",
		WhenEmitted: "The render-time svggen call returns an error (an unregistered type, a rejected optional key, or data the type cannot accept) and the engine substitutes a slide-sized placeholder image rather than failing the deck. The visual is lost, so this blocks rather than warns.",
		RemediationSteps: []string{
			"Read the finding's fix.params.reason — for an unrecognised type it names the closest registered type and lists every allowed one.",
			"If the reason names the grid-cell PNG fallback, install rsvg-convert or resvg and retry validation and generation.",
			"Fix the type or the data shape; check it against get_diagram_capabilities or svggen-mcp.validate_diagram, which surfaces the underlying error without a full render.",
			"If the visual you want has no registered type (a combo chart, a sankey, a choropleth), pick a supported type that carries the same argument, or supply the visual as an image.",
		},
		RelatedCodes: []string{ErrCodeChartDataEmpty, ErrCodeContentDropped},
	},
	{
		Code:        ErrCodeDiagramRegionTooSmall,
		Summary:     "A native diagram (SWOT, PESTEL, BMC, heatmap, panel family, ...) placed in a shape_grid cell or compose segment is too small for its text to stay readable.",
		Severity:    "refuse",
		WhenEmitted: "validate (fit report) and generate lay the native diagram out at the region's actual size with the generator's own builders. When generation's written-scale rule would refuse a shape (text shrunk below the 7pt floor), the placement is refused instead of publishing an illegible canvas. fix.params carry the region size, the number of sub-floor shapes, actual_pt / min_pt, and — when a region up to 3x larger renders readably — min_width_emu / min_height_emu.",
		RemediationSteps: []string{
			"Give the diagram a larger cell or compose segment, at least fix.params.min_width_emu x min_height_emu.",
			"Or place it in a body placeholder as content diagram_value, where it gets the slide's full content area.",
			"Or remove low-priority items so the remaining text fits the region.",
		},
		RelatedCodes: []string{ErrCodeTextBelowReadableMin, ErrCodeGridDiagramNarrow},
	},
	{
		Code:        ErrCodeColumnWidthDeficit,
		Summary:     "Column widths fell back to the global floor because authored widths summed to less than the available space.",
		Severity:    "review",
		WhenEmitted: "Render-time table layout cannot distribute authored column widths into the available width and falls back to a uniform global floor.",
		RemediationSteps: []string{
			"Set column widths whose sum matches the table's available width.",
			"Or omit column widths to let the engine distribute them.",
		},
	},

	{
		Code:        ErrCodeTableTextLowContrast,
		Summary:     "A table cell's authored text_color does not read on the surface under it; the colour is kept.",
		Severity:    "review",
		WhenEmitted: "Render-time table layout judges each cell's authored text_color against the cell's own solid fill, or against the page when the cell is unfilled, at the cell's size (4.5:1, 3:1 for large text). Unlike shape_grid text the table pass does not repair it. Cells whose surface the table style supplies, and tables on a dark page (which are re-inked), are not judged.",
		RemediationSteps: []string{
			"Choose a text_color that clears the ratio against the cell surface, or omit it and let the table style ink the cell.",
			"Or give the cell a fill that the colour reads on.",
		},
	},

	// ---- Preflight prediction codes ----

	{
		Code:        ErrCodeContrastPredicted,
		Summary:     "Pre-flight predicts the renderer's auto-fix will replace a text color for WCAG AA contrast.",
		Severity:    "info",
		WhenEmitted: "Pre-flight contrast detector walks shape-grid cells with author-specified text and fill colors, and placeholder text on a background the slide itself sets, and predicts a swap using the same replacement algorithm the renderer applies. For authored shape-grid text the executable fix uses replace_color with target=text, a cell path, and from/to matching the authored foreground and predicted replacement. Inherited placeholder text and derived pattern/compose grids have no directly editable source text color, so they have no executable fix; the predicted replacement remains in the message. The required ratio depends on the TEXT SIZE: 4.5:1 for normal text, 3:1 only for genuinely large text (>=18pt, or >=14pt bold).",
		RemediationSteps: []string{
			"Adjust the text color upstream to clear the WCAG AA threshold (≥3:1 against the fill).",
			"For authored shape-grid text, apply the finding's repair_slide replace_color fix with target=text and its cell path to lock in the predicted replacement.",
			"For template-inherited placeholder text, adjust the authored slide background or template; there is no source text color for repair_slide to change.",
			"For pattern or compose slides, adjust the pattern values, overrides, or template; the derived grid cannot be edited by repair_slide.",
			"Or accept the auto-fix — it is non-destructive and matches the render-time contrast_autofixed finding.",
		},
		RelatedCodes: []string{"contrast_autofixed"},
	},
	{
		Code:        ErrCodeContrastUnresolved,
		Summary:     "Placeholder text contrast fails across a gradient or its own fill cannot be resolved; no safe automatic replacement has been applied.",
		Severity:    "refuse",
		WhenEmitted: "Preflight finds text below its size-dependent WCAG AA threshold at a placeholder gradient color, or cannot resolve the placeholder's own solid/gradient fill against the visible canvas.",
		RemediationSteps: []string{
			"Add a sufficiently opaque local backdrop behind the text or darken the full gradient in the template.",
			"Re-run validation and inspect the rendered slide; a single text-color change may make a different stop unreadable.",
		},
		RelatedCodes: []string{ErrCodeContrastPredicted},
	},

	// ---- String-literal codes (not in errors.go const block) ----

	{
		Code:        "unresolved_placeholder",
		Summary:     "A user-visible string still holds the __FILL__ skeleton placeholder.",
		Severity:    "review",
		WhenEmitted: "validate_input / generate_presentation scan the deck and find a plan_deck skeleton token (__FILL__) that was never replaced with real content. Warning by default; an error when placeholder_policy=strict.",
		RemediationSteps: []string{
			"Replace the __FILL__ token at the reported path with the slide's real content.",
			"plan_deck skeletons are draft scaffolding — overwrite every __FILL__ before publishable generation.",
			"For publishable/gated output, pass placeholder_policy=strict so unresolved tokens block instead of warn.",
		},
		ExampleBefore: `{"placeholder_id":"title","type":"text","text_value":"__FILL__"}`,
		ExampleAfter:  `{"placeholder_id":"title","type":"text","text_value":"Q3 Revenue Growth"}`,
	},
	{
		Code:        "contrast_autofixed",
		Summary:     "Render-time text color was auto-replaced to meet WCAG AA contrast.",
		Severity:    "info",
		WhenEmitted: "Generator's contrast pass detects low-contrast text against the resolved background and swaps the color; a background the author set (background.color or an opaque scrim) snaps to a template text color, a template background is lerped. The finding records before/after colors, ratios, and the rendered path. A replace_color fix with target=text is offered only when a simple raw shape-grid cell can be mapped exactly to authored text; inherited placeholder, pattern, grouped-grid, and ambiguous render surfaces have no executable source-level fix.",
		RemediationSteps: []string{
			"When the finding carries a replace_color fix, apply its target=text and cell path to author the replacement color upstream.",
			"For inherited or generated text without a fix, adjust the source template, pattern values, or background as appropriate.",
			"Or accept the swap — it is informational and the deck rendered correctly.",
		},
		RelatedCodes: []string{ErrCodeContrastPredicted},
	},
	{
		Code:        "findings_truncated",
		Summary:     "Per-slide finding budget was hit; additional findings on this slide were suppressed.",
		Severity:    "info",
		WhenEmitted: "Fit-finding collection caps findings at 5 per slide; the truncation marker reports how many were dropped.",
		RemediationSteps: []string{
			"Re-run with verbose_fit=true (MCP) or --verbose-fit (CLI) to see all findings.",
			"Or fix the highest-severity findings first; many lower-severity ones may share a root cause.",
		},
	},

	// ---- Chart finding codes (chart.* — emitted by svggen during dry-render) ----

	{
		Code:        "chart.invalid_numeric",
		Summary:     "Chart data contains a value that cannot be parsed as a number.",
		Severity:    "review",
		WhenEmitted: "svggen dry-render finds a non-numeric value in a numeric column.",
		RemediationSteps: []string{
			"Replace the value with a numeric one in chart_value.data.",
			"For missing values, decide between 0, null gap, or omitting the entry.",
		},
		RelatedCodes: []string{ErrCodeChartValueCoerced},
	},
	{
		Code:        "chart.percent_scale_ambiguous",
		Summary:     "Percent formatting had to guess whether the values are fractions or percentage points.",
		Severity:    "review",
		WhenEmitted: "svggen receives style.value_format.style=percent without an explicit input_scale (or input_scale=auto). Warning when a formatted value exceeds 1 (preserved as percentage points: 41.2 → 41.2%); info when every value is within [-1,1] (read as fractions: 0.25 → 25%). fix.params names the field, the assumed scale and the options.",
		RemediationSteps: []string{
			"Set style.value_format.input_scale to \"percentage_points\" when the numbers are already percents (0.25 → 0.25%, 41.2 → 41.2%).",
			"Or set it to \"fraction\" when 1 means 100% (0.412 → 41.2%, 1.2 → 120%).",
		},
	},
	{
		Code:        "chart.currency_prefix_defaulted",
		Summary:     "Currency formatting omitted the currency symbol or code.",
		Severity:    "review",
		WhenEmitted: "svggen receives style.value_format.style=currency without prefix and renders the generic ¤ marker instead of guessing a currency.",
		RemediationSteps: []string{
			"Set style.value_format.prefix to the intended symbol or code, such as $, €, £, or USD.",
		},
	},
	{
		Code:        "chart.palette_indistinguishable",
		Summary:     "The template's data_palette has neighbouring series colours that are hard to tell apart, so the chart uses the accent series palette (the theme accents, shaded and separated).",
		Severity:    "info",
		WhenEmitted: "A chart on a template that declares data_palette (or an authored style.data_palette) has two neighbouring series colours that differ by less than 25 CIE76 delta E (two slate blues, near-identical greys); generation replaces the palette with the accent series palette and says so.",
		RemediationSteps: []string{
			"Informational: the chart already draws with separable series colours. To keep the template's own colours, reorder or replace data_palette in the template metadata so neighbours differ, or pass explicit style.colors.",
		},
	},
	{Code: "chart.flat_range", Summary: "A narrow line trend occupies less than 15% of the plotted axis.", Severity: "review", WhenEmitted: "A line chart has a nonconstant compressed range and a tighter axis bound preserves every value.", RemediationSteps: []string{"Consider setting fix.params.field (data.y_min or data.y_max) to fix.params.value; retain a zero baseline when the absolute comparison matters."}},
	{
		Code:        "chart.axis_not_zero",
		Summary:     "An authored y_min starts the value axis above zero and hides more than half of the smallest bar.",
		Severity:    "info",
		WhenEmitted: "svggen draws a bar, stacked, area or waterfall chart whose data.y_min is above zero and hides more than half of the shortest bar drawn from the baseline (a bar, a stack, a filled band or a waterfall total). The chart is drawn as authored and keeps its value axis so the truncation is visible. fix.params carries the authored y_min, the smallest bar and the hidden share.",
		RemediationSteps: []string{
			"Remove data.y_min so the axis starts at zero (the default whenever no value is negative).",
			"Or keep the zoom when the steps, not the totals, are the point — and say so in the takeaway.",
		},
	},
	{
		Code:        "chart.waterfall_total_mismatch",
		Summary:     "A waterfall total or subtotal does not equal the running sum before it.",
		Severity:    "review",
		WhenEmitted: "svggen finds a total/subtotal point whose value differs from the running sum of the preceding bars by more than 0.5%; the bar is drawn at the authored value, so the walk does not add up.",
		RemediationSteps: []string{
			"Correct the total/subtotal value to the running sum.",
			"Or add the missing increase/decrease step that explains the difference.",
		},
	},
	{
		Code:        "diagram.org_chart_nodes_invalid",
		Summary:     "An org chart has unresolvable or empty nodes.",
		Severity:    "review",
		WhenEmitted: "svggen finds a flat-nodes parent id that matches no node, a duplicate id, a self-parent or a parent cycle (the node is drawn under the top node), or a node with neither name nor title, which draws as an empty box.",
		RemediationSteps: []string{
			"Fix each entry in fix.params.issues: point parent at an existing id, make ids unique, and break cycles.",
			"Give every node a name (and optionally a title); label is not read by the org chart.",
		},
	},
	{
		Code:        "chart.glyph_missing",
		Summary:     "Chart text uses characters the embedded chart font cannot render.",
		Severity:    "review",
		WhenEmitted: "svggen draws text containing characters (CJK, emoji, Arabic, ...) with no glyph in the embedded face; their widths are estimated and the viewer substitutes a system font.",
		RemediationSteps: []string{
			"Render the slide and check the listed characters display correctly and labels do not collide.",
			"If the target machine lacks a font for the script, shorten or transliterate those labels, or move them into native slide text.",
		},
	},
	{
		Code:        "chart.funnel_stage_increase",
		Summary:     "A funnel stage is larger than the stage above it.",
		Severity:    "review",
		WhenEmitted: "svggen finds a funnel_chart stage whose value exceeds the previous stage's; a funnel reads as progressive narrowing.",
		RemediationSteps: []string{
			"Check the stage values and order (fix.params.stage_indices lists the widening stages).",
			"If the stages are not a narrowing sequence, use a bar chart instead.",
		},
	},
	{
		Code:        "chart.zero_sum_pie",
		Summary:     "A pie/donut chart's slices sum to zero, producing a blank chart.",
		Severity:    "refuse",
		WhenEmitted: "svggen dry-render finds the sum of all pie slice values equals zero.",
		RemediationSteps: []string{
			"Ensure at least one slice has a non-zero value.",
			"Or switch chart type if all-zero is intended.",
		},
		RelatedCodes: []string{ErrCodeChartDataEmpty},
	},
	{
		Code:        "chart.negative_on_log",
		Summary:     "A log-scale chart received a negative or zero value, which has no logarithm.",
		Severity:    "review",
		WhenEmitted: "svggen dry-render finds a non-positive value plotted on a logarithmic axis.",
		RemediationSteps: []string{
			"Remove non-positive values from the data.",
			"Or switch to a linear axis via the chart style.",
		},
	},
	{
		Code:        "chart.all_zero_series",
		Summary:     "A chart series contains only zero values and would render as a flat line.",
		Severity:    "review",
		WhenEmitted: "svggen dry-render finds a series whose values are all zero.",
		RemediationSteps: []string{
			"Verify the data — all-zero series often signals a column mismatch.",
			"Or drop the series from the chart.",
		},
	},
	{
		Code:        "chart.capacity_exceeded",
		Summary:     "Chart data exceeds svggen's rendering capacity (too many points/series).",
		Severity:    "review",
		WhenEmitted: "svggen dry-render finds the data exceeds the chart type's max series/points capacity.",
		RemediationSteps: []string{
			"Aggregate or sample data to reduce the point count.",
			"Or switch to a chart type with higher capacity (e.g., line over bar for time series).",
		},
		RelatedCodes: []string{ErrCodeDensityExceeded},
	},
	{
		Code:        "chart.invalid_time_format",
		Summary:     "A time-axis value is not in a recognized format.",
		Severity:    "review",
		WhenEmitted: "svggen dry-render cannot parse a time-axis value (expects ISO 8601 / Y-m-d).",
		RemediationSteps: []string{
			"Reformat time values as ISO 8601 (e.g., 2026-01-01 or 2026-01-01T00:00:00Z).",
		},
	},
	{
		Code:        "chart.auto_log_scale_applied",
		Summary:     "Legacy svggen finding for an automatically applied log scale (no longer emitted).",
		Severity:    "info",
		WhenEmitted: "Only in reports generated before the bar-chart linear-default change.",
		RemediationSteps: []string{
			"Regenerate the chart: current svggen keeps bar lengths linear unless style.scale is explicitly log.",
		},
	},
	{
		Code:        "chart.wide_range_linear",
		Summary:     "A bar chart has a wide value range; the linear axis preserves bar-length encoding and value labels are enabled.",
		Severity:    "review",
		WhenEmitted: "Positive values in a non-stacked bar chart span at least 1000x and style.scale is not log.",
		RemediationSteps: []string{
			"Keep the linear axis and visible value labels if exact magnitudes matter.",
			"Split the data into separate charts when the small bars need to be compared visually.",
			"Set style.scale to log only if a logarithmic comparison is intentional; the axis will be labelled.",
		},
	},
	{
		Code:        "chart.tick_thinned",
		Summary:     "Axis ticks were thinned because labels would overlap.",
		Severity:    "info",
		WhenEmitted: "svggen layout pass thins axis ticks to avoid label collisions.",
		RemediationSteps: []string{
			"Accept the thinning — it preserves readability.",
			"Or reduce the data point count if denser ticks are required.",
		},
	},
	{
		Code:        "chart.scatter_label_skipped",
		Summary:     "Scatter-plot point labels were skipped because they would overlap.",
		Severity:    "info",
		WhenEmitted: "svggen layout pass omits scatter point labels to avoid overlap.",
		RemediationSteps: []string{
			"Accept the omission, or remove duplicates so fewer labels collide.",
		},
	},
	{
		Code:        "chart.label_truncated",
		Summary:     "An axis or data label was truncated to fit available width.",
		Severity:    "review",
		WhenEmitted: "svggen layout pass shortens a label string that would exceed available width. A timeline label block is shortened only after the other side of the axis, a further lane, sliding and narrowing the block have all failed, and is then reported as shrink_or_split (blocking) at the item's own path with fix.params.original / truncated.",
		RemediationSteps: []string{
			"Shorten the source label.",
			"Or widen the chart cell so the full label fits.",
			"On a timeline: use fewer events or spread their dates.",
		},
		RelatedCodes: []string{"chart.label_ellipsized", "chart.label_clipped"},
	},
	{
		Code:        "chart.label_ellipsized",
		Summary:     "A label was ellipsized (…) because truncation alone was insufficient.",
		Severity:    "review",
		WhenEmitted: "svggen layout pass applies an ellipsis after truncation cannot make the label fit.",
		RemediationSteps: []string{
			"Shorten the source label.",
			"Or widen the chart cell.",
		},
		RelatedCodes: []string{"chart.label_truncated", "chart.label_clipped"},
	},
	{
		Code:        "chart.label_clipped",
		Summary:     "A label remains clipped at the cell boundary even after truncation/ellipsis.",
		Severity:    "review",
		WhenEmitted: "svggen layout pass cannot make the label fit; it is rendered clipped at the cell edge.",
		RemediationSteps: []string{
			"Widen the chart cell.",
			"Or shorten the source label drastically.",
		},
		RelatedCodes: []string{"chart.label_truncated", "chart.label_ellipsized"},
	},
	{
		Code:        "chart.legend_overflow_dropped",
		Summary:     "Legend entries were dropped because the legend overflowed available space; the chart shows a \"+N more\" row in their place.",
		Severity:    "review",
		WhenEmitted: "svggen's layout pass cannot fit every legend entry. The last row is given to a \"+N more\" marker rather than to one more entry, so the chart itself says something is missing (go-slide-creator-p142). Raised at render AND by the dry-render preflight.",
		RemediationSteps: []string{
			"Reduce the number of series, or group the tail into an \"Other\" category.",
			"Or widen the chart cell to give the legend more room.",
		},
	},
	{
		Code:        "chart.overflow_suppressed",
		Summary:     "Chart elements that would overflow the cell were suppressed.",
		Severity:    "review",
		WhenEmitted: "svggen layout pass drops or clips elements that would extend beyond the cell.",
		RemediationSteps: []string{
			"Widen the chart cell.",
			"Or reduce data/series count so the chart fits.",
		},
	},
	{
		Code:        "diagram.data_key_ignored",
		Summary:     "A native diagram's data carries a key the diagram never reads, so its text is not drawn.",
		Severity:    "review",
		WhenEmitted: "A business_model_canvas data (or data.boxes) key is none of the nine sections or their accepted spellings (customer_relations / customer_relationships, value_propositions / value_proposition, ...); the canvas renders without it.",
		RemediationSteps: []string{
			"Rename the key to the section it belongs to; fix.params.did_you_mean names the closest accepted key when there is one.",
			"Or remove the key if its content is not meant to be on the canvas.",
		},
		RelatedCodes: []string{"PATTERN_UNKNOWN_FIELD"},
	},
	{
		Code:        "diagram.items_dropped",
		Summary:     "Authored diagram items did not fit and were omitted from the rendered visual.",
		Severity:    "refuse",
		WhenEmitted: "A Venn circle's item list exceeds the space available in its resolved template or grid-cell frame.",
		RemediationSteps: []string{
			"Reduce or shorten the items in the affected circle.",
			"Widen or heighten the diagram frame, or move the detail to a text column beside it.",
		},
	},
	{
		Code:        "diagram.region_overflow",
		Summary:     "A diagram caption could not fit inside the region it labels and crosses the region's outline.",
		Severity:    "review",
		WhenEmitted: "A Venn intersection caption (field intersections.<key>) does not fit inside its lens or pairwise / triple region at a readable size, even after the renderer shrank it to the floor, re-broke its lines, moved it along the region and (two circles, overlap_ratio not set) widened the overlap.",
		RemediationSteps: []string{
			"Shorten the caption named in fix.params.label.",
			"When fix.params.overlap_ratio is present, set data.overlap_ratio to it (or remove your overlap_ratio so the renderer can widen the overlap itself).",
			"Move the shared detail to a callout or text column beside the diagram, or use matrix_2x2 / comparison-2col instead.",
		},
	},
	{
		Code:        "diagram.quadrant_position_defaulted",
		Summary:     "A matrix quadrant named a position that is none, or none beside quadrants that name one, and was placed by its list index.",
		Severity:    "review",
		WhenEmitted: "A matrix_2x2 quadrant provides a position other than top-left, top-right, bottom-left, or bottom-right (underscore aliases are accepted), or omits position in a list where another quadrant names one. A list in which no quadrant names a position is read in list order (top-left, top-right, bottom-left, bottom-right) and is not reported.",
		RemediationSteps: []string{
			"Set data.quadrants[i].position to fix.params.value, or to the quadrant you meant.",
			"Or remove position from every quadrant and list them in the order top-left, top-right, bottom-left, bottom-right.",
		},
	},

	// ---- Template-validation codes (emitted by validate-template; TPL.* namespace) ----

	{
		Code:        "TEMPLATE_METADATA_PARSE",
		Summary:     "The template's embedded metadata file could not be read or parsed.",
		Severity:    "review",
		WhenEmitted: "validate-template reads ppt/go-slide-creator-metadata.json and finds it missing, unreadable, or not valid JSON. The template still works using inferred defaults.",
		RemediationSteps: []string{
			"Regenerate the template's metadata with mktemplate, or fix the malformed JSON in ppt/go-slide-creator-metadata.json.",
			"If the template was hand-authored without metadata, ignore this warning — layout capabilities are inferred from the slide layouts.",
		},
		RelatedCodes: []string{"TEMPLATE_METADATA_VERSION"},
	},
	{
		Code:        "TEMPLATE_METADATA_VERSION",
		Summary:     "The template metadata declares a version outside the supported range.",
		Severity:    "review",
		WhenEmitted: "validate-template parses the metadata version and finds it below the minimum or above the maximum supported by this build.",
		RemediationSteps: []string{
			"Re-export the template with a compatible tool version, or edit the \"version\" field in the metadata to a supported value.",
			"Upgrade json2pptx if the template was produced by a newer release.",
		},
		RelatedCodes: []string{"TEMPLATE_METADATA_PARSE"},
	},
	{
		Code:        "TEMPLATE_ASPECT_RATIO_INVALID",
		Summary:     "The metadata aspect_ratio is not in WIDTH:HEIGHT form.",
		Severity:    "review",
		WhenEmitted: "validate-template finds an aspect_ratio that does not match a numeric WIDTH:HEIGHT pattern (e.g. \"16:9\"). The default 16:9 is used instead.",
		RemediationSteps: []string{
			"Set aspect_ratio to a numeric ratio like \"16:9\" or \"4:3\" in the template metadata.",
		},
		ExampleBefore: `{"aspect_ratio":"16x9"}`,
		ExampleAfter:  `{"aspect_ratio":"16:9"}`,
	},
	{
		Code:        "TEMPLATE_LAYOUT_HINT_INVALID",
		Summary:     "A layout hint in the metadata is malformed or contradicts the template's layouts.",
		Severity:    "review",
		WhenEmitted: "validate-template finds a layout_hints entry with an empty key, a negative max_bullets or max_chars, or one that contradicts the template: a key that matches no layout, a colliding alias, a slot idx the layout lacks, or an unknown variant_of or selection. The contradicting entries fail validation.",
		RemediationSteps: []string{
			"Give every layout_hints entry a non-empty layout key.",
			"Set max_bullets and max_chars to non-negative integers (0 means \"no hint\").",
			"Key each hint by a layout's slideLayoutN id or display name, keep aliases unique and distinct from canonical layout ids, and point slots and variant_of at things the template has.",
		},
		ExampleBefore: `{"layout_hints":{"content":{"max_bullets":-1}}}`,
		ExampleAfter:  `{"layout_hints":{"content":{"max_bullets":6}}}`,
	},
	{
		Code:        "TEMPLATE_GRID_INVALID",
		Summary:     "A template metadata grid value is out of range and is ignored.",
		Severity:    "review",
		WhenEmitted: "validate-template finds a grid key outside its accepted range: margin_pct 0-25, columns 0-24, gutter_pt 0-72, title_gap_pt 0-144. The engine ignores that key and applies its default (placeholder-derived margin, 12 columns, 8pt gutter, 18pt title gap).",
		RemediationSteps: []string{
			"Set the key inside its range in the template metadata's grid block, or remove it to take the engine default.",
		},
		ExampleBefore: `{"grid":{"gutter_pt":-4}}`,
		ExampleAfter:  `{"grid":{"gutter_pt":12}}`,
	},
	{
		Code:        "TEMPLATE_SECTION_NUMBER_NAMING",
		Summary:     "A section-header layout has a decorative number placeholder that is not named \"Section Number\".",
		Severity:    "review",
		WhenEmitted: "validate-template finds, on a section-header layout, a small high-position body placeholder with a large font (the signature of a decorative number frame) that is not named \"Section Number\". The engine's normalizer skips shapes named \"Section Number\"; a misnamed one is treated as body text and corrupted.",
		RemediationSteps: []string{
			"Rename the placeholder to \"Section Number\" in the template's slide layout so the engine preserves it.",
			"If the placeholder is genuinely body text, ignore this warning.",
		},
	},
	{
		Code:        "TEMPLATE_LAYOUTMAP_STALE",
		Summary:     "A layout-map sidecar exists for the template but is ignored, so its never-list and stored layout map are not in force.",
		Severity:    "review",
		WhenEmitted: "Template analysis finds a <template>.layoutmap.json (beside the template, or in JSON2PPTX_LAYOUTMAP_DIR or the config layoutmaps/ directory) that was verified against different layouts than the file now has (its template_sha256 and layout_fingerprint both differ), or that cannot be read. Every layout the reviewer excluded is selectable again.",
		RemediationSteps: []string{
			"If the template legitimately changed, re-run json2pptx onboard-template <template.pptx> --layout-map <file> to verify the entries against the new file and store them again.",
			"If only the file was re-saved, restore the original or re-run the same command; a re-save that keeps the layouts unchanged does not trigger this finding.",
		},
	},
	{
		Code:        "TEMPLATE_CANVAS_RESCALED",
		Summary:     "The template's layouts were drawn for a canvas far smaller than its slide size and were scaled to the slide.",
		Severity:    "review",
		WhenEmitted: "Template analysis finds masters and layouts whose shapes fill a standard design canvas (for example 10 x 7.5 in) that is at most 60% of the slide's width and 80% of its height (p:sldSz, for example 20 x 11.25 in). Read as authored, every frame the engine builds content in would sit in the slide's top-left corner; the engine scales the layouts' geometry, indents and text sizes to the slide instead, in memory and in the written deck (the template file is not changed).",
		RemediationSteps: []string{
			"No action is needed to render: content fills the slide. Check the first render for pictures in layouts, which are scaled with the layout and may be stretched.",
			"To remove the finding, re-save the template in its design tool at the slide size it declares, or set the slide size to the layouts' canvas.",
		},
	},
}

// findingMetaRegistry indexes findingMetas by Code (init() functions in the
// errors_*.go files add their own entries). A duplicate code panics.
var findingMetaRegistry = indexFindingMetas(findingMetas)

func indexFindingMetas(metas []FindingMeta) map[string]FindingMeta {
	m := make(map[string]FindingMeta, len(metas)+32)
	for _, meta := range metas {
		if _, dup := m[meta.Code]; dup {
			panic("patterns: duplicate finding meta for code " + meta.Code)
		}
		m[meta.Code] = meta
	}
	return m
}
