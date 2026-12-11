package pptx

import "strconv"

// newTestRelationships returns an empty Relationships, a seam for tests that
// build a .rels set programmatically.
func newTestRelationships() *Relationships {
	return &Relationships{
		rels:     make([]RelationshipXML, 0),
		byID:     make(map[string]int),
		byTarget: make(map[string]string),
	}
}

// addRel appends a relationship with the next free rId, reusing the id when
// the target already exists. A test seam, not production API.
func (r *Relationships) addRel(relType, target string) string {
	if id, ok := r.byTarget[target]; ok {
		return id
	}
	r.maxID++
	id := "rId" + strconv.Itoa(r.maxID)
	r.byID[id] = len(r.rels)
	r.byTarget[target] = id
	r.rels = append(r.rels, RelationshipXML{ID: id, Type: relType, Target: target})
	return id
}
