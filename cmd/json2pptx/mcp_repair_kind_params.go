package main

// repairKind is one executable repair_slide fix kind: the function that applies
// it and the parameter help get_capabilities serves for it.
type repairKind struct {
	apply func(*PresentationInput, int, repairFixInput) appliedFix
	help  string
}

// paramsApply adapts an applier that reads only the fix's params.
func paramsApply(f func(*PresentationInput, int, map[string]any) appliedFix) func(*PresentationInput, int, repairFixInput) appliedFix {
	return func(input *PresentationInput, slideIdx int, fix repairFixInput) appliedFix {
		return f(input, slideIdx, fix.Params)
	}
}

// repairKinds is the single table of executable fix kinds: applyRepairFix
// dispatches through it and repairFixKindParams (the per-kind parameter
// catalogue) is derived from it. It is served on demand by get_capabilities
// sections:["vocabularies"] as repair_fix_kind_params, not carried in
// repair_slide's tool description (go-slide-creator-fa3k8).
// TestRepairKindsMatchRegistry keeps it in step with patterns.ExecutableFixKinds.
//
// Filled by init: applyAutofixVisual re-enters applyRepairFix, which a
// package-level initializer would make an initialization cycle.
var repairKinds map[string]repairKind

// repairFixKindParams maps each executable kind to its parameter help.
var repairFixKindParams map[string]string

func init() {
	repairKinds = map[string]repairKind{
		// Text / title fits
		"reduce_text":      {apply: paramsApply(applyReduceText), help: "Truncate bullets/body text. Params: path (optional), max_items (int, bullets), max_length (int, text)."},
		"shorten_title":    {apply: paramsApply(applyShortenTitle), help: "Truncate a title. Params: path (optional), max_length or max_chars (int; max_chars is emitted by measured title-fit findings)."},
		"reduce_cell_text": {apply: paramsApply(applyReduceCellText), help: "Truncate a shape_grid cell, preserving markdown emphasis and ending with an ellipsis. Params: cell_path (JSON Pointer), max_chars (int)."},
		"renumber_bullets": {apply: paramsApply(applyRenumberBullets), help: "Number bullets sequentially, or remove typed numbers. Params: path (optional), strip (bool, optional)."},
		// Layout / pagination
		"split_at_row":  {apply: applyNativeContentSplit, help: "Split a table across pages (split_slide envelope). Params: path (optional), row (int, rows per page), title_suffix (optional), repeat_headers (bool, optional)."},
		"split_bullets": {apply: applyNativeContentSplit, help: "Split plain bullet columns verbatim across sibling slides, keeping nested children with parents. Params: max_items (positive int, per-column page budget). Requires equal nonempty column lengths; no path targeting or compound bullet content; refuses decks with numeric internal slide links. Other content repeats; notes/source stay on page one. Render every resulting page."},
		"swap_layout":   {apply: paramsApply(applySwapLayout), help: "Change the slide's layout_id. Params: layout_id (string, required)."},
		// Color / theme
		"use_one_of":         {apply: paramsApply(applyUseOneOf), help: "Replace a field value with a valid option. Params: path (string), value (string)."},
		"replace_color":      {apply: paramsApply(applyReplaceColor), help: "Replace one color in shape_grid fills or text. Params: from, to (colors), target (\"fill\" default or \"text\"), path (optional grid-cell JSON Pointer). Also accepts original_color/replacement_color from contrast findings."},
		"use_semantic_color": {apply: paramsApply(applyUseSemanticColor), help: "Replace a hex fill with a scheme color. Params: path (JSON Pointer, e.g. /slides/0/shape_grid/rows/0/cells/0/shape/fill), value (scheme name, e.g. accent1)."},
		// Pattern shape
		"split_pattern":       {apply: paramsApply(applySplitPattern), help: "Split a pattern slide. Params: first (count on slide 1; default half), title_part_2 (suffix), path (optional values-array key)."},
		"swap_pattern":        {apply: paramsApply(applySwapPattern), help: "Replace the slide's pattern. Params: to (required pattern name), values, overrides, cell_overrides (objects, optional)."},
		"reshape_grid":        {apply: paramsApply(applyReshapeGrid), help: "Adjust rows/columns. Params: rows (int), columns (int or []int); at least one required."},
		"set_pattern_style":   {apply: paramsApply(applySetPatternStyle), help: "Change the style variant in a pattern's overrides (e.g. timeline-horizontal dots to chevron). Params: style (string, required)."},
		"set_vertical_align":  {apply: paramsApply(applySetVerticalAlign), help: "Place a pattern block in its area. Params: align (center default, top, bottom, stretch)."},
		"set_image_width_pct": {apply: paramsApply(applySetImageWidthPct), help: "Widen an image-text-split picture. Params: pct (30-60)."},
		"set_max_height_pct":  {apply: paramsApply(applySetMaxHeightPct), help: "Cap pattern height to avoid overtall lanes. Params: max_height_pct (0 < n <= 100; ~35 for a sparse row)."},
		// Pattern values (field-level edits to slide.pattern.values)
		"rename_field":  {apply: paramsApply(applyRenameField), help: "Rename a top-level key in pattern values (or slide-level fields). Params: from, to (strings, required)."},
		"reshape_value": {apply: paramsApply(applyReshapeValue), help: "Replace an existing pattern-values field with a restructured value (e.g. array to object). Params: path (key in pattern.values), value (any), both required."},
		"provide_value": {apply: paramsApply(applyProvideValue), help: "Set a pattern-values field, creating the key if missing. Params: path (key in pattern.values), value (any), both required."},
		"replace_value": {apply: paramsApply(applyReplaceValue), help: "Replace an existing pattern-values field (typically to bring it within bounds). Params: path (key in pattern.values, or a /slides/N/pattern/values/... pointer for list-valued patterns), value (any), both required."},
		"reduce_items":  {apply: paramsApply(applyReduceItems), help: "Truncate an array. Params: path (array key), max_items (>0), confirm_semantic_change (bool). Fact loss requires confirmation or split_pattern."},
		"add_items":     {apply: paramsApply(applyAddItems), help: "Append items to a pattern-values array (created if missing). Params: path (array key), items (array), both required."},
		"resize_list":   {apply: paramsApply(applyResizeList), help: "Resize an array. Params: path (array key), count (>0), confirm_semantic_change (bool). Too few items requires add_items; fact loss is guarded."},
		"remove_key":    {apply: paramsApply(applyRemoveKey), help: "Remove a key from pattern overrides or values (overrides checked first). Params: key (string, required)."},
		"remove_field":  {apply: paramsApply(applyRemoveField), help: "Remove a top-level field from pattern values or slide-level fields. Params: path (field name, required)."},
		// Heuristic
		"autofix_visual": {apply: paramsApply(applyAutofixVisual), help: "Apply a heuristic fix for a visual QA category, trying each candidate fix kind in order until one succeeds. Params: category (required, e.g. text_overflow, contrast); other params are forwarded."},
	}
	repairFixKindParams = make(map[string]string, len(repairKinds))
	for name, kind := range repairKinds {
		repairFixKindParams[name] = kind.help
	}
}
