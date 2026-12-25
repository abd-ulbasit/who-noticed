#!/usr/bin/env bash
# Try recordings/runs-seen.sh on a made-up GitHub. curl is a stand-in that answers from files and refuses
# an address it does not know, so no network is reached once jq is here. The answers have the shape of
# GitHub's, cut to the fields that the script reads. One made-up history holds every value of every
# column. Then it is spoiled in one place at a time, and the script must say why and leave no file.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

# The script finds this reason by its text. If the recorder words it anew, refusals.tsv has to change.
grep -qxF $'other\t^the injection was skipped$' "$root/specs/refusals.tsv" ||
  { echo "FAIL: specs/refusals.tsv no longer has the reason that the script looks for" >&2; exit 1; }

mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<'END'
#!/usr/bin/env bash
api='https://api.github.com/repos/abd-ulbasit/who-noticed/'
[[ $# == 4 && "$1 $2 $3" == "-fsSL --retry 3" ]] || { echo "stand-in: $*" >&2; exit 2; }
case $4 in
  "${api}actions/workflows/record.yml/runs?per_page=100&page="*) file=github/runs-${4##*=}.json ;;
  "${api}actions/runs/"*"/attempts/1/jobs?per_page=100") id=${4#"${api}actions/runs/"} file=github/jobs-${id%%/*}.json ;;
  "${api}releases?per_page=100&page="*) file=github/releases-${4##*=}.json ;;
  https://github.com/abd-ulbasit/who-noticed/releases/download/recordings-*) file=assets/${4#*/download/recordings-} ;;
  *) echo "stand-in: $*" >&2; exit 2 ;;
esac
echo "${4#"$api"}" >>asked
[[ -f $file ]] || { echo "curl: (22) The requested URL returned error: 403" >&2; exit 22; }
cat "$file"
END
chmod +x "$tmp/bin/curl"

made=$tmp/made
mkdir -p "$made"/{recordings,scripts,specs,github,.tools/bin}
cp "$root/recordings/runs-seen.sh" "$made/recordings/"
cp "$root"/scripts/{get-tools.sh,tools.txt} "$made/scripts/"
cp "$root/specs/refusals.tsv" "$made/specs/"
ln -s "$jq" "$jq.sha256" "$made/.tools/bin/"
cd "$made"

# time <hh:mm>: as GitHub writes it. recording <fault> <hh:mm> <letters>: an id, as the recorder makes it.
time_of() { echo "2027-01-02T$1:00Z"; }
recording() { echo "$1-20270102T${2/:/}00Z-$3"; }
# run <number> <title> [status] [conclusion] [branch]: one run, as the list of GitHub has it.
run() {
  "$jq" -nc --argjson number "$1" --arg title "$2" --arg status "${3-completed}" --arg conclusion "${4-success}" \
    --arg branch "${5-main}" '{run_number: $number, id: (1000 + $number), head_branch: $branch,
    status: $status, conclusion: $conclusion, display_title: $title}'
}
# job <name> <conclusion> <conclusion of the upload step> <start> <end>: a job that ended.
job() {
  "$jq" -nc --arg name "$1" --arg conclusion "$2" --arg upload "$3" --arg start "$(time_of "$4")" \
    --arg end "$(time_of "$5")" '{name: $name, status: "completed", conclusion: $conclusion,
    started_at: $start, completed_at: $end, steps: [{name: "Record", conclusion: $conclusion},
      {name: "Run actions/upload-artifact@cf430e03", conclusion: $upload}]}'
}
going_on() { "$jq" -nc --arg name "$1" '{name: $name, status: "in_progress", conclusion: null,
  started_at: "2027-01-02T10:00:00Z", completed_at: null, steps: [{name: "Record", conclusion: null}]}'; }
