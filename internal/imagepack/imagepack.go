// Package imagepack resolves named image references of the form
// "<pack>:<name>" against installed asset directories.
//
// A pack is a directory <root>/<pack>/ holding a manifest.json that lists its
// images (name, file, tags, focal point, aspect, description) next to the
// image files. Roots are the OS path list in JSON2PPTX_ASSETS or, when unset,
// ~/.json2pptx/assets. Pack and image names are validated before they touch
// the filesystem and the manifest's file path is confined to the pack
// directory, so a reference can never escape its pack.
package imagepack

import (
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

	"github.com/sebahrens/json2pptx/internal/types"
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
}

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

// Roots returns the pack root directories in lookup order.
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
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return []string{filepath.Join(home, ".json2pptx", "assets")}
	}
	return nil
}

// Packs lists the pack names installed under roots.
func Packs(roots []string) []string {
	seen := map[string]bool{}
	for _, root := range roots {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !packRe.MatchString(e.Name()) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, e.Name(), ManifestName)); err == nil {
				seen[e.Name()] = true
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

// Load reads and validates the manifest of pack, returning the pack directory.
func Load(pack string, roots []string) (*Manifest, string, error) {
	if !packRe.MatchString(pack) {
		return nil, "", &Error{Ref: pack, Reason: "invalid pack name (lowercase letters, digits, '-' and '_', at least 2 characters)"}
	}
	dir := ""
	for _, root := range roots {
		d := filepath.Join(root, pack)
		if _, err := os.Stat(filepath.Join(d, ManifestName)); err == nil {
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
	defer f.Close()
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(f, maxManifestBytes)).Decode(&m); err != nil {
		return nil, "", &Error{Ref: pack, Reason: "manifest.json is not valid JSON: " + err.Error()}
	}
	for i := range m.Images {
		if !m.Images[i].FocalPoint.Valid() {
			m.Images[i].FocalPoint = nil
		}
	}
	return &m, dir, nil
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
		if m.Images[i].Name == name {
			entry = &m.Images[i]
		}
	}
	if entry == nil {
		hints := closest(name, names)
		for i := range hints {
			hints[i] = pack + ":" + hints[i]
		}
		return nil, &Error{Ref: ref, Reason: fmt.Sprintf("pack %q has no image %q", pack, name), DidYouMean: hints}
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

// confine joins file onto dir and proves the symlink-evaluated result stays
// inside the symlink-evaluated pack directory.
func confine(dir, file string) (string, error) {
	if file == "" || filepath.IsAbs(file) || filepath.VolumeName(file) != "" || strings.HasPrefix(file, "/") || strings.HasPrefix(file, `\`) {
		return "", errors.New("manifest file must be a relative path inside the pack")
	}
	for _, c := range strings.FieldsFunc(file, func(r rune) bool { return r == '/' || r == '\\' }) {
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
	m, _, err := Load(pack, roots)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range m.Images {
		if hasAllTags(e.Tags, tags) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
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
