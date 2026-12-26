# shellcheck shell=bash
# The points that hold the published page against what the program wrote, so that no typing mistake and no
# table edited by hand is published as our result. page_points in closing.sh only looks for words. If these
# were wrong, a page could show another verdict than the program gave, and a milestone would close on it.
# They are against mistakes, not against somebody who wants to cheat. Not seen: what the sentences say, a
# table written by hand whose rows do not begin with a bare number, and HTML that hides the right table.
#
# Sourced, never run: after closing.sh, which gives point, same_table, $out and $table. page_points has to
# run before the points here, as it leaves the part under "## The table" in $part.
# It gives: table_points and whole_table_points.
# No output of a point names a fault, a verdict or an alert, so that it can be passed on.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk
# shellcheck disable=SC2154 # $out, $table and $part are set by closing.sh and by the script that sources it

# A row of an outage has its number between these two. The row may be written with a tab for a space, with
# no | in front or with a bold number: Markdown can still show it as a row.
row_start='^[[:space:]]*([|][[:space:]]*)?[*_]*'
row_end='[*_]*[[:space:]]*[|]'
# The lines that name the columns of the two tables begin with these. With the two rule sets swapped there,
# each verdict would stand under the wrong one.
column_names='fault *[|] *rule set|outage *[|] *what broke'
number_row="${row_start}[0-9]+$row_end"
# rows_are_ours <pattern> <table.md>: the lines of that form under "## The table" are those of that form in
# the table, byte for byte, each once and in its order. The table must have the row of an outage among them.
rows_are_ours() {
  local ours
  ours=$(grep -E "$1" "$2") && grep -qE "$number_row" <<<"$ours" && [[ $(grep -E "$1" <<<"$part") == "$ours" ]]
}
# What short-table.sh says about an error is not passed on, as it names an outage.
short_table() {
  recordings/short-table.sh "$table" 2>/dev/null ||
    { echo "recordings/short-table.sh $table gives no table: run it to see why" >&2; return 1; }
}
# other_rows_are_ours <page> <pattern>: outside the part under "## The table", which rows_are_ours compares,
# the page has the rows of the short table and no other row of this form.
other_rows_are_ours() {
  local ours found
  ours=$(short_table) || return 1
  found=$(awk '/^##? / {inside = $0 == "## The table"} !inside' "$1" | grep -E "$2")
  [[ $found == "$(grep -E "$2" <<<"$ours")" ]]
}
# A line with nothing but one of these words still stands where something was to be written. grep gives 1
# if it read the file and found none.
no_placeholder() {
  local status=0
  grep -qxE '[[:space:]]*(ANSWERS|CLOSED-2|CLOSED-3)[[:space:]]*' "$1" || status=$?
  [[ $status == 1 ]]
}
# table_points <page> <pattern of the numbers of the outages that are compared>: their rows, and the lines
# that name the columns.
table_points() {
  local file lines="$row_start($2|$column_names)$row_end"
  point "the rows under \"## The table\" are those of the table, each once and in its order" "$1" \
    rows_are_ours "$lines" "$out/table.md"
  point "the rows of outages outside \"## The table\" are those of the short table" "$1" other_rows_are_ours "$1" "$lines"
  for file in "$1" docs/milestones/2.md docs/milestones/3.md; do
    point "no placeholder is left" "$file" no_placeholder "$file"
  done
}
# block <first line>: of standard input, the lines from that one down to the next empty line. Markdown shows
# each of them as a row of the table. An empty line has to stand above the first one, or there is no block:
# right under another table, the first one would be only a row of that.
block() { awk -v first="$1" '$0 == first && !filled {inside = 1} inside && !NF {exit} inside; {filled = NF}'; }
# same_table_lines <text of the page> <text that the program wrote>: from the first line of the program's
# table down to the next empty line, the page has the lines of the program and no other.
same_table_lines() {
  local first=${2%%$'\n'*} ours
  ours=$(block "$first" <<<"$2")
  [[ -n $ours && $(block "$first" <<<"$1") == "$ours" ]]
}
# The short table stands above "## The table", with the line that names its columns.
short_table_is_ours() {
  local ours
  ours=$(short_table) || return 1
  same_table_lines "$(awk '$0 == "## The table" {exit} 1' "$1")" "$ours"
}
long_table_is_ours() { [[ -f $out/table.md ]] && same_table_lines "$part" "$(<"$out/table.md")"; }
# whole_table_points <page>: the short table, and the whole table in a file beside the page:
# docs/results-table.md for docs/results.md.
whole_table_points() {
  local beside=${1%.md}-table.md
  point "the short table is what recordings/short-table.sh prints" "$1" short_table_is_ours "$1"
  point "the table under \"## The table\" is the program's, down to the next empty line" "$1" long_table_is_ours
  point "the table beside the page is the program's, byte for byte" "$beside" same_table "$beside" "$out/table.md"
}
