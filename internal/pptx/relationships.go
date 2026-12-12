package pptx

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// Common relationship type URIs used in PPTX files.
const (
	RelTypeSlide         = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"
	RelTypeSlideLayout   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout"
	RelTypeSlideMaster   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster"
	RelTypeImage         = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	RelTypeHyperlink     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
	RelTypeTheme         = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"
	RelTypePresProps     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps"
	RelTypeViewProps     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/viewProps"
	RelTypeTableStyles   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/tableStyles"
	RelTypeNotesMaster   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster"
	RelTypeNotesSlide    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide"
	RelTypeHandoutMaster = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/handoutMaster"
)

// Relationships manages a .rels file with ID allocation.
// It tracks existing relationship IDs and allocates new ones deterministically.
type Relationships struct {
	rels     []RelationshipXML
	maxID    int               // highest rId number seen
	byID     map[string]int    // rId -> index in rels slice
	byTarget map[string]string // target -> rId (for deduplication)
}

// ParseRelationships parses a .rels XML file into a Relationships manager.
func ParseRelationships(data []byte) (*Relationships, error) {
	var relsXML RelationshipsXML
	if err := xml.Unmarshal(data, &relsXML); err != nil {
		return nil, fmt.Errorf("failed to parse relationships XML: %w", err)
	}

	r := &Relationships{
		rels:     make([]RelationshipXML, len(relsXML.Relationships)),
		maxID:    0,
		byID:     make(map[string]int),
		byTarget: make(map[string]string),
	}

	for i, rel := range relsXML.Relationships {
		r.rels[i] = rel
		r.byID[rel.ID] = i
		r.byTarget[rel.Target] = rel.ID

		// Track max ID for allocation
		if num := parseRelID(rel.ID); num > r.maxID {
			r.maxID = num
		}
	}

	return r, nil
}

// parseRelID extracts the numeric part of an rId string.
// Returns 0 if the ID doesn't match the rIdN pattern.
func parseRelID(id string) int {
	if !strings.HasPrefix(id, "rId") {
		return 0
	}
	numStr := strings.TrimPrefix(id, "rId")
	num, err := strconv.Atoi(numStr)
	if err != nil {
		return 0
	}
	return num
}

// Get returns a relationship by ID, or nil if not found.
func (r *Relationships) Get(id string) *RelationshipXML {
	idx, ok := r.byID[id]
	if !ok {
		return nil
	}
	return &r.rels[idx]
}

// FindByType returns all relationships of a given type.
func (r *Relationships) FindByType(relType string) []RelationshipXML {
	var result []RelationshipXML
	for _, rel := range r.rels {
		if NormalizeRelType(rel.Type) == NormalizeRelType(relType) {
			result = append(result, rel)
		}
	}
	return result
}

// All returns all relationships.
func (r *Relationships) All() []RelationshipXML {
	result := make([]RelationshipXML, len(r.rels))
	copy(result, r.rels)
	return result
}

// Count returns the number of relationships.
func (r *Relationships) Count() int {
	return len(r.rels)
}

// GetRelsPath returns the .rels path for a given part path.
// For example: "ppt/slides/slide1.xml" -> "ppt/slides/_rels/slide1.xml.rels"
func GetRelsPath(partPath string) string {
	dir := ""
	file := partPath

	if idx := strings.LastIndex(partPath, "/"); idx >= 0 {
		dir = partPath[:idx+1]
		file = partPath[idx+1:]
	}

	return dir + "_rels/" + file + ".rels"
}

// PackageRels returns the path to the package-level relationships file.
func PackageRels() string {
	return "_rels/.rels"
}

// PresentationRels returns the path to the presentation relationships file.
func PresentationRels() string {
	return "ppt/_rels/presentation.xml.rels"
}

const (
	relTypeStrictPrefix       = "http://purl.oclc.org/ooxml/officeDocument/relationships/"
	relTypeTransitionalPrefix = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
)

// NormalizeRelType maps an ISO 29500 Strict relationship type URI
// (purl.oclc.org) onto its Transitional spelling, so one comparison against
// the RelType constants matches both. Other types are returned unchanged.
func NormalizeRelType(t string) string {
	if rest, ok := strings.CutPrefix(t, relTypeStrictPrefix); ok {
		return relTypeTransitionalPrefix + rest
	}
	return t
}
