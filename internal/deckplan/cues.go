package deckplan

import (
	"log/slog"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/config"
)

// Brief cue vocabulary beyond English (go-slide-creator-8e4ei).
//
// The English cues in constraints.go and role_capacity.go stay the default and
// are unchanged. A brief written in German, French, Italian or Spanish states
// its slide count ("8 Folien"), audience ("Zielgruppe: Investoren"), talk
// length, template, structure asks and comparisons with other words; each
// language below adds its own set of patterns, tried next to the English ones
// (a brief may mix languages, so no language has to be selected). The cue words
// are extendable from the deployment config (brief_vocab) without a rebuild.

// languageCues is one language's cue words.
type languageCues struct {
	numbers     map[string]int // number words
	slideNouns  string         // regexp alternation: "Folien|Seiten"
	to          string         // between the ends of a range: "bis"
	countQuals  string         // words before a count that belong to it
	countTails  string         // words after the noun that belong to it
	audience    string         // "Zielgruppe|Publikum"
	audienceIs  string         // "ist|sind"
	audienceTo  string         // phrases that introduce an audience ("ausgerichtet auf")
	audienceEnd string         // conjunctions that end a stated audience
	template    string         // "Vorlage|Template"
	use         string         // verbs that name a template: "verwende|nutze"
	talk        string         // nouns after a duration: "Vortrag|Präsentation"
	minute      string         // "min(?:uten?)?"
	include     string         // verbs that ask for structure: "mit|inklusive"
	exclude     string         // verbs that rule it out: "ohne|kein"
	agenda      string         // "Agenda|Inhaltsverzeichnis"
	dividers    string         // "Trennfolien?|Kapitel"
	article     string         // optional article before the noun
	compare     []string       // comparison cues, lower case
}

