#!/usr/bin/env bash
# Try recordings/table.sh, which "make table" runs, on made-up indexes, with stand-ins for noticed,
# for go, for both downloads and for the number of cores. The repository that it asks for the dates of
# predictions.csv is made up too. No network, no build and no recording.
# shellcheck disable=SC2016 # what the stand-ins hold is for them to expand
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# The made-up repository must see no setting and no repository of whoever runs this.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

repo=$tmp/repo
mkdir -p "$repo/recordings" "$repo/rulesets" "$repo/specs" "$tmp/bin"
cp "$root/recordings/table.sh" "$repo/recordings/"
cp "$root/Makefile" "$repo/"
printf '# set, file\none-set\ta\nother-set\tb\nother-set\tc\n' >"$repo/specs/rulesets.tsv"

# stand_in <path> <name> <more lines>: it notes its call, and fails if the call holds the words in FAIL.
stand_in() {
  local why="made-up reason"
  # What noticed says when it fails can name an alert.
  [[ $2 != noticed ]] || why="MadeUpAlert: why it failed"
  printf '#!/usr/bin/env bash\ncall="%s $*"\necho "$call" >>"$CALLS"\n%s\n%s\n' "$2" \
    "[[ \$call != *\"\${FAIL:-nothing fails}\"* ]] || { echo '$why' >&2; exit 2; }" "$3" >"$1"
  chmod +x "$1"
}
stand_in "$repo/rulesets/get.sh" rulesets/get.sh ''
stand_in "$repo/recordings/get.sh" recordings/get.sh 'mkdir -p "${2:-.recordings}/$1"'
stand_in "$tmp/bin/go" go 'mkdir -p .tools/bin && cp "$STAND_IN" .tools/bin/noticed'
# noticed names an alert and a verdict in all it says: none of that may get out. With TOGETHER, a
# replay waits until another one has started.
stand_in "$tmp/noticed" noticed '[[ $1 == table ]] || echo "MadeUpAlert: misleading"
echo "MadeUpAlert: silent" >&2
case $1 in
replay)
  echo >"$9/$3/$5.json"
  [[ -n ${TOGETHER:-} ]] || exit 0
  touch "$TOGETHER/$$"
  for _ in {1..100}; do (($(ls "$TOGETHER" | wc -l) >= 2)) && exit 0; sleep 0.1; done
  exit 2 ;;
score)
  echo "scored against:" $(cd "$7" && ls -d */ | tr -d /) >>"$CALLS"
  echo >"$9/$3/$5.score.json" ;;
