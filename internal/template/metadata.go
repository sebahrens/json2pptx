package template

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// MetadataFilePath is the location of metadata JSON within the PPTX archive.
const MetadataFilePath = "ppt/go-slide-creator-metadata.json"

// MetadataParseError indicates a problem parsing template metadata.
type MetadataParseError struct {
	Path    string // Path within the PPTX archive
	Message string // Human-readable error message
	Cause   error  // Underlying error (if any)
}

func (e *MetadataParseError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("metadata parse error in %s: %s: %v", e.Path, e.Message, e.Cause)
	}
	return fmt.Sprintf("metadata parse error in %s: %s", e.Path, e.Message)
}

func (e *MetadataParseError) Unwrap() error {
	return e.Cause
}

// MetadataVersionError indicates an unsupported metadata version.
type MetadataVersionError struct {
	Version    string // The version found
	MinVersion string // Minimum supported version
	MaxVersion string // Maximum (current) supported version
}

func (e *MetadataVersionError) Error() string {
	return fmt.Sprintf("unsupported metadata version %s: supported range is %s to %s",
		e.Version, e.MinVersion, e.MaxVersion)
}

// ParseMetadata reads and parses template metadata from a PPTX reader.
// The embedded part and any sidecar (see metadata_sidecar.go) are merged, the
// sidecar winning. Returns nil (without error) if neither is present.
// Returns error if metadata is present but malformed or has unsupported version.
func ParseMetadata(reader *Reader) (*types.TemplateMetadata, error) {
	md, _, err := ParseMetadataSources(reader)
	return md, err
}

// ValidateMetadataVersion checks if a version string is supported.
// Empty version is treated as "1.0" (the minimum version).
func ValidateMetadataVersion(version string) error {
	// Empty version defaults to minimum
	if version == "" {
		return nil
	}

	// Parse version components
	current, err := parseVersion(version)
	if err != nil {
		return &MetadataParseError{
			Path:    MetadataFilePath,
			Message: fmt.Sprintf("invalid version format: %s", version),
			Cause:   err,
		}
	}

	minVersion, _ := parseVersion(types.MetadataVersionMin)
	maxVersion, _ := parseVersion(types.MetadataVersionCurrent)

	// Check if version is in supported range
	if compareVersions(current, minVersion) < 0 || compareVersions(current, maxVersion) > 0 {
		return &MetadataVersionError{
			Version:    version,
			MinVersion: types.MetadataVersionMin,
			MaxVersion: types.MetadataVersionCurrent,
		}
	}

	return nil
}

// versionParts holds parsed version components (major.minor).
type versionParts struct {
	major int
	minor int
}

// parseVersion parses a version string like "1.0" into components.
func parseVersion(version string) (versionParts, error) {
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		return versionParts{}, fmt.Errorf("version must be in format major.minor")
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return versionParts{}, fmt.Errorf("invalid major version: %s", parts[0])
	}

	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return versionParts{}, fmt.Errorf("invalid minor version: %s", parts[1])
	}

	return versionParts{major: major, minor: minor}, nil
}

// compareVersions compares two versions.
// Returns: -1 if a < b, 0 if a == b, 1 if a > b
func compareVersions(a, b versionParts) int {
	if a.major < b.major {
		return -1
	}
	if a.major > b.major {
		return 1
	}
	if a.minor < b.minor {
		return -1
	}
	if a.minor > b.minor {
		return 1
	}
	return 0
}

// ApplyMetadataHints merges metadata hints into layout analysis results.
// It updates MaxBullets and MaxChars (layout and body placeholders), adds the
// preferred_for tags, tags deprecated layouts, and attaches the full hint to
// LayoutMetadata.Hint for layout resolution and selection.
func ApplyMetadataHints(layouts []types.LayoutMetadata, metadata *types.TemplateMetadata) {
	if metadata == nil || metadata.LayoutHints == nil {
		return
	}

	for i := range layouts {
		hint, ok := lookupLayoutHint(metadata.LayoutHints, layouts[i])
		if !ok {
			continue
		}
		h := hint
		layouts[i].Hint = &h

		// Apply hint overrides
		if hint.MaxBullets > 0 {
			layouts[i].Capacity.MaxBullets = hint.MaxBullets
		}
		applyMaxChars(&layouts[i], hint)

		// Apply preferred content tags
		if len(hint.PreferredFor) > 0 {
			// Add preferred tags to layout tags
			for _, pref := range hint.PreferredFor {
				if !slices.Contains(layouts[i].Tags, pref) {
					layouts[i].Tags = append(layouts[i].Tags, pref)
				}
			}
		}

		// Mark deprecated layouts
		if hint.Deprecated {
			if !slices.Contains(layouts[i].Tags, "deprecated") {
				layouts[i].Tags = append(layouts[i].Tags, "deprecated")
			}
		}
	}
}

