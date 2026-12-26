#!/usr/bin/env bash
# The numbers and the sentences of "Rules of our own" in specs/README.md, for milestone 4. It reads the
# score files of the three rule sets, what missed.sh answers, .runs/milestone-N/due.tsv and seen.tsv, which
# runs-due.sh leaves, and what recordings/alarms.sh, which it runs, puts into .runs/new-rules/. It writes
# into that folder:
#
#   at-once.md   the sentences for the day of the score
#   later.md     the sentences for when the authors of the two sets have had the table
#   details.md   each run that left no usable recording, the alert behind each verdict, each false alarm and
#                each alert about something else
#
#   recordings/new-rules.sh 4 19 20 21 22 23 24      the milestone, and the ids of all that were sealed
#
# RULES is the folder of our rules that alarms.sh reads, rules/ if it is not set. With another folder the
# pages say that they are a rehearsal.
#
# A program writes the sentences, so that nobody can soften a bad result. If it were wrong, the page would
# say that our rules did better or worse than they did.
#
# It shows no verdict, number or alert on the screen, because the owner may not have predicted yet.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."

fail() { echo "FAIL: $1" >&2; exit 1; }
(($# >= 2)) ||
  fail "say which milestone and the ids of the six, as in: recordings/new-rules.sh 4 19 20 21 22 23 24"
milestone=$1
shift
out=.runs/milestone-$milestone
new=.runs/new-rules
index=$out/index.tsv table=$out/table.tsv missed=$out/missed.tsv due=$out/due.tsv seen=$out/seen.tsv
alarms=$new/alarms.tsv hours=$new/hours.tsv
sets=(stack-defaults awesome)

# First, so that no page from before is left if a step fails.
rm -f "${new:?}"/{at-once,later,details}.md

# The sentences have the number of outages that were sealed, as a word.
words=(- one two three four five six) Words=(- One Two Three Four Five Six)
six=${words[$#]:-} Six=${Words[$#]:-}
[[ -n $six ]] || fail "the six are at most six"
[[ -z $(printf '%s\n' "$@" | sort | uniq -d) ]] || fail "an id is given twice"

# The pages name the commit, so that anybody can run this again as it was.
changes=$(git status --porcelain) || fail "git status failed"
[[ -z $changes ]] || fail "the checkout is not clean. Commit or remove what git status shows"
commit=$(git rev-parse HEAD)
git merge-base --is-ancestor "$commit" origin/main || fail "the commit $commit is not on origin/main"

# starts_with <file> <its first line> <what makes it>
starts_with() {
  [[ -f $1 ]] || fail "no $1. Run $3 first"
  [[ $(head -n 1 "$1") == "$2" ]] || fail "$1 does not start with its header"
}
starts_with "$due" 'fault	state	reason	run' recordings/runs-due.sh
scripts/get-tools.sh jq yq
jq=.tools/bin/jq yq=.tools/bin/yq
# limit <name>: a number of milestone 4 in specs/limits.yaml.
limit() { "$yq" -e ".new_rules.$1" specs/limits.yaml 2>/dev/null || fail "no new_rules.$1 in specs/limits.yaml"; }
quiet_runs=$(limit quiet_runs)
scored_at_least=$(limit scored_at_least)
named_at_least=$(limit named_at_least)
# accepted <fault>: the ids of its accepted recordings.
accepted() { awk -F'\t' -v fault="$1" 'NR > 1 && $3 == "yes" && $2 "" == fault "" {print $1}' "$index"; }
[[ -f $index ]] || fail "no $index. Run make table MILESTONE=$milestone first"
# The six that are left. due.tsv says which were withdrawn, and whether a run is still to be made.
(($(awk 'END {print NR - 1}' "$due") == $#)) ||
  fail "$due does not have one line for each id given, and no other"
left='' withdrawn=0 never=" The judge never withdraws one. See $due"
for id in "$@"; do
  state=$(awk -F'\t' -v fault="$id" 'NR > 1 && $1 "" == fault "" {print $2}' "$due")
  case $state in
    withdrawn)
      [[ -z $(accepted "$id") ]] || fail "fault $id is withdrawn but has an accepted recording.$never"
      withdrawn=$((withdrawn + 1))
      ;;
    due) fail "a run is due, so there are no numbers yet: see $due" ;;
    done) left+=" $id" ;;
    *) fail "$due has no line, or not one state that this script knows, for fault \"$id\"" ;;
  esac
done
# Without ids, missed.sh would answer for every outage.
[[ -n $left ]] || fail "all of the six are withdrawn, so there are no sentences. Ask the owner"

# An outage can be done and have no accepted recording: it could not be scored. missed.sh refuses one. Its
# fault file is not asked for, as its copy leaves specs/faults before the quiet runs that count.
recorded=''
for id in $left; do
  ids=$(accepted "$id")
  [[ -n $ids ]] || continue
  [[ -f specs/faults/$id.yaml ]] || fail "no specs/faults/$id.yaml"
  recorded+=" $id"
done
none="none of the outages that are left has an accepted recording, so there are no sentences. Ask the owner"
[[ -n $recorded ]] || fail "$none"

# alarms.sh is run here, so that its two files are never from before a change of our rules or a new quiet
# run. It gets every id, as it wants those of due.tsv. If it fails, it has said why.
recordings/alarms.sh "$milestone" "$@" >/dev/null
starts_with "$alarms" 'kind	recording	minute	rule	labels	summary' recordings/alarms.sh
starts_with "$hours" 'kind	recording	seconds' recordings/alarms.sh
awk -F'\t' 'NR > 1 && (NF != 6 || $1 !~ /^(false|else|earlier)$/) {exit 1}' "$alarms" ||
  fail "$alarms has a line that this script does not read"
awk -F'\t' 'NR > 1 && (NF != 3 || $1 !~ /^(quiet|before)$/ || $3 !~ /^[0-9]+(\.[0-9]+)?$/) {exit 1}' "$hours" ||
  fail "$hours has a line that this script does not read"

(($(awk -F'\t' '$1 == "quiet"' "$hours" | wc -l) >= quiet_runs)) ||
  fail "$hours has fewer quiet runs than new_rules.quiet_runs asks for. recordings/runs-due.sh says what comes next"

# shellcheck disable=SC2086 # each id is one word
recordings/missed.sh "$milestone" "${sets[@]}" $recorded >/dev/null

# The runs that left no usable recording, for details.md: each full run of the six on main that was lost or
# cancelled, or refused for more than an overloaded machine. The page has to name them (decision 5 of the
# PRD), and a line of seen.tsv that is not read here could be one of them.
starts_with "$seen" 'run	fault	kind	branch	state	skipped	recording	refused' recordings/runs-due.sh
awk -F'\t' -v kind='(outage(:[^,]+)?|machine|other)' 'NR > 1 && (NF != 8 || $1 !~ /^[0-9]+$/ ||
    $2 !~ /^([0-9][0-9]|quiet)$/ || $3 !~ /^(trial|full)$/ || $5 !~ /^(running|lost|cancelled|kept)$/ ||
    $6 !~ /^(yes|no)$/ || $8 !~ ("^(-|" kind "(," kind ")*)$")) {exit 1}' "$seen" ||
  fail "$seen has a line that this script does not read"
unusable='outage	run	what was wrong'
while IFS=$'\t' read -r run id state recording; do
  case $state in
    lost) wrong='its job failed and left nothing' ;;
    cancelled) wrong='its job was cancelled and left nothing' ;;
    *) # The reason of the recorder, word for word.
      wrong=$(awk -F'\t' -v id="$recording" \
        '$1 == id && $3 == "no" {print $4; found = 1} END {exit !found}' "$index") ||
        fail "$index has no refused recording $recording of run $run. Run make table MILESTONE=$milestone again"
      ;;
  esac
  unusable+=$'\n'"$id	$run	$wrong"
