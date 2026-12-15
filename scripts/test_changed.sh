#!/usr/bin/env bash
# Runs the tests a change affects, the local counterpart of the push CI's
# selection (scripts/affected_packages.sh): the affected packages of both
# modules with -short -race, and with the integration tag, so the tests that
# only build under it (the corpus and render-truth tests among them) run too.
#
#   scripts/test_changed.sh [base-ref]      (default origin/main)
#
# Uncommitted and untracked work counts as part of the change. A change that
# reaches everything (go.mod, the workflows, the CI scripts) runs the whole
# short suite. Environment: TESTFLAGS replaces "-short -race".
set -euo pipefail
cd "$(dirname "$0")/.."

base="${1:-origin/main}"
flags="${TESTFLAGS:--short -race}"
mod="github.com/sebahrens/json2pptx"

# The merge base, so work on a branch is compared with where it left main.
if mb="$(git merge-base "$base" HEAD 2>/dev/null)"; then base="$mb"; fi

out="$(scripts/affected_packages.sh "$base" WORKTREE --github-output --explain)"
get() { printf '%s\n' "$out" | sed -n "s/^$1=//p"; }

# shellcheck disable=SC2086 # flags and package lists are word lists
if [ "$(get all)" = "true" ]; then
  echo "The change reaches everything: running the whole suite."
  go test -tags=integration $flags ./...
  (cd svggen && go test -tags=integration $flags ./...)
  exit 0
fi

pkgs="$(get packages)"
sv="$(get svggen)"
cmd="$(get cmd)"
run="$(get cmd_run)"
echo "Affected: $(echo "$pkgs" | wc -w | tr -d ' ') root packages${cmd:+, cmd/json2pptx=$cmd}${run:+ (narrowed to $run)}, $(echo "$sv" | wc -w | tr -d ' ') svggen packages"

# shellcheck disable=SC2086 # package lists and flags are word lists
{
  if [ -n "${pkgs// /}" ]; then go test -tags=integration $flags $pkgs; fi
  if [ "$cmd" = "true" ]; then go test -tags=integration $flags ${run:+-run "$run"} "$mod/cmd/json2pptx"; fi
  if [ -n "$sv" ]; then (cd svggen && go test -tags=integration $flags $sv); fi
}
