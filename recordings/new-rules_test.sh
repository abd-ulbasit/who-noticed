#!/usr/bin/env bash
# Try recordings/new-rules.sh on made-up folders. The cases of specs/new-rules.yaml, written by hand,
# decide the numbers and which sentences there are. The words are read from the table in specs/README.md,
# so that neither the script nor the table can change alone. Cases of its own, below, hold what that file
# cannot. jq and yq are the pinned ones. No network once they are here, no build and no recording.
# recordings/alarms.sh is a stand-in here. new-rules-seam_test.sh runs the real one.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
export LC_ALL=C
unset RULES # one from the caller would make every page a rehearsal
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "${tmp:?}"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq yq
jq=$root/.tools/bin/jq yq=$root/.tools/bin/yq

# A repository of one commit that is on origin/main, with the fault files of the ids 19 to 24.
repo=$tmp/repo
folder=$repo/.runs/milestone-9
new=$repo/.runs/new-rules
given=$repo/.runs/given # the two files that the stand-in for alarms.sh puts into "new"
mkdir -p "$repo/recordings" "$repo/scripts" "$repo/specs/faults" "$repo/.tools/bin"
cp "$root"/recordings/{new-rules,missed}.sh "$repo/recordings/"
cp "$root"/scripts/{get-tools.sh,tools.txt} "$repo/scripts/"
cp "$root/specs/limits.yaml" "$repo/specs/"
cp "$root/.gitignore" "$repo/"
ln -s "$jq" "$jq.sha256" "$yq" "$yq.sha256" "$repo/.tools/bin/"
touch "$repo"/specs/faults/{19,20,21,22,23,24}.yaml
# It notes what it was asked, and says a line as the real one does. With a file "fails" it says that and
# fails. It then leaves what lies in "new", so that a script that goes on would have files to read.
cat >"$repo/recordings/alarms.sh" <<'END'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
echo "$*, RULES: ${RULES-not set}" >.runs/given/asked
if [[ -f .runs/given/fails ]]; then cat .runs/given/fails >&2; exit 1; fi
rm -rf .runs/new-rules/{alarms,hours}.tsv
mkdir -p .runs/new-rules
for file in .runs/given/{alarms,hours}.tsv; do [[ ! -f $file ]] || cp "$file" .runs/new-rules/; done
echo "the alarms are in .runs/new-rules/, says the stand-in"
END
chmod +x "$repo/recordings/alarms.sh"
in_repo() {
  git -C "$repo" -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false -c maintenance.auto=false "$@"
}
# pushed: the commit that is checked out is now the newest on origin/main.
pushed() { in_repo update-ref refs/remotes/origin/main HEAD; }
in_repo init -q
in_repo add -A
in_repo commit -qm made-up
pushed
commit=$(in_repo rev-parse HEAD)

