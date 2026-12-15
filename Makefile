# json2pptx Makefile
#
# Targets:
#   make              Build all binaries (current OS/arch)
#   make install      Install to PREFIX (default ~/.local on Unix, %LOCALAPPDATA%\json2pptx on Windows)
#   make dist-linux   Create Linux amd64 distribution archive
#   make dist-windows Create Windows amd64 distribution archive
#   make release      Cross-compile all platforms (fails on dirty tree)
#   make clean        Remove build artifacts
#   make help         Show all targets

# Force bash on all platforms (POSIX commands like mkdir -p, [ -d ], case, etc.)
# On Windows this requires Git Bash, MSYS2, or WSL2.
# /bin/bash works on macOS, Linux, WSL2, and most Git Bash installs.
# On MSYS2/Chocolatey where bash may live elsewhere, override with:
#   make SHELL=$(which bash)
BASH_CANDIDATES := /bin/bash /usr/bin/bash
SHELL := $(firstword $(wildcard $(BASH_CANDIDATES)) bash)

# Ensure common tool paths are available (GUI editors like TextMate/Sublime use /bin/sh without profile)
# macOS:      /usr/local/bin, /opt/homebrew/bin
# Linux/WSL2: /usr/local/go/bin, /snap/bin, /usr/local/bin
# All:        ~/go/bin (GOPATH default)
export PATH := /usr/local/go/bin:/usr/local/bin:/opt/homebrew/bin:/snap/bin:$(HOME)/go/bin:$(PATH)

# Skills: `make install-skill` runs `json2pptx skill install --host all`, which
# writes the skills directory of every agent host found (claude, codex, agents;
# $CLAUDE_CONFIG_DIR and $CODEX_HOME are honoured). Set SKILL_DEST=DIR for an
# isolated install into one directory instead.
SKILL_DEST ?=

# Version info from git
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -ldflags "-s -w -X main.Version=$(VERSION) -X main.CommitSHA=$(COMMIT) -X main.BuildTime=$(BUILD_TIME)"

# Platform detection
ifeq ($(OS),Windows_NT)
  EXE := .exe
  # Prefer LOCALAPPDATA; fall back to USERPROFILE, then HOME
  _WINBASE := $(or $(LOCALAPPDATA),$(USERPROFILE),$(HOME))
  PREFIX ?= $(_WINBASE)/json2pptx
  # Ensure HOME is set (Git Bash sets it, but MSYS2 minimal may not)
  HOME ?= $(USERPROFILE)
  IS_WINDOWS := 1
else
  EXE :=
  PREFIX ?= $(HOME)/.local
  IS_WINDOWS :=
endif

# Distribution archive settings
DIST_NAME         := json2pptx-$(VERSION)-linux-amd64
DIST_STAGING      := dist/$(DIST_NAME)
DIST_ARCHIVE      := dist/$(DIST_NAME).tar.gz
WIN_DIST_NAME     := json2pptx-$(VERSION)-windows-amd64
WIN_DIST_STAGING  := dist/$(WIN_DIST_NAME)
WIN_DIST_ARCHIVE  := dist/$(WIN_DIST_NAME).tar.gz

# All binaries and their source packages
# Main module (go.mod at root)
MAIN_CMDS := \
	json2pptx:cmd/json2pptx \
	testrand:cmd/testrand \
	testkit:cmd/testrand \
	pptx2jpg:cmd/pptx2jpg \
	validatepptx:cmd/validatepptx \
	mktemplate:cmd/mktemplate \
	debugcolors:cmd/debugcolors \
	templatecaps:cmd/templatecaps

# svggen module (svggen/go.mod)
SVGGEN_CMDS := \
	svggen:svggen/cmd/svggen \
	svggen-server:svggen/cmd/svggen-server \
	svggen-mcp:svggen/cmd/svggen-mcp

ALL_CMDS := $(MAIN_CMDS) $(SVGGEN_CMDS)

# Binaries that get installed (user-facing tools)
INSTALL_CMDS := json2pptx svggen svggen-server svggen-mcp

# The json2pptx binary the install targets ask where things go: the one just
# built, else the one already installed.
J2P_BIN = $(firstword $(wildcard bin/json2pptx$(EXE) $(PREFIX)/bin/json2pptx$(EXE)))

