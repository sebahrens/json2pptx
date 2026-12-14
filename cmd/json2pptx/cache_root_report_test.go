package main

import (
	"path/filepath"
	"testing"
)

// go-slide-creator-9cbwe: config show / get_capabilities name the one cache
// root, and JSON2PPTX_CACHE_DIR moves it.
func TestDeploymentReportNamesTheCacheRoot(t *testing.T) {
	deploymentEnv(t)
	root := filepath.Join(t.TempDir(), "cr")
	t.Setenv("JSON2PPTX_CACHE_DIR", root)
	rep := buildDeploymentReport("")
	if rep.CacheRoot.Value != root || rep.CacheRoot.Source != "kind-env" {
		t.Errorf("cache root = %+v, want %s from kind-env", rep.CacheRoot, root)
	}
}
