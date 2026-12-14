package main

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// themeFontSubstitutionWarnings reports the template's fonts that fit
// measurement has to stand in for: the two theme latin fonts and every
// typeface a layout placeholder resolves to (a layout that names Georgia or
// Aptos on its own title flows through the same stand-in path as the theme
// font; go-slide-creator-a5aoi). Each substituted family is reported once with
// the face it is measured with, which is not installed on this host: LibreOffice
// renders substitute their own (often wider) fallback, so a line that fits in
// measurement can wrap in a render with no finding explaining why
// (go-slide-creator-csclk.95). A family with an exact metric twin is not a
// substitute: Arial (embedded Liberation Sans), Calibri (Carlito), Cambria
// (Caladea), Times New Roman and Courier New (Liberation Serif / Mono) when
// present, or whatever the font_map of the config or the template declares
// exact (go-slide-creator-tl7vf, go-slide-creator-x5oj9).
func themeFontSubstitutionWarnings(theme types.ThemeInfo, layouts ...types.LayoutMetadata) []string {
	var out []string
	seen := map[string]bool{}
	for _, font := range templateFontFaces(theme, layouts) {
		key := strings.ToLower(font)
		if seen[key] {
			continue
		}
		seen[key] = true
		ff, resolved, substituted := fontcache.Resolve(font, "Arial")
		if ff == nil || !substituted {
			continue
		}
		out = append(out, fmt.Sprintf(
			"FONT_SUBSTITUTED: template font %q is not installed on this host; fit measurement uses %q and LibreOffice renders substitute their own fallback, so text in render_* images may wrap differently than fit findings predict. Install %q (or a metric-compatible font), or map it to an installed face with font_map (config or template metadata), for faithful measurement and renders.",
			font, resolved, font))
	}
	return out
}

// templateFontFaces lists the distinct concrete latin typefaces of a template,
// theme fonts first: "+mj-lt" / "+mn-lt" references resolve to the theme's
// title and body font, a symbol or empty name is skipped.
func templateFontFaces(theme types.ThemeInfo, layouts []types.LayoutMetadata) []string {
	faces := []string{theme.TitleFont, theme.BodyFont}
	for _, l := range layouts {
		for _, ph := range l.Placeholders {
			switch f := strings.TrimSpace(ph.FontFamily); f {
			case "+mj-lt":
				faces = append(faces, theme.TitleFont)
			case "+mn-lt":
				faces = append(faces, theme.BodyFont)
			default:
				faces = append(faces, f)
			}
		}
	}
	var out []string
	for _, f := range faces {
		if f = strings.TrimSpace(f); f != "" && !strings.HasPrefix(f, "+") {
			out = append(out, f)
		}
	}
	return out
}

// maxPreviewFontsNamed is how many fonts the preview finding names.
const maxPreviewFontsNamed = 3

// previewFontFindings is the one deck-level finding saying which template
// fonts the preview renderer stands in for, so an agent that sees another face
// in render_deck_thumbnails does not take it for a defect of the deck: the
// .pptx names the real font and PowerPoint shows it (go-slide-creator-5fap4).
// It reads the same stand-in table as FONT_SUBSTITUTED and is empty when every
// font has an installed face or an exact metric twin.
func previewFontFindings(theme types.ThemeInfo, layouts []types.LayoutMetadata) []patterns.FitFinding {
	var fonts, standIns []string
	seen := map[string]bool{}
	for _, font := range templateFontFaces(theme, layouts) {
		key := strings.ToLower(font)
		if seen[key] {
			continue
		}
		seen[key] = true
		if ff, resolved, substituted := fontcache.Resolve(font, "Arial"); ff != nil && substituted {
			fonts, standIns = append(fonts, font), append(standIns, resolved)
		}
	}
	if len(fonts) == 0 {
		return nil
	}
	named := make([]string, 0, maxPreviewFontsNamed)
	for i := 0; i < len(fonts) && i < maxPreviewFontsNamed; i++ {
		named = append(named, fmt.Sprintf("%q (measured as %q)", fonts[i], standIns[i]))
	}
	more := ""
	if len(fonts) > maxPreviewFontsNamed {
		more = fmt.Sprintf(" and %d more", len(fonts)-maxPreviewFontsNamed)
	}
	return []patterns.FitFinding{{
		ValidationError: patterns.ValidationError{
			Code: patterns.ErrCodeFontSubstitutedInPreview, Path: "",
			Message: fmt.Sprintf("template font %s%s is not installed here: fit is measured with the stand-in, and the preview renderer picks its own face for each run, so one slide can show a serif title and the next a sans. PowerPoint shows the real font. Not a defect of the deck; leave room on tight lines",
				strings.Join(named, ", "), more),
		},
		Action: "review",
	}}
}
