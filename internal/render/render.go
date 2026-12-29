// Package render converts PPTX files to PNG images using LibreOffice and ImageMagick.
package render

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sebahrens/json2pptx/internal/libreoffice"
	"github.com/sebahrens/json2pptx/internal/pixelhash"
	"github.com/sebahrens/json2pptx/internal/tools"
)

// pngIndexFromName extracts the integer N from a filename matching "slide-N.png".
// Returns -1 if the name doesn't conform, which sorts those entries first.
func pngIndexFromName(path string) int {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, ".png")
	base = strings.TrimPrefix(base, "slide-")
	n, err := strconv.Atoi(base)
	if err != nil {
		return -1
	}
	return n
}

// sortPNGsByIndex sorts files matching "slide-N.png" by the numeric N.
// This avoids lexicographic ordering placing slide-10.png before slide-2.png,
// which would map slide_index 2 to the 11th rendered page for decks >9 slides.
func sortPNGsByIndex(files []string) {
	sort.Slice(files, func(i, j int) bool {
		return pngIndexFromName(files[i]) < pngIndexFromName(files[j])
	})
}

// maxInlineBytes is the base64-decoded size cap per slide image.
// If a rendered PNG exceeds this, the tool returns a path reference instead.
const maxInlineBytes = 200 * 1024 // 200 KB

// ArtifactCleanupPolicy documents the lifetime of on-disk render artifacts
// returned via SlideImage.Path. Artifacts are content-addressed: the filename
// embeds the SHA-256 of the PNG, so a given path always holds the same bytes and
// is never overwritten with different content.
//
// The string states only the bound a caller can rely on: renders sweep the
// cache (go-slide-creator-dpys).
var ArtifactCleanupPolicy = fmt.Sprintf(
	"content-addressed; path is stable while the file exists and is never overwritten with different content; "+
		"evicted after %dh unused, or oldest-first once the cache exceeds %d MiB, swept on render; "+
		"get_capabilities().runtime.render_cache_bytes reports current usage",
	int(CacheMaxAge/time.Hour), CacheMaxBytes>>20)

// loSlots serializes LibreOffice while allowing queued callers to cancel.
var loSlots = make(chan struct{}, 1)

// LibreOffice refuses to do two things at once inside one user profile: the
// second headless process attaches to the first one's session, exits 0, and
// writes no PDF. loSlots stops that happening inside this process, but it says
// nothing about the other processes on the machine — a second MCP server, a
// parallel agent, or the user's own open LibreOffice. Measured on macOS with
// four concurrent conversions against the shared default profile: 2 of 4
// produced no PDF and logged nothing at all (go-slide-creator-0ixs).
//
// So every conversion runs against a profile only this process uses. It is
// created once and reused (a cold profile costs LibreOffice ~0.55s to
// bootstrap); loSlots means no two conversions here share it in time.
var (
	loProfileOnce sync.Once
	loProfileDir  string
	loProfileErr  error
	// loRetries counts conversions that had to be retried because LibreOffice
	// exited successfully and wrote no PDF. With a private profile this should
	// stay at zero; TestConcurrentConversion asserts it does, because the retry
	// alone is enough to make four concurrent conversions eventually succeed and
	// would otherwise hide a regression in the profile itself.
	loRetries atomic.Int64
)

// LibreOfficeRetryCount reports how many conversions in this process needed a
// retry after LibreOffice produced no PDF.
func LibreOfficeRetryCount() int64 { return loRetries.Load() }

// libreOfficeProfile returns this process's private LibreOffice profile
// directory, creating it on first use.
func libreOfficeProfile() (string, error) {
	loProfileOnce.Do(func() {
		loProfileDir, loProfileErr = os.MkdirTemp("", fmt.Sprintf("json2pptx-lo-%d-", os.Getpid()))
		// Profiles left by processes that never reached their cleanup are
		// removed by the next process that renders (go-slide-creator-12dkn).
		sweepStaleProfilesOnce()
	})
	return loProfileDir, loProfileErr
}

// CleanupLibreOfficeProfile removes this process's private LibreOffice
// profile, if one was created. Call it once at process exit, after the last
// render. It never waits: if a conversion still holds the LibreOffice slot
// (a hung run at shutdown), the profile is left in place rather than pulled
// from under it.
func CleanupLibreOfficeProfile() {
	select {
	case loSlots <- struct{}{}:
		defer func() { <-loSlots }()
	default:
		return
	}
	loProfileOnce.Do(func() {}) // no profile created yet: nothing to remove, and none will be
	if loProfileDir != "" {
		_ = os.RemoveAll(loProfileDir)
	}
}

