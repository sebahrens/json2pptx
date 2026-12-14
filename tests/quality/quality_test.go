// Package quality implements a minimal eval harness for json2pptx.
//
// It computes mechanical quality metrics from JSON deck fixtures and
// fit-report NDJSON output, producing CSV results for regression tracking.
package quality

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// hexColorPattern matches #RGB or #RRGGBB hex color strings.
var hexColorPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// brandAllowlist contains hex values that are NOT flagged as non-brand fills.
var brandAllowlist = map[string]bool{
	"#000000": true, "#000": true,
	"#ffffff": true, "#fff": true,
	"#FFFFFF": true, "#FFF": true,
}

// metrics holds the computed quality metrics for a single JSON fixture.
type metrics struct {
	Name             string
	SlideCount       int
	TDRViolations    int     // slides with rows>7 || cols>6 tables
	HexFillCount     int     // non-brand hex fills
	TotalFillCount   int     // total fills (hex + semantic)
	HexFillRatio     float64 // hex / total
	TinyDividerCount int     // row pairs with gap < 3pt
	SmallFontCount   int     // shape text with font_size < 9
	MixedFillSlides  int     // slides mixing hex + semantic fills
	// Fit-report metrics (from --fit-report NDJSON).
	FitOverflowCount int     // cells with fit_overflow
	DensityExceeded  int     // density_exceeded findings
	UnfittableRate   float64 // unfittable / total findings
	ShrinkRate       float64 // shrink actions / total findings
	// Per-code histogram (from --fit-report NDJSON with --verbose-fit).
	CodeCounts       map[string]int // finding code → count
	ActionCounts     map[string]int // action → count
	GenerationStatus string         // generated_unreviewed or source_loss_refused; never visual approval
	GenerationError  string
}

// fitFinding is defined in loop_driver.go (shared within the package).

// presentationInput is a minimal parse of the JSON input for metric extraction.
type presentationInput struct {
	Slides []slideInput `json:"slides"`
}

type slideInput struct {
	Content   []contentInput  `json:"content"`
	ShapeGrid *shapeGridInput `json:"shape_grid,omitempty"`
}

type contentInput struct {
	Type       string          `json:"type"`
	TableValue *tableInput     `json:"table_value,omitempty"`
	Value      json.RawMessage `json:"value,omitempty"`
}

type tableInput struct {
	Headers []string          `json:"headers"`
	Rows    []json.RawMessage `json:"rows"`
}

type shapeGridInput struct {
	Columns json.RawMessage `json:"columns,omitempty"`
	Gap     float64         `json:"gap,omitempty"`
	RowGap  float64         `json:"row_gap,omitempty"`
	Rows    []gridRowInput  `json:"rows"`
}

type gridRowInput struct {
	Height float64          `json:"height,omitempty"`
	Cells  []*gridCellInput `json:"cells"`
}

type gridCellInput struct {
	Shape *shapeSpecInput `json:"shape,omitempty"`
	Table *tableInput     `json:"table,omitempty"`
}

type shapeSpecInput struct {
	Fill json.RawMessage `json:"fill,omitempty"`
	Text json.RawMessage `json:"text,omitempty"`
}

// TestMechanicalMetrics computes quality metrics for all fixtures and examples.
func TestMechanicalMetrics(t *testing.T) {
	projectRoot := findProjectRoot(t)
	binary := buildBinary(t, projectRoot)

	fixtureDir := filepath.Join(projectRoot, "tests", "quality", "fixtures")
	examplesDir := filepath.Join(projectRoot, "examples")

	var allMetrics []metrics

	// Process quality fixtures.
	fixtures, err := filepath.Glob(filepath.Join(fixtureDir, "*.json"))
	if err != nil {
		t.Fatalf("glob fixtures: %v", err)
	}
	for _, f := range fixtures {
		m := computeMetrics(t, f, binary)
		allMetrics = append(allMetrics, m)
	}

	// Process example decks (regression guard).
	examples, err := filepath.Glob(filepath.Join(examplesDir, "*.json"))
	if err != nil {
		t.Fatalf("glob examples: %v", err)
	}
	for _, f := range examples {
		m := computeMetrics(t, f, binary)
		m.Name = "examples/" + filepath.Base(f)
		allMetrics = append(allMetrics, m)
	}

	// Write CSV output.
	csvPath := filepath.Join(projectRoot, "tests", "quality", "results.csv")
	writeCSV(t, csvPath, allMetrics)
	t.Logf("Wrote results to %s", csvPath)

	// Write per-code findings histogram.
	histPath := filepath.Join(projectRoot, "tests", "quality", "findings_histogram.csv")
	writeHistogramCSV(t, histPath, allMetrics)
	t.Logf("Wrote findings histogram to %s", histPath)

	// Compare against baseline if it exists.
	baselinePath := filepath.Join(projectRoot, "tests", "quality", "baseline.csv")
	if _, err := os.Stat(baselinePath); err == nil {
		compareBaseline(t, baselinePath, allMetrics)
	} else {
		t.Logf("No baseline found at %s — run 'cp results.csv baseline.csv' to create one", baselinePath)
	}
}

