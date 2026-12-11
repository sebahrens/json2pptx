package main

import (
	"flag"
	"fmt"
	"os"
)

// runScore implements the "score" CLI subcommand.
// It outputs the same score response as the score_deck MCP tool.
func runScore() error {
	fs := flag.NewFlagSet("score", flag.ContinueOnError)

	templatesDir := templatesDirFlag(fs)
	jsonPath := fs.String("json", "", "Path to JSON input file (use - for stdin)")
	templateName := fs.String("template", "", "Template name override (uses presentation.template if omitted)")
	mode := fs.String("mode", "deterministic", "Scoring mode. Only 'deterministic' is implemented; 'with_heuristics' is reserved and currently rejected with UNSUPPORTED_MODE — use the 'inspect' subcommand on rendered thumbnails for vision-based visual QA.")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: json2pptx score --json <file.json> [options]\n\n")
		fmt.Fprintf(os.Stderr, "Score a JSON deck spec for visual quality using deterministic rules.\n")
		fmt.Fprintf(os.Stderr, "Note: this scores the JSON input spec, not a rendered .pptx file.\n\n")
		fmt.Fprintf(os.Stderr, "Examples:\n")
		fmt.Fprintf(os.Stderr, "  json2pptx score --json slides.json\n")
		fmt.Fprintf(os.Stderr, "  json2pptx score --json slides.json --template midnight-blue\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		printDoubleDashUsage(fs)
	}

	mc := cliMCPConfig(*templatesDir, "")
	return runDeckToolCLI(fs, "score", jsonPath, mc.handleScoreDeck, func(presentation any) map[string]any {
		return scoreCLIArgs(*jsonPath, presentation, *mode, *templateName)
	})
}

// scoreCLIArgs builds the score_deck arguments of a "score" run. Relative
// image and icon paths resolve against the directory of the JSON file, as in
// generate and validate: without base_dir the tool read them against the
// working directory, and `score --json examples/exhibit-callouts.json` from
// the repo root answered INPUT.IMAGE_PATH for a deck validate accepts
// (go-slide-creator-t3k06). Stdin has no directory and keeps the working one.
func scoreCLIArgs(jsonPath string, presentation any, mode, templateName string) map[string]any {
	args := map[string]any{
		"presentation": presentation,
		"mode":         mode,
	}
	if templateName != "" {
		args["template"] = templateName
	}
	if baseDir := validateBaseDir(jsonPath, ""); baseDir != "" {
		args["base_dir"] = baseDir
	}
	return args
}
