#!/usr/bin/env bash
# Try "make score", which is recordings/table.sh score, on a made-up index, with stand-ins for noticed,
# for go and for both downloads. The made-up repository has no git. No network, no build and no recording.
# shellcheck disable=SC2016 # what the stand-ins hold is for them to expand
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

repo=$tmp/repo
mkdir -p "$repo/recordings" "$repo/rulesets" "$repo/.tools" "$tmp/bin" "$tmp/empty" "$tmp/yml"
cp "$root/recordings/table.sh" "$repo/recordings/"
cp "$root/Makefile" "$repo/"

# stand_in <path> <name> <more lines>: it notes its call, and fails if the call holds the words in FAIL.
stand_in() {
  printf '#!/usr/bin/env bash\ncall="%s $*"\necho "$call" >>"$CALLS"\n%s\n%s\n' "$2" \
    "[[ \$call != *\"\${FAIL:-nothing fails}\"* ]] || { echo 'MadeUpAlert: why it failed' >&2; exit 2; }" "$3" >"$1"
  chmod +x "$1"
}
stand_in "$repo/rulesets/get.sh" rulesets/get.sh ''
stand_in "$repo/recordings/get.sh" recordings/get.sh 'mkdir -p ".recordings/$1"'
stand_in "$tmp/bin/go" go 'mkdir -p .tools/bin && cp "$STAND_IN" .tools/bin/noticed'
stand_in "$tmp/noticed" noticed 'case $1 in
replay) echo >"$9/$3/$5.json" ;;
score) echo >"$9/$3/$5.score.json" ;;
table) ls "$3"/*/*.score.json ;;
esac'
# One command at a time, so that the calls come in one order.
printf '#!/usr/bin/env bash\necho 1\n' >"$tmp/bin/getconf"
chmod +x "$tmp/bin/getconf"

# Faults 02 and 10 on two beds, fault 03 on a third. Bed 4 has a quiet run and no run of a fault.
{
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n'
  while read -r id fault accepted bed; do
    printf '%s\t%s\t%s\t\t1\tsum\turl\t%s\n' "$id" "$fault" "$accepted" "$bed"
  done <<'END'
02-a 02 yes bed-1
02-rejected 02 no bed-1
10-a 10 yes bed-2
03-a 03 yes bed-3
07-rejected 07 no bed-3
quiet-1 quiet yes bed-1
quiet-2 quiet yes bed-2
quiet-3 quiet yes bed-3
quiet-4 quiet yes bed-4
quiet-rejected quiet no bed-1
END
} >"$repo/recordings/index.tsv"

# Two folders of rules with names of their own, outside the repository, and folders that are no good.
# Each also holds what is not read: a file with another ending and a file in a subfolder.
for rules in "$tmp/my rules" "$tmp/other-name"; do
  mkdir -p "$rules/k8s"
  for file in b.yaml a.yaml k8s/c.yaml d.rules; do echo made-up >"$rules/$file"; done
done
echo made-up >"$tmp/yml/a.yaml"
echo made-up >"$tmp/yml/b.yml"
echo made-up >"$tmp/file.yaml"

# score <RULES> [FAULTS]: "make score", as a stranger would. It sets status, out (stdout and stderr) and
# calls. "make check" runs this test, so the flags of the make above are taken away.
score() {
  rm -f "$tmp/calls"
  status=0
  out=$(env -u MAKEFLAGS -u MFLAGS -u MAKELEVEL CALLS="$tmp/calls" STAND_IN="$tmp/noticed" PATH="$tmp/bin:$PATH" \
    make --no-print-directory -C "$repo" score RULES="$1" FAULTS="${2:-}" 2>&1) || status=$?
  calls=$(cat "$tmp/calls" 2>/dev/null) || calls=
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}

# want <rules folder> <id of a fault run...> -- <quiet id...>: sets the calls and the output of a run
# on which nothing is unpacked yet.
want() {
  local rules=$1 faults=() id set
  shift
  while [[ $1 != -- ]]; do faults+=("$1"); shift; done
  shift
  local all=("${faults[@]}" "$@") read="-recordings .tools/score-recordings -runs .runs/score/runs"
  local default="-rules .tools/rulesets/stack-defaults" yours="-rules $rules -strict"
  calls_wanted=$'rulesets/get.sh stack-defaults\ngo build -o .tools/bin/noticed ./cmd/noticed'
  said="your rule files: a.yaml b.yaml. Nothing else in the folder is read, subfolders neither."
  said+=$'\n'"accepted in .runs/score/index.tsv: recordings of faults: ${#faults[@]}, quiet runs: $#"
  # The first recording comes alone, and your rules are tried on it before the others are downloaded.
  calls_wanted+=$'\n'"recordings/get.sh ${all[0]}"$'\n'"noticed replay -recording ${all[0]} -set yours $read $yours"
  for id in "${all[@]:1}"; do calls_wanted+=$'\n'"recordings/get.sh $id"; done
  for id in "${all[@]}"; do
    for set in stack-defaults yours; do
      local of=$default
      [[ $set != yours ]] || of=$yours
      calls_wanted+=$'\n'"noticed replay -recording $id -set $set $read $of"
      said+=$'\n'"replayed $id with $set"
    done
  done
  for id in "${faults[@]}"; do
    calls_wanted+=$'\n'"noticed score -recording $id -set yours $read -index .runs/score/index.tsv"
    said+=$'\n'"scored $id with yours"
  done
  calls_wanted+=$'\n''noticed table -runs .runs/score/runs -beds recordings/milestones.tsv'
  said+=$'\nthe table is in .runs/score/table.md'
}
table=$repo/.runs/score/table.md
deleted='deleted the table of an earlier run: .runs/score/table.md'

# Files from before: a score of a recording that is no longer taken, one of another rule set and a
# table. And a score that "make table" made, which is not for "make score" to delete.
mkdir -p "$repo/.runs/score/runs/gone" "$repo/.runs/score/runs/02-a" "$repo/.runs/02-a"
for old in score/runs/gone/yours.score.json score/runs/02-a/mine.score.json score/table.md 02-a/a.score.json; do
  echo old >"$repo/.runs/$old"
done

want "$tmp/my rules" 02-a 10-a -- quiet-1 quiet-2
score "$tmp/my rules" "02 10"
same "two faults: status" "$status" 0
same "two faults: calls" "$calls" "$calls_wanted"
same "two faults: output" "$out" "$deleted"$'\n'"$said"
same "two faults: the table has the scores of yours alone, and no old one" "$(cat "$table")" \
  $'.runs/score/runs/02-a/yours.score.json\n.runs/score/runs/10-a/yours.score.json'
[[ -e $repo/.runs/02-a/a.score.json ]] || { echo "FAIL: two faults: a score of make table is gone" >&2; failed=1; }

# The same rules in a folder with another name: only -rules says where they are.
rm -rf "$repo/.recordings"
want "$tmp/other-name" 02-a 10-a -- quiet-1 quiet-2
score "$tmp/other-name" "02 10"
same "another folder: calls" "$calls" "$calls_wanted"
same "another folder: output" "$out" "$deleted"$'\n'"$said"

# Ids that are pasted can stand apart by a tab. None of them may be lost.
rm -rf "$repo/.recordings"
want "$tmp/my rules" 02-a 10-a -- quiet-1 quiet-2
score "$tmp/my rules" $'02\t10'
same "a tab between the ids: status" "$status" 0
same "a tab between the ids: calls" "$calls" "$calls_wanted"

# Without FAULTS: every fault that has an accepted recording, and the quiet runs of their beds.
# There is no table from before, so none is said to be deleted.
rm -rf "$repo/.recordings"
rm "$table"
want "$tmp/my rules" 02-a 10-a 03-a -- quiet-1 quiet-2 quiet-3
score "$tmp/my rules"
same "all faults: status" "$status" 0
same "all faults: calls" "$calls" "$calls_wanted"
same "all faults: output" "$out" "$said"

# refused <case> <words of the error> <RULES> [FAULTS]: an error before anything is called, and no
# table is left, which is said.
refused() {
  mkdir -p "$repo/.runs/score"
  echo old >"$table"
  score "$3" "${4:-}"
  [[ $status != 0 && $out == "$deleted"$'\n'*"$2"* && -z $calls && ! -e $table ]] ||
    { printf 'FAIL: %s: status %s, output:\n%s\ncalls:\n%s\n' "$1" "$status" "$out" "$calls" >&2; failed=1; }
}
refused "RULES not given" "FAIL: say which rules: make score RULES=folder" ""
refused "a path that does not exist" "FAIL: RULES is not a folder: $tmp/nowhere" "$tmp/nowhere"
refused "a file" "FAIL: RULES is not a folder: $tmp/file.yaml" "$tmp/file.yaml"
refused "an empty folder" "FAIL: no *.yaml file in $tmp/empty" "$tmp/empty"
refused "a .yml file" "FAIL: rename each .yml file in $tmp/yml to .yaml" "$tmp/yml"
mkdir -p "$repo/.runs/score/mine" "$repo/.tools/rulesets/a"
echo made-up >"$repo/.runs/score/mine/a.yaml"
echo made-up >"$repo/.tools/rulesets/a/a.yaml"
ln -s "$repo/.tools/rulesets" "$tmp/link"
refused "rules in .runs" "FAIL: RULES may not be inside .runs or .tools" .runs/score/mine
refused "rules in .tools" "FAIL: RULES may not be inside .runs or .tools" "$repo/.tools/rulesets/a"
refused "a link into .tools" "FAIL: RULES may not be inside .runs or .tools" "$tmp/link/a"
takes='FAULTS takes: 02 03 10'
refused "an unknown fault" "FAIL: there is no recording of fault \"99\". $takes" "$tmp/my rules" "02 99"
refused "a fault without an accepted recording" "FAIL: there is no recording of fault \"07\". $takes" "$tmp/my rules" 07
refused "quiet is not a fault" "FAIL: there is no recording of fault \"quiet\". $takes" "$tmp/my rules" quiet
refused "a pattern is not a fault" "FAIL: there is no recording of fault \"*\". $takes" "$tmp/my rules" '*'

# A mistake in the rules: what noticed says of it is shown, and nothing more is downloaded.
rm -rf "$repo/.recordings"
echo old >"$table"
FAIL="-set yours" score "$tmp/my rules" 02
[[ $status != 0 && $out == *"MadeUpAlert: why it failed"* && $out == *"FAILED: "* && ! -e $table ]] ||
  { printf 'FAIL: a mistake in the rules: status %s, output:\n%s\n' "$status" "$out" >&2; failed=1; }
same "a mistake in the rules: the last call" "$(tail -n 1 <<<"$calls")" \
  "noticed replay -recording 02-a -set yours -recordings .tools/score-recordings -runs .runs/score/runs \
-rules $tmp/my rules -strict"
same "a mistake in the rules: one download" "$(grep -c '^recordings/get' <<<"$calls")" 1

# What noticed says about the default rules can name an alert of a recording: it stays in its log.
FAIL="-set stack-defaults" score "$tmp/my rules" 02
[[ $status != 0 && $out != *MadeUp* && $out == *"(what it said is in .runs/score/runs/"* && ! -e $table ]] ||
  { printf 'FAIL: the default rules fail: status %s, output:\n%s\n' "$status" "$out" >&2; failed=1; }

((failed == 0)) || exit 1
ok=1
echo "OK: make score"
