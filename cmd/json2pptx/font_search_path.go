package main

import (
	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/fontdirs"
	"github.com/sebahrens/json2pptx/internal/userdirs"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// fontSearchDirs is the font search path of the running process: the existing
// directories of fontdirs.Env.Dirs (JSON2PPTX_FONT_DIRS, fonts.dirs, the data
// fonts directory, per-user and system font directories). Never nil, so the
// canvas default list is not substituted when nothing exists.
func fontSearchDirs() []string {
	dirs := fontdirs.Existing(fontdirs.Current(config.FontDirs()).Dirs())
	if dirs == nil {
		dirs = []string{}
	}
	return dirs
}

// pinnedFontDirs are the deployment-supplied font directories (not the OS ones):
// a face resolved from them is host independent for fit measurement.
func pinnedFontDirs() []string {
	return fontdirs.Pinned(fontdirs.Current(config.FontDirs()).Dirs())
}

// fontIndexCacheDir holds the cached font index (a per-OS cache directory).
func fontIndexCacheDir() string {
	if w, ok := userdirs.WriteTarget(userdirs.Cache("fonts")); ok {
		return w.Path
	}
	return ""
}

// The font index is built lazily, once, before the first system font lookup,
// so the config file and --config are already in effect.
func init() {
	fontcache.SetSearchPath(fontSearchDirs, fontIndexCacheDir)
	fontcache.SetPinnedDirs(pinnedFontDirs)
}
