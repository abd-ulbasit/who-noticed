#!/usr/bin/env bash
# Try sealed_points of scripts/closing-sealed.sh on a made-up repository: one history that passes, then
# plants for each point. curl is a stand-in that answers from files, so nothing here reaches the network.
# Every word in the made-up sealed files is made up: no outage is meant by any of them.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# The made-up repository must see no setting and no repository of whoever runs this.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

mkdir "$tmp/bin"
# The answers stand in ../api: pulls-SHA.json and runs-PAGE.json. What has no file is refused, as curl -f
# does at a rate limit.
cat >"$tmp/bin/curl" <<'END'
#!/usr/bin/env bash
api='https://api.github.com/repos/abd-ulbasit/who-noticed/'
[[ $# == 4 && "$1 $2 $3" == "-fsSL --retry 3" ]] || { echo "stand-in: $*" >&2; exit 2; }
case $4 in
  "${api}actions/workflows/record.yml/runs?per_page=100&page="*) file=../api/runs-${4##*=}.json ;;
  "${api}commits/"*/pulls) commit=${4%/pulls}; file=../api/pulls-${commit##*/}.json ;;
  *) echo "stand-in: $*" >&2; exit 2 ;;
esac
echo "$4" >>../api/asked
[[ -f $file ]] || { echo "curl: (22) The requested URL returned error: 403" >&2; exit 22; }
cat "$file"
END
chmod +x "$tmp/bin/curl"

# The functions down to "fill" write into the made-up repository, which is the working folder.
in_repo() {
  git -c user.name=made-up -c user.email=made-up -c commit.gpgsign=false -c maintenance.auto=false "$@"
}
# Git's dates run backwards here: the newest commit has the oldest date. Only GitHub's times count.
commits=0
commit() {
  commits=$((commits + 1))
  in_repo add -A
  GIT_COMMITTER_DATE="$((2000000000 - commits * 86400)) +0000" GIT_AUTHOR_DATE="2001-01-01T00:00:00Z" \
    in_repo commit -q --allow-empty -m made-up
  in_repo update-ref refs/remotes/origin/main HEAD
  head=$(git rev-parse HEAD)
}
# day <n>: a time of GitHub.
day() { printf '2030-01-%02dT00:00:00Z' "$1"; }
# pr <day opened> <day merged>: the pull request of the newest commit. Its number is that of the commit.
pr() {
  printf '[{"number":%s,"created_at":"%s","merged_at":"%s","merge_commit_sha":"%s"}]\n' \
    "$commits" "$(day "$1")" "$(day "$2")" "$head" >"../api/pulls-$head.json"
}
# change <file>: one more line in it.
change() { mkdir -p "$(dirname "$1")" && echo marmalade >>"$1"; }
# add_run <number> <day> <title>: one run of record.yml, as GitHub's API gives it.
add_run() {
  "$jq" --argjson number "$1" --arg at "$(day "$2")" --arg title "$3" '.workflow_runs += [{run_number: $number,
    run_attempt: 1, status: "completed", head_branch: "side", display_title: $title, created_at: $at}]' \
    ../api/runs-1.json >../api/new && mv ../api/new ../api/runs-1.json
}
titled() { printf 'record, full, publish false, %s' "$1"; }
# page <line under the heading> <line under another heading>
page() {
  printf '# Page\n\n## Changed between checksum and score\n\n%s\n\n## Other\n\n%s\n' "$1" "$2" \
    >docs/milestones/4.md
}

