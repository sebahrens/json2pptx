package pptx

import (
	"testing"
)

func TestNewMediaAllocator(t *testing.T) {
	m := NewMediaAllocator()
	if (m.maxImageNum + 1) != 1 {
		t.Errorf("expected next num 1, got %d", (m.maxImageNum + 1))
	}
}

func TestMediaAllocator_ScanPaths(t *testing.T) {
	paths := []string{
		"ppt/media/image1.png",
		"ppt/media/image3.jpg",
		"ppt/media/image10.svg",
		"ppt/slides/slide1.xml", // not media
	}

	m := NewMediaAllocator()
	m.ScanPaths(paths)

	if (m.maxImageNum + 1) != 11 {
		t.Errorf("expected next num 11, got %d", (m.maxImageNum + 1))
	}
}

func TestMediaAllocator_Allocate(t *testing.T) {
	m := NewMediaAllocator()

	path1 := m.Allocate("png", "source1")
	if path1 != "ppt/media/image1.png" {
		t.Errorf("expected ppt/media/image1.png, got %s", path1)
	}

	path2 := m.Allocate("svg", "source2")
	if path2 != "ppt/media/image2.svg" {
		t.Errorf("expected ppt/media/image2.svg, got %s", path2)
	}

	path3 := m.Allocate(".PNG", "source3") // with dot and uppercase
	if path3 != "ppt/media/image3.png" {
		t.Errorf("expected ppt/media/image3.png, got %s", path3)
	}
}

func TestMediaAllocator_Allocate_Deduplication(t *testing.T) {
	m := NewMediaAllocator()

	path1 := m.Allocate("png", "source1")
	path2 := m.Allocate("png", "source1") // same source

	if path1 != path2 {
		t.Errorf("expected same path for same source, got %s and %s", path1, path2)
	}

	if (m.maxImageNum + 1) != 2 { // Only one allocation happened
		t.Errorf("expected next num 2, got %d", (m.maxImageNum + 1))
	}
}

func TestMediaAllocator_AllocatePNG(t *testing.T) {
	m := NewMediaAllocator()

	path := m.AllocatePNG("source1")
	if path != "ppt/media/image1.png" {
		t.Errorf("expected ppt/media/image1.png, got %s", path)
	}
}

func TestMediaFilename(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"ppt/media/image1.png", "image1.png"},
		{"ppt/media/image2.svg", "image2.svg"},
		{"image3.jpg", "image3.jpg"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			result := MediaFilename(tt.path)
			if result != tt.expected {
				t.Errorf("MediaFilename(%q) = %q, want %q", tt.path, result, tt.expected)
			}
		})
	}
}

func TestMediaAllocator_ContinuesAfterExisting(t *testing.T) {
	m := NewMediaAllocator()

	// Simulate existing files with gaps
	m.ScanPaths([]string{
		"ppt/media/image1.png",
		"ppt/media/image5.png",
		"ppt/media/image10.svg",
	})

	// New allocations should continue from 10
	path1 := m.Allocate("png", "new1")
	if path1 != "ppt/media/image11.png" {
		t.Errorf("expected image11.png, got %s", path1)
	}

	path2 := m.Allocate("svg", "new2")
	if path2 != "ppt/media/image12.svg" {
		t.Errorf("expected image12.svg, got %s", path2)
	}
}

func BenchmarkMediaAllocator_Allocate(b *testing.B) {
	m := NewMediaAllocator()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Allocate("png", string(rune(i)))
	}
}

func BenchmarkMediaAllocator_ScanPaths(b *testing.B) {
	paths := make([]string, 1000)
	for i := 0; i < 1000; i++ {
		paths[i] = MediaDir + "image" + string(rune('0'+i%10)) + ".png"
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := NewMediaAllocator()
		m.ScanPaths(paths)
	}
}
