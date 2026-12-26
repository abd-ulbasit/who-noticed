#!/usr/bin/env bash
# Try scripts/close-milestone-2.sh on made-up folders: one that passes, then one plant for each point.
# A copy of the script runs in a made-up repository. curl is a stand-in that answers from files, so the
# script reaches no network here. jq is the pinned one, and the archives are real, small ones.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
repo=$tmp/repo
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

mkdir "$tmp/bin"
# Page N of the releases is the file releases/N.json, and a released file NAME is assets/NAME. What has
# no file is refused, as curl -f does at a rate limit. The arguments are all of them, so that no token
# can be among them.
cat >"$tmp/bin/curl" <<'END'
#!/usr/bin/env bash
url='https://api.github.com/repos/abd-ulbasit/who-noticed/releases?per_page=100&page='
download='https://github.com/abd-ulbasit/who-noticed/releases/download/made-up/'
[[ $# == 4 && "$1 $2 $3" == "-fsSL --retry 3" ]] || { echo "stand-in: $*" >&2; exit 2; }
case $4 in
  "$url"*) file=releases/${4#"$url"}.json ;;
  "$download"*) file=assets/${4#"$download"} ;;
  *) echo "stand-in: $*" >&2; exit 2 ;;
esac
[[ -f $file ]] || { echo "curl: (22) The requested URL returned error: 403" >&2; exit 22; }
cat "$file"
END
# The jq on PATH always fails: the script has to take the pinned one.
printf '#!/bin/sh\nexit 127\n' >"$tmp/bin/jq"
chmod +x "$tmp/bin/curl" "$tmp/bin/jq"

faults='01 02 03 06 09 10'
sets='stack-defaults awesome'
out_dir=.runs/milestone-2
table=$out_dir/table.tsv
index=recordings/index.tsv
download=https://github.com/abd-ulbasit/who-noticed/releases/download/made-up

# The functions from here to madeup write into the made-up repository, which is the working folder.
# line <id> <fault> <accepted> <bed>: a run. Its manifest as unpacked, its two released files (ID.tar.gz
# and ID.json) and its line of the index.
line() {
  local sha accepted=false
  [[ $3 != yes ]] || accepted=true
  mkdir -p "$out_dir/recordings/$1" assets
  printf '{"id":"%s","bed_sha256":"%s"}\n' "$1" "$4" >"$out_dir/recordings/$1/manifest.json"
  tar -czf "assets/$1.tar.gz" -C "$out_dir/recordings/$1" manifest.json
  sha=$(shasum -a 256 "assets/$1.tar.gz" | awk '{print $1}')
  printf '{"id":"%s","fault":"%s","accepted":%s,"sha256":"%s"}\n' "$1" "$2" "$accepted" "$sha" >"assets/$1.json"
  printf '%s\t%s\t%s\t\t1\t%s\t%s\t%s\n' "$1" "$2" "$3" "$sha" "$download/$1.tar.gz" "$4" >>"$index"
}
# score <id> <fault> <bed> <verdict of stack-defaults> <verdict of awesome>
score() {
  local set verdict=$4
  mkdir -p "$out_dir/runs/$1"
  for set in $sets; do
    printf '{"recording":"%s","set":{"name":"%s"},"fault":"%s","bed_sha256":"%s","scored":true,"verdict":"%s",' \
      "$1" "$set" "$2" "$3" "$verdict" >"$out_dir/runs/$1/$set.score.json"
    printf '"quiet_used":["quiet-1","quiet-2","quiet-3"],"quiet_refused":null,"alert":"MadeUpAlert"}\n' \
      >>"$out_dir/runs/$1/$set.score.json"
    verdict=$5
  done
}
# row <fault> <set> <cell of verdict> <bed> <scored recordings> [<note>]: a line of table.tsv, with the
# columns of #74.
row() {
  printf '%s\t%s\tMadeUp\t%s\tMadeUpAlert\twarning\t41\tnone\t4\t0\t0\t%s\t-\t-\t%s\t%s\tno\n' \
    "$1" "$2" "$3" "${6:--}" "$4" "$5" >>"$table"
}
# release <page> <id...>: one more release on a page, each recording with its two files. A page holds
# several, as the real one does, so what is added to a page comes after its first release.
release() {
  local page=releases/$1.json
  [[ -f $page ]] || echo '[]' >"$page"
  printf '%s\n' "${@:2}" | "$jq" -R . | "$jq" -s --arg download "$download" --slurpfile page "$page" \
    '$page[0] + [{assets: [.[] | (. + ".json", . + ".tar.gz") |
      {name: ., browser_download_url: "\($download)/\(.)"}]}]' >"$page.new" && mv "$page.new" "$page"
}
# Every point holds, and the sets differ for one outage, so the answer is GO ON. 02-old is of the bed of
# milestone 1, where the two sets differ too: that must not count.
fill() {
  local fault set id ids=() verdict
  printf 'milestone\tbed_sha256\n1\tbed1\n2\tbed2\n' >recordings/milestones.tsv
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$index"
  printf 'fault\trule set\trecordings\tverdict\talert\tseverity\tminutes\tany critical\tcompared\t' >"$table"
  printf 'rules not judged\tleft out because of a quiet run\tnote\tif pending counted\t' >>"$table"
  printf 'match that cannot be judged\tbed_sha256\tscored recordings\tthird missing\n' >>"$table"
  line 02-old 02 yes bed1
  score 02-old 02 bed1 named misleading
  for fault in $faults; do
    verdict=named
    [[ $fault != 10 ]] || verdict=silent
    for id in "$fault-a" "$fault-b"; do
      line "$id" "$fault" yes bed2
      score "$id" "$fault" bed2 named "$verdict"
      ids+=("$id")
    done
    # The rows are sorted by outage, as the program's are. Those of the older bed come first.
    if [[ $fault == 02 ]]; then
      row 02 stack-defaults MadeUpRed bed1 1 'another bed'
      row 02 awesome MadeUpBlue bed1 1 'another bed'
    fi
    # Equal verdicts can look different in the cells of the table.
    row "$fault" stack-defaults 'MadeUpGrey*' bed2 2
    row "$fault" awesome 'MadeUpGrey (2 rules not judged)' bed2 2
    echo "name: made up $fault" >"specs/faults/$fault.yaml"
  done
  # The table as Markdown, which the page holds. Fault 02 has two rows for each set.
  printf '| fault | rule set | recordings | verdict |\n|---|---|---|---|\n' >"$out_dir/table.md"
  for fault in $faults; do
    for set in $sets; do
      [[ $fault != 02 ]] || printf '| 02 | %s | MadeUp old | MadeUpRed |\n' "$set" >>"$out_dir/table.md"
      printf '| %s | %s | MadeUp | MadeUpRed |\n' "$fault" "$set" >>"$out_dir/table.md"
    done
  done
  printf '# Milestone 2\n' >docs/milestones/2.md
  printf '# Milestone 3\n' >docs/milestones/3.md
  for id in quiet-1 quiet-2 quiet-3; do line "$id" quiet yes bed2; ids+=("$id"); done
  line 01-rejected 01 no bed2
  release 1 02-old 01-rejected "${ids[@]:0:5}"
  release 2 "${ids[@]:5}"
  echo '[]' >releases/3.json
}
# Filled once, then copied for each case: making the archives takes time.
made=$tmp/made
mkdir -p "$made"/{scripts,recordings,releases,docs/milestones,specs/faults,.tools/bin,"$out_dir"/{runs,recordings}}
cp "$root"/scripts/{close-milestone-2.sh,closing.sh,closing-published.sh,get-tools.sh,tools.txt} "$made/scripts/"
cp "$root"/recordings/short-table.sh "$made/recordings/"
ln -s "$jq" "$jq.sha256" "$made/.tools/bin/"
(cd "$made" && fill)
madeup() { rm -rf "$repo" && cp -R "$made" "$repo"; }