// normalizeHintName folds case and whitespace so a layout_hints key matches a
// display name such as "Four Content Matrix " written without the trailing space.
func normalizeHintName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// lookupLayoutHint finds the layout_hints entry for a layout: its slideLayoutN
// ID, then its exact display name, then the display name ignoring case and
// whitespace.
func lookupLayoutHint(hints map[string]types.LayoutHint, l types.LayoutMetadata) (types.LayoutHint, bool) {
	if h, ok := hints[l.ID]; ok {
		return h, true
	}
	if l.Name == "" {
		return types.LayoutHint{}, false
	}
	if h, ok := hints[l.Name]; ok {
		return h, true
	}
	want := normalizeHintName(l.Name)
	keys := make([]string, 0, len(hints))
	for k := range hints {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if normalizeHintName(k) == want {
			return hints[k], true
		}
	}
	return types.LayoutHint{}, false
}

// applyMaxChars applies the max_chars hint: the layout-level value is the body
// text budget of the whole layout, split across its body and content
// placeholders in proportion to their computed capacity; a slot's own max_chars
// then overrides its placeholder.
func applyMaxChars(l *types.LayoutMetadata, hint types.LayoutHint) {
	if hint.MaxChars > 0 {
		l.Capacity.MaxChars = hint.MaxChars
		var bodies []int
		total := 0
		for i, ph := range l.Placeholders {
			if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
				bodies = append(bodies, i)
				total += ph.MaxChars
			}
		}
		for _, i := range bodies {
			share := hint.MaxChars / len(bodies)
			if total > 0 {
				share = hint.MaxChars * l.Placeholders[i].MaxChars / total
			}
			l.Placeholders[i].MaxChars = max(share, 1)
		}
	}
	for _, slot := range hint.Slots {
		if slot.MaxChars <= 0 {
			continue
		}
		for i := range l.Placeholders {
			if l.Placeholders[i].Index == slot.Idx {
				l.Placeholders[i].MaxChars = slot.MaxChars
			}
		}
	}
}

// ValidationResult contains the outcome of template validation.
type ValidationResult struct {
	// Valid indicates whether the template passed validation.
	// In soft mode, this is true even if there are warnings.
	// In strict mode, this is false if there are any errors or warnings.
	Valid bool

	// Errors are critical issues that always fail validation.
	Errors []string

	// Warnings are issues that fail validation only in strict mode.
	Warnings []string

	// Diagnostics is the structured, coded form of every entry in Errors and
	// Warnings, in the same order. Callers that emit a diagnostics.FindingEnvelope
	// (e.g. the validate-template subcommand) consume this; the flat Errors and
	// Warnings string slices are retained for human-readable callers.
	Diagnostics []diagnostics.Diagnostic

	// Metadata is the parsed metadata (nil if parsing failed).
	Metadata *types.TemplateMetadata
	// MetadataSources lists the documents merged into Metadata (embedded part,
	// sidecars); set only when a sidecar contributed, so a template without
	// one reports exactly what it always did.
	MetadataSources []MetadataSource `json:"metadata_sources,omitempty"`
}

// addError records a critical issue, appending the human-readable message to
// Errors and a coded diagnostics.Diagnostic to Diagnostics.
func (vr *ValidationResult) addError(code, message string) {
	vr.Errors = append(vr.Errors, message)
	vr.Diagnostics = append(vr.Diagnostics, diagnostics.Diagnostic{
		Code:     code,
		Message:  message,
		Severity: diagnostics.SeverityError,
	})
}

// addWarning records a non-critical issue, appending the human-readable message
// to Warnings and a coded diagnostics.Diagnostic to Diagnostics.
func (vr *ValidationResult) addWarning(code, message string) {
	vr.Warnings = append(vr.Warnings, message)
	vr.Diagnostics = append(vr.Diagnostics, diagnostics.Diagnostic{
		Code:     code,
		Message:  message,
		Severity: diagnostics.SeverityWarning,
	})
}

// HasIssues returns true if there are any errors or warnings.
func (vr *ValidationResult) HasIssues() bool {
	return len(vr.Errors) > 0 || len(vr.Warnings) > 0
}

// AllIssues returns a combined list of all errors and warnings.
func (vr *ValidationResult) AllIssues() []string {
	result := make([]string, 0, len(vr.Errors)+len(vr.Warnings))
	result = append(result, vr.Errors...)
	result = append(result, vr.Warnings...)
	return result
}