# Templates directory the installers write to and register with the MCP server:
# `json2pptx paths --kind templates --install-dir` (the directory already in
# use, so an existing ~/.json2pptx keeps its templates, else the per-OS one),
# the pre-resolver directory when no binary can answer. Shell snippet.
TEMPLATES_DIR_SH = _tdir=$$($(J2P_BIN) paths --kind templates --install-dir 2>/dev/null || true); \
	[ -n "$$_tdir" ] || _tdir="$(HOME)/.json2pptx/templates"

.PHONY: all build build-main build-svggen install install-bin install-templates \
        install-skill install-mcp install-wiki uninstall \
        build-cross build-darwin-amd64 build-darwin-arm64 \
        build-linux-amd64 build-linux-arm64 build-windows-amd64 \
        ensure-templates dist-linux dist-windows release-check release \
        check test test-changed test-svg-stress \
        template-check install-git-hooks \
        lint vulncheck security fmt fmt-check \
        preview-patterns portability-fixtures template-previews \
        run clean ci help

# ─── Build ────────────────────────────────────────────────────────────

# Default: build everything
all: build

build: build-main build-svggen

build-main:
	@mkdir -p bin
	$(foreach pair,$(MAIN_CMDS), \
		go build $(LDFLAGS) -o bin/$(word 1,$(subst :, ,$(pair)))$(EXE) ./$(word 2,$(subst :, ,$(pair))) && \
	) true

build-svggen:
	@mkdir -p bin
	$(foreach pair,$(SVGGEN_CMDS), \
		cd svggen && go build $(LDFLAGS) -o ../bin/$(word 1,$(subst :, ,$(pair)))$(EXE) ./$(patsubst svggen/%,%,$(word 2,$(subst :, ,$(pair)))) && cd .. && \
	) true

# Build a single binary: make bin/json2pptx
bin/%: build
	@true

# ─── Install ──────────────────────────────────────────────────────────
#
# Usage:
#   make install                          # Default prefix (~/.local or %LOCALAPPDATA%\json2pptx)
#   make install PREFIX=/usr/local        # Custom prefix
#   make install SKIP_SKILL=1             # Skip Claude Code skill
#   make install SKIP_MCP=1               # Skip MCP config
#   make install SKIP_TEMPLATES=1         # Skip template files
#   make install SKIP_FONTS=1             # Skip the Carlito font install
#   make install EXTRA_TEMPLATES="a.pptx b.pptx"   # Also install these templates (validated first)
#   make install SKILL_DEST=DIR           # Skills into DIR only (default: every agent host)

install: build install-bin install-templates install-fonts install-skill install-wiki install-mcp
	@echo ""
	@echo "==> Installation complete"
	@echo "    Binaries:   $(PREFIX)/bin/"
ifndef SKIP_TEMPLATES
	@$(TEMPLATES_DIR_SH); echo "    Templates:  $$_tdir/"
endif
ifndef SKIP_SKILL
	@echo "    Skills:     $(if $(SKILL_DEST),$(SKILL_DEST),every agent host's skills directory; see: json2pptx skill status)"
endif
ifndef SKIP_MCP
	@echo "    MCP:        json2pptx (Claude Code user scope; see: claude mcp get json2pptx)"
endif
	@# PATH check
	@case ":$(PATH):" in \
	  *":$(PREFIX)/bin:"*) ;; \
	  *) echo "" && echo "NOTE: $(PREFIX)/bin is not in your PATH."; \
	     if [ -n "$(IS_WINDOWS)" ]; then \
	       echo "      Add to your PATH (PowerShell, run as admin):"; \
	       echo ""; \
	       echo '    [Environment]::SetEnvironmentVariable("Path", "$(PREFIX)\bin;" + $$env:Path, "User")'; \
	       echo ""; \
	       echo "      Or in Git Bash / MSYS2:"; \
	       echo ""; \
	       echo '    export PATH="$(PREFIX)/bin:$$PATH"'; \
	     else \
	       echo "      Add to your shell profile:"; \
	       echo ""; \
	       echo '    export PATH="$(PREFIX)/bin:$$PATH"'; \
	     fi ;; \
	esac

