package main

import (
	"fmt"
	"io"

	"github.com/sebahrens/json2pptx/internal/onboard"
	"github.com/sebahrens/json2pptx/internal/template"
)

// runOnboardBrand is `onboard-template --derive-brand`: harvest the brand a
// deck carries on its slides (typefaces, palette, page colours) into the theme
// of a copy written to --output (go-slide-creator-2lzcn).
func runOnboardBrand(o onboardOptions, stdout io.Writer) error {
	brand, err := onboard.DeriveBrand(o.TemplatePath)
	if err != nil {
		return err
	}
	if !brand.Eligible {
		if o.JSON {
			if err := fprintJSONIndent(stdout, brand); err != nil {
				return err
			}
		} else {
			brand.Summary(stdout)
		}
		return fmt.Errorf("onboard-template --derive-brand: nothing to harvest: %s", brand.Reason)
	}
	if err := onboard.ApplyBrand(o.TemplatePath, o.Output, brand); err != nil {
		return fmt.Errorf("derive brand: %w", err)
	}
	// The derived file must still open and parse as a template.
	reader, err := template.OpenTemplate(o.Output)
	if err != nil {
		return fmt.Errorf("derive brand: reopen %s: %w", o.Output, err)
	}
	_, perr := template.ParseLayouts(reader)
	_ = reader.Close()
	if perr != nil {
		return fmt.Errorf("derive brand: %s does not parse as a template: %w", o.Output, perr)
	}
	if o.JSON {
		return fprintJSONIndent(stdout, map[string]any{"output": o.Output, "brand": brand})
	}
	brand.Summary(stdout)
	_, err = fmt.Fprintf(stdout, "  derived template: %s\n", o.Output)
	return err
}
