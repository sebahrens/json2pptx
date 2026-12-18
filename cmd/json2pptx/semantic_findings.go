package main

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

// One finding set and one severity model for a DeckSpec
// (go-slide-creator-x9rhq, -oh3qr, -3rn3s, -uon4b).
//
// The agent journey review found the DeckSpec loop telling three stories about
// one deck: validate_deck_spec said "no issues", render_deck_spec then blocked
// deterministic_ready on an info-level finding, and the blocking reason named
// neither the code nor the slide. The cause was structural: validate predicted
// findings from the compiled deck, render collected them from the generated
// one, and each graded them on its own scale.
//
// Everything a DeckSpec surface reports now comes from this file's pipeline:
//
//   - one collection: the diagnostics of a render (compile diagnostics, the
//     shared fit collectors, generation findings and refusals). validate runs
//     the same render into a scratch directory, so its envelope is a second
//     rendering of the same list, not a second opinion;
//   - one severity: a finding that stops deterministic_ready is an error and
//     carries blocking:true; everything else is a warning or an info and
//     never blocks. A gate criterion no single finding accounts for (the score
//     floor, the action-title share) is reported as one QUALITY_GATE finding,
//     so the gate cannot fail without an error to point at;
//   - one place for waivers: a storyline finding the deck's archetype does not
//     call for, or that meta.waivers names with a reason, is an advisory and
//     the waiver is recorded in the result.

// findingWaiver records one waived storyline finding code in a result.
type findingWaiver struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
	// Source is "meta.waivers" for an authored waiver or "meta.archetype"
	// when the deck's archetype does not call for the rule.
	Source string `json:"source"`
	// Findings is how many findings this waiver turned into advisories.
	Findings int `json:"findings"`
}

// findingSymptom is one per-field finding folded under its root cause.
type findingSymptom struct {
	Code    string `json:"code"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message,omitempty"`
	// pointer is Path as an authored JSON Pointer, once resolved.
	pointer string
}

// findingPolicy decides, for one deck, which findings block and which are
// waived.
type findingPolicy struct {
	criteria deterministic.QualityGateCriteria
	waivers  []findingWaiver
	byCode   map[string]int
}

// newFindingPolicy builds the deck's policy from its IR: the default gate
// criteria, the authored waivers, and the archetype's implied one. A nil IR
// (a deck that did not compile) waives nothing.
func newFindingPolicy(ir *semantic.DeckIR) *findingPolicy {
	p := &findingPolicy{criteria: deterministic.DefaultQualityGateCriteria(), byCode: map[string]int{}}
	if ir == nil {
		return p
	}
	add := func(w findingWaiver) {
		if _, dup := p.byCode[w.Code]; dup {
			return
		}
		p.byCode[w.Code] = len(p.waivers)
		p.waivers = append(p.waivers, w)
	}
	for _, w := range ir.Waivers {
		code, waivable := semantic.CanonicalWaivableCode(w.Code)
		if !waivable || strings.TrimSpace(w.Reason) == "" {
			continue // reported by validateMeta; never silently honoured
		}
		if sparseAliasCodes[code] {
			code = patterns.ErrCodeSlideUnderused // the one code a DeckSpec author sees
		}
		add(findingWaiver{Code: code, Reason: strings.TrimSpace(w.Reason), Source: "meta.waivers"})
	}
	// An archetype that does not expect a synthesis slide (a sales pitch, a
	// roadmap, a market analysis) is not missing an executive summary. An
	// unset archetype keeps the rule: without a stated purpose the storyline
	// default applies.
	if ir.Archetype != "" && ir.Archetype.Valid() && !ir.Executive {
		add(findingWaiver{
			Code:   patterns.ErrCodeNoExecutiveSummary,
			Reason: fmt.Sprintf("archetype %q does not call for an executive summary", ir.Archetype),
			Source: "meta.archetype",
		})
	}
	return p
}

// waiverFor returns the waiver covering code, or nil.
func (p *findingPolicy) waiverFor(code string) *findingWaiver {
	if p == nil {
		return nil
	}
	if i, ok := p.byCode[code]; ok {
		return &p.waivers[i]
	}
	return nil
}

// gateFindings returns the findings the score and the quality gate judge:
// everything except what the deck waived.
func (p *findingPolicy) gateFindings(fit []patterns.FitFinding) []patterns.FitFinding {
	if p == nil || len(p.waivers) == 0 {
		return fit
	}
	out := make([]patterns.FitFinding, 0, len(fit))
	for _, f := range fit {
		if p.waiverFor(f.Code) == nil {
			out = append(out, f)
		}
	}
	return out
}

// applyWaivers applies the deck's waivers and returns the diagnostics that
// remain. A waived storyline finding stays in the list as an advisory; a
// waived advice finding (a rhythm note, the template's chrome, a layout
// suggestion) is acknowledged and silenced: it leaves the list and the waiver
// entry counts it (go-slide-creator-jbu6e).
func (p *findingPolicy) applyWaivers(diags []semanticDiagnostic) []semanticDiagnostic {
	if p == nil {
		return diags
	}
	kept := make([]semanticDiagnostic, 0, len(diags))
	for i := range diags {
		w := p.waiverFor(diags[i].Code)
		if w == nil {
			kept = append(kept, diags[i])
			continue
		}
		advice := semantic.IsAdvisoryWaiver(w.Code)
		if advice && diagnosticBlocks(diags[i]) {
			kept = append(kept, diags[i])
			continue // an advice waiver never lifts a block
		}
		w.Findings++
		if advice {
			continue
		}
		diags[i].Waived = w.Reason
		setDiagnosticSeverity(&diags[i], diagnostics.SeverityInfo)
		kept = append(kept, diags[i])
	}
	return kept
}

