package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// go-slide-creator-x5oj9: the config file's font_map reaches the measurer's
// alias table when the file is loaded, JSON2PPTX_FONT_MAP replaces it, and a
// config without one clears the layer.
func TestLoadInstallsFontMap(t *testing.T) {
	t.Setenv(EnvFontMap, "")
	defer func() { fontcache.SetConfigAliases(nil); fontcache.Reset() }()

	path := filepath.Join(t.TempDir(), "config.yaml")
	yml := "font_map:\n  Corp Serif:\n    family: Liberation Sans\n    exact: true\n    margin_pct: 15\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.FontMap["Corp Serif"]; got.Family != "Liberation Sans" || !got.Exact || got.MarginPct != 15 {
		t.Fatalf("font_map entry = %+v", got)
	}
	if !fontcache.Exact("corp serif") {
		t.Error("the configured exact alias is not in effect for the measurer")
	}

	t.Setenv(EnvFontMap, `{"Corp Serif":{"family":"Liberation Sans"}}`)
	if _, err = Load(path); err != nil {
		t.Fatal(err)
	}
	if fontcache.Exact("Corp Serif") {
		t.Error("JSON2PPTX_FONT_MAP must replace the file's map (a near match is not exact)")
	}

	t.Setenv(EnvFontMap, "")
	if err = os.WriteFile(path, []byte("server:\n  port: 8081\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := fontcache.LookupAlias("Corp Serif"); ok {
		t.Error("a config without font_map must clear the alias layer")
	}
}
