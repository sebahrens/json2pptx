package main

import (
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/templates"
)

// restoreDeploymentState puts the process-level deployment state (--config,
// --default-template, --templates-dir) back after the test. loadRunConfig and
// the commands that parse those flags write it, and get_started reports a
// non-default deployment, so a test that leaves it set changes the size and
// text of every later get_started response in the same process.
func restoreDeploymentState(t *testing.T) {
	t.Helper()
	deploymentState.mu.Lock()
	configPath, defaultName, templatesDir := deploymentState.configPath, deploymentState.defaultName, deploymentState.templatesDir
	deploymentState.mu.Unlock()
	t.Cleanup(func() {
		setDeploymentConfigPath(configPath)
		setDeploymentDefaultTemplate(defaultName)
		setDeploymentTemplatesDir(templatesDir)
	})
}

// deploymentEnv isolates a test from the machine's directories, config and
// templates variables, and resets the process-level deployment state the
// command flags write to.
func deploymentEnv(t *testing.T) testutil.UserDirs {
	t.Helper()
	d := testutil.IsolateUserDirs(t)
	for _, k := range []string{"JSON2PPTX_TEMPLATES_DIR", "MD2PPTX_TEMPLATES_DIR", "TEMPLATES_DIR", "JSON2PPTX_DEFAULT_TEMPLATE", "JSON2PPTX_BUNDLED_TEMPLATES", "JSON2PPTX_CONFIG"} {
		t.Setenv(k, "")
	}
	reset := func() {
		setDeploymentConfigPath("")
		setDeploymentDefaultTemplate("")
		setDeploymentTemplatesDir("")
	}
	reset()
	t.Cleanup(reset)
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(t.TempDir()); err != nil { // no ./templates
		t.Fatal(err)
	}
	return d
}

