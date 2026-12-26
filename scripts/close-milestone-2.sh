#!/usr/bin/env bash
# May milestone 2 be closed, and does the stop rule of docs/PRD.md apply?
# Usage: close-milestone-2.sh [-published PAGE]
# It reads what "make table MILESTONE=2" left in .runs/milestone-2, recordings/index.tsv and
# recordings/milestones.tsv, and asks GitHub which files are released. It downloads each released
# ID.json, and the archive of an accepted run that is not unpacked. It replays and scores nothing.
# PAGE is the page with the published table, under the heading "## The table", a path from the
# repository root or absolute. The rows of the six there must be those of .runs/milestone-2/table.md, and
# above that heading those that recordings/short-table.sh prints from .runs/milestone-2/table.tsv. An empty
# line has to stand above and below each of the two tables.
# One line for each point, OK or FAIL, with its file. Then STOP or GO ON, only when every point on the
# recordings holds. Never a fault or a verdict, so that the output can be passed on.
# Exit status: 0 every point holds, 1 a point fails, 2 wrong arguments, 3 every point holds and STOP.
# The points on the releases, the recordings and the page are in closing.sh. Those that hold the page
# against what the program wrote are in closing-published.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

[[ $# == 0 || ($# == 2 && $1 == -published && -n $2) ]] ||
  { echo "usage: scripts/close-milestone-2.sh [-published PAGE]" >&2; exit 2; }
page=${2:-}
out=.runs/milestone-2
# shellcheck source=scripts/closing.sh
source scripts/closing.sh
# shellcheck source=scripts/closing-published.sh
source scripts/closing-published.sh

release_points
bed_point 2 '01 02 03 06 09 10'
number_points
recording_points

# The stop rule. docs/PRD.md, "Risks and when to stop": "If both sets get the same verdict on all six
# outages of milestone 2, publish the recordings and stop". Each outage has more than one recording, so
# "the same verdict on all six outages" is read here as: in every recording of each of the six, on this
# test bed, the two sets have the same verdict. One recording in which they differ is enough to go on.
# The verdict is .verdict of the score file, not the cell of the table, which can carry "*" or a count
# of rules. A recording that is not scored has an empty one with both sets.
# Only now: "the same in every recording" is also true when there is no recording.
answer=
if ((failed == 0)); then
  answer="STOP: both sets get the same verdict on all six outages"
  for fault in $faults; do
    for id in $(accepted "\$2 == \"$fault\""); do
      same=$("$jq" -s '.[0].verdict == .[1].verdict' \
        "$runs/$id/stack-defaults.score.json" "$runs/$id/awesome.score.json")
      [[ $same == true ]] || answer="GO ON"
    done
  done
fi

if [[ -n $page ]]; then
  page_points "$page" "kind is not a real cluster" "could not be judged" "Each outage was recorded" \
    "Neither rule set was changed" "We sent this table to the authors of both rule sets on" \
    "This is about alerts firing, not about messages arriving" "Six outages are not a grade"
  point "the page says when the prediction for fault 3 was written, or that there is none" "$page" says \
    "The prediction for fault 3 was written on" "The owner wrote no prediction for fault 3"
  # The rows of the six of this milestone, and the lines that name the columns. The page may hold the rows of
  # the other outages too.
  table_points "$page" '0?(1|2|3|6|9|10)'
fi

[[ -z $answer ]] || echo "$answer"
((failed == 0)) || exit 1
[[ $answer != STOP* ]] || exit 3
