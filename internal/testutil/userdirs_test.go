package testutil

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsolateUserDirsRedirectsEveryResolver(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/real/cache")
	t.Setenv("JSON2PPTX_HOME", "/real/home")
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", "/real/templates")
	d := IsolateUserDirs(t)

	if home, err := os.UserHomeDir(); err != nil || home != d.Home {
		t.Errorf("os.UserHomeDir = %q, %v; want %q", home, err, d.Home)
	}
	if cache, err := os.UserCacheDir(); err != nil || !strings.HasPrefix(cache, d.Home) {
		t.Errorf("os.UserCacheDir = %q, %v; want it under %q", cache, err, d.Home)
	}
	if cfg, err := os.UserConfigDir(); err != nil || !strings.HasPrefix(cfg, d.Home) {
		t.Errorf("os.UserConfigDir = %q, %v; want it under %q", cfg, err, d.Home)
	}
	for _, k := range []string{"JSON2PPTX_HOME", "JSON2PPTX_TEMPLATES_DIR"} {
		if v, ok := os.LookupEnv(k); ok {
			t.Errorf("%s must be unset inside the isolated test, got %q", k, v)
		}
	}
	for _, k := range []string{"USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
		if v := os.Getenv(k); !strings.HasPrefix(v, d.Home) {
			t.Errorf("%s = %q, want it under %q", k, v, d.Home)
		}
	}
}

func TestIsolateUserDirsRestoresTheEnvironment(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/before")
	t.Run("inner", func(t *testing.T) { IsolateUserDirs(t) })
	if got := os.Getenv("XDG_CACHE_HOME"); got != "/before" {
		t.Fatalf("XDG_CACHE_HOME not restored: %q", got)
	}
}

// TestNoTestIsolatesOnlyHOME fails on a test that points HOME alone at a fake
// directory: os.UserHomeDir ignores HOME on Windows, and os.UserCacheDir
// ignores it when XDG_CACHE_HOME is set. Use IsolateUserDirs.
func TestNoTestIsolatesOnlyHOME(t *testing.T) {
	root := findModuleRoot(t)
	needle := "t.Setenv(" + `"HOME"`
	var offenders []string
	for _, rel := range trackedTestFiles(t, root) {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			continue // listed by git but deleted in the working tree
		}
		if strings.Contains(string(b), needle) {
			offenders = append(offenders, rel)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("bare %s...) in %v: call testutil.IsolateUserDirs(t) instead", needle, offenders)
	}
}

// trackedTestFiles lists the module's _test.go files relative to root: the
// tracked ones when git is available, so a gitignored local tree (output/,
// worktrees) never counts, else a walk that skips those directories.
func trackedTestFiles(t *testing.T, root string) []string {
	t.Helper()
	cmd := exec.Command("git", "ls-files", "-z", "*_test.go")
	cmd.Dir = root
	if out, err := cmd.Output(); err == nil {
		var files []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, filepath.FromSlash(f))
			}
		}
		return files
	}
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", "node_modules", "worktrees", "output", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, "_test.go") {
			rel, _ := filepath.Rel(root, p)
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func findModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}
