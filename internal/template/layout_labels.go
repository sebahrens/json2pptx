package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// Layout descriptions an agent wrote after looking at a layout
// (go-slide-creator-dgxkb) are stored as layout_hints entries
// (intended_use, intended_use_source, aliases) in the template's metadata
// sidecar, never in the .pptx. A template that is not a user's file (a shipped
// template extracted to a temporary folder, or a folder that cannot be
// written) keeps them in the user cache folder, keyed by the template's hash.

// MetadataSourceLabels names the cache-folder source of stored descriptions.
const MetadataSourceLabels = "layout-labels-cache"

// labelsCacheSub is the cache sub-folder holding <template>-<hash>.json files.
const labelsCacheSub = "layout-labels"

// StoredDescription is one layout's description to store.
type StoredDescription struct {
	LayoutID    string
	Description string
	Alias       string
}

// labelsCachePath is the cache file for a template, "" when none exists yet
// (read) or when no cache folder resolves. create makes the path for writing.
func labelsCachePath(templatePath string, create bool) string {
	dir := userdirs.CacheSub(labelsCacheSub)
	if dir == "" {
		return ""
	}
	stem := templateStem(templatePath)
	if !create {
		if matches, _ := filepath.Glob(filepath.Join(dir, stem+"-*.json")); len(matches) == 0 {
			return "" // no read of the template unless something was stored for its name
		}
	}
	hash, err := calculateFileHash(templatePath)
	if err != nil {
		return ""
	}
	p := filepath.Join(dir, stem+"-"+hash[:16]+".json")
	if !create {
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return ""
		}
	}
	return p
}

// extractedEmbedded reports a template file the CLI extracted from the binary
// to a throwaway folder (see resolveTemplatePath): nothing written beside it
// survives the call.
func extractedEmbedded(templatePath string) bool {
	abs, err := filepath.Abs(templatePath)
	if err != nil {
		return false
	}
	return strings.HasPrefix(filepath.Base(filepath.Dir(abs)), "json2pptx-template-")
}

// StoreLayoutDescriptions writes the descriptions into the sidecar beside the
// template (or the cache folder, see above), merging them into any existing
// layout_hints entry of the same layout and keeping every other key. It returns
// the file written.
func StoreLayoutDescriptions(templatePath string, descs []StoredDescription) (string, error) {
	if len(descs) == 0 {
		return "", nil
	}
	defer InvalidateAnalysis(templatePath)
	if !extractedEmbedded(templatePath) {
		beside := filepath.Join(filepath.Dir(templatePath), templateStem(templatePath)+MetadataSidecarSuffix)
		if err := mergeDescriptions(beside, descs); err == nil {
			return beside, nil
		}
	}
	cache := labelsCachePath(templatePath, true)
	if cache == "" {
		return "", fmt.Errorf("no writable place for the descriptions: the folder beside the template cannot be written and no cache folder resolves")
	}
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		return "", err
	}
	if err := mergeDescriptions(cache, descs); err != nil {
		return "", err
	}
	return cache, nil
}

// mergeDescriptions merges descs into the metadata document at path.
func mergeDescriptions(path string, descs []StoredDescription) error {
	raw, err := os.ReadFile(path) // #nosec G304 -- a sidecar path resolved by the caller
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("existing metadata %s is not valid JSON: %w", path, err)
		}
	}
	if _, ok := doc["version"]; !ok {
		doc["version"] = json.RawMessage(`"` + types.MetadataVersionCurrent + `"`)
	}
	hints := map[string]json.RawMessage{}
	if enc, ok := doc["layout_hints"]; ok {
		if err := json.Unmarshal(enc, &hints); err != nil {
			return fmt.Errorf("layout_hints of %s is not an object: %w", path, err)
		}
	}
	for _, d := range descs {
		entry := map[string]json.RawMessage{}
		if old, ok := hints[d.LayoutID]; ok {
			_ = json.Unmarshal(old, &entry)
		}
		entry["intended_use"], _ = json.Marshal(d.Description)
		entry["intended_use_source"], _ = json.Marshal(layoutlabel.SourceVision)
		if d.Alias != "" {
			entry["aliases"], _ = json.Marshal([]string{d.Alias})
		}
		hints[d.LayoutID], _ = json.Marshal(entry)
	}
	doc["layout_hints"], _ = json.Marshal(hints)
	out, err := marshalSorted(doc)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil { // #nosec G306 -- a metadata sidecar is read by the user
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// marshalSorted writes a metadata document with sorted keys, indented.
func marshalSorted(doc map[string]json.RawMessage) ([]byte, error) {
	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out bytes.Buffer
	out.WriteString("{\n")
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		var val bytes.Buffer
		if err := json.Indent(&val, doc[k], "  ", "  "); err != nil {
			return nil, err
		}
		out.WriteString("  " + string(kb) + ": " + val.String())
		if i < len(keys)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("}\n")
	return out.Bytes(), nil
}

// InvalidateAnalysis drops the process-wide cached analysis of a template, so
// the next Analyze reads its sidecar again.
func InvalidateAnalysis(templatePath string) { defaultAnalysisCache.Invalidate(templatePath) }
