package generator

import (
	"archive/zip"
	"context"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// Security tests for path traversal prevention (CRIT-03)

// TestValidateImagePath_PathTraversal tests CRIT-03: Path Traversal Prevention
func TestValidateImagePath_PathTraversal(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		wantError bool
	}{
		{
			name:      "safe relative path",
			path:      "images/photo.png",
			wantError: false,
		},
		{
			name:      "safe absolute path",
			path:      "/tmp/images/photo.png",
			wantError: false,
		},
		{
			name:      "path traversal with forward slashes",
			path:      "../../../etc/passwd",
			wantError: true,
		},
		{
			name:      "hidden path traversal",
			path:      "images/../../../etc/passwd",
			wantError: true,
		},
		{
			name:      "double dots in filename (safe)",
			path:      "images/file..name.png",
			wantError: false,
		},
		{
			name:      "dots at end (safe)",
			path:      "images/file...png",
			wantError: false,
		},
		{
			name:      "empty path",
			path:      "",
			wantError: false,
		},
		{
			name:      "just dots (traversal)",
			path:      "..",
			wantError: true,
		},
		{
			name:      "path traversal in middle",
			path:      "images/../secret.png",
			wantError: true,
		},
		{
			name:      "multiple levels of traversal",
			path:      "a/b/../../../etc/passwd",
			wantError: true,
		},
	}

	// Use config-based validation with nil allowed paths (no sandboxing)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateImagePathWithConfig(tt.path, nil)
			if (err != nil) != tt.wantError {
				t.Errorf("ValidateImagePathWithConfig(%q, nil) error = %v, wantError %v", tt.path, err, tt.wantError)
			}
		})
	}
}

// TestValidateImagePath_AllowedBasePaths tests sandboxing with base paths
func TestValidateImagePath_AllowedBasePaths(t *testing.T) {
	tmpDir := t.TempDir()
	allowedDir := filepath.Join(tmpDir, "allowed")
	disallowedDir := filepath.Join(tmpDir, "disallowed")

	// Create directories
	if err := os.MkdirAll(allowedDir, 0755); err != nil {
		t.Fatalf("Failed to create allowed dir: %v", err)
	}
	if err := os.MkdirAll(disallowedDir, 0755); err != nil {
		t.Fatalf("Failed to create disallowed dir: %v", err)
	}

	// Use config-based validation with allowed paths
	allowedPaths := []string{allowedDir}

	tests := []struct {
		name      string
		path      string
		wantError bool
	}{
		{
			name:      "path in allowed directory",
			path:      filepath.Join(allowedDir, "image.png"),
			wantError: false,
		},
		{
			name:      "path in disallowed directory",
			path:      filepath.Join(disallowedDir, "image.png"),
			wantError: true,
		},
		{
			name:      "path in subdirectory of allowed",
			path:      filepath.Join(allowedDir, "subdir", "image.png"),
			wantError: false,
		},
		{
			name:      "path traversal to escape allowed",
			path:      filepath.Join(allowedDir, "..", "disallowed", "image.png"),
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateImagePathWithConfig(tt.path, allowedPaths)
			if (err != nil) != tt.wantError {
				t.Errorf("ValidateImagePathWithConfig(%q, %v) error = %v, wantError %v", tt.path, allowedPaths, err, tt.wantError)
			}
		})
	}
}

// TestValidateImagePath_NoBasePaths tests validation when no base paths configured
func TestValidateImagePath_NoBasePaths(t *testing.T) {
	// Use nil allowed paths (no sandboxing)

	// Safe path should pass
	if err := ValidateImagePathWithConfig("/any/path/image.png", nil); err != nil {
		t.Errorf("Expected safe path to pass: %v", err)
	}

	// Path traversal should still fail
	if err := ValidateImagePathWithConfig("../etc/passwd", nil); err == nil {
		t.Error("Expected path traversal to fail")
	}
}

// TestGenerate_PathTraversalBlocked tests CRIT-03 through the Generate API
func TestGenerate_PathTraversalBlocked(t *testing.T) {
	templatePath := testutil.StandardTemplatePath(t)

	tmpDir := t.TempDir()
	outputPath := filepath.Join(tmpDir, "output.pptx")

	// Try to use path traversal in image path
	req := GenerationRequest{
		TemplatePath: templatePath,
		OutputPath:   outputPath,
		Slides: []SlideSpec{
			{
				LayoutID: "slideLayout9",
				Content: []ContentItem{
					{
						PlaceholderID: "image",
						Type:          ContentImage,
						Value: ImageContent{
							Path: "../../../etc/passwd",
							Alt:  "Should be blocked",
						},
					},
				},
			},
		},
	}

	// Generation should succeed but with warning about path traversal
	result, err := Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	// CRIT-03: Path traversal should be blocked with a warning
	foundSecurityWarning := false
	for _, w := range result.Warnings {
		if strings.Contains(w, "security") || strings.Contains(w, "path") || strings.Contains(w, "traversal") {
			foundSecurityWarning = true
			break
		}
	}

	if !foundSecurityWarning {
		t.Log("Warnings:", result.Warnings)
		t.Error("Expected security warning about path traversal")
	}
}

// Image scaling tests

// Content Types tests

// TestUpdateContentTypes tests AC-NEW4: Content-Types Update
func TestUpdateContentTypes(t *testing.T) {
	templatePath := testutil.StandardTemplatePath(t)

	// Open template ZIP
	r, err := zip.OpenReader(templatePath)
	if err != nil {
		t.Fatalf("Failed to open template: %v", err)
	}
	defer func() { _ = r.Close() }()
	idx := utils.BuildZipIndex(&r.Reader)

	// Test adding new extensions
	usedExtensions := map[string]bool{
		"png":  true, // Likely already exists
		"webp": true, // Likely needs to be added
	}

	result, err := updateContentTypes(idx, usedExtensions)
	if err != nil {
		t.Fatalf("updateContentTypes failed: %v", err)
	}

	// Verify result is valid XML
	if !strings.Contains(string(result), "<?xml") {
		t.Error("Result missing XML header")
	}

	// Verify Types root element
	if !strings.Contains(string(result), "<Types") {
		t.Error("Result missing Types element")
	}

	// Verify extension mapping for webp was added
	if !strings.Contains(string(result), "webp") || !strings.Contains(string(result), "image/webp") {
		t.Error("Expected webp content type to be added")
	}
}

// TestUpdateContentTypes_NoNewExtensions tests when no new extensions needed
func TestUpdateContentTypes_NoNewExtensions(t *testing.T) {
	templatePath := testutil.StandardTemplatePath(t)

	r, err := zip.OpenReader(templatePath)
	if err != nil {
		t.Fatalf("Failed to open template: %v", err)
	}
	defer func() { _ = r.Close() }()

	idx := utils.BuildZipIndex(&r.Reader)

	// Empty extensions map
	usedExtensions := map[string]bool{}

	result, err := updateContentTypes(idx, usedExtensions)
	if err != nil {
		t.Fatalf("updateContentTypes failed: %v", err)
	}

	// Result should still be valid XML
	if !strings.Contains(string(result), "<?xml") {
		t.Error("Result missing XML header")
	}
}
