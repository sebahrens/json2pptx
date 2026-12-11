package testutil

import "testing"

func TestZipReaders(t *testing.T) {
	path := WriteZip(t, "x.pptx", map[string]string{
		"ppt/slides/slide1.xml":  "<one/>",
		"ppt/slides/slide2.xml":  "<two/>",
		"docProps/app.xml":       "<app/>",
		"ppt/slides/_rels/a.rel": "<rel/>",
	})
	if got := SlideXML(t, path, 2); got != "<two/>" {
		t.Errorf("SlideXML = %q", got)
	}
	if got := ReadZipEntryString(t, path, "docProps/app.xml"); got != "<app/>" {
		t.Errorf("ReadZipEntryString = %q", got)
	}
	if got := ReadZipPrefix(t, path, "ppt/slides/slide"); len(got) != 2 {
		t.Errorf("ReadZipPrefix = %d entries, want 2", len(got))
	}
	files, order := ReadZipOrdered(t, path)
	if len(files) != 4 || len(order) != 4 || order[0] != "docProps/app.xml" {
		t.Errorf("ReadZipOrdered = %d files, order %v", len(files), order)
	}
	parts := ReadZipBytesParts(t, ZipBytes(t, map[string]string{"a": "1"}))
	if parts["a"] != "1" {
		t.Errorf("ReadZipBytesParts = %v", parts)
	}
	if got := ReadZipPartsString(t, path); len(got) != 4 {
		t.Errorf("ReadZipPartsString = %d entries", len(got))
	}
}
