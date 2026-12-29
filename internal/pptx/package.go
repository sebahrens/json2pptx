// This file implements the OPC (Open Packaging Convention) layer for PPTX files.
// PPTX files are ZIP archives with specific structure and relationships.

package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"slices"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// Package represents an open PPTX package (OPC archive).
// It provides read access to parts and supports modifications.
type Package struct {
	reader  *zip.Reader
	entries map[string]*zip.File // path -> entry for O(1) lookup
	dupes   []string             // entry names that appear more than once, sorted

	// Modifications tracked for write
	modified map[string][]byte // path -> new content
	added    map[string][]byte // path -> content (new files)
	deleted  map[string]bool   // paths to exclude from output
}

// Open opens a PPTX package from an io.ReaderAt with known size.
// This allows reading from any source (file, memory, network) without
// requiring a file path.
func Open(r io.ReaderAt, size int64) (*Package, error) {
	return openWithLimits(r, size, utils.CheckZipLimits)
}

// openWithLimits opens a package, judging its archive by check.
func openWithLimits(r io.ReaderAt, size int64, check func([]*zip.File) error) (*Package, error) {
	if utils.IsCompoundFile(r) {
		return nil, utils.ErrCompoundFile
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("failed to open ZIP: %w", err)
	}
	if err := check(zr.File); err != nil {
		return nil, err
	}

	pkg := &Package{
		reader:   zr,
		entries:  make(map[string]*zip.File),
		modified: make(map[string][]byte),
		added:    make(map[string][]byte),
		deleted:  make(map[string]bool),
	}

	for _, f := range zr.File {
		if _, dup := pkg.entries[f.Name]; dup && !slices.Contains(pkg.dupes, f.Name) {
			pkg.dupes = append(pkg.dupes, f.Name)
		}
		pkg.entries[f.Name] = f
	}
	slices.Sort(pkg.dupes)

	return pkg, nil
}

// OpenFile opens a PPTX package from a file path.
// Convenience wrapper around Open for file-based access.
func OpenFile(path string) (*Package, io.Closer, error) {
	f, err := newFileReaderAt(path)
	if err != nil {
		return nil, nil, err
	}

	pkg, err := Open(f, f.size)
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}

	return pkg, f, nil
}

// OpenOutputFile opens a deck this tool generated, reading parts from disk on
// demand rather than loading the archive. It applies the output size policy
// (utils.CheckZipOutputLimits), not the stricter one for untrusted input. The
// caller closes the returned Closer when done with the package.
func OpenOutputFile(path string) (*Package, io.Closer, error) {
	f, err := newFileReaderAt(path)
	if err != nil {
		return nil, nil, err
	}
	pkg, err := openWithLimits(f, f.size, utils.CheckZipOutputLimits)
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return pkg, f, nil
}

// fileReaderAt wraps os.File to implement io.ReaderAt with size.
type fileReaderAt struct {
	file readerAtFile
	size int64
}

// readerAtFile is an interface matching os.File methods we need.
type readerAtFile interface {
	io.ReaderAt
	io.Closer
	Stat() (fileInfo, error)
}

// fileInfo matches os.FileInfo.Size() method.
type fileInfo interface {
	Size() int64
}

// newFileReaderAt opens a file and returns a fileReaderAt.
func newFileReaderAt(path string) (*fileReaderAt, error) {
	return newFileReaderAtWithOpener(path, defaultFileOpener)
}

// fileOpener is a function type for opening files (allows testing).
type fileOpener func(path string) (readerAtFile, error)

// defaultFileOpener uses os.Open.
var defaultFileOpener fileOpener = func(path string) (readerAtFile, error) {
	return openOSFile(path)
}

// newFileReaderAtWithOpener opens a file using the provided opener.
func newFileReaderAtWithOpener(path string, opener fileOpener) (*fileReaderAt, error) {
	f, err := opener(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	return &fileReaderAt{file: f, size: info.Size()}, nil
}

func (f *fileReaderAt) ReadAt(p []byte, off int64) (int, error) {
	return f.file.ReadAt(p, off)
}

func (f *fileReaderAt) Close() error {
	return f.file.Close()
}

// Entries returns all part paths in the package.
func (p *Package) Entries() []string {
	paths := make([]string, 0, len(p.entries))
	for path := range p.entries {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// DuplicateEntries returns the ZIP entry names that occur more than once in
// the archive, sorted. Entries is a map, so duplicates are otherwise invisible.
func (p *Package) DuplicateEntries() []string {
	return p.dupes
}

// HasEntry checks if a part exists in the package.
func (p *Package) HasEntry(path string) bool {
	_, ok := p.entries[path]
	return ok
}

// ReadEntry reads the content of a part by path.
// Returns the modified content if the part has been modified.
func (p *Package) ReadEntry(path string) ([]byte, error) {
	// Check for modified content first
	if content, ok := p.modified[path]; ok {
		return content, nil
	}

	// Check for added content
	if content, ok := p.added[path]; ok {
		return content, nil
	}

	// Read from original ZIP
	entry, ok := p.entries[path]
	if !ok {
		return nil, fmt.Errorf("part not found: %s", path)
	}

	rc, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open part %s: %w", path, err)
	}
	defer func() { _ = rc.Close() }()

	data, err := utils.ReadZipEntryLimited(rc, path)
	if err == nil && utils.IsXMLPartName(path) {
		data = utils.DecodeXMLPart(data)
	}
	return data, err
}

// OpenFromBytes opens a PPTX package from a byte slice.
// Convenience wrapper for in-memory operations.
func OpenFromBytes(data []byte) (*Package, error) {
	r := bytes.NewReader(data)
	return Open(r, int64(len(data)))
}
