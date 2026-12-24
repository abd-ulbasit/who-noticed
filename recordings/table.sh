#!/usr/bin/env bash
# From the released recordings to the table, in one command: make table. It gets both rule sets,
# builds noticed, gets every recording that recordings/index.tsv accepts, replays each with both sets,
# scores each recording of a fault with both sets and writes the table to .runs/table.md.
#
# recordings/table.sh N, or make table MILESTONE=N, takes the recordings of the test beds of milestones
# 1 to N alone (recordings/milestones.tsv), and keeps all it makes in .runs/milestone-N/.
#
# It prints no verdict and no name of an alert, because its output can end up in a public log. What
# noticed says goes into .runs/ID/SET.replay.log and .runs/ID/SET.score.log, or the same in the runs/
# of a milestone.
#
# The table says of each prediction whether it was written before the first recording of its outage,
# so this needs git, a clone with its whole history, and a predictions.csv as on origin/main.
#
# Old files: a recording that is unpacked already is not downloaded again, and everything else is made
# again. noticed table reads every score file of its folder, so all of them are deleted first, also
# those of other rule sets and of recordings that the index no longer lists. A run that fails leaves no
# table.
set -euo pipefail
cd "$(dirname "$0")/.."
noticed=.tools/bin/noticed
milestone=${1:-}
# "folder" holds the recordings that noticed reads. noticed score takes every quiet run in it, so it
# must hold the accepted ones alone, and .recordings may hold others.
if [[ -z $milestone ]]; then
  out=.runs runs=.runs index=recordings/index.tsv folder=.tools/table-recordings
else
  out=.runs/milestone-$milestone
  runs=$out/runs index=$out/index.tsv folder=$out/recordings
fi
# The job that fails leaves this file, so that no further one starts.
stop=.tools/table-failed

# step <command...>: stop at a command that fails, and name it.
step() { "$@" || { echo "FAILED: $*" >&2; exit 1; }; }
fail() { echo "FAIL: $1" >&2; exit 1; }

# one <replay|score> <id> <set>: one noticed command, in a shell of its own.
one() {
  [[ ! -e $stop ]] || return 0
  local log=$runs/$2/$3.$1.log done=replayed
  local args=("$noticed" "$1" -recording "$2" -set "$3" -recordings "$folder" -runs "$runs")
  if [[ $1 == replay ]]; then
    args+=(-rules ".tools/rulesets/$3")
  else
    args+=(-index "$index") done=scored
  fi
  "${args[@]}" >"$log" 2>&1 || { : >"$stop"; echo "FAILED: ${args[*]} (what it said is in $log)" >&2; return 1; }
  echo "$done $2 with $3"
}

# all <replay|score> <id...>: each id with each set, side by side on all the cores. xargs waits for
# the jobs that run, so nothing is left running when one fails.
all() {
  local command=$1 id set
  shift
  for id in "$@"; do
    for set in $sets; do echo "$command $id $set"; done
  done | xargs -n 3 -P "$(getconf _NPROCESSORS_ONLN)" bash -c 'one "$@"' one || exit 1
}
export -f one
export noticed folder runs index stop

# accepted <1 for the quiet runs, 0 for the runs of a fault>: their ids.
accepted() {
  awk -F'\t' -v quiet="$1" 'NR > 1 && $3 == "yes" && ($2 == "quiet") == quiet {print $1}' "$index"
}

# cut_index: write to $index the header of recordings/index.tsv and its lines of the beds of milestones
# 1 to $milestone. A run belongs to a milestone by its bed, so every bed needs exactly one.
cut_index() {
  local beds=recordings/milestones.tsv twice none
  # As text: as numbers, 02 would be 2, and its table would go into a second folder, .runs/milestone-02/.
  awk -F'\t' -v m="$milestone" 'NR > 1 && $1 "" == m "" {found = 1} END {exit !found}' "$beds" ||
    fail "$beds has no milestone $milestone"
  twice=$(awk -F'\t' 'NR > 1 { if ($2 in of && of[$2] != $1) print $2; of[$2] = $1 }' "$beds")
  [[ -z $twice ]] || fail "in $beds, a bed is under two milestones: $twice"
  # In awk, NR == FNR holds in the first of the two files.
  none=$(awk -F'\t' 'NR == FNR {known[$2] = 1; next} FNR > 1 && !($8 in known) {print $8 " of " $1}' \
    "$beds" recordings/index.tsv)
  [[ -z $none ]] || fail "no milestone in $beds has the bed $none"
  mkdir -p "$out"
  awk -F'\t' -v m="$milestone" 'NR == FNR { if (FNR > 1 && $1 + 0 <= m + 0) taken[$2] = 1; next }
    FNR == 1 || $8 in taken' "$beds" recordings/index.tsv >"$index"
  # With the runs of earlier milestones alone, the table would look like that of this one.
  awk -F'\t' -v m="$milestone" 'NR == FNR {of[$2] = $1; next}
    FNR > 1 && $3 == "yes" && $2 != "quiet" && of[$8] == m {found = 1} END {exit !found}' "$beds" "$index" ||
    fail "recordings/index.tsv has no accepted recording of a fault of milestone $milestone, so there is nothing to score"
}