# Replace each binary without writing into it: a running json2pptx (an MCP
# client holds it open) makes cp into the file fail with "Text file busy". Copy
# beside it and rename over it; where the rename is refused (Git Bash), move the
# running file aside to <name>.old, which the next install removes.
install-bin: build
	@echo "==> Installing binaries to $(PREFIX)/bin/"
	@mkdir -p "$(PREFIX)/bin"
	@set -e; for cmd in $(INSTALL_CMDS); do \
		dest="$(PREFIX)/bin/$$cmd$(EXE)"; \
		rm -f "$$dest.old" 2>/dev/null || true; \
		tmp=$$(mktemp "$$dest.XXXXXX"); \
		if ! { cp "bin/$$cmd$(EXE)" "$$tmp" && chmod +x "$$tmp"; }; then rm -f "$$tmp"; echo "ERROR: could not copy bin/$$cmd$(EXE)" >&2; exit 1; fi; \
		if ! mv -f "$$tmp" "$$dest" 2>/dev/null; then \
			if ! { mv -f "$$dest" "$$dest.old" 2>/dev/null && mv -f "$$tmp" "$$dest"; }; then rm -f "$$tmp"; echo "ERROR: could not replace $$dest" >&2; exit 1; fi; \
		fi; \
		echo "    $$dest"; \
	done

# Only the templates embedded in the binary (templates/embed.go) ship; a local
# gitignored template such as p-style.pptx never leaves this checkout.
install-templates:
ifndef SKIP_TEMPLATES
	@$(TEMPLATES_DIR_SH); \
	echo "==> Installing templates to $$_tdir/"; \
	mkdir -p "$$_tdir"; \
	bash scripts/shipped-templates.sh --stage "$$_tdir"; \
	echo "    $$(bash scripts/shipped-templates.sh | wc -l | tr -d ' ') templates installed"
endif
ifneq ($(strip $(EXTRA_TEMPLATES)),)
	@$(TEMPLATES_DIR_SH); \
	mkdir -p "$$_tdir"; \
	for t in $(EXTRA_TEMPLATES); do \
		[ -f "$$t" ] || { echo "ERROR: template not found: $$t" >&2; exit 1; }; \
		$(J2P_BIN) validate-template "$$t" >/dev/null || { echo "ERROR: $$t failed 'json2pptx validate-template'; not installed." >&2; exit 1; }; \
		cp "$$t" "$$_tdir/" && echo "    $$_tdir/$$(basename "$$t")"; \
	done
endif

# Carlito (the metric-compatible Calibri clone LibreOffice renders with) goes into the
# per-user font directory; SKIP_FONTS=1 skips it for air-gapped or managed hosts.
install-fonts:
ifndef SKIP_FONTS
	@echo "==> Checking the Carlito font..."
	@$(or $(J2P_BIN),go run ./cmd/json2pptx) fonts --check >/dev/null 2>&1 || $(or $(J2P_BIN),go run ./cmd/json2pptx) fonts --install || echo "    WARNING: could not install Carlito; retry with: json2pptx fonts --install"
endif

install-skill:
ifndef SKIP_SKILL
	@echo "==> Installing Claude Code skills..."
ifneq ($(strip $(SKILL_DEST)),)
	@bash scripts/stage-skills.sh "$(SKILL_DEST)"
else
	@$(or $(J2P_BIN),go run ./cmd/json2pptx) skill install --host all >/dev/null
endif
endif

# Ship source documentation and companion launcher together; no engine download.
install-wiki:
	@echo "==> Installing llm-wiki companion documentation..."
	@mkdir -p -m 0755 "$(PREFIX)/bin" "$(PREFIX)/share"
	@WIKI_EXTRA="$(WIKI_EXTRA)" sh scripts/stage-wiki.sh "$(PREFIX)/share/json2pptx"
	@cp scripts/wiki.sh "$(PREFIX)/bin/json2pptx-wiki.new" && chmod 0755 "$(PREFIX)/bin/json2pptx-wiki.new" && mv -f "$(PREFIX)/bin/json2pptx-wiki.new" "$(PREFIX)/bin/json2pptx-wiki"
	@echo "    Install an llm-wiki engine (0.5.x or 1.x), then connect json2pptx-wiki serve as a companion MCP."

