package fontdirs

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sebahrens/json2pptx/svggen/fonts"
)

// InstallDir is where `json2pptx fonts --install` writes by default: the
// per-user font directory the OS itself scans, so LibreOffice (which renders
// the previews) and PowerPoint see the same face the engine measured with:
//
//	Windows  %LOCALAPPDATA%\Microsoft\Windows\Fonts
//	macOS    ~/Library/Fonts
//	Linux    $XDG_DATA_HOME|~/.local/share/fonts, then json2pptx/
//
// "" when the host has no usable home or LOCALAPPDATA. Every directory returned
// is also on the engine's own search path (os-user-fonts).
func (e Env) InstallDir() string {
	user := e.userFontDirs()
	if len(user) == 0 || user[0] == "" {
		return ""
	}
	if e.User.GOOS == "windows" || e.User.GOOS == "darwin" {
		return user[0]
	}
	return filepath.Join(user[0], "json2pptx")
}

// carlitoFiles are the shipped Carlito faces: the open, metric-compatible clone
// of Calibri (SIL Open Font License, text shipped with the faces).
func carlitoFiles() map[string][]byte {
	return map[string][]byte{
		"Carlito-Regular.ttf": fonts.CarlitoRegular,
		"Carlito-Bold.ttf":    fonts.CarlitoBold,
		"Carlito-OFL.txt":     fonts.CarlitoLicense,
	}
}

// InstallCarlito writes the embedded Carlito faces and their license into dir
// and returns the files written, in a stable order.
func InstallCarlito(dir string) ([]string, error) {
	if dir == "" {
		return nil, fmt.Errorf("no font directory to install into")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	for _, name := range []string{"Carlito-Regular.ttf", "Carlito-Bold.ttf", "Carlito-OFL.txt"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, carlitoFiles()[name], 0o644); err != nil {
			return written, err
		}
		written = append(written, p)
	}
	return written, nil
}
