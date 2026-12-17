package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestValidatedRunFingerprintIgnoresFilenamesInText(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "appendix.txt")
	writeFingerprintFixture(t, file, "first")
	mc := newTestMC(t)
	mc.validatedRuns = newValidatedRunStore()
	title := "appendix.txt"
	input := &PresentationInput{Slides: []SlideInput{{
		Content:      []ContentInput{{Type: "text", PlaceholderID: "title", TextValue: &title}},
		SpeakerNotes: title,
	}}}
	fingerprint := func() runFingerprint {
		return mc.runFingerprints(input, nil, "template-hash", dir, specRunOptions{})
	}
	before := fingerprint()
	writeFingerprintFixture(t, file, "second")
	if after := fingerprint(); before.key == "" || before.base == "" || before.key != after.key || before.base != after.base {
		t.Fatalf("unrelated file change altered fingerprint: before=%q/%q after=%q/%q", before.key, before.base, after.key, after.base)
	}
	input.Slides[0].SpeakerNotes = "new note"
	after := fingerprint()
	if before.key == after.key || before.base != after.base {
		t.Fatal("only the full fingerprint should track a notes edit")
	}
}

func TestValidatedRunFingerprintTracksNestedPatternAssets(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JSON2PPTX_TEST_FINGERPRINT_DIR", dir)
	file := filepath.Join(dir, "photo.png")
	mc := newTestMC(t)
	mc.validatedRuns = newValidatedRunStore()
	for host, slide := range hostedPatternSlides(t, `{"name":"image-text-split","values":{"image":{"path":"${JSON2PPTX_TEST_FINGERPRINT_DIR}/photo.png","alt":"Photo"},"body":"Body"}}`) {
		t.Run(host, func(t *testing.T) {
			input := &PresentationInput{Slides: []SlideInput{slide}}
			fingerprint := func() runFingerprint {
				return mc.runFingerprints(input, nil, "template-hash", dir, specRunOptions{})
			}
			writeFingerprintFixture(t, file, "first")
			before := fingerprint()
			writeFingerprintFixture(t, file, "second")
			after := fingerprint()
			if before.key == "" || after.key == "" || before.key == after.key || before.base == after.base {
				t.Fatalf("both keys must track the resolved pattern image: before=%q/%q after=%q/%q", before.key, before.base, after.key, after.base)
			}
		})
	}
}

func TestValidatedRunFingerprintBypassesUnsupportedAssets(t *testing.T) {
	dir := t.TempDir()
	large, err := os.Create(filepath.Join(dir, "large.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := large.Truncate(maxFingerprintAssetBytes + 1); err != nil {
		_ = large.Close()
		t.Fatal(err)
	}
	if err := large.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envMaxRasterHardBytes, "134217728")
	if err := os.Mkdir(filepath.Join(dir, "directory.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := map[string]*ImageInput{
		"directory": {Path: "directory.png"},
		"oversize":  {Path: "large.png"},
		"missing":   {Path: "missing.png"},
		"url":       {URL: "https://example.test/image.png"},
	}
	if mkfifo, err := exec.LookPath("mkfifo"); err == nil {
		fifo := filepath.Join(dir, "stream.png")
		if err := exec.Command(mkfifo, fifo).Run(); err != nil { // #nosec G204 -- fixed mkfifo executable and a path in t.TempDir
			t.Fatal(err)
		}
		cases["named pipe"] = &ImageInput{Path: "stream.png"}
	}
	mc := newTestMC(t)
	mc.validatedRuns = newValidatedRunStore()
	for name, image := range cases {
		t.Run(name, func(t *testing.T) {
			input := &PresentationInput{Slides: []SlideInput{{Content: []ContentInput{{Type: "image", ImageValue: image}}}}}
			fp := mc.runFingerprints(input, nil, "template-hash", dir, specRunOptions{})
			if fp.key != "" || fp.base != "" {
				t.Fatalf("unexpected cache keys for unsupported asset: %q/%q", fp.key, fp.base)
			}
		})
	}
}

func writeFingerprintFixture(t *testing.T, file, content string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
