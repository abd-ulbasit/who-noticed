#!/usr/bin/env bash
# Which run of the six comes next? It asks recordings/runs-seen.sh what GitHub and the recorder say, reads
# what "make table MILESTONE=N" left, has "noticed table" compare the first two scored recordings of each
# outage, and hands all of it to runs-due.jq, which has the rules: "Withdrawn", "Another run" and the stop
# for quiet runs under "False alarms" in specs/README.md. If it were wrong, an outage would be withdrawn or
# kept, or run once more or once less.
#
#   recordings/runs-due.sh 4 19 20 21 22 23 24      the milestone, and the ids of all that were sealed
#
# It writes into .runs/milestone-N/:
#   next.tsv  a line for each id and one for "quiet": what comes next, why, and the runs that are extra.
#   due.tsv   a line for each id: withdrawn, due or done. recordings/alarms.sh and new-rules.sh write numbers
#             from it, so it is there only if the quiet runs are over, no run is extra and no third run is in doubt.
#
# On the screen stands what to start now. No verdict, no alert, and not why a third recording is due,
# because the owner may not have predicted yet.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAIL: $1" >&2; exit 1; }
out=.runs/milestone-${1-}
seen=$out/seen.tsv table=$out/table.tsv
# First, so that no answer from before is left if anything fails.
rm -f "$out/next.tsv" "$out/due.tsv"
(($# >= 2)) ||
  fail "say which milestone and the ids of the six, as in: recordings/runs-due.sh 4 19 20 21 22 23 24"
milestone=$1
shift
[[ -z $(printf '%s\n' "$@" | sort | uniq -d) ]] || fail "an id is given twice"

# Asked now, so that nothing is decided from an old list.
recordings/runs-seen.sh "$milestone" "$@"
[[ $(head -n 1 "$seen") == $'run\tfault\tkind\tbranch\tstate\tskipped\trecording\trefused' ]] ||
  fail "$seen does not start with its header"
scripts/get-tools.sh jq yq
jq=.tools/bin/jq
quiet_runs=$(.tools/bin/yq -e .new_rules.quiet_runs specs/limits.yaml) ||
  fail "no new_rules.quiet_runs in specs/limits.yaml"

# The accepted full recordings of the six: kept, refused for nothing, from main. Each has two score files.
recorded=$(awk -F'\t' -v ids=" $* " '
  NR > 1 && index(ids, " " $2 " ") && $3 == "full" && $4 == "main" && $5 == "kept" && $8 == "-" {print $7}' "$seen")
files=(/dev/null)
for recording in $recorded; do
  for set in stack-defaults awesome; do
    file=$out/runs/$recording/$set.score.json
    [[ -f $file ]] || fail "no $file. Run make table MILESTONE=$milestone first"
    files+=("$file")
  done
done
# Until a full recording is accepted, there may be no table.
[[ -z $recorded || -f $table ]] || fail "no $table. Run make table MILESTONE=$milestone first"
[[ -n $recorded ]] || table=/dev/null

# Whether the first two scored recordings of an outage disagree makes a third one due, or not. The code
# that makes table.tsv says it here too, of a folder with those two alone, so it is defined in one place.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/runs"
two=/dev/null
for id in "$@"; do
  taken=0
  while read -r _ recording; do
    if ((taken < 2)) && "$jq" -e .scored "$out/runs/$recording/stack-defaults.score.json" >/dev/null; then
      cp -R "$out/runs/$recording" "$tmp/runs/"
      taken=$((taken + 1)) two=$tmp/two.tsv
    fi
  done < <(awk -F'\t' -v id="$id" '
    $2 == id && $3 == "full" && $4 == "main" && $5 == "kept" && $8 == "-" {print $1, $7}' "$seen" | sort -n)
done
[[ $two == /dev/null ]] || go run ./cmd/noticed table -tsv -runs "$tmp/runs" >"$two" ||
  fail "could not compare the first two recordings of each outage, see above"

answer=$("$jq" -n --rawfile seen "$seen" --rawfile table "$table" --rawfile two "$two" --arg ids "$*" \
  --argjson quiet_runs "$quiet_runs" -f recordings/runs-due.jq "${files[@]}") ||
  fail "could not work out what comes next, see above"
"$jq" -r .next <<<"$answer" >"$out/next.tsv"
if due=$("$jq" -er '.due // empty' <<<"$answer"); then
  printf '%s\n' "$due" >"$out/due.tsv"
fi
"$jq" -r .screen <<<"$answer"
for id in $("$jq" -r .no_check <<<"$answer"); do
  [[ ! -e specs/faults/$id.yaml ]] ||
    echo "before the quiet runs, take out specs/faults/$id.yaml: it has no accepted full recording"
done
why=$("$jq" -r .no_due <<<"$answer")
[[ -z $why ]] || echo "no due.tsv: $why" >&2
echo "the rest is in $out/next.tsv"
