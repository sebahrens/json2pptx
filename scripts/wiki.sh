#!/bin/sh
# Dedicated llm-wiki companion (engine: JSON2PPTX_WIKI_ENGINE, default llm-wiki): never reads/writes the user's global registry.
set -eu
script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
source_root=${JSON2PPTX_WIKI_REPO:-"$script_dir/.."}
if [ ! -f "$source_root/wiki.toml" ]; then
    source_root="$script_dir/../share/json2pptx"
fi
source_root=$(CDPATH='' cd -- "$source_root" && pwd)
engine=${JSON2PPTX_WIKI_ENGINE:-llm-wiki}
if ! command -v "$engine" >/dev/null 2>&1; then
    echo 'No llm-wiki engine found. Install llm-wiki (github.com/geronimo-iia/llm-wiki), link a compatible engine as llm-wiki on PATH, or set JSON2PPTX_WIKI_ENGINE to its executable.' >&2
    exit 1
fi
# Accept any engine by its reported version (the last word of --version), not
# by the name it prints: 0.5.x or a 1.x release.
engine_version=$("$engine" --version 2>/dev/null | awk 'NR == 1 {print $NF}') || engine_version=''
case "$engine_version" in
    0.5.*|1.[0-9]*) ;;
    *)
        echo "This wiki integration supports llm-wiki engine versions 0.5.x and 1.x; '$engine' reports '${engine_version:-no version}'." >&2
        exit 1
        ;;
esac
# `ingest --full` (validate every page, not only git-changed ones) exists only
# in some engines; pass it only where `ingest --help` lists it.
ingest_full=''
if "$engine" ingest --help 2>&1 | grep -q -e '--full'; then
    ingest_full='--full'
fi
# HTTP serving is allowed only on an engine that enforces a bearer token. Probe
# by asking the engine to accept the serve.http_token key in a throwaway config:
# engines without token support reject it as an unknown key.
http_requested=''
if [ -n "${JSON2PPTX_WIKI_HTTP_BIND:-}" ]; then http_requested=1; fi
for arg in "$@"; do
    if [ "$arg" = '--http' ]; then http_requested=1; fi
done
if [ -n "$http_requested" ]; then
    probe_dir=$(mktemp -d)
    if ! "$engine" --config "$probe_dir/config.toml" config set --global serve.http_token probe-probe-probe-probe-probe-0000 >/dev/null 2>&1; then
        rm -rf "$probe_dir"
        echo "Refusing HTTP serving: '$engine' cannot enforce a bearer token (no serve.http_token setting) and would listen unauthenticated. Use stdio, use an engine that supports serve.http_token, or put an authenticating proxy in front." >&2
        exit 1
    fi
    rm -rf "$probe_dir"
fi
# State directory, first match wins: JSON2PPTX_WIKI_STATE_DIR, then
# JSON2PPTX_STATE_DIR/wiki, then JSON2PPTX_HOME/state/wiki, then the per-OS
# state directory of `json2pptx paths --kind state` plus /wiki (macOS
# ~/Library/Application Support/json2pptx/state, Windows under Git Bash
# %LOCALAPPDATA%/json2pptx/state, elsewhere $XDG_STATE_HOME or
# ~/.local/state, then /json2pptx). A directory an earlier launcher already
# used (the XDG path on macOS, ~/.json2pptx/wiki) is kept when the per-OS one is
# not there yet, so existing state is never orphaned.
if [ -n "${JSON2PPTX_WIKI_STATE_DIR:-}" ]; then
    state_dir=$JSON2PPTX_WIKI_STATE_DIR
elif [ -n "${JSON2PPTX_STATE_DIR:-}" ]; then
    state_dir=$JSON2PPTX_STATE_DIR/wiki
elif [ -n "${JSON2PPTX_HOME:-}" ]; then
    state_dir=$JSON2PPTX_HOME/state/wiki
else
    xdg_state=${XDG_STATE_HOME:-"$HOME/.local/state"}/json2pptx/wiki
    case "$(uname -s 2>/dev/null)" in
        Darwin) state_dir="$HOME/Library/Application Support/json2pptx/state/wiki" ;;
        MINGW*|MSYS*|CYGWIN*) state_dir=${LOCALAPPDATA:-"$HOME/AppData/Local"}/json2pptx/state/wiki ;;
        *) state_dir=$xdg_state ;;
    esac
    if [ ! -d "$state_dir" ]; then
        for previous in "$xdg_state" "$HOME/.json2pptx/wiki"; do
            if [ -d "$previous" ]; then state_dir=$previous; break; fi
        done
    fi
