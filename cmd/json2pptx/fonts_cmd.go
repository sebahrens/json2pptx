package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/fontdirs"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// runFonts implements `json2pptx fonts`: report whether Carlito (the open
// Calibri clone LibreOffice renders Calibri templates with) is installed on the
// engine's font search path, and with --install write it to a font directory.
func runFonts() error {
	fs := flag.NewFlagSet("fonts", flag.ContinueOnError)
	install := fs.Bool("install", false, "Write the embedded Carlito faces (Regular, Bold) and their license to a font directory")
	check := fs.Bool("check", false, "Exit non-zero when Carlito is not found on the font search path")
	dest := fs.String("dest", "", "With --install: the font directory to write (default: the per-user OS font directory, see --install-dir)")
	installDir := fs.Bool("install-dir", false, "Print the default --install directory and exit, for scripts")
	fs.Usage = cliDefaultUsage(fs, "fonts [--check] [--install [--dest DIR]] [--install-dir]",
		"Carlito is the metric-compatible clone of Calibri. Without it a Calibri template renders in LibreOffice\n"+
			"wider than the engine measured. The font search path is JSON2PPTX_FONT_DIRS, fonts.dirs of the config\n"+
			"file, the data fonts directory, then the per-user and system font directories (json2pptx paths --kind fonts).")
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	env := fontdirs.Current(config.FontDirs())
	target := *dest
	if target == "" {
		target = env.InstallDir()
	}
	if *installDir {
		if target == "" {
			return cliInvalidArg("no per-user font directory on this host; pass --dest")
		}
		_, err := fmt.Fprintln(os.Stdout, target)
		return err
	}
	if *install {
		return installFonts(os.Stdout, target, target == env.InstallDir())
	}
	return reportFonts(os.Stdout, *check)
}

// carlitoInstalled reports whether Carlito resolves from the font search path
// (not from the copy embedded in the binary, which only serves measurement).
func carlitoInstalled() bool {
	_, resolved, substituted := fontcache.Resolve("Carlito", "")
	return !substituted && resolved == "Carlito"
}

func reportFonts(w io.Writer, check bool) error {
	if carlitoInstalled() {
		fmt.Fprintln(w, "Carlito: installed")
		return nil
	}
	fmt.Fprintln(w, "Carlito: not found on the font search path (json2pptx paths --kind fonts); run: json2pptx fonts --install")
	if check {
		return fmt.Errorf("carlito is not installed")
	}
	return nil
}

func installFonts(w io.Writer, dir string, osVisible bool) error {
	if dir == "" {
		return cliInvalidArg("no per-user font directory on this host; pass --dest")
	}
	files, err := fontdirs.InstallCarlito(dir)
	if err != nil {
		return fmt.Errorf("install Carlito into %s: %w", dir, err)
	}
	refreshFontCache(dir)
	if osVisible && runtime.GOOS == "windows" {
		registerWindowsFonts(files)
	}
	fmt.Fprintf(w, "Installed Carlito (%d files) into %s\n", len(files), dir)
	return nil
}

// refreshFontCache asks fontconfig to rescan dir on Linux, best effort: other
// hosts pick a new file up on their own.
func refreshFontCache(dir string) {
	if runtime.GOOS != "linux" {
		return
	}
	if p, err := exec.LookPath("fc-cache"); err == nil {
		_ = exec.Command(p, "-f", dir).Run() //nolint:gosec // fixed binary, our own directory argument
	}
}

// registerWindowsFonts registers per-user fonts under HKCU, which Windows (and
// so LibreOffice) needs before it lists a face copied into the user font
// directory. Best effort: the copy alone is already on the engine's search path.
func registerWindowsFonts(files []string) {
	const key = `HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts`
	names := map[string]string{
		"Carlito-Regular.ttf": "Carlito Regular (TrueType)",
		"Carlito-Bold.ttf":    "Carlito Bold (TrueType)",
	}
	for _, f := range files {
		if name, ok := names[filepath.Base(f)]; ok {
			_ = exec.Command("reg", "add", key, "/v", name, "/t", "REG_SZ", "/d", f, "/f").Run() //nolint:gosec // fixed binary and value names
		}
	}
}
