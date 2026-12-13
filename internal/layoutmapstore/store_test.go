package layoutmapstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemplate(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "acme.pptx")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSidecarLivesBesideTheTemplate(t *testing.T) {
	if got := PathFor("/x/templates/acme.pptx"); got != "/x/templates/acme.layoutmap.json" {
		t.Errorf("PathFor = %q", got)
	}
}

func TestLoadMissingCurrentAndStale(t *testing.T) {
	tpl := writeTemplate(t, "deck v1")
	if f, st, err := Load(tpl); f != nil || st != Missing || err != nil {
		t.Fatalf("no sidecar: got %v %v %v, want nil, Missing, nil", f, st, err)
	}
	in := &File{LayoutMap: []Entry{{Kind: "quote", Layout: "Two Content", Slots: map[string]string{"quote": "body"}}}, Never: []string{"Blank"}}
	if err := Write(tpl, in); err != nil {
		t.Fatal(err)
	}
	f, st, err := Load(tpl)
	if err != nil || st != Current || f.Version != Version || len(f.LayoutMap) != 1 || f.LayoutMap[0].Slots["quote"] != "body" {
		t.Fatalf("written sidecar: got %+v %v %v", f, st, err)
	}
	if got := CurrentNever(tpl); len(got) != 1 || got[0] != "Blank" {
		t.Errorf("CurrentNever = %v", got)
	}
	// The template changes: the sidecar no longer describes it.
	if err := os.WriteFile(tpl, []byte("deck v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if f, st, _ := Load(tpl); f == nil || st != Stale {
		t.Fatalf("changed template: status %v, want Stale", st)
	}
	if got := CurrentNever(tpl); got != nil {
		t.Errorf("a stale sidecar's never list applied: %v", got)
	}
}

func TestLoadMalformedSidecarIsAnErrorTheCallerReports(t *testing.T) {
	tpl := writeTemplate(t, "deck")
	if err := os.WriteFile(PathFor(tpl), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(tpl); err == nil || !strings.Contains(err.Error(), "layoutmap.json") {
		t.Errorf("err = %v, want a parse error naming the file", err)
	}
	if CurrentNever(tpl) != nil {
		t.Error("a malformed sidecar's never list applied")
	}
}
