// Package userdirs resolves the per-OS user directories json2pptx reads its
// configuration and data from and writes its caches to.
//
// Every kind (config, data, cache, state) and every feature sub-path resolves
// through one ordered candidate list, so no component has to derive a location
// of its own. Resolution order, first match wins for reading:
//
//  1. the feature's own env var (JSON2PPTX_TEMPLATES_DIR, JSON2PPTX_ASSETS, ...);
//     a path list is split with filepath.SplitList
//  2. JSON2PPTX_CONFIG_DIR / JSON2PPTX_DATA_DIR / JSON2PPTX_CACHE_DIR /
//     JSON2PPTX_STATE_DIR
//  3. the umbrella JSON2PPTX_HOME (subdirectories config/, data/, cache/, state/)
//  4. the per-OS directory (see Env.osRoot)
//  5. the legacy ~/.json2pptx/<sub> and ~/.md2pptx/<sub>, a read fallback
//     forever: when it already exists it is ranked ahead of the per-OS
//     directory, so an existing install keeps working.
//
// Nothing here touches the disk except through Env.Exists, and the OS, home
// directory and environment are injected, so every branch is table-testable on
// any host.
package userdirs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Kind is one of the four directory kinds.
type Kind string

// The directory kinds.
const (
	KindConfig Kind = "config" // config.yaml and sidecars
	KindData   Kind = "data"   // templates, asset packs, icon sets, fonts
	KindCache  Kind = "cache"  // layout previews, render caches
	KindState  Kind = "state"  // wiki companion state
)

// Source names where a candidate came from.
const (
	SourceFeatureEnv = "feature-env"
	SourceKindEnv    = "kind-env"
	SourceHome       = "json2pptx-home"
	SourceOS         = "os-default"
	SourceLegacy     = "legacy"
)

// Feature is one named location: a Kind plus a sub-path and the env var that
// overrides it.
type Feature struct {
	Name   string
	Kind   Kind
	Sub    string
	EnvVar string
}

// Features lists every location `json2pptx paths` reports.
var Features = []Feature{
	{Name: "config", Kind: KindConfig},
	{Name: "templates", Kind: KindData, Sub: "templates", EnvVar: "JSON2PPTX_TEMPLATES_DIR"},
	{Name: "assets", Kind: KindData, Sub: "assets", EnvVar: "JSON2PPTX_ASSETS"},
	{Name: "icons", Kind: KindData, Sub: "icons", EnvVar: "JSON2PPTX_ICONS"},
	{Name: "fonts", Kind: KindData, Sub: "fonts", EnvVar: "JSON2PPTX_FONT_DIRS"},
	{Name: "cache", Kind: KindCache},
	{Name: "state", Kind: KindState},
}

// FeatureByName returns the named feature.
func FeatureByName(name string) (Feature, bool) {
	for _, f := range Features {
		if f.Name == name {
			return f, true
		}
	}
	return Feature{}, false
}

// Candidate is one directory a feature may live in.
type Candidate struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	Exists bool   `json:"exists"`
}

// Env is everything resolution depends on. Use Current for the running process.
type Env struct {
	GOOS   string
	Home   string // os.UserHomeDir(), "" when unknown
	Getenv func(string) string
	// Exists reports whether a directory exists; nil means nothing exists.
	Exists func(string) bool
}

