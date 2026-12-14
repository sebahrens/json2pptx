package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/fontdirs"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// pathsFeature is one row of `json2pptx paths`.
type pathsFeature struct {
	Name        string               `json:"name"`
	Kind        string               `json:"kind"`
	EnvVar      string               `json:"env_var,omitempty"`
	Winner      string               `json:"winner,omitempty"`
	WriteTarget string               `json:"write_target,omitempty"`
	Candidates  []userdirs.Candidate `json:"candidates"`
}

// pathsReport is the whole `json2pptx paths` output.
type pathsReport struct {
	OS   string `json:"os"`
	Home string `json:"home,omitempty"`
	// ConfigFile is the deployment config file in effect ("" for built-in
	// defaults) and ConfigSource how it was found (docs/CONFIG.md).
	ConfigFile   string         `json:"config_file,omitempty"`
	ConfigSource string         `json:"config_source,omitempty"`
	Features     []pathsFeature `json:"features"`
	// FontSearchDirs is the whole font search path in lookup order (JSON2PPTX_FONT_DIRS,
	// fonts.dirs, the data fonts directory, per-user and system font directories,
	// WSL's Windows fonts), reported with the full report or --kind fonts.
	FontSearchDirs []fontdirs.Dir `json:"font_search_dirs,omitempty"`
}

func runPaths() error {
	fs := flag.NewFlagSet("paths", flag.ContinueOnError)
	jsonOutput := fs.Bool("json", false, "Output as JSON (paths use forward slashes)")
	kind := fs.String("kind", "", "Only this location: "+strings.Join(pathsFeatureNames(), "|"))
	installDir := fs.Bool("install-dir", false, "With --kind: print only the directory an installer writes to (native separators), for scripts: the one already in use, else the write target")
	fs.Usage = cliDefaultUsage(fs, "paths [--json] [--kind "+strings.Join(pathsFeatureNames(), "|")+" [--install-dir]]",
		"Print every resolved user directory: the candidates in the order they are read, which one wins\n"+
			"(the first that exists) and where an installer writes. Overrides: the feature's env var, then\n"+
			"JSON2PPTX_{CONFIG,DATA,CACHE,STATE}_DIR, then JSON2PPTX_HOME, then the per-OS directory.")
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	rep, err := buildPathsReport(userdirs.Current(), *kind)
	if err != nil {
		return err
	}
	if *installDir {
		dir := pathsInstallDir(rep)
		if *kind == "" || dir == "" {
			return cliInvalidArg("--install-dir needs --kind and a location with a write target")
		}
		_, err := fmt.Fprintln(os.Stdout, dir)
		return err
	}
	if *jsonOutput {
		return cliPrintJSON(pathsReportSlashed(rep))
	}
	return writePathsText(os.Stdout, rep)
}

// pathsInstallDir is where an installer writes the one location report rep
// holds: the directory already in use, so an existing ~/.json2pptx keeps the
// templates it has instead of being shadowed by a new per-OS directory, else
// the write target (go-slide-creator-dc36z).
func pathsInstallDir(rep pathsReport) string {
	if len(rep.Features) != 1 {
		return ""
	}
	if f := rep.Features[0]; f.Winner != "" {
		return f.Winner
	}
	return rep.Features[0].WriteTarget
}

func pathsFeatureNames() []string {
	names := make([]string, 0, len(userdirs.Features))
	for _, f := range userdirs.Features {
		names = append(names, f.Name)
	}
	return names
}

// buildPathsReport resolves every feature (or only the named one) in env.
func buildPathsReport(env userdirs.Env, only string) (pathsReport, error) {
	rep := pathsReport{OS: env.GOOS, Home: env.Home}
	if only == "" || only == "config" {
		if d := config.DiscoverIn(env, ""); d.Path != "" {
			rep.ConfigFile, rep.ConfigSource = d.Path, d.Source
		}
	}
	if only == "" || only == "fonts" {
		rep.FontSearchDirs = fontdirs.Env{User: env, ConfigDirs: config.FontDirs(), IsWSL: env.GOOS == runtime.GOOS && fontdirs.DetectWSL()}.Dirs()
	}
	for _, f := range userdirs.Features {
		if only != "" && f.Name != only {
			continue
		}
		cands := env.Feature(f)
		row := pathsFeature{Name: f.Name, Kind: string(f.Kind), EnvVar: f.EnvVar, Candidates: cands}
		if w, ok := userdirs.First(cands); ok {
			row.Winner = w.Path
		}
		if w, ok := userdirs.WriteTarget(cands); ok {
			row.WriteTarget = w.Path
		}
		rep.Features = append(rep.Features, row)
	}
	if only != "" && len(rep.Features) == 0 {
		return rep, cliInvalidArg("unknown --kind %q (want one of %s)", only, strings.Join(pathsFeatureNames(), ", "))
	}
	return rep, nil
}

// pathsReportSlashed converts every path with filepath.ToSlash, so the JSON is
// the same text on every OS; the text view keeps native separators.
func pathsReportSlashed(rep pathsReport) pathsReport {
	out := rep
	out.Home = filepath.ToSlash(rep.Home)
	out.ConfigFile = filepath.ToSlash(rep.ConfigFile)
	out.FontSearchDirs = make([]fontdirs.Dir, len(rep.FontSearchDirs))
	for i, d := range rep.FontSearchDirs {
		d.Path = filepath.ToSlash(d.Path)
		out.FontSearchDirs[i] = d
	}
	out.Features = make([]pathsFeature, len(rep.Features))
	for i, f := range rep.Features {
		f.Winner = filepath.ToSlash(f.Winner)
		f.WriteTarget = filepath.ToSlash(f.WriteTarget)
		cands := make([]userdirs.Candidate, len(f.Candidates))
		for j, c := range f.Candidates {
			c.Path = filepath.ToSlash(c.Path)
			cands[j] = c
		}
		f.Candidates = cands
		out.Features[i] = f
	}
	return out
}

func writePathsText(w io.Writer, rep pathsReport) error {
	fmt.Fprintf(w, "os: %s\nhome: %s\n", rep.OS, rep.Home)
	if rep.ConfigFile != "" {
		fmt.Fprintf(w, "config file: %s  [%s]\n", rep.ConfigFile, rep.ConfigSource)
	}
	for _, f := range rep.Features {
		fmt.Fprintf(w, "\n%s (%s)", f.Name, f.Kind)
		if f.EnvVar != "" {
			fmt.Fprintf(w, "  override: $%s", f.EnvVar)
		}
		fmt.Fprintln(w)
		for _, c := range f.Candidates {
			mark := "  "
			if c.Path == f.Winner {
				mark = "* "
			}
			state := "missing"
			if c.Exists {
				state = "exists"
			}
			fmt.Fprintf(w, "  %s%s  [%s, %s]\n", mark, c.Path, c.Source, state)
		}
		if f.Winner == "" {
			fmt.Fprintf(w, "  none exists yet; an installer writes to %s\n", f.WriteTarget)
		}
	}
	writeFontSearchDirs(w, rep.FontSearchDirs)
	return nil
}

// writeFontSearchDirs prints the font search path, one directory per line.
func writeFontSearchDirs(w io.Writer, dirs []fontdirs.Dir) {
	if len(dirs) == 0 {
		return
	}
	fmt.Fprintln(w, "\nfont search path (scanned in this order, existing directories only)")
	for _, d := range dirs {
		state := "missing"
		if d.Exists {
			state = "exists"
		}
		fmt.Fprintf(w, "    %s  [%s, %s]\n", d.Path, d.Source, state)
	}
}
