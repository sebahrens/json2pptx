package utils

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// XML parts of an OOXML package may be UTF-8 or UTF-16 (ECMA-376 Part 2), and
// encoding/xml reads UTF-8 only. Every reader of template XML goes through
// DecodeXMLPart, directly or through the package conversion done where a
// template is opened (go-slide-creator-y8zu0).

var (
	utf16LEBOM = []byte{0xFF, 0xFE}
	utf16BEBOM = []byte{0xFE, 0xFF}
	// cfbMagic opens an OLE compound file: the container of a password-protected
	// Office document and of the binary .ppt format.
	cfbMagic = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

	utf16DeclRE = regexp.MustCompile(`^(<\?xml[^>]*?encoding=["'])(?i:utf-16(?:le|be)?)(["'])`)
)

// ErrCompoundFile reports an OLE/CFB file where a .pptx ZIP package is needed.
var ErrCompoundFile = errors.New("the file is encrypted or password-protected, or is a legacy binary .ppt (OLE compound file, not a .pptx package): open it in PowerPoint and save it without a password as .pptx")

// IsXMLPartName reports whether a package entry holds XML.
func IsXMLPartName(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") || strings.HasSuffix(name, ".vml")
}

// HasUTF16BOM reports whether data starts with a UTF-16 byte order mark.
func HasUTF16BOM(data []byte) bool {
	return bytes.HasPrefix(data, utf16LEBOM) || bytes.HasPrefix(data, utf16BEBOM)
}

// DecodeXMLPart returns a UTF-16 (LE or BE, with BOM) XML part as UTF-8, its
// encoding declaration rewritten to match. Any other data is returned
// unchanged (same slice). Call it on XML parts only: binary parts may start
// with the same two bytes.
func DecodeXMLPart(data []byte) []byte {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, utf16LEBOM):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, utf16BEBOM):
		order = binary.BigEndian
	default:
		return data
	}
	body := data[2:]
	units := make([]uint16, len(body)/2)
	for i := range units {
		units[i] = order.Uint16(body[2*i:])
	}
	out := make([]byte, 0, len(units))
	for _, r := range utf16.Decode(units) {
		out = utf8.AppendRune(out, r)
	}
	return utf16DeclRE.ReplaceAll(out, []byte("${1}UTF-8${2}"))
}

// IsCompoundFile reports whether r starts with the OLE/CFB signature.
func IsCompoundFile(r io.ReaderAt) bool {
	head := make([]byte, len(cfbMagic))
	n, _ := r.ReadAt(head, 0)
	return n == len(head) && bytes.Equal(head, cfbMagic)
}

// CheckNotCompoundFile returns ErrCompoundFile when the file at path is an
// OLE/CFB container. An unreadable file is left to the caller's own open.
func CheckNotCompoundFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	if IsCompoundFile(f) {
		return ErrCompoundFile
	}
	return nil
}
