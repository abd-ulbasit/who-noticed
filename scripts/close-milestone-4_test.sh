#!/usr/bin/env bash
# Try scripts/close-milestone-4.sh on a made-up repository: one story that passes, then plants for each
# point. curl is a stand-in that answers from files, so nothing here reaches the network. Stand-ins for
# recordings/runs-due.sh and recordings/new-rules.sh leave the files of the case. The ids 19 to 24 stand for
# the six: no outage is meant by any of them.
# The points of closing.sh and closing-sealed.sh have tests of their own. Here the slow ones answer at once,
# and one case for each file shows that the script calls the real ones. closing-seam_test.sh runs all the
# real scripts together.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# The made-up repository must see no setting and no repository of whoever runs this.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq
# The made-up pages, and the cases for the points about the page.
# shellcheck source=scripts/closing-page_cases.sh
source "$root/scripts/closing-page_cases.sh"

mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<'END'
#!/usr/bin/env bash
api='https://api.github.com/repos/abd-ulbasit/who-noticed/'
[[ $# == 4 && "$1 $2 $3" == "-fsSL --retry 3" ]] || { echo "stand-in: $*" >&2; exit 2; }
case $4 in
  "${api}actions/workflows/record.yml/runs?per_page=100&page="*) file=github/${4##*=}.json ;;
  "${api}actions/runs/"*"/attempts/1/jobs?per_page=100") id=${4#"${api}actions/runs/"} file=jobs/${id%%/*}.json ;;
  *) echo "stand-in: $*" >&2; exit 2 ;;
esac
[[ -f $file ]] || { echo "curl: (22) The requested URL returned error: 403" >&2; exit 22; }
cat "$file"
END
chmod +x "$tmp/bin/curl"

index=recordings/index.tsv
log=recordings/runs.tsv
trials=recordings/trials
due=.runs/milestone-4/due.tsv
next=.runs/milestone-4/next.tsv
download=https://github.com/abd-ulbasit/who-noticed/releases/download
at=20270102T000000Z # the time in every id
scored=cccccccccccccccccccccccccccccccccccccccc # the commit that the made-up pages name

# The functions down to "fill" write into the made-up repository, which is the working folder.
# line <fault> <bed> <run that released it>: an accepted recording.
line() {
  printf '%s\t%s\tyes\t\t1\tsum\t%s\t%s\n' "$1-$at-a" "$1" "$download/recordings-$3/$1.tar.gz" "$2" >>"$index"
}
# title <trial or full> <publish> <name...>
title() {
  local kind=$1 publish=$2 list
  list=$(printf '"%s",' "${@:3}")
  printf 'record, %s, publish %s, [%s]' "$kind" "$publish" "${list%,}"
}
# github_run <number> <title>: one run, as GitHub's API gives it. It was created on the day of its number.
github_run() {
  "$jq" -nc --argjson number "$1" --arg title "$2" --arg at "$(printf '2027-01-%02dT00:00:00Z' "$1")" \
    '{run_number: $number, run_attempt: 1, status: "completed", display_title: $title, created_at: $at,
      head_branch: "main", id: (1000 + $number)}'
}
# jobs <run number> <name:record[:upload[:job]]...>: the jobs of its first attempt, with how the step that
# records ended, the one that keeps the recording, and the job. A job ends well if its steps do.
jobs() {
  printf '%s\n' "${@:2}" | "$jq" -Rsc '[split("\n")[] | select(. != "") | split(":")
    | .[1] as $record | (.[2] // "success") as $upload
    | {name: "record (\(.[0]))",
       conclusion: (.[3] // if [$record, $upload] == ["success", "success"] then "success" else "failure" end),
       steps: [{name: "Set up job", conclusion: "success"}, {name: "Record", conclusion: $record},
         {name: "Run actions/upload-artifact@cf430e03", conclusion: $upload}]}]
    | {total_count: length, jobs: .}' >"jobs/$((1000 + $1)).json"
}
# report <run number> <name> [reason...]: the ID.json of a trial. A trial always has the first reason.
report() {
  mkdir -p "$trials/$1"
  "$jq" -nc --arg fault "$2" '{fault: $fault, problems: (["trial run: never scored"] + $ARGS.positional)}' \
    --args "${@:3}" >"$trials/$1/$2-$at-t.json"
}
# seen <run> <name> <trial or full> <state>: a line of seen.tsv.
seen() { printf '%s\t%s\t%s\tmain\t%s\tno\t-\t-\n' "$@" >>case/seen.tsv; }
# Run 19 is a quiet run, 20 the trial of all, where 24 is refused, and 21 a second quiet trial. 22 to 24 are
# the full runs: 22 and 23 are released, and 24 left nothing. 24 is withdrawn.
fill() {
  local n id runs=()
  mkdir -p recordings specs/faults github jobs case .runs/milestone-4/runs
  printf 'milestone\tbed_sha256\n1\tbed1\n2\tbed2\n3\tbed3\n4\tbed4\n' >recordings/milestones.tsv
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$index"
  line 04 bed3 18
  for id in 19 20 21 22 23; do line "$id" bed4 22; done
  line quiet bed4 23
  for id in 04 19 20 21 22 23 quiet; do : >"specs/faults/$id.yaml"; done

  for n in 1 2 3 4 5 6 7 8 9 10; do runs+=("$(github_run "$n" record)"); done
  for n in 11 12 13 14 15 16 17; do runs+=("$(github_run "$n" "$(title trial false 05)")"); done
  runs+=("$(github_run 18 "$(title full true 04)")" "$(github_run 19 "$(title full false quiet)")")
  runs+=("$(github_run 20 "$(title trial false quiet 19 20 21 22 23 24)")")
  runs+=("$(github_run 21 "$(title trial false quiet)")")
  runs+=("$(github_run 22 "$(title full true 19 20 21 22 23)")" "$(github_run 23 "$(title full true quiet 19)")")
  runs+=("$(github_run 24 "$(title full true 20)")")
  printf '%s\n' "${runs[@]}" | "$jq" -sc '{workflow_runs: reverse}' >github/1.json
  echo '{"workflow_runs":[]}' >github/2.json
  printf 'run\tattempt\tkind\twhy\n' >"$log"
  printf '%s\t1\t%s\tmade up\n' 19 'not released' 20 trial 21 trial 22 released 23 released 24 'not released' >>"$log"

  jobs 20 quiet:success 19:success 20:success 21:success 22:success 23:success 24:failure
  jobs 21 quiet:success
  for id in quiet 19 20 21 22 23; do report 20 "$id"; done
  report 20 24 'no check after the injection says broken'
  report 21 quiet

  printf 'run\tfault\tkind\tbranch\tstate\tskipped\trecording\trefused\n' >case/seen.tsv
  for id in quiet 19 20 21 22 23 24; do seen 20 "$id" trial kept; done
  seen 21 quiet trial kept
  for id in 19 20 21 22 23; do seen 22 "$id" full kept; done
  seen 23 quiet full kept
  seen 23 19 full kept
  seen 24 20 full lost
  printf 'fault\tstate\treason\trun\n' >case/due.tsv
  printf '%s\tdone\tmade up\t-\n' 23 19 20 22 21 >>case/due.tsv
  printf '24\twithdrawn\tmade up\t20\n' >>case/due.tsv
  printf 'what\tnext\twhy\textra\n' >case/next.tsv
  printf '%s\tdone\tmade up\t-\n' 23 19 24 20 22 21 >>case/next.tsv
  printf 'quiet\tover\tmade up\t-\n' >>case/next.tsv

  {
    printf '| fault | rule set | our verdict |\n|---|---|---|\n'
    printf '| %s | yours | MadeUp |\n' 04 19 20 21 22 23
  } >ours.md
  cp ours.md theirs.md
  fill_pages
}
in_repo() {
  git -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false -c maintenance.auto=false "$@"
}

made=$tmp/made
mkdir -p "$made"/{scripts,recordings,.tools/bin}
cp "$root"/scripts/{close-milestone-4.sh,closing.sh,closing-runs.sh,closing-sealed.sh,closing-opened.sh} \
  "$root"/scripts/{closing-due.sh,closing-page.sh} "$made/scripts/"
# jq is there already. The real get-tools.sh would compare its checksum in every case, which is slow.
ln -s "$jq" "$made/.tools/bin/"
printf '#!/usr/bin/env bash\n' >"$made/scripts/get-tools.sh"
chmod +x "$made/scripts/get-tools.sh"
# What it prints names one of the six, as that of the real script can.
cat >"$made/recordings/runs-due.sh" <<'END'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $* == "4 23 19 24 20 22 21" ]] || { echo "stand-in: $*" >&2; exit 2; }
mkdir -p .runs/milestone-4
rm -f .runs/milestone-4/{seen,next,due}.tsv
for file in case/*.tsv; do cp "$file" .runs/milestone-4/; done
echo "start now: a full run of 19"
echo "run 22 of outage 19 is extra" >&2
[[ ! -e case/fails ]] || exit 1
END
chmod +x "$made/recordings/runs-due.sh"
# As the real one: it wants the ids in the order of their numbers here, deletes its pages first, and can
# name one of the six when it fails.
cat >"$made/recordings/new-rules.sh" <<'END'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $* == "4 19 20 21 22 23 24" && ${RULES-} == rules ]] || { echo "stand-in: $* ${RULES-}" >&2; exit 2; }
mkdir -p .runs/new-rules
rm -f .runs/new-rules/{at-once,later,details}.md
echo "FAIL: fault 19 is withdrawn but has an accepted recording" >&2
[[ ! -e case/new-rules-fails ]] || exit 1
cp case/new-rules/*.md .runs/new-rules/
END
chmod +x "$made/recordings/new-rules.sh"
(cd "$made" && printf '.runs/\n.tools/\n' >.gitignore && in_repo init -q -b main && fill && in_repo add -A &&
  in_repo commit -q -m made-up && in_repo update-ref refs/remotes/origin/main HEAD)

# Three copies. "quick": the sealed points and the slow ones of closing.sh answer at once. "records": the
# real closing.sh. "sealed": the real closing-sealed.sh.
# The stand-in gives the ids in the order of LIST, which is that of its checksums, and GitHub's runs. As in
# the real one, $github keeps what recording_runs printed, also if it failed.
sealed_stand_in() {
  cat <<'END'
sealed_points() {
  six='23|19|24|20|22|21'
  opening_at=2027-01-19T12:00:00Z # after run 19, before run 20
  github=$(recording_runs) || true
  # A case with a page writes into case/scored what the page names.
  point "stand-in: the sealed points of the scored commit" HEAD test "$1" = \
    "$(cat case/scored 2>/dev/null || git rev-parse HEAD)"
}
END
}
slow_stand_ins() {
  printf '%s() { true; }\n' released_are_listed each_outage all_scored both_or_neither same_bed archives_have_their_beds
}
for copy in quick records sealed; do cp -R "$made" "$tmp/$copy"; done
sealed_stand_in >>"$tmp/quick/scripts/closing-sealed.sh"
slow_stand_ins >>"$tmp/quick/scripts/closing.sh"
sealed_stand_in >>"$tmp/records/scripts/closing-sealed.sh"
slow_stand_ins >>"$tmp/sealed/scripts/closing.sh"
for copy in quick records sealed; do
  (cd "$tmp/$copy" && in_repo add -A && in_repo commit -q --allow-empty -m made-up &&
    in_repo update-ref refs/remotes/origin/main HEAD)
done

repo=$tmp/repo
from=$tmp/quick
madeup() { rm -rf "$repo" && cp -R "$from" "$repo"; }
failed=0
report_case() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}
# Run the script. Whatever it finds, it may name no outage of the six, no verdict and no alert.
closing() {
  status=0
  out=$(cd "$repo" && PATH="$tmp/bin:$PATH" scripts/close-milestone-4.sh "$@" 2>&1) || status=$?
  # Neither the number of a run of GitHub, of a line of the page nor of an error of curl is an id.
  local said
  said=$(sed -E 's/ run [0-9]+ / /g; s/^line [0-9]+ of the page: //; s/curl: \(22\)//' <<<"$out")
  ! grep -qE "(^|[^0-9a-f])(19|2[0-4])([^0-9a-f]|\$)|MadeUp|made up|$at" <<<"$said" ||
    report_case "an outage, a verdict or an alert is printed"
}
# expect <case> <the lines that must say FAIL, and no others> [argument...]
expect() {
  closing "${@:3}"
  [[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$2" ]] || report_case "$1"
}
# plant <case> <lines> command...: the command spoils a fresh copy.
plant() {
  madeup
  (cd "$repo" && "${@:3}")
  expect "$1" "$2"
}
# passes <case> command...: every point holds, and it says what it did not look at.
passes() {
  madeup
  (cd "$repo" && "${@:2}")
  closing
  [[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == 36 && $(tail -1 <<<"$out") == "Not looked at: the page" ]] ||
    report_case "$1"
}
# columns <file> <awk program>: change a file with tabs.
columns() { awk -F'\t' -v OFS='\t' "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
change() { "$jq" -c "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
# run <number> <jq program>: change one run that GitHub gives.
run() { change github/1.json "(.workflow_runs[] | select(.run_number == $1)) |= ($2)"; }
titled() { run "$1" ".display_title = $("$jq" -Rn --arg title "$(title "${@:2}")" '$title')"; }
kind() { columns "$log" "\$1 == $1 {\$3 = \"$2\"} {print}"; }

fail() { printf 'FAIL: %s: %s' "$1" "$2"; }
whole=$(fail "the clone has its whole history" .git)
accepted=$(fail "at least one of the six has an accepted full recording" "$index")
bed=$(fail "milestone 4 has one test bed" recordings/milestones.tsv)
beds=$(fail "every test bed of the index is under a milestone" recordings/milestones.tsv)
two_beds=$(fail "no test bed is under two milestones" recordings/milestones.tsv)
third_set=$(fail "there is no score of a third rule set" .runs/milestone-4/runs)
goes=$(fail "runs-due.sh goes through again, so each job that kept a recording has its report" \
  .runs/milestone-4/runs-due.log)
begin=$(fail "the first run of milestone 4 can be worked out from the index" "$index")
listed=$(fail "there is a list of GitHub's runs, from the point on the order of events" .github/workflows/record.yml)
gap=$(fail "no run is missing since milestone 3" "$log")
completed=$(fail "every run since then is completed" "$log")
once=$(fail "every attempt of those runs stands once in the list, and no other" "$log")
kinds=$(fail "the kind of each run fits its title" "$log")
released=$(fail "a run is released in the list exactly if the index has its recordings" "$log")
asked=$(fail "every full run that was asked to publish is released, or no job of it kept a recording" "$log")
published=$(fail "every full run of the six was asked to publish" .github/workflows/record.yml)
from_main=$(fail "every full run of the six was started from main" .github/workflows/record.yml)
twice=$(fail "no run names one of the six twice" .github/workflows/record.yml)
planted=$(fail "no run of one of the six is listed as planted" "$log")
late=$(fail "no trial was created after the first full run of the six" .github/workflows/record.yml)
unseen=$(fail "no quiet run on main came between the opening and the first run of the six" \
  .github/workflows/record.yml)
skipped=$(fail "no report of the six says that the injection was skipped" .runs/milestone-4/seen.tsv)
fits=$(fail "a report of a trial has no other problem exactly if the recorder ended well in its job" "$trials")
strays=$(fail "each file in recordings/trials is a report in the folder of a trial that ran its outage" \
  "$trials")
over=$(fail "no run of the six is left to make: each outage is done or withdrawn" "$due")
extra=$(fail "no run of the six is extra" "$next")
quiet=$(fail "the quiet runs are over" "$next")
files=$(fail "the six have a fault file exactly where they have an accepted full recording" specs/faults)
same="FAIL: the stranger's table is ours, byte for byte, and another file: theirs.md"
rows="FAIL: the table of make score has a row for each fault: ours.md"
# all <line...>: the lines, one below the other.
all() { printf '%s\n' "$@"; }

passes "the story that passes" true
[[ $out == *"Not looked at: the stranger's table (-stranger THEIRS OURS)"* ]] || report_case "the stranger's table"
grep -q 'outage 19 is extra' "$repo/.runs/milestone-4/runs-due.log" || report_case "what runs-due.sh said"

# The real closing.sh: without a release, a table and score files its points fail.
from=$tmp/records
madeup
expect "the points of closing.sh are called" "$(all \
  "$(fail "every released recording stands in the index as it was released" "$index")" \
  "$(fail "the table counts the scored recordings that the score files hold" .runs/milestone-4/table.tsv)" \
  "$(fail "an accepted run that is not unpacked has the test bed of its archive" "$index")" \
  "$(fail "every accepted recording has a score with each rule set" .runs/milestone-4/runs)" \
  "$(fail "the score, the manifest and the index name the same test bed" .runs/milestone-4)")"

# The real closing-sealed.sh: nothing was sealed here, so it has no ids and no runs, and every point that
# needs them fails.
from=$tmp/sealed
without_ids=$(all "$accepted" "$goes" "$listed" "$published" "$from_main" "$twice" "$planted" "$late" "$unseen" \
  "$skipped" "$fits" "$strays" "$over" "$extra" "$quiet" "$files")
madeup
expect "the points of closing-sealed.sh are called" "$(all \
  "$(fail "the checkout is clean and newest, and the scored commit is on main, not before the opening" origin/main)" \
  "$(fail "the checksum came in one commit, is one line and was never changed" specs/sealed.txt)" \
  "$(fail "by GitHub's clock: checksum, then rules, then opening, then the runs of the six" rules)" \
  "$(fail "the rules are the same at the tag rules-1, at the opening, at the score and now" rules)" \
  "$(fail "nothing else changed since the checksum, or the page links the pull request" docs/milestones/4.md)" \
  "$(fail "the sealed files are those of the checksum, and no other" specs/sealed/LIST)" \
  "$(fail "the fault files of the six are the sealed ones, and there is no other" specs/faults)" \
  "$without_ids")"
plant "a shallow clone" "$(all "$whole" "$without_ids")" eval 'git rev-parse HEAD >.git/shallow'
from=$tmp/quick

# The recordings.
# Not one accepted recording of the six, and so none of their fault files.
none_accepted() { columns "$index" '$2 ~ /^(19|2[0-4])$/ {$3 = "no"} {print}' && rm specs/faults/[12][0-9].yaml; }
plant "no accepted recording of the six" "$accepted" none_accepted
plant "no test bed of milestone 4" "$(all "$beds" "$bed")" columns recordings/milestones.tsv '$1 != 4'
plant "a test bed under two milestones" "$two_beds" eval 'printf "3\tbed4\n" >>recordings/milestones.tsv'
third() { mkdir ".runs/milestone-4/runs/19-$at-a" && echo '{}' >".runs/milestone-4/runs/19-$at-a/other.score.json"; }
plant "a score of a third rule set" "$third_set" third

# The runs on GitHub against runs.tsv.
plant "no run of an earlier milestone in the index" "$begin" columns "$index" '$2 != "04"'
no_list=$(all "$listed" "$published" "$from_main" "$twice" "$planted" "$late" "$unseen" "$fits" "$strays")
plant "GitHub refuses the list" "$no_list" rm github/1.json
plant "GitHub refuses the second page" "$no_list" rm github/2.json
plant "GitHub gives an empty answer" "$no_list" cp /dev/null github/1.json
passes "an older run that is not completed" run 12 '.status = "in_progress"'
passes "an older run that is missing" change github/1.json 'del(.workflow_runs[] | select(.run_number == 11))'
passes "an older run asked to publish and not released" titled 17 full true 05
gone() {
  change github/1.json 'del(.workflow_runs[] | select(.run_number == 21))' && columns "$log" '$1 != 21' &&
    rm -r "$trials/21"
}
plant "a run is missing" "$gap" gone
plant "a run that is not completed" "$completed" run 24 '.status = "in_progress"'
plant "an attempt that is not listed" "$once" columns "$log" '$1 != 21'
plant "a trial listed as a full run" "$kinds" kind 21 'not released'
plant "a quiet run listed as released, without recordings" "$released" kind 19 released
kept() { columns case/seen.tsv "\$1 == 24 {\$5 = \"$1\"} {print}"; }
plant "not released, though a job kept a recording" "$asked" kept kept
plant "not released, and a job is still running" "$asked" kept running
passes "not released, and its job was cancelled" kept cancelled
plant "not released, and seen.tsv does not have each name of the title" "$asked" titled 24 full true 20 05
one_kept() { titled 24 full true 20 21 && seen 24 21 full kept; }
plant "not released, though one of its two jobs kept a recording" "$asked" one_kept

# What GitHub ran after the opening.
plant "a full run of the six with publish off" "$published" titled 24 full false 20
plant "a full run of the six from another branch" "$from_main" run 24 '.head_branch = "side"'
# It is not the first full run: that is the first one from main.
early() { titled 19 full true 19 && run 19 '.head_branch = "side"' && seen 19 19 full lost; }
plant "a full run from another branch before the trials" "$from_main" early
again() { titled 24 full true 20 20 && seen 24 20 full lost; }
plant "one of the six twice in a full run" "$twice" again
plant "one of the six twice in a trial" "$twice" titled 21 trial false quiet 19 19
passes "quiet twice in a run" titled 21 trial false quiet quiet
plant "a planted run of one of the six" "$planted" kind 24 planted
passes "a planted quiet run" kind 19 planted
plant "a trial in the same second as the first full run" "$late" run 21 '.created_at = "2027-01-22T00:00:00Z"'
plant "a quiet trial after the first full run" "$late" run 21 '.created_at = "2027-01-25T00:00:00Z"'
plant "a trial of the six after the first full run" "$late" run 20 '.created_at = "2027-01-23T00:00:00Z"'
plant "a trial without a time" "$late" run 21 '.created_at = ""'
later_other() {
  titled 21 trial false 05 && run 21 '.created_at = "2027-01-25T00:00:00Z"' && rm -r "$trials/21"
}
passes "a trial of another outage after the first full run" later_other
no_full() { titled 22 full true quiet && titled 23 full true quiet && titled 24 full true quiet; }
plant "no full run of the six" "$(all "$published" "$from_main" "$late")" no_full
# Run 19, a full quiet run with publish off, is from before the opening, as the story has it.
after_opening() { run 19 '.created_at = "2027-01-19T18:00:00Z"'; }
plant "a quiet full run with publish off between the opening and the first of the six" "$unseen" after_opening
alone() { titled 19 trial false quiet && kind 19 trial && after_opening; }
plant "a quiet trial alone between the opening and the first of the six" "$unseen" alone
plant "a quiet run in the same second as the opening" "$unseen" run 19 '.created_at = "2027-01-19T12:00:00Z"'
plant "a quiet run without a time before the first of the six" "$unseen" run 19 '.created_at = ""'
on_side() { after_opening && run 19 '.head_branch = "side"'; }
passes "a quiet run from a branch between the opening and the first of the six" on_side
other_between() { titled 19 full false 05 && after_opening; }
passes "another outage between the opening and the first of the six" other_between
# No quiet run is before the first of the six here, and without the time the point fails all the same.
no_time() { sed -i.bak 's/opening_at=.*/opening_at=/' scripts/closing-sealed.sh && titled 19 full false 05; }
plant "no time of the opening" "$unseen" no_time

