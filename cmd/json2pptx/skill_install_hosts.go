package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Skill hosts (go-slide-creator-x0aox). One binary installs the same skills
// for every agent host a person uses: each host reads skills from its own
// config directory, and the directory moves with an env var.
//
//	host    skills directory
//	claude  $CLAUDE_CONFIG_DIR/skills, else ~/.claude/skills
//	codex   $CODEX_HOME/skills, else ~/.codex/skills
//	agents  ~/.agents/skills
//
// On Windows the home is %USERPROFILE% (os.UserHomeDir); every join goes
// through filepath.
const (
	skillHostClaude = "claude"
	skillHostCodex  = "codex"
	skillHostAgents = "agents"
	// skillHostAll installs into every host whose config directory exists.
	skillHostAll = "all"
)

// skillHostNames lists the hosts in the order they are installed and checked.
var skillHostNames = []string{skillHostClaude, skillHostCodex, skillHostAgents}

// skillHostEnv is everything host resolution reads; injected so every branch
// is testable on any OS.
type skillHostEnv struct {
	home   string
	getenv func(string) string
	exists func(string) bool
}

func currentSkillHostEnv() skillHostEnv {
	home, _ := os.UserHomeDir()
	return skillHostEnv{home: home, getenv: os.Getenv, exists: func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && st.IsDir()
	}}
}

func (e skillHostEnv) env(name string) string {
	if e.getenv == nil {
		return ""
	}
	return strings.TrimSpace(e.getenv(name))
}

// root is the host's config directory, the parent of its skills directory.
func (e skillHostEnv) root(host string) string {
	switch host {
	case skillHostClaude:
		if d := e.env("CLAUDE_CONFIG_DIR"); d != "" {
			return d
		}
		return e.underHome(".claude")
	case skillHostCodex:
		if d := e.env("CODEX_HOME"); d != "" {
			return d
		}
		return e.underHome(".codex")
	case skillHostAgents:
		return e.underHome(".agents")
	}
	return ""
}

func (e skillHostEnv) underHome(name string) string {
	if e.home == "" {
		return ""
	}
	return filepath.Join(e.home, name)
}

// skillsDir is where the host reads skills from, "" when it cannot be known.
func (e skillHostEnv) skillsDir(host string) string {
	if r := e.root(host); r != "" {
		return filepath.Join(r, "skills")
	}
	return ""
}

// resolveHosts turns --host values into skills directories. "all" is every
// host whose config directory exists, or the claude default when none does, so
// a machine with no agent installed still gets a copy where the skill is
// looked for first. Duplicates collapse.
func (e skillHostEnv) resolveHosts(names []string) ([]string, error) {
	var hosts []string
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		switch n {
		case skillHostAll:
			found := false
			for _, h := range skillHostNames {
				if r := e.root(h); r != "" && e.exists != nil && e.exists(r) {
					hosts = append(hosts, h)
					found = true
				}
			}
			if !found {
				hosts = append(hosts, skillHostClaude)
			}
		case skillHostClaude, skillHostCodex, skillHostAgents:
			hosts = append(hosts, n)
		default:
			return nil, cliInvalidArg("unknown --host %q (want %s)", n, strings.Join(append(append([]string{}, skillHostNames...), skillHostAll), ", "))
		}
	}
	return e.hostDirs(hosts)
}

func (e skillHostEnv) hostDirs(hosts []string) ([]string, error) {
	var dirs []string
	seen := map[string]bool{}
	for _, h := range hosts {
		d := e.skillsDir(h)
		if d == "" {
			return nil, fmt.Errorf("cannot resolve the %s skills directory: no home directory (set HOME or USERPROFILE)", h)
		}
		if !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs, nil
}

// installDirs are where `skill install` writes with no --dest and no --host:
// $JSON2PPTX_SKILL_DIR (a path list, split with the OS list separator), else
// the claude directory.
func (e skillHostEnv) installDirs() []string {
	if dirs := splitSkillDirs(e.env(skillDirEnv)); len(dirs) > 0 {
		return dirs
	}
	if d := e.skillsDir(skillHostClaude); d != "" {
		return []string{d}
	}
	return nil
}

// checkDirs are the directories the stale-skill line and `skill status` look
// at with no --dest: $JSON2PPTX_SKILL_DIR, else the skills directory of every
// host, so a copy installed for another host is refreshed too.
func (e skillHostEnv) checkDirs() []string {
	if dirs := splitSkillDirs(e.env(skillDirEnv)); len(dirs) > 0 {
		return dirs
	}
	dirs, _ := e.hostDirs(skillHostNames)
	return dirs
}

func splitSkillDirs(v string) []string {
	var out []string
	for _, p := range filepath.SplitList(v) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// skillInstallDirs returns where skills are installed by default.
func skillInstallDirs() []string { return currentSkillHostEnv().installDirs() }

// skillCheckDirs returns the directories checked by default.
func skillCheckDirs() []string { return currentSkillHostEnv().checkDirs() }

// installedSkillDirs returns the check directories that hold the skill, or,
// when none does, the first one (so a report still names a place).
func installedSkillDirs() []string {
	var installed []string
	for _, d := range skillCheckDirs() {
		if checkSkillStamp(d).Installed {
			installed = append(installed, d)
		}
	}
	if len(installed) == 0 {
		if d := skillInstallDir(); d != "" {
			return []string{d}
		}
	}
	return installed
}

// defaultSkillStamp is the stamp of the first installed copy in the default
// lookup, the one get-started reports.
func defaultSkillStamp() skillStatus {
	dirs := installedSkillDirs()
	if len(dirs) == 0 {
		return checkSkillStamp("")
	}
	return checkSkillStamp(dirs[0])
}

// hostFlag collects repeated --host values.
type hostFlag []string

func (h *hostFlag) String() string { return strings.Join(*h, ",") }
func (h *hostFlag) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*h = append(*h, p)
		}
	}
	return nil
}

// skillTargets resolves --dest / --host to directories; with neither it falls
// back to def.
func skillTargets(dest string, hosts hostFlag, def []string) ([]string, error) {
	if dest != "" && len(hosts) > 0 {
		return nil, cliInvalidArg("--dest and --host cannot be combined")
	}
	if dest != "" {
		return []string{dest}, nil
	}
	if len(hosts) > 0 {
		return currentSkillHostEnv().resolveHosts(hosts)
	}
	return def, nil
}
