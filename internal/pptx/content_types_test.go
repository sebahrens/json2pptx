package pptx

import (
	"testing"
)

func TestParseContentTypes(t *testing.T) {
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="png" ContentType="image/png"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
  <Override PartName="/ppt/slides/slide1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>
</Types>`)

	ct, err := ParseContentTypes(xmlData)
	if err != nil {
		t.Fatalf("ParseContentTypes failed: %v", err)
	}

	if !ct.HasDefault("png") {
		t.Error("expected default for png")
	}

	if ct.Default("png") != "image/png" {
		t.Errorf("expected image/png, got %s", ct.Default("png"))
	}

	if !ct.HasOverride("/ppt/presentation.xml") {
		t.Error("expected override for presentation.xml")
	}

	if ct.Override("/ppt/slides/slide1.xml") != ContentTypeSlide {
		t.Errorf("expected slide content type, got %s", ct.Override("/ppt/slides/slide1.xml"))
	}
}

func TestParseContentTypes_Invalid(t *testing.T) {
	xmlData := []byte(`not valid xml`)
	_, err := ParseContentTypes(xmlData)
	if err == nil {
		t.Fatal("expected error for invalid XML")
	}
}

func TestContentTypes_Override(t *testing.T) {
	ct, err := ParseContentTypes([]byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Override PartName="/ppt/slides/slide1.xml" ContentType="` + ContentTypeSlide + `"/>
</Types>`))
	if err != nil {
		t.Fatalf("ParseContentTypes failed: %v", err)
	}

	if !ct.HasOverride("/ppt/slides/slide1.xml") {
		t.Error("expected override to exist")
	}

	if ct.Override("/ppt/slides/slide1.xml") != ContentTypeSlide {
		t.Errorf("expected %s, got %s", ContentTypeSlide, ct.Override("/ppt/slides/slide1.xml"))
	}
}

func TestContentTypes_GetContentType(t *testing.T) {
	ct, err := ParseContentTypes([]byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="png" ContentType="` + ContentTypePNG + `"/>
  <Override PartName="/ppt/media/special.png" ContentType="special/type"/>
</Types>`))
	if err != nil {
		t.Fatalf("ParseContentTypes failed: %v", err)
	}

	// Override takes precedence
	if ct.ContentType("/ppt/media/special.png") != "special/type" {
		t.Errorf("expected override, got %s", ct.ContentType("/ppt/media/special.png"))
	}

	// Fall back to default for regular files
	if ct.ContentType("/ppt/media/normal.png") != ContentTypePNG {
		t.Errorf("expected default, got %s", ct.ContentType("/ppt/media/normal.png"))
	}

	// Unknown extension/part
	if ct.ContentType("/ppt/media/unknown.xyz") != "" {
		t.Errorf("expected empty for unknown, got %s", ct.ContentType("/ppt/media/unknown.xyz"))
	}
}

func TestNormalizeExtension(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"png", "png"},
		{"PNG", "png"},
		{".png", "png"},
		{".PNG", "png"},
		{"", ""},
		{".", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := normalizeExtension(tt.input)
			if result != tt.expected {
				t.Errorf("normalizeExtension(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}
