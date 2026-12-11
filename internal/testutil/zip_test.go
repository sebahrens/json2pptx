package testutil

import (
	"path/filepath"
	"strings"
	"testing"
)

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

func TestRewriteZipAndEntriesErr(t *testing.T) {
	src := WriteZip(t, "src.pptx", map[string]string{"a": "1", "b": "2", "c": "3"})
	dst := filepath.Join(t.TempDir(), "dst.pptx")
	RewriteZip(t, src, dst, map[string][]byte{"a": []byte("one"), "d": []byte("four")}, map[string]bool{"b": true})
	got, err := ReadZipEntriesErr(dst)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Name+"="+string(e.Data))
	}
	if want := "a=one c=3 d=four"; strings.Join(names, " ") != want {
		t.Errorf("RewriteZip entries = %v, want %s", names, want)
	}
	if _, err := ReadZipEntriesErr(filepath.Join(t.TempDir(), "missing.zip")); err == nil {
		t.Error("ReadZipEntriesErr on a missing file returned no error")
	}
}
