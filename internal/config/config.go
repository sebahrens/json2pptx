// Package config provides configuration management for the slide generator service.
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/safeyaml"
)

// Config holds all configuration for the service.
type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Templates TemplatesConfig `yaml:"templates"`
	Storage   StorageConfig   `yaml:"storage"`
	Images    ImageConfig     `yaml:"images"`
	SVG       types.SVGConfig `yaml:"svg"`
	Assets    AssetsConfig    `yaml:"assets"`
	// FontMap says which open face stands for a family the host may not have
	// (family -> {family, exact, class, margin_pct}); it overlays the built-in
	// table (Calibri -> Carlito, Cambria -> Caladea, ...). JSON2PPTX_FONT_MAP
	// (a JSON object of the same shape) replaces it. Load installs it for the
	// text measurer (go-slide-creator-x5oj9).
	FontMap map[string]types.FontAlias `yaml:"font_map"`
	Fonts   FontsConfig                `yaml:"fonts"`

	// AgentNotes is the deployment's text channel to agents (agent_notes.go).
	AgentNotes AgentNotesConfig `yaml:"agent_notes"`

	// LayoutVocab extends the layout-name vocabulary (role -> words, see
	// internal/layoutvocab and docs/CONFIG.md): "closing": ["abschlussfolie"].
	LayoutVocab map[string][]string `yaml:"layout_vocab"`
	// BriefVocab extends the plan_deck brief cues beyond the built-in English,
	// German, French, Italian and Spanish ones: slide_nouns, audience_labels
	// and comparison_cues, each a list of words (docs/CONFIG.md).
	BriefVocab map[string][]string `yaml:"brief_vocab"`
	// Language is the default BCP 47 text language of generated runs, footers
	// and notes ("de-CH"); JSON2PPTX_LANG overrides it and a deck's own
	// language field overrides both.
	Language string `yaml:"language"`

	// File is the config file Load read ("" for defaults) and FileSource how it
	// was found; neither is a YAML key.
	File       string `yaml:"-"`
	FileSource string `yaml:"-"`

	// Sources says where each template setting came from ("templates.dirs",
	// "templates.default", "templates.include_bundled": "env:NAME", "file:PATH");
	// a key that is absent holds its built-in value. Not a YAML key.
	Sources map[string]string `yaml:"-"`
}

// ValidationMode defines how template validation errors are handled.
type ValidationMode string

const (
	ValidationModeStrict ValidationMode = "strict"
	ValidationModeSoft   ValidationMode = "soft"
)

// ImageConfig holds configuration for image handling and security.
type ImageConfig struct {
	AllowedBasePaths []string `yaml:"allowed_base_paths"`
}

// ServerConfig holds HTTP server configuration.
type ServerConfig struct {
	Bind               string        `yaml:"bind"`
	APIToken           string        `yaml:"-"` // Environment-only secret: JSON2PPTX_API_TOKEN.
	CORSAllowedOrigins []string      `yaml:"cors_allowed_origins"`
	Port               int           `yaml:"port"`
	ReadTimeout        time.Duration `yaml:"read_timeout"`
	WriteTimeout       time.Duration `yaml:"write_timeout"`
	ShutdownTimeout    time.Duration `yaml:"shutdown_timeout"`
	// MaxSlidesPerRequest caps slides per /convert request (0 = default 500).
	MaxSlidesPerRequest int `yaml:"max_slides_per_request"`
	// MaxConcurrentConverts bounds concurrent /convert requests (0 = default 4).
	MaxConcurrentConverts int `yaml:"max_concurrent_converts"`
	// PprofPort is the port for the pprof debug server. 0 disables pprof.
	PprofPort int    `yaml:"pprof_port"`
	PprofBind string `yaml:"pprof_bind"`
}

// TemplatesConfig holds template directory configuration.
type TemplatesConfig struct {
	// Dir is the effective explicit templates location: one directory or an
	// OS path list (":" / ";" separated) searched in order. Load folds the
	// file's dirs and dir, and JSON2PPTX_TEMPLATES_DIR, into it; "./templates"
	// means nothing was configured.
	Dir string `yaml:"dir"`
	// Dirs are additional template directories searched in order before the
	// per-OS user directories. ~, $VAR and %VAR% expand as in assets.roots; a
	// relative entry is relative to the config file's directory.
	Dirs           []string       `yaml:"dirs"`
	CacheDir       string         `yaml:"cache_dir"`
	ValidationMode ValidationMode `yaml:"validation_mode"`
	// Default is the template a deck gets when it pins none and the call names
	// none; it outranks an archetype's own preference. Any name the templates
	// directories resolve may be used. JSON2PPTX_DEFAULT_TEMPLATE overrides it.
	Default string `yaml:"default"`
	// IncludeBundled false hides the templates embedded in the binary from
	// every listing, lookup and default. Unset means true.
	// JSON2PPTX_BUNDLED_TEMPLATES=0 overrides it.
	IncludeBundled *bool `yaml:"include_bundled"`
}

