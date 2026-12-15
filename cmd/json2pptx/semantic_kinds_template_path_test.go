package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// `semantic kinds` measures budgets on a template that is not registered, as
// `semantic validate|render` and list_slide_kinds' template_path already do
// (go-slide-creator-e9p5o): a downstream user's own file, under any name.
func TestSemanticKindsMeasuresBudgetsOnTemplatePath(t *testing.T) {
	data, err := os.ReadFile(testutil.TemplatePath("midnight-blue"))
	if err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "acme-brand.pptx")
	if err := os.WriteFile(external, data, 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(args ...string) slideKindsDetail {
		t.Helper()
		stdout, stderr, code := cliRun(t, nil, append([]string{"semantic", "kinds", "plain_list", "--format", "json"}, args...)...)
		if code != 0 {
			t.Fatalf("semantic kinds %v exited %d: %s", args, code, stderr)
		}
		var d slideKindsDetail
		if err := json.Unmarshal([]byte(stdout), &d); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, stdout)
		}
		return d
	}
	byName := read("--template", "midnight-blue")
	byPath := read("--template-path", external)
	if byPath.BudgetBasis == nil || byPath.BudgetBasis.Template != "acme-brand.pptx" {
		t.Fatalf("budget basis = %+v, want the external file", byPath.BudgetBasis)
	}
	if len(byPath.SlideKind.Budgets) == 0 || !reflect.DeepEqual(byPath.SlideKind.Budgets, byName.SlideKind.Budgets) {
		t.Errorf("the same file by path measured differently:\n path %+v\n name %+v", byPath.SlideKind.Budgets, byName.SlideKind.Budgets)
	}

	if _, _, code := cliRun(t, nil, "semantic", "kinds", "plain_list", "--template", "midnight-blue", "--template-path", external); code == 0 {
		t.Error("--template and --template-path together must be refused")
	}
	if _, _, code := cliRun(t, nil, "semantic", "kinds", "plain_list", "--template-path", filepath.Join(t.TempDir(), "absent.pptx")); code == 0 {
		t.Error("a missing --template-path must fail, not fall back to the shipped budgets")
	}
}

type slideKindsDetail struct {
	SlideKind   slideKindListEntry    `json:"slide_kind"`
	BudgetBasis *slideKindBudgetBasis `json:"budget_basis"`
}

// `semantic kinds layout_page --template` lists each layout's slot ids and what
// they take, so an author need not read them from examine-template output
// (go-slide-creator-ibrzj).
func TestSemanticKindsLayoutPageListsSlotIDs(t *testing.T) {
	stdout, stderr, code := cliRun(t, nil, "semantic", "kinds", "layout_page", "--template", "midnight-blue")
	if code != 0 {
		t.Fatalf("exited %d: %s", code, stderr)
	}
	for _, want := range []string{"Template layouts and their slot ids", "    title: text", "    body: text"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	jsonOut, _, code := cliRun(t, nil, "semantic", "kinds", "layout_page", "--template", "midnight-blue", "--format", "json")
	if code != 0 {
		t.Fatalf("json exited %d", code)
	}
	var d struct {
		LayoutPages []layoutPageEntry `json:"layout_pages"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &d); err != nil || len(d.LayoutPages) == 0 || len(d.LayoutPages[0].Slots.names) == 0 {
		t.Fatalf("layout_pages missing from --format json: %v %s", err, jsonOut)
	}
}