// recorded returns the waivers a result reports: every authored waiver, and
// the archetype's only when it actually waived something.
func (p *findingPolicy) recorded() []findingWaiver {
	if p == nil {
		return nil
	}
	var out []findingWaiver
	for _, w := range p.waivers {
		if w.Source == "meta.archetype" && w.Findings == 0 {
			continue
		}
		out = append(out, w)
	}
	return out
}

// fitFindingSeverity is the DeckSpec severity of a fit finding: error exactly
// when the default quality gate blocks on it; a finding that warns without
// blocking (a title that overflows even wrapped at the floor) is a warning;
// info otherwise.
func fitFindingSeverity(f patterns.FitFinding) (string, bool) {
	if deterministic.BlocksGate(f, deterministic.DefaultQualityGateCriteria()) {
		return string(diagnostics.SeverityError), true
	}
	if (f.Code == patterns.ErrCodeTitleOverflow || patterns.IsPictureNotShown(f)) && f.Severity() == string(diagnostics.SeverityWarning) {
		return string(diagnostics.SeverityWarning), false
	}
	if f.Code == patterns.ErrCodeTitleFragmented && f.Fix != nil && f.Fix.Params["suggested_layout_id"] != nil {
		// A pinned layout keeps the slide on the rail and a wider one is known:
		// visible, never blocking (an engine-moved slide never reaches here).
		return string(diagnostics.SeverityWarning), false
	}
	// A slide split onto a (cont.) page always warns and never blocks
	// (go-slide-creator-hcwrh).
	if f.Code == patterns.ErrCodeSlideContinued {
		return string(diagnostics.SeverityWarning), false
	}
	return string(diagnostics.SeverityInfo), false
}

// setDiagnosticSeverity sets a diagnostic's severity and the blocking flag
// that follows from it, on both of its renderings.
func setDiagnosticSeverity(d *semanticDiagnostic, sev diagnostics.Severity) {
	d.Severity = string(sev)
	d.Blocking = sev == diagnostics.SeverityError
	if d.diag != nil {
		d.diag.Severity = sev
	}
}

// codeQualityGate is the finding reported when the quality gate fails on a
// criterion no single finding accounts for.
const codeQualityGate = patterns.ErrCodeQualityGate

// qualityGateDiagnostics reports the gate's aggregate reasons — and, as a
// safety net, any failure no blocking finding explains — as deck-level error
// findings, so a failed gate always has an error to point at.
func qualityGateDiagnostics(gate *deterministic.QualityGate, diags []semanticDiagnostic) []semanticDiagnostic {
	if gate == nil || gate.Passed {
		return nil
	}
	reasons := deterministic.AggregateGateReasons(gate)
	if len(reasons) == 0 && !hasBlockingDiagnostic(diags) {
		reasons = gate.Reasons
		if len(reasons) == 0 {
			reasons = []string{"failed"}
		}
	}
	out := make([]semanticDiagnostic, 0, len(reasons))
	for _, r := range reasons {
		msg := "quality gate: " + r
		counted := gateReasonCounted(r, diags)
		if names := gateReasonContributors(counted); names != "" {
			msg += " — " + names
		}
		// The evidence rides in Details for the validate envelope and in
		// Evidence for the render verdict: both report the same facts.
		evidence := gateReasonEvidence(r, counted)
		d := diagnostics.Diagnostic{Code: codeQualityGate, Path: "slides", Message: msg, Severity: diagnostics.SeverityWarning, Details: evidence}
		sd := semanticDiagFromCompile(d)
		sd.Evidence = evidence
		out = append(out, sd)
	}
	return out
}

// gateCriterion names the quality-gate criterion an aggregate reason is about.
func gateCriterion(reason string) string {
	switch {
	case strings.Contains(reason, "lack an action title"):
		return "max_topic_title_pct"
	case strings.Contains(reason, "slides carry findings"):
		return "max_problem_slides_pct"
	case strings.HasPrefix(reason, "composition "):
		return "min_composition_score"
	case strings.HasPrefix(reason, "score "):
		return "min_score"
	}
	return ""
}

// gateReasonEvidence is a QUALITY_GATE finding's evidence: the criterion that
// failed and every advisory counted against it, as {code, path} — the findings
// of this same response whose fixes clear the gate. The message names the
// first six; an agent reads them all here instead of parsing the sentence.
func gateReasonEvidence(reason string, counted []semanticDiagnostic) map[string]any {
	evidence := map[string]any{}
	if c := gateCriterion(reason); c != "" {
		evidence["criterion"] = c
	}
	if len(counted) > 0 {
		list := make([]any, 0, len(counted))
		for _, d := range counted {
			entry := map[string]any{"code": d.Code}
			if p := diagnosticPointer(d); p != "" {
				entry["path"] = p
			}
			list = append(list, entry)
		}
		evidence["counted"] = list
	}
	if len(evidence) == 0 {
		return nil
	}
	return evidence
}

