package template

import (
	"path/filepath"
	"slices"

	"github.com/sebahrens/json2pptx/internal/types"
)

// ParseMetadataWithBesideSidecar reads the metadata that would be loaded if
// data were published at the beside-template sidecar path. It keeps any
// higher-priority override and the lower-priority metadata sources in place.
func ParseMetadataWithBesideSidecar(r *Reader, path string, data []byte) (*types.TemplateMetadata, error) {
	sidecars := ReadMetadataSidecars(r.path)
	sidecars.documents = slices.Clone(sidecars.documents)
	path = filepath.Clean(path)
	replaced := false
	for i, doc := range sidecars.documents {
		if filepath.Clean(doc.source.Path) == path {
			sidecars.documents[i] = metadataDocument{source: doc.source, data: data}
			replaced = true
		}
	}
	if !replaced {
		at := 0
		if len(sidecars.documents) > 0 && sidecars.documents[0].source.Kind == MetadataSourceFlag {
			at++
		}
		sidecars.documents = slices.Insert(sidecars.documents, at, metadataDocument{
			source: MetadataSource{Kind: MetadataSourceBeside, Path: path},
			data:   data,
		})
	}
	md, _, err := parseMetadataSources(r, sidecars)
	return md, err
}
