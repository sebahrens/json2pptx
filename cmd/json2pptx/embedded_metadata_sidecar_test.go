package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// A shipped template's metadata sidecar is extracted beside it and read by the
// ordinary loader, so a template served from the binary carries the same
// data_palette order as the one in templates/ (go-slide-creator-mo6sm).
func TestEmbeddedTemplateCarriesItsMetadataSidecar(t *testing.T) {
	withClearedTemplateEnv(t)
	path, cleanup, err := resolveTemplatePath("business-template", filepath.Join(t.TempDir(), "no-such-dir"))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "business-template"+template.MetadataSidecarSuffix)); err != nil {
		t.Fatalf("sidecar not extracted beside the embedded template: %v", err)
	}
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	md, sources, err := template.ParseMetadataSources(reader)
	if err != nil || md == nil {
		t.Fatalf("metadata: %v %v", md, err)
	}
	if !slices.ContainsFunc(sources, func(s template.MetadataSource) bool { return s.Kind == template.MetadataSourceBeside }) {
		t.Errorf("sources %v lack the beside-template sidecar", sources)
	}
	if got := strings.Join(md.DataPalette, ","); got != "accent6,accent1,accent3,accent5,accent2,accent4" {
		t.Errorf("data_palette = %s: the sidecar order did not apply", got)
	}
	report, err := template.CheckConformance(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.WarnCount() != 0 || report.FailCount() != 0 {
		t.Errorf("conformance of the embedded template: %d FAIL, %d WARN: %#v", report.FailCount(), report.WarnCount(), report.Checks)
	}
}

// A shipped template without a sidecar extracts alone.
func TestEmbeddedTemplateWithoutSidecarExtractsAlone(t *testing.T) {
	withClearedTemplateEnv(t)
	path, cleanup, err := resolveTemplatePath("midnight-blue", filepath.Join(t.TempDir(), "no-such-dir"))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("extraction dir holds %d entries (err %v), want only the template", len(entries), err)
	}
}