// gateReasonCounted lists the advisories behind an aggregate gate reason: the
// topic titles for the action-title share, the scored fit advisories for the
// score floor and the problem-slide share.
func gateReasonCounted(reason string, diags []semanticDiagnostic) []semanticDiagnostic {
	var counted []semanticDiagnostic
	wantTitle := strings.Contains(reason, "lack an action title")
	if strings.HasPrefix(reason, "composition ") {
		return nil // deck rhythm, named by the reason's own codes and fix
	}
	for _, d := range diags {
		if d.Blocking || d.Waived != "" || d.Action == "" || d.Action == "info" || deterministic.CostsNothingByCode(d.Code) {
			continue // not a scored fit advisory
		}
		if wantTitle != (d.Code == patterns.ErrCodeTitleNotAction) {
			continue
		}
		counted = append(counted, d)
	}
	return counted
}

// gateReasonContributors names the counted advisories in the gate's sentence.
func gateReasonContributors(counted []semanticDiagnostic) string {
	names := make([]string, 0, len(counted))
	for _, d := range counted {
		names = append(names, diagnosticName(d))
	}
	const limit = 6
	if len(names) > limit {
		names = append(names[:limit], fmt.Sprintf("+%d more", len(names)-limit))
	}
	if len(names) == 0 {
		return ""
	}
	return "advisories counted: " + strings.Join(names, ", ")
}

// diagnosticName is a finding's "CODE at path" name.
func diagnosticName(d semanticDiagnostic) string {
	if p := diagnosticPointer(d); p != "" {
		return d.Code + " at " + p
	}
	return d.Code
}

// diagnosticPointer is where a diagnostic sits in the authored spec, as a JSON
// Pointer: its DeckSpec path, or its slide when the finding could not be
// traced to a field. Reasons and gate messages name findings by it, so prose
// and the path field agree (go-slide-creator-pilpn).
func diagnosticPointer(d semanticDiagnostic) string {
	if d.address != nil {
		return d.address.Path
	}
	if d.SemanticPath != "" && !strings.HasPrefix(d.SemanticPath, "/") {
		return specPointer(d.SemanticPath)
	}
	if d.SlideIndex != nil {
		return "/slides/" + strconv.Itoa(*d.SlideIndex)
	}
	return ""
}

// isPlaceholderFinding reports whether a diagnostic is a blocking finding for
// placeholder copy the product itself emitted.
func isPlaceholderFinding(d semanticDiagnostic) bool {
	if d.Evidence == nil {
		return false
	}
	_, ok := d.Evidence[semantic.PlaceholderDetail]
	return ok && diagnosticBlocks(d)
}

func hasBlockingDiagnostic(diags []semanticDiagnostic) bool {
	for _, d := range diags {
		if diagnosticBlocks(d) {
			return true
		}
	}
	return false
}

// diagnosticBlocks reports whether a diagnostic blocks. Blocking, error
// severity and a refuse action are one fact under the severity model; a
// diagnostic built by hand may state only one of them.
func diagnosticBlocks(d semanticDiagnostic) bool {
	return d.Blocking || d.Severity == string(diagnostics.SeverityError) || d.Action == "refuse"
}

// rootCausePathRE matches the slide-level container a capacity finding is
// reported on: the slide's pattern, compose envelope or shape grid.
var rootCausePathRE = regexp.MustCompile(`^/slides/\d+/(pattern|compose|shape_grid)$`)

// groupRootCauses folds per-field readability refusals under the capacity
// finding that causes them (go-slide-creator-3rn3s). A pattern that needs
// 392pt in a 311pt content area shrinks every cell: that is not one
// info ("needs 392pt, holds 311pt") beside ten errors, one per shrunk field.
// The capacity finding carries the blocking severity and lists the shrunk
// fields as its symptoms; fixing it clears them all.
func groupRootCauses(diags []semanticDiagnostic) []semanticDiagnostic {
	return collapseDiagnostics(groupCapacityCauses(diags))
}

// groupCapacityCauses is the capacity rule of groupRootCauses.
func groupCapacityCauses(diags []semanticDiagnostic) []semanticDiagnostic {
	roots := map[int]int{} // raw slide index -> index of its root in diags
	for i, d := range diags {
		if d.Code != patterns.ErrCodeBodyTooLong || !rootCausePathRE.MatchString(d.RawPath) {
			continue
		}
		if idx := slidepath.SlideIndex(d.RawPath); idx >= 0 {
			if _, seen := roots[idx]; !seen {
				roots[idx] = i
			}
		}
	}
	if len(roots) == 0 {
		return diags
	}
	drop := map[int]bool{}
	for i, d := range diags {
		if d.Code != patterns.ErrCodeTextBelowReadableMin || !d.Blocking {
			continue
		}
		rootAt, ok := roots[symptomSlideIndex(d)]
		if !ok {
			continue
		}
		root := &diags[rootAt]
		adoptRefusalMeasurement(root, d)
		root.Symptoms = append(root.Symptoms, findingSymptom{Code: d.Code, Path: cmp.Or(d.SemanticPath, d.RawPath), Message: d.Message})
		drop[i] = true
	}
	if len(drop) == 0 {
		return diags
	}
	out := make([]semanticDiagnostic, 0, len(diags)-len(drop))
	for i := range diags {
		if drop[i] {
			continue
		}
		d := diags[i]
		if len(d.Symptoms) > 0 {
			setDiagnosticSeverity(&d, diagnostics.SeverityError)
			if d.diag != nil {
				if d.diag.Details == nil {
					d.diag.Details = map[string]any{}
				}
				d.diag.Details[symptomsDetail] = symptomsEvidence(d.Symptoms)
			}
		}
		out = append(out, d)
	}
	return out
}

