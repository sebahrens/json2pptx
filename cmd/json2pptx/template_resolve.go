package main

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/templatesettings"
	"github.com/sebahrens/json2pptx/internal/userdirs"
	"github.com/sebahrens/json2pptx/templates"
)

// errTemplateNameNotFound marks a template name that resolves to no file. It
// states its own finding code, so a command that fails on it reports
// TEMPLATE_NOT_FOUND wherever the error was wrapped.
var errTemplateNameNotFound = cliCoded(diagnostics.CodeTemplateNotFound, "template name not found")

const (
	// envTemplatesDir is the environment variable for setting the templates directory.
	envTemplatesDir = "JSON2PPTX_TEMPLATES_DIR"

	// envTemplatesDirLegacy is the old environment variable name, checked as a fallback.
	envTemplatesDirLegacy = "MD2PPTX_TEMPLATES_DIR"

	// userTemplatesDir is the subdirectory under the user's home directory.
	userTemplatesDir = ".json2pptx/templates"
)

// userTemplateDirs are the resolver's template directories below the
// JSON2PPTX_TEMPLATES_DIR override (which callers handle first), in lookup
// order: JSON2PPTX_DATA_DIR / JSON2PPTX_HOME, the per-OS data directory
// (%LOCALAPPDATA%\json2pptx, ~/Library/Application Support/json2pptx,
// $XDG_DATA_HOME|~/.local/share/json2pptx) and the legacy ~/.json2pptx and
// ~/.md2pptx; an existing legacy directory outranks a per-OS one that is absent.
func userTemplateDirs() []string { return userTemplateDirsIn(userdirs.Current()) }

func userTemplateDirsIn(env userdirs.Env) []string {
	f, _ := userdirs.FeatureByName("templates")
	var dirs []string
	for _, c := range env.Feature(f) {
		if c.Source != userdirs.SourceFeatureEnv {
			dirs = append(dirs, c.Path)
		}
	}
	return dirs
}

// resolveTemplatesDir finds the primary templates directory. Search order:
//  1. the explicit directories, first existing one (explicitTemplateDirs):
//     --templates-dir, else $JSON2PPTX_TEMPLATES_DIR or templates.dirs of the
//     config file (OS path lists), else $MD2PPTX_TEMPLATES_DIR
//  2. the per-OS user data directory's templates/ (userTemplateDirs), then the
//     legacy ~/.json2pptx/templates/ and ~/.md2pptx/templates/
//  3. ./templates/ (current working directory)
//  4. Embedded templates (lowest priority, unless templates.include_bundled
//     is false)
//
// Returns the resolved path and whether it's using embedded templates.
// When using embedded templates, the returned path is empty. A resolved name
// searches every directory (templateDiskSearchDirs); this is the one a
// settings sidecar is written to and a message names.
func resolveTemplatesDir(flagValue string) (string, bool) {
	// 1. Explicitly configured: the first existing directory; when none
	// exists the first one is returned anyway so the caller can produce a
	// clear error message.
	if explicit := explicitTemplateDirs(flagValue); len(explicit) > 0 {
		for _, dir := range explicit {
			if dirExists(dir) {
				slog.Debug("templates dir: using configured directory", "path", dir)
				return dir, false
			}
		}
		slog.Warn("configured templates dir does not exist", "path", explicit[0])
		return explicit[0], false
	}

	// 3. The per-OS user data directory, then the legacy dotfiles
	// (userdirs "templates": see `json2pptx paths --kind templates`).
	for _, dir := range userTemplateDirs() {
		if dirExists(dir) {
			slog.Debug("templates dir: using user data directory", "path", dir)
			return dir, false
		}
	}

	// 5. Current working directory
	if dirExists("./templates") {
		abs, err := filepath.Abs("./templates")
		if err == nil {
			slog.Debug("templates dir: using ./templates", "path", abs)
			return abs, false
		}
		return "./templates", false
	}

	// 6. Embedded templates (always available)
	slog.Debug("templates dir: using embedded templates")
	return "", true
}