var cueLanguages = map[string]languageCues{
	"de": {
		numbers:     map[string]int{"drei": 3, "vier": 4, "fünf": 5, "fuenf": 5, "sechs": 6, "sieben": 7, "acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12, "zwoelf": 12, "fünfzehn": 15, "fuenfzehn": 15, "zwanzig": 20},
		slideNouns:  `folien?|seiten?`,
		to:          `bis`,
		countQuals:  `in|innerhalb von|maximal|höchstens|hoechstens|bis zu|etwa|ungefähr|ungefaehr|circa|ca\.|genau|insgesamt`,
		countTails:  `maximal|höchstens|insgesamt|gesamt`,
		audience:    `zielgruppe|zielpublikum|publikum`,
		audienceIs:  `ist|sind|wird sein`,
		audienceTo:  `für ein publikum von|fuer ein publikum von|ausgerichtet auf|gerichtet an|zur präsentation vor|zur praesentation vor`,
		audienceEnd: `und|mit|der|die|das|welche|über|ueber|zu|in|auf|aber|sowie|für|fuer`,
		template:    `vorlage|template`,
		use:         `verwende|verwenden|nutze|nutzen|benutze|mit|in`,
		talk:        `vortrag|präsentation|praesentation|pitch|slot|session|meeting|gespräch|gespraech`,
		minute:      `min(?:uten?)?`,
		include:     `mit|inklusive|einschließlich|einschliesslich|plus|braucht|benötigt|benoetigt|beginnt mit|startet mit`,
		exclude:     `ohne|kein|keine|keinen|keiner|verzichte auf`,
		agenda:      `agenda|inhaltsverzeichnis|inhaltsübersicht|tagesordnung|gliederung`,
		dividers:    `trennfolien?|abschnittstrenner|kapitelfolien?|kapitel|zwischenfolien?|abschnittsfolien?`,
		article:     `einer|einem|einen|eine|ein|der|die|das|den`,
		compare: []string{" gegen ", "gegenüber", "gegenueber", "vergleich", "vergleichen", "alternative", "option", "entweder", "oder kaufen",
			"vorher", "nachher", "statt ", "anstelle", "kompromiss", "abwägung", "abwaegung"},
	},
	"fr": {
		numbers:     map[string]int{"trois": 3, "quatre": 4, "cinq": 5, "six": 6, "sept": 7, "huit": 8, "neuf": 9, "dix": 10, "onze": 11, "douze": 12, "quinze": 15, "vingt": 20},
		slideNouns:  `diapositives?|diapos?|slides?|pages?`,
		to:          `à|a`,
		countQuals:  `en|sur|maximum|environ|au maximum|au plus|jusqu['’]à|jusqu['’]a|pas plus de|exactement`,
		countTails:  `maximum|au maximum|au total|en tout`,
		audience:    `public cible|public visé|public vise|public|audience|cible`,
		audienceIs:  `est|sont|sera`,
		audienceTo:  `à destination (?:de|des|d['’])|a destination (?:de|des|d['’])|destiné à|destine a|destinée à|à présenter à|a presenter a`,
		audienceEnd: `et|avec|qui|que|sur|dans|à|mais|pour|ainsi que`,
		template:    `modèle|modele|template`,
		use:         `utilise|utiliser|utilisez|avec|en`,
		talk:        `présentation|presentation|exposé|expose|pitch|session|réunion|reunion|intervention`,
		minute:      `min(?:utes?)?`,
		include:     `avec|incluant|inclure|inclus|ajouter|ajoutez|plus|nécessite|necessite|commence par|débute par|debute par`,
		exclude:     `sans|pas de|aucun|aucune|omettre|supprimer`,
		agenda:      `agenda|sommaire|table des matières|table des matieres|ordre du jour`,
		dividers:    `intercalaires?|séparateurs?|separateurs?|chapitres?|diapositives? de section`,
		article:     `un|une|le|la|les|des|l['’]`,
		compare: []string{" contre ", "comparer", "comparaison", "alternative", "option", "soit ", "avant et après", "avant et apres", "avant/après",
			"plutôt que", "plutot que", "au lieu de", "arbitrage", "ou acheter"},
	},
	"it": {
		numbers:     map[string]int{"tre": 3, "quattro": 4, "cinque": 5, "sei": 6, "sette": 7, "otto": 8, "nove": 9, "dieci": 10, "undici": 11, "dodici": 12, "quindici": 15, "venti": 20},
		slideNouns:  `diapositive|slide|pagine?|lucidi`,
		to:          `a`,
		countQuals:  `in|entro|massimo|circa|al massimo|fino a|non più di|non piu di|esattamente`,
		countTails:  `massimo|al massimo|in totale|totali`,
		audience:    `pubblico|destinatari`,
		audienceIs:  `è|sono|sarà|sara`,
		audienceTo:  `rivolto a|rivolta a|destinato a|destinata a|da presentare a`,
		audienceEnd: `e|con|che|su|in|a|ma|per|nonché|nonche`,
		template:    `modello|template`,
		use:         `usa|usare|utilizza|utilizzare|con|in`,
		talk:        `presentazione|intervento|pitch|sessione|riunione|discorso`,
		minute:      `min(?:uti)?`,
		include:     `con|includi|includere|incluso|compreso|più|piu|serve|inizia con`,
		exclude:     `senza|niente|nessun|nessuna|omettere`,
		agenda:      `agenda|indice|sommario|ordine del giorno`,
		dividers:    `divisori|separatori|capitoli|diapositive di sezione`,
		article:     `un|una|uno|il|lo|la|l['’]|gli|le`,
		compare:     []string{" contro ", "confronto", "confrontare", "alternativa", "opzione", "oppure", "prima e dopo", "anziché", "anziche", "invece di", "compromesso"},
	},
	"es": {
		numbers:     map[string]int{"tres": 3, "cuatro": 4, "cinco": 5, "seis": 6, "siete": 7, "ocho": 8, "nueve": 9, "diez": 10, "once": 11, "doce": 12, "quince": 15, "veinte": 20},
		slideNouns:  `diapositivas?|láminas?|laminas?|filminas?|páginas?|paginas?|slides?`,
		to:          `a`,
		countQuals:  `en|dentro de|máximo|maximo|como máximo|como maximo|alrededor de|unas|unos|aproximadamente|exactamente|hasta|no más de|no mas de`,
		countTails:  `máximo|maximo|como máximo|como maximo|en total|totales`,
		audience:    `público objetivo|publico objetivo|público|publico|audiencia|destinatarios`,
		audienceIs:  `es|son|será|sera`,
		audienceTo:  `dirigido a|dirigida a|destinado a|destinada a|para presentar a`,
		audienceEnd: `y|con|que|sobre|en|a|pero|para|así como|asi como`,
		template:    `plantilla|template`,
		use:         `usa|usar|utiliza|utilizar|con|en`,
		talk:        `presentación|presentacion|charla|exposición|exposicion|pitch|sesión|sesion|reunión|reunion|intervención|intervencion`,
		minute:      `min(?:utos?)?`,
		include:     `con|incluir|incluye|incluyendo|más|mas|necesita|empieza con|comienza con`,
		exclude:     `sin|no incluir|omitir|nada de`,
		agenda:      `agenda|índice|indice|orden del día|orden del dia`,
		dividers:    `separadores|divisores|capítulos|capitulos|láminas de sección|laminas de seccion`,
		article:     `un|una|el|la|los|las`,
		compare: []string{" frente a ", "comparar", "comparación", "comparacion", "alternativa", "opción", "opcion", "o bien", "antes y después", "antes y despues",
			"en lugar de", "en vez de", "compromiso", "o comprar"},
	},
}

// cueSet is the compiled foreign cue patterns, built once with the config's
// brief_vocab extension folded in.
type cueSet struct {
	slideCount []*regexp.Regexp // groups: 1 = count, 2 = range end (optional)
	template   []*regexp.Regexp // group 1, or 1 and 2 as the English one
	audience   []*regexp.Regexp // group 1 = who
	audienceTo []*regexp.Regexp // group 1 = who
	audEnd     *regexp.Regexp
	duration   []*regexp.Regexp // group 1 = minutes
	structure  []*regexp.Regexp // groups: 1 = verb, 2 and 3 = what
	compare    []string
	numbers    map[string]int
	agendaWord *regexp.Regexp
	negators   *regexp.Regexp
}

var (
	cuesOnce sync.Once
	cues     *cueSet
)

func foreignCues() *cueSet {
	cuesOnce.Do(func() { cues = buildCueSet(loadBriefVocab()) })
	return cues
}

// loadBriefVocab reads the deployment's brief_vocab: cue words that extend the
// built-in tables. Keys: slide_nouns, audience_labels, comparison_cues.
func loadBriefVocab() map[string][]string {
	cfg, err := config.Load("")
	if err != nil {
		slog.Warn("brief vocabulary: deployment config unreadable", "error", err)
		return nil
	}
	return cfg.BriefVocab
}

func alt(words []string) string {
	var parts []string
	for _, w := range words {
		if w = strings.TrimSpace(w); w != "" {
			parts = append(parts, regexp.QuoteMeta(strings.ToLower(w)))
		}
	}
	return strings.Join(parts, "|")
}

func joinAlt(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, "|")
}

