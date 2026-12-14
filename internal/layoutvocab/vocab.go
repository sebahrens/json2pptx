// Package layoutvocab is the one table of layout-name words every classifier
// reads: the template classifier (tags and canonical roles), canonical layout
// resolution, the semantic binder and onboard-template. A role (quote,
// section-header, closing, ...) maps to the words a display name uses for it,
// per language (en, de, fr, it, es built in), and the table is extendable
// without a rebuild: the layout_vocab key of the deployment config, the file
// named by JSON2PPTX_LAYOUT_VOCAB (or layout-vocab.json in a config
// directory), and per template the layout_keywords key of its metadata part or
// sidecar (go-slide-creator-d6d1i).
//
// A keyword is matched against the folded layout name (lower case, accents
// stripped, so "Übersicht" and "ubersicht" are one word). A plain keyword
// matches as a substring; one starting with "=" matches only as a whole word
// ("=end" matches "End slide", not "Agenda").
package layoutvocab

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// Roles read by the classifiers. The first group are the layout tags the name
// classifier assigns (in this order); the second are the name families the
// other classifiers ask about.
const (
	RoleQuote         = "quote"
	RoleStatement     = "statement"
	RoleBigNumber     = "big-number"
	RoleTeam          = "team"
	RoleMockup        = "mockup"
	RoleSectionHeader = "section-header"
	RoleAgenda        = "agenda"
	RoleTimeline      = "timeline-capable"
	RoleIconGrid      = "icon-grid"
	RoleClosing       = "closing"
	RoleThankYou      = "thank-you"

	RoleCover   = "cover"      // a title / cover slide
	RoleBlank   = "blank"      // a blank canvas
	RoleEnding  = "ending"     // the page that ends a deck (semantic closing binding)
	RolePurpose = "purpose"    // appendix, contact, disclaimer: not a body slide
	RoleVariant = "variant"    // an alternate of another layout (dark, alt, ...)
	RoleDark    = "tone-dark"  // onboard-template tone words
	RoleLight   = "tone-light" // onboard-template tone words
)

// Derived roles: RoleNonContent (a divider, ending, agenda, quote or cover is
// no content layout) and RoleNotCover (a name that stops a layout being read
// as a cover) are English words plus, for every other language, the words of
// the roles they gather (init below).
const (
	RoleNonContent = "non-content"
	RoleNotCover   = "not-cover"
)

// TagRoles are the roles that become layout tags, in tag order.
var TagRoles = []string{
	RoleQuote, RoleStatement, RoleBigNumber, RoleTeam, RoleMockup, RoleSectionHeader,
	RoleAgenda, RoleTimeline, RoleIconGrid, RoleClosing, RoleThankYou,
}

