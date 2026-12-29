package template

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Reader provides access to PPTX template files.
type Reader struct {
	path      string
	hash      string
	sidecars  MetadataSidecars
	zip       *zip.ReadCloser
	borrowed  bool // caller owns the ZIP; Close must not close it
	closed    bool
	tblStyles *tableStyleIndex    // lazy; created on first ResolveTableStyleID call
	canvas    *pptx.CanvasRescale // set when masters/layouts were rescaled to the slide

	// overlay holds parts that replace or extend the ZIP's (a synthesized
	// layout and its relationships); see WithOverlay.
	overlay map[string][]byte

	layoutMu  sync.Mutex
	layoutXML map[string]*parsedLayout // slide layout parts parsed once, by path
	bgArt     map[string]bgArtEntry    // picture-background art analysis, by media path
}

// BorrowOpenZIP provides template lookups against an already-open PPTX ZIP.
// The caller retains ownership of z and must keep it open while using Reader.
func BorrowOpenZIP(path string, z *zip.ReadCloser) *Reader {
	return &Reader{path: path, zip: z, borrowed: true, sidecars: ReadMetadataSidecars(path)}
}

// WithOverlay returns a reader over the same template with parts replaced or
// added: the synthesized layouts a generation run adds, so the profile reads
// their footers, artwork and placeholders like any other layout. The hash
// carries the overlay, so cached profiles never mix the two. The original
// reader keeps ownership of the ZIP; closing the returned reader is a no-op.
func (r *Reader) WithOverlay(parts map[string][]byte) *Reader {
	if r == nil || len(parts) == 0 {
		return r
	}
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	h.Write([]byte(r.hash))
	overlay := make(map[string][]byte, len(parts))
	for _, name := range names {
		clean, ok := safeZipName(name)
		if !ok {
			continue
		}
		overlay[clean] = parts[name]
		h.Write([]byte(clean))
		h.Write(parts[name])
	}
	return &Reader{path: r.path, hash: hex.EncodeToString(h.Sum(nil)), zip: r.zip, borrowed: true, overlay: overlay, sidecars: r.sidecars}
}

// notFoundError is OpenTemplate's error for a path with no file. It matches
// fs.ErrNotExist (errors.Is), so a caller can tell a missing template from a
// broken one by the error's type instead of its wording; the message is the
// one OpenTemplate has always returned.
type notFoundError struct{ path string }

func (e *notFoundError) Error() string        { return "template file not found: " + e.path }
func (e *notFoundError) Is(target error) bool { return target == fs.ErrNotExist }

// OpenTemplate opens a PPTX template file and validates its structure.
// Returns an error if the file doesn't exist, is not a valid ZIP, or lacks required PPTX structure.
func OpenTemplate(path string) (*Reader, error) {
	return openTemplate(path, true)
}

// openTemplate is OpenTemplate with the slide-size range guard optional:
// template-check opens with it off so it can report the bad size as a FAIL
// check instead of an open error.
func openTemplate(path string, guardSlideSize bool) (*Reader, error) {
	// Check file exists
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &notFoundError{path: path}
		}
		return nil, fmt.Errorf("cannot access template file: %w", err)
	}

	// Check it's a regular file
	if info.IsDir() {
		return nil, fmt.Errorf("template path is a directory, not a file: %s", path)
	}

	// Calculate file hash for cache invalidation
	hash, err := calculateFileHash(path)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate template hash: %w", err)
	}

	// A metadata sidecar changes what the template means: it is part of the
	// identity every cache keyed by this hash relies on.
	sidecars := ReadMetadataSidecars(path)
	hash = sidecars.TemplateHash(hash)

	if err := utils.CheckNotCompoundFile(path); err != nil {
		return nil, fmt.Errorf("invalid PPTX format: %w", err)
	}

	// Open as ZIP archive
	zipReader, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("invalid PPTX format (not a ZIP archive): %w", err)
	}
	if err := utils.CheckZipLimits(zipReader.File); err != nil {
		_ = zipReader.Close()
		return nil, fmt.Errorf("invalid PPTX: %w", err)
	}

	// UTF-16 XML parts are read as UTF-8, by the same conversion the generator
	// applies (go-slide-creator-y8zu0).
	if pptx.NeedsNormalizing(&zipReader.Reader) {
		data, err := pptx.NormalizePackage(&zipReader.Reader)
		_ = zipReader.Close()
		if err != nil {
			return nil, fmt.Errorf("invalid PPTX: %w", err)
		}
		if zipReader, err = pptx.OpenPackageBytes(data); err != nil {
			return nil, fmt.Errorf("invalid PPTX: %w", err)
		}
	}

	reader := &Reader{
		path:     path,
		hash:     hash,
		zip:      zipReader,
		sidecars: sidecars,
	}

	// Validate PPTX structure
	if err := reader.validateStructure(); err != nil {
		_ = zipReader.Close()
		return nil, err
	}
	if guardSlideSize {
		if err := reader.validateSlideSize(); err != nil {
			_ = zipReader.Close()
			return nil, err
		}
	}
	if err := reader.rescaleCanvas(); err != nil {
		_ = reader.zip.Close()
		return nil, err
	}

	return reader, nil
}

