#!/usr/bin/env bash
# Try recordings/table.sh, which "make table" runs, on a made-up index, with stand-ins for noticed,
# for go, for both downloads and for the number of cores. No network, no build and no recording.
# shellcheck disable=SC2016 # what the stand-ins hold is for them to expand
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

repo=$tmp/repo
mkdir -p "$repo/recordings" "$repo/rulesets" "$repo/specs" "$tmp/bin"
cp "$root/recordings/table.sh" "$repo/recordings/"
printf '# set, file\none-set\ta\nother-set\tb\nother-set\tc\n' >"$repo/specs/rulesets.tsv"

# stand_in <path> <name> <more lines>: it notes its call, and fails if the call holds the words in FAIL.
stand_in() {
  local why="made-up reason"
  # What noticed says when it fails can name an alert.
  [[ $2 != noticed ]] || why="MadeUpAlert: why it failed"
  printf '#!/usr/bin/env bash\ncall="%s $*"\necho "$call" >>"$CALLS"\n%s\n%s\n' "$2" \
    "[[ \$call != *\"\${FAIL:-nothing fails}\"* ]] || { echo '$why' >&2; exit 2; }" "$3" >"$1"
  chmod +x "$1"
}
stand_in "$repo/rulesets/get.sh" rulesets/get.sh ''
stand_in "$repo/recordings/get.sh" recordings/get.sh 'mkdir -p ".recordings/$1"'
stand_in "$tmp/bin/go" go 'mkdir -p .tools/bin && cp "$STAND_IN" .tools/bin/noticed'
# noticed names an alert and a verdict in all it says: none of that may get out. With TOGETHER, a
# replay waits until another one has started.
stand_in "$tmp/noticed" noticed '[[ $1 == table ]] || echo "MadeUpAlert: misleading"
echo "MadeUpAlert: silent" >&2
case $1 in
replay)
  echo >".runs/$3/$5.json"
  [[ -n ${TOGETHER:-} ]] || exit 0
  touch "$TOGETHER/$$"
  for _ in {1..100}; do (($(ls "$TOGETHER" | wc -l) >= 2)) && exit 0; sleep 0.1; done
  exit 2 ;;
score)
  echo "scored against:" $(cd "$7" && ls -d */ | tr -d /) >>"$CALLS"
  echo >".runs/$3/$5.score.json" ;;
