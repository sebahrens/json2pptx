package config

import "log/slog"

// FontsConfig holds the font search path (docs/CONFIG.md, fonts.dirs).
type FontsConfig struct {
	// Dirs are extra font directories, searched after $JSON2PPTX_FONT_DIRS and
	// before the per-OS data fonts directory and the system font directories.
	// Entries may use ~, $VAR and (on Windows) %VAR%; a relative entry is
	// relative to the directory of the config file.
	Dirs []string `yaml:"dirs"`
}

// resolveFontDirs expands every entry of the file's fonts.dirs.
func resolveFontDirs(dirs []string, baseDir string) []string {
	var out []string
	for _, d := range dirs {
		if p, ok := ExpandPath(d, baseDir); ok {
			out = append(out, p)
		} else {
			slog.Warn("config: skipping unusable fonts.dirs entry", "entry", d)
		}
	}
	return out
}

// FontDirs returns the expanded fonts.dirs of the discovered config file, or
// nil when there is none, it cannot be read, or it sets no directories.
func FontDirs() []string {
	cfg, err := Load("")
	if err != nil {
		return nil
	}
	return cfg.Fonts.Dirs
}