// templateDir writes one template file per name (a copy of a bundled template).
func templateDir(t *testing.T, names ...string) string {
	t.Helper()
	data, err := fs.ReadFile(templates.Embedded, "midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n+".pptx"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func hasName(list []string, name string) bool {
	for _, n := range list {
		if n == name {
			return true
		}
	}
	return false
}

// J2P-017: a company share and a personal directory are searched together,
// first hit wins, and the per-OS user directory still adds to them.
func TestTemplateDirsLayer(t *testing.T) {
	d := deploymentEnv(t)
	shared := templateDir(t, "brand", "shared")
	personal := templateDir(t, "mine", "shared")
	userDir := filepath.Join(d.Home, ".json2pptx", "templates")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := fs.ReadFile(templates.Embedded, "midnight-blue.pptx")
	if err := os.WriteFile(filepath.Join(userDir, "homeonly.pptx"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", shared+string(os.PathListSeparator)+personal)

	names := listAvailableTemplates("")
	for _, want := range []string{"brand", "mine", "homeonly", "midnight-blue"} {
		if !hasName(names, want) {
			t.Errorf("listAvailableTemplates lacks %q: %v", want, names)
		}
	}
	path, cleanup, err := resolveTemplatePath("shared", "")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if filepath.Dir(path) != shared {
		t.Errorf("shared resolved from %s, want the first directory %s", filepath.Dir(path), shared)
	}
	if got := templateDirOf("mine", ""); got != personal {
		t.Errorf("templateDirOf(mine) = %q, want %q (sidecar settings sit next to the file that resolved)", got, personal)
	}
	if _, c, err := resolveTemplatePath("homeonly", ""); err != nil {
		t.Errorf("a user-directory template is no longer reachable beside an explicit list: %v", err)
	} else {
		c()
	}
}

// The repeatable flag and one OS path list mean the same thing.
func TestTemplatesDirFlagRepeats(t *testing.T) {
	deploymentEnv(t)
	a, b := templateDir(t, "one"), templateDir(t, "two")
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	dir := templatesDirFlag(fs)
	if err := fs.Parse([]string{"--templates-dir", a, "--templates-dir", b}); err != nil {
		t.Fatal(err)
	}
	if *dir != a+string(os.PathListSeparator)+b {
		t.Fatalf("flag value = %q", *dir)
	}
	names := listAvailableTemplates(*dir)
	if !hasName(names, "one") || !hasName(names, "two") {
		t.Errorf("both directories must be searched: %v", names)
	}
}

// J2P-017: include_bundled false removes the embedded set from listings,
// lookups and error suggestions.
func TestBundledTemplatesCanBeHidden(t *testing.T) {
	deploymentEnv(t)
	td := templateDir(t, "corp")
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", td)
	t.Setenv("JSON2PPTX_BUNDLED_TEMPLATES", "0")

	names := listAvailableTemplates("")
	if len(names) != 1 || names[0] != "corp" {
		t.Errorf("listAvailableTemplates = %v, want only [corp]", names)
	}
	if _, _, err := resolveTemplatePath("midnight-blue", ""); err == nil {
		t.Error("a bundled template resolved although the bundled set is hidden")
	}
	if msg := templateNotFoundError("nope", ""); strings.Contains(msg, "midnight-blue") {
		t.Errorf("the error suggests a hidden template: %s", msg)
	}
	if templateNameAvailable("midnight-blue", "") {
		t.Error("midnight-blue reported available")
	}
	t.Setenv("JSON2PPTX_BUNDLED_TEMPLATES", "")
	if !hasName(listAvailableTemplates(""), "midnight-blue") {
		t.Error("default behaviour changed: the bundled set must be offered")
	}
}

// J2P-055: the unprefixed name never outranks the prefixed one, and the
// `templates` listing (default flag, no config load of its own) sees both.
func TestUnprefixedTemplatesDirDoesNotOutrank(t *testing.T) {
	deploymentEnv(t)
	td, empty := templateDir(t, "corp"), templateDir(t)
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", td)
	t.Setenv("TEMPLATES_DIR", empty)
	if _, c, err := resolveTemplatePath("corp", ""); err != nil {
		t.Errorf("TEMPLATES_DIR outranked JSON2PPTX_TEMPLATES_DIR: %v", err)
	} else {
		c()
	}

	t.Setenv("JSON2PPTX_TEMPLATES_DIR", "")
	t.Setenv("TEMPLATES_DIR", td)
	if !hasName(listAvailableTemplates("./templates"), "corp") {
		t.Error("the templates command (default --templates-dir) ignored TEMPLATES_DIR")
	}
}

// J2P-011: configured default > archetype default; an archetype default this
// install cannot resolve is skipped; with nothing configured nothing changed.
func TestConfiguredDefaultTemplate(t *testing.T) {
	deploymentEnv(t)
	spec := func(arch semantic.Archetype) *semantic.DeckSpec {
		return &semantic.DeckSpec{Meta: semantic.DeckMeta{Archetype: arch}}
	}
	if got := semantic.Normalize(spec(semantic.ArchetypeQBR)).ArchetypeTemplate; got != "midnight-blue" {
		t.Fatalf("unconfigured: archetype default = %q, want midnight-blue", got)
	}
	if got := semantic.Normalize(spec("")).ArchetypeTemplate; got != "" {
		t.Fatalf("unconfigured, no archetype: default = %q, want none", got)
	}

	td := templateDir(t, "corp")
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", td)
	t.Setenv("JSON2PPTX_DEFAULT_TEMPLATE", "corp")
	for _, arch := range []semantic.Archetype{semantic.ArchetypeQBR, semantic.ArchetypeSalesPitch, ""} {
		if got := semantic.Normalize(spec(arch)).ArchetypeTemplate; got != "corp" {
			t.Errorf("archetype %q: default = %q, want the configured corp", arch, got)
		}
	}
	if got := semantic.DefaultTemplateFor(semantic.ArchetypeQBR); got != "corp" {
		t.Errorf("list_deck_archetypes would report %q, want corp", got)
	}

	// --default-template outranks the environment.
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	defaultTemplateFlag(fs)
	if err := fs.Parse([]string{"--default-template", "flagged"}); err != nil {
		t.Fatal(err)
	}
	if got := semantic.DefaultTemplateFor(""); got != "flagged" {
		t.Errorf("--default-template: %q, want flagged", got)
	}
	setDeploymentDefaultTemplate("")

	// Without a configured default, an archetype template the install lacks is skipped.
	t.Setenv("JSON2PPTX_DEFAULT_TEMPLATE", "")
	t.Setenv("JSON2PPTX_BUNDLED_TEMPLATES", "0")
	if got := semantic.Normalize(spec(semantic.ArchetypeQBR)).ArchetypeTemplate; got != "" {
		t.Errorf("hidden bundled set: archetype default = %q, want it skipped", got)
	}
}

// J2P-011: recipes and make_deck name the configured default, else
// midnight-blue, else the first available template.
func TestRecipeTemplateFollowsDeployment(t *testing.T) {
	deploymentEnv(t)
	if got := recipeTemplate(); got != "midnight-blue" {
		t.Fatalf("unconfigured recipe template = %q", got)
	}
	td := templateDir(t, "zeta", "alpha")
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", td)
	t.Setenv("JSON2PPTX_BUNDLED_TEMPLATES", "0")
	if got := defaultTemplateName(""); got != "alpha" {
		t.Errorf("first available = %q, want alpha", got)
	}
	t.Setenv("JSON2PPTX_DEFAULT_TEMPLATE", "zeta")
	if got := defaultTemplateName(""); got != "zeta" {
		t.Errorf("configured default = %q, want zeta", got)
	}
}

// J2P-056: the report names each setting's source and a configured directory
// that does not exist becomes a structured warning.
func TestDeploymentReport(t *testing.T) {
	d := deploymentEnv(t)
	td := templateDir(t, "corp")
	missing := filepath.Join(d.Home, "typo")
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", td+string(os.PathListSeparator)+missing)
	t.Setenv("JSON2PPTX_DEFAULT_TEMPLATE", "corp")

	rep := buildDeploymentReport("")
	if len(rep.TemplateDirs) < 2 || rep.TemplateDirs[0].Value != td || !rep.TemplateDirs[0].Exists ||
		rep.TemplateDirs[0].Source != "env:JSON2PPTX_TEMPLATES_DIR" || rep.TemplateDirs[1].Exists {
		t.Fatalf("template dirs = %+v", rep.TemplateDirs)
	}
	if rep.DefaultTemplate.Value != "corp" || !rep.DefaultTemplate.Exists || rep.DefaultTemplate.Source != "env:JSON2PPTX_DEFAULT_TEMPLATE" {
		t.Errorf("default template = %+v", rep.DefaultTemplate)
	}
	if rep.ConfigFile.Source != "builtin" || rep.AgentNotes.Source != "none" {
		t.Errorf("config file = %+v, agent notes = %+v", rep.ConfigFile, rep.AgentNotes)
	}
	found := false
	for _, w := range rep.Warnings {
		if w.Code == deploymentWarnTemplatesDirMissing && strings.Contains(w.Message, "typo") {
			found = true
		}
	}
	if !found {
		t.Errorf("no TEMPLATES_DIR_MISSING warning: %+v", rep.Warnings)
	}

	wire := slashDeploymentReport(rep, d.Home)
	raw, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), filepath.ToSlash(d.Home)) {
		t.Errorf("the wire report leaks the home directory: %s", raw)
	}
	if !strings.Contains(string(raw), "~/typo") {
		t.Errorf("home not masked as ~: %s", raw)
	}
	if line := deploymentSummary(&wire); !strings.Contains(line, "1 missing") || !strings.Contains(line, "default corp") {
		t.Errorf("summary = %q", line)
	}
}

func TestDeploymentSummaryQuietWhenUntouched(t *testing.T) {
	deploymentEnv(t)
	rep := buildDeploymentReport("")
	if s := deploymentSummary(&rep); s != "" {
		t.Errorf("an untouched install says %q", s)
	}
}

// get_capabilities carries the report only when the section is requested.
func TestCapabilitiesDeploymentSection(t *testing.T) {
	deploymentEnv(t)
	td := templateDir(t, "corp")
	t.Setenv("JSON2PPTX_TEMPLATES_DIR", td)
	resp, _ := capabilitiesFor(t, map[string]any{"sections": []any{"deployment"}})
	if resp.Deployment == nil || len(resp.Deployment.TemplateDirs) == 0 {
		t.Fatalf("deployment section missing: %+v", resp.Deployment)
	}
	if def, _ := capabilitiesFor(t, map[string]any{}); def.Deployment != nil {
		t.Error("the default projection carries deployment")
	}
}

// A test that loads a --config must not leave it behind: get_started appends a
// "deployment" line while the process runs on a non-default deployment, which
// made TestGetStartedDefaultIsSmallerThanVerbose and
// TestDefaultProfileResponsesNameOnlyReachableTools fail in a full run only.
func TestConfigLoadingTestsLeaveNoDeploymentStateBehind(t *testing.T) {
	deploymentEnv(t)
	polluters := map[string]func(*testing.T){
		"TestRunJSONMode_InvalidConfig":                    TestRunJSONMode_InvalidConfig,
		"TestLoadRunConfig_ConfigNotOverwrittenByDefaults": TestLoadRunConfig_ConfigNotOverwrittenByDefaults,
		"TestLoadRunConfig_ExplicitFlagWins":               TestLoadRunConfig_ExplicitFlagWins,
		"TestLoadRunConfig_EnvOverridesConfigFile":         TestLoadRunConfig_EnvOverridesConfigFile,
		"TestLoadRunConfig_EnvAppliesWithoutConfigFile":    TestLoadRunConfig_EnvAppliesWithoutConfigFile,
		"TestSemanticConfigLoadSeesUserConfig":             TestSemanticConfigLoadSeesUserConfig,
	}
	for name, run := range polluters {
		t.Run(name, run)
		deploymentState.mu.Lock()
		leaked := deploymentState.configPath
		deploymentState.mu.Unlock()
		if leaked != "" {
			t.Errorf("%s left --config %q set for the tests after it", name, leaked)
		}
	}
}