// ValidateTemplateMetadata validates template metadata with the specified mode.
// In soft mode, metadata errors result in warnings (and nil metadata) but validation passes.
// In strict mode, any metadata errors cause validation to fail.
//
// Parameters:
//   - reader: The template reader to validate
//   - strictMode: If true, warnings become errors
//
// Returns a ValidationResult containing the validation outcome.
func ValidateTemplateMetadata(reader *Reader, strictMode bool) *ValidationResult {
	result := &ValidationResult{
		Valid:    true,
		Errors:   make([]string, 0),
		Warnings: make([]string, 0),
	}

	// Attempt to parse metadata
	metadata, sources, err := ParseMetadataSources(reader)
	if hasSidecarSource(sources) {
		result.MetadataSources = sources
	}
	if err != nil {
		// Classify the error as warning or error based on type
		switch e := err.(type) {
		case *MetadataParseError:
			// Parse errors are warnings in soft mode, errors in strict mode
			result.addWarning(diagnostics.CodeTemplateMetadataParse, e.Error())
		case *MetadataVersionError:
			// Version errors are warnings in soft mode, errors in strict mode
			result.addWarning(diagnostics.CodeTemplateMetadataVersion, e.Error())
		default:
			// Unknown errors are always errors
			result.addError(diagnostics.CodeTemplateError, err.Error())
		}
	} else {
		result.Metadata = metadata
	}

	// Validate required fields if metadata exists
	if metadata != nil {
		validateRequiredFields(metadata, result)
		if af := metadata.AccentFill; af != "" && af != types.AccentFillBrandExact {
			result.addWarning(diagnostics.CodeTemplateMetadataParse, fmt.Sprintf("accent_fill %q is not recognised; the only value is %q (empty keeps the default shade-first rule)", af, types.AccentFillBrandExact))
		}
		// Layout-aware checks (stale keys, aliases, slots, variants) need the
		// parsed layouts; only templates that declare hints pay for the parse.
		if len(metadata.LayoutHints) > 0 {
			if layouts, lerr := ParseLayouts(reader); lerr == nil {
				validateLayoutHintsAgainstLayouts(metadata, layouts, result)
			}
		}
	}

	// Determine final validity based on mode
	if len(result.Errors) > 0 {
		result.Valid = false
	} else if strictMode && len(result.Warnings) > 0 {
		result.Valid = false
	}

	return result
}

// validateRequiredFields checks for missing or invalid required fields.
func validateRequiredFields(metadata *types.TemplateMetadata, result *ValidationResult) {
	// Version validation is already done in ParseMetadata
	// Additional field validations can be added here

	// Grid values outside the accepted range are ignored by the engine
	// (TemplateGrid.Sanitized); say so rather than dropping them silently.
	for _, problem := range metadata.Grid.Problems() {
		result.addWarning(diagnostics.CodeTemplateGridInvalid, problem+" (ignored; the engine default applies)")
	}

	// agent_notes past its limit is cut by the engine; say so here.
	if n := len(strings.TrimSpace(metadata.AgentNotes)); n > types.MaxAgentNotesBytes {
		result.addWarning(diagnostics.CodeTemplateMetadataParse,
			fmt.Sprintf("agent_notes is %d bytes, over the %d-byte limit (cut there)", n, types.MaxAgentNotesBytes))
	}

	// Validate aspect ratio format if provided
	if metadata.AspectRatio != "" {
		if !isValidAspectRatio(metadata.AspectRatio) {
			result.addWarning(diagnostics.CodeTemplateAspectRatioInvalid,
				fmt.Sprintf("invalid aspect ratio format: %s (expected format like '16:9')", metadata.AspectRatio))
		}
	}

	// Layout-independent hint checks; validateLayoutHintsAgainstLayouts covers
	// the checks that need the template's layouts.
	if metadata.LayoutHints != nil {
		for key, hint := range metadata.LayoutHints {
			if key == "" {
				result.addWarning(diagnostics.CodeTemplateLayoutHintInvalid, "layout hint with empty key")
				continue
			}
			if hint.MaxBullets < 0 {
				result.addWarning(diagnostics.CodeTemplateLayoutHintInvalid,
					fmt.Sprintf("layout %q has invalid max_bullets: %d (must be non-negative)", key, hint.MaxBullets))
			}
			if hint.MaxChars < 0 {
				result.addWarning(diagnostics.CodeTemplateLayoutHintInvalid,
					fmt.Sprintf("layout %q has invalid max_chars: %d (must be non-negative)", key, hint.MaxChars))
			}
		}
	}
}

// isValidAspectRatio checks if a string is a valid aspect ratio (e.g., "16:9", "4:3").
func isValidAspectRatio(ratio string) bool {
	parts := strings.Split(ratio, ":")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}
