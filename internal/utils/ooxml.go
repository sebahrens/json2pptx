package utils

import "strings"

const (
	relTypeStrictPrefix       = "http://purl.oclc.org/ooxml/officeDocument/relationships/"
	relTypeTransitionalPrefix = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
)

// NormalizeRelType maps an ISO 29500 Strict relationship type URI
// (purl.oclc.org) onto its Transitional spelling, so one comparison against
// Transitional URI constants matches both. Other types are returned unchanged.
func NormalizeRelType(t string) string {
	if rest, ok := strings.CutPrefix(t, relTypeStrictPrefix); ok {
		return relTypeTransitionalPrefix + rest
	}
	return t
}
