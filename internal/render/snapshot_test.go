package render

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pixelhash"
)

func TestRenderThumbnailSnapshotSurvivesAtomicReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test converter uses a POSIX shell")
	}
	dir := t.TempDir()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("JSON2PPTX_RENDER_CACHE_DIR", filepath.Join(dir, "cache"))
	path := filepath.Join(dir, "live.pptx")
	old := filepath.Join(dir, "original.pptx")
	replacement := filepath.Join(dir, "replacement.pptx")
	identityDeck{slides: []string{"<original/>"}}.write(t, path)
	identityDeck{slides: []string{"<replacement/>"}}.write(t, replacement)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, data, 0o600); err != nil {
		t.Fatal(err)
	}
	oldHash, err := hashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	newHash, err := hashFile(replacement)
	if err != nil {
		t.Fatal(err)
	}
	oldKeys, err := VisibleSlideKeys(path)
	if err != nil {
		t.Fatal(err)
	}
	newKeys, err := VisibleSlideKeys(replacement)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SNAPSHOT_LIVE", path)
	t.Setenv("SNAPSHOT_REPLACEMENT", replacement)
	t.Setenv("SNAPSHOT_ORIGINAL", old)
	script := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Setenv("JSON2PPTX_SOFFICE", script("soffice", `
while [ "$#" -gt 0 ]; do
  case "$1" in
    --outdir) outdir="$2"; shift 2 ;;
    *.pptx) input="$1"; shift ;;
    *) shift ;;
  esac
done
if [ -f "$SNAPSHOT_REPLACEMENT" ]; then /bin/mv "$SNAPSHOT_REPLACEMENT" "$SNAPSHOT_LIVE"; fi
base="${input##*/}"
/bin/cp "$input" "$outdir/${base%.pptx}.pdf"
`))
	t.Setenv("JSON2PPTX_PDFTOPPM", script("pdftoppm", `
if /usr/bin/cmp -s "$4" "$SNAPSHOT_ORIGINAL"; then
  printf original-pixels > "$5-1.png"
else
  printf replacement-pixels > "$5-1.png"
fi
`))
	assertSlide := func(img SlideImage, sourceHash, pixels string) {
		t.Helper()
		if img.SourceHash != sourceHash || img.ContentHash != pixelhash.Sum([]byte(pixels)) {
			t.Fatalf("slide source=%s pixels=%s, want %s / %s", img.SourceHash, img.ContentHash, sourceHash, pixels)
		}
	}
	result, err := RenderDeckOpts(path, 50, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	assertSlide(result.Slides[0], oldHash, "original-pixels")
	checkStore := func(key, want string) {
		t.Helper()
		got, err := os.ReadFile(visibleSlideStorePath(key, 50))
		if string(got) != want || (err != nil && !(want == "" && errors.Is(err, os.ErrNotExist))) {
			t.Fatalf("stored pixels=%q, err=%v, want %q", got, err, want)
		}
	}
	checkStore(oldKeys[0], "original-pixels")
	checkStore(newKeys[0], "")
	cached, err := RenderSlideOpts(old, 0, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	assertSlide(*cached, oldHash, "original-pixels")
	current, err := RenderSlideOpts(path, 0, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	assertSlide(*current, newHash, "replacement-pixels")
	checkStore(newKeys[0], "replacement-pixels")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := RenderDeckOptsContext(ctx, path, 50, 0, true, func(int, int) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled render returned %v", err)
	}
	dirs, err := filepath.Glob(filepath.Join(tmp, "render-deck-*"))
	if err != nil || len(dirs) != 0 {
		t.Fatalf("snapshot directories remain: %v, %v", dirs, err)
	}
}
