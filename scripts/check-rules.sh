#!/usr/bin/env bash
# The check that every rule of ours must pass. Usage: check-rules.sh [FOLDER], default rules/.
# It is on main before the first rule is written, and does not change while the rules are written.
# If it were wrong, a rule could look tested, or could take the name of another alert and be scored
# as that one. A path is from the repository root, or absolute.
# It reads the folder, both rule sets, BlindSpot's rule file and the faults in specs/faults/.
#
# Each rule has five tests: test groups of promtool named "AlertName: kind", one for each scene: the
# outage, a healthy cluster, a rollout, the repair, and a state that looks the same and is meant
# ("meant"). A comment "# Cannot tell: why" above a rule stands for the test "meant". What each test
# must hold is in five() below.
set -euo pipefail
cd "$(dirname "$0")/.."

folder=${1:-rules}
if (($# == 0)) && [[ ! -e $folder ]]; then
  echo "OK: no folder rules/, so there is no rule to check"
  exit 0
fi
fail() {
  echo "FAIL: $folder: $1" >&2
  exit 1
}
[[ -d $folder ]] || fail "not a folder"
rules=$folder/missing-alerts.yaml
[[ -f $rules ]] || fail "no missing-alerts.yaml"
# "make score" reads the folder without its subfolders, and nothing else may hide beside the rules.
extra=$(cd "$folder" && find . -mindepth 1 ! \( -type f -path ./missing-alerts.yaml \) \
  ! \( -type d -path ./tests \) ! \( -type f -path './tests/*.yaml' ! -path './tests/*/*' ! -path './tests/.*' \))
[[ -z $extra ]] || fail "it may hold only missing-alerts.yaml and tests/*.yaml, not:"$'\n'"$extra"

scripts/get-tools.sh promtool yq jq
PATH=$PWD/.tools/bin:$PATH

# json <file>: its one YAML document. promtool reads the first only, so a second one, with tests in
# it, would be counted here and never run. yq does not read a merge key or a tag as promtool does, so
# it could show this script another rule than the one that runs. Our files need neither.
# Left to its default, yq takes "---" and comments at the top for a header, and passes over an empty
# first document, which is the one promtool reads.
json() {
  local out odd
  out=$(yq --header-preprocess=false -o=json -I=0 . "$1") || fail "yq cannot read ${1#"$folder"/}"
  [[ $(jq -s length <<<"$out") == 1 ]] || fail "${1#"$folder"/} holds $(jq -s length <<<"$out") YAML documents, want one"
  odd=$(yq '[... | select(anchor != "" or tag == "!!merge" or tag == "!"
      or style == "tagged" or style == "<unknown>") | line] | unique | join(", ")' "$1") ||
    fail "yq cannot read ${1#"$folder"/}"
  [[ -z $odd ]] || fail "${1#"$folder"/} has an anchor, an alias, a merge key or a tag (line $odd): write it out"
  echo "$out"
}

out=$(promtool check rules "$rules" 2>&1) || fail "promtool check rules failed:"$'\n'"$out"
rule_file=$(json "$rules")

tests=()
all_tests=
for file in "$folder"/tests/*.yaml; do
  [[ -f $file ]] || continue
  test_file=$(json "$file")
  # Any other rule file, or none, and a test that expects no alert passes without the rule.
  jq -e '.rule_files == ["../missing-alerts.yaml"] and (.tests | length) > 0' <<<"$test_file" >/dev/null ||
    fail "${file#"$folder"/} must have tests, and rule_files: [../missing-alerts.yaml]"
  tests+=("$file")
  all_tests+=$test_file$'\n'
done

# The comment lines directly above each rule, as one string for each rule. Such a line may be text of
# the rule before. It is a comment if the file reads the same without it.
comments=$(for line in $(yq '.groups[].rules[] | line' "$rules"); do
  block=$(head -n $((line - 1)) "$rules" |
    awk '/^[ \t]*#/ { sub(/^[ \t]*/, ""); block = block $0 "\n"; next } { block = "" } END { printf "%s", block }')
  if [[ -n $block ]]; then
    above="$((line - $(wc -l <<<"$block"))),$((line - 1))"
    [[ $(sed "${above}d" "$rules" | yq -o=json -I=0 .) == "$rule_file" ]] ||
      fail "the lines that begin with # above $(sed -n "${line}s/^[ -]*//p" "$rules") are text of the rule before, not a comment"
  fi
  jq -Rs . <<<"$block"
