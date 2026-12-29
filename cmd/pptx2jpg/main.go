// Package main provides PPTX to JPG conversion using LibreOffice and a PDF
// rasterizer (pdftoppm from poppler, else ImageMagick). It is used for visual
// QA: converting generated slides to images for inspection.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/libreoffice"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/tools"
)

// CommandRunner executes shell commands. This interface allows for mocking in tests.
type CommandRunner interface {
	Run(name string, args ...string) error
}

// RealCommandRunner runs actual shell commands.
type RealCommandRunner struct {
	Stdout         io.Writer
	Stderr         io.Writer
	timeoutContext func(time.Duration) (context.Context, context.CancelFunc)
}

func (r *RealCommandRunner) newTimeoutContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	if r.timeoutContext != nil {
		return r.timeoutContext(timeout)
	}
	return context.WithTimeout(context.Background(), timeout)
}

// Kept separate from the mocked CommandRunner contract so tests can use a
// short deadline without changing every test double.
var pptx2jpgLibreOfficeTimeout = 90 * time.Second
var pptx2jpgRasterizerTimeout = 120 * time.Second

func isLibreOfficeCommand(name string) bool {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
	return base == "libreoffice" || base == "soffice"
}

func isRasterizerCommand(name string) bool {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
	return base == "pdftoppm" || base == "pdftocairo" || base == "magick" || base == "convert"
}

// Run executes the command with the given name and arguments.
func (r *RealCommandRunner) Run(name string, args ...string) error {
	if isLibreOfficeCommand(name) {
		ctx, cancel := r.newTimeoutContext(pptx2jpgLibreOfficeTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // executable comes from the resolved LibreOffice toolchain
		cmd.Stdout, cmd.Stderr = r.Stdout, r.Stderr
		cmd.WaitDelay = 5 * time.Second
		err := render.RunGuardedLibreOffice(cmd)
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("LibreOffice timed out after %s: %w", pptx2jpgLibreOfficeTimeout, ctx.Err())
		}
		return err
	}
	if isRasterizerCommand(name) {
		ctx, cancel := r.newTimeoutContext(pptx2jpgRasterizerTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // executable comes from the resolved rasterizer toolchain
		cmd.Stdout, cmd.Stderr = r.Stdout, r.Stderr
		cmd.WaitDelay = 5 * time.Second
		err := render.RunGuardedProcess(cmd)
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("rasterizer %s timed out after %s: %w", filepath.Base(name), pptx2jpgRasterizerTimeout, ctx.Err())
		}
		return err
	}
	return fmt.Errorf("unsupported conversion executable %q", name)
}

// defaultRunner is the default command runner for production use.
var defaultRunner CommandRunner = &RealCommandRunner{
	Stdout: os.Stdout,
	Stderr: os.Stderr,
}

// lookPath resolves an executable name to a path. It is a variable so tests
// can simulate hosts with different toolchains installed.
var lookPath = exec.LookPath

// toolGOOS overrides the OS the tool finder searches well-known locations for;
// empty means the host's. Tests set it to simulate another OS.
var toolGOOS string

// rasterizer identifies the PDF->JPG tool that was found.
type rasterizer int

const (
	rasterPdftoppm rasterizer = iota // poppler pdftoppm (no Ghostscript needed)
	rasterMagick                     // ImageMagick 7 `magick`
	rasterConvert                    // ImageMagick 6 `convert`
)

// toolchain is the resolved set of external binaries used for conversion.
type toolchain struct {
	office     string
	raster     string
	rasterKind rasterizer
}

// resolveToolchain finds a LibreOffice binary and a PDF rasterizer through
// internal/tools: the JSON2PPTX_* overrides, PATH, then per-OS install
// locations. pdftoppm is preferred because ImageMagick's PDF delegate needs
// Ghostscript, which is frequently absent on macOS and Windows.
func resolveToolchain() (toolchain, error) {
	var tc toolchain
	finder := &tools.Finder{LookPath: lookPath, GOOS: toolGOOS}
	office, err := finder.Find(tools.Soffice)
	if err != nil {
		return tc, fmt.Errorf("LibreOffice not found; install LibreOffice or set %s: %w", tools.Soffice.EnvVar(), err)
	}
	tc.office = office
	raster, kind, err := finder.PDFRasterizer()
	if err != nil {
		return tc, err
	}
	tc.raster = raster
	switch kind {
	case tools.RasterPdftoppm:
		tc.rasterKind = rasterPdftoppm
	case tools.RasterMagick:
		tc.rasterKind = rasterMagick
	default:
		tc.rasterKind = rasterConvert
	}
	return tc, nil
}

