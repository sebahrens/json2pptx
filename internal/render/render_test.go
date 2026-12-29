package render

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/tools"
)

func TestCheckDependencies(t *testing.T) {
	// This test verifies that checkDep returns a sensible error for
	// a command that definitely doesn't exist.
	err := checkDep("definitely-not-a-real-command-12345")
	if err == nil {
		t.Fatal("expected error for missing command")
	}
	if got := err.Error(); got == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestCheckDependenciesAcceptsSofficeWhenLibreOfficeMissing(t *testing.T) {
	binDir := t.TempDir()
	writeFakeExecutable(t, filepath.Join(binDir, "soffice"))
	writeFakeExecutable(t, filepath.Join(binDir, "magick"))
	t.Setenv("PATH", binDir)

	if err := CheckDependencies(); err != nil {
		t.Fatalf("CheckDependencies() error = %v, want nil with soffice + magick on PATH", err)
	}

	available, missing := DependencyStatus()
	if !available {
		t.Fatalf("DependencyStatus() available = false, missing = %v; want available with soffice + magick", missing)
	}
}

func writeFakeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake executable %s: %v", path, err)
	}
}

func TestRenderSlide_FileNotFound(t *testing.T) {
	_, err := RenderSlideOpts("/tmp/nonexistent-deck.pptx", 0, 100, false)
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}

func TestRenderDeck_FileNotFound(t *testing.T) {
	_, err := RenderDeckOpts("/tmp/nonexistent-deck.pptx", 50, 10, false)
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}

func TestRenderContextCancellationBeforeWork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, run := range []func() error{
		func() error { _, err := RenderSlideOptsContext(ctx, "unused.pptx", 0, 50, false); return err },
		func() error {
			_, err := RenderSlideWithCacheKeyContext(ctx, "unused.pptx", 0, 50, false, "key")
			return err
		},
		func() error { _, err := RenderDeckOptsContext(ctx, "unused.pptx", 50, 10, false); return err },
		func() error { _, err := RenderDeckIndicesContext(ctx, "unused.pptx", 50, []int{0}, false); return err },
	} {
		if err := run(); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	}
}

func TestLibreOfficeQueueCancellation(t *testing.T) {
	loSlots <- struct{}{}
	defer func() { <-loSlots }()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := pptxToPDF(ctx, "unused.pptx", t.TempDir())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("queued cancellation took %s", elapsed)
	}
}

