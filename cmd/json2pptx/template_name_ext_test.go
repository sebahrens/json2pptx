package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A template NAME resolves the same package extensions --template-path accepts
// (.pptx, .potx, .potm); slide shows and macro-enabled decks are refused with
// one message in both places (go-slide-creator-2rn55).
func TestTemplateNameResolvesPotxAndRefusesPpsx(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"design.potx", "macro.potm", "both.pptx", "both.potx", "show.ppsx", "mac.pptm"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for name, want := range map[string]string{
		"design":      "design.potx",
		"design.potx": "design.potx",
		"macro":       "macro.potm",
		"both":        "both.pptx", // .pptx wins over .potx of the same name
	} {
		got, cleanup, err := resolveTemplatePath(name, dir)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		cleanup()
		if filepath.Base(got) != want {
			t.Errorf("%s resolved to %s, want %s", name, filepath.Base(got), want)
		}
	}

	for _, name := range []string{"show.ppsx", "mac.pptm"} {
		_, _, err := resolveTemplatePath(name, dir)
		if err == nil || !strings.Contains(err.Error(), "unsupported extension") {
			t.Errorf("%s: want the unsupported-extension refusal, got %v", name, err)
		}
		// The path form gives the same wording.
		ext := filepath.Ext(name)
		if msg := unsupportedTemplateExtMessage(ext); err != nil && !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: name and path refusals differ: %v vs %s", name, err, msg)
		}
		if !looksLikeTemplatePath(name) {
			t.Errorf("%s must route to the path guard, not the registry", name)
		}
	}

	names := listAvailableTemplates(dir)
	for _, want := range []string{"design", "macro", "both"} {
		if !slices.Contains(names, want) {
			t.Errorf("listAvailableTemplates missing %q: %v", want, names)
		}
	}
	for _, bad := range []string{"show", "mac"} {
		if slices.Contains(names, bad) {
			t.Errorf("listAvailableTemplates lists refused package %q", bad)
		}
	}
}
