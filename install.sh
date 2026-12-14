#!/usr/bin/env bash
set -euo pipefail

# install.sh — Build and install json2pptx + Claude Code skill
#
# Usage:
#   ./install.sh                   # Build + install to ~/.local
#   ./install.sh --prefix /usr/local
#   ./install.sh --skip-skill      # Binary only, no Claude skill
#   ./install.sh --skip-build      # Use pre-built bin/json2pptx
#   ./install.sh --skip-mcp        # Skip MCP server config
#   ./install.sh --skip-templates  # Skip template file installation
#   ./install.sh --skip-wiki       # Skip the llm-wiki companion launcher + docs
#   ./install.sh --template my.pptx --template other.pptx
#                                  # Also install these templates (validated first)
#
# Where things go is decided by the binary (`json2pptx paths`), the same
# answer the MCP server and `json2pptx skill install` use: templates in
# `paths --kind templates --install-dir`, skills in every agent host's skills
# directory (`skill install --host all`).

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Defaults
PREFIX="$HOME/.local"
SKIP_SKILL=false
SKIP_BUILD=false
SKIP_MCP=false
SKIP_TEMPLATES=false
SKIP_WIKI=false
# SKIP_FONTS=1 in the environment works like --skip-fonts.
if [[ "${SKIP_FONTS:-}" == "1" ]]; then SKIP_FONTS=true; else SKIP_FONTS=false; fi
EXTRA_TEMPLATES=()
OLD_SKILL_NAME="make-slides"

# Binaries to install (user-facing tools)
INSTALL_CMDS=(json2pptx svggen svggen-server svggen-mcp)

# Parse flags
while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix)
      PREFIX="$2"
      shift 2
      ;;
    --skip-skill)
      SKIP_SKILL=true
      shift
      ;;
    --skip-build)
      SKIP_BUILD=true
      shift
      ;;
    --skip-mcp)
      SKIP_MCP=true
      shift
      ;;
    --skip-templates)
      SKIP_TEMPLATES=true
      shift
      ;;
    --skip-wiki)
      SKIP_WIKI=true
      shift
      ;;
    --skip-fonts)
      SKIP_FONTS=true
      shift
      ;;
    --template)
      if [[ $# -lt 2 ]]; then echo "--template needs a .pptx file"; exit 1; fi
      EXTRA_TEMPLATES+=("$2")
      shift 2
      ;;
    -h|--help)
      echo "Usage: ./install.sh [OPTIONS]"
      echo ""
      echo "Options:"
      echo "  --prefix DIR      Install prefix (default: ~/.local)"
      echo "  --skip-skill      Don't install Claude Code skill"
      echo "  --skip-build      Use pre-built binaries"
      echo "  --skip-mcp        Don't install MCP server config"
      echo "  --skip-templates  Don't install template files"
      echo "  --skip-wiki       Don't install the llm-wiki companion launcher and docs"
      echo "  --skip-fonts      Don't install the Carlito font (also SKIP_FONTS=1)"
      echo "  --template FILE   Also install this template (repeatable; validated first)"
      echo "  -h, --help        Show this help"
      exit 0
      ;;
    *)
      echo "Unknown option: $1"
      exit 1
      ;;
  esac
done

# Resolve prefix to absolute path
PREFIX="$(cd "$PREFIX" 2>/dev/null && pwd || echo "$PREFIX")"

echo "==> json2pptx installer"
echo "    prefix: $PREFIX"
echo ""

