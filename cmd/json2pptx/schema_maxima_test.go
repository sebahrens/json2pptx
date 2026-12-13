package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A pattern's JSON schema is the contract an agent sizes its copy against. Where
// a field's maxLength is far above what the cell can hold, content that respects
// the schema in every particular still renders as a wall of 4-6pt text — and the
// agent has no way to know before it looks (go-slide-creator-0g6p).
//
// These tests build, for every registered pattern, the largest payload its own
// schema permits, expand it at each template's render geometry and measure
// what the cells would have to hold.

// schemaMaximaTemplates are the bundled templates the measurement runs on: a
// pattern tuned on one palette's geometry can still overflow on another.
var schemaMaximaTemplates = []string{"midnight-blue", "warm-coral", "forest-green", "modern-template"}

// schemaMaximaTemplateNames includes the ignored local p-style template in
// geometry-based tests when it is installed; CI works without that file.
func schemaMaximaTemplateNames(t *testing.T) []string {
	t.Helper()
	path := filepath.Join("..", "..", "templates", "p-style.pptx")
	names, err := schemaMaximaTemplateNamesAt(path)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func schemaMaximaTemplateNamesAt(path string) ([]string, error) {
	names := append([]string(nil), schemaMaximaTemplates...)
	info, err := os.Stat(path)
	if err == nil {
		if info.IsDir() {
			return nil, fmt.Errorf("local p-style template path is a directory: %s", path)
		}
		return append(names, "p-style"), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("stat local p-style template: %w", err)
	}
	return names, nil
}

// schemaMaximaShortTemplates are the bundled templates the geometry-based
// tests keep in a -short run: two of the full-coverage templates, the repo's
// convention for a short matrix.
var schemaMaximaShortTemplates = []string{"midnight-blue", "modern-template"}

// schemaMaximaRunTemplateNames are the templates a geometry-based test whose
// cost is its template matrix runs on: schemaMaximaTemplateNames, cut under
// -short to schemaMaximaShortTemplates (a local p-style stays in either way).
// Text shaping makes each template of such a test minutes under -race, and
// CI's sharded race step is held to a time budget
// (scripts/ci_test_cmd_shards.sh, go-slide-creator-q7cpq). The full set runs
// without -short, and in CI in the integration corpus job, which runs the
// tests named "AcrossTemplates" and TestShortReducedMatricesCorpus.
func schemaMaximaRunTemplateNames(t *testing.T) []string {
	t.Helper()
	names := schemaMaximaTemplateNames(t)
	if !testing.Short() {
		return names
	}
	return slices.DeleteFunc(names, func(name string) bool {
		return name != "p-style" && !slices.Contains(schemaMaximaShortTemplates, name)
	})
}

func TestSchemaMaximaRunTemplateNames(t *testing.T) {
	names := schemaMaximaRunTemplateNames(t)
	all := schemaMaximaTemplateNames(t)
	want := len(all)
	if testing.Short() {
		want = len(schemaMaximaShortTemplates) + len(all) - len(schemaMaximaTemplates)
	}
	if len(names) != want {
		t.Fatalf("run templates = %v, want %d of %v", names, want, all)
	}
	for _, name := range schemaMaximaShortTemplates {
		if !slices.Contains(schemaMaximaTemplates, name) || !slices.Contains(names, name) {
			t.Errorf("short template %q is not one of %v, or is not run: %v", name, schemaMaximaTemplates, names)
		}
	}
	if slices.Contains(all, "p-style") != slices.Contains(names, "p-style") {
		t.Errorf("the local p-style is in %v but not in the run %v, or the reverse", all, names)
	}
}

func TestSchemaMaximaTemplateNamesIncludesLocalPStyle(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing.pptx")
	without, err := schemaMaximaTemplateNamesAt(missingPath)
	if err != nil || len(without) != len(schemaMaximaTemplates) || slices.Contains(without, "p-style") {
		t.Fatalf("missing local template: names=%v, err=%v", without, err)
	}
	presentPath := filepath.Join(t.TempDir(), "p-style.pptx")
	if err := os.WriteFile(presentPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	with, err := schemaMaximaTemplateNamesAt(presentPath)
	if err != nil || len(with) != len(schemaMaximaTemplates)+1 || !slices.Contains(with, "p-style") {
		t.Fatalf("present local template: names=%v, err=%v", with, err)
	}

	path := filepath.Join("..", "..", "templates", "p-style.pptx")
	_, err = os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	wantLocal := err == nil
	names := schemaMaximaTemplateNames(t)
	if got := slices.Contains(names, "p-style"); got != wantLocal {
		t.Fatalf("p-style in schema-maxima matrix = %v, local file exists = %v; templates: %v", got, wantLocal, names)
	}
	wantCount := len(schemaMaximaTemplates)
	if wantLocal {
		wantCount++
	}
	if len(names) != wantCount {
		t.Fatalf("schema-maxima template count = %d, want %d: %v", len(names), wantCount, names)
	}
}

// TestSchemaMaximaStayReadable measures, for every registered pattern, the
// smallest text its OWN schema maximum would render at — the same prediction
// the fit report gives an agent — and pins it. A pattern whose schema permits
// content that renders below the readable floor is one an agent cannot size its
// copy against by reading the contract.
//
// The pin is the smallest size over all of schemaMaximaTemplates, and text
// shaping makes one template's measurement minutes under -race. The short run
// measures schemaMaximaShortTemplates (and a local p-style, which has pins of
// its own): there a size below the pin still fails, since the smallest over
// all templates is no larger; "better than the pin" can only be said of the
// full set, which the run without -short and the integration corpus job's
// TestShortReducedMatricesCorpus measure (go-slide-creator-q7cpq).
func TestSchemaMaximaStayReadable(t *testing.T) {
	// Measurements are local; the internal shaping pool remains bounded to four.
	t.Parallel()
	templateNames := schemaMaximaRunTemplateNames(t)
	t.Logf("schema-maxima templates: %v", templateNames)
	hasLocal := slices.Contains(templateNames, "p-style")
	bundled := len(templateNames)
	if hasLocal {
		bundled--
	}
	if bundled == 0 {
		t.Fatalf("no bundled template to measure in %v", templateNames)
	}
	allBundled := bundled == len(schemaMaximaTemplates)
	geometries := make([]schemaMaximaGeometry, 0, len(templateNames))
	for _, name := range templateNames {
		geometries = append(geometries, loadSchemaMaximaGeometry(t, name))
	}
	measured := map[string]float64{}
	localMeasured := map[string]float64{}
	patternList := patterns.Default().List()
	type measurement struct {
		worst, local float64
		note         string
		err          error
	}
	results := make([]measurement, len(patternList))
	// Text shaping dominates this test under -race. Each pattern probe is
	// independent; bound concurrency to avoid multiplying its font-cache memory.
	semaphore := make(chan struct{}, min(runtime.GOMAXPROCS(0), 4))
	var wg sync.WaitGroup
	for i, pat := range patternList {
		semaphore <- struct{}{}
		wg.Add(1)
		go func(i int, pat patterns.Pattern) {
			defer wg.Done()
			defer func() { <-semaphore }()
			values, note := schemaMaximumValues(pat)
			if note != "" {
				results[i].note = note
				return
			}
			encoded, err := json.Marshal(values)
			if err != nil {
				results[i].err = err
				return
			}
			// The score is the SMALLEST size any cell would render at across the
			// bundled templates — the worst case an author can hit — so a lower
			// number is a worse pattern, and 0 ("no cell drops below the floor")
			// is the best of all.
			worst := 0.0
			for _, geom := range geometries {
				pt := measureSchemaMaximumEncodedPt(pat.Name(), encoded, geom)
				if geom.name == "p-style" {
					results[i].local = pt
					continue
				}
				if pt > 0 && (worst == 0 || pt < worst) {
					worst = pt
				}
			}
			results[i].worst = worst
		}(i, pat)
	}
	wg.Wait()
	for i, pat := range patternList {
		result := results[i]
		if result.note != "" {
			t.Errorf("%s: cannot measure schema maximum on %v: %s", pat.Name(), templateNames, result.note)
		} else if result.err != nil {
			t.Errorf("%s: schema maximum does not marshal: %v", pat.Name(), result.err)
		}
		measured[pat.Name()] = result.worst
		if hasLocal {
			localMeasured[pat.Name()] = result.local
		}
	}
	if len(localMeasured) > 0 {
		if len(localMeasured) != len(measured) {
			t.Errorf("p-style measured %d of %d patterns", len(localMeasured), len(measured))
		}
		assertSchemaMaximaPins(t, "p-style", localMeasured, pStyleSchemaMaximaShrinkPt, true)
	}

	names := make([]string, 0, len(measured))
	for name := range measured {
		names = append(names, name)
	}
	// Worst first: the smallest surviving size is the most broken pattern.
	sort.Slice(names, func(i, j int) bool {
		a, b := measured[names[i]], measured[names[j]]
		if a == 0 || b == 0 {
			return b == 0 && a != 0 // 0 (nothing below the floor) sorts last
		}
		return a < b
	})

	var report strings.Builder
	for _, name := range names {
		fmt.Fprintf(&report, "%-30s %.1fpt\n", name, measured[name])
	}
	t.Logf("smallest size a schema-maximum payload renders at, worst first (0 = no cell drops below the floor):\n%s", report.String())

	scope := "bundled templates"
	if !allBundled {
		scope = fmt.Sprintf("%d of the %d bundled templates", bundled, len(schemaMaximaTemplates))
	}
	assertSchemaMaximaPins(t, scope, measured, schemaMaximaShrinkPt, allBundled)
}

// assertSchemaMaximaPins holds measured to pins. complete says the
// measurement covers every template the pins were taken on; a subset can show
// a size below the pin but not one above it.
func assertSchemaMaximaPins(t *testing.T, scope string, measured, pins map[string]float64, complete bool) {
	t.Helper()
	for name, shrink := range measured {
		pinned, ok := pins[name]
		if !ok {
			t.Errorf("%s: pattern %q has no schema-maxima pin (measured %.1fpt)", scope, name, shrink)
			continue
		}
		switch {
		case pinned == 0 && shrink != 0:
			t.Errorf("%s on %s: schema maxima now render text at %.1fpt; the pin says nothing should drop below the floor", name, scope, shrink)
		case pinned != 0 && shrink != 0 && shrink < pinned-0.05:
			t.Errorf("%s on %s: schema maxima now render at %.1fpt, SMALLER than the pinned %.1fpt — a field's maxLength grew past what its cell holds", name, scope, shrink, pinned)
		case complete && pinned != 0 && (shrink == 0 || shrink > pinned+1):
			t.Errorf("%s on %s: schema maxima now render at %.1fpt, better than the pinned %.1fpt — raise the pin to hold the ground", name, scope, shrink, pinned)
		}
	}
}

// measureSchemaMaximumPt builds the largest payload a pattern's schema permits,
// runs it through the same readability prediction the fit report uses, and
// returns the SMALLEST size any of its cells would render at — 0 when every
// cell stays above the floor. A note explains a payload that could not be built.
func measureSchemaMaximumPt(t *testing.T, pat patterns.Pattern, templateName string) (float64, string) {
	t.Helper()
	values, note := schemaMaximumValues(pat)
	if note != "" {
		return 0, note
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return 0, "values do not marshal: " + err.Error()
	}

	return measureSchemaMaximumEncodedPt(pat.Name(), encoded, loadSchemaMaximaGeometry(t, templateName)), ""
}

type schemaMaximaGeometry struct {
	name          string
	layouts       []types.LayoutMetadata
	width, height int64
}

func loadSchemaMaximaGeometry(t *testing.T, name string) schemaMaximaGeometry {
	t.Helper()
	layouts, width, height := schemaMaximaLayouts(t, name)
	return schemaMaximaGeometry{name: name, layouts: layouts, width: width, height: height}
}

func measureSchemaMaximumEncodedPt(patternName string, encoded json.RawMessage, geom schemaMaximaGeometry) float64 {
	input := &PresentationInput{
		Template: geom.name,
		Slides: []SlideInput{{
			SlideType: "content",
			LayoutID:  "blank-title",
			Pattern:   &PatternInput{Name: patternName, Values: encoded},
		}},
	}

	worst := 0.0
	for _, f := range collectReadabilityFindingsWithTheme(input, geom.layouts, geom.width, geom.height, nil) {
		if pt := readabilityRenderedPt(f.Message); pt > 0 && (worst == 0 || pt < worst) {
			worst = pt
		}
	}
	return worst
}

// Independently inspect written runs for the patterns whose old preflight
// measurement lost padding/paragraph spacing. These are audit corrections,
// not evidence that the underlying extreme payload is readable.
func TestSchemaMaximaMeasurementsMatchWrittenRuns(t *testing.T) {
	// Read-only inputs; writes go only to t.TempDir() (go-slide-creator-s2s53).
	t.Parallel()
	for _, name := range []string{"text-sidebar", "contact-directory", "labeled-rows"} {
		pat, _ := patterns.Default().Get(name)
		values, note := schemaMaximumValues(pat)
		if note != "" {
			t.Fatal(note)
		}
		encoded, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		for _, templateName := range schemaMaximaRunTemplateNames(t) {
			t.Run(name+"/"+templateName, func(t *testing.T) {
				t.Parallel()
				geom := loadSchemaMaximaGeometry(t, templateName)
				input := &PresentationInput{Slides: []SlideInput{{LayoutID: "blank-title", Pattern: &PatternInput{Name: name, Values: encoded}}}}
				expanded, _ := expandPatternsForFit(input, geom.width, geom.height, nil, geom.layouts...)
				slide := expanded.Slides[0]
				geometry, _ := patternExpansionGeometry(slide, geom.layouts, geom.width, geom.height, resolvedValidRhythmGrid(input, geom.layouts, geom.width, geom.height))
				grid := resolveGridForStructural(slide.ShapeGrid, geometry.OverrideBounds, geometry.Zone, geom.width, geom.height)
				if grid == nil {
					t.Fatal("pattern grid did not resolve")
				}
				minimum := math.Inf(1)
				for _, cell := range grid.Cells {
					if cell.ShapeSpec == nil {
						continue
					}
					data, err := shapegrid.GenerateCellShapeXML(shapegrid.ResolvedCell{ShapeSpec: cell.ShapeSpec, ID: cell.ID, Bounds: cell.Bounds, TextInsets: cell.TextInsets})
					if err != nil {
						t.Fatal(err)
					}
					var shape struct {
						Body struct {
							Properties struct {
								Autofit struct {
									Scale int `xml:"fontScale,attr"`
								} `xml:"normAutofit"`
							} `xml:"bodyPr"`
							Paragraphs []struct {
								Runs []struct {
									Properties struct {
										Size int `xml:"sz,attr"`
									} `xml:"rPr"`
									Text string `xml:"t"`
								} `xml:"r"`
							} `xml:"p"`
						} `xml:"txBody"`
					}
					if err := xml.Unmarshal(data, &shape); err != nil {
						t.Fatal(err)
					}
					scale := shape.Body.Properties.Autofit.Scale
					if scale == 0 {
						scale = 100000
					}
					for _, paragraph := range shape.Body.Paragraphs {
						for _, run := range paragraph.Runs {
							if strings.TrimSpace(run.Text) != "" && run.Properties.Size > 0 {
								minimum = math.Min(minimum, float64(run.Properties.Size)*float64(scale)/10000000)
							}
						}
					}
				}
				written := math.Round(minimum*10) / 10
				if reported := measureSchemaMaximumEncodedPt(name, encoded, geom); reported != written {
					t.Fatalf("reported %.1fpt but written populated runs reach %.1fpt", reported, written)
				}
				t.Logf("written minimum %.1fpt", written)
			})
		}
	}
}

// readabilityRenderedPt reads the predicted size out of a
// TEXT_BELOW_READABLE_MIN message ("... renders at 4.6pt, below ...").
func readabilityRenderedPt(message string) float64 {
	const marker = "renders at "
	i := strings.Index(message, marker)
	if i < 0 {
		return 0
	}
	rest := message[i+len(marker):]
	j := strings.Index(rest, "pt")
	if j < 0 {
		return 0
	}
	var pt float64
	if _, err := fmt.Sscanf(rest[:j], "%g", &pt); err != nil {
		return 0
	}
	return math.Round(pt*10) / 10
}

// schemaMaximaLayouts loads a bundled template's layouts and slide size.
func schemaMaximaLayouts(t *testing.T, name string) ([]types.LayoutMetadata, int64, int64) {
	t.Helper()
	reader, err := template.OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		t.Fatalf("parse %s layouts: %v", name, err)
	}
	w, h := template.ParseSlideDimensions(reader)
	return layouts, w, h
}

// schemaMaximumValues builds the largest values payload a pattern's schema
// permits and confirms the pattern itself accepts it.
func schemaMaximumValues(pat patterns.Pattern) (any, string) {
	schema := pat.Schema()
	if schema == nil {
		return nil, "no schema"
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return nil, "schema does not marshal: " + err.Error()
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "schema does not decode: " + err.Error()
	}
	defs, _ := doc["$defs"].(map[string]any)
	props, _ := doc["properties"].(map[string]any)
	valuesSchema, ok := props["values"].(map[string]any)
	if !ok {
		return nil, "schema has no values property"
	}

	generated := coherentMaximum(pat.Name(), maximalValue(valuesSchema, defs, 0))
	encoded, err := json.Marshal(generated)
	if err != nil {
		return nil, "generated values do not marshal: " + err.Error()
	}
	values := pat.NewValues()
	if err := json.Unmarshal(encoded, values); err != nil {
		return nil, "generated values do not decode into the pattern: " + err.Error()
	}
	if err := pat.Validate(values, nil, nil); err != nil {
		return nil, "pattern rejects its own schema maximum: " + firstLine(err.Error())
	}
	return values, ""
}

// schemaMaximaShrinkPt pins, per pattern, the smallest size its schema-maximum
// payload renders at, across ALL four bundled templates — 0 meaning every cell
// stays above the readable floor. The pins are measured, not chosen:
// TestSchemaMaximaStayReadable fails both when a number gets worse and when it
// improves without the pin following, so the ground a fix wins cannot be given
// back (go-slide-creator-0g6p).
// The schema-maximum payload is an unbroken run of "W"s. Until
// go-slide-creator-s1uvj.12 textfit character-wrapped an over-wide word only
// when it opened its paragraph, so a maximum that followed a bullet or label
// prefix measured as one line; the pins below were re-measured with the fix.
// The contact-directory and text-sidebar corrections below are verified
// against populated written runs by TestSchemaMaximaMeasurementsMatchWrittenRuns.
// The old predictor omitted paragraph spacing and double-subtracted padding;
// changing these audit values does not make extreme payloads safe to publish.
// go-slide-creator-bzh34: the readability prediction now measures the cells
// of nested sub-grids (a stacked chart-insights-split column, the
// image-text-split text column, legends) and reports every predicted shrink
// below the floor, not only shrinks of 0.85 or harsher — generation refuses
// both. The chart-insights-split, image-text-split, matrix-2x2 and
// process-flow pins (and agenda, next-steps) below record that newly visible extreme-schema debt; the
// generated output of these payloads did not change.
var schemaMaximaShrinkPt = map[string]float64{
	"checklist":          0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"decision-tree":      0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"fishbone-framework": 0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"image-hero":         0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"ipo-flow":           0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"issue-tree":         0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"maturity-ladder":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"numeric-heatmap":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"org-chart":          0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"pestel-framework":   0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"progress-list":      0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"prose-2col":         0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"raci-matrix":        0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"sources-list":       0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"spectrum":           0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"stakeholder-map":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"status-board":       0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"talent-nine-box":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"three-horizons":     0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"timeline-vertical":  0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"venn-framework":     0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.

	"agenda":                       7.8, // Rule-based agenda (go-slide-creator-r3gsw): wider item column; nested cells measured (bzh34).
	"agenda-with-images":           5.8,
	"arch-stack":                   4.1,  // twelve 40-character component blocks per tier (go-slide-creator-6h1fy)
	"before-after":                 5.5,  // rows floored at written fit (n1muf)
	"before-after-compact":         10.8, // bullet hanging indent measured (vn35f, was 11.0); rows floored at written fit (n1muf); real bullets (zieyk); no 60% bounds box, the pinned rows share the whole area (yhzxt)
	"bmc-canvas":                   2.4,
	"capability-heatmap":           3.8,
	"card-grid":                    2.4,
	"chart-insights-split":         2.4, // nested stacked-column cells measured (bzh34)
	"comparison-2col":              4.5, // rows floored at written fit (n1muf)
	"concentric-rings":             10.6,
	"contact-directory":            3.8,  // Still refused by the generated-font floor; not a readable schema budget.
	"cycle-figure-eight":           10.1, // 8 phases at the 3-per-lobe maxima (26 / 60) in W: four rows a side share the height
	"cycle-intake":                 0,    // 3 intake + 8 phases at the maxima: the list leaves the descriptions off and every row holds 12pt
	"cycle-ring":                   9.1,  // 8 phases at the 4-phase maxima (28 / 90): rows share the height
	"cycle-nodes":                  10.6,
	"driver-tree":                  4.1,
	"dual-org-ladder":              9.6,
	"exec-summary":                 4.8,
	"framework-grid":               2.9,
	"hero-detail":                  7.0, // hero steps to its share, rows at written fit (n1muf)
	"horizontal-bar-with-callouts": 3.8,
	"icon-row":                     0.0,
	"image-text-split":             6.2, // real bullets (zieyk); max-length metric labels reserve the lines they wrap to (ptnuz)
	"journey-maturity-model":       9.1,
	"kpi-2up":                      0.0,
	"kpi-3up":                      0.0,
	"kpi-4up":                      0.0,
	"kpi-5up":                      0.0,
	"kpi-6up":                      0.0,
	"kpi-inline":                   0,
	"labeled-rows":                 5.0,
	"matrix-2x2":                   11.0,
	"metric-list":                  7.6,
	"next-steps":                   6.0,
	"numbered-step-strip":          4.8,
	"phase-roadmap":                6.5, // midnight-blue edge-art clearance narrows the column (oa0ru)
	// Layout-aware standalone readability measurement exposed a schema-legal
	// payload below the floor (go-slide-creator-tp23k); the step row / band now
	// grows to the written fit of its tallest label (n1muf).
	"process-flow":         0,
	"process-flow-compact": 0,
	// Optional column_headers + outcomes rows (go-slide-creator-s1uvj.10) take
	// height from the two tracks; the 40-char row labels in the 12% label
	// column would autofit to ~10.4pt at 14pt. The labels step down to
	// 12pt so no word breaks (go-slide-creator-csclk.113), and the maximum
	// renders with nothing below the floor. Tracks floored at their written
	// fit, header / outcome rows never below theirs (n1muf): 6.5 -> 9.6.
	// Lanes style: 4pt label margins inside the chevrons' own text
	// rectangles and unfilled header / outcome lines (06bnr): 9.6 -> 11.5.
	"process-grid-2row": 11.5,
	// A long italic quote is prose, not a KPI value. With the 12pt prose floor,
	// the schema-maximum quote remains readable beside its optional headshot;
	// genuine sub-12pt shrink still produces a finding (tp23k.2).
	"pull-quote":          0.0,
	"pyramid":             7.3,
	"quote-cluster":       6.2,
	"radial-hub":          10.1,
	"risk-heatmap":        3.4, // twenty 40-character names in one cell of a 5 × 5 (go-slide-creator-ec74l)
	"roadmap-phased":      6.0, // twelve one-period bars per workstream, lanes share the height (go-slide-creator-4a0sm)
	"scqa-summary":        5.5, // content-weighted rows (k3eb3)
	"stat-hero":           0.0, // unit is a 40% suffix run, not display size (yn2pw)
	"state-shift-hub":     5.8, // rows sized to written fit, hub gives way (k3eb3)
	"strategy-house":      4.0, // six pillars (s83sk, was 5.0): the 5 x 120-character maximum over six columns measures 4.1pt; generation REFUSES it (TestCLIExtremeSchemaPatternsCannotPublishTinyText) and TestSixPillarHouseHasOneRuleForOneSize holds the budgets, so the pin records debt, not shipped text (tqis1)
	"stylish-panels":      2.8,
	"swimlane":            4.1, // lane bands: a zero-width edge column keeps the last step off the band end, 0.75pt per step column at 8 steps (go-slide-creator-vx7wk), was 4.3
	"table-highlight":     7.9, // over-full rows keep their tightest padding (go-slide-creator-u8orh); the steps a table gives up before it is refused left more for the text (go-slide-creator-dwha2), was 6.7
	"team-bios":           5.0,
	"text-sidebar":        5.0, // Written spacing exposes existing shrink; CLI must refuse it.
	"timeline-horizontal": 0,   // 8-10 stops cap a label at 40 and a date at 20 (ijhzk); the schema maximum now reads at the floor
	"value-chain":         8.2,
	"waterfall-bridge":    0.0, // labels wrap to two lines (rc9ju)
}

// pStyleSchemaMaximaShrinkPt is pinned separately: the local ignored template
// has different content geometry, so it must not silently change the bundled
// four-template baseline. The map is checked only when p-style.pptx is present.
// As with the bundled pins, these use the corrected long-word wrapping from
// s1uvj.12. They record extreme-schema fit debt, not visual quality approval.
// next-steps (6.7 → 6.5) and strategy-house (6.0 → 5.8) were re-pinned when
// the autofit measure took a bullet's hanging indent off its lines
// (go-slide-creator-vn35f): their maximum payloads were never that large.
var pStyleSchemaMaximaShrinkPt = map[string]float64{
	"checklist":          0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"decision-tree":      0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"fishbone-framework": 0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"image-hero":         0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"ipo-flow":           0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"issue-tree":         0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"maturity-ladder":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"numeric-heatmap":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"org-chart":          0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"pestel-framework":   0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"progress-list":      0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"prose-2col":         0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"raci-matrix":        0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"sources-list":       0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"spectrum":           0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"stakeholder-map":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"status-board":       0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"talent-nine-box":    0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"three-horizons":     0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"timeline-vertical":  0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.
	"venn-framework":     0, // Extreme payload is measured/refused; see TestConsultingSchemaMaximaAreMeasured.

	"agenda":                       7.8,
	"agenda-with-images":           6.7,
	"arch-stack":                   4.6, // component blocks (go-slide-creator-6h1fy)
	"before-after":                 5.5,
	"before-after-compact":         0, // real bullets (zieyk)
	"bmc-canvas":                   2.4,
	"capability-heatmap":           3.8,
	"card-grid":                    2.4,
	"chart-insights-split":         2.4,
	"contact-directory":            4.3,
	"comparison-2col":              4.5,
	"concentric-rings":             0,
	"cycle-figure-eight":           0.0,
	"cycle-ring":                   11.0,
	"cycle-intake":                 0,
	"cycle-nodes":                  0.0,
	"driver-tree":                  4.8,
	"dual-org-ladder":              11.0,
	"exec-summary":                 6.5,
	"framework-grid":               2.9,
	"hero-detail":                  0,
	"horizontal-bar-with-callouts": 3.8,
	"icon-row":                     0,
	"image-text-split":             7.9, // real bullets (zieyk)
	"journey-maturity-model":       11.0,
	"kpi-2up":                      0,
	"kpi-3up":                      0,
	"kpi-4up":                      0,
	"kpi-5up":                      0,
	"kpi-6up":                      0,
	"kpi-inline":                   0,
	"labeled-rows":                 6.2,
	"matrix-2x2":                   11.5,
	"metric-list":                  7.6,
	"next-steps":                   6.5,
	"numbered-step-strip":          5.8,
	"phase-roadmap":                7.4,
	"process-flow":                 0,
	"process-flow-compact":         0,    // band grows to the written fit (n1muf)
	"process-grid-2row":            0.00, // lanes style (06bnr); two decimals keep the neighbouring comment aligned
	"pull-quote":                   0,
	"pyramid":                      8.4,
	"quote-cluster":                7.0,
	"radial-hub":                   0,
	"risk-heatmap":                 3.8,
	"roadmap-phased":               6.0, // bars in lanes (go-slide-creator-4a0sm)
	"scqa-summary":                 6.0,
	"stat-hero":                    0.0, // unit as a 40% suffix run (yn2pw)
	"state-shift-hub":              6.7,
	"strategy-house":               4.5, // six pillars (s83sk, was 5.8); the maximum is refused, see the bundled pin (tqis1)
	"stylish-panels":               2.8,
	"swimlane":                     4.8,
	"table-highlight":              8.2, // as above (go-slide-creator-u8orh)
	"team-bios":                    5.5,
	"text-sidebar":                 5.5,
	"timeline-horizontal":          0, // 8-10 stops cap a label at 40 and a date at 20 (ijhzk); the schema maximum now reads at the floor
	"value-chain":                  9.1,
	"waterfall-bridge":             0.0, // labels wrap to two lines (rc9ju)
}

// coherentMaximum applies the cross-field rules a pattern enforces but its
// per-field schema cannot express, so the payload is the largest LEGAL one
// rather than the largest the field bounds alone allow.
func coherentMaximum(pattern string, v any) any {
	dropIconAlternatives(v, 0)
	v = coherentConsultingMaximum(pattern, v)
	switch pattern {
	case "process-grid-2row":
		// A track colour is a scheme colour or hex: shape_grid refuses a
		// non-colour fill (u3r3w), so 400 characters of filler would expand to
		// nothing and read as "no cell below the floor".
		if m, ok := v.(map[string]any); ok {
			m["row1_color"], m["row2_color"] = "accent1", "accent2"
		}
	case "card-grid":
		// cells must number exactly columns x rows.
		if m, ok := v.(map[string]any); ok {
			cells, _ := m["cells"].([]any)
			if n := len(cells); n > 0 {
				m["columns"] = 5
				m["rows"] = n / 5
				if m["rows"].(int) < 1 {
					m["columns"], m["rows"] = n, 1
				}
				m["cells"] = cells[:m["columns"].(int)*m["rows"].(int)]
			}
		}
	case "table-highlight":
		// The 80-character detail maximum applies only to sparse matrices.
		// Maximal arrays produce a dense matrix, whose conditional limit is 60.
		if m, ok := v.(map[string]any); ok {
			options, _ := m["options"].([]any)
			criteria, _ := m["criteria"].([]any)
			limit := patterns.TableHighlightDetailLimit(len(options), len(criteria))
			for _, raw := range options {
				option, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				if detail, ok := option["detail"].(string); ok && len([]rune(detail)) > limit {
					option["detail"] = string([]rune(detail)[:limit])
				}
			}
		}
	case "risk-heatmap":
		// Five level labels per axis belong to the 5 × 5 grid.
		if m, ok := v.(map[string]any); ok {
			m["size"] = 5
		}
	case "arch-stack":
		// A tier draws its components as blocks or its description as text,
		// not both: the maximum is twelve blocks per tier.
		if m, ok := v.(map[string]any); ok {
			tiers, _ := m["tiers"].([]any)
			for _, raw := range tiers {
				if tier, isMap := raw.(map[string]any); isMap {
					delete(tier, "description")
				}
			}
		}
	case "roadmap-phased":
		// A workstream carries bars or one item per phase, and a bar gives its
		// length once: the maximum is twelve one-period bars per workstream.
		if m, ok := v.(map[string]any); ok {
			streams, _ := m["workstreams"].([]any)
			for _, raw := range streams {
				ws, isMap := raw.(map[string]any)
				if !isMap {
					continue
				}
				delete(ws, "items")
				bars, _ := ws["bars"].([]any)
				for _, rawBar := range bars {
					if bar, isBar := rawBar.(map[string]any); isBar {
						delete(bar, "span")
					}
				}
			}
		}
	case "contact-directory":
		// Each group's people array may hold 24, but the directory as a whole
		// holds 24: share them evenly across the maximal four groups.
		if m, ok := v.(map[string]any); ok {
			groups, _ := m["groups"].([]any)
			if n := len(groups); n > 0 {
				per := 24 / n
				for _, raw := range groups {
					if g, isMap := raw.(map[string]any); isMap {
						if people, isList := g["people"].([]any); isList && len(people) > per {
							g["people"] = people[:per]
						}
					}
				}
			}
		}
	case "swimlane":
		// flow pairs must name real, distinct steps: visit every step of the
		// maximal lanes once, lane by lane.
		if m, ok := v.(map[string]any); ok {
			lanes, _ := m["lanes"].([]any)
			var flow []any
			for i, raw := range lanes {
				lane, _ := raw.(map[string]any)
				steps, _ := lane["steps"].([]any)
				for j := range steps {
					flow = append(flow, []any{i, j})
				}
			}
			m["flow"] = flow
		}
	case "numbered-step-strip":
		// Seven steps and per-step icons are stacked-box / toc only; chevron
		// (the first enum value) holds six without icons. Measure the style
		// that admits the full schema maximum.
		if m, ok := v.(map[string]any); ok {
			m["style"] = "stacked-box"
		}
	case "timeline-horizontal":
		// end_date is only legal in gantt style, which lives in overrides.
		// Past seven stops a stop is a label (at most 40) and a date (at
		// most 20), no body: the pattern refuses more (go-slide-creator-ijhzk).
		if steps, ok := v.([]any); ok {
			for _, st := range steps {
				if m, isMap := st.(map[string]any); isMap {
					delete(m, "end_date")
					if len(steps) > 7 {
						delete(m, "body")
						for key, limit := range map[string]int{"label": 40, "date": 20} {
							if text, isText := m[key].(string); isText && len([]rune(text)) > limit {
								m[key] = string([]rune(text)[:limit])
							}
						}
					}
				}
			}
		}
	case "cycle-figure-eight":
		// Each lobe holds at most four phases: eight phases split four and four.
		if m, ok := v.(map[string]any); ok {
			m["left_count"] = 4
		}
	case "chart-insights-split":
		// The chart needs data the schema types only as an object.
		if m, ok := v.(map[string]any); ok {
			if chart, isMap := m["chart"].(map[string]any); isMap {
				chart["type"] = "bar_chart"
				chart["data"] = map[string]any{
					"categories": []any{"Q1", "Q2", "Q3", "Q4"},
					"series":     []any{map[string]any{"name": "Revenue", "values": []any{1, 2, 3, 4}}},
				}
			}
		}
	}
	return v
}

// dropIconAlternatives keeps one source on every icon object: the patterns
// require exactly one of name / path / url / svg_data and the schema states the
// alternatives side by side.
func dropIconAlternatives(v any, depth int) {
	if depth > 8 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		for key, child := range t {
			if m, ok := child.(map[string]any); ok && key == "icon" {
				if _, hasName := m["name"]; hasName {
					m["name"] = "check"
					delete(m, "path")
					delete(m, "url")
					delete(m, "svg_data")
				}
			}
			dropIconAlternatives(child, depth+1)
		}
	case []any:
		for _, child := range t {
			dropIconAlternatives(child, depth+1)
		}
	}
}

