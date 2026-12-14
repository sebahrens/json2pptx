package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPathsReportListsTheFontSearchPath(t *testing.T) {
	env := pathsTestEnv("linux", "/h", map[string]string{"JSON2PPTX_FONT_DIRS": "/deploy/fonts"}, "/deploy/fonts")
	rep, err := buildPathsReport(env, "fonts")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.FontSearchDirs) == 0 || rep.FontSearchDirs[0].Path != "/deploy/fonts" || !rep.FontSearchDirs[0].Exists {
		t.Fatalf("font search path must lead with JSON2PPTX_FONT_DIRS: %+v", rep.FontSearchDirs)
	}
	var buf bytes.Buffer
	if err := writePathsText(&buf, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "font search path") || !strings.Contains(buf.String(), "/deploy/fonts") {
		t.Fatalf("text report lacks the font search path:\n%s", buf.String())
	}
	other, err := buildPathsReport(env, "icons")
	if err != nil {
		t.Fatal(err)
	}
	if len(other.FontSearchDirs) != 0 {
		t.Fatal("--kind icons must not print the font search path")
	}
}
