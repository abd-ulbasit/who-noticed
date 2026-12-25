#!/usr/bin/env bash
# Try recordings/runs-due.sh on made-up folders. The cases of specs/next-run.yaml decide what comes next:
# each becomes a milestone of its own, with a seen.tsv, score files and a table.tsv. Cases of its own,
# below, hold what that file cannot: mistakes in the files, and what is written and said.
# jq and yq are the pinned ones. noticed is built once, as the script compares recordings with it. No recording.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq yq
jq=$root/.tools/bin/jq yq=$root/.tools/bin/yq

repo=$tmp/repo
mkdir -p "$repo"/{recordings,scripts,specs,.tools/bin}
cp "$root"/recordings/runs-due.{sh,jq} "$repo/recordings/"
cp "$root/specs/limits.yaml" "$repo/specs/"
ln -s "$jq" "$yq" "$repo/.tools/bin/"
# The tools are linked in, so there is nothing to get. Over a hundred real checks of that would take long.
printf '#!/usr/bin/env bash\n' >"$repo/scripts/get-tools.sh"
chmod +x "$repo/scripts/get-tools.sh"
# Stands in for the real one: it puts the seen.tsv of the case there, and fails if there is none.
printf '#!/usr/bin/env bash\ncp ".runs/milestone-$1/case.tsv" ".runs/milestone-$1/seen.tsv"\n' \
  >"$repo/recordings/runs-seen.sh"
chmod +x "$repo/recordings/runs-seen.sh"
# "noticed table" is the real one. The stand-in for go runs what was built here, and takes no other command.
(cd "$root" && go build -o "$tmp/noticed" ./cmd/noticed)
mkdir "$tmp/bin"
printf '#!/usr/bin/env bash\n[[ "$1 $2 $3 $4 $5" == "run ./cmd/noticed table -tsv -runs" ]] || exit 1\nshift 2\nexec "%s" "$@"\n' \
  "$tmp/noticed" >"$tmp/bin/go"
chmod +x "$tmp/bin/go"
PATH=$tmp/bin:$PATH

