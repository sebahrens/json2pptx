package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// Enum validation for slide-level fields.
//
// These constraints mirror what the generator silently ignores: unknown
// transition types become no-ops, unknown speeds default to "med", unknown
// build values are ignored, and unknown background.fit values default to
// "cover". Rather than swallowing bad input, we surface it as a
// ValidationError with code "UNKNOWN_ENUM" and a fix suggestion listing the
// allowed values.
//
// The canonical published vocabularies live in enums.go; this file consumes
// them so the validator, schema, capabilities, and docs cannot drift.
// Aliases (e.g. "med" -> "medium") are accepted by the validator but never
// included in the error message's allowed list — agents are always nudged
// toward the canonical form.
// ---------------------------------------------------------------------------

// checkDeckEnumValues validates the top-level (deck-scope) enum fields:
// design_mode, accent_strategy and viewing_mode.
func checkDeckEnumValues(input *PresentationInput) []*patterns.ValidationError {
	var errs []*patterns.ValidationError
	deckEnums := []struct {
		field, value string
		allowed      []string
		aliases      map[string]string
	}{
		{"design_mode", input.DesignMode, canonicalDesignModes, designModeAliases},
		{"accent_strategy", input.AccentStrategy, canonicalAccentStrategies, accentStrategyAliases},
		{"viewing_mode", input.ViewingMode, canonicalViewingModes, viewingModeAliases},
		{"type_scale", input.TypeScale, canonicalTypeScales, nil},
		{"chart_output", input.ChartOutput, canonicalChartOutputs, nil},
	}
	for _, e := range deckEnums {
		if e.value == "" {
			continue
		}
		if err := checkEnum("/"+e.field, e.value, e.allowed, e.aliases); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, checkDeckLanguage(input.Language)...)
	errs = append(errs, checkThemeOverrideColors(input.ThemeOverride)...)
	return append(errs, checkThemeOverrideFonts(input.ThemeOverride)...)
}

// checkDeckLanguage rejects a deck language that is not a BCP 47 tag: it is
// written into the lang attribute of every run (go-slide-creator-0ul3r).
func checkDeckLanguage(lang string) []*patterns.ValidationError {
	if lang == "" {
		return nil
	}
	if _, ok := generator.NormalizeLanguage(lang); ok {
		return nil
	}
	return []*patterns.ValidationError{{
		Pattern: "input",
		Path:    "/language",
		Code:    string(diagnostics.CodeInvalidParameter),
		Message: fmt.Sprintf("invalid language %q for /language: use a BCP 47 tag such as en-US, de-CH or fr-FR", lang),
	}}
}

// checkThemeOverrideFonts rejects theme_override font names carrying control
// characters. They are written into the theme part's typeface attribute, and
// XML 1.0 cannot represent U+0000-U+001F (bar TAB/LF/CR) at all, so the
// result was an ill-formed theme1.xml while validate reported VALID
// (go-slide-creator-csclk.4).
func checkThemeOverrideFonts(override *ThemeInput) []*patterns.ValidationError {
	if override == nil {
		return nil
	}
	var errs []*patterns.ValidationError
	for _, f := range []struct{ key, value string }{
		{"title_font", override.TitleFont},
		{"body_font", override.BodyFont},
	} {
		if !strings.ContainsFunc(f.value, generator.IsFontNameControlRune) {
			continue
		}
		path := "/theme_override/" + f.key
		errs = append(errs, &patterns.ValidationError{
			Pattern: "input",
			Path:    path,
			Code:    string(diagnostics.CodeInvalidParameter),
			Message: fmt.Sprintf("invalid font name %q for %s: control characters cannot be written into the theme part", f.value, path),
		})
	}
	return errs
}

