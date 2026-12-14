package testutil

import (
	"os/exec"
	"testing"
)

// RequireTool skips the test when none of the named executables is on PATH
// (go-slide-creator-v0k47). A test that runs a shell script, make or an
// archiver names it first, so a Windows runner without bash skips the test
// where it would otherwise fail with "executable file not found". It returns
// the path of the first one found.
func RequireTool(t testing.TB, names ...string) string {
	t.Helper()
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skipf("none of %v is installed", names)
	return ""
}
