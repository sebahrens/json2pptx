package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// UserDirs are the directories IsolateUserDirs created.
type UserDirs struct {
	Home   string // HOME and USERPROFILE: what os.UserHomeDir returns
	Config string // $XDG_CONFIG_HOME
	Data   string // $XDG_DATA_HOME
	Cache  string // $XDG_CACHE_HOME
	State  string // $XDG_STATE_HOME
}

// userDirOverrides are the variables that redirect a json2pptx directory; each
// is removed from the environment for the test so a developer's own setting
// cannot leak in.
var userDirOverrides = []string{
	"JSON2PPTX_HOME", "JSON2PPTX_CONFIG", "JSON2PPTX_CONFIG_DIR", "JSON2PPTX_DATA_DIR",
	"JSON2PPTX_CACHE_DIR", "JSON2PPTX_STATE_DIR",
	"JSON2PPTX_TEMPLATES_DIR", "MD2PPTX_TEMPLATES_DIR", "JSON2PPTX_ASSETS",
	"JSON2PPTX_ICONS", "JSON2PPTX_FONT_DIRS", "JSON2PPTX_SKILL_DIR",
	"JSON2PPTX_WIKI_STATE_DIR", "JSON2PPTX_DEFAULT_TEMPLATE", "JSON2PPTX_BUNDLED_TEMPLATES",
	"TEMPLATES_DIR",
}

// IsolateUserDirs points every user-directory variable at one t.TempDir()
// subtree for the duration of the test, on every OS: os.UserHomeDir reads HOME
// on Linux and macOS but USERPROFILE on Windows, and os.UserCacheDir ignores
// HOME when XDG_CACHE_HOME is set, so setting HOME alone isolates nothing
// reliably. The XDG and Windows variables take the per-OS default locations
// under the fake home (.config, .local/share, .cache, .local/state,
// AppData/Roaming, AppData/Local), so a test that inspects
// <home>/.cache/json2pptx sees the same place on every OS; the JSON2PPTX_*
// directory overrides are unset.
func IsolateUserDirs(t testing.TB) UserDirs {
	t.Helper()
	home := t.TempDir()
	d := UserDirs{
		Home:   home,
		Config: filepath.Join(home, ".config"),
		Data:   filepath.Join(home, ".local", "share"),
		Cache:  filepath.Join(home, ".cache"),
		State:  filepath.Join(home, ".local", "state"),
	}
	for k, v := range map[string]string{
		"HOME":            home,
		"USERPROFILE":     home,
		"XDG_CONFIG_HOME": d.Config,
		"XDG_DATA_HOME":   d.Data,
		"XDG_CACHE_HOME":  d.Cache,
		"XDG_STATE_HOME":  d.State,
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
	} {
		t.Setenv(k, v)
	}
	for _, k := range userDirOverrides {
		t.Setenv(k, "") // registers the restore of the previous value
		_ = os.Unsetenv(k)
	}
	return d
}
