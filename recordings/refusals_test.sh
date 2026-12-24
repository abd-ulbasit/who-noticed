#!/usr/bin/env bash
# specs/refusals.tsv gives each reason of the recorder a kind. The kind decides whether an outage of
# milestone 4 is withdrawn, so each reason must fit exactly one line, and each line a reason. The
# reasons are read out of the Go source, so that a new one without a line fails here, and so does one
# written in a way that cannot be read. Then mistakes are planted in copies, and each must be caught.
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
# code <folder>: what is in its Go files, without the tests.
code() { find "$1" -name '*.go' ! -name '*_test.go' -exec cat {} +; }

# added <tree>: the text of every call of add in internal/proof. All reasons of a run go through it.
added() {
  local source texts
  source=$(code "$1/internal/proof")
  texts=$(grep -oE "\.add\(${string}[,)]" <<<"$source" | sed -E 's/^\.add\("//; s/"[,)]$//')
  (($(wc -l <<<"$texts") == $(grep -oE '\.add\(' <<<"$source" | wc -l))) || die "a call of add has a text that cannot be read"
  (($(grep -c 'found = append' <<<"$source") == 1)) || die "a reason is added without add"
  echo "$texts"
}

# stopped <tree>: every text that internal/record gives for stopping a run early. It is written in
# place, or it is in "reason", which starts with a string or with the string first put into "found".
stopped() {
  local source found line value in_place from_reason
  source=$(code "$1/internal/record")
  in_place=$(grep -oE "StoppedEarly = fmt\.Sprintf\($string," <<<"$source" | sed -E 's/^[^"]*"//; s/",$//')
  from_reason=$(grep -cE 'StoppedEarly = reason$' <<<"$source")
  (($(grep -cE 'StoppedEarly *(=[^=]|:)' <<<"$source") == $(wc -l <<<"$in_place") + from_reason)) ||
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
  done < <(grep -E '^[[:space:]]*reason [:+]?= ' <<<"$source")
}

# check <tree>: does its specs/refusals.tsv fit the reasons of its source?
check() {
  local proof record wrong
  # This one reason of internal/proof passes on why internal/record stopped the run.
  local passed_on='the run stopped early: %s'
  proof=$(added "$1") || exit 1
  record=$(stopped "$1") || exit 1
  grep -qxF "$passed_on" <<<"$proof" || die "internal/proof no longer says \"$passed_on\""
  # Something is put in for each %, as the recorder would.
  { grep -vxF "$passed_on" <<<"$proof"
    while read -r line; do echo "${passed_on%\%s}$line"; done <<<"$record"
  } | sed -E 's/%q/"x"/g; s/%[sv]/x/g; s/%d/1/g' >"$tmp/reasons"
  # jq's test is what reads the patterns. In it, ^ must be the start of the whole text: a later line
  # of a text, such as the output of an injection, may not decide the kind.
  # shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
  wrong=$("$jq" -rn --rawfile table "$1/specs/refusals.tsv" --rawfile reasons "$tmp/reasons" '
    def lines: rtrimstr("\n") / "\n";
    ($table | lines) as $table | ($reasons | lines) as $reasons
    | ($table[1:] | map(. / "\t")) as $all | ($all | map(select(length == 2))) as $rows
    | (select($table[0] != "kind\treason") | "the header is not kind, tab, reason"),
      ($all[] | select(length != 2 or (.[0] | IN("outage", "other", "-") | not)) | "not a kind and a reason: \(.)"),
      ($reasons[] as $r | [$rows[] | select(.[1] as $p | $r | test($p))]
        | select(length != 1) | "\(length) lines for the reason: \($r)"),
      ($rows[] | .[1] as $p | select(any($reasons[]; test($p)) | not) | "no reason for the line: \($p)"),
      ($rows[] | .[1] as $p | select(any($reasons[]; "x\n" + . | test($p))) | "not tied to the start of the text: \($p)"),
      ($rows[] | select(.[0] == "-") | .[1] as $p | select("trial run: never scored" | test($p) | not)
        | "the kind - is for the line of a trial alone: \($p)")') || die "jq could not read specs/refusals.tsv"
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
planted 'added without add' $proof also 'p.found = append(p.found, why)'
planted '0 lines for the reason: the run stopped early: x is full' $run also 'r.manifest.StoppedEarly = fmt.Sprintf("%s is full", disk)'
planted 'StoppedEarly is set to a text' $run also 'r.manifest.StoppedEarly = err.Error()'
planted '0 lines for the reason: the run stopped early: a third one' $start also 'reason = "a third one"'
planted 'a reason has a text' $start also 'reason = why()'
planted '0 lines for the reason: the injection was skipped' $table sed '/the injection was skipped/d'
planted '2 lines for the reason: the injection was skipped' $table also 'other\t^the injection was '
planted 'no reason for the line: ^the moon' $table also 'other\t^the moon'
planted 'not tied to the start of the text: healthy' $table sed 's/\^healthy/healthy/'
planted 'not a kind and a reason' $table sed 's/^outage/outrage/'
planted 'the kind - is for the line of a trial' $table sed 's/^other\(.\^healthy\)/-\1/'
planted 'the header is not kind' $table sed 's/^kind/sort/'

ok=1
echo "OK: refusals.tsv, one line for each of $count reasons"
