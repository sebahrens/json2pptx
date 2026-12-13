package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// go-slide-creator-bae7c: a render on --template-path names the file the deck
// was drawn on, also when the spec has an archetype (whose default template is
// not the one used), in the result and in the authoring manifest.
func TestSemanticCLIRenderNamesTemplatePathUnderArchetype(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", byoFixture))
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "brand.pptx"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(dir, "deck.yaml")
	body := "meta:\n  title: Quarterly business review\n  archetype: qbr\nslides:\n  - kind: title\n    title: Quarterly business review\n    subtitle: Native four by three layout\n  - kind: executive_summary\n    title: The quarter closed ahead of plan on every measure\n    points:\n      - Revenue grew faster than costs\n      - Churn fell for the third quarter running\n      - Hiring is on track for the plan\n"
	if err := os.WriteFile(spec, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.pptx")
	stdout, err := runSemanticArgs(t, "render", "--spec", spec, "--output", out, "--template-path", "brand.pptx")
	if err != nil {
		t.Fatalf("render: %v\n%s", err, stdout)
	}
	var res semanticRenderResult
	if jerr := json.Unmarshal([]byte(stdout), &res); jerr != nil {
		t.Fatal(jerr)
	}
	if res.Template != "brand.pptx" {
		t.Errorf("render template = %q, want brand.pptx", res.Template)
	}
	manifest, err := os.ReadFile(out + authoringManifestSuffix)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if strings.Contains(string(manifest), `midnight-blue`) {
		t.Errorf("authoring manifest still names the archetype's default template: %s", manifest)
	}
}