install-mcp:
ifndef SKIP_MCP
	@echo "==> Registering MCP server with Claude Code (user scope)..."
	@# Claude Code reads user-scope servers from ~/.claude.json via
	@# `claude mcp add --scope user`; it does not read ~/.claude/mcp.json.
	@# On MSYS2/Git Bash, convert /c/Users/... to C:/Users/... so that Claude
	@# Code (running outside MSYS) can find the binary.
	@_mcp_bin="$(PREFIX)/bin/json2pptx$(EXE)"; \
	$(TEMPLATES_DIR_SH); _mcp_tdir="$$_tdir"; \
	if [ -n "$(IS_WINDOWS)" ]; then \
		_mcp_bin=$$(echo "$$_mcp_bin" | sed 's|^/\([a-zA-Z]\)/|\1:/|'); \
		_mcp_tdir=$$(echo "$$_mcp_tdir" | sed 's|^/\([a-zA-Z]\)/|\1:/|'); \
	fi; \
	if command -v claude >/dev/null 2>&1; then \
		claude mcp remove --scope user json2pptx >/dev/null 2>&1 || true; \
		if claude mcp add --scope user json2pptx -- "$$_mcp_bin" mcp --templates-dir "$$_mcp_tdir" --output ./output >/dev/null; then \
			echo "    json2pptx registered (see: claude mcp get json2pptx)"; \
		else \
			echo "    WARNING: 'claude mcp add' failed. Register manually with:"; \
			echo "      claude mcp add --scope user json2pptx -- \"$$_mcp_bin\" mcp --templates-dir \"$$_mcp_tdir\" --output ./output"; \
		fi; \
	else \
		echo "    Claude Code CLI ('claude') not found on PATH. Register the server with:"; \
		echo "      claude mcp add --scope user json2pptx -- \"$$_mcp_bin\" mcp --templates-dir \"$$_mcp_tdir\" --output ./output"; \
	fi
endif

