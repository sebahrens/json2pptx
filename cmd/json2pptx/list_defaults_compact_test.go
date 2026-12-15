package main

import (
	"context"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// go-slide-creator-dykl. list_templates{} measured 153,266 B on the wire and
// then WARNED that the caller should have asked for compact; list_patterns{}
// measured 69,692 B and did the same. get_started tells the agent to call
// list_templates with no arguments and the error-path next_tool_call
// suggestions use args_template {}, so the expensive default was exactly the
// one agents hit. The server paid first and advised afterwards.

func TestListTemplatesDefaultIsCompact(t *testing.T) {
	// Only the shipped templates are listed: the user's own template directory
	// (~/.json2pptx/templates) would add its templates to the payload and
	// make the ceiling below depend on the machine. t.Setenv forbids Parallel.
	testutil.IsolateUserDirs(t)
	mc := newTestMC(t, withTemplatesDir(shippedTemplatesDir(t)))

	var def skillInfo
	res, err := mc.handleListTemplates(context.Background(), makeRequest(map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	structuredJSON(t, res, &def)

	if len(def.Warnings) != 0 {
		t.Errorf("the default carries a warning: %v", def.Warnings)
	}
	if def.SupportedTypes != nil {
		t.Error("the default carries supported_types — 14,388 B of static per-server data")
	}
	if len(def.Templates) == 0 {
		t.Fatal("expected templates")
	}
	if def.Templates[0].ThemeColors != nil || len(def.Templates[0].Layouts) != 0 {
		t.Error("the default carries per-template detail; that is the full projection")
	}
	if len(def.Templates[0].CanonicalLayoutIDs) == 0 {
		t.Error("the default omitted concrete canonical layout IDs")
	}

	// The default must equal the explicit compact projection, byte for byte.
	explicit, err := mc.handleListTemplates(context.Background(), makeRequest(map[string]any{"fields": "compact"}))
	if err != nil {
		t.Fatal(err)
	}
	if firstText(res) != firstText(explicit) {
		t.Error("the default and fields=\"compact\" produced different payloads")
	}

	// And fields="full" still restores everything.
	var full skillInfo
	fullRes, err := mc.handleListTemplates(context.Background(), makeRequest(map[string]any{"fields": "full"}))
	if err != nil {
		t.Fatal(err)
	}
	structuredJSON(t, fullRes, &full)
	if full.SupportedTypes == nil {
		t.Error("fields=\"full\" lost supported_types")
	}
	if len(full.Templates) == 0 || full.Templates[0].ThemeColors == nil {
		t.Error("fields=\"full\" lost the per-template detail")
	}

	// The whole point: the default is dramatically smaller.
	defSize := len(firstText(res))
	fullSize := len(firstText(fullRes))
	if defSize >= fullSize/4 {
		t.Errorf("default %d B is not meaningfully smaller than full %d B", defSize, fullSize)
	}
	// Concrete canonical IDs add a small per-template map to the list
	// projection; keep the full all-template response under 16 KB. A shipped
	// template weighs about 1.7 KB here (the three designer templates included:
	// the compact default names no layouts).
	if defSize > 16*1024+templateSlack(budgetPerTemplateCompact) {
		t.Errorf("default payload is %d B, over the 16 KB budget", defSize)
	}
}
