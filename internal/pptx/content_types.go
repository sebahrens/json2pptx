// Package pptx provides PPTX file manipulation primitives.
package pptx

import (
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
)

// Common content type MIME strings used in PPTX files.
const (
	// Image content types
	ContentTypePNG  = "image/png"
	ContentTypeJPEG = "image/jpeg"
	ContentTypeGIF  = "image/gif"
	ContentTypeBMP  = "image/bmp"
	ContentTypeTIFF = "image/tiff"
	ContentTypeWEBP = "image/webp"
	ContentTypeSVG  = "image/svg+xml"
	ContentTypeEMF  = "image/x-emf"

	// OOXML content types
	ContentTypePresentationMain = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	ContentTypeSlide            = "application/vnd.openxmlformats-officedocument.presentationml.slide+xml"
	ContentTypeSlideLayout      = "application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"
	ContentTypeNotesSlide       = "application/vnd.openxmlformats-officedocument.presentationml.notesSlide+xml"
	ContentTypeRelationships    = "application/vnd.openxmlformats-package.relationships+xml"
)

// Template main-part content types: a .potx / .potm package declares its
// presentation part with one of these instead of ContentTypePresentationMain.
const (
	ContentTypeTemplateMain      = "application/vnd.openxmlformats-officedocument.presentationml.template.main+xml"
	ContentTypeTemplateMainMacro = "application/vnd.ms-powerpoint.template.macroEnabled.main+xml"
)

// IsTemplateMainContentType reports whether contentType is a PowerPoint
// template (.potx / .potm) main-part content type.
func IsTemplateMainContentType(contentType string) bool {
	return contentType == ContentTypeTemplateMain || contentType == ContentTypeTemplateMainMacro
}

// ContentTypesPath is the fixed path for the [Content_Types].xml file.
const ContentTypesPath = "[Content_Types].xml"

// extensionContentTypes maps file extensions to their default content types.
var extensionContentTypes = map[string]string{
	"png":  ContentTypePNG,
	"jpg":  ContentTypeJPEG,
	"jpeg": ContentTypeJPEG,
	"gif":  ContentTypeGIF,
	"bmp":  ContentTypeBMP,
	"tiff": ContentTypeTIFF,
	"tif":  ContentTypeTIFF,
	"webp": ContentTypeWEBP,
	"svg":  ContentTypeSVG,
	"emf":  ContentTypeEMF,
	"xml":  "application/xml",
	"rels": ContentTypeRelationships,
}

// ContentTypes manages the [Content_Types].xml file.
// It tracks extension-based defaults and part-specific overrides.
type ContentTypes struct {
	defaults  map[string]string // extension (lowercase, no dot) -> content type
	overrides map[string]string // part name -> content type
}

// ParseContentTypes parses a [Content_Types].xml file.
func ParseContentTypes(data []byte) (*ContentTypes, error) {
	var ctXML ContentTypesXML
	if err := xml.Unmarshal(data, &ctXML); err != nil {
		return nil, fmt.Errorf("failed to parse [Content_Types].xml: %w", err)
	}

	ct := &ContentTypes{
		defaults:  make(map[string]string),
		overrides: make(map[string]string),
	}

	for _, def := range ctXML.Defaults {
		ext := strings.ToLower(def.Extension)
		ct.defaults[ext] = def.ContentType
	}

	for _, ovr := range ctXML.Overrides {
		ct.overrides[ovr.PartName] = ovr.ContentType
	}

	return ct, nil
}

// HasDefault checks if a default content type exists for an extension.
func (ct *ContentTypes) HasDefault(extension string) bool {
	ext := normalizeExtension(extension)
	_, exists := ct.defaults[ext]
	return exists
}

// Default returns the default content type for an extension.
// Returns empty string if no default is registered.
func (ct *ContentTypes) Default(extension string) string {
	ext := normalizeExtension(extension)
	return ct.defaults[ext]
}

// HasOverride checks if a part has a content type override.
func (ct *ContentTypes) HasOverride(partName string) bool {
	_, exists := ct.overrides[partName]
	return exists
}

// Override returns the content type override for a part.
// Returns empty string if no override is registered.
func (ct *ContentTypes) Override(partName string) string {
	return ct.overrides[partName]
}

// ContentType returns the content type for a part, checking overrides first.
// Falls back to extension-based defaults if no override exists.
// Returns empty string if no content type can be determined.
func (ct *ContentTypes) ContentType(partName string) string {
	// Check override first
	if contentType := ct.overrides[partName]; contentType != "" {
		return contentType
	}

	// Fall back to extension default
	ext := filepath.Ext(partName)
	return ct.Default(ext)
}

// normalizeExtension normalizes an extension to lowercase without leading dot.
func normalizeExtension(extension string) string {
	ext := strings.ToLower(extension)
	return strings.TrimPrefix(ext, ".")
}
