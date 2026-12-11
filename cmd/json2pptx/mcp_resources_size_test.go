package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDeckResource_RefusesADeckOverTheSizeCap: a deck larger than the resource
// cap is refused with a pointer to the output directory instead of being read
// and base64-encoded whole (go-slide-creator-2o5sa).
func TestDeckResource_RefusesADeckOverTheSizeCap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "huge.pptx")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxDeckResourceBytes+1); err != nil { // sparse: no disk or memory cost
		t.Fatal(err)
	}
	mc := &mcpConfig{outputDir: dir}
	_, err := mc.readDeckResource(context.Background(), resourceRequest("json2pptx://deck/huge.pptx"))
	if err == nil || !strings.Contains(err.Error(), "output directory") {
		t.Fatalf("error = %v, want a refusal naming the output directory", err)
	}
}
