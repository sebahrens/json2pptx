package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// onboard-template --layout-map / --layout-map-draft (go-slide-creator-bmuwc):
// the confirmed kind-to-layout mapping of a template is verified here and
// stored beside the template, where every later DeckSpec on it finds it.

// layoutMapFile is the file --layout-map reads and --layout-map-draft writes:
// the entries, and the layouts never to select automatically. A bare JSON array
// of entries is accepted too.
type layoutMapFile struct {
	LayoutMap []semantic.LayoutMapEntry `json:"layout_map"`
	Never     []string                  `json:"never,omitempty"`
}

// layoutMapVerdict is what the store step says about one entry.
type layoutMapVerdict struct {
	Kind   string `json:"kind"`
	Layout string `json:"layout"`
	Stored bool   `json:"stored"`
	Reason string `json:"reason,omitempty"`
}

// layoutMapResult is the JSON shape of a --layout-map run.
type layoutMapResult struct {
	Template string             `json:"template"`
	Sidecar  string             `json:"sidecar,omitempty"`
	Entries  []layoutMapVerdict `json:"entries"`
	Never    []string           `json:"never,omitempty"`
	Stored   int                `json:"stored"`
	Rejected int                `json:"rejected"`
}

func readLayoutMapFile(path string) (layoutMapFile, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the file the caller named on the command line
	if err != nil {
		return layoutMapFile{}, fmt.Errorf("read layout map: %w", err)
	}
	var f layoutMapFile
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("[")) {
		err = json.Unmarshal(trimmed, &f.LayoutMap)
	} else {
		err = json.Unmarshal(trimmed, &f)
	}
	if err != nil {
		return layoutMapFile{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return f, nil
}

// runOnboardLayoutMap is onboard-template with --layout-map or
// --layout-map-draft.
func runOnboardLayoutMap(o onboardOptions, stdout io.Writer) error {
	if o.LayoutMapDraft != "" {
		return writeLayoutMapDraft(o, stdout)
	}
	analysis, err := template.Analyze(o.TemplatePath, nil, false)
	if err != nil {
		return fmt.Errorf("analyze template: %w", err)
	}
	f, err := readLayoutMapFile(o.LayoutMap)
	if err != nil {
		return err
	}
	res := layoutMapResult{Template: o.TemplatePath}
	never, neverNotes := resolveNever(f.Never, analysis)
	problems := map[int]string{}
	for _, p := range semantic.CheckLayoutMapEntries(f.LayoutMap, never, analysis) {
		if _, seen := problems[p.Index]; !seen {
			problems[p.Index] = p.Diagnostic.Message
		}
	}
	var kept []semantic.LayoutMapEntry
	for i, e := range f.LayoutMap {
		v := layoutMapVerdict{Kind: e.Kind, Layout: e.Layout}
		if msg, bad := problems[i]; bad {
			v.Reason = msg
		} else if msg := probeLayoutMapEntry(e, analysis, o.TemplatePath); msg != "" {
			v.Reason = "probe slide: " + msg
		} else {
			v.Stored = true
			kept = append(kept, e)
		}
		res.Entries = append(res.Entries, v)
	}
	for _, v := range res.Entries {
		if v.Stored {
			res.Stored++
		} else {
			res.Rejected++
		}
	}
	res.Never = never
	if res.Stored > 0 || len(never) > 0 {
		sidecar := &layoutmapstore.File{LayoutMap: semantic.StoreEntries(kept), Never: never}
		if err := layoutmapstore.Write(o.TemplatePath, sidecar); err != nil {
			return fmt.Errorf("write layout map: %w", err)
		}
		res.Sidecar = layoutmapstore.PathFor(o.TemplatePath)
	}
	if err := printLayoutMapResult(stdout, o.JSON, res, neverNotes); err != nil {
		return err
	}
	if res.Stored == 0 && len(never) == 0 {
		return fmt.Errorf("onboard-template --layout-map: nothing was stored (%d entries rejected)", res.Rejected)
	}
	return nil
}

func printLayoutMapResult(w io.Writer, asJSON bool, res layoutMapResult, neverNotes []string) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	for _, v := range res.Entries {
		if v.Stored {
			fmt.Fprintf(w, "stored    %s -> %s\n", v.Kind, v.Layout)
		} else {
			fmt.Fprintf(w, "rejected  %s -> %s: %s\n", v.Kind, v.Layout, v.Reason)
		}
	}
	for _, n := range neverNotes {
		fmt.Fprintf(w, "never     %s\n", n)
	}
	if res.Sidecar != "" {
		fmt.Fprintf(w, "%d stored, %d rejected; wrote %s\n", res.Stored, res.Rejected, res.Sidecar)
	} else {
		fmt.Fprintf(w, "%d stored, %d rejected; no sidecar written\n", res.Stored, res.Rejected)
	}
	return nil
}

