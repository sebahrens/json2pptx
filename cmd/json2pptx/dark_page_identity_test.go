package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/templates"
)

// darkProbeParts hashes every slide and layout part of a deck, so the comparison
// ignores zip timestamps.
func darkProbeParts(t *testing.T, pptx string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(pptx)
	if err != nil {
		t.Fatalf("open %s: %v", pptx, err)
	}
	defer zr.Close()
	out := map[string]string{}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "ppt/slides/") && !strings.HasPrefix(f.Name, "ppt/slideLayouts/") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		sum := sha256.Sum256(b)
		out[f.Name] = hex.EncodeToString(sum[:])
	}
	return out
}

// The dark-page colour rules (go-slide-creator-0q0io) must leave every shipped
// template byte-identical: the probe deck (one slide of each of the 57 kinds)
// is rendered on each of the twelve embedded templates with the rules off
// (JSON2PPTX_DARK_PAGE=off) and on, and every slide part must match.
func TestDarkPageRulesLeaveShippedTemplatesByteIdentical(t *testing.T) {
	entries, err := fs.Glob(templates.Embedded, "*.pptx")
	if err != nil || len(entries) != 12 {
		t.Fatalf("want the twelve embedded templates, got %v (%v)", entries, err)
	}
	spec, err := filepath.Abs("testdata/dark_page_probe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e, ".pptx")
		t.Run(name, func(t *testing.T) {
			// The designer-grade synthetic templates carry dark masters, which
			// is what the dark-page rules exist for: their slide parts are
			// meant to differ with the rules on (go-slide-creator-ot18w).
			switch name {
			case "studio-rail", "atlas-multimaster", "harbor-artwork":
				t.Skip("carries a dark master; the byte-identity claim is for light-master templates")
			}
			t.Parallel()
			render := func(env string) (map[string]string, string, int) {
				out := filepath.Join(t.TempDir(), "r.pptx")
				stdout, stderr, code := cliRun(t, []string{"JSON2PPTX_DARK_PAGE=" + env}, "semantic", "render", spec,
					"--template", name, "--templates-dir", "../../templates", "--out", out, "--format", "json", "--output-validation", "warn")
				if code != 0 {
					return nil, stdout + stderr, code
				}
				return darkProbeParts(t, out), "", 0
			}
			offParts, offMsg, offCode := render("off")
			onParts, onMsg, onCode := render("on")
			if offCode != onCode {
				t.Fatalf("exit codes differ: off=%d on=%d\noff: %s\non: %s", offCode, onCode, offMsg, onMsg)
			}
			if offCode != 0 {
				// The probe is refused identically with and without the rules.
				if offMsg != onMsg {
					t.Errorf("refusal differs:\noff: %s\non: %s", offMsg, onMsg)
				}
				return
			}
			var diff []string
			for part, h := range offParts {
				if onParts[part] != h {
					diff = append(diff, part)
				}
			}
			sort.Strings(diff)
			if len(diff) > 0 || len(offParts) != len(onParts) {
				t.Errorf("%s: %d slide parts differ with the dark-page rules on: %v", name, len(diff), diff)
			}
		})
	}
}
