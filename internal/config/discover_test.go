package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func envOf(goos, home string, vars map[string]string) userdirs.Env {
	return userdirs.Env{GOOS: goos, Home: home, Getenv: func(k string) string { return vars[k] }}
}

// cfgDirOf is where this OS's resolver reads config.yaml from.
func cfgDirOf(t *testing.T) string {
	t.Helper()
	w, ok := userdirs.WriteTarget(userdirs.Config(""))
	if !ok {
		t.Fatal("no config write target")
	}
	return w.Path
}

func TestDiscoverOrder(t *testing.T) {
	has := func(paths ...string) func(string) bool {
		return func(p string) bool {
			for _, x := range paths {
				if x == p {
					return true
				}
			}
			return false
		}
	}
	cases := []struct {
		name     string
		explicit string
		env      userdirs.Env
		files    func(string) bool
		want     string
	}{
		{"flag wins over env", "/f.yaml", envOf("linux", "/h", map[string]string{EnvConfig: "/e.yaml"}), has(), "/f.yaml"},
		{"env wins over dirs", "", envOf("linux", "/h", map[string]string{EnvConfig: "/e.yaml"}), has("/h/.config/json2pptx/config.yaml"), "/e.yaml"},
		{"linux xdg", "", envOf("linux", "/h", map[string]string{"XDG_CONFIG_HOME": "/x"}), has("/x/json2pptx/config.yaml"), "/x/json2pptx/config.yaml"},
		{"linux default", "", envOf("linux", "/h", nil), has("/h/.config/json2pptx/config.yaml"), "/h/.config/json2pptx/config.yaml"},
		{"darwin", "", envOf("darwin", "/Users/u", nil), has("/Users/u/Library/Application Support/json2pptx/config.yaml"), "/Users/u/Library/Application Support/json2pptx/config.yaml"},
		{"windows appdata", "", envOf("windows", "/u", map[string]string{"APPDATA": "/R"}), has("/R/json2pptx/config.yaml"), "/R/json2pptx/config.yaml"},
		{"legacy dotdir", "", envOf("linux", "/h", nil), has("/h/.json2pptx/config.yaml"), "/h/.json2pptx/config.yaml"},
		{"none", "", envOf("linux", "/h", nil), has(), ""},
	}
	for _, c := range cases {
		if got := discoverIn(c.explicit, c.env, c.files).Path; got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

// Load("") reads the file found in the user config directory: before J2P-003
// only an explicit path was ever read.
func TestLoadDiscoversUserConfig(t *testing.T) {
	d := testutil.IsolateUserDirs(t)
	dir := cfgDirOf(t)
	t.Log("config dir", dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "templates:\n  dir: /corp/templates\nassets:\n  roots:\n    - packs\n    - ~/more\n"
	if err := os.WriteFile(filepath.Join(dir, ConfigFileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Templates.Dir != "/corp/templates" {
		t.Errorf("templates.dir = %q", cfg.Templates.Dir)
	}
	want := []string{filepath.Join(dir, "packs"), filepath.Join(d.Home, "more")}
	if len(cfg.Assets.Roots) != 2 || cfg.Assets.Roots[0] != want[0] || cfg.Assets.Roots[1] != want[1] {
		t.Errorf("assets.roots = %v, want %v", cfg.Assets.Roots, want)
	}
	if cfg.File == "" || cfg.FileSource == "" {
		t.Errorf("File/FileSource not recorded: %q %q", cfg.File, cfg.FileSource)
	}
}

func TestLoadEnvConfigAndMissingFile(t *testing.T) {
	testutil.IsolateUserDirs(t)
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte("templates:\n  dir: /from/env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvConfig, p)
	if cfg, err := Load(""); err != nil || cfg.Templates.Dir != "/from/env" {
		t.Fatalf("env config: %v %q", err, cfg.Templates.Dir)
	}
	// the flag beats the env var; a missing file is defaults, not an error
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err != nil || cfg.Templates.Dir != DefaultConfig().Templates.Dir {
		t.Fatalf("missing explicit file: %v %q", err, cfg.Templates.Dir)
	}
}

func TestExpandPath(t *testing.T) {
	lookup := func(k string) (string, bool) {
		v, ok := map[string]string{"HOME": "/h", "JSON2PPTX_X": "/jx", "SECRET": "s", "LOCALAPPDATA": "/L"}[k]
		return v, ok
	}
	cases := []struct {
		raw, goos string
		want      string
		ok        bool
	}{
		{"~/a", "linux", "/h/a", true},
		{"$HOME/a", "linux", "/h/a", true},
		{"${JSON2PPTX_X}/p", "linux", "/jx/p", true},
		{"$SECRET/p", "linux", "", false},            // not allow-listed
		{"$JSON2PPTX_MISSING/p", "linux", "", false}, // unset
		{"%LOCALAPPDATA%/x", "windows", "/L/x", true},
		{"%LOCALAPPDATA%/x", "linux", "/base/%LOCALAPPDATA%/x", true}, // literal off Windows
		{"rel/p", "linux", "/base/rel/p", true},
		{"", "linux", "", false},
	}
	for _, c := range cases {
		got, ok := expandPath(c.raw, "/base", c.goos, "/h", lookup)
		if ok != c.ok || (ok && filepath.ToSlash(got) != c.want) {
			t.Errorf("expandPath(%q,%s) = %q,%v want %q,%v", c.raw, c.goos, got, ok, c.want, c.ok)
		}
	}
}
