#!/usr/bin/env bash
# Try scripts/close-milestone-4.sh with every real script behind it, on one made-up milestone: its points,
# recordings/runs-seen.sh, runs-due.sh, alarms.sh, missed.sh and new-rules.sh. The tests of each make up the
# files between them, so only this one sees that the column names, file names and variables fit.
# The steps are those of a real closing: the history of git, runs-due.sh and new-rules.sh at the commit that
# is scored, a page of what they wrote, then the closing script. Then one name is changed at a time.
# GitHub is a stand-in for curl that answers from files. "noticed table" is the real one, built here. Each
# manifest, replay and score is an example of its format in internal/ with a few fields changed. No network
# once the tools are here, and no recording. The ids 19 to 24 stand for the six: no outage is meant.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
export LC_ALL=C
unset RULES GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "${tmp:?}"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq yq
jq=$root/.tools/bin/jq

mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<'END'
#!/usr/bin/env bash
api='https://api.github.com/repos/abd-ulbasit/who-noticed/'
[[ $# == 4 && "$1 $2 $3" == "-fsSL --retry 3" ]] || { echo "stand-in: $*" >&2; exit 2; }
case $4 in
  "${api}actions/workflows/record.yml/runs?per_page=100&page="*) file=../api/runs-${4##*=}.json ;;
  "${api}actions/runs/"*"/attempts/1/jobs?per_page=100") id=${4#"${api}actions/runs/"} file=../api/jobs-${id%%/*}.json ;;
  "${api}releases?per_page=100&page="*) file=../api/releases-${4##*=}.json ;;
  "${api}commits/"*/pulls) commit=${4%/pulls}; file=../api/pulls-${commit##*/}.json ;;
  https://github.com/abd-ulbasit/who-noticed/releases/download/recordings-*) file=../api/${4##*/} ;;
  *) echo "stand-in: $*" >&2; exit 2 ;;
esac
[[ -f $file ]] || { echo "curl: (22) The requested URL returned error: 403" >&2; exit 22; }
cat "$file"
END
(cd "$root" && go build -o "$tmp/noticed" ./cmd/noticed)
printf '#!/usr/bin/env bash\n[[ "$1 $2 $3 $4 $5" == "run ./cmd/noticed table -tsv -runs" ]] || exit 1\nshift 2\nexec "%s" "$@"\n' \
  "$tmp/noticed" >"$tmp/bin/go"
chmod +x "$tmp/bin/curl" "$tmp/bin/go"
PATH=$tmp/bin:$PATH

made=$tmp/made
repo=$made/repo api=$made/api
mkdir -p "$repo"/{scripts,recordings,specs/faults,specs/sealed,rules,docs/milestones,.tools/bin} "$api"
cp "$root"/scripts/{close-milestone-4.sh,closing.sh,closing-runs.sh,closing-sealed.sh} \
  "$root"/scripts/{closing-opened.sh,closing-due.sh,closing-page.sh} "$repo/scripts/"
cp "$root"/recordings/{runs-seen.sh,runs-due.sh,runs-due.jq,alarms.sh,missed.sh,new-rules.sh} "$repo/recordings/"
cp "$root"/specs/{limits.yaml,refusals.tsv} "$repo/specs/"
cp "$root/.gitignore" "$repo/"
# The tools are linked in. The real get-tools.sh would compare their checksums at every call.
ln -s "$root"/.tools/bin/{jq,yq} "$repo/.tools/bin/"
printf '#!/usr/bin/env bash\n' >"$repo/scripts/get-tools.sh"
chmod +x "$repo/scripts/get-tools.sh"
cd "$repo"
table=.runs/milestone-4 ours=.runs/score/runs

in_repo() {
  git -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false -c maintenance.auto=false "$@"
}
# commit: all of it, and onto origin/main. It sets head.
commit() {
  in_repo add -A
  in_repo commit -q --allow-empty -m made-up
  in_repo update-ref refs/remotes/origin/main HEAD
  head=$(git rev-parse HEAD)
}
day() { printf '2027-01-%02dT%s:00Z' "$1" "${2-00:00}"; }
# pr <number> <day opened> <day merged>: the pull request of the newest commit.
pr() {
  printf '[{"number":%s,"created_at":"%s","merged_at":"%s","merge_commit_sha":"%s"}]\n' \
    "$1" "$(day "$2")" "$(day "$3")" "$head" >"$api/pulls-$head.json"
}

printf 'milestone\tbed_sha256\n1\tbed-1\n3\tbed-3\n4\tbed-4\n' >recordings/milestones.tsv
printf 'made-up\n' >specs/faults/04.yaml
cp specs/faults/04.yaml specs/faults/quiet.yaml
rmdir specs/sealed
echo '# Milestone 4' >docs/milestones/4.md
in_repo init -q -b main && commit
# The order of the list is that of whoever sealed it, here not that of the numbers.
ids='23 19 24 20 22 21'
mkdir specs/sealed
for id in $ids; do echo "made-up $id" >"$tmp/$id.yaml"; done
for id in $ids; do
  printf '%s  specs/sealed/%s.yaml\n' "$(shasum -a 256 "$tmp/$id.yaml" | cut -d' ' -f1)" "$id"
done >"$tmp/LIST"
printf '%s  specs/sealed/LIST\n' "$(shasum -a 256 "$tmp/LIST" | cut -d' ' -f1)" >specs/sealed.txt
rmdir specs/sealed
commit && pr 1 1 2
printf '%s\n' 'groups:' '  - name: made-up' '    rules:' '      - alert: MadeUpFirst' '        expr: vector(1)' \
  '        annotations:' '          summary: The first' >rules/ours.yaml
sha=$(cd rules && shasum -a 256 -- ours.yaml | shasum -a 256 | cut -d' ' -f1)
commit && pr 2 3 4
in_repo tag rules-1
mkdir specs/sealed
cp "$tmp"/{LIST,19.yaml,20.yaml,21.yaml,22.yaml,23.yaml,24.yaml} specs/sealed/
cp specs/sealed/[0-9]*.yaml specs/faults/
commit && pr 3 5 6

# The runs of record.yml. 1 recorded outage 04 for an earlier milestone. 2 is the trial, where 24 is refused.
# 3 and 4 are the full runs: in 4, the job of 23 left nothing and 22 is refused. 5 is ten quiet runs. 6 makes
# 22 and 23 again, as neither of their runs in 4 left a usable recording.
index=recordings/index.tsv
printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$index"
runs=() assets=()
# github_run <number> <trial or full> <publish> <name...>
github_run() {
  local list
  list=$(printf '"%s",' "${@:4}")
  runs+=("$("$jq" -nc --argjson number "$1" --arg at "$(day $(($1 + 5)))" \
    --arg title "record, $2, publish $3, [${list%,}]" '{run_number: $number, id: (1000 + $number),
      run_attempt: 1, status: "completed", conclusion: "success", head_branch: "main", display_title: $title,
      created_at: $at}')")
}
# job <run> <name> <how the step that records ended> <how the upload ended>
jobs=()
job() {
  jobs+=("$("$jq" -nc --arg name "record ($2)" --arg record "$3" --arg upload "$4" \
    --arg start "$(day $(($1 + 5)) 10:00)" --arg end "$(day $(($1 + 5)) 11:40)" '{name: $name,
    status: "completed", conclusion: $record, started_at: $start, completed_at: $end, steps: [
      {name: "Record", conclusion: $record}, {name: "Run actions/upload-artifact@cf430e03", conclusion: $upload}]}')")
}
jobs_done() {
  printf '%s\n' "${jobs[@]}" | "$jq" -sc '{total_count: length, jobs: .}' >"$api/jobs-$((1000 + $1)).json"
  jobs=()
}
# id_of <name> <run> [letter]: a recording id, as the recorder makes it.
id_of() { printf '%s-202701%02dT100300Z-%s' "$1" $(($2 + 5)) "${3-a}"; }
# report <folder> <id> [reason...]: the ID.json of the recorder.
report() {
  mkdir -p "$1"
  "$jq" -nc --arg id "$2" '{id: $id, fault: ($id / "-")[0], accepted: ($ARGS.positional == []), sha256: "sum",
    problems: $ARGS.positional}' --args "${@:3}" >"$1/$2.json"
}
# released <run> <bed> <name> <letter> [reason...]: a recording in the release of that run and in the index.
released() {
  local id accepted=yes
  id=$(id_of "$3" "$1" "$4")
  [[ $# == 4 ]] || accepted=no
  report "$api" "$id" "${@:5}"
  # The column reason is made as recordings/index-lines.sh makes it. new-rules.sh reads it.
  printf '%s\t%s\t%s\t%s\t1\tsum\t%s\t%s\n' "$id" "$3" "$accepted" "$("$jq" -r '.problems | join("; ")' "$api/$id.json")" \
    "https://github.com/abd-ulbasit/who-noticed/releases/download/recordings-$1/$id.tar.gz" "$2" >>"$index"
  assets+=("$id")
}
release_done() {
  releases+=("$("$jq" -nc --arg run "$1" '{tag_name: "recordings-\($run)", assets: [$ARGS.positional[] |
    {name: "\(.).json",
      browser_download_url: "https://github.com/abd-ulbasit/who-noticed/releases/download/recordings-\($run)/\(.).json"}]}' \
    --args "${assets[@]}")")
  assets=()
}
releases=()
github_run 1 full true 04
released 1 bed-3 04 a
release_done 1
github_run 2 trial false quiet 19 20 21 22 23 24
for name in quiet 19 20 21 22 23; do
  job 2 "$name" success success
  report recordings/trials/2 "$(id_of "$name" 2)" 'trial run: never scored'
done
job 2 24 failure success
report recordings/trials/2 "$(id_of 24 2)" 'trial run: never scored' 'no check after the injection says broken'
jobs_done 2
github_run 3 full true 19 20 21 22 23
for name in 19 20 21 22 23; do job 3 "$name" success success && released 3 bed-4 "$name" a; done
jobs_done 3 && release_done 3
github_run 4 full true 19 20 21 22 23
for name in 19 20 21; do job 4 "$name" success success && released 4 bed-4 "$name" a; done
job 4 22 failure success && released 4 bed-4 22 a 'window_end is missing'
job 4 23 failure failure
jobs_done 4 && release_done 4
github_run 5 full true quiet quiet quiet quiet quiet quiet quiet quiet quiet quiet
for name in a b c d e f g h i j; do job 5 quiet success success && released 5 bed-4 quiet "$name"; done
jobs_done 5 && release_done 5
github_run 6 full true 22 23
for name in 22 23; do job 6 "$name" success success && released 6 bed-4 "$name" a; done
jobs_done 6 && release_done 6
printf '%s\n' "${runs[@]}" | "$jq" -sc '{workflow_runs: reverse}' >"$api/runs-1.json"
echo '{"workflow_runs":[]}' >"$api/runs-2.json"
printf '%s\n' "${releases[@]}" | "$jq" -sc . >"$api/releases-1.json"
echo '[]' >"$api/releases-2.json"
{
  printf 'run\tattempt\tkind\twhy\n'
  printf '%s\t1\t%s\tmade up\n' 2 trial 3 released 4 released 5 released 6 released
} >recordings/runs.tsv
rm specs/faults/24.yaml
commit

# What "make table MILESTONE=4" and "make score RULES=rules" leave.
mkdir -p "$table"
cp "$index" "$table/index.tsv"
quiets=$(awk -F'\t' '$2 == "quiet" && $3 == "yes" {print $1}' "$index")
used=$("$jq" -Rsc 'split("\n") - [""]' <<<"$quiets")
# The alert of our rules about something else, and the false alarm, one of each.
else_in=$(id_of 19 3) else_new='[{"rule":"ours.yaml/made-up/0","labels":{"alertname":"MadeUpElse"},"seconds":60,
  "severity":"warning","is":"other","pending_in_quiet_run":false}]'
