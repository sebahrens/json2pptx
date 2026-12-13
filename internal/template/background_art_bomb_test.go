package template

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"testing"
)

// bombPNG builds an 8-bit grey PNG of w x h zeros without allocating the
// decoded image: a few hundred KB on disk, gigabytes when decoded.
func bombPNG(t *testing.T, w, h uint32) []byte {
	t.Helper()
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(data)))
		out.Write(n[:])
		body := append([]byte(kind), data...)
		out.Write(body)
		binary.BigEndian.PutUint32(n[:], crc32.ChecksumIEEE(body))
		out.Write(n[:])
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8] = 8 // bit depth, colour type 0 (grey)
	chunk("IHDR", ihdr)
	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	row := make([]byte, int(w)+1)
	for y := uint32(0); y < h; y++ {
		if _, err := zw.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	chunk("IDAT", idat.Bytes())
	chunk("IEND", nil)
	return out.Bytes()
}

// A background picture with huge pixel dimensions is not decoded
// (go-slide-creator-zjihs); an ordinary one still is.
func TestDecodeBoundedImageSkipsDecompressionBomb(t *testing.T) {
	bomb := bombPNG(t, 30000, 30000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, ok := decodeBoundedImage(bomb); ok {
		t.Fatal("30000x30000 picture was decoded")
	}
	runtime.ReadMemStats(&after)
	if grown := after.TotalAlloc - before.TotalAlloc; grown > 64<<20 {
		t.Errorf("bomb check allocated %d MiB", grown>>20)
	}

	var small bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 8, 8))
	img.SetGray(1, 1, color.Gray{Y: 200})
	if err := png.Encode(&small, img); err != nil {
		t.Fatal(err)
	}
	if _, ok := decodeBoundedImage(small.Bytes()); !ok {
		t.Error("an 8x8 picture was refused")
	}
}