# The reports of the trials.
spoil() { change "$trials/$1/$2-$at-t.json" '.problems += ["made up"]'; }
plant "a report says refused where the job ended well" "$fits" spoil 20 19
clean() { change "$trials/20/24-$at-t.json" '.problems = ["trial run: never scored"]'; }
plant "a report says nothing is wrong where the job failed" "$fits" clean
# What counts is the recorder and what it left, not the job: a cluster that cannot be deleted comes later.
not_deleted() { jobs 20 19:success:success:failure 24:failure && rm "$trials"/20/{quiet,20,21,22,23}-*; }
passes "a job failed after a good recording was kept" not_deleted
not_kept() { jobs 21 quiet:success:failure; }
not_kept_nor_reported() { not_kept && rm -r "$trials/21"; }
passes "a good recording could not be kept, and has no report" not_kept_nor_reported
plant "a good recording could not be kept, and has a report" "$fits" not_kept
kept_as_refused() { jobs 21 quiet:failure:success:success; }
plant "the recorder refused, in a job that ended well" "$fits" kept_as_refused
no_steps() { change jobs/1021.json 'del(.jobs[].steps)'; }
plant "GitHub gives no steps" "$fits" no_steps
plant "a report of the second quiet trial says refused" "$fits" spoil 21 quiet
other() { titled 21 trial false quiet 05 && jobs 21 quiet:success 05:success && report 21 05; }
passes "another outage in a trial is not asked about" other
passes "a quiet trial from before the opening is not asked about" \
  eval 'titled 19 trial false quiet && kind 19 trial'