table) ls .runs/*/*.score.json ;;
esac'
printf '#!/usr/bin/env bash\necho "${CORES:-1}"\n' >"$tmp/bin/getconf"
chmod +x "$tmp/bin/getconf"

# index <line>...: "id fault accepted", with the other five columns made up.
index() {
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$repo/recordings/index.tsv"
  local line id fault accepted
  for line in "$@"; do
    read -r id fault accepted <<<"$line"
    printf '%s\t%s\t%s\t\t1\tsum\turl\tbed\n' "$id" "$fault" "$accepted" >>"$repo/recordings/index.tsv"
  done
}
usual=("02-a 02 yes" "02-rejected 02 no" "quiet-1 quiet yes" "quiet-2 quiet yes" "quiet-rejected quiet no")
index "${usual[@]}"

# table: run the script, as a stranger would. It sets status, out (stdout and stderr) and calls.
table() {
  rm -f "$tmp/calls"
  status=0
  out=$(CALLS=$tmp/calls STAND_IN=$tmp/noticed PATH=$tmp/bin:$PATH "$repo/recordings/table.sh" 2>&1) || status=$?
  calls=$(cat "$tmp/calls" 2>/dev/null) || calls=
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}

# Files from before: a score of a recording that is gone from the index, one of another rule set, and
# a table. A recording that is unpacked already, and two that the index does not accept.
mkdir -p "$repo/.runs/gone" "$repo/.runs/02-a" "$repo/.recordings/quiet-2" \
  "$repo/.recordings/02-rejected" "$repo/.recordings/quiet-own"
for old in gone/one-set.score.json 02-a/mine.score.json table.md; do echo old >"$repo/.runs/$old"; done

rulesets='rulesets/get.sh one-set
rulesets/get.sh other-set
go build -o .tools/bin/noticed ./cmd/noticed'
work=
said='accepted in recordings/index.tsv: recordings of faults: 1, quiet runs: 2'
for id in 02-a quiet-1 quiet-2; do
  for set in one-set other-set; do
    work+=$'\n'"noticed replay -recording $id -set $set -rules .tools/rulesets/$set"
    said+=$'\n'"replayed $id with $set"
  done
done
for set in one-set other-set; do
  work+=$'\n'"noticed score -recording 02-a -set $set -recordings .tools/table-recordings"
  work+=$'\n''scored against: 02-a quiet-1 quiet-2'
  said+=$'\n'"scored 02-a with $set"
done
work+=$'\nnoticed table'
said+=$'\nthe table is in .runs/table.md'
new=$'.runs/02-a/one-set.score.json\n.runs/02-a/other-set.score.json'

table
same "first run: status" "$status" 0
same "first run: calls" "$calls" "$rulesets"$'\nrecordings/get.sh 02-a\nrecordings/get.sh quiet-1'"$work"
same "first run: output, without what noticed says" "$out" "$said"
same "first run: the table has no old score" "$(cat "$repo/.runs/table.md")" "$new"

table
same "second run: status" "$status" 0
same "second run: no download, all replayed and scored again" "$calls" "$rulesets$work"

# stops <case> <words of the failing call> <the command that the output must name>: nothing is called
# after the one that failed, and no table is left.
stops() {
  echo old >"$repo/.runs/table.md"
  FAIL=$2 table
  local last
  last=$(grep -v '^scored against' <<<"$calls" | tail -n 1)
  [[ $status == 1 && $out == *"FAILED: $3"* && $out != *MadeUp* && $last == *"$2"* && ! -e $repo/.runs/table.md ]] ||
    { printf 'FAIL: %s: status %s, output:\n%s\ncalls:\n%s\n' "$1" "$status" "$out" "$calls" >&2; failed=1; }
}
stops "a rule set does not arrive" "rulesets/get.sh other-set" "rulesets/get.sh other-set"
stops "noticed does not build" "go build" "go build -o .tools/bin/noticed ./cmd/noticed"
stops "a replay fails in the middle" "replay -recording quiet-1 -set one-set" \
  ".tools/bin/noticed replay -recording quiet-1 -set one-set -rules .tools/rulesets/one-set"
log=.runs/quiet-1/one-set.replay.log
if [[ $out != *"(what it said is in $log)"* ]] || ! grep -q MadeUpAlert "$repo/$log"; then
  echo "FAIL: a replay fails: what noticed said is not in its log" >&2
  failed=1
fi
stops "a score fails" "score -recording 02-a -set one-set" \
  ".tools/bin/noticed score -recording 02-a -set one-set -recordings .tools/table-recordings"
stops "the table fails" "noticed table" ".tools/bin/noticed table"
rm -rf "$repo/.recordings"
stops "a download fails" "recordings/get.sh quiet-1" "recordings/get.sh quiet-1"

# Side by side: each replay waits for another one, so one after another would fail.
mkdir "$tmp/together"
CORES=2 TOGETHER=$tmp/together table
same "two cores: status" "$status" 0
same "two cores: the same lines" "$(sort <<<"$out" | grep -v '^OK')" "$(sort <<<"$said")"
CORES=3 FAIL="replay -recording quiet-1 -set one-set" table
[[ $status == 1 && $out == *"FAILED: "*"quiet-1 -set one-set"* && $calls != *"noticed score"* ]] ||
  { printf 'FAIL: a failing replay side by side: status %s, output:\n%s\n' "$status" "$out" >&2; failed=1; }

# No accepted run of a fault: an error, and not a table without rows.
index "02-rejected 02 no" "quiet-1 quiet yes"
echo old >"$repo/.runs/table.md"
table
[[ $status == 1 && $out == *"no accepted recording of a fault"* && -z $calls && ! -e $repo/.runs/table.md ]] ||
  { printf 'FAIL: no accepted fault run: status %s, output:\n%s\ncalls:\n%s\n' "$status" "$out" "$calls" >&2; failed=1; }

((failed == 0)) || exit 1
ok=1
echo "OK: make table"
