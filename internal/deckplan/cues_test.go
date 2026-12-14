package deckplan

import (
	"strings"
	"testing"
)

// A brief in German, French, Italian or Spanish states its slide count,
// audience, talk length, template and structure asks as an English one does,
// and they are lifted out of the content as constraints
// (go-slide-creator-8e4ei).
func TestForeignBriefsStateTheirConstraints(t *testing.T) {
	cases := []struct {
		name, brief string
		want        []Constraint // kind and value (Text is checked as a substring of the brief)
		keep        string       // content that must survive in the cleaned brief
		gone        string       // wording that must be lifted out
	}{
		{"de count and audience", "Verwaltungsrat-Update zu unseren Q3-Ergebnissen, 8 Folien, Zielgruppe: Investoren. Der Umsatz stieg um 17 Prozent.",
			[]Constraint{{Kind: ConstraintSlideCount, Value: "8"}, {Kind: ConstraintAudience, Value: "Investoren"}}, "Der Umsatz stieg", "8 Folien"},
		{"de number word and range", "Strategie-Update in fünf bis sieben Folien.", []Constraint{{Kind: ConstraintSlideCount, Value: "fünf-sieben"}}, "Strategie-Update", "Folien"},
		{"de duration", "Ein 20-Minuten-Vortrag über die Roadmap.", []Constraint{{Kind: ConstraintDuration, Value: "20"}}, "Roadmap", "20-Minuten-Vortrag"},
		{"de structure", "Quartalsbericht mit Agenda und ohne Trennfolien.", []Constraint{{Kind: ConstraintStructure, Value: "agenda"}, {Kind: ConstraintStructure, Value: "no dividers"}}, "Quartalsbericht", "Agenda"},
		{"fr count and audience", "Mise à jour du conseil sur le T3, 9-10 diapositives, public cible : investisseurs. Le chiffre d'affaires a progressé.",
			[]Constraint{{Kind: ConstraintSlideCount, Value: "9-10"}, {Kind: ConstraintAudience, Value: "investisseurs"}}, "chiffre d'affaires", "diapositives"},
		{"fr structure", "Revue trimestrielle avec sommaire et sans intercalaires.", []Constraint{{Kind: ConstraintStructure, Value: "agenda"}, {Kind: ConstraintStructure, Value: "no dividers"}}, "Revue trimestrielle", "sommaire"},
		{"it count and audience", "Aggiornamento del CdA sul T3 in otto diapositive. Pubblico: investitori. Il fatturato è cresciuto.",
			[]Constraint{{Kind: ConstraintSlideCount, Value: "otto"}, {Kind: ConstraintAudience, Value: "investitori"}}, "fatturato", "diapositive"},
		{"es count and audience", "Actualización del consejo, 8 diapositivas, audiencia: inversores. Los ingresos crecieron.",
			[]Constraint{{Kind: ConstraintSlideCount, Value: "8"}, {Kind: ConstraintAudience, Value: "inversores"}}, "ingresos", "diapositivas"},
		{"es structure", "Informe trimestral con índice y sin separadores.", []Constraint{{Kind: ConstraintStructure, Value: "agenda"}, {Kind: ConstraintStructure, Value: "no dividers"}}, "Informe trimestral", "índice"},
		{"de template", "Wir nutzen die warm-coral Vorlage für das Update.", []Constraint{{Kind: ConstraintTemplate, Value: "warm-coral"}}, "Update", "Vorlage"},
	}
	for _, tc := range cases {
		cleaned, got := parseConstraints(tc.brief)
		for _, w := range tc.want {
			found := false
			for _, g := range got {
				if g.Kind == w.Kind && strings.EqualFold(g.Value, w.Value) {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: constraints %+v lack %+v", tc.name, got, w)
			}
		}
		if !strings.Contains(cleaned, tc.keep) {
			t.Errorf("%s: content %q was lifted out: %q", tc.name, tc.keep, cleaned)
		}
		if strings.Contains(cleaned, tc.gone) {
			t.Errorf("%s: instruction %q stayed in the content: %q", tc.name, tc.gone, cleaned)
		}
	}
}

// The slide count a foreign brief states sets the budget, number words
// included.
func TestForeignSlideCountSetsTheBudget(t *testing.T) {
	for brief, want := range map[string]int{
		"Update, 8 Folien.":                   8,
		"Update in fünf bis sieben Folien.":   7,
		"Mise à jour en douze diapositives.":  12,
		"Aggiornamento di dieci diapositive.": 10,
		"Actualización de seis diapositivas.": 6,
	} {
		_, cs := parseConstraints(brief)
		if got := statedSlideCount(cs); got != want {
			t.Errorf("%q: stated slide count %d (%+v), want %d", brief, got, cs, want)
		}
	}
}

// English briefs read as before: the foreign cues never lift English content,
// and an English instruction is not read twice.
func TestEnglishBriefUnchangedByForeignCues(t *testing.T) {
	brief := "Board update on our Q3 results, 8 slides, audience: investors. Target: 20% margin. Public sector grew. Revenue grew 17 percent."
	cleaned, cs := parseConstraints(brief)
	if len(cs) != 2 || cs[0].Kind != ConstraintSlideCount || cs[0].Value != "8" || cs[1].Kind != ConstraintAudience || cs[1].Value != "investors" {
		t.Fatalf("constraints = %+v", cs)
	}
	for _, keep := range []string{"Target: 20% margin", "Public sector grew", "Revenue grew"} {
		if !strings.Contains(cleaned, keep) {
			t.Errorf("%q lifted out of the content: %q", keep, cleaned)
		}
	}
}

func TestForeignComparisonCuesCountOneClauseEach(t *testing.T) {
	for brief, want := range map[string]int{
		"Wir vergleichen Eigenentwicklung gegen Zukauf. Die Kosten sind klar.": 1,
		"Nous comparons le build contre le buy. Le budget est fixe.":           1,
		"Confrontiamo costruire oppure comprare. Il budget è fisso.":           1,
		"Comparamos construir frente a comprar. El presupuesto es fijo.":       1,
		"Die Kosten sind klar. Der Plan ist fertig.":                           0,
		"Compare build vs buy. We prefer buy.":                                 1,
	} {
		if got := comparisonClauseCount(brief); got != want {
			t.Errorf("%q: %d comparison clauses, want %d", brief, got, want)
		}
	}
}

func TestBriefVocabularyExtendsTheCues(t *testing.T) {
	cs := buildCueSet(map[string][]string{"slide_nouns": {"Charts"}, "audience_labels": {"Adressaten"}, "comparison_cues": {"Gegenüberstellung"}})
	if m := cs.slideCount[len(cs.slideCount)-1].FindStringSubmatch("Report in 6 Charts"); m == nil || m[1] != "6" {
		t.Errorf("extended slide noun not read: %v", m)
	}
	if m := cs.audience[len(cs.audience)-1].FindStringSubmatch("Adressaten: Aufsichtsrat"); m == nil || !strings.HasPrefix(m[1], "Aufsichtsrat") {
		t.Errorf("extended audience label not read: %v", m)
	}
	if !cs.comparisonCue("eine gegenüberstellung der optionen") {
		t.Error("extended comparison cue not read")
	}
}
