package pptx

import (
	"testing"
)

func TestParseRelationships(t *testing.T) {
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
  <Relationship Id="rId5" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps" Target="presProps.xml"/>
</Relationships>`)

	r, err := ParseRelationships(xmlData)
	if err != nil {
		t.Fatalf("ParseRelationships failed: %v", err)
	}

	if r.Count() != 3 {
		t.Errorf("expected 3 relationships, got %d", r.Count())
	}

	// Check maxID was calculated correctly (highest is rId5)
	if r.maxID != 5 {
		t.Errorf("expected maxID 5, got %d", r.maxID)
	}
}

func TestParseRelationships_Invalid(t *testing.T) {
	xmlData := []byte(`not valid xml`)
	_, err := ParseRelationships(xmlData)
	if err == nil {
		t.Fatal("expected error for invalid XML")
	}
}

func TestRelationships_Get(t *testing.T) {
	r := newTestRelationships()
	id := r.addRel(RelTypeSlide, "slides/slide1.xml")

	rel := r.Get(id)
	if rel == nil {
		t.Fatal("expected relationship to exist")
	}

	if rel.Target != "slides/slide1.xml" {
		t.Errorf("expected target 'slides/slide1.xml', got %q", rel.Target)
	}

	if rel.Type != RelTypeSlide {
		t.Errorf("expected type %q, got %q", RelTypeSlide, rel.Type)
	}
}

func TestRelationships_Get_NotFound(t *testing.T) {
	r := newTestRelationships()
	rel := r.Get("rId99")
	if rel != nil {
		t.Error("expected nil for non-existent relationship")
	}
}

func TestRelationships_FindByType(t *testing.T) {
	r := newTestRelationships()
	r.addRel(RelTypeSlide, "slides/slide1.xml")
	r.addRel(RelTypeSlide, "slides/slide2.xml")
	r.addRel(RelTypeTheme, "theme/theme1.xml")

	slides := r.FindByType(RelTypeSlide)
	if len(slides) != 2 {
		t.Errorf("expected 2 slide relationships, got %d", len(slides))
	}

	themes := r.FindByType(RelTypeTheme)
	if len(themes) != 1 {
		t.Errorf("expected 1 theme relationship, got %d", len(themes))
	}

	empty := r.FindByType("nonexistent")
	if len(empty) != 0 {
		t.Errorf("expected 0 relationships, got %d", len(empty))
	}
}

func TestRelationships_All(t *testing.T) {
	r := newTestRelationships()
	r.addRel(RelTypeSlide, "slides/slide1.xml")
	r.addRel(RelTypeSlide, "slides/slide2.xml")

	all := r.All()
	if len(all) != 2 {
		t.Errorf("expected 2 relationships, got %d", len(all))
	}

	// Modifying the returned slice shouldn't affect the original
	all[0].Target = "modified"
	rel := r.Get("rId1")
	if rel.Target == "modified" {
		t.Error("All() should return a copy, not the original slice")
	}
}

func TestGetRelsPath(t *testing.T) {
	tests := []struct {
		partPath string
		expected string
	}{
		{"ppt/slides/slide1.xml", "ppt/slides/_rels/slide1.xml.rels"},
		{"ppt/presentation.xml", "ppt/_rels/presentation.xml.rels"},
		{"[Content_Types].xml", "_rels/[Content_Types].xml.rels"},
		{"simple.xml", "_rels/simple.xml.rels"},
	}

	for _, tt := range tests {
		t.Run(tt.partPath, func(t *testing.T) {
			result := GetRelsPath(tt.partPath)
			if result != tt.expected {
				t.Errorf("GetRelsPath(%q) = %q, want %q", tt.partPath, result, tt.expected)
			}
		})
	}
}

func TestPackageRels(t *testing.T) {
	if PackageRels() != "_rels/.rels" {
		t.Errorf("expected '_rels/.rels', got %q", PackageRels())
	}
}

func TestPresentationRels(t *testing.T) {
	if PresentationRels() != "ppt/_rels/presentation.xml.rels" {
		t.Errorf("expected 'ppt/_rels/presentation.xml.rels', got %q", PresentationRels())
	}
}

func TestParseRelID(t *testing.T) {
	tests := []struct {
		id       string
		expected int
	}{
		{"rId1", 1},
		{"rId10", 10},
		{"rId999", 999},
		{"invalid", 0},
		{"rId", 0},
		{"RID1", 0}, // case-sensitive
		{"rIdABC", 0},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			result := parseRelID(tt.id)
			if result != tt.expected {
				t.Errorf("parseRelID(%q) = %d, want %d", tt.id, result, tt.expected)
			}
		})
	}
}
