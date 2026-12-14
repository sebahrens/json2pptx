package main

import (
	"flag"
	"io/fs"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/templates"
)

// The template a deck gets when nothing pins one is an operator decision, not a
// property of the binary (go-slide-creator-x219z). Precedence: the call's
// template argument > meta.template > the configured default (--default-template,
// JSON2PPTX_DEFAULT_TEMPLATE, templates.default) > the archetype's preference,
// which counts only when this install can resolve that name.

func init() {
	semantic.SetDeploymentTemplates(func() semantic.DeploymentTemplates {
		return semantic.DeploymentTemplates{
			Default:   deploymentTemplates().Default,
			Available: func(name string) bool { return templateNameAvailable(name, deploymentTemplatesDir()) },
		}
	})
}

// defaultTemplateFlag declares --default-template on fs. Parsing it records the
// name for the run (it outranks JSON2PPTX_DEFAULT_TEMPLATE and templates.default).
func defaultTemplateFlag(fs *flag.FlagSet) {
	fs.Var(defaultTemplateValue{}, "default-template", "Template for decks that pin none and the call names none (overrides JSON2PPTX_DEFAULT_TEMPLATE and templates.default)")
}

type defaultTemplateValue struct{}

func (defaultTemplateValue) String() string { return "" }
func (defaultTemplateValue) Set(v string) error {
	setDeploymentDefaultTemplate(v)
	return nil
}

// templateNameAvailable reports whether a template name resolves on this
// install: a file in a templates directory, or an embedded template while the
// bundled set is offered.
func templateNameAvailable(name, flagTemplatesDir string) bool {
	if name == "" {
		return false
	}
	name = trimTemplateExt(name)
	if templateDirOf(name, flagTemplatesDir) != "" {
		return true
	}
	if !bundledTemplatesIncluded() {
		return false
	}
	_, err := fs.Stat(templates.Embedded, name+".pptx")
	return err == nil
}

// bundledFallbackTemplate is the template an illustration (a recipe, make_deck)
// uses when no default is configured and the call names none.
const bundledFallbackTemplate = "midnight-blue"

// defaultTemplateName is the template illustrations render on when the call
// names none: the configured default, else midnight-blue while this install
// has it, else the first available template by name ("" when there is none).
func defaultTemplateName(flagTemplatesDir string) string {
	if d := deploymentTemplates().Default; d != "" {
		return d
	}
	if templateNameAvailable(bundledFallbackTemplate, flagTemplatesDir) {
		return bundledFallbackTemplate
	}
	names := listAvailableTemplates(flagTemplatesDir)
	sort.Strings(names)
	for _, n := range names {
		if !strings.HasPrefix(n, ".") {
			return n
		}
	}
	return ""
}

// recipeTemplate resolves the template a recipe names when recommend_visual
// was called without one.
func recipeTemplate() string {
	if n := defaultTemplateName(deploymentTemplatesDir()); n != "" {
		return n
	}
	return bundledFallbackTemplate
}

// deploymentTemplatesDir is the templates directory flag value the running
// command resolved ("" = discover); entry commands set it after parsing flags.
func deploymentTemplatesDir() string {
	deploymentState.mu.Lock()
	defer deploymentState.mu.Unlock()
	return deploymentState.templatesDir
}

// setDeploymentTemplatesDir records the --templates-dir value the running
// command resolved, for code that has no handle on it (recipes, defaults).
func setDeploymentTemplatesDir(dir string) {
	deploymentState.mu.Lock()
	deploymentState.templatesDir = dir
	deploymentState.mu.Unlock()
}

// applyConfiguredDefaultTemplate gives a raw deck that names no template (and
// no template_path) the operator's default template, if one is configured.
func applyConfiguredDefaultTemplate(input *PresentationInput) {
	if input == nil || input.Template != "" || input.TemplatePath != "" {
		return
	}
	input.Template = deploymentTemplates().Default
}
