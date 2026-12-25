#!/usr/bin/env bash
# specs/refusals.tsv gives each reason of the recorder a kind. The kind decides whether an outage of
# milestone 4 is withdrawn, so each reason must fit exactly one line, and each line exactly one reason.
# The reasons are read out of the Go source, so that a new one without a line of its own fails here,
# and so does one written in a way that cannot be read. It reads text: it sees the ways of writing that
# it looks for, not every way that Go has. Then mistakes are planted in copies, and each must be caught.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

die() { echo "FAIL: $*" >&2; exit 1; }
# A Go string on one line. The first group is what stands between the quotes.
string='"(([^"\\]|\\.)*)"'
# The kind of some reasons, written by hand. A line of the table has the kind outage, machine or - exactly
# if it fits one of these texts of that kind. So a line with the wrong kind fails, whichever way it went.
known='outage	the after check of fault "02" says works, want broken
outage	faults/02.yaml has no check
outage	no check after the injection says broken
outage	the first broken answer came 16m0s after inject_end, more than the 15m0s of fault "02"
outage	the injection took 4m0s, more than the 3m0s of fault "02"
outage	the run stopped early: the injection ended with status 1: x
outage	the run stopped early: the fault did not take effect: no answer was broken
machine	the run stopped early: etcd was slow before the injection, so nothing was broken: 99% of its commits took up to 192.5ms in the last 5 minutes, limit 50ms
machine	the run stopped early: etcd'\''s commit time before the injection is not known, so nothing was broken
-	trial run: never scored'

# code <folder>: what is in its Go files, without the tests.
code() { find "$1" -name '*.go' ! -name '*_test.go' -exec cat {} +; }

# listed <name>: the pattern of an assignment to a list of variables with name in it, as in "a, b = x, y".
listed() { printf '%s' "(\b$1(\[.*\])? *,|, *([A-Za-z0-9_]+\.)*$1\b)[^()\"=!<>]*=([^=]|\$)"; }

# added <tree>: the text of every call of add in internal/proof. All reasons of a run go through it:
# found starts empty, add alone puts into it, and Problems returns nothing else.
added() {
  local source texts body
  source=$(code "$1/internal/proof")
  texts=$(grep -oE "\.add\(${string}[,)]" <<<"$source" | sed -E 's/^\.add\("//; s/"[,)]$//')
  (($(wc -l <<<"$texts") == $(grep -oE '\.add\(' <<<"$source" | wc -l))) || die "a call of add has a text that cannot be read"
  # Handed to another name, as in "add := p.add", its calls would not be seen.
  ! grep -qE '\.add([^(A-Za-z0-9_]|$)' <<<"$source" || die "add is used other than in a call"
  (($(grep -oE 'append\((p\.)?found,' <<<"$source" | wc -l) == 1)) || die "a reason is added without add"
  (($(grep -cE 'found(\[.*\])? *(:|\+?=([^=]|$))' <<<"$source") == 2)) || die "found is not set by add alone"
  ! grep -qE "$(listed found)" <<<"$source" || die "found is not set by add alone: it is set in a list"
  grep -qF '&problems{found: []string{}}' <<<"$source" || die "found is not set by add alone: it does not start empty"
  grep -qF 'p.found = append(p.found, fmt.Sprintf(format, args...))' <<<"$source" ||
    die "found is not set by add alone: add changes its text"
  body=$(sed -n '/^func Problems(/,/^}/p' <<<"$source")
  grep -qw 'return p\.found' <<<"$body" || die "proof.Problems returns something other than what add collected"
  ! grep -w return <<<"$body" | grep -vE '^[[:space:]]*return p\.found$' >/dev/null ||
    die "proof.Problems returns something other than what add collected"
  echo "$texts"
}

# handed_on <tree>: internal/record writes the reasons into ID.json as proof.Problems gave them.
handed_on() {
  local source
  source=$(code "$1/internal/record")
  grep -qE '[[:space:]]problems := proof\.Problems\(read, r\.Limits\)$' <<<"$source" ||
    die "internal/record no longer takes its reasons from proof.Problems"
  grep -qF 'Problems: problems,' <<<"$source" || die "internal/record no longer writes those reasons"
  # The "problems" of waitHealthy are those of the bed, not of the run. That one line is left out.
  ! grep -vE '^[[:space:]]*problems, err := r\.bed\.Healthy\(ctx\)$' <<<"$source" |
    grep -E "append\([^,()]*[Pp]roblems\b|[Pp]roblems(\[.*\])? *\+?=([^=]|$)|$(listed '[Pp]roblems')" >/dev/null ||
    die "internal/record changes the reasons of proof.Problems"
  (($(grep -oF 'Problems:' <<<"$source" | wc -l) == 1)) || die "internal/record writes Problems in more than one place"
}