fi
# Extra pages: a deployment overlay of Markdown pages (llm-wiki frontmatter)
# searched beside the bundled pages in the same space. Directories, in order:
# JSON2PPTX_WIKI_EXTRA_DIR (must exist), else the per-OS data directory's
# wiki-extra (JSON2PPTX_DATA_DIR/wiki-extra, JSON2PPTX_HOME/data/wiki-extra,
# ~/Library/Application Support/json2pptx/wiki-extra, %LOCALAPPDATA%/json2pptx/
# wiki-extra, $XDG_DATA_HOME or ~/.local/share, then /json2pptx/wiki-extra;
# the legacy ~/.json2pptx/wiki-extra when the per-OS one is not there), and the
# wiki-extra directory `make install-wiki WIKI_EXTRA=<dir>` packaged beside the
# bundle. Pages stay opaque; a path that collides with a bundled page, or one
# extra directory with another, fails the launch.
extra_dirs=''
if [ -n "${JSON2PPTX_WIKI_EXTRA_DIR:-}" ]; then
    if [ ! -d "$JSON2PPTX_WIKI_EXTRA_DIR" ]; then
        echo "JSON2PPTX_WIKI_EXTRA_DIR is not a directory: $JSON2PPTX_WIKI_EXTRA_DIR" >&2
        exit 1
    fi
    extra_dirs=$JSON2PPTX_WIKI_EXTRA_DIR
else
    if [ -n "${JSON2PPTX_DATA_DIR:-}" ]; then
        user_extra=$JSON2PPTX_DATA_DIR/wiki-extra
    elif [ -n "${JSON2PPTX_HOME:-}" ]; then
        user_extra=$JSON2PPTX_HOME/data/wiki-extra
    else
        case "$(uname -s 2>/dev/null)" in
            Darwin) user_extra="$HOME/Library/Application Support/json2pptx/wiki-extra" ;;
            MINGW*|MSYS*|CYGWIN*) user_extra=${LOCALAPPDATA:-"$HOME/AppData/Local"}/json2pptx/wiki-extra ;;
            *) user_extra=${XDG_DATA_HOME:-"$HOME/.local/share"}/json2pptx/wiki-extra ;;
        esac
        if [ ! -d "$user_extra" ] && [ -d "$HOME/.json2pptx/wiki-extra" ]; then
            user_extra="$HOME/.json2pptx/wiki-extra"
        fi
    fi
    if [ -d "$user_extra" ]; then extra_dirs=$user_extra; fi
fi
if [ -d "$source_root/wiki-extra" ]; then
    extra_dirs="${extra_dirs:+$extra_dirs
}$source_root/wiki-extra"
fi
mkdir -p "$state_dir"
state_dir=$(CDPATH='' cd -- "$state_dir" && pwd)
repo_root="$state_dir/repository"
source_fingerprint=$(
    cd "$source_root"
    { cksum wiki.toml; find schemas docs/wiki -type f -print | LC_ALL=C sort | while IFS= read -r file; do cksum "$file"; done; } | cksum | awk '{print $1 ":" $2}'
)
# Seed in a sibling directory and publish only a complete workspace. A lock
# prevents concurrent initializers from nesting/overwriting the other's tree.
if [ ! -f "$repo_root/.json2pptx-wiki-ready" ]; then
    seed_lock="$state_dir/.seed-lock"
    if ! mkdir "$seed_lock" 2>/dev/null; then
        echo 'Wiki initialization is already in progress; retry after it completes. Existing state was retained.' >&2
        exit 1
    fi
    seed_dir=""
    cleanup_seed() {
        if [ -n "$seed_dir" ]; then rm -rf "$seed_dir"; fi
        rmdir "$seed_lock" 2>/dev/null || true
    }
    trap cleanup_seed EXIT HUP INT TERM
    if [ ! -f "$repo_root/.json2pptx-wiki-ready" ]; then
        if [ -e "$repo_root" ]; then
            echo 'Existing unrecognized wiki workspace retained; choose a fresh JSON2PPTX_WIKI_STATE_DIR.' >&2
            exit 1
        fi
        seed_dir=$(mktemp -d "$state_dir/.repository.XXXXXX")
        sed 's|^wiki_root = .*|wiki_root = "wiki"|' "$source_root/wiki.toml" > "$seed_dir/wiki.toml"
        cp -R "$source_root/schemas" "$seed_dir/schemas"
        cp -R "$source_root/docs/wiki" "$seed_dir/wiki"
        git init -q "$seed_dir"
        printf '%s\n' "$source_fingerprint" > "$seed_dir/.json2pptx-wiki-source-fingerprint"
        printf '%s\n' 'json2pptx llm-wiki runtime snapshot' > "$seed_dir/.json2pptx-wiki-ready"
        mv "$seed_dir" "$repo_root"
        seed_dir=""
    fi
    cleanup_seed
    trap - EXIT HUP INT TERM
