package fontdirs

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func envFor(goos, home string, vars map[string]string, exists ...string) userdirs.Env {
	have := map[string]bool{}
	for _, e := range exists {
		have[e] = true
	}
	return userdirs.Env{
		GOOS: goos, Home: home,
		Getenv: func(k string) string { return vars[k] },
		Exists: func(p string) bool { return have[p] },
	}
}

func paths(dirs []Dir) []string {
	var out []string
	for _, d := range dirs {
		out = append(out, d.Path)
	}
	return out
}

func TestLinuxOrderAndXDGDataDirsSplit(t *testing.T) {
	env := Env{
		User: envFor("linux", "/home/u", map[string]string{
			"JSON2PPTX_FONT_DIRS": "/deploy/fonts:/other/fonts",
			"XDG_DATA_DIRS":       "/usr/local/share:/usr/share",
			"XDG_DATA_HOME":       "/home/u/.xdg",
		}),
		ConfigDirs: []string{"/etc/j2p/fonts"},
	}
	got := paths(env.Dirs())
	want := []string{
		"/deploy/fonts", "/other/fonts", // 1: env
		"/etc/j2p/fonts",                                                                     // 2: config
		"/home/u/.xdg/json2pptx/fonts", "/home/u/.json2pptx/fonts", "/home/u/.md2pptx/fonts", // 3: data
		"/home/u/.xdg/fonts", "/home/u/.local/share/fonts", "/home/u/.fonts", // 4: user
		"/usr/share/fonts", "/usr/local/share/fonts", // 5: system (the XDG entries dedupe into these)
	}
	// XDG_DATA_DIRS entries become one fonts dir each, never one joined path.
	for _, p := range got {
		if p == filepath.Join("/usr/local/share:/usr/share", "fonts") {
			t.Fatalf("XDG_DATA_DIRS joined as one path: %v", got)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order:\n got  %v\n want %v", got, want)
	}
}

func TestLinuxXDGDataDirsEntriesEachGetFontsDir(t *testing.T) {
	env := Env{User: envFor("linux", "/h", map[string]string{"XDG_DATA_DIRS": "/opt/a:/opt/b"})}
	got := paths(env.Dirs())
	for _, w := range []string{"/opt/a/fonts", "/opt/b/fonts"} {
		if !contains(got, w) {
			t.Errorf("missing %s in %v", w, got)
		}
	}
}

func TestWSLAddsWindowsFonts(t *testing.T) {
	on := Env{User: envFor("linux", "/h", nil, "/mnt/c/Windows/Fonts"), IsWSL: true}
	d := on.Dirs()
	last := d[len(d)-1]
	if last.Path != "/mnt/c/Windows/Fonts" || last.Source != SourceWSL || !last.Exists {
		t.Fatalf("last = %+v", last)
	}
	off := Env{User: envFor("linux", "/h", nil)}
	if contains(paths(off.Dirs()), "/mnt/c/Windows/Fonts") {
		t.Fatal("non-WSL host searches /mnt/c")
	}
}

func TestMacAndWindowsUserDirs(t *testing.T) {
	mac := paths(Env{User: envFor("darwin", "/Users/u", nil)}.Dirs())
	if !contains(mac, "/Users/u/Library/Fonts") || !contains(mac, "/Library/Fonts") {
		t.Fatalf("mac: %v", mac)
	}
	if contains(mac, "/Users/u/.local/share/fonts") {
		t.Fatalf("mac lists linux dirs: %v", mac)
	}
	win := paths(Env{User: envFor("windows", `C:\Users\u`, map[string]string{
		"LOCALAPPDATA": `C:\Users\u\AppData\Local`, "SYSTEMDRIVE": `D:`,
	})}.Dirs())
	for _, w := range []string{
		filepath.Join(`C:\Users\u\AppData\Local`, "Microsoft", "Windows", "Fonts"),
		filepath.Join(`D:`, `\`, "Windows", "Fonts"),
	} {
		if !contains(win, w) {
			t.Errorf("windows: missing %q in %v", w, win)
		}
	}
}

func TestExistingFiltersMissing(t *testing.T) {
	env := Env{User: envFor("darwin", "/Users/u", nil, "/Library/Fonts")}
	got := Existing(env.Dirs())
	if !reflect.DeepEqual(got, []string{"/Library/Fonts"}) {
		t.Fatalf("Existing = %v", got)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
