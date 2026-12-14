package imagepack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeNamedPack(t *testing.T, root, dirName, manifest string, files ...string) {
	t.Helper()
	dir := filepath.Join(root, dirName)
	for _, f := range append([]string{ManifestName}, files...) {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "x"
		if f == ManifestName {
			body = manifest
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A UTF-8 BOM (Notepad, PowerShell Out-File) does not make the manifest invalid.
func TestLoadStripsBOM(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "bom", "\xef\xbb\xbf"+`{"images":[{"name":"a","file":"a.png"}]}`, "a.png")
	if _, err := Resolve("bom:a", []string{root}); err != nil {
		t.Fatalf("BOM manifest: %v", err)
	}
}

// A manifest written on Windows separates paths with backslashes.
func TestConfineAcceptsBackslashes(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "demo", `{"images":[{"name":"a","file":"photos\\a.png"},{"name":"up","file":"..\\x.png"},{"name":"drv","file":"C:\\x.png"}]}`, "photos/a.png")
	roots := []string{root}
	if _, err := Resolve("demo:a", roots); err != nil {
		t.Fatalf("backslash path: %v", err)
	}
	for _, ref := range []string{"demo:up", "demo:drv"} {
		if _, err := Resolve(ref, roots); err == nil {
			t.Errorf("%s resolved", ref)
		}
	}
}

// An uppercase pack directory is listed and resolves by any spelling.
func TestPackDirectoriesAreCaseInsensitive(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "Brand-Pack", `{"images":[{"name":"a","file":"a.png"}]}`, "a.png")
	roots := []string{root}
	if got := Packs(roots); len(got) != 1 || got[0] != "brand-pack" {
		t.Fatalf("Packs = %v", got)
	}
	for _, ref := range []string{"brand-pack:a", "Brand-Pack:a"} {
		if _, err := Resolve(ref, roots); err != nil {
			t.Errorf("%s: %v", ref, err)
		}
	}
}

// A manifest with the wrong shape explains itself instead of listing nothing.
func TestWrongShapeManifestSaysWhatIsExpected(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "covers", `{"version":1,"count":1,"covers":[{"name":"a","file":"a.jpg"}]}`, "a.jpg")
	roots := []string{root}
	got, issues, err := ListWithIssues("covers", nil, roots)
	if err != nil || len(got) != 0 || len(issues) != 1 || !strings.Contains(issues[0], `no "images" array`) || !strings.Contains(issues[0], "covers") {
		t.Fatalf("got %v, issues %v, err %v", got, issues, err)
	}
	_, err = Resolve("covers:a", roots)
	if err == nil || !strings.Contains(err.Error(), `no "images" array`) {
		t.Errorf("Resolve error lacks the shape hint: %v", err)
	}
}

func TestNumericAspectNamesTheField(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "demo", `{"images":[{"name":"a","file":"a.png","aspect":1.3333}]}`, "a.png")
	_, _, err := Load("demo", []string{root})
	if err == nil || !strings.Contains(err.Error(), "aspect") || !strings.Contains(err.Error(), "W:H") {
		t.Fatalf("aspect error = %v", err)
	}
}

// Names Resolve rejects and duplicates are not listed; the first duplicate wins.
func TestListDropsUnresolvableAndDuplicateNames(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "demo", `{"images":[
 {"name":"my photo","file":"a.png"},
 {"name":"ok","file":"a.png"},
 {"name":"ok","file":"b.png"},
 {"name":"gone","file":"missing.png"}]}`, "a.png", "b.png")
	roots := []string{root}
	got, issues, err := ListWithIssues("demo", nil, roots)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range got {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "gone,ok" {
		t.Errorf("names = %v", names)
	}
	joined := strings.Join(issues, "|")
	for _, want := range []string{`"my photo" skipped`, `"ok" skipped: duplicate`, `"gone" is listed but cannot be used`} {
		if !strings.Contains(joined, want) {
			t.Errorf("issues lack %q: %v", want, issues)
		}
	}
	r, err := Resolve("demo:ok", roots)
	if err != nil || !strings.HasSuffix(r.Path, "a.png") {
		t.Errorf("duplicate resolved to %v, %v; want the first entry", r, err)
	}
}

func TestSkippedReportsInvalidPackDirectories(t *testing.T) {
	root := t.TempDir()
	writeNamedPack(t, root, "my pack", `{"images":[]}`)
	got := Skipped([]string{root})
	if len(got) != 1 || got[0].Dir != "my pack" {
		t.Fatalf("Skipped = %v", got)
	}
}
