package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --apply refuses to embed a draft whose entries still need review, and
// --accept-unreviewed embeds it with a warning (go-slide-creator-xw59c);
// --output leaves the input untouched (go-slide-creator-v5y2n).
// The draft of studio-rail has entries needing review (so does harbor-artwork);
// midnight-blue, warm-coral and atlas-multimaster onboard without any.
func TestOnboardTemplateApplyRefusesUnreviewedAndWritesOutput(t *testing.T) {
	tpl := copyTemplateForOnboard(t, "studio-rail")
	out := filepath.Join(t.TempDir(), "onb")
	before, _ := os.ReadFile(tpl)
	branded := filepath.Join(t.TempDir(), "branded.pptx")

	var buf bytes.Buffer
	err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, Apply: true, Output: branded}, &buf)
	if err == nil || !strings.Contains(err.Error(), "still need review") || !strings.Contains(err.Error(), "--accept-unreviewed") {
		t.Fatalf("apply of an unreviewed draft = %v, want a refusal naming --accept-unreviewed", err)
	}
	var coded *cliCodedError
	if !errors.As(err, &coded) {
		t.Errorf("the refusal must be a coded CLI error (exit 2), got %T", err)
	}
	if _, serr := os.Stat(branded); serr == nil {
		t.Error("the refused apply wrote --output")
	}
	if after, _ := os.ReadFile(tpl); !bytes.Equal(before, after) {
		t.Fatal("the refused apply modified the template")
	}
	if _, serr := os.Stat(filepath.Join(out, "layout_hints.draft.json")); serr != nil {
		t.Errorf("the draft must still be written for review: %v", serr)
	}

	buf.Reset()
	if err := runOnboard(onboardOptions{TemplatePath: tpl, OutDir: out, NoPreview: true, Apply: true, Output: branded, AcceptUnreviewed: true}, &buf); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(tpl); !bytes.Equal(before, after) {
		t.Error("--output must leave the input template untouched")
	}
	if !strings.Contains(buf.String(), "were not reviewed") || !strings.Contains(buf.String(), branded) {
		t.Errorf("summary lacks the unreviewed warning or the output path:\n%s", buf.String())
	}
	if err := runOnboard(onboardOptions{TemplatePath: branded, Check: true}, &bytes.Buffer{}); err != nil {
		t.Errorf("check of the branded copy: %v", err)
	}
}