func findProjectRoot(t *testing.T) string {
	t.Helper()
	// Walk up from the test file to find go.mod.
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find project root (go.mod)")
		}
		dir = parent
	}
}

// The json2pptx binary is built once per test process and shared by every
// caller (go-slide-creator-s2s53); tests only execute it. TestMain removes it.
var (
	qualityBinaryOnce sync.Once
	qualityBinaryDir  string
	qualityBinaryPath string
	qualityBinaryErr  error
	qualityBinaryOut  []byte
)

func TestMain(m *testing.M) {
	// The binary's lazy font index must not land in the real user cache
	// (go-slide-creator-sdotu).
	cacheDir, cacheErr := os.MkdirTemp("", "json2pptx-quality-cache-")
	if cacheErr == nil {
		_ = os.Setenv("JSON2PPTX_CACHE_DIR", cacheDir)
	}
	code := m.Run()
	if qualityBinaryDir != "" {
		_ = os.RemoveAll(qualityBinaryDir)
	}
	if cacheErr == nil {
		_ = os.RemoveAll(cacheDir)
	}
	os.Exit(code)
}

func buildBinary(t *testing.T, projectRoot string) string {
	t.Helper()
	qualityBinaryOnce.Do(func() {
		dir, err := os.MkdirTemp("", "json2pptx-quality-bin-")
		if err != nil {
			qualityBinaryErr = err
			return
		}
		qualityBinaryDir = dir
		qualityBinaryPath = filepath.Join(dir, "json2pptx")
		cmd := exec.Command("go", "build", "-o", qualityBinaryPath, "./cmd/json2pptx") //nolint:gosec // test code with controlled args
		cmd.Dir = projectRoot
		qualityBinaryOut, qualityBinaryErr = cmd.CombinedOutput()
	})
	if qualityBinaryErr != nil {
		t.Fatalf("build json2pptx: %v\n%s", qualityBinaryErr, qualityBinaryOut)
	}
	return qualityBinaryPath
}

