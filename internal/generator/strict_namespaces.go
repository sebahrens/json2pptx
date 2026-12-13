package generator

import "bytes"

// strictNamespaces maps the ISO 29500 Strict namespaces of the parts the
// generator reads (layouts, masters, theme) onto their Transitional spelling.
// Generated slides are written in the Transitional namespaces, and the
// generator's XML bindings match those exact URIs, so a Strict layout would
// otherwise show no placeholder at all and every content block would be
// dropped (go-slide-creator-mmwxx).
var strictNamespaces = [][2][]byte{
	{[]byte("http://purl.oclc.org/ooxml/presentationml/main"), []byte("http://schemas.openxmlformats.org/presentationml/2006/main")},
	{[]byte("http://purl.oclc.org/ooxml/drawingml/main"), []byte("http://schemas.openxmlformats.org/drawingml/2006/main")},
	{[]byte("http://purl.oclc.org/ooxml/officeDocument/relationships"), []byte("http://schemas.openxmlformats.org/officeDocument/2006/relationships")},
}

// transitionalNamespaces returns data with Strict namespace URIs rewritten to
// Transitional. A part with no Strict namespace is returned unchanged (same
// slice), so Transitional templates pay one substring scan.
func transitionalNamespaces(data []byte) []byte {
	if !bytes.Contains(data, []byte("purl.oclc.org/ooxml/")) {
		return data
	}
	for _, ns := range strictNamespaces {
		data = bytes.ReplaceAll(data, ns[0], ns[1])
	}
	return data
}
