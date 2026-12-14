package config

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/userdirs"
	"github.com/sebahrens/json2pptx/svggen/safeyaml"
)

// EnvAgentNotesFile names a YAML file holding the agent_notes keys; it replaces
// the config file's agent_notes block when set.
const EnvAgentNotesFile = "JSON2PPTX_AGENT_NOTES_FILE"

// SkillOverlayFileName is the overlay `skill install` looks for in the config
// directories when neither --overlay nor agent_notes.skill is given.
const SkillOverlayFileName = "skill-overlay.md"

// Byte caps for deployment-supplied agent text: the MCP surfaces are budgeted,
// the skill overlay rides in a file that is read once at install.
const (
	MaxAgentNoteBytes  = 600
	MaxSkillNoteBytes  = 2048
	maxNoteSourceBytes = 64 * 1024
	filePrefix         = "file:"
)

// AgentNotesConfig is the deployment's text channel to agents (J2P-018). Every
// text field is an inline string or "file:<path>" (relative to the file that
// holds the key); the engine treats the text as opaque. All empty by default,
// so a stock install sends nothing extra.
type AgentNotesConfig struct {
	// Instructions is appended to the MCP initialize instructions.
	Instructions string `yaml:"instructions"`
	// InstructionsFirst puts Instructions before the quality workflow as a
	// step 0 instead of after it.
	InstructionsFirst bool `yaml:"instructions_first"`
	// PlanDeck is appended to the plan_deck tool description.
	PlanDeck string `yaml:"plan_deck"`
	// GetStarted is prepended to the get_started notes.
	GetStarted string `yaml:"get_started"`
	// Skill is appended to the installed generate-deck skill by `skill install`.
	Skill string `yaml:"skill"`
}

// IsZero reports whether no note is set.
func (n AgentNotesConfig) IsZero() bool {
	return n.Instructions == "" && n.PlanDeck == "" && n.GetStarted == "" && n.Skill == ""
}

// applyAgentNotes settles cfg.AgentNotes: the file named by
// JSON2PPTX_AGENT_NOTES_FILE replaces the config file's block, then every
// "file:" reference is read and every note is capped.
func applyAgentNotes(cfg *Config, configDir string) {
	notes, base := cfg.AgentNotes, configDir
	if v := strings.TrimSpace(os.Getenv(EnvAgentNotesFile)); v != "" {
		p, ok := ExpandPath(v, "")
		if !ok {
			slog.Warn("agent notes: ignoring unusable "+EnvAgentNotesFile, "value", v)
		} else if fileNotes, err := readAgentNotesFile(p); err != nil {
			slog.Warn("agent notes: cannot read "+EnvAgentNotesFile, "path", p, "error", err)
		} else {
			notes, base = fileNotes, filepath.Dir(p)
		}
	}
	cfg.AgentNotes = resolveAgentNotes(notes, base)
}

func readAgentNotesFile(path string) (AgentNotesConfig, error) {
	var n AgentNotesConfig
	data, err := readCapped(path)
	if err != nil {
		return n, err
	}
	return n, safeyaml.Unmarshal(data, &n)
}

// readCapped reads at most maxNoteSourceBytes of path.
func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a path the operator configured
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, maxNoteSourceBytes))
}

func resolveAgentNotes(n AgentNotesConfig, baseDir string) AgentNotesConfig {
	n.Instructions = resolveNote("instructions", n.Instructions, baseDir, MaxAgentNoteBytes)
	n.PlanDeck = resolveNote("plan_deck", n.PlanDeck, baseDir, MaxAgentNoteBytes)
	n.GetStarted = resolveNote("get_started", n.GetStarted, baseDir, MaxAgentNoteBytes)
	n.Skill = resolveNote("skill", n.Skill, baseDir, MaxSkillNoteBytes)
	return n
}

// resolveNote returns the text of one note: the inline value, or the content of
// the file a "file:" value names, trimmed and cut to maxBytes (on a rune
// boundary) with a warning.
func resolveNote(key, raw, baseDir string, maxBytes int) string {
	text := strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(text, filePrefix); ok {
		p, ok := ExpandPath(rest, baseDir)
		if !ok {
			slog.Warn("agent notes: skipping unusable file reference", "key", key, "value", raw)
			return ""
		}
		data, err := readCapped(p)
		if err != nil {
			slog.Warn("agent notes: cannot read note file", "key", key, "path", p, "error", err)
			return ""
		}
		text = strings.TrimSpace(string(data))
	}
	if len(text) > maxBytes {
		slog.Warn("agent notes: note exceeds its cap and is truncated", "key", key, "bytes", len(text), "cap", maxBytes)
		text = truncateUTF8(text, maxBytes)
	}
	return text
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut])
}

// DiscoverSkillOverlay returns the default skill overlay file, the first
// skill-overlay.md in the config directories (including the legacy
// ~/.json2pptx), or "".
func DiscoverSkillOverlay() string {
	for _, c := range userdirs.Current().Dirs(userdirs.KindConfig, "", "") {
		if p := filepath.Join(c.Path, SkillOverlayFileName); isFile(p) {
			return p
		}
	}
	return ""
}

// ReadSkillOverlay reads an overlay file for `skill install`, cut to
// MaxSkillNoteBytes with a warning.
func ReadSkillOverlay(path string) (string, error) {
	data, err := readCapped(path)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(data))
	if len(text) > MaxSkillNoteBytes {
		slog.Warn("skill overlay exceeds its cap and is truncated", "path", path, "bytes", len(text), "cap", MaxSkillNoteBytes)
		text = truncateUTF8(text, MaxSkillNoteBytes)
	}
	return text, nil
}