// slideIndexFromName extracts the integer N from a filename matching
// "<base>-slide-N.jpg", the unpadded "%d" pattern ImageMagick emits. Returns -1
// when the name doesn't conform, which sorts non-conforming entries first.
func slideIndexFromName(path string) int {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	const marker = "-slide-"
	idx := strings.LastIndex(base, marker)
	if idx < 0 {
		return -1
	}
	n, err := strconv.Atoi(base[idx+len(marker):])
	if err != nil {
		return -1
	}
	return n
}

// sortSlideJPGs orders "<base>-slide-N.jpg" files by the numeric N rather than
// lexicographically. Because ImageMagick emits unpadded indices, a plain string
// sort places slide-10 before slide-2; numeric ordering keeps the listing in
// true slide order for decks with 10+ slides.
func sortSlideJPGs(files []string) {
	sort.Slice(files, func(i, j int) bool {
		return slideIndexFromName(files[i]) < slideIndexFromName(files[j])
	})
}

func main() {
	pptxPath := flag.String("input", "", "Path to PPTX file")
	outputDir := flag.String("output", "", "Output directory for JPG files")
	density := flag.Int("density", 150, "DPI for conversion (default 150)")
	flag.Parse()

	if *pptxPath == "" {
		fmt.Fprintln(os.Stderr, "Error: -input is required")
		os.Exit(1)
	}

	if *outputDir == "" {
		*outputDir = filepath.Dir(*pptxPath)
	}

	if err := convertPPTXToJPG(*pptxPath, *outputDir, *density); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Conversion complete")
}

// convertPPTXToJPG converts a PPTX file to JPG images using LibreOffice and ImageMagick.
// It uses the defaultRunner for command execution, which can be overridden in tests.
func convertPPTXToJPG(pptxPath, outputDir string, density int) error {
	return convertPPTXToJPGWithRunner(pptxPath, outputDir, density, defaultRunner)
}

