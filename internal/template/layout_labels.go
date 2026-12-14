package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// Layout descriptions an agent wrote after looking at a layout
// (go-slide-creator-dgxkb) are stored as layout_hints entries
// (intended_use, intended_use_source, aliases) in the template's metadata
// sidecar, never in the .pptx. A template that is not a user's file (a shipped
// template extracted to a temporary folder, or a folder that cannot be
// written) keeps them in <output folder>/layout-labels, keyed by the template's
// hash; only a caller with no output folder falls back to the user cache.

// MetadataSourceLabels names the output- or cache-folder source of stored
// descriptions.
const MetadataSourceLabels = "layout-labels-cache"

// labelsCacheSub is the sub-folder (of the output or cache folder) holding
// <template>-<hash>.json files.
const labelsCacheSub = "layout-labels"

// StoredDescription is one layout's description to store.
type StoredDescription struct {
	LayoutID    string
	Description string
	Alias       string
}

// labelDirs are the output folders of this process (RegisterLabelsDir): the
// descriptions of a template that cannot take a sidecar beside it are kept in
// <output>/layout-labels, a folder the agent already writes to, and read back
// from there.
var labelDirs struct {
	sync.Mutex
	dirs []string
}

// RegisterLabelsDir names an output folder whose layout-labels sub-folder holds
// descriptions for templates that cannot take a sidecar. Empty is ignored.
func RegisterLabelsDir(outputDir string) {
	if strings.TrimSpace(outputDir) == "" {
		return
	}
	abs, err := filepath.Abs(outputDir)
	if err != nil {
		return
	}
	dir := filepath.Join(abs, labelsCacheSub)
	labelDirs.Lock()
	defer labelDirs.Unlock()
	if !slices.Contains(labelDirs.dirs, dir) {
		labelDirs.dirs = append(labelDirs.dirs, dir)
	}
}

// labelsDirs lists the folders descriptions may live in: the registered output
// folders, then the user cache folder.
func labelsDirs() []string {
	labelDirs.Lock()
	out := append([]string(nil), labelDirs.dirs...)
	labelDirs.Unlock()
	if dir := userdirs.CacheSub(labelsCacheSub); dir != "" {
		out = append(out, dir)
	}
	return out
}

// labelsFile is the description file of a template in dir, "" when none exists
// yet (read) or the template cannot be hashed. create makes the path for writing.
func labelsFile(dir, templatePath string, create bool) string {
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

// labelsFiles lists the stored description files of a template, nearest first.
func labelsFiles(templatePath string) []string {
	var out []string
	for _, dir := range labelsDirs() {
		if p := labelsFile(dir, templatePath, false); p != "" {
			out = append(out, p)
		}
	}
	return out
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
// template (or the output / cache folder, see above), merging them into any existing
// layout_hints entry of the same layout and keeping every other key. It returns
// the file written.
func StoreLayoutDescriptions(templatePath string, descs []StoredDescription) (string, error) {
	return StoreLayoutDescriptionsIn(templatePath, "", descs)
}

// StoreLayoutDescriptionsIn is StoreLayoutDescriptions with the folder to use
// when no sidecar fits beside the template: <outputDir>/layout-labels, so the
// descriptions land where the agent already writes. The user cache folder is the
// last resort, used only when no output folder is given.
func StoreLayoutDescriptionsIn(templatePath, outputDir string, descs []StoredDescription) (string, error) {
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
	RegisterLabelsDir(outputDir)
	dir := userdirs.CacheSub(labelsCacheSub)
	if strings.TrimSpace(outputDir) != "" {
		abs, err := filepath.Abs(outputDir)
		if err != nil {
			return "", err
		}
		dir = filepath.Join(abs, labelsCacheSub)
	}
	if dir == "" {
		return "", fmt.Errorf("no writable place for the descriptions: the folder beside the template cannot be written and no output or cache folder resolves")
	}
	file := labelsFile(dir, templatePath, true)
	if file == "" {
		return "", fmt.Errorf("cannot read the template to key its descriptions")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := mergeDescriptions(file, descs); err != nil {
		return "", err
	}
	return file, nil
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
