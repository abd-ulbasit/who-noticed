#!/usr/bin/env bash
# Try "make compare", which is recordings/compare.sh, on made-up runs and faults, with stand-ins for
# noticed, for go and for both downloads. No network, no build and no recording.
# shellcheck disable=SC2016 # what the stand-ins hold is for them to expand
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

repo=$tmp/repo
table=$repo/.runs/milestone-3
out=$table/blindspot
both=$repo/.tools/rulesets/stack-defaults+blindspot
mkdir -p "$repo/recordings" "$repo/scripts" "$repo/rulesets" "$repo/specs" "$repo/.tools" "$tmp/bin"
cp "$root/recordings/compare.sh" "$repo/recordings/"
cp "$root/Makefile" "$repo/"

# stand_in <path> <name> <more lines> [words]: it notes its call. If the call holds the words in FAIL, it
# says the words and fails.
stand_in() {
  printf '#!/usr/bin/env bash\ncall="%s $*"\necho "$call" >>"$CALLS"\n%s\n%s\n' "$2" \
    "[[ \$call != *\"\${FAIL:-nothing fails}\"* ]] || { echo '${4:-it failed}' >&2; exit 2; }" "$3" >"$1"
  chmod +x "$1"
}
stand_in "$repo/scripts/blindspot.sh" scripts/blindspot.sh \
  'mkdir -p "$2/rules-yaml" && echo theirs >"$2/rules-yaml/blindspot.rules.yaml"'
stand_in "$repo/rulesets/get.sh" rulesets/get.sh \
  'rm -rf ".tools/rulesets/$1" && mkdir -p ".tools/rulesets/$1" && echo ours >".tools/rulesets/$1/${OUR_FILE:-ours.yaml}"'
stand_in "$tmp/bin/go" go 'mkdir -p .tools/bin && cp "$STAND_IN" .tools/bin/noticed'
# Like noticed, it says something about alerts, which must not reach the screen.
stand_in "$tmp/noticed" noticed 'echo "MadeUpAlert: do not agree"
case $1 in
replay) echo replayed >"$9/$3/$5.json" ;;
score) echo scored >"$9/$3/$5.score.json" ;;
compare) echo answered >"$7" ;;
esac' 'MadeUpAlert: do not agree'

# Made-up faults 31 and 32 are in the list. Fault 05 is not.
printf '# a comment\nfault\tset\tpath\tsha256\n31\t-\ta\ts\n31\tx\tb\ts\n32\tx\tc\ts\n-\tx\td\ts\n' \
  >"$repo/specs/blindspot.tsv"
printf 'milestone\tbed_sha256\n1\tbed-1\n2\tbed-2\n3\tbed-3\n4\tbed-4\n' >"$repo/recordings/milestones.tsv"
{
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n'
  while read -r id fault accepted bed; do
    printf '%s\t%s\t%s\t\t1\tsum\turl\t%s\n' "$id" "$fault" "$accepted" "$bed"
  done <<'END'
31-a 31 yes bed-3
31-other-bed 31 yes bed-2
31-later-bed 31 yes bed-4
31-rejected 31 no bed-3
32-a 32 yes bed-3
32-b 32 yes bed-3
05-a 05 yes bed-3
quiet-1 quiet yes bed-3
quiet-2 quiet yes bed-3
quiet-other-bed quiet yes bed-1
quiet-later-bed quiet yes bed-4
quiet-rejected quiet no bed-3
END
} >"$repo/recordings/index.tsv"

# left_by_table: what "make table MILESTONE=3" leaves: the accepted runs up to milestone 3, those of
# earlier beds too. None of a later bed.
left_by_table() {
  local id
  rm -rf "$table"
  for id in 31-a 31-other-bed 32-a 32-b 05-a quiet-1 quiet-2 quiet-other-bed; do
    mkdir -p "$table/recordings/$id" "$table/runs/$id"
    echo "replay of $id" >"$table/runs/$id/stack-defaults.json"
    [[ $id == quiet* ]] || echo "score of $id" >"$table/runs/$id/stack-defaults.score.json"
  done
}

# compare: "make compare". It sets status, said (stdout and stderr) and calls. "make check" runs this
# test, so the flags of the make above are taken away.
compare() {
  rm -f "$tmp/calls"
  status=0
  said=$(env -u MAKEFLAGS -u MFLAGS -u MAKELEVEL CALLS="$tmp/calls" STAND_IN="$tmp/noticed" PATH="$tmp/bin:$PATH" \
    make --no-print-directory -C "$repo" compare 2>&1) || status=$?
  calls=$(cat "$tmp/calls" 2>/dev/null) || calls=
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}

# A run that goes through. An old rule file and an old score must not come into it.
left_by_table
mkdir -p "$both" "$out/runs/gone"
echo old >"$both/old.yaml"
echo old >"$out/runs/gone/stack-defaults.score.json"
compare

