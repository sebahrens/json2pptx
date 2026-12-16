package main

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// The go-slide-creator-micna acceptance scan: every remedy a DeckSpec finding
// states — its message, its symptoms, its remediation and recommended edit —
// names fields of the slide kind it is raised on, or none. The cold-start
// journey was told to "choose dots or chevron style" on a timeline (the kind
// has no style), to hide a legend with show_legend, and to cap a grid with
// bounds / max_height_pct.

// fieldLikeRE matches what reads as a field name in advice: a snake_case
// word.
var fieldLikeRE = regexp.MustCompile(`\b[a-z]+(?:_[a-z0-9]+)+\b`)

// rawSurfaceRE matches controls and locators of the raw deck and of the
// renderer that a slide kind does not have. Pattern names are held to
// foreignPattern instead: a kind has the patterns its pattern field takes.
var rawSurfaceRE = regexp.MustCompile(`\bshape_grid\b|\bcompose\b|\bbounds\b|\boverrides?\b|chevron|\b[a-z_]+\[\d+\]\.[a-z_]+|explain_deck_spec|stacked-box|card-title|card-body|autofit|plain-bullet|rendered_shapes|continuation slides`)

// patternNameRE matches the name of a registered pattern, the longest name
// first ("process-flow-compact" before "process-flow").
var patternNameRE = func() *regexp.Regexp {
	var names []string
	for _, p := range patterns.Default().List() {
		names = append(names, regexp.QuoteMeta(p.Name()))
	}
	sort.Slice(names, func(i, j int) bool {
		if len(names[i]) != len(names[j]) {
			return len(names[i]) > len(names[j])
		}
		return names[i] < names[j]
	})
	return regexp.MustCompile(`\b(?:` + strings.Join(names, "|") + `)\b`)
}()

// kindPatterns collects, per slide kind, the patterns the kind has: the values
// its pattern field takes (semantic.SlideAlternatives) for any payload of the
// corpus. They are what list_slide_kinds publishes as the kind's compositions
// and what a degraded slide's remediation names in params.from, so advice on
// a slide of the kind may name them. Every other registered pattern is raw
// surface there (go-slide-creator-c9w86): "phase-roadmap" is the roadmap's own
// visual, and on a process slide it is a pattern the author cannot reach.
func kindPatterns(corpus map[string]map[string]any) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, deck := range corpus {
		raw, _ := json.Marshal(deck["spec"])
		var doc struct {
			Slides []map[string]any `json:"slides"`
		}
		_ = json.Unmarshal(raw, &doc)
		for _, slide := range doc.Slides {
			kind, _ := slide["kind"].(string)
			if out[kind] == nil {
				out[kind] = map[string]bool{}
			}
			for _, c := range semantic.SlideAlternatives(semantic.SlideKind(kind), slide) {
				if c.Pattern != "" {
					out[kind][c.Pattern] = true
				}
			}
		}
	}
	return out
}

// foreignPattern returns the first registered pattern a text names that the
// slide's kind does not have, or "". A kind's own name is not a pattern
// ("agenda has 11 sections").
func foreignPattern(text, kind string, own map[string]bool) string {
	for _, name := range patternNameRE.FindAllString(text, -1) {
		if !own[name] && name != kind {
			return name
		}
	}
	return ""
}

// adviceWords are snake_case words advice may use that are not fields of a
// kind: tools and their arguments, deck-level fields, and the names of the
// quality gate's criteria.
var adviceWords = func() map[string]bool {
	words := map[string]bool{
		"list_slide_kinds": true, "validate_deck_spec": true, "render_deck_spec": true, "describe_finding": true,
		"list_templates": true, "deck_id": true, "raw_json2pptx": true,
		"min_score": true, "max_topic_title_pct": true, "max_problem_slide_pct": true, "min_composition_score": true,
		"did_you_mean": true, "accent_strategy": true, "type_scale": true, "viewing_mode": true, "required_layouts": true,
		// A region's own share field, and the 1-based number responses carry beside a 0-based path.
		"size_pct": true, "slide_number": true,
	}
	// Enum values are valid advice, but are not payload field names.
	for _, value := range slides.RegionArrangements {
		words[value] = true
	}
	return words
}()

