#!/bin/sh
# install.sh — Install json2pptx binary, Claude Code skill, and MCP config.
#
# Usage:
#   ./install.sh                       # Install to ~/.local
#   ./install.sh --prefix /usr/local   # Install to /usr/local (needs sudo)
#   ./install.sh --skip-skill          # Binary only, no Claude skill
#   ./install.sh --skip-mcp            # Skip MCP server config
#   ./install.sh --template my.pptx    # Also install this template (repeatable)
#
# This script is POSIX sh compatible (no bashisms).

set -eu

# Defaults
PREFIX="$HOME/.local"
SKIP_SKILL=false
SKIP_MCP=false
# SKIP_FONTS=1 in the environment works like --skip-fonts.
if [ "${SKIP_FONTS:-}" = 1 ]; then SKIP_FONTS=true; else SKIP_FONTS=false; fi
# Extra templates, newline separated (POSIX sh has no arrays).
EXTRA_TEMPLATES=""

# Resolve the directory this script lives in
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# Parse arguments
while [ $# -gt 0 ]; do
  case "$1" in
    --prefix)
      PREFIX="$2"
      shift 2
      ;;
    --skip-skill)
      SKIP_SKILL=true
      shift
      ;;
    --skip-mcp)
      SKIP_MCP=true
      shift
      ;;
    --skip-fonts)
      SKIP_FONTS=true
      shift
      ;;
    --template)
      if [ $# -lt 2 ]; then echo "--template needs a .pptx file" >&2; exit 1; fi
      EXTRA_TEMPLATES="$EXTRA_TEMPLATES$2
"
      shift 2
      ;;
    -h|--help)
      cat <<'USAGE'
Usage: ./install.sh [OPTIONS]

Options:
  --prefix DIR    Install prefix (default: ~/.local)
  --skip-skill    Don't install Claude Code skill
  --skip-mcp      Don't install MCP server config
  --skip-fonts    Don't install the Carlito font (also SKIP_FONTS=1)
  --template FILE Also install this template (repeatable; validated first)
  -h, --help      Show this help

Installs:
  $PREFIX/bin/json2pptx-wiki               POSIX companion launcher (engine installed separately)
  $PREFIX/share/json2pptx                  Portable wiki source, schemas, deployment guide
  $PREFIX/bin/json2pptx                    CLI binary (also serves as MCP server)
  every agent host's skills directory      Skills (unless --skip-skill; json2pptx skill install --host all)
  claude mcp add --scope user json2pptx    MCP server registration (unless --skip-mcp)
USAGE
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

echo "==> json2pptx installer"
echo "    prefix: $PREFIX"
echo ""

# --- Install binary ---

# install_file SRC DEST MODE: replace DEST without writing into it. A running
# json2pptx (an MCP client holds it open) makes cp into the file fail with
# "Text file busy"; copying beside it and renaming over it works. Where the
# rename is refused (Git Bash), the running file is moved aside to DEST.old,
# which the next install removes.
install_file() {
  rm -f "$2.old" 2>/dev/null || true
  tmp=$(mktemp "$2.XXXXXX") || return 1
  if ! { cp "$1" "$tmp" && chmod "$3" "$tmp"; }; then
    rm -f "$tmp"
    return 1
  fi
  if ! mv -f "$tmp" "$2" 2>/dev/null; then
    if mv -f "$2" "$2.old" 2>/dev/null && mv -f "$tmp" "$2"; then
      return 0
    fi
    rm -f "$tmp"
    return 1
  fi
}

echo "==> Installing binary..."
mkdir -p -m 0755 "$PREFIX/bin"

# Support both old (md2pptx) and new (json2pptx) binary names in archive
if [ -f "$SCRIPT_DIR/bin/json2pptx" ]; then
  BIN_SRC="$SCRIPT_DIR/bin/json2pptx"
elif [ -f "$SCRIPT_DIR/bin/md2pptx" ]; then
  BIN_SRC="$SCRIPT_DIR/bin/md2pptx"
else
  echo "ERROR: No binary found in archive." >&2
  exit 1
fi
if ! install_file "$BIN_SRC" "$PREFIX/bin/json2pptx" 0755; then
  echo "ERROR: could not replace $PREFIX/bin/json2pptx" >&2
  exit 1
fi
echo "    $PREFIX/bin/json2pptx"

# Where templates go is the binary's answer (`json2pptx paths`), so this
# script, the MCP registration and `json2pptx skill install` agree: the
# directory already in use (an existing ~/.json2pptx keeps its templates), else
# the per-OS one. An older binary falls back to the pre-resolver directory.
TEMPLATES_DIR=$("$PREFIX/bin/json2pptx" paths --kind templates --install-dir 2>/dev/null || true)
TEMPLATES_DIR=${TEMPLATES_DIR:-"$HOME/.json2pptx/templates"}

# --- Install the companion source bundle (the engine is installed separately) ---
if [ -d "$SCRIPT_DIR/wiki-source" ]; then
  mkdir -p -m 0755 "$PREFIX/share"
  JSON2PPTX_WIKI_REPO="$SCRIPT_DIR/wiki-source" sh "$SCRIPT_DIR/wiki-source/scripts/stage-wiki.sh" "$PREFIX/share/json2pptx"
  install_file "$SCRIPT_DIR/wiki-source/scripts/wiki.sh" "$PREFIX/bin/json2pptx-wiki" 0755
  echo "    Wiki: $PREFIX/share/json2pptx (connect json2pptx-wiki serve after installing an llm-wiki engine, 0.5.x or 1.x)"