// templateNameExts are the package extensions a template NAME resolves to in a
// templates dir, in priority order: the same set --template-path accepts.
// Slide shows (.ppsx) and macro-enabled decks (.pptm) are refused in both
// places (go-slide-creator-2rn55).
var templateNameExts = []string{".pptx", ".potx", ".potm"}

// trimTemplateExt drops one trailing template package extension from a name.
func trimTemplateExt(name string) string {
	lower := strings.ToLower(name)
	for _, ext := range templateNameExts {
		if strings.HasSuffix(lower, ext) {
			return name[:len(name)-len(ext)]
		}
	}
	return name
}

// resolveTemplatePath finds a specific template file across all search locations.
// It searches directories in priority order and falls back to embedded templates.
// Returns the full path to the .pptx file and a cleanup function. The cleanup
// function removes any temporary file created for embedded templates; callers
// must call it when done with the template path. For non-embedded templates the
// cleanup function is a no-op.
//
// The flagTemplatesDir is the value from --templates-dir (may be empty or default).
func resolveTemplatePath(templateName, flagTemplatesDir string) (string, func(), error) {
	// Strip a template extension if user included it (e.g., "my-template.pptx" -> "my-template")
	templateName = trimTemplateExt(templateName)
	noop := func() {}
	if ext := strings.ToLower(filepath.Ext(templateName)); isRefusedTemplateExt(ext) {
		return "", noop, fmt.Errorf("template %q: %s", templateName, unsupportedTemplateExtMessage(ext))
	}

	// A template NAME is a bare file stem; it must never act as a path. Without
	// this check "../elsewhere/x" escaped every templates dir via filepath.Join,
	// sidestepping the base_dir guard template_path enforces
	// (go-slide-creator-s1uvj.18).
	if err := templatesettings.ValidateTemplateName(templateName); err != nil {
		return "", noop, fmt.Errorf("invalid template name: %v: %w", err, errTemplateNameNotFound)
	}
	if filepath.IsAbs(templateName) || filepath.VolumeName(templateName) != "" {
		return "", noop, fmt.Errorf("invalid template name %q: absolute paths are not template names: %w", templateName, errTemplateNameNotFound)
	}
	filename := templateName + ".pptx"

	candidates := templateDiskSearchDirs(flagTemplatesDir)

	// Search each candidate; .pptx wins over .potx / .potm of the same name.
	for _, dir := range candidates {
		for _, ext := range templateNameExts {
			path := filepath.Join(dir, templateName+ext)
			if fileExists(path) {
				abs, err := filepath.Abs(path)
				if err != nil {
					return path, noop, nil
				}
				return abs, noop, nil
			}
		}
	}

	// 5. Embedded templates
	if !bundledTemplatesIncluded() {
		return "", noop, fmt.Errorf("template %q not found in any search location (the bundled templates are hidden by templates.include_bundled): %w", templateName, errTemplateNameNotFound)
	}
	data, err := fs.ReadFile(templates.Embedded, filename)
	if err != nil {
		return "", noop, fmt.Errorf("template %q not found in any search location or embedded templates: %w", templateName, errTemplateNameNotFound)
	}

	// Extract to a temp file (PPTX libraries need a real file path). The
	// RANDOM PART GOES IN THE DIRECTORY NAME, not the file's: everything
	// downstream reads the template's identity off its base name, so a file
	// called json2pptx-template-356087472.pptx is a template called
	// "json2pptx-template-356087472" — which matched no embedded layout
	// preview, so a server started without --templates-dir returned no
	// layout_preview_png_path at all (go-slide-creator-qbks).
	tmpDir, err := os.MkdirTemp("", "json2pptx-template-*")
	if err != nil {
		return "", noop, fmt.Errorf("failed to create temp dir for embedded template: %w", err)
	}
	tmpPath := filepath.Join(tmpDir, filename)
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		os.RemoveAll(tmpDir)
		return "", noop, fmt.Errorf("failed to write embedded template to temp file: %w", err)
	}

	// A shipped template's metadata sidecar travels with it, so the loader
	// finds it beside the extracted file exactly as it does beside a template
	// on disk (go-slide-creator-mo6sm).
	if side, err := fs.ReadFile(templates.Embedded, templateName+template.MetadataSidecarSuffix); err == nil {
		if err := os.WriteFile(filepath.Join(tmpDir, templateName+template.MetadataSidecarSuffix), side, 0o600); err != nil {
			os.RemoveAll(tmpDir)
			return "", noop, fmt.Errorf("failed to write embedded template metadata: %w", err)
		}
	}

	slog.Debug("extracted embedded template to temp file",
		"template", templateName,
		"path", tmpPath,
	)

	cleanup := func() {
		if err := os.RemoveAll(tmpDir); err != nil && !os.IsNotExist(err) {
			slog.Warn("failed to remove temp template dir", "path", tmpDir, "err", err)
		}
	}

	return tmpPath, cleanup, nil
}