builder=$(cat "$root/recordings/runs-due_test.jq")
header=$(head -n 1 "$root/internal/table/testdata/table.tsv")
# build <filter that gives cases> <jq input> <number of the first>: write the folders of these cases.
ids=() asks=() want=()
build() {
  local number file line path
  "$jq" -r --arg header "$header" --argjson first "$3" \
    "$builder [$1] | to_entries[] | .key as \$i | .value | files(\$header; \$first + \$i)" <<<"$2" \
    >"$tmp/built" || { echo "FAIL: could not build the cases" >&2; exit 1; }
  while IFS=$'\t' read -r number file line; do
    case $file in
      ids) ids[number]=$line ;;
      asks) asks[number]=$line ;;
      want) want[number]=$line ;;
      *)
        path=$repo/.runs/milestone-$number/$file
        [[ -d ${path%/*} ]] || mkdir -p "${path%/*}"
        printf '%s\n' "$line" >>"$path"
        ;;
    esac
  done <"$tmp/built"
}

failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}
# due <number> <ids...>: run the script. It sets status, said (stdout and stderr), folder and next.
due() {
  folder=$repo/.runs/milestone-$1
  status=0
  said=$("$repo/recordings/runs-due.sh" "$@" 2>&1) || status=$?
  next=$(cat "$folder/next.tsv" 2>/dev/null || true)
}
# line <id or quiet>: its next and extra in next.tsv.
line() { awk -F'\t' -v what="$1" '$1 == what {print $2 " " $4}' <<<"$next"; }

# Every case of specs/next-run.yaml.
all=$("$yq" -o=json . "$root/specs/next-run.yaml")
build '(keys_of(["outage", "quiet"]) | (.outage[] | outage_case), (.quiet[] | quiet_case))' "$all" 1
cases=$("$jq" '(.outage | length) + (.quiet | length)' <<<"$all")
same "a folder for each case" "${#want[@]}" "$cases"
# They run side by side first: there are over a hundred, and each has a folder of its own.
for number in "${!want[@]}"; do echo "$number ${ids[number]}"; done |
  repo=$repo xargs -L 1 -P 4 bash -c \
    '"$repo/recordings/runs-due.sh" "$@" >"$repo/.runs/milestone-$1/said" 2>&1 || true' one
# one <number>: say what differs in that case.
one() {
  local what wanted extra state of
  IFS=$'\t' read -r what wanted extra state <<<"${want[$1]}"
  of="case $1 (${asks[$1]})"
  folder=$repo/.runs/milestone-$1
  next=$(cat "$folder/next.tsv" 2>/dev/null) || {
    same "$of" "$(cat "$folder/said")" "no failure"
    return
  }
  same "$of: next and extra" "$(line "$what")" "$wanted $extra"
  if [[ $state == none ]]; then
    [[ ! -e $folder/due.tsv ]] || same "$of: due.tsv" "written" "none"
    return
  fi
  # As recordings/new-rules.sh and alarms.sh read it: this header, and one line for each id and no other.
  same "$of: header of due.tsv" "$(head -n 1 "$folder/due.tsv")" "fault	state	reason	run"
  same "$of: ids of due.tsv" "$(awk -F'\t' 'NR > 1 {print $1}' "$folder/due.tsv" | sort | tr '\n' ' ')" \
    "$(tr ' ' '\n' <<<"${ids[$1]}" | sort | tr '\n' ' ')"
  same "$of: state of 19 in due.tsv" "$(awk -F'\t' '$1 == "19" {print $2}' "$folder/due.tsv")" "$state"
}
# What the script does not follow yet: decision 5 of the PRD, by which a run that left nothing, or was refused
# for a reason of the kind "other", is made again. Each of these cases has to come out wrong, so each was seen
# failing, and none can stay here when the script follows. Then the list goes.
not_yet='Both runs left nothing. Each gives one more.
Three left nothing. The third gives no other, and the fourth is still to come.
Four left nothing. There is no fifth.
The second was cancelled. It is made again.
It is made again at once. It does not wait for the quiet runs.
Another one has no accepted recording yet. The run that is made again waits for it like any second one.
The run was made again, and it is accepted.
The machine was too slow for the run that was made again. That is a reason of its own.
The second was lost, and so were the two that were made for it.
And the machine was too slow for the last of these. That still gives another.
One was refused for the files, two left nothing. The limit is for both together.
Two for an overload are used up, and two for runs that left nothing. The limits are apart.
A fifth run after four that left nothing is refused for the outage. It is extra, so it withdraws nothing.
Its injection was to be skipped, but it left nothing that says so. On main that is a lost run.
The second was refused for the files. The cause is found, and the run is made again.
Too slow, and the clocks were wrong, four times. The kind other decides, and that has a limit.
The third left nothing. It is made again.
And that was scored.
The third was lost, and so were the two that were made for it.
Two were lost before the two that are scored, and the third is lost too. The limit is used up.
And the one more left nothing. That gives one more again.
One lost both of its runs. It gets two more.
Another one lost two runs. It gets two more and can still be scored, so the second recordings wait for it.
Two left nothing, and the run made for one of them is refused for the outage. It is due, so it withdraws.
One lost three runs. Its fourth is still to come, and if that is accepted, its check is needed.'
waiting=0
for number in "${!want[@]}"; do
  if grep -qxF -- "${asks[number]}" <<<"$not_yet"; then
    waiting=$((waiting + 1))
    before=$failed failed=0
    one "$number" 2>/dev/null
    wrong=$failed failed=$before
    ((wrong)) || same "case $number (${asks[number]})" "right" "still wrong. Take it off the list not_yet"
  else
    one "$number"
  fi
done
same "cases on the list not_yet" "$waiting" "$(grep -c . <<<"$not_yet")"
echo "tried $cases cases of specs/next-run.yaml, $waiting of them not followed yet"

# Cases of this test. The first has a number of its own for each of them.
own='[
 {outages: [["accepted", "accepted"], ["accepted"]], count: 10, want: "over"},
 {outages: [["accepted"], ["accepted"]], count: 9, refused: 2, want: 1},
 {outages: [["accepted"], ["accepted"]], count: 9, refused: 3, want: "ask"}
]'
build "$("$yq" -o=json -I=0 . <<<"$own") | .[] | quiet_case" null 900

# fresh: a copy of the first of these, to spoil: runs 4 and 5 are those of 19, run 6 is that of 20.
fresh() {
  rm -rf "$repo/.runs/milestone-x"
  cp -R "$repo/.runs/milestone-900" "$repo/.runs/milestone-x"
  x=$repo/.runs/milestone-x
}
# seen <sed expression>: change the seen.tsv of the copy.
seen() { sed -i.old "$1" "$x/case.tsv"; }
# runs <line...>: a seen.tsv of these lines alone, in the columns "run fault state recording refused".
runs() {
  local line run fault state recording refused
  head -n 1 "$repo/.runs/milestone-900/case.tsv" >"$x/case.tsv"
  for line in "$@"; do
    read -r run fault state recording refused <<<"$line"
    printf '%s\t%s\tfull\tmain\t%s\tno\t%s\t%s\n' "$run" "$fault" "$state" "$recording" "$refused" \
      >>"$x/case.tsv"
  done
}
# score <recording> <jq filter> [set]: change its score files, or that of one set.
score() {
  local file
  for file in "$x/runs/$1/"${3:-*}.score.json; do
    "$jq" -c "$2" "$file" >"$tmp/score" && cp "$tmp/score" "$file"
  done
}
# says <case> <what is on the screen> <next and extra of 19> [due.tsv is there: yes or no]
says() {
  due x 19 20
  same "$1: status" "$status" 0
  same "$1: screen" "$said" "$2"$'\n'"the rest is in .runs/milestone-x/next.tsv"
  same "$1: 19" "$(line 19)" "$3"
  local there=no
  [[ ! -e $folder/due.tsv ]] || there=yes
  same "$1: due.tsv is there" "$there" "${4:-yes}"
}
# refused <case> <what the message holds> [ids]: it fails, says so, and leaves no answer from before.
refused() {
  echo old >"$x/due.tsv"
  echo old >"$x/next.tsv"
  local case=$1 message=$2
  shift 2
  (($#)) || set -- 19 20
  due x "$@"
  [[ $status == 1 && $said == *"$message"* ]] || same "$case" "$status: $said" "1: ...$message..."
  [[ ! -e $x/due.tsv && ! -e $x/next.tsv ]] || same "$case: files from before" "left" "removed"
}

# What is written.
fresh
says "as built" "start now: a full run of 20" "done -"
same "next.tsv" "$next" "what	next	why	extra
19	done	no run of it can become due	-
20	run	1 of its 2 runs are made	-
quiet	over	10 quiet runs count	-"
same "due.tsv" "$(cat "$x/due.tsv")" "fault	state	reason	run
19	done	no run of it can become due	-
20	due	1 of its 2 runs are made	-"
sed -i.old 's/no$/yes/' "$x/table.tsv"
says "a third recording is missing: the screen does not say why" "start now: a full run of 19 and 20" "run -"
# A disagreement for one of the two rule sets is enough.
for set in stack-defaults awesome; do
  fresh
  sed -i.old "/^19	$set	/s/no\$/yes/" "$x/table.tsv"
  says "a third is missing for $set alone" "start now: a full run of 19 and 20" "run -"
done

# Files that do not fit.
fresh
score 19-r4 '.problems = [{kind: "overload", text: "x"}]' awesome
refused "the two sets say different things" "the two score files of 19-r4 do not say the same"
# The first two scored recordings of an outage are read by noticed, too, and it refuses first. The others
# are read by the script alone, so each mistake is tried on a recording that is not scored as well.
fresh
score 19-r4 '.recording = "19-r5"' awesome
refused "a score file of another recording" 'the file is the score of recording "19-r5"'
score 19-r4 '.scored = false' stack-defaults
refused "of another recording, not scored" "awesome.score.json is not a score file"
fresh
: >"$x/runs/19-r4/awesome.score.json"
refused "an empty score file" "awesome.score.json: read score"
score 19-r4 '.scored = false' stack-defaults
refused "an empty one, not scored" "the two score files of 19-r4"
rm "$x/runs/19-r4/awesome.score.json"
refused "a score file is missing" "awesome.score.json. Run make table MILESTONE=x first"
fresh
rm "$x/table.tsv"
refused "no table" "table.tsv. Run make table MILESTONE=x first"
fresh
sed -i.old 's/third missing/third/' "$x/table.tsv"
refused "a table without the column" "no column third missing"
fresh
sed -i.old '/^19	/d' "$x/table.tsv"
refused "a table without the outage" "does not say yes or no for outage 19"
fresh
for spoiled in 's/	kept	/	gone	/' 's/	full	/	half	/' 's/	-$/	weather/' 's/	-$//'; do
  fresh
  seen "5$spoiled"
  refused "seen.tsv with $spoiled" "seen.tsv has a line"
done
fresh
seen '1s/branch/from/'
refused "seen.tsv with another header" "does not start with its header"
fresh
refused "an id that is given twice" "an id is given twice" 19 20 19
echo old >"$x/due.tsv"
due x
[[ $status == 1 && $said == *"say which milestone"* && ! -e $x/due.tsv ]] || same "no id" "$status: $said" "1"
fresh
cp "$x/case.tsv" "$x/seen.tsv"
rm "$x/case.tsv"
refused "runs-seen.sh fails: the old seen.tsv is not read" "case.tsv"
fresh
score 19-r4 '.quiet_used -= ["quiet-r7"]'
refused "a quiet run in neither list" "the quiet run quiet-r7 is in neither list"

# Quiet runs.
fresh
score 20-r6 '.quiet_used -= ["quiet-r7"]
  | .quiet_refused = [{id: "quiet-r7", reasons: [{kind: "check", text: "x"}]}]'
says "the scorer refused a quiet run for one outage alone" \
  "start now: a full run of 20, 1 quiet run"$'\n'"no due.tsv: the quiet runs are not over" "wait -" no
due 902 19 20
same "three ended without counting" "$said" "start now: a full run of 19 and 20
ask the owner: 3 quiet runs ended without counting, and 9 count
no due.tsv: the quiet runs are not over
the rest is in .runs/milestone-902/next.tsv"

# Before the quiet runs that count, the check of an outage without an accepted recording is taken out.
fresh
mkdir -p "$repo/specs/faults"
touch "$repo/specs/faults/19.yaml" "$repo/specs/faults/20.yaml"
runs "1 19 kept 19-r4 -" "2 19 lost - -" "3 20 lost - -" "4 20 lost - -"
says "a check to take out" "start now: 10 quiet runs
before the quiet runs, take out specs/faults/20.yaml: it has no accepted full recording
no due.tsv: the quiet runs are not over" "done -" no
rm -r "$repo/specs/faults"

# Before the quiet runs, no recording is scored, as fewer than three quiet runs fit.
fresh
for recording in 19-r4 19-r5 20-r6; do
  score "$recording" '.scored = false | .verdict = "" | .problems = [{kind: "quiet_count", text: "x"}]
    | .quiet_used = []'
done
runs "1 19 kept 19-r4 -" "2 19 kept 19-r5 -" "3 20 kept 20-r6 -"
both="start now: a full run of 20, 10 quiet runs"$'\n'"no due.tsv: the quiet runs are not over"
says "no quiet run yet" "$both" "wait -" no
score 20-r6 '.problems += [{kind: "overload", text: "x"}]'
says "and one was overloaded" "$both" "wait -" no

# Runs, in the order of their numbers, not of their text.
fresh
runs "10 19 kept 19-r10 outage" "9 19 kept 19-r4 -"
score 19-r4 '.quiet_used = []'
says "run 9 comes before run 10, so 19 is not withdrawn" \
  "start now: a full run of 20"$'\n'"no due.tsv: the quiet runs are not over" "done -" no
fresh
runs "1 19 cancelled - -"
says "a cancelled run is a lost one" "start now: a full run of 19 and 20
no due.tsv: the quiet runs are not over" "run -" no
fresh
runs "1 19 lost - -" "1 19 lost - -" "2 20 lost - -"
says "two jobs of one run, both within what is allowed" "start now: a full run of 20
no due.tsv: the quiet runs are not over" "done -" no
fresh
runs "1 19 lost - -" "2 19 lost - -" "2 19 lost - -"
refused "two jobs of one run, one of them extra" "run 2 has 2 jobs of outage 19"
runs "1 19 kept 19-r4 -" "2 19 kept 19-r5 -" "2 19 lost - -"
refused "two jobs of one run, and the other order makes one extra" "run 2 has 2 jobs of outage 19"
# Only one of the other orders of these three differs from the one given, and it is not the reversed one.
runs "1 19 kept 19-r1 other" "1 19 kept 19-r2 machine" "1 19 kept 19-r3 other"
refused "three jobs of one run" "run 1 has 3 jobs of outage 19"

# Trials.
fresh
runs
says "nothing was made yet" \
  "start now: trials of 19 and 20, one quiet trial in the same run or a later one
no due.tsv: the quiet runs are not over" \
  "trial -" no
# trials <line...>: trials, in the columns "run fault refused".
trials() {
  local line run fault reason
  head -n 1 "$repo/.runs/milestone-900/case.tsv" >"$x/case.tsv"
  for line in "$@"; do
    read -r run fault reason <<<"$line"
    printf '%s\t%s\ttrial\tmain\tkept\tno\t%s-r%s\t%s\n' "$run" "$fault" "$fault" "$run" "$reason" >>"$x/case.tsv"
  done
}
trials "1 19 -" "2 20 -"
says "the trials of the six are made, and the quiet one is not" \
  "start now: one quiet trial"$'\n'"no due.tsv: the quiet runs are not over" "quiet trial -" no
trials "1 19 -" "2 20 -" "3 quiet -"
seen 's/^\(2.*\)kept\(.*\)20-r2/\1running\2-/'
says "the trial of another outage is running" \
  "start now: nothing"$'\n'"no due.tsv: the quiet runs are not over" "wait -" no
trials "1 19 -" "2 20 -" "3 quiet outage:07"
says "the quiet trial fails for one of the 18" \
  "start now: a full run of 19 and 20"$'\n'"no due.tsv: the quiet runs are not over" "run -" no
trials "1 19 other" "2 19 other" "3 19 other" "4 19 outage" "5 20 -" "6 quiet -"
says "a fourth trial decides nothing" \
  "start now: a full run of 19 and 20"$'\n'"no due.tsv: the quiet runs are not over" "run -" no
# A trial after the first full run of one of the six: there is no trial any more.
fresh
trials "1 20 -" "2 quiet -"
printf '6\t20\tfull\tmain\tkept\tno\t20-r6\t-\n7\t19\ttrial\tmain\tkept\tno\t19-r7\toutage\n' >>"$x/case.tsv"
says "a late trial withdraws nothing" \
  "start now: a full run of 19"$'\n'"no due.tsv: the quiet runs are not over" "run -" no
# Withdrawn by its trial, and run all the same.
fresh
seen 's/^1	19	trial\(.*\)	-$/1	19	trial\1	outage/'
says "an accepted run of a withdrawn outage" "start now: a full run of 20
run 4 of outage 19 is extra: a person has to look
run 5 of outage 19 is extra: a person has to look
no due.tsv: a run is extra" "withdrawn 4,5" no

# A third recording. It is asked after the quiet runs, which are runs 7 to 16, and only if one is missing.
# third <run> <state> <refused> [recording]: one more full run of 19, or of the outage that the recording names.
third() {
  local recording=${4:-19-r$1} fault like=19-r4 set
  fault=${recording%-*}
  [[ $fault != 20 ]] || like=20-r6
  [[ $2 == kept ]] || recording=-
  printf '%s\t%s\tfull\tmain\t%s\tno\t%s\t%s\n' "$1" "$fault" "$2" "$recording" "$3" >>"$x/case.tsv"
  [[ $2 != kept || $3 != - ]] || {
    mkdir "$x/runs/$recording"
    for set in stack-defaults awesome; do
      "$jq" -c --arg id "$recording" '.recording = $id' "$x/runs/$like/$set.score.json" \
        >"$x/runs/$recording/$set.score.json"
    done
  }
}
# doubt <case> <run>
doubt() {
  says "$1" "start now: a full run of 20
run $2 of outage 19 is a third one that may not have been due: a person has to look
no due.tsv: a third run may not have been due" "wait -" no
}
fresh
third 6 kept -
doubt "a third that was started before the quiet runs, and is scored" 6
fresh
third 17 kept -
doubt "a third that was started after them, and the first two agree" 17
fresh
third 17 kept -
score 19-r17 '.verdict = "named it"'
doubt "the first two agree, and the third differs from both" 17
# disagree [set]: the first recording of 19 differs from the second.
disagree() { score 19-r4 '.verdict = "named it"' "$@"; }
# Run 11 is between two quiet runs that count.
for run in 6 11 17; do
  fresh
  third "$run" kept -
  disagree
  says "the first two disagree: run $run is the third" "start now: a full run of 20" "done -"
done
fresh
third 11 kept -
doubt "a third between two quiet runs, and the first two agree" 11
for set in stack-defaults awesome; do
  fresh
  third 17 kept -
  disagree "$set"
  says "the first two disagree for $set alone" "start now: a full run of 20" "done -"
done
for made in "kept machine" "kept other" "lost -" "running -"; do
  for run in 6 17; do
    fresh
    # shellcheck disable=SC2086 # the state and the reason are two words
    third "$run" $made
    doubt "run $run is a third ($made), and the first two agree" "$run"
  done
done
fresh
third 6 kept machine
disagree
sed -i.old 's/no$/yes/' "$x/table.tsv"
says "a third that was started too early counts as the third" "start now: a full run of 19 and 20" "run -"
# Until the quiet runs are over, it is not known whether a third is due, so this one gives no other run.
fresh
for recording in 19-r4 19-r5 20-r6; do
  score "$recording" '.quiet_used = []'
done
runs "1 19 kept 19-r4 -" "2 19 kept 19-r5 -" "3 20 kept 20-r6 -" "4 19 kept 19-r7 machine"
says "a third on a slow machine, before any quiet run" "$both" "wait -" no

# The first two are picked for each outage by itself: here 20 has the third.
fresh
third 17 kept - 20-r17
third 18 kept - 20-r18
says "20 has the third, and its first two agree" "start now: nothing
run 18 of outage 20 is a third one that may not have been due: a person has to look
no due.tsv: a third run may not have been due" "done -" no
score 20-r6 '.verdict = "named it"'
says "20 has the third, and its first two disagree" "start now: nothing" "done -"
same "20 has the third: 20" "$(line 20)" "done -"

# The second and the third scored recording in one run of GitHub: its list says which of the two is compared
# with the first, so the script stops, whichever of them differs.
tied="has the second and the third scored recording of outage 19"
for odd in 19-r5 19-r99; do
  fresh
  third 5 kept - 19-r99
  score "$odd" '.verdict = "named it"'
  refused "the second and the third in one run, and $odd differs" "run 5 $tied"
done
# An accepted recording that is not scored is none of the three.
fresh
score 19-r5 '.scored = false | .verdict = "" | .problems = [{kind: "overload", text: "x"}]'
third 17 kept -
third 17 kept - 19-r99
refused "one run again, after a second recording that is not scored" "run 17 $tied"
fresh
seen 's/^5	19/4	19/'
third 17 kept -
disagree
says "the first two are of one run, which decides nothing" "start now: a full run of 20" "done -"

# Live and replayed alerts that differ are not scored, so such a recording is none of the two that a third needs.
differs() { score "$1" '.scored = false | .verdict = "" | .problems = [{kind: "agreement", text: "x"}]'; }
fresh
differs 19-r5
third 17 kept -
says "the second differs live, so one more is extra" "start now: a full run of 20
run 17 of outage 19 is extra: a person has to look
no due.tsv: a run is extra" "done 17" no
fresh
runs "1 19 kept 19-r4 -" "2 19 kept 19-r5 -"
differs 19-r5
says "the second differs live, and the quiet runs are not over" \
  "start now: a full run of 20"$'\n'"no due.tsv: the quiet runs are not over" "done -" no

# A withdrawn outage holds nothing up, and its fault file is taken out all the same.
fresh
mkdir -p "$repo/specs/faults"
touch "$repo/specs/faults/19.yaml" "$repo/specs/faults/20.yaml"
seen 's/^2	20	trial\(.*\)	-$/2	20	trial\1	outage/'
seen '/	quiet	full	/d'
seen '/^6	20	/d'
says "a withdrawn outage, and 19 has its two" "start now: 10 quiet runs
before the quiet runs, take out specs/faults/20.yaml: it has no accepted full recording
no due.tsv: the quiet runs are not over" "wait -" no
seen '/^5	19	/d'
says "a withdrawn outage, and 19 has its one" "start now: a full run of 19, 10 quiet runs
before the quiet runs, take out specs/faults/20.yaml: it has no accepted full recording
no due.tsv: the quiet runs are not over" "run -" no
rm -r "$repo/specs/faults"

# A withdrawn outage gets no run, so each later one is extra, and nothing is written while one runs.
fresh
seen 's/^2	20	trial\(.*\)	-$/2	20	trial\1	outage/'
seen 's/^6	20	full	main	kept.*/6	20	full	main	running	no	-	-/'
says "a run of a withdrawn outage is running" "start now: nothing
run 6 of outage 20 is extra: a person has to look
no due.tsv: a run is extra" "done -" no
fresh
seen 's/^6	\(.*\)	-$/6	\1	outage/'
printf '17\t20\tfull\tmain\tlost\tno\t-\t-\n' >>"$x/case.tsv"
says "a run after the one that withdrew it" "start now: nothing
run 17 of outage 20 is extra: a person has to look
no due.tsv: a run is extra" "done -" no
same "a run after the one that withdrew it: 20" "$(line 20)" "withdrawn 17"

# Whether another outage can still be scored counts each of its runs that is running, and no extra one.
# other <case> <next of 19> <screen> <lines of 20...>: 19 has one accepted recording.
other() {
  local case=$1 next=$2 screen=$3
  shift 3
  fresh
  score 19-r4 '.quiet_used = []'
  runs "1 19 kept 19-r4 -" "$@"
  says "$case" "$screen"$'\n'"no due.tsv: the quiet runs are not over" "$next -" no
}
other "one run of 20 is running" wait "start now: nothing" "2 20 running - -"
other "two runs of 20 are running" wait "start now: nothing" "2 20 running - -" "3 20 running - -"
other "20 is at its third run, after a slow machine" wait "start now: nothing" \
  "2 20 kept 20-r2 machine" "3 20 running - -" "4 20 running - -"
other "only extra runs of 20 are running" run "start now: a full run of 19
run 4 of outage 20 is extra: a person has to look
run 5 of outage 20 is extra: a person has to look" \
  "2 20 lost - -" "3 20 lost - -" "4 20 running - -" "5 20 running - -"

# With nothing accepted, no quiet run can count.
fresh
runs "1 19 lost - -" "2 19 lost - -" "3 20 lost - -" "4 20 lost - -"
says "no recording of the six is accepted" "start now: nothing
ask the owner: no recording of the six is accepted, so no quiet run can count
no due.tsv: the quiet runs are not over" "done -" no
# quiet_copy: a copy of the second of the first cases: 9 quiet runs count, 2 failed. Run 99 is one more.
quiet_copy() {
  rm -rf "$repo/.runs/milestone-x"
  cp -R "$repo/.runs/milestone-901" "$repo/.runs/milestone-x"
  x=$repo/.runs/milestone-x
}
# quiet_run <refused> <recording>
quiet_run() { printf '99\tquiet\tfull\tmain\tkept\tno\t%s\t%s\n' "$2" "$1" >>"$x/case.tsv"; }
quiet_copy
quiet_run machine,other quiet-r99
due x 19 20
same "a quiet run refused for more than a slow machine is one of the three" "$(line quiet)" "ask -"
quiet_copy
quiet_run - quiet-r99
for folder in "$x"/runs/*; do
  score "${folder##*/}" '.quiet_refused += [{id: "quiet-r99",
    reasons: [{kind: "check", text: "x"}, {kind: "overload", text: "x"}]}]'
