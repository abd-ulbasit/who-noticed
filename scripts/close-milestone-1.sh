#!/usr/bin/env bash
# Is the "Done when" of milestone 1 in docs/PRD.md met? Usage: close-milestone-1.sh RUN
# RUN is the id of the run of fault 2, replayed and scored for both rule sets (.runs/RUN), with it and
# the quiet runs unpacked in .recordings. No recording is downloaded or replayed; only the pinned jq
# may be. It scores the run once more with a wrong target, into .tools/wrong-target, and runs the
# expected scores.
# One line for each point, with its file. Never a verdict or the name of an alert, so that the output
# can be passed on: what noticed and go test say goes into files.
# SKIPPED=FILE is the ID.json of a run whose injection was skipped, a path from the repository root or absolute.
set -euo pipefail
cd "$(dirname "$0")/.."

[[ $# == 1 && -n $1 ]] || { echo "usage: scripts/close-milestone-1.sh RUN" >&2; exit 2; }
run=$1
skipped=${SKIPPED:-recordings/skipped-injection/02-20261223T191206Z-0954.json}
scripts/get-tools.sh jq
jq=.tools/bin/jq

failed=0
# point <what> <file> command...: one line, OK or FAIL.
point() {
  local what=$1 file=$2
  shift 2
  if "$@"; then
    echo "OK: $what: $file"
  else
    echo "FAIL: $what: $file" >&2
    failed=1
  fi
}

# holds <file> <rule set> <jq expression>: the file is one JSON value for which the expression is true.
# In the expression, $run is RUN and $set is the rule set. A missing field makes it false. A file that
# is not there, or is not one JSON value, is said to be so, or it would read like a result of the run.
# jq's messages are dropped, because they can quote the file.
holds() {
  [[ -f $1 ]] || { echo "no such file: $1" >&2; return 1; }
  "$jq" -es 'length == 1' "$1" >/dev/null 2>&1 || { echo "not one JSON value: $1" >&2; return 1; }
  "$jq" -es --arg run "$run" --arg set "$2" ".[0] | $3" "$1" >/dev/null 2>&1
}
# The file is about this run and this rule set.
# shellcheck disable=SC2016 # jq reads the two names, not the shell
ours='.recording == $run and .set.name == $set'

# "At least one alert is compared, and live and replayed alerts are the same set, within 60 seconds."
# The defaults of the chart are the rule set that ran live.
replay=.runs/$run/stack-defaults.json
# jq puts null and texts in an order with numbers, so a number is asked to be one.
point "at least one alert is compared" "$replay" holds "$replay" stack-defaults \
  "$ours"' and (.agreement.compared | type == "number" and . >= 1)'
point "live and replayed alerts are the same set" "$replay" holds "$replay" stack-defaults \
  "$ours"' and .agreement.same == true'
point "live and replayed alerts are within 60 seconds" "$replay" holds "$replay" stack-defaults \
  "$ours"' and (.agreement.largest_seconds | type == "number" and . <= 60)'

# "Fault 2 recorded, and both rule sets scored on it. Three quiet runs recorded."
for set in stack-defaults awesome; do
  file=.runs/$run/$set.score.json
  point "fault 2 is scored with at least three quiet runs" "$file" holds "$file" "$set" \
    "$ours"' and .fault == "02" and .scored == true and (.quiet_used | type == "array" and (unique | length >= 3))'
done

# A wrong target, on the real run: the scheduler broke, and the target names the controller manager.
wrong='{job="kube-controller-manager"}'
dir=.tools/wrong-target
rm -rf "$dir" # a score from before may not count
mkdir -p "$dir"
# The fault file, with the wrong target as the whole list under "target:".
awk -v wrong="$wrong" '
  /^target:/ { print; print "  - \047" wrong "\047"; in_list = 1; next }
  in_list && /^  / { next }
  { in_list = 0; print }
' specs/faults/02.yaml >"$dir/02.yaml"

# not_taken <rule set> <score file>: the wrong target gives a verdict, and it is not "named". It may not
# be in the real fault file, and target_changed shows that the recorded target was not the one scored.
not_taken() {
  ! grep -qF -- "$wrong" specs/faults/02.yaml &&
    go run ./cmd/noticed score -recording "$run" -set "$1" -fault "$dir/02.yaml" -out "$2" >"$dir/$1.log" 2>&1 &&
    holds "$2" "$1" "$ours"' and .scored == true and .target_changed == true and
      (.verdict | IN("symptom", "misleading", "unjudged", "silent"))'
}
for set in stack-defaults awesome; do
  file=$dir/$set.score.json
  point "a wrong target does not pass for the right one" "$file, log in $dir/$set.log" not_taken "$set" "$file"
done

# "Skipping the injection is rejected." The text is that of internal/proof, and a test there ties the two.
# A run that is only a trial, or stopped early, is not enough.
point "a run with a skipped injection is rejected for it" "$skipped" holds "$skipped" "" \
  '.fault == "02" and .accepted == false and (.problems | type == "array" and any(. == "the injection was skipped"))'

# "Hand-written expected scores come out right, including one with a wrong target."
log=.tools/expected-scores.log
cases=(specs/scores/cases/*.yaml)
# A passing status is not enough: go test also passes with no test to run, with a skipped one, and from
# its cache. So every case file must have its own line that says PASS, in a run made now.
expected_scores() {
  go test -count=1 -v -run '^TestExpectedScores$' ./internal/score >"$log" 2>&1 &&
    ! grep -qF '(cached)' "$log" &&
    [[ $(grep -c '^    --- PASS: TestExpectedScores/' "$log") == "${#cases[@]}" ]] &&
    grep -qF -- '--- PASS: TestExpectedScores/wrong-target ' "$log"
}
point "the expected scores come out right, a wrong target among them" "specs/scores, log in $log" expected_scores

((failed == 0)) || exit 1
echo "OK: milestone 1 may be closed"
