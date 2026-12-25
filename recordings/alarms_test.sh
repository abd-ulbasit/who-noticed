#!/usr/bin/env bash
# Try recordings/alarms.sh on made-up folders of "make score" and "make table". Each manifest, replay and
# score is an example of its format in internal/ with a few fields changed, so it has the shape that
# noticed writes. The times below are written out by hand. jq and yq are the pinned ones. No network once
# they are here, no build and no recording.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq yq
jq=$root/.tools/bin/jq

repo=$tmp/repo
table=$repo/.runs/milestone-4
runs=$repo/.runs/score/runs
out=$repo/.runs/new-rules
mkdir -p "$repo/recordings" "$repo/scripts" "$repo/rules" "$repo/.tools/bin"
cp "$root/recordings/alarms.sh" "$repo/recordings/"
cp "$root"/scripts/{get-tools.sh,tools.txt} "$repo/scripts/"
ln -s "$root"/.tools/bin/{jq,jq.sha256,yq,yq.sha256} "$repo/.tools/bin/"

# Two rule files, one with a recording rule between its alerts: a rule's id counts that one too.
cat >"$repo/rules/missing.yaml" <<'END'
groups:
  - name: missing
    rules:
      - alert: MadeUpFirst
        expr: vector(1)
        annotations:
          summary: "A tab\t, a \"quote\" and a line\nbreak in {{ $labels.namespace }}"
      - record: made:up
        expr: vector(1)
      - alert: MadeUpSecond
        expr: vector(1)
        annotations:
          summary: The second
END
cat >"$repo/rules/Z-other.yaml" <<'END'
groups:
  - name: other
    rules:
      - alert: MadeUpThird
        expr: vector(1)
        annotations:
          summary: The third
END
first=missing.yaml/missing/0 second=missing.yaml/missing/2 third=Z-other.yaml/other/0
said_first='"A tab\t, a \"quote\" and a line\nbreak in {{ $labels.namespace }}"'
# The version of a rule set, as internal/replay/set_test.go says to work it out.
sha=$(cd "$repo/rules" && LC_ALL=C shasum -a 256 Z-other.yaml missing.yaml | shasum -a 256 | cut -d' ' -f1)

# manifest <recording> <healthy>: the injection is at 10:10:00 and the window is 4500 seconds, to 11:25:00.
manifest() {
  mkdir -p "$table/recordings/$1"
  "$jq" --arg id "$1" --arg healthy "2001-02-03T$2Z" '.id = $id | .times.healthy = $healthy' \
    "$root/internal/recording/testdata/manifest.json" >"$table/recordings/$1/manifest.json"
}
# alert <rule> <labels> <state@time>...: one alert of a replay.
alert() {
  local rule=$1 labels=$2 changes='' change
  shift 2
  for change; do changes+=",{\"state\":\"${change%@*}\",\"at\":\"2001-02-03T${change#*@}Z\"}"; done
  printf '{"rule":"%s","labels":%s,"changes":[%s]},' "$rule" "$labels" "${changes#,}"
}
# replay <recording> <alerts>
replay() {
  mkdir -p "$runs/$1"
  "$jq" --arg id "$1" --arg sha "$sha" --argjson alerts "[${2%,}]" \
    '.recording = $id | .set = {name: "yours", sha256: $sha} | .alerts = $alerts' \
    "$root/internal/result/testdata/replay.json" >"$runs/$1/yours.json"
}
# new <rule> <labels> <seconds> <is>: one new alert of a score.
new() { printf '{"rule":"%s","labels":%s,"seconds":%s,"severity":"warning","is":"%s",' "$@"
  printf '"pending_in_quiet_run":false},'; }
# score <recording> <scored> <quiet runs used> <quiet runs refused> <new alerts>
score() {
  mkdir -p "$runs/$1"
  "$jq" --arg id "$1" --arg sha "$sha" --argjson scored "$2" --argjson used "$3" --argjson refused "$4" \
    --argjson new "[${5%,}]" \
    '.recording = $id | .set = {name: "yours", sha256: $sha} | .scored = $scored | .quiet_used = $used
      | .quiet_refused = ($refused | map({id: ., reasons: []})) | .new = $new' \
    "$root/internal/result/testdata/score.json" >"$runs/$1/yours.score.json"
}
# named <name> [more labels]: the labels of an alert.
named() { printf '{"alertname":"%s"%s}' "$1" "${2:-}"; }