// adoptRefusalMeasurement gives a capacity finding the measured size of the
// generation refusal folded under it. The paragraph the refusal quotes is one
// symptom, not the cause: naming it sent an author to shorten an option's
// name when the row's detail line was what did not fit
// (go-slide-creator-4mmvb).
func adoptRefusalMeasurement(root *semanticDiagnostic, refusal semanticDiagnostic) {
	if refusal.Action != "refuse" || refusal.Evidence == nil || root.Evidence != nil {
		return
	}
	root.Evidence = map[string]any{}
	for _, k := range []string{"measured", "allowed", "viewing_mode"} {
		if v, ok := refusal.Evidence[k]; ok {
			root.Evidence[k] = v
		}
	}
}

// symptomsDetail is the Details / evidence key a root-cause finding lists its
// symptoms under in the validate envelope.
const symptomsDetail = "symptoms"

func symptomsEvidence(symptoms []findingSymptom) []any {
	out := make([]any, 0, len(symptoms))
	for _, s := range symptoms {
		entry := map[string]any{"code": s.Code}
		if s.Path != "" {
			entry["path"] = s.Path
		}
		if s.Message != "" {
			entry["message"] = s.Message
		}
		out = append(out, entry)
	}
	return out
}

// symptomSlideIndex is the raw slide a symptom belongs to.
func symptomSlideIndex(d semanticDiagnostic) int {
	if idx := slidepath.SlideIndex(d.RawPath); idx >= 0 {
		return idx
	}
	if d.SlideIndex != nil {
		return *d.SlideIndex
	}
	return -1
}

// finishFitDiagnostics maps a render's fit findings onto DeckSpec diagnostics
// with the deck's one severity model applied.
func finishFitDiagnostics(sm *semantic.SourceMap, ir *semantic.DeckIR, fit []patterns.FitFinding) []semanticDiagnostic {
	out := make([]semanticDiagnostic, 0, len(fit))
	underused := map[int]bool{}
	// A slide's own SLIDE_UNDERUSED is measured on the slide and outranks an
	// alias of it, whatever order the collectors ran in.
	native := map[int]bool{}
	for _, f := range fit {
		if _, ok := sparseAsUnderused(ir, f); ok && f.Code == patterns.ErrCodeSlideUnderused {
			native[slidepath.SlideIndex(f.Path)] = true
		}
	}
	for _, f := range fit {
		if authorHasNoLever(ir, f) {
			continue
		}
		alias := f.Code != patterns.ErrCodeSlideUnderused
		f, ok := sparseAsUnderused(ir, f)
		if ok {
			// One under-filled slide is one finding (go-slide-creator-5ovie).
			if idx := slidepath.SlideIndex(f.Path); idx >= 0 {
				if underused[idx] || alias && native[idx] {
					continue
				}
				underused[idx] = true
			}
		}
		d := semanticDiagFromFitWithIR(sm, ir, f)
		if f.Path == rotatedAccentDeckPath && d.SemanticPath == "" {
			d.SemanticPath = "meta.accent_strategy"
			if d.diag != nil {
				d.diag.Path = d.SemanticPath
			}
		}
		out = append(out, d)
	}
	return out
}

// sparseAliasCodes are the sparse-slide findings a DeckSpec author sees as the
// one SLIDE_UNDERUSED: they measure the same emptiness differently and their
// percentages disagreed. The raw fit report keeps them, so documented raw
// contracts and waivers by those codes still resolve.
var sparseAliasCodes = map[string]bool{
	patterns.ErrCodeSlideUnderused:    true,
	patterns.ErrCodeSparseFill:        true,
	patterns.ErrCodeSparseLayout:      true,
	patterns.ErrCodeSparsePlaceholder: true,
}

// sparseAsUnderused reports f as SLIDE_UNDERUSED when it is a sparse-slide
// finding on a DeckSpec slide. A raw_json2pptx slide keeps its own code.
func sparseAsUnderused(ir *semantic.DeckIR, f patterns.FitFinding) (patterns.FitFinding, bool) {
	if !sparseAliasCodes[f.Code] {
		return f, false
	}
	idx := slidepath.SlideIndex(f.Path)
	if ir == nil || idx < 0 || idx >= len(ir.Slides) || ir.Slides[idx].Kind == semantic.KindRawJSON2pptx {
		return f, false
	}
	if f.Code != patterns.ErrCodeSlideUnderused {
		f = asUnderusedFinding(f)
	}
	return f, true
}

// aliasReasons are the clauses the alias producers' findings give the one
// sentence SLIDE_UNDERUSED states.
var aliasReasons = map[string]string{
	patterns.ErrCodeSparseFill:        "large filled blocks are mostly empty inside",
	patterns.ErrCodeSparsePlaceholder: "the text sits at the top of a mostly empty slide",
	patterns.ErrCodeSparseLayout:      "the slide is mostly empty",
}

// asUnderusedFinding is an alias finding in SLIDE_UNDERUSED's words: one
// measure, the share of the layout's content zone the slide's content covers
// (content_area_pct, held to threshold_pct), whichever producer raised it. The
// producers' own numbers (text share of a box, box share of the slide, text
// height in a placeholder, grid area) have other denominators and stay in the
// raw fit report. A finding whose producer did not state the measure keeps its
// sentence.
func asUnderusedFinding(f patterns.FitFinding) patterns.FitFinding {
	var params map[string]any
	if f.Fix != nil {
		params = f.Fix.Params
	}
	pct, hasPct := params["content_area_pct"].(float64)
	threshold, hasThreshold := params["threshold_pct"].(float64)
	reason := aliasReasons[f.Code]
	f.Code = patterns.ErrCodeSlideUnderused
	f.Fix = nil
	if hasPct && hasThreshold {
		f.Message = fitfindings.UnderusedCoverageMessage(pct, threshold, reason)
		f.Fix = &patterns.FixSuggestion{Kind: "add_detail_or_resize", Params: map[string]any{
			"content_area_pct": pct, "threshold_pct": threshold,
		}}
	}
	return f
}

