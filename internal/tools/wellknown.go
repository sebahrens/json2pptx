package tools

// wellKnown lists the install locations searched after PATH, as absolute paths
// or glob patterns. Every entry is validated through LookPath, so only an
// executable file is accepted.
func (f *Finder) wellKnown(t Tool) []string {
	goos := f.goos()
	switch goos {
	case "windows":
		return f.windowsLocations(t)
	case "darwin":
		return f.unixLocations(t, goos, []string{"/opt/homebrew/bin", "/usr/local/bin"})
	default:
		return f.unixLocations(t, goos, []string{"/usr/local/bin", "/usr/bin", "/snap/bin", "/var/lib/flatpak/exports/bin", "/home/linuxbrew/.linuxbrew/bin"})
	}
}

// binNames are the executable names of t inside a bin directory.
func (f *Finder) binNames(t Tool) []string {
	names := f.pathNames(t)
	if f.goos() != "windows" {
		return names
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n == "convert" {
			continue // never a bare convert on Windows
		}
		out = append(out, n+".exe")
	}
	return out
}

func (f *Finder) home(goos string) string {
	if goos == "windows" {
		return f.getenv("USERPROFILE")
	}
	return f.getenv("HOME")
}

func (f *Finder) unixLocations(t Tool, goos string, dirs []string) []string {
	h := f.home(goos)
	if h != "" {
		dirs = append(append([]string(nil), dirs...), f.join(goos, h, ".local", "bin"))
	}
	var out []string
	switch {
	case t == Soffice && goos == "darwin":
		out = append(out, "/Applications/LibreOffice.app/Contents/MacOS/soffice")
		if h != "" {
			out = append(out, f.join(goos, h, "Applications", "LibreOffice.app", "Contents", "MacOS", "soffice"))
		}
	case t == Soffice:
		out = append(out, "/usr/lib/libreoffice/program/soffice", "/usr/lib64/libreoffice/program/soffice", "/opt/libreoffice*/program/soffice")
	case t == Inkscape && goos == "darwin":
		out = append(out, "/Applications/Inkscape.app/Contents/MacOS/inkscape")
	}
	for _, d := range dirs {
		for _, n := range f.binNames(t) {
			out = append(out, f.join(goos, d, n))
		}
	}
	return out
}

// windowsRelative is where each tool lives under an install root such as
// %ProgramFiles%; versioned directories are globbed.
var windowsRelative = map[Tool][][]string{
	Soffice:  {{"LibreOffice*", "program", "soffice.exe"}},
	Magick:   {{"ImageMagick*", "magick.exe"}},
	Pdftoppm: {{"poppler*", "Library", "bin", "pdftoppm.exe"}, {"poppler*", "bin", "pdftoppm.exe"}},
	Rsvg:     {{"librsvg*", "bin", "rsvg-convert.exe"}},
	Resvg:    {{"resvg", "resvg.exe"}},
	Inkscape: {{"Inkscape", "bin", "inkscape.exe"}},
}

func (f *Finder) windowsLocations(t Tool) []string {
	var roots []string
	for _, k := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if v := f.getenv(k); v != "" {
			roots = append(roots, v)
		}
	}
	if v := f.getenv("LOCALAPPDATA"); v != "" {
		roots = append(roots, f.join("windows", v, "Programs"))
	}
	var out []string
	seen := map[string]bool{}
	for _, root := range roots {
		for _, rel := range windowsRelative[t] {
			p := f.join("windows", append([]string{root}, rel...)...)
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	// Scoop and Chocolatey shims.
	var shims []string
	if h := f.home("windows"); h != "" {
		shims = append(shims, f.join("windows", h, "scoop", "shims"))
	}
	if v := f.getenv("ProgramData"); v != "" {
		shims = append(shims, f.join("windows", v, "chocolatey", "bin"))
	}
	for _, d := range shims {
		for _, n := range f.binNames(t) {
			out = append(out, f.join("windows", d, n))
		}
	}
	return out
}