// adviceTexts collects every sentence and string fact of a finding's remedy.
func adviceTexts(f map[string]any) []string {
	var out []string
	add := func(v any) {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	add(f["message"])
	symptoms, _ := f["symptoms"].([]any)
	if ev, ok := f["evidence"].(map[string]any); ok {
		if list, ok := ev["symptoms"].([]any); ok {
			symptoms = append(symptoms, list...)
		}
	}
	for _, s := range symptoms {
		if m, ok := s.(map[string]any); ok {
			add(m["message"])
		}
	}
	params := func(holder any) {
		m, _ := holder.(map[string]any)
		add(m["hint"])
		p, _ := m["params"].(map[string]any)
		for key, v := range p {
			// A params key is a fact's name, held to the same vocabulary.
			out = append(out, key)
			add(v)
		}
	}
	if r, ok := f["remediation"].(map[string]any); ok {
		params(r["primary"])
	}
	params(f["recommended_edit"])
	return out
}

// remedyParamNames are the names of the facts a remediation carries.
var remedyParamNames = func() map[string]bool {
	out := map[string]bool{}
	for _, name := range remedyFactKeys {
		out[name] = true
	}
	for name := range scaleAdviceFactKeys {
		out[name] = true
	}
	return out
}()

func TestDeckSpecAdviceNamesOnlyFieldsOfTheKind(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	corpus := patchHarnessCorpus(t)
	for name, spec := range addressCorpus(t) {
		if !strings.HasPrefix(name, "raw/") {
			corpus["address/"+name] = map[string]any{"spec": spec, "template": "warm-coral"}
		}
	}
	// Every kind's own example, on each template of the long run.
	corpus["every kind"] = map[string]any{"spec": parityCorpus(t)["all-kinds"], "template": "warm-coral"}
	// go-slide-creator-d6wvb, -d0g2j: a row of bare steps or milestones alone
	// on its slide draws SPARSE_SINGLE_ROW_FLOW, whose pattern-level remedy
	// named numbered-step-strip, process-grid-2row, phase-roadmap and compose.
	for name, slide := range sparseFlowSlides {
		corpus[name] = map[string]any{"template": "warm-coral", "spec": decodeSpecObject(t,
			`{"meta":{"title":"Flow","source":"Illustrative"},"slides":[{"kind":"title","title":"A flow that states its claim","subtitle":"October 2026"},`+slide+`]}`)}
	}
	ownPatterns := kindPatterns(corpus)
	names := make([]string, 0, len(corpus))
	for name := range corpus {
		// The short run scans the review's decks and one kind past its count;
		// the long run every kind's counts and the address corpus, on three
		// templates.
		if _, sparse := sparseFlowSlides[name]; testing.Short() && !shortHarnessDeck(name) && !sparse {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	templates := []string{""}
	tools := map[string]mcpHandler{"validate": mc.handleValidateDeckSpec}
	wantChecked := 40
	// The short run scans the first validate of the short patch harness's
	// decks, on the template the harness names: the harness has that response,
	// from the same spec and arguments in the same test binary, so it is read
	// from there instead of validating each deck again
	// (go-slide-creator-q7cpq).
	firstValidate := map[string]any{}
	if testing.Short() {
		firstValidate = shortPatchHarnessRun(t).FirstValidate
	} else {
		templates = []string{"", "midnight-blue", "warm-coral"}
		tools["render"] = mc.handleRenderDeckSpec
		wantChecked = 150
	}
	checked, reused := 0, 0
	for _, name := range names {
		for _, override := range templates {
			args := map[string]any{"spec": corpus[name]["spec"]}
			if tpl, _ := corpus[name]["template"].(string); tpl != "" {
				args["template"] = tpl
			}
			if override != "" {
				args["template"] = override
			}
			raw, _ := json.Marshal(args["spec"])
			var doc map[string]any
			_ = json.Unmarshal(raw, &doc)
			slides, _ := doc["slides"].([]any)
			for tool, handler := range tools {
				structured, have := firstValidate[name]
				if have = have && tool == "validate" && override == ""; have {
					reused++
				} else {
					res, err := handler(context.Background(), makeRequest(args))
					if err != nil {
						t.Fatal(err)
					}
					structured = res.StructuredContent
				}
				var out map[string]any
				structuredInto(t, structured, &out)
				for _, key := range []string{"findings", "diagnostics"} {
					list, _ := out[key].([]any)
					for _, entry := range list {
						f := entry.(map[string]any)
						path, _ := f["path"].(string)
						toks := pointerTokens(path)
						if len(toks) < 2 || toks[0] != "slides" {
							continue // a deck-level finding
						}
						idx := -1
						if n, err := json.Number(toks[1]).Int64(); err == nil {
							idx = int(n)
						}
						if idx < 0 || idx >= len(slides) {
							continue
						}
						slide, _ := slides[idx].(map[string]any)
						kind, _ := slide["kind"].(string)
						vocabulary := semantic.PayloadVocabulary(semantic.SlideKind(kind))
						if kind == string(semantic.KindRawJSON2pptx) || vocabulary == nil {
							continue // the author of a raw slide wrote the raw surface
						}
						known := map[string]bool{}
						for _, v := range vocabulary {
							known[v] = true
						}
						for _, k := range semantic.AllSlideKinds() {
							known[string(k)] = true
						}
						addScaleAdviceVocabulary(known, f)
						code, _ := f["code"].(string)
						for _, text := range adviceTexts(f) {
							checked++
							// What the author wrote is quoted; only the advice is held
							// to the kind's vocabulary.
							plain := quotedRE.ReplaceAllString(text, `""`)
							if m := rawSurfaceRE.FindString(plain); m != "" {
								t.Errorf("%s/%s %s on a %s slide names %q, which the kind does not have: %s", name, tool, code, kind, m, text)
							}
							if m := foreignPattern(plain, kind, ownPatterns[kind]); m != "" {
								t.Errorf("%s/%s %s on a %s slide names the pattern %q, which is not one the kind's pattern field takes: %s", name, tool, code, kind, m, text)
							}
							for _, word := range fieldLikeRE.FindAllString(plain, -1) {
								if known[word] || adviceWords[word] || remedyParamNames[word] || strings.Contains(strings.ToLower(code), word) {
									continue
								}
								t.Errorf("%s/%s %s on a %s slide names %q, which is not a field of the kind: %s", name, tool, code, kind, word, text)
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d advice texts checked; %d responses read from the short patch harness", checked, reused)
	if testing.Short() && reused < len(firstValidate) {
		t.Errorf("%d of the short patch harness's %d first responses were read; the two short corpora have drifted apart, and decks are being validated twice", reused, len(firstValidate))
	}
	if checked < wantChecked {
		t.Fatalf("only %d advice texts checked; the corpus no longer exercises the findings", checked)
	}
	// The sparse rows draw the finding the scan is there for, and the remedy
	// its sentence states clears it.
	sparse := func(slide string) bool {
		spec := decodeSpecObject(t, `{"meta":{"title":"Flow","source":"Illustrative"},"slides":[{"kind":"title","title":"A flow that states its claim","subtitle":"October 2026"},`+slide+`]}`)
		res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec, "template": "warm-coral"}))
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		structuredInto(t, res.StructuredContent, &out)
		list, _ := out["findings"].([]any)
		for _, entry := range list {
			if code, _ := entry.(map[string]any)["code"].(string); strings.HasSuffix(code, "SPARSE_SINGLE_ROW_FLOW") {
				return true
			}
		}
		return false
	}
	for name, slide := range sparseFlowSlides {
		if !sparse(slide) {
			t.Errorf("%s: no SPARSE_SINGLE_ROW_FLOW; the scan no longer covers its wording", name)
		}
		if sparse(sparseFlowRemedied[name]) {
			t.Errorf("%s: the remedy the finding states does not clear it", name)
		}
	}
}

// sparseFlowSlides are the slide kinds that compile to a single row of short
// boxes alone on the slide; sparseFlowRemedied is each after the remedy its
// SPARSE_SINGLE_ROW_FLOW states.
var sparseFlowSlides = map[string]string{
	"sparse process with an explicit flow": `{"kind":"process","title":"Four steps take a request to production","takeaway":"Approval is the only step that waits on a person.","pattern":"process-flow","steps":[{"label":"Request"},{"label":"Review"},{"label":"Approve"},{"label":"Deploy"}]}`,
	"sparse timeline":                      `{"kind":"timeline","title":"Four milestones take the plan to production","takeaway":"Every quarter of 2026 ends on a milestone.","milestones":[{"label":"Plan","date":"Q1 2026"},{"label":"Build","date":"Q2 2026"},{"label":"Ship","date":"Q3 2026"},{"label":"Scale","date":"Q4 2026"}]}`,
}

var sparseFlowRemedied = map[string]string{
	"sparse process with an explicit flow": `{"kind":"process","title":"Four steps take a request to production","takeaway":"Approval is the only step that waits on a person.","steps":[{"label":"Request","description":"A team files the change with its risk class"},{"label":"Review","description":"Two engineers read the diff and the rollout plan"},{"label":"Approve","description":"The service owner signs off within a day"},{"label":"Deploy","description":"The pipeline rolls it out region by region"}]}`,
	"sparse timeline":                      `{"kind":"timeline","title":"Four milestones take the plan to production","takeaway":"Every quarter of 2026 ends on a milestone.","milestones":[{"label":"Plan","date":"Q1 2026","body":"Scope and budget agreed with the board"},{"label":"Build","date":"Q2 2026","body":"Core services built and tested with pilots"},{"label":"Ship","date":"Q3 2026","body":"General availability in the first two regions"},{"label":"Scale","date":"Q4 2026","body":"Remaining regions and the partner channel"}]}`,
}

// Open chart.data objects carry public renderer axis controls. Recognize them
// only on the authored chart-data location of a published scale advisory.
func addScaleAdviceVocabulary(known map[string]bool, f map[string]any) {
	edit, _ := f["recommended_edit"].(map[string]any)
	params, _ := edit["params"].(map[string]any)
	if r, ok := f["remediation"].(map[string]any); ok {
		if primary, ok := r["primary"].(map[string]any); ok {
			params, _ = primary["params"].(map[string]any)
		}
	}
	if params["fix_kind"] != explicitScaleAdvice {
		return
	}
	known[explicitScaleAdvice] = true
	path, _ := f["path"].(string)
	field, _ := params["field"].(string)
	if strings.Contains(path, "/chart/data/") && (field == "data.y_min" || field == "data.y_max") {
		known[strings.TrimPrefix(field, "data.")] = true
	}
}