# version_lt A B: true when dotted version A is older than B (numeric
# components; pre-release suffixes such as "rc1" are ignored).
version_lt() {
  local IFS=.
  local -a a=($1) b=($2)
  local i x y
  for i in 0 1 2; do
    x="${a[i]:-0}"; x="${x%%[^0-9]*}"; x="${x:-0}"
    y="${b[i]:-0}"; y="${y%%[^0-9]*}"; y="${y:-0}"
    if (( 10#$x < 10#$y )); then return 0; fi
    if (( 10#$x > 10#$y )); then return 1; fi
  done
  return 1
}

# --- Prerequisites ---

if [[ "$SKIP_BUILD" == false ]]; then
  # Check Go
  if ! command -v go &>/dev/null; then
    echo "ERROR: Go is required but not installed."
    echo "       Install from https://go.dev/dl/"
    exit 1
  fi

  # The minimum comes from go.mod's `go` directive so the check cannot drift
  # from what the build actually requires. Query the local toolchain from
  # outside the module so go.mod does not trigger a toolchain switch.
  GO_MIN="$(awk '$1 == "go" { print $2; exit }' "$SCRIPT_DIR/go.mod")"
  GO_VERSION="$(cd / && go env GOVERSION)"
  GO_VERSION="${GO_VERSION#go}"
  if version_lt "$GO_VERSION" "$GO_MIN"; then
    echo "ERROR: Go >= $GO_MIN required by go.mod (found $GO_VERSION)"
    exit 1
  fi
  echo "    go: $(go version)"
fi

# --- Build ---

if [[ "$SKIP_BUILD" == false ]]; then
  echo ""
  echo "==> Building..."
  cd "$SCRIPT_DIR"
  mkdir -p bin

  # Main module binaries
  echo "    Building json2pptx..."
  go build -o bin/json2pptx ./cmd/json2pptx

  # svggen module binaries
  if [[ -f svggen/go.mod ]]; then
    for cmd in svggen svggen-server svggen-mcp; do
      if [[ -d "svggen/cmd/$cmd" ]]; then
        echo "    Building $cmd..."
        cd svggen && go build -o ../bin/"$cmd" "./cmd/$cmd" && cd ..
      fi
    done
  fi
fi

# --- Install binaries ---

# install_binary SRC DEST: replace DEST without writing into it. A running
# json2pptx (an MCP client holds it open) makes `cp` into the file fail with
# "Text file busy"; copying beside it and renaming over it works on Linux and
# macOS. Where the rename is refused (Git Bash on Windows), the running file is
# moved aside to DEST.old, which the next install removes.
install_binary() {
  local src="$1" dest="$2" tmp
  rm -f "$dest.old" 2>/dev/null || true
  tmp="$(mktemp "$dest.XXXXXX")" || return 1
  if ! { cp "$src" "$tmp" && chmod 755 "$tmp"; }; then
    rm -f "$tmp"
    return 1
  fi
  if ! mv -f "$tmp" "$dest" 2>/dev/null; then
    if mv -f "$dest" "$dest.old" 2>/dev/null && mv -f "$tmp" "$dest"; then
      return 0
    fi
    rm -f "$tmp"
    return 1
  fi
}

echo ""
echo "==> Installing binaries..."
mkdir -p "$PREFIX/bin"

for cmd in "${INSTALL_CMDS[@]}"; do
  BINARY="$SCRIPT_DIR/bin/$cmd"
  if [[ -f "$BINARY" ]]; then
    if ! install_binary "$BINARY" "$PREFIX/bin/$cmd"; then
      echo "ERROR: could not replace $PREFIX/bin/$cmd (is it read-only?)"
      exit 1
    fi
    echo "    $PREFIX/bin/$cmd"
  fi
done

# Verify main binary exists
if [[ ! -f "$PREFIX/bin/json2pptx" ]]; then
  echo "ERROR: json2pptx not found after install. Build may have failed."
  exit 1
fi

# --- Install templates ---

# The binary says where templates are written, so this script, the MCP server
# registration and `json2pptx paths` agree (the directory already in use, so
# an existing ~/.json2pptx keeps its templates, else the per-OS one). An older
# binary without --install-dir falls back to the pre-resolver directory.
TEMPLATES_DIR="$("$PREFIX/bin/json2pptx" paths --kind templates --install-dir 2>/dev/null || true)"
TEMPLATES_DIR="${TEMPLATES_DIR:-$HOME/.json2pptx/templates}"

if [[ "$SKIP_TEMPLATES" == false ]]; then
  echo ""
  echo "==> Installing templates..."
  mkdir -p "$TEMPLATES_DIR"
  # Only the templates embedded in the binary (templates/embed.go) are
  # installed; a local gitignored template such as p-style.pptx is not.
  if bash "$SCRIPT_DIR/scripts/shipped-templates.sh" --stage "$TEMPLATES_DIR"; then
    TEMPLATE_COUNT=$(bash "$SCRIPT_DIR/scripts/shipped-templates.sh" | wc -l | tr -d ' ')
    echo "    $TEMPLATES_DIR/ ($TEMPLATE_COUNT templates)"
  else
    echo "    WARNING: could not install the templates listed in templates/embed.go"
  fi
fi

# Extra templates: a deployment's own .pptx, installed beside the shipped ones
# once `json2pptx validate-template` accepts it.
if [[ ${#EXTRA_TEMPLATES[@]} -gt 0 ]]; then
  echo ""
  echo "==> Installing extra templates..."
  mkdir -p "$TEMPLATES_DIR"
  for TEMPLATE in "${EXTRA_TEMPLATES[@]}"; do
    if [[ ! -f "$TEMPLATE" ]]; then
      echo "ERROR: template not found: $TEMPLATE"
      exit 1
    fi
    if ! "$PREFIX/bin/json2pptx" validate-template "$TEMPLATE" >/dev/null; then
      echo "ERROR: $TEMPLATE failed 'json2pptx validate-template'; not installed."
      exit 1
    fi
    cp "$TEMPLATE" "$TEMPLATES_DIR/"
    echo "    $TEMPLATES_DIR/$(basename "$TEMPLATE")"
  done
fi

# --- Install the Carlito font ---
# Carlito is the metric-compatible clone of Calibri; without it a Calibri
# template renders in LibreOffice wider than the engine measured. The binary
# carries the faces and writes them to the per-user font directory
# (`json2pptx fonts --install-dir`); skip with --skip-fonts or SKIP_FONTS=1
# (air-gapped or managed hosts).

if [[ "$SKIP_FONTS" == false ]]; then
  echo ""
  echo "==> Checking the Carlito font..."
  if "$PREFIX/bin/json2pptx" fonts --check >/dev/null 2>&1; then
    echo "    Carlito already installed"
  elif "$PREFIX/bin/json2pptx" fonts --install; then
    :
  else
    echo "    WARNING: could not install Carlito; Calibri templates may render wider than measured."
    echo "             Retry with: $PREFIX/bin/json2pptx fonts --install"
  fi
fi

# --- Install Claude Code skill ---

if [[ "$SKIP_SKILL" == false ]]; then
  echo ""
  echo "==> Installing Claude Code skills..."

  # Clean up old skill name if present
  OLD_SKILL_DST="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills/$OLD_SKILL_NAME"
  if [[ -d "$OLD_SKILL_DST" ]]; then
    echo "    Removing old skill: $OLD_SKILL_DST"
    rm -rf "$OLD_SKILL_DST"
  fi

  # The binary installs the skills it was built with, with the references
  # snapshot and version stamps, into the skills directory of every agent host
  # it finds (claude, codex, agents; $CLAUDE_CONFIG_DIR and $CODEX_HOME are
  # honoured). `make install` runs the same command.
  if "$PREFIX/bin/json2pptx" skill install --host all >/dev/null; then
    echo "    Installed. Check with: $PREFIX/bin/json2pptx skill status"
  else
    echo "    WARNING: 'json2pptx skill install --host all' failed"
  fi
fi

# --- Install the llm-wiki companion (launcher + documentation source) ---

if [[ "$SKIP_WIKI" == false ]]; then
  echo ""
  echo "==> Installing llm-wiki companion documentation..."
  mkdir -p "$PREFIX/share"
  if sh "$SCRIPT_DIR/scripts/stage-wiki.sh" "$PREFIX/share/json2pptx"; then
    install_binary "$SCRIPT_DIR/scripts/wiki.sh" "$PREFIX/bin/json2pptx-wiki"
    echo "    $PREFIX/bin/json2pptx-wiki"
  else
    echo "    WARNING: could not stage the wiki source"
  fi
fi

# --- Install MCP config ---

if [[ "$SKIP_MCP" == false ]]; then
  echo ""
  echo "==> Configuring MCP server..."

  BINARY_PATH="$PREFIX/bin/json2pptx"
  TEMPLATES_PATH="$TEMPLATES_DIR"
  MCP_ADD=(claude mcp add --scope user json2pptx -- "$BINARY_PATH" mcp --templates-dir "$TEMPLATES_PATH" --output ./output)

  # Claude Code reads user-scope MCP servers from ~/.claude.json, managed by
  # `claude mcp add --scope user` (it does not read ~/.claude/mcp.json).
  if command -v claude &>/dev/null; then
    claude mcp remove --scope user json2pptx >/dev/null 2>&1 || true
    if "${MCP_ADD[@]}" >/dev/null; then
      echo "    Registered json2pptx with Claude Code (user scope)"
    else
      echo "    WARNING: 'claude mcp add' failed. Register manually with:"
      echo "      ${MCP_ADD[*]}"
    fi
  else
    echo "    Claude Code CLI ('claude') not found on PATH. Register the server with:"
    echo "      ${MCP_ADD[*]}"
  fi
fi

# --- Verify ---

echo ""
echo "==> Verifying..."
if "$PREFIX/bin/json2pptx" version 2>/dev/null; then
  echo "    Binary OK"
else
  echo "WARNING: json2pptx version check failed"
fi

# --- Summary ---

echo ""
echo "==> Done!"
echo ""
echo "  Binaries:  $PREFIX/bin/"
if [[ "$SKIP_TEMPLATES" == false ]]; then
  echo "  Templates: $TEMPLATES_DIR/"
fi
if [[ "$SKIP_SKILL" == false ]]; then
  echo "  Skills:    every agent host's skills directory (json2pptx skill status)"
fi
if [[ "$SKIP_MCP" == false ]]; then
  echo "  MCP:       json2pptx (Claude Code user scope; see: claude mcp get json2pptx)"
fi

# PATH warning
if [[ ":$PATH:" != *":$PREFIX/bin:"* ]]; then
  echo ""
  echo "WARNING: $PREFIX/bin is not in your PATH."
  echo "         Add to your shell profile:"
  echo ""
  echo "    export PATH=\"$PREFIX/bin:\$PATH\""
fi
