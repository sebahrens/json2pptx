// Package templatefixture holds template-dependent test helpers without
// introducing an import cycle in the template package's own tests.
package templatefixture

import (
	"fmt"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
	"slices"
	"testing"
)

func OpenTemplateAnalysis(t testing.TB, name string) *types.TemplateAnalysis {
	t.Helper()
	if !slices.Contains(testutil.AllBuiltinTemplateNames(), name) && !testutil.LocalTemplateAvailable(name) {
		t.Skipf("optional local template %s absent or local templates disabled", name)
	}
	analysis, err := ReadTemplateAnalysis(name)
	if err != nil {
		t.Fatal(err)
	}
	return analysis
}

// ReadTemplateAnalysis also serves process-level fixture setup, before a testing.T exists.
func ReadTemplateAnalysis(name string) (*types.TemplateAnalysis, error) {
	path := testutil.TemplatePath(name)
	reader, err := template.OpenTemplate(path)
	if err != nil {
		return nil, fmt.Errorf("required template %s: %w", name, err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		return nil, fmt.Errorf("template %s layouts: %w", name, err)
	}
	w, h := template.ParseSlideDimensions(reader)
	return &types.TemplateAnalysis{TemplatePath: path, SlideWidth: w, SlideHeight: h, Layouts: layouts, Theme: template.ParseTheme(reader)}, nil
}
