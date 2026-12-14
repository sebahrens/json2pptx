package icons

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`

// InstallTestSet writes <root>/<set>/<name>.svg files and points the lazy
// loader at root. It is exported through the test helper below for sibling
// packages' tests via their own copy; here it is used directly.
func installSet(t *testing.T, set string, names ...string) string {
	t.Helper()
	ResetSets()
	t.Cleanup(ResetSets)
	root := t.TempDir()
	dir := filepath.Join(root, set)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n+".svg"), []byte(testSVG), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(IconsEnv, root)
	return root
}

func TestExtraSetResolvesLookupExistsListSuggest(t *testing.T) {
	installSet(t, "acme", "logo", "ai_agent")
	if !Exists("acme:logo") {
		t.Fatal("acme:logo should exist")
	}
	if data, err := Lookup("acme:ai_agent"); err != nil || !strings.Contains(string(data), "<svg") {
		t.Fatalf("Lookup: %v", err)
	}
	if Exists("acme:missing") || Exists("logo") {
		t.Error("missing icon or bare name must not resolve into an extra set")
	}
	names, err := List("acme")
	if err != nil || len(names) != 2 {
		t.Fatalf("List = %v, %v", names, err)
	}
	if got := Suggest("acme:logoo", 3); len(got) == 0 || got[0] != "acme:logo" {
		t.Errorf("Suggest = %v", got)
	}
	if got := Sets(); len(got) != 3 || got[2] != "acme" {
		t.Errorf("Sets = %v", got)
	}
}

// A bare name that exists only in an installed set is suggested qualified, and
// InstalledSets reports the set with its count and directory.
func TestInstalledSetsAndBareNameSuggestion(t *testing.T) {
	installSet(t, "acme", "zzlogo", "zzmark")
	got := InstalledSets()
	if len(got) != 1 || got[0].Name != "acme" || got[0].Count != 2 || !strings.HasSuffix(got[0].Root, string(filepath.Separator)+"acme") {
		t.Fatalf("InstalledSets = %+v", got)
	}
	sug := Suggest("zzlogo", 3)
	if len(sug) == 0 || sug[0] != "acme:zzlogo" {
		t.Errorf("Suggest(bare name of an installed icon) = %v, want acme:zzlogo first", sug)
	}
	if s := Sets(); s[0] != "outline" || s[1] != "filled" || s[2] != "acme" {
		t.Errorf("Sets = %v, want outline, filled, then installed", s)
	}
}

func TestExtraSetHardening(t *testing.T) {
	root := installSet(t, "acme", "logo")
	// symlink leaving the set directory
	outside := filepath.Join(t.TempDir(), "secret.svg")
	if err := os.WriteFile(outside, []byte(testSVG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "acme", "escape.svg")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if Exists("acme:escape") {
		t.Error("symlink leaving the set must not resolve")
	}
	for _, bad := range []string{"acme:../logo", "acme:a/b", "acme:"} {
		if Exists(bad) {
			t.Errorf("%q must not resolve", bad)
		}
	}
	big := make([]byte, MaxIconBytes+10)
	copy(big, testSVG)
	if err := os.WriteFile(filepath.Join(root, "acme", "big.svg"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if Exists("acme:big") {
		t.Error("oversized icon must not resolve")
	}
}

func TestRegisterSetRejectsReservedNames(t *testing.T) {
	ResetSets()
	t.Cleanup(ResetSets)
	for _, n := range []string{"outline", "filled", "c", "Acme", "https", "a:b", "x/y", ""} {
		if err := RegisterSet(n, os.DirFS(t.TempDir())); err == nil {
			t.Errorf("RegisterSet(%q) should fail", n)
		}
	}
	if err := RegisterSet("good-set_1", os.DirFS(t.TempDir())); err != nil {
		t.Errorf("valid name rejected: %v", err)
	}
}

func TestBundledSetsWinOverDirectories(t *testing.T) {
	installSet(t, "outline", "zzz-only")
	if Exists("outline:zzz-only") {
		t.Error("a directory named outline must not shadow the bundled set")
	}
	if !Exists("chart-pie") {
		t.Error("bundled lookup broke")
	}
}
