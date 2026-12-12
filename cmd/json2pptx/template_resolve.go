package main

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/templatesettings"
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

	// userTemplatesDirLegacy is the old subdirectory name, checked as a fallback.
	userTemplatesDirLegacy = ".md2pptx/templates"
)

// localAppDataTemplatesDir returns the Windows-conventional templates directory
// (%LOCALAPPDATA%\json2pptx\templates). It returns "" when not running on Windows
// or when LOCALAPPDATA is unset.
func localAppDataTemplatesDir() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return ""
	}
	return filepath.Join(localAppData, "json2pptx", "templates")
}

// resolveTemplatesDir finds the best templates directory based on priority.
// Search order:
//  1. flagValue (explicit --templates-dir flag, if non-empty and not the default)
//  2. $JSON2PPTX_TEMPLATES_DIR environment variable (falls back to $MD2PPTX_TEMPLATES_DIR)
//  3. %LOCALAPPDATA%\json2pptx\templates\ (Windows only, preferred over the home dotfile)
//  4. ~/.json2pptx/templates/ (falls back to ~/.md2pptx/templates/)
//  5. ./templates/ (current working directory)
//  6. Embedded templates (lowest priority, always available)
//
// Returns the resolved path and whether it's using embedded templates.
// When using embedded templates, the returned path is empty.
func resolveTemplatesDir(flagValue string) (string, bool) {
	// 1. Explicit flag value (only if user actually set it, not the default)
	if flagValue != "" && flagValue != "./templates" {
		if dirExists(flagValue) {
			slog.Debug("templates dir: using --templates-dir flag", "path", flagValue)
			return flagValue, false
		}
		// If explicitly specified but doesn't exist, still return it
		// so the caller can produce a clear error message.
		slog.Warn("templates dir from flag does not exist", "path", flagValue)
		return flagValue, false
	}

	// 2. Environment variable (new name first, then legacy fallback)
	for _, envName := range []string{envTemplatesDir, envTemplatesDirLegacy} {
		if envDir := os.Getenv(envName); envDir != "" {
			if dirExists(envDir) {
				slog.Debug("templates dir: using env var", "var", envName, "path", envDir)
				return envDir, false
			}
			slog.Warn("templates dir from env var does not exist", "var", envName, "path", envDir)
			return envDir, false
		}
	}

	// 3. Windows %LOCALAPPDATA%\json2pptx\templates (preferred over the home dotfile on Windows)
	if winDir := localAppDataTemplatesDir(); winDir != "" && dirExists(winDir) {
		slog.Debug("templates dir: using LOCALAPPDATA", "path", winDir)
		return winDir, false
	}

	// 4. User home directory (new name first, then legacy fallback)
	if home, err := os.UserHomeDir(); err == nil {
		for _, subdir := range []string{userTemplatesDir, userTemplatesDirLegacy} {
			homeDir := filepath.Join(home, subdir)
			if dirExists(homeDir) {
				slog.Debug("templates dir: using home directory", "path", homeDir)
				return homeDir, false
			}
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

	// Search disk directories in priority order
	dir, embedded := resolveTemplatesDir(flagTemplatesDir)
	if !embedded {
		addFromDir(dir)
	}

	// Always add embedded templates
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

// Explicit configuration selects one disk source. Unconfigured discovery keeps
// searching standard locations when a directory lacks the requested file.
func templateDiskSearchDirs(flag string) []string {
	if flag != "" && flag != "./templates" {
		return []string{flag}
	}
	for _, name := range []string{envTemplatesDir, envTemplatesDirLegacy} {
		if dir := os.Getenv(name); dir != "" {
			return []string{dir}
		}
	}
	var dirs []string
	if dir := localAppDataTemplatesDir(); dir != "" {
		dirs = append(dirs, dir)
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, userTemplatesDir), filepath.Join(home, userTemplatesDirLegacy))
	}
	return append(dirs, "./templates")
}