// listAvailableTemplates returns the names of all available templates
// (without .pptx extension), combining both disk and embedded templates.
func listAvailableTemplates(flagTemplatesDir string) []string {
	seen := make(map[string]bool)
	var names []string

	addFromDir := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() && isTemplatePackageExt(strings.ToLower(filepath.Ext(e.Name()))) && !strings.HasSuffix(strings.ToLower(e.Name()), stencil.PackSuffix) {
				name := trimTemplateExt(e.Name())
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
		}
	}

	// Every directory a name can resolve from, in priority order.
	for _, dir := range templateDiskSearchDirs(flagTemplatesDir) {
		addFromDir(dir)
	}

	// The embedded set comes last, unless the deployment hides it.
	if !bundledTemplatesIncluded() {
		return names
	}
	entries, err := fs.ReadDir(templates.Embedded, ".")
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".pptx") {
				name := strings.TrimSuffix(e.Name(), ".pptx")
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
		}
	}

	return names
}

// templateNotFoundError builds a descriptive error message when a template is not found.
// It lists available template names so the caller can correct typos.
func templateNotFoundError(templateName, flagTemplatesDir string) string {
	msg := fmt.Sprintf("template not found: %s", templateName)
	available := listAvailableTemplates(flagTemplatesDir)
	if match := closestTemplateName(templateName, available); match != "" {
		msg += fmt.Sprintf("; did you mean %q?", match)
	}
	if len(available) > 0 {
		msg += fmt.Sprintf("; available templates: [%s]", strings.Join(available, ", "))
	}
	return msg
}

// templateNotFound is templateNotFoundError as an error that states its code
// (TEMPLATE_NOT_FOUND), for a command that fails on it.
func templateNotFound(templateName, flagTemplatesDir string) error {
	return &cliCodedError{code: diagnostics.CodeTemplateNotFound, path: "/template",
		err: fmt.Errorf("%s", templateNotFoundError(templateName, flagTemplatesDir))}
}

// dirExists checks if a directory exists and is actually a directory.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// fileExists checks if a file exists and is a regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// templateDiskSearchDirs are the directories a template name resolves from,
// first hit wins: the explicitly configured ones in order (explicitTemplateDirs),
// then the per-OS user directories, so a personal directory adds to a company
// share instead of being replaced by it (go-slide-creator-ir0ms). Without
// explicit configuration the working directory's ./templates comes last.
func templateDiskSearchDirs(flag string) []string {
	explicit := explicitTemplateDirs(flag)
	dirs := append(explicit, userTemplateDirs()...)
	if len(explicit) == 0 {
		dirs = append(dirs, "./templates")
	}
	return dirs
}

// templateDirOf is the directory a template name resolves from on disk ("" when
// it is not a disk template): the sidecar settings file lives beside it.
func templateDirOf(name, flag string) string {
	name = trimTemplateExt(name)
	for _, dir := range templateDiskSearchDirs(flag) {
		for _, ext := range templateNameExts {
			if fileExists(filepath.Join(dir, name+ext)) {
				return dir
			}
		}
	}
	return ""
}
