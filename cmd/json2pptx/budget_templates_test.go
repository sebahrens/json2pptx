package main

import (
	"io/fs"
	"strings"

	"github.com/sebahrens/json2pptx/templates"
)

// The payload ceilings that depend on how many templates the binary embeds
// were tuned on this many: each template beyond them adds perTemplate bytes to
// the ceiling instead of a build with a tenth template failing every budget
// test (go-slide-creator-4k38j). Engine text (instructions, tools/list,
// get_started, the kind catalogue) never scales.
const budgetBaselineTemplates = 9

// Bytes one more embedded template adds to each template-dependent payload,
// measured on the nine: names 1470 / 9, compact 14800 / 9.
const (
	budgetPerTemplateNames   = 210
	budgetPerTemplateCompact = 1700
)

// embeddedTemplateCount is the number of .pptx templates compiled in.
func embeddedTemplateCount() int {
	entries, err := fs.ReadDir(templates.Embedded, ".")
	if err != nil {
		return budgetBaselineTemplates
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".pptx") {
			n++
		}
	}
	return n
}

// templateSlack is what a ceiling tuned on the baseline templates gains for
// the templates beyond them.
func templateSlack(perTemplate int) int {
	return max(0, embeddedTemplateCount()-budgetBaselineTemplates) * perTemplate
}
