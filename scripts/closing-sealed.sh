# shellcheck shell=bash
# The points of closing milestone 4 about the six sealed outages: the checksum was on main before the rules
# were written, the list was opened after they were done and before any run of the six, no sealed file
# changed, and nothing that records or scores changed since without the page saying so. If it were wrong,
# rules written after seeing the outages could pass for rules written before.
#
# Sourced, never run: after closing.sh and closing-runs.sh, by a script that stands in the repository root.
# sealed_points <the full SHA of the commit that was scored> gives its lines through "point". It reads git
# and asks GitHub, and fetches nothing. No line names a sealed outage or a word of a sealed file.
#
# Every time comes from GitHub. The dates in git can be set to anything.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
# shellcheck disable=SC2154 # $jq comes from closing.sh

# A time as GitHub writes it. Two of them compare as texts.
is_time='def time: type == "string" and test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$");'
# What the title of a run of record.yml says, as {kind, publish, list}: whether it was a trial, whether it
# was to publish, and the names it ran. null if it is not of that form. A name that is more than letters and
# digits, such as ./NN, could be the file of one of the six, so such a list cannot be read either.
read_title='def read_title:
  [capture("^record, (?<kind>trial|full), publish (?<publish>true|false), (?<list>.*)$")
    | .list |= (try fromjson catch null)
    | select(.list | type == "array" and all(.[]; type == "string" and test("^[a-z0-9]+$")))] | .[0];'
# The first run of record.yml has number 1. Up to this one they have the title "record", which does not say
# what was run: the workflow got its run-name with pull request 108, before the six were picked.
last_untitled=10

whole_history() {
  [[ $(git rev-parse --is-shallow-repository) == false ]] ||
    { echo "this needs git and a clone with its whole history" >&2; return 1; }
}
# added <file>: the commit on origin/main that added it first. Nothing if none did.
added() { git log --first-parent --diff-filter=A --format=%H origin/main -- "$1" | tail -1; }
# on_line <commit> <of>: <commit> is <of> or one of its first parents.
on_line() {
  local line
  line=$(git rev-list --first-parent "$2") && grep -qx -- "$1" <<<"$line"
}