fi

# --- Install templates (lean distribution) ---

if [ -d "$SCRIPT_DIR/templates" ]; then
  echo ""
  echo "==> Installing templates..."
  mkdir -p "$TEMPLATES_DIR"
  cp "$SCRIPT_DIR/templates/"*.pptx "$TEMPLATES_DIR/"
  if [ -d "$SCRIPT_DIR/templates/previews" ]; then
    cp -R "$SCRIPT_DIR/templates/previews" "$TEMPLATES_DIR/"
  fi
  TEMPLATE_COUNT=$(ls -1 "$SCRIPT_DIR/templates/"*.pptx | wc -l)
  echo "    $TEMPLATES_DIR/ ($TEMPLATE_COUNT templates)"
fi

# Extra templates: a deployment's own .pptx, validated by the binary first.
if [ -n "$EXTRA_TEMPLATES" ]; then
  echo ""
  echo "==> Installing extra templates..."
  mkdir -p "$TEMPLATES_DIR"
  printf '%s' "$EXTRA_TEMPLATES" | while IFS= read -r template; do
    [ -n "$template" ] || continue
    if [ ! -f "$template" ]; then
      echo "ERROR: template not found: $template" >&2
      exit 1
    fi
    if ! "$PREFIX/bin/json2pptx" validate-template "$template" >/dev/null; then
      echo "ERROR: $template failed 'json2pptx validate-template'; not installed." >&2
      exit 1
    fi
    cp "$template" "$TEMPLATES_DIR/"
    echo "    $TEMPLATES_DIR/$(basename "$template")"
  done
fi

# --- Install the Carlito font ---
# Carlito is the metric-compatible clone of Calibri; without it a Calibri
# template renders in LibreOffice wider than the engine measured. The binary
# carries the faces and writes them to the per-user font directory
# (`json2pptx fonts --install-dir`); skip with --skip-fonts or SKIP_FONTS=1
# (air-gapped or managed hosts).

if [ "$SKIP_FONTS" = false ]; then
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

if [ "$SKIP_SKILL" = false ]; then
  echo ""
  echo "==> Installing Claude Code skills..."

  # Clean up old skill name if present
  OLD_SKILL_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills/make-slides"
  if [ -d "$OLD_SKILL_DIR" ]; then
    rm -rf "$OLD_SKILL_DIR"
    echo "    Removed old skill: $OLD_SKILL_DIR"
  fi

  # The binary installs the skills it carries (every skill, the references
  # snapshot, version stamps) into the skills directory of every agent host it
  # finds: claude, codex, agents ($CLAUDE_CONFIG_DIR and $CODEX_HOME honoured).
  if "$PREFIX/bin/json2pptx" skill install --host all >/dev/null; then
    echo "    Installed. Check with: $PREFIX/bin/json2pptx skill status"
  else
    echo "    WARNING: 'json2pptx skill install --host all' failed"
  fi
fi

# --- Install MCP config ---

if [ "$SKIP_MCP" = false ]; then
  echo ""
  echo "==> Configuring MCP server..."

  BINARY_PATH="$PREFIX/bin/json2pptx"

  # Claude Code reads user-scope MCP servers from ~/.claude.json, managed by
  # `claude mcp add --scope user` (it does not read ~/.claude/mcp.json).
  if command -v claude >/dev/null 2>&1; then
    claude mcp remove --scope user json2pptx >/dev/null 2>&1 || true
    if claude mcp add --scope user json2pptx -- "$BINARY_PATH" mcp --templates-dir "$TEMPLATES_DIR" --output ./output >/dev/null; then
      echo "    Registered json2pptx with Claude Code (user scope)"
    else
      echo "    WARNING: 'claude mcp add' failed. Register manually with:"
      echo "      claude mcp add --scope user json2pptx -- \"$BINARY_PATH\" mcp --templates-dir \"$TEMPLATES_DIR\" --output ./output"
    fi
  else
    echo "    Claude Code CLI ('claude') not found on PATH. Register the server with:"
    echo "      claude mcp add --scope user json2pptx -- \"$BINARY_PATH\" mcp --templates-dir \"$TEMPLATES_DIR\" --output ./output"
  fi
fi

# --- Verify ---

echo ""
echo "==> Verifying..."
if "$PREFIX/bin/json2pptx" version >/dev/null 2>&1; then
  VERSION_OUT=$("$PREFIX/bin/json2pptx" version 2>&1)
  echo "    $VERSION_OUT"
else
  echo "    WARNING: json2pptx version check failed."
fi

# --- Summary ---

echo ""
echo "==> Done!"
echo ""
echo "  Binary:    $PREFIX/bin/json2pptx"
if [ -d "$SCRIPT_DIR/templates" ]; then
  echo "  Templates: $TEMPLATES_DIR/"
fi
if [ "$SKIP_SKILL" = false ]; then
  echo "  Skills:    every agent host's skills directory (json2pptx skill status)"
fi
if [ "$SKIP_MCP" = false ]; then
  echo "  MCP:       json2pptx (Claude Code user scope; see: claude mcp get json2pptx)"
fi

# PATH warning
case ":${PATH:-}:" in
  *":$PREFIX/bin:"*) ;;
  *)
    echo ""
    echo "NOTE: $PREFIX/bin is not in your PATH."
    echo "      Add to your shell profile:"
    echo ""
    echo "    export PATH=\"$PREFIX/bin:\$PATH\""
    ;;
esac
