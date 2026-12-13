package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/config"
)

func manySlidesSpec(n int) string {
	var b strings.Builder
	b.WriteString(`{"meta":{"title":"Many","template":"midnight-blue"},"slides":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"kind":"section","title":"Section %d"}`, i)
	}
	b.WriteString(`]}`)
	return b.String()
}

// go-slide-creator-zvrcr: semantic/render and semantic/validate refuse a deck
// over the server's slide cap with 400, as /convert does, before rendering it.
func TestHTTPSemanticEndpointsRefuseTooManySlides(t *testing.T) {
	cfg := semanticRenderTestConfig(t)
	cfg.Server.MaxSlidesPerRequest = 3
	srv := api.NewServer(api.ServerConfig{
		TemplatesDir:        cfg.Templates.Dir,
		OutputDir:           cfg.Storage.OutputDir,
		MaxSlidesPerRequest: cfg.Server.MaxSlidesPerRequest,
		SemanticRenderer:    newHTTPSemanticRenderer(cfg),
		SemanticValidator:   newHTTPSemanticValidator(cfg),
		SemanticFindings:    finishSemanticFindingsForHTTP,
	})
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	for _, path := range []string{"/api/v1/semantic/render", "/api/v1/semantic/validate"} {
		resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader(manySlidesSpec(5)))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s with 5 slides over a cap of 3: status %d, want 400", path, resp.StatusCode)
		}
		resp, err = http.Post(ts.URL+path, "application/json", strings.NewReader(manySlidesSpec(3)))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s with 3 slides: status %d, want 200", path, resp.StatusCode)
		}
	}
}

// A render whose request context is already cancelled does no work.
func TestHTTPSemanticRenderStopsWhenClientIsGone(t *testing.T) {
	cfg := semanticRenderTestConfig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	renderer := newHTTPSemanticRenderer(cfg)
	_, err := renderer(ctx, api.SemanticRenderRequest{
		Spec: []byte(manySlidesSpec(50)), Filename: "deck.json", AssetDir: t.TempDir(), WorkDir: t.TempDir(),
		OutputDir: cfg.Storage.OutputDir, OutputFilename: "x.pptx", OutputValidation: "strict",
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("renderer error = %v, want context.Canceled", err)
	}
	entries, _ := os.ReadDir(cfg.Storage.OutputDir)
	if len(entries) != 0 {
		t.Errorf("a cancelled render wrote %d files", len(entries))
	}
}

// go-slide-creator-l8ee8: an image path outside the allowed roots gets one
// refusal whether or not the file exists.
func TestHTTPSemanticRenderRefusesOutsidePathsAlike(t *testing.T) {
	outside := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(outside); err == nil {
		outside = resolved
	}
	existing := filepath.Join(outside, "priv.png")
	if err := os.WriteFile(existing, []byte(testPNG(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(outside, "nonexistent-zzz.png")
	cfg := config.DefaultConfig()
	cfg.Templates.Dir = testTemplatesDir
	cfg.Storage.OutputDir = t.TempDir()
	ts := newSemanticRenderTestServer(t, cfg)

	var statuses []int
	var messages []string
	for _, path := range []string{existing, missing} {
		code, res := postRender(t, ts, "", "application/x-yaml", strings.NewReader(fmt.Sprintf(rawImageSemanticSpec, path)))
		statuses = append(statuses, code)
		msg := ""
		for _, d := range res.Diagnostics {
			if d.Code == "IMAGE_PATH" {
				msg = strings.ReplaceAll(d.Message, path, "<path>")
			}
		}
		messages = append(messages, msg)
	}
	if statuses[0] != http.StatusUnprocessableEntity || statuses[1] != http.StatusUnprocessableEntity {
		t.Errorf("statuses = %v, want 422 for both", statuses)
	}
	if messages[0] == "" || messages[0] != messages[1] || !strings.Contains(messages[0], "outside allowed directories") {
		t.Errorf("messages differ or lack the refusal: %q vs %q", messages[0], messages[1])
	}
}