func computeMetrics(t *testing.T, jsonPath, binary string) metrics {
	t.Helper()
	name := strings.TrimSuffix(filepath.Base(jsonPath), ".json")
	m := metrics{Name: name}

	// Parse the JSON input for mechanical metrics.
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Errorf("read %s: %v", jsonPath, err)
		return m
	}

	var input presentationInput
	if err := json.Unmarshal(data, &input); err != nil {
		t.Errorf("parse %s: %v", jsonPath, err)
		return m
	}

	m.CodeCounts = make(map[string]int)
	m.ActionCounts = make(map[string]int)
	m.SlideCount = len(input.Slides)

	for si, slide := range input.Slides {
		slideHasHex := false
		slidHasSemantic := false

		// Walk content-level tables.
		for _, content := range slide.Content {
			table := resolveTable(&content)
			if table == nil {
				continue
			}
			numCols := len(table.Headers)
			numRows := len(table.Rows) + 1
			if numRows > 7 || numCols > 6 {
				m.TDRViolations++
			}
		}

		// Walk shape_grid.
		if slide.ShapeGrid != nil {
			grid := slide.ShapeGrid
			gap := effectiveRowGap(grid)

			for ri, row := range grid.Rows {
				for _, cell := range row.Cells {
					if cell == nil {
						continue
					}
					// Check embedded table.
					if cell.Table != nil {
						numCols := len(cell.Table.Headers)
						numRows := len(cell.Table.Rows) + 1
						if numRows > 7 || numCols > 6 {
							m.TDRViolations++
						}
					}
					// Check shape fills and font sizes.
					if cell.Shape != nil {
						color := extractFillColor(cell.Shape.Fill)
						if color != "" {
							m.TotalFillCount++
							if hexColorPattern.MatchString(color) {
								if !brandAllowlist[color] {
									m.HexFillCount++
									slideHasHex = true
								}
							} else {
								slidHasSemantic = true
							}
						}
						fontSize := extractFontSize(cell.Shape.Text)
						if fontSize > 0 && fontSize < 9 {
							m.SmallFontCount++
						}
					}
				}

				// Tiny divider check: gap between consecutive rows.
				if ri > 0 && gap < 3.0 {
					m.TinyDividerCount++
				}
			}
		}

		if slideHasHex && slidHasSemantic {
			m.MixedFillSlides++
		}
		_ = si
	}

	if m.TotalFillCount > 0 {
		m.HexFillRatio = float64(m.HexFillCount) / float64(m.TotalFillCount)
	}

	// Run fit-report via the binary with -verbose-fit for unbudgeted counts.
	// -fit-report is a boolean flag; NDJSON goes to stdout.
	fitFindings, fitErr := RunValidatePass(LoopConfig{Binary: binary}, jsonPath)
	if fitErr != nil {
		t.Fatalf("collect fit findings for %s: %v", name, fitErr)
	}
	if len(fitFindings) > 0 {
		var totalFindings, unfittable, shrink int
		for _, f := range fitFindings {
			totalFindings++
			// Per-code and per-action histogram.
			if f.Code != "" {
				m.CodeCounts[f.Code]++
			}
			if f.Action != "" {
				m.ActionCounts[f.Action]++
			}
			switch f.Code {
			case "fit_overflow":
				m.FitOverflowCount++
			case "density_exceeded":
				m.DensityExceeded++
			}
			switch f.Action {
			case "refuse":
				unfittable++
			case "shrink_or_split":
				shrink++
			}
		}
		if totalFindings > 0 {
			m.UnfittableRate = float64(unfittable) / float64(totalFindings)
			m.ShrinkRate = float64(shrink) / float64(totalFindings)
		}
	}

	// Collect render-time findings from generate -json-output.
	jsonOutPath := filepath.Join(t.TempDir(), name+"-gen.json")
	outputDir := t.TempDir()
	genCmd := exec.Command(binary, "generate", //nolint:gosec // test code with controlled args
		"-json", jsonPath,
		"-template", "midnight-blue",
		"-templates-dir", filepath.Join(findProjectRoot(t), "templates"),
		"-output", outputDir,
		"-json-output", jsonOutPath,
		"-strict-fit=warn",
	)
	console, runErr := genCmd.CombinedOutput()

	genData, err := os.ReadFile(jsonOutPath)
	if err != nil || len(genData) == 0 {
		t.Fatalf("read generation envelope for %s: bytes=%d err=%v", name, len(genData), err)
	}
	{
		var genOut generationReport
		if err := json.Unmarshal(genData, &genOut); err != nil {
			t.Fatalf("parse generation envelope for %s: %v", name, err)
		}
		relative, err := filepath.Rel(findProjectRoot(t), jsonPath)
		if err != nil {
			t.Fatal(err)
		}
		status, err := classifyPublication(relative, data, genOut, runErr, outputDir)
		if err != nil {
			t.Fatalf("generate fixture %s: %v: %s", name, err, strings.TrimSpace(string(console)))
		}
		m.GenerationStatus, m.GenerationError = status, genOut.Error
		for _, f := range genOut.FitFindings {
			if f.Code != "" {
				m.CodeCounts[f.Code]++
			}
			if f.Action != "" {
				m.ActionCounts[f.Action]++
			}
		}
	}

	return m
}

func resolveTable(c *contentInput) *tableInput {
	if c.Type != "table" {
		return nil
	}
	if c.TableValue != nil {
		return c.TableValue
	}
	if len(c.Value) > 0 {
		var t tableInput
		if json.Unmarshal(c.Value, &t) == nil && len(t.Headers) > 0 {
			return &t
		}
	}
	return nil
}

func effectiveRowGap(grid *shapeGridInput) float64 {
	if grid.RowGap > 0 {
		return grid.RowGap
	}
	if grid.Gap > 0 {
		return grid.Gap
	}
	return 8.0 // default
}

func extractFillColor(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct {
		Color string `json:"color"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return obj.Color
	}
	return ""
}

func extractFontSize(raw json.RawMessage) float64 {
	if len(raw) == 0 {
		return 0
	}
	// Try object form {"size": N}.
	var obj struct {
		Size float64 `json:"size"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Size > 0 {
		return obj.Size
	}
	return 0
}

func writeCSV(t *testing.T, path string, all []metrics) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create CSV: %v", err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	header := []string{
		"name", "slide_count", "tdr_violations", "hex_fill_count", "total_fill_count",
		"hex_fill_ratio", "tiny_divider_count", "small_font_count", "mixed_fill_slides",
		"fit_overflow_count", "density_exceeded", "unfittable_rate", "shrink_rate",
		"generation_status", "generation_error",
	}
	if err := w.Write(header); err != nil {
		t.Fatalf("write CSV header: %v", err)
	}

	for _, m := range all {
		row := []string{
			m.Name,
			strconv.Itoa(m.SlideCount),
			strconv.Itoa(m.TDRViolations),
			strconv.Itoa(m.HexFillCount),
			strconv.Itoa(m.TotalFillCount),
			fmt.Sprintf("%.3f", m.HexFillRatio),
			strconv.Itoa(m.TinyDividerCount),
			strconv.Itoa(m.SmallFontCount),
			strconv.Itoa(m.MixedFillSlides),
			strconv.Itoa(m.FitOverflowCount),
			strconv.Itoa(m.DensityExceeded),
			fmt.Sprintf("%.3f", m.UnfittableRate),
			fmt.Sprintf("%.3f", m.ShrinkRate),
			m.GenerationStatus, m.GenerationError,
		}
		if err := w.Write(row); err != nil {
			t.Fatalf("write CSV row: %v", err)
		}
	}
}

