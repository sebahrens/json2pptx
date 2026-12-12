package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
)

// runReview implements the "review" CLI subcommand: the submit_visual_review
// MCP tool, so a deck authored on the command line can record the all-slide
// visual review the completion contract needs (go-slide-creator-rq0ju). It
// makes no model call: the caller looked at the PNGs render-thumbnails wrote
// and states the verdict per slide. The handler is the MCP tool's own, so the
// binding to the artifact hash, the image verification against the render
// cache and the rejections are identical.
func runReview() error {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	pptxPath := fs.String("pptx", "", "Path to the reviewed PPTX (required; may be the first argument)")
	pptxRevision := fs.String("pptx-revision", "", "content_hash of the reviewed PPTX, from the render response (required)")
	slidesFile := fs.String("slides", "", "JSON file with one verdict per slide, or - for stdin (required): [{\"index\":0,\"verdict\":\"approved\",\"image_path\":\"slides/slide-0.png\",\"findings\":[]}, ...]")
	reviewer := fs.String("reviewer", "", "host or manual (default host)")
	revision := fs.String("revision", "", "Authoring revision the review claims (default: the deck's current revision)")
	fs.Usage = cliDefaultUsage(fs, "review <deck.pptx> --pptx-revision <content_hash> --slides <slides.json|->",
		"Record the visual review of a rendered deck: one verdict per slide, each with the image_path (or image_sha256) render-thumbnails wrote for THIS pptx, and each open defect as a finding (P0/P1 blocks approval). Only a complete, current-revision review with verified images marks the deck visually_reviewed_current_revision. Same contract and handler as the MCP submit_visual_review; no model API is called.")
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	if *pptxPath == "" {
		fs.Usage()
		return cliMissingArg("review: the PPTX path is required")
	}
	if *pptxRevision == "" {
		return cliMissingArg("review: --pptx-revision is required (the content_hash of the reviewed pptx)")
	}
	if *slidesFile == "" {
		return cliMissingArg("review: --slides is required (a JSON array of per-slide verdicts, or - for stdin)")
	}
	var raw []byte
	var err error
	if *slidesFile == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(*slidesFile) //nolint:gosec // the path the caller named
	}
	if err != nil {
		return fmt.Errorf("review: read slides: %w", err)
	}
	var slides []any
	if err := json.Unmarshal(raw, &slides); err != nil {
		return cliInvalidArg("review: --slides must be a JSON array of {index, verdict, image_path|image_sha256, findings?}: %v", err)
	}
	args := map[string]any{
		"pptx_path":     *pptxPath,
		"pptx_revision": *pptxRevision,
		"slides":        slides,
	}
	if *reviewer != "" {
		args["reviewer"] = *reviewer
	}
	if *revision != "" {
		args["revision"] = *revision
	}
	result, err := handleSubmitVisualReview(context.Background(), mcpRequestWithArgs(args))
	if err != nil {
		return fmt.Errorf("review: %w", err)
	}
	return printMCPResultJSON(result)
}
