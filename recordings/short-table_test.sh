#!/usr/bin/env bash
# Try recordings/short-table.sh on tables written by hand. Outages, verdicts, alerts and minutes are made up:
# there is no outage 91 or 92, and MadeUpRed is no verdict, so no line here can be taken for a result. The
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
printf 'format: 1\nname: made-up one\nbreaks: x\n' >"$tmp/specs/faults/091.yaml"
printf 'name: made-up two\n' >"$tmp/specs/faults/092.yaml"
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

a=$(row 091 stack-defaults MadeUpRed MadeUpGone '41, 41')
b=$(row 091 awesome MadeUpBlue MadeUpStuck '53, 59')
c=$(row 092 stack-defaults 'MadeUpGrey (93 rules not judged), MadeUpGrey (94 rules not judged)' - '-, -')
d=$(row 092 awesome MadeUpBlue MadeUpSlow '67, 67')
# The two lines that head the table name the columns and the two rule sets.
head='| outage | what broke | kube-prometheus-stack | alert | minutes | awesome-prometheus-alerts | alert | minutes |
|---|---|---|---|---|---|---|---|'
usual="$head"'
| 91 | made-up one | MadeUpRed | `MadeUpGone` | 41 | MadeUpBlue | `MadeUpStuck` | 53, 59 |
| 92 | made-up two | MadeUpGrey (93, 94 rules not judged) | - | - | MadeUpBlue | `MadeUpSlow` | 67 |'
table "$a" "$b" "$c" "$d"
gives "two outages" "$usual"
# A row that is not scored, and a row of an older bed, stay out, whatever they say.
table "$(row 091 stack-defaults MadeUpOld MadeUpOld 3 'another bed')" "$a" \
  "$(row 091 stack-defaults 'not scored' - -)" \
  "$(row 091 awesome MadeUpOld MadeUpOld 3 'another bed; the recordings disagree: alert')" "$b" "$c" "$d"
gives "rows that stay out" "$usual"
# The columns are found by their names.
table "$a" "$b" "$c" "$d"
awk -F'\t' -v OFS='\t' '{first = $1; for (i = 1; i < NF; i++) $i = $(i + 1); $NF = first; print}' \
  "$tmp/table.tsv" >"$tmp/moved" && mv "$tmp/moved" "$tmp/table.tsv"
gives "the columns in another order" "$usual"

# Recordings that differ in their times alone have a row each. Their minutes are listed in the order of the rows.
note='the recordings disagree: alert_time'
table "$(row 091 stack-defaults MadeUpRed MadeUpGone 41 "$note")" \
  "$(row 091 stack-defaults MadeUpRed MadeUpGone 48 "$note")" "$b" "$c" "$d"
gives "two rows that differ in the minutes" "${usual/| 41 |/| 41, 48 |}"
# Also with three: two the same and one other are listed, all three.
table "$(row 091 stack-defaults MadeUpRed MadeUpGone '41, 41' "$note")" \
  "$(row 091 stack-defaults MadeUpRed MadeUpGone 48 "$note")" "$b" "$c" "$d"
gives "three recordings" "${usual/| 41 |/| 41, 41, 48 |}"
# "*" says that the verdict would change if pending alerts counted as known. It is not another verdict, and
# the mark stays, whichever recording has it.
starred=${usual/| MadeUpRed |/| MadeUpRed* |}
table "$(row 091 stack-defaults 'MadeUpRed*, MadeUpRed' MadeUpGone '41, 41')" "$b" "$c" "$d"
gives "the mark on the first recording" "$starred"
table "$(row 091 stack-defaults MadeUpRed MadeUpGone 41 "$note")" \
  "$(row 091 stack-defaults 'MadeUpRed*' MadeUpGone 41 "$note")" "$b" "$c" "$d"
gives "the mark on the second row" "$starred"
# "(target changed)" stays as written, also behind a count of rules, which goes.
changed=${usual/| MadeUpRed |/| MadeUpRed (target changed) |}
table "$(row 091 stack-defaults 'MadeUpRed (target changed)' MadeUpGone 41 "$note")" \
  "$(row 091 stack-defaults 'MadeUpRed (target changed)' MadeUpGone 41 "$note")" "$b" "$c" "$d"
gives "a changed target on both recordings" "$changed"
table "$a" "$b" "$(row 092 stack-defaults 'MadeUpGrey (93 rules not judged) (target changed)' - -)" "$d"
gives "a changed target behind a number of rules" "${usual/(93, 94 rules not judged)/(93 rules not judged) (target changed)}"
# The PRD: "silent" is always shown with the number of rules that could not be judged. It is one number if
# every recording has it, or else all of them in their order, also when they come from two rows.
table "$a" "$b" "$(row 092 stack-defaults 'MadeUpGrey (93 rules not judged)' - '-, -')" "$d"
gives "one number of rules for both recordings" "${usual/93, 94/93}"
table "$a" "$b" "$(row 092 stack-defaults 'MadeUpGrey* (93 rules not judged)' - - "$note")" \
  "$(row 092 stack-defaults 'MadeUpGrey (95 rules not judged)' - - "$note")" "$d"
gives "two rows with two numbers of rules" "${usual/MadeUpGrey (93, 94/MadeUpGrey* (93, 95}"

table "$a" "$b" "$(row 092 stack-defaults silent - -)" "$d"
stops "silent without its number of rules" "outage 92: stack-defaults is silent without the number of rules that could not be judged"

needs='so this row needs a person'
table "$(row 091 stack-defaults 'MadeUpRed (target changed)' MadeUpGone 41 "$note")" \
  "$(row 091 stack-defaults MadeUpRed MadeUpGone 41 "$note")" "$b" "$c" "$d"
stops "a changed target on one recording alone" "outage 91: the recordings of stack-defaults have different"
table "$a" "$(row 091 stack-defaults MadeUpBlue MadeUpGone 41)" "$b" "$c" "$d"
stops "two rows with two verdicts" "outage 91: the recordings of stack-defaults have different verdicts or alerts, $needs"
table "$a" "$b" "$(row 091 awesome MadeUpBlue MadeUpOther 53)" "$c" "$d"
stops "two rows with two alerts" "outage 91: the recordings of awesome have different verdicts or alerts, $needs"
table "$a" "$b" "$c" "$(row 092 awesome 'MadeUpBlue, MadeUpGrey (93 rules not judged)' MadeUpSlow '67, 67')"
stops "two verdicts in one cell" "outage 92: the recordings of awesome"
table "$(row 091 stack-defaults MadeUpRed 'MadeUpGone, MadeUpOther' '41, 41')" "$b" "$c" "$d"
stops "two alerts in one cell" "outage 91: the recordings of stack-defaults"

table "$a" "$b" "$c"
stops "a set that is missing" "outage 92 has no scored row for awesome"
table "$a" "$b" "$c" "$(row 092 awesome 'not scored' - -)"
stops "a set without a scored row" "outage 92 has no scored row for awesome"
table "$a" "$b" "$c" "$(row 092 awesome MadeUpBlue MadeUpSlow 67 'another bed')"
stops "a set with rows of an older bed alone" "outage 92 has no scored row for awesome"
table "$a" "$b" "$(row 092 stack-defaults 'not scored' - -)" "$(row 092 awesome 'not scored' - -)"
stops "an outage without a scored row" "outage 92 has no scored row for stack-defaults"
table "$a" "$b" "$(row 093 stack-defaults MadeUpGrey - -)" "$(row 093 awesome MadeUpGrey - -)"
stops "an outage without a fault file" "no name for outage 93 in specs/faults"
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
