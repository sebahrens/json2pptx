package utils

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func encodeUTF16(s string, order binary.AppendByteOrder) []byte {
	out := order.AppendUint16(nil, 0xFEFF)
	for _, u := range utf16.Encode([]rune(s)) {
		out = order.AppendUint16(out, u)
	}
	return out
}

func TestDecodeXMLPart(t *testing.T) {
	const in = `<?xml version="1.0" encoding="UTF-16" standalone="yes"?><a n="é 𝄞"/>`
	const want = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><a n="é 𝄞"/>`
	for name, order := range map[string]binary.AppendByteOrder{"le": binary.LittleEndian, "be": binary.BigEndian} {
		if got := DecodeXMLPart(encodeUTF16(in, order)); string(got) != want {
			t.Errorf("%s: got %q", name, got)
		}
	}
	plain := []byte(`<a/>`)
	if got := DecodeXMLPart(plain); !bytes.Equal(got, plain) {
		t.Errorf("UTF-8 part changed: %q", got)
	}
}

func TestCheckNotCompoundFile(t *testing.T) {
	dir := t.TempDir()
	cfb := filepath.Join(dir, "locked.pptx")
	if err := os.WriteFile(cfb, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 504)...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckNotCompoundFile(cfb); !errors.Is(err, ErrCompoundFile) {
		t.Errorf("CFB: got %v", err)
	}
	zipFile := filepath.Join(dir, "ok.pptx")
	if err := os.WriteFile(zipFile, []byte("PK\x03\x04"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckNotCompoundFile(zipFile); err != nil {
		t.Errorf("ZIP: got %v", err)
	}
}
