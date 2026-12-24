#!/usr/bin/env bash
# Check the form of recordings/runs.tsv, which lists each attempt of each run of the record workflow
# since milestone 3 began, trials and failed runs too. It is how a reader can tell that no run was
# left out, so a line that cannot be read must not pass. Usage: check-runs.sh FILE
# It cannot tell whether a run is missing: only GitHub knows that.
set -euo pipefail
file=${1:?usage: check-runs.sh FILE}
[[ -s $file ]] || { echo "FAIL: $file is empty or not there: it needs its header" >&2; exit 1; }
awk -F '\t' '
  function bad(what) { printf "FAIL: %s line %d: %s\n", FILENAME, FNR, what; failed = 1 }
  FNR == 1 { if ($0 != "run\tattempt\tkind\twhy") bad("the header is not run, attempt, kind, why"); next }
  NF != 4 { bad("not 4 columns with a tab between them"); next }
  $1 !~ /^[1-9][0-9]*$/ { bad("the run is not a number") }
  $2 !~ /^[1-9][0-9]*$/ { bad("the attempt is not a number") }
  $3 !~ /^(released|trial|planted|not released)$/ { bad("the kind is not released, trial, planted or not released") }
  $4 !~ /[^ ]/ { bad("no reason in the column why") }
  seen[$1, $2]++ { bad("this attempt of this run is listed already") }
  END { exit failed }
' "$file" >&2
