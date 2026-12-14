package fontcache

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"github.com/tdewolff/canvas"
)

// searchPath configures which directories the system font lookup scans and
// where the scanned index is cached. Without a registered provider the canvas
// library's own default directories are scanned lazily, as before.
var searchPath = struct {
	mu       sync.Mutex
	dirs     func() []string
	cacheDir func() string
	once     sync.Once
	active   []string
}{}

// SetSearchPath registers the font directories to scan, in lookup order, and
// the directory holding the cached font index ("" or a nil cacheDir disables
// the cache). Both functions run once, lazily, before the first system font
// lookup, so a process that never resolves a system font never scans. Call it
// before the first Resolve: later calls are ignored once the index is built.
func SetSearchPath(dirs func() []string, cacheDir func() string) {
	searchPath.mu.Lock()
	defer searchPath.mu.Unlock()
	searchPath.dirs, searchPath.cacheDir = dirs, cacheDir
}

// pinnedDirs are the deployment-supplied font directories: the subset of the
// search path a deployment controls (not the OS font directories).
var pinnedDirs struct {
	mu  sync.Mutex
	fn  func() []string
	val []string
	set bool
}

// SetPinnedDirs registers the function returning the pinned font directories:
// those a deployment ships its own fonts in. A face resolved from a file under
// one of them is HostIndependent. The function runs once, lazily.
func SetPinnedDirs(fn func() []string) {
	pinnedDirs.mu.Lock()
	defer pinnedDirs.mu.Unlock()
	pinnedDirs.fn, pinnedDirs.val, pinnedDirs.set = fn, nil, false
}

// PinnedDirs returns the pinned font directories (nil when none registered).
func PinnedDirs() []string {
	pinnedDirs.mu.Lock()
	defer pinnedDirs.mu.Unlock()
	if !pinnedDirs.set && pinnedDirs.fn != nil {
		pinnedDirs.val, pinnedDirs.set = pinnedDirs.fn(), true
	}
	return append([]string(nil), pinnedDirs.val...)
}

// SearchDirs returns the directories the font index was built from, or nil
// when no search path is registered or the index is not built yet.
func SearchDirs() []string {
	searchPath.mu.Lock()
	defer searchPath.mu.Unlock()
	return append([]string(nil), searchPath.active...)
}

// ensureIndex builds the system font index once.
func ensureIndex() {
	searchPath.once.Do(func() {
		searchPath.mu.Lock()
		dirsFn, cacheFn := searchPath.dirs, searchPath.cacheDir
		searchPath.mu.Unlock()
		if dirsFn == nil {
			return
		}
		dirs := dirsFn()
		cacheDir := ""
		if cacheFn != nil {
			cacheDir = cacheFn()
		}
		file := indexFile(cacheDir, dirs)
		if err := canvas.CacheSystemFonts(file, dirs); err != nil && file != "" {
			// A broken cache file must not hide fonts: rescan without it.
			_ = os.Remove(file)
			scanWithoutCache(dirs)
		} else if err != nil {
			scanWithoutCache(dirs) // caching disabled: canvas cannot save to ""
		}
		searchPath.mu.Lock()
		searchPath.active = dirs
		searchPath.mu.Unlock()
	})
}

// scanWithoutCache indexes dirs through a throwaway cache file: canvas only
// installs a scan it could save, so an empty file name leaves the index unset
// and every lookup falls back to the library's default directories.
func scanWithoutCache(dirs []string) {
	tmp, err := os.MkdirTemp("", "fontindex-")
	if err != nil {
		return
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	_ = canvas.CacheSystemFonts(filepath.Join(tmp, "index.bin"), dirs)
}

const indexPrefix = "fontindex-"

// indexFile is the cache file for dirs: its name carries a digest of the
// directory list and of every directory's modification time under them, so
// installing or removing a font changes the name and the index is rebuilt.
// Files of older digests are removed. It returns "" when caching is disabled.
func indexFile(cacheDir string, dirs []string) string {
	if cacheDir == "" {
		return ""
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return ""
	}
	name := indexPrefix + signature(dirs) + ".bin"
	if old, err := filepath.Glob(filepath.Join(cacheDir, indexPrefix+"*.bin")); err == nil {
		for _, f := range old {
			if filepath.Base(f) != name {
				_ = os.Remove(f)
			}
		}
	}
	return filepath.Join(cacheDir, name)
}

// signature digests the directory list plus the path and modification time of
// every directory below them (font files live in directories whose mtime moves
// when a file is added or removed).
func signature(dirs []string) string {
	h := sha256.New()
	for _, root := range dirs {
		h.Write([]byte(root + "\n"))
		var lines []string
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if info, ierr := d.Info(); ierr == nil {
				lines = append(lines, p+"\t"+strconv.FormatInt(info.ModTime().UnixNano(), 10))
			}
			return nil
		})
		sort.Strings(lines)
		for _, l := range lines {
			h.Write([]byte(l + "\n"))
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
