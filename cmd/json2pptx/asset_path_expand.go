package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// assetPathEnv is everything asset-path expansion depends on, injected so the
// Windows branches are table-tested on any host.
type assetPathEnv struct {
	goos   string
	home   string
	lookup func(string) (string, bool)
	dirs   userdirs.Env
}

func currentAssetPathEnv() assetPathEnv {
	dirs := userdirs.Current()
	return assetPathEnv{goos: runtime.GOOS, home: dirs.Home, lookup: os.LookupEnv, dirs: dirs}
}

// expandAssetPath expands a leading "~", "~/" (and "~\" on Windows) to the
// user's home directory and expands "$VAR" / "${VAR}" references (and
// "%VAR%" on Windows) via the process environment. The leading-tilde rule
// mirrors POSIX shells: embedded tildes are passed through unchanged.
//
// When any referenced environment variable is unset, expansion is aborted and
// the variable name is returned in unsetVar — callers surface this as an
// ASSET_PATH_ENV_UNSET finding rather than letting an empty expansion silently
// produce a confusing "no such file" downstream. The returned path is the
// original rawPath when unsetVar is non-empty so error messages quote the
// agent's literal input.
func expandAssetPath(rawPath string) (string, string) {
	return currentAssetPathEnv().expand(rawPath)
}

func (e assetPathEnv) expand(rawPath string) (string, string) {
	p := e.expandTilde(rawPath)
	if e.goos == "windows" {
		p = windowsPercentVars.ReplaceAllString(p, "$${${1}}")
	}
	var unsetVar string
	expanded := os.Expand(p, func(name string) string {
		// Only allow-listed variables expand: an arbitrary name would let a
		// caller (an MCP model, or prompt-injected deck content) read any
		// server env var back out of a path diagnostic. A non-allow-listed
		// name is reported exactly like an unset one.
		v, ok := e.value(name)
		if !ok && unsetVar == "" {
			unsetVar = name
		}
		return v
	})
	if unsetVar != "" {
		return rawPath, unsetVar
	}
	return expanded, ""
}

// windowsPercentVars matches a cmd.exe style %NAME% reference; it is rewritten
// to ${NAME} so one os.Expand pass expands both syntaxes and no value is ever
// scanned twice.
var windowsPercentVars = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_]*)%`)

func (e assetPathEnv) expandTilde(p string) string {
	if e.home == "" {
		return p
	}
	if p == "~" {
		return e.home
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return e.joinHome(rest)
	}
	if rest, ok := strings.CutPrefix(p, `~\`); ok && e.goos == "windows" {
		return e.joinHome(rest)
	}
	return p
}

func (e assetPathEnv) joinHome(rest string) string {
	if e.goos == "windows" {
		rest = strings.ReplaceAll(rest, `\`, "/")
	}
	return filepath.Join(e.home, filepath.FromSlash(rest))
}

// value resolves one allow-listed variable. HOME falls back to the home
// directory when unset (it normally is on Windows); JSON2PPTX_ASSETS and
// JSON2PPTX_ICONS fall back to the resolved per-OS root of their feature.
func (e assetPathEnv) value(name string) (string, bool) {
	if !e.allowed(name) {
		return "", false
	}
	if v, ok := e.lookup(name); ok {
		return v, true
	}
	switch name {
	case "HOME":
		return e.home, e.home != ""
	case "JSON2PPTX_ASSETS", "JSON2PPTX_ICONS":
		return e.featureRoot(strings.ToLower(strings.TrimPrefix(name, "JSON2PPTX_")))
	}
	return "", false
}

func (e assetPathEnv) featureRoot(feature string) (string, bool) {
	f, ok := userdirs.FeatureByName(feature)
	if !ok {
		return "", false
	}
	cands := e.dirs.Feature(f)
	if c, ok := userdirs.First(cands); ok {
		return c.Path, true
	}
	if c, ok := userdirs.WriteTarget(cands); ok {
		return c.Path, true
	}
	return "", false
}

// allowed reports whether $name may be expanded inside an asset or template
// path: HOME, BRAND_ASSETS, any JSON2PPTX_* variable, and on Windows the
// profile directories USERPROFILE, LOCALAPPDATA and APPDATA (names compare
// case-insensitively there, like the environment does).
func (e assetPathEnv) allowed(name string) bool {
	if e.goos == "windows" {
		switch strings.ToUpper(name) {
		case "USERPROFILE", "LOCALAPPDATA", "APPDATA":
			return true
		}
		name = strings.ToUpper(name)
	}
	return name == "HOME" || name == "BRAND_ASSETS" || strings.HasPrefix(name, "JSON2PPTX_")
}

// assetPathEnvAllowed reports whether $name may be expanded inside an asset
// or template path on the running OS.
func assetPathEnvAllowed(name string) bool {
	return currentAssetPathEnv().allowed(name)
}
