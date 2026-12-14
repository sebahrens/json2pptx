package utils

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"
)

// ExifOrientation returns the EXIF Orientation (1-8) of a JPEG file, or 1 when
// the file is not a JPEG, carries no orientation tag or cannot be parsed.
// Values 5-8 mean a viewer that honours the tag shows the picture with width
// and height swapped.
func ExifOrientation(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 1
	}
	defer func() { _ = f.Close() }()
	return exifOrientationFrom(bufio.NewReader(f))
}

func exifOrientationFrom(r *bufio.Reader) int {
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil || soi != [2]byte{0xFF, 0xD8} {
		return 1
	}
	for {
		marker, ok := nextJPEGMarker(r)
		if !ok || marker == 0xDA || marker == 0xD9 { // start of scan / end of image
			return 1
		}
		if marker == 0 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue // no length field
		}
		var lenBuf [2]byte
		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return 1
		}
		n := int(binary.BigEndian.Uint16(lenBuf[:])) - 2
		if n < 0 {
			return 1
		}
		seg := make([]byte, n)
		if _, err := io.ReadFull(r, seg); err != nil {
			return 1
		}
		if marker == 0xE1 {
			if o := orientationFromExifSegment(seg); o != 0 {
				return o
			}
		}
	}
}

// nextJPEGMarker skips to the next marker byte (after 0xFF, ignoring fill 0xFF).
func nextJPEGMarker(r *bufio.Reader) (byte, bool) {
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, false
		}
		if b != 0xFF {
			continue
		}
		marker, err := r.ReadByte()
		for err == nil && marker == 0xFF {
			marker, err = r.ReadByte()
		}
		return marker, err == nil
	}
}

// orientationFromExifSegment parses an APP1 payload: "Exif\0\0", a TIFF header
// and IFD0, and returns tag 0x0112 or 0 when absent or invalid.
func orientationFromExifSegment(seg []byte) int {
	if len(seg) < 14 || string(seg[:6]) != "Exif\x00\x00" {
		return 0
	}
	tiff := seg[6:]
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 0
	}
	ifd := int(order.Uint32(tiff[4:8]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return 0
	}
	count := int(order.Uint16(tiff[ifd : ifd+2]))
	for i := 0; i < count; i++ {
		e := ifd + 2 + i*12
		if e+12 > len(tiff) {
			return 0
		}
		if order.Uint16(tiff[e:e+2]) != 0x0112 {
			continue
		}
		// type SHORT (3), count 1: the value sits in the first two value bytes.
		if order.Uint16(tiff[e+2:e+4]) != 3 || order.Uint32(tiff[e+4:e+8]) != 1 {
			return 0
		}
		if v := int(order.Uint16(tiff[e+8 : e+10])); v >= 1 && v <= 8 {
			return v
		}
		return 0
	}
	return 0
}
