#!/usr/bin/env bash
# Try recordings/new-rules.sh together with the real recordings/alarms.sh and recordings/missed.sh, on one
# made-up milestone. Their own tests make up the files between them, so only this one sees that the three
# fit. The numbers and both pages below are written by hand from specs/README.md. Each manifest, replay and
# score is an example of its format in internal/ with a few fields changed. jq and yq are the pinned ones.
# No network once they are here, no build and no recording.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
export LC_ALL=C
unset RULES # one from the caller would make every page a rehearsal
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "${tmp:?}"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq yq
jq=$root/.tools/bin/jq

repo=$tmp/repo
table=$repo/.runs/milestone-4
runs=$repo/.runs/score/runs
new=$repo/.runs/new-rules
mkdir -p "$repo/recordings" "$repo/scripts" "$repo/specs/faults" "$repo/rules" "$repo/.tools/bin" "$table"
cp "$root"/recordings/{new-rules,alarms,missed}.sh "$repo/recordings/"
cp "$root"/scripts/{get-tools.sh,tools.txt} "$repo/scripts/"
cp "$root/specs/limits.yaml" "$repo/specs/"
cp "$root/.gitignore" "$repo/"
ln -s "$root"/.tools/bin/{jq,jq.sha256,yq,yq.sha256} "$repo/.tools/bin/"
# 19 is withdrawn and 20 has no accepted recording, so their fault files are gone.
touch "$repo"/specs/faults/{21,22,23,24}.yaml

cat >"$repo/rules/ours.yaml" <<'END'
groups:
  - name: made-up
    rules:
      - alert: MadeUpFirst
        expr: vector(1)
        annotations:
          summary: The first
      - alert: MadeUpSecond
        expr: vector(1)
        annotations:
          summary: The second
END
first=ours.yaml/made-up/0 second=ours.yaml/made-up/1
sha=$(cd "$repo/rules" && shasum -a 256 -- ours.yaml | shasum -a 256 | cut -d' ' -f1)

# The six that were sealed:
#   19  withdrawn, with one refused run
#   20  done, but no run was accepted
#   21  one scored recording and one that is not, so it could not be scored
#   22  three recordings. Both sets missed it, and we named it.
#   23  both sets missed it, and we named it in one recording of two
#   24  one set is silent, the other cannot say. We named it.
# Quiet runs: q-01 to q-10 count. q-11 does not, as the scorer refused it for 23-a. q-12 was not accepted.
# q-old is from the test bed of an earlier milestone.
# index_line <id> <fault> <accepted> <bed> [reason]
index_line() { printf '%s\t%s\t%s\t%s\t1\tsum\turl\t%s\n' "$1" "$2" "$3" "${5-}" "$4"; }
{
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n'
  index_line q-old quiet yes bed-1
  index_line 19-a 19 no bed-4 'no check after the injection says broken'
  index_line 20-a 20 no bed-4
  index_line 20-b 20 no bed-4
  for id in 21-a 21-b 22-a 22-b 22-c 23-a 23-b 24-a 24-b; do index_line "$id" "${id%-*}" yes bed-4; done
  for id in q-{01,02,03,04,05,06,07,08,09,10,11}; do index_line "$id" quiet yes bed-4; done
  index_line q-12 quiet no bed-4
} >"$table/index.tsv"
cp "$table/index.tsv" "$repo/recordings/index.tsv"
printf 'milestone\tbed_sha256\n1\tbed-1\n4\tbed-4\n' >"$repo/recordings/milestones.tsv"
printf 'fault\tstate\treason\trun\n19\twithdrawn\toutage\t19-a\n' >"$table/due.tsv"
printf '%s\tdone\t-\t-\n' 20 21 22 23 24 >>"$table/due.tsv"
# What runs-seen.sh would have left: the run that withdrew 19, and one of 20 that was lost.
{
  printf 'run\tfault\tkind\tbranch\tstate\tskipped\trecording\trefused\n'
  printf '1\t19\tfull\tmain\tkept\tno\t19-a\toutage\n'
  printf '2\t20\tfull\tmain\tlost\tno\t-\t-\n'
} >"$table/seen.tsv"
head -n 1 "$root/internal/table/testdata/table.tsv" >"$table/table.tsv"
for fault in 21 22 23 24; do
  for set in stack-defaults awesome; do
    printf '%s\t%s\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\tno\n' "$fault" "$set"
  done
done >>"$table/table.tsv"

