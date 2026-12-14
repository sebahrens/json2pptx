package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func hostEnvFor(home string, env map[string]string, existing ...string) skillHostEnv {
	have := map[string]bool{}
	for _, p := range existing {
		have[p] = true
	}
	return skillHostEnv{
		home:   home,
		getenv: func(k string) string { return env[k] },
		exists: func(p string) bool { return have[p] },
	}
}

func runSkillCLI(t *testing.T, bin string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(bin, args...) //nolint:gosec // the test binary with fixed arguments
	cmd.Env = append(cmd.Environ(), env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, errOut.String())
	}
	return out.String()
}

// The installers ask the binary where templates go, so they agree with
// `json2pptx paths` (go-slide-creator-dc36z).
func TestPathsInstallDirPrintsOnlyTheDirectory(t *testing.T) {
	bin := sharedTestBinary(t)
	home := t.TempDir()
	// A real ~/.json2pptx on the machine running the test must not matter.
	env := []string{"HOME=" + t.TempDir(), "USERPROFILE=" + t.TempDir(), "JSON2PPTX_HOME=" + home, "JSON2PPTX_TEMPLATES_DIR=", "JSON2PPTX_DATA_DIR="}
	got := strings.TrimSpace(runSkillCLI(t, bin, env, "paths", "--kind", "templates", "--install-dir"))
	if want := filepath.Join(home, "data", "templates"); got != want {
		t.Errorf("install dir %q, want %q", got, want)
	}
}

// An install made before the resolver existed keeps its templates: the
// installer writes where they already are, not into a new per-OS directory
// that would shadow them.
func TestPathsInstallDirKeepsAnExistingLegacyDirectory(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "h")
	legacy := filepath.Join(home, ".json2pptx", "templates")
	for _, tc := range []struct {
		name     string
		existing []string
		want     string
	}{
		{"nothing yet: the per-OS write target", nil, filepath.Join(home, ".local", "share", "json2pptx", "templates")},
		{"legacy only: stay there", []string{legacy}, legacy},
		{"per-OS exists: use it", []string{filepath.Join(home, ".local", "share", "json2pptx", "templates"), legacy}, filepath.Join(home, ".local", "share", "json2pptx", "templates")},
	} {
		env := userdirs.Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }, Exists: func(p string) bool {
			for _, e := range tc.existing {
				if e == p {
					return true
				}
			}
			return false
		}}
		rep, err := buildPathsReport(env, "templates")
		if err != nil {
			t.Fatal(err)
		}
		if got := pathsInstallDir(rep); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Each host resolves to its own skills directory, moved by its env var
// (go-slide-creator-x0aox).
func TestSkillHostDirsFollowEnv(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "h")
	e := hostEnvFor(home, nil)
	for host, want := range map[string]string{
		"claude": filepath.Join(home, ".claude", "skills"),
		"codex":  filepath.Join(home, ".codex", "skills"),
		"agents": filepath.Join(home, ".agents", "skills"),
	} {
		if got := e.skillsDir(host); got != want {
			t.Errorf("%s: got %s want %s", host, got, want)
		}
	}
	cc, ch := filepath.Join(string(filepath.Separator), "cc"), filepath.Join(string(filepath.Separator), "cx")
	e = hostEnvFor(home, map[string]string{"CLAUDE_CONFIG_DIR": cc, "CODEX_HOME": ch})
	if got := e.skillsDir("claude"); got != filepath.Join(cc, "skills") {
		t.Errorf("CLAUDE_CONFIG_DIR ignored: %s", got)
	}
	if got := e.skillsDir("codex"); got != filepath.Join(ch, "skills") {
		t.Errorf("CODEX_HOME ignored: %s", got)
	}
}

// "all" installs into every host whose config directory exists, falls back to
// claude when none does, and rejects an unknown host.
func TestSkillHostAllMeansExistingHosts(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "h")
	e := hostEnvFor(home, nil, filepath.Join(home, ".codex"), filepath.Join(home, ".agents"))
	got, err := e.resolveHosts([]string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(home, ".codex", "skills"), filepath.Join(home, ".agents", "skills")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("all with codex+agents present: %v want %v", got, want)
	}
	got, _ = hostEnvFor(home, nil).resolveHosts([]string{"all"})
	if !reflect.DeepEqual(got, []string{filepath.Join(home, ".claude", "skills")}) {
		t.Errorf("all with nothing present: %v", got)
	}
	if _, err := e.resolveHosts([]string{"emacs"}); err == nil {
		t.Error("unknown host accepted")
	}
	if _, err := hostEnvFor("", nil).resolveHosts([]string{"claude"}); err == nil {
		t.Error("no home directory must be an error, not a relative path")
	}
}

// JSON2PPTX_SKILL_DIR is a path list; the default check covers every host.
func TestSkillDirEnvIsPathList(t *testing.T) {
	a, b := filepath.Join(string(filepath.Separator), "a"), filepath.Join(string(filepath.Separator), "b")
	e := hostEnvFor("/h", map[string]string{skillDirEnv: a + string(os.PathListSeparator) + b})
	if got := e.installDirs(); !reflect.DeepEqual(got, []string{a, b}) {
		t.Errorf("install dirs %v", got)
	}
	if got := hostEnvFor("/h", nil).checkDirs(); len(got) != 3 {
		t.Errorf("default check dirs must cover all three hosts: %v", got)
	}
}

// `skill install --host` writes each host's directory and `skill status`
// sees both copies, with no --dest.
func TestSkillInstallHostsEndToEnd(t *testing.T) {
	bin := sharedTestBinary(t)
	home := t.TempDir()
	claude := filepath.Join(t.TempDir(), "cc")
	codex := filepath.Join(t.TempDir(), "cx")
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "CLAUDE_CONFIG_DIR=" + claude, "CODEX_HOME=" + codex, skillDirEnv + "=", skillCheckEnv + "=off"}
	run := func(args ...string) string {
		t.Helper()
		return runSkillCLI(t, bin, env, args...)
	}
	out := run("skill", "install", "--host", "claude", "--host", "codex")
	for _, d := range []string{claude, codex} {
		if _, err := os.Stat(filepath.Join(d, "skills", "generate-deck", "SKILL.md")); err != nil {
			t.Errorf("not installed under %s: %v", d, err)
		}
	}
	if !strings.Contains(out, `"dirs"`) {
		t.Errorf("two hosts must report dirs:\n%s", out)
	}
	status := run("skill", "status")
	for _, d := range []string{claude, codex} {
		if !strings.Contains(status, filepath.ToSlash(d)) && !strings.Contains(status, d) {
			t.Errorf("status does not look at %s:\n%s", d, status)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".agents")); err == nil {
		t.Error("agents directory was created without being asked")
	}
}
