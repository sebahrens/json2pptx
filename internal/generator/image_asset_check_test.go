package generator

import (
	"bytes"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImageAssetProblemDecodes proves the asset gate decodes the picture, not
// just its first bytes: truncated, header-only, zero-sized, oversized and
// undecodable-format rasters are all refused (go-slide-creator-15uae, 4iyr3).
func TestImageAssetProblemDecodes(t *testing.T) {
	dir := t.TempDir()
	var good bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for x := 0; x < 40; x++ {
		img.Set(x, x%30, color.RGBA{R: 200, A: 255})
	}
	if err := png.Encode(&good, img); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// IHDR with a chosen size over a few zero bytes (header-only bomb).
	ihdr := func(w, h uint32) []byte {
		b := append([]byte{}, good.Bytes()[:33]...)
		for i, v := range []uint32{w, h} {
			b[16+4*i], b[17+4*i], b[18+4*i], b[19+4*i] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
		}
		sum := crc32.ChecksumIEEE(b[12:29])
		b[29], b[30], b[31], b[32] = byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum)
		return append(b, make([]byte, 64)...)
	}
	bmp := append([]byte("BM"), make([]byte, 60)...)
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 40)...)

	cases := []struct {
		name string
		data []byte
		want string // substring of the problem, "" = usable
	}{
		{"ok.png", good.Bytes(), ""},
		{"trunc.png", good.Bytes()[:60], "invalid"},
		{"half.png", good.Bytes()[:len(good.Bytes())-20], "truncated or corrupt"},
		{"zero.png", ihdr(0, 0), "invalid"},
		{"bomb.png", ihdr(30000, 30000), "megapixel limit"},
		{"x.bmp", bmp, "not supported"},
		{"x.webp", webp, "not supported"},
	}
	for _, tc := range cases {
		got := imageAssetProblem(write(tc.name, tc.data), []string{dir})
		if tc.want == "" && got != "" {
			t.Errorf("%s: unexpected problem %q", tc.name, got)
		}
		if tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%s: problem = %q, want substring %q", tc.name, got, tc.want)
		}
	}
}