# in_folder <folder>: the names in it, on one line.
in_folder() { (cd "$1" && echo *); }
taken='31-a 32-a 32-b quiet-1 quiet-2'
with="-recordings .runs/milestone-3/blindspot/recordings -runs .runs/milestone-3/blindspot/runs"
calls_wanted=$'scripts/blindspot.sh --keep .tools/blindspot\nrulesets/get.sh stack-defaults'
calls_wanted+=$'\ngo build -o .tools/bin/noticed ./cmd/noticed'
said_wanted=
for id in $taken; do
  calls_wanted+=$'\n'"noticed replay -recording $id -set stack-defaults+blindspot $with"
  calls_wanted+=" -rules .tools/rulesets/stack-defaults+blindspot -strict"
  said_wanted+="replayed $id with stack-defaults+blindspot"$'\n'
done
for id in 31-a 32-a 32-b; do
  calls_wanted+=$'\n'"noticed score -recording $id -set stack-defaults+blindspot $with -index recordings/index.tsv"
  said_wanted+="scored $id with stack-defaults+blindspot"$'\n'
done
calls_wanted+=$'\n''noticed compare -files .tools/blindspot -runs .runs/milestone-3/blindspot/runs'
calls_wanted+=' -out .runs/milestone-3/blindspot/answer.json'
said_wanted+='the answer is in .runs/milestone-3/blindspot/answer.json and is not shown here'

same "status" "$status" 0
same "calls" "$calls" "$calls_wanted"
same "output" "$said" "$said_wanted"
same "the answer" "$(cat "$out/answer.json")" answered
same "the rule files of the third set" "$(in_folder "$both")" "blindspot.rules.yaml ours.yaml"
same "the recordings" "$(in_folder "$out/recordings")" "$taken"
same "the runs" "$(in_folder "$out/runs")" "$taken"
for id in $taken; do
  [[ $(readlink "$out/recordings/$id") -ef $table/recordings/$id ]] ||
    { echo "FAIL: $id is not the recording of the table" >&2; failed=1; }
  files=stack-defaults.json
  [[ $id == quiet* ]] || files+=' stack-defaults.score.json'
  for file in $files; do
    if [[ -L $out/runs/$id/$file ]] || ! cmp -s "$out/runs/$id/$file" "$table/runs/$id/$file"; then
      echo "FAIL: $out/runs/$id/$file is not a copy of the table's" >&2
      failed=1
    fi
  done
  [[ $id != quiet* || ! -e $out/runs/$id/stack-defaults.score.json ]] ||
    { echo "FAIL: the quiet run $id has a score" >&2; failed=1; }
done

# refused <case> <words that the output must hold>: after "left_by_table" and a change, it fails, says
# nothing of an alert or an answer, and leaves no answer, also none from before.
refused() {
  mkdir -p "$out"
  echo old >"$out/answer.json"
  compare
  [[ $status != 0 && $said == *"$2"* && $said != *MadeUp* && $said != *agree* && ! -e $out/answer.json ]] ||
    { printf 'FAIL: %s: status %s, output:\n%s\ncalls:\n%s\n' "$1" "$status" "$said" "$calls" >&2; failed=1; }
}

# What "make table" should have left is looked at before anything is downloaded.
# missing <case> <path in the folder of the table> <words>
missing() {
  left_by_table
  rm -r "${table:?}/$2"
  refused "$1" "FAIL: $3"
  same "$1: calls" "$calls" ""
}
again='Run make table MILESTONE=3 first'
missing "a run of a fault without a score" runs/32-b/stack-defaults.score.json \
  "no .runs/milestone-3/runs/32-b/stack-defaults.score.json. $again"
missing "a quiet run without a replay" runs/quiet-2/stack-defaults.json \
  "no .runs/milestone-3/runs/quiet-2/stack-defaults.json. $again"
missing "a quiet run without its recording" recordings/quiet-1 \
  "no .runs/milestone-3/recordings/quiet-1. $again"

left_by_table
cp "$repo/recordings/index.tsv" "$tmp/index.tsv"
sed '/^32-/d' "$tmp/index.tsv" >"$repo/recordings/index.tsv"
refused "no run of a fault of the list" \
  "FAIL: recordings/index.tsv has no accepted recording of fault 32 on a test bed of milestone 3"
same "no run of a fault of the list: calls" "$calls" ""
cp "$tmp/index.tsv" "$repo/recordings/index.tsv"

left_by_table
export OUR_FILE=blindspot.rules.yaml
refused "two rule files of one name" "FAIL: two rule files have the name blindspot.rules.yaml"
unset OUR_FILE

for step in scripts/blindspot.sh rulesets/get.sh 'go build' 'noticed replay' 'noticed score' 'noticed compare'; do
  left_by_table
  FAIL=$step refused "$step fails" "FAILED: "
  same "$step fails: nothing is called after it" "$(tail -n 1 <<<"$calls" | cut -c "1-${#step}")" "$step"
done

((failed == 0)) || exit 1
ok=1
echo "OK: make compare"