fi
if [ ! -d "$repo_root/wiki" ]; then
    echo 'Incompatible existing wiki state; choose a fresh JSON2PPTX_WIKI_STATE_DIR. Existing files were retained.' >&2
    exit 1
fi
previous_fingerprint=$(cat "$repo_root/.json2pptx-wiki-source-fingerprint" 2>/dev/null || true)
if [ "$previous_fingerprint" != "$source_fingerprint" ]; then
    echo 'Bundled wiki source changed. Runtime edits were retained; use a fresh JSON2PPTX_WIKI_STATE_DIR to adopt the new bundle, then merge reviewed local edits.' >&2
fi
config="$state_dir/config.toml"
# This config is owned solely by this wrapper. The runtime registry contains
# resolved absolute paths; only portable relative configuration is committed.
umask 077
refresh_lock="$state_dir/.refresh-lock"
if ! mkdir "$refresh_lock" 2>/dev/null; then
    echo 'Wiki refresh is already in progress; retry after it completes. Existing state was retained.' >&2
    exit 1
fi
settings=$(mktemp "$state_dir/.settings.XXXXXX")
cleanup_refresh() {
    rm -f "$settings"
    rmdir "$refresh_lock" 2>/dev/null || true
}
trap cleanup_refresh EXIT HUP INT TERM
# Overlay the extra pages onto the runtime copy (after the bundled pages, which
# this never touches). Pages copied by an earlier run are listed in a manifest,
# so a page removed from the extra directory disappears here too, and anything
# else already under wiki/ is a collision. Skipped when nothing changed.
extra_manifest="$repo_root/.json2pptx-wiki-extra-files"
extra_stamp="$repo_root/.json2pptx-wiki-extra-fingerprint"
tab=$(printf '\t')
sync_extra_pages() {
    plan=$(mktemp "$state_dir/.extra-plan.XXXXXX")
    printf '%s\n' "$extra_dirs" | while IFS= read -r dir; do
        [ -n "$dir" ] || continue
        (cd "$dir" && find . -type f -name '*.md' -print | LC_ALL=C sort) | while IFS= read -r rel; do
            printf '%s\t%s\n' "${rel#./}" "$dir/${rel#./}"
        done
    done > "$plan"
    stamp=$(while IFS="$tab" read -r rel src; do printf '%s ' "$rel"; cksum < "$src"; done < "$plan" | cksum | awk '{print $1 ":" $2}')
    if [ "$stamp" = "$(cat "$extra_stamp" 2>/dev/null || true)" ]; then rm -f "$plan"; return 0; fi
    duplicate=$(cut -f1 "$plan" | LC_ALL=C sort | uniq -d | head -n 1)
    if [ -n "$duplicate" ]; then
        rm -f "$plan"
        echo "Extra wiki page '$duplicate' exists in more than one extra directory; rename one." >&2
        return 1
    fi
    while IFS="$tab" read -r rel src; do
        if [ -e "$repo_root/wiki/$rel" ] && ! grep -Fxq -- "$rel" "$extra_manifest" 2>/dev/null; then
            rm -f "$plan"
            echo "Extra wiki page '$rel' collides with a bundled page; rename it." >&2
            return 1
        fi
    done < "$plan"
    if [ -f "$extra_manifest" ]; then
        while IFS= read -r old; do
            rm -f "$repo_root/wiki/$old"
            old_dir=$(dirname -- "$old")
            if [ "$old_dir" != . ]; then (cd "$repo_root/wiki" && rmdir -p "$old_dir" 2>/dev/null) || true; fi
        done < "$extra_manifest"
    fi
    : > "$extra_manifest"
    while IFS="$tab" read -r rel src; do
        mkdir -p "$(dirname -- "$repo_root/wiki/$rel")"
        cp "$src" "$repo_root/wiki/$rel"
        printf '%s\n' "$rel" >> "$extra_manifest"
    done < "$plan"
    printf '%s\n' "$stamp" > "$extra_stamp"
    rm -f "$plan"
}
sync_extra_pages || exit 1
cat > "$settings" <<'CONFIG'
[ingest]
auto_commit = false
[logging]
log_path = ""
CONFIG
if [ -n "${JSON2PPTX_WIKI_HTTP_BIND:-}" ]; then
    if [ "$JSON2PPTX_WIKI_HTTP_BIND" != '0.0.0.0' ]; then
        echo 'JSON2PPTX_WIKI_HTTP_BIND supports only the explicit container bind 0.0.0.0.' >&2
        exit 1
    fi
    if ! printf '%s' "${JSON2PPTX_WIKI_HTTP_TOKEN:-}" | grep -Eq '^[A-Za-z0-9._~-]{32,}$'; then
        echo 'Set JSON2PPTX_WIKI_HTTP_TOKEN to at least 32 letters, digits, or ._~- characters.' >&2
        exit 1
    fi
    printf '\n[serve]\nhttp_bind = "0.0.0.0"\nhttp_allowed_hosts = ["localhost", "127.0.0.1", "::1", "wiki"]\nhttp_token = "%s"\n' "$JSON2PPTX_WIKI_HTTP_TOKEN" >> "$settings"