done
due x 19 20
same "a quiet run that the scorer refused for an overload and more is not one of the three" "$(line quiet)" "1 -"

# An extra run that was accepted is scored like any other, so its outage keeps its check.
fresh
mkdir -p "$repo/specs/faults"
touch "$repo/specs/faults/19.yaml" "$repo/specs/faults/20.yaml"
runs "1 19 lost - -" "2 19 lost - -" "3 19 kept 19-r4 -" "4 20 kept 20-r6 -"
says "the accepted recording of 19 is extra" "start now: a full run of 20, 10 quiet runs
run 3 of outage 19 is extra: a person has to look
no due.tsv: the quiet runs are not over" "done 3" no
rm -r "$repo/specs/faults"

# One run of GitHub, an accepted job of 19 and one refused for the outage: its list decides, in either order.
order="run 4 has an accepted job of outage 19 and one refused for the outage"
fresh
runs "4 19 kept 19-r4 -" "4 19 kept 19-r9 outage"
refused "accepted, then refused for the outage, in one run" "$order"
runs "4 19 kept 19-r9 outage" "4 19 kept 19-r4 -"
refused "refused for the outage, then accepted, in one run" "$order"
# The oldest run with an accepted recording is the one that counts here, not a later one.
score 19-r4 '.scored = false | .verdict = "" | .problems = [{kind: "overload", text: "x"}]'
runs "4 19 kept 19-r4 -" "4 19 kept 19-r9 outage" "5 19 kept 19-r5 -"
refused "one run with both, and a later accepted one" "$order"
runs "4 19 kept 19-r9 outage" "4 19 kept 19-r4 -" "5 19 kept 19-r5 -"
refused "one run with both in the other order, and a later accepted one" "$order"
# Not when its trial withdrew it already, and not when the whole run is extra.
fresh
seen 's/^1	19	trial\(.*\)	-$/1	19	trial\1	outage/'
seen 's/^5	19	\(.*\)	19-r5	-$/4	19	\1	19-r5	outage/'
says "both jobs in one run of a withdrawn outage" "start now: a full run of 20
run 4 of outage 19 is extra: a person has to look
no due.tsv: a run is extra" "withdrawn 4" no
fresh
runs "1 19 lost - -" "2 19 lost - -" "3 19 kept 19-r4 -" "3 19 kept 19-r9 outage"
says "both jobs in one extra run" "start now: a full run of 20
run 3 of outage 19 is extra: a person has to look
no due.tsv: the quiet runs are not over" "done 3" no

# Each run with several jobs is named, as the order of any of them may decide.
fresh
runs "4 19 lost - -" "4 19 kept 19-r8 machine" "5 19 lost - -" "5 19 kept 19-r9 machine"
refused "two runs with two jobs each" "run 4 has 2 jobs and run 5 has 2 jobs of outage 19"

((failed == 0)) || exit 1
echo "PASS: recordings/runs-due.sh decides what comes next as specs/next-run.yaml says"
ok=yes