// checkThemeOverrideColors rejects theme_override colours that are not six
// hex digits. They are written into the theme part's srgbClr val attribute, so
// "#abc", "navy" or a value carrying quotes/markup produced an invalid or
// ill-formed theme1.xml while validate reported VALID
// (go-slide-creator-s1uvj.24).
func checkThemeOverrideColors(override *ThemeInput) []*patterns.ValidationError {
	if override == nil || len(override.Colors) == 0 {
		return nil
	}
	keys := make([]string, 0, len(override.Colors))
	for k := range override.Colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var errs []*patterns.ValidationError
	for _, k := range keys {
		v := override.Colors[k]
		if types.IsThemeOverrideHex(v) {
			continue
		}
		path := "/theme_override/colors/" + escapePointerSegment(k)
		errs = append(errs, &patterns.ValidationError{
			Pattern: "input",
			Path:    path,
			Code:    "invalid_color",
			Message: fmt.Sprintf("invalid color %q for %s: theme_override colors must be 6-digit hex like #1A2B3C (3-digit shorthand and color names are not accepted)", v, path),
		})
	}
	return errs
}

// checkInputEnumValues validates enum-constrained fields across all slides
// in a parsed PresentationInput. Returns ValidationError warnings for any
// field with a value not in its allowed set.
func checkInputEnumValues(input *PresentationInput) []*patterns.ValidationError {
	errs := checkDeckEnumValues(input)

	allowedTransitions := canonicalTransitions()

	for i, slide := range input.Slides {
		prefix := slidepath.Slide(i)

		if slide.SlideType != "" {
			if err := checkEnum(prefix+"/slide_type", slide.SlideType, canonicalSlideTypes, slideTypeAliases); err != nil {
				errs = append(errs, annotateSlideTypeLayoutName(err, slide.SlideType))
			}
		}
		if slide.Transition != "" {
			if err := checkEnum(prefix+"/transition", slide.Transition, allowedTransitions, transitionAliases); err != nil {
				errs = append(errs, err)
			}
		}
		if slide.TransitionSpeed != "" {
			if err := checkEnum(prefix+"/transition_speed", slide.TransitionSpeed, canonicalTransitionSpeeds, transitionSpeedAliases); err != nil {
				errs = append(errs, err)
			}
		}
		if slide.TakeawayPlacement != "" {
			if err := checkEnum(prefix+"/takeaway_placement", slide.TakeawayPlacement, canonicalTakeawayPlacements, nil); err != nil {
				errs = append(errs, err)
			}
		}
		if slide.Build != "" {
			if err := checkEnum(prefix+"/build", slide.Build, canonicalBuilds, buildAliases); err != nil {
				errs = append(errs, err)
			}
		}
		if slide.Background != nil && slide.Background.Fit != "" {
			if err := checkEnum(prefix+"/background/fit", slide.Background.Fit, canonicalBackgroundFits, backgroundFitAliases); err != nil {
				errs = append(errs, err)
			}
		}
		errs = append(errs, checkGridTypeScaleEnums(slide.ShapeGrid, prefix+"/shape_grid")...)
		errs = append(errs, checkNativeImageFitEnums(slide.Content, prefix)...)
	}
	return errs
}

func checkNativeImageFitEnums(contents []ContentInput, prefix string) []*patterns.ValidationError {
	var errs []*patterns.ValidationError
	for ci, content := range contents {
		if content.Type != "image" {
			continue
		}
		image := content.ImageValue
		field := "image_value"
		if image == nil && len(content.Value) > 0 {
			var legacy ImageInput
			if json.Unmarshal(content.Value, &legacy) != nil {
				continue
			}
			image = &legacy
			field = "value"
		}
		if image != nil && image.Fit != "" {
			if err := checkEnum(fmt.Sprintf("%s/content/%d/%s/fit", prefix, ci, field), image.Fit, generator.ValidImageFits(), nil); err != nil {
				errs = append(errs, err)
			}
		}
		if image != nil && !image.FocalPoint.Valid() {
			errs = append(errs, &patterns.ValidationError{Pattern: "input", Path: fmt.Sprintf("%s/content/%d/%s/focal_point", prefix, ci, field), Code: string(diagnostics.CodeInvalidParameter), Message: "focal_point x and y must be finite fractions in [0,1]"})
		}
	}
	return errs
}