# manifest <recording> <healthy>: the injection is at 10:10:00 and the window ends at 11:25:00.
manifest() {
  mkdir -p "$table/recordings/$1"
  "$jq" --arg id "$1" --arg healthy "2001-02-03T$2Z" '.id = $id | .times.healthy = $healthy' \
    "$root/internal/recording/testdata/manifest.json" >"$table/recordings/$1/manifest.json"
}
# alert <rule> <name> <more labels> <state@time>...: one alert of a replay.
alert() {
  local rule=$1 labels="{\"alertname\":\"$2\",\"severity\":\"warning\"$3}" changes='' change
  shift 3
  for change; do changes+=",{\"state\":\"${change%@*}\",\"at\":\"2001-02-03T${change#*@}.000Z\"}"; done
  printf '{"rule":"%s","labels":%s,"changes":[%s]},' "$rule" "$labels" "${changes#,}"
}
# replay <recording> <alerts>
replay() {
  mkdir -p "$runs/$1"
  "$jq" --arg id "$1" --arg sha "$sha" --argjson alerts "[${2%,}]" \
    '.recording = $id | .set = {name: "yours", sha256: $sha} | .alerts = $alerts' \
    "$root/internal/result/testdata/replay.json" >"$runs/$1/yours.json"
}
# new_alert <rule> <name> <is>: one new alert of a score.
new_alert() {
  printf '{"rule":"%s","labels":{"alertname":"%s"},"seconds":60,"severity":"warning","is":"%s",' "$@"
  printf '"pending_in_quiet_run":false},'
}
# set_verdict <verdict, or - for not scored>: the jq that puts it into an example score.
set_verdict='if $v == "-" then .scored = false | .verdict = "" | .earned_by = null
  elif $v == "silent" then .scored = true | .verdict = $v | .earned_by = null
  else .scored = true | .verdict = $v | .earned_by.alert = "MadeUp" end'
# ours <recording> <verdict> <new alerts> <quiet runs used> <quiet runs refused>
ours() {
  mkdir -p "$runs/$1"
  "$jq" --arg id "$1" --arg sha "$sha" --arg v "$2" --argjson new "[${3%,}]" --argjson used "$4" \
    --argjson refused "$5" ".recording = \$id | .set = {name: \"yours\", sha256: \$sha} | $set_verdict
      | .quiet_used = \$used | .quiet_refused = (\$refused | map({id: ., reasons: []})) | .new = \$new" \
    "$root/internal/result/testdata/score.json" >"$runs/$1/yours.score.json"
}
# theirs <recording> <verdict of stack-defaults> <of awesome>
theirs() {
  local set verdict=$2
  mkdir -p "$table/runs/$1"
  for set in stack-defaults awesome; do
    "$jq" --arg id "$1" --arg set "$set" --arg v "$verdict" ".recording = \$id | .set.name = \$set | $set_verdict" \
      "$root/internal/result/testdata/score.json" >"$table/runs/$1/$set.score.json"
    verdict=$3
  done
}

for id in 21-a 21-b 22-a 22-b 22-c 23-a 23-b 24-a q-old; do manifest "$id" 10:00:00.000; done
manifest 24-b 09:59:00.000 # 660 seconds to the injection, where the others have 600
for id in q-{01,02,03,04,05,06,07,08,09,11}; do manifest "$id" 10:00:00.000; done
manifest q-10 10:01:00.000 # 5040 seconds, where the others have 5100

# False alarms: three in q-01 (one was firing already, one fired twice), two in q-05 (two rules, the same
# labels) and one before the injection of 22-b. What fired in 21-b (not scored), in q-11 (does not count)
# and in q-old (earlier) is not one of them. Nor is what has severity info or is about the check's object,
# nor what fired after the injection of 23-a.
for id in 21-a 22-a 22-c 23-b 24-a 24-b q-{02,03,04,06,07,08,09,10}; do replay "$id" ''; done
replay q-01 "$(alert $first Already '' firing@09:58:00)$(alert $second Twice '' firing@10:20:00 \
  inactive@10:30:00 firing@11:00:00)"
replay q-05 "$(alert $first Same '' firing@10:30:00)$(alert $second Same '' firing@10:30:00)$(alert \
  $second Info ',"x":"y"' firing@10:30:00 | sed 's/"warning"/"info"/')$(alert \
  $second OfTheCheck ',"pod":"proof-x"' firing@10:30:00)"
replay 22-b "$(alert $first BeforeInjection '' pending@10:03:00 firing@10:05:00)"
replay 21-b "$(alert $first NotScored '' firing@10:05:00)"
replay 23-a "$(alert $first AfterInjection '' firing@10:20:00)"
replay q-11 "$(alert $first NotCounted '' firing@10:30:00)"
replay q-old "$(alert $first Earlier '' firing@10:30:00)"

