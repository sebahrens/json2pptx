package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/config"
)

// ---------------------------------------------------------------------------
// Skill deployment overlay (go-slide-creator-hwv8b, J2P-057)
//
// An organisation that wants the installed skill to say "search the company
// wiki first" must not fork SKILL.md: `skill install` appends an overlay to the
// installed generate-deck SKILL.md under a fixed heading and, when the
// overlay's own frontmatter has a description:, replaces the skill's. The
// binary carries no company text; the overlay comes from --overlay FILE, else
// agent_notes.skill of the deployment config, else skill-overlay.md in the
// config directory. `skill status` compares Markdown by version stamp only, so
// an overlay never reads as drift.
// ---------------------------------------------------------------------------

// skillOverlayHeading is the fixed heading the overlay body is emitted under.
const skillOverlayHeading = "## Deployment notes"

// installedSkillMD is the install path of the skill the overlay applies to
// (the snapshot copy under references/ stays as shipped).
const installedSkillMD = "generate-deck/SKILL.md"

// skillOverlay is the parsed overlay: an optional replacement description and
// the notes body.
type skillOverlay struct {
	Description string
	Body        string
}

// frontmatterDescription finds the description key of an overlay's frontmatter:
// an inline value or a folded / literal block of indented lines.
var frontmatterDescription = regexp.MustCompile(`(?m)^description:[ \t]*([^\n]*)((?:\n[ \t]+[^\n]*)*)`)

// parseSkillOverlay splits overlay text into its optional frontmatter
// description and body. A zero overlay (no description, no body) is nil.
func parseSkillOverlay(text string) *skillOverlay {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	ov := &skillOverlay{Body: text}
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if fm, body, found := strings.Cut(rest, "\n---"); found {
			ov.Body = strings.TrimSpace(strings.TrimPrefix(body, "-"))
			if m := frontmatterDescription.FindStringSubmatch(fm); m != nil {
				ov.Description = cleanDescription(m[1] + m[2])
			}
		}
	}
	if ov.Description == "" && ov.Body == "" {
		return nil
	}
	return ov
}

// cleanDescription flattens a description value (inline, quoted or block) to one
// line of words.
func cleanDescription(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, ">-")
	raw = strings.TrimPrefix(raw, ">")
	raw = strings.TrimPrefix(raw, "|-")
	raw = strings.TrimPrefix(raw, "|")
	raw = strings.Join(strings.Fields(raw), " ")
	return strings.Trim(raw, `"'`)
}

// skillDescriptionKey matches the frontmatter description of a shipped SKILL.md.
var skillDescriptionKey = regexp.MustCompile(`(?m)^description:[^\n]*(?:\n[ \t]+[^\n]*)*`)

// applySkillOverlay returns the skill with the overlay's description in the
// frontmatter and its body appended under the fixed heading.
func applySkillOverlay(skill []byte, ov *skillOverlay) []byte {
	if ov == nil {
		return skill
	}
	out := string(skill)
	if ov.Description != "" {
		block := "description: >-\n" + wrapIndented(ov.Description, 78)
		out = skillDescriptionKey.ReplaceAllLiteralString(out, block)
	}
	if ov.Body != "" {
		out = strings.TrimRight(out, "\n") + "\n\n" + skillOverlayHeading + "\n\n" + ov.Body + "\n"
	}
	return []byte(out)
}

// wrapIndented folds words into lines of at most width, each indented two
// spaces, as a YAML folded block.
func wrapIndented(s string, width int) string {
	var b strings.Builder
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && len(line)+1+len(w) > width {
			b.WriteString("  " + line + "\n")
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		b.WriteString("  " + line)
	}
	return b.String()
}

// resolveSkillOverlay picks the overlay for `skill install` and names where it
// came from: the --overlay file, else agent_notes.skill of the deployment
// config, else the default skill-overlay.md. A nil overlay means none.
func resolveSkillOverlay(flagPath string) (*skillOverlay, string, error) {
	if flagPath != "" {
		text, err := config.ReadSkillOverlay(flagPath)
		if err != nil {
			return nil, "", fmt.Errorf("read overlay: %w", err)
		}
		return parseSkillOverlay(text), flagPath, nil
	}
	if cfg, err := config.Load(""); err == nil && cfg.AgentNotes.Skill != "" {
		return parseSkillOverlay(cfg.AgentNotes.Skill), "agent_notes.skill (" + cfg.File + ")", nil
	}
	if p := config.DiscoverSkillOverlay(); p != "" {
		text, err := config.ReadSkillOverlay(p)
		if err != nil {
			return nil, "", fmt.Errorf("read overlay %s: %w", p, err)
		}
		return parseSkillOverlay(text), p, nil
	}
	return nil, "", nil
}
