#!/usr/bin/env bash
# Which outages did two rule sets miss? specs/README.md says what counts, under the heading of that
# question. This reads what "make table MILESTONE=N" left, and writes .runs/milestone-N/missed.tsv: a line
# for each outage, with the answer for each set, whether both missed it, and beside each miss how many
# rules could not be judged on each of its recordings, in the order of the index.
#
#   recordings/missed.sh 3 stack-defaults awesome          every outage with an accepted recording
#   recordings/missed.sh 4 stack-defaults awesome 19 20    these outages alone
#
# The rules of milestone 4 are written from this answer. If it were wrong, a rule would be written for an
# outage that a set pointed at, or none for one that both missed.
#
# It never shows an answer or a count, because the owner may not have predicted yet. A message about a
# file that is missing or broken names it, which says nothing about an answer.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAIL: $1" >&2; exit 1; }
(($# >= 3)) ||
  fail "say which milestone and which two rule sets, as in: recordings/missed.sh 3 stack-defaults awesome"
milestone=$1 sets=("$2" "$3")
shift 3
out=.runs/milestone-$milestone
index=$out/index.tsv table=$out/table.tsv answer=$out/missed.tsv

# First, so that no answer from before is left if a step fails.
rm -f "$answer"
for file in "$index" "$table"; do
  [[ -f $file ]] || fail "no $file. Run make table MILESTONE=$milestone first"
done
scripts/get-tools.sh jq
jq=.tools/bin/jq

# verdict <file>: the verdict of a score file and how many rules could not be judged, or "- -" for a
# recording that is not scored.
verdict() {
  "$jq" -ers 'if length != 1 then error("not one value") else .[0] end
    | if .scored == false then "- -"
      elif .scored == true and (.verdict | IN("named", "symptom", "misleading", "unjudged", "silent"))
        and (.cannot_be_judged | type) == "array"
      then "\(.verdict) \(.cannot_be_judged | length)"
      else error("not a score") end' "$1" 2>/dev/null
}
# answer_of <verdicts...>: the answer of a rule set for an outage, from the verdicts of its recordings.
# The order of the lines matters: one "named" or "symptom" outweighs everything else.
answer_of() {
  case " $* " in
    *" named "* | *" symptom "*) echo 'not missed' ;;
    *" unjudged "*) echo 'not known' ;;
    *" silent "* | *" misleading "*) echo 'missed' ;;
    *) echo 'not known' ;; # no recording is scored
  esac
}
# third_missing <fault> <set>: "yes" if the table says on any test bed that a third recording is missing,
# else "no". It fails if the table does not say. The columns are found by their names, which are those of
# internal/table. The ids are compared as text: as numbers, 07 would be 7.
third_missing() {
  awk -F'\t' -v fault="$1" -v rules="$2" '
    NR == 1 {
      for (i = 1; i <= NF; i++) at[$i] = i
      if (!("fault" in at && "rule set" in at && "third missing" in at)) exit 1
      next
    }
    $at["fault"] "" == fault "" && $at["rule set"] == rules {
      found = 1
      if ($at["third missing"] != "no") yes = 1
    }
    END { if (!found) exit 1; print (yes ? "yes" : "no") }' "$table"
}

# Without ids it answers for every outage of the index. An id that is given counts as it is, also an empty
# one: milestone 4 asks for the six alone, and its index holds other outages too.
if (($# == 0)); then
  listed=$(awk -F'\t' 'NR > 1 && $3 == "yes" && $2 != "quiet" {print $2}' "$index" | sort -u)
  [[ -n $listed ]] || fail "$index has no accepted recording of a fault"
  # shellcheck disable=SC2086 # each id of the index is one word
  set -- $listed
fi

text="fault	${sets[0]} is	${sets[1]} is	both missed it"
text+="	${sets[0]} rules not judged	${sets[1]} rules not judged"
for fault in "$@"; do
  ids=$(awk -F'\t' -v fault="$fault" 'NR > 1 && $3 == "yes" && $2 "" == fault "" {print $1}' "$index")
  [[ -n $ids ]] || fail "$index has no accepted recording of fault \"$fault\""
  answers=() beside=() unfinished=
  for set in "${sets[@]}"; do
    verdicts='' counts=''
    for id in $ids; do
      file=$out/runs/$id/$set.score.json
      [[ -f $file ]] || fail "no $file. Run make table MILESTONE=$milestone first"
      line=$(verdict "$file") || fail "$file is not a score file that this script reads"
      verdicts+=" ${line% *}"
      counts+=",${line#* }"
    done
    third=$(third_missing "$fault" "$set") ||
      fail "$table has no line of fault $fault with $set, or not the columns that this script reads"
    [[ $third == no ]] || unfinished=yes
    # shellcheck disable=SC2086 # each verdict is one word
    answers+=("$(answer_of $verdicts)")
    [[ ${answers[${#answers[@]} - 1]} == missed ]] && beside+=("${counts#,}") || beside+=(-)
  done
  both=no
  if [[ -n $unfinished ]]; then
    # Without its third recording, for either set, the outage has no answer yet.
    answers=('no answer' 'no answer') beside=(- -)
  elif [[ ${answers[0]} == missed && ${answers[1]} == missed ]]; then
    both=yes
  fi
  text+=$'\n'"$fault	${answers[0]}	${answers[1]}	$both	${beside[0]}	${beside[1]}"
done

# Written in one go, at the end, so that a step that fails leaves no half answer.
printf '%s\n' "$text" >"$answer"
echo "the answer is in $answer and is not shown here"