# jobs <run number> <job>...: the answer about the jobs of its first attempt.
jobs() {
  local number=$1
  shift
  printf '%s\n' "$@" | "$jq" -sc '{total_count: length, jobs: .}' >"github/jobs-$((1000 + number)).json"
}
# report <folder> <id> <reason>...: the ID.json of the recorder.
report() {
  local folder=$1 id=$2
  shift 2
  mkdir -p "$folder"
  "$jq" -nc --arg id "$id" '{id: $id, fault: ($id / "-")[0], accepted: ($ARGS.positional == []),
    problems: $ARGS.positional}' --args "$@" >"$folder/$id.json"
}
# page <number> <list key or -> <object>...: one page of a list.
page() {
  local file=$1 key=$2
  shift 2
  printf '%s\n' "$@" | "$jq" -sc --arg key "$key" 'if $key == "-" then . else {($key): .} end' >"github/$file.json"
}
# release <run number>: the release holds what is in its folder of assets.
release() {
  local file names=()
  for file in "assets/$1"/*; do names+=("${file##*/}" "${file##*/}"); names[${#names[@]} - 1]+=.tar.gz; done
  "$jq" -nc --arg run "$1" '{tag_name: "recordings-\($run)", assets: [$ARGS.positional[] |
    {browser_download_url: "https://github.com/abd-ulbasit/who-noticed/releases/download/recordings-\($run)/\(.)"}]}' \
    --args "${names[@]}"
}

trial='record, trial, publish false,'
full='record, full, publish true,'
trial_line='trial run: never scored'
slow='the run stopped early: etcd was slow before the injection, so nothing was broken: 99% took 192.5ms'
# Runs 1 to 20 have the old title and run 21 comes before the first run that names 19 or 20: none is asked
# about. The list of run 30 holds numbers, which the workflow takes too. That of run 32 is not closed: it is
# asked about, and GitHub made no job from it.
page runs-1 workflow_runs "$(run 32 "$trial [\"19\"" completed failure)" "$(run 31 "$trial [\"19\"]" completed failure)" \
  "$(run 30 'record, full, publish false, [19,20]' completed failure)" \
  "$(run 29 "$trial [\"19\",\"20\"]" completed cancelled)" "$(run 28 "$trial [\"20\",\"quiet\"]" queued null)" \
  "$(run 27 "$full [\"19\",\"quiet\"]" in_progress null)" "$(run 26 "$full [\"05\",\"07\"]")" \
  "$(run 25 "$full [\"19\",\"20\"]" completed cancelled)" "$(run 24 "$trial [\"19\"]" completed failure x-skip)"
old=()
for number in {19..1}; do old+=("$(run "$number" record)"); done
page runs-2 workflow_runs "$(run 23 "$full [\"19\",\"20\",\"quiet\",\"quiet\"]" completed failure)" \
  "$(run 22 "$trial [\"19\",\"20\",\"05\",\"quiet\"]")" "$(run 21 'record, full, publish false, ["quiet"]')" \
  "$(run 20 record)" "${old[@]}"
echo '{"workflow_runs":[]}' >github/runs-3.json

# Run 22, a trial. Run 05 is of another outage: its report is not one, and is never read.
jobs 22 "$(job 'record (19)' success success 10:00 10:20)" "$(job 'record (20)' success success 10:00 10:20)" \
  "$(job 'record (05)' success success 10:00 10:20)" "$(job 'record (quiet)' success success 10:00 10:20)" \
  "$(job publish success - 10:21 10:22)"
t19=$(recording 19 10:03 aaaa) t20=$(recording 20 10:04 bbbb) tq=$(recording quiet 10:05 cccc)
report recordings/trials/22 "$t19" "$trial_line" 'the before check of fault "19" says unclear, want works'
report recordings/trials/22 "$t20" "$trial_line"
report recordings/trials/22 "$tq" "$trial_line" 'the before check of fault "19" says unclear, want works' \
  'faults/05.yaml has no check' 'the end check of fault "19" says broken, want works'
echo 'not read' >"recordings/trials/22/$(recording 05 10:06 dddd).json"
# Run 23, a full run. Its two quiet jobs started in the same second.
jobs 23 "$(job 'record (19)' success success 10:00 11:40)" "$(job 'record (20)' failure failure 10:00 10:05)" \
  "$(job 'record (quiet)' success success 10:00 11:40)" "$(job 'record (quiet)' failure success 10:00 10:20)"
f19=$(recording 19 10:03 eeee) q1=$(recording quiet 10:03 1111) q2=$(recording quiet 10:03 2222)
report assets/23 "$f19"
report assets/23 "$q1"
report assets/23 "$q2" "$slow"
# Run 24, on another branch, with the injection skipped.
jobs 24 "$(job 'record (19)' failure success 10:00 10:20)"
s19=$(recording 19 10:03 ffff)
report recordings/trials/24 "$s19" "$trial_line" 'the injection was skipped' 'no check after the injection says broken'
# Run 25, cancelled. One job kept nothing. The other kept a recording with reasons of every kind.
jobs 25 "$(job 'record (19)' cancelled failure 10:00 10:05)" "$(job 'record (20)' cancelled success 10:00 11:40)"
c20=$(recording 20 10:03 abab)
report assets/25 "$c20" 'window_end is missing' "$slow" 'the injection took 4m0s, more than the 3m0s of fault "20"' \
  'the injection took 5m0s, more than the 3m0s of fault "20"'