false_in=$(id_of quiet 5 a) false_alarm='[{"rule":"ours.yaml/made-up/0","labels":{"alertname":"MadeUpFalse",
  "severity":"warning"},"changes":[{"state":"firing","at":"2027-01-10T10:30:00.000Z"}]}]'
# score <folder> <recording> <set> <verdict> <new alerts>
score() {
  local fault=${2%%-*}
  mkdir -p "$1/$2"
  "$jq" --arg id "$2" --arg fault "$fault" --arg set "$3" --arg sha "$sha" --arg verdict "$4" \
    --argjson new "$5" --argjson used "$used" '.recording = $id | .fault = $fault | .bed_sha256 = "bed-4"
      | .set = {name: $set, sha256: $sha} | .quiet_used = $used | .quiet_refused = [] | .problems = []
      | .verdict = $verdict | .earned_by.alert = "MadeUp" | if $verdict == "silent" then .earned_by = null else . end
      | .new = $new' "$root/internal/result/testdata/score.json" >"$1/$2/$3.score.json"
}
while read -r id; do
  bed=$(awk -F'\t' -v id="$id" '$1 == id {print $8}' "$index")
  mkdir -p "$table/recordings/$id" "$ours/$id"
  "$jq" --arg id "$id" --arg bed "$bed" --arg healthy "2027-01-10T10:00:00.000Z" '.id = $id | .bed_sha256 = $bed
    | .times.healthy = $healthy | .times.inject_start = "2027-01-10T10:10:00.000Z"' \
    "$root/internal/recording/testdata/manifest.json" >"$table/recordings/$id/manifest.json"
  [[ $bed == bed-4 && $(awk -F'\t' -v id="$id" '$1 == id {print $3}' "$index") == yes ]] || continue
  alerts='[]' new='[]'
  [[ $id != "$false_in" ]] || alerts=$false_alarm
  "$jq" --arg id "$id" --arg sha "$sha" --argjson alerts "$alerts" \
    '.recording = $id | .set = {name: "yours", sha256: $sha} | .alerts = $alerts' \
    "$root/internal/result/testdata/replay.json" >"$ours/$id/yours.json"
  [[ $id != quiet-* ]] || continue
  [[ $id != "$else_in" ]] || new=$else_new
  score "$table/runs" "$id" stack-defaults silent '[]'
  score "$table/runs" "$id" awesome silent '[]'
  score "$ours" "$id" yours named "$new"
