package generator

import (
	"encoding/xml"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// defaultContentTypesByExt gives the content type the generator declares for a
// part extension a template carries without declaring it.
var defaultContentTypesByExt = map[string]string{
	"rels": pptx.ContentTypeRelationships,
	"xml":  "application/xml",
	"json": "application/json",
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"bmp":  "image/bmp",
	"tif":  "image/tiff",
	"tiff": "image/tiff",
	"webp": "image/webp",
	"svg":  "image/svg+xml",
	"emf":  "image/x-emf",
	"wmf":  "image/x-wmf",
	"bin":  "application/vnd.openxmlformats-officedocument.presentationml.printerSettings",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// ensureContentTypeDefaults adds a Default for every part extension that the
// package carries but [Content_Types].xml does not cover: OPC gives every part
// a content type, and a template written by LibreOffice 5.1 declares each part
// (relationship parts included) by Override only, while the generator writes
// new .rels parts of its own; a designer template can ship a .json metadata part with
// no declaration (go-slide-creator-2u7m6, ryotw). The relationships Default is
// always ensured. An extension with no known content type is left alone.
func ensureContentTypeDefaults(ctData []byte, parts []string) ([]byte, error) {
	var contentTypes pptx.ContentTypesXML
	if err := xml.Unmarshal(ctData, &contentTypes); err != nil {
		return nil, fmt.Errorf("failed to parse [Content_Types].xml: %w", err)
	}
	defaults := map[string]bool{}
	for _, d := range contentTypes.Defaults {
		defaults[strings.ToLower(d.Extension)] = true
	}
	overrides := map[string]bool{}
	for _, o := range contentTypes.Overrides {
		overrides[strings.TrimPrefix(o.PartName, "/")] = true
	}
	need := map[string]bool{"rels": true}
	for _, name := range parts {
		if name == pptx.ContentTypesPath || strings.HasSuffix(name, "/") || overrides[name] {
			continue
		}
		if ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), ".")); ext != "" {
			need[ext] = true
		}
	}
	exts := make([]string, 0, len(need))
	for ext := range need {
		if defaults[ext] {
			continue
		}
		if _, known := defaultContentTypesByExt[ext]; known {
			exts = append(exts, ext)
		}
	}
	if len(exts) == 0 {
		return ctData, nil
	}
	sort.Strings(exts)
	for _, ext := range exts {
		contentTypes.Defaults = append(contentTypes.Defaults, pptx.ContentTypeDefault{
			Extension: ext, ContentType: defaultContentTypesByExt[ext],
		})
	}
	out, err := xml.Marshal(contentTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal [Content_Types].xml: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}