# Run 27 goes on. Run 28 has no job yet. Run 29 ended before its jobs were made, and run 31 has none.
jobs 27 "$(job 'record (19)' success success 10:00 11:40)" "$(going_on 'record (quiet)')"
jobs 28
jobs 29 "$(job record cancelled - 10:00 10:00)"
jobs 30 "$(job 'record (19)' failure failure 10:00 10:05)" "$(job 'record (20)' cancelled failure 10:00 10:05)"
jobs 31
jobs 32
report assets/230 "$(recording 19 10:03 2300)"
page releases-1 - "$(release 25)" "$(release 23)" "$(release 230)"
echo '[]' >github/releases-2.json

header='run fault kind branch state skipped recording refused'
want=$header"
22 19 trial main kept no $t19 outage
22 20 trial main kept no $t20 -
22 quiet trial main kept no $tq outage:05,outage:19
23 19 full main kept no $f19 -
23 20 full main lost no - -
23 quiet full main kept no $q1 -
23 quiet full main kept no $q2 machine
24 19 trial x-skip kept yes $s19 outage,other
25 19 full main cancelled no - -
25 20 full main kept no $c20 outage,machine,other
27 19 full main running no - -
27 quiet full main running no - -
28 20 trial main running no - -
28 quiet trial main running no - -
29 19 trial main cancelled no - -
29 20 trial main cancelled no - -
30 19 full main lost no - -
30 20 full main cancelled no - -
31 19 trial main lost no - -"
want=${want// /$'\t'}

repo=$tmp/repo
seen=$repo/.runs/milestone-4/seen.tsv
failed=0
report_failure() {
  printf 'FAIL: %s: status %s, output:\n%s\nfile:\n%s\n' "$1" "$status" "$out" "$(cat "$seen" 2>/dev/null)" >&2
  failed=1
}
# seen_of <ids...>: run the script in the made-up repository, over a file from before.
seen_of() {
  mkdir -p "${seen%/*}"
  echo old >"$seen"
  status=0
  out=$(cd "$repo" && PATH="$tmp/bin:$PATH" recordings/runs-seen.sh 4 "$@" 2>&1) || status=$?
}
# passes <case> <the file it must write> command...
passes() {
  local name=$1 text=$2
  shift 2
  rm -rf "$repo" && cp -R "$made" "$repo"
  (cd "$repo" && "$@")
  seen_of 19 20
  [[ $status == 0 && $(cat "$seen") == "$text" ]] || report_failure "$name"
}
# plant <case> <what the script must say> command...: the command spoils a fresh copy.
plant() {
  local name=$1 says=$2
  shift 2
  rm -rf "$repo" && cp -R "$made" "$repo"
  (cd "$repo" && "$@")
  seen_of 19 20
  [[ $status != 0 && $out == *"$says"* && ! -e $seen ]] || report_failure "$name"
}
# change <file> <jq expression>
change() { "$jq" -c "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
write() { printf '%s\n' "$2" >"$1"; }

passes "the made-up history" "$want" true
[[ $out == *"3 jobs of other outages are not in it"* ]] || report_failure "the others are counted"
# Three pages of runs, nine runs with a job of 19, 20 or quiet, run 32 and two pages of releases.
[[ $out == *"after 15 requests of the API"* && $(grep -c -v '^https' "$repo/asked") == 15 ]] ||
  report_failure "the number of requests"
# A quiet job that ended early takes the early report, or the other job would be left with none.
q3=$(recording quiet 10:30 1111)
later() {
  rm "assets/23/$q1.json" && report assets/23 "$q3"
  page releases-1 - "$(release 25)" "$(release 23)"
}
reordered=${want//$q1$'\t'-/swap}
reordered=${reordered//$q2$'\t'machine/$q2$'\t'machine$'\n'23$'\t'quiet$'\t'full$'\t'main$'\t'kept$'\t'no$'\t'$q3$'\t'-}
reordered=${reordered//23$'\t'quiet$'\t'full$'\t'main$'\t'kept$'\t'no$'\t'swap$'\n'/}
passes "quiet jobs that ended at other times" "$reordered" later
# The job that ended first fits both reports, the other one the later report alone. So the first must take the
# earlier report, in whatever order the release lists them.
overlapping() {
  later
  change github/jobs-1023.json \
    '.jobs[2].started_at = "2027-01-02T10:20:00Z" | .jobs[3].completed_at = "2027-01-02T11:00:00Z"'
  change github/releases-1.json '.[].assets |= reverse'
}
passes "reports that a release lists backwards" "$reordered" overlapping
# title <page> <run number> <title>
title() {
  change "github/$1.json" "(.workflow_runs[] | select(.run_number == $2) | .display_title) = $("$jq" -n --arg t "$3" '$t')"
}
passes "a line break in a list" "$want" title runs-2 22 "$trial [\"19\",
\"20\",\"05\",\"quiet\"]"
# A full run from another branch has no release and decides nothing, so what it kept needs no report.
other_branch() {
  change github/runs-1.json '.workflow_runs = [.workflow_runs[0] + {run_number: 33, id: 1033, head_branch: "x-plant",
    display_title: "record, full, publish false, [\"19\",\"quiet\"]"}] + .workflow_runs'
  jobs 33 "$(job 'record (19)' success success 10:00 11:40)" "$(job 'record (quiet)' failure success 10:00 10:20)"
}
bare=$'\n33 19 full x-plant kept no - -\n33 quiet full x-plant kept no - -'
passes "a full run of another branch" "$want${bare// /$'\t'}" other_branch
rm -rf "$repo" && cp -R "$made" "$repo"
seen_of 41 42
[[ $status == 0 && $(cat "$seen") == "${header// /$'\t'}" ]] || report_failure "no run names the outages"
seen_of
[[ $status != 0 && $out == *"say which milestone and which outages"* && ! -e $seen ]] || report_failure "no outage"

plant "a rate limit" "60 answers an hour" rm github/runs-1.json
plant "a later page refused" "60 answers an hour" rm github/runs-3.json
plant "jobs refused" "60 answers an hour" rm github/jobs-1023.json
plant "releases refused" "60 answers an hour" rm github/releases-2.json
plant "an empty answer" "page 1 of actions/workflows/record.yml/runs is not a list" write github/runs-1.json ''
plant "an answer that is not JSON" "page 2 of actions/workflows/record.yml/runs is not a list" \
  write github/runs-2.json '<html>'
plant "releases that are no list" "page 1 of releases is not a list" write github/releases-1.json '{"message":"x"}'
plant "no run at all" "GitHub has no run" write github/runs-1.json '{"workflow_runs":[]}'
plant "more jobs than a page holds" "does not hold all its jobs" change github/jobs-1023.json '.total_count = 101'
plant "an empty answer about jobs" "does not hold all its jobs" write github/jobs-1023.json ''
plant "a job that the title does not name" "a job that its title does not name" \
  change github/jobs-1030.json '.jobs[0].name = "record (20)"'
plant "a title that cannot be read" "run 26 has a title that cannot be read" \
  change github/runs-1.json '(.workflow_runs[] | select(.run_number == 26) | .display_title) = "record"'

# jq does not read these lists. GitHub reads some of them, and then they have jobs.
unreadable="has a title that cannot be read"
single="['19','20','05','quiet']"
plant "single quotes in the first run" "run 22 $unreadable" title runs-2 22 "$trial $single"
plant "single quotes in a later run" "run 23 $unreadable" title runs-2 23 "$full ['19','20','quiet','quiet']"
commas() {
  title runs-1 31 "$trial [\"19\",]"
  jobs 31 "$(job 'record (19)' failure failure 10:00 10:05)"
}
plant "a comma at the end of a list" "run 31 $unreadable" commas
lists() {
  title runs-1 31 "$trial [[\"19\"]]"
  jobs 31 "$(job 'record (19)' failure failure 10:00 10:05)"
}
plant "a list of lists" "run 31 $unreadable" lists
plant "an unreadable list of a queued run" "run 28 $unreadable" title runs-1 28 "$trial ['20','quiet']"
plant "an unreadable list of a cancelled run" "run 32 $unreadable" change github/runs-1.json \
  '(.workflow_runs[] | select(.run_number == 32) | .conclusion) = "cancelled"'
plant "an unreadable list with too many jobs to see" "run 32: the answer about its jobs" change github/jobs-1032.json \
  '.total_count = 101'

# jq reads these lists, but a name in them is not an id as it stands, and the job may record outage 19 all
# the same: ./19 opens its fault file. Such a list must stop the script, not count as another outage.
odd() {
  title runs-2 23 "$full [$1]"
  jobs 23 "$(job "record ($2)" success success 10:00 11:40)"
}
plant "an id written as a path" "run 23 $unreadable" odd '"./19"' ./19
plant "an id written as a fraction" "run 23 $unreadable" odd 19.0 19
plant "an id with a line break after it" "run 23 $unreadable" odd '"19\n"' 19
# Every name in a list has to be an id as it stands: one good name does not make up for another.
mixed() {
  title runs-2 23 "$full [\"05\",\"./19\"]"
  jobs 23 "$(job 'record (05)' success success 10:00 11:40)" "$(job 'record (./19)' success success 10:00 11:40)"
}
plant "a good id beside one written as a path" "run 23 $unreadable" mixed

once="does not have each number once"
plant "a run that is gone" "$once: 26 is missing" \
  change github/runs-1.json 'del(.workflow_runs[] | select(.run_number == 26))'
plant "the oldest run is gone" "$once: 1 is missing" \
  change github/runs-2.json 'del(.workflow_runs[] | select(.run_number == 1))'
plant "a run that comes twice" "$once: 23 is there twice" change github/runs-1.json \
  ".workflow_runs += [$(run 23 "$full [\"19\",\"20\",\"quiet\",\"quiet\"]" completed failure)]"

plant "a full run without release" "run 23 is a full run with publish false" change github/runs-2.json \
  '(.workflow_runs[] | select(.run_number == 23) | .display_title) |= sub("publish true"; "publish false")'
only_quiet() {
  change github/runs-2.json '(.workflow_runs[] | select(.run_number == 23) | .display_title)
    = "record, full, publish false, [\"quiet\"]"'
  jobs 23 "$(job 'record (quiet)' success success 10:00 11:40)"
}
plant "a full quiet run without release" "run 23 is a full run with publish false" only_quiet
plant "a release without the report" "kept a recording and has no report" \
  change github/releases-1.json 'del(.[1].assets[] | select(.browser_download_url | endswith("eeee.json")))'
plant "no release" "kept a recording and has no report" write github/releases-1.json '[]'
plant "a report that cannot be downloaded" "60 answers an hour" rm "assets/23/$f19.json"
plant "no report of a trial" "kept a recording and has no report" rm -r recordings/trials/24
plant "a report without a job" "the report $f19 of run 23 has no job" \
  change github/jobs-1023.json '.jobs[0].steps[1].conclusion = "failure"'
plant "a report of another time" "kept a recording and has no report" \
  change github/jobs-1023.json '.jobs[0].started_at = "2027-01-02T10:04:00Z"'
plant "a job that ended before the report" "kept a recording and has no report" \
  change github/jobs-1023.json '.jobs[0].completed_at = "2027-01-02T10:02:00Z"'
nothing_kept() { report recordings/trials/31 "$(recording 19 10:03 9999)" "$trial_line"; }
plant "a report of a run whose jobs kept nothing" "of run 31 has no job that kept a recording" nothing_kept
# Its publish job can have made the release a moment before the run ends.
released_already() {
  report assets/27 "$(recording 19 10:03 9999)"
  page releases-1 - "$(release 27)" "$(release 25)" "$(release 23)"
}
passes "a run that goes on has no report to read" "$want" released_already

# A report that was changed so that it does not fit.
spoiled() { plant "$1" "the report $t20.json does not fit" change "recordings/trials/22/$t20.json" "$2"; }
spoiled "a report with another id" '.id = "20-20270102T100400Z-0000"'
spoiled "a report of another fault" '.fault = "19"'
spoiled "accepted with a problem" '.accepted = true'
spoiled "refused without a problem" '.problems = []'
spoiled "problems that are no list" '.problems = "no"'
spoiled "a report without accepted" 'del(.accepted)'
reason() { change "recordings/trials/22/$1.json" ".problems += [\"$2\"]"; }
plant "a reason that no line fits" "0 lines of specs/refusals.tsv fit, in the report $t20, the reason: a new one" \
  reason "$t20" 'a new one'
twice() { printf 'other\t^trial run\n' >>specs/refusals.tsv; }
plant "a reason that two lines fit" "2 lines of specs/refusals.tsv fit" twice
plant "a quiet run whose reason names no fault" "names no fault" reason "$tq" 'no check after the injection says broken'

((failed == 0)) || exit 1
ok=1
echo "OK: runs-seen.sh"