# written_times: print when each line of predictions.csv came to main, for noticed, which asks git
# nothing. It is the committer's time, not the author's, which can be days before the merge. git gives
# it in seconds since 1970, so no time zone comes into it. --first-parent gives a line that a merge
# brought the time of the merge.
written_times() {
  local shallow blame
  # Also empty, and so not "false", when there is no git or no repository.
  shallow=$(git rev-parse --is-shallow-repository) || shallow=
  [[ $shallow == false ]] ||
    fail "when a prediction was written is in git: this needs git and a clone with its whole history"
  git show origin/main:predictions.csv | cmp -s - predictions.csv ||
    fail "predictions.csv is not the one on origin/main. A line that is not there has no date: merge it, or git fetch"
  # The empty --ignore-revs-file: a list of commits in the git configuration would give lines older dates.
  blame=$(git blame --line-porcelain --first-parent --ignore-revs-file= origin/main -- predictions.csv) ||
    fail "git blame of predictions.csv failed"
  # Each line of the file follows what git says about it, and starts with a tab.
  awk 'BEGIN {print "line\tseconds"}
    /^\t/ {print ++line "\t" seconds; next}
    $1 == "committer-time" {seconds = $2}' <<<"$blame"
}

# put <id>: have the recording in $folder of a milestone. One that is unpacked for another table is
# linked, or else it is downloaded into $folder. get.sh never leaves half of one under its id.
put() {
  local have
  [[ ! -d $folder/$1 ]] || return 0 # an earlier run downloaded it into this folder
  for have in ".recordings/$1" .runs/milestone-*/recordings/"$1"; do
    [[ -d $have ]] || continue
    ln -s "$PWD/$have" "$folder/$1"
    return
  done
  step recordings/get.sh "$1" "$folder"
}

rm -f "$out/table.md" "$out/table.tsv" "$out/written.tsv" "$runs"/*/*.score.json "$stop"
[[ -z $milestone ]] || cut_index
mkdir -p "$out"
written_times >"$out/written.tsv"
faults=$(accepted 0)
quiets=$(accepted 1)
[[ -n $faults ]] || fail "$index has no accepted recording of a fault, so there is nothing to score"
sets=$(awk -F'\t' '!/^#/ {print $1}' specs/rulesets.tsv | sort -u)

for set in $sets; do step rulesets/get.sh "$set"; done
step go build -o "$noticed" ./cmd/noticed
# All ids on one line, with a space between them.
# shellcheck disable=SC2086 # the ids have no spaces, and each is one word
ids=$(printf '%s ' $faults $quiets)
if [[ -z $milestone ]]; then
  rm -rf "$folder"
else
  # The folder of a milestone holds downloads, so it is not deleted as a whole. What is not listed goes,
  # and so does each link, which is made again.
  for have in "$folder"/*; do
    [[ ! -L $have && " $ids " == *" ${have##*/} "* ]] || rm -rf "$have"
  done
fi
mkdir -p "$folder" "$runs"
for id in $ids; do
  if [[ -z $milestone ]]; then
    [[ -d .recordings/$id ]] || step recordings/get.sh "$id"
    ln -s "$PWD/.recordings/$id" "$folder/$id"
  else
    put "$id"
  fi
  mkdir -p "$runs/$id"
done
# shellcheck disable=SC2086
echo "accepted in $index: recordings of faults: $(printf '%s\n' $faults | grep -c .)," \
  "quiet runs: $(printf '%s\n' $quiets | grep -c .)"

# shellcheck disable=SC2086
all replay $faults $quiets
# shellcheck disable=SC2086
all score $faults
# write_table <name> [-tsv]: into .tools first, so that a table that fails leaves no half file.
write_table() {
  local args=(table -runs "$runs" -predictions predictions.csv -first recordings/first.tsv
    -written "$out/written.tsv" -beds recordings/milestones.tsv "${@:2}")
  "$noticed" "${args[@]}" >".tools/$1" 2>"$out/table.log" ||
    { echo "FAILED: $noticed ${args[*]} (what it said is in $out/table.log)" >&2; exit 1; }
}
tables=table.md
write_table table.md
if [[ -n $milestone ]]; then
  tables+=' table.tsv'
  write_table table.tsv -tsv
fi
for table in $tables; do
  mv ".tools/$table" "$out/$table"
  echo "the table is in $out/$table"
done