plant "no report of a job that ended well" "$fits" rm "$trials/20/21-$at-t.json"
plant "one report more than jobs that ended well" "$fits" cp "$trials/20/19-$at-t.json" "$trials/20/19-second.json"
plant "a report that is no JSON" "$fits" eval "echo no >$trials/21/quiet-second.json"
plant "no jobs: a refused request" "$fits" rm jobs/1021.json
plant "no jobs: an empty answer" "$fits" cp /dev/null jobs/1021.json
plant "no jobs: a message" "$fits" eval 'echo "{\"message\":\"no\"}" >jobs/1021.json'
plant "not all jobs are in the answer" "$fits" change jobs/1021.json '.total_count = 2'
# Then the first run of the six is a full run, and each report of run 20 is of an outage that it did not run.
plant "no trial of the six" "$(all "$unseen" "$fits" "$strays")" titled 20 trial false quiet
# stray <file>: a report that says refused, so that the count of clean reports stays.
stray() { mkdir -p "$(dirname "$trials/$1")" && echo '{"problems":["made up"]}' >"$trials/$1"; }
plant "a report in the folder of a full run" "$strays" stray "22/19-$at-t.json"
plant "a report in the folder of a run that GitHub does not have" "$strays" stray "0/19-$at-t.json"
plant "a report of an outage that the trial of its folder did not run" "$strays" stray "21/19-$at-t.json"
plant "a report outside a folder" "$strays" stray "19-$at-t.json"
plant "a text file in the folder of a trial" "$strays" stray 20/19-notes.txt
none_well() { jobs 20 19:failure && jobs 21 quiet:failure && rm -r "$trials"; }
passes "no job of a trial ended well, and there is no report" none_well
plant "GitHub refuses the list, and no report is there" "$no_list" eval 'rm -r github/1.json "$trials"'
skip() { columns case/seen.tsv "\$1 == $1 && \$2 == \"$2\" {\$6 = \"yes\"} {print}"; }
plant "a trial report of the six with a skipped injection" "$skipped" skip 20 19
plant "a full report of the six with a skipped injection" "$skipped" skip 22 23
passes "a quiet run with a skipped injection" skip 23 quiet
plant "no line of the six in seen.tsv" "$(all "$asked" "$skipped")" columns case/seen.tsv 'NR == 1 || $2 == "quiet"'