// convertPPTXToJPGWithRunner converts a PPTX file to JPG images using the provided CommandRunner.
// This function is used internally and for testing.
func convertPPTXToJPGWithRunner(pptxPath, outputDir string, density int, runner CommandRunner) error {
	// Validate input file exists
	if _, err := os.Stat(pptxPath); os.IsNotExist(err) {
		return fmt.Errorf("input file does not exist: %s", pptxPath)
	}

	// Create output directory if needed
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Get base name without extension for output files
	baseName := strings.TrimSuffix(filepath.Base(pptxPath), filepath.Ext(pptxPath))
	pdfPath := filepath.Join(outputDir, baseName+".pdf")

	tc, err := resolveToolchain()
	if err != nil {
		return err
	}

	// Step 1: Convert PPTX to PDF using LibreOffice. A private user profile
	// keeps the headless run from silently no-op'ing when another soffice
	// instance (e.g. the desktop app or a parallel job) holds the default one.
	profileDir, err := os.MkdirTemp("", "pptx2jpg-lo-")
	if err != nil {
		return fmt.Errorf("failed to create LibreOffice profile dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(profileDir) }()

	fmt.Printf("Converting %s to PDF...\n", pptxPath)
	err = runner.Run(tc.office, append(libreoffice.ProfileArgs(profileDir),
		"--headless",
		"--convert-to", "pdf",
		"--outdir", outputDir,
		pptxPath,
	)...)
	if err != nil {
		return fmt.Errorf("LibreOffice conversion failed: %w (is LibreOffice installed?)", err)
	}

	// Verify PDF was created
	if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
		return fmt.Errorf("PDF was not created at expected path: %s", pdfPath)
	}

	// Step 2: Rasterize PDF pages to JPG. Images left by an earlier render of
	// a same-named deck would otherwise survive (and be reported) when the
	// deck shrinks (go-slide-creator-csclk.26).
	if err := removeSlideJPGs(outputDir, baseName); err != nil {
		return err
	}
	fmt.Printf("Converting PDF to JPG slides...\n")
	if err := rasterizePDF(runner, tc, pdfPath, outputDir, baseName, density); err != nil {
		return err
	}

	// List generated files
	files, err := filepath.Glob(filepath.Join(outputDir, baseName+"-slide-*.jpg"))
	if err != nil {
		return fmt.Errorf("failed to list output files: %w", err)
	}

	if len(files) == 0 {
		return fmt.Errorf("no JPG files were generated")
	}

	// Glob returns names in lexicographic order, which misorders the unpadded
	// "%d" indices (slide-10 before slide-2). Sort numerically so the listing
	// reflects true slide order.
	sortSlideJPGs(files)

	fmt.Printf("Generated %d slide images:\n", len(files))
	for _, f := range files {
		fmt.Printf("  - %s\n", filepath.Base(f))
	}

	// Optional: Clean up PDF
	// os.Remove(pdfPath)

	return nil
}

// rasterizePDF converts every PDF page to "<base>-slide-N.jpg" (unpadded N)
// in outputDir using the resolved rasterizer.
func rasterizePDF(runner CommandRunner, tc toolchain, pdfPath, outputDir, baseName string, density int) error {
	if tc.rasterKind == rasterPdftoppm {
		prefix := filepath.Join(outputDir, baseName+"-slide")
		if err := runner.Run(tools.PopplerRenderer(tc.raster),
			"-r", strconv.Itoa(density),
			"-jpeg", "-jpegopt", "quality=90",
			pdfPath, prefix,
		); err != nil {
			return fmt.Errorf("pdftoppm conversion failed: %w", err)
		}
		return normalizePdftoppmNames(outputDir, baseName)
	}

	jpgPattern := filepath.Join(outputDir, baseName+"-slide-%d.jpg")
	if err := runner.Run(tc.raster,
		"-density", strconv.Itoa(density),
		pdfPath,
		"-quality", "90",
		jpgPattern,
	); err != nil {
		return fmt.Errorf("ImageMagick conversion failed: %w (is ImageMagick installed? PDF input also needs Ghostscript)", err)
	}
	return nil
}

// removeSlideJPGs deletes existing "<base>-slide-N.jpg" images in outputDir
// so a re-render never mixes in stale slides from an earlier, longer deck.
func removeSlideJPGs(outputDir, baseName string) error {
	files, err := filepath.Glob(filepath.Join(outputDir, baseName+"-slide-*.jpg"))
	if err != nil {
		return fmt.Errorf("failed to list existing slide images: %w", err)
	}
	for _, f := range files {
		if slideIndexFromName(f) < 0 || !strings.HasPrefix(filepath.Base(f), baseName+"-slide-") {
			continue
		}
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to remove stale %s: %w", f, err)
		}
	}
	return nil
}

// normalizePdftoppmNames renames pdftoppm output ("<base>-slide-01.jpg",
// 1-based and zero-padded to the page-count width) to the unpadded, 0-based
// "<base>-slide-N.jpg" names ImageMagick produces, keeping the output
// contract identical regardless of which rasterizer ran: N is always the
// 0-based slide index.
func normalizePdftoppmNames(outputDir, baseName string) error {
	files, err := filepath.Glob(filepath.Join(outputDir, baseName+"-slide-*.jpg"))
	if err != nil {
		return fmt.Errorf("failed to list pdftoppm output: %w", err)
	}
	// Ascending order makes every rename target free: page k+1 moves to k
	// only after page k has already moved to k-1.
	sortSlideJPGs(files)
	for _, f := range files {
		n := slideIndexFromName(f)
		if n < 1 {
			continue
		}
		want := filepath.Join(outputDir, fmt.Sprintf("%s-slide-%d.jpg", baseName, n-1))
		if want == f {
			continue
		}
		if err := os.Rename(f, want); err != nil {
			return fmt.Errorf("failed to rename %s: %w", f, err)
		}
	}
	return nil
}
