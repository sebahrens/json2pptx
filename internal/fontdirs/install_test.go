package fontdirs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/fonts"
)

func TestInstallDirIsAnOSVisibleUserFontDirectory(t *testing.T) {
	cases := []struct {
		name string
		env  Env
		want string
	}{
		{"mac", Env{User: envFor("darwin", "/Users/u", nil)}, filepath.Join("/Users/u", "Library", "Fonts")},
		{"linux", Env{User: envFor("linux", "/home/u", nil)}, filepath.Join("/home/u", ".local", "share", "fonts", "json2pptx")},
		{"linux xdg", Env{User: envFor("linux", "/home/u", map[string]string{"XDG_DATA_HOME": "/x"})}, filepath.Join("/x", "fonts", "json2pptx")},
		{"windows", Env{User: envFor("windows", `C:\u`, map[string]string{"LOCALAPPDATA": `C:\u\L`})}, filepath.Join(`C:\u\L`, "Microsoft", "Windows", "Fonts")},
		{"no home", Env{User: envFor("linux", "", nil)}, ""},
	}
	for _, c := range cases {
		if got := c.env.InstallDir(); got != c.want {
			t.Errorf("%s: InstallDir = %q, want %q", c.name, got, c.want)
		}
	}
	// The directory is scanned recursively, so its parent being on the search path is enough.
	env := Env{User: envFor("linux", "/home/u", nil)}
	if !contains(paths(env.Dirs()), filepath.Dir(env.InstallDir())) {
		t.Errorf("install dir %q is not on the search path %v", env.InstallDir(), paths(env.Dirs()))
	}
}

func TestInstallCarlitoWritesFacesAndLicense(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "fonts")
	files, err := InstallCarlito(dir)
	if err != nil || len(files) != 3 {
		t.Fatalf("InstallCarlito = %v, %v", files, err)
	}
	reg, err := os.ReadFile(filepath.Join(dir, "Carlito-Regular.ttf"))
	if err != nil || !bytes.Equal(reg, fonts.CarlitoRegular) {
		t.Fatalf("regular face not written intact: %v", err)
	}
	if lic, err := os.ReadFile(filepath.Join(dir, "Carlito-OFL.txt")); err != nil || len(lic) == 0 {
		t.Fatalf("license not written: %v", err)
	}
	if _, err := InstallCarlito(""); err == nil {
		t.Fatal("empty directory must be an error")
	}
}
