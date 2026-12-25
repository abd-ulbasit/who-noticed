# shellcheck shell=bash
# The points of closing milestone 4 that rest on recordings/runs-due.sh, run again now: no run of the six is
# left to make, and each report of a trial is the one that GitHub's job made, as far as that can be seen.
# If it were wrong, a milestone would be closed with a run still to make, or with a report that somebody
# changed to keep or to withdraw an outage.
#
# Sourced, never run: after closing-opened.sh, whose read_titles has to have run. It reads $six, $titled,
# and $recorded: the ids of the six that have an accepted full recording, one on each line. What runs-due.sh
# prints can name one of the six, so it goes into a file. No line of these points names one.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
# shellcheck disable=SC2154 # $six, $titled, $recorded, $out and $jq are set before

ran=''
# It leaves no due.tsv if a run is extra or a third recording may not have been due, and stops if the order
# of a list of one run decides something: then this script cannot close the milestone until a person has
# looked and the script knows the case.
runs_due() {
  ran=''
  mkdir -p "$out" && [[ $six != none ]] || return 1
  # shellcheck disable=SC2086 # each id is one word
  recordings/runs-due.sh 4 ${six//|/ } >"$out/runs-due.log" 2>&1 && ran=yes
}

# The numbers of the runs of which no job kept a recording: each name of the title has its line in seen.tsv,
# and each of these says lost or cancelled. Nothing can be released of such a run.
left_nothing() {
  [[ -n $ran ]] || return 0
  "$jq" -r --rawfile seen "$out/seen.tsv" '($seen | rtrimstr("\n") / "\n" | .[1:] | map(. / "\t")) as $lines
    | .[] | . as $run | [$lines[] | select(.[0] == ($run.number | tostring))]
    | select(length == ($run.list | length) and all(.[]; .[4] | IN("lost", "cancelled")))
    | $run.number' <<<"$titled"
}

# runs-seen.sh read every report, of trials and of full runs, and says in seen.tsv where one has it.
none_skipped() {
  [[ -n $ran ]] && awk -F'\t' -v six="^($six)\$" '
    NR > 1 && $2 ~ six {lines++; if ($6 != "no") bad = 1}
    END {exit !lines || bad}' "$out/seen.tsv"
}
# For each trial of the six or of quiet, from the first trial of the six on: the jobs of a name that ended
# well are as many as the reports of that name with no problem but that it is a trial. runs-seen.sh has
# checked that the reports and the jobs that kept a recording fit. GitHub is asked once for each such run.
reports_fit_jobs() {
  local trials number id answer well clean file wanted="^($six|quiet)\$"
  local api=https://api.github.com/repos/abd-ulbasit/who-noticed/actions/runs
  trials=$("$jq" -r '(map(select(.kind == "trial" and .six != []) | .number) | min) as $first
    | select($first != null) | .[]
    | select(.kind == "trial" and .number >= $first and (.six != [] or any(.list[]; . == "quiet")))
    | "\(.number) \(.id)"' <<<"$titled") && [[ -n $trials ]] || return 1
  while read -r number id; do
    answer=$(curl -fsSL --retry 3 "$api/$id/attempts/1/jobs?per_page=100") ||
      { echo "the GitHub API did not give the jobs of run $number (a rate limit, or no network?)" >&2; return 1; }
    "$jq" -e '.total_count as $all | .jobs | type == "array" and length == $all' <<<"$answer" >/dev/null 2>&1 ||
      return 1
    well=$("$jq" -r --arg wanted "$wanted" '.jobs[] | select(.conclusion == "success") | .name
      | capture("^record \\((?<name>.*)\\)$").name | select(test($wanted))' <<<"$answer" | sort) || return 1
    clean=$(for file in recordings/trials/"$number"/*.json; do
      [[ ! -e $file ]] || "$jq" -r --arg wanted "$wanted" \
        'select(.problems == ["trial run: never scored"]) | .fault | select(test($wanted))' "$file" 2>/dev/null ||
        exit 1
    done | sort) || return 1
    [[ $well == "$clean" ]] || return 1
  done <<<"$trials"
}

# due.tsv and next.tsv have a line for each of the six, and next.tsv one for quiet.
# shellcheck disable=SC2086 # each id is one word
every_outage_over() {
  local lines
  [[ -n $ran && -f $out/due.tsv ]] &&
    lines=$(awk -F'\t' 'NR > 1 {print $1, ($2 == "done" || $2 == "withdrawn")}' "$out/due.tsv" | sort) &&
    [[ $lines == "$(printf '%s 1\n' ${six//|/ } | sort)" ]]
}
# shellcheck disable=SC2086 # each id is one word
no_run_extra() {
  local lines
  [[ -n $ran && -f $out/next.tsv ]] &&
    lines=$(awk -F'\t' 'NR > 1 {print $1, $4}' "$out/next.tsv" | sort) &&
    [[ $lines == "$(printf '%s -\n' ${six//|/ } quiet | sort)" ]]
}
quiet_runs_over() {
  [[ -n $ran && -f $out/next.tsv ]] &&
    awk -F'\t' '$1 == "quiet" && $2 == "over" {lines++} END {exit lines != 1}' "$out/next.tsv"
}
# A withdrawn outage, and one with no accepted recording, has no fault file. Each other one of the six has.
fault_files_are_recorded() {
  local id has is
  [[ $six != none ]] || return 1
  for id in ${six//|/ }; do
    has='' is=''
    [[ ! -e specs/faults/$id.yaml ]] || has=yes
    ! grep -qx "$id" <<<"$recorded" || is=yes
    [[ $has == "$is" ]] || return 1
  done
}

trial_points() {
  point "no report of the six says that the injection was skipped" "$out/seen.tsv" none_skipped
  point "a report of a trial has no other problem exactly if its job ended well" recordings/trials \
    reports_fit_jobs
}
count_points() {
  point "no run of the six is left to make: each outage is done or withdrawn" "$out/due.tsv" every_outage_over
  point "no run of the six is extra" "$out/next.tsv" no_run_extra
  point "the quiet runs are over" "$out/next.tsv" quiet_runs_over
  point "the six have a fault file exactly where they have an accepted full recording" specs/faults \
    fault_files_are_recorded
}
