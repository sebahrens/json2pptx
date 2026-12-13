package generator

import (
	"strings"
	"testing"
)

// TestEnsureContentTypeDefaults covers go-slide-creator-2u7m6 (a template with
// no rels Default) and ryotw (a .json part with no content type).
func TestEnsureContentTypeDefaults(t *testing.T) {
	ct := []byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/ppt/declared.json" ContentType="application/json"/></Types>`)
	parts := []string{"ppt/presentation.xml", "ppt/go-slide-creator-metadata.json", "ppt/declared.json", "ppt/odd.zzz", "[Content_Types].xml"}
	out, err := ensureContentTypeDefaults(ct, parts)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{`Extension="rels"`, `Extension="json"`} {
		if !strings.Contains(s, want) {
			t.Errorf("content types lack %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "zzz") {
		t.Errorf("an extension with no known content type must not be invented:\n%s", s)
	}

	// Already covered: bytes are returned unchanged.
	full := []byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="x"/><Default Extension="xml" ContentType="y"/></Types>`)
	same, err := ensureContentTypeDefaults(full, []string{"ppt/presentation.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if string(same) != string(full) {
		t.Errorf("complete content types were rewritten:\n%s", same)
	}
}
