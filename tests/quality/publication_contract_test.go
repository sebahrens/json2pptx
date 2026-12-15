package quality

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

type generationReport struct {
	Success     *bool                 `json:"success"`
	OutputPath  string                `json:"output_path"`
	Error       string                `json:"error"`
	FitFindings []patterns.FitFinding `json:"fit_findings"`
}

// These are unchanged adverse inputs, not approved missing decks. A changed
// input or changed loss must be investigated rather than silently reclassified.
//
// multiline-cells-table.json left this list with the engine-default table
// style (5b4e5f1e: no fills, hairline rules, content-height rows). Its five
// 3-line rows now take 3.34M EMU at 12pt in the midnight-blue body column, all
// 24 data cells and every line present, with no TABLE_ROWS_TRUNCATED,
// TEXT_TRIMMED or READABILITY_TRIMMED finding; classifyPublication's success
// path still rejects any such loss, so it is guarded as an ordinary deck.
var expectedSourceRefusals = map[string]sourceRefusal{}

// sourceRefusal pins one adverse input the engine must refuse.
type sourceRefusal struct {
	SHA             string
	Visible, Hidden int
	// SplitAt is the rows-per-page the finding proposes: the balanced split
	// patterns.TableSplitRow shares with density_exceeded (16 rows -> 8 + 8),
	// no longer the number of rows the frame happened to hold (ltphp).
	SplitAt int
}

// denseTableRefusal is the refusal the engine used to give
// tests/quality/fixtures/dense-table-16x6.json: 13 of 16 rows fit, 3 would have
// been dropped. Since REFUSALS (62169d1cb, "tables continue on (cont.) slides")
// the engine continues such a table on a second slide with every row present,
// so the fixture is an ordinary deck to the metrics run and nothing is pinned
// as refused. The contract cases still need a source-loss refusal to check the
// classifier against, so they register this one for their own duration.
var denseTableRefusal = sourceRefusal{"c9379a66122bb5ca3e525d93293800f088e714d158f0e40f2af22cebb329dae6", 13, 3, 8}

func classifyPublication(input string, source []byte, report generationReport, runErr error, outputDir string) (string, error) {
	if report.Success == nil {
		return "", fmt.Errorf("generation report omits success")
	}
	expected, adverse := expectedSourceRefusals[filepath.ToSlash(input)]
	if adverse && fmt.Sprintf("%x", sha256.Sum256(source)) != expected.SHA {
		return "", fmt.Errorf("adverse input changed: %s", input)
	}
	if runErr == nil {
		if adverse {
			return "", fmt.Errorf("adverse source unexpectedly published: %s", input)
		}
		if !*report.Success || report.Error != "" || report.OutputPath == "" {
			return "", fmt.Errorf("successful process has contradictory report")
		}
		for _, finding := range report.FitFindings {
			if finding.Code == patterns.ErrCodeTableRowsTruncated || finding.Code == patterns.ErrCodeTextTrimmed || finding.Code == patterns.ErrCodeReadabilityTrimmed {
				return "", fmt.Errorf("successful output reports source loss")
			}
		}
		rel, err := filepath.Rel(outputDir, report.OutputPath)
		if err != nil || rel == ".." || filepath.IsAbs(rel) || (len(rel) > 3 && rel[:3] == ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("output outside isolated directory")
		}
		info, err := os.Stat(report.OutputPath)
		if err != nil || info.IsDir() || info.Size() == 0 {
			return "", fmt.Errorf("successful report has no output artifact")
		}
		return "generated_unreviewed", nil
	}
	var exitErr *exec.ExitError
	if !adverse || !errors.As(runErr, &exitErr) || exitErr.ExitCode() != 1 {
		return "", fmt.Errorf("unexpected generation failure: %w", runErr)
	}
	if *report.Success || report.OutputPath != "" || report.Error == "" || len(report.FitFindings) != 1 {
		return "", fmt.Errorf("invalid source-loss refusal envelope")
	}
	finding := report.FitFindings[0]
	if finding.Code != patterns.ErrCodeTableRowsTruncated || finding.Path != "/slides/0/content/1" || finding.Action != "refuse" || finding.Fix == nil || finding.Fix.Kind != "split_at_row" {
		return "", fmt.Errorf("source-loss diagnostic changed")
	}
	params := finding.Fix.Params
	if params["visible_rows"] != float64(expected.Visible) || params["split_at_row"] != float64(expected.SplitAt) || params["hidden_rows"] != float64(expected.Hidden) {
		return "", fmt.Errorf("source-loss counts changed")
	}
	files, err := os.ReadDir(outputDir)
	if err != nil || len(files) != 0 {
		return "", fmt.Errorf("refusal leaked output artifacts")
	}
	return "source_loss_refused", nil
}
