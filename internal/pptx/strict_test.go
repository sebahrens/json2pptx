package pptx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestTransitionalXML_MapsNamespacesRelationshipTypesAndValues(t *testing.T) {
	in := `<p:presentation xmlns:a="http://purl.oclc.org/ooxml/drawingml/main" xmlns:r="http://purl.oclc.org/ooxml/officeDocument/relationships" xmlns:p="http://purl.oclc.org/ooxml/presentationml/main" conformance="strict">` +
		`<a:alpha val="35%"/><a:lumMod val="92.5%"/><a:gs pos="50%"/><a:normAutofit fontScale="62.5%" lnSpcReduction="20%"/><a:spcPct val="-10%"/><p:cNvPr name="50%"/></p:presentation>`
	got := string(TransitionalXML([]byte(in)))
	for _, want := range []string{
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`,
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`,
		`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`,
		`<a:alpha val="35000"/>`, `<a:lumMod val="92500"/>`, `<a:gs pos="50000"/>`,
		`fontScale="62500" lnSpcReduction="20000"`, `<a:spcPct val="-10000"/>`,
		`name="50%"`, // not a percentage attribute: left alone
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "purl.oclc.org") || strings.Contains(got, "conformance") {
		t.Errorf("Strict residue in %s", got)
	}
}

func TestTransitionalXML_UnequalRelationshipAndPropertyTypes(t *testing.T) {
	for strict, want := range map[string]string{
		"http://purl.oclc.org/ooxml/officeDocument/relationships/extendedProperties": "http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties",
		"http://purl.oclc.org/ooxml/officeDocument/relationships/metadata/thumbnail": "http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail",
		"http://purl.oclc.org/ooxml/officeDocument/extendedProperties":               "http://schemas.openxmlformats.org/officeDocument/2006/extended-properties",
		"http://purl.oclc.org/ooxml/officeDocument/docPropsVTypes":                   "http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes",
		"http://purl.oclc.org/ooxml/officeDocument/relationships/slideLayout":        "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout",
		"http://purl.oclc.org/ooxml/drawingml/chart":                                 "http://schemas.openxmlformats.org/drawingml/2006/chart",
		"http://purl.oclc.org/ooxml/officeDocument/math":                             "http://schemas.openxmlformats.org/officeDocument/2006/math",
		"http://purl.oclc.org/ooxml/officeDocument/sharedTypes":                      "http://schemas.openxmlformats.org/officeDocument/2006/sharedTypes",
	} {
		if got := string(TransitionalXML([]byte(`<x a="` + strict + `"/>`))); got != `<x a="`+want+`"/>` {
			t.Errorf("%s -> %s, want %s", strict, got, want)
		}
	}
	tr := []byte(`<x xmlns="http://schemas.openxmlformats.org/presentationml/2006/main"/>`)
	if got := TransitionalXML(tr); &got[0] != &tr[0] {
		t.Error("a Transitional part must be returned unchanged")
	}
}

func TestTransitionalPackage_ConvertsOnlyXMLParts(t *testing.T) {
	media := []byte("\x89PNG purl.oclc.org/ooxml/ raw bytes")
	src := testutil.ZipBytes(t, map[string]string{
		"_rels/.rels":          `<Relationships><Relationship Type="http://purl.oclc.org/ooxml/officeDocument/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml": `<p:presentation xmlns:p="http://purl.oclc.org/ooxml/presentationml/main" conformance="strict"/>`,
		"ppt/media/image1.png": string(media),
	})
	zr, err := zip.NewReader(bytes.NewReader(src), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	if !IsStrictPackage(zr) {
		t.Fatal("package not detected as Strict")
	}
	out, err := TransitionalPackage(zr)
	if err != nil {
		t.Fatal(err)
	}
	oz, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	if IsStrictPackage(oz) {
		t.Error("converted package still Strict")
	}
	for _, f := range oz.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		isMedia := strings.HasSuffix(f.Name, ".png")
		if isMedia && !bytes.Equal(b, media) {
			t.Errorf("%s changed", f.Name)
		}
		if !isMedia && bytes.Contains(b, []byte("purl.oclc.org")) {
			t.Errorf("%s still Strict: %s", f.Name, b)
		}
	}
}

// TestOutputValidator_StrictNamespaceBlocks: a deck part that still names a
// Strict namespace is a mixed package and blocks (go-slide-creator-mmwxx).
func TestOutputValidator_StrictNamespaceBlocks(t *testing.T) {
	files := validPPTXFiles()
	report, err := ValidateOutputBytes(testutil.ZipBytes(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := findingCodes(report)["OPC_STRICT_NAMESPACE"]; ok {
		t.Fatal("a Transitional package must not be flagged")
	}
	files["ppt/presProps.xml"] = `<p:presentationPr xmlns:p="http://purl.oclc.org/ooxml/presentationml/main"/>`
	report, err = ValidateOutputBytes(testutil.ZipBytes(t, files))
	if err != nil {
		t.Fatal(err)
	}
	f, ok := findingCodes(report)["OPC_STRICT_NAMESPACE"]
	if !ok || f.Severity != SeverityBlocking || f.Path != "ppt/presProps.xml" {
		t.Fatalf("want blocking OPC_STRICT_NAMESPACE on ppt/presProps.xml, got %+v ok=%v", f, ok)
	}
}
