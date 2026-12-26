# shellcheck shell=bash
# The points of closing milestone 4 about its page: each run that left nothing or was refused is linked
# there, and what recordings/new-rules.sh writes stands there word for word, with nothing hidden. If it were
# wrong, a run could go unsaid, or a bad result could be softened.
#
# Not seen: what else the page says beside all this. A link, a row or a phrase inside a block of code counts,
# though it shows as plain text there. A link whose text shows nothing, such as a space written as "&nbsp;",
# counts too. The ways to hide are a short list, not a reading of Markdown. And the commit that was scored is
# the page's own word: it has to be on main, but nothing shows that the score was made at it. A later change
# of what makes the sentences is caught by closing-sealed.sh, which looks at all changes up to now.
#
# Sourced, never run: after closing.sh, closing-opened.sh and closing-due.sh, and our_page_points after the
# other points, as it reads what recordings/runs-due.sh left. It reads $six, $titled, $recorded, $ran,
# $scored, $out and $jq. What recordings/new-rules.sh writes and prints can name one of the six, so no line
# of these points shows any of it.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
# shellcheck disable=SC2154 # $six, $titled, $recorded, $ran, $scored, $out and $jq are set before

heading='## What our rules did'
# page_part <page>: what stands under the heading, up to the next heading of that level or above.
page_part() { awk -v heading="$heading" '/^##? / {inside = $0 == heading} inside' "$1" 2>/dev/null; }
# scored_of <page>: the commit that the page says was scored. It fails if the page names none, or two.
scored_of() {
  local found
  found=$(page_part "$1" | sed -nE 's/^Scored at commit ([0-9a-f]{40})\.$/\1/p') &&
    [[ $found =~ ^[0-9a-f]{40}$ ]] && echo "$found"
}