// loProfileArg renders a profile directory as the -env:UserInstallation
// argument LibreOffice expects (see libreoffice.ProfileArgs). An empty dir
// yields no argument, which means the shared default profile — only acceptable
// when a private one could not be created at all.
func loProfileArg(dir string) []string { return libreoffice.ProfileArgs(dir) }

// hashFile computes the SHA-256 hash of a file's contents.
func hashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:]), nil
}

// HashFile is the exported form of hashFile, used by callers that need to
// build composite cache keys (e.g. JSON-input hash + template hash).
func HashFile(path string) (string, error) {
	return hashFile(path)
}

// cacheKey returns a unique directory name for a given file hash and density.
func cacheKey(hash string, density int) string {
	return fmt.Sprintf("%s-d%d", hash, density)
}

// cacheCompleteMarker names the file storeCachePNGs writes last into a cache
// entry. It records the slide count, so a hit is only a hit when every
// slide-0..N-1 is present: a partial entry (interrupted write, or a sweep that
// removed some files) would otherwise shift every later index
// (go-slide-creator-csclk.23).
const cacheCompleteMarker = ".complete"

// getCachedPNGs returns cached PNG paths if a complete entry exists for the
// given key, indexed by slide number. Returns nil on a cache miss or when the
// entry is incomplete.
func getCachedPNGs(key string) []string {
	root := cacheDir()
	if privateCacheDirectory(root, false) != nil {
		return nil
	}
	dir := filepath.Join(root, key)
	if privateCacheDirectory(dir, false) != nil || !trustedCacheFile(filepath.Join(dir, cacheCompleteMarker)) {
		return nil
	}
	marker, err := os.ReadFile(filepath.Join(dir, cacheCompleteMarker))
	if err != nil {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(marker)))
	if err != nil || n <= 0 || n > 100000 {
		return nil
	}
	files := make([]string, n)
	for i := range files {
		files[i] = filepath.Join(dir, fmt.Sprintf("slide-%d.png", i))
		if !trustedCacheFile(files[i]) {
			return nil
		}
	}
	return files
}

