# shellcheck shell=bash
# What GitHub says about the runs of the recording workflow, compared with recordings/runs.tsv. It is apart
# from close-milestone-3.sh so that a later milestone compares in the same way. If it were wrong, a
# milestone would be closed with a run of the recording workflow left out.
#
# Sourced, never run: after closing.sh, which gives $jq and $index.
# recording_runs gives the runs. The caller keeps them in $github, which the other functions read. Each of
# those takes one argument, the number of the first run that counts.
# shellcheck disable=SC2154 # $github, $jq and $index are set by the script that sources this
log=recordings/runs.tsv

# Every run of the recording workflow, on every branch, as "number, attempts, status, title, created_at",
# with tabs. From the public API, with no token, page after page until an empty one.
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
    "$jq" -r '.workflow_runs[] | [.run_number, .run_attempt, .status, .display_title, .created_at] | @tsv' \
      <<<"$answer" || return 1
    number=$((number + 1))
    found=1
  done
  ((found)) || { echo "GitHub has no run of the recording workflow" >&2; return 1; }
}
no_run_missing() {
  awk -F'\t' -v begin="$1" '
    $1 >= begin + 0 {seen[$1 + 0] = 1; if ($1 + 0 > newest) newest = $1 + 0}
    END {for (run = begin + 0; run <= newest; run++) if (!(run in seen)) exit 1}' <<<"$github"
}
all_completed() { awk -F'\t' -v begin="$1" '$1 >= begin + 0 && $3 != "completed" {exit 1}' <<<"$github"; }
# "Run again" keeps the number of a run and raises its attempt, so each attempt has its own line.
every_attempt_once() {
  awk -F'\t' -v begin="$1" '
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
  awk -F'\t' -v begin="$1" '
    NR == FNR {title[$1] = $4; if ($1 >= begin + 0 && $4 !~ /^record, (trial|full), /) bad = 1; next}
    FNR > 1 && $1 >= begin + 0 {
      if (title[$1] ~ /^record, trial, /) {
        if ($3 != "trial" && $3 != "planted") bad = 1
      } else if ($3 != "released" && $3 != "not released" && $3 != "planted") bad = 1
    }
    END {exit bad}' <(printf '%s\n' "$github") "$log"
}
logged_releases() {
  awk -F'\t' -v begin="$1" 'FNR > 1 && $3 == "released" && $1 >= begin + 0 {print $1}' "$log" | sort -u
}
index_releases() {
  awk -F'\t' -v begin="$1" '
    FNR > 1 {
      if (!match($7, /\/recordings-[0-9]+\//)) print "a line that names no run"
      else if ((number = substr($7, RSTART + 12, RLENGTH - 13) + 0) >= begin + 0) print number
    }' "$index" | sort -u
}
released_as_index() {
  local logged listed
  logged=$(logged_releases "$1") && listed=$(index_releases "$1") && [[ $logged == "$listed" ]]
}
# "publish true" in the title of a full run: its recordings were meant to be released.
asked_are_released() {
  local number logged asked
  logged=$(logged_releases "$1") &&
    asked=$(awk -F'\t' -v begin="$1" '$1 >= begin + 0 && $4 ~ /^record, full, publish true, / {print $1}' \
      <<<"$github") || return 1
  while read -r number; do
    [[ -z $number ]] || grep -qx "$number" <<<"$logged" || return 1
  done <<<"$asked"
}