# Alerts about something else: one in 21-a, one in 22-c (two rules, the same labels) and one in 23-b.
# A consequence is none, and nothing counts in a recording that is not scored.
# our_scores <quiet runs used by all but 23-a> <by 23-a>
our_scores() {
  local all=$1 none='[]'
  ours 21-a named "$(new_alert $second Else other)" "$all" "$none"
  ours 21-b - "$(new_alert $second OfNotScored other)" "$all" "$none"
  ours 22-a named "$(new_alert $first Target target)" "$all" "$none"
  ours 22-b named '' "$all" "$none"
  ours 22-c named "$(new_alert $first Both other)$(new_alert $second Both other)" "$all" "$none"
  ours 23-a named '' "$2" '["q-11"]'
  ours 23-b misleading "$(new_alert $second Other other)" "$all" "$none"
  ours 24-a named '' "$all" "$none"
  ours 24-b named "$(new_alert $second Follows consequence)" "$all" "$none"
}
ten='"q-01","q-02","q-03","q-04","q-05","q-06","q-07","q-08","q-09","q-10"'
our_scores "[$ten,\"q-11\"]" "[$ten]"
theirs 21-a silent silent
theirs 21-b - -
theirs 22-a silent silent
theirs 22-b misleading silent
theirs 22-c silent silent
theirs 23-a silent misleading
theirs 23-b silent silent
theirs 24-a silent unjudged
theirs 24-b silent unjudged

in_repo() {
  git -C "$repo" -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false -c maintenance.auto=false "$@"
}
# pushed: commit all and put it on origin/main. It sets commit.
pushed() {
  in_repo add -A
  in_repo commit -qm made-up
  in_repo update-ref refs/remotes/origin/main HEAD
  commit=$(in_repo rev-parse HEAD)
}
in_repo init -q
pushed

failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}
# run_it <case>: new-rules.sh goes through, and shows where the files are and nothing else.
run_it() {
  local status=0 said
  said=$("$repo/recordings/new-rules.sh" 4 19 20 21 22 23 24 2>&1) || status=$?
  same "$1: status" "$status" 0
  same "$1: output" "$said" \
    'the numbers and sentences are in .runs/new-rules/at-once.md, later.md and details.md, and are not shown here'
}
# pages <case> <F> <H>: both pages, by hand. N is 3 (22, 23 and 24), X is 2 (22 and 24), M is 2 (22 and
# 23), K is 1 (22), U is 1 (24), O is 3 and W is 1 (19).
pages() {
  same "$1: at-once.md" "$(cat "$new/at-once.md" 2>/dev/null)" "3 of the six outages could be scored.
That is too few to say whether our rules find outages.
Our rules named 2 of them.
Whether both other rule sets missed them is not published yet.
False alarms of our rules in $3 hours with nothing broken: $2.
Alerts of our rules about something else in the six outages: 3.
This is a bad result.
Outages withdrawn before they were scored: 1.
Six outages prove little.
Scored at commit $commit."
  same "$1: later.md" "$(cat "$new/later.md" 2>/dev/null)" "3 of the six outages could be scored.
That is too few to say whether our rules find outages.
Our rules named 2 of them.
Both other rule sets missed 2 of them. Our rules named 1 of those.
For 1 of them it is not known whether both missed them.
False alarms of our rules in $3 hours with nothing broken: $2.
Alerts of our rules about something else in the six outages: 3.
This is a bad result.
Outages withdrawn before they were scored: 1.
Six outages prove little.
Scored at commit $commit."
}
# listed <title>: the alert names in that part of details.md, in order of the names.
listed() {
  awk -v title="## $1" '/^## / {on = ($0 == title)} on' "$new/details.md" 2>/dev/null |
    sed -n 's/.*"alertname":"\([A-Za-z]*\)".*/\1/p' | sort | paste -sd ' ' -
}

# H: ten quiet runs are 9 of 5100 seconds and one of 5040, so 50940. The eight scored recordings (21-a,
# 22-a to c, 23-a and b, 24-a and b) are 7 of 600 and one of 660, so 4860. Together 55800 seconds, which
# is 15.5 hours.
run_it "the first run"
pages "the first run" 6 15.5
same "the false alarms" "$(listed 'False alarms of our rules')" 'Already BeforeInjection Same Same Twice Twice'
same "about something else" "$(listed 'Alerts of our rules about something else')" 'Both Else Other'
same "earlier milestones" "$(listed 'False alarms in quiet runs of earlier milestones, in no number')" Earlier
same "the runs that left no usable recording" \
  "$(awk '/^## / {on = $0 == "## Runs that left no usable recording"} on && /^    [0-9]/' "$new/details.md")" \
  '    19	1	no check after the injection says broken
    20	2	its job failed and left nothing'

# One more quiet run counts, with two false alarms. The table and the scores are made again, and the files
# of the run before are still there. H gets 5100 seconds more: 60900, which is 16.9 hours.
index_line q-13 quiet yes bed-4 >>"$table/index.tsv"
cp "$table/index.tsv" "$repo/recordings/index.tsv"
manifest q-13 10:00:00.000
replay q-13 "$(alert $first Late '' firing@10:30:00)$(alert $second Later '' firing@10:40:00)"
our_scores "[$ten,\"q-11\",\"q-13\"]" "[$ten,\"q-13\"]"
pushed
run_it "after one more quiet run"
pages "after one more quiet run" 8 16.9

((failed == 0)) || exit 1
ok=1
echo "OK: new-rules.sh with the real alarms.sh and missed.sh"
