#!/usr/bin/env bash
# May milestone 3 be closed?
# Usage: close-milestone-3.sh [-stranger THEIRS OURS] [-published PAGE]
# It reads what "make table MILESTONE=3" and "make compare" left in .runs/milestone-3, the four lists
# index.tsv, milestones.tsv, first.tsv and runs.tsv in recordings/, and specs/ with its history. It asks
# GitHub which files are released and which runs of the recording workflow there were. It replays and
# scores nothing.
# THEIRS and OURS are two table.md files of "make score": the stranger's and ours. PAGE is the page with
# the published table. A path is from the repository root, or absolute.
# One line for each point, OK or FAIL, with its file. Never a fault, a verdict, an alert or an answer, so
# that the output can be passed on. There is no stop rule here.
# Exit status: 0 every point holds, 1 a point fails, 2 wrong arguments.
# The points on the releases, the recordings and the page are in closing.sh.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
set -euo pipefail
cd "$(dirname "$0")/.."

usage() { echo "usage: scripts/close-milestone-3.sh [-stranger THEIRS OURS] [-published PAGE]" >&2; exit 2; }
theirs='' ours='' page=''
while (($#)); do
  case $1 in
    -stranger) [[ -z $theirs && -n ${2-} && -n ${3-} ]] || usage; theirs=$2 ours=$3; shift 3 ;;
    -published) [[ -z $page && -n ${2-} ]] || usage; page=$2; shift 2 ;;
    *) usage ;;
  esac
done

out=.runs/milestone-3
# shellcheck source=scripts/closing.sh
source scripts/closing.sh
# The six faults of milestone 2 are not recorded again, so their runs are on the test bed of milestone 2.
faults2='01 02 03 06 09 10'
faults3='04 05 07 08 11 12 13 14 15 16 17 18'
# shellcheck disable=SC2086 # each id is one word
all_faults=$(printf '%s\n' $faults2 $faults3 | sort)

release_points
the_fault_files() {
  [[ $(cd specs/faults && printf '%s\n' *.yaml | sed 's/\.yaml$//' | grep -vx quiet | sort) == "$all_faults" ]]
}
point "the faults of milestones 2 and 3 are those of the fault files" specs/faults the_fault_files
echo "On the test bed of milestone 2:"
recording_points 2 "$faults2"
echo "On the test bed of milestone 3:"
recording_points 3 "$faults3"
# From here on, $bed, $ids and accepted are about the test bed of milestone 3, where BlindSpot's faults are.

# The comparison with BlindSpot, "Do we agree with BlindSpot?" in specs/README.md.
list=specs/blindspot.tsv
answers=$out/blindspot/answer.json
compared=$(awk -F'\t' '!/^#/ && $1 != "fault" && $1 != "-" {print $1}' "$list" | sort -u)
one_answer_each() {
  [[ -n $compared ]] && "$jq" -es --arg faults "$compared" \
    'length == 1 and (.[0] | map(.fault) | sort) == ($faults | split("\n"))' "$answers" >/dev/null 2>&1
}
# An answer from fewer recordings, or with fewer sets, could say yes where all of them say no.
rests_on_all() {
  local fault id wanted found
  for fault in $compared; do
    wanted=$(for id in $(accepted "\$2 == \"$fault\""); do
      holds "$runs/$id/stack-defaults.score.json" '.scored == true' || continue
      awk -F'\t' -v fault="$fault" -v id="$id" '!/^#/ && $1 == fault && $2 != "-" {print id, $2}' "$list" | sort -u
    done | sort)
    found=$("$jq" -r --arg fault "$fault" '.[] | select(.fault == $fault) | .recordings[] |
      "\(.recording) \(.set)"' "$answers" 2>/dev/null | sort) || return 1
    [[ $wanted == "$found" ]] || return 1
  done
}
# "make compare" scores in a folder of its own, from copies.
same_copies() {
  local fault id
  for fault in $compared; do
    for id in $(accepted "\$2 == \"$fault\""); do
      cmp -s "$out/blindspot/runs/$id/stack-defaults.score.json" "$runs/$id/stack-defaults.score.json" || return 1
    done
  done
}
# The page of the milestone says why with a line such as this one, under its heading of the comparison:
#   - Fault 7, why not: how often somebody asked. Shown by ID
# The difference is one of the six of specs/README.md, and ID is the replay or the run that shows it.
differences='how it was broken|how often somebody asked|the network of the cluster|where monitoring runs'
differences+='|the text of the rules|delivery'
yes_or_why() {
  local fault answer section
  section=$(awk '/^##? / {inside = $0 == "## Do we agree with BlindSpot?"} inside' docs/milestones/3.md) || return 1
  for fault in $compared; do
    answer=$("$jq" -r --arg fault "$fault" '.[] | select(.fault == $fault) | .answer' "$answers" 2>/dev/null) ||
      return 1
    case $answer in
      agree) ;;
      'do not agree')
        grep -qE "^- Fault ${fault#0}, why not: ($differences)\. Shown by [^[:space:].]" <<<"$section" || return 1
        ;;
      *) return 1 ;;
    esac
  done
}
point "there is one answer for each fault of BlindSpot's list, and no other" "$answers" one_answer_each
point "each answer rests on every scored recording of its fault with each set of the list, and no other" \
  "$answers" rests_on_all
