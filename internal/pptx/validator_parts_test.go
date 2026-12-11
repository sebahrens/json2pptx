package pptx

import (
	"archive/zip"
	"bytes"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"strings"
	"testing"
)

// A PowerPoint-saved deck with sections lists every slide id again in
// <p14:sldId>; those are not slide ids (go-slide-creator-dixwa).
func TestValidator_SectionSldIdsAreNotDuplicates(t *testing.T) {
	t.Parallel()

	files := validPPTXFiles()
	files["ppt/presentation.xml"] = strings.Replace(files["ppt/presentation.xml"], `</p:presentation>`,
		`<p:extLst><p:ext uri="{521415D9-36F7-43E2-AB2F-B90AF26B5E84}"><p14:sectionLst xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main">`+
			`<p14:section name="S" id="{11111111-1111-1111-1111-111111111111}"><p14:sldIdLst><p14:sldId id="256"/></p14:sldIdLst></p14:section>`+
			`</p14:sectionLst></p:ext></p:extLst></p:presentation>`, 1)
	v, err := NewValidator(testutil.ZipBytes(t, files))
	if err != nil {
		t.Fatal(err)
	}
	v.ValidateSlideIDs()
	if v.HasErrors() {
		t.Errorf("section entries counted as slide ids: %v", v.Errors())
	}

	// A real duplicate inside <p:sldIdLst> is still caught.
	files["ppt/presentation.xml"] = strings.Replace(files["ppt/presentation.xml"], `</p:sldIdLst>`,
		`<p:sldId id="256" r:id="rId2" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"/></p:sldIdLst>`, 1)
	v, err = NewValidator(testutil.ZipBytes(t, files))
	if err != nil {
		t.Fatal(err)
	}
	v.ValidateSlideIDs()
	if !v.HasErrors() {
		t.Error("duplicate <p:sldId> was not reported")
	}
}

// go-slide-creator-w8gv6: Package.entries is a map, so a duplicate ZIP entry
// name used to be invisible, as was a .rels file whose part is gone.
func TestValidator_DuplicateEntriesAndOrphanRels(t *testing.T) {
	t.Parallel()

	files := validPPTXFiles()
	files["ppt/slides/_rels/slide40.xml.rels"] = `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	dup, err := zw.Create("ppt/_rels/presentation.xml.rels")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = dup.Write([]byte(files["ppt/_rels/presentation.xml.rels"]))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	v, err := NewValidator(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	v.ValidatePackageEntries()
	var gotDup, gotOrphan bool
	for _, e := range v.Errors() {
		if e.Path == "ppt/_rels/presentation.xml.rels" && strings.Contains(e.Message, "duplicate ZIP entry") {
			gotDup = true
		}
		if e.Path == "ppt/slides/_rels/slide40.xml.rels" && e.Code == ErrCodeMissingPart {
			gotOrphan = true
		}
	}
	if !gotDup {
		t.Errorf("duplicate entry not reported: %v", v.Errors())
	}
	if !gotOrphan {
		t.Errorf("orphan rels not reported: %v", v.Errors())
	}
}
