package utils

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"io"
	"testing"
)

func buildZip(t *testing.T, entries map[string][]byte, order []string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range order {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(entries[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

// TestCopyZipFile_LargeEntriesKeepTheirCompressedBytes covers
// go-slide-creator-2o5sa: an entry from rawCopyThreshold up is copied without
// being decompressed and deflated again, the copy reads back identical and is
// deterministic; small entries are still recompressed.
func TestCopyZipFile_LargeEntriesKeepTheirCompressedBytes(t *testing.T) {
	big := make([]byte, 3<<20)
	if _, err := rand.Read(big); err != nil {
		t.Fatal(err)
	}
	small := bytes.Repeat([]byte("<a:t>hello</a:t>"), 1000)
	src := buildZip(t, map[string][]byte{"ppt/media/big.jpg": big, "ppt/slides/slide1.xml": small},
		[]string{"ppt/media/big.jpg", "ppt/slides/slide1.xml"})

	copyAll := func() ([]byte, *zip.Reader) {
		var out bytes.Buffer
		zw := zip.NewWriter(&out)
		for _, f := range src.File {
			if err := CopyZipFile(zw, f); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatal(err)
		}
		return out.Bytes(), zr
	}
	first, zr := copyAll()
	second, _ := copyAll()
	if !bytes.Equal(first, second) {
		t.Error("two copies of the same archive differ")
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		want := big
		if f.Name == "ppt/slides/slide1.xml" {
			want = small
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: contents changed by the copy", f.Name)
		}
		if !f.Modified.Equal(DeterministicTimestamp) {
			t.Errorf("%s: modified %v, want the deterministic timestamp", f.Name, f.Modified)
		}
		// PowerPoint asks to repair a package with an entry that claims to
		// need ZIP version 0; a deflated entry needs 2.0.
		if f.ReaderVersion < 20 || f.CreatorVersion&0xff < 20 {
			t.Errorf("%s: version needed %d, made by %d; both want at least 20", f.Name, f.ReaderVersion, f.CreatorVersion&0xff)
		}
	}
	// The large entry's compressed bytes are the source's own.
	for i, f := range src.File {
		if f.Name == "ppt/media/big.jpg" && zr.File[i].CompressedSize64 != f.CompressedSize64 {
			t.Errorf("large entry was recompressed: %d -> %d compressed bytes", f.CompressedSize64, zr.File[i].CompressedSize64)
		}
	}
}

// TestCheckZipOutputLimits: a deck the generator wrote may total more than an
// untrusted input may, but the per-entry guards stay.
func TestCheckZipOutputLimits(t *testing.T) {
	entry := func(name string, size, compressed uint64) *zip.File {
		return &zip.File{FileHeader: zip.FileHeader{Name: name, UncompressedSize64: size, CompressedSize64: compressed}}
	}
	var files []*zip.File
	for i := 0; i < 4; i++ { // 4 x 90 MB: over MaxZipTotalSize, under the output cap
		files = append(files, entry("ppt/media/m.jpg", 90<<20, 80<<20))
	}
	if err := CheckZipLimits(files); err == nil {
		t.Error("untrusted-input limit must reject a 360 MB total")
	}
	if err := CheckZipOutputLimits(files); err != nil {
		t.Errorf("output limit rejected a 360 MB deck: %v", err)
	}
	if err := CheckZipOutputLimits([]*zip.File{entry("ppt/media/huge.bin", MaxZipEntrySize+1, MaxZipEntrySize)}); err == nil {
		t.Error("an over-size entry must still be rejected")
	}
	if err := CheckZipOutputLimits([]*zip.File{entry("ppt/media/bomb.bin", 50<<20, 1<<10)}); err == nil {
		t.Error("a bomb ratio must still be rejected")
	}
}
