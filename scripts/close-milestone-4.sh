#!/usr/bin/env bash
# May milestone 4 be closed?
# Usage: close-milestone-4.sh [-stranger THEIRS OURS] [-at-once PAGE | -published PAGE]
# Run it on a fresh clone, after "make table MILESTONE=4" and "make score RULES=rules". It reads those,
# the lists in recordings/, specs/, rules/ and git, asks GitHub what it ran and released, and has
# recordings/runs-due.sh work out again which run is due, and with a page recordings/new-rules.sh write the
# sentences again. It replays and scores nothing.
# THEIRS and OURS are two table.md files of "make score": the stranger's and ours. PAGE is the page of the
# milestone: -at-once before the authors of the two other sets have had the table for 7 days, -published
# after that. A path is from the repository root, or absolute.
# Without a page it does not look at one, and says so as its last line: a milestone is not closed with that.
# One line for each point, OK or FAIL, with its file. It names no outage of the six, no verdict and no
# alert, so that the output can be passed on.
# Exit status: 0 every point holds, 1 a point fails, 2 wrong arguments.
# The points are in closing.sh (releases, recordings, the stranger's table), closing-sealed.sh (the
# checksum, the order of events, the sealed files), closing-runs.sh (runs.tsv against GitHub),
# closing-opened.sh (what GitHub ran after the opening), closing-due.sh (trials and runs to make) and
# closing-page.sh (the page).
# shellcheck disable=SC2016 # in single quotes, $ is read by awk, not by the shell
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
  echo "usage: scripts/close-milestone-4.sh [-stranger THEIRS OURS] [-at-once PAGE | -published PAGE]" >&2
  exit 2
}
theirs='' ours='' page='' sentences=''
while (($#)); do
  case $1 in
    -stranger) [[ -z $theirs && -n ${2-} && -n ${3-} ]] || usage; theirs=$2 ours=$3; shift 3 ;;
    -at-once | -published)
      [[ -z $page && -n ${2-} ]] || usage
      page=$2 sentences=at-once
      [[ $1 == -at-once ]] || sentences=later
      shift 2
      ;;
    *) usage ;;
  esac
done

out=.runs/milestone-4
# shellcheck source=scripts/closing.sh
source scripts/closing.sh
# shellcheck source=scripts/closing-runs.sh
source scripts/closing-runs.sh
# shellcheck source=scripts/closing-sealed.sh
source scripts/closing-sealed.sh
# shellcheck source=scripts/closing-opened.sh
source scripts/closing-opened.sh
# shellcheck source=scripts/closing-due.sh
source scripts/closing-due.sh
# shellcheck source=scripts/closing-page.sh
source scripts/closing-page.sh

# sealed_points sets all three: the ids of the six, GitHub's runs, and when the opening's pull request was
# opened. Where it stops early they stay like this, and the points that need them fail.
six=none github='' opening_at=''
# The commit that was scored is the one that the page names, and without a page the one that is checked out.
# "none" is no commit, so the points that need one fail.
scored=$(git rev-parse HEAD)
[[ -z $page ]] || scored=$(scored_of "$page") || scored=none
sealed_points "$scored"

# The recordings. Not number_points: an outage may have too few scored recordings, and then it is in no
# number.
release_points
recorded=$(awk -F'\t' -v six="^($six)\$" 'NR > 1 && $3 == "yes" && $2 ~ six {print $2}' "$index" | sort -u)
point "at least one of the six has an accepted full recording" "$index" test -n "$recorded"
bed_point 4 "$recorded"
recording_points

read_titles
point "runs-due.sh goes through again, so each job that kept a recording has its report" "$out/runs-due.log" \
  runs_due
# Every run of the recording workflow since milestone 3 is in runs.tsv. The list of GitHub is the one that
# sealed_points got.
begin=$(first_run_after 1 2 3) || begin=
point "the first run of milestone 4 can be worked out from the index" "$index" test -n "$begin"
point "there is a list of GitHub's runs, from the point on the order of events" .github/workflows/record.yml \
  test -n "$github"
# Without both, the points below would hold for no run at all.
if [[ -n $begin && -n $github ]]; then
  point "no run is missing since milestone 3" "$log" no_run_missing "$begin"
  point "every run since then is completed" "$log" all_completed "$begin"
  point "every attempt of those runs stands once in the list, and no other" "$log" every_attempt_once "$begin"
  point "the kind of each run fits its title" "$log" kinds_fit_titles "$begin"
  point "a run is released in the list exactly if the index has its recordings" "$log" released_as_index "$begin"
  point "every full run that was asked to publish is released, or no job of it kept a recording" "$log" \
    asked_are_released "$begin" "$(left_nothing)"
fi

opened_points
trial_points
count_points

# The faults that "make score" scores: each one with an accepted recording.
all_faults=$(awk -F'\t' 'NR > 1 && $3 == "yes" && $2 != "quiet" {print $2}' "$index" | sort -u)
[[ -z $theirs ]] || stranger_points "$theirs" "$ours" "$all_faults"

[[ -n $theirs ]] || echo "Not looked at: the stranger's table (-stranger THEIRS OURS)"
if [[ -n $page ]]; then
  our_page_points "$sentences" "$page"
else
  echo "Not looked at: the page"
fi
((failed == 0)) || exit 1