// resolveNever keeps the never-list names that match a layout of the template
// and says what it dropped.
func resolveNever(never []string, analysis *types.TemplateAnalysis) (kept, notes []string) {
	for _, n := range never {
		want := strings.ToLower(strings.Join(strings.Fields(n), " "))
		found := false
		for i := range analysis.Layouts {
			lm := &analysis.Layouts[i]
			if want != "" && (want == strings.ToLower(lm.ID) || want == strings.ToLower(strings.Join(strings.Fields(lm.Name), " "))) {
				found = true
			}
		}
		if found {
			kept = append(kept, n)
			notes = append(notes, fmt.Sprintf("%s: never selected automatically", n))
		} else {
			notes = append(notes, fmt.Sprintf("%s: names no layout of the template, dropped", n))
		}
	}
	return kept, notes
}

// writeLayoutMapDraft writes the draft examine_template reports as a starting
// file for --layout-map.
func writeLayoutMapDraft(o onboardOptions, stdout io.Writer) error {
	reader, err := template.OpenTemplate(o.TemplatePath)
	if err != nil {
		return fmt.Errorf("failed to open template: %w", err)
	}
	defer func() { _ = reader.Close() }()
	report, err := examine.Examine(reader, examine.Options{TemplatePath: o.TemplatePath})
	if err != nil {
		return fmt.Errorf("examine-template: %w", err)
	}
	draft := layoutMapFile{LayoutMap: report.DraftLayoutMap, Never: []string{}}
	if draft.LayoutMap == nil {
		draft.LayoutMap = []semantic.LayoutMapEntry{}
	}
	data, err := json.MarshalIndent(draft, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(o.LayoutMapDraft, append(data, '\n'), 0o644); err != nil { // #nosec G306 G703 -- a reviewable draft the caller named
		return fmt.Errorf("write %s: %w", o.LayoutMapDraft, err)
	}
	fmt.Fprintf(stdout, "wrote %s with %d draft entries; confirm or correct each, then run onboard-template %s --layout-map %s\n",
		o.LayoutMapDraft, len(draft.LayoutMap), o.TemplatePath, o.LayoutMapDraft)
	return nil
}

// probeFitCodes are the substrings of a finding code that make a probe slide
// unfit for its mapping when the finding is a warning or an error.
var probeFitCodes = []string{"overflow", "truncat", "contrast", "collision", "overlap", "dropped", "clip", "unreadable"}

// probeLayoutMapEntry renders one slide of the entry's kind on the entry's
// layout and returns why the mapping is not clean ("" when it is). The first
// slide carries the kind's copy-ready example: any error or fit finding
// rejects. The second carries the text of each mapped box stretched to that
// box's budget: only a fit finding rejects (a budget the kind's own check
// enforces is the author's to meet, not the layout's fault).
func probeLayoutMapEntry(e semantic.LayoutMapEntry, analysis *types.TemplateAnalysis, templatePath string) string {
	base := semantic.KindExample(semantic.SlideKind(e.Kind))
	if base == nil {
		return "the kind has no copy-ready example to probe with"
	}
	dir, removeDir, err := trialRenderDir()
	if err != nil {
		return "no scratch directory: " + err.Error()
	}
	defer removeDir()
	img, err := writeProbePicture(dir)
	if err != nil {
		return "no probe picture: " + err.Error()
	}
	body := fitProbeBody(base, e, img)
	msg := renderProbe(e, body, analysis, templatePath, dir, true)
	// The kind's example has fields the entry gives no box. A slide written for
	// the mapping leaves them out, as the route finding says to: drop what it
	// names and probe again, once.
	if dropped := dropFieldsNamedBy(body, msg); dropped {
		msg = renderProbe(e, body, analysis, templatePath, dir, true)
	}
	if msg != "" {
		return msg
	}
	return renderProbe(e, stretchProbeBody(body, e, analysis), analysis, templatePath, dir, false)
}

var dropFieldsHint = regexp.MustCompile(`, or drop ([a-z_, ]+)\)?$`)

// dropFieldsNamedBy deletes from the body the top-level fields the route
// finding says to drop ("map them in slots, or drop attribution, role").
func dropFieldsNamedBy(body map[string]any, msg string) bool {
	m := dropFieldsHint.FindStringSubmatch(msg)
	if m == nil {
		return false
	}
	dropped := false
	for _, f := range strings.Split(m[1], ",") {
		f = strings.TrimSpace(f)
		if _, ok := body[f]; ok && f != "title" {
			delete(body, f)
			dropped = true
		}
	}
	return dropped
}

// writeProbePicture writes the picture every picture box of a probe slide shows.
func writeProbePicture(dir string) (string, error) {
	const side = 96
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.Set(x, y, color.RGBA{R: uint8(60 + x), G: uint8(90 + y), B: 140, A: 255})
		}
	}
	path := filepath.Join(dir, "probe.png")
	f, err := os.Create(path) // #nosec G304 G703 -- a file in the scratch directory
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return path, png.Encode(f, img)
}

