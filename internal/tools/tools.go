// Package tools locates the external programs json2pptx drives: LibreOffice,
// ImageMagick, poppler's pdftoppm and the SVG rasterisers.
//
// Discovery used to be copied into four packages, each with its own candidate
// list and none with an override or a Windows location, so a tool that was
// installed but not on PATH (LibreOffice on Windows, Homebrew under a GUI-
// launched MCP server) was reported as missing. Every consumer now asks this
// package, which checks in order:
//
//  1. the tool's JSON2PPTX_* environment override (a set override that does not
//     resolve is an error, never silently ignored);
//  2. PATH, honouring PATHEXT on Windows;
//  3. per-OS well-known install locations.
//
// A failed lookup returns a *NotFoundError that lists everything searched.
package tools

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
)

// Tool names one external program.
type Tool string

// The programs json2pptx may drive.
const (
	Soffice  Tool = "soffice"      // LibreOffice (soffice / libreoffice)
	Magick   Tool = "magick"       // ImageMagick (magick, or v6 convert off Windows)
	Pdftoppm Tool = "pdftoppm"     // poppler PDF rasteriser
	Rsvg     Tool = "rsvg-convert" // librsvg SVG rasteriser
	Resvg    Tool = "resvg"        // resvg SVG rasteriser
	Inkscape Tool = "inkscape"     // SVG to EMF
)

// EnvVar is the environment variable that pins the executable for t.
func (t Tool) EnvVar() string {
	switch t {
	case Soffice:
		return "JSON2PPTX_SOFFICE"
	case Magick:
		return "JSON2PPTX_MAGICK"
	case Pdftoppm:
		return "JSON2PPTX_PDFTOPPM"
	case Rsvg:
		return "JSON2PPTX_RSVG"
	case Resvg:
		return "JSON2PPTX_RESVG"
	case Inkscape:
		return "JSON2PPTX_INKSCAPE"
	}
	return ""
}

// Description names the tool for a human, as in an install hint.
func (t Tool) Description() string {
	switch t {
	case Soffice:
		return "LibreOffice (soffice)"
	case Magick:
		return "ImageMagick (magick)"
	case Pdftoppm:
		return "poppler (pdftoppm)"
	case Rsvg:
		return "librsvg (rsvg-convert)"
	case Resvg:
		return "resvg"
	case Inkscape:
		return "Inkscape"
	}
	return string(t)
}

// NotFoundError reports a tool that no search step resolved.
type NotFoundError struct {
	Tool  Tool
	Tried []string // every location or lookup attempted, in order
	// Override is non-empty when the tool's environment variable was set but did
	// not resolve to an executable.
	Override string
}

func (e *NotFoundError) Error() string {
	if e.Override != "" {
		return fmt.Sprintf("%s: %s=%q is not an executable; unset it or point it at the program",
			e.Tool.Description(), e.Tool.EnvVar(), e.Override)
	}
	return fmt.Sprintf("%s not found (set %s to its path); searched: %s",
		e.Tool.Description(), e.Tool.EnvVar(), strings.Join(e.Tried, ", "))
}

// Finder resolves tools. The zero value uses the real environment; the fields
// exist so tests (and a Windows host faked on Linux) can substitute them.
type Finder struct {
	GOOS     string                         // default runtime.GOOS
	Getenv   func(string) string            // default os.Getenv
	LookPath func(string) (string, error)   // default exec.LookPath
	Glob     func(string) ([]string, error) // default filepath.Glob
	Exists   func(string) bool              // default: a regular file exists
	// NoWellKnown skips step 3 (tests that simulate an empty machine).
	NoWellKnown bool
}

// Default is the finder the package-level functions use.
var Default = &Finder{}

var wellKnownDisabled atomic.Bool

// SetWellKnown switches the per-OS well-known location search of the Default
// finder on or off and returns a function restoring the previous setting.
// Tests that simulate a machine without a tool call SetWellKnown(false): the
// developer's own /opt/homebrew would otherwise answer.
func SetWellKnown(enabled bool) (restore func()) {
	prev := wellKnownDisabled.Swap(!enabled)
	return func() { wellKnownDisabled.Store(prev) }
}

// Find resolves t with the Default finder.
func Find(t Tool) (string, error) { return Default.Find(t) }

func (f *Finder) goos() string {
	if f.GOOS != "" {
		return f.GOOS
	}
	return runtime.GOOS
}

func (f *Finder) getenv(k string) string {
	if f.Getenv != nil {
		return f.Getenv(k)
	}
	return os.Getenv(k)
}

func (f *Finder) lookPath(name string) (string, error) {
	if f.LookPath != nil {
		return f.LookPath(name)
	}
	return exec.LookPath(name)
}

func (f *Finder) glob(pattern string) []string {
	var (
		m   []string
		err error
	)
	if f.Glob != nil {
		m, err = f.Glob(pattern)
	} else {
		m, err = filepath.Glob(pattern)
	}
	if err != nil {
		return nil
	}
	// Newest versioned directory first (ImageMagick-7.1.2 before 7.1.1).
	sort.Sort(sort.Reverse(sort.StringSlice(m)))
	return m
}