// storeCachePNGs copies rendered PNGs into the cache directory for future
// reuse. The entry is assembled in a temporary sibling directory, completed
// with a count marker and renamed into place, so a reader never sees a
// half-written entry.
func storeCachePNGs(key string, pngs []string) {
	root := cacheDir()
	if err := privateCacheDirectory(root, true); err != nil {
		return // best-effort caching
	}
	tmp, err := os.MkdirTemp(root, ".tmp-")
	if err != nil {
		return
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for i, src := range pngs {
		data, err := os.ReadFile(src)
		if err != nil {
			return
		}
		if err := os.WriteFile(filepath.Join(tmp, fmt.Sprintf("slide-%d.png", i)), data, 0600); err != nil {
			return
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, cacheCompleteMarker), []byte(strconv.Itoa(len(pngs))), 0600); err != nil {
		return
	}
	dir := filepath.Join(root, key)
	// Never remove an entry another process may currently read. Atomic rename
	// succeeds for a new key; existing entries remain until normal eviction.
	_ = os.Rename(tmp, dir)
}

// SlideImage holds the rendered output for a single slide.
type SlideImage struct {
	Index   int    `json:"index"`
	PNG64   string `json:"png_base64,omitempty"`
	Path    string `json:"path,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	SizeErr string `json:"size_error,omitempty"`

	// ContentHash is the pixel hash (pixelhash.Sum: SHA-256 over the decoded
	// dimensions + RGBA pixels, ignoring PNG metadata) of the rendered image. It
	// is the stable identity of this image regardless of delivery (inline or
	// path) and of re-encoding, and is what makes Path collision-free: two
	// renders share a Path only when their pixels are identical.
	ContentHash string `json:"content_hash,omitempty"`
	// SourceHash identifies the upstream artifact this image was rendered from —
	// the PPTX file content hash for deck/slide renders, or the caller-supplied
	// cache key (e.g. slide-JSON + template hash) for keyed renders.
	SourceHash string `json:"source_hash,omitempty"`
	// Cleanup describes the lifetime/cleanup semantics of an on-disk Path
	// artifact. Empty when the image is delivered inline as PNG64.
	Cleanup string `json:"cleanup,omitempty"`
}

// DeckResult holds the result of rendering an entire deck.
type DeckResult struct {
	Slides    []SlideImage `json:"slides"`
	Truncated bool         `json:"truncated"`
	// SlideCount is how many slides the deck has, whatever was returned. A
	// selective render makes that distinction load-bearing: "3 images back"
	// means nothing about the deck without it.
	SlideCount int `json:"slide_count,omitempty"`
	// Selected lists the 0-based indices a selective render returned, ascending.
	// Nil for a full-deck render.
	Selected []int `json:"selected,omitempty"`
}

// checkDep verifies that a command-line tool is available on PATH.
func checkDep(name string) error {
	_, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("%s not found on PATH: install it to use render tools", name)
	}
	return nil
}

// officeCommand resolves LibreOffice through internal/tools: the
// JSON2PPTX_SOFFICE override, PATH ("libreoffice" then "soffice"), then the
// per-OS install locations.
func officeCommand() (string, error) { return tools.Find(tools.Soffice) }

// OfficeCommand returns the LibreOffice-compatible binary — "libreoffice" on
// most Linux packages, "soffice" on macOS Homebrew and Windows. Every
// render-dependent tool resolves through this rather than naming one of them,
// because a tool that names one is dead on the machines that install the other
// (go-slide-creator-rdql).
func OfficeCommand() (string, error) { return officeCommand() }

// ImageMagickCommand returns the ImageMagick binary: the v7 "magick", or the v6
// "convert" it replaced (never a bare convert on Windows, where that is the
// disk converter). See internal/tools for the full search order.
func ImageMagickCommand() (string, error) { return tools.Find(tools.Magick) }

// PdftoppmCommand resolves poppler's pdftoppm.
func PdftoppmCommand() (string, error) { return tools.Find(tools.Pdftoppm) }

// CheckDependencies verifies LibreOffice and a PDF rasteriser are available.
func CheckDependencies() error {
	if _, err := officeCommand(); err != nil {
		return err
	}
	_, _, err := tools.PDFRasterizer()
	return err
}

// DependencyStatus checks each render dependency and returns whether rendering
// is available and which commands are missing.
func DependencyStatus() (available bool, missing []string) {
	if _, err := officeCommand(); err != nil {
		missing = append(missing, "libreoffice/soffice")
	}
	if _, _, err := tools.PDFRasterizer(); err != nil {
		missing = append(missing, "pdftoppm/magick")
	}
	return len(missing) == 0, missing
}

// pptxToPDF converts a PPTX to PDF via LibreOffice headless.
// Returns the path to the generated PDF. The conversion is bounded by
// libreOfficeTimeout: the LibreOffice mutex is held only for the duration of
// that deadline, never indefinitely, and a timeout returns a *TimeoutError.
//
// It runs against this process's private profile (see libreOfficeProfile) and,
// if LibreOffice still exits successfully without writing a PDF, retries once
// against a throwaway profile before giving up.
func pptxToPDF(ctx context.Context, pptxPath, tmpDir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	select {
	case loSlots <- struct{}{}:
		defer func() { <-loSlots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	office, err := officeCommand()
	if err != nil {
		return "", err
	}

	profile, profileErr := libreOfficeProfile()
	pdfPath, stderr, err := convertToPDF(ctx, office, profile, pptxPath, tmpDir)
	if err == nil {
		return pdfPath, nil
	}
	var te *TimeoutError
	if errors.As(err, &te) {
		return "", err // structured timeout; propagate verbatim
	}
	if !errors.Is(err, errNoPDFProduced) {
		return "", err
	}

	// LibreOffice claimed success and produced nothing. That is the signature of
	// a profile it could not own, so the one retry uses a profile nothing else
	// has ever touched (go-slide-creator-0ixs).
	loRetries.Add(1)
	retryProfile, mkErr := os.MkdirTemp("", "json2pptx-lo-retry-")
	if mkErr == nil {
		defer func() { _ = os.RemoveAll(retryProfile) }()
		var retryStderr string
		pdfPath, retryStderr, err = convertToPDF(ctx, office, retryProfile, pptxPath, tmpDir)
		if err == nil {
			return pdfPath, nil
		}
		if errors.As(err, &te) {
			return "", err
		}
		if s := strings.TrimSpace(retryStderr); s != "" {
			stderr = s
		}
	}

	// Both attempts produced no PDF. Name the cause an agent can act on: this is
	// an environment collision, not a defect in the deck.
	msg := fmt.Sprintf("LibreOffice produced no PDF at %s after 2 attempts "+
		"(profile %s). This usually means another LibreOffice instance was running, "+
		"not that the deck is invalid: close any open LibreOffice and retry this call",
		pdfPathFor(pptxPath, tmpDir), profileDescription(profile, profileErr))
	if stderr = strings.TrimSpace(stderr); stderr != "" {
		msg += "; libreoffice said: " + stderr
	}
	return "", errors.New(msg)
}

// ExportPDFContext converts a PPTX and atomically retains the PDF at dst.
// It uses LibreOffice only; ImageMagick is unnecessary for PDF export.
func ExportPDFContext(ctx context.Context, pptxPath, dst string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "export-pdf-*")
	if err != nil {
		return fmt.Errorf("create PDF conversion directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	pdfPath, err := pptxToPDF(ctx, pptxPath, tmpDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create PDF export directory: %w", err)
	}
	src, err := os.Open(pdfPath)
	if err != nil {
		return fmt.Errorf("open converted PDF: %w", err)
	}
	defer src.Close()
	out, err := os.CreateTemp(filepath.Dir(dst), ".export-pdf-*")
	if err != nil {
		return fmt.Errorf("create PDF export file: %w", err)
	}
	defer os.Remove(out.Name())
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return fmt.Errorf("copy converted PDF: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close PDF export: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(out.Name(), dst); err != nil {
		return fmt.Errorf("retain PDF export: %w", err)
	}
	return nil
}

// pdfConvertFilter exports hidden (show="0") slides too. LibreOffice's PDF
// export skips them by default, so page i would no longer be slide i: every
// later index shifts and the slide count comes up short
// (go-slide-creator-csclk.22).
const pdfConvertFilter = `pdf:impress_pdf_Export:{"ExportHiddenSlides":{"type":"boolean","value":"true"}}`

// errNoPDFProduced marks the case where LibreOffice exited successfully but
// wrote no PDF — the concurrency signature, and the only case worth retrying.
var errNoPDFProduced = errors.New("libreoffice produced no PDF")

// convertToPDF runs one LibreOffice conversion against the given profile
// directory, returning the PDF path on success.
func convertToPDF(ctx context.Context, office, profile, pptxPath, tmpDir string) (pdfPath, stderr string, err error) {
	args := append(loProfileArg(profile),
		"--headless",
		"--convert-to", pdfConvertFilter,
		"--outdir", tmpDir,
		pptxPath,
	)
	_, stderr, err = runBounded(ctx, toolLibreOffice, pptxPath, libreOfficeTimeout, office, args...)
	if err != nil {
		var te *TimeoutError
		if errors.As(err, &te) {
			return "", stderr, err // structured timeout; propagate verbatim
		}
		if s := strings.TrimSpace(stderr); s != "" {
			return "", stderr, fmt.Errorf("libreoffice conversion failed: %w: %s", err, s)
		}
		return "", stderr, fmt.Errorf("libreoffice conversion failed: %w", err)
	}

	pdfPath = pdfPathFor(pptxPath, tmpDir)
	if _, err := os.Stat(pdfPath); err != nil {
		return "", stderr, errNoPDFProduced
	}
	return pdfPath, stderr, nil
}

// pdfPathFor returns the path LibreOffice writes for a given input deck.
func pdfPathFor(pptxPath, tmpDir string) string {
	base := strings.TrimSuffix(filepath.Base(pptxPath), filepath.Ext(pptxPath))
	return filepath.Join(tmpDir, base+".pdf")
}

// profileDescription renders the profile directory for an error message,
// including the reason when no private profile could be created.
func profileDescription(profile string, err error) string {
	if err != nil {
		return fmt.Sprintf("none: %v", err)
	}
	if profile == "" {
		return "shared default"
	}
	return profile
}

// pdfToPNGs converts a multi-page PDF to individual PNG files named
// slide-0.png, slide-1.png, ... Returns the sorted list of generated paths. The
// conversion is bounded by imageMagickTimeout; a timeout returns a
// *TimeoutError.
//
// The rasteriser is resolved by internal/tools: poppler's pdftoppm first
// (ImageMagick's PDF delegate needs Ghostscript, often missing on macOS and
// Windows), then ImageMagick 7 "magick", then v6 "convert". DependencyStatus
// reports the same resolution (go-slide-creator-rdql).
func pdfToPNGs(ctx context.Context, pdfPath, outDir string, density int) ([]string, error) {
	bin, kind, err := tools.PDFRasterizer()
	if err != nil {
		return nil, err
	}
	if kind == tools.RasterPdftoppm {
		err = rasterizeWithPdftoppm(ctx, bin, pdfPath, outDir, density)
	} else {
		err = rasterizeWithImageMagick(ctx, bin, pdfPath, outDir, density)
	}
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(outDir, "slide-*.png"))
	if err != nil {
		return nil, err
	}
	sortPNGsByIndex(files)
	return files, nil
}

// rasterErr turns a failed rasteriser run into the error callers surface: a
// structured timeout propagates verbatim, other failures carry stderr.
func rasterErr(what string, err error, stderr string) error {
	var te *TimeoutError
	if errors.As(err, &te) {
		return err
	}
	if stderr = strings.TrimSpace(stderr); stderr != "" {
		return fmt.Errorf("%s conversion failed: %w: %s", what, err, stderr)
	}
	return fmt.Errorf("%s conversion failed: %w", what, err)
}

func rasterizeWithImageMagick(ctx context.Context, bin, pdfPath, outDir string, density int) error {
	pattern := filepath.Join(outDir, "slide-%d.png")
	_, stderr, err := runBounded(ctx, toolImageMagick, pdfPath, imageMagickTimeout,
		bin,
		"-density", fmt.Sprintf("%d", density),
		pdfPath,
		"-quality", "95",
		// Drop metadata that is not pixels: ImageMagick otherwise copies the
		// PDF's XMP create/modify timestamps into every PNG and stamps tIME /
		// date:* with the wall clock, so a re-render of an unchanged slide
		// produced different bytes (go-slide-creator-sr3xk). Identity is the
		// pixel hash regardless; this keeps the files byte-stable too.
		"-strip",
		"-define", "png:exclude-chunks=date,time",
		pattern,
	)
	if err != nil {
		return rasterErr("imagemagick", err, stderr)
	}
	return nil
}

// rasterizeWithPdftoppm writes page-N.png (1-based, padded to the page count)
// and renames each to slide-<N-1>.png so callers see the same names the
// ImageMagick path produces.
func rasterizeWithPdftoppm(ctx context.Context, bin, pdfPath, outDir string, density int) error {
	prefix := filepath.Join(outDir, "page")
	_, stderr, err := runBounded(ctx, toolPdftoppm, pdfPath, imageMagickTimeout,
		tools.PopplerRenderer(bin), "-r", fmt.Sprintf("%d", density), "-png", pdfPath, prefix)
	if err != nil {
		return rasterErr("pdftoppm", err, stderr)
	}
	pages, err := filepath.Glob(prefix + "-*.png")
	if err != nil {
		return err
	}
	for _, page := range pages {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(page), "page-"), ".png"))
		if err != nil || n < 1 {
			return fmt.Errorf("pdftoppm produced unexpected file %s", filepath.Base(page))
		}
		if err := os.Rename(page, filepath.Join(outDir, fmt.Sprintf("slide-%d.png", n-1))); err != nil {
			return err
		}
	}
	return nil
}

// readAsBase64 reads a file and returns its base64-encoded content.
func readAsBase64(path string) (string, int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	return base64.StdEncoding.EncodeToString(data), len(data), nil
}

// artifactsDir is where content-addressed render artifacts (large PNGs returned
// as a path reference rather than inline base64) are written. It lives under the
// render cache dir so InvalidateCache clears artifacts and cache entries together.
func artifactsDir() string {
	return filepath.Join(cacheDir(), "artifacts")
}

// WriteArtifact persists PNG bytes to a content-addressed path under the render
// artifacts directory and returns that path, regardless of size. Unlike
// SlideImageFromBytes (which only writes a path when the image exceeds the inline
// cap), this always materializes a stable on-disk path — useful when a caller
// needs a filesystem path for every image, e.g. the visual-QA loop recording
// thumbnail paths in its trace. Identical bytes always map to the same path.
func WriteArtifact(data []byte) (string, error) {
	return writeArtifact(data, pixelhash.Sum(data))
}

// writeArtifact writes PNG bytes to a content-addressed path under artifactsDir
// and returns that path. The filename embeds contentHash (the pixel hash), so
// identical pixels always map to the same path and different pixels never
// collide. An existing file of the same size is taken to hold the same image, so
// the write is skipped; one that differs only in encoding is replaced, which is
// harmless because it shows the same pixels.
func writeArtifact(data []byte, contentHash string) (string, error) {
	if err := privateCacheDirectory(cacheDir(), true); err != nil {
		return "", err
	}
	if err := privateCacheDirectory(artifactsDir(), true); err != nil {
		return "", err
	}
	// path is internal: render cache dir + sha256 content hash, not user-tainted.
	path := filepath.Join(artifactsDir(), fmt.Sprintf("slide-%s.png", contentHash))
	if trustedCacheFile(path) {
		if existing, err := os.ReadFile(path); err == nil && pixelhash.Sum(existing) == contentHash {
			return path, nil
		}
	}
	// Atomic replacement never follows a forged symlink and concurrent readers
	// cannot observe a partial artifact.
	tmp, err := os.CreateTemp(artifactsDir(), ".tmp-artifact-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}

	return path, nil
}

// SlideImageFromBytes builds a SlideImage from in-memory PNG bytes, applying the
// size-based inline/path fan-out: images at or under maxInlineBytes are returned
// inline as base64; larger images are written to a content-addressed artifact
// path. ContentHash and SourceHash are always populated; Cleanup is set only when
// a Path artifact is produced. sourceHash identifies the upstream deck/input.
func SlideImageFromBytes(index int, data []byte, sourceHash string) (*SlideImage, error) {
	contentHash := pixelhash.Sum(data)
	img := &SlideImage{
		Index:       index,
		ContentHash: contentHash,
		SourceHash:  sourceHash,
	}
	if len(data) > maxInlineBytes {
		path, err := writeArtifact(data, contentHash)
		if err != nil {
			return nil, fmt.Errorf("write artifact: %w", err)
		}
		img.Path = path
		img.Cleanup = ArtifactCleanupPolicy
	} else {
		img.PNG64 = base64.StdEncoding.EncodeToString(data)
	}
	return img, nil
}

// buildSlideImage reads a rendered PNG file and delegates to SlideImageFromBytes.
func buildSlideImage(index int, pngPath, sourceHash string) (*SlideImage, error) {
	data, err := os.ReadFile(pngPath)
	if err != nil {
		return nil, err
	}
	return SlideImageFromBytes(index, data, sourceHash)
}

// RenderSlideOpts renders a single slide with an option to bypass the cache.
func RenderSlideOpts(pptxPath string, slideIndex, density int, force bool) (*SlideImage, error) {
	return RenderSlideOptsContext(context.Background(), pptxPath, slideIndex, density, force)
}

// RenderSlideOptsContext renders one slide and aborts conversion or decoding
// when the caller cancels the context.
func RenderSlideOptsContext(ctx context.Context, pptxPath string, slideIndex, density int, force bool) (*SlideImage, error) {
	pngs, hash, cleanup, err := deckPNGsContext(ctx, pptxPath, density, force)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	if slideIndex < 0 || slideIndex >= len(pngs) {
		return nil, fmt.Errorf("slide_index %d out of range (deck has %d slides)", slideIndex, len(pngs))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	img, err := buildSlideImage(slideIndex, pngs[slideIndex], hash)
	if err != nil {
		return nil, fmt.Errorf("read rendered slide: %w", err)
	}
	return img, nil
}

// RenderSlideWithCacheKey renders a single slide from a PPTX, caching the
// result under the caller-supplied cache key rather than the PPTX file content
// hash. Use this when the PPTX is a transient intermediate (e.g. generated on
// the fly from a single-slide JSON) whose own content hash is not a stable
// identity for the upstream design.
//
// The cache directory layout matches RenderSlideOpts (one subdirectory per
// key+density), so invalidation via InvalidateCache also clears these entries.
func RenderSlideWithCacheKey(pptxPath string, slideIndex, density int, force bool, key string) (*SlideImage, error) {
	return RenderSlideWithCacheKeyContext(context.Background(), pptxPath, slideIndex, density, force, key)
}

// RenderSlideWithCacheKeyContext is the cancellable keyed-cache variant.
func RenderSlideWithCacheKeyContext(ctx context.Context, pptxPath string, slideIndex, density int, force bool, key string) (*SlideImage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Keep the cache inside its age/size bound (go-slide-creator-dpys).
	maybeSweepCache()
	if key == "" {
		return nil, fmt.Errorf("cache key is required")
	}
	if err := CheckDependencies(); err != nil {
		return nil, err
	}

	fullKey := cacheKey(key, density)
	var pngs []string

	if !force {
		pngs = getCachedPNGs(fullKey)
	}

	if pngs == nil {
		tmpDir, err := os.MkdirTemp("", "render-slide-keyed-*")
		if err != nil {
			return nil, fmt.Errorf("create temp dir: %w", err)
		}
		defer os.RemoveAll(tmpDir)

		pdfPath, err := pptxToPDF(ctx, pptxPath, tmpDir)
		if err != nil {
			return nil, err
		}

		pngs, err = pdfToPNGs(ctx, pdfPath, tmpDir, density)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		// A slide rendered under a caller's key is the same picture as that
		// slide rendered from any deck (go-slide-creator-6ffgv): a preview of
		// a recipe and the deck rendered from it share one image.
		stabilizeSlidePNGs(pptxPath, pngs, density, force)
		storeCachePNGs(fullKey, pngs)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	if slideIndex < 0 || slideIndex >= len(pngs) {
		return nil, fmt.Errorf("slide_index %d out of range (deck has %d slides)", slideIndex, len(pngs))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	img, err := buildSlideImage(slideIndex, pngs[slideIndex], key)
	if err != nil {
		return nil, fmt.Errorf("read rendered slide: %w", err)
	}
	return img, nil
}

// LookupCachedSlide returns the cached PNG for the given key+density+index
// without invoking the renderer. Returns nil if no cached entry exists.
// This is the fast path for callers that want to avoid generating the
// intermediate PPTX when a prior render is still cached.
func LookupCachedSlide(key string, slideIndex, density int) *SlideImage {
	if key == "" {
		return nil
	}
	pngs := getCachedPNGs(cacheKey(key, density))
	if pngs == nil || slideIndex < 0 || slideIndex >= len(pngs) {
		return nil
	}
	img, err := buildSlideImage(slideIndex, pngs[slideIndex], key)
	if err != nil {
		return nil
	}
	return img
}

// RenderDeckOpts renders all slides with an option to bypass the cache.
// When force is true, the conversion is re-executed even if a cached result exists.
func RenderDeckOpts(pptxPath string, density, maxSlides int, force bool) (*DeckResult, error) {
	return RenderDeckOptsContext(context.Background(), pptxPath, density, maxSlides, force)
}

// RenderDeckOptsContext cancels conversion and per-slide image assembly.
func RenderDeckOptsContext(ctx context.Context, pptxPath string, density, maxSlides int, force bool, progress ...func(done, total int)) (*DeckResult, error) {
	pngs, hash, cleanup, err := deckPNGsContext(ctx, pptxPath, density, force)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	result := &DeckResult{SlideCount: len(pngs)}
	limit := len(pngs)
	if maxSlides > 0 && maxSlides < limit {
		limit = maxSlides
		result.Truncated = true
	}

	for i := 0; i < limit; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result.Slides = append(result.Slides, slideImageOrError(i, pngs[i], hash))
		if len(progress) > 0 && progress[0] != nil {
			progress[0](i+1, limit)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// RenderDeckIndices renders only the named 0-based slides, for the repair loop
// (go-slide-creator-2018): re-inspecting one changed slide must not pull every
// thumbnail back. The deck is converted once either way — the saving is in what
// crosses the wire.
//
// Indices are de-duplicated and returned in ascending order regardless of the
// order asked for, so the images line up with Selected. An index outside the
// deck is an IndexRangeError rather than a silent omission: an agent that
// asked to look at slide 9 must not be told it looked at slide 9.
func RenderDeckIndices(pptxPath string, density int, indices []int, force bool) (*DeckResult, error) {
	return RenderDeckIndicesContext(context.Background(), pptxPath, density, indices, force)
}

// RenderDeckIndicesContext cancels conversion and selected image assembly.
func RenderDeckIndicesContext(ctx context.Context, pptxPath string, density int, indices []int, force bool, progress ...func(done, total int)) (*DeckResult, error) {
	// Keep the cache inside its age/size bound (go-slide-creator-dpys).
	maybeSweepCache()
	pngs, hash, cleanup, err := deckPNGsContext(ctx, pptxPath, density, force)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	wanted := make([]int, 0, len(indices))
	seen := make(map[int]bool, len(indices))
	var bad []int
	for _, idx := range indices {
		if seen[idx] {
			continue
		}
		seen[idx] = true
		if idx < 0 || idx >= len(pngs) {
			bad = append(bad, idx)
			continue
		}
		wanted = append(wanted, idx)
	}
	if len(bad) > 0 {
		sort.Ints(bad)
		return nil, &IndexRangeError{Indices: bad, SlideCount: len(pngs)}
	}
	sort.Ints(wanted)

	result := &DeckResult{SlideCount: len(pngs), Selected: wanted}
	for _, idx := range wanted {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result.Slides = append(result.Slides, slideImageOrError(idx, pngs[idx], hash))
		if len(progress) > 0 && progress[0] != nil {
			progress[0](len(result.Slides), len(wanted))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// IndexRangeError reports slide indices a deck does not have, together with how
// many it does, so the caller can say both in one message.
type IndexRangeError struct {
	Indices    []int
	SlideCount int
}

func (e *IndexRangeError) Error() string {
	return fmt.Sprintf("slide indices %v are outside the deck: it has %d slides (0-%d)",
		e.Indices, e.SlideCount, e.SlideCount-1)
}

// slideImageOrError builds one slide's image, recording a per-slide error rather
// than failing the whole render: one unreadable thumbnail should not cost the
// caller the other fourteen.
func slideImageOrError(index int, png, hash string) SlideImage {
	img, err := buildSlideImage(index, png, hash)
	if err != nil {
		return SlideImage{Index: index, SizeErr: err.Error()}
	}
	return *img
}

// DeckPNGs renders every slide of a deck to PNG files on disk and returns
// their paths in slide order, together with a cleanup to call when the caller
// is done reading them.
//
// It is the one entry point for "I need the pixels of this deck as files": it
// resolves libreoffice OR soffice, rasterises with ImageMagick, and carries the
// timeouts, private LibreOffice profile and cache the render path already has.
// Tools that shelled out to their own hardcoded binaries were dead on any
// machine that names them differently — audit_palette required a binary
// literally called "libreoffice" plus pdftoppm, so it failed on every
// Homebrew macOS box while every other render tool worked
// (go-slide-creator-rdql).
func DeckPNGs(pptxPath string, density int, force bool) (pngs []string, cleanup func(), err error) {
	paths, _, cleanup, err := deckPNGs(pptxPath, density, force)
	return paths, cleanup, err
}

// deckPNGs converts a deck to one PNG per slide, through the cache, and returns
// them with the PPTX content hash they were rendered from plus a cleanup the
// caller must run once it has read the files: on a cache miss the PNGs live in a
// temp directory, and deleting it before the caller reads them would turn every
// slide into "rendered image bytes unavailable".
func deckPNGs(pptxPath string, density int, force bool) (pngs []string, hash string, cleanup func(), err error) {
	return deckPNGsContext(context.Background(), pptxPath, density, force)
}

func deckPNGsContext(ctx context.Context, pptxPath string, density int, force bool) ([]string, string, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, "", nil, err
	}
	if err := CheckDependencies(); err != nil {
		return nil, "", nil, err
	}

	tmpDir, err := os.MkdirTemp("", "render-deck-*")
	if err != nil {
		return nil, "", nil, fmt.Errorf("create temp dir: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	pngs, hash, err := renderDeckSnapshot(ctx, pptxPath, tmpDir, density, force)
	if err != nil {
		cleanup()
		return nil, "", nil, err
	}
	return pngs, hash, cleanup, nil
}

// renderDeckSnapshot takes one copy of the source so the converter, cache
// identity and slide fingerprints use the same bytes even if the path changes.
func renderDeckSnapshot(ctx context.Context, pptxPath, tmpDir string, density int, force bool) ([]string, string, error) {
	snapshot := filepath.Join(tmpDir, filepath.Base(pptxPath))
	hash, err := snapshotPPTX(ctx, pptxPath, snapshot)
	if err != nil {
		return nil, "", fmt.Errorf("snapshot pptx: %w", err)
	}
	key := cacheKey(hash, density)
	var pngs []string
	if !force {
		pngs = getCachedPNGs(key)
	}
	if pngs == nil {
		pdfPath, err := pptxToPDF(ctx, snapshot, tmpDir)
		if err != nil {
			return nil, "", err
		}
		pngs, err = pdfToPNGs(ctx, pdfPath, tmpDir, density)
		if err != nil {
			return nil, "", err
		}
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		stabilizeSlidePNGs(snapshot, pngs, density, force)
		storeCachePNGs(key, pngs)
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	return pngs, hash, nil
}

func snapshotPPTX(ctx context.Context, source, snapshot string) (string, error) {
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(snapshot, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, hash), snapshotReader{ctx: ctx, Reader: in})
	closeErr := out.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

type snapshotReader struct {
	ctx context.Context
	io.Reader
}

func (r snapshotReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// InvalidateCache removes all cached render results.
func InvalidateCache() error {
	root := cacheDir()
	if os.IsNotExist(privateCacheDirectory(root, false)) {
		return nil
	}
	if err := privateCacheDirectory(root, false); err != nil {
		return err
	}
	return os.RemoveAll(root)
}

// CachedSlideHashes returns the pixel hashes (pixelhash.Sum, the same identity
// SlideImage.ContentHash carries) of every rendered slide this
// process has cached for one PPTX, keyed by 0-based slide index. A slide can map
// to several hashes — one per density the deck was rendered at — because the
// cache stores one directory per (source hash, density) pair.
//
// sourceHash is the PPTX file's sha256, the same identity RenderDeck/RenderSlide
// cache under. An unknown deck, a hash that is not 64 hex digits, or an empty
// cache all return an empty map: callers must treat "no cached render" as "not
// verifiable", never as "does not match".
//
// It exists so submit_visual_review can bind a reviewer's submitted image to the
// artifact's own pixels without invoking LibreOffice (go-slide-creator-jltp).
func CachedSlideHashes(sourceHash string) map[int][]string {
	out := map[int][]string{}
	if !isHexHash(sourceHash) {
		return out
	}
	if privateCacheDirectory(cacheDir(), false) != nil {
		return out
	}
	dirs, err := filepath.Glob(filepath.Join(cacheDir(), sourceHash+"-d*"))
	if err != nil {
		return out
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		pngs := getCachedPNGs(filepath.Base(dir))
		if len(pngs) == 0 {
			continue
		}
		sortPNGsByIndex(pngs)
		for _, png := range pngs {
			idx := pngIndexFromName(png)
			if idx < 0 {
				continue
			}
			data, rerr := os.ReadFile(png)
			if rerr != nil {
				continue
			}
			hash := pixelhash.Sum(data)
			if !slices.Contains(out[idx], hash) {
				out[idx] = append(out[idx], hash)
			}
		}
	}
	return out
}

// isHexHash reports whether s is a 64-character lowercase hex digest. It keeps a
// caller-supplied identity out of the glob pattern used to walk the cache.
func isHexHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