func compareBaseline(t *testing.T, baselinePath string, current []metrics) {
	t.Helper()
	f, err := os.Open(baselinePath)
	if err != nil {
		t.Fatalf("open baseline: %v", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse baseline CSV: %v", err)
	}
	if len(records) < 2 {
		t.Fatal("baseline CSV has no data rows")
	}

	// Build baseline map by name.
	baselineMap := make(map[string][]string)
	for _, row := range records[1:] {
		if len(row) > 0 {
			baselineMap[row[0]] = row
		}
	}

	// Compare current against baseline — flag regressions.
	for _, m := range current {
		baseline, ok := baselineMap[m.Name]
		if !ok {
			t.Logf("NEW fixture (no baseline): %s", m.Name)
			continue
		}

		// Check key metrics for regression.
		checkRegression(t, m.Name, "tdr_violations", baseline, 2, m.TDRViolations)
		checkRegression(t, m.Name, "small_font_count", baseline, 7, m.SmallFontCount)
		checkRegression(t, m.Name, "mixed_fill_slides", baseline, 8, m.MixedFillSlides)
		checkRegression(t, m.Name, "fit_overflow_count", baseline, 9, m.FitOverflowCount)
		checkRegression(t, m.Name, "density_exceeded", baseline, 10, m.DensityExceeded)
	}
}

func checkRegression(t *testing.T, name, metric string, baseline []string, col, currentVal int) {
	t.Helper()
	if col >= len(baseline) {
		return
	}
	baseVal, err := strconv.Atoi(baseline[col])
	if err != nil {
		t.Fatalf("baseline %s/%s is not an integer: %q", name, metric, baseline[col])
	}
	if currentVal > baseVal {
		t.Errorf("REGRESSION %s/%s: baseline=%d current=%d (delta=+%d)",
			name, metric, baseVal, currentVal, currentVal-baseVal)
	}
}

// writeHistogramCSV writes a per-code findings histogram as a CSV matrix.
// Rows are fixtures, columns are finding codes (sorted alphabetically),
// plus a total column. A summary row at the bottom aggregates across all
// fixtures.
func writeHistogramCSV(t *testing.T, path string, all []metrics) {
	t.Helper()

	// Collect all unique codes across fixtures.
	codeSet := make(map[string]bool)
	for _, m := range all {
		for code := range m.CodeCounts {
			codeSet[code] = true
		}
	}

	// Sort codes alphabetically for stable column ordering.
	codes := make([]string, 0, len(codeSet))
	for code := range codeSet {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	// If no findings at all, still write a minimal file.
	if len(codes) == 0 {
		codes = []string{"(no_findings)"}
	}

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create histogram CSV: %v", err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	// Header: name, code1, code2, ..., total.
	header := make([]string, 0, len(codes)+2)
	header = append(header, "name")
	header = append(header, codes...)
	header = append(header, "total")
	if err := w.Write(header); err != nil {
		t.Fatalf("write histogram header: %v", err)
	}

	// Aggregate totals per code.
	totals := make(map[string]int)
	grandTotal := 0

	// Per-fixture rows.
	for _, m := range all {
		row := make([]string, 0, len(codes)+2)
		row = append(row, m.Name)
		fixtureTotal := 0
		for _, code := range codes {
			count := m.CodeCounts[code]
			row = append(row, strconv.Itoa(count))
			totals[code] += count
			fixtureTotal += count
		}
		row = append(row, strconv.Itoa(fixtureTotal))
		grandTotal += fixtureTotal
		if err := w.Write(row); err != nil {
			t.Fatalf("write histogram row: %v", err)
		}
	}

	// Summary row.
	summary := make([]string, 0, len(codes)+2)
	summary = append(summary, "TOTAL")
	for _, code := range codes {
		summary = append(summary, strconv.Itoa(totals[code]))
	}
	summary = append(summary, strconv.Itoa(grandTotal))
	if err := w.Write(summary); err != nil {
		t.Fatalf("write histogram summary: %v", err)
	}
}
