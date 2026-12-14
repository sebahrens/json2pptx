package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout's role does not depend on the language of its name: the shared
// layout vocabulary reads German, French, Italian and Spanish names as it
// reads English ones (go-slide-creator-d6d1i, finishing -l4a28's Closing).
func TestClassifyLayout_NamesInEveryLanguage(t *testing.T) {
	cases := []struct {
		name     string
		wantTag  string
		wantRole string // canonical role of a title-only fingerprint, "" = not asserted
	}{
		{"Abschluss", "closing", CanonicalRoleClosing},
		{"Abschluss 1", "closing", CanonicalRoleClosing},
		{"Schlussfolie", "closing", CanonicalRoleClosing},
		{"Vielen Dank", "thank-you", CanonicalRoleClosing},
		{"Clôture", "closing", CanonicalRoleClosing},
		{"Merci", "thank-you", CanonicalRoleClosing},
		{"Chiusura", "closing", CanonicalRoleClosing},
		{"Grazie", "thank-you", CanonicalRoleClosing},
		{"Cierre", "closing", CanonicalRoleClosing},
		{"Gracias", "thank-you", CanonicalRoleClosing},
		{"Closing", "closing", CanonicalRoleClosing},
		{"Kapiteltrenner", "section-header", CanonicalRoleSectionDivider},
		{"Abschnittstrenner", "section-header", CanonicalRoleSectionDivider},
		{"Séparateur de chapitre", "section-header", CanonicalRoleSectionDivider},
		{"Divisore di sezione", "section-header", CanonicalRoleSectionDivider},
		{"Separador de sección", "section-header", CanonicalRoleSectionDivider},
		{"Zitat", "quote", ""},
		{"Citation", "quote", ""},
		{"Citazione", "quote", ""},
		{"Kernaussage", "statement", ""},
		{"Grosse Zahlen", "big-number", ""},
		{"Kennzahlen", "big-number", ""},
		{"Inhaltsverzeichnis", "agenda", ""},
		{"Übersicht", "agenda", ""},
		{"Sommaire", "agenda", ""},
		{"Indice", "agenda", ""},
		{"Zeitleiste", "timeline-capable", ""},
		{"Équipe", "team", ""},
	}
	for _, tc := range cases {
		l := types.LayoutMetadata{Name: tc.name, Placeholders: titleSlidePlaceholdersTitleOnly()}
		ClassifyLayout(&l)
		if !slices.Contains(l.Tags, tc.wantTag) {
			t.Errorf("%q: tags %v lack %q", tc.name, l.Tags, tc.wantTag)
		}
		if tc.wantRole != "" {
			if role, _, _ := ClassifyCanonicalRole(&l); role != tc.wantRole {
				t.Errorf("%q: canonical role %q, want %q", tc.name, role, tc.wantRole)
			}
		}
	}
}

// A foreign name that is a plain content name earns no tag: "Titel und Inhalt"
// is Title and Content, "Zwei Inhalte" Two Content.
func TestClassifyLayout_ContentNamesStayUntagged(t *testing.T) {
	for _, name := range []string{
		"Titel und Inhalt", "Zwei Inhalte", "Nur Titel", "Titre et contenu", "Titolo e contenuto", "Título y objetos",
		"Title and Content", "Two Content",
	} {
		tags := NameTags(&types.LayoutMetadata{Name: name})
		if len(tags) > 0 {
			t.Errorf("%q earns name tags %v, want none", name, tags)
		}
	}
}

// The deployment config / environment extends the table, and a template's own
// layout_keywords extend it for that template only.
func TestLayoutVocabulary_ExtensionAndTemplateKeywords(t *testing.T) {
	layoutvocab.SetExtension(map[string][]string{"closing": {"zum guten schluss"}})
	t.Cleanup(layoutvocab.Reload)
	l := &types.LayoutMetadata{Name: "Zum guten Schluss", Placeholders: titleSlidePlaceholdersTitleOnly()}
	if got := NameTags(l); !slices.Contains(got, "closing") {
		t.Errorf("extension keyword ignored: %v", got)
	}

	own := &types.LayoutMetadata{Name: "Zugabe", TemplatePath: "/t/own.pptx", Placeholders: titleSlidePlaceholdersTitleOnly()}
	other := &types.LayoutMetadata{Name: "Zugabe", TemplatePath: "/t/other.pptx", Placeholders: titleSlidePlaceholdersTitleOnly()}
	layoutvocab.SetTemplateKeywords("/t/own.pptx", map[string][]string{"closing": {"zugabe"}})
	t.Cleanup(func() { layoutvocab.SetTemplateKeywords("/t/own.pptx", nil) })
	if got := NameTags(own); !slices.Contains(got, "closing") {
		t.Errorf("template layout_keywords ignored: %v", got)
	}
	if role, _, _ := ClassifyCanonicalRole(own); role != CanonicalRoleClosing {
		t.Errorf("template keyword gives role %q, want Closing", role)
	}
	if got := NameTags(other); len(got) != 0 {
		t.Errorf("keywords of one template leaked into another: %v", got)
	}
}
