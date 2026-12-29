package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// ISO 29500 Strict packages spell every namespace and relationship type with
// the purl.oclc.org prefix and write percentages as "50%". The generator reads
// and writes the Transitional vocabulary only, so a Strict template is
// converted once, where it is opened, and every later consumer (placeholder
// binding, part copying, the package writer) sees Transitional XML. A deck is
// therefore never a mix of the two (go-slide-creator-mmwxx).

// StrictMarker is the substring every Strict namespace and relationship type
// carries.
const StrictMarker = "purl.oclc.org/ooxml/"

// strictSpecials are the URIs whose Transitional spelling is not the Strict
// one with "/2006" inserted. They are replaced before the generic rules.
var strictSpecials = []struct{ strict, transitional string }{
	{"http://purl.oclc.org/ooxml/officeDocument/extendedProperties", "http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"},
	{"http://purl.oclc.org/ooxml/officeDocument/customProperties", "http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"},
	{"http://purl.oclc.org/ooxml/officeDocument/relationships/extendedProperties", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties"},
	{"http://purl.oclc.org/ooxml/officeDocument/relationships/customProperties", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/custom-properties"},
	{"http://purl.oclc.org/ooxml/officeDocument/relationships/metadata/thumbnail", "http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail"},
}

// strictFamilies are the Strict namespace families that gain a "/2006"
// segment in Transitional: drawingml/<x>, presentationml/<x>,
// spreadsheetml/<x>, wordprocessingml/<x> and officeDocument/<x>
// (relationships, docPropsVTypes, sharedTypes, math, characteristics,
// bibliography, customXml, and every relationships/<type>).
var strictFamilies = []string{"drawingml", "presentationml", "spreadsheetml", "wordprocessingml", "officeDocument"}

var (
	strictConformanceRE = regexp.MustCompile(`\s+conformance="strict"`)
	// strictPercentRE matches the attributes ST_Percentage and its relatives
	// carry: "50%" or "92.5%" in Strict, 50000 or 92500 in Transitional.
	strictPercentRE = regexp.MustCompile(`(\s(?:val|pos|l|t|r|b|fontScale|lnSpcReduction)=")(-?[0-9]+(?:\.[0-9]+)?)%"`)
)

// IsStrictXML reports whether an XML or .rels part uses a Strict namespace.
func IsStrictXML(data []byte) bool { return bytes.Contains(data, []byte(StrictMarker)) }

// TransitionalXML returns an XML or .rels part with every ISO 29500 Strict
// namespace URI and relationship type mapped to its Transitional equivalent,
// conformance="strict" removed, and Strict percentage spellings converted to
// the Transitional integer form. A part with no Strict namespace is returned
// unchanged (same slice).
func TransitionalXML(data []byte) []byte {
	if !IsStrictXML(data) {
		return data
	}
	s := string(data)
	for _, sp := range strictSpecials {
		s = strings.ReplaceAll(s, sp.strict, sp.transitional)
	}
	for _, fam := range strictFamilies {
		s = strings.ReplaceAll(s, "http://purl.oclc.org/ooxml/"+fam+"/", "http://schemas.openxmlformats.org/"+fam+"/2006/")
	}
	s = strictConformanceRE.ReplaceAllString(s, "")
	s = strictPercentRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := strictPercentRE.FindStringSubmatch(m)
		f, err := strconv.ParseFloat(sub[2], 64)
		if err != nil {
			return m
		}
		return fmt.Sprintf(`%s%d"`, sub[1], int64(math.Round(f*1000)))
	})
	return []byte(s)
}

// IsStrictPackage reports whether the package is ISO 29500 Strict, judged by
// its root relationships part.
func IsStrictPackage(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if f.Name != "_rels/.rels" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		data, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		_ = rc.Close()
		return err == nil && IsStrictXML(utils.DecodeXMLPart(data))
	}
	return false
}

// NeedsNormalizing reports whether a package must be converted before it can
// be read: it is ISO 29500 Strict, or any XML part is UTF-16.
func NeedsNormalizing(zr *zip.Reader) bool {
	if IsStrictPackage(zr) {
		return true
	}
	for _, f := range zr.File {
		if !utils.IsXMLPartName(f.Name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		var head [2]byte
		_, err = io.ReadFull(rc, head[:])
		_ = rc.Close()
		if err == nil && utils.HasUTF16BOM(head[:]) {
			return true
		}
	}
	return false
}

// NormalizePackage rewrites a package in the one form the generator reads and
// writes: every XML and .rels part as UTF-8 (go-slide-creator-y8zu0) in the
// Transitional vocabulary (go-slide-creator-mmwxx). Other parts are copied byte
// for byte. It returns the new package bytes.
func NormalizePackage(zr *zip.Reader) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("normalize package: open %s: %w", f.Name, err)
		}
		data, err := utils.ReadZipEntryLimited(rc, f.Name)
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("normalize package: read %s: %w", f.Name, err)
		}
		if utils.IsXMLPartName(f.Name) {
			data = TransitionalXML(utils.DecodeXMLPart(data))
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
