package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/imagepack"
	"github.com/sebahrens/json2pptx/internal/tools"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// The deployment report answers "what did this process pick up?": which config
// file, which template directories in which order, the default template, asset
// roots, icon sets, font directories, external tools, tool profile, skill
// directories and agent notes, each with where the value came from and whether
// it exists (go-slide-creator-cy3ye). `json2pptx config show` prints it and
// get_capabilities embeds it as `deployment`.

// settingReport is one resolved setting.
type settingReport struct {
	Value string `json:"value,omitempty"`
	// Source is flag, env:NAME, file:PATH, os-default, json2pptx-home,
	// kind-env, legacy, cwd, path, well-known or builtin.
	Source string `json:"source"`
	Exists bool   `json:"exists"`
}

// toolReport is one external program.
type toolReport struct {
	Name   string   `json:"name"`
	Value  string   `json:"value,omitempty"`
	Source string   `json:"source"`
	Exists bool     `json:"exists"`
	EnvVar string   `json:"env_var,omitempty"`
	Tried  []string `json:"tried,omitempty"`
}

// deploymentWarning is a configured setting that does not hold.
type deploymentWarning struct {
	Code    string `json:"code"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

// deploymentWarnTemplatesDirMissing names a configured templates directory that
// does not exist.
const deploymentWarnTemplatesDirMissing = "TEMPLATES_DIR_MISSING"

// deploymentReport is the whole report.
type deploymentReport struct {
	ConfigFile       settingReport       `json:"config_file"`
	TemplateDirs     []settingReport     `json:"template_dirs"`
	BundledTemplates bundledReport       `json:"bundled_templates"`
	DefaultTemplate  settingReport       `json:"default_template"`
	AssetRoots       []settingReport     `json:"asset_roots"`
	IconSets         []settingReport     `json:"icon_sets"`
	FontDirs         []settingReport     `json:"font_dirs"`
	CacheRoot        settingReport       `json:"cache_root"`
	Tools            []toolReport        `json:"tools"`
	ToolProfile      settingReport       `json:"tool_profile"`
	SkillDirs        []settingReport     `json:"skill_dirs"`
	AgentNotes       settingReport       `json:"agent_notes"`
	Warnings         []deploymentWarning `json:"warnings,omitempty"`
}

// bundledReport says whether the embedded template set is offered.
type bundledReport struct {
	Included bool   `json:"included"`
	Source   string `json:"source"`
}

// externalTools are the programs the report resolves.
var externalTools = []tools.Tool{tools.Soffice, tools.Magick, tools.Pdftoppm, tools.Rsvg, tools.Resvg, tools.Inkscape}

// buildDeploymentReport resolves everything for a command started with the
// given --templates-dir value ("" or "./templates" = not given).
func buildDeploymentReport(templatesFlag string) deploymentReport {
	cfg := deploymentConfig()
	rep := deploymentReport{}
	rep.ConfigFile = configFileReport()
	rep.TemplateDirs = templateDirsReport(templatesFlag, cfg)
	rep.BundledTemplates = bundledReport{Included: cfg.Templates.BundledIncluded(), Source: sourceOr(cfg.Sources[config.SourceKeyTemplateBundled], "builtin")}
	rep.DefaultTemplate = defaultTemplateReport(templatesFlag, cfg)
	rep.AssetRoots = assetRootsReport(cfg)
	rep.IconSets = featureDirsReport("icons")
	rep.FontDirs = featureDirsReport("fonts")
	rep.CacheRoot = cacheRootReport()
	rep.Tools = toolsReport()
	rep.ToolProfile = toolProfileReport()
	rep.SkillDirs = skillDirsReport()
	rep.AgentNotes = deploymentAgentNotes(cfg)
	rep.Warnings = deploymentWarnings(rep)
	return rep
}

func sourceOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func configFileReport() settingReport {
	deploymentState.mu.Lock()
	explicit := deploymentState.configPath
	deploymentState.mu.Unlock()
	d := config.Discover(explicit)
	if d.Path == "" {
		return settingReport{Source: "builtin"}
	}
	st, err := os.Stat(d.Path)
	return settingReport{Value: d.Path, Source: d.Source, Exists: err == nil && st.Mode().IsRegular()}
}

// templateDirsReport lists every directory a template name resolves from, in
// search order, with the source of each.
func templateDirsReport(flagValue string, cfg config.Config) []settingReport {
	var out []settingReport
	add := func(dir, source string) {
		out = append(out, settingReport{Value: dir, Source: source, Exists: dirExists(dir)})
	}
	explicit := explicitTemplateDirs(flagValue)
	source := "flag"
	if flagValue == "" || flagValue == config.DefaultTemplatesDir {
		source = sourceOr(cfg.Sources[config.SourceKeyTemplateDirs], "env:"+envTemplatesDirLegacy)
	}
	for _, d := range explicit {
		add(d, source)
	}
	f, _ := userdirs.FeatureByName("templates")
	for _, c := range userdirs.Current().Feature(f) {
		if c.Source != userdirs.SourceFeatureEnv {
			add(c.Path, c.Source)
		}
	}
	if len(explicit) == 0 {
		add(config.DefaultTemplatesDir, "cwd")
	}
	return out
}

func defaultTemplateReport(flagValue string, cfg config.Config) settingReport {
	name := cfg.Templates.Default
	if name == "" {
		return settingReport{Source: "builtin"}
	}
	source := sourceOr(cfg.Sources[config.SourceKeyTemplateDefault], "flag")
	deploymentState.mu.Lock()
	fromFlag := deploymentState.defaultName != ""
	deploymentState.mu.Unlock()
	if fromFlag {
		source = "flag"
	}
	return settingReport{Value: name, Source: source, Exists: templateNameAvailable(name, flagValue)}
}

func assetRootsReport(cfg config.Config) []settingReport {
	source := "os-default"
	switch {
	case os.Getenv(imagepack.EnvAssets) != "":
		source = "env:" + imagepack.EnvAssets
	case len(cfg.Assets.Roots) > 0:
		source = "file:" + cfg.File
	}
	var out []settingReport
	for _, r := range imagepack.Roots() {
		out = append(out, settingReport{Value: r, Source: source, Exists: dirExists(r)})
	}
	return out
}

// featureDirsReport lists the candidates of a userdirs feature (icons, fonts).
func featureDirsReport(name string) []settingReport {
	f, _ := userdirs.FeatureByName(name)
	var out []settingReport
	for _, c := range userdirs.Current().Feature(f) {
		source := c.Source
		if c.Source == userdirs.SourceFeatureEnv {
			source = "env:" + f.EnvVar
		}
		out = append(out, settingReport{Value: c.Path, Source: source, Exists: c.Exists})
	}
	return out
}

// cacheRootReport is the one cache root: the render, template-preview,
// layout-preview and font-index caches live in subdirectories of it.
func cacheRootReport() settingReport {
	f, _ := userdirs.FeatureByName("cache")
	if c, ok := userdirs.WriteTarget(userdirs.Current().Feature(f)); ok {
		return settingReport{Value: c.Path, Source: c.Source, Exists: c.Exists}
	}
	return settingReport{Source: "unavailable"}
}

func toolsReport() []toolReport {
	out := make([]toolReport, 0, len(externalTools))
	for _, t := range externalTools {
		r := toolReport{Name: string(t), EnvVar: t.EnvVar()}
		path, err := tools.Find(t)
		if err == nil {
			r.Value, r.Exists, r.Source = path, true, toolSource(t, path)
		} else {
			r.Source = "not-found"
			var nf *tools.NotFoundError
			if errors.As(err, &nf) {
				r.Tried = nf.Tried
				if nf.Override != "" {
					r.Value, r.Source = nf.Override, "env:"+t.EnvVar()
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// toolSource says how a resolved tool was found.
func toolSource(t tools.Tool, path string) string {
	if v := os.Getenv(t.EnvVar()); v != "" {
		return "env:" + t.EnvVar()
	}
	if lookPathBase(path) {
		return "path"
	}
	return "well-known"
}

// lookPathBase reports whether path's directory is on PATH.
func lookPathBase(path string) bool {
	dir := filepath.Dir(path)
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d != "" && filepath.Clean(d) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

func toolProfileReport() settingReport {
	if v := os.Getenv(toolProfileEnv); v != "" {
		return settingReport{Value: v, Source: "env:" + toolProfileEnv, Exists: true}
	}
	return settingReport{Value: toolProfileDeckSpec, Source: "builtin", Exists: true}
}

func skillDirsReport() []settingReport {
	source := "os-default"
	if os.Getenv(skillDirEnv) != "" {
		source = "env:" + skillDirEnv
	}
	var out []settingReport
	for _, d := range skillCheckDirs() {
		out = append(out, settingReport{Value: d, Source: source, Exists: dirExists(d)})
	}
	return out
}

// deploymentAgentNotes reports where the operator's agent notes come from:
// the file JSON2PPTX_AGENT_NOTES_FILE names, else the config file's
// agent_notes block; Value lists the notes that are set.
func deploymentAgentNotes(cfg config.Config) settingReport {
	n := cfg.AgentNotes
	if n.IsZero() {
		return settingReport{Source: "none"}
	}
	var set []string
	for _, kv := range []struct{ key, text string }{
		{"instructions", n.Instructions}, {"plan_deck", n.PlanDeck},
		{"get_started", n.GetStarted}, {"skill", n.Skill},
	} {
		if kv.text != "" {
			set = append(set, kv.key)
		}
	}
	if p := strings.TrimSpace(os.Getenv(config.EnvAgentNotesFile)); p != "" {
		return settingReport{Value: strings.Join(set, ","), Source: "env:" + config.EnvAgentNotesFile, Exists: fileExists(p)}
	}
	return settingReport{Value: strings.Join(set, ","), Source: "file:" + cfg.File, Exists: true}
}

// deploymentWarnings turns settings that do not hold into structured warnings.
func deploymentWarnings(rep deploymentReport) []deploymentWarning {
	var out []deploymentWarning
	for i, d := range rep.TemplateDirs {
		if d.Source == "cwd" || d.Exists {
			continue
		}
		if configuredSource(d.Source) {
			out = append(out, deploymentWarning{
				Code: deploymentWarnTemplatesDirMissing, Path: "/template_dirs/" + strconv.Itoa(i),
				Message: "configured templates directory " + d.Value + " (" + d.Source + ") does not exist; templates in it are not offered",
			})
		}
	}
	if d := rep.DefaultTemplate; d.Value != "" && !d.Exists {
		out = append(out, deploymentWarning{
			Code: "DEFAULT_TEMPLATE_NOT_FOUND", Path: "/default_template",
			Message: "default template " + d.Value + " (" + d.Source + ") resolves in no templates directory",
		})
	}
	return out
}

// configuredSource reports whether an operator, not the OS layout, named it.
func configuredSource(source string) bool {
	return source == "flag" || strings.HasPrefix(source, "env:") || strings.HasPrefix(source, "file:")
}

// deploymentForWire is the report as get_capabilities embeds it: forward
// slashes and the home directory replaced by "~", so a response never carries
// a user name.
func deploymentForWire(templatesFlag string) *deploymentReport {
	home, _ := os.UserHomeDir()
	rep := slashDeploymentReport(buildDeploymentReport(templatesFlag), home)
	return &rep
}

// deploymentSummary is the one line get_started.runtime carries: the config
// file, the template directories and the default, enough to notice a typo.
// It is empty for an untouched install (no config file, no configured
// directory or default, bundled set offered, nothing missing): there is nothing
// to notice, and get_started stays inside its byte budget.
func deploymentSummary(rep *deploymentReport) string {
	configured, missing := 0, 0
	for _, d := range rep.TemplateDirs {
		if configuredSource(d.Source) {
			configured++
			if !d.Exists {
				missing++
			}
		}
	}
	if rep.ConfigFile.Value == "" && missing == 0 && rep.DefaultTemplate.Value == "" && rep.BundledTemplates.Included {
		return ""
	}
	s := "config " + sourceOr(rep.ConfigFile.Value, "none") + "; " + strconv.Itoa(configured) + " configured template dirs"
	if missing > 0 {
		s += " (" + strconv.Itoa(missing) + " missing)"
	}
	if !rep.BundledTemplates.Included {
		s += ", bundled hidden"
	}
	return s + "; default " + sourceOr(rep.DefaultTemplate.Value, "none") + " (get_capabilities.runtime.deployment)"
}