// fitProbeBody copies the kind's example and gives it what the entry's slots
// address: as many items as the highest slot number, and a picture in each
// picture slot.
func fitProbeBody(base map[string]any, e semantic.LayoutMapEntry, picture string) map[string]any {
	out, _ := deepCopyJSON(base).(map[string]any)
	if _, ok := e.Slots["image"]; ok {
		out["image"] = picture
	}
	// The list a numbered slot addresses holds exactly as many entries as the
	// highest slot number: a slide with more would leave the extra ones
	// without a box, with fewer would leave a box empty.
	most := map[string]int{}
	for slot := range e.Slots {
		if m := probeSlotPath.FindStringSubmatch(slot); m != nil {
			var n int
			_, _ = fmt.Sscanf(m[2], "%d", &n)
			most[m[1]+"s"] = max(most[m[1]+"s"], n)
		}
	}
	for key, n := range most {
		list, _ := out[key].([]any)
		if len(list) == 0 {
			continue
		}
		for len(list) < n {
			list = append(list, deepCopyJSON(list[len(list)-1]))
		}
		out[key] = keepMappedFields(list[:n], key, e)
	}
	for slot := range e.Slots {
		m := probeSlotPath.FindStringSubmatch(slot)
		if m == nil || slides.SlotTakes(slot) != slides.SlotImage {
			continue
		}
		var n int
		_, _ = fmt.Sscanf(m[2], "%d", &n)
		list, _ := out[m[1]+"s"].([]any)
		if item, ok := itemAt(list, n); ok {
			item[m[3]] = picture
		}
	}
	return out
}

// keepMappedFields drops from each entry of a numbered list the fields the
// entry has no slot for: a slide written for the mapping carries only what the
// layout's boxes take. The slot "text" takes the entry's heading, body and
// caption; any other slot takes the field of its own name.
func keepMappedFields(list []any, key string, e semantic.LayoutMapEntry) []any {
	for i, v := range list {
		item, ok := v.(map[string]any)
		if !ok {
			continue
		}
		keep := map[string]bool{}
		for slot := range e.Slots {
			m := probeSlotPath.FindStringSubmatch(slot)
			if m == nil || m[1]+"s" != key || m[2] != fmt.Sprint(i+1) {
				continue
			}
			if m[3] == "text" {
				keep["heading"], keep["body"], keep["caption"], keep["text"] = true, true, true, true
			}
			keep[m[3]] = true
		}
		for field := range item {
			if !keep[field] {
				delete(item, field)
			}
		}
	}
	return list
}

func itemAt(list []any, n int) (map[string]any, bool) {
	if n < 1 || n > len(list) {
		return nil, false
	}
	item, ok := list[n-1].(map[string]any)
	return item, ok
}

func renderProbe(e semantic.LayoutMapEntry, slide map[string]any, analysis *types.TemplateAnalysis, templatePath, dir string, anyError bool) string {
	slide["kind"] = e.Kind
	doc := map[string]any{
		"meta":   map[string]any{"title": "Layout map probe", "layout_map": []semantic.LayoutMapEntry{e}},
		"slides": []any{slide},
	}
	data, _ := json.Marshal(doc)
	spec, parseDiags := semantic.ParseJSON(data)
	if parseDiags.HasErrors() {
		return "the probe deck did not parse"
	}
	input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessWarn})
	if err != nil || input == nil {
		if anyError {
			return fmt.Sprintf("the probe deck did not compile: %v", err)
		}
		return ""
	}
	input.OutputFilename = "probe.pptx"
	res, _, runErr := runCompiledSpecCLI("", input, cr, "", templatePath, dir, "strict", false, time.Now())
	if runErr != nil {
		return "the probe deck did not render: " + runErr.Error()
	}
	if msg := probeRoute(e, input, analysis, res.Diagnostics); msg != "" && anyError {
		return msg
	}
	for _, d := range res.Diagnostics {
		if probeFindingRejects(d, anyError) {
			return fmt.Sprintf("%s (%s): %s", d.Code, d.Severity, d.Message)
		}
	}
	if !res.OK && res.Error != "" && len(res.Diagnostics) == 0 && anyError {
		return res.Error
	}
	return ""
}

