package imagepack

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func TestRootsFromConfigThenPerOSDefault(t *testing.T) {
	d := testutil.IsolateUserDirs(t)
	t.Setenv(EnvAssets, "")
	// No config: the per-OS data dir first, then the legacy dotfiles.
	got := Roots()
	if len(got) < 2 || got[1] != filepath.Join(d.Home, ".json2pptx", "assets") {
		t.Fatalf("default roots = %v", got)
	}
	osData, _ := userdirs.WriteTarget(userdirs.Dirs(userdirs.KindData, "assets", ""))
	if got[0] != osData.Path {
		t.Errorf("first root = %q, want the per-OS data dir %q", got[0], osData.Path)
	}
	// assets.roots in the config file replaces the defaults.
	cfgW, _ := userdirs.WriteTarget(userdirs.Config(""))
	cfgDir := cfgW.Path
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	packs := filepath.Join(t.TempDir(), "packs")
	body := "assets:\n  roots:\n    - " + filepath.ToSlash(packs) + "\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Roots(); len(got) != 1 || got[0] != filepath.Clean(packs) {
		t.Errorf("config roots = %v, want [%s]", got, packs)
	}
	// JSON2PPTX_ASSETS still outranks the config file.
	env := t.TempDir()
	t.Setenv(EnvAssets, env)
	if got := Roots(); len(got) != 1 || got[0] != env {
		t.Errorf("env roots = %v", got)
	}
}