done < <(awk -F'\t' 'NR > 1 {print $1}' "$index")
"$tmp/noticed" table -runs "$table/runs" -beds recordings/milestones.tsv -tsv >"$table/table.tsv"
"$tmp/noticed" table -runs "$table/runs" -beds recordings/milestones.tsv >"$table/table.md"
"$tmp/noticed" table -runs "$ours" -beds recordings/milestones.tsv >.runs/score/table.md

# Whoever writes the page runs these two at the commit that was scored, and pastes what they wrote.
for script in runs-due new-rules; do
  "recordings/$script.sh" 4 19 20 21 22 23 24 >"$tmp/said" 2>&1 ||
    { echo "FAIL: the made-up milestone, $script.sh:" >&2; cat "$tmp/said" >&2; exit 1; }
done
# page <at-once or later>
page() {
  printf '# Milestone 4\n\n## What our rules did\n\n'
  cat ".runs/new-rules/$1.md"
  printf '\n%s\n\n' 'A home-made test: it is a home-made test, by the same AI model, on an idle, young cluster.
The 18 stand under "Written after seeing these".'
  # Run 2 withdrew 24, and run 4 lost a job and had one refused. GitHub has them as 1002 and 1004.
  printf -- '- https://github.com/abd-ulbasit/who-noticed/actions/runs/%s\n' 1002 1004
  echo
  if [[ $1 == later ]]; then
    for file in "$table/table.md" .runs/score/table.md; do
      grep -m 2 '^|' "$file"
      grep -E '^\| (19|2[0-3]) \|' "$file"
      echo
    done
    sed '$d' .runs/new-rules/details.md
  else
    sed '$d' .runs/new-rules/details.md | grep -vE $'\t(stack-defaults|awesome)\t'
  fi
}
page later >"$tmp/published.md"
# Beside the repository, so that the checkout stays clean. The script is given a relative path, as the random
# name of $tmp can hold two digits that look like an id.
page at-once >"$made/at-once.md"
cp "$tmp/published.md" docs/milestones/4.md
commit