func TestRenderDeckCancelsInFlightConversion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on POSIX shell and process-group cancellation")
	}
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "soffice"), []byte("#!/bin/sh\n/bin/sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFakeExecutable(t, filepath.Join(binDir, "magick"))
	t.Setenv("PATH", binDir)
	pptxPath := filepath.Join(t.TempDir(), "deck.pptx")
	if err := os.WriteFile(pptxPath, []byte("dummy deck"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(75*time.Millisecond, cancel)
	start := time.Now()
	result, err := RenderDeckOptsContext(ctx, pptxPath, 50, 120, true)
	if !errors.Is(err, context.Canceled) || result != nil {
		t.Fatalf("result = %+v, err = %v, want cancellation without slides", result, err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("in-flight cancellation took %s", elapsed)
	}
}

func TestReadAsBase64(t *testing.T) {
	// Create a temp file with known content.
	f, err := os.CreateTemp("", "render-test-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())

	content := []byte("hello world")
	if _, err := f.Write(content); err != nil {
		t.Fatal(err)
	}
	f.Close()

	b64, size, err := readAsBase64(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if size != len(content) {
		t.Errorf("size = %d, want %d", size, len(content))
	}
	if b64 == "" {
		t.Error("expected non-empty base64")
	}
}

// integrationPPTXPath resolves the PPTX used by the render integration tests.
// CI and local runs can point it at any generated deck via the RENDER_TEST_PPTX
// environment variable; otherwise it falls back to the conventional path that
// the render-integration CI job (see .github/workflows/ci.yml) generates. This
// keeps these tests pointable at a real deck instead of relying on a single
// hard-coded location. The test is skipped only when no deck is available.
//
// See docs/TESTING.md for the test-tier classification and how this fixture is
// provisioned in CI.
func integrationPPTXPath(t *testing.T) string {
	t.Helper()
	pptxPath := os.Getenv("RENDER_TEST_PPTX")
	if pptxPath == "" {
		pptxPath = "/tmp/render-test/basic-deck.pptx"
	}
	if _, err := os.Stat(pptxPath); os.IsNotExist(err) {
		t.Skipf("skipping integration test: PPTX not found at %s "+
			"(set RENDER_TEST_PPTX or run the render-integration CI job)", pptxPath)
	}
	return pptxPath
}

// TestIntegrationRenderSlide tests actual rendering if dependencies are available.
// Skipped in CI if libreoffice/magick are not installed.
func TestIntegrationRenderSlide(t *testing.T) {
	if testing.Short() {
		t.Skip("real render integration")
	}
	if err := CheckDependencies(); err != nil {
		t.Skipf("skipping integration test: %v", err)
	}

	pptxPath := integrationPPTXPath(t)

	img, err := RenderSlideOpts(pptxPath, 0, 72, false)
	if err != nil {
		t.Fatalf("RenderSlide failed: %v", err)
	}

	if img.PNG64 == "" && img.Path == "" {
		t.Fatal("expected either PNG64 or Path to be set")
	}

	if img.PNG64 != "" {
		data, err := base64.StdEncoding.DecodeString(img.PNG64)
		if err != nil {
			t.Fatalf("invalid base64: %v", err)
		}
		// PNG magic bytes
		if len(data) < 8 || string(data[:4]) != "\x89PNG" {
			t.Fatal("decoded data is not a valid PNG")
		}
	}
}

func TestCacheKeyDiffersByDensity(t *testing.T) {
	k1 := cacheKey("abc123", 50)
	k2 := cacheKey("abc123", 100)
	if k1 == k2 {
		t.Fatal("cache keys should differ for different densities")
	}
}

func TestCacheKeyDiffersByHash(t *testing.T) {
	k1 := cacheKey("hash1", 50)
	k2 := cacheKey("hash2", 50)
	if k1 == k2 {
		t.Fatal("cache keys should differ for different hashes")
	}
}

func TestHashFile(t *testing.T) {
	f, err := os.CreateTemp("", "render-hash-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())

	if _, err := f.Write([]byte("content A")); err != nil {
		t.Fatal(err)
	}
	f.Close()

	h1, err := hashFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if h1 == "" {
		t.Fatal("expected non-empty hash")
	}

	// Same content => same hash
	h2, err := hashFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatal("same file should produce same hash")
	}

	// Change content => different hash
	if err := os.WriteFile(f.Name(), []byte("content B"), 0644); err != nil {
		t.Fatal(err)
	}
	h3, err := hashFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h3 {
		t.Fatal("different content should produce different hash")
	}
}

// TestSortPNGsByIndex_NumericOrder is a regression test for the lex-sort bug
// that caused render-slide --slide-index N to return the wrong slide for decks
// with >9 slides. Files named "slide-0.png" through "slide-12.png" must sort
// in numeric order (0,1,2,...,12), not lexicographic (0,1,10,11,12,2,3,...).
func TestSortPNGsByIndex_NumericOrder(t *testing.T) {
	// Mimic the shuffled order ImageMagick + Glob returns lexicographically.
	files := []string{
		"/tmp/foo/slide-0.png",
		"/tmp/foo/slide-1.png",
		"/tmp/foo/slide-10.png",
		"/tmp/foo/slide-11.png",
		"/tmp/foo/slide-12.png",
		"/tmp/foo/slide-2.png",
		"/tmp/foo/slide-3.png",
		"/tmp/foo/slide-4.png",
		"/tmp/foo/slide-5.png",
		"/tmp/foo/slide-6.png",
		"/tmp/foo/slide-7.png",
		"/tmp/foo/slide-8.png",
		"/tmp/foo/slide-9.png",
	}

	sortPNGsByIndex(files)

	for i, p := range files {
		if got := pngIndexFromName(p); got != i {
			t.Errorf("position %d: got slide-%d.png, want slide-%d.png (full=%s)", i, got, i, p)
		}
	}
}

// TestStoreCacheAndRetrieve_ManySlides verifies the cache round-trip preserves
// presentation order when there are more than 9 slides — i.e. position N in
// the returned slice corresponds to the Nth source slide, not the Nth lex-sorted
// filename.
func TestStoreCacheAndRetrieve_ManySlides(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "cache-test-many-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	const n = 13
	var pngs []string
	for i := 0; i < n; i++ {
		p := filepath.Join(tmpDir, fmt.Sprintf("slide-%d.png", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("png-data-%d", i)), 0644); err != nil {
			t.Fatal(err)
		}
		pngs = append(pngs, p)
	}

	key := "test-store-retrieve-many-key"
	defer os.RemoveAll(filepath.Join(cacheDir(), key))

	storeCachePNGs(key, pngs)

	cached := getCachedPNGs(key)
	if len(cached) != n {
		t.Fatalf("expected %d cached PNGs, got %d", n, len(cached))
	}

	for i, path := range cached {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		expected := fmt.Sprintf("png-data-%d", i)
		if string(data) != expected {
			t.Errorf("cached file at position %d: got %q, want %q (path=%s)", i, string(data), expected, path)
		}
	}
}

func TestGetCachedPNGs_Miss(t *testing.T) {
	result := getCachedPNGs("nonexistent-key-12345")
	if result != nil {
		t.Fatal("expected nil for cache miss")
	}
}

func TestStoreCacheAndRetrieve(t *testing.T) {
	// Create temp PNGs
	tmpDir, err := os.MkdirTemp("", "cache-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	var pngs []string
	for i := 0; i < 3; i++ {
		p := filepath.Join(tmpDir, fmt.Sprintf("slide-%d.png", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("png-data-%d", i)), 0644); err != nil {
			t.Fatal(err)
		}
		pngs = append(pngs, p)
	}

	key := "test-store-retrieve-key"
	// Clean up after test
	defer os.RemoveAll(filepath.Join(cacheDir(), key))

	storeCachePNGs(key, pngs)

	cached := getCachedPNGs(key)
	if len(cached) != 3 {
		t.Fatalf("expected 3 cached PNGs, got %d", len(cached))
	}

	// Verify content
	for i, path := range cached {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		expected := fmt.Sprintf("png-data-%d", i)
		if string(data) != expected {
			t.Errorf("cached file %d: got %q, want %q", i, string(data), expected)
		}
	}
}

// TestSlideImageFromBytes_PathCollisionFreeAcrossDecks is the core regression
// test for the index-addressed-path bug: two different decks rendering the SAME
// slide index used to write to the same /tmp/json2pptx-slide-N.png and clobber
// each other. Artifacts are now content-addressed, so distinct content yields
// distinct paths and neither overwrites the other.
func TestSlideImageFromBytes_PathCollisionFreeAcrossDecks(t *testing.T) {
	deckA := bytes.Repeat([]byte{0xA1}, maxInlineBytes+1000)
	deckB := bytes.Repeat([]byte{0xB2}, maxInlineBytes+1000)

	const sameIndex = 0
	imgA, err := SlideImageFromBytes(sameIndex, deckA, "deck-A-source")
	if err != nil {
		t.Fatal(err)
	}
	imgB, err := SlideImageFromBytes(sameIndex, deckB, "deck-B-source")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(imgA.Path)
	defer os.Remove(imgB.Path)

	if imgA.Path == "" || imgB.Path == "" {
		t.Fatalf("expected path references for large images, got A=%q B=%q", imgA.Path, imgB.Path)
	}
	if imgA.Path == imgB.Path {
		t.Fatalf("path collision: two decks at slide index %d returned the same path %q", sameIndex, imgA.Path)
	}

	// Each file must still hold its own deck's bytes — neither clobbered the other.
	if got, _ := os.ReadFile(imgA.Path); !bytes.Equal(got, deckA) {
		t.Error("artifact A content was overwritten or corrupted")
	}
	if got, _ := os.ReadFile(imgB.Path); !bytes.Equal(got, deckB) {
		t.Error("artifact B content was overwritten or corrupted")
	}
}

// TestSlideImageFromBytes_IdenticalContentSamePath verifies the only case where
// two renders are allowed to share a path: byte-identical content. Index and
// source identity do not affect the path — the content hash does.
func TestSlideImageFromBytes_IdenticalContentSamePath(t *testing.T) {
	data := bytes.Repeat([]byte{0xC3}, maxInlineBytes+500)

	img1, err := SlideImageFromBytes(0, data, "src-1")
	if err != nil {
		t.Fatal(err)
	}
	img2, err := SlideImageFromBytes(5, data, "src-2") // different index + source, same bytes
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(img1.Path)

	if img1.Path != img2.Path {
		t.Errorf("identical content should map to the same path: %q vs %q", img1.Path, img2.Path)
	}
	if img1.ContentHash != img2.ContentHash {
		t.Errorf("identical content should produce the same content hash: %q vs %q", img1.ContentHash, img2.ContentHash)
	}
}

// TestSlideImageFromBytes_LargeArtifactFields verifies the response carries the
// stable-identity fields (content hash, source identity, slide index) and the
// cleanup semantics required for an on-disk artifact.
func TestSlideImageFromBytes_LargeArtifactFields(t *testing.T) {
	data := bytes.Repeat([]byte{0xD4}, maxInlineBytes+1)

	img, err := SlideImageFromBytes(2, data, "deck-source-hash")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(img.Path)

	if img.PNG64 != "" {
		t.Error("large image should not be inlined as base64")
	}
	if img.Path == "" {
		t.Fatal("large image should produce a path reference")
	}
	if img.Index != 2 {
		t.Errorf("index = %d, want 2", img.Index)
	}
	if img.ContentHash == "" {
		t.Error("content_hash must be populated")
	}
	if img.SourceHash != "deck-source-hash" {
		t.Errorf("source_hash = %q, want %q", img.SourceHash, "deck-source-hash")
	}
	if img.Cleanup != ArtifactCleanupPolicy {
		t.Errorf("cleanup = %q, want ArtifactCleanupPolicy", img.Cleanup)
	}
	if !strings.Contains(filepath.Base(img.Path), img.ContentHash) {
		t.Errorf("path %q does not embed content hash %q", img.Path, img.ContentHash)
	}
	if filepath.Dir(img.Path) != artifactsDir() {
		t.Errorf("artifact dir = %q, want %q", filepath.Dir(img.Path), artifactsDir())
	}
}

// TestSlideImageFromBytes_SmallInline verifies small images are still delivered
// inline as base64, carry a content/source hash, and report no cleanup (there is
// no on-disk artifact to clean up).
func TestSlideImageFromBytes_SmallInline(t *testing.T) {
	data := []byte("small png bytes")

	img, err := SlideImageFromBytes(1, data, "src")
	if err != nil {
		t.Fatal(err)
	}

	if img.Path != "" {
		t.Errorf("small image should be inline, got path %q", img.Path)
	}
	if img.PNG64 == "" {
		t.Error("small image should be inlined as base64")
	}
	if img.Cleanup != "" {
		t.Errorf("inline image should have no cleanup semantics, got %q", img.Cleanup)
	}
	if img.ContentHash == "" {
		t.Error("content_hash must be populated even for inline images")
	}
	if img.SourceHash != "src" {
		t.Errorf("source_hash = %q, want %q", img.SourceHash, "src")
	}

	decoded, err := base64.StdEncoding.DecodeString(img.PNG64)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, data) {
		t.Error("inline base64 did not round-trip to original bytes")
	}
}

func TestIntegrationRenderDeck(t *testing.T) {
	if testing.Short() {
		t.Skip("real render integration")
	}
	if err := CheckDependencies(); err != nil {
		t.Skipf("skipping integration test: %v", err)
	}

	pptxPath := integrationPPTXPath(t)
	usingDefaultDeck := os.Getenv("RENDER_TEST_PPTX") == ""

	result, err := RenderDeckOpts(pptxPath, 50, 3, false)
	if err != nil {
		t.Fatalf("RenderDeck failed: %v", err)
	}

	if len(result.Slides) == 0 {
		t.Fatal("expected at least one slide")
	}
	if len(result.Slides) > 3 {
		t.Errorf("expected at most 3 slides, got %d", len(result.Slides))
	}
	// The default basic-deck has 7 slides, so truncated should be true with
	// max=3. Only assert this for the default deck; an overridden deck
	// (RENDER_TEST_PPTX) may have a different slide count.
	if usingDefaultDeck && !result.Truncated {
		t.Error("expected truncated=true with max_slides=3 on a 7-slide deck")
	}
}

// ImageMagick v7 installs the CLI as "magick", v6 as "convert", and Ubuntu
// still ships v6. The resolver accepts either, and — the part that matters —
// the rasteriser and DependencyStatus use the SAME resolution, so a box cannot
// be told rendering is available and then fail on the binary name
// (go-slide-creator-rdql).
func TestImageMagickCommandAcceptsConvert(t *testing.T) {
	binDir := t.TempDir()
	writeFakeExecutable(t, filepath.Join(binDir, "convert"))
	t.Setenv("PATH", binDir)

	bin, err := ImageMagickCommand()
	if err != nil {
		t.Fatalf("ImageMagickCommand() with only convert on PATH: %v", err)
	}
	if filepath.Base(bin) != "convert" {
		t.Errorf("resolved %q, want convert", bin)
	}

	writeFakeExecutable(t, filepath.Join(binDir, "soffice"))
	if available, missing := DependencyStatus(); !available {
		t.Errorf("DependencyStatus() reports missing %v with soffice + convert on PATH", missing)
	}
}

// With neither name present, the report says so and names both.
func TestImageMagickCommandMissing(t *testing.T) {
	defer tools.SetWellKnown(false)()
	t.Setenv("PATH", t.TempDir())
	if _, err := ImageMagickCommand(); err == nil {
		t.Fatal("expected an error with no ImageMagick on PATH")
	}
	available, missing := DependencyStatus()
	if available {
		t.Fatal("DependencyStatus() says rendering is available with an empty PATH")
	}
	if len(missing) != 2 {
		t.Errorf("missing = %v, want both LibreOffice and ImageMagick", missing)
	}
}

// The rasteriser is pdftoppm when present, even with ImageMagick also on PATH,
// and the pages come out under the names every caller reads (slide-0.png...).
func TestPdfToPNGsPrefersPdftoppm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake rasterisers are POSIX shell scripts")
	}
	binDir := t.TempDir()
	script := "#!/bin/sh\n" +
		"# pdftoppm -r D -png PDF PREFIX: write two pages, 1-based\n" +
		"for a; do prefix=$a; done\n" +
		"printf png > \"$prefix-1.png\"; printf png > \"$prefix-2.png\"\n"
	if err := os.WriteFile(filepath.Join(binDir, "pdftoppm"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// ImageMagick would fail loudly if it were chosen.
	if err := os.WriteFile(filepath.Join(binDir, "magick"), []byte("#!/bin/sh\nexit 9\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	out := t.TempDir()
	files, err := pdfToPNGs(context.Background(), filepath.Join(out, "x.pdf"), out, 72)
	if err != nil {
		t.Fatalf("pdfToPNGs: %v", err)
	}
	if len(files) != 2 || filepath.Base(files[0]) != "slide-0.png" || filepath.Base(files[1]) != "slide-1.png" {
		t.Fatalf("files = %v, want slide-0.png and slide-1.png", files)
	}
}

// DependencyStatus counts poppler alone as a working rasteriser.
func TestDependencyStatusAcceptsPdftoppmWithoutImageMagick(t *testing.T) {
	defer tools.SetWellKnown(false)()
	binDir := t.TempDir()
	writeFakeExecutable(t, filepath.Join(binDir, "soffice"))
	writeFakeExecutable(t, filepath.Join(binDir, "pdftoppm"))
	t.Setenv("PATH", binDir)
	if available, missing := DependencyStatus(); !available {
		t.Fatalf("DependencyStatus() missing %v with soffice + pdftoppm", missing)
	}
}

// JSON2PPTX_SOFFICE pins LibreOffice when it is not on PATH.
func TestOfficeCommandHonoursEnvOverride(t *testing.T) {
	defer tools.SetWellKnown(false)()
	dir := t.TempDir()
	custom := filepath.Join(dir, "my-office")
	writeFakeExecutable(t, custom)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("JSON2PPTX_SOFFICE", custom)
	got, err := OfficeCommand()
	if err != nil || got != custom {
		t.Fatalf("OfficeCommand() = %q, %v; want %q", got, err, custom)
	}
}

// pdftoppm's Splash backend cuts glyph tops off small text, so the pdftocairo
// installed beside it draws the pages (go-slide-creator-clw2z).
func TestPdfToPNGsDrawsWithPdftocairo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake shell scripts")
	}
	defer tools.SetWellKnown(false)()
	binDir := t.TempDir()
	for name, body := range map[string]string{
		"pdftoppm":   "#!/bin/sh\nexit 9\n",
		"pdftocairo": "#!/bin/sh\nfor a; do prefix=$a; done\nprintf png > \"$prefix-1.png\"\n",
	} {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir)
	out := t.TempDir()
	files, err := pdfToPNGs(context.Background(), filepath.Join(out, "x.pdf"), out, 50)
	if err != nil {
		t.Fatalf("pdfToPNGs: %v", err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "slide-0.png" {
		t.Fatalf("files = %v, want slide-0.png", files)
	}
}