# The number of runs.
plant "runs-due.sh fails, and leaves its files" "$(all "$goes" "$asked" "$skipped" "$over" "$extra" "$quiet")" \
  touch case/fails
plant "a run is due" "$over" columns case/due.tsv '$1 == 22 {$2 = "due"} {print}'
plant "an outage without a line in due.tsv" "$over" columns case/due.tsv '$1 != 22'
plant "a line in due.tsv for another outage" "$over" eval 'printf "18\tdone\t-\t-\n" >>case/due.tsv'
plant "an empty due.tsv" "$over" cp /dev/null case/due.tsv
an_extra() { columns case/next.tsv '$1 == 22 {$4 = "24"} {print}' && rm case/due.tsv; }
plant "an extra run" "$(all "$over" "$extra")" an_extra
not_over() { columns case/next.tsv '$1 == "quiet" {$2 = "3"} {print}' && rm case/due.tsv; }
plant "the quiet runs are not over" "$(all "$over" "$quiet")" not_over
plant "no line for quiet in next.tsv" "$(all "$extra" "$quiet")" columns case/next.tsv '$1 != "quiet"'
plant "an empty next.tsv" "$(all "$extra" "$quiet")" cp /dev/null case/next.tsv
plant "a withdrawn outage whose fault file is still there" "$files" touch specs/faults/24.yaml
plant "an accepted recording whose fault file is gone" "$files" rm specs/faults/19.yaml

