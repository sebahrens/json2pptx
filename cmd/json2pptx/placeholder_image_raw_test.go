package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

const rawPlaceholderContentDeck = `{"template":"midnight-blue","slides":[
{"slide_type":"title","content":[{"placeholder_id":"title","type":"text","text_value":"Depot programme"},{"placeholder_id":"subtitle","type":"text","text_value":"Board pack"}]},
{"slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Eastfield hall opened in October with 400 bays"},{"placeholder_id":"body","type":"image","image_value":{"path":"placeholder:photo","alt":"Hall"}}]}
]}`

const rawPlaceholderGridDeck = `{"template":"midnight-blue","slides":[
{"slide_type":"title","content":[{"placeholder_id":"title","type":"text","text_value":"Depot programme"},{"placeholder_id":"subtitle","type":"text","text_value":"Board pack"}]},
{"slide_type":"blank","shape_grid":{"columns":2,"rows":[{"cells":[
 {"col_span":1,"image":{"path":"placeholder:photo","alt":"Hall"}},
 {"col_span":1,"grid":{"columns":1,"rows":[{"cells":[{"col_span":1,"image":{"path":"placeholder:team","alt":"Team"}}]}]}}]}]}}
]}`

func placeholderFindingPaths(findings []patterns.FitFinding) []string {
	var paths []string
	for _, f := range findings {
		if f.Code == patterns.ErrCodePlaceholderImage {
			paths = append(paths, f.Path)
			if f.Action != "refuse" {
				paths = append(paths, "NOT-REFUSE:"+f.Action)
			}
		}
	}
	return paths
}

// go-slide-creator-k8u2t: the raw preflight (validate -fit-report, MCP
// validate_input, generate fit_report) raises PLACEHOLDER_IMAGE before render,
// for content images and shape_grid image cells at any depth.
func TestRawPreflightRaisesPlaceholderImage(t *testing.T) {
	for _, tc := range []struct {
		name, deck string
		want       []string
	}{
		{"content image", rawPlaceholderContentDeck, []string{"/slides/1/content/1/image_value"}},
		{"grid cells", rawPlaceholderGridDeck, []string{"/slides/1/shape_grid/rows/0/cells/0/image", "/slides/1/shape_grid/rows/0/cells/1/grid/rows/0/cells/0/image"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input PresentationInput
			if err := json.Unmarshal([]byte(tc.deck), &input); err != nil {
				t.Fatal(err)
			}
			got := placeholderFindingPaths(collectFitFindings(&input, nil, 0, 0, nil))
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("PLACEHOLDER_IMAGE paths = %v, want %v", got, tc.want)
			}
		})
	}
}

// The MCP preflight (validate_input) carries it too: the deck is not valid
// clean while a stand-in is in it.
func TestMCPValidateInputReportsPlaceholderImage(t *testing.T) {
	mc := newTestMC(t)
	for _, args := range []map[string]any{
		{"presentation": mustParseJSON(rawPlaceholderContentDeck)},
		{"presentation": mustParseJSON(rawPlaceholderContentDeck), "fit_report": true},
	} {
		res, err := mc.handleValidate(context.Background(), makeRequest(args))
		if err != nil || res == nil {
			t.Fatalf("validate_input: %v %+v", err, res)
		}
		b, _ := json.Marshal(res)
		if !res.IsError || !strings.Contains(string(b), "PLACEHOLDER_IMAGE") || !strings.Contains(string(b), "/slides/1/content/1/image_value") {
			t.Errorf("validate_input %v does not refuse the stand-in at its field: %.500s", args["fit_report"], b)
		}
	}
}

// The CLI wrote the deck, but its result must not read as a clean success: the
// summary says deterministic_ready false and names the finding, the report
// carries the same, and the exit stays 0 (a draft is a legitimate result).
func TestCLIGenerateWithPlaceholderIsNotCleanSuccess(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "deck.json")
	if err := os.WriteFile(in, []byte(rawPlaceholderContentDeck), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, extra := range [][]string{nil, {"--partial"}, {"--strict-fit=off"}} {
		args := append([]string{"generate", "--json", in, "--templates-dir", filepath.Join("..", "..", "templates"), "--output", filepath.Join(dir, "out")}, extra...)
		stdout, stderr, code := cliRun(t, nil, args...)
		var out JSONOutput
		if err := json.Unmarshal([]byte(strings.TrimSpace(lastLine(stdout))), &out); err != nil {
			t.Fatalf("%v: stdout %q: %v", extra, stdout, err)
		}
		if code != 0 || !out.Success {
			t.Fatalf("%v: a draft deck is written: code=%d success=%v stderr=%s", extra, code, out.Success, stderr)
		}
		if out.DeterministicReady == nil || *out.DeterministicReady || len(out.DeterministicBlockingReasons) != 1 || !strings.HasPrefix(out.DeterministicBlockingReasons[0], "PLACEHOLDER_IMAGE at /slides/1/content/1/image_value") {
			t.Errorf("%v: summary reads as clean: ready=%v reasons=%v", extra, out.DeterministicReady, out.DeterministicBlockingReasons)
		}
		if !strings.Contains(stderr, "PLACEHOLDER_IMAGE") {
			t.Errorf("%v: stderr does not say the deck is not final: %s", extra, stderr)
		}
	}
}

// A placeholder as a slide background is refused with its own message, not as
// an unknown image pack.
func TestPlaceholderBackgroundIsRefusedByName(t *testing.T) {
	slides := []SlideInput{{Background: &BackgroundInput{Image: "placeholder:photo"}}}
	d := resolveSlideAssets(&slides[0], t.TempDir(), 0)
	if len(d) != 1 || d[0].Code != diagnostics.CodeBackgroundImagePath || strings.Contains(d[0].Message, "image pack") || !strings.Contains(d[0].Message, "placeholder picture cannot be a slide background") {
		t.Errorf("background placeholder: %+v", d)
	}
}
