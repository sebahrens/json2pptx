#!/usr/bin/env bash
# Emit job gates and package selection from the same Git comparison.
set -euo pipefail

scripts_dir="$(cd "$(dirname "$0")" && pwd)"
head_sha="${GITHUB_SHA:?}"
event="${EVENT:?}"
base=""

case "$event" in
  pull_request)
    base="${PR_BASE:-}"
    ;;
  push)
    # A scheduled run can succeed without running tests when main is idle.
    # Push and manual runs are eligible baselines.
    if candidates="$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/ci.yml/runs?branch=main&status=success&per_page=30" \
          --jq '.workflow_runs[] | select(.event == "push" or .event == "workflow_dispatch") | .head_sha')"; then
      while IFS= read -r sha; do
        if [[ -n "$sha" && "$sha" != "$head_sha" ]] &&
            git merge-base --is-ancestor "$sha" "$head_sha" 2>/dev/null; then
          base="$sha"
          break
        fi
      done <<<"$candidates"
    fi
    ;;
esac

if [[ "$event" == schedule ]] && [[ $(( $(date +%s) - $(git log -1 --format=%ct "$head_sha") )) -ge 90000 ]]; then
  echo "No commit in the last 25 hours. Skipping scheduled checks." >&2
  printf 'go=false\nsvggen=false\nbuild=false\nall=false\npackages=\ncmd=false\ncmd_run=\nsvggen_packages=\ninternal=\ncorpus=false\nrender_truth=false\nrender=false\n'
  exit 0
fi

all_checks() {
  printf 'go=true\nsvggen=true\nbuild=true\nall=true\npackages=\ncmd=true\ncmd_run=\nsvggen_packages=\ninternal=\ncorpus=true\nrender_truth=true\nrender=true\n'
}

if [[ -z "$base" ]] || ! git merge-base --is-ancestor "$base" "$head_sha" 2>/dev/null; then
  echo "No comparable base for $event. Running all checks." >&2
  all_checks
  exit 0
fi

echo "Selecting checks for $base..$head_sha" >&2
paths="$("$scripts_dir/ci_changed_paths.sh" "$base" "$head_sha")"
affected="$("$scripts_dir/affected_packages.sh" "$base" "$head_sha" --github-output --explain)"
if grep -qx 'all=true' <<<"$affected"; then
  all_checks
  exit 0
fi
printf '%s\n' "$paths"
render=false
if grep -qE '^(internal=.+|svggen=.+|render_truth=true)$' <<<"$affected"; then
  render=true
fi
# Keep the svggen job gate and its affected-package list in separate outputs.
while IFS= read -r output; do
  case "$output" in
    svggen=*) printf 'svggen_packages=%s\n' "${output#svggen=}" ;;
    *) printf '%s\n' "$output" ;;
  esac
done <<<"$affected"
printf 'render=%s\n' "$render"