// authorHasNoLever reports a finding the DeckSpec author cannot act on: it
// names a knob that exists only in the compiled slide (a body placeholder's
// vertical_align, the type size a generated pattern gives its heading), and a
// kind's compiler owns both. A raw_json2pptx slide is the author's own payload
// and keeps them. An info about a lever the author does not hold keeps a
// repair journey from ending clean.
func authorHasNoLever(ir *semantic.DeckIR, f patterns.FitFinding) bool {
	idx := slidepath.SlideIndex(f.Path)
	if ir == nil || idx < 0 || idx >= len(ir.Slides) || ir.Slides[idx].Kind == semantic.KindRawJSON2pptx {
		return false
	}
	switch f.Code {
	case patterns.ErrCodeTypeHierarchyFlat:
		// chart-insights-split (go-slide-creator-tqkos) and photo_grid
		// (go-slide-creator-jbugk) size their heading a step above its body,
		// so neither needs this. What still does is next_steps: its bold
		// "Decisions requested" lines sit at the 18pt of the plain action
		// rows, set apart by the accent rule and the label, and the author
		// has no size knob. Run over examples/semantic and the playbooks
		// with this branch off, that is the only hit.
		return true
	case patterns.ErrCodeVerticalImbalance:
		if f.Fix == nil || f.Fix.Kind != "set_vertical_align" {
			return false
		}
		_, placeholder := f.Fix.Params["placeholder_id"]
		return placeholder
	}
	return false
}

// withoutNoLeverFindings drops the findings authorHasNoLever hides from the
// diagnostics, so the score and the gate charge only what a diagnostic names.
func withoutNoLeverFindings(ir *semantic.DeckIR, fit []patterns.FitFinding) []patterns.FitFinding {
	out := make([]patterns.FitFinding, 0, len(fit))
	for _, f := range fit {
		if !authorHasNoLever(ir, f) {
			out = append(out, f)
		}
	}
	return out
}

// blockingFindingReasons names every blocking finding: "CODE at path", or
// "CODE at a, b, c (+N more)" when a code blocks in several places. The
// quality gate's own sentence is appended for a QUALITY_GATE finding, since
// that finding IS the reason.
func blockingFindingReasons(diags []semanticDiagnostic) []string {
	paths := map[string][]string{}
	messages := map[string][]string{}
	var codes []string
	exemplar := false
	for _, d := range diags {
		if !diagnosticBlocks(d) {
			continue
		}
		if _, seen := paths[d.Code]; !seen {
			codes = append(codes, d.Code)
			paths[d.Code] = nil
		}
		if p := diagnosticPointer(d); p != "" && !stringListHas(paths[d.Code], p) {
			paths[d.Code] = append(paths[d.Code], p)
		}
		for _, m := range d.members {
			// A folded entry blocks at every path it stands for.
			if p := specPointer(m.Path); p != "" && !stringListHas(paths[d.Code], p) {
				paths[d.Code] = append(paths[d.Code], p)
			}
		}
		if isPlaceholderFinding(d) {
			exemplar = true
		}
		if d.Code == codeQualityGate {
			messages[d.Code] = append(messages[d.Code], strings.TrimPrefix(d.Message, "quality gate: "))
		}
	}
	sort.Strings(codes)
	const limit = 4
	reasons := make([]string, 0, len(codes)+1)
	if exemplar {
		// The same token make_deck leads with: the deck still carries copy the
		// product wrote as scaffolding (go-slide-creator-327g6).
		reasons = append(reasons, exemplarContentReason)
	}
	for _, code := range codes {
		reason := code
		if ps := paths[code]; len(ps) > 0 {
			shown := ps
			if len(shown) > limit {
				shown = shown[:limit]
			}
			reason += " at " + strings.Join(shown, ", ")
			if extra := len(ps) - len(shown); extra > 0 {
				reason += fmt.Sprintf(" (+%d more)", extra)
			}
		}
		if ms := messages[code]; len(ms) > 0 {
			reason += ": " + strings.Join(ms, "; ")
		}
		reasons = append(reasons, reason)
	}
	return reasons
}