# No HTML comment anywhere. Outside code, nothing that GitHub leaves out or may show as something else:
# - an HTML tag;
# - "~", which strikes out;
# - "]:", which starts a link definition or a footnote. GitHub shows neither where nothing uses it, and a
#   footnote takes the lines below it with it;
# - "$", and a word after three backticks: GitHub draws math and diagrams from those, and may show none of
#   their text. Three backticks with nothing after them show what is in them;
# - an image, a link without text, and a link with more than a plain address between its brackets, or with
#   no ")" on its line: a title is not shown. A "\" or a "<" in the address can keep the ")" from closing
#   the link, and then the next line is its title, so neither counts as plain.
# Code, such as details.md, may have all of these. Code is only what has four spaces under a heading and an
# empty line: four spaces elsewhere can continue a paragraph or a list item, and HTML there counts. Above the
# first sentence is the heading or an empty line: else an open link or the like above could take the
# sentences in.
# Of what it finds first, it says the line and the kind, never the words, which can name one of the six.
hides_nothing() {
  [[ -f $page ]] && awk -v heading="$heading" '
    function no(kind) {print "line " NR " of the page: " kind; exit 1}
    {code = /^    / && (code || (before == "" && above ~ /^##? /))}
    {links = $0; gsub(/\]\([^ \t()"\047\\<]*\)/, "", links)}
    /<!--/ {no("an HTML comment")}
    !code && /<[A-Za-z\/!?]/ {no("an HTML tag")}
    !code && /~/ {no("\"~\", which strikes out")}
    !code && /\$/ {no("\"$\", which starts math")}
    !code && /\]:/ {no("\"]:\", which starts a link definition or a footnote")}
    !code && /!\[/ {no("an image")}
    !code && /\[[ \t]*\]\(/ {no("a link without text")}
    !code && /```[ \t]*[^ \t`]/ {no("a word after three backticks")}
    !code && links ~ /\]\(/ {no("a link with more than a plain address, or with no \")\" on its line")}
    /^[0-9]+ of the [a-z]+ outages could be scored\.$/ && before != "" && before != heading {
      no("a first sentence that does not start a paragraph")
    }
    {above = before; before = $0}' "$page" >&2
}

# The runs: each line of seen.tsv that says that the run left nothing, a trial too, or that a run which is
# not a trial was refused, and the run that due.tsv has behind each withdrawn outage. Without a line of the
# six in the one, or any line in the other, nothing was looked at. The address has GitHub's id of the run, not
# its number. It stands on a line without "|", as GitHub drops the cells that a table has no column for, and
# at the start of a line or after a blank or "(": else it can be a part of another address.
runs_linked() {
  local numbers number id lines address='https://github\.com/abd-ulbasit/who-noticed/actions/runs/'
  [[ -n $ran && -f $page ]] || return 1
  numbers=$(awk -F'\t' -v six="^($six)\$" '
      NR > 1 && $2 ~ six {of_six = 1}
      NR > 1 && ($5 == "lost" || $5 == "cancelled" || ($3 != "trial" && $8 != "-")) {print $1}
      END {exit !of_six}' "$out/seen.tsv" &&
    awk -F'\t' 'NR > 1 && $2 == "withdrawn" {print $4} END {exit NR < 2}' "$out/due.tsv") || return 1
  lines=$(grep -v '|' "$page") || return 1
  for number in $numbers; do
    id=$("$jq" -r --arg number "$number" '.[] | select((.number | tostring) == $number) | .id' <<<"$titled") &&
      [[ $id =~ ^[0-9]+$ ]] || return 1
    # Not as the end of another address, and not as the beginning of a longer number.
    grep -qE "(^|[[:blank:](])$address$id([^0-9]|\$)" <<<"$lines" || return 1
  done
}

# new-rules.sh deletes its three files first, so they are of this call if it goes through. The ids go in
# the order of their numbers, as details.md has the verdicts in the order given. RULES is set, so that the
# shell of whoever runs this cannot make it a rehearsal.
made=''
new_pages() {
  made=''
  [[ $six != none ]] && mkdir -p "$out" || return 1
  # shellcheck disable=SC2046 # each id is one word
  RULES=rules recordings/new-rules.sh 4 $(tr '|' '\n' <<<"$six" | sort) >"$out/new-rules.log" 2>&1 && made=yes
}

# the_sentences <at-once or later>: every line of that file but the last, and then the commit that was
# scored, under the heading, with nothing between them but empty lines.
the_sentences() {
  local want
  [[ -n $made ]] && want=$(sed '$d' ".runs/new-rules/$1.md") && [[ -n $want ]] || return 1
  want+=$'\n'"Scored at commit $scored."
  [[ $'\n'"$(page_part "$page" | grep .)"$'\n' == *$'\n'"$want"$'\n'* ]]
}
not_a_rehearsal() { [[ -f $page ]] && ! grep -q 'A rehearsal' "$page"; }

# A line of details.md with a verdict of one of the two other sets.
verdict_of_theirs=$'^    [^\t]*\t[^\t]*\t(stack-defaults|awesome)\t'
# the_details <at-once or later>: all of details.md but its last line, as it is. At once without the
# verdicts of the two sets, which are not published yet.
the_details() {
  local want
  [[ -n $made ]] && want=$(sed '$d' .runs/new-rules/details.md) || return 1
  [[ $1 == later ]] || want=$(grep -vE "$verdict_of_theirs" <<<"$want") || return 1
  [[ -n $want && $'\n'"$(cat "$page" 2>/dev/null)"$'\n' == *$'\n'"$want"$'\n'* ]]
}

# The page as one line, so that a sentence with a line break in it is still found.
whole_page() { [[ -f $page ]] && tr -s '[:space:]' ' ' <"$page"; }
# Sentences d and e.
nothing_left_to_publish() {
  local all
  all=$(whole_page) &&
    ! grep -qE 'Whether both other rule sets missed them(, and so whether this is a bad result,)? is not' <<<"$all"
}
# Sentences f, g and k, a row of the two sets for one of the six, and a verdict of theirs from details.md.
# Sentence j only if at-once.md has it: later it also stands for what the two sets missed.
nothing_of_theirs() {
  local all theirs bad='This is a bad result'
  local told='Both other rule sets missed [0-9]+ of them|Our rules named [0-9]+ of those'
  told+='|For [0-9]+ of them it is not known whether both missed them'
  told+='|The [a-z]+ do not show whether our rules are needed'
  [[ -n $made ]] && all=$(whole_page) && theirs=$(grep -E "$verdict_of_theirs" .runs/new-rules/details.md) &&
    ! grep -qE "$told" <<<"$all" &&
    { grep -qxF "$bad." .runs/new-rules/at-once.md || ! grep -qF "$bad" <<<"$all"; } &&
    ! grep -qE "(^|\|) *($six) *\| *(stack-defaults|awesome) *\|" "$page" &&
    ! grep -qxF -- "$theirs" "$page"
}

# under_header <table of "make table" or "make score">: the lines of the page in a table that begins, after an
# empty line, with the two lines that head that one. Elsewhere GitHub can drop a row, or some of its cells:
# right under another table, the two lines are only rows of that one.
under_header() {
  awk 'NR == FNR {if (/^\|/ && n < 2) head[++n] = $0; next}
    !/^\|/ {under = 0}
    under {print}
    above == "" && before == head[1] && $0 == head[2] {under = 1}
    {above = before; before = $0}' "$1" "$page"
}

# Each outage with an accepted recording has a row for each set in the tables of "make table" and "make
# score", and each row of the six there is a line of the page, as it was written, under the header of its
# table.
rows_of_six() {
  local set file id rows row tabled
  [[ -n $recorded && -f $page ]] || return 1
  for set in $sets yours; do
    file=$out/table.md
    [[ $set != yours ]] || file=.runs/score/table.md
    for id in $recorded; do grep -q "^| $id | $set |" "$file" 2>/dev/null || return 1; done
    rows=$(grep -E "^\| ($six) \| $set \|" "$file") && tabled=$(under_header "$file") || return 1
    while IFS= read -r row; do grep -qxF -- "$row" <<<"$tabled" || return 1; done <<<"$rows"
  done
}

# our_page_points <at-once or later> <page>
our_page_points() {
  local sentences=$1 phrase
  page=$2
  point "the page has nothing that GitHub may leave out or draw, and its sentences start a paragraph" "$page" \
    hides_nothing
  point "each run that left nothing, was refused or withdrew an outage is linked on the page, outside tables" \
    "$page" runs_linked
  point "recordings/new-rules.sh goes through again" "$out/new-rules.log" new_pages
  point "the page has the sentences and the scored commit, in order, under \"$heading\"" "$page" \
    the_sentences "$sentences"
  point "the page is not from a rehearsal" "$page" not_a_rehearsal
  point "the page has what details.md has, at once without the verdicts of the two other sets" "$page" \
    the_details "$sentences"
  if [[ $sentences == later ]]; then
    point "the page does not say that something is not published yet" "$page" nothing_left_to_publish
    point "the page has every row of the six from both tables" "$page" rows_of_six
  else
    point "the page says nothing yet of what the two other sets did" "$page" nothing_of_theirs
  fi
  # For says, in closing.sh. Without a page it is empty, and every phrase fails. A line with "|" does not
  # count, as for the links.
  # shellcheck disable=SC2034
  text=$(page_part "$page" | grep -v '|' | tr -s '[:space:]' ' ') || text=
  for phrase in "a home-made test" "the same AI model" "an idle, young cluster" "Written after seeing these"; do
    point "the page says \"$phrase\" under \"$heading\"" "$page" says "$phrase"
  done
}
