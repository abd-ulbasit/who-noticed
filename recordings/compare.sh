#!/usr/bin/env bash
# From the scores of milestone 3 to the answer whether we agree with BlindSpot, in one command:
# make compare, after make table MILESTONE=3. It gets BlindSpot's files. It replays the accepted runs of
# the faults in specs/blindspot.tsv, and the accepted quiet runs, all of milestone 3's test bed, with the
# set stack-defaults+blindspot, which is the default rules and BlindSpot's rule file together. It scores
# the runs of the faults with that set, and noticed compare writes the answer to
# .runs/milestone-3/blindspot/answer.json.
#
# The third set has a folder of runs of its own, because in that of the table it would get rows there.
#
# It prints which recording it is at, never an answer, a verdict or the name of an alert, because its
# output can end up in a public log. What noticed says goes into logs beside the answer.
set -euo pipefail
cd "$(dirname "$0")/.."
noticed=.tools/bin/noticed
table=.runs/milestone-3
out=$table/blindspot
runs=$out/runs
# noticed score reads every quiet run in its folder, of any test bed. The table's folder has those of
# earlier milestones too, which have no replay of the third set. So this folder links the ones taken.
recordings=$out/recordings
theirs=.tools/blindspot
both=stack-defaults+blindspot
rules=.tools/rulesets/$both

fail() { echo "FAIL: $1" >&2; exit 1; }
step() { "$@" || { echo "FAILED: $*" >&2; exit 1; }; }
# logged <log> <arguments of noticed...>: one noticed command, with all that it says in the log.
logged() {
  local log=$1
  shift
  "$noticed" "$@" >"$log" 2>&1 || { echo "FAILED: $noticed $* (what it said is in $log)" >&2; exit 1; }
}
# accepted <fault, or quiet>: the ids of its accepted runs on a test bed of milestone 3.
accepted() {
  # In awk, NR == FNR holds in the first of the two files. As text: as numbers, 07 would be 7.
  awk -F'\t' -v fault="$1" '
    NR == FNR { if ($1 "" == "3") bed[$2] = 1; next }
    $3 == "yes" && $2 "" == fault "" && $8 in bed {print $1}' recordings/milestones.tsv recordings/index.tsv
}
# left <path>: something that "make table" has to have left.
left() { [[ -e $table/$1 ]] || fail "no $table/$1. Run make table MILESTONE=3 first"; }

# First, so that no answer from before is left if a step fails. All in this folder is made again.
rm -rf "$out"

# All that is needed of the table is looked at before anything is downloaded.
fault_ids=''
faults=$(awk -F'\t' '!/^#/ && $1 != "fault" && $1 != "-" {print $1}' specs/blindspot.tsv | sort -u)
for fault in $faults; do
  ids=$(accepted "$fault")
  [[ -n $ids ]] || fail "recordings/index.tsv has no accepted recording of fault $fault on a test bed of milestone 3"
  fault_ids+="$ids "
done
quiet_ids=$(accepted quiet)
for id in $fault_ids $quiet_ids; do
  left "recordings/$id"
  left "runs/$id/stack-defaults.json"
done
for id in $fault_ids; do left "runs/$id/stack-defaults.score.json"; done

step scripts/blindspot.sh --keep "$theirs"
step rulesets/get.sh stack-defaults
step go build -o "$noticed" ./cmd/noticed
rm -rf "$rules"
mkdir -p "$rules" "$recordings"
for file in .tools/rulesets/stack-defaults/*.yaml "$theirs/rules-yaml/blindspot.rules.yaml"; do
  [[ ! -e $rules/${file##*/} ]] || fail "two rule files have the name ${file##*/}"
  step cp "$file" "$rules/"
done

for id in $fault_ids $quiet_ids; do
  mkdir -p "$runs/$id"
  ln -s "$PWD/$table/recordings/$id" "$recordings/$id"
  # Copies, not links. The live agreement comes from the replay of the default rules.
  step cp "$table/runs/$id/stack-defaults.json" "$runs/$id/"
  # -strict: a query of theirs that fails would look like a rule that stayed quiet.
  logged "$runs/$id/$both.replay.log" replay -recording "$id" -set "$both" -recordings "$recordings" \
    -runs "$runs" -rules "$rules" -strict
  echo "replayed $id with $both"
done
for id in $fault_ids; do
  step cp "$table/runs/$id/stack-defaults.score.json" "$runs/$id/"
  logged "$runs/$id/$both.score.log" score -recording "$id" -set "$both" -recordings "$recordings" \
    -runs "$runs" -index recordings/index.tsv
  echo "scored $id with $both"
done
logged "$out/compare.log" compare -files "$theirs" -runs "$runs" -out "$out/answer.json"
echo "the answer is in $out/answer.json and is not shown here"