// checkLayerTypeScaleEnums checks the type_scale of each layer shape of a cell.
func checkLayerTypeScaleEnums(layers []jsonschema.LayerInput, cellPath string) []*patterns.ValidationError {
	var out []*patterns.ValidationError
	for li, layer := range layers {
		if layer.Shape == nil || layer.Shape.TypeScale == "" {
			continue
		}
		if err := checkEnum(fmt.Sprintf("%s/layers/%d/shape/type_scale", cellPath, li), layer.Shape.TypeScale, canonicalTypeScales, nil); err != nil {
			out = append(out, err)
		}
	}
	return out
}

func checkGridTypeScaleEnums(grid *jsonschema.ShapeGridInput, path string) []*patterns.ValidationError {
	if grid == nil {
		return nil
	}
	var out []*patterns.ValidationError
	if grid.TypeScale != "" {
		if err := checkEnum(path+"/type_scale", grid.TypeScale, canonicalTypeScales, nil); err != nil {
			out = append(out, err)
		}
	}
	for ri, row := range grid.Rows {
		for ci, cell := range row.Cells {
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", path, ri, ci)
			if cell.Shape != nil && cell.Shape.TypeScale != "" {
				if err := checkEnum(cellPath+"/shape/type_scale", cell.Shape.TypeScale, canonicalTypeScales, nil); err != nil {
					out = append(out, err)
				}
			}
			out = append(out, checkLayerTypeScaleEnums(cell.Layers, cellPath)...)
			if cell.Composite != nil && cell.Composite.Text != nil && cell.Composite.Text.TypeScale != "" {
				if err := checkEnum(cellPath+"/composite/text/type_scale", cell.Composite.Text.TypeScale, canonicalTypeScales, nil); err != nil {
					out = append(out, err)
				}
			}
			out = append(out, checkGridTypeScaleEnums(cell.Grid, cellPath+"/grid")...)
		}
	}
	return out
}

// checkEnum validates a single value against a canonical set plus an optional
// alias map. Returns nil if the value matches either a canonical value or an
// alias key (case-insensitive). On failure, the error message and the
// fix.allowed payload list only canonical values — aliases are accepted but
// never advertised so agents converge on the canonical form.
func checkEnum(path, value string, canonical []string, aliases map[string]string) *patterns.ValidationError {
	lower := strings.ToLower(value)
	for _, a := range canonical {
		if lower == a {
			return nil
		}
	}
	if _, ok := aliases[lower]; ok {
		return nil
	}
	return &patterns.ValidationError{
		Pattern: "input",
		Path:    path,
		Code:    patterns.ErrCodeUnknownEnum,
		Message: fmt.Sprintf("unknown value %q for %s (allowed: %s)", value, path, strings.Join(canonical, ", ")),
		Fix: &patterns.FixSuggestion{
			Kind: "use_one_of",
			Params: map[string]any{
				"allowed": canonical,
			},
		},
	}
}

// annotateSlideTypeLayoutName upgrades an UNKNOWN_ENUM on slide_type when the
// rejected value is a canonical LAYOUT name.
//
// "closing" is the reported case (go-slide-creator-ejh5u): it appears in
// canonical_layout_ids, in chrome.page_numbers.skip, as a DeckSpec kind and in
// get_started's notes, so an author reasonably writes slide_type: "closing" —
// and got back a list of nine slide types that does not contain the word, with
// no hint that the working spelling is one field over. The same is true of
// every other canonical layout name ("quote", "agenda", "image-left", …), so the
// rule is general: the value is not wrong, the field is.
func annotateSlideTypeLayoutName(err *patterns.ValidationError, value string) *patterns.ValidationError {
	if err == nil || !layout.IsCanonicalName(value) {
		return err
	}
	err.Message = fmt.Sprintf(
		"%q is a canonical LAYOUT name, not a slide_type: move it to layout_id (allowed slide_type values: %s)",
		value, strings.Join(canonicalSlideTypes, ", "))
	err.Fix = &patterns.FixSuggestion{
		Kind: "rename_field",
		Params: map[string]any{
			"from":         "slide_type",
			"to":           "layout_id",
			"did_you_mean": "layout_id",
			"value":        value,
			"allowed":      canonicalSlideTypes,
		},
	}
	return err
}
