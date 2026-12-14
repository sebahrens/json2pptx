// Package imagepack resolves named image references of the form
// "<pack>:<name>" against installed asset directories.
//
// A pack is a directory <root>/<pack>/ holding a manifest.json that lists its
// images (name, file, tags, focal point, aspect, description) next to the
// image files. Roots are the OS path list in JSON2PPTX_ASSETS or, when unset,
// assets.roots of the config file, else the per-OS data directory's assets
// (see Roots). Pack and image names are validated before they touch
// the filesystem and the manifest's file path is confined to the pack
// directory, so a reference can never escape its pack.
package imagepack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// EnvAssets names the environment variable holding the pack root list.
const EnvAssets = "JSON2PPTX_ASSETS"

// ManifestName is the manifest file inside every pack directory.
const ManifestName = "manifest.json"

const maxManifestBytes = 4 << 20

var (
	// packRe needs at least 2 characters: "C:" is a drive letter, not a pack.
	packRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]+$`)
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// refPackRe is looser than packRe: it decides whether a string is meant as
	// a pack reference, so a badly spelled pack gets a pack error.
	refPackRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]+$`)
)

// reservedSchemes are URL schemes that are never pack names.
var reservedSchemes = map[string]bool{
	"http": true, "https": true, "file": true, "data": true, "ftp": true, "ftps": true,
}

var imageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true,
	".bmp": true, ".tiff": true, ".tif": true, ".webp": true,
}

// Entry is one manifest image.
type Entry struct {
	Name        string                 `json:"name"`
	File        string                 `json:"file"`
	Tags        []string               `json:"tags,omitempty"`
	FocalPoint  *types.ImageFocalPoint `json:"focal_point,omitempty"`
	Aspect      string                 `json:"aspect,omitempty"`
	Description string                 `json:"description,omitempty"`
}

// Manifest is the parsed manifest.json of one pack.
type Manifest struct {
	Images []Entry `json:"images"`
	// Warnings describe a manifest that decoded but is probably not what its
	// author meant (wrong top-level keys, no images). Never marshalled.
	Warnings []string `json:"-"`
}

// manifestShape names the expected manifest.json layout in messages.
const manifestShape = `{"images":[{"name":"a","file":"a.jpg","tags":[],"focal_point":{"x":0.5,"y":0.5},"aspect":"4:3"}]}`

// Resolved is a successfully resolved reference.
type Resolved struct {
	Path       string // absolute, symlink-evaluated file path inside the pack
	FocalPoint *types.ImageFocalPoint
	Entry      Entry
}

// Error is a resolution failure; DidYouMean lists close known references.
type Error struct {
	Ref        string
	Reason     string
	DidYouMean []string
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("image pack reference %q: %s", e.Ref, e.Reason)
	if len(e.DidYouMean) > 0 {
		msg += " (did you mean " + strings.Join(e.DidYouMean, ", ") + "?)"
	}
	return msg
}