# stopped <tree>: every text that internal/record gives for stopping a run early. It is written in
# place, or it is in "reason", which starts with a string or with the string first put into "found".
stopped() {
  local source found line value in_place from_reason
  source=$(code "$1/internal/record")
  in_place=$(grep -oE "StoppedEarly = fmt\.Sprintf\($string," <<<"$source" | sed -E 's/^[^"]*"//; s/",$//')
  from_reason=$(grep -cE 'StoppedEarly = reason$' <<<"$source")
  (($(grep -cE "StoppedEarly *(\+?=([^=]|$)|:)|$(listed StoppedEarly)" <<<"$source") == $(wc -l <<<"$in_place") + from_reason)) ||
    die "StoppedEarly is set to a text that cannot be read"
  echo "$in_place"
  found=$(grep -E "found := $string$" <<<"$source" | sed -E 's/^[^"]*"//; s/"$//')
  while read -r line; do
    value=${line#*= }
    if [[ $value == '""' ]]; then
      continue
    elif [[ $value =~ ^found\ \+\ $string$ ]]; then
      echo "$found${BASH_REMATCH[1]}"
    elif [[ $value =~ ^$string(\ \+\ found)?$ ]]; then
      echo "${BASH_REMATCH[1]}"
    else
      die "a reason has a text that cannot be read: $line"
    fi
  done < <(grep -E "\breason *([:+]?=([^=]|$))|$(listed reason)" <<<"$source")
}

# check <tree>: does its specs/refusals.tsv fit the reasons of its source?
check() {
  local proof record wrong
  # This one reason of internal/proof passes on why internal/record stopped the run.
  local passed_on='the run stopped early: %s'
  proof=$(added "$1") || exit 1
  record=$(stopped "$1") || exit 1
  (handed_on "$1") || exit 1
  # Once only: every call with this text is left out below, so a second one would need no line.
  (($(grep -cxF "$passed_on" <<<"$proof") == 1)) || die "internal/proof must say \"$passed_on\" exactly once"
  # Something is put in for each %, as the recorder would.
  { grep -vxF "$passed_on" <<<"$proof"
    while read -r line; do echo "${passed_on%\%s}$line"; done <<<"$record"
  } | sed -E 's/%q/"x"/g; s/%[sv]/x/g; s/%d/1/g' >"$tmp/reasons"
  # jq's test is what reads the patterns. In it, ^ must be the start of the whole text: a later line
  # of a text, such as the output of an injection, may not decide the kind.
  # shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
  wrong=$("$jq" -rn --rawfile table "$1/specs/refusals.tsv" --rawfile reasons "$tmp/reasons" --arg known "$known" '
    def lines: rtrimstr("\n") / "\n";
    ($known | lines | map(. / "\t")) as $known |
    ($table | lines) as $table | ($reasons | lines) as $reasons
    | ($table[1:] | map(. / "\t")) as $all | ($all | map(select(length == 2))) as $rows
    | (select($table[0] != "kind\treason") | "the header is not kind, tab, reason"),
      ($all[] | select(length != 2 or (.[0] | IN("outage", "machine", "other", "-") | not)) | "not a kind and a reason: \(.)"),
      ($reasons[] as $r | [$rows[] | select(.[1] as $p | $r | test($p))]
        | select(length != 1) | "\(length) lines for the reason: \($r)"),
      ($rows[] | .[1] as $p | [$reasons[] | select(test($p))] | length | select(. != 1)
        | "\(if . == 0 then "no reason" else "\(.) reasons" end) for the line: \($p)"),
      ($rows[] | .[1] as $p | select(any($reasons[]; "x\n" + . | test($p))) | "not tied to the start of the text: \($p)"),
      ($known[] as [$kind, $text] | [$rows[] | select(.[1] as $p | $text | test($p)) | .[0]]
        | select(. != [$kind]) | "want the kind \($kind), got \(.), for: \($text)"),
      ($rows[] | select(.[0] != "other") | . as [$kind, $p] | select(any($known[]; .[0] == $kind and (.[1] | test($p))) | not)
        | "no known text of the kind \($kind) fits the line: \($p)")') || die "jq could not read specs/refusals.tsv"
  [[ -z $wrong ]] || die "specs/refusals.tsv:"$'\n'"$wrong"
}

check "$root"
count=$(wc -l <"$tmp/reasons" | tr -d ' ')

# planted <what the check must say> <file> <command>: the command rewrites the file, in a copy.
planted() {
  local want=$1 file=$2 out
  shift 2
  rm -rf "$tmp/copy"
  mkdir -p "$tmp/copy/internal" "$tmp/copy/specs"
  cp -R "$root/internal/proof" "$root/internal/record" "$tmp/copy/internal/"
  cp "$root/specs/refusals.tsv" "$tmp/copy/specs/"
  "$@" <"$root/$file" >"$tmp/copy/$file"
  ! cmp -s "$root/$file" "$tmp/copy/$file" || die "nothing was planted for: $want"
  ! out=$(check "$tmp/copy" 2>&1) || die "a planted mistake passed: $want"
  [[ $out == *"$want"* ]] || die "want \"$want\", got: $out"
}
also() { cat && printf '%b\n' "$1"; }

proof=internal/proof/proof.go run=internal/record/run.go start=internal/record/start.go table=specs/refusals.tsv
planted '0 lines for the reason: a new reason' $proof also 'p.add("a new reason")'
planted 'a call of add has a text' $proof also 'p.add(why)'
planted 'add is used other than in a call' $proof also 'add := p.add'
planted 'added without add' $proof also 'p.found = append(p.found, why)'
planted 'added without add' $proof sed 's/return p\.found$/return append(p.found, "the disk was full")/'
planted 'returns something other' $proof sed 's/return p\.found$/return append([]string{"the disk was full"}, p.found...)/'
planted 'returns something other' $proof sed 's/p\.kindOfRun(m, l)$/if m.ID == "" { return []string{"no id"} }; &/'
planted 'returns something other' $proof sed 's/^func Problems(/func problemsOf(/'
planted 'not set by add alone' $proof also 'p.found = []string{why}'
planted 'not set by add alone' $proof sed 's/found: \[\]string{}/found: []string{"no id"}/'
planted 'not set by add alone' $proof sed 's/append(p\.found, fmt/append(p.found, "x: "+fmt/'
planted 'not set by add alone' $proof also 'p.found[0] = why'
planted 'not set by add alone' $proof also 'p.found[0] += why'
planted 'not set by add alone' $proof also 'p.found, err = []string{why}, nil'
planted 'not set by add alone' $proof also 'p.found =\n[]string{why}'
planted 'exactly once' $proof sed 's/the run stopped early: %s/the run was cut short: %s/'
planted 'exactly once' $proof also 'p.add("the run stopped early: %s", why)'
planted '2 reasons for the line: ^the injection took ' $proof also 'p.add("the injection took place on another cluster")'
save=internal/record/save.go
planted 'no longer takes its reasons' $save sed 's/problems := proof\.Problems(read, r\.Limits)$/problems := mine(read)/'
planted 'no longer writes those reasons' $save sed 's/Problems: problems,/Problems: mine,/'
planted 'changes the reasons' $save also 'problems = append(problems, "the archive is too large")'
planted 'changes the reasons' $save also 'problems[0] += " and the archive is too large"'
planted 'changes the reasons' $save also 'problems, err = mine, nil'
planted 'changes the reasons' $save also 'problems =\nmine'
planted 'changes the reasons' $save also 'problems, err := mine(read)'
planted 'in more than one place' $save also 'r.summary = Summary{Problems: []string{"the archive is too large"}}'
planted '0 lines for the reason: the run stopped early: x is full' $run also 'r.manifest.StoppedEarly = fmt.Sprintf("%s is full", disk)'
planted 'StoppedEarly is set to a text' $run also 'r.manifest.StoppedEarly = err.Error()'
planted 'StoppedEarly is set to a text' $run also 'r.manifest.StoppedEarly += "the disk was full"'
planted 'StoppedEarly is set to a text' $run also 'r.manifest.StoppedEarly, err = "the disk was full", nil'
planted 'StoppedEarly is set to a text' $run also 'err, r.manifest.StoppedEarly = nil, "the disk was full"'
planted 'StoppedEarly is set to a text' $run also 'r.manifest.StoppedEarly =\n"the disk was full"'
planted 'a reason has a text' $start also 'reason, err = "the disk was full", nil'
planted 'a reason has a text' $start also 'err, reason = nil, "the disk was full"'
planted 'a reason has a text' $start also 'reason =\n"the disk was full"'
planted '0 lines for the reason: the run stopped early: a third one' $start also 'reason = "a third one"'
planted 'a reason has a text' $start also 'reason = why()'
planted '0 lines for the reason: the injection was skipped' $table sed '/the injection was skipped/d'
planted '2 lines for the reason: the injection was skipped' $table also 'other\t^the injection was '
planted 'no reason for the line: ^the moon' $table also 'other\t^the moon'
planted 'not tied to the start of the text: healthy' $table sed 's/\^healthy/healthy/'
planted 'not a kind and a reason' $table sed 's/^outage/outrage/'
planted 'not a kind and a reason' $table also 'other'
planted 'want the kind outage' $table sed 's/^outage\(.\^the injection took\)/other\1/'
planted 'want the kind -' $table sed 's/^-/other/'
planted 'want the kind machine' $table sed 's/^machine\(.\^the run stopped early: etcd was slow\)/other\1/'
planted 'no known text of the kind outage' $table sed 's/^machine\(.\^the run stopped early: etcd was slow\)/outage\1/'
planted 'no known text of the kind machine' $table sed 's/^other\(.\^healthy\)/machine\1/'
planted 'no known text of the kind -' $table sed 's/^other\(.\^healthy\)/-\1/'
planted 'the header is not kind' $table sed 's/^kind/sort/'

ok=1
echo "OK: refusals.tsv, one line for each of $count reasons"
