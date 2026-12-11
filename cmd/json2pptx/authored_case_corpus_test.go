package main

import (
	"archive/zip"
	"encoding/json"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

var (
	corpusRunPropsRE = regexp.MustCompile(`<a:(?:rPr|defRPr)\b[^>]*>`)
	corpusCapAttrRE  = regexp.MustCompile(`\bcap="(all|small)"`)
	corpusTextRE     = regexp.MustCompile(`<a:t>([^<]*)</a:t>`)
)

// exampleStrings collects every string in a decoded example deck.
func exampleStrings(v any, out *[]string) {
	switch n := v.(type) {
	case string:
		*out = append(*out, n)
	case map[string]any:
		for _, c := range n {
			exampleStrings(c, out)
		}
	case []any:
		for _, c := range n {
			exampleStrings(c, out)
		}
	}
}

// absolutizeExampleImages pins relative image paths to the example's own
// directory, where the CLI would resolve them.
func absolutizeExampleImages(v any, dir string) {
	switch n := v.(type) {
	case map[string]any:
		for k, child := range n {
			if img, ok := child.(map[string]any); ok && k == "image" {
				if p, ok := img["path"].(string); ok && p != "" && !filepath.IsAbs(p) && !strings.Contains(p, "://") {
					img["path"] = filepath.Join(dir, p)
				}
			}
			absolutizeExampleImages(child, dir)
		}
	case []any:
		for _, child := range n {
			absolutizeExampleImages(child, dir)
		}
	}
}

func isUpperCased(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if !unicode.IsUpper(r) {
				return false
			}
		}
	}
	return letters >= 3
}

// TestAuthoredCaseCorpus renders every top-level examples/*.json deck on every
// template and asserts authored text keeps its case (go-slide-creator-rq3c7):
// no slide carries cap="all"/cap="small" on a run, and no text is upper-cased
// relative to the authored input.
func TestAuthoredCaseCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("full examples x templates matrix (~90 s); runs in the corpus job")
	}
	root := testutil.RepoRoot()
	templatesDir := filepath.Join(root, "templates")
	examples, err := filepath.Glob(filepath.Join(root, "examples", "*.json"))
	if err != nil || len(examples) == 0 {
		t.Fatalf("no examples found: %v", err)
	}
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")
	for _, examplePath := range examples {
		base := strings.TrimSuffix(filepath.Base(examplePath), ".json")
		data, err := os.ReadFile(examplePath)
		if err != nil {
			t.Fatal(err)
		}
		var probe map[string]any
		if err := json.Unmarshal(data, &probe); err != nil {
			continue
		}
		for _, tmpl := range testutil.AllTestTemplateNames() {
			t.Run(base+"/"+tmpl, func(t *testing.T) {
				var input map[string]any
				_ = json.Unmarshal(data, &input)
				input["template"] = tmpl
				absolutizeExampleImages(input, filepath.Dir(examplePath))
				out := base + "_" + tmpl + ".pptx"
				input["output_filename"] = out
				var authored []string
				exampleStrings(input, &authored)
				joined := strings.Join(authored, "\n")

				dir := t.TempDir()
				patched, _ := json.Marshal(input)
				in := filepath.Join(dir, "input.json")
				if err := os.WriteFile(in, patched, 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err := runJSONModeDeck(jsonModeRun{JSONPath: in, JSONOutputPath: filepath.Join(dir, "result.json"), TemplatesDir: templatesDir, OutputDir: dir, TemplateOverride: tmpl, StrictFit: "off", OutputValidation: "off", DesignModeOverride: "free"}); err != nil {
					t.Fatalf("generate: %v", err)
				}
				z, err := zip.OpenReader(filepath.Join(dir, out))
				if err != nil {
					t.Fatal(err)
				}
				defer z.Close()
				for _, f := range z.File {
					if !strings.HasPrefix(f.Name, "ppt/slides/slide") || !strings.HasSuffix(f.Name, ".xml") {
						continue
					}
					rc, _ := f.Open()
					xml, _ := io.ReadAll(rc)
					_ = rc.Close()
					for _, m := range corpusRunPropsRE.FindAll(xml, -1) {
						if corpusCapAttrRE.Match(m) {
							t.Errorf("%s: run carries caps: %s", f.Name, m)
						}
					}
					for _, m := range corpusTextRE.FindAllSubmatch(xml, -1) {
						text := html.UnescapeString(string(m[1]))
						if isUpperCased(text) && !strings.Contains(joined, text) &&
							strings.Contains(strings.ToLower(joined), strings.ToLower(text)) {
							t.Errorf("%s: %q is upper-cased relative to the authored text", f.Name, text)
						}
					}
				}
			})
		}
	}
}