// probeRoute says why the probe slide did not land on the entry's layout: the
// compiled slide names another layout (or none), with the route finding that
// says why when there is one.
func probeRoute(e semantic.LayoutMapEntry, input *PresentationInput, analysis *types.TemplateAnalysis, diags []semanticDiagnostic) string {
	lm := layoutNamedIn(analysis, e.Layout)
	if lm == nil || input == nil || len(input.Slides) == 0 {
		return ""
	}
	got := strings.ToLower(strings.Join(strings.Fields(input.Slides[0].LayoutID), " "))
	if got != "" && (got == strings.ToLower(lm.ID) || got == strings.ToLower(strings.Join(strings.Fields(lm.Name), " "))) {
		return ""
	}
	for _, d := range diags {
		if d.Code == "SEMANTIC_LAYOUT_ROUTE" && d.Severity == "warning" {
			return d.Message
		}
	}
	return fmt.Sprintf("the %s slide did not land on layout %q (it took %q)", e.Kind, e.Layout, input.Slides[0].LayoutID)
}

func probeFindingRejects(d semanticDiagnostic, anyError bool) bool {
	if d.Severity != "error" && d.Severity != "warning" {
		return false
	}
	code := strings.ToLower(d.Code)
	for _, c := range probeFitCodes {
		if strings.Contains(code, c) {
			return true
		}
	}
	// The quality gate adds up advisories about the one-slide probe deck (no
	// alt text, a synthesized layout): it says nothing of the mapping.
	return anyError && d.Severity == "error" && d.Code != "QUALITY_GATE"
}

var probeSlotPath = regexp.MustCompile(`^([a-z]+)_(\d+)\.(.+)$`)

// stretchProbeBody copies the kind's example with the text of each box the
// entry maps lengthened to 90% of that box's character budget (the title box
// too, mapped or not).
func stretchProbeBody(base map[string]any, e semantic.LayoutMapEntry, analysis *types.TemplateAnalysis) map[string]any {
	out, _ := deepCopyJSON(base).(map[string]any)
	lm := layoutNamedIn(analysis, e.Layout)
	if lm == nil {
		return out
	}
	budget := func(boxID string) int {
		for i := range lm.Placeholders {
			if lm.Placeholders[i].ID == boxID {
				return generator.ReportedMaxChars(&lm.Placeholders[i]) * 9 / 10
			}
		}
		return 0
	}
	slots := map[string]string{}
	for slot, box := range e.Slots {
		slots[slot] = box
	}
	if _, ok := slots["title"]; !ok {
		for i := range lm.Placeholders {
			if lm.Placeholders[i].Type == types.PlaceholderTitle {
				slots["title"] = lm.Placeholders[i].ID
			}
		}
	}
	for slot, box := range slots {
		if slides.SlotTakes(slot) != slides.SlotText {
			continue
		}
		stretchSlot(out, slot, budget(box))
	}
	return out
}

// stretchSlot lengthens the string a slot reads from the slide body, when the
// body has one (slot item_2.heading reads items[1].heading).
func stretchSlot(body map[string]any, slot string, target int) {
	if target <= 0 {
		return
	}
	if s, ok := body[slot].(string); ok {
		body[slot] = padText(s, target)
		return
	}
	m := probeSlotPath.FindStringSubmatch(slot)
	if m == nil {
		return
	}
	var n int
	_, _ = fmt.Sscanf(m[2], "%d", &n)
	list, _ := body[m[1]+"s"].([]any)
	item, ok := itemAt(list, n)
	if !ok {
		return
	}
	if s, ok := item[m[3]].(string); ok {
		item[m[3]] = padText(s, target)
	}
}

// padText lengthens s with its own words to about n characters, ending at a
// word.
func padText(s string, n int) string {
	words := strings.Fields(s)
	if len(words) == 0 || len(s) >= n {
		return s
	}
	var b strings.Builder
	b.WriteString(s)
	for i := 0; b.Len() < n; i++ {
		w := words[i%len(words)]
		if b.Len()+1+len(w) > n {
			break
		}
		b.WriteString(" " + w)
	}
	return b.String()
}

func layoutNamedIn(analysis *types.TemplateAnalysis, name string) *types.LayoutMetadata {
	want := strings.ToLower(strings.Join(strings.Fields(name), " "))
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if strings.ToLower(lm.ID) == want || strings.ToLower(strings.Join(strings.Fields(lm.Name), " ")) == want {
			return lm
		}
	}
	return nil
}

var errLayoutMapFlags = errors.New("onboard-template: --layout-map and --layout-map-draft cannot be combined with --apply, --check or each other")