# line <cells...>: one line that a file should have.
line() { local IFS=$'\t'; printf '%s\n' "$*"; }
# alarms [arguments]: run it. It sets status and said (stdout and stderr).
alarms() {
  (($# > 0)) || set -- 4 31 32 33
  status=0
  said=$("$repo/recordings/alarms.sh" "$@" 2>&1) || status=$?
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}
quietly='the alarms are in .runs/new-rules/alarms.tsv and the hours in .runs/new-rules/hours.tsv,'
quietly+=' and neither is shown here'
# answered <case> <alarms.tsv without header> <hours.tsv without header>
answered() {
  same "$1: status" "$status" 0
  same "$1: output" "$said" "$quietly"
  same "$1: alarms.tsv" "$(cat "$out/alarms.tsv" 2>/dev/null)" \
    "$(line kind recording minute rule labels summary)${2:+$'\n'$2}"
  same "$1: hours.tsv" "$(cat "$out/hours.tsv" 2>/dev/null)" "$(line kind recording seconds)${3:+$'\n'$3}"
}

printf 'milestone\tbed_sha256\n1\tbed-1\n4\tbed-4\n5\tbed-5\n' >"$repo/recordings/milestones.tsv"
# came <index> <id> <fault> <accepted> <bed>: one more line of an index.
came() { printf '%s\t%s\t%s\t\t1\tsum\turl\t%s\n' "$2" "$3" "$4" "$5" >>"$1"; }
# sealed <ids...>: due.tsv, with a line for each outage that was sealed. The states are not read here, so a
# withdrawn one is one of the ids too.
sealed() {
  printf 'fault\tstate\treason\trun\n' >"$table/due.tsv"
  local id
  for id; do
    if [[ $id == 33 ]]; then printf '33\twithdrawn\toutage\t7\n'; else printf '%s\tdone\t-\t-\n' "$id"; fi
  done >>"$table/due.tsv"
}
# made_up: all folders and files as they should be. 31 has a scored and an unscored recording, 32 a scored
# one. 33 is withdrawn, so its fault file is gone by now. No fault file is read, so none is here. q-one and
# q-two are used for all three, so they count. Each recording also has one quiet run that it alone does not
# use: q-not-a, q-not-b and q-some. q-no is not accepted, so no score has it. recordings/index.tsv has more
# lines than the table's index, none of them read here.
made_up() {
  rm -rf "$table" "$repo/.runs/score" "$out"
  mkdir -p "$table"
  sealed 33 31 32
  {
    printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n'
    local id fault accepted bed
    while read -r id fault accepted bed; do
      printf '%s\t%s\t%s\t\t1\tsum\turl\t%s\n' "$id" "$fault" "$accepted" "$bed"
      [[ $accepted == no ]] || manifest "$id" 10:00:00.120
    done <<'END'
31-a 31 yes bed-4
31-b 31 yes bed-4
31-no 31 no bed-4
32-a 32 yes bed-4
33-no 33 no bed-4
q-one quiet yes bed-4
q-two quiet yes bed-4
q-some quiet yes bed-4
q-not-a quiet yes bed-4
q-not-b quiet yes bed-4
q-no quiet no bed-4
q-old quiet yes bed-1
q-old-no quiet no bed-1
END
  } >"$table/index.tsv"
  manifest q-two 10:01:00.000
  # Came since the table was made: another fault, refused runs, and a quiet run of a later milestone.
  local all=$repo/recordings/index.tsv
  cp "$table/index.tsv" "$all"
  came "$all" 34-a 34 yes bed-4
  came "$all" 32-no 32 no bed-4
  came "$all" q-new-no quiet no bed-4
  came "$all" q-later quiet yes bed-5

  # Exactly at the injection it counts, a millisecond later it does not.
  replay 31-a "$(alert $first "$(named AtInjection)" firing@10:10:00.000)
    $(alert $first "$(named AfterInjection)" firing@10:10:00.001)"
  # Only the alerts about something else count, each set of labels once, the first that has it.
  score 31-a true '["q-two", "q-one", "q-some", "q-not-b"]' '["q-not-a"]' \
    "$(new $first "$(named Else)" 125.9 other)$(new $third "$(named Else)" 126 other)
     $(new $first "$(named Target)" 1 target)$(new $first "$(named Consequence)" 1 consequence)
     $(new $second "$(named Late)" 3599.999 other)
     $(new $first "$(named Else ',"namespace":"two"')" 200 other)"
  # Not scored: nothing of it counts, but its list of quiet runs does. It needs no replay.
  score 31-b false '["q-one", "q-two", "q-some", "q-not-a"]' '["q-not-b"]' ''
  replay 32-a ''
  score 32-a true '["q-one", "q-two", "q-not-a", "q-not-b"]' '["q-some"]' "$(new $first "$(named Else)" 60 other)"

  replay q-one "$(alert $first "$(named OverByThen)" firing@09:59:00.000 inactive@10:00:00.000)
    $(alert $first "$(named FiringAtHealthy)" pending@09:58:00.000 firing@09:59:00.000)
    $(alert $first "$(named AtHealthy)" firing@10:00:00.120)
    $(alert $first "$(named Twice)" firing@10:20:00.120 inactive@10:25:00.000 pending@10:30:00.000 firing@10:40:30.000)
    $(alert $first "$(named SameLabels)" firing@10:30:00.000)
    $(alert $third "$(named SameLabels)" firing@10:30:00.000)
    $(alert $second "$(named AtTheEnd)" firing@11:25:00.000)
    $(alert $second "$(named AfterTheEnd)" firing@11:25:00.001)
    $(alert $first "$(named Info ',"severity":"info"')" firing@10:30:00.000)
    $(alert $first "$(named None ',"severity":"none"')" firing@10:30:00.000)
    $(alert $first "$(named Proof ',"persistentvolumeclaim":"proof-1"')" firing@10:30:00.000)
    $(alert $first "$(named Waterproof ',"pod":"waterproof-1"')" firing@10:30:00.000)
    $(alert $first "$(named OnlyPending)" pending@10:30:00.000 inactive@10:31:00.000)
    $(alert $first "$(named Odd ',"note":"a\tb \"c\"\nd","severity":"critical"')" firing@10:50:00.120)"
  replay q-two ''
  local other
  for other in q-some q-not-a q-not-b; do
    replay $other "$(alert $first "$(named DoesNotCount)" firing@10:30:00.000)"
  done
  replay q-old "$(alert $second "$(named Earlier)" firing@10:05:00.000)"
}

made_up
alarms
# odd <kind> <recording> <minute> <rule> <name> <summary>
odd() { line "$1" "$2" "$3" "$4" "$(named "$5")" "$6"; }
wanted=$(
  odd false 31-a 9 $first AtInjection "$said_first"
  odd else 31-a 2 $first Else "$said_first"
  odd else 31-a 59 $second Late '"The second"'
  line else 31-a 3 $first '{"alertname":"Else","namespace":"two"}' "$said_first"
  odd else 32-a 1 $first Else "$said_first"
  odd false q-one 0 $first FiringAtHealthy "$said_first"
  odd false q-one 0 $first AtHealthy "$said_first"
  odd false q-one 20 $first Twice "$said_first"
  odd false q-one 40 $first Twice "$said_first"
  odd false q-one 29 $first SameLabels "$said_first"
  odd false q-one 29 $third SameLabels '"The third"'
  odd false q-one 84 $second AtTheEnd '"The second"'
  line false q-one 29 $first '{"alertname":"Waterproof","pod":"waterproof-1"}' "$said_first"
  line false q-one 50 $first '{"alertname":"Odd","note":"a\tb \"c\"\nd","severity":"critical"}' "$said_first"
  odd earlier q-old 4 $second Earlier '"The second"'
)
hours=$(
  line before 31-a 599.88
  line before 32-a 599.88
  line quiet q-one 5099.88
  line quiet q-two 5040
)
answered "all of them" "$wanted" "$hours"

# Nothing to count: no alarm, and no quiet run that counts.
made_up
none='["q-one", "q-two", "q-some", "q-not-a", "q-not-b"]'
score 31-a true '[]' "$none" ''
score 31-b false '[]' "$none" ''
score 32-a true '[]' "$none" ''
replay 31-a ''
replay q-old ''
alarms
answered "nothing at all" "" "$(line before 31-a 599.88 && line before 32-a 599.88)"

# The rehearsal has its stand-in rule in a folder outside the repository.
made_up
mv "$repo/rules" "$tmp/stand-in"
RULES=$tmp/stand-in alarms
answered "rules in another folder" "$wanted" "$hours"
mv "$tmp/stand-in" "$repo/rules"

# refused <case> <what it says> [arguments]: it fails, says that and nothing else, and leaves neither
# file, also none from before.
refused() {
  local name=$1 want=$2
  shift 2
  mkdir -p "$out"
  echo 'from before' >"$out/alarms.tsv"
  echo 'from before' >"$out/hours.tsv"
  alarms "$@"
  same "$name: status" "$status" 1
  same "$name: output" "$said" "$want"
  [[ ! -e $out/alarms.tsv && ! -e $out/hours.tsv ]] || { echo "FAIL: $name: a file is left" >&2; failed=1; }
}
again='Run make score RULES=rules first, without FAULTS'
# missing <path> <what it says>
missing() {
  made_up
  rm "$repo/$1"
  refused "no $1" "FAIL: $2"
}
for file in 31-b/yours.score.json 32-a/yours.json q-two/yours.json q-old/yours.json; do
  missing ".runs/score/runs/$file" "no .runs/score/runs/$file. $again"
done
missing .runs/milestone-4/index.tsv "no .runs/milestone-4/index.tsv. Run make table MILESTONE=4 first"
file=.runs/milestone-4/recordings/q-old/manifest.json
missing $file "no $file. Run make table MILESTONE=4 first"

# broken <file> <jq filter, or the text itself after "text:"> <what it is said to be not>
broken() {
  made_up
  if [[ $2 == text:* ]]; then
    printf '%s' "${2#text:}" >"$repo/$1"
  else
    "$jq" "$2" "$repo/$1" >"$tmp/changed" && cp "$tmp/changed" "$repo/$1"
  fi
  refused "$1 with $2" "FAIL: $1 is not $3"
}
# A replay that is not one stops it. It never counts as no alarm.
for change in 'text:' 'text:not JSON' 'text:{}' '., .' '.format = 2' '.recording = "q-two"' \
  '.set.name = "other"' '.set.sha256 = "older rules"' 'del(.alerts)' '.alerts = {}' \
  '.alerts[0].changes = null' '.alerts[0].changes[0].state = "Firing"' '.alerts[0].changes[0].at = "10:00"' \
  '.alerts[0].changes[0].at = "2001-02-03T10:00:00Z"' '.alerts[0].rule = "missing.yaml/missing/1"' \
  'del(.alerts[0].labels)'; do
  broken .runs/score/runs/q-one/yours.json "$change" 'a replay with the rules in rules'
done
for change in 'text:' 'text:{}' '., .' '.format = 2' '.recording = "31-b"' '.set.sha256 = "older rules"' \
  '.scored = "false"' 'del(.quiet_used)' 'del(.quiet_refused)' 'del(.new)' '.new[0].is = "Other"' \
  'del(.new[0].seconds)' '.new[0].rule = "no-such-rule"'; do
  broken .runs/score/runs/31-a/yours.score.json "$change" 'a score of the rules in rules'
done
for change in 'text:' '.id = "q-two"' 'del(.times.healthy)' 'del(.settings.window_seconds)'; do
  broken .runs/milestone-4/recordings/q-one/manifest.json "$change" 'a manifest that this script reads'
done

# A quiet run that was accepted after the scores were made is in neither list of them. It must not be left
# out unseen, with its false alarms and its hours. An unscored recording has its list too.
made_up
came "$table/index.tsv" q-new quiet yes bed-4
came "$repo/recordings/index.tsv" q-new quiet yes bed-4
lists_not() { echo "FAIL: .runs/score/runs/$1/yours.score.json does not list the accepted quiet run $2"; }
refused "a quiet run after the scores" "$(lists_not 31-a q-new) of its test bed. $again"
for id in 31-b 32-a; do
  made_up
  "$jq" '.quiet_used -= ["q-two"]' \
    "$runs/$id/yours.score.json" >"$tmp/changed" && cp "$tmp/changed" "$runs/$id/yours.score.json"
  refused "a list of $id without a quiet run" "$(lists_not $id q-two) of its test bed. $again"
done

# The table's index can be the old file too. What came or went since must not be left out, or in, unseen.
# differ <case> <run>: the two indexes differ on that run.
differ() {
  local want='FAIL: .runs/milestone-4/index.tsv and recordings/index.tsv differ on the run'
  refused "$1" "$want $2. Run make table MILESTONE=4 first"
}
made_up
came "$repo/recordings/index.tsv" 32-b 32 yes bed-4
differ "a recording of the six since the table" 32-b
for bed in bed-4 bed-1; do
  made_up
  came "$repo/recordings/index.tsv" q-new quiet yes $bed
  differ "a quiet run of $bed since the table" q-new
done
made_up
awk -F'\t' -v OFS='\t' '$1 == "q-some" {$3 = "no"} {print}' "$table/index.tsv" >"$repo/recordings/index.tsv"
differ "a quiet run that is not accepted any more" q-some
# One index can accept nothing of what is read here. An empty list differs too, from either side.
made_up
awk -F'\t' -v OFS='\t' '{$3 = "no"} {print}' "$table/index.tsv" >"$repo/recordings/index.tsv"
differ "recordings/index.tsv accepts none of them" 31-a
made_up
head -n 1 "$table/index.tsv" >"$table/header" && mv "$table/header" "$table/index.tsv"
differ "the table's index accepts none of them" 31-a

# The ids are those of due.tsv, all of them. With 31 left out, a quiet run would count that 31-a did not use.
made_up
not_all='FAIL: .runs/milestone-4/due.tsv does not have one line for each id given, and no other'
refused "an id that was not sealed" "$not_all" 4 31 32 33 34
refused "another id" "$not_all" 4 31 32 34
refused "an id left out" "$not_all" 4 32 33
refused "an id twice" "$not_all" 4 31 32 33 33
refused "an empty id" "$not_all" 4 31 32 33 ''
rm "$table/due.tsv"
refused "no due.tsv" "FAIL: no .runs/milestone-4/due.tsv. Run recordings/runs-due.sh first"
made_up
sealed 33
none_of_them='FAIL: .runs/milestone-4/index.tsv has no accepted recording of the six, so there are no sentences.'
refused "no accepted recording" "$none_of_them Ask the owner" 4 33
made_up
# Other rules than were scored: here one summary has changed.
sed -i.old 's/The second$/Another/' "$repo/rules/missing.yaml"
rm "$repo/rules/missing.yaml.old"
refused "the rules have changed" "FAIL: .runs/score/runs/31-a/yours.score.json is not a score of the rules in rules"
sed -i.old 's/summary: Another$/description: none/' "$repo/rules/missing.yaml"
rm "$repo/rules/missing.yaml.old"
refused "a rule without a summary" "FAIL: an alert rule in rules has no summary, or a file there cannot be read"
RULES=nowhere refused "no rules" "FAIL: no *.yaml file in nowhere"
# With too few arguments it does not know what is meant, so it touches nothing.
alarms 4
same "no ids: status" "$status" 1
same "no ids: output" "$said" \
  "FAIL: say which milestone and the ids of the six, as in: recordings/alarms.sh 4 19 20 21 22 23 24"

((failed == 0)) || exit 1
ok=1
echo "OK: alarms.sh"
