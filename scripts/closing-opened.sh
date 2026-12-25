# shellcheck shell=bash
# The points of closing milestone 4 about what GitHub ran once the six were opened, from the titles of the
# runs: each full run of them was public and from main, none twice, none planted, no trial came after the
# first of them, and no quiet run came between the opening and the first run of them. If it were wrong, one
# of the six could be recorded in private, or tried again until it looked right.
#
# Stricter than specs/README.md on purpose. There, a run from a branch other than main or with the injection
# skipped decides nothing. Here such a full run of the six, such a trial after the first full run, and such
# a report of the six (closing-due.sh) still fail a point. A quiet run on main between the opening and the
# first run of the six fails one too. No later change mends any of these: this script can then not close
# the milestone.
#
# Sourced, never run: after closing.sh, closing-runs.sh and closing-sealed.sh. It reads $github, $six and
# $opening_at as sealed_points left them, and asks nothing. No line names a sealed outage.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
# shellcheck disable=SC2154 # $github, $six, $opening_at, $jq, $log, $is_time and $read_title are set before

# The runs whose title says what they ran, in $titled. "six" holds the names of the six that a run has. A
# title that cannot be read is not here: sealed_points fails for it.
read_titles() {
  titled=$("$jq" -Rnc --arg six "^($six)\$" "$read_title"'
    [inputs | select(. != "") | split("\t") as [$number, $attempts, $status, $title, $created, $branch, $id]
      | ($title | read_title) | select(. != null)
      | . + {number: ($number | tonumber), $created, $branch, $id, six: [.list[] | select(test($six))]}]' \
    <<<"$github")
}
# titled_holds <jq expression> [argument of jq...]
titled_holds() { "$jq" -e "${@:2}" "$is_time$1" <<<"$titled" >/dev/null 2>&1; }
# There is a full run that names one of the six, and the expression holds for each.
each_full_of_six() { titled_holds "map(select(.kind == \"full\" and .six != [])) | . != [] and all(.[]; $1)"; }
none_of_six_planted() {
  local numbers
  numbers=$("$jq" -r '.[] | select(.six != []) | .number' <<<"$titled") && [[ -n $numbers ]] &&
    awk -F'\t' 'NR == FNR {six[$1] = 1; next} $1 in six && $3 == "planted" {exit 1}' <(echo "$numbers") "$log"
}
# A trial in the same second as the first full run counts as after it.
no_trial_after() {
  titled_holds '(map(select(.kind == "full" and .branch == "main" and .six != []) | .created) | min) as $first
    | $first != null
      and all(.[] | select(.kind == "trial" and (.six != [] or any(.list[]; . == "quiet")));
        (.created | time) and .created < $first)'
}

# recordings/runs-seen.sh, and so every point of closing-due.sh that rests on it, starts at the first run
# that names one of the six. A quiet run after the opening and before that one has their checks, and
# runs-seen.sh never sees it: it could be refused for one of them, or kept private, and made again. Equal to
# the opening is after it.
no_quiet_run_unseen() {
  [[ -n $opening_at ]] && titled_holds '(map(select(.six != []) | .number) | min) as $first
    | $first != null
      and all(.[] | select(.number < $first and .branch == "main" and any(.list[]; . == "quiet"));
        (.created | time) and .created < $opening)' --arg opening "$opening_at"
}

opened_points() {
  local workflow=.github/workflows/record.yml
  point "every full run of the six was asked to publish" "$workflow" each_full_of_six '.publish == "true"'
  point "every full run of the six was started from main" "$workflow" each_full_of_six '.branch == "main"'
  point "no run names one of the six twice" "$workflow" titled_holds \
    'map(select(.six != [])) | . != [] and all(.[]; (.six | length) == (.six | unique | length))'
  point "no run of one of the six is listed as planted" "$log" none_of_six_planted
  point "no trial was created after the first full run of the six" "$workflow" no_trial_after
  point "no quiet run on main came between the opening and the first run of the six" "$workflow" \
    no_quiet_run_unseen
}
