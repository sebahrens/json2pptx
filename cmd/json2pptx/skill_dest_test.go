package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

// A skill installed with --dest is checked by `skill status --dest`, and the
// install result and get-started's warning say which directory the default
// lookup checks (go-slide-creator-nizna).
func TestSkillInstallDestIsNamedAndCheckable(t *testing.T) {
	bin := sharedTestBinary(t)
	run := func(env []string, args ...string) string {
		cmd := exec.Command(bin, args...) //nolint:gosec // the test binary with fixed arguments
		cmd.Env = append(cmd.Environ(), env...)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, errOut.String())
		}
		return out.String()
	}
	global := staleSkillDir(t, "schema_version: 1.2.3\n")
	custom := t.TempDir()
	env := []string{skillDirEnv + "=" + global, skillCheckEnv + "=off"}

	installed := run(env, "skill", "install", "--dest", custom)
	for _, want := range []string{`"status_command"`, "skill status --dest " + custom, `"note"`, global} {
		if !strings.Contains(installed, want) {
			t.Errorf("install output lacks %q:\n%s", want, installed)
		}
	}
	if status := run(env, "skill", "status", "--dest", custom); !strings.Contains(status, `"current":true`) {
		t.Errorf("status --dest does not see the copy install --dest wrote:\n%s", status)
	}
	started := run(env, "get-started")
	for _, want := range []string{"checked " + global, "skill status --dest DIR", skillDirEnv} {
		if !strings.Contains(started, want) {
			t.Errorf("get-started skill_warning lacks %q", want)
		}
	}
}
