#!/usr/bin/env bash
# Try scripts/check-rules.sh on made-up folders: a good one with two rules passes, and each planted
# mistake is caught by its own message. The rules are about made-up metrics.
# Most cases run a copy of the script in a made-up repository, with made-up rule sets, a made-up
# BlindSpot file and made-up faults. The last cases run the real script on the real ones.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
"$root/scripts/get-tools.sh" promtool yq jq

tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
repo=$tmp/repo
mkdir -p "$repo"/{scripts,specs/faults,rulesets,.tools/rulesets/first,.tools/rulesets/second,.tools/blindspot/rules}
cp "$root"/scripts/{check-rules.sh,get-tools.sh,tools.txt} "$repo/scripts/"
ln -s "$root/.tools/bin" "$repo/.tools/bin"
printf '#!/usr/bin/env bash\n' >"$repo/rulesets/get.sh"
chmod +x "$repo/rulesets/get.sh"
printf '# set\tfile\nfirst\ta\nsecond\tb\n' >"$repo/specs/rulesets.tsv"
taken() { printf 'groups: [{name: g, rules: [{alert: %s, expr: vector(1)}]}]\n' "$1"; }
taken NameOfFirstSet >"$repo/.tools/rulesets/first/a.yaml"
taken NameOfSecondSet >"$repo/.tools/rulesets/second/b.yaml"
taken NameOfBlindSpot >"$repo/.tools/blindspot/rules/blindspot.rules.yml"
# The pin of the made-up BlindSpot file, so that the check takes it and downloads nothing.
printf -- '-\t-\trules/blindspot.rules.yml\t%s\n' \
  "$(shasum -a 256 "$repo/.tools/blindspot/rules/blindspot.rules.yml" | awk '{print $1}')" >"$repo/specs/blindspot.tsv"
# fault <number> <selector>...: a made-up fault file with these targets.
fault() {
  local file=$repo/specs/faults/$1.yaml
  shift
  { echo 'target:' && printf "  - '{%s}'\n" "$@"; } >"$file"
}
# Faults 01 and 18 are of the eighteen that were there when our rules were written, 19 came later.
# "UpQueue" is only a part of a made-up name, so it takes no name of ours.
fault 01 'alertname="NameOfTarget"' 'alertname!="NameNotThis"' 'alertname=~"UpQueue"'
fault 18 'job="x", alertname!~"LeftOut.*"' 'alertname=~"NameLet.*"'
fault 19 'alertname=~"MadeUp.*"'

# The good folder: two rules, five tests for the one, four and "Cannot tell" for the other.
good=$tmp/good
mkdir -p "$good/tests"
cat >"$good/missing-alerts.yaml" <<'END'
groups:
  - name: missing-alerts
    rules:
      # Written for fault 01. The threshold is 10 items: a made-up queue that works holds fewer. The
      # waiting time of 10 minutes lets a short burst pass.
      - alert: MadeUpQueueStuck
        expr: made_up_queue_length > 10
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: Queue stuck
          description: Too many wait.
      # Written for fault 18. The threshold is one open door. The waiting time lets it fall shut.
      # Cannot tell: nothing says that somebody holds the door open on purpose.
      - alert: MadeUpDoorOpen
        expr: made_up_door_open == 1
        for: 5m
        labels:
          severity: critical
        annotations:
          summary: Door open
          description: It stays open.
END
queue='[{exp_labels: {severity: warning}, exp_annotations: {summary: Queue stuck, description: Too many wait.}}]'
door='[{exp_labels: {severity: critical}, exp_annotations: {summary: Door open, description: It stays open.}}]'
# group <rule> <kind> <series> <values> <time[=alerts]>...
group() {
  local rule=$1 kind=$2 series=$3 values=$4 ask
  shift 4
  printf '  - name: "%s: %s"\n    interval: 1m\n    input_series:\n      - {series: %s, values: "%s"}\n' \
    "$rule" "$kind" "$series" "$values"
  printf '    alert_rule_test:\n'
  for ask; do
    if [[ $ask == *=* ]]; then
      printf '      - {eval_time: %s, alertname: %s, exp_alerts: %s}\n' "${ask%%=*}" "$rule" "${ask#*=}"
    else
      printf '      - {eval_time: %s, alertname: %s}\n' "$ask" "$rule"
    fi
  done
}
header=$'rule_files: [../missing-alerts.yaml]\ntests:'
{
  echo "$header"
  group MadeUpQueueStuck outage made_up_queue_length '50x30' 9m "10m=$queue"
  group MadeUpQueueStuck healthy made_up_queue_length '1x30' 30m
  group MadeUpQueueStuck rollout made_up_queue_length '2x5 30x5 2x20' 14m 25m
  group MadeUpQueueStuck repair made_up_queue_length '60x15 3x15' "12m=$queue" 20m
  group MadeUpQueueStuck meant made_up_queue_length '0x30' 29m
} >"$good/tests/queue.yaml"
{
  echo "$header"
  group MadeUpDoorOpen outage made_up_door_open '1x20' 4m "6m=$door"
  group MadeUpDoorOpen healthy made_up_door_open '0x20' 18m
  group MadeUpDoorOpen rollout made_up_door_open '0x3 1x3 0x14' 16m
  group MadeUpDoorOpen repair made_up_door_open '1x10 0x10' "8m=$door" 15m
} >"$good/tests/door.yaml"

