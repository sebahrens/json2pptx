package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// clearTemplateEnv removes every variable that feeds templates.* so a test sees
// only what it sets.
func clearTemplateEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{EnvTemplatesDir, "TEMPLATES_DIR", EnvDefaultTemplate, EnvBundledTemplates, EnvConfig, "JSON2PPTX_OUTPUT_DIR", "OUTPUT_DIR"} {
		t.Setenv(k, "")
	}
	testutil.IsolateUserDirs(t)
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// J2P-055: the prefixed name outranks the unprefixed one, which stays an alias.
func TestTemplatesDirPrefixedEnvOutranksBareAlias(t *testing.T) {
	clearTemplateEnv(t)
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", "/corp/td")
	t.Setenv("TEMPLATES_DIR", "/ci/empty")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Templates.Dir != "/corp/td" {
		t.Errorf("Templates.Dir = %q, want /corp/td (JSON2PPTX_ wins)", cfg.Templates.Dir)
	}
	if got := cfg.Sources[SourceKeyTemplateDirs]; got != "env:JSON2PPTX_TEMPLATES_DIR" {
		t.Errorf("source = %q", got)
	}
}

func TestTemplatesDirBareAliasStillWorks(t *testing.T) {
	clearTemplateEnv(t)
	t.Setenv("TEMPLATES_DIR", "/legacy/td")
	cfg, _ := Load("")
	if cfg.Templates.Dir != "/legacy/td" {
		t.Errorf("Templates.Dir = %q, want the deprecated alias honoured", cfg.Templates.Dir)
	}
	if got := cfg.Sources[SourceKeyTemplateDirs]; got != "env:TEMPLATES_DIR" {
		t.Errorf("source = %q", got)
	}
}

func TestOtherUnprefixedNamesAreAliases(t *testing.T) {
	clearTemplateEnv(t)
	t.Setenv("OUTPUT_DIR", "/bare/out")
	cfg, _ := Load("")
	if cfg.Storage.OutputDir != "/bare/out" {
		t.Errorf("OutputDir = %q, want the bare alias", cfg.Storage.OutputDir)
	}
	t.Setenv("JSON2PPTX_OUTPUT_DIR", "/prefixed/out")
	cfg, _ = Load("")
	if cfg.Storage.OutputDir != "/prefixed/out" {
		t.Errorf("OutputDir = %q, want JSON2PPTX_OUTPUT_DIR to win", cfg.Storage.OutputDir)
	}
}

// J2P-017: dirs expand like assets.roots and keep their order; env replaces them.
func TestTemplatesDirsFileEnvAndSources(t *testing.T) {
	clearTemplateEnv(t)
	share := t.TempDir()
	p := writeConfig(t, "templates:\n  dirs:\n    - '"+share+"'\n    - rel/personal\n  default: corp\n  include_bundled: false\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{share, filepath.Join(filepath.Dir(p), "rel", "personal")}
	if !reflect.DeepEqual(cfg.Templates.Dirs, want) {
		t.Errorf("Dirs = %v, want %v", cfg.Templates.Dirs, want)
	}
	if cfg.Templates.Dir != JoinDirList(want) {
		t.Errorf("Dir = %q, want the folded path list %q", cfg.Templates.Dir, JoinDirList(want))
	}
	if cfg.Templates.Default != "corp" || cfg.Templates.BundledIncluded() {
		t.Errorf("default = %q, bundled = %v", cfg.Templates.Default, cfg.Templates.BundledIncluded())
	}
	for _, k := range []string{SourceKeyTemplateDirs, SourceKeyTemplateDefault, SourceKeyTemplateBundled} {
		if cfg.Sources[k] != "file:"+p {
			t.Errorf("source[%s] = %q, want file:%s", k, cfg.Sources[k], p)
		}
	}

	t.Setenv(EnvTemplatesDir, JoinDirList([]string{"/env/a", "/env/b"}))
	t.Setenv(EnvDefaultTemplate, "other")
	t.Setenv(EnvBundledTemplates, "1")
	cfg, _ = Load(p)
	if cfg.Templates.Dir != JoinDirList([]string{"/env/a", "/env/b"}) || !reflect.DeepEqual(cfg.Templates.Dirs, []string{"/env/a", "/env/b"}) {
		t.Errorf("env did not replace the file's directories: Dir=%q Dirs=%v", cfg.Templates.Dir, cfg.Templates.Dirs)
	}
	if cfg.Templates.Default != "other" || !cfg.Templates.BundledIncluded() {
		t.Errorf("env did not override default/bundled: %q %v", cfg.Templates.Default, cfg.Templates.BundledIncluded())
	}
	if cfg.Sources[SourceKeyTemplateDefault] != "env:"+EnvDefaultTemplate {
		t.Errorf("default source = %q", cfg.Sources[SourceKeyTemplateDefault])
	}
}

func TestTemplatesDefaultsAreUnchanged(t *testing.T) {
	clearTemplateEnv(t)
	cfg, _ := Load("")
	if cfg.Templates.Dir != DefaultTemplatesDir || cfg.Templates.Default != "" || !cfg.Templates.BundledIncluded() {
		t.Errorf("an unconfigured install changed: %+v", cfg.Templates)
	}
}

func TestInvalidBundledEnvIsIgnored(t *testing.T) {
	clearTemplateEnv(t)
	t.Setenv(EnvBundledTemplates, "maybe")
	cfg, _ := Load("")
	if !cfg.Templates.BundledIncluded() {
		t.Error("an unparseable JSON2PPTX_BUNDLED_TEMPLATES must leave the bundled set offered")
	}
}
