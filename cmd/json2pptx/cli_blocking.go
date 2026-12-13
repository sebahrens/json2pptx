package main

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// cliBlockingReasons names the refuse-class findings a rendered deck still
// carries (a PLACEHOLDER_IMAGE stand-in, a missing image, exemplar copy). The
// deck is written, so success stays true, but the CLI result must not read as
// a clean success: it says deterministic_ready false with the reasons, as the
// MCP generate_presentation response does, and the same lines go to stderr
// (go-slide-creator-k8u2t).
func cliBlockingReasons(findings []patterns.FitFinding) []string {
	var reasons []string
	count := map[string]int{}
	first := map[string]int{}
	for _, f := range findings {
		if f.Action != "refuse" {
			continue
		}
		if count[f.Code]++; count[f.Code] == 1 {
			first[f.Code] = len(reasons)
			reasons = append(reasons, f.Code+" at "+f.Path)
		}
	}
	for code, n := range count {
		if n > 1 {
			reasons[first[code]] = fmt.Sprintf("%s at %s (and %d more)", code, strings.TrimPrefix(reasons[first[code]], code+" at "), n-1)
		}
	}
	return reasons
}

// applyCLIBlocking records reasons on a generate result and logs them.
func applyCLIBlocking(out *JSONOutput, reasons []string) {
	if len(reasons) == 0 {
		return
	}
	notReady := false
	out.DeterministicReady = &notReady
	out.DeterministicBlockingReasons = reasons
	for _, r := range reasons {
		slog.Warn("deck is not final", slog.String("blocking", r))
	}
}
