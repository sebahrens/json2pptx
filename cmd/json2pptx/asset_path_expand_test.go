package main

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/userdirs"
)

func testAssetEnv(goos, home string, vars map[string]string, existing ...string) assetPathEnv {
	have := map[string]bool{}
	for _, p := range existing {
		have[p] = true
	}
	return assetPathEnv{
		goos: goos,
		home: home,
		lookup: func(k string) (string, bool) {
			v, ok := vars[k]
			return v, ok
		},
		dirs: userdirs.Env{
			GOOS:   goos,
			Home:   home,
			Getenv: func(k string) string { return vars[k] },
			Exists: func(p string) bool { return have[p] },
		},
	}
}

// TestExpandAssetPath_WindowsAndPerOS covers J2P-016: "~\", USERPROFILE,
// LOCALAPPDATA, APPDATA and %VAR% on Windows, HOME falling back to the home
// directory, and the no-leak rule on every OS. The OS and home are injected so
// the Windows branches run on any host; on a Linux host filepath.Join uses "/",
// so expected values are built with filepath.Join as well.
func TestExpandAssetPath_WindowsAndPerOS(t *testing.T) {
	const winHome = `C:\Users\x`
	win := map[string]string{
		"USERPROFILE":  winHome,
		"LOCALAPPDATA": `C:\Users\x\AppData\Local`,
		"APPDATA":      `C:\Users\x\AppData\Roaming`,
		"TOKEN":        "sk-secret",
	}
	cases := []struct {
		name      string
		env       assetPathEnv
		in        string
		wantOut   string
		wantUnset string
	}{
		{"tilde backslash on windows", testAssetEnv("windows", winHome, win), `~\Pictures\logo.svg`,
			filepath.Join(winHome, "Pictures", "logo.svg"), ""},
		{"tilde slash on windows", testAssetEnv("windows", winHome, win), `~/Pictures/logo.svg`,
			filepath.Join(winHome, "Pictures", "logo.svg"), ""},
		{"tilde backslash stays literal on linux", testAssetEnv("linux", "/home/x", nil), `~\odd`, `~\odd`, ""},
		{"percent USERPROFILE", testAssetEnv("windows", winHome, win), `%USERPROFILE%\logo.svg`, winHome + `\logo.svg`, ""},
		{"percent lower case name", testAssetEnv("windows", winHome, win), `%localappdata%\x`, "", "localappdata"},
		{"dollar LOCALAPPDATA on windows", testAssetEnv("windows", winHome, win), `$LOCALAPPDATA/icons`, `C:\Users\x\AppData\Local/icons`, ""},
		{"braced APPDATA on windows", testAssetEnv("windows", winHome, win), `${APPDATA}/x`, `C:\Users\x\AppData\Roaming/x`, ""},
		{"percent is literal on linux", testAssetEnv("linux", "/home/x", nil), `100%USERPROFILE%`, `100%USERPROFILE%`, ""},
		{"USERPROFILE not allowed on linux", testAssetEnv("linux", "/home/x", map[string]string{"USERPROFILE": "/u"}), `$USERPROFILE/x`, "", "USERPROFILE"},
		{"HOME unset falls back to home dir", testAssetEnv("windows", winHome, win), `$HOME/x.svg`, winHome + `/x.svg`, ""},
		{"percent HOME unset falls back", testAssetEnv("windows", winHome, win), `%HOME%\x.svg`, winHome + `\x.svg`, ""},
		{"HOME set wins", testAssetEnv("linux", "/home/x", map[string]string{"HOME": "/other"}), `$HOME/x`, "/other/x", ""},
		{"arbitrary var still refused on windows", testAssetEnv("windows", winHome, win), `%TOKEN%\x`, "", "TOKEN"},
		{"arbitrary var still refused on linux", testAssetEnv("linux", "/h", map[string]string{"TOKEN": "sk-secret"}), `/$TOKEN`, "", "TOKEN"},
		{"percent value is not rescanned", testAssetEnv("windows", winHome, map[string]string{"JSON2PPTX_X": "$TOKEN", "TOKEN": "sk-secret"}), `%JSON2PPTX_X%`, "$TOKEN", ""},
		{"JSON2PPTX_ASSETS unset resolves to the per-OS root",
			testAssetEnv("linux", "/home/x", nil), `$JSON2PPTX_ASSETS/logo.svg`,
			filepath.Join("/home/x", ".local", "share", "json2pptx", "assets", "logo.svg"), ""},
		{"JSON2PPTX_ICONS set wins",
			testAssetEnv("linux", "/home/x", map[string]string{"JSON2PPTX_ICONS": "/mine"}), `$JSON2PPTX_ICONS/a.svg`, "/mine/a.svg", ""},
		{"other JSON2PPTX var unset stays unset",
			testAssetEnv("linux", "/home/x", nil), `$JSON2PPTX_NOPE/a.svg`, "", "JSON2PPTX_NOPE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unset := tc.env.expand(tc.in)
			if tc.wantUnset != "" {
				if unset != tc.wantUnset {
					t.Fatalf("unsetVar = %q, want %q (out %q)", unset, tc.wantUnset, got)
				}
				if got != tc.in {
					t.Errorf("on failure the raw input must be echoed, got %q", got)
				}
				return
			}
			if unset != "" {
				t.Fatalf("unexpected unsetVar %q (out %q)", unset, got)
			}
			if got != tc.wantOut {
				t.Errorf("got %q, want %q", got, tc.wantOut)
			}
		})
	}
}
