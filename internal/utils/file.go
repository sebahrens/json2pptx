// Package utils provides shared utility functions used across the application.
package utils

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

// MaxZipEntrySize is the maximum decompressed size allowed for a single ZIP entry.
// 100 MB is generous for any PPTX XML part (typical slide XML is <50 KB).
const MaxZipEntrySize = 100 << 20 // 100 MB

// MaxZipTotalSize caps the summed declared uncompressed size of every entry
// in a user-supplied PPTX/template archive (zip-bomb guard).
const MaxZipTotalSize = 256 << 20 // 256 MB

// maxZipEntryRatio is the largest uncompressed:compressed ratio accepted for
// an entry larger than zipRatioMinSize. Real OOXML parts compress ~5-30x;
// DEFLATE tops out near 1030x, which is what a bomb uses.
const (
	maxZipEntryRatio = 200
	zipRatioMinSize  = 10 << 20 // 10 MB
)

// CheckZipLimits rejects a ZIP archive whose entries would decompress past
// MaxZipEntrySize each or MaxZipTotalSize in total, or whose large entries
// have a bomb-like compression ratio. archive/zip refuses to read past an
// entry's declared UncompressedSize64, so the declared sizes are binding.
func CheckZipLimits(files []*zip.File) error {
	var total uint64
	for _, f := range files {
		size := f.UncompressedSize64
		if size > MaxZipEntrySize {
			return fmt.Errorf("ZIP entry %s: uncompressed size %d exceeds %d byte limit", f.Name, size, MaxZipEntrySize)
		}
		if size > zipRatioMinSize && size > f.CompressedSize64*maxZipEntryRatio {
			return fmt.Errorf("ZIP entry %s: compression ratio exceeds %d:1 (possible zip bomb)", f.Name, maxZipEntryRatio)
		}
		total += size
		if total > MaxZipTotalSize {
			return fmt.Errorf("ZIP archive: total uncompressed size exceeds %d byte limit", MaxZipTotalSize)
		}
	}
	return nil
}

// MaxZipOutputTotalSize caps the summed declared uncompressed size of a deck
// this tool generated. It is larger than MaxZipTotalSize because a deck holds
// the template (itself capped at MaxZipTotalSize) plus the author's images.
const MaxZipOutputTotalSize = 1 << 30 // 1 GiB

// CheckZipOutputLimits is CheckZipLimits for an archive the generator itself
// wrote: every entry still obeys MaxZipEntrySize and the ratio guard, but the
// total is judged against MaxZipOutputTotalSize, so a deck is not written and
// then rejected for the template and images it was asked to carry
// (go-slide-creator-2o5sa).
func CheckZipOutputLimits(files []*zip.File) error {
	var total uint64
	for _, f := range files {
		size := f.UncompressedSize64
		if size > MaxZipEntrySize {
			return fmt.Errorf("ZIP entry %s: uncompressed size %d exceeds %d byte limit", f.Name, size, MaxZipEntrySize)
		}
		if size > zipRatioMinSize && size > f.CompressedSize64*maxZipEntryRatio {
			return fmt.Errorf("ZIP entry %s: compression ratio exceeds %d:1 (possible zip bomb)", f.Name, maxZipEntryRatio)
		}
		total += size
		if total > MaxZipOutputTotalSize {
			return fmt.Errorf("ZIP archive: total uncompressed size exceeds %d byte limit", MaxZipOutputTotalSize)
		}
	}
	return nil
}

// ReadZipEntryLimited reads up to MaxZipEntrySize bytes from r and returns an
// error, rather than silently truncating, when the entry is larger.
func ReadZipEntryLimited(r io.Reader, name string) ([]byte, error) {
	return readLimited(r, name)
}

// DeterministicTimestamp is the fixed modification time used for all ZIP entries
// to ensure byte-identical output across runs. Matches internal/pptx convention.
var DeterministicTimestamp = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// ZipCreateDeterministic creates a new entry in the ZIP writer with a fixed timestamp.
// This replaces zip.Writer.Create() which uses time.Now() and breaks determinism.
func ZipCreateDeterministic(w *zip.Writer, name string) (io.Writer, error) {
	header := &zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: DeterministicTimestamp,
	}
	return w.CreateHeader(header)
}

