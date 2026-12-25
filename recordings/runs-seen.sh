#!/usr/bin/env bash
# What GitHub and the recorder say about each run of some outages, for the script that works out which
# run is due. It asks GitHub's public API, with no token, reads the reports of the recorder, and writes
# .runs/milestone-N/seen.tsv: a line for each job of the recording workflow that names one of the outages
# or a quiet run, from the first run that names one of the outages on, oldest run first. It is apart so
# that what GitHub says is not mixed with what follows from it. If it were wrong, an outage would be
# withdrawn or kept, or run once more or once less.
#
#   recordings/runs-seen.sh 4 19 20 21 22 23 24
#
# It decides nothing and reads no score, so it shows no verdict and no alert. In the line of a job without
# a recording, "no", "-" and "-" stand in the last three columns and say nothing: read the state first.
# A full run from a branch other than main is never released and decides nothing: a job of it that kept a
# recording is "kept" with these three.
# Within one run, the order of the lines is not that of its list, which GitHub's jobs do not show. The list
# decides which of two full runs of an outage in one run is extra, so a program that reads this file has to
# stop if one of the two is.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAIL: $1" >&2; exit 1; }
seen=.runs/milestone-${1-}/seen.tsv
# First, so that no file from before is left if anything fails.
rm -f "$seen"
(($# >= 2)) || fail "say which milestone and which outages, as in: recordings/runs-seen.sh 4 19 20"
shift
scripts/get-tools.sh jq
jq=.tools/bin/jq
# What gets a line: the outages and the quiet runs. As words, and as the same list for jq.
names=" $* quiet "
wanted=$(printf '%s\n' "$@" quiet | "$jq" -Rnc '[inputs]')

# get <address>: sets $answer.
get() {
  answer=$(curl -fsSL --retry 3 "$1") ||
    fail "could not get $1. Without a token the API of GitHub gives 60 answers an hour (that limit, or no network?)"
}
requests=0
# ask <path>: one request of the API.
ask() {
  requests=$((requests + 1))
  get "https://api.github.com/repos/abd-ulbasit/who-noticed/$1"
}
# part <jq filter>: that part of $answer. With -e it also fails if the answer is empty or has no such part.
part() { "$jq" -ce "$1" <<<"$answer" 2>/dev/null; }
# all_pages <path> <filter for the list of a page>: every page until an empty one, in $all.
all_pages() {
  local number=1 list
  all='[]'
  while :; do
    ask "$1?per_page=100&page=$number"
    list=$(part "$2 | arrays") || fail "page $number of $1 is not a list"
    [[ $list != '[]' ]] || break
    all=$(printf '%s\n' "$all" "$list" | "$jq" -cs add)
    number=$((number + 1))
  done
}

# jobs_of <run number> <id>: the jobs of its first attempt, in $answer. A second attempt of a recording
# ends in its first step.
jobs_of() {
  ask "actions/runs/$2/attempts/1/jobs?per_page=100"
  part '. as $page | .jobs | arrays | select(length == $page.total_count)' >/dev/null ||
    fail "run $1: the answer about its jobs does not hold all its jobs (a page holds 100 at most)"
}

all_pages actions/workflows/record.yml/runs .workflow_runs
[[ $all != '[]' ]] || fail "GitHub has no run of the recording workflow"
# Each run has its number, so a run that was deleted, or that the answers left out, shows as a gap. If the
# newest run is missing, this does not show it.
wrong=$("$jq" -r 'map(.run_number) | . as $has
  | [(range(1; max + 1) | select(IN($has[]) | not) | "\(.) is missing"),
     (group_by(.)[] | select(length > 1) | "\(.[0]) is there twice")] | join(", ")' <<<"$all")
[[ -z $wrong ]] || fail "the list of runs of GitHub does not have each number once: $wrong"

# The workflow writes the title, and GitHub makes the jobs from its list. "old" is the title that says
# nothing, from before. The faults are null if the title or the list cannot be read here, also if a name in
# the list is not "quiet" or two digits: the job of ./19 records outage 19 too.
listed=$("$jq" -c '
  map({number: .run_number, id, branch: .head_branch, status, conclusion, old: (.display_title == "record")}
    + ([.display_title
        | capture("^record, (?<kind>trial|full), publish (?<publish>true|false), (?<list>.*)$"; "p")]
      | first // {}))
  | map(.faults = ([.list // empty | fromjson? | arrays | map(tostring)
      | select(all(test("^([0-9]{2}|quiet)\\z")))] | first))
  | sort_by(.number)' <<<"$all")
# GitHub reads lists that jq does not, such as one in single quotes. So a run whose list cannot be read
# here is passed over only if GitHub made no job from it: it ended, nobody cancelled it, and no job of it
# is called "record (...)".
while read -r number id status conclusion; do
  unread="run $number has a title that cannot be read, and jobs may have been made from it"
  [[ $status == completed && $conclusion != cancelled ]] || fail "$unread"
  jobs_of "$number" "$id"
  part '.jobs | all(.name | startswith("record (") | not)' >/dev/null || fail "$unread"
done < <("$jq" -r '.[] | select(.faults == null and (.old | not))
  | [.number, .id, .status, .conclusion] | join(" ")' <<<"$listed")

# The runs that count: from the first whose title names one of the outages, to the newest.
runs=$("$jq" -c --argjson wanted "$wanted" '
  map(.faults //= [])
  | (map(.faults | any(IN($wanted[] | select(. != "quiet")))) | index(true)) as $first
  | if $first == null then [] else .[$first:] end
  | map(if .kind then . else error("run \(.number) has a title that cannot be read") end)' <<<"$listed")
others=$("$jq" --argjson wanted "$wanted" '[.[].faults[] | select(IN($wanted[]) | not)] | length' <<<"$runs")

# The jobs of one run. A run that goes on has no release yet, so a recording of it cannot be read: such a
# job is still running.
# What the title names and has no job: the jobs are not made yet, or the run ended before they were.
jobs_of_run='
  .[0] as $run | .[1]
  | map((.name | capture("^record \\((?<fault>.*)\\)$"))
      + (any(.steps[]?; (.name | startswith("Run actions/upload-artifact@")) and .conclusion == "success") as $kept
        | {state: (if .status != "completed" or ($kept and $run.status != "completed") then "running"
            elif $kept then "kept" elif .conclusion == "cancelled" then "cancelled" else "lost" end),
          started: .started_at, ended: .completed_at}))
  | . as $jobs
  | (reduce $jobs[].fault as $fault ($run.faults; index([$fault]) as $at
      | if $at == null then error("run \($run.number) has a job that its title does not name") else del(.[$at]) end))
  | $jobs + map({fault: ., state: (if $run.status != "completed" then "running"
      elif $run.conclusion == "cancelled" then "cancelled" else "lost" end)})
  | map(select(.fault | IN($wanted[])))'

# report <file or address of an ID.json>: adds it to $reports, if it is of an outage or a quiet run.
report() {
  local name=${1##*/} id text line
  id=${name%.json}
  [[ $names == *" ${id%%-*} "* ]] || return 0
  if [[ $1 == https://* ]]; then
    get "$1"
    text=$answer
  else
    text=$(<"$1")
  fi
  line=$("$jq" -ce --arg id "$id" 'select(.id == $id and .fault == ($id / "-")[0] and (.problems | type) == "array"
    and .accepted == (.problems == [])) | {id, fault, problems}' <<<"$text" 2>/dev/null) ||
    fail "the report $name does not fit: its id and fault are those of its name, and it is accepted if it has no problem"
  reports+=$line$'\n'
}

# The lines of one run, from its jobs and from $reports on standard input. A report belongs to a job of its
# fault that kept a recording and ran at the time in the id. Several quiet jobs can fit one report: the job
# that ended first takes the earliest, which finds a place for each if there is one. A full run from another
# branch has no release, so its jobs may be left without a report: they are "bare". specs/refusals.tsv
# gives each reason its kind. In a quiet run a reason of the kind outage says which fault it is about.
lines_of_run='
  def taken: .id / "-" | .[1];
  def compact: gsub("[-:]"; "");
  ($table | rtrimstr("\n") / "\n" | .[1:] | map(. / "\t")) as $rows
  | def refused($report):
      [$report.problems[] as $text
        | [$rows[] | select(.[1] as $pattern | $text | test($pattern)) | .[0]]
        | if length != 1 then error("\(length) lines of specs/refusals.tsv fit, in the report \($report.id), "
            + "the reason: \($text)") else .[0] end
        | select(. != "-")
        | if . == "outage" and $report.fault == "quiet" then "outage:" + ($text
            | first(capture("fault \"(?<f>[^\"]*)\""), capture("faults/(?<f>[^ ]*)\\.yaml")).f
              // error("a reason in \($report.id) names no fault: \($text)")) else . end]
      | unique | sort_by((split(":")[0]) as $kind | ["outage", "machine", "other"] | index($kind))
      | if . == [] then "-" else join(",") end;
    sort_by(taken) as $reports
  | ($run.kind == "full" and $run.branch != "main") as $unreleased
  | (reduce ($jobs | map(select(.state == "kept")) | sort_by(.ended))[] as $job ({left: $reports, bare: []};
      (.left | map(.fault == $job.fault and taken >= ($job.started | compact) and taken <= ($job.ended | compact))
        | index(true)) as $at
      | if $at != null then del(.left[$at])
        elif $unreleased then .bare += [$job]
        else error("run \($run.number): a job of \($job.fault) kept a recording and has no report") end)) as $matched
  | if $matched.left != []
    then error("the report \($matched.left[0].id) of run \($run.number) has no job that kept a recording")
    else . end
  | ($reports | map([.fault, "kept", (if .problems | index(["the injection was skipped"]) then "yes" else "no" end),
      .id, refused(.)]))
    + ($jobs | map(select(.state != "kept")) + $matched.bare | map([.fault, .state, "no", "-", "-"]))
  | sort[] | [$run.number, .[0], $run.kind, $run.branch] + .[1:] | @tsv'

lines='' releases=''
while read -r run; do
  read -r number id status kind publish branch <<<"$("$jq" -r \
    '[.number, .id, .status, .kind, .publish, .branch] | join(" ")' <<<"$run")"
  jobs_of "$number" "$id"
  jobs=$(printf '%s\n' "$run" "$(part .jobs)" | "$jq" -cs --argjson wanted "$wanted" "$jobs_of_run")

  # A run that goes on has nothing to read yet. Else every report is read, also if no job kept a recording.
  reports=''
  if [[ $status != completed ]]; then
    :
  elif [[ $kind == trial ]]; then
    for file in recordings/trials/"$number"/*.json; do
      [[ ! -e $file ]] || report "$file"
    done
  elif [[ $publish == true ]]; then
    if [[ -z $releases ]]; then
      all_pages releases .
      releases=$all
    fi
    urls=$("$jq" -r --arg tag "recordings-$number" '.[] | select(.tag_name == $tag)
      | .assets[].browser_download_url | select(endswith(".json"))' <<<"$releases")
    for url in $urls; do report "$url"; done
  elif [[ $branch == main ]] && "$jq" -e 'any(.state == "kept")' <<<"$jobs" >/dev/null; then
    fail "run $number is a full run with publish false, and a job of it kept a recording: its report cannot be read"
  fi
  found=$(printf '%s' "$reports" |
    "$jq" -rs --argjson run "$run" --argjson jobs "$jobs" --rawfile table specs/refusals.tsv "$lines_of_run")
  [[ -z $found ]] || lines+=$found$'\n'
done < <("$jq" -c --argjson wanted "$wanted" '.[] | select(any(.faults[]; IN($wanted[])))' <<<"$runs")

# Written in one go, at the end, so that a step that fails leaves no half file.
mkdir -p "${seen%/*}"
printf 'run\tfault\tkind\tbranch\tstate\tskipped\trecording\trefused\n%s' "$lines" >"$seen"
echo "wrote $seen after $requests requests of the API; $others jobs of other outages are not in it" >&2
