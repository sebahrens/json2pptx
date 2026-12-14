package main

import (
	"os"
	"strings"

	"github.com/sebahrens/json2pptx/internal/config"
)

// ownConfigFlag are the commands that declare --config themselves.
var ownConfigFlag = map[string]bool{"generate": true, "mcp": true, "serve": true}

// hoistConfigFlag gives every other command the same --config FILE flag
// (J2P-003): it removes the flag from args and exports it as JSON2PPTX_CONFIG,
// the highest-precedence discovery source below the flag itself, so
// config.Load("") in any code path reads that file. Both "--config F" and
// "--config=F" (one or two dashes) are accepted. Parsing stops at "--".
func hoistConfigFlag(subcmd string, args []string) []string {
	if ownConfigFlag[subcmd] {
		return args
	}
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i:]...)
		}
		name := strings.TrimLeft(a, "-")
		isFlag := strings.HasPrefix(a, "-") && (name == "config" || strings.HasPrefix(name, "config="))
		if !isFlag {
			out = append(out, a)
			continue
		}
		if v, ok := strings.CutPrefix(name, "config="); ok {
			_ = os.Setenv(config.EnvConfig, v)
		} else if i+1 < len(args) {
			i++
			_ = os.Setenv(config.EnvConfig, args[i])
		}
	}
	return out
}
