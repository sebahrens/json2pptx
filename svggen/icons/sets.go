package icons

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// MaxIconBytes caps one icon read from a registered (installed) set.
const MaxIconBytes = 512 * 1024

// IconsEnv is the env var holding a filepath.SplitList of icon-set roots. It is
// the only root the svggen module knows by itself; the CLI installs the full
// per-OS list with SetRootsFunc.
const IconsEnv = "JSON2PPTX_ICONS"

var (
	setNameRE  = regexp.MustCompile(`^[a-z0-9_-]{2,}$`)
	iconNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
)

var reg = struct {
	mu       sync.RWMutex
	sets     map[string]fs.FS
	roots    map[string]string
	rootsFn  func() []string
	loadOnce *sync.Once
}{sets: map[string]fs.FS{}, roots: map[string]string{}, loadOnce: new(sync.Once)}

// RegisterSet makes an extra icon set resolvable as "<name>:<icon>". The FS
// holds <icon>.svg at its root. name must match [a-z0-9_-]{2,} and must not be
// a bundled set or a URL scheme; the pattern also excludes a drive letter.
func RegisterSet(name string, fsys fs.FS) error {
	if !setNameRE.MatchString(name) {
		return fmt.Errorf("icon set name %q must match [a-z0-9_-]{2,}", name)
	}
	if isBundled(name) {
		return fmt.Errorf("icon set name %q is a bundled set", name)
	}
	switch name {
	case "http", "https", "data", "file":
		return fmt.Errorf("icon set name %q is a URL scheme", name)
	}
	if fsys == nil {
		return errors.New("icon set filesystem is nil")
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.sets[name] = fsys
	if c, ok := fsys.(confinedFS); ok {
		reg.roots[name] = c.dir
	} else {
		delete(reg.roots, name)
	}
	return nil
}

// SetRootsFunc installs the function that lists icon-set roots (each root holds
// <set>/<icon>.svg). It is consulted lazily, once, the first time a name outside
// the bundled sets is resolved. The default reads only JSON2PPTX_ICONS.
func SetRootsFunc(fn func() []string) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.rootsFn = fn
	reg.loadOnce = new(sync.Once)
}

// ResetSets drops every registered set and re-arms lazy loading. For tests.
func ResetSets() {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.sets = map[string]fs.FS{}
	reg.roots = map[string]string{}
	reg.rootsFn = nil
	reg.loadOnce = new(sync.Once)
}

func isBundled(set string) bool { return set == "outline" || set == "filled" }

// LoadSetsFromDir registers every subdirectory of each root as an icon set.
// Earlier roots win a name clash; entries with invalid set names, non-directories
// and symlinks leaving the root are skipped. It returns the names registered.
func LoadSetsFromDir(roots ...string) []string {
	var added []string
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		entries, err := os.ReadDir(realRoot)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !setNameRE.MatchString(name) || isBundled(name) || hasSet(name) {
				continue
			}
			dir, err := filepath.EvalSymlinks(filepath.Join(realRoot, name))
			if err != nil {
				continue
			}
			if st, err := os.Stat(dir); err != nil || !st.IsDir() { //nolint:gosec // stat only; dir comes from the operator's own icon-set directories
				continue
			}
			if RegisterSet(name, confinedFS{dir: dir}) == nil {
				added = append(added, name)
			}
		}
	}
	return added
}

func hasSet(name string) bool {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	_, ok := reg.sets[name]
	return ok
}

// ensureLoaded runs the lazy root scan once.
func ensureLoaded() {
	reg.mu.RLock()
	once, fn := reg.loadOnce, reg.rootsFn
	reg.mu.RUnlock()
	once.Do(func() {
		if fn != nil {
			LoadSetsFromDir(fn()...)
			return
		}
		LoadSetsFromDir(filepath.SplitList(os.Getenv(IconsEnv))...)
	})
}

// Sets lists every resolvable set: the bundled ones first (outline, the
// default, then filled), then registered extras in name order.
func Sets() []string {
	ensureLoaded()
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	extra := make([]string, 0, len(reg.sets))
	for n := range reg.sets {
		extra = append(extra, n)
	}
	sort.Strings(extra)
	return append([]string{"outline", "filled"}, extra...)
}

// extraSet returns the registered FS of a non-bundled set.
func extraSet(set string) (fs.FS, bool) {
	if isBundled(set) {
		return nil, false
	}
	ensureLoaded()
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	f, ok := reg.sets[set]
	return f, ok
}

// readExtra reads <base>.svg from a registered set, with the name and size checks.
func readExtra(fsys fs.FS, base string) ([]byte, error) {
	if !iconNameRE.MatchString(base) {
		return nil, fmt.Errorf("invalid icon name %q", base)
	}
	f, err := fsys.Open(base + ".svg")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxIconBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxIconBytes {
		return nil, fmt.Errorf("icon exceeds %d bytes", MaxIconBytes)
	}
	return data, nil
}

// confinedFS serves regular files of one directory, refusing any entry whose
// symlink-resolved path leaves the directory.
type confinedFS struct{ dir string }

func (c confinedFS) path(name string) (string, error) {
	if !fs.ValidPath(name) || name == "." {
		return "", fs.ErrInvalid
	}
	p, err := filepath.EvalSymlinks(filepath.Join(c.dir, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(c.dir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fs.ErrPermission
	}
	return p, nil
}

func (c confinedFS) Open(name string) (fs.File, error) {
	if name == "." {
		return os.Open(c.dir)
	}
	p, err := c.path(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return os.Open(p)
}

// ReadDir lists the set directory (only "." is valid).
func (c confinedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	return os.ReadDir(c.dir)
}

// SetInfo describes one installed (non-bundled) icon set.
type SetInfo struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	// Root is the directory holding the set's <icon>.svg files; empty for a set
	// registered from an in-memory filesystem.
	Root string `json:"root,omitempty"`
}

// InstalledSets lists the registered extra sets in name order with their icon
// count and directory. Bundled sets are not included: Sets names them all.
func InstalledSets() []SetInfo {
	var out []SetInfo
	for _, n := range Sets()[2:] {
		names, _ := List(n)
		reg.mu.RLock()
		root := reg.roots[n]
		reg.mu.RUnlock()
		out = append(out, SetInfo{Name: n, Count: len(names), Root: root})
	}
	return out
}
