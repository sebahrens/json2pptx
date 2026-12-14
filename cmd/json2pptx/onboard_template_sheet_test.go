package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/onboard"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

func writeBigOnboardTemplate(t *testing.T, dir string, opts bigtemplate.Options) string {
	t.Helper()
	f := bigtemplate.MustBuild(t, opts)
	p := filepath.Join(dir, "big.pptx")
	if err := os.WriteFile(p, f.Bytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// The large fixture: a draft covering every layout, paged PNG pages, reviewed
// entries kept across a renumbering, and --check after --apply.
func TestOnboardTemplateLargeFixturePagesReviewedAndCheck(t *testing.T) {
	work := t.TempDir()
	opts := bigtemplate.DefaultOptions()
	opts.Hints = false
	tpl := writeBigOnboardTemplate(t, work, opts)
	out := filepath.Join(work, "onb")

	var buf bytes.Buffer
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, JSON: true}, &buf); err != nil {
		t.Fatal(err)
	}
	var res onboardResult
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Layouts != 66 || len(res.SheetPages) < 2 {
		t.Fatalf("layouts=%d pages=%v, want 66 layouts on several PNG pages", res.Layouts, res.SheetPages)
	}
	for _, p := range res.SheetPages {
		fh, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		_, err = png.Decode(fh)
		_ = fh.Close()
		if err != nil {
			t.Errorf("%s is not a PNG: %v", p, err)
		}
	}
	md, _ := os.ReadFile(filepath.Join(out, "contact-sheet", "index.md"))
	if rows := strings.Count(string(md), "| slideLayout"); !strings.Contains(string(md), "(sheet-01.png)") || rows != 66 {
		t.Errorf("index.md must link the pages and list all 66 layouts (found %d rows)", rows)
	}

	// A person reviews one entry in the sidecar.
	sidecar := filepath.Join(out, onboardSidecarName)
	var draft onboard.Draft
	raw, _ := os.ReadFile(sidecar)
	if err := json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	var pick string
	for k := range draft.LayoutHints {
		pick = k
		break
	}
	h := draft.LayoutHints[pick]
	h.Reviewed, h.IntendedUse = true, "written by a person"
	draft.LayoutHints[pick] = h
	raw, _ = json.Marshal(&draft)
	if err := os.WriteFile(sidecar, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// Renumber the layouts in the file: reviewed entries survive, no drift.
	renum := opts
	renum.ShuffleNumbers, renum.ShuffleZip = false, false
	writeBigOnboardTemplate(t, work, renum)
	buf.Reset()
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, JSON: true}, &buf); err != nil {
		t.Fatal(err)
	}
	var again onboardResult
	if err := json.Unmarshal(buf.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if !again.Drift.Empty() || again.KeptReviewed != 1 {
		t.Errorf("after renumbering: drift=%+v kept_reviewed=%d, want none and 1", again.Drift, again.KeptReviewed)
	}
	raw, _ = os.ReadFile(sidecar)
	var after onboard.Draft
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatal(err)
	}
	// The reviewed entry follows its layout, which renumbering may have put
	// under another key: find it by the layout's name, not by the old key.
	nameOf := func(d onboard.Draft, key string) string {
		for _, e := range d.Entries {
			if e.Key == key {
				return e.Name
			}
		}
		return ""
	}
	var kept []string
	for k, h := range after.LayoutHints {
		if h.Reviewed && h.IntendedUse == "written by a person" {
			kept = append(kept, k)
		}
	}
	if len(kept) != 1 {
		t.Fatalf("reviewed entry %q: want it kept under exactly one key, found %v", pick, kept)
	}
	if was, now := nameOf(draft, pick), nameOf(after, kept[0]); was == "" || was != now {
		t.Errorf("reviewed entry moved from layout %q (%s) to %q (%s)", was, pick, now, kept[0])
	}

	// --apply then --check passes.
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, Apply: true, AcceptUnreviewed: true}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := runOnboard(onboardOptions{TemplatePath: tpl, Check: true}, &bytes.Buffer{}); err != nil {
		t.Errorf("check after apply: %v", err)
	}
	// A template with one more layout is not described by that catalog.
	more := opts
	more.Layouts = 67
	more.Hints = false
	grown := writeBigOnboardTemplate(t, t.TempDir(), more)
	if err := runOnboard(onboardOptions{TemplatePath: grown, Check: true}, &bytes.Buffer{}); err == nil {
		t.Error("check on an uncatalogued template must fail")
	}
}

// With a renderer the sheet carries the real layout thumbnails.
func TestOnboardTemplateRendersThumbnailsWhenLibreOfficeIsAvailable(t *testing.T) {
	if _, err := render.OfficeCommand(); err != nil {
		t.Skip("LibreOffice (soffice) not available: the rendered contact sheet needs it")
	}
	if _, err := render.ImageMagickCommand(); err != nil {
		t.Skip("ImageMagick not available: layout previews need it")
	}
	tpl := copyTemplateForOnboard(t, "midnight-blue")
	out := filepath.Join(t.TempDir(), "onb")
	var buf bytes.Buffer
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, JSON: true}, &buf); err != nil {
		t.Fatal(err)
	}
	var res onboardResult
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Previews != res.Layouts || len(res.SheetPages) == 0 {
		t.Errorf("previews=%d layouts=%d pages=%d", res.Previews, res.Layouts, len(res.SheetPages))
	}
	if _, err := os.Stat(filepath.Join(out, "contact-sheet", "previews", "slideLayout1.png")); err != nil {
		t.Error(err)
	}
}