// readLimited reads up to MaxZipEntrySize bytes from r and returns an error if the
// entry exceeds the limit. This prevents zip bomb attacks.
func readLimited(r io.Reader, name string) ([]byte, error) {
	lr := io.LimitReader(r, MaxZipEntrySize+1)
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxZipEntrySize {
		return nil, fmt.Errorf("ZIP entry %s exceeds %d byte limit", name, MaxZipEntrySize)
	}
	return data, nil
}

// rawCopyThreshold is the compressed size from which CopyZipFile copies an
// entry's compressed bytes verbatim instead of decompressing and deflating it
// again. Large parts are media, which are already compressed: re-deflating
// 80 MB of JPEG cost a second of CPU for no gain (go-slide-creator-2o5sa). Below it entries are recompressed so a deck's
// bytes do not depend on how the template's author compressed its XML.
const rawCopyThreshold = 1 << 20 // 1 MiB

// CopyZipFile copies a file from one ZIP to another.
// It preserves the file name and uses a deterministic timestamp. Entries of
// rawCopyThreshold or more keep their compressed bytes (deterministic: the
// output depends only on the template).
func CopyZipFile(w *zip.Writer, f *zip.File) error {
	if f.CompressedSize64 >= rawCopyThreshold && (f.Method == zip.Deflate || f.Method == zip.Store) {
		return copyZipFileRaw(w, f)
	}
	fw, err := ZipCreateDeterministic(w, f.Name)
	if err != nil {
		return err
	}

	fr, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = fr.Close() }()

	_, err = io.Copy(fw, io.LimitReader(fr, MaxZipEntrySize))
	return err
}

// copyZipFileRaw writes f's compressed bytes unchanged under a deterministic
// header.
func copyZipFileRaw(w *zip.Writer, f *zip.File) error {
	rc, err := f.OpenRaw()
	if err != nil {
		return err
	}
	// CreateRaw, unlike CreateHeader, does not derive the DOS date/time and the
	// extended-timestamp field from Modified, so they are set here to the
	// values CreateHeader gives every other entry.
	ts := DeterministicTimestamp.UTC()
	dosDate := uint16((ts.Year()-1980)<<9 | int(ts.Month())<<5 | ts.Day()) //nolint:gosec // fixed 2000-01-01 value
	dosTime := uint16(ts.Hour()<<11 | ts.Minute()<<5 | ts.Second()/2)      //nolint:gosec // fixed 2000-01-01 value
	extra := binary.LittleEndian.AppendUint16(nil, 0x5455)                 // extended timestamp
	extra = binary.LittleEndian.AppendUint16(extra, 5)
	extra = append(extra, 1)                                           // modification time present
	extra = binary.LittleEndian.AppendUint32(extra, uint32(ts.Unix())) //nolint:gosec // fixed 2000-01-01 value
	fw, err := w.CreateRaw(&zip.FileHeader{
		Name:               f.Name,
		Method:             f.Method,
		Modified:           ts,
		ModifiedDate:       dosDate,
		ModifiedTime:       dosTime,
		Extra:              extra,
		CRC32:              f.CRC32,
		CompressedSize64:   f.CompressedSize64,
		UncompressedSize64: f.UncompressedSize64,
	})
	if err != nil {
		return err
	}
	_, err = io.Copy(fw, rc)
	return err
}

// ZipIndex provides O(1) filename lookups over a zip.Reader.
// Build once with BuildZipIndex, then use ReadFileFromZipIndex for repeated lookups.
type ZipIndex map[string]*zip.File

// BuildZipIndex builds a filename-to-File map for O(1) lookups.
func BuildZipIndex(r *zip.Reader) ZipIndex {
	idx := make(ZipIndex, len(r.File))
	for _, f := range r.File {
		idx[f.Name] = f
	}
	return idx
}

// ReadFileFromZipIndex reads a file by name using a pre-built index.
func ReadFileFromZipIndex(idx ZipIndex, name string) ([]byte, error) {
	f, ok := idx[name]
	if !ok {
		return nil, fmt.Errorf("file not found in ZIP: %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return readLimited(rc, name)
}

// ReadFileFromZip reads a file by name from a ZIP reader.
// Returns the file contents as a byte slice, or an error if the file is not found.
// For repeated lookups on the same zip.Reader, prefer BuildZipIndex + ReadFileFromZipIndex.
func ReadFileFromZip(r *zip.Reader, name string) ([]byte, error) {
	for _, f := range r.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = rc.Close() }()
			return readLimited(rc, name)
		}
	}
	return nil, fmt.Errorf("file not found in ZIP: %s", name)
}