// builtin is role -> language -> keywords. English is exactly what the
// classifiers matched before the table existed; the other languages are
// additions chosen not to collide with an English layout name (a word that is
// also a common English one is written whole-word or as a phrase).
var builtin = map[string]map[string][]string{
	RoleQuote: {
		"en": {"quote", "quotation"}, "de": {"zitat"}, "fr": {"citation"}, "it": {"citazione"}, "es": {"=cita", "=citas"},
	},
	RoleStatement: {
		"en": {"statement"}, "de": {"aussage"}, "fr": {"declaration", "message cle"}, "it": {"dichiarazione", "affermazione"}, "es": {"declaracion", "afirmacion"},
	},
	RoleBigNumber: {
		"en": {"number", "metric", "kpi", "stats", "statistic", "big data", "=stat"},
		"de": {"kennzahl", "zahlen", "=zahl"}, "fr": {"chiffre", "indicateur", "metrique"},
		"it": {"numero", "numeri", "cifra", "metrica", "indicatore"}, "es": {"numero", "cifra", "metrica", "indicador"},
	},
	RoleTeam: {
		"en": {"team", "people", "=bio", "=bios"}, "de": {"mitarbeiter", "personen"}, "fr": {"equipe", "personnes"},
		"it": {"squadra", "persone"}, "es": {"equipo", "personas"},
	},
	RoleMockup: {
		"en": {"mockup", "mock-up"}, "fr": {"maquette"}, "es": {"maqueta"},
	},
	RoleSectionHeader: {
		"en": {"section", "divider", "break", "transition"},
		"de": {"abschnitt", "kapitel", "trenner", "trennfolie", "zwischentitel", "ubergang", "uebergang"},
		"fr": {"chapitre", "separateur", "intercalaire"}, "it": {"sezione", "capitolo", "separatore", "divisore", "transizione"},
		"es": {"seccion", "capitulo", "separador", "divisor", "transicion"},
	},
	RoleAgenda: {
		"en": {"agenda", "outline", "contents", "overview"},
		"de": {"inhaltsverzeichnis", "tagesordnung", "gliederung", "ubersicht", "uebersicht", "uberblick", "ueberblick"},
		"fr": {"sommaire", "ordre du jour", "apercu"}, "it": {"indice", "ordine del giorno", "sommario", "panoramica"},
		"es": {"indice", "orden del dia"},
	},
	RoleTimeline: {
		"en": {"timeline", "process", "roadmap", "milestone"},
		"de": {"zeitleiste", "zeitstrahl", "zeitplan", "prozess", "fahrplan", "meilenstein"},
		"fr": {"chronologie", "calendrier", "feuille de route", "jalon"}, "it": {"cronologia", "tabella di marcia", "traguardo"},
		"es": {"cronologia", "proceso", "hoja de ruta", "=hito"},
	},
	RoleIconGrid: {
		"en": {"icon", "grid", "matrix"}, "de": {"symbol", "raster"}, "fr": {"grille", "matrice"}, "it": {"griglia", "matrice"},
		"es": {"cuadricula", "matriz"},
	},
	RoleClosing: {
		"en": {"closing", "close", "final", "conclusion", "=end"},
		"de": {"abschluss", "schlussfolie", "schlussfolgerung", "schlussseite", "fazit", "=ende", "=schluss"},
		"fr": {"cloture", "fin de la presentation", "fin de presentation"}, "it": {"chiusura", "conclusione", "fine presentazione", "fine della presentazione"},
		"es": {"cierre", "fin de la presentacion", "fin de presentacion"},
	},
	RoleThankYou: {
		"en": {"thank", "thanks", "q&a", "questions"}, "de": {"=danke", "=dank", "fragen"}, "fr": {"merci", "remerciements"},
		"it": {"grazie", "ringraziamenti", "domande"}, "es": {"gracias", "agradecimientos", "preguntas"},
	},
	RoleCover: {
		"en": {"title slide", "title page", "cover"}, "de": {"titelfolie", "titelseite", "titelblatt", "deckblatt"},
		"fr": {"page de titre", "page de garde", "couverture", "diapositive de titre"},
		"it": {"diapositiva titolo", "diapositiva del titolo", "copertina", "pagina del titolo"},
		"es": {"portada", "diapositiva de titulo", "pagina de titulo"},
	},
	RoleBlank: {
		"en": {"blank"}, "de": {"=leer", "=leere", "=leeres"}, "fr": {"=vide", "=vierge"}, "it": {"=vuoto", "=vuota", "=bianco", "=bianca"},
		"es": {"=vacio", "=vacia", "blanco"},
	},
	RoleEnding: {
		"en": {"ending", "closing", "thank", "goodbye", "farewell"},
		"de": {"abschluss", "=danke", "=dank", "=ende", "wiedersehen", "verabschiedung"}, "fr": {"cloture", "merci", "au revoir"},
		"it": {"chiusura", "grazie", "arrivederci"}, "es": {"cierre", "gracias", "adios", "despedida"},
	},
	RolePurpose: {
		"en": {"appendix", "annex", "thank", "contact", "disclaimer"},
		"de": {"anhang", "kontakt", "haftungsausschluss", "=danke", "=dank"}, "fr": {"avertissement", "merci"},
		"it": {"appendice", "allegato", "contatti", "grazie"}, "es": {"apendice", "anexo", "descargo", "aviso legal", "gracias"},
	},
	RoleVariant: {
		"en": {"dark", "alt", "alternate", "inverse", "inverted", "variant", "light"},
		"de": {"dunkel", "hell", "alternativ", "invers", "variante"}, "fr": {"sombre", "fonce", "clair", "alternatif", "variante"},
		"it": {"scuro", "chiaro", "alternativo", "variante"}, "es": {"oscuro", "claro", "alternativo", "variante"},
	},
	RoleDark: {
		"en": {"dark", "black", "night", "inverse", "inverted", "midnight"}, "de": {"dunkel", "schwarz", "nacht"},
		"fr": {"sombre", "fonce", "noir", "nuit"}, "it": {"scuro", "nero", "notte"}, "es": {"oscuro", "negro", "noche"},
	},
	RoleLight: {
		"en": {"light", "white", "bright"}, "de": {"hell", "weiss"}, "fr": {"clair", "blanc"}, "it": {"chiaro", "bianco"}, "es": {"claro", "blanco"},
	},
}