// DefaultTemplatesDir is TemplatesConfig.Dir when nothing sets it.
const DefaultTemplatesDir = "./templates"

// BundledIncluded reports whether the embedded template set is offered.
func (tc *TemplatesConfig) BundledIncluded() bool {
	return tc.IncludeBundled == nil || *tc.IncludeBundled
}

// IsStrictValidation returns true if template validation is in strict mode.
func (tc *TemplatesConfig) IsStrictValidation() bool {
	return tc.ValidationMode == ValidationModeStrict
}

// StorageConfig holds file storage configuration.
type StorageConfig struct {
	OutputDir       string        `yaml:"output_dir"`
	FileRetention   time.Duration `yaml:"file_retention"`
	CleanupInterval time.Duration `yaml:"cleanup_interval"`
	TempFileMaxAge  time.Duration `yaml:"temp_file_max_age"`
}

// DefaultConfig returns configuration with default values.
func DefaultConfig() Config {
	return Config{
		Server: ServerConfig{
			Port:        8080,
			Bind:        "127.0.0.1",
			ReadTimeout: 30 * time.Second,
			// Must exceed the /convert timeout (2m) so slow converts get a
			// 504 response instead of a dropped connection.
			WriteTimeout:    150 * time.Second,
			ShutdownTimeout: 10 * time.Second,
			PprofPort:       0,
			PprofBind:       "127.0.0.1",
		},
		Templates: TemplatesConfig{
			Dir:            DefaultTemplatesDir,
			CacheDir:       "./cache/templates",
			ValidationMode: ValidationModeSoft,
		},
		Storage: StorageConfig{
			OutputDir:       "./output",
			FileRetention:   1 * time.Hour,
			CleanupInterval: 5 * time.Minute,
			TempFileMaxAge:  1 * time.Hour,
		},
		Images: ImageConfig{
			AllowedBasePaths: []string{},
		},
		SVG: types.SVGConfig{
			Strategy:              types.SVGStrategyNative,
			Scale:                 types.DefaultSVGScale,
			NativeCompatibility:   types.SVGCompatIgnore,
			PreferredPNGConverter: types.PNGConverterAuto,
			MaxPNGWidth:           types.DefaultMaxPNGWidth,
		},
	}
}

// Load loads configuration from a YAML file, with environment variable overrides.
// When path is non-empty but the file does not exist (or is a directory), Load falls back to
// defaults. This is intentional: the Dockerfile hardcodes --config /app/config.yaml
// in CMD, so containers start cleanly with defaults when no config is mounted.
func Load(path string) (Config, error) {
	cfg := DefaultConfig()
	// An empty path means "discover": $JSON2PPTX_CONFIG, then config.yaml in
	// the per-OS config directory, then the legacy ~/.json2pptx.
	d := Discover(path)
	path = d.Path
	var configDir string // set once a config file was read

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			// A directory at the config path is treated like a missing file:
			// Docker creates an absent bind-mount source as an empty directory,
			// which would otherwise crash-loop the container.
			if !os.IsNotExist(err) && !isDir(path) {
				return Config{}, fmt.Errorf("read config file: %w", err)
			}
			// File not found — use defaults (see comment above).
		} else {
			if err := safeyaml.Unmarshal(data, &cfg); err != nil {
				return Config{}, fmt.Errorf("parse config file: %w", err)
			}
			cfg.File, cfg.FileSource = path, d.Source
			configDir = filepath.Dir(path)
			cfg.Assets.Roots = resolveRoots(cfg.Assets.Roots, filepath.Dir(path))
			cfg.Fonts.Dirs = resolveFontDirs(cfg.Fonts.Dirs, filepath.Dir(path))
			applyTemplatesFile(&cfg, path)
		}
	}

	applyEnvOverrides(&cfg)
	installFontMap(&cfg)
	applyAgentNotes(&cfg, configDir)

	return cfg, nil
}

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// applyEnvOverrides applies environment variable overrides to the config.
func applyEnvOverrides(cfg *Config) {
	applyServerEnvOverrides(&cfg.Server)
	applyTemplateEnvOverrides(cfg)
	applyStorageEnvOverrides(&cfg.Storage)
	applyImageEnvOverrides(&cfg.Images)
	applySVGEnvOverrides(&cfg.SVG)
	if v := strings.TrimSpace(os.Getenv("JSON2PPTX_LANG")); v != "" {
		cfg.Language = v
	}
}