table) ls "$3"/*/*.score.json
  [[ $call != *-tsv ]] || echo tab-separated ;;
esac'
printf '#!/usr/bin/env bash\necho "${CORES:-1}"\n' >"$tmp/bin/getconf"
chmod +x "$tmp/bin/getconf"

# index <line>...: "id fault accepted [bed]", with the other columns made up.
index() {
  printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n' >"$repo/recordings/index.tsv"
  local line id fault accepted bed
  for line in "$@"; do
    read -r id fault accepted bed <<<"$line"
    printf '%s\t%s\t%s\t\t1\tsum\turl\t%s\n' "$id" "$fault" "$accepted" "${bed:-bed}" >>"$repo/recordings/index.tsv"
  done
}
usual=("02-a 02 yes" "02-rejected 02 no" "quiet-1 quiet yes" "quiet-2 quiet yes" "quiet-rejected quiet no")
index "${usual[@]}"

# predictions <verdict of the second line>
predictions() {
  printf 'fault,name,rule_set,verdict,severity,minutes_to_firing,why,counts\n02,x,one-set,%s,,,,yes\n02,x,other-set,,,,,yes\n' \
    "$1" >"$repo/predictions.csv"
}
in_repo() { git -C "$repo" -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false "$@"; }
# commit <committer's time> [author's time]: all that stands there.
commit() {
  in_repo add -A
  GIT_COMMITTER_DATE=$1 GIT_AUTHOR_DATE=${2:-$1} in_repo commit -q -m made-up
}
# on_main: what is committed is now on origin/main, as after a merge and a fetch.
on_main() { in_repo update-ref refs/remotes/origin/main HEAD; }
# What the runs of the script leave is not part of a commit, or a reset would take it away.
printf '.runs/\n.tools/\n.recordings/\n' >"$repo/.gitignore"
in_repo init -q -b main
predictions ""
commit '2026-01-01T00:00:00+0000'
# The second line gets its verdict later. The author wrote it more than a day before it was committed,
# and both times are in another zone than UTC.
predictions silent
commit '2026-01-03T04:00:00+0500' '2026-01-02T00:00:00+0500'
on_main
# The same moments in seconds since 1970: 2026-01-01 00:00 and 2026-01-02 23:00, both UTC.
first_commit=1767225600 second_commit=1767394800
# times <second of line 2>: the file that noticed gets.
times() { printf 'line\tseconds\n1\t%s\n2\t%s\n3\t%s' "$first_commit" "$1" "$first_commit"; }

# table [milestone]: run "run", the script, as a stranger would. It sets status, out (stdout and stderr)
# and calls.
run=("$repo/recordings/table.sh")
table() {
  rm -f "$tmp/calls"
  status=0
  out=$(CALLS=$tmp/calls STAND_IN=$tmp/noticed PATH=$tmp/bin:$PATH "${run[@]}" "$@" 2>&1) || status=$?
  calls=$(cat "$tmp/calls" 2>/dev/null) || calls=
}
failed=0
# same <case> <got> <want>
same() {
  [[ $2 == "$3" ]] || { printf 'FAIL: %s: got\n%s\nwant\n%s\n' "$1" "$2" "$3" >&2; failed=1; }
}

# Files from before: a score of a recording that is gone from the index, one of another rule set, and
# a table. A recording that is unpacked already, and two that the index does not accept.
mkdir -p "$repo/.runs/gone" "$repo/.runs/02-a" "$repo/.recordings/quiet-2" \
  "$repo/.recordings/02-rejected" "$repo/.recordings/quiet-own"
for old in gone/one-set.score.json 02-a/mine.score.json table.md; do echo old >"$repo/.runs/$old"; done

rulesets='rulesets/get.sh one-set
rulesets/get.sh other-set
go build -o .tools/bin/noticed ./cmd/noticed'
read='-recordings .tools/table-recordings -runs .runs'
work=
said='accepted in recordings/index.tsv: recordings of faults: 1, quiet runs: 2'
for id in 02-a quiet-1 quiet-2; do
  for set in one-set other-set; do
    work+=$'\n'"noticed replay -recording $id -set $set $read -rules .tools/rulesets/$set"
    said+=$'\n'"replayed $id with $set"
  done
done
for set in one-set other-set; do
  work+=$'\n'"noticed score -recording 02-a -set $set $read -index recordings/index.tsv"
  work+=$'\n''scored against: 02-a quiet-1 quiet-2'
  said+=$'\n'"scored 02-a with $set"
done
dates='-first recordings/first.tsv -written'
beds='-beds recordings/milestones.tsv'
work+=$'\n'"noticed table -runs .runs -predictions predictions.csv $dates .runs/written.tsv $beds"
said+=$'\nthe table is in .runs/table.md'
new=$'.runs/02-a/one-set.score.json\n.runs/02-a/other-set.score.json'

table
same "first run: status" "$status" 0
same "first run: calls" "$calls" "$rulesets"$'\nrecordings/get.sh 02-a\nrecordings/get.sh quiet-1'"$work"
same "first run: output, without what noticed says" "$out" \
  $'deleted the table of an earlier run: .runs/table.md\n'"$said"
same "first run: the table has no old score" "$(cat "$repo/.runs/table.md")" "$new"
same "the committer's time of each line, in UTC" "$(cat "$repo/.runs/written.tsv")" "$(times "$second_commit")"

table
same "second run: status" "$status" 0
same "second run: no download, all replayed and scored again" "$calls" "$rulesets$work"

# stops <case> <words of the failing call> <the command that the output must name>: nothing is called
# after the one that failed, and no table is left.
stops() {
  echo old >"$repo/.runs/table.md"
  FAIL=$2 table
  local last
  last=$(grep -v '^scored against' <<<"$calls" | tail -n 1)
  [[ $status == 1 && $out == *"FAILED: $3"* && $out != *MadeUp* && $last == *"$2"* && ! -e $repo/.runs/table.md ]] ||
    { printf 'FAIL: %s: status %s, output:\n%s\ncalls:\n%s\n' "$1" "$status" "$out" "$calls" >&2; failed=1; }
}
stops "a rule set does not arrive" "rulesets/get.sh other-set" "rulesets/get.sh other-set"
stops "noticed does not build" "go build" "go build -o .tools/bin/noticed ./cmd/noticed"
stops "a replay fails in the middle" "replay -recording quiet-1 -set one-set" \
  ".tools/bin/noticed replay -recording quiet-1 -set one-set $read -rules .tools/rulesets/one-set"
log=.runs/quiet-1/one-set.replay.log
if [[ $out != *"(what it said is in $log)"* ]] || ! grep -q MadeUpAlert "$repo/$log"; then
  echo "FAIL: a replay fails: what noticed said is not in its log" >&2
  failed=1
fi
stops "a score fails" "score -recording 02-a -set one-set" \
  ".tools/bin/noticed score -recording 02-a -set one-set $read -index recordings/index.tsv"
stops "the table fails" "noticed table" ".tools/bin/noticed table"
rm -rf "$repo/.recordings"
stops "a download fails" "recordings/get.sh quiet-1" "recordings/get.sh quiet-1"

# Side by side: each replay waits for another one, so one after another would fail.
mkdir "$tmp/together"
CORES=2 TOGETHER=$tmp/together table
same "two cores: status" "$status" 0
same "two cores: the same lines" "$(sort <<<"$out" | grep -v '^OK')" "$(sort <<<"$said")"
CORES=3 FAIL="replay -recording quiet-1 -set one-set" table
[[ $status == 1 && $out == *"FAILED: "*"quiet-1 -set one-set"* && $calls != *"noticed score"* ]] ||
  { printf 'FAIL: a failing replay side by side: status %s, output:\n%s\n' "$status" "$out" >&2; failed=1; }

# No accepted run of a fault: an error, and not a table without rows.
index "02-rejected 02 no" "quiet-1 quiet yes"
echo old >"$repo/.runs/table.md"
table
[[ $status == 1 && $out == *"no accepted recording of a fault"* && -z $calls && ! -e $repo/.runs/table.md ]] ||
  { printf 'FAIL: no accepted fault run: status %s, output:\n%s\ncalls:\n%s\n' "$status" "$out" "$calls" >&2; failed=1; }

# make table MILESTONE=N, on an index with the beds of three milestones.
beds() { printf '%s\t%s\n' milestone bed_sha256 "$@" >"$repo/recordings/milestones.tsv"; }
beds 1 bed-1 2 bed-2 3 bed-3
runs_of_three=("old-a 02 yes bed-1" "old-quiet quiet yes bed-1" "new-a 02 yes bed-2" "new-rejected 02 no bed-2"
  "new-quiet quiet yes bed-2" "later-a 02 yes bed-3" "later-quiet quiet yes bed-3")
index "${runs_of_three[@]}"
rm -rf "$repo/.runs" "$repo/.recordings"
# Unpacked before: a run of milestone 1, one of milestone 3, and one that no index has.
mkdir -p "$repo/.recordings/old-a" "$repo/.recordings/later-a" "$repo/.recordings/quiet-stray"

table 1
same "milestone 1: status" "$status" 0
same "milestone 1: downloads what is not unpacked, into its folder" "$(grep '^recordings/get' <<<"$calls")" \
  "recordings/get.sh old-quiet .runs/milestone-1/recordings"
same "milestone 1: its beds alone" "$(grep '^scored against' <<<"$calls" | sort -u)" "scored against: old-a old-quiet"

# Left in the folder of milestone 2 from before: a recording of another milestone, as a folder and as
# a link, a link that leads nowhere, and a score of a run that is gone.
two=$repo/.runs/milestone-2
mkdir -p "$two/recordings/later-quiet" "$two/runs/gone"
ln -s "$repo/.recordings/later-a" "$two/recordings/later-a"
ln -s "$repo/nowhere" "$two/recordings/new-a"
echo old >"$two/runs/gone/one-set.score.json"

work=
said='accepted in .runs/milestone-2/index.tsv: recordings of faults: 2, quiet runs: 2'
read='-recordings .runs/milestone-2/recordings -runs .runs/milestone-2/runs'
for id in old-a new-a old-quiet new-quiet; do
  for set in one-set other-set; do
    work+=$'\n'"noticed replay -recording $id -set $set $read -rules .tools/rulesets/$set"
    said+=$'\n'"replayed $id with $set"
  done
done
for id in old-a new-a; do
  for set in one-set other-set; do
    work+=$'\n'"noticed score -recording $id -set $set $read -index .runs/milestone-2/index.tsv"
    work+=$'\n''scored against: new-a new-quiet old-a old-quiet'
    said+=$'\n'"scored $id with $set"
  done
done
two_written=.runs/milestone-2/written.tsv
tables="noticed table -runs .runs/milestone-2/runs -predictions predictions.csv $dates $two_written $beds"
work+=$'\n'"$tables"$'\n'"$tables -tsv"
said+=$'\nthe table is in .runs/milestone-2/table.md\nthe table is in .runs/milestone-2/table.tsv'
new=$(printf '.runs/milestone-2/runs/%s.score.json\n' new-a/one-set new-a/other-set old-a/one-set old-a/other-set)
downloads=$'\nrecordings/get.sh new-a .runs/milestone-2/recordings\nrecordings/get.sh new-quiet .runs/milestone-2/recordings'

# This run goes through the Makefile, so that "make table" has to pass the milestone on. "make check"
# runs this test, so the flags of the make above are taken away.
run=(env -u MAKEFLAGS -u MFLAGS -u MAKELEVEL make --no-print-directory -C "$repo" table)
table MILESTONE=2
run=("$repo/recordings/table.sh")
same "milestone 2: status" "$status" 0
same "milestone 2: calls" "$calls" "$rulesets$downloads$work"
same "milestone 2: output" "$out" "$said"
same "milestone 2: the table" "$(cat "$two/table.md")" "$new"
same "milestone 2: the other table" "$(cat "$two/table.tsv")" "$new"$'\ntab-separated'
same "milestone 2: the cut index" "$(cut -f1 "$two/index.tsv" | tr '\n' ' ')" \
  "id old-a old-quiet new-a new-rejected new-quiet "
same "milestone 2: its folder" "$(cd "$two/recordings" && echo *)" "new-a new-quiet old-a old-quiet"

table 2
same "milestone 2 again: status" "$status" 0
same "milestone 2 again: no download" "$calls" "$rulesets$work"

# Without a milestone: everything accepted, and .recordings holds it for close-milestone-1.sh.
table
same "all after a milestone: status" "$status" 0
[[ -d $repo/.recordings/old-quiet && ! -L $repo/.recordings/old-quiet ]] ||
  { echo "FAIL: all after a milestone: old-quiet is not unpacked in .recordings" >&2; failed=1; }

# Either of the two tables fails: neither is left.
for words in "noticed table" "-tsv"; do
  table 2
  FAIL=$words table 2
  [[ $status == 1 && $out == *"FAILED: .tools/bin/noticed table"* && ! -e $two/table.md && ! -e $two/table.tsv ]] ||
    { printf 'FAIL: the call with %s fails: status %s, output:\n%s\n' "$words" "$status" "$out" >&2; failed=1; }
done

# refused <case> <milestone> <words of the error>: before anything is called, and no table is left, which
# is said with the folder of the milestone.
refused() {
  mkdir -p "$repo/.runs/milestone-$2"
  echo old >"$repo/.runs/milestone-$2/table.md"
  table "$2"
  local deleted="deleted the table of an earlier run: .runs/milestone-$2/table.md"
  [[ $status == 1 && $out == "$deleted"$'\n'*"FAIL: $3"* && -z $calls && ! -e $repo/.runs/milestone-$2/table.md ]] ||
    { printf 'FAIL: %s: status %s, output:\n%s\ncalls:\n%s\n' "$1" "$status" "$out" "$calls" >&2; failed=1; }
}
refused "an unknown milestone" 7 "recordings/milestones.tsv has no milestone 7"
# As a number, 02 is 2, and its table would go into a second folder, .runs/milestone-02/.
refused "a milestone with a leading zero" 02 "recordings/milestones.tsv has no milestone 02"
index "${runs_of_three[@]}" "odd-a 02 no bed-9"
refused "a bed in no milestone" 2 "no milestone in recordings/milestones.tsv has the bed bed-9 of odd-a"
index "${runs_of_three[@]}"
beds 1 bed-1 2 bed-2 3 bed-3 3 bed-1
refused "a bed in two milestones" 2 "in recordings/milestones.tsv, a bed is under two milestones: bed-1"
beds 1 bed-1 2 bed-2 3 bed-3
index "old-a 02 yes bed-1" "old-quiet quiet yes bed-1" "new-a 02 no bed-2" "new-quiet quiet yes bed-2"
refused "no accepted fault run of its own" 2 "recordings/index.tsv has no accepted recording of a fault of milestone 2"

# When was a line written? A list in the git configuration of commits to pass over would give the
# second line the date of the commit before.
index "${usual[@]}"
in_repo rev-parse HEAD >"$tmp/passed-over"
in_repo config blame.ignoreRevsFile "$tmp/passed-over"
table
same "a list of commits to pass over" "$(cat "$repo/.runs/written.tsv")" "$(times "$second_commit")"
in_repo config --unset blame.ignoreRevsFile

# no_date <case> <words of the error> [folder of the repository]: an error before anything is called,
# and no table is left.
no_date() {
  local of=${3:-$repo}
  mkdir -p "$of/.runs"
  echo old >"$of/.runs/table.md"
  table
  [[ $status == 1 && $out == *"$2"* && -z $calls && ! -e $of/.runs/table.md ]] ||
    { printf 'FAIL: %s: status %s, output:\n%s\ncalls:\n%s\n' "$1" "$status" "$out" "$calls" >&2; failed=1; }
}
not_main="predictions.csv is not the one on origin/main"
predictions misleading
no_date "a line that is not committed" "$not_main"
commit '2026-01-04T00:00:00+0000'
no_date "a line that is committed and not on main" "$not_main"
in_repo reset -q --hard origin/main

# A branch with an older commit comes to main by a merge: the line is as new as the merge.
in_repo checkout -q -b side
predictions symptom
commit '2026-01-05T00:00:00+0000'
in_repo checkout -q main
GIT_COMMITTER_DATE='2026-01-07T00:00:00+0000' in_repo merge -q --no-ff -m made-up side
on_main
table
same "a line that a merge brought" "$(cat "$repo/.runs/written.tsv")" "$(times 1767744000)"

# A shallow clone, a copy without its history, and a git that does not run.
git clone -q --depth 1 "file://$repo" "$tmp/shallow"
run=("$tmp/shallow/recordings/table.sh")
no_date "a shallow clone" "needs git and a clone with its whole history" "$tmp/shallow"
git clone -q "file://$repo" "$tmp/copy"
rm -rf "$tmp/copy/.git"
run=("$tmp/copy/recordings/table.sh")
no_date "no repository" "needs git and a clone with its whole history" "$tmp/copy"
run=("$repo/recordings/table.sh")
mkdir "$tmp/nogit"
printf '#!/usr/bin/env bash\nexit 127\n' >"$tmp/nogit/git"
chmod +x "$tmp/nogit/git"
run=(env "PATH=$tmp/nogit:$tmp/bin:$PATH" "$repo/recordings/table.sh")
no_date "no git" "needs git and a clone with its whole history"
run=("$repo/recordings/table.sh")

# The files of this repository: milestone 1 has its five recordings.
cp "$root"/recordings/{index.tsv,milestones.tsv} "$repo/recordings/"
rm -rf "$repo/.runs" "$repo/.recordings"
table 1
[[ $status == 0 && $out == *"recordings of faults: 1, quiet runs: 4"* ]] ||
  { printf 'FAIL: the committed files: status %s, output:\n%s\n' "$status" "$out" >&2; failed=1; }

((failed == 0)) || exit 1
ok=1
echo "OK: make table"
