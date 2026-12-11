package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/sebahrens/json2pptx/internal/stencil"
)

// validateStencilsResult is the --json output of validate-stencils.
type validateStencilsResult struct {
	Valid    bool            `json:"valid"`
	Pack     string          `json:"pack"`
	Stencils []stencil.Info  `json:"stencils"`
	Issues   []stencil.Issue `json:"issues"`
	Counts   map[string]int  `json:"counts"`
}

// runValidateStencils checks a stencil pack (docs/STENCILS.md): slot paths,
// item groups, theme colours, relationships and media.
func runValidateStencils() error {
	fs := flag.NewFlagSet("validate-stencils", flag.ContinueOnError)
	strict := fs.Bool("strict", false, "fail on warnings, not just errors")
	jsonOutput := fs.Bool("json", false, "output as JSON")
	fs.Usage = cliDefaultUsage(fs, "validate-stencils [options] <pack.stencils.pptx|template.pptx>",
		"Check a stencil pack: unique slot paths, consistent item groups, scheme colours, resolvable relationships. Given a template path, checks the pack next to it.")
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: json2pptx validate-stencils [--strict] [--json] <pack.stencils.pptx>")
	}
	packPath := fs.Arg(0)
	if !strings.HasSuffix(packPath, stencil.PackSuffix) && stencil.Exists(packPath) {
		packPath = stencil.PackPathFor(packPath)
	}
	pack, err := stencil.LoadPackFile(packPath)
	if err != nil {
		return fmt.Errorf("load stencil pack: %w", err)
	}

	res := validateStencilsResult{Pack: packPath, Stencils: pack.List(), Issues: pack.Issues, Counts: map[string]int{"error": 0, "warning": 0}}
	if res.Issues == nil {
		res.Issues = []stencil.Issue{}
	}
	for _, is := range pack.Issues {
		res.Counts[string(is.Severity)]++
	}
	res.Valid = res.Counts["error"] == 0 && (!*strict || res.Counts["warning"] == 0)

	if *jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return err
		}
	} else {
		fmt.Printf("Stencil pack: %s\n", packPath)
		for _, info := range res.Stencils {
			fmt.Printf("  %-28s %-10s %d slot(s)  %s\n", info.ID, info.Kind, len(info.Slots), info.Description)
		}
		for _, is := range res.Issues {
			fmt.Println(is.String())
		}
		fmt.Printf("%d stencil(s), %d error(s), %d warning(s)\n", len(res.Stencils), res.Counts["error"], res.Counts["warning"])
	}
	if !res.Valid {
		return fmt.Errorf("stencil pack validation failed")
	}
	return nil
}