// maximalValue builds the largest value a schema node permits: strings at
// maxLength, arrays at maxItems, every property present.
func maximalValue(node map[string]any, defs map[string]any, depth int) any {
	if depth > 6 || node == nil {
		return nil
	}
	if ref, ok := node["$ref"].(string); ok {
		if target := resolveSchemaRef(ref, defs); target != nil {
			return maximalValue(target, defs, depth+1)
		}
		return nil
	}
	if variants, ok := node["oneOf"].([]any); ok && len(variants) > 0 {
		// Take the branch that can hold the most: an object variant carries more
		// than the string shorthand beside it.
		for _, v := range variants {
			if m, isMap := v.(map[string]any); isMap && m["type"] == "object" {
				return maximalValue(m, defs, depth+1)
			}
		}
		if m, isMap := variants[0].(map[string]any); isMap {
			return maximalValue(m, defs, depth+1)
		}
		return nil
	}
	if enum, ok := node["enum"].([]any); ok && len(enum) > 0 {
		return enum[0]
	}

	switch node["type"] {
	case "string":
		return strings.Repeat("W", schemaMaxLength(node))
	case "number", "integer":
		return schemaNumber(node)
	case "boolean":
		return false
	case "array":
		items, _ := node["items"].(map[string]any)
		n := schemaMaxItems(node)
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			if v := maximalValue(items, defs, depth+1); v != nil {
				out = append(out, v)
			}
		}
		return out
	case "object":
		props, _ := node["properties"].(map[string]any)
		out := map[string]any{}
		for name, p := range props {
			pm, isMap := p.(map[string]any)
			if !isMap {
				continue
			}
			if v := maximalValue(pm, defs, depth+1); v != nil {
				out[name] = v
			}
		}
		return out
	}
	return nil
}

