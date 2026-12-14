package utils

import (
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func exifJPEG(t *testing.T, w, h int, orientation byte, bigEndian bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "p.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	data, _ := os.ReadFile(path)
	var tiff []byte
	if bigEndian {
		tiff = []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, orientation, 0, 0, 0, 0, 0, 0}
	} else {
		tiff = []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 0x01, 3, 0, 1, 0, 0, 0, orientation, 0, 0, 0, 0, 0, 0, 0}
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	n := len(payload) + 2
	seg := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	out := append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExifOrientationAndDisplayedSize(t *testing.T) {
	for _, be := range []bool{true, false} {
		for o := byte(1); o <= 8; o++ {
			path := exifJPEG(t, 60, 40, o, be)
			if got := ExifOrientation(path); got != int(o) {
				t.Errorf("big-endian=%v: orientation = %d, want %d", be, got, o)
			}
			w, h, err := ImagePixelSize(path)
			wantW, wantH := 60, 40
			if o >= 5 {
				wantW, wantH = 40, 60
			}
			if err != nil || w != wantW || h != wantH {
				t.Errorf("orientation %d: size %dx%d (%v), want %dx%d", o, w, h, err, wantW, wantH)
			}
		}
	}
}

func TestExifOrientationDefaultsToOne(t *testing.T) {
	if got := ExifOrientation(filepath.Join(t.TempDir(), "missing.jpg")); got != 1 {
		t.Errorf("missing file = %d", got)
	}
	plain := filepath.Join(t.TempDir(), "x.jpg")
	_ = os.WriteFile(plain, []byte("not a jpeg"), 0o644)
	if got := ExifOrientation(plain); got != 1 {
		t.Errorf("non-jpeg = %d", got)
	}
}
