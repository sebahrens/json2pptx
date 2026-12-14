package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func TestHoistConfigFlag(t *testing.T) {
	cases := []struct {
		sub      string
		in, want []string
		env      string
	}{
		{"templates", []string{"--config", "c.yaml", "--json"}, []string{"--json"}, "c.yaml"},
		{"semantic", []string{"render", "d.yaml", "-config=x.yaml", "--out", "o"}, []string{"render", "d.yaml", "--out", "o"}, "x.yaml"},
		{"list-assets", []string{"--", "--config", "z"}, []string{"--", "--config", "z"}, ""},
		{"generate", []string{"--config", "g.yaml"}, []string{"--config", "g.yaml"}, ""},
		{"skill-info", []string{"--configure"}, []string{"--configure"}, ""},
	}
	for _, c := range cases {
		testutil.IsolateUserDirs(t)
		got := hoistConfigFlag(c.sub, c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %v: args = %v, want %v", c.sub, c.in, got, c.want)
		}
		if env := os.Getenv(config.EnvConfig); env != c.env {
			t.Errorf("%s %v: %s = %q, want %q", c.sub, c.in, config.EnvConfig, env, c.env)
		}
		os.Unsetenv(config.EnvConfig)
	}
}

// The reproduction of J2P-003: semantic render read config.Load("") and so never
// saw a file; now a config in the user config directory is the effective one.
func TestSemanticConfigLoadSeesUserConfig(t *testing.T) {
	restoreDeploymentState(t)
	testutil.IsolateUserDirs(t)
	w, _ := userdirs.WriteTarget(userdirs.Config(""))
	dir := w.Path
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("templates:\n  dir: /corp/td\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadRunConfig("", "", "", false)
	if err != nil || cfg.Templates.Dir != "/corp/td" {
		t.Fatalf("loadRunConfig = %q, %v", cfg.Templates.Dir, err)
	}
}