// applyServerEnvOverrides applies server-related environment variable overrides.
func applyServerEnvOverrides(cfg *ServerConfig) {
	if v := os.Getenv("JSON2PPTX_BIND"); v != "" {
		cfg.Bind = v
	}
	if v, ok := os.LookupEnv("JSON2PPTX_API_TOKEN"); ok {
		cfg.APIToken = v
	}
	if v, ok := os.LookupEnv("JSON2PPTX_CORS_ALLOWED_ORIGINS"); ok {
		cfg.CORSAllowedOrigins = splitOrigins(v)
	}
	if v := envAlias("PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Port = port
		} else {
			slog.Warn("ignoring unparseable PORT env var, using default", "value", v, "default", cfg.Port, "error", err)
		}
	}
	applyPprofEnvOverrides(cfg)
}

// applyPprofEnvOverrides applies pprof debug server environment variable overrides.
func applyPprofEnvOverrides(cfg *ServerConfig) {
	if v := envAlias("PPROF_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port >= 0 && port <= 65535 {
			cfg.PprofPort = port
		} else if err != nil {
			slog.Warn("ignoring unparseable PPROF_PORT env var, using default", "value", v, "default", cfg.PprofPort, "error", err)
		} else {
			slog.Warn("ignoring out-of-range PPROF_PORT env var, using default", "value", v, "default", cfg.PprofPort)
		}
	}
	if v := envAlias("PPROF_BIND"); v != "" {
		cfg.PprofBind = v
	}
}

// applyTemplateEnvOverrides applies template-related environment variable overrides.
func applyTemplateEnvOverrides(cfg *Config) {
	applyTemplateDirEnv(cfg)
	applyTemplateDefaultEnv(cfg)
	if v := envAlias("TEMPLATE_VALIDATION_MODE"); v != "" {
		mode := ValidationMode(strings.ToLower(v))
		if mode == ValidationModeStrict || mode == ValidationModeSoft {
			cfg.Templates.ValidationMode = mode
		} else {
			slog.Warn("ignoring invalid TEMPLATE_VALIDATION_MODE env var, using default", "value", v, "valid", "strict, soft", "default", cfg.Templates.ValidationMode)
		}
	}
}

// applyStorageEnvOverrides applies storage-related environment variable overrides.
func applyStorageEnvOverrides(cfg *StorageConfig) {
	if v := envAlias("OUTPUT_DIR"); v != "" {
		cfg.OutputDir = v
	}
	if v := envAlias("TEMP_FILE_MAX_AGE"); v != "" {
		if d, err := parseDurationOrSeconds(v); err == nil && d > 0 {
			cfg.TempFileMaxAge = d
		} else if err != nil {
			slog.Warn("ignoring unparseable TEMP_FILE_MAX_AGE env var, using default", "value", v, "default", cfg.TempFileMaxAge, "error", err)
		} else {
			slog.Warn("ignoring non-positive TEMP_FILE_MAX_AGE env var, using default", "value", v, "default", cfg.TempFileMaxAge)
		}
	}
	if v := envAlias("TEMP_CLEANUP_INTERVAL"); v != "" {
		if d, err := parseDurationOrSeconds(v); err == nil && d > 0 {
			cfg.CleanupInterval = d
		} else if err != nil {
			slog.Warn("ignoring unparseable TEMP_CLEANUP_INTERVAL env var, using default", "value", v, "default", cfg.CleanupInterval, "error", err)
		} else {
			slog.Warn("ignoring non-positive TEMP_CLEANUP_INTERVAL env var, using default", "value", v, "default", cfg.CleanupInterval)
		}
	}
}

// applyImageEnvOverrides applies image-related environment variable overrides.
func applyImageEnvOverrides(cfg *ImageConfig) {
	if v := envAlias("ALLOWED_IMAGE_PATHS"); v != "" {
		cfg.AllowedBasePaths = parseCommaSeparated(v)
	}
}

