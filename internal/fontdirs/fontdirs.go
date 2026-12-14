// Package fontdirs computes the ordered font search path json2pptx scans for
// installed fonts (docs/CONFIG.md, "Fonts").
//
// The canvas dependency alone scans a fixed per-OS list: it cannot be pointed
// at a deployment's own font folder, never looks at /mnt/c/Windows/Fonts under
// WSL, and on Linux joins the whole XDG_DATA_DIRS string as one path. This
// package replaces that list, in lookup order:
//
//  1. $JSON2PPTX_FONT_DIRS (an OS path list: ";" on Windows, ":" elsewhere)
//  2. fonts.dirs of the config file
//  3. the per-OS data fonts directory (and the legacy ~/.json2pptx/fonts)
//  4. the per-user OS font directories
//  5. the system font directories, with XDG_DATA_DIRS split correctly
//  6. under WSL, /mnt/c/Windows/Fonts
//
// Everything the OS and environment contribute is injected through Env, so each
// branch is table-testable on any host.
package fontdirs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// EnvDirs is the environment variable holding extra font directories.
const EnvDirs = "JSON2PPTX_FONT_DIRS"

// Sources of a font directory.
const (
	SourceEnv     = "env:" + EnvDirs
	SourceConfig  = "config:fonts.dirs"
	SourceData    = "data-fonts-dir"
	SourceUser    = "os-user-fonts"
	SourceSystem  = "os-system-fonts"
	SourceWSL     = "wsl-windows-fonts"
	wslFontsDir   = "/mnt/c/Windows/Fonts"
	procVersion   = "/proc/version"
	linuxGOOSName = "linux"
)

// Dir is one directory of the search path.
type Dir struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	Exists bool   `json:"exists"`
}

// Env is everything the search path depends on. Use Current for the process.
type Env struct {
	User userdirs.Env
	// ConfigDirs are the expanded fonts.dirs entries of the config file.
	ConfigDirs []string
	// IsWSL reports a Windows Subsystem for Linux host.
	IsWSL bool
}

// Current returns the Env of the running process; configDirs are the fonts.dirs
// entries of the discovered config file.
func Current(configDirs []string) Env {
	return Env{User: userdirs.Current(), ConfigDirs: configDirs, IsWSL: DetectWSL()}
}

// DetectWSL reports whether the process runs under Windows Subsystem for Linux.
func DetectWSL() bool {
	if runtime.GOOS != linuxGOOSName {
		return false
	}
	if os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	b, err := os.ReadFile(procVersion)
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// Dirs returns the search path in lookup order, without duplicates, including
// directories that do not exist (Exists says which do).
func (e Env) Dirs() []Dir {
	var out []Dir
	seen := map[string]bool{}
	add := func(path, source string) {
		path = strings.TrimSpace(path)
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		out = append(out, Dir{Path: path, Source: source, Exists: e.User.Exists != nil && e.User.Exists(path)})
	}
	if e.User.Getenv != nil {
		for _, p := range filepath.SplitList(e.User.Getenv(EnvDirs)) {
			add(p, SourceEnv)
		}
	}
	for _, p := range e.ConfigDirs {
		add(p, SourceConfig)
	}
	for _, c := range e.User.Dirs(userdirs.KindData, "fonts", "") {
		add(c.Path, SourceData)
	}
	for _, p := range e.userFontDirs() {
		add(p, SourceUser)
	}
	for _, p := range e.systemFontDirs() {
		add(p, SourceSystem)
	}
	if e.IsWSL {
		add(wslFontsDir, SourceWSL)
	}
	return out
}

// Pinned returns the existing directories a deployment controls: the
// JSON2PPTX_FONT_DIRS, fonts.dirs and data-fonts entries, not the OS font
// directories. A font found under one of them is the same on every host that
// ships the same files (go-slide-creator-26hrr).
func Pinned(dirs []Dir) []string {
	var out []string
	for _, d := range dirs {
		if d.Exists && (d.Source == SourceEnv || d.Source == SourceConfig || d.Source == SourceData) {
			out = append(out, d.Path)
		}
	}
	return out
}

// Existing returns the paths of the directories that exist.
func Existing(dirs []Dir) []string {
	var out []string
	for _, d := range dirs {
		if d.Exists {
			out = append(out, d.Path)
		}
	}
	return out
}

func (e Env) getenv(name string) string {
	if e.User.Getenv == nil {
		return ""
	}
	return strings.TrimSpace(e.User.Getenv(name))
}

// userFontDirs are the per-user OS font directories.
func (e Env) userFontDirs() []string {
	home := e.User.Home
	join := func(parts ...string) string {
		if home == "" {
			return ""
		}
		return filepath.Join(append([]string{home}, parts...)...)
	}
	switch e.User.GOOS {
	case "windows":
		if l := e.getenv("LOCALAPPDATA"); l != "" {
			return []string{filepath.Join(l, "Microsoft", "Windows", "Fonts")}
		}
	case "darwin":
		return []string{join("Library", "Fonts")}
	default: // linux and the other unixes
		dirs := []string{join(".local", "share", "fonts"), join(".fonts")}
		if x := e.getenv("XDG_DATA_HOME"); x != "" && filepath.IsAbs(x) {
			dirs = append([]string{filepath.Join(x, "fonts")}, dirs...)
		}
		return dirs
	}
	return nil
}

// systemFontDirs are the machine-wide font directories.
func (e Env) systemFontDirs() []string {
	switch e.User.GOOS {
	case "windows":
		root := filepath.VolumeName(e.getenv("SYSTEMROOT"))
		if root == "" {
			root = e.getenv("SYSTEMDRIVE")
		}
		if root == "" {
			root = "C:"
		}
		return []string{filepath.Join(root, `\`, "Windows", "Fonts")}
	case "darwin":
		return []string{
			"/Library/Fonts",
			"/System/Library/Fonts",
			"/Network/Library/Fonts",
			"/System/Library/Assets/com_apple_MobileAsset_Font3",
			"/System/Library/Assets/com_apple_MobileAsset_Font4",
			"/System/Library/Assets/com_apple_MobileAsset_Font5",
		}
	default: // linux and the other unixes
		dirs := []string{"/usr/share/fonts", "/usr/local/share/fonts"}
		// XDG_DATA_DIRS is a path list: every entry gets its own fonts directory.
		for _, d := range filepath.SplitList(e.getenv("XDG_DATA_DIRS")) {
			if d != "" && filepath.IsAbs(d) {
				dirs = append(dirs, filepath.Join(d, "fonts"))
			}
		}
		return dirs
	}
}
