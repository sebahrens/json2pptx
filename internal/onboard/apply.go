package onboard

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// ReadSidecar loads a draft sidecar written by an earlier run. A missing file
// is not an error: it returns nil.
func ReadSidecar(path string) (*Draft, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d Draft
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &d, nil
}

// WriteSidecar writes the draft as indented JSON.
func WriteSidecar(path string, d *Draft) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// CheckResult says which layouts a template's embedded catalog does not
// describe.
type CheckResult struct {
	Undescribed []string `json:"undescribed,omitempty"`
	StaleKeys   []string `json:"stale_keys,omitempty"`
}

// OK reports a template whose catalog describes every layout.
func (c CheckResult) OK() bool { return len(c.Undescribed)+len(c.StaleKeys) == 0 }

// Check reports the layouts without a catalog entry and the entries that
// address no layout.
func Check(layouts []types.LayoutMetadata, md *types.TemplateMetadata) CheckResult {
	var res CheckResult
	var hints map[string]types.LayoutHint
	if md != nil {
		hints = md.LayoutHints
	}
	hit := map[string]bool{}
	for i := range layouts {
		f := analyse(&layouts[i])
		found := false
		for k := range hints {
			if addresses(k, f) {
				found = true
				hit[k] = true
			}
		}
		if !found {
			res.Undescribed = append(res.Undescribed, fmt.Sprintf("%s (%s)", f.l.Name, f.l.ID))
		}
	}
	for k := range hints {
		if !hit[k] {
			res.StaleKeys = append(res.StaleKeys, k)
		}
	}
	sort.Strings(res.Undescribed)
	sort.Strings(res.StaleKeys)
	return res
}

// WriteMetadataSidecar replaces layout_hints while preserving other keys.
// It checks that the template can load the new catalog before publishing it.
func WriteMetadataSidecar(templatePath, path string, layoutHints map[string]types.LayoutHint) error {
	raw, err := os.ReadFile(path) // #nosec G304 -- the caller's sidecar path
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	merged, err := mergeHints(raw, layoutHints)
	if err != nil {
		return err
	}
	if err := validateSidecar(templatePath, path, merged, len(layoutHints)); err != nil {
		return err
	}

	tmp, err := utils.CreateTempBeside(filepath.Dir(path), filepath.Base(path), path)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, writeErr := tmp.Write(merged)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return renameReplace(tmp.Name(), path)
}

func validateSidecar(templatePath, path string, data []byte, hintCount int) error {
	r, err := template.OpenTemplate(templatePath)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	defer func() { _ = r.Close() }()
	md, err := template.ParseMetadataWithBesideSidecar(r, path, data)
	if err != nil {
		return fmt.Errorf("sidecar does not load as metadata: %w", err)
	}
	if md == nil || len(md.LayoutHints) != hintCount {
		return fmt.Errorf("sidecar does not load back as the drafted catalog")
	}
	return nil
}

// EmbedHints writes layoutHints into the template's metadata part and saves
// the result to dst (dst may equal src: the file is replaced atomically). Every
// other metadata key is preserved as authored; a template without a metadata
// part gets one.
func EmbedHints(src, dst string, layoutHints map[string]types.LayoutHint) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	defer func() { _ = zr.Close() }()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	wrote := false
	for _, f := range zr.File {
		switch f.Name {
		case template.MetadataFilePath:
			raw, err := readZipFile(f)
			if err != nil {
				return err
			}
			merged, err := mergeHints(raw, layoutHints)
			if err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
			if err := writeZipFile(zw, f.Name, merged); err != nil {
				return err
			}
			wrote = true
		case "[Content_Types].xml":
			raw, err := readZipFile(f)
			if err != nil {
				return err
			}
			if err := writeZipFile(zw, f.Name, ensureJSONContentType(raw)); err != nil {
				return err
			}
		default:
			if err := zw.Copy(f); err != nil {
				return fmt.Errorf("copy %s: %w", f.Name, err)
			}
		}
	}
	if !wrote {
		merged, err := mergeHints(nil, layoutHints)
		if err != nil {
			return err
		}
		if err := writeZipFile(zw, template.MetadataFilePath, merged); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	tmp, err := utils.CreateTempBeside(filepath.Dir(dst), "onboard.pptx", dst)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := renameReplace(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// renameRetryDelay is the pause before the one retry of a failed replace.
var renameRetryDelay = 500 * time.Millisecond

// renameReplace moves tmp over dst. On Windows a rename onto an open file
// fails while PowerPoint (or a sync client) holds it, so it is retried once
// after a short delay and the error then names the lock as the likely cause.
func renameReplace(tmp, dst string) error {
	return renameReplaceOn(runtime.GOOS, os.Rename, tmp, dst)
}

func renameReplaceOn(goos string, rename func(a, b string) error, tmp, dst string) error {
	err := rename(tmp, dst)
	if err == nil || goos != "windows" {
		return err
	}
	time.Sleep(renameRetryDelay)
	if err = rename(tmp, dst); err != nil {
		return fmt.Errorf("replace %s: %w (another process, usually PowerPoint or a sync client, has the file open: close it, or write elsewhere with --output)", dst, err)
	}
	return nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f.Name, err)
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err == nil && utils.IsXMLPartName(f.Name) {
		data = utils.DecodeXMLPart(data)
	}
	return data, err
}

func writeZipFile(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// mergeHints replaces the layout_hints key of a metadata document and keeps
// every other key as authored.
func mergeHints(raw []byte, hints map[string]types.LayoutHint) ([]byte, error) {
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("existing metadata is not valid JSON: %w", err)
		}
	}
	if doc == nil {
		return nil, fmt.Errorf("existing metadata must be a JSON object")
	}
	if _, ok := doc["version"]; !ok {
		doc["version"] = json.RawMessage(`"` + types.MetadataVersionCurrent + `"`)
	}
	enc, err := json.Marshal(hints)
	if err != nil {
		return nil, err
	}
	doc["layout_hints"] = enc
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

// ensureJSONContentType adds the json default content type a freshly added
// metadata part needs.
func ensureJSONContentType(raw []byte) []byte {
	s := string(raw)
	if strings.Contains(s, `Extension="json"`) {
		return raw
	}
	i := strings.LastIndex(s, "</Types>")
	if i < 0 {
		return raw
	}
	return []byte(s[:i] + `<Default Extension="json" ContentType="application/json"/>` + s[i:])
}