# The stranger's table.
# table <case> <status> <lines> command...
table() {
  madeup
  (cd "$repo" && "${@:4}")
  closing -stranger theirs.md ours.md
  [[ $status == "$2" && $(grep '^FAIL' <<<"$out" || true) == "$3" && $out != *"the stranger's table (-"* ]] ||
    report_case "$1"
}
table "the stranger's table is ours" 0 "" true
[[ $(grep -c '^OK: ' <<<"$out") == 38 ]] || report_case "two points more"
table "the stranger's table differs" 1 "$same" eval 'echo more >>theirs.md'
table "the stranger's table is ours through a link" 1 "$same" eval 'rm theirs.md && ln -s ours.md theirs.md'
table "no table of the stranger" 1 "$same" rm theirs.md
table "a fault without a row" 1 "$rows" eval 'sed "/^| 23 /d" ours.md >theirs.md && cp theirs.md ours.md'
table "a fault that is not of the six without a row" 1 "$rows" \
  eval 'sed "/^| 04 /d" ours.md >theirs.md && cp theirs.md ours.md'
table "two empty tables" 1 "$rows" eval ': >ours.md && : >theirs.md'
# No fault at all would ask for no row.
nothing() { columns "$index" 'NR > 1 {$3 = "no"} {print}' && rm specs/faults/[12][0-9].yaml; }
table "not one accepted recording" 1 "$(all "$accepted" "$rows")" nothing

page_cases

madeup
for arguments in -x "-stranger theirs.md" -published -at-once "-published a -at-once b" "-at-once a -at-once b" \
  "-stranger a b -stranger a b"; do
  # shellcheck disable=SC2086 # each word is one argument
  closing $arguments
  [[ $status == 2 && $out == usage:* ]] || report_case "wrong arguments: $arguments"
done

((failed == 0)) || exit 1
ok=1
echo "OK: closing milestone 4"