point "the comparison used the scores of the table" "$out/blindspot/runs" same_copies
point "BlindSpot's comparison says yes for each fault, or the milestone's page says why not" \
  docs/milestones/3.md yes_or_why

# part <commit> <file> <pattern of the first line of a part> <pattern of the line that ends it, or nothing>:
# that part of the file as it was after the commit. Nothing if the commit did not have it.
part() {
  git show "$1:$2" 2>/dev/null | awk -v first="$3" -v end="$4" '
    end != "" && $0 ~ end {inside = 0}
    $0 ~ first {inside = 1}
    inside'
}
# newest_change <file> <the two patterns of part>: when the newest change of that part came to main, in
# seconds since 1970. The parts are compared commit by commit, because git blame dates only the lines that
# are still there, and a line taken away changes the definition too. It is the committer's time, not the
# author's, which can be days before the merge. --first-parent gives a change that a merge brought the time
# of the merge.
newest_change() {
  local commits time commit
  git show "origin/main:$1" | cmp -s - "$1" || { echo "$1 is not the one on origin/main" >&2; return 1; }
  [[ -n $(part origin/main "$@") ]] || return 1
  commits=$(git rev-list --first-parent --timestamp origin/main -- "$1") || return 1
  while read -r time commit; do
    [[ $(part "$commit" "$@") == "$(part "$commit^" "$@")" ]] || { echo "$time"; return; }
  done <<<"$commits"
  return 1
}
definition_came_first() {
  local shallow times newest fault start
  shallow=$(git rev-parse --is-shallow-repository) || shallow=
  [[ $shallow == false ]] || {
    echo "when the definition was written is in git: this needs git and a clone with its whole history" >&2
    return 1
  }
  times=$(newest_change specs/README.md '^## Do we agree with BlindSpot[?]$' '^##? ' &&
    newest_change "$list" . '' &&
    newest_change specs/limits.yaml '^blindspot:' '^[^ ]') || return 1
  newest=$(sort -n <<<"$times" | tail -1)
  for fault in $compared; do
    start=$(awk -F'\t' -v fault="$fault" '$1 == fault {print $2}' "$first")
    "$jq" -en --arg start "$start" --argjson newest "$newest" '($start | fromdate) > $newest' >/dev/null 2>&1 ||
      return 1
  done
}
first=recordings/first.tsv
point "the definition of the comparison with BlindSpot is older than the first run of its faults" \
  specs/README.md definition_came_first