func init() {
	builtin[RoleNonContent] = map[string][]string{"en": {"section", "divider", "closing", "thank", "ending", "end slide", "agenda", "quote"}}
	builtin[RoleNotCover] = map[string][]string{"en": {"section", "divider", "closing", "thank", "blank"}}
	for _, lang := range Languages[1:] {
		for _, role := range []string{RoleSectionHeader, RoleClosing, RoleThankYou, RoleAgenda, RoleQuote, RoleEnding} {
			builtin[RoleNonContent][lang] = append(builtin[RoleNonContent][lang], builtin[role][lang]...)
		}
		for _, role := range []string{RoleSectionHeader, RoleClosing, RoleThankYou, RoleBlank} {
			builtin[RoleNotCover][lang] = append(builtin[RoleNotCover][lang], builtin[role][lang]...)
		}
	}
}

// Languages lists the built-in languages in documentation order.
var Languages = []string{"en", "de", "fr", "it", "es"}

// BuiltinKeywords returns the built-in keywords of a role for a language
// (documentation and tests).
func BuiltinKeywords(role, lang string) []string { return builtin[role][lang] }

type term struct {
	word  string
	whole bool
}

// Vocab is the table in force for one template: the built-in words, the
// process-wide extension and the template's own layout_keywords.
type Vocab struct {
	words map[string][]term
}

var foldReplacer = strings.NewReplacer(
	"ä", "a", "ö", "o", "ü", "u", "ß", "ss", "à", "a", "á", "a", "â", "a", "ã", "a", "å", "a",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ì", "i", "í", "i", "î", "i", "ï", "i",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ù", "u", "ú", "u", "û", "u", "ç", "c", "ñ", "n",
)

// Fold lower-cases a name and strips accents, the form keywords are matched in.
func Fold(s string) string { return foldReplacer.Replace(strings.ToLower(s)) }

func parseTerm(raw string) (term, bool) {
	w := strings.TrimSpace(raw)
	whole := false
	if strings.HasPrefix(w, "=") {
		whole, w = true, strings.TrimSpace(w[1:])
	}
	w = Fold(w)
	return term{word: w, whole: whole}, w != ""
}

func newVocab(layers ...map[string][]string) *Vocab {
	v := &Vocab{words: map[string][]term{}}
	add := func(role string, raws []string) {
		for _, r := range raws {
			if t, ok := parseTerm(r); ok {
				v.words[role] = append(v.words[role], t)
			}
		}
	}
	for role, byLang := range builtin {
		for _, lang := range Languages {
			add(role, byLang[lang])
		}
	}
	for _, extra := range layers {
		for role, raws := range extra {
			add(role, raws)
		}
	}
	return v
}

// Match reports a layout name that uses a word of the role.
func (v *Vocab) Match(role, name string) bool {
	folded := Fold(name)
	for _, t := range v.words[role] {
		if t.whole {
			if containsWord(folded, t.word) {
				return true
			}
		} else if strings.Contains(folded, t.word) {
			return true
		}
	}
	return false
}

// Prefix reports a layout name that starts with a word of the role.
func (v *Vocab) Prefix(role, name string) bool {
	folded := strings.TrimSpace(Fold(name))
	for _, t := range v.words[role] {
		if strings.HasPrefix(folded, t.word) {
			return true
		}
	}
	return false
}

// Words returns the folded words of a role (whole-word markers dropped), for a
// caller that matches them its own way (a token set, a padded name).
func (v *Vocab) Words(role string) []string {
	out := make([]string, 0, len(v.words[role]))
	for _, t := range v.words[role] {
		out = append(out, t.word)
	}
	return out
}

// Tags returns, in TagRoles order, the roles a layout name belongs to.
func (v *Vocab) Tags(name string) []string {
	var tags []string
	for _, role := range TagRoles {
		if v.Match(role, name) {
			tags = append(tags, role)
		}
	}
	return tags
}

