package testutil

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// This file is the one family of zip-entry readers for tests that inspect a
// generated PPTX. Every helper fails the test itself, so call sites stay
// free of open / read / close error plumbing.

// SlidePath is the part name of slide n (1-based) in a PPTX.
func SlidePath(n int) string { return fmt.Sprintf("ppt/slides/slide%d.xml", n) }

// ReadZipEntry returns the bytes of the entry name in the zip at path; a
// missing entry fails the test.
func ReadZipEntry(t testing.TB, path, name string) []byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = zr.Close() }()
	return EntryBytes(t, &zr.Reader, name)
}

// ReadZipEntryString is ReadZipEntry as a string.
func ReadZipEntryString(t testing.TB, path, name string) string {
	t.Helper()
	return string(ReadZipEntry(t, path, name))
}

// SlideXML returns the XML of slide n (1-based) in the PPTX at path.
func SlideXML(t testing.TB, path string, n int) string {
	t.Helper()
	return string(ReadZipEntry(t, path, SlidePath(n)))
}

// ReadZipFiles returns every entry of the zip at path keyed by name; a
// duplicate entry name fails the test.
func ReadZipFiles(t testing.TB, path string) map[string][]byte {
	t.Helper()
	return ReadZipPrefix(t, path, "")
}

// ReadZipPrefix returns the entries of the zip at path whose name starts with
// prefix, keyed by name; a duplicate entry name fails the test.
func ReadZipPrefix(t testing.TB, path, prefix string) map[string][]byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = zr.Close() }()
	return entriesWithPrefix(t, &zr.Reader, prefix)
}

// OpenZipBytes opens an in-memory zip (a generated PPTX held as bytes).
func OpenZipBytes(t testing.TB, data []byte) *zip.Reader {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	return zr
}

// ReadZipBytesParts returns every entry of an in-memory zip as a string keyed
// by name.
func ReadZipBytesParts(t testing.TB, data []byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, b := range entriesWithPrefix(t, OpenZipBytes(t, data), "") {
		out[name] = string(b)
	}
	return out
}

// EntryBytes returns the bytes of the entry name in an open zip; a missing
// entry fails the test.
func EntryBytes(t testing.TB, zr *zip.Reader, name string) []byte {
	t.Helper()
	for _, f := range zr.File {
		if f.Name == name {
			return readFile(t, f)
		}
	}
	t.Fatalf("zip entry %q not found", name)
	return nil
}

// SlideXMLFrom returns the XML of slide n (1-based) in an open zip.
func SlideXMLFrom(t testing.TB, zr *zip.Reader, n int) []byte {
	t.Helper()
	return EntryBytes(t, zr, SlidePath(n))
}

func entriesWithPrefix(t testing.TB, zr *zip.Reader, prefix string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, prefix) {
			continue
		}
		if _, dup := out[f.Name]; dup {
			t.Errorf("duplicate zip entry %s", f.Name)
		}
		out[f.Name] = readFile(t, f)
	}
	return out
}

func readFile(t testing.TB, f *zip.File) []byte {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("open zip entry %s: %v", f.Name, err)
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read zip entry %s: %v", f.Name, err)
	}
	return b
}

// ReadZipPartsString returns every entry of the zip at path as a string keyed
// by name.
func ReadZipPartsString(t testing.TB, path string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, b := range ReadZipFiles(t, path) {
		out[name] = string(b)
	}
	return out
}

// ZipEntryNames returns the entry names of the zip at path in archive order,
// without reading any entry body.
func ZipEntryNames(t testing.TB, path string) []string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = zr.Close() }()
	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	return names
}

// ReadZipOrdered returns every entry of the zip at path keyed by name together
// with the entry names in archive order.
func ReadZipOrdered(t testing.TB, path string) (map[string][]byte, []string) {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = zr.Close() }()
	files := map[string][]byte{}
	order := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		if _, dup := files[f.Name]; dup {
			t.Errorf("duplicate zip entry %s", f.Name)
		}
		files[f.Name] = readFile(t, f)
		order = append(order, f.Name)
	}
	return files, order
}

// ZipBytes builds an in-memory zip (a hand-built minimal PPTX or other OPC
// package) from name to content, with entries in name order so the bytes are
// deterministic.
func ZipBytes(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(files[name])); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

// WriteZip writes the zip ZipBytes would build to a file in t.TempDir() and
// returns its path.
func WriteZip(t testing.TB, name string, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, ZipBytes(t, files), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// ZipEntry is one entry of a zip: its name and uncompressed bytes.
type ZipEntry struct {
	Name string
	Data []byte
}

// ReadZipEntriesErr returns every entry of the zip at path in archive order.
// It reports failures as an error rather than failing a test, for callers
// that have no *testing.T (helpers returning an error to their own caller).
func ReadZipEntriesErr(path string) ([]ZipEntry, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()
	out := make([]ZipEntry, 0, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, ZipEntry{Name: f.Name, Data: data})
	}
	return out, nil
}

// RewriteZip writes a copy of the zip at src to dst (creating its directory
// is the caller's job) with the entries named in exclude dropped and the
// entries named in replace carrying the given bytes. A replace name absent
// from src is appended after the copied entries. Entries it leaves alone are
// copied byte for byte.
func RewriteZip(t testing.TB, src, dst string, replace map[string][]byte, exclude map[string]bool) {
	t.Helper()
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatalf("open %s: %v", src, err)
	}
	defer func() { _ = zr.Close() }()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatalf("create %s: %v", dst, err)
	}
	defer func() { _ = f.Close() }()
	zw := zip.NewWriter(f)
	written := map[string]bool{}
	for _, entry := range zr.File {
		if exclude[entry.Name] {
			continue
		}
		body, replaced := replace[entry.Name]
		if !replaced {
			if err := zw.Copy(entry); err != nil {
				t.Fatalf("copy zip entry %s: %v", entry.Name, err)
			}
			continue
		}
		header := entry.FileHeader
		header.Method = zip.Deflate
		w, err := zw.CreateHeader(&header)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", entry.Name, err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatalf("write zip entry %s: %v", entry.Name, err)
		}
		written[entry.Name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(replace)) {
		if written[name] {
			continue
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write(replace[name]); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", dst, err)
	}
}
