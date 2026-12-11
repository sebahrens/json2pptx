package main

import (
	"flag"
	"fmt"
	"os"
)

// runAnalyzeRhythm implements the "analyze-rhythm" CLI subcommand.
func runAnalyzeRhythm() error {
	fs := flag.NewFlagSet("analyze-rhythm", flag.ContinueOnError)

	jsonPath := fs.String("json", "", "Path to JSON input file (use - for stdin)")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: json2pptx analyze-rhythm --json <file.json>\n\n")
		fmt.Fprintf(os.Stderr, "Analyze deck visual rhythm — pattern runs, density variation, accent balance.\n\n")
		fmt.Fprintf(os.Stderr, "Examples:\n")
		fmt.Fprintf(os.Stderr, "  json2pptx analyze-rhythm --json slides.json\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		printDoubleDashUsage(fs)
	}

	return runDeckToolCLI(fs, "analyze-rhythm", jsonPath, handleAnalyzeDeckRhythm, func(presentation any) map[string]any {
		return map[string]any{"presentation": presentation}
	})
}