func buildCueSet(extra map[string][]string) *cueSet {
	cs := &cueSet{numbers: map[string]int{}}
	var agendas, negators []string
	for _, lang := range []string{"de", "fr", "it", "es"} {
		l := cueLanguages[lang]
		cs.add(l)
		agendas = append(agendas, l.agenda)
		negators = append(negators, l.exclude)
		for w, n := range l.numbers {
			cs.numbers[w] = n
		}
		cs.compare = append(cs.compare, l.compare...)
	}
	if nouns := alt(extra["slide_nouns"]); nouns != "" {
		cs.slideCount = append(cs.slideCount, slideCountRegexp(cueLanguages["en"], nouns))
	}
	if labels := alt(extra["audience_labels"]); labels != "" {
		cs.audience = append(cs.audience, audienceRegexp(labels, `is|are|ist|sind|est|sont|è|es`))
	}
	for _, c := range extra["comparison_cues"] {
		if c = strings.ToLower(strings.TrimSpace(c)); c != "" {
			cs.compare = append(cs.compare, c)
		}
	}
	cs.agendaWord = regexp.MustCompile(`(?i)` + strings.Join(agendas, "|"))
	cs.negators = regexp.MustCompile(`(?i)^(?:` + strings.Join(negators, "|") + `)$`)
	cs.audEnd = regexp.MustCompile(`(?i)\s+(?:` + cueLanguageEnds() + `)\s`)
	return cs
}

func cueLanguageEnds() string {
	var ends []string
	for _, lang := range []string{"de", "fr", "it", "es"} {
		ends = append(ends, cueLanguages[lang].audienceEnd)
	}
	return strings.Join(ends, "|")
}

func countPattern(numbers map[string]int) string {
	words := make([]string, 0, len(numbers))
	for w := range numbers {
		words = append(words, regexp.QuoteMeta(w))
	}
	sort.Strings(words)
	return `(\d{1,2}|` + strings.Join(words, "|") + `)`
}

func slideCountRegexp(l languageCues, nouns string) *regexp.Regexp {
	count := countPattern(l.numbers)
	pat := `(?i)\b(?:(?:` + joinAlt(l.countQuals) + `)\s+)?` + count +
		`(?:\s*(?:-|–|—|` + joinAlt(l.to) + `|oder|ou|o|or)\s*` + count + `)?[- ]?(?:` + nouns + `)\b`
	if l.countTails != "" {
		pat += `(?:\s+(?:` + l.countTails + `))?`
	}
	return regexp.MustCompile(pat)
}

