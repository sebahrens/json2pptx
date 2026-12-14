package generator

import (
	"bytes"
	"log/slog"
	"strings"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// DefaultLanguage is the text language every generated run carried before a
// deck could name its own, and what the generator still writes when neither the
// deck, the environment, the config file nor the template say otherwise.
const DefaultLanguage = "en-US"

// The generator writes lang="en-US" on every run, end-of-paragraph mark and
// chart label it builds (go-slide-creator-0ul3r). One resolved language per
// deck replaces it in the parts the generator writes (slides, notes, charts),
// so PowerPoint spell-checks and a screen reader voices German text as German.
const defaultLangAttr = `lang="` + DefaultLanguage + `"`

// NormalizeLanguage validates a BCP 47 language tag and returns it in its
// canonical casing (types.NormalizeLanguage).
func NormalizeLanguage(tag string) (string, bool) { return types.NormalizeLanguage(tag) }

// localizeLang rewrites the default language of generated markup to lang.
func localizeLang(data []byte, lang string) []byte {
	if lang == "" || lang == DefaultLanguage {
		return data
	}
	return bytes.ReplaceAll(data, []byte(defaultLangAttr), []byte(`lang="`+lang+`"`))
}

// resolveLanguage picks the deck's text language: the deck's own language, then
// JSON2PPTX_LANG, then the config file's language, then the template's own
// (the first lang of its master's text styles, else the presentation's default
// text style), then en-US. An invalid value in one source is skipped, not fatal:
// input validation reports an invalid deck language.
func (ctx *singlePassContext) resolveLanguage(deck string) string {
	if l, ok := NormalizeLanguage(deck); ok {
		return l
	}
	if cfg, err := config.Load(""); err == nil {
		if l, ok := NormalizeLanguage(cfg.Language); ok {
			return l
		} else if cfg.Language != "" {
			slog.Warn("ignoring invalid language in the configuration", "language", cfg.Language)
		}
	}
	if l := ctx.templateLanguage(); l != "" {
		return l
	}
	return DefaultLanguage
}

// templateLanguage reads the template's own language: the first a:rPr,
// a:endParaRPr or a:defRPr lang in the primary master's p:txStyles, else the
// a:defRPr lang of the presentation's defaultTextStyle. A template in an
// English variant (en-GB, en-ZA: designers leave their locale on a stray run)
// reports "" so the English default stays what it always was; only another
// language, whose spell-checker matters, is taken over.
func (ctx *singlePassContext) templateLanguage() string {
	return keepNonEnglish(ctx.templateLanguageTag())
}

// keepNonEnglish returns tag unless it is English (en, en-GB, ...).
func keepNonEnglish(tag string) string {
	if tag == "en" || strings.HasPrefix(tag, "en-") {
		return ""
	}
	return tag
}

func (ctx *singlePassContext) templateLanguageTag() string {
	if len(ctx.templateIndex) == 0 {
		return ""
	}
	for _, master := range ctx.templateMasterPaths() {
		data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, master)
		if err != nil {
			continue
		}
		if l, ok := NormalizeLanguage(template.StylesLang(data, "p:txStyles", "</p:txStyles>")); ok {
			return l
		}
		break
	}
	if data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, "ppt/presentation.xml"); err == nil {
		l, _ := NormalizeLanguage(template.StylesLang(data, "p:defaultTextStyle", "</p:defaultTextStyle>"))
		return l
	}
	return ""
}