done < <(awk -F'\t' -v ids=" $* " 'index(ids, " " $2 " ") && $3 == "full" && $4 == "main" &&
  ($5 == "lost" || $5 == "cancelled" || ($8 != "-" && $8 != "machine")) {print $1 "\t" $2 "\t" $5 "\t" $7}' "$seen")
[[ $unusable == *$'\n'* ]] || unusable+=$'\nnone'

# verdict <file>: the verdict of a score file and the alert behind it, or "not scored" and "-".
verdict() {
  "$jq" -ers 'if length != 1 then error("not one value") else .[0] end
    | if .scored == false then ["not scored", "-"]
      elif .scored == true and .verdict == "silent" then ["silent", "-"]
      elif .scored == true and (.verdict | IN("named", "symptom", "misleading", "unjudged"))
        and (.earned_by.alert | type) == "string"
      then [.verdict, .earned_by.alert]
      else error("not a score") end | @tsv' "$1" 2>/dev/null
}

# The numbers, with the letters of specs/README.md, and the lines of the verdicts for details.md.
N=0 X=0 M=0 K=0 U=0
verdicts='outage	recording	rule set	verdict	alert'
scored_recordings=''
for id in $left; do
  ids=$(accepted "$id")
  [[ -n $ids ]] || verdicts+=$'\n'"$id	-	-	no accepted recording	-"
  scored=0 named=yes
  for recording in $ids; do
    states=''
    for set in "${sets[@]}" ours; do
      file=$out/runs/$recording/$set.score.json again="make table MILESTONE=$milestone"
      # "make score" calls our rules "yours".
      [[ $set != ours ]] || file=.runs/score/runs/$recording/yours.score.json again="make score RULES=rules"
      [[ -f $file ]] || fail "no $file. Run $again first"
      line=$(verdict "$file") || fail "$file is not a score file that this script reads"
      IFS=$'\t' read -r word alert <<<"$line"
      verdicts+=$'\n'"$id	$recording	$set	$word	$alert"
      [[ $word == 'not scored' ]] && states+=n || states+=y
    done
    # The scorer refuses a run for the run alone, so a difference means that a file is from another time.
    [[ $states == yyy || $states == nnn ]] ||
      fail "the three sets do not agree on whether $recording is scored. Score them again"
    [[ $states == yyy ]] || continue
    scored=$((scored + 1))
    scored_recordings+=$recording$'\n'
    # The last word that was read is ours.
    [[ $word == named ]] || named=no
  done
  # missed.sh has made sure of the columns, and of the lines of each fault that has a recording.
  third=$(awk -F'\t' -v fault="$id" 'NR == 1 {for (i = 1; i <= NF; i++) at[$i] = i; next}
    $at["fault"] "" == fault "" && $at["third missing"] != "no" {print "yes"}' "$table")
  # An outage that could not be scored is in none of these numbers.
  ((scored >= 2)) && [[ -z $third ]] || continue
  N=$((N + 1))
  [[ $named == no ]] || X=$((X + 1))
  IFS=$'\t' read -r _ one two both _ < <(awk -F'\t' -v fault="$id" '$1 "" == fault ""' "$missed")
  if [[ $both == yes ]]; then
    M=$((M + 1))
    [[ $named == no ]] || K=$((K + 1))
  fi
  if [[ ($one == 'not known' || $two == 'not known') && $one != 'not missed' && $two != 'not missed' ]]; then
    U=$((U + 1))
  fi
done

# alarms.sh has just run, so hours.tsv is not from before. But it picks the scored recordings by itself,
# from our score alone. If it picked others than this script does, H would be wrong without a word.
other="$hours does not have one \"before\" line for each scored recording of the six, and no other."
[[ $(awk -F'\t' '$1 == "before" {print $2}' "$hours" | sort) == "$(printf %s "$scored_recordings" | sort)" ]] ||
  fail "$other"

# count <kind>: how many lines of alarms.tsv have it.
count() { awk -F'\t' -v kind="$1" '$1 == kind {n++} END {print n + 0}' "$alarms"; }
F=$(count false)
O=$(count else)
# Rounded down to one decimal: 360 seconds are a tenth of an hour.
H=$(awk -F'\t' 'NR > 1 {sum += $3} END {printf "%.1f", int(sum / 360) / 10}' "$hours")

# last_line: the commit, for all three pages. RULES is what alarms.sh read. With other rules than ours, no
# page can be taken for the result.
last_line() {
  if [[ ${RULES:-rules} == rules ]]; then
    echo "Scored at commit $commit."
  else
    echo "A rehearsal with other rules than ours, at commit $commit."
  fi
}

# page <yes for later, or nothing for at once>: the sentences of "The sentences" in specs/README.md, in
# its order, each if its condition holds. The test compares them with that table.
page() {
  local later=$1 enough=$((N >= scored_at_least))
  echo "$N of the $six outages could be scored."
  ((enough)) || echo "That is too few to say whether our rules find outages."
  ((N == 0)) || echo "Our rules named $X of them."
  if [[ -z $later ]]; then
    if ((enough && F == 0 && O == 0)); then
      echo "Whether both other rule sets missed them, and so whether this is a bad result, is not published yet."
    elif ((N > 0)); then
      echo "Whether both other rule sets missed them is not published yet."
    fi
  else
    ((N == 0)) || echo "Both other rule sets missed $M of them. Our rules named $K of those."
    ((U == 0)) || echo "For $U of them it is not known whether both missed them."
  fi
  echo "False alarms of our rules in $H hours with nothing broken: $F."
  ((N == 0 && O == 0)) || echo "Alerts of our rules about something else in the $six outages: $O."
  # At once, nothing is said that would tell what the other sets missed.
  if ((F > 0 || O > 0)) || { [[ -n $later ]] && ((enough && M > 0)) &&
    awk -v k="$K" -v m="$M" -v share="$named_at_least" 'BEGIN {exit !(k < share * m)}'; }; then
    echo "This is a bad result."
  fi
  if [[ -n $later ]] && ((enough && M == 0 && U == 0)); then
    echo "The $six do not show whether our rules are needed."
  fi
  echo "Outages withdrawn before they were scored: $withdrawn."
  echo "$Six outages prove little."
  last_line
}

# section <title> <lines>: as a code block, so that no character of a label or a summary is Markdown.
section() {
  printf '\n## %s\n\n' "$1"
  printf '%s\n' "$2" | sed 's/^/    /'
}
# of <kind>: the lines of alarms.tsv of that kind, under its header, without the column of the kind.
of() {
  awk -F'\t' -v kind="$1" '{its = $1; sub(/^[^\t]*\t/, "")} NR == 1 || its == kind {print; n++}
    END {if (n == 1) print "none"}' "$alarms"
}
details() {
  echo '# The alerts behind the verdicts and the numbers'
  echo
  echo 'A minute is counted from the healthy bed for a false alarm,'
  echo 'and from the injection for an alert about something else.'
  section 'Runs that left no usable recording' "$unusable"
  section 'Verdicts' "$verdicts"
  section 'False alarms of our rules' "$(of false)"
  section 'Alerts of our rules about something else' "$(of else)"
  section 'False alarms in quiet runs of earlier milestones, in no number' "$(of earlier)"
  echo
  last_line
}

# All three are made before one is written, so that a step that fails leaves none.
at_once=$(page '')
later=$(page yes)
behind=$(details)
printf '%s\n' "$at_once" >"$new/at-once.md"
printf '%s\n' "$later" >"$new/later.md"
printf '%s\n' "$behind" >"$new/details.md"
echo "the numbers and sentences are in $new/at-once.md, later.md and details.md, and are not shown here"
