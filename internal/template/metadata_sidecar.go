package template

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// A designer's template is used unmodified: the metadata that cannot live in
// the file (preferred_for, semantic_accents, surface_tints, data_palette,
// layout_hints, and any key added later) is read from a sidecar of the same
// schema as the embedded part and merged over it, field by field, the sidecar
// winning (go-slide-creator-mewec). One mechanism carries every key: a new
// metadata field needs no loader change.
const (
	// MetadataSidecarSuffix names the sidecar beside the template:
	// <template>.metadata.json.
	MetadataSidecarSuffix = ".metadata.json"
	// MetadataDirEnv overrides the directories searched for
	// <template-name>.json (a path list).
	MetadataDirEnv = "JSON2PPTX_TEMPLATE_METADATA_DIR"
	// metadataSub is the config sub-directory searched after the env override.
	metadataSub = "template-metadata"
)

// Metadata source kinds.
const (
	MetadataSourceEmbedded = "embedded"
	MetadataSourceBeside   = "beside-template"
	MetadataSourceDir      = "metadata-dir"
	MetadataSourceFlag     = "--metadata"
)

// MetadataSource is one document merged into a template's metadata.
type MetadataSource struct {
	Kind string `json:"kind"`
	Path string `json:"path,omitempty"`
}

// metadataOverride is the file --metadata names for this process.
var metadataOverride atomic.Value // string

// SetMetadataOverride makes every template opened afterwards merge the JSON
// file at path over its metadata, above every other sidecar (--metadata FILE).
// An empty path clears it.
func SetMetadataOverride(path string) { metadataOverride.Store(path) }

func metadataOverridePath() string {
	p, _ := metadataOverride.Load().(string)
	return p
}

// templateStem is the template's file name without its extension, compared
// case-insensitively (Brand.PPTX and brand.pptx are the same template).
func templateStem(templatePath string) string {
	base := filepath.Base(templatePath)
	if strings.EqualFold(filepath.Ext(base), ".pptx") {
		base = base[:len(base)-len(filepath.Ext(base))]
	}
	return base
}

// MetadataSidecarPaths lists the sidecar files that exist for the template,
// nearest first: --metadata, the file beside the template, then the first
// <dir>/<template-name>.json of the metadata directories (JSON2PPTX_TEMPLATE_
// METADATA_DIR, the per-OS config directory's template-metadata/, the legacy
// ~/.json2pptx/template-metadata/).
func MetadataSidecarPaths(templatePath string) []MetadataSource {
	var out []MetadataSource
	seen := map[string]bool{}
	add := func(kind, p string) {
		if seen[p] {
			return
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			seen[p] = true
			out = append(out, MetadataSource{Kind: kind, Path: p})
		}
	}
	if p := metadataOverridePath(); p != "" {
		add(MetadataSourceFlag, p)
	}
	if templatePath == "" {
		return out
	}
	stem := templateStem(templatePath)
	add(MetadataSourceBeside, filepath.Join(filepath.Dir(templatePath), stem+MetadataSidecarSuffix))
	for _, c := range userdirs.Current().Dirs(userdirs.KindConfig, metadataSub, MetadataDirEnv) {
		before := len(out)
		add(MetadataSourceDir, filepath.Join(c.Path, stem+".json"))
		if len(out) > before {
			break // the first directory that has the file wins
		}
	}
	// Layout descriptions stored in the cache folder (a shipped template, or a
	// folder that cannot be written) are the farthest source.
	if p := labelsCachePath(templatePath, false); p != "" {
		add(MetadataSourceLabels, p)
	}
	return out
}

// sidecarDigest is mixed into a template's hash so every cache keyed by it
// (analysis, previews) is invalidated when a sidecar changes.
func sidecarDigest(templatePath string) string {
	srcs := MetadataSidecarPaths(templatePath)
	if len(srcs) == 0 {
		return ""
	}
	h := sha256.New()
	for _, s := range srcs {
		data, err := os.ReadFile(s.Path) // #nosec G304 -- a sidecar path resolved above
		_, _ = h.Write([]byte(s.Path))
		if err == nil {
			_, _ = h.Write(data)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ParseMetadataSources is ParseMetadata that also reports which documents were
// merged (embedded part first, then sidecars farthest first).
func ParseMetadataSources(reader *Reader) (*types.TemplateMetadata, []MetadataSource, error) {
	var docs [][]byte
	var sources []MetadataSource
	if reader.hasFile(MetadataFilePath) {
		data, err := reader.ReadFile(MetadataFilePath)
		if err != nil {
			return nil, nil, &MetadataParseError{Path: MetadataFilePath, Message: "failed to read metadata file", Cause: err}
		}
		docs = append(docs, data)
		sources = append(sources, MetadataSource{Kind: MetadataSourceEmbedded, Path: MetadataFilePath})
	}
	side := MetadataSidecarPaths(reader.path)
	for i := len(side) - 1; i >= 0; i-- { // farthest first, so the nearest wins
		data, err := os.ReadFile(side[i].Path) // #nosec G304 -- a sidecar path resolved above
		if err != nil {
			return nil, sources, &MetadataParseError{Path: side[i].Path, Message: "failed to read metadata sidecar", Cause: err}
		}
		docs = append(docs, data)
		sources = append(sources, side[i])
	}
	if len(docs) == 0 {
		return nil, nil, nil
	}
	for i, d := range docs {
		if !json.Valid(d) {
			return nil, sources, &MetadataParseError{Path: sources[i].Path, Message: "invalid JSON"}
		}
	}
	merged := docs[0]
	for i, over := range docs[1:] {
		var err error
		if merged, err = MergeMetadataJSON(merged, over); err != nil {
			return nil, sources, &MetadataParseError{Path: sources[i+1].Path, Message: "invalid JSON", Cause: err}
		}
	}
	var md types.TemplateMetadata
	if err := json.Unmarshal(merged, &md); err != nil {
		return nil, sources, &MetadataParseError{Path: sources[len(sources)-1].Path, Message: "invalid JSON", Cause: err}
	}
	if err := ValidateMetadataVersion(md.Version); err != nil {
		return nil, sources, err
	}
	return &md, sources, nil
}

// MergeMetadataJSON merges the metadata document over onto base: objects merge
// key by key at every depth (so one layout_hints entry, or one semantic_accents
// key, can be overridden alone); any other value in over replaces base's.
func MergeMetadataJSON(base, over []byte) ([]byte, error) {
	var b, o map[string]json.RawMessage
	if len(bytes.TrimSpace(base)) > 0 {
		if err := json.Unmarshal(base, &b); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(over, &o); err != nil {
		return nil, err
	}
	merged, err := mergeObjects(b, o)
	if err != nil {
		return nil, err
	}
	return json.Marshal(merged)
}

func mergeObjects(base, over map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, ov := range over {
		bv, ok := out[k]
		if !ok {
			out[k] = ov
			continue
		}
		var bo, oo map[string]json.RawMessage
		if json.Unmarshal(bv, &bo) != nil || json.Unmarshal(ov, &oo) != nil || bo == nil || oo == nil {
			out[k] = ov // not two objects: the sidecar's value replaces
			continue
		}
		m, err := mergeObjects(bo, oo)
		if err != nil {
			return nil, err
		}
		enc, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		out[k] = enc
	}
	return out, nil
}

// hasSidecarSource reports whether any merged document is not the embedded part.
func hasSidecarSource(sources []MetadataSource) bool {
	for _, s := range sources {
		if s.Kind != MetadataSourceEmbedded {
			return true
		}
	}
	return false
}
