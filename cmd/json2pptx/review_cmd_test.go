package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A deck authored on the command line can record its visual review: the
// `review` subcommand is submit_visual_review's own handler
// (go-slide-creator-rq0ju).
func TestReviewSubcommandRecordsTheVisualReview(t *testing.T) {
	pptxPath, sha, imgs := renderReviewFixture(t)
	writeSlides := func(paths []string) string {
		slides := []map[string]any{}
		for i, p := range paths {
			slides = append(slides, map[string]any{"index": i, "verdict": "approved", "image_path": p})
		}
		body, err := json.Marshal(slides)
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "slides.json")
		if err := os.WriteFile(f, body, 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}

	// A stale revision is rejected with the MCP tool's rejection.
	if stdout, _, code := cliRun(t, nil, "review", pptxPath, "--pptx-revision", strings.Repeat("0", 64), "--slides", writeSlides(imgs)); code == 0 {
		t.Errorf("a review of a different revision was accepted:\n%s", stdout)
	}
	// Missing arguments are usage errors.
	if _, _, code := cliRun(t, nil, "review", pptxPath); code == 0 {
		t.Error("review without --pptx-revision and --slides succeeded")
	}
	if !cliRenderToolsAvailable() {
		t.Skip("the end-to-end review needs LibreOffice and ImageMagick to render the thumbnails it reviews")
	}

	// The CLI path end to end: render the thumbnails, review the PNGs written.
	slidesDir := filepath.Join(t.TempDir(), "slides")
	if stdout, stderr, code := cliRun(t, nil, "render-thumbnails", pptxPath, "--out-dir", slidesDir); code != 0 {
		t.Fatalf("render-thumbnails exited %d\n%s\n%s", code, stdout, stderr)
	}
	reviewed := []string{filepath.Join(slidesDir, "slide-0.png"), filepath.Join(slidesDir, "slide-1.png")}
	stdout, stderr, code := cliRun(t, nil, "review", pptxPath, "--pptx-revision", sha, "--slides", writeSlides(reviewed), "--reviewer", "manual")
	if code != 0 {
		t.Fatalf("review exited %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var out submitVisualReviewOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("review stdout is not the submit_visual_review response: %v\n%s", err, stdout)
	}
	if !out.OK || out.Reviewer != "manual" || out.TotalSlides != 2 || !out.ManifestUpdated || out.Status != visualReviewCompleteStatus {
		t.Errorf("review response = ok:%v reviewer:%q slides:%d manifest_updated:%v status:%q", out.OK, out.Reviewer, out.TotalSlides, out.ManifestUpdated, out.Status)
	}
}

// --out is one spelling per kind of path, and cli-map names the commands the
// help names (go-slide-creator-siwzg).
func TestCLIOutputFlagSpellingsAndCLIMapAgree(t *testing.T) {
	helpOut, helpErr, _ := cliRun(t, nil, "render-thumbnails", "-h")
	help := helpOut + helpErr
	for _, want := range []string{"--out-dir <dir>", "Output directory, the same as --out-dir"} {
		if !strings.Contains(help, want) {
			t.Errorf("render-thumbnails help lacks %q:\n%s", want, help)
		}
	}
	if strings.Contains(help, "--out slides/") || strings.Contains(help, "deprecated alias of --out]") {
		t.Errorf("render-thumbnails help still presents --out as the canonical directory flag:\n%s", help)
	}

	table, _, _ := cliRun(t, nil, "skill", "cli-map", "--tools", "all", "--format", "md")
	if !strings.Contains(table, "| `list_templates` | `json2pptx templates`, then `json2pptx skill-info` |") {
		t.Errorf("cli-map does not list both list_templates commands:\n%s", table)
	}
	if !strings.Contains(table, "json2pptx render-thumbnails <deck.pptx> --out-dir <slides-dir>") {
		t.Errorf("cli-map render_deck_thumbnails row disagrees with the help:\n%s", table)
	}
}