fi

# Compare the desired settings and the registered config. Re-register only
# after an actual change (including switching HTTP authentication off again).
registered="$state_dir/.registered-config"
config_fingerprint() {
    { cat "$settings"; printf '\n%s\n' "$repo_root"; cat "$config" 2>/dev/null || true; } | cksum
}
if [ ! -f "$config" ] || [ "$(cat "$registered" 2>/dev/null || true)" != "$(config_fingerprint)" ]; then
    cp "$settings" "$config"
    "$engine" --config "$config" spaces register "$repo_root" --name json2pptx --wiki-root wiki >&2
    config_fingerprint > "$registered"
fi
runtime_fingerprint() {
    (
        cd "$repo_root"
        { cksum wiki.toml; find schemas wiki -type f -print | LC_ALL=C sort | while IFS= read -r file; do cksum "$file"; done; } | cksum
    )
}
indexed="$state_dir/.indexed-content"
current_content=$(runtime_fingerprint)
if [ "$(cat "$indexed" 2>/dev/null || true)" != "$current_content" ] ||
   [ ! -f "$state_dir/indexes/json2pptx/state.toml" ] ||
   [ ! -f "$state_dir/indexes/json2pptx/search-index/meta.json" ]; then
    # Publish the cache stamp only after strict validation, indexing and lint.
    # A failed refresh must be retried even if the input is then restored.
    rm -f "$indexed"
    "$engine" --config "$config" --wiki json2pptx ingest . ${ingest_full:+"$ingest_full"} --dry-run --format json >&2
    "$engine" --config "$config" --wiki json2pptx ingest . ${ingest_full:+"$ingest_full"} --format json >&2
    "$engine" --config "$config" --wiki json2pptx lint --severity error --format json >&2
    if [ "$current_content" != "$(runtime_fingerprint)" ]; then
        echo 'Wiki content changed during refresh; retry to index a stable snapshot.' >&2
        exit 1
    fi
    printf '%s\n' "$current_content" > "$indexed"
fi
cleanup_refresh
trap - EXIT HUP INT TERM
if [ "${1:-}" = init ]; then exit 0; fi
if [ "$#" -eq 0 ]; then set -- serve; fi
cd "$repo_root"
exec "$engine" --config "$config" --wiki json2pptx "$@"
