package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func copyTemplateForOnboard(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), name+".pptx"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), name+".pptx")
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestOnboardTemplateDraftCheckApply(t *testing.T) {
	tpl := copyTemplateForOnboard(t, "midnight-blue")
	out := filepath.Join(t.TempDir(), "onb")
	before, _ := os.ReadFile(tpl)

	// --check before onboarding: the shipped template has no catalog.
	var buf bytes.Buffer
	if err := runOnboard(onboardOptions{TemplatePath: tpl, Check: true}, &buf); err == nil || !strings.Contains(err.Error(), "undescribed") {
		t.Fatalf("check on an uncatalogued template = %v, want a failure", err)
	}

	// Drafting never modifies the template.
	buf.Reset()
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, JSON: true}, &buf); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(tpl); !bytes.Equal(before, after) {
		t.Fatal("drafting modified the template")
	}
	var res onboardResult
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil {
		t.Fatalf("summary is not JSON: %v\n%s", err, buf.String())
	}
	if res.Layouts == 0 || res.Proposed != res.Layouts || res.Applied {
		t.Errorf("summary = %+v", res)
	}
	for _, p := range []string{"layout_hints.draft.json", "contact-sheet/index.html", "contact-sheet/index.md"} {
		if _, err := os.Stat(filepath.Join(out, p)); err != nil {
			t.Errorf("missing %s: %v", p, err)
		}
	}
	page, _ := os.ReadFile(filepath.Join(out, "contact-sheet", "index.html"))
	if !strings.Contains(string(page), "wireframes only") || !strings.Contains(string(page), "idx 0") {
		t.Errorf("contact sheet lacks the degrade note or slot labels")
	}

	// --apply embeds the catalog and the engine validates it.
	buf.Reset()
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, Apply: true, AcceptUnreviewed: true}, &buf); err != nil {
		t.Fatal(err)
	}
	r, err := template.OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	v := template.ValidateTemplateMetadata(r, true)
	_ = r.Close()
	if !v.Valid || v.Metadata == nil || len(v.Metadata.LayoutHints) != res.Layouts {
		t.Fatalf("applied template invalid or incomplete: %v", v.AllIssues())
	}

	// A re-run reports no drift; --check now passes.
	buf.Reset()
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, JSON: true}, &buf); err != nil {
		t.Fatal(err)
	}
	var again onboardResult
	if err := json.Unmarshal(buf.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if !again.Drift.Empty() || again.Proposed != 0 {
		t.Errorf("re-run after apply: %+v", again)
	}
	if err := runOnboard(onboardOptions{TemplatePath: tpl, Check: true}, &bytes.Buffer{}); err != nil {
		t.Errorf("check after apply: %v", err)
	}
}

// --apply --sidecar writes the catalog beside the template in the metadata
// sidecar shape and leaves the designer's file byte-identical; the summary
// names the kinds no layout is bound to (go-slide-creator-gj1lm).
func TestOnboardTemplateApplyToSidecar(t *testing.T) {
	tpl := copyTemplateForOnboard(t, "midnight-blue")
	before, _ := os.ReadFile(tpl)
	side := onboardSidecarPath(tpl)
	if err := os.WriteFile(side, []byte(`{"version":"1.0","design_note":"leave this alone"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: filepath.Join(t.TempDir(), "onb"), NoPreview: true, Apply: true, AcceptUnreviewed: true, Sidecar: true, JSON: true}, &buf); err != nil {
		t.Fatalf("apply to sidecar: %v", err)
	}
	if after, _ := os.ReadFile(tpl); !bytes.Equal(before, after) {
		t.Fatal("--sidecar modified the template")
	}
	var res onboardResult
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.Applied || res.Output != side {
		t.Errorf("summary = applied %v output %q, want the sidecar %q", res.Applied, res.Output, side)
	}
	raw, err := os.ReadFile(side)
	if err != nil || !strings.Contains(string(raw), `"layout_hints"`) {
		t.Fatalf("sidecar: %v %s", err, raw)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil || string(doc["design_note"]) != `"leave this alone"` {
		t.Fatalf("unrelated metadata was lost: %s (%v)", raw, err)
	}
	if len(res.KindsUnbound) == 0 {
		t.Error("a template with no bound kinds must report the kinds that still draw")
	}
	// The next run reads the sidecar as the existing catalog.
	rr, err := template.OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	if md, err := template.ParseMetadata(rr); err != nil || md == nil || len(md.LayoutHints) != res.Layouts {
		t.Errorf("sidecar loads back as %v hints (%v), want %d", md, err, res.Layouts)
	}
}

func TestOnboardSidecarApplyFailurePreservesDestination(t *testing.T) {
	for _, tc := range []struct{ name, sidecar, override, wantError string }{
		{"unsupported existing version", `{"version":"999.0","design_note":"keep me"}`, "", "unsupported metadata version"},
		{"invalid override with no destination", "", `{"version":"999.0"}`, "unsupported metadata version"},
		{"override removes the drafted catalog", `{"version":"1.0","design_note":"keep me"}`, `{"layout_hints":null}`, "does not load back as the drafted catalog"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl := copyTemplateForOnboard(t, "midnight-blue")
			sidecar := onboardSidecarPath(tpl)
			if tc.sidecar != "" {
				if err := os.WriteFile(sidecar, []byte(tc.sidecar), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.override != "" {
				override := filepath.Join(t.TempDir(), "override.json")
				if err := os.WriteFile(override, []byte(tc.override), 0o600); err != nil {
					t.Fatal(err)
				}
				template.SetMetadataOverride(override)
				t.Cleanup(func() { template.SetMetadataOverride("") })
			}
			opts := onboardOptions{TemplatePath: tpl, OutDir: t.TempDir(), NoPreview: true,
				Apply: true, AcceptUnreviewed: true, Sidecar: true}
			if err := runOnboard(opts, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("apply error = %v, want %q", err, tc.wantError)
			}
			got, err := os.ReadFile(sidecar)
			if tc.sidecar == "" {
				if !os.IsNotExist(err) {
					t.Fatalf("failed apply published %q, read error %v", got, err)
				}
			} else if err != nil || string(got) != tc.sidecar {
				t.Fatalf("failed apply changed sidecar to %q, read error %v", got, err)
			}
		})
	}
}