failed=0
report_case() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}
# closing <case> <argument...>: run the script in $work. It may name no outage, verdict or alert.
closing() {
  status=0
  out=$(cd "$work/repo" && scripts/close-milestone-4.sh "${@:2}" 2>&1) || status=$?
  ! grep -qE '(^|[^0-9a-f])(19|2[0-4])([^0-9a-f]|$)|MadeUp|silent|named' <<<"$out" ||
    report_case "$1: an outage, a verdict or an alert is printed"
}
work=$made
# Every point holds: 43 without a page, then 12 for the published page and 11 for the page at once.
closing "published" -published docs/milestones/4.md
[[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == 55 ]] || report_case "published"
closing "at once" -at-once ../at-once.md
[[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == 54 ]] || report_case "at once"
# The story is the one that was meant: what alarms.sh found is in the sentences.
for sentence in '5 of the six outages could be scored.' \
  'False alarms of our rules in [0-9.]+ hours with nothing broken: 1.' \
  'Alerts of our rules about something else in the six outages: 1.' \
  'Outages withdrawn before they were scored: 1.'; do
  grep -qxE "$sentence" "$tmp/published.md" || { echo "FAIL: not in the sentences: $sentence" >&2; failed=1; }
done

# One name is changed at a time, and the script must notice.
work=$tmp/work
# change <file of the repository> <text> <other>: the text stands there once, and the other takes its place.
change() {
  "$jq" -Rsj --arg text "$2" --arg other "$3" 'split($text)
    | if length == 2 then join($other) else error("not once: \($text)") end' "$work/repo/$1" >"$tmp/changed" &&
    cat "$tmp/changed" >"$work/repo/$1"
}
# The answer about the jobs of the trial, with another name for the step that records.
rename_step() {
  "$jq" -c '.jobs[].steps |= map(if .name == "Record" then .name = "Run it" else . end)' \
    "$work/api/jobs-1002.json" >"$tmp/changed" && cp "$tmp/changed" "$work/api/jobs-1002.json"
}
# plant <case> <what must fail> command...: the command changes a fresh copy. Its commit has a pull request on
# GitHub, as every change on main has one, and no link on the page.
plant() {
  rm -rf "$work" && cp -R "$made" "$work"
  "${@:3}" || { failed=1; return; }
  (cd "$work/repo" && commit && api=$work/api && pr 9 7 8)
  closing "$1" -published docs/milestones/4.md
  if [[ $status != 1 ]] || ! grep -qF "FAIL: $2" <<<"$out"; then report_case "$1"; fi
}
plant "the time of the opening stays in closing-sealed.sh" "no quiet run on main came between" \
  change scripts/closing-sealed.sh 'opening_at=$pr_opened' 'local opening_at=$pr_opened'