// containsWord reports word as a whole word of s: not inside a longer run of
// letters (digits and punctuation are boundaries).
func containsWord(s, word string) bool {
	for i := 0; i+len(word) <= len(s); i++ {
		if s[i:i+len(word)] != word {
			continue
		}
		if i > 0 && isLetter(s[i-1]) {
			continue
		}
		if end := i + len(word); end < len(s) && isLetter(s[end]) {
			continue
		}
		return true
	}
	return false
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' }

var (
	mu        sync.Mutex
	loaded    bool
	extension map[string][]string
	templates = map[string]map[string][]string{} // template path -> layout_keywords
	cache     = map[string]*Vocab{}              // "" is the process-wide vocabulary
)

// EnvFile names a JSON file ({"role": ["word", ...]}) that extends the table.
const EnvFile = "JSON2PPTX_LAYOUT_VOCAB"

// FileName is the extension file looked up in each config directory.
const FileName = "layout-vocab.json"

// For returns the vocabulary for a template: the process-wide table plus the
// template's own layout_keywords. An empty path, or one with no keywords of its
// own, gets the process-wide table.
func For(templatePath string) *Vocab {
	mu.Lock()
	defer mu.Unlock()
	ensureLoadedLocked()
	if _, ok := templates[templatePath]; !ok {
		templatePath = ""
	}
	if v, ok := cache[templatePath]; ok {
		return v
	}
	v := newVocab(extension, templates[templatePath])
	cache[templatePath] = v
	return v
}

// Default is For("").
func Default() *Vocab { return For("") }

// Match is Default().Match.
func Match(role, name string) bool { return Default().Match(role, name) }

// SetTemplateKeywords registers a template's layout_keywords (read from its
// metadata part or sidecar) for the layouts parsed from templatePath. A nil or
// empty map clears them.
func SetTemplateKeywords(templatePath string, keywords map[string][]string) {
	if templatePath == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if len(keywords) == 0 {
		delete(templates, templatePath)
	} else {
		templates[templatePath] = keywords
	}
	delete(cache, templatePath)
}

// SetExtension replaces the process-wide extension (tests, embedding callers)
// and stops the lazy load of the config file and environment.
func SetExtension(extra map[string][]string) {
	mu.Lock()
	defer mu.Unlock()
	extension, loaded = extra, true
	cache = map[string]*Vocab{}
}

// Reload forgets what was read and reads the config file, the environment
// file and the config directories again on the next use.
func Reload() {
	mu.Lock()
	defer mu.Unlock()
	extension, loaded = nil, false
	cache = map[string]*Vocab{}
}

func ensureLoadedLocked() {
	if loaded {
		return
	}
	loaded = true
	extension = loadExtension()
}

// loadExtension merges the layout_vocab key of the deployment config, the
// layout-vocab.json of each config directory and the JSON2PPTX_LAYOUT_VOCAB
// file. Extensions only add words, so the order is not significant.
func loadExtension() map[string][]string {
	out := map[string][]string{}
	if cfg, err := config.Load(""); err == nil {
		merge(out, cfg.LayoutVocab)
	} else {
		slog.Warn("layout vocabulary: deployment config unreadable", "error", err)
	}
	for _, c := range userdirs.Current().Dirs(userdirs.KindConfig, "", "") {
		mergeFile(out, filepath.Join(c.Path, FileName), false)
	}
	if p := os.Getenv(EnvFile); p != "" {
		mergeFile(out, p, true)
	}
	return out
}

func merge(dst, src map[string][]string) {
	for role, words := range src {
		if _, known := builtin[role]; !known {
			slog.Warn("layout vocabulary: unknown role (known: tag roles and cover, blank, ending, purpose, variant)", "role", role)
		}
		dst[role] = append(dst[role], words...)
	}
}

func mergeFile(dst map[string][]string, path string, mustExist bool) {
	data, err := os.ReadFile(path) // #nosec G304 -- a path the operator configured
	if err != nil {
		if mustExist || !os.IsNotExist(err) {
			slog.Warn("layout vocabulary: file unreadable", "path", path, "error", err)
		}
		return
	}
	var m map[string][]string
	if err := json.Unmarshal(data, &m); err != nil {
		slog.Warn("layout vocabulary: file is not {\"role\": [words]} JSON", "path", path, "error", err)
		return
	}
	merge(dst, m)
}