# pull_of <commit>: the pull request that became it. It leaves $pr_number, and in $pr_opened and $pr_merged
# GitHub's times. None and two are failures. Each commit is asked about once: there are 60 answers an hour.
pulls=''
pull_of() {
  local answer line api=https://api.github.com/repos/abd-ulbasit/who-noticed/commits
  [[ -n $1 ]] || return 1
  line=$(awk -v commit="$1" '$1 == commit' <<<"$pulls")
  if [[ -z $line ]]; then
    answer=$(curl -fsSL --retry 3 "$api/$1/pulls") ||
      { echo "the GitHub API did not give the pull request of $1 (a rate limit, or no network?)" >&2; return 1; }
    line=$("$jq" -r --arg commit "$1" "$is_time"'
      [.[] | select(.merge_commit_sha == $commit and .merged_at != null)] |
      if length == 1 and (.[0] | (.number | type) == "number" and (.created_at | time) and (.merged_at | time))
      then .[0] | "\($commit) \(.number) \(.created_at) \(.merged_at)" else error("no") end' \
      <<<"$answer" 2>/dev/null) || line=
    [[ -n $line ]] || { echo "GitHub does not give one merged pull request for $1" >&2; return 1; }
    pulls+=$line$'\n'
  fi
  read -r _ pr_number pr_opened pr_merged <<<"$line"
}

# 1
checkout_and_score() {
  local dirty
  [[ $scored =~ ^[0-9a-f]{40}$ ]] || { echo "the scored commit is not a full SHA" >&2; return 1; }
  dirty=$(git status --porcelain --untracked-files=normal) || return 1
  [[ -z $dirty && $(git rev-parse HEAD) == "$(git rev-parse origin/main)" ]] ||
    { echo "the checkout is not clean, or it is not the newest commit of origin/main" >&2; return 1; }
  on_line "$scored" origin/main && on_line "$opening" "$scored"
}

# 2
checksum_unchanged() {
  local commits text
  commits=$(git rev-list --first-parent origin/main -- specs/sealed.txt) || return 1
  text=$(git cat-file blob origin/main:specs/sealed.txt) || return 1
  [[ -n $checksum && $commits == "$checksum" && $text =~ ^[0-9a-f]{64}\ \ specs/sealed/LIST$ ]] &&
    (($(git cat-file blob origin/main:specs/sealed.txt | wc -l) == 1))
}

# The list's commit is the opening: no commit on origin/main before it touched specs/sealed/, or the fault
# file or test data of one of the six. Only these paths are looked at, so a copy under another name or path
# is not seen. A search by content would not do: test data of different faults is often the same text.
list_came_first() {
  local id paths=(specs/sealed)
  for id in ${six//|/ }; do paths+=("specs/faults/$id.yaml" "internal/spec/testdata/fault$id"); done
  [[ $(git rev-list --first-parent origin/main -- "${paths[@]}" | tail -1) == "$opening" ]] ||
    { echo "a sealed file, or a copy of one, was on origin/main before the list" >&2; return 1; }
}

# 3. It leaves $opening_at, when the opening's pull request was opened, for closing-opened.sh.
# The checksum was merged before each pull request with rules was opened. Each of those was merged before
# the opening was opened. The opening was opened before each run that names one of the six, on any branch.
order_by_github() {
  local sealed_at commits commit named created number
  list_came_first || return 1
  pull_of "$checksum" || return 1
  sealed_at=$pr_merged
  pull_of "$opening" || return 1
  opening_at=$pr_opened
  commits=$(git rev-list --first-parent origin/main -- rules) || return 1
  [[ -n $commits ]] || { echo "no commit on origin/main changed rules/" >&2; return 1; }
  for commit in $commits; do
    pull_of "$commit" || return 1
    [[ $sealed_at < $pr_opened && $pr_merged < $opening_at ]] ||
      { echo "the pull request of $commit is not between the checksum and the opening" >&2; return 1; }
  done
  github=$(recording_runs) || return 1
  # One line for each run that names one of the six, or whose title cannot be read.
  named=$("$jq" -Rnr --arg six "^($six)\$" --argjson last "$last_untitled" "$is_time$read_title"'
    inputs | split("\t") as [$number, $attempts, $status, $title, $created] |
    select($title != "record" or ($number | tonumber) > $last) |
    ($title | read_title) as $run |
    if ($created | time) and $run != null then select(any($run.list[]; test($six))) | "\($created) \($number)"
    else "unreadable \($number)" end' <<<"$github") || return 1
  [[ -n $named ]] || { echo "no run of record.yml names one of the six" >&2; return 1; }
  while read -r created number; do
    [[ $created != unreadable ]] ||
      { echo "run $number of record.yml has a title or a time that cannot be read" >&2; return 1; }
    [[ $opening_at < $created ]] ||
      { echo "run $number of record.yml was not created after the opening's pull request" >&2; return 1; }
  done <<<"$named"
}

# 4
rules_unchanged() {
  local tag tree commit files
  tag=$(git rev-parse -q --verify 'refs/tags/rules-1^{commit}') || tag=none
  # The rules are finished and tagged, and then the list is opened. Where the tag stands, not when it was made.
  on_line "$tag" "$opening^" || { echo "there is no tag rules-1 on origin/main before the opening" >&2; return 1; }
  tree=$(git rev-parse -q --verify origin/main:rules) || return 1
  for commit in "$tag" "$opening" "$scored"; do
    [[ $(git rev-parse -q --verify "$commit:rules") == "$tree" ]] || return 1
  done
  # A link would let the text of a rule change in another folder.
  files=$(git ls-tree -r origin/main -- rules) && awk '$1 !~ /^100/ {exit 1}' <<<"$files"
}

# 5. Up to now, not only to the score: the sentences of the page are made again at the newest commit. The
# links of both times go under the one heading, which a "###" heading can divide.
# may_change <path>: it may change after the checksum. A name that git has to quote is none of them.
may_change() {
  local allowed="^(rules/|docs/|README\.md$|specs/sealed/|specs/faults/($six)\.yaml$"
  allowed+="|internal/spec/testdata/fault($six)/|internal/spec/faults_test\.go$|predictions\.csv$"
  allowed+="|recordings/[^/]*\.tsv$|recordings/trials/)"
  [[ $1 != docs/PRD.md ]] || return 1
  [[ $1 =~ $allowed ]] ||
    { [[ $1 =~ ^internal/spec/faults_[^/]*_test\.go$ ]] && ! git cat-file -e "$checksum:$1" 2>/dev/null; }
}
nothing_else_changed() {
  local commits commit files path page link without='' heading='## Changed between checksum and score'
  [[ -n $checksum ]] || return 1
  commits=$(git rev-list --first-parent "$checksum..origin/main") || return 1
  page=$(git cat-file blob origin/main:docs/milestones/4.md |
    awk -v heading="$heading" '/^##? / {inside = $0 == heading} inside') || return 1
  for commit in $commits; do
    # Without rename detection a renamed file is here with both names.
    files=$(git -c core.quotePath=false diff-tree -r --no-renames --name-only "$commit^" "$commit") || return 1
    while IFS= read -r path; do
      if [[ -z $path ]] || may_change "$path"; then continue; fi
      link=https://github.com/abd-ulbasit/who-noticed/pull/
      pull_of "$commit" && grep -qE "$link$pr_number([^0-9]|$)" <<<"$page" || without+=" $commit"
      break
    done <<<"$files"
  done
  [[ -z $without ]] ||
    { echo "under \"$heading\" of docs/milestones/4.md there is no link of the pull request of:$without" >&2
      return 1; }
}

# 6. What LIST says is compared with a list made here from the files that are there, so that a file that is
# missing, changed, one too many, listed twice or outside these folders each makes a difference.
sealed_files_unchanged() {
  local sum listed tree meta mode object path found=''
  sum=$(git cat-file blob origin/main:specs/sealed/LIST | shasum -a 256) || return 1
  [[ $(git cat-file blob origin/main:specs/sealed.txt) == "${sum%% *}  "* ]] || return 1
  listed=$(git cat-file blob origin/main:specs/sealed/LIST | LC_ALL=C sort) || return 1
  tree=$(git ls-tree -r origin/main -- specs/sealed internal/spec/testdata) || return 1
  # The path is all that stands after the tab, with a space at its end. A name with a line break or a letter
  # outside ASCII comes in quotes: it is in these folders all the same.
  while IFS=$'\t' read -r meta path; do
    mode=${meta%% *} object=${meta##* }
    [[ $path =~ ^\"?(specs/sealed/|internal/spec/testdata/fault($six)/) && $path != specs/sealed/LIST ]] || continue
    [[ $mode == 100* ]] || return 1
    sum=$(git cat-file blob "$object" | shasum -a 256) || return 1
    found+="${sum%% *}  $path"$'\n'
  done <<<"$tree"
  [[ $six != none && $listed == "$(printf %s "$found" | LC_ALL=C sort)" ]]
}

# 7. At the scored commit and now: the score read the fault files of the first.
fault_files_are_sealed() {
  local commit tree meta mode object path id
  for commit in "$scored" origin/main; do
    tree=$(git ls-tree -r "$commit" -- specs/faults) && [[ -n $tree ]] || return 1
    while IFS=$'\t' read -r meta path; do
      mode=${meta%% *} object=${meta##* }
      [[ $mode == 100* && $path =~ ^specs/faults/(0[1-9]|1[0-8]|quiet|$six)\.yaml$ ]] || return 1
      id=${BASH_REMATCH[1]}
      [[ ! $id =~ ^($six)$ ]] ||
        [[ $object == "$(git rev-parse -q --verify "origin/main:specs/sealed/$id.yaml")" ]] || return 1
    done <<<"$tree"
  done
}

sealed_points() {
  scored=$1
  point "the clone has its whole history" .git whole_history
  whole_history 2>/dev/null || return 0
  checksum=$(added specs/sealed.txt) || checksum=
  opening=$(added specs/sealed/LIST) || opening=
  # The ids of the six, as 19|20|...: from the sealed list, never from whoever calls.
  six=$(git cat-file blob origin/main:specs/sealed/LIST 2>/dev/null |
    sed -nE 's#^[0-9a-f]{64}  specs/sealed/(19|2[0-4])\.yaml$#\1#p' | paste -sd'|' -) || six=
  six=${six:-none}
  point "the checkout is clean and newest, and the scored commit is on main, not before the opening" \
    origin/main checkout_and_score
  point "the checksum came in one commit, is one line and was never changed" specs/sealed.txt checksum_unchanged
  point "by GitHub's clock: checksum, then rules, then opening, then the runs of the six" rules order_by_github
  point "the rules are the same at the tag rules-1, at the opening, at the score and now" rules rules_unchanged
  point "nothing else changed since the checksum, or the page links the pull request" \
    docs/milestones/4.md nothing_else_changed
  point "the sealed files are those of the checksum, and no other" specs/sealed/LIST sealed_files_unchanged
  point "the fault files of the six are the sealed ones, and there is no other" specs/faults \
    fault_files_are_sealed
}
