#!/usr/bin/env bash
# Try recordings/missed.sh on made-up folders of "make table". The cases of specs/missed.tsv decide what
# counts. Cases of its own, below, hold what that file cannot: a test bed and a missing third recording.
# jq is the pinned one. No network once it is here, no build and no recording.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

repo=$tmp/repo
folder=$repo/.runs/milestone-3
mkdir -p "$repo/recordings" "$repo/scripts" "$repo/.tools/bin"
cp "$root/recordings/missed.sh" "$repo/recordings/"
cp "$root"/scripts/{get-tools.sh,tools.txt} "$repo/scripts/"
ln -s "$jq" "$jq.sha256" "$repo/.tools/bin/"

# The two sets and every case, as specs/missed.tsv has them.
IFS=$'\t' read -r set1 set2 is1 is2 both <"$root/specs/missed.tsv"
header="fault	$is1	$is2	$both	$set1 rules not judged	$set2 rules not judged"

# empty_folder: a folder of "make table" without a recording. The table has the header of internal/table.
empty_folder() {
  rm -rf "$folder"
  mkdir -p "$folder/runs"
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$folder/index.tsv"
  head -n 1 "$root/internal/table/testdata/table.tsv" >"$folder/table.tsv"
}
# row <fault> <set> <bed> <third missing>: a line of the table. missed.sh reads no other cell of it.
row() {
  printf '%s\t%s%s\t%s\t-\t%s\n' "$1" "$2" "$(printf '\t-%.0s' {1..12})" "$3" "$4" >>"$folder/table.tsv"
}
# score <id> <set> <verdict, or - for not scored> <how many rules could not be judged>
score() {
  mkdir -p "$folder/runs/$1"
  "$jq" -n --arg verdict "$3" --argjson rules "$4" '{scored: ($verdict != "-"),
    verdict: (if $verdict == "-" then "" else $verdict end), cannot_be_judged: [range($rules)]}' \
    >"$folder/runs/$1/$2.score.json"
}
# run <fault> <bed> <verdict of set 1> <of set 2> [accepted]: one recording. Each has other numbers of
# rules that could not be judged, so that they show which recording and set they are from.
recordings=0
run() {
  recordings=$((recordings + 1))
  id=$1-$recordings
  printf '%s\t%s\t%s\t\t1\tsum\turl\t%s\n' "$id" "$1" "${5:-yes}" "$2" >>"$folder/index.tsv"
  score "$id" "$set1" "$3" "$recordings"
  score "$id" "$set2" "$4" $((recordings + 1))
}
# line <cells...>: one line that the answer should have.
line() { local IFS=$'\t'; wanted+=$'\n'"$*"; }

# missed <arguments>: run it. It sets status and said (stdout and stderr).
missed() {
  status=0
  said=$("$repo/recordings/missed.sh" "$@" 2>&1) || status=$?
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}
quietly='the answer is in .runs/milestone-3/missed.tsv and is not shown here'
# answered <case>: the last call went through, said nothing of the answer, and wrote what "wanted" holds.
answered() {
  same "$1: status" "$status" 0
  same "$1: output" "$said" "$quietly"
  same "$1: the answer" "$(cat "$folder/missed.tsv" 2>/dev/null)" "$wanted"
}

