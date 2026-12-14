package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// runConfig implements `json2pptx config show`: the deployment report as text
// or JSON.
func runConfig() error {
	args := os.Args[1:]
	const usage = "Usage: json2pptx config show [--json|--format json] [--config FILE] [--templates-dir DIR]\n\nPrint what this installation picked up: the config file, template directories (search order), default template, asset roots, icon sets, font directories, external tools, tool profile, skill directories and agent notes, each with its source and whether it exists."
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "-help") {
		fmt.Fprintln(os.Stdout, usage)
		return nil
	}
	if len(args) == 0 || args[0] != "show" {
		fmt.Fprintln(os.Stderr, usage)
		if len(args) == 0 {
			return cliMissingArg("config: subcommand required (show)")
		}
		return cliInvalidArg("config: unknown subcommand %q (want show)", args[0])
	}
	fs := flag.NewFlagSet("config show", flag.ContinueOnError)
	jsonOutput := fs.Bool("json", false, "Output as JSON (paths use forward slashes)")
	format := fs.String("format", "text", "Output format: text or json")
	templatesDir := templatesDirFlag(fs)
	defaultTemplateFlag(fs)
	fs.Usage = cliDefaultUsage(fs, "config show [--json|--format json] [--templates-dir DIR]",
		"Print what this installation picked up, with the source of each value\n(flag, env:NAME, file:PATH, os-default, legacy, cwd, path, well-known, builtin) and whether it exists.")
	if err := cliParse(fs, args[1:]); err != nil {
		return err
	}
	rep := buildDeploymentReport(*templatesDir)
	switch {
	case *jsonOutput || *format == "json":
		return cliPrintJSON(slashDeploymentReport(rep, ""))
	case *format != "text":
		return cliInvalidArg("--format %q: want text or json", *format)
	}
	return writeDeploymentText(os.Stdout, rep)
}

// slashDeploymentReport rewrites every path of rep with forward slashes, so the
// JSON is one text on every OS, and replaces the home directory with "~" when
// home is non-empty.
func slashDeploymentReport(rep deploymentReport, home string) deploymentReport {
	fix := func(s string) string {
		s = filepath.ToSlash(s)
		if home != "" {
			if h := filepath.ToSlash(home); h != "" && h != "/" {
				s = strings.ReplaceAll(s, h, "~")
			}
		}
		return s
	}
	setting := func(s settingReport) settingReport { s.Value = fix(s.Value); return s }
	list := func(in []settingReport) []settingReport {
		out := make([]settingReport, len(in))
		for i, s := range in {
			out[i] = setting(s)
		}
		return out
	}
	out := rep
	out.ConfigFile = setting(rep.ConfigFile)
	out.TemplateDirs = list(rep.TemplateDirs)
	out.AssetRoots = list(rep.AssetRoots)
	out.IconSets = list(rep.IconSets)
	out.FontDirs = list(rep.FontDirs)
	out.SkillDirs = list(rep.SkillDirs)
	out.CacheRoot = setting(rep.CacheRoot)
	out.DefaultTemplate = setting(rep.DefaultTemplate)
	out.ToolProfile = setting(rep.ToolProfile)
	out.AgentNotes = setting(rep.AgentNotes)
	out.Tools = make([]toolReport, len(rep.Tools))
	for i, t := range rep.Tools {
		t.Value = fix(t.Value)
		tried := make([]string, len(t.Tried))
		for j, p := range t.Tried {
			tried[j] = fix(p)
		}
		t.Tried = tried
		out.Tools[i] = t
	}
	out.Warnings = make([]deploymentWarning, len(rep.Warnings))
	for i, w := range rep.Warnings {
		w.Message = fix(w.Message)
		out.Warnings[i] = w
	}
	return out
}

func writeDeploymentText(w io.Writer, rep deploymentReport) error {
	line := func(label string, s settingReport) {
		if s.Value == "" {
			fmt.Fprintf(w, "%-18s (none)  [%s]\n", label, s.Source)
			return
		}
		fmt.Fprintf(w, "%-18s %s  [%s, %s]\n", label, s.Value, s.Source, existsWord(s.Exists))
	}
	group := func(label string, in []settingReport) {
		if len(in) == 0 {
			fmt.Fprintf(w, "%-18s (none)\n", label)
			return
		}
		for i, s := range in {
			l := ""
			if i == 0 {
				l = label
			}
			line(l, s)
		}
	}
	line("config file:", rep.ConfigFile)
	group("template dirs:", rep.TemplateDirs)
	fmt.Fprintf(w, "%-18s %v  [%s]\n", "bundled templates:", rep.BundledTemplates.Included, rep.BundledTemplates.Source)
	line("default template:", rep.DefaultTemplate)
	group("asset roots:", rep.AssetRoots)
	group("icon sets:", rep.IconSets)
	group("font dirs:", rep.FontDirs)
	line("cache root:", rep.CacheRoot)
	for i, t := range rep.Tools {
		l := ""
		if i == 0 {
			l = "tools:"
		}
		if t.Exists {
			fmt.Fprintf(w, "%-18s %s = %s  [%s]\n", l, t.Name, t.Value, t.Source)
		} else {
			fmt.Fprintf(w, "%-18s %s not found (set %s); tried %d locations\n", l, t.Name, t.EnvVar, len(t.Tried))
		}
	}
	line("tool profile:", rep.ToolProfile)
	group("skill dirs:", rep.SkillDirs)
	line("agent notes:", rep.AgentNotes)
	for _, warn := range rep.Warnings {
		fmt.Fprintf(w, "warning %s: %s\n", warn.Code, warn.Message)
	}
	return nil
}

func existsWord(b bool) string {
	if b {
		return "exists"
	}
	return "missing"
}
