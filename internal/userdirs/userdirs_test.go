package userdirs

import (
	"path/filepath"
	"testing"
)

func envOf(goos, home string, vars map[string]string, existing ...string) Env {
	have := map[string]bool{}
	for _, p := range existing {
		have[p] = true
	}
	return Env{
		GOOS:   goos,
		Home:   home,
		Getenv: func(k string) string { return vars[k] },
		Exists: func(p string) bool { return have[p] },
	}
}

func paths(c []Candidate) []string {
	var out []string
	for _, x := range c {
		out = append(out, x.Path)
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestPerOSDefaults(t *testing.T) {
	j := filepath.Join
	home := j(string(filepath.Separator), "h")
	cases := []struct {
		name      string
		env       Env
		kind      Kind
		wantFirst string
	}{
		{"linux config", envOf("linux", home, nil), KindConfig, j(home, ".config", "json2pptx")},
		{"linux data", envOf("linux", home, nil), KindData, j(home, ".local", "share", "json2pptx")},
		{"linux cache", envOf("linux", home, nil), KindCache, j(home, ".cache", "json2pptx")},
		{"linux state", envOf("linux", home, nil), KindState, j(home, ".local", "state", "json2pptx")},
		{"linux xdg data", envOf("linux", home, map[string]string{"XDG_DATA_HOME": j(home, "x")}), KindData, j(home, "x", "json2pptx")},
		{"linux relative xdg ignored", envOf("linux", home, map[string]string{"XDG_CACHE_HOME": "rel"}), KindCache, j(home, ".cache", "json2pptx")},
		{"darwin config", envOf("darwin", home, nil), KindConfig, j(home, "Library", "Application Support", "json2pptx")},
		{"darwin data", envOf("darwin", home, nil), KindData, j(home, "Library", "Application Support", "json2pptx")},
		{"darwin cache", envOf("darwin", home, nil), KindCache, j(home, "Library", "Caches", "json2pptx")},
		{"darwin state", envOf("darwin", home, nil), KindState, j(home, "Library", "Application Support", "json2pptx", "state")},
		{"windows config", envOf("windows", home, map[string]string{"APPDATA": j(home, "Roam")}), KindConfig, j(home, "Roam", "json2pptx")},
		{"windows data", envOf("windows", home, map[string]string{"LOCALAPPDATA": j(home, "Loc")}), KindData, j(home, "Loc", "json2pptx")},
		{"windows state", envOf("windows", home, map[string]string{"LOCALAPPDATA": j(home, "Loc")}), KindState, j(home, "Loc", "json2pptx", "state")},
		{"windows unset appdata", envOf("windows", home, nil), KindConfig, j(home, "AppData", "Roaming", "json2pptx")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.env.Dirs(tc.kind, "", "")
			if len(got) == 0 || got[0].Path != tc.wantFirst || got[0].Source != SourceOS {
				t.Fatalf("got %+v, want first os-default %q", got, tc.wantFirst)
			}
		})
	}
}

func TestResolutionOrder(t *testing.T) {
	j := filepath.Join
	home := j(string(filepath.Separator), "h")
	vars := map[string]string{
		"JSON2PPTX_ICONS":    "/a" + string(filepath.ListSeparator) + "/b",
		"JSON2PPTX_DATA_DIR": "/data",
		"JSON2PPTX_HOME":     "/root",
	}
	got := envOf("linux", home, vars).Dirs(KindData, "icons", "JSON2PPTX_ICONS")
	eq(t, paths(got), []string{
		"/a", "/b", j("/data", "icons"), j("/root", "data", "icons"),
		j(home, ".local", "share", "json2pptx", "icons"),
		j(home, ".json2pptx", "icons"), j(home, ".md2pptx", "icons"),
	})
	want := []string{SourceFeatureEnv, SourceFeatureEnv, SourceKindEnv, SourceHome, SourceOS, SourceLegacy, SourceLegacy}
	for i, c := range got {
		if c.Source != want[i] {
			t.Errorf("candidate %d source %q, want %q", i, c.Source, want[i])
		}
	}
}

func TestLegacyWinsOnlyWhenItExists(t *testing.T) {
	j := filepath.Join
	home := j(string(filepath.Separator), "h")
	legacy := j(home, ".json2pptx", "templates")
	osDir := j(home, ".local", "share", "json2pptx", "templates")

	got := envOf("linux", home, nil, legacy).Dirs(KindData, "templates", "")
	if got[0].Path != legacy || got[0].Source != SourceLegacy || !got[0].Exists {
		t.Fatalf("existing legacy dir must rank first: %+v", got)
	}
	if len(got) != 3 || got[1].Path != osDir {
		t.Fatalf("legacy listed once, os dir next: %+v", got)
	}
	if w, _ := WriteTarget(got); w.Path != osDir {
		t.Fatalf("installers write to the os dir, got %q", w.Path)
	}

	both := envOf("linux", home, nil, legacy, osDir).Dirs(KindData, "templates", "")
	if both[0].Path != osDir {
		t.Fatalf("an existing os dir beats legacy: %+v", both)
	}
	none := envOf("linux", home, nil).Dirs(KindData, "templates", "")
	if none[0].Path != osDir {
		t.Fatalf("absent legacy stays a trailing fallback: %+v", none)
	}
	if c, ok := First(both); !ok || c.Path != osDir {
		t.Fatalf("First = %+v, %v", c, ok)
	}
}

func TestNoHomeNoPanic(t *testing.T) {
	got := envOf("linux", "", map[string]string{"JSON2PPTX_DATA_DIR": "/d"}).Dirs(KindData, "assets", "")
	eq(t, paths(got), []string{filepath.Join("/d", "assets")})
	if got := envOf("linux", "", nil).Dirs(KindCache, "", ""); len(got) != 0 {
		t.Fatalf("no home and no env: want no candidates, got %+v", got)
	}
}

func TestFeaturesHaveUniqueNames(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range Features {
		if seen[f.Name] {
			t.Fatalf("duplicate feature %q", f.Name)
		}
		seen[f.Name] = true
		if g, ok := FeatureByName(f.Name); !ok || g != f {
			t.Fatalf("FeatureByName(%q) = %+v, %v", f.Name, g, ok)
		}
	}
}