// applySVGEnvOverrides applies SVG-related environment variable overrides.
func applySVGEnvOverrides(cfg *types.SVGConfig) {
	if v := envAlias("SVG_STRATEGY"); v != "" {
		strategy := types.SVGConversionStrategy(strings.ToLower(v))
		if strategy == types.SVGStrategyPNG || strategy == types.SVGStrategyEMF || strategy == types.SVGStrategyNative {
			cfg.Strategy = strategy
		} else {
			slog.Warn("ignoring invalid SVG_STRATEGY env var, using default", "value", v, "valid", "png, emf, native", "default", cfg.Strategy)
		}
	}
	if v := envAlias("SVG_SCALE"); v != "" {
		if scale, err := strconv.ParseFloat(v, 64); err == nil && scale > 0 {
			cfg.Scale = scale
		} else if err != nil {
			slog.Warn("ignoring unparseable SVG_SCALE env var, using default", "value", v, "default", cfg.Scale, "error", err)
		} else {
			slog.Warn("ignoring non-positive SVG_SCALE env var, using default", "value", v, "default", cfg.Scale)
		}
	}
	if v := envAlias("SVG_NATIVE_COMPATIBILITY"); v != "" {
		compat := types.SVGNativeCompatibility(strings.ToLower(v))
		switch compat {
		case types.SVGCompatWarn, types.SVGCompatFallback, types.SVGCompatStrict, types.SVGCompatIgnore:
			cfg.NativeCompatibility = compat
		default:
			slog.Warn("ignoring invalid SVG_NATIVE_COMPATIBILITY env var, using default", "value", v, "valid", "warn, fallback, strict, ignore", "default", cfg.NativeCompatibility)
		}
	}
	if v := envAlias("SVG_PNG_CONVERTER"); v != "" {
		converter := strings.ToLower(v)
		switch converter {
		case types.PNGConverterAuto, types.PNGConverterRsvg, types.PNGConverterResvg:
			cfg.PreferredPNGConverter = converter
		default:
			slog.Warn("ignoring invalid SVG_PNG_CONVERTER env var, using default", "value", v, "valid", "auto, rsvg-convert, resvg", "default", cfg.PreferredPNGConverter)
		}
	}
	if v := envAlias("MAX_PNG_WIDTH"); v != "" {
		if width, err := strconv.Atoi(v); err == nil && width >= 0 {
			cfg.MaxPNGWidth = width
		} else if err != nil {
			slog.Warn("ignoring unparseable MAX_PNG_WIDTH env var, using default", "value", v, "default", cfg.MaxPNGWidth, "error", err)
		} else {
			slog.Warn("ignoring negative MAX_PNG_WIDTH env var, using default", "value", v, "default", cfg.MaxPNGWidth)
		}
	}
}

// parseDurationOrSeconds parses a duration string using time.ParseDuration.
// If the value has no unit suffix (e.g., "1800"), it falls back to interpreting
// it as an integer number of seconds for backward compatibility.
func parseDurationOrSeconds(v string) (time.Duration, error) {
	// Try time.ParseDuration first (supports "30m", "1h", "90s", etc.)
	if d, err := time.ParseDuration(v); err == nil {
		return d, nil
	}
	// Fall back to integer seconds for backward compatibility
	secs, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("not a valid duration or integer seconds: %q", v)
	}
	return time.Duration(secs) * time.Second, nil
}

// parseCommaSeparated splits a comma-separated string into a slice of trimmed strings.
func parseCommaSeparated(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// Validate checks that the configuration is valid.
func (c *Config) Validate() error {
	for _, origin := range c.Server.CORSAllowedOrigins {
		if origin == "*" {
			continue
		}
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("invalid CORS origin %q: use an exact http(s) origin or *", origin)
		}
	}
	if strings.ContainsAny(c.Server.APIToken, " \t\r\n") {
		return fmt.Errorf("JSON2PPTX_API_TOKEN must not contain whitespace")
	}

	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}
	if c.Templates.Dir == "" {
		return fmt.Errorf("templates directory is required")
	}
	if c.Storage.OutputDir == "" {
		return fmt.Errorf("output directory is required")
	}
	// A non-positive retention would make the output cleaner treat every file
	// as expired the moment it is written (go-slide-creator-s1uvj.22).
	if c.Storage.FileRetention <= 0 {
		return fmt.Errorf("storage file_retention must be positive, got %s", c.Storage.FileRetention)
	}
	return nil
}

func splitOrigins(value string) []string {
	var origins []string
	for _, part := range strings.Split(value, ",") {
		if v := strings.TrimSpace(part); v != "" {
			origins = append(origins, v)
		}
	}
	return origins
}