func audienceRegexp(labels, is string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b(?:(?:die|der|le|la|il|el|the)\s+)?(?:` + labels + `)(?:\s+(?:` + is + `)\s+|\s*[:=]\s*)((?:[\p{L}'’&/-]+\s?){1,6})`)
}

func (cs *cueSet) add(l languageCues) {
	cs.slideCount = append(cs.slideCount, slideCountRegexp(l, l.slideNouns))
	name := `([a-z0-9]+(?:-[a-z0-9]+)+)`
	cs.template = append(cs.template,
		regexp.MustCompile(`(?i)\b(?:(?:`+l.use+`)\s+)?(?:(?:`+l.article+`)\s+)?`+name+`\s+(?:`+l.template+`)\b`),
		regexp.MustCompile(`(?i)\b(?:`+l.template+`)\s*[:=]\s*["']?([a-z0-9]+(?:-[a-z0-9]+)*)["']?`))
	cs.audience = append(cs.audience, audienceRegexp(l.audience, l.audienceIs))
	cs.audienceTo = append(cs.audienceTo, regexp.MustCompile(`(?i)\b(?:`+l.audienceTo+`)\s+((?:[\p{L}'’&/-]+\s?){1,6})`))
	cs.duration = append(cs.duration,
		regexp.MustCompile(`(?i)\b(?:(?:für|fuer|pour|per|para)\s+)?(?:(?:einen?|une?|uno|una)\s+)?(\d{1,3})[- ]?`+l.minute+`[- ]?(?:de\s+)?(?:`+l.talk+`)\b`),
		regexp.MustCompile(`(?i)\b(?:`+l.talk+`)\s+(?:von|de|d['’]|di|di circa|da)\s*(\d{1,3})\s*`+l.minute+`\b`))
	nouns := `(` + joinAlt(l.agenda, l.dividers) + `)`
	cs.structure = append(cs.structure, regexp.MustCompile(
		`(?i)\b(`+joinAlt(l.include, l.exclude)+`)\s+(?:(?:`+l.article+`)\s*)?`+nouns+`(?:\s+(?:und|et|e|y)\s+(?:(?:`+l.article+`)\s*)?`+nouns+`)?`))
}

// isAgendaWord reports a structure noun that means an agenda or contents page
// in any built-in language (the English check stays in constraints.go).
func (cs *cueSet) isAgendaWord(what string) bool {
	return cs.agendaWord.MatchString(what)
}

// isNegation reports a foreign verb that rules a structure out.
func (cs *cueSet) isNegation(verb string) bool {
	return cs.negators.MatchString(strings.TrimSpace(verb))
}

// comparisonCue reports whether a lower-cased clause carries a foreign
// comparison cue.
func (cs *cueSet) comparisonCue(clause string) bool {
	for _, cue := range cs.compare {
		if strings.Contains(clause, cue) {
			return true
		}
	}
	return false
}

// firstSlideCount finds the brief's first slide count, English or foreign (the
// earliest match wins; English on a tie).
func firstSlideCount(brief string) []int {
	best := cueSlideCount.FindStringSubmatchIndex(brief)
	for _, re := range foreignCues().slideCount {
		if m := re.FindStringSubmatchIndex(brief); m != nil && (best == nil || m[0] < best[0]) {
			best = m
		}
	}
	return best
}

// addForeignConstraints lifts the German, French, Italian and Spanish deck
// instructions (template, audience, duration, structure) next to the English
// ones parseConstraints has already added; an overlapping match is dropped by
// add, so an English brief never changes.
func addForeignConstraints(brief string, add func(loc []int, kind, value string)) {
	cs := foreignCues()
	for _, re := range cs.template {
		for _, m := range re.FindAllStringSubmatchIndex(brief, -1) {
			add(m[:2], ConstraintTemplate, strings.ToLower(submatch(brief, m, 1)))
		}
	}
	for _, re := range append(slices.Clone(cs.audience), cs.audienceTo...) {
		for _, m := range re.FindAllStringSubmatchIndex(brief, -1) {
			who, end := submatch(brief, m, 1), m[1]
			if cut := cs.audEnd.FindStringIndex(who); cut != nil {
				who, end = who[:cut[0]], m[2]+cut[0]
			}
			end -= len(who) - len(strings.TrimRight(who, " \t\n"))
			add([]int{m[0], end}, ConstraintAudience, who)
		}
	}
	for _, re := range cs.duration {
		for _, m := range re.FindAllStringSubmatchIndex(brief, -1) {
			add(m[:2], ConstraintDuration, submatch(brief, m, 1))
		}
	}
	for _, re := range cs.structure {
		for _, m := range re.FindAllStringSubmatchIndex(brief, -1) {
			add(m[:2], ConstraintStructure, cs.structureValue(brief, m))
		}
	}
}

// structureValue is the value of a foreign structure ask: "agenda" /
// "dividers", each prefixed "no " when the verb rules it out.
func (cs *cueSet) structureValue(brief string, m []int) string {
	negated := cs.isNegation(submatch(brief, m, 1))
	var values []string
	for _, g := range []int{2, 3} {
		what := strings.ToLower(submatch(brief, m, g))
		if what == "" {
			continue
		}
		v := "dividers"
		if cs.isAgendaWord(what) {
			v = "agenda"
		}
		if negated {
			v = "no " + v
		}
		values = append(values, v)
	}
	return strings.Join(values, ", ")
}
