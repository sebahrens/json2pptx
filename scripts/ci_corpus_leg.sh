#!/usr/bin/env bash
# Runs leg K of N of the corpus-headless job: the tests of cmd/json2pptx that
# CI runs with the integration tag and without -short or -race, spread over N
# runners by measured duration.
#
#   scripts/ci_corpus_leg.sh K N
#
# The work is the top-level tests whose name matches Corpus|AcrossTemplates
# and the subtests of TestShortReducedMatricesCorpus (the short-sensitive
# tests, each a subtest named after the test). scripts/ci_corpus_durations.txt
# weighs them ("seconds Name", "Matrices/TestX" for a subtest); items go
# longest first onto the lightest leg, so every leg computes the same
# assignment and keeps its own share. A test the table does not list (a new
# one, or under half a second) runs in the last leg, so a stale table costs
# balance and never coverage: every test of the selection is in exactly one
# leg.
#
#   CORPUS_PLAN_ONLY=1   print this leg's items, one per line, and exit
#   CORPUS_TIMEOUT       go test timeout per invocation (default 35m)
set -euo pipefail
export LC_ALL=C

K="${1:?usage: ci_corpus_leg.sh K N}"
N="${2:?usage: ci_corpus_leg.sh K N}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TABLE="${CORPUS_DURATIONS:-$ROOT/scripts/ci_corpus_durations.txt}"
TIMEOUT="${CORPUS_TIMEOUT:-35m}"
MATRICES="TestShortReducedMatricesCorpus"
LAST=$((N - 1))
if [ "$K" -lt 0 ] || [ "$K" -ge "$N" ]; then echo "leg $K of $N does not exist" >&2; exit 2; fi

WORK="$(mktemp -d)"
BIN="$WORK/json2pptx.test"
(cd "$ROOT" && go test -tags=integration -c -o "$BIN" ./cmd/json2pptx)

# Top-level tests the binary has in the selection, and the table's weights.
(cd "$ROOT/cmd/json2pptx" && "$BIN" -test.list 'Corpus|AcrossTemplates') | grep '^Test' | grep -vx "$MATRICES" | sort >"$WORK/listed.txt"

# "<leg> <item>" for every table item, longest first onto the lightest leg.
grep -v '^[[:space:]]*#' "$TABLE" | awk 'NF >= 2' | sort -k1,1nr -k2,2 |
  awk -v n="$N" '
    BEGIN { for (i = 0; i < n; i++) load[i] = 0 }
    { best = 0; for (i = 1; i < n; i++) if (load[i] < load[best]) best = i
      load[best] += $1; print best, $2 }
    END { for (i = 0; i < n; i++) printf "leg %d: %.0fs predicted\n", i, load[i] > "/dev/stderr" }
  ' >"$WORK/assign.txt"

# Top-level: mine from the table (when the binary still has them), plus, in
# the last leg, every listed test the table lacks.
awk -v k="$K" '$1 == k && $2 !~ /^Matrices\// { print $2 }' "$WORK/assign.txt" | sort >"$WORK/mine.txt"
comm -12 "$WORK/mine.txt" "$WORK/listed.txt" >"$WORK/top.txt"
if [ "$K" -eq "$LAST" ]; then
  awk '$2 !~ /^Matrices\// { print $2 }' "$WORK/assign.txt" | sort >"$WORK/known.txt"
  comm -13 "$WORK/known.txt" "$WORK/listed.txt" >>"$WORK/top.txt"
fi
# Matrices: mine by name; the last leg instead skips every other leg's subtests
# so that unlisted ones run there.
awk -v k="$K" '$1 == k && $2 ~ /^Matrices\// { sub(/^Matrices\//, "", $2); print $2 }' "$WORK/assign.txt" | sort >"$WORK/sub-mine.txt"
awk -v k="$K" '$1 != k && $2 ~ /^Matrices\// { sub(/^Matrices\//, "", $2); print $2 }' "$WORK/assign.txt" | sort >"$WORK/sub-other.txt"

join_alt() { paste -s -d '|' -; }
echo "leg $K of $N: $(wc -l <"$WORK/top.txt" | tr -d ' ') top-level tests, matrices subtests: $(if [ "$K" -eq "$LAST" ]; then echo "all but $(wc -l <"$WORK/sub-other.txt" | tr -d ' ') of the others"; else wc -l <"$WORK/sub-mine.txt" | tr -d ' '; fi)"
if [ "${CORPUS_PLAN_ONLY:-0}" = "1" ]; then
  cat "$WORK/top.txt"
  if [ "$K" -eq "$LAST" ]; then
    echo "$MATRICES/* except:"; sed 's/^/  /' "$WORK/sub-other.txt"
  else
    sed "s|^|$MATRICES/|" "$WORK/sub-mine.txt"
  fi
  exit 0
fi

cd "$ROOT/cmd/json2pptx"
run() { echo "+ $BIN $*"; "$BIN" -test.v -test.count=1 -test.timeout="$TIMEOUT" "$@"; }
rc=0
if [ -s "$WORK/top.txt" ]; then
  run -test.run "^($(join_alt <"$WORK/top.txt"))\$" || rc=1
fi
if [ "$K" -eq "$LAST" ]; then
  skip="^$MATRICES\$/^($(join_alt <"$WORK/sub-other.txt"))\$"
  [ -s "$WORK/sub-other.txt" ] || skip="^\$"
  run -test.run "^$MATRICES\$" -test.skip "$skip" || rc=1
elif [ -s "$WORK/sub-mine.txt" ]; then
  run -test.run "^$MATRICES\$/^($(join_alt <"$WORK/sub-mine.txt"))\$" || rc=1
fi
exit "$rc"
