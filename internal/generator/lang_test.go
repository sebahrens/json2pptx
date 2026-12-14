package generator

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

var langAttrRE = regexp.MustCompile(`lang="([^"]*)"`)

// langDeck generates a one-slide deck with a title, bullets, a table, speaker
// notes and a deck footer, the surfaces that carried lang="en-US" literals,
// and returns every lang value found in the slide and notes parts.
func langDeck(t *testing.T, language string) map[string]int {
	t.Helper()
	configure := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configure, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_CONFIG", configure)
	t.Setenv("JSON2PPTX_LANG", "")
	return langDeckWith(t, language)
}

func langDeckWith(t *testing.T, language string) map[string]int {
	t.Helper()
	out := filepath.Join(t.TempDir(), "deck.pptx")
	_, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: filepath.Join("..", "..", "templates", "midnight-blue.pptx"), OutputPath: out,
		ExcludeTemplateSlides: true, Language: language,
		Footer: &FooterConfig{Enabled: true, LeftText: "Vertraulich", PageNumberFormat: "{current} / {total}", TotalSlides: 2},
		Slides: []SlideSpec{{
			LayoutID: "slideLayout2", SpeakerNotes: "Notizen fuer den Vortrag",
			Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "Umsatz gewachsen"},
				{PlaceholderID: "body", Type: ContentBullets, Value: []string{"Erster Punkt", "Zweiter Punkt"}},
			},
		}, {
			LayoutID: "slideLayout2",
			Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "Eine Tabelle"},
				{PlaceholderID: "body", Type: ContentTable, Value: &types.TableSpec{
					Headers: []string{"Region", "Ergebnis"},
					Rows:    [][]types.TableCell{{{Content: "Nord", ColSpan: 1, RowSpan: 1}, {Content: "Plus", ColSpan: 1, RowSpan: 1}}},
				}},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]int{}
	for _, prefix := range []string{"ppt/slides/slide", "ppt/notesSlides/notesSlide"} {
		for name, data := range testutil.ReadZipPrefix(t, out, prefix) {
			if !strings.HasSuffix(name, ".xml") {
				continue
			}
			for _, m := range langAttrRE.FindAllSubmatch(data, -1) {
				found[string(m[1])]++
			}
		}
	}
	return found
}

// A deck's language reaches every run, footer and note the generator writes;
// without one the default stays en-US (go-slide-creator-0ul3r).
func TestGenerateWritesTheDeckLanguageOnEveryGeneratedRun(t *testing.T) {
	de := langDeck(t, "de-ch")
	if de["de-CH"] == 0 || len(de) != 1 {
		t.Errorf("German deck langs = %v, want only de-CH (language is normalised)", de)
	}
	def := langDeck(t, "")
	if def["en-US"] == 0 || len(def) != 1 {
		t.Errorf("deck without a language: langs = %v, want only en-US", def)
	}
}

func TestLanguageSourceOrder(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte("language: it-IT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_CONFIG", cfg)
	t.Setenv("JSON2PPTX_LANG", "")
	if got := langDeckWith(t, ""); got["it-IT"] == 0 || len(got) != 1 {
		t.Errorf("config language: langs = %v, want it-IT", got)
	}
	t.Setenv("JSON2PPTX_LANG", "fr_FR")
	if got := langDeckWith(t, ""); got["fr-FR"] == 0 || len(got) != 1 {
		t.Errorf("JSON2PPTX_LANG beats the config file: langs = %v, want fr-FR", got)
	}
	if got := langDeckWith(t, "es-ES"); got["es-ES"] == 0 || len(got) != 1 {
		t.Errorf("the deck beats the environment: langs = %v, want es-ES", got)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	for in, want := range map[string]string{"de-ch": "de-CH", "EN_us": "en-US", "zh-hant-tw": "zh-Hant-TW", "fr": "fr", "es-419": "es-419"} {
		if got, ok := NormalizeLanguage(in); !ok || got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "english", "de-", "de_CH_x_y_z_w", `de"CH`, "d"} {
		if _, ok := NormalizeLanguage(bad); ok {
			t.Errorf("NormalizeLanguage(%q) accepted", bad)
		}
	}
}

// A template's own language is taken over only when it is not English: the
// stray en-GB / en-ZA a designer leaves on one run must not change how an
// English deck is written.
func TestTemplateLanguageIsTakenOverOnlyWhenNotEnglish(t *testing.T) {
	styles := []byte(`<p:txStyles><p:titleStyle><a:lvl1pPr><a:defRPr lang="de-DE" sz="3200"/></a:lvl1pPr></p:titleStyle></p:txStyles><p:other lang="fr-FR"/>`)
	got, ok := NormalizeLanguage(template.StylesLang(styles, "p:txStyles", "</p:txStyles>"))
	if !ok || got != "de-DE" || keepNonEnglish(got) != "de-DE" {
		t.Errorf("master text styles language = %q", got)
	}
	for _, tag := range []string{"en-US", "en-GB", "en-ZA", "en"} {
		if keepNonEnglish(tag) != "" {
			t.Errorf("%s was taken over", tag)
		}
	}
	if l := template.StylesLang([]byte(`<p:presentation/>`), "p:defaultTextStyle", "</p:defaultTextStyle>"); l != "" {
		t.Errorf("absent default text style gave %q", l)
	}
}