# empty_folder: what make table and runs-due.sh leave, and what the stand-in will put, with no outage yet.
empty_folder() {
  rm -rf "${repo:?}/.runs"
  mkdir -p "$folder/runs" "$given"
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$folder/index.tsv"
  head -n 1 "$root/internal/table/testdata/table.tsv" >"$folder/table.tsv"
  printf 'fault\tstate\treason\trun\n' >"$folder/due.tsv"
  printf 'run\tfault\tkind\tbranch\tstate\tskipped\trecording\trefused\n' >"$folder/seen.tsv"
  printf 'kind\trecording\tminute\trule\tlabels\tsummary\n' >"$given/alarms.tsv"
  printf 'kind\trecording\tseconds\n' >"$given/hours.tsv"
}
# score <file> <verdict, or - for not scored> <alert>
score() {
  [[ -d ${1%/*} ]] || mkdir -p "${1%/*}"
  case $2 in
    -) echo '{"scored":false}' ;;
    silent) echo '{"scored":true,"verdict":"silent","earned_by":null,"cannot_be_judged":[]}' ;;
    *) echo "{\"scored\":true,\"verdict\":\"$2\",\"earned_by\":{\"alert\":\"$3\"},\"cannot_be_judged\":[]}" ;;
  esac >"$1"
}
# outage <id> <state> <third missing> <verdicts of stack-defaults> <of awesome> <of ours>: the verdicts of
# its recordings, with commas. Each recording that is scored has a line in hours.tsv, of no time. "third
# missing" is one word for both rule sets, or one for each with a comma, stack-defaults first.
outage() {
  local id=$1 i set third one two ours
  printf '%s\t%s\t\t\n' "$1" "$2" >>"$folder/due.tsv"
  IFS=, read -ra one <<<"$4"
  IFS=, read -ra two <<<"$5"
  IFS=, read -ra ours <<<"$6"
  for set in stack-defaults awesome; do
    third=${3%,*}
    [[ $set == stack-defaults ]] || third=${3#*,}
    # A line of the table. Only the fault, the rule set and "third missing" are read.
    printf '%s\t%s\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t%s\n' "$id" "$set" "$third" >>"$folder/table.tsv"
  done
  for i in "${!one[@]}"; do
    printf '%s-%s\t%s\tyes\t\t1\tsum\turl\tbed\n' "$id" "$i" "$id" >>"$folder/index.tsv"
    score "$folder/runs/$id-$i/stack-defaults.score.json" "${one[i]}" MadeUpDefault
    score "$folder/runs/$id-$i/awesome.score.json" "${two[i]}" MadeUpAwesome
    score "$repo/.runs/score/runs/$id-$i/yours.score.json" "${ours[i]}" MadeUpOurs
    [[ ${ours[i]} == - ]] || printf 'before\t%s-%s\t0\n' "$id" "$i" >>"$given/hours.tsv"
  done
}
# alarm <how many> <kind>
alarm() {
  local i
  for ((i = 0; i < $1; i++)); do
    printf '%s\tmade-up\t1\tmade-up/Rule\t{}\t"made up"\n' "$2" >>"$given/alarms.tsv"
  done
}
# quiet <how many> <seconds of each>
quiet() {
  local i
  for ((i = 0; i < $1; i++)); do printf 'quiet\tquiet-%s\t%s\n' "$i" "$2" >>"$given/hours.tsv"; done
}

# new_rules <arguments>: run it. It sets status and said (stdout and stderr).
new_rules() {
  status=0 asked="$*, RULES: ${RULES-not set}"
  said=$("$repo/recordings/new-rules.sh" "$@" 2>&1) || status=$?
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}
quietly='the numbers and sentences are in .runs/new-rules/at-once.md, later.md and details.md, and are not shown here'
# went_through <case>: the last call showed where the files are, and nothing else.
went_through() {
  same "$1: status" "$status" 0
  same "$1: output" "$said" "$quietly"
  same "$1: what alarms.sh was asked" "$(cat "$given/asked" 2>/dev/null)" "$asked"
}
# refused <case> <what it says> [arguments]: it fails, says that and nothing else, and leaves none of the
# three files, also none from before.
refused() {
  local name=$1 want=$2 page
  shift 2
  (($# > 0)) || set -- 9 19
  mkdir -p "$new"
  for page in at-once later details; do echo 'from before' >"$new/$page.md"; done
  new_rules "$@"
  same "$name: status" "$status" 1
  same "$name: output" "$said" "$want"
  for page in at-once later details; do
    [[ ! -e $new/$page.md ]] || { echo "FAIL: $name: $page.md is left" >&2; failed=1; }
  done
}

# The sentences of specs/README.md: a letter, a tab and the text.
sentences=$(awk -F'`' '/^### The sentences$/ {on = 1; next} on && /^#/ {exit}
  on && $1 ~ /^\| [a-z] \| $/ {print substr($1, 3, 1) "\t" $2}' "$root/specs/README.md")
same "the letters of specs/README.md" "$(cut -f 1 <<<"$sentences" | tr -d '\n')" abcdefghijklm
# page <letters> <the numbers, as JSON> <the word for how many were sealed>: the file that they make.
page() {
  "$jq" -rn --arg letters "$1" --argjson number "$2" --arg six "$3" --arg sentences "$sentences" '
    ($sentences | split("\n") | map(split("\t") | {(.[0]): .[1]}) | add) as $text
    | $letters | split("")[] | $text[.]
    | gsub("\\b(?<n>[NXMKUFHOW])\\b"; $number[.n] | tostring)
    | gsub("six"; $six) | gsub("Six"; ($six[:1] | ascii_upcase) + $six[1:])'
  echo "Scored at commit $commit."
}

# Each case of specs/new-rules.yaml. The withdrawn outages have the first ids, and no recording.
all=$("$yq" -o=json 'explode(.) | .cases' "$root/specs/new-rules.yaml")
cases=$("$jq" length <<<"$all")
((cases > 0)) || { echo "FAIL: specs/new-rules.yaml has no case" >&2; exit 1; }
words=(- one two three four five six)
used=
for ((c = 0; c < cases; c++)); do
  its=$("$jq" ".[$c]" <<<"$all")
  asks=$("$jq" -r .asks <<<"$its")
  withdrawn=$("$jq" .withdrawn <<<"$its")
  empty_folder
  ids=() id=19
  for ((i = 0; i < withdrawn; i++)); do
    ids+=("$id")
    printf '%s\twithdrawn\t\t\n' "$id" >>"$folder/due.tsv"
    id=$((id + 1))
  done
  while read -r third state verdicts1 verdicts2 ours else_alerts; do
    ids+=("$id")
    outage "$id" "$state" "$third" "$verdicts1" "$verdicts2" "$ours"
    alarm "$else_alerts" else
    id=$((id + 1))
  done < <("$jq" -r '. as $case | .six | to_entries[]
    | ([.key + 1] | inside($case.third_missing // [])) as $lacks
    | [(if $lacks then "yes" else "no" end), (if $lacks and $case.due then "due" else "done" end),
       (.value[0:3][] | join(",")), .value[3]] | join(" ")' <<<"$its")
  alarm "$("$jq" '.false_alarms | add' <<<"$its")" false
  alarm 1 earlier # in no number
  quiet 10 3600
  new_rules 9 "${ids[@]}"
  if [[ $("$jq" -r .want <<<"$its") == none ]]; then
    same "$asks: status" "$status" 1
    same "$asks: output" "$said" "FAIL: a run is due, so there are no numbers yet: see .runs/milestone-9/due.tsv"
    [[ ! -e $new/later.md ]] || { echo "FAIL: $asks: a page is left" >&2; failed=1; }
    continue
  fi
  went_through "$asks"
  number=$("$jq" '.want + {W: .withdrawn, H: "10.0"}' <<<"$its")
  for pair in at_once:at-once all:later; do
    letters=$("$jq" -r ".want.${pair%:*}" <<<"$its")
    used+=$letters
    same "$asks: ${pair#*:}.md" "$(cat "$new/${pair#*:}.md" 2>/dev/null)" \
      "$(page "$letters" "$number" "${words[${#ids[@]}]}")"
  done
done
# A sentence that no case has could change without this test.
same "the sentences that the cases have" "$(fold -w 1 <<<"$used" | sort -u | tr -d '\n')" abcdefghijklm

# one_outage: a folder with the outage 19 alone, scored twice, and ten quiet runs.
one_outage() {
  empty_folder
  outage 19 "done" no silent,silent misleading,misleading named,named
  quiet 10 3600
}

# A set named the outage 19 and so did we: it is in X and not in K. No case of specs/new-rules.yaml has one.
empty_folder
outage 19 "done" no named,named silent,silent named,named
outage 20 "done" no silent,silent silent,silent named,named
outage 21 "done" no silent,silent silent,silent silent,silent
outage 22 "done" no silent,silent silent,silent silent,silent
quiet 10 3600
new_rules 9 19 20 21 22
same "an outage that we and a set named" "$(grep -E 'named|bad result' "$new/later.md" 2>/dev/null)" \
  "Our rules named 2 of them.
Both other rule sets missed 3 of them. Our rules named 1 of those.
This is a bad result."

# An outage that one set did not miss is not in U, also if the other is not known. specs/new-rules.yaml has
# this with stack-defaults as the set that named it. Here it is awesome.
empty_folder
outage 19 "done" no unjudged,unjudged named,named silent,silent
for id in 20 21 22; do outage "$id" "done" no named,named silent,silent silent,silent; done
quiet 10 3600
new_rules 9 19 20 21 22
same "awesome named it and stack-defaults is not known" "$(grep -E 'known|needed' "$new/later.md" 2>/dev/null)" \
  "The four do not show whether our rules are needed."

# A third recording that is missing for one of the two rule sets, whichever, leaves the outage out.
for third in yes,no no,yes; do
  empty_folder
  outage 19 "done" "$third" silent,silent silent,silent named,named
  quiet 10 3600
  new_rules 9 19
  same "third missing $third" "$(head -n 1 "$new/later.md" 2>/dev/null)" "0 of the one outages could be scored."
done

# refused_run <id> [name] [reason]: a line of the index for a run of the outage that was not accepted. It has
# no score file.
refused_run() {
  printf '%s-%s\t%s\tno\t%s\t1\tsum\turl\tbed\n' "$1" "${2-refused}" "$1" "${3-made up}" >>"$folder/index.tsv"
}
# An outage can be done without an accepted recording. It could not be scored, and the others still get
# their sentences. No refused run is read, neither of that outage nor of one that has recordings.
one_outage
printf '20\tdone\t\t\n' >>"$folder/due.tsv"
refused_run 19
refused_run 20
rm "${repo:?}/specs/faults/20.yaml" # before the quiet runs that count, the copy of such an outage goes
in_repo commit -qam 'no accepted recording'
pushed
new_rules 9 19 20
went_through "an outage without an accepted recording"
same "its numbers" "$(grep -E 'outages could|named' "$new/later.md" 2>/dev/null)" \
  "1 of the two outages could be scored.
Our rules named 1 of them.
Both other rule sets missed 1 of them. Our rules named 1 of those."
same "its line in details.md" "$(grep '^    20' "$new/details.md" 2>/dev/null)" \
  "    20	-	-	no accepted recording	-"
in_repo reset -q --hard HEAD~1
pushed

# H is the sum of both kinds, rounded down to one decimal.
# hours <seconds of each of ten quiet runs> <of one of the recordings> <H>
hours() {
  one_outage
  printf 'kind\trecording\tseconds\nbefore\t19-0\t%s\nbefore\t19-1\t0\n' "$2" >"$given/hours.tsv"
  quiet 10 "$1"
  new_rules 9 19
  same "H of 10 times $1 and $2" "$(grep -o 'in [0-9.]* hours' "$new/later.md" 2>/dev/null)" "in $3 hours"
}
hours 3599 9 9.9   # 35999 seconds
hours 3599 10 10.0 # 36000 seconds, only with the line before an injection
hours 36 0 0.1
hours 35 9 0.0 # 359 seconds

# details.md. The labels and summary of one line hold a tab, a quote and a line break, as JSON has them.
empty_folder
outage 19 "done" no silent,- misleading,- named,-
printf '20\twithdrawn\t\t\n' >>"$folder/due.tsv"
quiet 10 3600
odd='quiet-1	7	made-up/Rule	{"a":"x\ty \"z\"\n|`"}	"two\nlines"'
beside='19-0	3	made-up/Other	{"a":"b"}	"beside"'
before='quiet-old	9	made-up/Rule	{}	""'
printf 'earlier\t%s\nfalse\t%s\nelse\t%s\n' "$before" "$odd" "$beside" >>"$given/alarms.tsv"
refused_run 20 # a withdrawn outage can have runs, but no accepted one
rm "${repo:?}/specs/faults/20.yaml" # the copy of a withdrawn outage goes
in_repo commit -qam withdraw
pushed
new_rules 9 19 20
went_through "a withdrawn outage without a fault file, and details"
columns='recording	minute	rule	labels	summary'
want="# The alerts behind the verdicts and the numbers

A minute is counted from the healthy bed for a false alarm,
and from the injection for an alert about something else.

## Runs that left no usable recording

    outage	run	what was wrong
    none

## Verdicts

    outage	recording	rule set	verdict	alert
    19	19-0	stack-defaults	silent	-
    19	19-0	awesome	misleading	MadeUpAwesome
    19	19-0	ours	named	MadeUpOurs
    19	19-1	stack-defaults	not scored	-
    19	19-1	awesome	not scored	-
    19	19-1	ours	not scored	-

## False alarms of our rules

    $columns
    $odd

## Alerts of our rules about something else

    $columns
    $beside

## False alarms in quiet runs of earlier milestones, in no number

    $columns
    $before

Scored at commit $(in_repo rev-parse HEAD)."
same "details.md" "$(cat "$new/details.md" 2>/dev/null)" "$want"
in_repo reset -q --hard HEAD~1
pushed

one_outage
new_rules 9 19
same "no alarm and no run without a recording" "$(grep -c '^    none$' "$new/details.md" 2>/dev/null)" 4

# seen <run> <fault> <trial or full> <branch> <state> <skipped> <recording> <refused>: a line of seen.tsv.
seen() { printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$@" >>"$folder/seen.tsv"; }
# The runs that left no usable recording. 19 has two recordings and 20 is withdrawn. Each of their full runs on
# main that was lost or cancelled, or refused for more than an overloaded machine, has a line, with the reason of
# its own recording as the index has it, also a backslash. The runs between them have none.
one_outage
printf '20\twithdrawn\t\t\n' >>"$folder/due.tsv"
rm "${repo:?}/specs/faults/20.yaml"
in_repo commit -qam withdraw
pushed
seen 1 19 trial main lost no - -
seen 1 quiet full main lost no - -
seen 2 quiet full main kept no quiet-bad outage:19,machine
seen 2 19 full side lost no - -
seen 2 19 full side kept no 19-side other
seen 3 04 full main lost no - -
seen 3 19 full main kept no 19-0 -
seen 3 20 full main kept no 20-withdrew outage
seen 4 19 full main lost no - -
seen 4 19 full main cancelled no - -
seen 5 19 full main kept no 19-slow machine
seen 5 19 full main kept no 19-clocks other
seen 6 19 full main kept no 19-late outage
seen 6 19 full main kept no 19-both machine,other
seen 7 19 full main kept yes 19-skipped other
seen 7 19 full main running no - -
seen 8 19 trial main kept no 19-trial outage
refused_run 19 side 'made up: another branch'
refused_run 19 slow 'made up: an overloaded machine'
refused_run 19 trial 'made up: a trial'
refused_run 20 withdrew 'the injection check of fault "20" says "works"'
refused_run 19 clocks 'the last sample is 1\tmade up'
refused_run 19 late 'no check after the injection says broken'
refused_run 19 both 'etcd was slow; window_end is missing'
refused_run 19 skipped 'the injection was skipped'
new_rules 9 19 20
went_through "runs that left no usable recording"
same "their lines" \
  "$(awk '/^## / {on = $0 == "## Runs that left no usable recording"} on' "$new/details.md" 2>/dev/null)" \
  '## Runs that left no usable recording

    outage	run	what was wrong
    20	3	the injection check of fault "20" says "works"
    19	4	its job failed and left nothing
    19	4	its job was cancelled and left nothing
    19	5	the last sample is 1\tmade up
    19	6	no check after the injection says broken
    19	6	etcd was slow; window_end is missing
    19	7	the injection was skipped'
in_repo reset -q --hard HEAD~1
pushed

# What it refuses. Each starts from a folder that goes through.
ours=.runs/score/runs/19-1/yours.score.json
for set in stack-defaults awesome; do
  one_outage
  rm "${folder:?}/runs/19-1/${set:?}.score.json"
  refused "no score of $set" \
    "FAIL: no .runs/milestone-9/runs/19-1/$set.score.json. Run make table MILESTONE=9 first"
done
one_outage
rm "${repo:?}/${ours:?}"
refused "no score of ours" "FAIL: no $ours. Run make score RULES=rules first"
for text in '' 'not JSON' '{}' '{"scored":"false"}' '{"scored":false} {"scored":false}' \
  '{"scored":true,"verdict":""}' '{"scored":true,"verdict":"named","earned_by":null}'; do
  one_outage
  echo "$text" >"$repo/$ours"
  refused "a score file holds $text" "FAIL: $ours is not a score file that this script reads"
done
for file in "$ours" .runs/milestone-9/runs/19-1/{stack-defaults,awesome}.score.json; do
  one_outage
  score "$repo/$file" - ''
  refused "$file alone says not scored" \
    "FAIL: the three sets do not agree on whether 19-1 is scored. Score them again"
done

for name in alarms hours; do
  file=.runs/new-rules/$name.tsv
  one_outage
  rm "${given:?}/${name:?}.tsv"
  refused "no $name.tsv" "FAIL: no $file. Run recordings/alarms.sh first"
  one_outage
  : >"$given/$name.tsv"
  refused "$name.tsv is empty, without its header" "FAIL: $file does not start with its header"
done
for line in 'fasle	a	1	r	{}	""' 'false	a	1	r	{}'; do
  one_outage
  echo "$line" >>"$given/alarms.tsv"
  refused "alarms.tsv has: $line" "FAIL: .runs/new-rules/alarms.tsv has a line that this script does not read"
done
for line in 'quite	a	1' 'quiet	a' 'quiet	a	' 'quiet	a	-1' 'quiet	a	1h'; do
  one_outage
  echo "$line" >>"$given/hours.tsv"
  refused "hours.tsv has: $line" "FAIL: .runs/new-rules/hours.tsv has a line that this script does not read"
done
too_few="FAIL: .runs/new-rules/hours.tsv has fewer quiet runs than new_rules.quiet_runs asks for."
too_few+=" recordings/runs-due.sh says what comes next"
one_outage
sed -i.old '/quiet-9	/d' "$given/hours.tsv"
refused "nine quiet runs" \
  "$too_few"
other="FAIL: .runs/new-rules/hours.tsv does not have one \"before\" line for each scored recording of the six,"
other+=" and no other."
one_outage
sed -i.old '/19-1/d' "$given/hours.tsv"
refused "a scored recording without its hours" "$other"
one_outage
printf 'before\t18-0\t1\n' >>"$given/hours.tsv"
refused "hours of another recording" "$other"

file=.runs/milestone-9/seen.tsv
one_outage
rm "${repo:?}/${file:?}"
refused "no seen.tsv" "FAIL: no $file. Run recordings/runs-due.sh first"
one_outage
: >"$repo/$file"
refused "seen.tsv is empty" "FAIL: $file does not start with its header"
# A line that is not read could be a run that the page leaves out.
for line in '4	19	full	main	lost	no	-' '4	19	full	main	lost	no	-	-	-' 'four	19	full	main	lost	no	-	-' '4	 19	full	main	lost	no	-	-' \
  '4	19	Full	main	lost	no	-	-' '4	19	full	main	failed	no	-	-' '4	19	full	main	lost	-	-	-' \
  '4	19	full	main	kept	no	19-x	othr' '4	19	full	main	kept	no	19-x	other,'; do
  one_outage
  echo "$line" >>"$repo/$file"
  refused "seen.tsv has: $line" "FAIL: $file has a line that this script does not read"
done
# The reason of a refused run is in the index alone: no line there, one of an accepted recording, or no reason.
for recording in 19-gone 19-0 19-mute; do
  one_outage
  refused_run 19 mute ''
  seen 4 19 full main kept no "$recording" other
  want="FAIL: .runs/milestone-9/index.tsv has no reason for a refused recording $recording of run 4."
  refused "run 4 has the refused recording $recording" "$want See recordings/index.tsv"
done

due=.runs/milestone-9/due.tsv
one_outage
rm "${repo:?}/${due:?}"
refused "no due.tsv" "FAIL: no $due. Run recordings/runs-due.sh first"
one_outage
: >"$repo/$due"
refused "due.tsv is empty" "FAIL: $due does not start with its header"
count="FAIL: $due does not have one line for each id given, and no other"
empty_folder
printf '19\twithdrawn\t\t\n' >>"$folder/due.tsv"
refused_run 19
quiet 10 3600
refused "nothing is left of the six" "FAIL: all of the six are withdrawn, so there are no sentences. Ask the owner"
one_outage
refused "an outage without a line in due.tsv" "$count" 9 19 20
one_outage
printf '20\tdone\t\t\n' >>"$folder/due.tsv"
refused "due.tsv has an outage that was not given" "$count"
for state in '' donee due; do
  one_outage
  printf 'fault\tstate\treason\trun\n19\t%s\t\t\n' "$state" >"$folder/due.tsv"
  want="FAIL: $due has no line, or not one state that this script knows, for fault \"19\""
  [[ $state != due ]] || want="FAIL: a run is due, so there are no numbers yet: see $due"
  refused "the state is \"$state\"" "$want"
done
one_outage
printf '19\tdone\t\t\n' >>"$folder/due.tsv"
refused "an id given twice" "FAIL: an id is given twice" 9 19 19
one_outage
printf '20\tdone\t\t\n' >>"$folder/due.tsv"
refused "two lines, but none for one of the ids" \
  "FAIL: $due has no line, or not one state that this script knows, for fault \"21\"" 9 19 21
one_outage
outage 18 "done" no silent,silent silent,silent named,named
refused "no fault file for an outage with a recording" "FAIL: no specs/faults/18.yaml" 9 19 18
empty_folder
printf '20\tdone\t\t\n' >>"$folder/due.tsv"
refused_run 20
quiet 10 3600
want="FAIL: none of the outages that are left has an accepted recording, so there are no sentences."
refused "no outage has an accepted recording" "$want Ask the owner" 9 20
usage="FAIL: say which milestone and the ids of the six, as in: recordings/new-rules.sh 4 19 20 21 22 23 24"
for args in '' 9; do
  one_outage
  # With no id it does not know what is meant.
  # shellcheck disable=SC2086 # nothing, or one word
  new_rules $args
  same "arguments \"$args\"" "$status $said" "1 $usage"
done
refused "seven ids" "FAIL: the six are at most six" 9 1 2 3 4 5 6 7
for name in index table; do
  one_outage
  rm "${folder:?}/${name:?}.tsv"
  refused "no $name.tsv" "FAIL: no .runs/milestone-9/$name.tsv. Run make table MILESTONE=9 first"
done

# limits.yaml is read, not copied into the script. Each change is committed, so that the checkout is clean.
# other_limits <name> <new value>, and limits_back after it.
other_limits() {
  one_outage
  sed -i.old "/^new_rules:/,\$ s/^  $1: *[0-9.]*/  $1: $2/" "$repo/specs/limits.yaml"
  rm "${repo:?}/specs/limits.yaml.old"
  in_repo commit -qam "$1"
  pushed
}
limits_back() {
  in_repo reset -q --hard HEAD~1
  pushed
}
other_limits quiet_runs 11
refused "a limit of 11 quiet runs" \
  "$too_few"
limits_back
other_limits scored_at_least 2
new_rules 9 19
same "a limit of 1 scored outage more" "$status $(grep -c 'too few' "$new/later.md" 2>/dev/null)" "0 1"
limits_back
other_limits scored_at_least 1
new_rules 9 19
same "a limit of 1 scored outage" "$status $(grep -c 'too few' "$new/later.md" 2>/dev/null)" "0 0"
limits_back
# Both other sets missed four outages, and our rules named two of them: half. That is bad only if more is asked.
# bad <case> <how many of the two pages say it>
bad() {
  empty_folder
  for id in 19 20; do outage "$id" "done" no silent,silent silent,silent named,named; done
  for id in 21 22; do outage "$id" "done" no silent,silent silent,silent silent,silent; done
  quiet 10 3600
  new_rules 9 19 20 21 22
  same "$1" "$status $(cat "$new"/{at-once,later}.md 2>/dev/null | grep -c 'bad result\.')" "0 $2"
}
bad "half named, and half is asked for" 0
other_limits named_at_least 0.6
bad "half named, and 0.6 is asked for" 1
limits_back
for name in quiet_runs scored_at_least named_at_least; do
  other_limits "$name" null
  refused "no $name" "FAIL: no new_rules.$name in specs/limits.yaml"
  limits_back
done

# alarms.sh fails: what it says is passed on, also with good files from before in place.
one_outage
mkdir -p "$new"
cp "$given"/{alarms,hours}.tsv "$new/"
echo 'FAIL: made up by alarms.sh' >"$given/fails"
refused "alarms.sh fails" 'FAIL: made up by alarms.sh'
# The judge never withdraws an outage that has an accepted recording.
one_outage
outage 20 withdrawn no silent,silent silent,silent named,named
withdrawn="FAIL: fault 20 is withdrawn but has an accepted recording. The judge never withdraws one. See $due"
refused "a withdrawn outage with an accepted recording" "$withdrawn" 9 19 20

# With other rules than ours it is a rehearsal, and the last line of each page says so. went_through also
# compares the folder that alarms.sh was given.
# last_lines <case> <RULES> <what the line says before the commit>
last_lines() {
  local page
  one_outage
  RULES=$2 new_rules 9 19
  went_through "$1"
  for page in at-once later details; do
    same "$1: the last line of $page.md" "$(tail -n 1 "$new/$page.md" 2>/dev/null)" "$3 $commit."
  done
}
rehearsal='A rehearsal with other rules than ours, at commit'
last_lines "a stand-in rule outside the repository" "$tmp/stand-in" "$rehearsal"
last_lines "RULES is rules" rules 'Scored at commit'
last_lines "RULES is empty, which alarms.sh takes for rules" '' 'Scored at commit'

# The commit that the pages name.
dirty="FAIL: the checkout is not clean. Commit or remove what git status shows"
one_outage
echo '# changed' >>"$repo/specs/limits.yaml"
refused "a changed file" "$dirty"
in_repo checkout -q specs/limits.yaml
: >"$repo/untracked"
refused "a file that git does not know" "$dirty"
rm "${repo:?}/untracked"
in_repo commit -q --allow-empty -m 'not pushed'
unpushed="FAIL: the commit $(in_repo rev-parse HEAD) is not on origin/main"
refused "a commit that is not on origin/main" "$unpushed"
pushed
in_repo reset -q --hard HEAD~1
new_rules 9 19
went_through "an older commit that is on origin/main"

((failed == 0)) || exit 1
ok=1
echo "OK: new-rules.sh, with the $cases cases of specs/new-rules.yaml"