plant "runs-seen.sh renames a column" "runs-due.sh goes through again" \
  change recordings/runs-seen.sh 'recording\trefused\n' 'recording\treasons\n'
plant "the workflow renames the step that records" "a report of a trial has no other problem" rename_step
plant "runs-due.jq renames a column" "recordings/new-rules.sh goes through again" \
  change recordings/runs-due.jq '["fault", "state", "reason", "run"]' '["outage", "state", "reason", "run"]'
plant "alarms.sh renames a file" "recordings/new-rules.sh goes through again" \
  change recordings/alarms.sh '>"$out/hours.tsv"' '>"$out/spans.tsv"'
plant "new-rules.sh renames a file" "the page has what details.md has" \
  change recordings/new-rules.sh '>"$new/details.md"' '>"$new/behind.md"'
# Run 6 made 23 again, and the page must still name the run that was lost.
plant "a lost run that was made again is not on the page" "the page has what details.md has" \
  change docs/milestones/4.md $'    23\t4\tits job failed and left nothing\n' ''
# The program no longer writes the bad result, and the page no longer has it: only one point can see that.
softened() {
  change recordings/new-rules.sh 'echo "This is a bad result."' 'true' &&
    grep -vx 'This is a bad result.' "$work/repo/docs/milestones/4.md" >"$tmp/changed" &&
    cp "$tmp/changed" "$work/repo/docs/milestones/4.md"
}
plant "the bad result is taken out after the score" "nothing else changed since the checksum" softened
[[ $(grep -c '^FAIL' <<<"$out") == 1 ]] || report_case "the bad result is taken out: one point alone"

((failed == 0)) || exit 1
ok=1
echo "OK: closing milestone 4 with every real script"
