package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// EnvConfig names the deployment config file explicitly.
const EnvConfig = "JSON2PPTX_CONFIG"

// ConfigFileName is the file looked for in every per-OS config directory.
const ConfigFileName = "config.yaml"

// How a config file was found (Discovered.Source).
const (
	SourceFlag = "flag"
	SourceEnv  = "env:" + EnvConfig
	SourceDirs = "user-config-dir"
)

// Discovered is the config file Discover settled on. Path is "" when no file
// exists, which means built-in defaults (not an error).
type Discovered struct {
	Path   string
	Source string
}

// Discover finds the deployment config file. Order, first hit wins:
//
//  1. explicit (the --config flag), used as given even when the file is missing
//  2. $JSON2PPTX_CONFIG, likewise
//  3. config.yaml in each userdirs config candidate (kind env, JSON2PPTX_HOME,
//     the per-OS directory, legacy ~/.json2pptx), first that is a regular file
//
// A missing file is never an error: Load falls back to defaults.
func Discover(explicit string) Discovered {
	return discoverIn(explicit, userdirs.Current(), isFile)
}

// DiscoverIn is Discover with an injected environment (`json2pptx paths`, tests);
// the files are checked on the real disk.
func DiscoverIn(env userdirs.Env, explicit string) Discovered {
	return discoverIn(explicit, env, isFile)
}

func discoverIn(explicit string, env userdirs.Env, fileExists func(string) bool) Discovered {
	if explicit != "" {
		return Discovered{Path: explicit, Source: SourceFlag}
	}
	if env.Getenv != nil {
		if v := strings.TrimSpace(env.Getenv(EnvConfig)); v != "" {
			return Discovered{Path: v, Source: SourceEnv}
		}
	}
	for _, c := range env.Dirs(userdirs.KindConfig, "", "") {
		p := filepath.Join(c.Path, ConfigFileName)
		if fileExists(p) {
			return Discovered{Path: p, Source: SourceDirs + " (" + c.Source + ")"}
		}
	}
	return Discovered{}
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// AssetsConfig holds image-pack roots (J2P-015). Later beads add their keys as
// new fields on Config: the loader is strict YAML, so a key never needs a
// loader change.
type AssetsConfig struct {
	// Roots are image pack root directories, searched in order. Entries may
	// use ~, $VAR and (on Windows) %VAR%; a relative entry is relative to the
	// directory of the config file.
	Roots []string `yaml:"roots"`
}

// ExpandPath expands a leading ~ and allow-listed environment references
// (HOME, BRAND_ASSETS, JSON2PPTX_*, and on Windows USERPROFILE, LOCALAPPDATA,
// APPDATA) in a path read from the config file, then resolves a relative path
// against baseDir. ok is false when a referenced variable is unset or not
// allow-listed: the entry is skipped rather than turned into a wrong path.
func ExpandPath(raw, baseDir string) (string, bool) {
	home, _ := os.UserHomeDir()
	return expandPath(raw, baseDir, runtime.GOOS, home, os.LookupEnv)
}

func expandPath(raw, baseDir, goos, home string, lookup func(string) (string, bool)) (string, bool) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", false
	}
	if rest, isHome := cutHome(p, goos); isHome {
		if home == "" {
			return "", false
		}
		p = filepath.Join(home, filepath.FromSlash(strings.ReplaceAll(rest, `\`, "/")))
	}
	ok := true
	p = os.Expand(windowsPercent(p, goos), func(name string) string {
		v, found := lookup(name)
		if !envAllowed(name, goos) || !found || v == "" {
			ok = false
		}
		return v
	})
	if !ok {
		return "", false
	}
	if !filepath.IsAbs(p) && baseDir != "" {
		p = filepath.Join(baseDir, p)
	}
	return filepath.Clean(p), true
}

// cutHome reports a leading "~", "~/" (and "~\" on Windows) and the rest.
func cutHome(p, goos string) (string, bool) {
	if p == "~" {
		return "", true
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return rest, true
	}
	if rest, ok := strings.CutPrefix(p, `~\`); ok && goos == "windows" {
		return rest, true
	}
	return p, false
}

// windowsPercent rewrites %NAME% to ${NAME} on Windows.
func windowsPercent(p, goos string) string {
	if goos != "windows" {
		return p
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(p, '%')
		if i < 0 {
			break
		}
		j := strings.IndexByte(p[i+1:], '%')
		if j < 0 {
			break
		}
		b.WriteString(p[:i])
		b.WriteString("${" + p[i+1:i+1+j] + "}")
		p = p[i+j+2:]
	}
	b.WriteString(p)
	return b.String()
}

func envAllowed(name, goos string) bool {
	if goos == "windows" {
		name = strings.ToUpper(name)
		if name == "USERPROFILE" || name == "LOCALAPPDATA" || name == "APPDATA" {
			return true
		}
	}
	return name == "HOME" || name == "BRAND_ASSETS" || strings.HasPrefix(name, "JSON2PPTX_")
}

// resolveRoots expands every entry of the file's assets.roots.
func resolveRoots(roots []string, baseDir string) []string {
	var out []string
	for _, r := range roots {
		if p, ok := ExpandPath(r, baseDir); ok {
			out = append(out, p)
		} else {
			slog.Warn("config: skipping unusable assets.roots entry", "entry", r)
		}
	}
	return out
}

// AssetRoots returns the expanded assets.roots of the discovered config file,
// or nil when there is none, it cannot be read, or it sets no roots.
func AssetRoots() []string {
	cfg, err := Load("")
	if err != nil || len(cfg.Assets.Roots) == 0 {
		return nil
	}
	return cfg.Assets.Roots
}