// CanvasRescale reports the rescale applied to the template's masters and
// layouts because they were drawn for a canvas far smaller than its slide size
// (go-slide-creator-mo1hc); nil when the layouts fill the slide.
func (r *Reader) CanvasRescale() *pptx.CanvasRescale { return r.canvas }

// rescaleCanvas swaps the reader's package for one whose masters and layouts
// are scaled to the slide size when they were drawn for a much smaller canvas.
// The generator opens the same template through the same rule, so analysis and
// output see one geometry.
func (r *Reader) rescaleCanvas() error {
	data, info, err := pptx.RescaleCanvasPackage(&r.zip.Reader)
	if err != nil {
		return fmt.Errorf("rescale template canvas: %w", err)
	}
	if data == nil {
		return nil
	}
	rescaled, err := pptx.OpenPackageBytes(data)
	if err != nil {
		return fmt.Errorf("rescale template canvas: %w", err)
	}
	_ = r.zip.Close()
	r.zip, r.canvas = rescaled, info
	return nil
}

// validateSlideSize refuses a template whose presentation.xml declares a
// p:sldSz outside the OOXML range (zero, negative, or beyond 51206400 EMU):
// the generator copies the size into every output deck and PowerPoint will not
// open such a presentation (go-slide-creator-0fqtf). A missing p:sldSz is left
// to template-check.
func (r *Reader) validateSlideSize() error {
	data, err := r.ReadFile("ppt/presentation.xml")
	if err != nil {
		return nil
	}
	var pres presentationSizeXML
	if xml.Unmarshal(data, &pres) != nil || pres.SlideSize == nil {
		return nil
	}
	w, h := pres.SlideSize.CX, pres.SlideSize.CY
	if slideSizeInRange(w) && slideSizeInRange(h) {
		return nil
	}
	return fmt.Errorf("invalid template: Slide size: p:sldSz cx=%d cy=%d; each must be %d..%d EMU", w, h, minSlideSizeEMU, maxSlideSizeEMU)
}

func slideSizeInRange(v int64) bool { return v >= minSlideSizeEMU && v <= maxSlideSizeEMU }

// validateStructure checks that the ZIP contains required PPTX files.
func (r *Reader) validateStructure() error {
	// Check for presentation.xml - the core PPTX file
	if !r.hasFile("ppt/presentation.xml") {
		return fmt.Errorf("corrupted template: missing ppt/presentation.xml")
	}

	// Check for at least one slide layout
	hasLayout := false
	for _, f := range r.zip.File {
		name, ok := safeZipName(f.Name)
		if !ok {
			continue
		}
		if matched, _ := filepath.Match("ppt/slideLayouts/slideLayout*.xml", name); matched {
			hasLayout = true
			break
		}
	}
	if !hasLayout {
		return fmt.Errorf("templates must have layouts: no slideLayout files found")
	}

	return nil
}

// hasFile checks if a file exists in the ZIP archive.
func (r *Reader) hasFile(name string) bool {
	safe, ok := safeZipName(name)
	if !ok {
		return false
	}
	if _, ok := r.overlay[safe]; ok {
		return true
	}
	for _, f := range r.zip.File {
		entryName, entryOK := safeZipName(f.Name)
		if !entryOK {
			continue
		}
		if entryName == safe {
			return true
		}
	}
	return false
}