// Current returns the Env of the running process.
func Current() Env {
	home, _ := os.UserHomeDir()
	return Env{GOOS: runtime.GOOS, Home: home, Getenv: os.Getenv, Exists: dirExists}
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func (e Env) get(name string) string {
	if e.Getenv == nil {
		return ""
	}
	return strings.TrimSpace(e.Getenv(name))
}

// abs returns the env var's value only when it is an absolute path: the XDG
// specification says a relative value must be ignored.
func (e Env) abs(name string) string {
	v := e.get(name)
	if v == "" || !filepath.IsAbs(v) {
		return ""
	}
	return v
}

func (e Env) join(parts ...string) string {
	if e.Home == "" {
		return ""
	}
	return filepath.Join(append([]string{e.Home}, parts...)...)
}

// osRoot is the per-OS directory of a kind, before any sub-path:
//
//	kind    Windows                      macOS                              Linux
//	config  %APPDATA%\json2pptx          ~/Library/Application Support/...  $XDG_CONFIG_HOME/json2pptx
//	data    %LOCALAPPDATA%\json2pptx     ~/Library/Application Support/...  $XDG_DATA_HOME/json2pptx
//	cache   %LOCALAPPDATA%\json2pptx     ~/Library/Caches/json2pptx         $XDG_CACHE_HOME/json2pptx
//	state   %LOCALAPPDATA%\json2pptx\state  .../json2pptx/state             $XDG_STATE_HOME/json2pptx
//
// XDG variables fall back to ~/.config, ~/.local/share, ~/.cache and
// ~/.local/state. Linux data uses XDG_DATA_HOME, the one deliberate extension
// beyond os.UserConfigDir semantics: multi-megabyte template and image packs do
// not belong in the config directory.
func (e Env) osRoot(kind Kind) string {
	const app = "json2pptx"
	switch e.GOOS {
	case "windows":
		return e.windowsRoot(kind, app)
	case "darwin":
		if kind == KindCache {
			return e.join("Library", "Caches", app)
		}
		if kind == KindState {
			return e.join("Library", "Application Support", app, "state")
		}
		return e.join("Library", "Application Support", app)
	default:
		return e.xdgRoot(kind, app)
	}
}

func (e Env) windowsRoot(kind Kind, app string) string {
	roaming := e.get("APPDATA")
	if roaming == "" {
		roaming = e.join("AppData", "Roaming")
	}
	local := e.get("LOCALAPPDATA")
	if local == "" {
		local = e.join("AppData", "Local")
	}
	switch kind {
	case KindConfig:
		return joinNonEmpty(roaming, app)
	case KindState:
		return joinNonEmpty(local, app, "state")
	default:
		return joinNonEmpty(local, app)
	}
}

func (e Env) xdgRoot(kind Kind, app string) string {
	var env string
	var fallback []string
	switch kind {
	case KindConfig:
		env, fallback = "XDG_CONFIG_HOME", []string{".config"}
	case KindCache:
		env, fallback = "XDG_CACHE_HOME", []string{".cache"}
	case KindState:
		env, fallback = "XDG_STATE_HOME", []string{".local", "state"}
	default:
		env, fallback = "XDG_DATA_HOME", []string{".local", "share"}
	}
	if base := e.abs(env); base != "" {
		return filepath.Join(base, app)
	}
	return e.join(append(fallback, app)...)
}

func joinNonEmpty(parts ...string) string {
	if parts[0] == "" {
		return ""
	}
	return filepath.Join(parts...)
}

// legacyRoots are the pre-resolver locations, read-only fallbacks.
func (e Env) legacyRoots(kind Kind) []string {
	if e.Home == "" || (kind != KindConfig && kind != KindData) {
		return nil
	}
	return []string{e.join(".json2pptx"), e.join(".md2pptx")}
}

// Dirs returns the ordered candidate directories of one kind and sub-path.
// featureEnv names the feature's own env var ("" for none). The list has no
// duplicates and no empty paths.
func (e Env) Dirs(kind Kind, sub, featureEnv string) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	add := func(path, source string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		out = append(out, Candidate{Path: path, Source: source, Exists: e.Exists != nil && e.Exists(path)})
	}
	withSub := func(root string) string {
		if root == "" || sub == "" {
			return root
		}
		return filepath.Join(root, sub)
	}
	if featureEnv != "" {
		for _, p := range filepath.SplitList(e.get(featureEnv)) {
			add(strings.TrimSpace(p), SourceFeatureEnv)
		}
	}
	add(withSub(e.get("JSON2PPTX_"+strings.ToUpper(string(kind))+"_DIR")), SourceKindEnv)
	if home := e.get("JSON2PPTX_HOME"); home != "" {
		add(withSub(filepath.Join(home, string(kind))), SourceHome)
	}
	osDir := withSub(e.osRoot(kind))
	var legacy []string
	for _, r := range e.legacyRoots(kind) {
		legacy = append(legacy, withSub(r))
	}
	// An existing legacy directory outranks an os default that is not there
	// yet, so an install made before the resolver existed keeps working.
	if e.Exists != nil && !e.Exists(osDir) {
		for _, l := range legacy {
			if e.Exists(l) {
				add(l, SourceLegacy)
			}
		}
	}
	add(osDir, SourceOS)
	for _, l := range legacy {
		add(l, SourceLegacy)
	}
	return out
}

// Feature returns the candidates of a named feature.
func (e Env) Feature(f Feature) []Candidate { return e.Dirs(f.Kind, f.Sub, f.EnvVar) }

// First returns the first candidate that exists, or false.
func First(c []Candidate) (Candidate, bool) {
	for _, x := range c {
		if x.Exists {
			return x, true
		}
	}
	return Candidate{}, false
}

// WriteTarget is where an installer writes: the first candidate that is not a
// legacy fallback.
func WriteTarget(c []Candidate) (Candidate, bool) {
	for _, x := range c {
		if x.Source != SourceLegacy {
			return x, true
		}
	}
	return Candidate{}, false
}

// Dirs returns the candidates of a kind and sub-path for the running process.
func Dirs(kind Kind, sub, featureEnv string) []Candidate {
	return Current().Dirs(kind, sub, featureEnv)
}

// Config, Data, Cache and State return the candidates of one kind for the
// running process, optionally under sub.
func Config(sub string) []Candidate { return Dirs(KindConfig, sub, "") }
func Data(sub string) []Candidate   { return Dirs(KindData, sub, "") }
func Cache(sub string) []Candidate  { return Dirs(KindCache, sub, "") }
func State(sub string) []Candidate  { return Dirs(KindState, sub, "") }

// CacheSub returns the directory <cache root>/<sub> for the running process:
// JSON2PPTX_CACHE_DIR, JSON2PPTX_HOME, else the per-OS cache root, each + sub.
// It returns "" when no home directory can be resolved.
func CacheSub(sub string) string { return Current().CacheSub(sub) }

// CacheSub is CacheSub for an explicit Env.
func (e Env) CacheSub(sub string) string {
	if c, ok := WriteTarget(e.Dirs(KindCache, sub, "")); ok {
		return c.Path
	}
	return ""
}

// LegacyRenderCacheLeaf is the old render cache folder, a sibling of the cache
// root (os.UserCacheDir()/json2pptx-render).
const LegacyRenderCacheLeaf = "json2pptx-render"

// RemoveLegacyRenderCache deletes the old <os.UserCacheDir()>/json2pptx-render
// folder, and only that exact folder. Errors are ignored.
func RemoveLegacyRenderCache() {
	removeLegacyRenderCacheIn(os.UserCacheDir)
}

func removeLegacyRenderCacheIn(userCacheDir func() (string, error)) {
	root, err := userCacheDir()
	if err != nil || root == "" {
		return
	}
	_ = os.RemoveAll(filepath.Join(root, LegacyRenderCacheLeaf))
}
