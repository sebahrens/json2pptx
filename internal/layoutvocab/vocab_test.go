package layoutvocab

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMatchSubstringWholeWordAndFolding(t *testing.T) {
	v := newVocab()
	cases := []struct {
		role, name string
		want       bool
	}{
		{RoleClosing, "End Slide", true},        // whole word "end"
		{RoleClosing, "Agenda", false},          // "end" inside a word
		{RoleClosing, "Abschluss", true},        // German
		{RoleClosing, "CLÔTURE", true},          // accent and case folded
		{RoleAgenda, "Übersicht", true},         // ü -> u, same as "ubersicht"
		{RoleAgenda, "Uebersicht", true},        // transliterated spelling is a keyword of its own
		{RoleAgenda, "Titel und Inhalt", false}, // "Title and Content" is no agenda
		{RoleThankYou, "Gedanken", false},       // "danke" is a whole-word keyword
		{RoleThankYou, "Vielen Dank", true},
		{RoleBlank, "Leer", true},
		{RoleBlank, "Clear", false},
	}
	for _, c := range cases {
		if got := v.Match(c.role, c.name); got != c.want {
			t.Errorf("Match(%s, %q) = %v, want %v", c.role, c.name, got, c.want)
		}
	}
}

func TestEveryRoleHasEnglishAndTheOtherLanguages(t *testing.T) {
	for _, role := range TagRoles {
		for _, lang := range Languages {
			if role == RoleMockup && lang != "en" && lang != "fr" && lang != "es" {
				continue // a loan word in German and Italian
			}
			if len(BuiltinKeywords(role, lang)) == 0 {
				t.Errorf("role %s has no %s keywords", role, lang)
			}
		}
	}
}

func TestExtensionFromConfigFileAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte("layout_vocab:\n  closing: [\"zum abschied\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "vocab.json")
	if err := os.WriteFile(file, []byte(`{"quote": ["=sprueche"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_CONFIG", cfg)
	t.Setenv(EnvFile, file)
	Reload()
	t.Cleanup(Reload)
	if !Match(RoleClosing, "Zum Abschied") {
		t.Error("layout_vocab of the deployment config not read")
	}
	if !Match(RoleQuote, "Sprueche") {
		t.Errorf("%s file not read", EnvFile)
	}
	if Match(RoleQuote, "Sprueche und mehr") != true {
		t.Error("whole-word keyword should match inside a longer name")
	}
}

func TestTemplateKeywordsAreScopedToTheirTemplate(t *testing.T) {
	SetExtension(nil)
	t.Cleanup(Reload)
	SetTemplateKeywords("/a.pptx", map[string][]string{RoleSectionHeader: {"zwischenstopp"}})
	t.Cleanup(func() { SetTemplateKeywords("/a.pptx", nil) })
	if !For("/a.pptx").Match(RoleSectionHeader, "Zwischenstopp") {
		t.Error("template keyword ignored")
	}
	if For("/b.pptx").Match(RoleSectionHeader, "Zwischenstopp") || Match(RoleSectionHeader, "Zwischenstopp") {
		t.Error("template keyword leaked")
	}
	if got := For("/a.pptx").Tags("Zwischenstopp"); !slices.Equal(got, []string{RoleSectionHeader}) {
		t.Errorf("tags = %v", got)
	}
}
