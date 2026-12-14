package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func pathsTestEnv(goos, home string, vars map[string]string, existing ...string) userdirs.Env {
	have := map[string]bool{}
	for _, p := range existing {
		have[p] = true
	}
	return userdirs.Env{
		GOOS:   goos,
		Home:   home,
		Getenv: func(k string) string { return vars[k] },
		Exists: func(p string) bool { return have[p] },
	}
}

func TestPathsReportNamesWinnerAndWriteTarget(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "h")
	legacy := filepath.Join(home, ".json2pptx", "templates")
	env := pathsTestEnv("linux", home, map[string]string{"JSON2PPTX_ICONS": "/mine"}, legacy)

	rep, err := buildPathsReport(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Features) != len(userdirs.Features) {
		t.Fatalf("want %d features, got %d", len(userdirs.Features), len(rep.Features))
	}
	byName := map[string]pathsFeature{}
	for _, f := range rep.Features {
		byName[f.Name] = f
	}
	tpl := byName["templates"]
	if tpl.Winner != legacy {
		t.Errorf("templates winner = %q, want the existing legacy dir %q", tpl.Winner, legacy)
	}
	if want := filepath.Join(home, ".local", "share", "json2pptx", "templates"); tpl.WriteTarget != want {
		t.Errorf("templates write target = %q, want %q", tpl.WriteTarget, want)
	}
	if ic := byName["icons"]; ic.Candidates[0].Path != "/mine" || ic.Candidates[0].Source != userdirs.SourceFeatureEnv {
		t.Errorf("icons must lead with the env override: %+v", ic.Candidates)
	}
	if byName["cache"].Winner != "" {
		t.Errorf("nothing exists for cache, winner must be empty: %+v", byName["cache"])
	}

	var buf bytes.Buffer
	if err := writePathsText(&buf, rep); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"os: linux", "templates (data)", "$JSON2PPTX_TEMPLATES_DIR", "* " + legacy, "none exists yet"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
}

func TestPathsReportKindFilterAndJSONSlashes(t *testing.T) {
	env := pathsTestEnv("windows", `C:\Users\x`, map[string]string{"LOCALAPPDATA": `C:\Users\x\AppData\Local`})
	rep, err := buildPathsReport(env, "assets")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Features) != 1 || rep.Features[0].Name != "assets" {
		t.Fatalf("--kind assets must return one feature: %+v", rep.Features)
	}
	if _, err := buildPathsReport(env, "nope"); err == nil {
		t.Fatal("an unknown --kind must be an error")
	}
	// filepath.ToSlash is a no-op on a Linux host, so assert on the shape only.
	for _, c := range pathsReportSlashed(rep).Features[0].Candidates {
		if strings.Contains(c.Path, "\\") && filepath.Separator == '\\' {
			t.Errorf("JSON path keeps a backslash: %q", c.Path)
		}
	}
}
