#!/usr/bin/env bash
# Try recordings/short-table.sh on tables written by hand. Outages, alerts and minutes are made up. The
# first line of the tables is that of a table which noticed made (internal/table/testdata), so the script is
# tried on the columns that the program writes.
# shellcheck disable=SC2016 # in single quotes, ` stands for itself
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

mkdir -p "$tmp/recordings" "$tmp/specs/faults"
cp "$root/recordings/short-table.sh" "$tmp/recordings/"
printf 'format: 1\nname: made-up first\nbreaks: x\n' >"$tmp/specs/faults/01.yaml"
printf 'name: made-up tenth\n' >"$tmp/specs/faults/10.yaml"
printf 'name: quiet run\n' >"$tmp/specs/faults/quiet.yaml"
header=$(head -1 "$root/internal/table/testdata/table.tsv")

# row <fault> <set> <verdict> <alert> <minutes> [<note>]: a line of table.tsv. The other cells are filler.
row() {
  printf '%s\t%s\tx\t%s\t%s\twarning\t%s\tnone\t4\t0\t0\t%s\t-\t-\tbed\t2\tno\n' "$1" "$2" "$3" "$4" "$5" "${6:--}"
}
# table <line...>: the table of this case.
table() { printf '%s\n' "$header" "$@" >"$tmp/table.tsv"; }

failed=0
status=0 out='' err=''
report() {
  printf 'FAIL: %s: status %s, output:\n%s\nerrors:\n%s\n' "$1" "$status" "$out" "$err" >&2
  failed=1
}
short() {
  status=0
  out=$("$tmp/recordings/short-table.sh" "$@" 2>"$tmp/err") || status=$?
  err=$(cat "$tmp/err")
}
# gives <case> <rows>: the script prints these rows and nothing else.
gives() {
  short "$tmp/table.tsv"
  [[ $status == 0 && $out == "$2" && -z $err ]] || report "$1"
}
# stops <case> <words of the error>: no row at all, and the error says why.
stops() {
  short "$tmp/table.tsv"
  [[ $status == 1 && -z $out && $err == *"$2"* ]] || report "$1"
}

a=$(row 01 stack-defaults 'named it' MadeUpGone '15, 15')
b=$(row 01 awesome symptom MadeUpStuck '17, 18')
c=$(row 10 stack-defaults 'silent (35 rules not judged)' - '-, -')
d=$(row 10 awesome 'silent (2 rules not judged), silent (3 rules not judged)' - '-, -')
usual='| 1 | made-up first | named it | `MadeUpGone` | 15 | symptom | `MadeUpStuck` | 17, 18 |
| 10 | made-up tenth | silent | - | - | silent | - | - |'
table "$a" "$b" "$c" "$d"
gives "two outages" "$usual"
# A row that is not scored, and a row of an older bed, stay out, whatever they say.
table "$(row 01 stack-defaults misleading MadeUpOld 3 'another bed')" "$a" \
  "$(row 01 stack-defaults 'not scored' - -)" \
  "$(row 01 awesome misleading MadeUpOld 3 'another bed; the recordings disagree: alert')" "$b" "$c" "$d"
gives "rows that stay out" "$usual"
# The columns are found by their names.
table "$a" "$b" "$c" "$d"
awk -F'\t' -v OFS='\t' '{first = $1; for (i = 1; i < NF; i++) $i = $(i + 1); $NF = first; print}' \
  "$tmp/table.tsv" >"$tmp/moved" && mv "$tmp/moved" "$tmp/table.tsv"
gives "the columns in another order" "$usual"

# Recordings that differ in their times alone have a row each. Their minutes are listed in the order of the rows.
note='the recordings disagree: alert_time'
table "$(row 01 stack-defaults 'named it' MadeUpGone 15 "$note")" \
  "$(row 01 stack-defaults 'named it' MadeUpGone 22 "$note")" "$b" "$c" "$d"
gives "two rows that differ in the minutes" "${usual/| 15 |/| 15, 22 |}"
# Also with three: two the same and one other are listed, all three.
table "$(row 01 stack-defaults 'named it' MadeUpGone '15, 15' "$note")" \
  "$(row 01 stack-defaults 'named it' MadeUpGone 22 "$note")" "$b" "$c" "$d"
gives "three recordings" "${usual/| 15 |/| 15, 15, 22 |}"
# "*" says that the verdict would change if pending alerts counted as known. It is not another verdict, and
# the mark stays, whichever recording has it.
starred=${usual/| named it |/| named it* |}
table "$(row 01 stack-defaults 'named it*, named it' MadeUpGone '15, 15')" "$b" "$c" "$d"
gives "the mark on the first recording" "$starred"
table "$(row 01 stack-defaults 'named it' MadeUpGone 15 "$note")" \
  "$(row 01 stack-defaults 'named it*' MadeUpGone 15 "$note")" "$b" "$c" "$d"
gives "the mark on the second row" "$starred"

needs='so this row needs a person'
table "$a" "$(row 01 stack-defaults symptom MadeUpGone 15)" "$b" "$c" "$d"
stops "two rows with two verdicts" "outage 1: the recordings of stack-defaults have different verdicts or alerts, $needs"
table "$a" "$b" "$(row 01 awesome symptom MadeUpOther 17)" "$c" "$d"
stops "two rows with two alerts" "outage 1: the recordings of awesome have different verdicts or alerts, $needs"
table "$a" "$b" "$c" "$(row 10 awesome 'silent (2 rules not judged), cannot be judged' - '-, -')"
stops "two verdicts in one cell" "outage 10: the recordings of awesome"
table "$(row 01 stack-defaults 'named it' 'MadeUpGone, MadeUpOther' '15, 15')" "$b" "$c" "$d"
stops "two alerts in one cell" "outage 1: the recordings of stack-defaults"

table "$a" "$b" "$c"
stops "a set that is missing" "outage 10 has no scored row for awesome"
table "$a" "$b" "$c" "$(row 10 awesome 'not scored' - -)"
stops "a set without a scored row" "outage 10 has no scored row for awesome"
table "$a" "$b" "$c" "$(row 10 awesome silent - - 'another bed')"
stops "a set with rows of an older bed alone" "outage 10 has no scored row for awesome"
table "$a" "$b" "$(row 10 stack-defaults 'not scored' - -)" "$(row 10 awesome 'not scored' - -)"
stops "an outage without a scored row" "outage 10 has no scored row for stack-defaults"
table "$a" "$b" "$(row 02 stack-defaults silent - -)" "$(row 02 awesome silent - -)"
stops "an outage without a fault file" "no name for outage 2 in specs/faults"
table
stops "a table without rows" "the table has no row"
: >"$tmp/table.tsv"
stops "an empty table" "no column"
for column in fault 'rule set' verdict alert minutes note; do
  printf '%s\n' "${header/"$column"/other}" "$a" "$b" "$c" "$d" >"$tmp/table.tsv"
  stops "no column $column" "no column \"$column\""
done

short "$tmp/none.tsv"
[[ $status != 0 && -z $out ]] || report "no file"
for wrong in "" "one two"; do
  # shellcheck disable=SC2086 # each word is one argument
  short $wrong
  [[ $status == 2 && $err == "usage: recordings/short-table.sh TABLE.tsv" ]] || report "usage: $wrong"
done

((failed == 0)) || exit 1
ok=1
echo "OK: the short table"