# What a case can change in the history before it is made.
list_line='' sealed_more='\n' rules=yes rule_link='' in_opening='' checksum_file=specs/sealed.txt early=''
# fill: base, the checksum (S), two commits of rules, the tag, the opening (O), a commit after the runs,
# which is the scored one (C), and one more. Days 2 to 9 are those of the pull requests up to O.
# shellcheck disable=SC2094 # LIST is made from the other files of its folder
fill() {
  local file
  commits=0
  mkdir -p ../api docs/milestones specs/faults internal/spec internal/score bed recordings
  page '' ''
  for file in README.md go.mod docs/PRD.md specs/limits.yaml internal/score/score.go bed/values.yaml \
    specs/faults/01.yaml specs/faults/quiet.yaml internal/spec/faults_test.go internal/spec/faults_old_test.go; do
    echo made-up >"$file"
  done
  printf '/.tools/\n/scripts/\n' >.gitignore
  in_repo init -q -b main && commit

  mkdir -p specs/sealed internal/spec/testdata/fault19 internal/spec/testdata/fault20
  for file in specs/sealed/19.yaml specs/sealed/20.yaml specs/sealed/pool.tsv \
    internal/spec/testdata/fault19/works.txt internal/spec/testdata/fault20/works.txt; do
    echo "marmalade $file" >"$file"
  done
  printf marmalade >specs/sealed/nonce
  {
    shasum -a 256 internal/spec/testdata/fault*/* specs/sealed/[0-9n]* specs/sealed/pool.tsv
    [[ -z $list_line ]] || echo "$list_line"
  } >specs/sealed/LIST
  mv specs/sealed internal/spec/testdata/fault19 internal/spec/testdata/fault20 ../api/
  printf "%s  specs/sealed/LIST$sealed_more" "$(shasum -a 256 ../api/sealed/LIST | cut -d' ' -f1)" >"$checksum_file"
  commit && pr 1 3 && checksum=$head
  # A file that was on main before the rules were written, and was taken away again.
  [[ -z $early ]] || { change "$early" && commit && pr 3 4 && in_repo rm -q "$early" && commit; }

  if [[ -n $rules ]]; then
    mkdir rules && echo one >rules/a.yaml
    [[ -z $rule_link ]] || ln -s ../README.md rules/b.yaml
    commit && pr 4 5 && first_rule=$head
    echo two >>rules/a.yaml && change docs/note.md && commit && pr 6 7 && second_rule=$head
  fi
  in_repo tag rules-1

  mkdir -p internal/spec/testdata
  mv ../api/sealed specs/ && mv ../api/fault19 ../api/fault20 internal/spec/testdata/
  cp specs/sealed/19.yaml specs/sealed/20.yaml specs/faults/
  change internal/spec/faults_new_test.go && change internal/spec/faults_test.go
  [[ -z $in_opening ]] || echo more >>rules/a.yaml
  commit && pr 8 9 && opening=$head

  echo '{"workflow_runs":[]}' >../api/runs-2.json
  cp ../api/runs-2.json ../api/runs-1.json
  add_run 1 1 record
  add_run 11 1 "$(titled '["190","quiet"]')"
  add_run 12 10 "$(titled '["19","20","quiet"]')"
  for file in README.md predictions.csv recordings/runs.tsv recordings/trials/12/made.json; do change "$file"; done
  [[ $in_opening != back ]] || in_repo checkout -q HEAD^ -- rules
  commit && pr 11 12 && scored=$head
  change docs/later.md && commit && pr 13 14
}

made=$tmp/made
mkdir -p "$made"/repo/{scripts,.tools/bin}
cp "$root"/scripts/{closing.sh,closing-runs.sh,closing-sealed.sh,get-tools.sh,tools.txt} "$made/repo/scripts/"
ln -s "$jq" "$jq.sha256" "$made/repo/.tools/bin/"
# It is called as scripts/close-milestone-4.sh will call it.
cat >"$made/repo/scripts/caller.sh" <<'END'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
out=.runs/milestone-4
source scripts/closing.sh
source scripts/closing-runs.sh
source scripts/closing-sealed.sh
sealed_points "$1"
# What closing-opened.sh reads after it.
echo "left: opening ${opening_at-}, runs ${github:+filled}"
((failed == 0))
END
chmod +x "$made/repo/scripts/caller.sh"
cp -R "$made" "$tmp/empty"
cd "$made/repo"
fill
printf '%s=%s\n' checksum "$checksum" first_rule "$first_rule" second_rule "$second_rule" opening "$opening" \
  scored "$scored" commits "$commits" >"$tmp/made.vars"
made_commits=$commits

work=$tmp/work
# madeup [variable=value...]: a fresh copy of the history that passes, or a new history if a variable says so.
madeup() {
  cd "$tmp"
  rm -rf "$work"
  if (($#)); then
    cp -R "$tmp/empty" "$work" && cd "$work/repo" && local "$@" && fill
  else
    cp -R "$made" "$work" && cd "$work/repo"
    # shellcheck source=/dev/null
    . "$tmp/made.vars"
  fi
}

failed=0
report() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}
# Run the points. Whatever they find, they may name no sealed outage and no word of a sealed file.
closing() {
  status=0
  out=$(PATH="$tmp/bin:$PATH" scripts/caller.sh "$scored" 2>&1) || status=$?
  ! grep -qE 'marmalade|(19|20)\.yaml|fault(19|20)' <<<"$out" || report "a sealed outage or a word is printed"
}
# expect <case> <the lines that must say FAIL, and no others>
expect() {
  closing
  [[ $(grep '^FAIL' <<<"$out" || true) == "$2" && $status == $((${#2} > 0)) ]] || report "$1"
}
# plant <case> <lines> command...: the command spoils a fresh copy of the history that passes.
plant() {
  local name=$1 want=$2
  shift 2
  madeup
  "$@"
  expect "$name" "$want"
}
passes() { plant "$1" '' "${@:2}"; }
# says <text>: the last run said why.
says() { [[ $out == *"$1"* ]] || report "not said: $1"; }

whole="FAIL: the clone has its whole history: .git"
checkout="FAIL: the checkout is clean and newest, and the scored commit is on main, not before the opening: origin/main"
checksummed="FAIL: the checksum came in one commit, is one line and was never changed: specs/sealed.txt"
order="FAIL: by GitHub's clock: checksum, then rules, then opening, then the runs of the six: rules"
ruled="FAIL: the rules are the same at the tag rules-1, at the opening, at the score and now: rules"
changed="FAIL: nothing else changed since the checksum, or the page links the pull request: docs/milestones/4.md"
sealed="FAIL: the sealed files are those of the checksum, and no other: specs/sealed/LIST"
faults="FAIL: the fault files of the six are the sealed ones, and there is no other: specs/faults"

passes "the history that passes" true
[[ $(grep -c '^OK: ' <<<"$out") == 8 ]] || report "eight points"
says "left: opening $(day 8), runs filled"
# Four commits and two pages of runs, each asked once.
[[ $(wc -l <../api/asked) -eq 6 && -z $(sort ../api/asked | uniq -d) ]] || report "asked: $(cat ../api/asked)"
plant "a shallow clone" "$whole" eval 'git rev-parse HEAD >.git/shallow'
says "needs git and a clone with its whole history"

# 1. The checkout and the scored commit.
plant "a file that git does not know" "$checkout" change new.txt
plant "a changed file" "$checkout" change go.mod
plant "not the newest commit" "$checkout" in_repo checkout -q HEAD^
aside() { in_repo checkout -q -b side && change docs/side.md && commit && scored=$head && in_repo checkout -q main &&
  in_repo update-ref refs/remotes/origin/main main; }
plant "a scored commit that is not on main" "$checkout" aside
plant "a scored commit before the opening" "$checkout" eval 'scored=$second_rule'
plant "a scored commit that is no full SHA" "$checkout" eval 'scored=${scored:0:12}'
passes "the opening is the scored commit" eval 'scored=$opening'

# 2. The checksum file.
again() { change specs/sealed.txt && commit; }
plant "sealed.txt changed later" "$checksummed"$'\n'"$changed" again
back() { cp specs/sealed.txt ../before && again && cp ../before specs/sealed.txt && commit; }
plant "sealed.txt changed later and changed back" "$checksummed"$'\n'"$changed" back
for more in '\n\n' '\nmore\n' ''; do
  madeup sealed_more="$more"
  expect "sealed.txt that is not one line: $more" "$checksummed"
done

madeup checksum_file=specs/other.txt
expect "no sealed.txt at all" "$checksummed"$'\n'"$order"$'\n'"$changed"$'\n'"$sealed"

# 3. The order, by GitHub's clock.
repr() { head=$1 && pr "$2" "$3"; }
plant "the rules opened in the second of the checksum's merge" "$order" eval 'repr $first_rule 3 5'
plant "the rules merged in the second of the opening's opening" "$order" eval 'repr $second_rule 6 8'
plant "a run created in the second of the opening's opening" "$order" add_run 13 8 "$(titled '["20"]')"
plant "rules opened before the checksum was merged, merged after" "$order" eval 'repr $first_rule 2 5'
plant "rules merged after the opening was opened" "$order" eval 'repr $second_rule 6 10'
plant "a run from another branch before the opening" "$order" add_run 13 5 "$(titled '["quiet","20"]')"
says "run 13 of record.yml was not created after"
late() { change rules/a.yaml && commit && pr 15 16; }
plant "a rules commit after the opening" "$order"$'\n'"$ruled" late
late_and_back() { late && sed '$d' rules/a.yaml >../less && cp ../less rules/a.yaml && commit && pr 17 18; }
plant "a rules commit after the opening, taken back" "$order" late_and_back
madeup in_opening=yes
expect "a rule changed in the opening's own pull request" "$order"$'\n'"$ruled"
madeup in_opening=back
expect "a rule changed in the opening and taken back before the score" "$order"$'\n'"$ruled"
# merged <file>: a change of it that a merge brought, with its pull request, and it is scored.
merged() {
  in_repo checkout -q -b side && change "$1" && commit && in_repo checkout -q main &&
    in_repo merge -q --no-ff -m made-up side && in_repo update-ref refs/remotes/origin/main HEAD &&
    head=$(git rev-parse HEAD) && pr 15 16 && scored=$head
}
plant "rules that a merge brought after the opening" "$order"$'\n'"$ruled" merged rules/a.yaml
# GitHub's answer about one commit: answer <commit variable> <jq program on the answer>
answer() { "$jq" -c "$2" "../api/pulls-${!1}.json" >../api/new && mv ../api/new "../api/pulls-${!1}.json"; }
for which in checksum opening first_rule; do
  plant "$which: an empty answer" "$order" eval "cp /dev/null ../api/pulls-\$$which.json"
  plant "$which: an empty list" "$order" answer "$which" '[]'
  plant "$which: a refused request" "$order" eval "rm ../api/pulls-\$$which.json"
done
plant "a message and no list" "$order" answer checksum '{message: "API rate limit exceeded"}'
plant "two pull requests of one commit" "$order" answer checksum '. + .'
plant "a pull request that was not merged" "$order" answer checksum '.[0].merged_at = null'
plant "a pull request of another commit" "$order" answer checksum '.[0].merge_commit_sha = "0000"'
plant "a time that is none" "$order" answer checksum '.[0].merged_at = "0"'
passes "another pull request that was closed beside it" answer checksum '[.[0], (.[0] | .merged_at = null)]'
for page_of in 1 2; do
  plant "runs $page_of: an empty answer" "$order" cp /dev/null "../api/runs-$page_of.json"
  plant "runs $page_of: a refused request" "$order" rm "../api/runs-$page_of.json"
  plant "runs $page_of: a message" "$order" eval "echo '{\"message\":\"no\"}' >../api/runs-$page_of.json"
done
plant "runs: an empty list" "$order" cp ../api/runs-2.json ../api/runs-1.json
no_such_run() { "$jq" -c 'del(.workflow_runs[2])' ../api/runs-1.json >../api/new && mv ../api/new ../api/runs-1.json; }
plant "no run of the six" "$order" no_such_run
says "no run of record.yml names one of the six"
for title in record "$(titled '[20')" "$(titled '[20]')" "$(titled '"20"')" "$(titled '["./20"]')" \
  "$(titled '["20 "]')" "record, short, publish false, [\"quiet\"]"; do
  plant "a title that cannot be read: $title" "$order" add_run 13 15 "$title"
done
says "run 13 of record.yml has a title or a time that cannot be read"
no_time() { add_run 13 15 "$(titled '["quiet"]')" && sed 's/2030-01-15T00:00:00Z//' ../api/runs-1.json >../api/new &&
  mv ../api/new ../api/runs-1.json; }
plant "a run without a time" "$order" no_time
passes "an old run without a list, up to run 10" add_run 10 1 record
bare_11() { "$jq" -c '(.workflow_runs[] | select(.run_number == 11)).display_title = "record"' ../api/runs-1.json \
  >../api/new && mv ../api/new ../api/runs-1.json; }
plant "a run without a list, from run 11 on" "$order" bare_11
says "run 11 of record.yml has a title or a time that cannot be read"
passes "a run of nothing sealed before the opening" add_run 13 1 "$(titled '["02","quiet"]')"
madeup rules=
expect "no commit changed rules/" "$order"$'\n'"$ruled"
# No sealed file, and no copy at the path where it is used, was on main before the list came. The list itself
# counts from its first time: here its second time is after the rules, and the tag does not hold what stood
# at the first.
for file in specs/sealed/19.yaml specs/faults/20.yaml internal/spec/testdata/fault19/works.txt; do
  madeup early="$file"
  expect "$file on main before the rules" "$order"
done
says "was on origin/main before the list"
madeup early=specs/sealed/LIST
expect "the list added and taken away before the rules, and added again" "$order"$'\n'"$ruled"

# 4. The rules.
plant "no tag" "$ruled" in_repo tag -d rules-1 >/dev/null
plant "the tag moved to a commit with other rules" "$ruled" eval 'in_repo tag -f rules-1 $first_rule >/dev/null'
beside() { in_repo checkout -q -b side "$second_rule" && commit && in_repo tag -f rules-1 >/dev/null &&
  in_repo checkout -q main && in_repo update-ref refs/remotes/origin/main main; }
plant "the tag beside main, with the same rules" "$ruled" beside
plant "the tag on the opening itself" "$ruled" eval 'in_repo tag -f rules-1 $opening >/dev/null'
plant "the tag on the scored commit, after the opening" "$ruled" eval 'in_repo tag -f rules-1 $scored >/dev/null'
at_score() { late && scored=$head && sed '$d' rules/a.yaml >../less && cp ../less rules/a.yaml && commit && pr 17 18; }
plant "other rules at the scored commit alone" "$order"$'\n'"$ruled" at_score
madeup rule_link=yes
expect "a link among the rules" "$ruled"

# 5. Between checksum and score.
# between <file> [<line under the heading> [<line under another one>]]: a change of the file is scored.
between() { change "$1" && commit && pr 15 16 && scored=$head && page "${2-}" "${3-}" && commit; }
link=https://github.com/abd-ulbasit/who-noticed/pull
next=$((made_commits + 1))
for file in go.mod specs/limits.yaml docs/PRD.md internal/score/score.go bed/values.yaml; do
  plant "$file changed, without a link" "$changed" between "$file"
  says "under \"## Changed between checksum and score\" of docs/milestones/4.md there is no link of the pull"
  says "request of: $scored"
  passes "$file changed, with a link" between "$file" "- Why: $link/$next."
  plant "$file changed, with the link elsewhere" "$changed" between "$file" '' "$link/$next"
done
plant "the link of another number" "$changed" between go.mod "$link/${next}0"
for file in specs/faults/01.yaml internal/spec/faults_old_test.go internal/spec/testdata/fault01/a.txt \
  internal/spec/testdata/fault21/a.txt internal/spec/faults_sub/a_test.go recordings/get.sh recordings/sub/a.tsv \
  rulesets/a.yaml $'docs\nmore'; do
  plant "$file changed" "$changed" between "$file"
done
renamed() { in_repo mv internal/score/score.go docs/score.go && commit && pr 15 16 && scored=$head; }
plant "a file renamed out of internal/score" "$changed" renamed
unrequested() { change go.mod && commit && scored=$head; }
plant "a change without a pull request" "$changed" unrequested
plant "a change that a merge brought" "$changed" merged go.mod

# after <file> [<line under the heading>]: a change of the file came after the scored commit.
after() { change "$1" && commit && pr 15 16 && page "${2-}" '' && commit; }
for file in recordings/new-rules.sh specs/limits.yaml; do
  plant "$file changed after the score, without a link" "$changed" after "$file"
  passes "$file changed after the score, with a link" after "$file" "- Why: $link/$next."
  passes "$file changed after the score, with a link under a heading of its own" after "$file" \
    $'### After the score\n\n'"- Why: $link/$next."
done

# 6. The sealed files. They are changed after the scored commit.
later() { "$@" && commit; }
for file in specs/sealed/pool.tsv internal/spec/testdata/fault20/works.txt specs/sealed/more.txt \
  internal/spec/testdata/fault19/more.txt; do
  plant "one more line in $file" "$sealed" later change "$file"
done
plant "a sealed file that is gone" "$sealed" later rm specs/sealed/pool.tsv
# git puts the first two kinds of name in quotes, and "read" would cut the space off the last.
# A name with a line break is one that git has to quote, which is not among the files that may change.
plant "one more file with a line break in its name" "$changed"$'\n'"$sealed" later change $'specs/sealed/a\nb'
for file in $'specs/sealed/\303\251.yaml' $'internal/spec/testdata/fault19/\303\251.txt' 'specs/sealed/LIST '; do
  plant "one more file with a name that is easy to miss: $file" "$sealed" later change "$file"
done
linked() { rm specs/sealed/nonce && ln -s marmalade specs/sealed/nonce; }
plant "a link with the listed text" "$sealed" later linked
sum=$(printf made-up'\n' | shasum -a 256 | cut -d' ' -f1)
for line in "$sum  go.mod" "$sum  specs/sealed/../../go.mod" "$sum  $PWD/go.mod" \
  "$(cd "$made/repo" && grep pool specs/sealed/LIST)"; do
  madeup list_line="$line"
  expect "a list with: $line" "$sealed"
done
other_sum() { echo "$sum  specs/sealed/LIST" >specs/sealed.txt && commit; }
plant "a list that does not have the checksum" "$checksummed"$'\n'"$changed"$'\n'"$sealed" other_sum

# 7. The fault files.
plant "a copy that differs" "$faults" later change specs/faults/19.yaml
at_score_only() { change specs/faults/20.yaml && commit && scored=$head &&
  cp specs/sealed/20.yaml specs/faults/ && commit; }
plant "a copy that differed at the scored commit" "$faults" at_score_only
plant "a fault file of no one" "$changed"$'\n'"$faults" later change specs/faults/21.yaml
plant "a fault file with a space behind its name" "$changed"$'\n'"$faults" later change 'specs/faults/01.yaml '
passes "a copy that was taken out" later rm specs/faults/20.yaml

((failed == 0)) || exit 1
ok=1
echo "OK: the sealed points of closing milestone 4"