uninstall:
	@echo "==> Removing installed files..."
	@$(TEMPLATES_DIR_SH); rm -rf "$$_tdir"
	@$(foreach cmd,$(INSTALL_CMDS), \
		rm -f "$(PREFIX)/bin/$(cmd)$(EXE)" && \
	) true
	@rm -f "$(PREFIX)/bin/json2pptx-wiki"
	@rm -rf "$(PREFIX)/share/json2pptx"
	@rm -rf "$(HOME)/.json2pptx"
	@for dest in $(if $(SKILL_DEST),"$(SKILL_DEST)","$${CLAUDE_CONFIG_DIR:-$$HOME/.claude}/skills" "$${CODEX_HOME:-$$HOME/.codex}/skills" "$$HOME/.agents/skills"); do \
		for skill in skills/*/; do rm -rf "$$dest/$$(basename "$$skill")"; done; \
	done
	@echo "    Done (MCP registration left in place — run: claude mcp remove --scope user json2pptx)"

# ─── Cross-compilation ────────────────────────────────────────────────

build-cross: build-darwin-amd64 build-darwin-arm64 build-linux-amd64 build-linux-arm64 build-windows-amd64

build-darwin-amd64:
	GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o bin/json2pptx-darwin-amd64 ./cmd/json2pptx/

build-darwin-arm64:
	GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o bin/json2pptx-darwin-arm64 ./cmd/json2pptx/

build-linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/json2pptx-linux-amd64 ./cmd/json2pptx/

build-linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o bin/json2pptx-linux-arm64 ./cmd/json2pptx/

build-windows-amd64:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/json2pptx-windows-amd64.exe ./cmd/json2pptx/

# ─── Distribution archives ────────────────────────────────────────────

ensure-templates:
	@for t in $$(bash scripts/shipped-templates.sh); do \
		if [ ! -f "templates/$$t.pptx" ]; then \
			echo "ERROR: templates/$$t.pptx (listed in templates/embed.go) is missing. Cannot build."; \
			exit 1; \
		fi; \
	done

# Stage exactly the templates listed in templates/embed.go (plus their
# previews) and fail if anything else ended up in the staging dir, so a local
# gitignored template (p-style) can never ship in an archive.
# Usage in a recipe: @$(call stage-templates,<staging-dir>)
define stage-templates
	bash scripts/shipped-templates.sh --stage "$(1)/templates" || exit $$?; \
	bash scripts/shipped-templates.sh --check "$(1)/templates" || exit $$?
endef

# Shared recursive skill staging — keeps dist-linux and dist-windows copying
# the identical skill tree so Windows archives never drift (go-slide-creator-pmsc).
# Copies every bundle under skills/ recursively, then asserts nested assets
# survived the copy (guards against a shallow, non-recursive cp regression —
# see go-slide-creator-8lv5). Usage in a recipe: @$(call stage-skills,<staging-dir>)
define stage-skills
	bash scripts/stage-skills.sh "$(1)/skills" || exit $$?; \
	if [ ! -f "$(1)/skills/generate-deck/examples/skeletons/README.md" ]; then \
		echo "ERROR: staged dist is missing nested skill assets (skills/generate-deck/examples/skeletons/)."; \
		echo "       The skill copy must be recursive (cp -R)."; \
		exit 1; \
	fi
endef

dist-linux: release-check ensure-templates
	@echo "==> Building Linux distribution: $(DIST_NAME)"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/json2pptx-linux-amd64 ./cmd/json2pptx/
	@# Stage the archive
	rm -rf $(DIST_STAGING)
	mkdir -p $(DIST_STAGING)/bin $(DIST_STAGING)/templates
	cp bin/json2pptx-linux-amd64 $(DIST_STAGING)/bin/json2pptx
	@$(call stage-templates,$(DIST_STAGING))
	@$(call stage-skills,$(DIST_STAGING))
	sh scripts/stage-wiki.sh "$(DIST_STAGING)/wiki-source"
	cp scripts/install-dist.sh $(DIST_STAGING)/install.sh
	chmod +x $(DIST_STAGING)/install.sh
	@echo "==> Creating archive: $(DIST_ARCHIVE)"
	cd dist && tar czf $(DIST_NAME).tar.gz $(DIST_NAME)
	@echo "==> Distribution ready: $(DIST_ARCHIVE)"
	@ls -lh $(DIST_ARCHIVE)

dist-windows: release-check ensure-templates
	@echo "==> Building Windows distribution: $(WIN_DIST_NAME)"
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/json2pptx-windows-amd64.exe ./cmd/json2pptx/
	@# Stage the archive
	rm -rf $(WIN_DIST_STAGING)
	mkdir -p $(WIN_DIST_STAGING)/bin $(WIN_DIST_STAGING)/templates
	cp bin/json2pptx-windows-amd64.exe $(WIN_DIST_STAGING)/bin/json2pptx.exe
	@$(call stage-templates,$(WIN_DIST_STAGING))
	@$(call stage-skills,$(WIN_DIST_STAGING))
	sh scripts/stage-wiki.sh "$(WIN_DIST_STAGING)/wiki-source"
	cp scripts/install-dist.ps1 $(WIN_DIST_STAGING)/install.ps1
	@echo "==> Creating archive: $(WIN_DIST_ARCHIVE)"
	cd dist && tar czf $(WIN_DIST_NAME).tar.gz $(WIN_DIST_NAME)
	@echo "==> Distribution ready: $(WIN_DIST_ARCHIVE)"
	@ls -lh $(WIN_DIST_ARCHIVE)

# ─── Testing & Quality ────────────────────────────────────────────────

# TESTFLAGS defaults to -short -race, what CI's nightly race workflow runs
# (the push CI runs -short without the race detector). Override per run:
#   make test TESTFLAGS=                     full, non-short, no race detector
#   make test TESTFLAGS='-short -coverprofile=coverage.out'
# CI shards cmd/json2pptx (scripts/ci_test_cmd_shards.sh); this runs it whole.
TESTFLAGS ?= -short -race

check: build
	go vet ./...
	cd svggen && go vet ./...
	$(MAKE) test

test:
	go test $(TESTFLAGS) ./...
	cd svggen && go test $(TESTFLAGS) ./...

# Only what a change affects: the packages that changed since BASE (default
# origin/main), uncommitted work included, and everything that imports them,
# with -short -race and the integration tag (scripts/affected_packages.sh).
# The push CI makes the same selection.
BASE ?= origin/main
test-changed:
	scripts/test_changed.sh $(BASE)

test-svg-stress: build
	./bin/testrand svg-stress --seed=$${SEED:-0}

# Gate: every templates/*.pptx must be conformance-clean (zero FAIL, zero WARN
# under json2pptx template-check), with the exception of templates whose
# sha256 is on internal/template/testdata/conformance_allowlist.json. The
# corpus test is the authoritative implementation — it shares the same
# CheckConformance API the CLI uses.
template-check:
	go test ./internal/template/ -run TestConformanceCorpus -count=1 -timeout=60s -v

# Install repo-managed git hooks. Idempotent; safe to re-run.
install-git-hooks:
	@if [ ! -d .git ]; then \
		echo "ERROR: not a git checkout (no .git directory)"; exit 1; \
	fi
	git config core.hooksPath scripts/git-hooks
	@echo "✓ core.hooksPath set to scripts/git-hooks"
	@echo "  Active hooks: $$(ls scripts/git-hooks 2>/dev/null | tr '\n' ' ')"

# golangci-lint is PINNED, from one source of truth shared with CI
# (.golangci-version). Versions disagree about real findings — v2.8.0's gosec
# raises G602 on a literal slice index that v2.12.2 accepts — so linting with
# whatever happens to be on PATH both hides and invents findings, and the
# disagreement is only discovered after a push (go-slide-creator-rc9y).
GOLANGCI_LINT_VERSION ?= $(shell cat .golangci-version 2>/dev/null || echo v2.12.2)
GOLANGCI_LINT         := $(CURDIR)/bin/golangci-lint-$(GOLANGCI_LINT_VERSION)

$(GOLANGCI_LINT):
	@echo "Installing golangci-lint $(GOLANGCI_LINT_VERSION) (pinned by .golangci-version)…"
	@mkdir -p $(CURDIR)/bin
	@GOBIN=$(CURDIR)/bin go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	@mv $(CURDIR)/bin/golangci-lint $@

lint: $(GOLANGCI_LINT)
	@echo "golangci-lint $(GOLANGCI_LINT_VERSION) — the version CI runs"
	$(GOLANGCI_LINT) run ./...
	cd svggen && $(GOLANGCI_LINT) run ./...

# Scan with the declared minimum toolchain, not a newer host Go whose stdlib
# could hide vulnerabilities affecting released binaries. Match CI's scanner.
GO_BASELINE := $(shell awk '$$1 == "go" { print $$2; exit }' go.mod)
GO_SECURITY_TOOLCHAIN := go$(GO_BASELINE)
GOVULNCHECK_VERSION := v1.7.0

vulncheck:
	@test "$$(awk '$$1 == "go" { print $$2; exit }' svggen/go.mod)" = "$(GO_BASELINE)" || { echo "root and svggen Go baselines differ"; exit 1; }
	GOTOOLCHAIN=$(GO_SECURITY_TOOLCHAIN) go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...
	cd svggen && GOTOOLCHAIN=$(GO_SECURITY_TOOLCHAIN) go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

security: vulncheck lint

fmt:
	git ls-files -z --cached --others --exclude-standard -- '*.go' | xargs -0 gofmt -w

fmt-check:
	@unformatted="$$(git ls-files -z --cached --others --exclude-standard -- '*.go' | xargs -0 gofmt -l)"; \
		test -z "$$unformatted" || { echo "Please run 'make fmt'"; printf '%s\n' "$$unformatted"; exit 1; }

# ─── Pattern Previews ─────────────────────────────────────────────────
# A local gallery (gitignored): every pattern on every template, each the
# one-slide deck generation produces for the pattern's example values.

preview-patterns: build
	./bin/json2pptx$(EXE) preview-patterns -templates-dir templates -output assets/pattern-previews

# ─── Template portability fixtures ────────────────────────────────────
# Small 4:3 / 21:9 / two-master / side-logo templates derived from
# midnight-blue, used by the portability geometry tests (cmd/json2pptx
# TestPortabilityFixtureGeometry, tests/quality TestPortability*).

portability-fixtures:
	go run ./cmd/mktemplate -portability-fixtures tests/quality/fixtures/portability/templates

# ─── Template layout previews ─────────────────────────────────────────
# Per-layout 320px thumbnails (templates/previews/<template>/<layoutID>.png),
# committed and embedded; recommend_visual returns them as preview refs.
# Requires LibreOffice + ImageMagick. Re-run after changing a template.

template-previews:
	go run ./cmd/templatepreviews -templates-dir templates -output templates/previews
	go run ./cmd/templatepreviews -templates-dir tests/quality/fixtures/portability/templates -output tests/quality/fixtures/portability/templates/previews

# ─── Run / Clean / Release ────────────────────────────────────────────

run: build
	./bin/json2pptx$(EXE) serve

build-race:
	go build -race -o bin/json2pptx-race$(EXE) ./cmd/json2pptx

clean:
	rm -rf bin/ dist/
	rm -f coverage.out

release-check:
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "ERROR: Working tree is dirty. Commit or stash changes before building a release."; \
		git status --short; \
		exit 1; \
	fi
	@# Every template the binary embeds must be a tracked file: archives ship
	@# exactly that list (scripts/shipped-templates.sh), never a local one.
	@for t in $$(bash scripts/shipped-templates.sh); do \
		git ls-files --error-unmatch "templates/$$t.pptx" >/dev/null 2>&1 || { \
			echo "ERROR: templates/$$t.pptx is embedded (templates/embed.go) but not tracked by git."; \
			exit 1; \
		}; \
	done

release: release-check ensure-templates build-cross

# test already executes TestConformanceCorpus; keep template-check as a
# standalone/pre-commit gate without rerunning the same corpus in make ci.
# ci mirrors the workflow's lint, test (here with the nightly -race) and vulncheck.
ci: fmt-check lint test vulncheck

# ─── Help ─────────────────────────────────────────────────────────────

help:
	@echo "Build:"
	@echo "  make                  Build all 11 binaries (current OS/arch)"
	@echo "  make build-cross      Cross-compile json2pptx for all platforms"
	@echo "  make build-race       Build server with race detector"
	@echo ""
	@echo "Install (macOS / Linux / WSL2):"
	@echo "  make install                     Install to ~/.local/bin/"
	@echo "  make install PREFIX=/usr/local   Install to /usr/local/bin/ (needs sudo)"
	@echo "  make install SKIP_SKILL=1        Skip Claude Code skill"
	@echo "  make install SKIP_MCP=1          Skip MCP server config"
	@echo "  make install SKIP_TEMPLATES=1    Skip template files"
	@echo "  make uninstall                   Remove installed files"
	@echo ""
	@echo "Install (Windows — use Git Bash or MSYS2):"
	@echo "  make install                     Install to %LOCALAPPDATA%/json2pptx/bin/"
	@echo "  make install PREFIX=C:/tools     Custom prefix"
	@echo ""
	@echo "Distribution:"
	@echo "  make dist-linux       Create Linux amd64 tar.gz"
	@echo "  make dist-windows     Create Windows amd64 tar.gz"
	@echo "  make release          Build all platforms (fails if tree is dirty)"
	@echo ""
	@echo "Test & Quality:"
	@echo "  make check            Build + vet + test"
	@echo "  make test             Tests with CI's flags (-short -race); TESTFLAGS=... to override"
	@echo "  make template-check   Gate every templates/*.pptx against the conformance allow-list"
	@echo "  make install-git-hooks Install repo-managed pre-commit hook for template-check"
	@echo "  make lint             Run golangci-lint (pinned by .golangci-version)"
	@echo "  make security         Run vulncheck + lint"
	@echo "  make ci               Full CI pipeline (fmt + lint + test + vulncheck + template-check)"
	@echo ""
	@echo "Other:"
	@echo "  make run              Build and run the server"
	@echo "  make fmt              Format all code"
	@echo "  make clean            Remove build artifacts"
	@echo ""
	@echo "Installed binaries ($(words $(INSTALL_CMDS))):"
	@echo "  $(INSTALL_CMDS)"
	@echo ""
	@echo "All binaries ($(words $(ALL_CMDS))):"
	@$(foreach pair,$(ALL_CMDS),echo "  $(word 1,$(subst :, ,$(pair)))	./$(word 2,$(subst :, ,$(pair)))";)

# Linux matches the golden-hash CI platform; no host font/cache state leaks in.
.PHONY: determinism-linux test-local-templates
determinism-linux:
	scripts/determinism_linux.sh

# Supplemental designer-owned template matrix; keep this in output-quality reviews.
test-local-templates:
	test -f templates/p-style.pptx
	JSON2PPTX_SKIP_LOCAL_TEMPLATES=0 go test ./cmd/json2pptx ./internal/generator -run 'AcrossTemplates|Corpus|PStyle|NativeDisplayAlignment|DropsFooterSegment|DerivedAccentUsageGuide|MeasuredMatricesSurvive|StakeholderBoundaryMarkers|StakeholderPaddingRetains' -count=1 -timeout=45m