# Each case of specs/missed.tsv is one outage, with its line number as the id of its fault.
empty_folder
wanted=$header
cases=0
while IFS=$'\t' read -r verdicts1 verdicts2 is1 is2 both; do
  cases=$((cases + 1))
  fault=$(printf '%02d' "$cases")
  IFS=, read -ra one <<<"$verdicts1"
  IFS=, read -ra two <<<"$verdicts2"
  same "case $fault has a verdict of each set for each recording" "${#one[@]}" "${#two[@]}"
  counts1='' counts2=''
  for i in "${!one[@]}"; do
    run "$fault" bed-1 "${one[i]}" "${two[i]}"
    [[ ${one[i]} == - ]] && counts1+=,- || counts1+=,$recordings
    [[ ${two[i]} == - ]] && counts2+=,- || counts2+=,$((recordings + 1))
  done
  row "$fault" "$set1" bed-1 no
  row "$fault" "$set2" bed-1 no
  # Beside each miss, the numbers of its recordings.
  [[ $is1 == missed ]] && beside1=${counts1#,} || beside1=-
  [[ $is2 == missed ]] && beside2=${counts2#,} || beside2=-
  line "$fault" "$is1" "$is2" "$both" "$beside1" "$beside2"
done < <(tail -n +2 "$root/specs/missed.tsv")
((cases > 0)) || { echo "FAIL: specs/missed.tsv has no case" >&2; exit 1; }

# 31: only the recording of the older bed has "named it". It counts all the same.
run 31 bed-1 named silent
run 31 bed-2 silent silent
first31=$((recordings - 1))
row 31 "$set1" bed-1 no
row 31 "$set2" bed-1 no
line 31 'not missed' missed no - "$((first31 + 1)),$((first31 + 2))"
# 32 and 33: a third recording is missing for one set on one of two beds, the older or the newer one.
for fault in 32 33; do
  run "$fault" bed-1 silent silent
  run "$fault" bed-2 silent silent
  line "$fault" 'no answer' 'no answer' no - -
done
row 32 "$set1" bed-1 no
row 32 "$set2" bed-1 yes
row 32 "$set1" bed-2 no
row 32 "$set2" bed-2 no
row 33 "$set1" bed-1 no
row 33 "$set1" bed-2 yes
row 33 "$set2" bed-2 no
# 34: a recording that is not accepted has no say. It has no score file, as after "make table".
# 35 has no other one, so it has no line in the answer.
run 34 bed-1 silent silent
line 34 missed missed yes "$recordings" "$((recordings + 1))"
printf '34-no\t34\tno\t\t1\tsum\turl\tbed-1\n35-no\t35\tno\t\t1\tsum\turl\tbed-1\n' >>"$folder/index.tsv"
printf 'quiet-1\tquiet\tyes\t\t1\tsum\turl\tbed-1\n' >>"$folder/index.tsv"
row 34 "$set1" bed-1 no
row 34 "$set2" bed-1 no
echo 'from before' >"$folder/missed.tsv"
missed 3 "$set1" "$set2"
answered "every outage of the index"

# With ids of faults it answers for these alone, and reads no score file of another one.
all=$wanted
wanted=$header
for fault in 31 02; do
  line "$fault" "$(awk -F'\t' -v f="$fault" '$1 == f' <<<"$all" | cut -f 2-)"
done
rm "$folder"/runs/01-*/"$set1.score.json"
missed 3 "$set1" "$set2" 31 02
answered "two faults"

# refused <case> <what it says> [arguments]: it fails, says that and nothing else, and leaves no answer,
# also none from before.
refused() {
  local name=$1 want=$2
  shift 2
  (($# > 0)) || set -- 3 "$set1" "$set2"
  echo 'from before' >"$folder/missed.tsv"
  missed "$@"
  same "$name: status" "$status" 1
  same "$name: output" "$said" "$want"
  [[ ! -e $folder/missed.tsv ]] || { echo "FAIL: $name: an answer is left" >&2; failed=1; }
}
# one_outage: a folder with the outage 07 alone, in one recording.
one_outage() {
  empty_folder
  recordings=0
  run 07 bed-1 silent silent
  row 07 "$set1" bed-1 no
  row 07 "$set2" bed-1 no
}
again='Run make table MILESTONE=3 first'
file=.runs/milestone-3/runs/07-1/$set2.score.json
one_outage
rm "$repo/$file"
refused "a score file is missing" "FAIL: no $file. $again"
for text in '' 'not JSON' '{}' '{"scored":"false"}' '{"scored":false} {"scored":false}' \
  '{"scored":true,"verdict":"","cannot_be_judged":[]}' '{"scored":true,"verdict":"silent"}'; do
  one_outage
  echo "$text" >"$repo/$file"
  refused "a score file holds $text" "FAIL: $file is not a score file that this script reads"
done

no_line="FAIL: .runs/milestone-3/table.tsv has no line of fault 07 with $set2, or not the columns that"
no_line+=' this script reads'
one_outage
sed -i.old "/	$set2	/d" "$folder/table.tsv"
refused "the table has no line of the outage for one set" "$no_line"
one_outage
sed -i.old 's/third missing/third/' "$folder/table.tsv"
refused "the table has no column third missing" "${no_line/$set2/$set1}"
for name in index.tsv table.tsv; do
  one_outage
  rm "$folder/$name"
  refused "no $name" "FAIL: no .runs/milestone-3/$name. $again"
done

one_outage
# An id that is empty is not "none given", and a pattern is not the file name that it fits.
: >"$repo/07"
for fault in 08 7 '' '0*'; do
  refused "no recording of fault \"$fault\"" \
    "FAIL: .runs/milestone-3/index.tsv has no accepted recording of fault \"$fault\"" 3 "$set1" "$set2" "$fault"
done
empty_folder
refused "no recording of any fault" "FAIL: .runs/milestone-3/index.tsv has no accepted recording of a fault"
# With too few arguments it does not know which folder is meant, so it touches none.
missed 3 "$set1"
same "one rule set only: status" "$status" 1
same "one rule set only: output" "$said" \
  "FAIL: say which milestone and which two rule sets, as in: recordings/missed.sh 3 $set1 $set2"

((failed == 0)) || exit 1
ok=1
echo "OK: missed.sh, with the $cases cases of specs/missed.tsv"
