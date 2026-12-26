# shellcheck shell=bash
# The part of close-milestone-4_test.sh about the page: what stands in the made-up repository for it, and in
# page_cases one plant for each half sentence of those points. It is apart so that each file can be read
# by itself. If a case here were wrong, a point of closing-page.sh could pass for a page that softens a
# result or leaves out a run.
#
# Sourced, never run. It uses the functions of the test and its $scored, $asked, $skipped, $over, $repo,
# $jq, $out and $status.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk, jq or grep, not by the shell
# shellcheck disable=SC2154 # those are set by the test
# shellcheck disable=SC2329 # many functions are called only through the arguments of another
# shellcheck disable=SC2034 # the test reads $failed

# What new-rules.sh writes, the two tables, and a page for each of the two days. The page names $scored as
# the commit that was scored. That of new-rules.sh is the one it ran at, which is another.
fill_pages() {
  local id set then=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
  mkdir -p case/new-rules .runs/score
  {
    printf '| fault | rule set | verdict |\n|---|---|---|\n'
    for id in 04 19 20 21 22 23; do
      for set in stack-defaults awesome; do printf '| %s | %s | MadeUp |\n' "$id" "$set"; done
    done
    # A second recording that disagrees has a row of its own.
    printf '| 19 | awesome | MadeUp again |\n'
  } >.runs/milestone-4/table.md
  cp ours.md .runs/score/table.md

  printf '%s\n' '5 of the six outages could be scored.' 'Our rules named 3 of them.' >case/new-rules/at-once.md
  cp case/new-rules/at-once.md case/new-rules/later.md
  echo 'Whether both other rule sets missed them is not published yet.' >>case/new-rules/at-once.md
  printf '%s\n' 'Both other rule sets missed 2 of them. Our rules named 1 of those.' \
    'For 1 of them it is not known whether both missed them.' >>case/new-rules/later.md
  for set in at-once later; do
    printf '%s\n' 'False alarms of our rules in 20.5 hours with nothing broken: 2.' 'Six outages prove little.' \
      "Scored at commit $then." >>"case/new-rules/$set.md"
  done
  {
    printf '# The alerts behind the verdicts and the numbers\n\n## Verdicts\n\n'
    printf '    outage\trecording\trule set\tverdict\talert\n'
    printf '    19\t19-a\t%s\tsilent\tMadeUp\n' stack-defaults awesome ours
    printf '    24\t-\t-\tno accepted recording\t-\n\n## False alarms of our rules\n\n'
    # Code may hold what a page may not.
    printf '    MadeUp\t{"created_by_kind":"<none>","summary":"~5 <b>"}\n'
    printf '    MadeUp\t{"summary":"[1]: ~5 <b>"}\n'
    printf '    MadeUp\t{"summary":"$5 ![a](b \\"c\\") [](d) ```math"}\n\nScored at commit %s.\n' "$then"
  } >case/new-rules/details.md

  page_of later >page-published.md
  page_of at-once >page-at-once.md
}
# page_of <at-once or later>
page_of() {
  printf '# Milestone 4\n\n## What our rules did\n\n'
  sed '$d' "case/new-rules/$1.md"
  printf 'Scored at commit %s.\n\n' "$scored"
  printf '%s\n' 'It is a home-made test. One person did not write the rules: the same AI' \
    'model did. It is an idle, young cluster. The 18 stand under "Written after seeing these".' ''
  printf -- '- https://github.com/abd-ulbasit/who-noticed/actions/runs/%s\n' 1020 1024
  echo
  if [[ $1 == later ]]; then
    cat .runs/milestone-4/table.md
    echo
    cat .runs/score/table.md
    echo
    sed '$d' case/new-rules/details.md
  else
    grep '^| [0-9]* | yours |' .runs/score/table.md
    echo
    sed '$d' case/new-rules/details.md | grep -vE $'\t(stack-defaults|awesome)\t'
  fi
  printf '\n## Next\n\nMore words.\n'
}

