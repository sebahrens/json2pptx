package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Environment variables of the templates.* keys.
const (
	EnvTemplatesDir     = "JSON2PPTX_TEMPLATES_DIR"
	EnvDefaultTemplate  = "JSON2PPTX_DEFAULT_TEMPLATE"
	EnvBundledTemplates = "JSON2PPTX_BUNDLED_TEMPLATES"
)

// Keys of Config.Sources.
const (
	SourceKeyTemplateDirs     = "templates.dirs"
	SourceKeyTemplateDefault  = "templates.default"
	SourceKeyTemplateBundled  = "templates.include_bundled"
	envPrefix                 = "JSON2PPTX_"
	platformConventionEnvName = "PORT" // injected by hosting platforms: no deprecation note
)

// SplitDirList splits an OS path list (":" on Unix, ";" on Windows) into its
// non-empty, trimmed entries.
func SplitDirList(s string) []string {
	var out []string
	for _, p := range filepath.SplitList(s) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// JoinDirList is the inverse of SplitDirList.
func JoinDirList(dirs []string) string { return strings.Join(dirs, string(os.PathListSeparator)) }

func (c *Config) setSource(key, source string) {
	if c.Sources == nil {
		c.Sources = map[string]string{}
	}
	c.Sources[key] = source
}

// applyTemplatesFile folds the file's templates.* keys: entries of dirs
// expand like assets.roots, and dir (the older single-directory key) is
// searched after them. Templates.Dir ends up as the one path list every
// resolver reads.
func applyTemplatesFile(cfg *Config, path string) {
	t := &cfg.Templates
	var dirs []string
	for _, d := range t.Dirs {
		if p, ok := ExpandPath(d, filepath.Dir(path)); ok {
			dirs = append(dirs, p)
		} else {
			warnOnce("config: skipping unusable templates.dirs entry", d)
		}
	}
	t.Dirs = dirs
	if t.Dir != "" && t.Dir != DefaultTemplatesDir {
		dirs = append(dirs, SplitDirList(t.Dir)...)
	}
	if len(dirs) > 0 {
		t.Dir = JoinDirList(dirs)
		cfg.setSource(SourceKeyTemplateDirs, "file:"+path)
	}
	t.Default = strings.TrimSpace(t.Default)
	if t.Default != "" {
		cfg.setSource(SourceKeyTemplateDefault, "file:"+path)
	}
	if t.IncludeBundled != nil {
		cfg.setSource(SourceKeyTemplateBundled, "file:"+path)
	}
}

// applyTemplateDirEnv applies JSON2PPTX_TEMPLATES_DIR (an OS path list), or
// the deprecated bare TEMPLATES_DIR when the prefixed name is unset. The
// prefixed name always wins.
func applyTemplateDirEnv(cfg *Config) {
	v, name := envAliasNamed("TEMPLATES_DIR")
	if v == "" {
		return
	}
	cfg.Templates.Dir = v
	cfg.Templates.Dirs = SplitDirList(v)
	cfg.setSource(SourceKeyTemplateDirs, "env:"+name)
}

// applyTemplateDefaultEnv applies JSON2PPTX_DEFAULT_TEMPLATE and
// JSON2PPTX_BUNDLED_TEMPLATES.
func applyTemplateDefaultEnv(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv(EnvDefaultTemplate)); v != "" {
		cfg.Templates.Default = v
		cfg.setSource(SourceKeyTemplateDefault, "env:"+EnvDefaultTemplate)
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv(EnvBundledTemplates))); v != "" {
		on := true
		switch v {
		case "0", "false", "no", "off":
			on = false
		case "1", "true", "yes", "on":
		default:
			slog.Warn("ignoring invalid "+EnvBundledTemplates+" env var", "value", v, "valid", "0, 1")
			return
		}
		cfg.Templates.IncludeBundled = &on
		cfg.setSource(SourceKeyTemplateBundled, "env:"+EnvBundledTemplates)
	}
}

// envAlias returns the value of JSON2PPTX_<bare>, else of the deprecated
// unprefixed <bare> name.
func envAlias(bare string) string {
	v, _ := envAliasNamed(bare)
	return v
}

// envAliasNamed is envAlias that also names the variable the value came from.
// The unprefixed names (TEMPLATES_DIR, OUTPUT_DIR, SVG_*, ...) are generic
// enough to be present in an unrelated environment (CI, base images): they stay
// accepted, below the prefixed name, and say once that they are deprecated.
func envAliasNamed(bare string) (value, name string) {
	prefixed := envPrefix + bare
	if v := os.Getenv(prefixed); v != "" {
		return v, prefixed
	}
	v := os.Getenv(bare)
	if v == "" {
		return "", ""
	}
	if bare != platformConventionEnvName {
		warnOnce("deprecated environment variable: use "+prefixed+" instead of "+bare, bare)
	}
	return v, bare
}

var warned sync.Map

// warnOnce logs msg for key once per process.
func warnOnce(msg, key string) {
	if _, dup := warned.LoadOrStore(msg+"\x00"+key, true); !dup {
		slog.Warn(msg, "name", key)
	}
}
