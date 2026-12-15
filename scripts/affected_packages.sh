#!/usr/bin/env bash
# The Go packages a change affects, so CI and developers test those and not
# the whole repository.
#
#   scripts/affected_packages.sh <base-ref> [head-ref] [options]
#
# Prints, one import path per line, every package (root module and svggen)
# whose tests a change between <base-ref> and <head-ref> (default HEAD; the
# word WORKTREE also counts uncommitted and untracked work) can alter, or the
# single line ALL when the change touches something every test depends on
# (go.mod, go.sum, the workflows, this script, the lint config). The rules are
# in affected_packages.py; in short: the reverse-dependency closure of the
# changed packages, with non-Go files mapped to the packages that embed or read
# them, and a path no package owns counted against every package whose Go
# source names it.
#
# Options:
#   --github-output  print name=value lines for $GITHUB_OUTPUT instead
#                    (all, packages, cmd, svggen, internal, corpus)
#   --corpus         print true|false: does the change reach the generation
#                    pipeline the corpus-headless and render-truth tests run
#   --explain        say on stderr why each package was selected
#
# Any failure prints ALL (all=true): running too much is the safe failure.
set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
if python3 -I "$here/affected_packages.py" "$@"; then
  exit 0
fi
echo "affected_packages.sh: analysis failed, falling back to everything" >&2
case " $* " in
  *" --github-output "*) printf 'all=true\npackages=\ncmd=true\nsvggen=true\ninternal=\ncorpus=true\n' ;;
  *" --corpus "*) echo true ;;
  *) echo ALL ;;
esac
exit 0