failed=0
report() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}
# Run the script in the made-up repository. Whatever it finds, it may not say a verdict, name an alert or
# name a recording, whose id holds its fault.
closing() {
  status=0
  out=$(cd "$repo" && PATH="$tmp/bin:$PATH" scripts/close-milestone-2.sh "$@" 2>&1) || status=$?
  ! grep -qE 'MadeUp|named|symptom|misleading|unjudged|silent|[0-9]{2}-(a|b|old|rejected)' <<<"$out" ||
    report "a verdict, an alert or a recording is printed"
}
# plant <case> <the lines that must say FAIL, and no others> command...: the command spoils a fresh
# folder. Every one of these fails a point on the recordings, so there is neither STOP nor GO ON.
plant() {
  local name=$1 want=$2
  shift 2
  madeup
  (cd "$repo" && "$@")
  closing
  [[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$want" ]] || report "$name"
  ! grep -qE '^(STOP|GO ON)' <<<"$out" || report "$name: the stop rule was answered"
}
# passes <case> <status> <the last line> command...: every point holds after the command.
passes() {
  local name=$1 want=$2 last=$3
  shift 3
  madeup
  (cd "$repo" && "$@")
  closing
  [[ $status == "$want" && $(grep -c '^OK: ' <<<"$out") == 14 && $(tail -1 <<<"$out") == "$last" ]] ||
    report "$name"
}
# change <file> <jq expression>
change() { "$jq" -c "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
# columns <file> <awk program>: change a file with tabs.
columns() { awk -F'\t' -v OFS='\t' "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
write() { printf '%s\n' "$2" >"$1"; }
# file <id> <set>: its score file.
file() { echo "$out_dir/runs/$1/$2.score.json"; }
# says <text>: the last run of the script said why.
says() { [[ $out == *"$1"* ]] || report "not said: $1"; }

go_on="GO ON"
stop="STOP: both sets get the same verdict on all six outages"
passes "a folder that passes" 0 "$go_on" true

# Six equal rows. 02-old still differs, but it is of another bed.
equal() { change "$(file 10-a awesome)" '.verdict = "named"' && change "$(file 10-b awesome)" '.verdict = "named"'; }
passes "six equal outages" 3 "$stop" equal
[[ $(grep -cE '^(STOP|GO ON)' <<<"$out") == 1 ]] || report "one answer to the stop rule"
# The two recordings of an outage disagree, and in each the sets are equal: that is equal.
disagree_equal() {
  equal
  local set
  for set in $sets; do change "$(file 10-b "$set")" '.verdict = "silent"'; done
}
passes "equal in every recording, though the recordings differ" 3 "$stop" disagree_equal
# One recording of one outage in which the sets differ is enough to go on, whichever outage it is, and
# whichever two of the five verdicts of internal/score they give. Below are all six and all ten pairs.
one_differs() {
  equal && change "$(file "$fault-b" stack-defaults)" ".verdict = \"$one\"" &&
    change "$(file "$fault-b" awesome)" ".verdict = \"$two\""
}
for differ in 01:named:symptom 02:named:misleading 03:named:unjudged 06:named:silent 09:symptom:misleading \
  10:symptom:unjudged 01:symptom:silent 02:misleading:unjudged 03:misleading:silent 06:unjudged:silent; do
  IFS=: read -r fault one two <<<"$differ"
  passes "five equal outages, one recording of fault $fault differs, $one and $two" 0 "$go_on" one_differs
done
# Each of the five verdicts of internal/score is one that a scored recording can have.
all_verdicts() {
  local pair set
  for pair in 01:named 02:symptom 03:misleading 06:unjudged 09:silent; do
    for set in $sets; do change "$(file "${pair%:*}-a" "$set")" ".verdict = \"${pair#*:}\""; done
  done
}
passes "each of the five verdicts" 0 "$go_on" all_verdicts

listed="FAIL: every released recording stands in the index as it was released: $index"
archive="FAIL: an accepted run that is not unpacked has the test bed of its archive: $index"
under="FAIL: every test bed of the index is under a milestone: recordings/milestones.tsv"
twice="FAIL: no test bed is under two milestones: recordings/milestones.tsv"
onebed="FAIL: milestone 2 has one test bed: recordings/milestones.tsv"
two="FAIL: every outage has at least two scored recordings with each rule set: $table"
third="FAIL: no third recording is missing: $table"
count="FAIL: the table counts the scored recordings that the score files hold: $table"
each="FAIL: every accepted recording has a score with each rule set: $out_dir/runs"
others="FAIL: there is no score of a third rule set: $out_dir/runs"
both="FAIL: a recording is scored with both rule sets or with neither: $out_dir/runs"
three="FAIL: every scored recording used at least three quiet runs: $out_dir/runs"
every="FAIL: every scored recording looked at every accepted quiet run of the bed: $out_dir/runs"
bed="FAIL: the score, the manifest and the index name the same test bed: $out_dir"

# A released file without a line in the index, in the second release of the first page and of the second.
# The files are there to download: only the line is missing.
unlisted() {
  line 01-c 01 yes bed2 && release "$1" 01-c && columns "$index" '$1 != "01-c"' && rm -r "$out_dir/recordings/01-c"
}
plant "a release without an index line, page 1" "$listed" unlisted 1
plant "a release without an index line, page 2" "$listed" unlisted 2
# The API refuses, or answers with something that is not the list: a failure, never an OK.
plant "the API refuses" "$listed" rm releases/1.json
says "did not give page 1 of the releases"
plant "the API refuses the second page" "$listed" rm releases/2.json
says "did not give page 2 of the releases"
plant "the API answers with a message" "$listed" write releases/2.json '{"message":"API rate limit exceeded"}'
says "page 2 of the releases is not a list"
plant "the API answers with nothing" "$listed" cp /dev/null releases/2.json
says "page 2 of the releases is not a list"
plant "a release without a list of files" "$listed" write releases/2.json '[{"name":"v1"}]'
plant "the releases hold no recording" "$listed" write releases/1.json '[]'
says "the releases hold no ID.json"

# The released ID.json and the line of the index say the same about a run. Here a third recording of
# fault 10 was released, then taken out of the table by its "no" in the index, as make table would.
third_run() { line 10-c 10 yes bed2 && release 3 10-c && echo '[]' >releases/4.json; }
left_out() {
  third_run
  columns "$index" '$1 == "10-c" {$3 = "no"} {print}'
  rm -r "$out_dir/recordings/10-c"
}
plant "an accepted run that the index says was not" "$listed" left_out
rejected() { columns "$index" '$1 == "01-rejected" {$3 = "yes"} {print}'; }
plant "a rejected run that the index says was accepted" "$listed"$'\n'"$each" rejected
other_fault() { columns "$index" '$1 == "01-rejected" {$2 = "02"} {print}'; }
plant "another fault in the index" "$listed" other_fault
other_sha() { columns "$index" '$1 == "01-rejected" {$6 = "0"} {print}'; }
plant "another sha256 in the index" "$listed" other_sha
plant "a released ID.json that is refused" "$listed" rm assets/01-rejected.json
says "could not be downloaded"
for wrong in 'del(.accepted)' '.accepted = "false"'; do
  plant "a released ID.json with $wrong" "$listed" change assets/01-rejected.json "$wrong"
  says "does not say what its name says"
done
plant "a released ID.json that is that of another run" "$listed" cp assets/01-a.json assets/01-rejected.json
says "does not say what its name says"

another_bed() {
  line 07-a 07 no bed9
  release 3 07-a
  echo '[]' >releases/4.json
}
plant "a bed in no milestone" "$under" another_bed
under_two() { printf '3\tbed2\n' >>recordings/milestones.tsv; }
plant "one bed under two milestones" "$twice" under_two
two_beds() { printf '2\tbed3\n' >>recordings/milestones.tsv; }
plant "two beds for milestone 2" "$onebed"$'\n'"$two" two_beds
no_bed() { columns recordings/milestones.tsv '$1 != 2'; }
plant "no bed for milestone 2" "$under"$'\n'"$onebed"$'\n'"$two" no_bed

# unrecorded <id...>: as if these had never been recorded. The table counts what is left.
unrecorded() {
  local id fault page
  for id; do
    fault=${id%-*}
    columns "$index" "\$1 != \"$id\""
    rm -r "$out_dir/runs/$id" "$out_dir/recordings/$id"
    for page in 1 2; do
      change "releases/$page.json" ".[].assets |= map(select(.name | startswith(\"$id.\") | not))"
    done
    columns "$table" "\$1 == \"$fault\" && \$15 == \"bed2\" {\$16 -= 1; if (!\$16) next} {print}"
  done
}
plant "one recording missing" "$two" unrecorded 06-b
plant "an outage with no recording" "$two" unrecorded 06-a 06-b
plant "no recording of milestone 2" "$two" unrecorded {01,02,03,06,09,10}-{a,b}
nothing() { columns "$index" 'NR == 1' && columns "$table" 'NR == 1' && rm -r "$out_dir"/{runs,recordings} releases/2.json &&
  write releases/1.json '[]'; }
plant "no recordings at all" "$listed"$'\n'"$two" nothing

disagreement() { columns "$table" '$1 == "03" && $2 == "awesome" {$17 = "yes"} {print}'; }
plant "a disagreement without a third" "$third" disagreement
plant "no table" "$two"$'\n'"$third"$'\n'"$count" rm "$table"
says "no such file: $table"
old_table() { columns "$table" 'NR == 1 {$17 = "third"} {print}'; }
plant "a table without a column" "$two"$'\n'"$third"$'\n'"$count" old_table
says "$table does not have the columns"
stale() { columns "$table" '$1 == "09" && $15 == "bed2" {$16 = 3} {print}'; }
plant "a table that counts more than the score files hold" "$count" stale

plant "an accepted run without a score" "$count"$'\n'"$each" rm "$(file 09-a awesome)"
for wrong in '.recording = "09-b"' '.set.name = "stack-defaults"' '.fault = "10"' 'del(.verdict)' \
  '.verdict = ""' '.scored = "yes"'; do
  want=$each
  [[ $wrong != .scored* ]] || want=$count$'\n'$each$'\n'$both
  plant "a score with $wrong" "$want" change "$(file 09-a awesome)" "$wrong"
done
plant "a score that is not JSON" "$count"$'\n'"$each"$'\n'"$both"$'\n'"$three"$'\n'"$every"$'\n'"$bed" \
  write "$(file 09-a awesome)" '{"verdict":"MadeUp'
twice() { local score; score=$(file 09-a awesome) && cat "$score" "$score" >new && mv new "$score"; }
plant "two values in a score file" "$count"$'\n'"$each"$'\n'"$bed" twice
plant "a score of a rule set that nobody listed" "$others" cp "$(file 01-a awesome)" "$(file 01-a other)"
plant "scored with one set only" "$count"$'\n'"$both" change "$(file 01-a awesome)" '.scored = false | .verdict = ""'
unscored() {
  local set
  for set in $sets; do change "$(file 01-a "$set")" '.scored = false | .verdict = ""'; done
}
plant "a recording not scored, and counted by the table" "$count" unscored
few() { change "$(file 01-a awesome)" '.quiet_used = ["quiet-1","quiet-2"] | .quiet_refused = [{"id":"quiet-3"}]'; }
plant "two quiet runs" "$three" few
same_thrice() {
  change "$(file 01-a awesome)" \
    '.quiet_used = ["quiet-1","quiet-1","quiet-1"] | .quiet_refused = [{"id":"quiet-2"},{"id":"quiet-3"}]'
}
plant "one quiet run three times" "$three" same_thrice
fourth() { line quiet-4 quiet yes bed2 && release 3 quiet-4 && echo '[]' >releases/4.json; }
plant "an accepted quiet run that no score looked at" "$every" fourth
refused() {
  fourth
  local score
  for score in "$out_dir"/runs/{01,02,03,06,09,10}-{a,b}/*.json; do
    change "$score" '.quiet_refused = [{"id":"quiet-4"}]'
  done
}
passes "a quiet run that every score refused" 0 "$go_on" refused

# An overloaded run is accepted and not scored. It stands beside two that are, and an overloaded quiet run
# is refused by every score.
overloaded() {
  line 03-c 03 yes bed2 && line quiet-4 quiet yes bed2 && release 3 03-c quiet-4 && echo '[]' >releases/4.json
  score 03-c 03 bed2 named named
  local set score
  for set in $sets; do
    change "$(file 03-c "$set")" '.scored = false | .verdict = ""'
    row 03 "$set" 'not scored' bed2 2
  done
  for score in "$out_dir"/runs/{01,02,03,06,09,10}-?/*.json; do
    change "$score" '.quiet_refused = [{"id":"quiet-4"}]'
  done
}
passes "a recording that is not scored, beside two that are" 0 "$go_on" overloaded

plant "a score of another bed" "$bed" change "$(file 01-a awesome)" '.bed_sha256 = "bed1"'
plant "a manifest of another bed" "$bed" change "$out_dir/recordings/01-a/manifest.json" '.bed_sha256 = "bed1"'
plant "a quiet manifest of another bed" "$bed" \
  change "$out_dir/recordings/quiet-1/manifest.json" '.bed_sha256 = "bed1"'
plant "no manifest" "$bed" rm "$out_dir/recordings/01-a/manifest.json"
moved() { columns "$index" '$1 == "06-a" {$8 = "bed1"} {print}'; }
plant "a run moved to another bed in the index" "$count"$'\n'"$bed" moved
# Moved to the bed of a later milestone, a run is not unpacked for milestone 2: its archive tells.
later() { printf '3\tbed3\n' >>recordings/milestones.tsv; }
moved_later() {
  later && third_run
  columns "$index" '$1 == "10-c" {$8 = "bed3"} {print}'
  rm -r "$out_dir/recordings/10-c"
}
plant "a run moved to the bed of a later milestone" "$archive" moved_later
# A run that really is of milestone 3 passes.
of_later() { later && line 07-a 07 yes bed3 && release 3 07-a && echo '[]' >releases/4.json && rm -r "$out_dir/recordings/07-a"; }
passes "a run of a later milestone" 0 "$go_on" of_later
refused_archive() { of_later && rm assets/07-a.tar.gz; }
plant "an archive that is refused" "$archive" refused_archive
says "an archive could not be downloaded"
changed_archive() { of_later && echo more >>assets/07-a.tar.gz; }
plant "an archive with another sha256" "$archive" changed_archive
says "an archive does not have the sha256 of the index"

# A quiet run moved so is one that the scores are no longer asked about, so only its archive tells.
quiet_moved() {
  later && fourth
  columns "$index" '$1 == "quiet-4" {$8 = "bed3"} {print}'
  rm -r "$out_dir/recordings/quiet-4"
}
plant "an accepted quiet run moved to the bed of a later milestone" "$archive" quiet_moved

# A table made before a third recording was scored counts fewer than the score files hold.
old_count() {
  line 01-c 01 yes bed2 && release 3 01-c && echo '[]' >releases/4.json
  score 01-c 01 bed2 named named
}
plant "a table that counts fewer than the score files hold" "$count" old_count

# -published: the page holds each sentence.
sentences=(
  "kind is not a real cluster"
  "could not be judged"
  "Each outage was recorded"
  "Neither rule set was changed"
  "We sent this table to the authors of both rule sets on"
  "This is about alerts firing, not about messages arriving"
  "Six outages are not a grade"
)
dated="The prediction for fault 3 was written on"
none="The owner wrote no prediction for fault 3"
heading='## The table'
header='| fault | rule set | recordings | verdict |'
no_table="FAIL: the page has the table under the heading \"$heading\": page.md"
rows="FAIL: the rows under \"$heading\" are those of the table, each once and in its order: page.md"
# published <status> <the FAIL lines> <text of the page>
published() {
  madeup
  printf '%s\n' "$3" >"$repo/page.md"
  closing -published page.md
  [[ $status == "$1" && $(grep '^FAIL' <<<"$out" || true) == "$2" && $(tail -1 <<<"$out") == "$go_on" ]] ||
    report "published: ${2:-all sentences}"
}
words=$(printf '%s 1.\n' "${sentences[@]}" "$dated")
nl=$'\n'
# The short table stands above the heading.
shortly='| outage | what broke | kube-prometheus-stack | alert | minutes | awesome-prometheus-alerts | alert | minutes |
|---|---|---|---|---|---|---|---|'
for fault in $faults; do
  shortly+="$nl| $((10#$fault)) | made up $fault | MadeUpGrey* | \`MadeUpAlert\` | 41 | MadeUpGrey (2 rules not judged) | \`MadeUpAlert\` | 41 |"
done
ours=$(cat "$made/$out_dir/table.md")
page=$(printf '# Page\n\n%s\n\n%s\n\n%s\n\n### Fault 1\n\n%s\n\n## After\n' "$shortly" "$heading" "$ours" "$words")
published 0 "" "$page"
[[ $(grep -c '^OK: the page' <<<"$out") == 9 ]] || report "the table and eight sentences"
published 0 "" "${page//$dated/$none}"
published 0 "" "$shortly$nl$nl$heading"$'\n'"$ours"$'\n'"${words// /$'\n'  }" # a sentence may be broken over lines
for sentence in "${sentences[@]}"; do
  published 1 "FAIL: the page says \"$sentence\": page.md" "${page//$sentence/MadeUp}"
done
published 1 "FAIL: the page says when the prediction for fault 3 was written, or that there is none: page.md" \
  "${page//$dated/MadeUp}"
published 1 "$no_table$nl$rows" "${page//$header/no table yet}"
# all_fail <case> <text of the page>: neither the table nor a sentence is found.
all_fail() {
  madeup
  printf '%s\n' "$2" >"$repo/page.md"
  closing -published page.md
  [[ $status == 1 && $(grep -c '^FAIL: the page' <<<"$out") == 9 ]] || report "$1"
}
all_fail "a design that says what will stand beside the table" "## What stands beside the table"$'\n'"$words"
all_fail "the words before the heading of the table" "$words"$'\n'"$heading"
all_fail "the words after the next heading" "$heading"$'\n'"## After"$'\n'"$header"$'\n'"$words"
madeup
closing -published none.md
[[ $status == 1 && $(grep -c '^FAIL: the page' <<<"$out") == 9 ]] || report "no page"
says "no such file: none.md"
madeup
(cd "$repo" && equal && printf '%s\n' "$page" >page.md)
closing -published page.md
[[ $status == 3 ]] || report "published and STOP"
# A point of the page that fails comes before STOP: status 3 says that every point holds.
printf '%s\n' "${page//Six outages are not a grade/MadeUp}" >"$repo/page.md"
closing -published page.md
[[ $status == 1 && $(tail -1 <<<"$out") == "$stop" ]] || report "published, a sentence missing, and STOP"

# The rows on the page are those of table.md. Each is a planted mistake in a copy of the page.
outside="FAIL: the rows of outages outside \"$heading\" are those of the short table: page.md"
old='| 02 | stack-defaults | MadeUp old | MadeUpRed |'
new='| 02 | stack-defaults | MadeUp | MadeUpRed |'
next='| 02 | awesome | MadeUp old | MadeUpRed |'
published 1 "$rows" "${page/$new/${new/MadeUpRed/MadeUpBlue}}" # a verdict changed
published 1 "$rows" "${page/$new$nl/}" # one of the two rows of an outage and set is missing
published 1 "$rows" "${page/$old$nl/}" # the other one is missing
published 1 "$rows" "${page/| 09 | awesome | MadeUp | MadeUpRed |$nl/}"
published 1 "$rows" "${page/$new/$new$nl$new}" # a row twice
published 1 "$rows" "${page/$new$nl$next/$next$nl$new}" # two rows in the wrong order
published 1 "$rows" "${page/$new/$new$nl| 03 | awesome | by hand | MadeUpGrey |}"
published 1 "$rows" "${page/$new/$new$nl| 3 | awesome | by hand | MadeUpGrey |}"
published 1 "$rows" "${page/$new/$new }" # one byte
published 1 "$rows" "${page/$new/$new$nl|$'\t'03 | by hand |}"
published 1 "$rows" "${page/$new/$new$nl 03 | by hand}"
# A row of one of the six where no table of the program stands: above the heading, or under a later one.
row_of_3='| 3 | made up 03 | MadeUpGrey* | `MadeUpAlert` | 41 | MadeUpGrey (2 rules not judged) | `MadeUpAlert` | 41 |'
published 1 "$outside" "${page/"$heading"/| 03 | awesome | by hand |$nl$nl$heading}"
published 1 "$outside" "$page$nl$nl| 03 | awesome | by hand |"
published 1 "$outside" "${page/"$row_of_3"/${row_of_3/MadeUpGrey/MadeUpRed}}" # a short row changed
published 1 "$outside" "${page/"$row_of_3"/}" # a short row missing
published 1 "$outside" "${page/"$row_of_3"/$row_of_3$nl 3 | by hand}"
published 1 "$outside" "$page$nl$nl$row_of_3"
published 1 "$outside" "${page/"$row_of_3"/${row_of_3/2 rules/3 rules}}"
# Each of the six is compared, in both tables.
for fault in $faults; do
  published 1 "$rows" "${page/| $fault | awesome | MadeUp | MadeUpRed |/| $fault | awesome | MadeUp | MadeUpBlue |}"
  published 1 "$outside" "${page/| made up $fault | MadeUpGrey\* |/| made up $fault | MadeUpBlue |}"
done
# The lines that name the columns. With the two sets swapped, each verdict stands under the wrong one.
sets_swapped=${page/kube-prometheus-stack/x}
sets_swapped=${sets_swapped/awesome-prometheus-alerts/kube-prometheus-stack}
published 1 "$outside" "${sets_swapped/| x |/| awesome-prometheus-alerts |}"
published 1 "$rows" "${page/| fault | rule set | recordings |/| fault | rule set | verdict |}"
# The page may hold the outages that milestone 2 did not record, in both tables.
others="| 04 | awesome | MadeUp | MadeUpRed |$nl| 16 | awesome | MadeUp | MadeUpGrey |"
with_4=${page/"$row_of_3"/$row_of_3$nl| 4 | made up 04 | MadeUpRed | - | - | MadeUpRed | - | - |}
published 0 "" "${with_4/$new/$new$nl$others}"

# no_rows <case> command...: the command spoils table.md, and the page is as above.
no_rows() {
  madeup
  (cd "$repo" && "${@:2}")
  printf '%s\n' "$page" >"$repo/page.md"
  closing -published page.md
  [[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$rows" ]] || report "$1"
}
no_rows "an empty table" cp /dev/null "$out_dir/table.md"
no_rows "no table.md" rm "$out_dir/table.md"
# A table without rows fails also with a page that has none either.
madeup
write "$repo/$out_dir/table.md" "$header"
write "$repo/page.md" "$shortly$nl$nl$heading$nl$header$nl$words"
closing -published page.md
[[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$rows" ]] || report "a table without rows, on both sides"

# left <file> <line>: a placeholder that stayed, on the page or on the page of a milestone.
left() {
  madeup
  write "$repo/page.md" "$page"
  printf '%s\n' "$2" >>"$repo/$1"
  closing -published page.md
  [[ $status == 1 && $(grep '^FAIL' <<<"$out") == "FAIL: no placeholder is left: $1" ]] || report "$1: $2"
}
for file in page.md docs/milestones/2.md docs/milestones/3.md; do
  for word in ANSWERS CLOSED-2 '  CLOSED-3 '; do left "$file" "$word"; done
done
# The word inside a sentence is no placeholder.
published 0 "" "$page$nl$nl""See CLOSED-2 and the ANSWERS."

for wrong in "page.md" "-published" "-published page.md more"; do
  # shellcheck disable=SC2086 # each word is one argument
  closing $wrong
  [[ $status == 2 && $out == "usage: scripts/close-milestone-2.sh [-published PAGE]" ]] || report "usage: $wrong"
done

((failed == 0)) || exit 1
ok=1
echo "OK: closing script of milestone 2"
