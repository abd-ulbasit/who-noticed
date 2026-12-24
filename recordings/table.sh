#!/usr/bin/env bash
# From the released recordings to the table, in one command: make table. It gets both rule sets,
# builds noticed, gets every recording that recordings/index.tsv accepts, replays each with both sets,
# scores each recording of a fault with both sets and writes the table to .runs/table.md.
#
# It prints no verdict and no name of an alert, because its output can end up in a public log. What
# noticed says goes into .runs/ID/SET.replay.log and .runs/ID/SET.score.log.
#
# Old files: a recording that is unpacked already is not downloaded again, and everything else is made
# again. noticed table reads every score file in .runs, so all of them are deleted first, also those of
# other rule sets and of recordings that the index no longer lists. A run that fails leaves no table.
set -euo pipefail
cd "$(dirname "$0")/.."
noticed=.tools/bin/noticed
# noticed score takes every quiet run of the folder it is given, and .recordings may hold others than
# the accepted ones. So it gets a folder of links to the accepted ones.
scored=.tools/table-recordings
# The job that fails leaves this file, so that no further one starts.
stop=.tools/table-failed

# step <command...>: stop at a command that fails, and name it.
step() { "$@" || { echo "FAILED: $*" >&2; exit 1; }; }

# one <replay|score> <id> <set>: one noticed command, in a shell of its own.
one() {
  [[ ! -e $stop ]] || return 0
  local log=.runs/$2/$3.$1.log done=replayed
  local args=("$noticed" "$1" -recording "$2" -set "$3")
  if [[ $1 == replay ]]; then
    args+=(-rules ".tools/rulesets/$3")
  else
    args+=(-recordings "$scored") done=scored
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
export noticed scored stop

# accepted <1 for the quiet runs, 0 for the runs of a fault>: their ids.
accepted() {
  awk -F'\t' -v quiet="$1" 'NR > 1 && $3 == "yes" && ($2 == "quiet") == quiet {print $1}' recordings/index.tsv
}

rm -f .runs/table.md .runs/*/*.score.json "$stop"
faults=$(accepted 0)
quiets=$(accepted 1)
[[ -n $faults ]] ||
  { echo "FAIL: recordings/index.tsv has no accepted recording of a fault, so there is nothing to score" >&2; exit 1; }
sets=$(awk -F'\t' '!/^#/ {print $1}' specs/rulesets.tsv | sort -u)

for set in $sets; do step rulesets/get.sh "$set"; done
step go build -o "$noticed" ./cmd/noticed
rm -rf "$scored"
mkdir -p "$scored" .runs
# shellcheck disable=SC2086 # the ids have no spaces, and each is one word
for id in $faults $quiets; do
  [[ -d .recordings/$id ]] || step recordings/get.sh "$id"
  ln -s "$PWD/.recordings/$id" "$scored/$id"
  mkdir -p ".runs/$id"
done
# shellcheck disable=SC2086
echo "accepted in recordings/index.tsv: recordings of faults: $(printf '%s\n' $faults | grep -c .)," \
  "quiet runs: $(printf '%s\n' $quiets | grep -c .)"

# shellcheck disable=SC2086
all replay $faults $quiets
# shellcheck disable=SC2086
all score $faults
"$noticed" table >.tools/table.md 2>.runs/table.log ||
  { echo "FAILED: $noticed table (what it said is in .runs/table.log)" >&2; exit 1; }
mv .tools/table.md .runs/table.md
echo "the table is in .runs/table.md"
