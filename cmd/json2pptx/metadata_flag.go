package main

import (
	"flag"
	"os"

	"github.com/sebahrens/json2pptx/internal/template"
)

// metadataFlagName is the flag that names a template metadata sidecar.
const metadataFlagName = "metadata"

// metadataFlag registers --metadata FILE: a JSON document of the embedded
// metadata part's schema, merged over every template the command opens, above
// the sidecar beside the template and the metadata directories
// (go-slide-creator-mewec).
func metadataFlag(fs *flag.FlagSet) *string {
	return fs.String(metadataFlagName, "", "Template metadata sidecar (JSON, the schema of the embedded metadata part) merged over the template's metadata; wins over <template>.metadata.json beside the template and over $"+template.MetadataDirEnv)
}

// applyMetadataFlag makes the parsed --metadata file the process-wide
// override. A flag set without --metadata is left alone.
func applyMetadataFlag(fs *flag.FlagSet) error {
	f := fs.Lookup(metadataFlagName)
	if f == nil || f.Value.String() == "" {
		return nil
	}
	path := f.Value.String()
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		return cliNotFound("--metadata %s: not a readable file", path)
	}
	template.SetMetadataOverride(path)
	return nil
}
