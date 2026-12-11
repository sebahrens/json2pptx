package patterns

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Picture references inside pattern values (go-slide-creator-hdpq).
//
// image-text-split established the contract — {path | url, alt}, resolved by
// the host exactly like a shape_grid image cell and cover-cropped into its
// frame. team-bios and pull-quote now take one too, so an "Our team" page and a
// customer quote with a headshot no longer have to be hand-built as a raw
// shape_grid, abandoning the pattern's own sizing.
//
// These helpers keep the three patterns saying the same thing about the same
// field rather than each spelling its own validation and schema.

// PhotoSchema is the {path | url, alt} reference shared by every pattern that
// takes a picture in its values. describe names the slot; altMax is the alt
// budget in runes.
func PhotoSchema(describe string, altMax int) *Schema {
	return ObjectSchema(map[string]*Schema{
		"path":        StringSchema(0).WithDescription("Local .png / .jpg file (relative paths resolve against the deck JSON directory)"),
		"url":         StringSchema(0).WithDescription("HTTPS image URL (downloaded and cached)"),
		"alt":         StringSchema(altMax).WithDescription("Alt text for screen readers"),
		"fit":         EnumSchema("cover", "contain"),
		"focal_point": ImageFocalPointSchema(),
	}, nil).WithAdditionalProperties(false).WithDescription(describe)
}

// validatePatternPhoto reports what is wrong with one picture reference: a
// reference with neither path nor url (which would silently render nothing),
// an over-long alt, or the overlay/text keys that only a shape_grid image cell
// accepts. A nil photo is valid — every pattern taking one falls back to a
// placeholder.
//
//nolint:unparam // altMax is the budget each pattern also publishes in its PhotoSchema; the patterns share one value today
func validatePatternPhoto(pattern, path string, img *jsonschema.GridImageInput, altMax int) []error {
	if img == nil {
		return nil
	}
	var errs []error
	if !img.FocalPoint.Valid() {
		errs = append(errs, newValidationError(pattern, path+".focal_point", ErrCodeInvalidShape, "focal_point x and y must be finite fractions in [0,1]", nil))
	}
	if err := validatePhotoFit(pattern, path, img.Fit); err != nil {
		errs = append(errs, err)
	}
	if strings.TrimSpace(img.Path) == "" && strings.TrimSpace(img.URL) == "" {
		errs = append(errs, newValidationError(pattern, path, ErrCodeRequired,
			pattern+": "+path+" needs a path or url (omit it to render the placeholder)",
			ProvideValueFix(path+".path")))
	}
	checkText(&errs, pattern, path+".alt", img.Alt, altMax, textOptional)
	if img.Overlay != nil || img.Text != nil {
		errs = append(errs, errUnknownKey(pattern, path, "overlay/text", "path, url, alt"))
	}
	return errs
}

// validatePhotoFit rejects a picture fit outside the shape_grid image
// vocabulary: "cover" (the default) or "contain".
func validatePhotoFit(pattern, path, fit string) error {
	switch fit {
	case "", "cover", "contain":
		return nil
	}
	return newValidationError(pattern, path+".fit", ErrCodeUnknownEnum,
		fmt.Sprintf("%s: %s.fit %q is not a fit; use \"cover\" (default) or \"contain\"", pattern, path, fit),
		UseOneOfFix(path+".fit", []string{"cover", "contain"}))
}

// patternPhotoCell builds the image cell for a resolved picture reference, or
// nil when the reference carries no source. defaultAlt is used when the author
// gave none.
func patternPhotoCell(img *jsonschema.GridImageInput, defaultAlt string) *jsonschema.GridCellInput {
	if img == nil || (strings.TrimSpace(img.Path) == "" && strings.TrimSpace(img.URL) == "") {
		return nil
	}
	alt := strings.TrimSpace(img.Alt)
	if alt == "" {
		alt = defaultAlt
	}
	return &jsonschema.GridCellInput{
		Image: &jsonschema.GridImageInput{Path: img.Path, URL: img.URL, Alt: alt, Fit: img.Fit, FocalPoint: img.FocalPoint},
	}
}

// ImageFocalPointSchema is shared by every photo-taking pattern.
func ImageFocalPointSchema() *Schema {
	return ObjectSchema(map[string]*Schema{"x": NumberSchema(0, 1), "y": NumberSchema(0, 1)}, []string{"x", "y"}).WithAdditionalProperties(false).WithDescription("Subject in source-image fractions; cover crops toward it. Omit for centered cover.")
}

// headshotDisc is the shared tint and initials ink of the people patterns'
// headshot placeholder: the accent's pale tint, with the accent as the
// initials ink where it reads on that tint (large bold text) and the measured
// theme ink otherwise. Without a theme the accent is kept.
func headshotDisc(ctx ExpandContext, accent string) (fillTone, string) {
	disc := inactiveTintTone(accent)
	ink := accent
	if ratio, ok := fillContrast(ctx, fillTone{Color: accent}, disc); ok && ratio < 4.5 {
		ink = readableTextOn(ctx, disc, accent)
	}
	return disc, ink
}

// headshotCell is the one people primitive team-bios and contact-directory
// share (go-slide-creator-q4fut): a real photo cover-cropped into a circle,
// or, without one, a circular disc in the accent tint carrying the bold
// initials (label) at labelSize in ink. Both are square ("contain") and
// centred in their cell.
func headshotCell(photo *jsonschema.GridImageInput, alt, label string, disc fillTone, ink string, labelSize float64) *jsonschema.GridCellInput {
	if cell := patternPhotoCell(photo, alt); cell != nil {
		cell.Fit = "contain"
		cell.Image.Geometry = "ellipse"
		return cell
	}
	textJSON := textBox{
		Paragraphs:    []textPara{{Content: label, Size: labelSize, Bold: true, Color: ink, Align: "ctr"}},
		Align:         "ctr",
		VerticalAlign: "ctr",
	}.json()
	return &jsonschema.GridCellInput{
		Fit: "contain",
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "ellipse",
			Fill:     disc.fillJSON(),
			Text:     textJSON,
		},
	}
}