func stringListHas(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// --- a render that did not produce a deck -----------------------------------

var slideNumberRE = regexp.MustCompile(`\bslide (\d+)\b`)

// buildSemanticRunFailure is buildSemanticRenderFailure for a render that
// compiled but was refused or failed while running. It reports what a single
// refusal string cannot: every contract error on the compiled slides at the
// DeckSpec path that carries it (a raw_json2pptx slide's unknown pattern or
// diagram key surfaces here, not only as "invalid slide specification: slide 1:
// …", go-slide-creator-uon4b), and the fit findings on the rest of the deck,
// so one render names every over-full slide rather than the first refused
// paragraph (go-slide-creator-3rn3s). rr is whatever the run resolved before
// it stopped.
func buildSemanticRunFailure(input *PresentationInput, cr *semantic.CompileResult, rr RenderResult, err error, known ...semanticDiagnostic) semanticRenderResult {
	res := buildSemanticRenderFailureOn(cr, err, input)
	// explained: the failure is already a finding (a refusal, an asset the
	// caller resolved, a contract or layout error found below).
	explained := generationRefusal(err) != nil || errors.As(err, new(*StrictFitRefusal)) || len(known) > 0
	for _, d := range known {
		res.Diagnostics = appendDistinctDiagnostic(res.Diagnostics, d)
	}
	if input == nil || cr == nil {
		return res
	}
	sm, ir := cr.SourceMap, cr.IR

	contract := compiledContractDiagnostics(input, cr, rr)
	if ir != nil && len(rr.TemplateLayouts) > 0 {
		// A layout the deck requires and the template lacks stops generation;
		// name the requirement rather than the generator's error.
		for _, d := range requiredLayoutTemplateDiagnostics(ir.LayoutCoverage.Requested, input.Template, rr.TemplateLayouts) {
			contract = append(contract, semanticDiagFromCompile(d))
		}
	}
	// A slide the caller already refused (an asset it names does not resolve)
	// keeps that finding: the contract checks below would only restate it as
	// the conversion's failure to load the same asset.
	refused := blockedSlides(known)
	for _, d := range contract {
		if d.SlideIndex != nil && refused[*d.SlideIndex] {
			continue
		}
		if diagnosticBlocks(d) {
			explained = true
		}
		res.Diagnostics = appendDistinctDiagnostic(res.Diagnostics, d)
	}
	// A refusal that carries located findings is reported in them, each at its
	// DeckSpec path — the finding a raw deck gets, inside the raw slide: an
	// enum value outside its set, a block the generator refused to drop
	// (go-slide-creator-ni65k).
	for _, d := range locatedRefusalDiagnostics(err) {
		if idx := slidepath.SlideIndex(d.Path); idx >= 0 && !refused[idx] {
			res.Diagnostics = appendContractDiagnostics(res.Diagnostics, []diagnostics.Diagnostic{d}, sm, ir, idx)
			explained = true
		}
	}

	if rr.SlideWidth > 0 && len(contract) == 0 {
		fit := collectFitFindings(input, rr.TemplateLayouts, rr.SlideWidth, rr.SlideHeight, &rr.TemplateTheme)
		// A slide that continued on a slide of its own: the findings were
		// measured on the deck as rendered, the DeckSpec knows the slides the
		// author wrote.
		fit = remapToAuthoredSlides(fit, input)
		fit = collapseRotatedAccentFindings(dedupFitFindings(fit))
		patterns.SortCanonical(fit, slidepath.SlideIndex)
		static := finishFitDiagnostics(sm, ir, fit)
		res.Diagnostics = mergeStaticDiagnostics(res.Diagnostics, static)
	} else {
		// The fit pass waits for the contract errors, but the deck-level
		// storyline findings (NO_EXECUTIVE_SUMMARY blocks) read only the
		// compiled slides: they are reported on this first call, not on the
		// call after the others clear (go-slide-creator-k6g7p).
		story := collectStorylineFindings(authoredView(input))
		res.Diagnostics = mergeStaticDiagnostics(res.Diagnostics, finishFitDiagnostics(sm, ir, story))
	}
	input = authoredView(input)

	policy := newFindingPolicy(ir)
	res.Diagnostics = policy.applyWaivers(res.Diagnostics)
	res.Waivers = policy.recorded()
	deckSpecWording(res.Diagnostics, input, ir)
	res.Diagnostics = groupRootCauses(res.Diagnostics)

	// A failed render always has an error to point at. A failure no finding
	// explains (a conversion error outside the contract checks, an output
	// validation refusal) is reported as one, on the slide it names.
	if !explained {
		res.Diagnostics = append(res.Diagnostics, semanticDiagFromCompile(unexplainedFailureDiagnostic(err, sm.SlidePath)))
	}
	return res
}

// unexplainedFailureDiagnostic reports a failed render no finding explains,
// on the slide the error or its blocking output finding names.
func unexplainedFailureDiagnostic(err error, slidePath func(int) string) diagnostics.Diagnostic {
	code := diagnostics.CodeGenerationFailed
	var invalid *OutputValidationFailure
	if errors.As(err, &invalid) {
		code = diagnostics.CodeOutputValidationError
	}
	d := diagnostics.Diagnostic{Code: string(code), Message: err.Error(), Severity: diagnostics.SeverityError}
	if m := slideNumberRE.FindStringSubmatch(err.Error()); m != nil {
		if n, convErr := strconv.Atoi(m[1]); convErr == nil && n >= 1 {
			d.Path = slidePath(n - 1)
		}
	}
	if invalid == nil || invalid.Report == nil {
		return d
	}
	// The blocking finding names its slide: point at it.
	for _, f := range invalid.Report.Blocking() {
		if f.SlideIndex >= 0 {
			d.Path = slidePath(f.SlideIndex)
			break
		}
	}
	return d
}

// blockedSlides are the compiled slides ds carry a blocking finding for.
func blockedSlides(ds []semanticDiagnostic) map[int]bool {
	out := map[int]bool{}
	for _, d := range ds {
		if d.SlideIndex != nil && diagnosticBlocks(d) {
			out[*d.SlideIndex] = true
		}
	}
	return out
}

// locatedRefusalDiagnostics are the findings a failed run's error carries with
// a place in the compiled deck: a generator refusal about dropped content, and
// the findings of a deck the verdict refused.
func locatedRefusalDiagnostics(err error) []diagnostics.Diagnostic {
	located := contentDropRefusalDiagnostics(err)
	var refusal *deckRefusal
	if errors.As(err, &refusal) {
		located = append(located, refusal.Diagnostics...)
	}
	return located
}

// mergeStaticDiagnostics adds the static fit pass to a failed render's
// diagnostics. A generation refusal and the static pass can both report the
// refused field; the refusal is kept (it carries the measured size) and takes
// the static finding's place, with its envelope rendering. A fit finding the
// failed run already reported is not reported a second time.
func mergeStaticDiagnostics(have, static []semanticDiagnostic) []semanticDiagnostic {
	key := func(d semanticDiagnostic) string { return d.Code + "\x00" + cmp.Or(d.SemanticPath, d.RawPath) }
	isRefusal := func(d semanticDiagnostic) bool { return d.Action == "refuse" }
	fitAt := map[string]int{} // the run's own fit findings, by code and path
	out := make([]semanticDiagnostic, 0, len(have)+len(static))
	for i, d := range have {
		if d.Action != "" {
			if _, dup := fitAt[key(d)]; !dup {
				fitAt[key(d)] = i
			}
		}
		if !isRefusal(d) {
			out = append(out, d)
		}
		// A refusal is placed where its static twin sits, or appended below.
	}
	placed := map[int]bool{}
	for _, s := range static {
		i, twin := fitAt[key(s)]
		switch {
		case !twin:
			out = append(out, s)
		case isRefusal(have[i]) && !placed[i]:
			refusal := have[i]
			if s.diag != nil {
				refusal.diag = s.diag
			}
			placed[i] = true
			out = append(out, refusal)
		}
	}
	for i, d := range have {
		if isRefusal(d) && !placed[i] {
			out = append(out, d)
		}
	}
	return out
}

// appendDistinctDiagnostic appends d unless the same code is already reported
// at the same path.
func appendDistinctDiagnostic(list []semanticDiagnostic, d semanticDiagnostic) []semanticDiagnostic {
	for _, have := range list {
		if have.Code == d.Code && have.SemanticPath == d.SemanticPath {
			return list
		}
	}
	return append(list, d)
}

// --- raw slide contracts -----------------------------------------------------

// compiledContractDiagnostics runs the pattern and diagram data contracts
// generation enforces over the compiled slides and reports each failure at a
// DeckSpec path: inside the raw slide for a raw_json2pptx payload
// ("slides[2].slide.pattern.values.current"), at the mapped source field
// otherwise. These are the checks validate_input runs on a raw deck; a
// DeckSpec carrying a raw slide skipped them, so validate_deck_spec said "no
// issues" for a payload render_deck_spec then refused
// (go-slide-creator-uon4b).
func compiledContractDiagnostics(input *PresentationInput, cr *semantic.CompileResult, rr RenderResult) []semanticDiagnostic {
	if input == nil {
		return nil
	}
	var sm *semantic.SourceMap
	var ir *semantic.DeckIR
	if cr != nil {
		sm, ir = cr.SourceMap, cr.IR
	}
	reg := patterns.Default()
	var out []semanticDiagnostic
	// With the template resolved, the checks are the structural verdict every
	// raw-deck surface reports (deck_verdict.go), so a raw slide's fault has
	// the code and the path validate_input gives it (go-slide-creator-9k5fh).
	// A conversion refusal that is a fit verdict is left to the caller, which
	// reports it from the refusal itself with its measurement.
	var verdict map[int][]diagnostics.Diagnostic
	if len(rr.TemplateLayouts) > 0 && rr.SlideWidth > 0 {
		structural := dryRunOutput{Valid: true, verdictOnly: true}
		deckStructuralDiagnosticsWhere(&structural, input, &types.TemplateAnalysis{
			Layouts: rr.TemplateLayouts, Theme: rr.TemplateTheme, Metadata: rr.TemplateMetadata,
			SlideWidth: rr.SlideWidth, SlideHeight: rr.SlideHeight,
		}, func(err error) bool { return len(conversionFitRefusals(err)) == 0 })
		verdict = map[int][]diagnostics.Diagnostic{}
		for _, d := range structural.Diagnostics {
			if idx := slidepath.SlideIndex(d.Path); idx >= 0 {
				verdict[idx] = append(verdict[idx], d)
			}
		}
	}
	for i := range input.Slides {
		slide := &input.Slides[i]
		var raw []diagnostics.Diagnostic
		if verdict != nil {
			out = appendContractDiagnostics(out, verdict[i], sm, ir, i)
			continue
		}
		ctx := patterns.ExpandContext{
			Theme:       rr.TemplateTheme,
			Metadata:    rr.TemplateMetadata,
			SlideWidth:  rr.SlideWidth,
			SlideHeight: rr.SlideHeight,
			SlideIndex:  i,
		}
		if slide.Pattern != nil || slide.Compose != nil || slide.ShapeGrid != nil {
			raw = append(raw, slidePatternDiagnostics(slide, i, ctx, reg)...)
		}
		for j, item := range slide.Content {
			if item.Type == "chart" || item.Type == "diagram" {
				raw = append(raw, contentDiagramValidationDiagnostics(item, i, j)...)
			}
		}
		if len(raw) == 0 {
			// Grid diagrams are checked only on a slide whose patterns resolve:
			// an unresolved pattern has no grid to inspect.
			raw = append(raw, gridDiagramValidationDiagnostics(slide.ShapeGrid, i, "shape_grid", slidepath.ShapeGrid(i))...)
			if rr.SlideWidth > 0 {
				theme := rr.TemplateTheme
				if pg := expandSlidePatternGrid(slide, i, rr.SlideWidth, rr.SlideHeight, &theme); pg != nil {
					raw = append(raw, gridDiagramValidationDiagnostics(pg, i, "pattern "+slide.Pattern.Name, slidepath.SlideField(i, "pattern"))...)
				}
			}
			raw = append(raw, composeDiagramValidationDiagnostics(slide.Compose, i, slidepath.SlideField(i, "compose"))...)
		}
		out = appendContractDiagnostics(out, raw, sm, ir, i)
	}
	return out
}

// appendContractDiagnostics adds the error findings of raw, which are about
// compiled slide i, to out at their DeckSpec paths.
func appendContractDiagnostics(out []semanticDiagnostic, raw []diagnostics.Diagnostic, sm *semantic.SourceMap, ir *semantic.DeckIR, i int) []semanticDiagnostic {
	for _, d := range raw {
		if d.Severity != diagnostics.SeverityError {
			continue
		}
		rawPath := d.Path
		d.Path = contractSemanticPath(sm, ir, i, rawPath)
		d.Message = strings.TrimSuffix(d.Message, " (generate would refuse this deck)")
		d.Message = slideNumberMessage(d.Message, i, i)
		sd := semanticDiagFromCompile(d)
		sd.RawPath = rawPath
		idx := i
		sd.SlideIndex = &idx
		out = appendDistinctDiagnostic(out, sd)
	}
	return out
}

// contractSemanticPath maps a contract finding's raw pointer to the DeckSpec.
// A raw_json2pptx slide carries its payload verbatim under "slide", so the
// pointer's tail is a path inside it; any other kind goes through the source
// map and falls back to the slide.
func contractSemanticPath(sm *semantic.SourceMap, ir *semantic.DeckIR, rawIdx int, rawPath string) string {
	slidePath := sm.SlidePath(rawIdx)
	if ir != nil && rawIdx < len(ir.Slides) && ir.Slides[rawIdx].Kind == semantic.KindRawJSON2pptx {
		tail := strings.TrimPrefix(rawPath, slidepath.Slide(rawIdx))
		if tail != rawPath {
			return slidePath + ".slide" + pointerTailToDotted(tail)
		}
		return slidePath + ".slide"
	}
	if semPath, _, mapped := sm.ResolveSemantic(rawPath); mapped && semPath != "" {
		return semPath
	}
	return slidePath
}

// pointerTailToDotted renders a JSON Pointer tail ("/content/1/data/primary/2")
// in DeckSpec path notation (".content[1].data.primary[2]"). A tail that
// already uses dotted notation after its last pointer token is kept.
func pointerTailToDotted(tail string) string {
	var b strings.Builder
	for _, tok := range strings.Split(strings.TrimPrefix(tail, "/"), "/") {
		if tok == "" {
			continue
		}
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		if _, err := strconv.Atoi(tok); err == nil {
			b.WriteString("[" + tok + "]")
			continue
		}
		b.WriteString("." + tok)
	}
	return b.String()
}

// --- the validate envelope ----------------------------------------------------

// envelopeDiagnostics renders a render's diagnostics as the transport-neutral
// diagnostics validate_deck_spec's envelope is built from. Severity, path and
// code are the render's own, so the two tools cannot disagree about a finding.
func envelopeDiagnostics(diags []semanticDiagnostic) []diagnostics.Diagnostic {
	out := make([]diagnostics.Diagnostic, 0, len(diags))
	for _, d := range diags {
		var dd diagnostics.Diagnostic
		if d.diag != nil {
			dd = *d.diag
		} else {
			dd = diagnostics.Diagnostic{Code: d.Code, Message: d.Message}
		}
		dd.Severity = diagnostics.Severity(d.Severity)
		if dd.Severity == "" {
			dd.Severity = diagnostics.SeverityInfo
		}
		dd.Path = cmp.Or(d.SemanticPath, d.RawPath, dd.Path)
		dd.Message = d.Message
		if d.Action == "refuse" || len(d.Evidence) > 0 {
			dd.Details = mergeRefusalEvidence(dd.Details, d)
		}
		out = append(out, dd)
	}
	return out
}

// mergeRefusalEvidence carries a generation refusal's measurement into the
// envelope's details, where the static pass keeps the same facts.
func mergeRefusalEvidence(details map[string]any, d semanticDiagnostic) map[string]any {
	out := map[string]any{}
	for k, v := range details {
		out[k] = v
	}
	if d.Action != "" {
		out["action"] = d.Action
	}
	for _, k := range memberFactKeys {
		if v, ok := d.Evidence[k]; ok {
			if _, has := out[k]; !has {
				out[k] = v
			}
		}
	}
	return out
}

// stampEnvelopeFindings writes each finding's blocking flag, waiver and
// symptoms onto the envelope built from envelopeDiagnostics(diags). The two
// slices are index-aligned; a spec that did not compile has no diags and gets
// the blocking flag alone.
func stampEnvelopeFindings(envelope *diagnostics.FindingEnvelope, diags []semanticDiagnostic) {
	for i := range envelope.Findings {
		f := &envelope.Findings[i]
		blocking := f.Severity == diagnostics.SeverityError
		f.Blocking = &blocking
		if i >= len(diags) || (diags[i].Waived == "" && len(diags[i].Symptoms) == 0) {
			continue
		}
		if f.Evidence == nil {
			f.Evidence = map[string]any{}
		}
		if diags[i].Waived != "" {
			f.Evidence["waived"] = diags[i].Waived
		}
		if len(diags[i].Symptoms) > 0 {
			f.Evidence[symptomsDetail] = symptomsEvidence(diags[i].Symptoms)
		}
	}
}