page_cases() {
  # paged <-at-once or -published> command...: a fresh copy with that page as page.md, changed by the command.
  paged() {
    madeup
    # Outside the subshell, where setting $failed is not lost.
    (cd "$repo" && echo "$scored" >case/scored && cp "page$1.md" page.md && "${@:2}") || failed=1
  }
  # page_plant <-at-once or -published> <case> <lines> command...
  page_plant() {
    paged "$1" "${@:4}"
    expect "$2" "$3" "$1" page.md
  }
  page_passes() {
    paged "$1" "${@:3}"
    closing "$1" page.md
    local points=48
    [[ $1 == -published ]] || points=47
    [[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == "$points" && $out != *"Not looked at: the page"* ]] ||
      report_case "$2"
  }
  # turn <text> <other>: the text stands once in page.md, and the other takes its place.
  turn() {
    "$jq" -Rsj --arg text "$1" --arg other "$2" 'split($text)
      | if length == 2 then join($other) else error("not once on the page: \($text)") end' page.md >page.new &&
      mv page.new page.md
  }
  # drop <line>: without the line that is exactly this.
  drop() {
    grep -qxF -- "$1" page.md || { echo "not a line of the page: $1" >&2; return 1; }
    grep -vxF -- "$1" page.md >page.new
    mv page.new page.md
  }
  add() { printf '%s\n' "$@" >>page.md; }

  # A case whose change does not apply fails the test.
  local was=$failed change
  for change in turn drop; do
    failed=0
    paged -published "$change" "no such text" other 2>/dev/null
    ((failed)) || { echo "FAIL: a case whose $change does not apply passes" >&2; was=1; }
  done
  failed=$was

  heading='## What our rules did'
  hidden="the page has nothing that GitHub may leave out or draw, and its sentences start a paragraph"
  hidden=$(fail "$hidden" page.md)
  linked="each run that left nothing, was refused or withdrew an outage is linked on the page, outside tables"
  linked=$(fail "$linked" page.md)
  again_fails=$(fail "recordings/new-rules.sh goes through again" .runs/milestone-4/new-rules.log)
  sentences=$(fail "the page has the sentences and the scored commit, in order, under \"$heading\"" page.md)
  rehearsal=$(fail "the page is not from a rehearsal" page.md)
  details=$(fail "the page has what details.md has, at once without the verdicts of the two other sets" page.md)
  not_yet=$(fail "the page does not say that something is not published yet" page.md)
  no_rows=$(fail "the page has every row of the six from both tables" page.md)
  told=$(fail "the page says nothing yet of what the two other sets did" page.md)
  says_not() { fail "the page says \"$1\" under \"$heading\"" page.md; }
  no_commit=$(fail "stand-in: the sealed points of the scored commit" HEAD)
  phrases=$(all "$(says_not "a home-made test")" "$(says_not "the same AI model")" \
    "$(says_not "an idle, young cluster")" "$(says_not "Written after seeing these")")

  page_passes -published "the published page that passes" true
  page_passes -at-once "the page at once that passes" true
  RULES=elsewhere page_passes -published "the RULES of whoever runs it do not count" true
  grep -q 'fault 19 is withdrawn' "$repo/.runs/milestone-4/new-rules.log" || report_case "what new-rules.sh said"
  madeup
  # A relative path: the random name of $tmp can hold two digits that look like an id.
  closing -published no-page.md
  [[ $status == 1 && $(grep -c '^FAIL.*no-page.md$' <<<"$out") == 11 ]] || report_case "no such page"

  # Nothing is hidden.
  comment() { turn "$heading" $'<!--\n'"$heading" && add '-->'; }
  page_plant -published "the part in an HTML comment" "$hidden" comment
  page_plant -published "a comment in a code block" "$hidden" add '    <!--'
  collapsed() { turn "$heading" $'<details>\n\n'"$heading" && add '</details>'; }
  page_plant -published "the part collapsed" "$hidden" collapsed
  page_plant -published "a phrase struck out" "$hidden" turn "It is a home-made test." "~~It is a home-made test.~~"
  page_plant -at-once "struck out with one tilde" "$hidden" turn "Scored at commit $scored." \
    "Scored at commit $scored."$'\n\n~'
  page_plant -published "an HTML tag in a line" "$hidden" add 'Not <del>a bad result</del>.'
  # A footnote that nothing refers to is not shown, and takes in the lines below it.
  page_plant -published "the sentences as part of a footnote" "$hidden" turn "$heading"$'\n\n' "$heading"$'\n\n[^1]: old\n'
  page_passes -published "the sentences right under the heading" turn "$heading"$'\n\n' "$heading"$'\n'
  # An inline link that is not closed here takes the lines below into its title, which is not shown.
  page_plant -published "words right above the first sentence" "$hidden" \
    turn "$heading"$'\n\n' "$heading"$'\n\n[more](#next "\n'
  # Four spaces make code only under a heading and an empty line.
  page_plant -published "a tag with four spaces after words" "$hidden" \
    add '' '## Next' 'Some words about it.' '    <details>'
  page_plant -published "a tag in a list item" "$hidden" add '' '- runs' '' '    <details>'
  page_plant -published "a tag with three spaces under a heading" "$hidden" add '' '## Next' '' '   <details>'

  # Math and diagrams: GitHub draws them, and may show none of their text. fenced <first line> <last line>
  # puts the two around the sentences.
  fenced() {
    turn "$heading"$'\n\n' "$heading"$'\n'"$1"$'\n\n' &&
      turn "Scored at commit $scored." "Scored at commit $scored."$'\n\n'"$2"
  }
  page_plant -published "the sentences in a math block" "$hidden" fenced $'```math\n\\phantom{' $'}\n```'
  page_plant -published "the sentences in a diagram" "$hidden" \
    fenced $'```mermaid\nflowchart LR\naccDescr {' $'}\nA --> B\n```'
  page_plant -published "math after a space, in a quote" "$hidden" add '> ``` math' '> x' '> ```'
  page_plant -published "math between dollars" "$hidden" \
    turn "It is a home-made test." 'It is a home-made test. $\phantom{x}$'
  page_passes -published "a block of code with no word after its backticks" add '```' 'pick -> open' '```'
  # A link title is not shown.
  page_plant -published "words in a link title" "$hidden" add '[more](#next "MadeUp")'
  page_plant -published "a quoted address alone" "$hidden" add '[more]("MadeUp")'
  page_plant -published "a quoted address alone, one quote" "$hidden" add "[more]('MadeUp')"
  page_plant -published "a row in a link title of several lines" "$hidden" \
    add '' '[more](#next "' '| 23 | awesome | MadeUp |' '")'
  page_plant -published "a link title on the next line" "$hidden" add '[more](#next' '"MadeUp")'
  page_plant -published "an image" "$hidden" add '![MadeUp](x.png)'
  # A backslash, or "<", can keep a ")" from closing the link, and then the next line is its title.
  titled_next() { drop "- $lost" && add '' "[more]($1" "'$lost')"; }
  lost=https://github.com/abd-ulbasit/who-noticed/actions/runs/1024
  # The address after a quote is no link either, so two points see these.
  unlinked=$(all "$hidden" "$linked")
  page_plant -published "a run in a title after a backslash" "$unlinked" titled_next '#a\)'
  page_plant -published "a run in a title after an angle bracket" "$unlinked" titled_next '<)>'
  phrase_titled() {
    turn "It is a home-made test. " "" &&
      turn "$heading"$'\n\n' "$heading"$'\n\n[more](#a\\)\n"It is a home-made test")\n\n'
  }
  page_plant -published "a phrase only in a title after a backslash" "$hidden" phrase_titled

  # The point says which line and what kind, and not the words of the line, which can name one of the six.
  # named <case> <kind> <line>...: the lines end the page, and the last of them is the one that is named.
  named() {
    paged -published add '' "${@:3}"
    closing -published page.md
    grep -qxF "line $(grep -c '' "$repo/page.md") of the page: $2" <<<"$out" && [[ $status == 1 && $out != *unsaid* ]] ||
      report_case "$1"
  }
  named "names a comment" "an HTML comment" 'unsaid <!--'
  named "names a tag" "an HTML tag" 'unsaid <br>'
  named "names a tilde" '"~", which strikes out' 'unsaid ~'
  named "names a dollar" '"$", which starts math' 'unsaid $'
  named "names a definition" '"]:", which starts a link definition or a footnote' '[unsaid]: x'
  named "names an image" "an image" '![unsaid](x.png)'
  named "names a link without text" "a link without text" '[ ](unsaid)'
  named "names a block of code" "a word after three backticks" '```unsaid'
  named "names a link" 'a link with more than a plain address, or with no ")" on its line' '[more](#unsaid "x")'
  paged -published turn "$heading"$'\n\n' "$heading"$'\n\nunsaid\n'
  closing -published page.md
  # The heading, the empty line and "unsaid" are lines 3 to 5.
  grep -qxF "line 6 of the page: a first sentence that does not start a paragraph" <<<"$out" ||
    report_case "names the first sentence"

  # The runs.
  titled_link() { drop "- $lost" && add '' "[more](#next \"$lost\")"; }
  page_plant -published "a run linked only in a link title" "$unlinked" titled_link
  no_text() { drop "- $lost" && add "- [ ]($lost)"; }
  page_plant -published "a run linked only by a link without text" "$hidden" no_text
  worded() { drop "- $lost" && add '' "\`\`\` text $lost" '```'; }
  page_plant -published "a run linked only after the word of a block of code" "$hidden" worded
  celled() { drop "- $lost" && add '' '| run |' '|---|' "| left nothing | $lost |"; }
  page_plant -published "a run linked only in a cell that the table does not have" "$linked" celled
  page_plant -published "a lost run that the page does not link" "$linked" drop "- $lost"
  # GitHub shows no link definition and no footnote that nothing uses.
  defined() { drop "- $lost" && add '' "[lost]: $lost"; }
  page_plant -published "a run linked only by a link definition" "$hidden" defined
  # The footnote's line also ends the table, so the row is not under its header any more.
  page_plant -published "a row in a footnote" "$(all "$hidden" "$no_rows")" \
    turn '| 23 | awesome | MadeUp |' $'[^1]: old\n| 23 | awesome | MadeUp |'
  cancelled() { kept cancelled && drop "- $lost"; }
  page_plant -at-once "a cancelled run that the page does not link" "$linked" cancelled
  withdrew=https://github.com/abd-ulbasit/who-noticed/actions/runs/1020
  page_plant -published "the trial that withdrew an outage is not linked" "$linked" drop "- $withdrew"
  page_plant -published "a link that is the beginning of another number" "$linked" turn "$lost" "${lost}0"
  page_plant -published "a link to another repository" "$linked" turn "$lost" "${lost/abd-ulbasit/other}"
  page_plant -published "a run only in the query of another address" "$linked" \
    turn "- $lost" "- [more](https://example.com/?u=$lost)"
  page_plant -published "a run only in the path of another address" "$linked" \
    turn "- $lost" "- [more](https://example.com/$lost)"
  page_passes -published "a run's address at the start of a line" turn "- $lost" "$lost"
  page_passes -published "a link inside a link of Markdown" turn "- $lost" "- [the run]($lost) left nothing"
  refused() { columns case/seen.tsv "\$1 == $1 && \$2 == \"$2\" {\$8 = \"$3\"} {print}"; }
  page_plant -published "a refused full run that is not linked" "$linked" refused 22 19 other
  page_plant -published "a refused quiet run that is not linked" "$linked" refused 23 quiet machine
  page_plant -published "a full run refused for the outage that is not linked" "$linked" refused 22 19 outage
  page_plant -published "a quiet run refused for an outage that is not linked" "$linked" \
    refused 23 quiet outage:19
  linked_too() { refused 22 19 other && add "${lost%1024}1022"; }
  page_passes -published "a refused full run that is linked" linked_too
  quiet_lost() { seen 23 quiet full lost; }
  page_plant -published "a lost quiet run that is not linked" "$linked" quiet_lost
  elsewhere_lost() { printf '23\tquiet\tfull\tside\tlost\tno\t-\t-\n' >>case/seen.tsv; }
  page_plant -published "a lost quiet run from another branch that is not linked" "$linked" elsewhere_lost
  page_plant -published "a cancelled trial of one of the six that is not linked" "$linked" \
    seen 21 19 trial cancelled
  page_plant -published "a lost quiet trial that is not linked" "$linked" seen 21 quiet trial lost
  trial_linked() { seen 21 19 trial cancelled && add "${lost%1024}1021"; }
  page_passes -published "a cancelled trial that is linked" trial_linked
  page_passes -published "a refused trial that withdrew nothing needs no link" refused 21 quiet other
  no_id() { columns case/due.tsv '$1 == 24 {$4 = "99"} {print}'; }
  page_plant -published "a withdrawal by a run that GitHub does not have" "$linked" no_id
  page_plant -published "no line of the six in seen.tsv, with a page" "$(all "$asked" "$skipped" "$linked")" \
    columns case/seen.tsv 'NR == 1 || $2 == "quiet"'
  page_plant -published "an empty due.tsv, with a page" "$(all "$over" "$linked")" cp /dev/null case/due.tsv

  # The sentences.
  page_plant -published "new-rules.sh fails" "$(all "$again_fails" "$sentences" "$details")" touch case/new-rules-fails
  page_plant -at-once "new-rules.sh fails, at once" "$(all "$again_fails" "$sentences" "$details" "$told")" \
    touch case/new-rules-fails
  page_plant -published "an empty later.md" "$sentences" cp /dev/null case/new-rules/later.md
  page_plant -published "one word changed" "$sentences" turn "Our rules named 3 of them." "Our rules found 3 of them."
  a='Six outages prove little.' b='False alarms of our rules in 20.5 hours with nothing broken: 2.'
  page_plant -published "two sentences in another order" "$sentences" turn "$b"$'\n'"$a" "$a"$'\n'"$b"
  page_plant -at-once "a sentence in between" "$sentences" turn "$a" $'That is not bad.\n'"$a"
  page_plant -published "a sentence left out" "$sentences" drop "$b"
  page_plant -published "words on the line of a sentence" "$sentences" turn "$a" "$a Or do they?"
  page_passes -published "empty lines between the sentences" turn "$b"$'\n' "$b"$'\n\n'
  page_plant -published "no heading" "$(all "$no_commit" "$sentences" "$phrases")" drop "$heading"
  page_plant -published "another heading" "$(all "$no_commit" "$sentences" "$phrases")" turn "$heading" "## Results"
  page_plant -published "no scored commit" "$(all "$no_commit" "$sentences")" drop "Scored at commit $scored."
  page_plant -published "a scored commit that is not a full SHA" "$(all "$no_commit" "$sentences")" \
    turn "$scored" "${scored:0:12}"
  page_plant -published "two scored commits" "$(all "$no_commit" "$sentences")" \
    turn "Scored at commit $scored." "Scored at commit $scored."$'\n'"Scored at commit ${scored//c/d}."
  # The script takes the commit from the page: the sealed points get it.
  page_plant -published "another commit on the page" "$no_commit" turn "$scored" "${scored//c/d}"
  # Without a commit on the page, the one that is checked out does not stand in.
  unnamed() { drop "Scored at commit $scored." && git rev-parse HEAD >case/scored; }
  page_plant -published "no scored commit, and the sealed points would pass the one checked out" \
    "$(all "$no_commit" "$sentences")" unnamed
  page_plant -published "a page from a rehearsal" "$(all "$no_commit" "$sentences" "$rehearsal")" \
    turn "Scored at commit $scored." "A rehearsal with other rules than ours, at commit $scored."
  page_plant -published "a rehearsal elsewhere on the page" "$rehearsal" add 'A rehearsal with other rules.'

  # The details.
  line=$'    19\t19-a\tours\tsilent\tMadeUp'
  page_plant -published "a line of details.md left out" "$details" drop "$line"
  page_plant -at-once "a line of details.md left out, at once" "$details" drop "$line"
  page_plant -published "the verdicts of the two sets left out" "$details" \
    drop $'    19\t19-a\tawesome\tsilent\tMadeUp'
  page_plant -published "an empty details.md" "$details" cp /dev/null case/new-rules/details.md
  page_plant -at-once "an empty details.md, at once" "$(all "$details" "$told")" cp /dev/null case/new-rules/details.md

  # Published: nothing is left unsaid.
  page_plant -published "sentence d is still there" "$not_yet" add \
    'Whether both other rule sets missed them, and so whether this is a bad result, is not published yet.'
  page_plant -published "sentence e is still there, with a line break" "$not_yet" add \
    'Whether both other rule sets missed them is' 'not published yet.'
  page_plant -published "a row of the two sets left out" "$no_rows" drop '| 23 | awesome | MadeUp |'
  page_plant -published "the second row of an outage left out" "$no_rows" drop '| 19 | awesome | MadeUp again |'
  page_plant -published "a row of our rules left out" "$no_rows" turn '| 23 | yours | MadeUp |' ''
  page_plant -published "a row of stack-defaults left out" "$no_rows" drop '| 23 | stack-defaults | MadeUp |'
  page_plant -published "a row changed" "$no_rows" turn '| 22 | awesome | MadeUp |' '| 22 | awesome | Made |'
  page_plant -published "no table of make table" "$no_rows" rm .runs/milestone-4/table.md
  page_plant -published "no table of make score" "$no_rows" rm .runs/score/table.md
  no_row() { sed -i.bak '/^| 23 | yours |/d' .runs/score/table.md; }
  page_plant -published "an outage without a row in a table" "$no_rows" no_row
  page_passes -published "a row of another fault left out" drop '| 04 | awesome | MadeUp |'
  # A table with fewer columns than the row has drops the verdict.
  page_plant -published "the rows under a narrower header" "$no_rows" \
    turn $'| fault | rule set | verdict |\n|---|---|---|' $'| fault |\n|---|'
  # Right under a narrower table, the two header lines are rows of it. above <last column of a header>
  above() { turn "| fault | rule set | $1 |" $'| a |\n|---|\n'"| fault | rule set | $1 |"; }
  page_plant -published "a narrower table right above the header" "$no_rows" above verdict
  page_plant -published "a narrower table right above the header of our rules" "$no_rows" above "our verdict"
  page_plant -published "the rows under other names of columns" "$no_rows" \
    turn '| fault | rule set | verdict |' '| fault | rule set | note |'
  moved() { turn $'| 23 | awesome | MadeUp |\n' '' && add '' '| 23 | awesome | MadeUp |'; }
  page_plant -published "a row outside its table" "$no_rows" moved

  # At once: nothing of the two sets.
  page_plant -at-once "sentence f at once" "$told" add 'Both other rule sets missed 2 of them.'
  page_plant -at-once "the second half of sentence f at once" "$told" add 'Our rules named 1 of those.'
  page_plant -at-once "sentence g at once" "$told" add 'For 1 of them it is not known whether' 'both missed them.'
  page_plant -at-once "sentence k at once" "$told" add 'The five do not show whether our rules are needed.'
  page_plant -at-once "a bad result at once, which at-once.md does not have" "$told" add 'This is a bad result.'
  # Above the last line of at-once.md, which is the commit.
  bad_at_once() {
    { sed '$d' case/new-rules/at-once.md && echo 'This is a bad result.' && tail -n 1 case/new-rules/at-once.md; } \
      >at-once.new &&
      mv at-once.new case/new-rules/at-once.md && page_of at-once >page.md
  }
  page_passes -at-once "a bad result at once, as at-once.md has it" bad_at_once
  page_plant -at-once "a row of the two sets at once" "$told" add '| 24 | stack-defaults | silent |'
  page_plant -at-once "a verdict of stack-defaults from details.md at once" "$told" \
    add $'    19\t19-a\tstack-defaults\tsilent\tMadeUp'
  page_plant -at-once "a row of theirs without the first bar" "$told" add '19 | awesome | silent'
  page_plant -at-once "a verdict of theirs from details.md at once" "$told" add $'    19\t19-a\tawesome\tsilent\tMadeUp'
  all_details() { sed '$d' case/new-rules/details.md >>page.md; }
  page_plant -at-once "all of details.md at once" "$told" all_details
  page_passes -at-once "a row of another fault at once" add '| 04 | awesome | silent |'

  # The words beside them.
  for phrase in "a home-made test" "idle, young cluster" "Written after seeing these"; do
    full=${phrase/#idle/an idle}
    page_plant -published "without: $full" "$(says_not "$full")" turn "$phrase" "so"
  done
  page_plant -published "without: the same AI model" "$(says_not "the same AI model")" turn $'AI\nmodel' "model"
  in_a_cell() { turn "It is a home-made test. " $'\n| a |\n|---|\n| b | It is a home-made test. |\n\n'; }
  page_plant -published "a phrase only in a cell that the table does not have" "$(says_not "a home-made test")" \
    in_a_cell
  elsewhere() { turn "It is a home-made test. " "" && add 'It is a home-made test.'; }
  page_plant -at-once "a phrase in another part of the page" "$(says_not "a home-made test")" elsewhere
}