// IsRef reports whether s is shaped like a pack reference. URLs, Windows
// drive paths ("C:\x", "C:/x"), "scheme://" strings and data URIs are not.
func IsRef(s string) bool {
	pack, rest, ok := strings.Cut(s, ":")
	if !ok || rest == "" || !refPackRe.MatchString(pack) {
		return false
	}
	if reservedSchemes[strings.ToLower(pack)] {
		return false
	}
	return !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, `\`)
}

// Roots returns the pack root directories in lookup order: $JSON2PPTX_ASSETS (a
// path list) when set, else assets.roots of the deployment config file, else
// the resolver's candidates in the order `json2pptx paths --kind assets` shows
// (JSON2PPTX_DATA_DIR, JSON2PPTX_HOME, the per-OS data directory, the legacy
// ~/.json2pptx/assets).
func Roots() []string {
	if env := os.Getenv(EnvAssets); env != "" {
		var out []string
		for _, r := range filepath.SplitList(env) {
			if r != "" {
				out = append(out, r)
			}
		}
		return out
	}
	if roots := config.AssetRoots(); len(roots) > 0 {
		return roots
	}
	return DefaultRoots(userdirs.Current())
}

// DefaultRoots are the resolver's asset-root candidates in env.
func DefaultRoots(env userdirs.Env) []string {
	f, _ := userdirs.FeatureByName("assets")
	var out []string
	for _, c := range env.Feature(f) {
		out = append(out, c.Path)
	}
	return out
}

// Packs lists the pack names installed under roots. Directory names are
// matched case-insensitively and reported in lower case (a "Brand-Pack"
// directory is the pack "brand-pack").
func Packs(roots []string) []string {
	seen := map[string]bool{}
	for _, root := range roots {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			name := strings.ToLower(e.Name())
			if !packRe.MatchString(name) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, e.Name(), ManifestName)); err == nil {
				seen[name] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// SkippedDir is a directory holding a manifest.json that is not usable as a pack.
type SkippedDir struct {
	Dir    string
	Reason string
}

// Skipped lists directories under roots that hold a manifest.json but whose
// names cannot be pack names, so they are not silently invisible.
func Skipped(roots []string) []SkippedDir {
	var out []SkippedDir
	for _, root := range roots {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if packRe.MatchString(strings.ToLower(e.Name())) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, e.Name(), ManifestName)); err == nil {
				out = append(out, SkippedDir{Dir: e.Name(), Reason: "directory name is not a valid pack name (letters, digits, '-' and '_', at least 2 characters)"})
			}
		}
	}
	return out
}

// packDir returns the directory of pack under root (matched case-insensitively,
// the on-disk spelling is kept for the join) or "".
func packDir(root, pack string) string {
	if d := filepath.Join(root, pack); fileExists(filepath.Join(d, ManifestName)) {
		return d
	}
	ents, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), pack) && fileExists(filepath.Join(root, e.Name(), ManifestName)) {
			return filepath.Join(root, e.Name())
		}
	}
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Load reads and validates the manifest of pack, returning the pack directory.
// The pack name is matched case-insensitively.
func Load(pack string, roots []string) (*Manifest, string, error) {
	pack = strings.ToLower(pack)
	if !packRe.MatchString(pack) {
		return nil, "", &Error{Ref: pack, Reason: "invalid pack name (letters, digits, '-' and '_', at least 2 characters)"}
	}
	dir := ""
	for _, root := range roots {
		if d := packDir(root, pack); d != "" {
			dir = d
			break
		}
	}
	if dir == "" {
		installed := Packs(roots)
		list := "none"
		if len(installed) > 0 {
			list = strings.Join(installed, ", ")
		}
		return nil, "", &Error{Ref: pack, Reason: fmt.Sprintf("unknown image pack %q (installed: %s)", pack, list), DidYouMean: closest(pack, installed)}
	}
	f, err := os.Open(filepath.Join(dir, ManifestName))
	if err != nil {
		return nil, "", &Error{Ref: pack, Reason: "cannot read manifest.json"}
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxManifestBytes))
	if err != nil {
		return nil, "", &Error{Ref: pack, Reason: "cannot read manifest.json"}
	}
	// Notepad / PowerShell write a UTF-8 byte order mark that encoding/json rejects.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, "", &Error{Ref: pack, Reason: "manifest.json " + describeDecodeError(err)}
	}
	m.Warnings = shapeWarnings(raw, len(m.Images))
	for i := range m.Images {
		if !m.Images[i].FocalPoint.Valid() {
			m.Images[i].FocalPoint = nil
		}
	}
	return &m, dir, nil
}

// describeDecodeError names the field and the expected form of a type mismatch
// instead of the generic "not valid JSON".
func describeDecodeError(err error) string {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		want := te.Type.String()
		if strings.HasSuffix(te.Field, ".aspect") {
			want = `a string "W:H" such as "4:3"`
		}
		return fmt.Sprintf("field %q must be %s, got a JSON %s", te.Field, want, te.Value)
	}
	return "is not valid JSON: " + err.Error()
}

// shapeWarnings explains an empty result: unknown top-level keys or a missing
// "images" array mean the manifest was written for another layout.
func shapeWarnings(raw []byte, n int) []string {
	if n > 0 {
		return nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil
	}
	if _, ok := top["images"]; ok {
		return []string{`manifest.json lists no images ("images" is empty)`}
	}
	keys := make([]string, 0, len(top))
	for k := range top {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return []string{fmt.Sprintf(`manifest.json has no "images" array (top-level keys: %s); expected %s`, strings.Join(keys, ", "), manifestShape)}
}

// Resolve resolves "<pack>:<name>" to a file inside the pack directory.
func Resolve(ref string, roots []string) (*Resolved, error) {
	pack, name, _ := strings.Cut(ref, ":")
	if !nameRe.MatchString(name) {
		return nil, &Error{Ref: ref, Reason: "invalid image name (letters, digits, '.', '_' and '-' only; no path separators)"}
	}
	m, dir, err := Load(pack, roots)
	if err != nil {
		var pe *Error
		if errors.As(err, &pe) {
			pe.Ref = ref
			pe.DidYouMean = suffixed(pe.DidYouMean, ":"+name)
		}
		return nil, err
	}
	var entry *Entry
	names := make([]string, 0, len(m.Images))
	for i := range m.Images {
		names = append(names, m.Images[i].Name)
		if entry == nil && m.Images[i].Name == name {
			entry = &m.Images[i]
		}
	}
	if entry == nil {
		hints := closest(name, names)
		for i := range hints {
			hints[i] = pack + ":" + hints[i]
		}
		reason := fmt.Sprintf("pack %q has no image %q", pack, name)
		if len(m.Warnings) > 0 {
			reason += ": " + strings.Join(m.Warnings, "; ")
		}
		return nil, &Error{Ref: ref, Reason: reason, DidYouMean: hints}
	}
	path, err := confine(dir, entry.File)
	if err != nil {
		return nil, &Error{Ref: ref, Reason: err.Error()}
	}
	return &Resolved{Path: path, FocalPoint: entry.FocalPoint, Entry: *entry}, nil
}

func suffixed(packs []string, suffix string) []string {
	for i := range packs {
		packs[i] += suffix
	}
	return packs
}

// winDriveRe matches a Windows drive prefix ("C:\x", "C:x").
var winDriveRe = regexp.MustCompile(`^[A-Za-z]:`)

// confine joins file onto dir and proves the symlink-evaluated result stays
// inside the symlink-evaluated pack directory. A manifest written on Windows
// separates with backslashes: they are read as '/' on every OS.
func confine(dir, file string) (string, error) {
	if file == "" || filepath.IsAbs(file) || filepath.VolumeName(file) != "" || winDriveRe.MatchString(file) || strings.HasPrefix(file, "/") || strings.HasPrefix(file, `\`) {
		return "", errors.New("manifest file must be a relative path inside the pack")
	}
	file = strings.ReplaceAll(file, `\`, "/")
	for _, c := range strings.Split(file, "/") {
		if c == ".." {
			return "", errors.New("manifest file escapes the pack directory")
		}
	}
	if !imageExts[strings.ToLower(filepath.Ext(file))] {
		return "", fmt.Errorf("manifest file %q has an unsupported image extension", file)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", errors.New("pack directory is not readable")
	}
	real, err := filepath.EvalSymlinks(filepath.Join(realDir, filepath.FromSlash(file)))
	if err != nil {
		return "", fmt.Errorf("image file %q is missing from the pack", file)
	}
	if rel, err := filepath.Rel(realDir, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("manifest file escapes the pack directory")
	}
	return real, nil
}

// List returns the images of pack carrying every tag in tags (case-insensitive).
func List(pack string, tags []string, roots []string) ([]Entry, error) {
	out, _, err := ListWithIssues(pack, tags, roots)
	return out, err
}

// ListWithIssues is List plus a description of what was left out or is wrong
// with the manifest: entries whose name Resolve would reject, duplicate names
// (the first wins), a manifest with the wrong shape, and entries still listed whose file is
// missing or escapes the pack (flagged, not dropped). Entries Resolve would
// reject are not returned.
func ListWithIssues(pack string, tags []string, roots []string) ([]Entry, []string, error) {
	m, dir, err := Load(pack, roots)
	if err != nil {
		return nil, nil, err
	}
	issues := append([]string(nil), m.Warnings...)
	seen := map[string]bool{}
	var out []Entry
	for _, e := range m.Images {
		switch {
		case !nameRe.MatchString(e.Name):
			issues = append(issues, fmt.Sprintf("image %q skipped: name must be letters, digits, '.', '_' and '-' (no spaces or separators)", e.Name))
			continue
		case seen[e.Name]:
			issues = append(issues, fmt.Sprintf("image %q skipped: duplicate name (the first entry is used)", e.Name))
			continue
		}
		seen[e.Name] = true
		if _, err := confine(dir, e.File); err != nil {
			issues = append(issues, fmt.Sprintf("image %q is listed but cannot be used: %v", e.Name, err))
		}
		if hasAllTags(e.Tags, tags) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, issues, nil
}

func hasAllTags(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if strings.EqualFold(h, strings.TrimSpace(w)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// closest returns up to three candidates within a small edit distance of s
// (or containing / contained in it), nearest first.
func closest(s string, cands []string) []string {
	type scored struct {
		name string
		d    int
	}
	var got []scored
	ls := strings.ToLower(s)
	limit := int(math.Max(2, float64(len(ls))/3))
	for _, c := range cands {
		lc := strings.ToLower(c)
		d := lev(ls, lc)
		if d <= limit || strings.Contains(lc, ls) || strings.Contains(ls, lc) {
			got = append(got, scored{c, d})
		}
	}
	sort.Slice(got, func(i, j int) bool {
		if got[i].d != got[j].d {
			return got[i].d < got[j].d
		}
		return got[i].name < got[j].name
	})
	var out []string
	for i := 0; i < len(got) && i < 3; i++ {
		out = append(out, got[i].name)
	}
	return out
}

func lev(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