# When each outage was recorded first. The table dates the predictions against it.
one_first_each() { [[ $(awk -F'\t' 'NR > 1 {print $1}' "$first" | sort) == "$all_faults" ]]; }
# A start is written 2027-01-01T00:00:00Z, and an id has its time as 20270101T000000Z.
none_before_first() {
  awk -F'\t' '
    NR == FNR {time = $2; gsub(/[-:]/, "", time); start[$1] = time; next}
    FNR > 1 && $2 != "quiet" {
      split($1, part, "-")
      if (length(start[$2]) != 16 || start[$2] !~ /^[0-9]+T[0-9]+Z$/ || start[$2] > part[2]) bad = 1
    }
    END {exit bad}' "$first" "$index"
}
point "there is one first run for each fault, and for no other" "$first" one_first_each
point "no run of a fault in the index is older than its first run" "$first" none_before_first

# Nothing was left out: every run of the recording workflow since milestone 3 began is in runs.tsv.
log=recordings/runs.tsv
# Milestone 3 began after the newest run whose recordings are on the test bed of an earlier milestone.
first_run_of_3() {
  awk -F'\t' '
    NR == FNR {if ($1 == 1 || $1 == 2) earlier[$2] = 1; next}
    $8 in earlier && match($7, /\/recordings-[0-9]+\//) {
      number = substr($7, RSTART + 12, RLENGTH - 13) + 0
      if (number > last) last = number
    }
    END {if (!last) exit 1; print last + 1}' "$beds" "$index"
}
# Every run of the recording workflow, on every branch, as "number, attempts, status, title", with tabs.
# From the public API, with no token, page after page until an empty one.
recording_runs() {
  local number=1 answer count found=0
  local api='https://api.github.com/repos/abd-ulbasit/who-noticed/actions/workflows/record.yml/runs?per_page=100&page='
  while :; do
    answer=$(curl -fsSL --retry 3 "$api$number") ||
      { echo "the GitHub API did not give page $number of the runs (a rate limit, or no network?)" >&2; return 1; }
    count=$("$jq" '.workflow_runs | if type == "array" then length else error("not a list") end' \
      <<<"$answer" 2>/dev/null) || count=
    [[ -n $count ]] || { echo "page $number of the runs is not a list" >&2; return 1; }
    [[ $count != 0 ]] || break
    "$jq" -r '.workflow_runs[] | [.run_number, .run_attempt, .status, .display_title] | @tsv' <<<"$answer" ||
      return 1
    number=$((number + 1))
    found=1
  done
  ((found)) || { echo "GitHub has no run of the recording workflow" >&2; return 1; }
}
# In the functions below, $github is what recording_runs gave, and $begin what first_run_of_3 gave.
no_run_missing() {
  awk -F'\t' -v begin="$begin" '
    $1 >= begin + 0 {seen[$1 + 0] = 1; if ($1 + 0 > newest) newest = $1 + 0}
    END {for (run = begin + 0; run <= newest; run++) if (!(run in seen)) exit 1}' <<<"$github"
}
all_completed() { awk -F'\t' -v begin="$begin" '$1 >= begin + 0 && $3 != "completed" {exit 1}' <<<"$github"; }
# "Run again" keeps the number of a run and raises its attempt, so each attempt has its own line.
every_attempt_once() {
  awk -F'\t' -v begin="$begin" '
    NR == FNR {attempts[$1] = $2; next}
    FNR > 1 {
      if (seen[$1 FS $2]++ || !($1 in attempts) || $2 !~ /^[1-9][0-9]*$/ || $2 + 0 > attempts[$1] + 0) bad = 1
    }
    END {
      for (run in attempts) {
        if (run + 0 < begin + 0) continue
        for (attempt = 1; attempt <= attempts[run] + 0; attempt++) if (!((run FS attempt) in seen)) bad = 1
      }
      exit bad
    }' <(printf '%s\n' "$github") "$log"
}
# The title of a run says whether it was a trial: .github/workflows/record.yml writes it.
kinds_fit_titles() {
  awk -F'\t' -v begin="$begin" '
    NR == FNR {title[$1] = $4; if ($1 >= begin + 0 && $4 !~ /^record, (trial|full), /) bad = 1; next}
    FNR > 1 && $1 >= begin + 0 {
      if (title[$1] ~ /^record, trial, /) {
        if ($3 != "trial" && $3 != "planted") bad = 1
      } else if ($3 != "released" && $3 != "not released" && $3 != "planted") bad = 1
    }
    END {exit bad}' <(printf '%s\n' "$github") "$log"
}
logged_releases() {
  awk -F'\t' -v begin="$begin" 'FNR > 1 && $3 == "released" && $1 >= begin + 0 {print $1}' "$log" | sort -u
}
index_releases() {
  awk -F'\t' -v begin="$begin" '
    FNR > 1 {
      if (!match($7, /\/recordings-[0-9]+\//)) print "a line that names no run"
      else if ((number = substr($7, RSTART + 12, RLENGTH - 13) + 0) >= begin + 0) print number
    }' "$index" | sort -u
}
released_as_index() {
  local logged listed
  logged=$(logged_releases) && listed=$(index_releases) && [[ $logged == "$listed" ]]
}
# "publish true" in the title of a full run: its recordings were meant to be released.
asked_are_released() {
  local number logged asked
  logged=$(logged_releases) &&
    asked=$(awk -F'\t' -v begin="$begin" '$1 >= begin + 0 && $4 ~ /^record, full, publish true, / {print $1}' \
      <<<"$github") || return 1
  while read -r number; do
    [[ -z $number ]] || grep -qx "$number" <<<"$logged" || return 1
  done <<<"$asked"
}
begin=$(first_run_of_3) || begin=
point "the first run of milestone 3 can be worked out from the index" "$index" test -n "$begin"
github=$(recording_runs) && given=yes || given=
point "GitHub gave every run of the recording workflow" .github/workflows/record.yml test -n "$given"
# Without both, the points below would hold for no run at all.
if [[ -n $begin && -n $given ]]; then
  point "no run is missing since milestone 3 began" "$log" no_run_missing
  point "every run since then is completed" "$log" all_completed
  point "every attempt of those runs stands once in the list, and no other" "$log" every_attempt_once
  point "the kind of each run fits its title" "$log" kinds_fit_titles
  point "a run is released in the list exactly if the index has its recordings" "$log" released_as_index
  point "every full run that was asked to publish is released" "$log" asked_are_released
fi

# The same file twice, also through a link, would compare our table with itself.
same_table() { [[ ! $theirs -ef $ours ]] && cmp -s "$theirs" "$ours"; }
# "yours" is the rule set of "make score", so that this is not another table.
row_for_each() {
  local fault
  for fault in $all_faults; do grep -q "^| $fault | yours |" "$ours" 2>/dev/null || return 1; done
}
if [[ -n $theirs ]]; then
  point "the stranger's table is ours, byte for byte, and another file" "$theirs" same_table
  point "the table of make score has a row for each fault" "$ours" row_for_each
fi

every_row() {
  local fault set
  for fault in $all_faults; do
    for set in $sets; do grep -q "^| $fault | $set |" <<<"$part" || return 1; done
  done
}
if [[ -n $page ]]; then
  page_points "$page" "The results are for machines with a normal disk" "Fault 13 scales CoreDNS to zero" \
    "etcd may use 256 MiB here" "Fault 12 needs the app to move" \
    "asks for the custom resource every 15 seconds" "kind is not a real cluster" "could not be judged" \
    "Each outage was recorded" "Neither rule set was changed" \
    "This is about alerts firing, not about messages arriving" \
    "We sent this table to the authors of both rule sets on" \
    "We sent the comparison to the author of BlindSpot on"
  point "the table on the page has every fault with both rule sets" "$page" every_row
fi

[[ -n $theirs ]] || echo "Not looked at: the stranger's table (-stranger THEIRS OURS)"
[[ -n $page ]] || echo "Not looked at: the published page (-published PAGE)"
((failed == 0)) || exit 1
