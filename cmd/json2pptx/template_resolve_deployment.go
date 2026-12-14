package main

import (
	"flag"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/config"
)

// The deployment is what the operator configured for templates: a path list of
// directories (templates.dirs / JSON2PPTX_TEMPLATES_DIR / --templates-dir), a
// default template and whether the embedded set is offered. Every command
// reads it through deploymentTemplates, so `templates`, `skill-info`,
// `semantic render` and the MCP server cannot disagree about it
// (go-slide-creator-jljm2).

var deploymentState struct {
	mu           sync.Mutex
	configPath   string // --config of generate / mcp / serve ("" = discover)
	defaultName  string // --default-template, outranks env and file
	templatesDir string // the --templates-dir value the running command resolved
}

// setDeploymentConfigPath records the --config the three commands that declare
// the flag themselves were started with, for code that loads the config later.
func setDeploymentConfigPath(path string) {
	deploymentState.mu.Lock()
	deploymentState.configPath = path
	deploymentState.mu.Unlock()
}

// setDeploymentDefaultTemplate records --default-template.
func setDeploymentDefaultTemplate(name string) {
	deploymentState.mu.Lock()
	deploymentState.defaultName = strings.TrimSpace(name)
	deploymentState.mu.Unlock()
}

// deploymentConfig loads the configuration in effect: --config when one of
// generate / mcp / serve was given it, else discovery. A config that cannot be
// read leaves the built-in defaults and says so once.
func deploymentConfig() config.Config {
	deploymentState.mu.Lock()
	path := deploymentState.configPath
	deploymentState.mu.Unlock()
	cfg, err := config.Load(path)
	if err != nil {
		slogOnce("config: ignoring unreadable config file: "+err.Error(), path)
		return config.DefaultConfig()
	}
	return cfg
}

// deploymentTemplates is the templates section of deploymentConfig, with the
// --default-template flag applied.
func deploymentTemplates() config.TemplatesConfig {
	cfg := deploymentConfig()
	deploymentState.mu.Lock()
	if deploymentState.defaultName != "" {
		cfg.Templates.Default = deploymentState.defaultName
	}
	deploymentState.mu.Unlock()
	return cfg.Templates
}

// bundledTemplatesIncluded reports whether the embedded template set is offered.
func bundledTemplatesIncluded() bool {
	t := deploymentTemplates()
	return t.BundledIncluded()
}

var loggedOnce sync.Map

func slogOnce(msg, key string) {
	if _, dup := loggedOnce.LoadOrStore(msg+"\x00"+key, true); !dup {
		slog.Warn(msg)
	}
}

// explicitTemplateDirs are the directories the operator named, in search
// order: the --templates-dir value(s) (flagValue), else JSON2PPTX_TEMPLATES_DIR
// or templates.dirs / templates.dir of the config file (config.Load folds them
// into Templates.Dir), else the legacy MD2PPTX_TEMPLATES_DIR. Nil means
// nothing was configured. "./templates" is the flag default and counts as
// unset.
func explicitTemplateDirs(flagValue string) []string {
	if flagValue != "" && flagValue != config.DefaultTemplatesDir {
		return config.SplitDirList(flagValue)
	}
	if dir := deploymentTemplates().Dir; dir != "" && dir != config.DefaultTemplatesDir {
		return config.SplitDirList(dir)
	}
	return config.SplitDirList(os.Getenv(envTemplatesDirLegacy))
}

// pathListFlag is a flag.Value that may be given more than once: each use adds
// a directory to the search list. The pointer it fills holds the OS path list
// (":" or ";" separated), which is also what one use may pass directly.
type pathListFlag struct {
	p    *string
	seen bool
}

func (f *pathListFlag) String() string {
	if f == nil || f.p == nil {
		return ""
	}
	return *f.p
}

func (f *pathListFlag) Set(v string) error {
	if !f.seen {
		*f.p, f.seen = v, true
	} else {
		*f.p += string(os.PathListSeparator) + v
	}
	// Code with no handle on the flag (recipes, default-template choice) reads
	// the directories the command was started with from the deployment.
	setDeploymentTemplatesDir(*f.p)
	return nil
}

// repeatablePathFlag declares the -templates-dir flag on fs as a repeatable path-list flag.
func repeatablePathFlag(fs *flag.FlagSet, def, usage string) *string {
	p := new(string)
	*p = def
	fs.Var(&pathListFlag{p: p}, "templates-dir", usage)
	return p
}
