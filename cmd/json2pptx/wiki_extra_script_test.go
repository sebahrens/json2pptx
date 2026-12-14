package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// wikiScriptFixture is a throwaway bundle (wiki.toml, schemas, one page) plus a
// fake engine that accepts every call, so scripts/wiki.sh runs without a real
// llm-wiki engine.
type wikiScriptFixture struct {
	t      *testing.T
	script string
	repo   string
	state  string
	engine string
}

func newWikiScriptFixture(t *testing.T) *wikiScriptFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("wiki.sh is a POSIX launcher; wiki.ps1 serves Windows")
	}
	for _, tool := range []string{"sh", "git", "cksum", "awk"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "wiki.sh"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f := &wikiScriptFixture{t: t, script: script, repo: filepath.Join(dir, "repo"), state: filepath.Join(dir, "state"), engine: filepath.Join(dir, "engine")}
	f.write(filepath.Join(f.repo, "wiki.toml"), "name = \"x\"\nwiki_root = \"docs/wiki\"\n")
	f.write(filepath.Join(f.repo, "schemas", "base.json"), "{}\n")
	f.write(filepath.Join(f.repo, "docs", "wiki", "bundled.md"), "---\ntitle: Bundled\n---\nbundled\n")
	f.write(f.engine, "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'fake-engine 1.0.0'; fi\nexit 0\n")
	if err := os.Chmod(f.engine, 0o755); err != nil { //nolint:gosec // test fixture: the fake engine must be executable
		t.Fatal(err)
	}
	return f
}

func (f *wikiScriptFixture) write(path, body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// runInit runs `wiki.sh init` with extra environment and returns its output.
func (f *wikiScriptFixture) runInit(env ...string) (string, error) {
	cmd := exec.Command("sh", f.script, "init") //nolint:gosec // runs the repo-owned wiki script under test
	cmd.Env = append(os.Environ(),
		"JSON2PPTX_WIKI_ENGINE="+f.engine,
		"JSON2PPTX_WIKI_REPO="+f.repo,
		"JSON2PPTX_WIKI_STATE_DIR="+f.state,
		"JSON2PPTX_WIKI_EXTRA_DIR=",
		"JSON2PPTX_DATA_DIR=",
		"JSON2PPTX_HOME="+filepath.Join(f.state, "nohome"),
	)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (f *wikiScriptFixture) page(rel string) string {
	b, err := os.ReadFile(filepath.Join(f.state, "repository", "wiki", rel))
	if err != nil {
		return ""
	}
	return string(b)
}

// An extra directory's Markdown pages land beside the bundled ones, a removed
// page disappears again, and the bundled page is never touched.
func TestWikiScriptOverlaysExtraPages(t *testing.T) {
	f := newWikiScriptFixture(t)
	extra := filepath.Join(t.TempDir(), "extra")
	f.write(filepath.Join(extra, "layout-catalogue.md"), "---\ntitle: Catalogue\n---\none\n")
	f.write(filepath.Join(extra, "deep", "covers.md"), "---\ntitle: Covers\n---\ntwo\n")
	f.write(filepath.Join(extra, "notes.txt"), "not a page")

	if out, err := f.runInit("JSON2PPTX_WIKI_EXTRA_DIR=" + extra); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(f.page("layout-catalogue.md"), "one") || !strings.Contains(f.page("deep/covers.md"), "two") {
		t.Fatalf("extra pages not copied: %q %q", f.page("layout-catalogue.md"), f.page("deep/covers.md"))
	}
	if f.page("notes.txt") != "" {
		t.Error("a non-Markdown file must not be copied")
	}
	if !strings.Contains(f.page("bundled.md"), "bundled") {
		t.Error("bundled page lost")
	}

	// An edited extra page is picked up on the next launch.
	f.write(filepath.Join(extra, "layout-catalogue.md"), "---\ntitle: Catalogue\n---\nchanged\n")
	if out, err := f.runInit("JSON2PPTX_WIKI_EXTRA_DIR=" + extra); err != nil {
		t.Fatalf("second init: %v\n%s", err, out)
	}
	if !strings.Contains(f.page("layout-catalogue.md"), "changed") {
		t.Error("edited extra page not refreshed")
	}

	// A page removed from the extra directory is removed from the space.
	if err := os.Remove(filepath.Join(extra, "deep", "covers.md")); err != nil {
		t.Fatal(err)
	}
	if out, err := f.runInit("JSON2PPTX_WIKI_EXTRA_DIR=" + extra); err != nil {
		t.Fatalf("third init: %v\n%s", err, out)
	}
	if f.page("deep/covers.md") != "" || !strings.Contains(f.page("layout-catalogue.md"), "changed") {
		t.Error("removed extra page still present, or a kept one lost")
	}
	if !strings.Contains(f.page("bundled.md"), "bundled") {
		t.Error("bundled page lost")
	}
}

// A page that would replace a bundled page, or that two extra directories both
// hold, fails the launch and leaves the bundled page alone.
func TestWikiScriptExtraPageCollisionsFail(t *testing.T) {
	f := newWikiScriptFixture(t)
	extra := filepath.Join(t.TempDir(), "extra")
	f.write(filepath.Join(extra, "bundled.md"), "---\ntitle: Imposter\n---\nimposter\n")
	out, err := f.runInit("JSON2PPTX_WIKI_EXTRA_DIR=" + extra)
	if err == nil || !strings.Contains(out, "collides with a bundled page") {
		t.Fatalf("collision with a bundled page: err=%v\n%s", err, out)
	}
	if strings.Contains(f.page("bundled.md"), "imposter") {
		t.Error("bundled page was overwritten")
	}

	// The packaged wiki-extra (make install-wiki WIKI_EXTRA=) and the user's
	// extra directory must not both define one page.
	g := newWikiScriptFixture(t)
	user := filepath.Join(t.TempDir(), "user")
	g.write(filepath.Join(user, "same.md"), "a\n")
	g.write(filepath.Join(g.repo, "wiki-extra", "same.md"), "b\n")
	out, err = g.runInit("JSON2PPTX_WIKI_EXTRA_DIR=" + user)
	if err == nil || !strings.Contains(out, "more than one extra directory") {
		t.Fatalf("duplicate across extra directories: err=%v\n%s", err, out)
	}
}

// The default directory is the data directory's wiki-extra, and a
// JSON2PPTX_WIKI_EXTRA_DIR that is not a directory is refused.
func TestWikiScriptExtraDirDefaultsAndValidation(t *testing.T) {
	f := newWikiScriptFixture(t)
	data := t.TempDir()
	f.write(filepath.Join(data, "wiki-extra", "deployment.md"), "---\ntitle: D\n---\ndeploy\n")
	if out, err := f.runInit("JSON2PPTX_DATA_DIR=" + data); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(f.page("deployment.md"), "deploy") {
		t.Error("page from the data directory's wiki-extra not copied")
	}

	out, err := f.runInit("JSON2PPTX_WIKI_EXTRA_DIR=" + filepath.Join(data, "missing"))
	if err == nil || !strings.Contains(out, "JSON2PPTX_WIKI_EXTRA_DIR is not a directory") {
		t.Fatalf("missing extra dir: err=%v\n%s", err, out)
	}
}
