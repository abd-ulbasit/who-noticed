#!/usr/bin/env bash
# Try scripts/close-milestone-3.sh on made-up folders: one that passes, then plants for each point.
# A copy of the script runs in a made-up repository with a made-up history. curl is a stand-in that answers
# from files, so the script reaches no network here. jq is the pinned one.
# The points of closing.sh are tried one by one by close-milestone-2_test.sh. Here they run for real in a
# few cases, which show that this script calls them for both test beds. In the other cases the slow ones
# among them answer at once.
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
repo=$tmp/repo
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

mkdir "$tmp/bin"
# Page N of the releases is the file releases/N.json, page N of the runs is github/N.json, and a released
# ID.json is assets/ID.json. What has no file is refused, as curl -f does at a rate limit.
cat >"$tmp/bin/curl" <<'END'
#!/usr/bin/env bash
api='https://api.github.com/repos/abd-ulbasit/who-noticed/'
[[ $# == 4 && "$1 $2 $3" == "-fsSL --retry 3" ]] || { echo "stand-in: $*" >&2; exit 2; }
case $4 in
  "${api}releases?per_page=100&page="*) file=releases/${4##*=}.json ;;
  "${api}actions/workflows/record.yml/runs?per_page=100&page="*) file=github/${4##*=}.json ;;
  https://github.com/abd-ulbasit/who-noticed/releases/download/recordings-*) file=assets/${4##*/} ;;
  *) echo "stand-in: $*" >&2; exit 2 ;;
esac
[[ -f $file ]] || { echo "curl: (22) The requested URL returned error: 403" >&2; exit 22; }
cat "$file"
END
chmod +x "$tmp/bin/curl"

faults2='01 02 03 06 09 10'
faults3='04 05 07 08 11 12 13 14 15 16 17 18'
sets='stack-defaults awesome'
out_dir=.runs/milestone-3
table=$out_dir/table.tsv
answers=$out_dir/blindspot/answer.json
index=recordings/index.tsv
first=recordings/first.tsv
log=recordings/runs.tsv
download=https://github.com/abd-ulbasit/who-noticed/releases/download
at=20270102T000000Z # the time in every id

# The functions from here to fill write into the made-up repository, which is the working folder.
# line <id> <fault> <accepted> <bed> <run of the recording workflow>: a recording.
line() {
  local accepted=false
  [[ $3 != yes ]] || accepted=true
  mkdir -p "$out_dir/recordings/$1" assets
  printf '{"id":"%s","bed_sha256":"%s"}\n' "$1" "$4" >"$out_dir/recordings/$1/manifest.json"
  printf '{"id":"%s","fault":"%s","accepted":%s,"sha256":"sum"}\n' "$1" "$2" "$accepted" >"assets/$1.json"
  printf '%s\t%s\t%s\t\t1\tsum\t%s\t%s\n' "$1" "$2" "$3" "$download/recordings-$5/$1.tar.gz" "$4" >>"$index"
}
# score <id> <fault> <bed> <letter of the quiet runs...>
score() {
  local set quiets
  quiets=$(printf "\"quiet-$at-%s\"," "${@:4}")
  mkdir -p "$out_dir/runs/$1"
  for set in $sets; do
    printf '{"recording":"%s","set":{"name":"%s"},"fault":"%s","bed_sha256":"%s","scored":true,"verdict":"named",' \
      "$1" "$set" "$2" "$3" >"$out_dir/runs/$1/$set.score.json"
    printf '"quiet_used":[%s],"quiet_refused":null,"alert":"MadeUpAlert"}\n' "${quiets%,}" \
      >>"$out_dir/runs/$1/$set.score.json"
  done
}
# outage <fault> <bed> <run of one recording> <run of the other> <letter of the quiet runs...>
outage() {
  local set
  line "$1-$at-a" "$1" yes "$2" "$3"
  line "$1-$at-b" "$1" yes "$2" "$4"
  score "$1-$at-a" "$1" "$2" "${@:5}"
  score "$1-$at-b" "$1" "$2" "${@:5}"
  printf '%s\tstack-defaults\tMadeUp\t%s\t2\tno\tMadeUpRed\tMadeUpAlert\t41\n' "$1" "$2" >>"$table"
  printf '%s\tawesome\tMadeUp\t%s\t2\tno\tMadeUpBlue\tMadeUpOther\t53\n' "$1" "$2" >>"$table"
}
# published_table: the page as it is published, and the whole table beside it. The two recordings of fault 14
# differ in their times with one set, so that it has two rows there.
# shellcheck disable=SC2086 # each id is one word
published_table() {
  local fault
  printf '14\tstack-defaults\tMadeUp\tbed3\t2\tno\tMadeUpRed\tMadeUpAlert\t59\n' >>"$table"
  # The program sorts its rows by outage.
  { head -1 "$table" && tail -n +2 "$table" | sort -s -k1,1; } >"$table.new" && mv "$table.new" "$table"
  {
    printf '| fault | rule set | verdict |\n|---|---|---|\n'
    for fault in $(printf '%s\n' $faults2 $faults3 | sort); do
      printf '| %s | stack-defaults | MadeUpRed |\n' "$fault"
      [[ $fault != 14 ]] || printf '| 14 | stack-defaults | MadeUpRed later |\n'
      printf '| %s | awesome | MadeUpBlue |\n' "$fault"
    done
  } >"$out_dir/table.md"
  cp "$out_dir/table.md" page-table.md
  {
    printf '# Results\n\n%s\n' '| outage | what broke | kube-prometheus-stack | alert | minutes | awesome-prometheus-alerts | alert | minutes |'
    printf '|---|---|---|---|---|---|---|---|\n'
    for fault in $(printf '%s\n' $faults2 $faults3 | sort); do
      printf '| %s | made up %s | MadeUpRed | `MadeUpAlert` | %s | MadeUpBlue | `MadeUpOther` | 53 |\n' \
        "$((10#$fault))" "$fault" "$([[ $fault == 14 ]] && echo '41, 59' || echo 41)"
    done
    printf '\n## The table\n\n'
    cat "$out_dir/table.md"
    printf '\n%s 1.\n' "${sentences[@]}"
  } >page.md
}
# github_run <number> <attempts> <title>: one run, as GitHub's API gives it.
github_run() {
  printf '{"run_number":%s,"run_attempt":%s,"status":"completed","display_title":"%s"}' "$1" "$2" "${3//\"/\\\"}"
}
# page <run...>: a page of GitHub's answer.
page() { local IFS=,; printf '{"total_count":16,"workflow_runs":[%s]}\n' "$*"; }
full='record, full, publish false, ["02"]'
published='record, full, publish true, ["04"]'
trial='record, trial, publish false, ["02"]'
sentences=(
  "The results are for machines with a normal disk"
  "Fault 13 scales CoreDNS to zero"
  "etcd may use 256 MiB here"
  "Fault 12 needs the app to move"
  "asks for the custom resource every 15 seconds"
  "kind is not a real cluster"
  "could not be judged"
  "Each outage was recorded"
  "Neither rule set was changed"
  "This is about alerts firing, not about messages arriving"
  "We sent this table to the authors of both rule sets on"
  "We sent the comparison to the author of BlindSpot on"
)
# Every point holds. 02-old is on the test bed of milestone 1. Runs 11 to 16 are those of milestone 3: the
# runs before have the old title, and no line in runs.tsv.
# shellcheck disable=SC2086 # each id and set is one word
fill() {
  local fault set letter n compared=() runs=()
  printf 'milestone\tbed_sha256\n1\tbed1\n2\tbed2\n3\tbed3\n' >recordings/milestones.tsv
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$index"
  printf 'fault\trule set\tnote\tbed_sha256\tscored recordings\tthird missing\tverdict\talert\tminutes\n' >"$table"
  line "02-$at-old" 02 yes bed1 7
  score "02-$at-old" 02 bed1 a b c
  for letter in a b c; do line "quiet-$at-$letter" quiet yes bed2 9; done
  for letter in d e f; do line "quiet-$at-$letter" quiet yes bed3 13; done
  for fault in $faults2; do outage "$fault" bed2 9 10 a b c; done
  for fault in $faults3; do outage "$fault" bed3 13 14 d e f; done
  mkdir -p releases
  (cd assets && printf '%s\n' *) | "$jq" -R . | "$jq" -s --arg d "$download/recordings-1" \
    '[{assets: map({name: ., browser_download_url: "\($d)/\(.)"})}]' >releases/1.json
  echo '[]' >releases/2.json

  mkdir -p "$out_dir/blindspot"
  for fault in 07 17; do
    for letter in a b; do
      mkdir -p "$out_dir/blindspot/runs/$fault-$at-$letter"
      cp "$out_dir/runs/$fault-$at-$letter/stack-defaults.score.json" "$out_dir/blindspot/runs/$fault-$at-$letter/"
      # As in the real list: the result files of fault 17 are compared with one set.
      for set in stack-defaults stack-defaults+blindspot; do
        [[ $fault == 07 || $set == stack-defaults ]] || continue
        compared+=("$(printf '{"fault":"%s","recording":"%s","set":"%s"}' "$fault" "$fault-$at-$letter" "$set")")
      done
    done
  done
  printf '%s\n' "${compared[@]}" | "$jq" -s 'group_by(.fault) |
    map({fault: .[0].fault, answer: "agree", recordings: map({recording, set, differs: ""})})' >"$answers"

  printf 'fault\tstart\trun\n' >"$first"
  for fault in $faults2 $faults3; do printf '%s\t2027-01-01T00:00:00Z\tmade up\n' "$fault" >>"$first"; done
  : >specs/faults/quiet.yaml
  for fault in $faults2 $faults3; do echo "name: made up $fault" >"specs/faults/$fault.yaml"; done
  printf '# Milestone 2\n' >docs/milestones/2.md
  printf '# Page\n\n## Do we agree with BlindSpot?\n\nNo reason yet.\n\n## Tasks\n' >docs/milestones/3.md

  mkdir github
  for n in 1 2 3 4 5 6 7 8 9 10; do runs+=("$(github_run "$n" 1 record)"); done
  page "$(github_run 16 1 "$full")" "$(github_run 15 1 "$trial")" "$(github_run 14 2 "$published")" \
    "$(github_run 13 1 "$published")" "$(github_run 12 1 "$full")" >github/1.json
  page "$(github_run 11 2 "$trial")" "${runs[@]}" >github/2.json
  page >github/3.json
  printf 'run\tattempt\tkind\twhy\n' >"$log"
  printf '%s\t%s\t%s\tmade up\n' 11 1 trial 11 2 planted 12 1 planted 13 1 released 14 1 released \
    14 2 released 15 1 trial 16 1 'not released' >>"$log"

  { printf '| fault | rule set |\n|---|---|\n'; printf '| %s | yours | MadeUp |\n' $faults2 $faults3; } >ours.md
  cp ours.md theirs.md
  published_table
}
# No upkeep in the background: it would change the objects while the folder is copied.
in_repo() {
  git -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false -c maintenance.auto=false "$@"
}
# commit <committer's time> [author's time]: all that stands there, and it is on origin/main.
commit() {
  in_repo add -A
  GIT_COMMITTER_DATE=$1 GIT_AUTHOR_DATE=${2:-$1} in_repo commit -q -m made-up
  in_repo update-ref refs/remotes/origin/main HEAD
}

made=$tmp/made
mkdir -p "$made"/{scripts,recordings,specs/faults,docs/milestones,.tools/bin,"$out_dir"/{runs,recordings}}
cp "$root"/scripts/{close-milestone-3.sh,closing.sh,closing-published.sh,closing-runs.sh,get-tools.sh,tools.txt} "$made/scripts/"
# The definition is the real one: the script has to find its parts in these files.
cp "$root"/specs/{README.md,blindspot.tsv,limits.yaml} "$made/specs/"
cp "$root"/recordings/short-table.sh "$made/recordings/"
ln -s "$jq" "$jq.sha256" "$made/.tools/bin/"
(cd "$made" && printf '.runs/\n.tools/\n' >.gitignore && in_repo init -q -b main && fill && commit 2026-12-24T12:00:00Z)
# Two copies: "whole" runs every point, "quick" has the slow points of closing.sh answering at once.
quick=$tmp/quick
cp -R "$made" "$quick"
printf '%s() { true; }\n' released_are_listed each_outage all_scored both_or_neither same_bed archives_have_their_beds \
  >>"$quick/scripts/closing.sh"
(cd "$quick" && commit 2026-12-24T13:00:00Z)
from=$quick
madeup() { rm -rf "$repo" && cp -R "$from" "$repo"; }

failed=0
report() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}
# Run the script in the made-up repository. Whatever it finds, it may not say a verdict or an answer, name
# an alert or name a recording, whose id holds its fault.
closing() {
  status=0
  out=$(cd "$repo" && PATH="$tmp/bin:$PATH" scripts/close-milestone-3.sh "$@" 2>&1) || status=$?
  ! grep -qE "MadeUp|named|symptom|misleading|unjudged|silent|agree|no answer|how it was|$at" <<<"$out" ||
    report "a verdict, an answer, an alert or a recording is printed"
}
# plant <case> <the lines that must say FAIL, and no others> command...: the command spoils a fresh folder.
# With -stranger and -published, so that their points are asked too.
plant() {
  local name=$1 want=$2
  shift 2
  madeup
  (cd "$repo" && "$@")
  closing -stranger theirs.md ours.md -published page.md
  [[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$want" ]] || report "$name"
}
# passes <case> command...: every point holds after the command.
passes() {
  local name=$1
  shift
  madeup
  (cd "$repo" && "$@")
  closing -stranger theirs.md ours.md -published page.md
  [[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == 65 ]] || report "$name"
}
# change <file> <jq expression>
change() { "$jq" -c "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
# columns <file> <awk program>: change a file with tabs.
columns() { awk -F'\t' -v OFS='\t' "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
edit() { sed "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
add() { printf '%s\n' "$2" >>"$1"; }
write() { printf '%s\n' "$2" >"$1"; }
# says <text>: the last run of the script said why.
says() { [[ $out == *"$1"* ]] || report "not said: $1"; }

files="FAIL: the faults of milestones 2 and 3 are those of the fault files: specs/faults"
listed="FAIL: every released recording stands in the index as it was released: $index"
third="FAIL: no third recording is missing: $table"
of_list="FAIL: there is one answer for each fault of BlindSpot's list, and no other: $answers"
rests="FAIL: each answer rests on every scored recording of its fault with each set of the list, and no other: $answers"
copies="FAIL: the comparison used the scores of the table: $out_dir/blindspot/runs"
why="FAIL: BlindSpot's comparison says yes for each fault, or the milestone's page says why not: docs/milestones/3.md"
older="FAIL: the definition of the comparison with BlindSpot is older than the first run of its faults: specs/README.md"
each="FAIL: there is one first run for each fault, and for no other: $first"
later="FAIL: no run of a fault in the index is older than its first run: $first"
begin="FAIL: the first run of milestone 3 can be worked out from the index: $index"
given="FAIL: GitHub gave every run of the recording workflow: .github/workflows/record.yml"
gap="FAIL: no run is missing since milestone 3 began: $log"
done_="FAIL: every run since then is completed: $log"
once="FAIL: every attempt of those runs stands once in the list, and no other: $log"
kind="FAIL: the kind of each run fits its title: $log"
released="FAIL: a run is released in the list exactly if the index has its recordings: $log"
asked="FAIL: every full run that was asked to publish is released: $log"
same="FAIL: the stranger's table is ours, byte for byte, and another file: theirs.md"
every="FAIL: the table of make score has a row for each fault: ours.md"
rows="FAIL: the table on the page has every fault with both rule sets: page.md"
long="FAIL: the rows under \"## The table\" are those of the table, each once and in its order: page.md"
short="FAIL: the short table is what recordings/short-table.sh prints: page.md"
outside="FAIL: the rows of outages outside \"## The table\" are those of the short table: page.md"
lines="FAIL: the table under \"## The table\" is the program's, down to the next empty line: page.md"
whole="FAIL: the table beside the page is the program's, byte for byte: page-table.md"
left="FAIL: no placeholder is left:"

# Every point, for real.
from=$made
passes "a folder that passes" true
[[ $out != *"Not looked at"* ]] || report "nothing is left to look at"
# A third recording is missing: once on each test bed, and on the bed of the other milestone it is nothing.
third_missing() { columns "$table" "\$1 == \"$1\" && \$2 == \"awesome\" {\$6 = \"yes\"} {print}"; }
plant "a third missing on the bed of milestone 2" "$third" third_missing 09
plant "a third missing on the bed of milestone 3" "$third" third_missing 15
other_bed() { add "$table" "$(printf '09\tawesome\tanother bed\tbed3\t2\tyes')"; }
passes "a row of a fault on the other bed" other_bed
unlisted() { columns "$index" "\$1 != \"04-$at-a\""; }
madeup
(cd "$repo" && unlisted)
closing
[[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$listed"* ]] || report "a release without an index line"

# From here on the slow points answer at once.
from=$quick
passes "the quick folder passes" true
plant "a fault file more" "$files" add specs/faults/19.yaml x
plant "a fault file less" "$files"$'\n'"$outside"$'\n'"$short" rm specs/faults/17.yaml

# BlindSpot.
plant "no answer file" "$of_list"$'\n'"$rests"$'\n'"$why" rm "$answers"
plant "a fault without an answer" "$of_list"$'\n'"$rests"$'\n'"$why" change "$answers" 'map(select(.fault == "07"))'
plant "an answer on a third fault" "$of_list" change "$answers" '. + [{fault: "09", answer: "agree", recordings: []}]'
plant "two answers on a fault" "$of_list"$'\n'"$why" change "$answers" '. + [.[0] | .recordings = []]'
plant "a recording left out" "$rests" change "$answers" 'del(.[0].recordings[2, 3])'
plant "a recording of the second fault left out" "$rests" change "$answers" 'del(.[1].recordings[1])'
plant "a set left out" "$rests" change "$answers" 'del(.[0].recordings[1])'
plant "a recording twice" "$rests" change "$answers" '.[0].recordings += [.[0].recordings[0]]'
plant "a recording of another bed" "$rests" change "$answers" \
  ".[0].recordings += [{recording: \"02-$at-old\", set: \"stack-defaults\", differs: \"\"}]"
# A third run of fault 07 that is not scored is in no answer.
not_scored() {
  line "07-$at-c" 07 yes bed3 14
  mkdir -p "$out_dir/runs/07-$at-c" "$out_dir/blindspot/runs/07-$at-c"
  printf '{"scored":false}\n' >"$out_dir/runs/07-$at-c/stack-defaults.score.json"
  cp "$out_dir/runs/07-$at-c/stack-defaults.score.json" "$out_dir/blindspot/runs/07-$at-c/"
}
passes "a recording that is not scored, in no answer" not_scored
counted() {
  not_scored && change "$answers" ".[0].recordings += [{recording: \"07-$at-c\", set: \"stack-defaults\"}]"
}
plant "a recording that is not scored, in an answer" "$rests" counted
plant "a copy of a score that differs" "$copies" add "$out_dir/blindspot/runs/17-$at-b/stack-defaults.score.json" ''
plant "a copy of a score that is missing" "$copies" rm "$out_dir/blindspot/runs/07-$at-a/stack-defaults.score.json"
# answer <answer of fault 07> [<line under the heading>]
answer() {
  change "$answers" "(.[] | select(.fault == \"07\") | .answer) = \"$1\""
  edit docs/milestones/3.md "s|^No reason yet.\$|${2-No reason yet.}|"
}
reason='- Fault 7, why not: how it was broken. Shown by run-1'
for difference in "how it was broken" "how often somebody asked" "the network of the cluster" \
  "where monitoring runs" "the text of the rules" "delivery"; do
  passes "another answer, with the reason: $difference" answer "do not agree" \
    "- Fault 7, why not: $difference. Shown by run-1"
done
plant "another answer, and no reason" "$why" answer "do not agree"
plant "no answer, with a reason" "$why" answer "no answer" "$reason"
plant "we do not know why" "$why" answer "do not agree" "- Fault 7, why not: we do not know why. Shown by run-1"
plant "a reason that shows nothing" "$why" answer "do not agree" "- Fault 7, why not: delivery. Shown by ."
plant "a reason for the other fault" "$why" answer "do not agree" "- Fault 17, why not: delivery. Shown by run-1"
elsewhere() { answer "do not agree" && add docs/milestones/3.md "$reason"; }
plant "a reason under another heading" "$why" elsewhere
# Each fault is looked at, not only the first one of the list.
second_without() {
  answer "do not agree" "$reason" &&
    change "$answers" '(.[] | select(.fault == "17") | .answer) = "do not agree"'
}
plant "a reason for the first fault and none for the second" "$why" second_without

# The definition came first. A newer line in each of its three parts, and newer lines outside them.
newer() { "$@" && commit 2028-01-01T00:00:00Z; }
plant "a newer line under the heading of the definition" "$older" newer add specs/README.md "A new word."
plant "a newer list of their files" "$older" newer add specs/blindspot.tsv "# a new word"
plant "a newer number of the comparison" "$older" newer edit specs/limits.yaml 's/median_within: 5m/median_within: 6m/'
passes "a newer line above the definition" newer edit specs/README.md '1s/$/, changed/'
passes "a newer number of the rest of the judge" newer edit specs/limits.yaml 's/^quiet_runs: 3/quiet_runs: 4/'
passes "a newer line below the numbers of the comparison" newer \
  edit specs/limits.yaml 's/^on_failure_metrics:/on_failure_metrics: # a new word/'
on() { add specs/blindspot.tsv "# a new word" && commit "$1" "${2:-$1}"; }
passes "a change one second before the first run" on 2026-12-31T23:59:59Z
plant "a change at the time of the first run" "$older" on 2027-01-01T00:00:00Z
plant "written before and on main after" "$older" on 2028-01-01T00:00:00Z 2026-12-24T12:00:00Z
merged() {
  in_repo checkout -q -b side && add specs/blindspot.tsv "# a new word" && commit 2026-12-24T14:00:00Z &&
    in_repo checkout -q main &&
    GIT_COMMITTER_DATE=2028-01-01T00:00:00Z in_repo merge -q --no-ff -m made-up side &&
    in_repo update-ref refs/remotes/origin/main HEAD
}
plant "written on a branch before and merged after" "$older" merged
plant "a definition that is not on main" "$older" add specs/blindspot.tsv "# a new word"
says "specs/blindspot.tsv is not the one on origin/main"
shallow() { git rev-parse HEAD >.git/shallow; }
plant "a shallow clone" "$older" shallow
says "needs git and a clone with its whole history"
no_first() { columns "$first" "\$1 != \"07\""; }
plant "no first run of a fault that is compared" "$older"$'\n'"$each"$'\n'"$later" no_first
# The definition is committed at 12:00 on 2026-12-24. 07 still starts after it.
plant "only the second fault ran before the definition" "$older" \
  columns "$first" '$1 == "17" {$2 = "2026-12-24T11:00:00Z"} {print}'
# A line that is taken away after the first run changes the definition too.
fewer_rows() {
  columns specs/blindspot.tsv '!($1 == "07" && $2 == "stack-defaults+blindspot")' &&
    change "$answers" 'map(.recordings |= map(select(.set != "stack-defaults+blindspot")))'
}
plant "rows taken from their list" "$older" newer fewer_rows
plant "a line taken from the definition" "$older" newer edit specs/README.md '/^- its name (`alertname`) fits/d'
plant "a number taken from the comparison" "$older" newer edit specs/limits.yaml '/fired_more_than:/d'
taken_back() {
  cp specs/blindspot.tsv before && add specs/blindspot.tsv "# a new word" && commit 2028-01-01T00:00:00Z &&
    mv before specs/blindspot.tsv && commit 2028-01-02T00:00:00Z
}
plant "a change after the first run that was taken back" "$older" taken_back
no_numbers() { edit specs/limits.yaml '/^blindspot:/,/fired_more_than:/d' && commit 2026-12-31T00:00:00Z; }
plant "no numbers of the comparison at all" "$older" no_numbers

# The first run of each outage.
plant "no line for a fault" "$each"$'\n'"$later" columns "$first" '$1 != "18"'
plant "a line for another fault" "$each" add "$first" "$(printf '19\t2027-01-01T00:00:00Z\tmade up')"
plant "two lines for a fault" "$each" add "$first" "$(printf '18\t2027-01-01T00:00:00Z\tmade up')"
plant "a start after a run" "$later" columns "$first" '$1 == "05" {$2 = "2027-01-02T00:00:01Z"} {print}'
passes "a start at the time of a run" columns "$first" '$1 == "05" {$2 = "2027-01-02T00:00:00Z"} {print}'
plant "a start that is not a time" "$later" columns "$first" '$1 == "05" {$2 = "2027-01-01"} {print}'
plant "a rejected run before the start" "$later" line 05-20261231T235959Z-x 05 no bed3 13

# Nothing was left out.
unlisted_run() { columns "$log" "!(\$1 == $1 && \$2 == $2)"; }
plant "a full run with publish off that is not listed" "$once" unlisted_run 12 1
plant "a first attempt that is not listed" "$once" unlisted_run 11 1
plant "a second attempt that is not listed" "$once" unlisted_run 11 2
plant "an attempt that GitHub does not have" "$once" add "$log" "$(printf '12\t2\tplanted\t')"
plant "a run that GitHub does not have" "$once" add "$log" "$(printf '9999\t1\tplanted\t')"
plant "a line twice" "$once" add "$log" "$(printf '12\t1\tplanted\t')"
mark() { columns "$log" "\$1 == $1 {\$3 = \"$2\"} {print}"; }
plant "a full run marked as a trial" "$kind" mark 12 trial
plant "a trial marked as not released" "$kind" mark 15 'not released'
plant "a trial marked as released" "$kind"$'\n'"$released" mark 15 released
passes "planted runs, full and trial" mark 15 planted
plant "a kind that nobody listed" "$kind" mark 16 lost
old_title() { edit github/1.json 's/record, full, publish false, \[\\"02\\"\]/record/g'; }
plant "a title that says neither full nor trial" "$kind" old_title
# without <run> <the page of GitHub's answer that has it>
without() { change "github/$2.json" ".workflow_runs |= map(select(.run_number != $1))" && columns "$log" "\$1 != $1"; }
plant "a run that is gone" "$gap" without 12 1
plant "the first run of milestone 3 is gone" "$gap" without 11 2
running() { edit github/1.json 's/"completed"/"in_progress"/'; }
plant "a run that is still going" "$done_" running
# An older run can still be going when the newer ones are done.
plant "the first run of milestone 3 is still going" "$done_" \
  change github/2.json '(.workflow_runs[] | select(.run_number == 11) | .status) = "in_progress"'
plant "one page of two" "$given" rm github/2.json
says "did not give page 2 of the runs"
plant "no network" "$given" rm github/1.json
says "did not give page 1 of the runs"
plant "an empty answer" "$given" cp /dev/null github/1.json
says "page 1 of the runs is not a list"
plant "a message and no list" "$given" write github/1.json '{"message":"API rate limit exceeded"}'
says "page 1 of the runs is not a list"
plant "a list without a run" "$given" cp github/3.json github/1.json
says "GitHub has no run"
# No released recording of an earlier test bed says where milestone 3 began.
nowhere() { columns "$index" '$8 == "bed1" || $8 == "bed2" {$7 = "url"} {print}'; }
plant "no run of an earlier milestone" "$begin" nowhere
plant "released in the list and not in the index" "$released" mark 16 released
plant "in the index and not released in the list" "$released"$'\n'"$asked" mark 13 'not released'
odd_url() { columns "$index" "\$1 == \"05-$at-a\" {\$7 = \"url\"} {print}"; }
plant "an index line that names no run" "$released" odd_url
asked_full() { edit github/1.json 's/publish false, \[\\"02/publish true, [\\"02/g' && mark 12 'not released'; }
plant "a run asked to publish and not released" "$asked" asked_full

# Run 11 is where milestone 3 begins. The points on the kind and the releases look at it too.
# title_of_11 <title>
title_of_11() {
  change github/2.json "(.workflow_runs[] | select(.run_number == 11) | .display_title) = \"${1//\"/\\\"}\""
}
plant "the first run of milestone 3, a trial, marked as not released" "$kind" mark 11 'not released'
no_kind_11() { title_of_11 record && mark 11 planted; }
plant "the first run of milestone 3 with a title that says neither" "$kind" no_kind_11
plant "the first run of milestone 3, released in the list alone" "$kind"$'\n'"$released" mark 11 released
plant "the first run of milestone 3, released in the index alone" "$released" line "05-$at-c" 05 no bed3 11
asked_11() { title_of_11 "$published" && mark 11 'not released'; }
plant "the first run of milestone 3, asked to publish and not released" "$asked" asked_11

# The stranger's table.
plant "one byte differs" "$same" add theirs.md ''
plant "a file that is missing" "$same" rm theirs.md
linked() { rm theirs.md && ln -s ours.md theirs.md; }
plant "the same file twice" "$same" linked
no_row() { edit ours.md '/^| 17 |/d' && cp ours.md theirs.md; }
plant "a table without a fault" "$every" no_row
other_table() { edit ours.md 's/| yours |/| awesome |/' && cp ours.md theirs.md; }
plant "a table that is not of make score" "$every" other_table

# The page.
for sentence in "${sentences[@]}"; do
  plant "the page without: $sentence" "FAIL: the page says \"$sentence\": page.md" edit page.md "s/$sentence/x/"
done
plant "a fault without a row" "$rows"$'\n'"$long"$'\n'"$lines" edit page.md '/^| 14 | awesome |/d'
no_table() { edit page.md 's/^| fault | rule set |/| x |/'; }
plant "no table" "FAIL: the page has the table under the heading \"## The table\": page.md"$'\n'"$long"$'\n'"$lines" no_table

# The rows of the page against the tables of the program. Each is a planted mistake.
both=$long$'\n'$lines
plant "a verdict changed in the long table" "$both" edit page.md 's/^| 05 | awesome | MadeUpBlue |/| 05 | awesome | MadeUpGrey |/'
plant "one of two rows of an outage and set is missing" "$both" edit page.md '/^| 14 | stack-defaults | MadeUpRed later |/d'
plant "a row twice" "$both" edit page.md '/^| 05 | awesome |/p'
swapped() {
  awk 'index($0, "| 05 | stack-defaults |") == 1 {held = $0; next} {print} index($0, "| 05 | awesome |") == 1 {print held}' \
    page.md >page.new && mv page.new page.md
}
plant "two rows in the wrong order" "$both" swapped
# by_hand <line>: a line more, under the row of outage 05 in the long table. awk makes a tab of \t.
by_hand() { awk -v row="$1" '{print} index($0, "| 05 | awesome |") == 1 {print row}' page.md >page.new && mv page.new page.md; }
plant "a row added by hand" "$both" by_hand '| 05 | yours | by hand |'
plant "a row added by hand, without the zero" "$both" by_hand '| 5 | yours | by hand |'
plant "a row added by hand, with a tab" "$both" by_hand '|\t05 | yours | by hand |'
plant "a row added by hand, without the outer |" "$both" by_hand ' 05 | yours | by hand'
plant "a row added by hand, without a number" "$lines" by_hand '| five | yours | by hand |'
plant "a line of words that Markdown shows as a row" "$lines" by_hand 'by hand'
plant "another line that names the columns" "$both" edit page.md 's/^| fault | rule set | verdict |/| fault | rule set | alert |/'

mistake=$outside$'\n'$short
plant "the minutes changed in the short table" "$mistake" edit page.md '/^| 5 |/s/| 53 |$/| 54 |/'
plant "the alert of the other set" "$mistake" edit page.md '/^| 5 |/s/MadeUpAlert/MadeUpOther/'
plant "a short row missing" "$mistake" edit page.md '/^| 5 |/d'
plant "a short row twice" "$mistake" edit page.md '/^| 5 |/p'
plant "no short table" "$mistake" edit page.md '/^| [0-9]* | made up /d'
# in_short <line>: a line more, under the row of outage 5 in the short table.
in_short() { awk -v row="$1" '{print} index($0, "| 5 | made up ") == 1 {print row}' page.md >page.new && mv page.new page.md; }
plant "a short row without the outer |" "$mistake" in_short '5 | by hand'
plant "a short row with a bold number" "$mistake" in_short '| **5** | by hand |'
plant "a short row of 7 cells" "$mistake" in_short '| 5 | by | hand | MadeUpGrey | - | - | - |'
plant "a short row without a number" "$short" in_short '| five | by hand |'
sets_swapped() {
  edit page.md '/^| outage |/s/kube-prometheus-stack\(.*\)awesome-prometheus-alerts/awesome-prometheus-alerts\1kube-prometheus-stack/'
}
plant "the two sets swapped in the line that names the columns" "$mistake" sets_swapped
names_above() {
  awk 'index($0, "| outage |") == 1 {print "| outage | by hand |\n|---|---|"} {print}' page.md >page.new &&
    mv page.new page.md
}
plant "other names of the columns right above the right ones" "$short" names_above

# Rows where no table of the program stands: above the heading, or under a later one.
above() { awk -v row="$1" '$0 == "## The table" {print row "\n"} {print}' page.md >page.new && mv page.new page.md; }
after() { printf '\n## After\n\n%s\n' "$1" >>page.md; }
plant "a long row above the heading" "$outside" above '| 05 | awesome | MadeUpGrey |'
plant "a long row under a later heading" "$outside" after '| 05 | awesome | MadeUpGrey |'
plant "a short row under a later heading" "$outside" after '| 5 | made up 05 | MadeUpGrey | - | - | MadeUpGrey | - | - |'
long_again() { after "$(sed 's/MadeUp[A-Za-z]* |$/MadeUpGrey |/' "$out_dir/table.md")"; }
plant "the whole long table again, changed, under a later heading" "$outside" long_again
short_again() { after "$(grep -E '^[|] [0-9]+ [|] made up' page.md | sed 's/MadeUpRed/MadeUpGrey/')"; }
plant "the whole short table again, changed, under a later heading" "$outside" short_again
# The right short table, but under a later heading: what a reader finds above the heading is no table.
short_moved() {
  local moved
  moved=$(awk '$0 == "## The table" {exit} /^[|]/' page.md)
  awk '$0 == "## The table" {on = 1} on || !/^[|]/' page.md >page.new && mv page.new page.md && after "$moved"
}
plant "the short table under a later heading" "$short" short_moved

plant "a changed byte in the table beside the page" "$whole" edit page-table.md '1s/verdict/Verdict/'
plant "a line more in the table beside the page" "$whole" add page-table.md ''
plant "no table beside the page" "$whole" rm page-table.md
linked_table() { rm page-table.md && ln -s "$out_dir/table.md" page-table.md; }
plant "a link to our own table beside the page" "$whole" linked_table
plant "a placeholder on the page" "$left page.md" add page.md CLOSED-2
plant "a placeholder on the page of milestone 2" "$left docs/milestones/2.md" add docs/milestones/2.md ANSWERS
plant "no page of milestone 2" "$left docs/milestones/2.md" rm docs/milestones/2.md
plant "a placeholder on the page of milestone 3" "$left docs/milestones/3.md" add docs/milestones/3.md CLOSED-3
plant "an empty table.md" "$both"$'\n'"$whole" cp /dev/null "$out_dir/table.md"
# Empty on both sides too.
emptied() {
  cp /dev/null "$out_dir/table.md" && cp /dev/null page-table.md && edit page.md '/^| [0-9][0-9] | [sa]/d'
}
plant "an empty table everywhere" "$rows"$'\n'"$both" emptied
# The line that names the columns is no row: with it alone the two are equal, and have no outage.
no_outage() {
  edit "$out_dir/table.md" '/^| [0-9]/d' && cp "$out_dir/table.md" page-table.md && edit page.md '/^| [0-9][0-9] | [sa]/d'
}
plant "a table without the row of an outage, on both sides" "$rows"$'\n'"$long" no_outage
no_rows() { columns "$table" 'NR == 1' && edit page.md '/^| [0-9]* | made up /d'; }
plant "a table.tsv without rows, and no short table" "$mistake" no_rows

# Without the two options, and with one, it says what was not looked at.
left_stranger="Not looked at: the stranger's table (-stranger THEIRS OURS)"
left_page="Not looked at: the published page (-published PAGE)"
madeup
closing
[[ $status == 0 && $(tail -2 <<<"$out") == "$left_stranger"$'\n'"$left_page" ]] || report "no options"
closing -published page.md
[[ $status == 0 && $(tail -1 <<<"$out") == "$left_stranger" && $out != *"$left_page"* ]] || report "the page alone"
closing -stranger theirs.md ours.md
[[ $status == 0 && $(tail -1 <<<"$out") == "$left_page" && $out != *"$left_stranger"* ]] ||
  report "the stranger alone"
closing -published page.md -stranger theirs.md ours.md
[[ $status == 0 && $out != *"Not looked at"* ]] || report "the options in the other order"

usage="usage: scripts/close-milestone-3.sh [-stranger THEIRS OURS] [-published PAGE]"
for wrong in "page.md" "-published" "-published page.md more" "-stranger theirs.md" \
  "-published page.md -published page.md"; do
  # shellcheck disable=SC2086 # each word is one argument
  closing $wrong
  [[ $status == 2 && $out == "$usage" ]] || report "usage: $wrong"
done

((failed == 0)) || exit 1
ok=1
echo "OK: closing script of milestone 3"