// ReadFile reads a file from the ZIP archive.
func (r *Reader) ReadFile(name string) ([]byte, error) {
	safe, ok := safeZipName(name)
	if !ok {
		return nil, fmt.Errorf("unsafe file name: %q", name)
	}
	if data, ok := r.overlay[safe]; ok {
		return data, nil
	}
	for _, f := range r.zip.File {
		entryName, entryOK := safeZipName(f.Name)
		if !entryOK {
			continue
		}
		if entryName == safe {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open %s: %w", name, err)
			}
			defer func() { _ = rc.Close() }()

			data, err := utils.ReadZipEntryLimited(rc, name)
			if err != nil {
				return nil, fmt.Errorf("failed to read %s: %w", name, err)
			}
			if strings.HasSuffix(safe, ".xml") || strings.HasSuffix(safe, ".rels") {
				// An ISO Strict part reads as Transitional XML (go-slide-creator-mmwxx).
				data = pptx.TransitionalXML(data)
			}
			return data, nil
		}
	}
	return nil, fmt.Errorf("file not found in template: %s", name)
}

// safeZipName returns the entry name only if it is safe (no absolute path or
// ".." traversal). ZIP entries always use forward slashes per the PKZIP spec.
func safeZipName(name string) (string, bool) {
	clean := path.Clean(name)
	if path.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", false
	}
	return clean, true
}

// ListFiles returns all file names in the ZIP archive matching the pattern.
// Pattern uses filepath.Match syntax (e.g., "ppt/slideLayouts/*.xml").
// Entries whose names contain path-traversal sequences are silently skipped.
func (r *Reader) ListFiles(pattern string) ([]string, error) {
	var matches []string
	seen := make(map[string]bool)
	for _, f := range r.zip.File {
		name, ok := safeZipName(f.Name)
		if !ok {
			continue
		}
		matched, err := filepath.Match(pattern, name)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern %s: %w", pattern, err)
		}
		if matched && !seen[name] {
			seen[name] = true
			matches = append(matches, name)
		}
	}
	var added []string
	for name := range r.overlay {
		if matched, err := filepath.Match(pattern, name); err == nil && matched && !seen[name] {
			added = append(added, name)
		}
	}
	sort.Strings(added)
	return append(matches, added...), nil
}

// Path returns the template file path.
func (r *Reader) Path() string {
	return r.path
}

// Hash returns the SHA256 hash of the template file.
func (r *Reader) Hash() string {
	return r.hash
}

// TableStyles returns all table style entries declared in the template's
// ppt/tableStyles.xml.  Returns an empty (non-nil) slice when the template
// has no styles or the XML is missing/malformed.
func (r *Reader) TableStyles() []TableStyleEntry {
	if r.tblStyles == nil {
		r.tblStyles = newTableStyleIndex(r)
	}
	return r.tblStyles.all()
}

// Close closes the ZIP reader and releases resources.
// Multiple calls to Close are safe and will not return an error.
func (r *Reader) Close() error {
	if r.closed || r.zip == nil {
		return nil
	}
	r.closed = true
	if r.borrowed {
		return nil
	}
	return r.zip.Close()
}

// calculateFileHash computes the SHA256 hash of a file.
func calculateFileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// parsedLayout is one slide layout part read and unmarshalled once.
type parsedLayout struct {
	data     []byte
	layout   slideLayoutXML
	readErr  error
	parseErr error
}

// parsedLayoutPart returns the layout part at name, read and unmarshalled on
// first use and shared afterwards, so ParseLayouts and ExtractPlaceholderStyle
// parse each layout once per Reader. The result is read-only: callers that
// rewrite shapes (the normalizer renames and injects placeholder types) parse
// their own copy.
func (r *Reader) parsedLayoutPart(name string) *parsedLayout {
	r.layoutMu.Lock()
	defer r.layoutMu.Unlock()
	if p, ok := r.layoutXML[name]; ok {
		return p
	}
	p := &parsedLayout{}
	if p.data, p.readErr = r.ReadFile(name); p.readErr == nil {
		p.parseErr = xml.Unmarshal(p.data, &p.layout)
	}
	if r.layoutXML == nil {
		r.layoutXML = map[string]*parsedLayout{}
	}
	r.layoutXML[name] = p
	return p
}