done)

# The alert names that are taken, by who has them. An empty list means that nothing was read.
# bash drops "set -e" inside $(...), so every step there ends the script itself.
# names <who> <file>...
names() {
  local who=$1 found
  shift
  found=$(yq -N '.groups[].rules[].alert // ""' "$@") || fail "cannot read the alert names of $who"
  [[ -n $found ]] || fail "found no alert name in $who"
  jq -Rn --arg who "$who" 'inputs | select(. != "") | {who: $who, name: .}' <<<"$found"
}
sets=$(awk -F'\t' '!/^#/ {print $1}' specs/rulesets.tsv | sort -u)
[[ -n $sets ]] || fail "no rule set in specs/rulesets.tsv"
taken=$(
  for set in $sets; do
    rulesets/get.sh "$set" >/dev/null || exit 1
    names "$set" ".tools/rulesets/$set"/*.yaml || exit 1
  done
  # BlindSpot's rule file, at the commit and sha256 that "make blindspot" checks. Downloaded once.
  copy=.tools/blindspot/rules/blindspot.rules.yml
  pin=$(awk -F'\t' '$3 == "rules/blindspot.rules.yml" {print $4}' specs/blindspot.tsv)
  [[ -f $copy && $(shasum -a 256 "$copy" | awk '{print $1}') == "$pin" ]] ||
    scripts/blindspot.sh --keep .tools/blindspot >/dev/null || exit 1
  names BlindSpot "$copy"
)
# Every alertname matcher of the 18 faults that were there when our rules were written, as
# [operator, value]. Later faults, the six of milestone 4 among them, are picked by somebody who
# knows no name of ours. A target of theirs may fit one by a pattern, when neither may change.
selectors=$(yq -o=json -I=0 . specs/faults/0[1-9].yaml specs/faults/1[0-8].yaml |
  jq -s '[.. | strings | scan("alertname *(=~|!~|!=|=) *\"([^\"]*)\"")]')
faults=$(cd specs/faults && printf '%s\n' *.yaml | jq -Rn '[inputs | rtrimstr(".yaml")]')

# run_tests: promtool runs each test file, and says what is wrong with it.
run_tests() {
  local file out
  for file in ${tests[@]+"${tests[@]}"}; do
    out=$(promtool test rules "$file" 2>&1) || fail "promtool test rules failed on ${file#"$folder"/}:"$'\n'"$out"
  done
}

# Through files, not arguments: Linux refuses an argument over 128 KiB.
wrong=$(jq -rn --slurpfile file <(echo "$rule_file") --slurpfile tests <(echo "$all_tests") \
  --slurpfile comments <(echo "$comments") --slurpfile taken <(echo "$taken") \
  --slurpfile selectors <(echo "$selectors") --slurpfile faults <(echo "$faults") '
  # The seconds of a duration such as 1h30m, or null.
  def seconds:
    tostring
    | if . == "0" then 0
      elif test("^([0-9]+(ms|y|w|d|h|m|s))+$") then
        [scan("([0-9]+)(ms|y|w|d|h|m|s)")
          | (.[0] | tonumber) * {ms: 0.001, s: 1, m: 60, h: 3600, d: 86400, w: 604800, y: 31536000}[.[1]]] | add
      else null end;

  # A query with each string as "" and each comment as a space, so that a colon, a bracket or a word
  # in them says nothing. The quotes stay, as no name can begin with one.
  def unquoted:
    gsub("(?<s>\"(\\\\.|[^\"\\\\])*\"|\u0027(\\\\.|[^\u0027\\\\])*\u0027|`[^`]*`)|#[^\n]*"; if .s then "\"\"" else " " end);

  # What is wrong with the query.
  def query:
    unquoted
    | (select(test("__name__") or any(scan("\\{[^{}]*\\}"); test("[{,]\\s*\"")))
        | "a metric name in quotes or through __name__: write it plainly, so that a colon is seen"),
      (gsub("\\{[^{}]*\\}"; "{}")
        | (select(gsub("\\[[^\\]]*\\]"; "") | test(":"))
            | "a metric name with a colon, which is a recording rule of somebody else"),
          (select(test("@")) | "a fixed time (@), which can be any age"),
          # Each [range] or [range:step], and what follows each word "offset". Before a "," or ")"
          # that word is a label name in a list. Else a duration must follow it, not "(1d)".
          (([scan("\\[([^\\]]*)\\]")[0] | split(":") | map(gsub("\\s"; ""))]) as $brackets
            | [scan("(?i:\\boffset\\b)(?!\\s*[,)])\\s*[-+]?\\s*([0-9A-Za-z_.]+|\\S*)")[0]] as $offsets
            | (($brackets[][] | select(. != "")), $offsets[]
                | . as $text | seconds
                | if . == null then "write the range or offset as a duration: \($text)"
                  elif . >= 86400 then "a range or an offset of a day or more: \($text)"
                  else empty end),
              # All added up, the steps aside. Nested ones read that far back. Two selectors side by
              # side do not, but no rule about a young cluster needs so much.
              ([($brackets[][0]), $offsets[] | seconds // 0] | add // 0 | select(. >= 86400)
                | "the ranges and offsets add up to a day or more")));

  # What is wrong with one rule and the comment above it.
  def rule($comment):
    if .record then "a recording rule"
    else
      ((.labels // {} | keys[] | select(. != "severity")) | "a label other than severity: \(.)"),
      (.labels.severity | select(. != "warning" and . != "critical")
        | "severity is \(. // "not set"), want warning or critical"),
      (select((.for // "0" | seconds) == 0) | "no \"for\""),
      (("summary", "description") as $key | select((.annotations[$key] // "") == "")
        | "no \($key) in the annotations"),
      (.expr | query),
      (.alert as $name
        | ([$taken[] | select(.name == $name) | .who]
            + [$selectors[0][] | . as [$op, $value]
                | select(if $op == "=" or $op == "!=" then $name == $value
                         else $name | test("^(?:" + $value + ")$") end)
                | "a target"])
        | select(length > 0) | "the name is used by \(unique | join(", "))"),
      ($comment
        | if test("^# Written for fault [0-9]+\\.") | not then
            "no comment directly above it that begins with \"# Written for fault NN.\""
          else
            (capture("fault (?<fault>[0-9]+)").fault | select(IN($faults[0][]) | not)
              | "fault \(.) is not in specs/faults"),
            (sub("^[^.]*\\."; "") | gsub("\\s*\n#?\\s*"; " ")
              | select((test("threshold"; "i") and test("waiting time"; "i")) | not)
              | "the comment gives no reason that names the threshold and the waiting time")
          end)
    end;

  def kinds: ["outage", "healthy", "rollout", "repair", "meant"];

  # What is wrong with the test group of one kind. A series must be one that the query reads, often
  # enough to be seen: else a quiet test is quiet for that reason alone. A rollout changes other objects
  # than a rule may read, so there one series that is read is enough. An outage may have no series, as
  # absent() fires without one. $others holds the series of the tests that this one must not copy.
  # $asked holds the times asked, in seconds, and whether an alert is expected then. promtool looks at
  # the last evaluation before a time.
  def five($rule; $kind; $others):
    "the \($kind) test" as $group
    | $rule.alert as $name
    | ($rule.for // "0" | seconds) as $for
    # The query sees no sample before its offset. Added up, as in query(). A negative one hides nothing.
    | ([$rule.expr | tostring | unquoted | scan("(?i:\\boffset\\b)\\s*\\+?\\s*([0-9a-z]+)")[0] | seconds // 0]
        | add // 0) as $offset
    | ([.every, (.interval // empty), (.alert_rule_test[]?.eval_time // empty)] | map(select(seconds == null))) as $bad
    | if $bad != [] then "\($group): not a duration: \($bad[0])"
      else
        # promtool takes 0 as a minute. A group without an interval has a sample at each evaluation.
        (.every | seconds | if . == 0 then 60 else . end) as $every
        | (.interval // 0 | seconds | if . == 0 then $every else . end) as $apart
        | [.alert_rule_test[]? | select(.alertname == $name)
            | {t: (((.eval_time // 0 | seconds) / $every | floor) * $every), fires: ((.exp_alerts // []) | length > 0)}]
            as $asked
        # The words of the query, without its label matchers.
        | [$rule.expr | tostring | unquoted | gsub("\\{[^{}]*\\}"; " ") | scan("[A-Za-z_][A-Za-z0-9_]*")] as $read
        | [.input_series[]?.series | (capture("^\\s*(?<name>[A-Za-z_][A-Za-z0-9_]*)").name // .)
            | select(IN($read[]) | not)] as $unread
        | (.input_series // []) as $series
        | ([$others[] | select(.series == $series) | .kind] | first) as $copied
        | "(a time counts as the last evaluation at or before it, one each \($every)s)" as $as_asked
        | if $asked == [] then "\($group) has no alert_rule_test for \($name)"
          elif $series == [] and $kind != "outage" then "\($group) has no input_series, so it tests nothing"
          elif $unread != [] and ($kind != "rollout" or ($unread | length) == ($series | length)) then
            "\($group) has a series that the rule does not read: \($unread[0])"
          # promtool, like Prometheus, does not see a sample that is 5 minutes old.
          elif $apart > 300 then "\($group) has its samples more than 5m apart, so the rule may not see them"
          elif $copied then "\($group) has the same input_series as the \($copied) test"
          elif $kind == "outage" then
            select(any($asked[] | select(.fires); .t as $t
                | any($asked[]; (.fires | not) and .t < $t and $t - .t <= $for)) | not)
            | "\($group) must expect no alert, and the alert at a later time, at most \($for / 60)m apart \($as_asked)"
          elif $kind == "repair" then
            select(any($asked[] | select(.fires); .t as $t | any($asked[]; (.fires | not) and .t > $t)) | not)
            | "\($group) must expect the alert, and no alert at a later time \($as_asked)"
          else
            select(any($asked[]; .fires) or (any($asked[]; .t > $for + $offset) | not))
            | "\($group) must expect no alert at every time, and ask once later than \(($for + $offset) / 60)m"
              + (if $offset > 0 then ", the waiting time and the offsets" else "" end) + " \($as_asked)"
          end
      end;

  [$tests[] | (.evaluation_interval // "1m") as $every | .tests[] | .every = $every] as $groups
  | ($file[0].groups // []) as $all
  | [$all[] | .rules[]?] as $rules
  | [$rules, $comments] | transpose as $pairs
  | ($all | length | select(. != 1) | "\(.) groups, want one"),
    ($all[] | keys[] | select(. != "name" and . != "rules")
      | "the group sets \(.): it may set only name and rules"),
    (select($rules == []) | "no rule"),
    ($pairs[] | . as [$rule, $comment] | ($rule.alert // $rule.record) as $name
      | $rule | rule($comment) | "\($name): \(.)"),
    ([$rules[] | .alert | strings] | group_by(.)[] | select(length > 1) | "\(.[0]): the name is there twice"),
    ([$pairs[] | {name: .[0].alert, fault: (.[1] | capture("^# Written for fault (?<fault>[0-9]+)\\.").fault)}]
      | group_by(.fault)[] | select(length > 1)
      | "two rules for fault \(.[0].fault): \([.[].name] | join(", "))"),
    ($pairs[] | . as [$rule, $comment] | $rule.alert | strings | . as $name
      | ($comment | test("(^|\n)# Cannot tell: *[^ \n]")) as $cannot
      | kinds[] as $kind
      | [$groups[] | select(.name == "\($name): \($kind)")] as $found
      | [{rollout: ["healthy"], meant: ["healthy", "rollout"]}[$kind][]? as $other
          | $groups[] | select(.name == "\($name): \($other)") | {kind: $other, series: (.input_series // [])}] as $others
      | (if $kind == "meant" and $cannot then
           select($found != []) | "has a meant test and \"# Cannot tell\": only one of the two"
         elif $found == [] then
           "no test group \"\($name): \($kind)\""
           + if $kind == "meant" and ($comment | test("(^|\n)# Cannot tell")) then
               ", and \"# Cannot tell\" needs \": \" and its reason on the same line"
             else "" end
         elif ($found | length) > 1 then "the test group \"\($name): \($kind)\" is there \($found | length) times"
         else $found[0] | five($rule; $kind; $others)
         end)
      | "\($name): \(.)"),
    ([$rules[] | .alert | strings | . as $name | kinds[] | "\($name): \(.)"] as $known
      | $groups[] | .name | select(IN($known[]) | not)
      | "the test group \"\(.)\" is not one of the five of a rule")
') || {
  # jq stops at a test file of another shape, such as "serie" for "series", and names no file.
  run_tests
  fail "jq cannot read the rules and their tests (its message is above), though promtool can"
}
[[ -z $wrong ]] || fail "the rules are not right:"$'\n'"$wrong"

run_tests
echo "OK: $folder: $(jq '.groups[0].rules | length' <<<"$rule_file") rules"
