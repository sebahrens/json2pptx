package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/generator"
)

func TestRefusedStagedRenderPreservesConcurrentOutput(t *testing.T) {
	for _, prior := range []string{"", "prior deck"} {
		t.Run(fmt.Sprintf("existing=%v", prior != ""), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "shared.pptx")
			if prior != "" {
				writeStagedTestDeck(t, path, prior)
			}
			trial, err := stageDeckOutput(path)
			if err != nil {
				t.Fatal(err)
			}
			writeStagedTestDeck(t, trial.path, "refused trial")
			winner, err := stageDeckOutput(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(winner.discard)
			writeStagedTestDeck(t, winner.path, "winning deck")
			overwrote, err := winner.publish(context.Background())
			if err != nil || overwrote != (prior != "") {
				t.Fatalf("publish = %v, %v", overwrote, err)
			}
			trial.discard()
			requireStagedTestDeck(t, path, "winning deck")
			if _, err := os.Stat(trial.path); !os.IsNotExist(err) {
				t.Fatalf("refused candidate was not removed: %v", err)
			}
		})
	}
}

func TestSemanticRenderPublishesOnlySelectedCandidate(t *testing.T) {
	stop := errors.New("retry refused")
	for _, mode := range []string{"fresh", "overwrite", "refused", "refused with no prior output", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			opts := RenderOptions{OutputDir: dir, OutputFilename: "output.pptx"}
			input := &PresentationInput{}
			path := runnerOutputPath(input, opts)
			hasPrior := mode != "fresh" && mode != "refused with no prior output"
			if hasPrior {
				writeStagedTestDeck(t, path, "prior deck")
			}
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			res, cleanup, err := stageSemanticRender(ctx, input, opts, func(private RenderOptions) (RenderResult, func(), error) {
				candidatePath := runnerOutputPath(input, private)
				writeStagedTestDeck(t, candidatePath, "first retry")
				if !hasPrior {
					if _, err := os.Stat(path); !os.IsNotExist(err) {
						t.Fatalf("first attempt appeared at destination: %v", err)
					}
				} else {
					requireStagedTestDeck(t, path, "prior deck")
				}
				if mode == "refused" || mode == "refused with no prior output" {
					return RenderResult{}, func() {}, stop
				}
				writeStagedTestDeck(t, candidatePath, "selected deck")
				if mode == "cancelled" {
					cancel()
				}
				return RenderResult{OutputPath: candidatePath, Overwrote: true, GenResult: &generator.GenerationResult{OutputPath: candidatePath}}, func() {}, nil
			})
			defer cleanup()
			switch mode {
			case "refused", "refused with no prior output", "cancelled":
				want := stop
				if mode == "cancelled" {
					want = context.Canceled
				}
				if !errors.Is(err, want) || res.OutputPath != "" || res.Overwrote {
					t.Fatalf("failed render reported publication: %+v, %v", res, err)
				}
				if hasPrior {
					requireStagedTestDeck(t, path, "prior deck")
				} else if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("failed render left a destination: %v", err)
				}
			default:
				if err != nil || res.Overwrote != (mode == "overwrite") || res.OutputPath != path || res.GenResult.OutputPath != path {
					t.Fatalf("unexpected render result: %+v, %v", res, err)
				}
				requireStagedTestDeck(t, path, "selected deck")
			}
		})
	}
}

func TestValidatedRunAdmissionRejectsAnotherWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shared.pptx")
	var mc mcpConfig
	mc.validatedRuns = newValidatedRunStore()
	fp := runFingerprint{key: "A", base: "base", notes: []string{"original"}}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte("deck A")))
	res := semanticRenderResult{OutputPath: path, OK: true, ContentHash: hash, SlideCount: 1}
	writeStagedTestDeck(t, path, "deck A")
	winner, err := stageDeckOutput(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(winner.discard)
	writeStagedTestDeck(t, winner.path, "deck B")
	if _, err := winner.publish(context.Background()); err != nil {
		t.Fatal(err)
	}

	mc.keepValidatedRun(fp, res)
	if mc.validatedRuns.get(fp.key) != nil || mc.validatedRuns.sameBase(fp.base, "other") != nil {
		t.Fatal("unrelated bytes entered the cache")
	}
	writeStagedTestDeck(t, path, "deck A")
	mc.keepValidatedRun(fp, res)
	replayed := filepath.Join(dir, "promoted.pptx")
	got, ok, err := mc.promoteValidatedRun(context.Background(), fp.key, replayed, time.Now())
	if err != nil || !ok || got.ContentHash != hash {
		t.Fatalf("matching bytes were not promoted with their digest: %+v", got)
	}
	requireStagedTestDeck(t, replayed, "deck A")
}

func writeStagedTestDeck(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func requireStagedTestDeck(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("deck = %q, %v, want %q", got, err, want)
	}
}