failed=0
report() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$2" "$3" >&2
  failed=1
}
case_dir=$tmp/case
fresh() { rm -rf "$case_dir" && cp -R "$good" "$case_dir"; }
# plant <file of the case> <old> <new>: the old text must be there exactly once.
plant() {
  local file=$case_dir/$1 text rest
  text=$(<"$file")
  rest=${text#*"$2"}
  [[ $text == *"$2"* && $rest != *"$2"* ]] || { echo "FAIL: not exactly once in $1: $2" >&2; exit 1; }
  printf '%s%s%s\n' "${text%%"$2"*}" "$3" "$rest" >"$file"
}
# check <case> <script> <words>...: the case folder fails and each of the words is in the output.
check() {
  local name=$1 script=$2 out status=0 words
  shift 2
  out=$("$script" "$case_dir" 2>&1) || status=$?
  for words; do
    [[ $status == 1 && $out == *"$words"* ]] || report "$name (\"$words\")" "$status" "$out"
  done
}
# caught <case> <words> <file> <old> <new>: one mistake planted in the good folder.
caught() {
  fresh
  plant "$3" "$4" "$5"
  check "$1" "$repo/scripts/check-rules.sh" "$2"
}
# passes <case> <output> [folder...]
passes() {
  local name=$1 want=$2 out status=0
  shift 2
  out=$("$repo/scripts/check-rules.sh" "$@" 2>&1) || status=$?
  [[ $status == 0 && $out == "$want" ]] || report "$name" "$status" "$out"
}

passes "no folder rules/" "OK: no folder rules/, so there is no rule to check"
passes "the good folder" "OK: $good: 2 rules" "$good"
cp -R "$good" "$repo/rules"
passes "rules/ without an argument" "OK: rules: 2 rules"

r=missing-alerts.yaml q=tests/queue.yaml d=tests/door.yaml
first='# Written for fault 01.' alert='- alert: MadeUpQueueStuck' expr='expr: made_up_queue_length > 10'

# The folder and its files.
fresh
rm -r "$case_dir"
check "a named folder that is not there" "$repo/scripts/check-rules.sh" "not a folder"
fresh
rm "$case_dir/$r"
check "no rule file" "$repo/scripts/check-rules.sh" "no missing-alerts.yaml"
fresh
mv "$case_dir/$r" "$tmp/outside.yaml"
ln -s "$tmp/outside.yaml" "$case_dir/$r"
check "a rule file that is a link" "$repo/scripts/check-rules.sh" "may hold only missing-alerts.yaml and tests/*.yaml"
for extra in other.yaml tests/more.yml tests/sub/a.yaml tests/.a.yaml; do
  fresh
  mkdir -p "$(dirname "$case_dir/$extra")"
  echo "$header []" >"$case_dir/$extra"
  check "a file too many, $extra" "$repo/scripts/check-rules.sh" "may hold only missing-alerts.yaml and tests/*.yaml"
done
caught "two documents in the rule file" "$r holds 2 YAML documents" $r 'groups:' $'{}\n---\ngroups:'
caught "two documents in a test file" "$q holds 2 YAML documents" $q "$header" "$header"$' []\n---\n'"$header"
# An empty first document. promtool reads that one only, so a broken rule or a test that fails after
# it passes. yq passes over it too, if it is left to its default.
for empty in $'---\n# c\n---\n' $'# c\n---\n---\n' $'---\n---\n'; do
  fresh
  rm -r "$case_dir/tests" # or a test would see the broken rule
  plant $r 'groups:' "${empty}groups:"
  plant $r 'expr: made_up_queue_length > 10' 'expr: made_up_queue_length >'
  check "an empty document before a broken rule" "$repo/scripts/check-rules.sh" "$r holds 2 YAML documents"
  fresh
  plant $q "$header" "$empty$header"
  plant $q "{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: $queue}" \
    "{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: ${queue/Queue stuck/Queue free}}"
  check "an empty document before a test that fails" "$repo/scripts/check-rules.sh" "$q holds 2 YAML documents"
done

# What yq and Prometheus do not read the same way. yq lets a merge key replace a key that was there.
odd="has an anchor, an alias, a merge key or a tag"
caught "a merge key that hides a severity" "$r $odd" $r $'severity: critical' $'severity: info\n          <<: {severity: critical}'
caught "an anchor" "$r $odd (line 10)" $r 'severity: warning' 'severity: &s warning'
caught "a binary expression" "$r $odd" $r "$expr" 'expr: !!binary bWFkZTp1cCA+IDE='
caught "a tag of one's own" "$r $odd" $r "$expr" 'expr: !x made_up_queue_length > 10'
caught "the tag !" "$r $odd" $r "$expr" 'expr: ! made_up_queue_length > 10'
caught "a tag on a quoted value" "$r $odd" $r "$expr" "expr: !!str 'made_up_queue_length > 10'"
# promtool would load ../other.yaml here, and yq would show the rule file of ours.
caught "a merge key in a test file" "$q $odd" $q 'rule_files: [../missing-alerts.yaml]' \
  $'rule_files: [../other.yaml]\n<<: {rule_files: [../missing-alerts.yaml]}'

# The rule file.
caught "promtool check" "promtool check rules failed" $r "$expr" 'expr: made_up_queue_length >'
caught "no group" "0 groups, want one" $r "$(<"$good/$r")" 'groups: []'
caught "two groups" "2 groups, want one" $r 'groups:' $'groups:\n  - name: other\n    rules: []'
caught "no rule" "no rule" $r "$(<"$good/$r")" 'groups: [{name: g, rules: []}]'
caught "a label on the group" "the group sets labels" $r '    rules:' $'    labels: {team: x}\n    rules:'
caught "an offset on the group" "the group sets query_offset" $r '    rules:' $'    query_offset: 1d\n    rules:'
caught "a recording rule" "made_up_total: a recording rule" $r '    rules:' \
  $'    rules:\n      - {record: made_up_total, expr: vector(1)}'
caught "another label" "MadeUpQueueStuck: a label other than severity: team" \
  $r 'severity: warning' $'severity: warning\n          team: x'
caught "severity info" "MadeUpQueueStuck: severity is info, want warning or critical" $r 'severity: warning' 'severity: info'
caught "no severity" "MadeUpQueueStuck: severity is not set" $r $'        labels:\n          severity: warning\n' ''
caught "no for" "MadeUpQueueStuck: no \"for\"" $r 'for: 10m' 'keep_firing_for: 1m'
caught "for of nothing" "MadeUpDoorOpen: no \"for\"" $r 'for: 5m' 'for: 0s'
caught "no summary" "MadeUpQueueStuck: no summary in the annotations" $r 'summary: Queue stuck' 'title: Queue stuck'
caught "an empty summary" "MadeUpQueueStuck: no summary in the annotations" $r 'summary: Queue stuck' 'summary: ""'
caught "no description" "MadeUpDoorOpen: no description in the annotations" $r 'description: It stays open.' 'text: x'
caught "a colon" "MadeUpQueueStuck: a metric name with a colon" $r "$expr" 'expr: made:up:queue_length > 10'
caught "a name through __name__" "MadeUpQueueStuck: a metric name in quotes or through __name__" \
  $r "$expr" "expr: '{__name__=\"made:up\"} > 10'"
caught "a name in quotes" "MadeUpQueueStuck: a metric name in quotes or through __name__" \
  $r "$expr" "expr: '{\"made:up\"} > 10'"
caught "a name in quotes after a matcher" "MadeUpQueueStuck: a metric name in quotes or through __name__" \
  $r "$expr" "expr: '{x=\"a\", \"made:up\"} > 10'"
# Read as the start of a string, the quote between the backticks would hide the colon.
caught "a colon after a quote in backticks" "MadeUpQueueStuck: a metric name with a colon" \
  $r "$expr" "expr: made_up_queue_length{x=\`\"\`} > 10 or made:up{y=\`\"\`} > 1"
# Read as the end of the string, the escaped quote would hide the colon in the same way.
caught "a colon after an escaped quote" "MadeUpQueueStuck: a metric name with a colon" \
  $r "$expr" 'expr: made_up_queue_length{x!="\""} > 10 or made:up{y="\""} > 1'
for range in 1d 24h 1440m 23h60m 1w 1y; do
  caught "a range of $range" "MadeUpQueueStuck: a range or an offset of a day or more: $range" \
    $r "$expr" "expr: max_over_time(made_up_queue_length[$range]) > 10"
done
caught "a subquery of a day" "a range or an offset of a day or more: 1d" \
  $r "$expr" 'expr: max_over_time((made_up_queue_length > 1)[1d:5m]) > 10'
caught "a subquery step of a day" "a range or an offset of a day or more: 1d" \
  $r "$expr" 'expr: max_over_time((made_up_queue_length > 1)[1h:1d]) > 10'
caught "an offset of a day" "a range or an offset of a day or more: 24h" \
  $r "$expr" 'expr: made_up_queue_length{job!="x"}OFFSET -24h > 10'
caught "an offset as a number" "write the range or offset as a duration: 86400" \
  $r "$expr" 'expr: made_up_queue_length offset 86400 > 10'
for offset in '(1d)' '(24h)' '(7d)' '-(1d)' '(86400)' '(12h*2)' 'step()'; do
  shown=${offset#-}
  caught "an offset of $offset" "write the range or offset as a duration: ${shown%()}" \
    $r "$expr" "expr: made_up_queue_length offset $offset > 10"
done
caught "an offset in brackets with spaces" "write the range or offset as a duration: (" \
  $r "$expr" 'expr: made_up_queue_length offset ( 1d ) > 10'
sum="the ranges and offsets add up to a day or more"
for far in 'max_over_time(made_up_queue_length[23h] offset 1h)' \
  'max_over_time(made_up_queue_length[23h] offset 23h)' \
  'max_over_time(max_over_time(made_up_queue_length[23h])[23h:1h])' \
  'made_up_queue_length offset 12h - made_up_queue_length offset -12h'; do
  caught "too far back: $far" "$sum" $r "$expr" "expr: $far > 10"
done
caught "a fixed time" "MadeUpQueueStuck: a fixed time (@)" $r "$expr" 'expr: made_up_queue_length @ 100 > 10'

# What must not be taken for a mistake: a colon or a long range in a string or a comment, a subquery
# and offsets that add up to less than a day, what may follow an offset, a label named offset, and
# labels that begin with a capital S.
# There is no made_up_other, so the tests still hold.
fresh
plant $r "$expr" "expr: |
          # offset 2d [2d] : don't
          made_up_queue_length > 10 unless on ()
            (max_over_time(made_up_other{zone=\"a:b[2d] @\"}[22h:5m] offset 1h)
            or clamp_min(made_up_other offset 5m, 1)
            or made_up_other offset 5m>10
            or made_up_other offset 5m-made_up_other
            or sum by (offset, job) (made_up_other)
            or made_up_other{Status=\"x\",StatefulSet=\"b\"}
            or label_replace(made_up_other, 'shelf', 'a:b[2d] @', '', ''))"
# The offsets add up to 1h15m, so a quiet test of this rule must ask later than 1h25m.
for time in 30m 25m 29m; do
  plant $q "eval_time: $time," 'eval_time: 2h,'
done
passes "a colon and a range in a string and a comment" "OK: $case_dir: 2 rules" "$case_dir"

# The names.
caught "a name twice" "MadeUpQueueStuck: the name is there twice" $r 'alert: MadeUpDoorOpen' 'alert: MadeUpQueueStuck'
for name in first:NameOfFirstSet second:NameOfSecondSet BlindSpot:NameOfBlindSpot \
  "a target:NameOfTarget" "a target:NameNotThis" "a target:LeftOutToo" "a target:NameLetIn"; do
  caught "the name ${name#*:}" "${name#*:}: the name is used by ${name%%:*}" $r "$alert" "- alert: ${name#*:}"
done

# Names that cannot be read must not pass for names that are free.
fresh
printf 'groups: []\n' >"$repo/.tools/rulesets/second/b.yaml"
check "a rule set without a name" "$repo/scripts/check-rules.sh" "found no alert name in second"
taken NameOfSecondSet >"$repo/.tools/rulesets/second/b.yaml"
printf '#!/usr/bin/env bash\necho "made-up: the set is not the pinned one" >&2\nexit 1\n' >"$repo/rulesets/get.sh"
check "a rule set that does not verify" "$repo/scripts/check-rules.sh" "the set is not the pinned one"
printf '#!/usr/bin/env bash\n' >"$repo/rulesets/get.sh"

# A copy of BlindSpot's file that is not the pinned one is not read: it is downloaded again.
fresh
printf '#!/usr/bin/env bash\necho "made-up: asked to download" >&2\nexit 1\n' >"$repo/scripts/blindspot.sh"
chmod +x "$repo/scripts/blindspot.sh"
blindspot=$repo/.tools/blindspot/rules/blindspot.rules.yml
taken NameOfAnotherCopy >"$blindspot"
check "a copy of BlindSpot's file that was changed" "$repo/scripts/check-rules.sh" "made-up: asked to download"
taken NameOfBlindSpot >"$blindspot"

# The comment above a rule.
comment="MadeUpQueueStuck: no comment directly above it that begins with \"# Written for fault NN.\""
caught "no comment" "$comment" $r "$first" '# Written for the fault 01.'
caught "a comment that does not begin so" "$comment" $r "$first" $'# A queue.\n      # Written for fault 01.'
caught "a blank line under the comment" "$comment" $r "      $alert" $'\n'"      $alert"
# A line of the rule before that begins with # is text of that rule, and no comment.
fresh
plant $r '      # Written for fault 18. The threshold is one open door. The waiting time lets it fall shut.
      # Cannot tell: nothing says that somebody holds the door open on purpose.
' ''
plant $r 'description: Too many wait.' $'description: |\n            d\n            # Written for fault 18. The threshold and the waiting time.'
check "a comment that is text of the rule before" "$repo/scripts/check-rules.sh" \
  "the lines that begin with # above alert: MadeUpDoorOpen are text of the rule before, not a comment"
caught "a fault that there is not" "MadeUpQueueStuck: fault 77 is not in specs/faults" $r "$first" '# Written for fault 77.'
why="MadeUpDoorOpen: the comment gives no reason that names the threshold and the waiting time"
caught "no reason for the threshold" "$why" $r 'The threshold is one open door.' ''
caught "no reason for the waiting time" "$why" $r 'The waiting time lets it fall shut.' ''
caught "two rules for one fault" "two rules for fault 01: MadeUpQueueStuck, MadeUpDoorOpen" \
  $r '# Written for fault 18.' '# Written for fault 01.'

# The five tests.
caught "a missing test" "MadeUpQueueStuck: no test group \"MadeUpQueueStuck: rollout\"" \
  $q '"MadeUpQueueStuck: rollout"' '"MadeUpDoorOpen: rollout2"'
caught "a test twice" "MadeUpDoorOpen: the test group \"MadeUpDoorOpen: healthy\" is there 2 times" \
  $d '"MadeUpDoorOpen: rollout"' '"MadeUpDoorOpen: healthy"'
caught "another name" "the test group \"MadeUpDoorOpen: other\" is not one of the five of a rule" \
  $d '"MadeUpDoorOpen: rollout"' '"MadeUpDoorOpen: other"'
caught "no alert_rule_test for the rule" "MadeUpDoorOpen: the healthy test has no alert_rule_test for MadeUpDoorOpen" \
  $d '{eval_time: 18m, alertname: MadeUpDoorOpen}' '{eval_time: 18m, alertname: MadeUpQueueStuck}'
caught "no input series" "MadeUpDoorOpen: the healthy test has no input_series, so it tests nothing" \
  $d $'input_series:\n      - {series: made_up_door_open, values: "0x20"}' 'input_series: []'
as_asked="(a time counts as the last evaluation at or before it, one each 60s)"
outage="MadeUpQueueStuck: the outage test must expect no alert, and the alert at a later time, at most 10m apart $as_asked"
caught "an outage that never expects silence" "$outage" $q '      - {eval_time: 9m, alertname: MadeUpQueueStuck}' ''
caught "an outage that never expects the alert" "$outage" $q "{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: $queue}" \
  '{eval_time: 10m, alertname: MadeUpQueueStuck}'
caught "silence long before the alert" "$outage" $q "eval_time: 10m," "eval_time: 25m,"
quiet="MadeUpQueueStuck: the healthy test must expect no alert at every time, and ask once later than 10m"
caught "healthy expects the alert" "$quiet" $q '{eval_time: 30m, alertname: MadeUpQueueStuck}' \
  "{eval_time: 30m, alertname: MadeUpQueueStuck, exp_alerts: $queue}"
caught "healthy asks too early" "$quiet" $q 'eval_time: 30m,' 'eval_time: 10m,'
# promtool looks at the last evaluation before the time asked: here the one at 0.
caught "healthy between evaluations" "$quiet ${as_asked/60s/3600s}" $q 'tests:' $'evaluation_interval: 1h\ntests:'
# Without an evaluation_interval, and with one of 0, promtool evaluates each minute: at 10m here.
caught "healthy between evaluations of a minute" "$quiet $as_asked" $q 'eval_time: 30m,' 'eval_time: 10m30s,'
fresh
plant $q 'tests:' $'evaluation_interval: 0\ntests:'
plant $q 'eval_time: 30m,' 'eval_time: 10m30s,'
check "an evaluation_interval of 0 is a minute" "$repo/scripts/check-rules.sh" "$quiet $as_asked"
caught "rollout asks too early" "MadeUpDoorOpen: the rollout test must expect no alert" $d 'eval_time: 16m,' 'eval_time: 5m,'
caught "meant asks too early" "MadeUpQueueStuck: the meant test must expect no alert" $q 'eval_time: 29m,' 'eval_time: 3m,'
repair="MadeUpDoorOpen: the repair test must expect the alert, and no alert at a later time $as_asked"
caught "a repair without the end" "$repair" $d '      - {eval_time: 15m, alertname: MadeUpDoorOpen}' ''
caught "a repair the wrong way round" "$repair" $d 'eval_time: 15m,' 'eval_time: 2m,'
caught "neither meant nor Cannot tell" "MadeUpDoorOpen: no test group \"MadeUpDoorOpen: meant\"" \
  $r '# Cannot tell:' '# We cannot tell:'
bare="MadeUpDoorOpen: no test group \"MadeUpDoorOpen: meant\", and \"# Cannot tell\" needs \": \" and its reason on the same line"
caught "Cannot tell without a reason" "$bare" \
  $r '# Cannot tell: nothing says that somebody holds the door open on purpose.' '# Cannot tell:'
caught "Cannot tell with its reason on the next line" "$bare" \
  $r '# Cannot tell: nothing says' $'# Cannot tell:\n      # nothing says'
# "Cannot tell" stands for the meant test and for no other.
caught "Cannot tell and no outage test" "MadeUpDoorOpen: no test group \"MadeUpDoorOpen: outage\"" \
  $d '"MadeUpDoorOpen: outage"' '"MadeUpDoorOpen: gone"'
caught "both meant and Cannot tell" "MadeUpQueueStuck: has a meant test and \"# Cannot tell\": only one of the two" \
  $r "      $alert" $'      # Cannot tell: a reason.\n'"      $alert"

# What counts as an expected alert, and how far before it the silence may be.
caught "an outage that expects an empty list of alerts" "$outage" $q \
  "{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: $queue}" \
  '{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: []}'
fresh
plant $q 'eval_time: 9m,' 'eval_time: 0m,'
passes "silence exactly the waiting time before the alert" "OK: $case_dir: 2 rules" "$case_dir"

# One time that fits does not excuse another: "no alert" is for every time, and both halves of
# "the alert, and no alert at another time" are looked at.
caught "healthy silent at one time, the alert at another" "$quiet" $q \
  '{eval_time: 30m, alertname: MadeUpQueueStuck}' \
  '{eval_time: 5m, alertname: MadeUpQueueStuck}'$'\n'"      - {eval_time: 30m, alertname: MadeUpQueueStuck, exp_alerts: $queue}"
caught "an outage with the alert at both times" "$outage" $q '{eval_time: 9m, alertname: MadeUpQueueStuck}' \
  "{eval_time: 9m, alertname: MadeUpQueueStuck, exp_alerts: $queue}"
caught "a repair with the alert at both times" "$repair" $d '{eval_time: 15m, alertname: MadeUpDoorOpen}' \
  "{eval_time: 15m, alertname: MadeUpDoorOpen, exp_alerts: $door}"
# promtool asks an entry without eval_time at 0.
fresh
plant $q 'eval_time: 9m, ' ''
passes "silence without an eval_time, before the alert" "OK: $case_dir: 2 rules" "$case_dir"

# A query sees no sample before its offset, so a quiet test must ask later than that too.
late="test must expect no alert at every time, and ask once later than 70m, the waiting time and the offsets"
nested='expr: max_over_time((made_up_queue_length OFFSET 30m)[5m:1m] offset +30m) > 10'
fresh
plant $r "$expr" "$nested"
check "quiet tests that ask before the offsets are over" "$repo/scripts/check-rules.sh" \
  "MadeUpQueueStuck: the healthy $late" "MadeUpQueueStuck: the rollout $late" "MadeUpQueueStuck: the meant $late"
# 70m is not yet later than 70m, and 71m is. The outage moves by the hour as well.
for time in 30m 25m 29m; do
  plant $q "eval_time: $time," 'eval_time: 70m,'
done
check "quiet tests that ask as the offsets end" "$repo/scripts/check-rules.sh" "MadeUpQueueStuck: the healthy $late"
fresh
plant $r "$expr" "$nested"
for time in 30m:71m 25m:71m 29m:71m 9m:69m 10m:70m 12m:72m 20m:80m; do
  plant $q "eval_time: ${time%:*}," "eval_time: ${time#*:},"
done
for values in '50x30:50x90' '60x15 3x15:60x15 3x75'; do
  plant $q "\"${values%:*}\"" "\"${values#*:}\""
done
passes "tests that ask after the offsets" "OK: $case_dir: 2 rules" "$case_dir"
# A negative offset looks ahead and hides nothing.
fresh
plant $r "$expr" "expr: made_up_queue_length > 10 unless on () made_up_other offset -1h"
passes "a negative offset" "OK: $case_dir: 2 rules" "$case_dir"

# absent() fires without a sample, so its outage needs none. Every other test does.
fresh
plant $r 'expr: made_up_door_open == 1' 'expr: absent(made_up_door_open)'
plant $d $'input_series:\n      - {series: made_up_door_open, values: "1x20"}' 'input_series: []'
plant $d '"1x10 0x10"' '"_x10 0x10"'
passes "an outage without input_series, of an absent() rule" "OK: $case_dir: 2 rules" "$case_dir"
caught "a rollout without input_series" "MadeUpDoorOpen: the rollout test has no input_series, so it tests nothing" \
  $d $'input_series:\n      - {series: made_up_door_open, values: "0x3 1x3 0x14"}' 'input_series: []'

# Series that the rule never sees: under another name, or too far apart to be seen.
unread="MadeUpDoorOpen: the healthy test has a series that the rule does not read:"
healthy_door='{series: made_up_door_open, values: "0x20"}'
caught "a misspelt series" "$unread made_up_door_opne" $d "$healthy_door" '{series: made_up_door_opne, values: "0x20"}'
caught "a part of the name" "$unread made_up_door" $d "$healthy_door" '{series: made_up_door, values: "0x20"}'
caught "a series without a plain name" "$unread {__name__=" \
  $d "$healthy_door" "{series: '{__name__=\"made_up_door_open\"}', values: \"0x20\"}"
for word in in_a_string in_a_comment in_a_matcher; do
  fresh
  plant $r 'expr: made_up_door_open == 1' \
    'expr: |
          label_replace(made_up_door_open{in_a_matcher!="x"}, "to", "in_a_string", "", "") == 1 # in_a_comment'
  plant $d "$healthy_door" "{series: $word, values: \"0x20\"}"
  check "a series named after a word $word" "$repo/scripts/check-rules.sh" "$unread $word"
done
fresh
plant $d "$healthy_door" "{series: 'made_up_door_open{door=\"a\"}', values: \"0x20\"}"
passes "a series with labels" "OK: $case_dir: 2 rules" "$case_dir"

# Each series counts, also beside one that the rule reads.
caught "a misspelt series beside a right one" "$unread made_up_door_opne" \
  $d "$healthy_door" "$healthy_door"$'\n      - {series: made_up_door_opne, values: "0x20"}'
meant_queue='{series: made_up_queue_length, values: "0x30"}'
caught "a meant state with a series that is not read" \
  "MadeUpQueueStuck: the meant test has a series that the rule does not read: made_up_other" \
  $q "$meant_queue" "$meant_queue"$'\n      - {series: made_up_other, values: "0x30"}'
# A rollout is one of another object than the rule may read. So there one series that is read is
# enough, and the others can show the rollout.
rolling='{series: made_up_queue_length, values: "2x5 30x5 2x20"}'
updated='{series: kube_deployment_status_replicas_updated, values: "3x5 0 1 2 3x20"}'
fresh
plant $q "$rolling" $'{series: made_up_queue_length, values: "1x30"}\n      - '"$updated"
passes "a rollout beside the healthy values of the rule" "OK: $case_dir: 2 rules" "$case_dir"
caught "a rollout with no series that is read" \
  "MadeUpQueueStuck: the rollout test has a series that the rule does not read: kube_deployment" \
  $q "$rolling" "$updated"

apart="MadeUpDoorOpen: the healthy test has its samples more than 5m apart, so the rule may not see them"
spaced=$'"MadeUpDoorOpen: healthy"\n    interval: 1m'
caught "an interval over 5m" "$apart" $d "$spaced" "${spaced/1m/6m}"
# Without an interval of its own, a group has a sample at each evaluation.
fresh
plant $d "$spaced" '"MadeUpDoorOpen: healthy"'
passes "a group without an interval" "OK: $case_dir: 2 rules" "$case_dir"
plant $d 'tests:' $'evaluation_interval: 6m\ntests:'
check "no interval and evaluations 6m apart" "$repo/scripts/check-rules.sh" "$apart"
fresh
plant $d "$spaced" "${spaced/1m/5m}"
passes "an interval of 5m" "OK: $case_dir: 2 rules" "$case_dir"

# A copy of the healthy test is no other scene.
copy="test has the same input_series as the healthy test"
caught "a rollout that is the healthy test again" "MadeUpQueueStuck: the rollout $copy" $q '"2x5 30x5 2x20"' '"1x30"'
caught "a meant state that is the healthy test again" "MadeUpQueueStuck: the meant $copy" $q '"0x30"' '"1x30"'
caught "a meant state that is the rollout test again" \
  "MadeUpQueueStuck: the meant test has the same input_series as the rollout test" $q '"0x30"' '"2x5 30x5 2x20"'

# A time that cannot be read is named, with its test.
long="MadeUpDoorOpen: the healthy test: not a duration:"
for time in 90 1.5h; do
  caught "an eval_time of $time" "$long $time" $d 'eval_time: 18m,' "eval_time: $time,"
done
caught "an interval of 90" "$long 90" $d "$spaced" "${spaced/1m/90}"
caught "an evaluation_interval of 60" "$long 60" $d 'tests:' $'evaluation_interval: 60\ntests:'

# A test file that promtool accepts but that tests nothing: it loads no rule, or it has no test.
for nothing in $'rule_files: [../other.yaml]\ntests: [{interval: 1m}]' 'rule_files: [../missing-alerts.yaml]'; do
  fresh
  echo "$nothing" >"$case_dir/tests/empty.yaml"
  "$root/.tools/bin/promtool" test rules "$case_dir/tests/empty.yaml" >/dev/null 2>&1 ||
    report "promtool accepts a test file that tests nothing" 1 "$nothing"
  check "a test file that tests nothing" "$repo/scripts/check-rules.sh" \
    "tests/empty.yaml must have tests, and rule_files: [../missing-alerts.yaml]"
done

caught "a second rule file" "$q must have tests, and rule_files: [../missing-alerts.yaml]" \
  $q 'rule_files: [../missing-alerts.yaml]' 'rule_files: [../missing-alerts.yaml, ../other.yaml]'

# A test file that jq cannot read: promtool says what is wrong with it. If promtool says nothing, the
# check fails all the same.
fresh
plant $q '{series: made_up_queue_length, values: "50x30"}' '{serie: made_up_queue_length, values: "50x30"}'
check "serie for series" "$repo/scripts/check-rules.sh" \
  "promtool test rules failed on tests/queue.yaml" "field serie not found"
fresh
plant $d "$healthy_door" "$healthy_door"$'\n      - {}'
"$root/.tools/bin/promtool" test rules "$case_dir/tests/door.yaml" >/dev/null 2>&1 ||
  report "promtool accepts an input series that is empty" 1 "{}"
check "a test that only jq cannot read" "$repo/scripts/check-rules.sh" "jq cannot read the rules and their tests"

# promtool runs the tests: an expectation that does not hold. Last of the made-up ones, as it comes
# after every other check.
caught "a test that fails" "promtool test rules failed on tests/door.yaml" \
  $d "{eval_time: 6m, alertname: MadeUpDoorOpen, exp_alerts: $door}" \
  "{eval_time: 6m, alertname: MadeUpDoorOpen, exp_alerts: ${door/Door open/Door shut}}"

caught "a test that fails in the second file" "promtool test rules failed on tests/queue.yaml" \
  $q "{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: $queue}" \
  "{eval_time: 10m, alertname: MadeUpQueueStuck, exp_alerts: ${queue/Queue stuck/Queue free}}"

# The real repository: its rule sets, its BlindSpot file and its faults, read while this runs, so
# that no name of them is written here.
real=$root/scripts/check-rules.sh
read -r one two <<<"$(cd "$root/specs/faults" && echo [0-9]*.yaml | tr ' ' '\n' | sed -n 's/\.yaml$//; 1,2p' | tr '\n' ' ')"
fresh
plant $r "$first" "# Written for fault $one."
plant $r '# Written for fault 18.' "# Written for fault $two."
out=$("$real" "$case_dir" 2>&1) || report "the good folder in the real repository" $? "$out"
# name_in <file>...: the first alert name in them.
name_in() { "$root/.tools/bin/yq" -N '.groups[].rules[].alert // ""' "$@" | awk 'NF && !n++'; }
a=$(name_in "$root"/.tools/rulesets/stack-defaults/*.yaml)
b=$(name_in "$root"/.tools/rulesets/awesome/*.yaml)
plant $r "$alert" "- alert: $a"
plant $r 'alert: MadeUpDoorOpen' "alert: $b"
check "real names of both sets" "$real" "$a: the name is used by stack-defaults" "$b: the name is used by awesome"
c=$(name_in "$root/.tools/blindspot/rules/blindspot.rules.yml")
e=$(sed -n 's/.*[{ ]alertname="\([A-Za-z0-9_]*\)".*/\1/p' "$root"/specs/faults/*.yaml | awk '!n++')
plant $r "- alert: $a" "- alert: $c"
plant $r "alert: $b" "alert: $e"
check "a real name of BlindSpot and of a target" "$real" "$c: the name is used by" "BlindSpot" "$e: the name is used by"

((!failed)) || exit 1
ok=1
echo "OK: check-rules.sh"
