package imagepack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePack(t *testing.T, root, pack, manifest string, files ...string) {
	t.Helper()
	dir := filepath.Join(root, pack)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const demoManifest = `{"images":[
 {"name":"office-meeting","file":"photos/meeting.jpg","tags":["office","people"],"focal_point":{"x":0.3,"y":0.4}},
 {"name":"harbour","file":"harbour.png","tags":["city"]}]}`

func TestIsRef(t *testing.T) {
	yes := []string{"demo:office-meeting", "my_pack:a.b"}
	no := []string{`C:\img\a.png`, "C:/img/a.png", "c:a.png", "https://x.test/a.png", "http:x", "data:image/png;base64,AA",
		"file:///tmp/a.png", "plain.png", "dir/a:b.png", "demo:", "./demo:x", "demo://x", "~/a.png"}
	for _, s := range yes {
		if !IsRef(s) {
			t.Errorf("IsRef(%q) = false", s)
		}
	}
	for _, s := range no {
		if IsRef(s) {
			t.Errorf("IsRef(%q) = true", s)
		}
	}
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "demo", demoManifest, "photos/meeting.jpg", "harbour.png")
	roots := []string{root}

	r, err := Resolve("demo:office-meeting", roots)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(r.Path, filepath.Join("photos", "meeting.jpg")) {
		t.Errorf("path = %s", r.Path)
	}
	if r.FocalPoint == nil || r.FocalPoint.X != 0.3 || r.FocalPoint.Y != 0.4 {
		t.Errorf("focal = %+v", r.FocalPoint)
	}
}

func TestResolveDidYouMean(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "demo", demoManifest, "photos/meeting.jpg", "harbour.png")
	roots := []string{root}

	_, err := Resolve("demo:office-meting", roots)
	if err == nil || !strings.Contains(err.Error(), "demo:office-meeting") {
		t.Errorf("unknown name error = %v", err)
	}
	_, err = Resolve("dmo:harbour", roots)
	if err == nil || !strings.Contains(err.Error(), "demo:harbour") || !strings.Contains(err.Error(), "installed: demo") {
		t.Errorf("unknown pack error = %v", err)
	}
}

func TestResolveTraversal(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "secret.png")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	packs := filepath.Join(root, "packs")
	manifest := `{"images":[
 {"name":"up","file":"../secret.png"},
 {"name":"abs","file":"` + filepath.ToSlash(outside) + `"},
 {"name":"link","file":"link.png"}]}`
	writePack(t, packs, "demo", manifest)
	if err := os.Symlink(outside, filepath.Join(packs, "demo", "link.png")); err != nil {
		t.Skip("symlinks unavailable")
	}
	roots := []string{packs}
	for _, ref := range []string{"demo:up", "demo:abs", "demo:link"} {
		if r, err := Resolve(ref, roots); err == nil {
			t.Errorf("%s resolved to %s", ref, r.Path)
		}
	}
	for _, ref := range []string{"demo:../secret", "demo:a/b", `demo:a\b`, "../x:y", "demo:..", "x/y:z"} {
		if _, err := Resolve(ref, roots); err == nil {
			t.Errorf("%s resolved", ref)
		}
	}
}

func TestListByTag(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "demo", demoManifest)
	got, err := List("demo", []string{"OFFICE"}, []string{root})
	if err != nil || len(got) != 1 || got[0].Name != "office-meeting" {
		t.Fatalf("List = %v, %v", got, err)
	}
	all, _ := List("demo", nil, []string{root})
	if len(all) != 2 || all[0].Name != "harbour" {
		t.Errorf("all = %v", all)
	}
}

func TestRootsEnv(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	t.Setenv(EnvAssets, a+string(os.PathListSeparator)+b)
	if got := Roots(); len(got) != 2 || got[0] != a {
		t.Errorf("Roots = %v", got)
	}
}