// resolveSchemaRef follows a local "#/$defs/name" reference.
func resolveSchemaRef(ref string, defs map[string]any) map[string]any {
	const prefix = "#/$defs/"
	if !strings.HasPrefix(ref, prefix) || defs == nil {
		return nil
	}
	target, _ := defs[strings.TrimPrefix(ref, prefix)].(map[string]any)
	return target
}

// schemaMaxLength is the string length a schema permits. A field with no
// maxLength has no stated bound; 400 characters is a long paragraph and is
// enough to show whether the cell can hold one.
func schemaMaxLength(node map[string]any) int {
	if v, ok := node["maxLength"].(float64); ok && v > 0 {
		return int(v)
	}
	return 400
}

// schemaMaxItems is the array length a schema permits, defaulting to a small
// number when the schema states none.
func schemaMaxItems(node map[string]any) int {
	if v, ok := node["maxItems"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := node["minItems"].(float64); ok && v > 0 {
		return int(v)
	}
	return 3
}

// schemaNumber returns a number inside the schema's range.
func schemaNumber(node map[string]any) float64 {
	if v, ok := node["minimum"].(float64); ok {
		return v
	}
	if v, ok := node["maximum"].(float64); ok {
		return v
	}
	return 1
}

// firstLine trims a multi-line error to its first line.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