func (f *Finder) exists(p string) bool {
	if f.Exists != nil {
		return f.Exists(p)
	}
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func (f *Finder) wellKnownOff() bool {
	return f.NoWellKnown || (f == Default && wellKnownDisabled.Load())
}

// Find resolves t: environment override, then PATH, then well-known locations.
func (f *Finder) Find(t Tool) (string, error) {
	var tried []string
	if v := strings.TrimSpace(f.getenv(t.EnvVar())); v != "" {
		if p, err := f.lookPath(v); err == nil {
			return p, nil
		}
		return "", &NotFoundError{Tool: t, Tried: []string{t.EnvVar() + "=" + v}, Override: v}
	}
	for _, name := range f.pathNames(t) {
		tried = append(tried, "PATH:"+name)
		if p, err := f.lookPath(name); err == nil && f.accept(t, name, p) {
			return p, nil
		}
	}
	if !f.wellKnownOff() {
		for _, pattern := range f.wellKnown(t) {
			tried = append(tried, pattern)
			for _, cand := range f.expand(pattern) {
				if p, err := f.lookPath(cand); err == nil {
					return p, nil
				}
			}
		}
	}
	return "", &NotFoundError{Tool: t, Tried: tried}
}

func (f *Finder) expand(pattern string) []string {
	if !strings.ContainsAny(pattern, "*?[") {
		return []string{pattern}
	}
	return f.glob(pattern)
}

// pathNames lists the executable names to try on PATH, in order.
func (f *Finder) pathNames(t Tool) []string {
	switch t {
	case Soffice:
		if f.goos() == "windows" {
			return []string{"soffice"}
		}
		return []string{"libreoffice", "soffice"}
	case Magick:
		// A bare "convert" on Windows is the FAT-to-NTFS disk converter in
		// System32, never ImageMagick, unless it sits beside magick/identify
		// (checked in accept).
		return []string{"magick", "convert"}
	}
	return []string{string(t)}
}

// accept vets a PATH hit. Only Windows' "convert" needs it.
func (f *Finder) accept(t Tool, name, found string) bool {
	if t != Magick || name != "convert" || f.goos() != "windows" {
		return true
	}
	dir := f.dir(found)
	for _, sibling := range []string{"magick.exe", "identify.exe"} {
		if f.exists(f.join(f.goos(), dir, sibling)) {
			return true
		}
	}
	return false
}

// dir is filepath.Dir for the finder's OS.
func (f *Finder) dir(p string) string {
	if f.goos() == "windows" {
		if i := strings.LastIndexAny(p, `\/`); i >= 0 {
			return p[:i]
		}
		return "."
	}
	return filepath.Dir(p)
}

// join builds a path with the separator of goos, so a Windows layout can be
// computed (and tested) on any host; on the host's own OS it is filepath.Join.
func (f *Finder) join(goos string, parts ...string) string {
	if goos == runtime.GOOS {
		return filepath.Join(parts...)
	}
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	var kept []string
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i > 0 {
			p = strings.Trim(p, `/\`)
		} else {
			p = strings.TrimRight(p, `/\`)
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, sep)
}

// ErrNoRasterizer is wrapped by PDFRasterizer when neither pdftoppm nor
// ImageMagick resolves.
var ErrNoRasterizer = errors.New("no PDF rasterizer found: install poppler (pdftoppm) or ImageMagick")

// RasterKind says which program PDFRasterizer found.
type RasterKind int

// PDF rasteriser kinds, in preference order.
const (
	RasterPdftoppm RasterKind = iota // poppler: needs no Ghostscript
	RasterMagick                     // ImageMagick 7
	RasterConvert                    // ImageMagick 6
)

// PopplerRenderer returns the program that turns PDF pages into pictures for a
// resolved pdftoppm: the pdftocairo installed beside it, else pdftoppm itself.
// pdftoppm's Splash backend cuts the tops off glyphs in small text of
// LibreOffice's subset fonts, so a sound slide renders with clipped cells
// (go-slide-creator-clw2z); pdftocairo takes the same -r / -png / -jpeg
// arguments and draws them whole.
func PopplerRenderer(pdftoppm string) string {
	dir, name := filepath.Split(pdftoppm)
	if !strings.HasPrefix(name, "pdftoppm") {
		return pdftoppm
	}
	cairo := dir + "pdftocairo" + strings.TrimPrefix(name, "pdftoppm")
	if info, err := os.Stat(cairo); err != nil || info.IsDir() {
		return pdftoppm
	}
	return cairo
}

// PDFRasterizer resolves the PDF rasteriser: pdftoppm first (ImageMagick's PDF
// delegate needs Ghostscript, often absent on macOS and Windows), then magick,
// then convert.
func (f *Finder) PDFRasterizer() (string, RasterKind, error) {
	p, err := f.Find(Pdftoppm)
	if err == nil {
		return p, RasterPdftoppm, nil
	}
	if isOverride(err) {
		return "", 0, err
	}
	p, err = f.Find(Magick)
	if err != nil {
		return "", 0, fmt.Errorf("%w (%v)", ErrNoRasterizer, err)
	}
	if IsConvert(p) {
		return p, RasterConvert, nil
	}
	return p, RasterMagick, nil
}

func isOverride(err error) bool {
	var nf *NotFoundError
	return errors.As(err, &nf) && nf.Override != ""
}

// PDFRasterizer resolves the PDF rasteriser with the Default finder.
func PDFRasterizer() (string, RasterKind, error) { return Default.PDFRasterizer() }

// IsConvert reports whether an ImageMagick path names the v6 "convert" entry
// point rather than "magick".
func IsConvert(path string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(path, `\`, "/")))
	return strings.TrimSuffix(base, ".exe") == "convert"
}
