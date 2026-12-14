package layoutpreview

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func TestDefaultCacheDirPerOS(t *testing.T) {
	existing := map[string]bool{}
	mk := func(goos, home string, vars map[string]string) userdirs.Env {
		return userdirs.Env{GOOS: goos, Home: home, Getenv: func(k string) string { return vars[k] },
			Exists: func(p string) bool { return existing[p] }}
	}
	cases := []struct {
		name string
		env  userdirs.Env
		want string
	}{
		{"macOS", mk("darwin", "/Users/u", nil), "/Users/u/Library/Caches/json2pptx/layout-previews"},
		{"linux xdg", mk("linux", "/h", map[string]string{"XDG_CACHE_HOME": "/xc"}), "/xc/json2pptx/layout-previews"},
		{"linux default", mk("linux", "/h", nil), "/h/.cache/json2pptx/layout-previews"},
		{"windows", mk("windows", "/u", map[string]string{"LOCALAPPDATA": "/L"}), "/L/json2pptx/layout-previews"},
		{"cache dir env", mk("linux", "/h", map[string]string{"JSON2PPTX_CACHE_DIR": "/cc"}), "/cc/layout-previews"},
	}
	for _, c := range cases {
		if got := defaultCacheDirIn(c.env); strings.ReplaceAll(got, `\`, "/") != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	// An old ~/.cache/json2pptx/layout-previews is kept while the new
	// per-OS directory (macOS here) is not there yet.
	existing["/Users/u/.cache/json2pptx/layout-previews"] = true
	if got := defaultCacheDirIn(mk("darwin", "/Users/u", nil)); strings.ReplaceAll(got, `\`, "/") != "/Users/u/.cache/json2pptx/layout-previews" {
		t.Errorf("legacy fallback: got %q", got)
	}
	existing["/Users/u/Library/Caches/json2pptx/layout-previews"] = true
	if got := defaultCacheDirIn(mk("darwin", "/Users/u", nil)); strings.ReplaceAll(got, `\`, "/") != "/Users/u/Library/Caches/json2pptx/layout-previews" {
		t.Errorf("new dir must win once it exists: got %q", got)
	}
}
