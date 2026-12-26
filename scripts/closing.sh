# shellcheck shell=bash
# The points that the scripts which close a milestone share. It exists so that each is written once.
# If it were wrong, a milestone would be closed with a run left out, or with too few of them.
#
# Sourced, never run: by a script that has set -euo pipefail, stands in the repository root, and has set
# $out to the folder that "make table" left, such as .runs/milestone-2.
# It gives: point, holds, release_points, bed_point, number_points, recording_points, stranger_points,
# page_points, table_points, whole_table_points, and $failed, which is 1 after a point that failed.
# No output of a point names a fault, a verdict, an alert or a recording, so that it can be passed on.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk or jq, not by the shell
# shellcheck disable=SC2034 # $failed is read by the scripts that source this
index=recordings/index.tsv
beds=recordings/milestones.tsv
table=${out:?}/table.tsv
runs=$out/runs
sets='stack-defaults awesome'
scripts/get-tools.sh jq
jq=.tools/bin/jq

failed=0
# point <what> <file> command...: one line, OK or FAIL.
point() {
  local what=$1 file=$2
  shift 2
  if "$@"; then
    echo "OK: $what: $file"
  else
    echo "FAIL: $what: $file" >&2
    failed=1
  fi
}
# point runs its command under "if", where bash does not stop at an error. So the commands below check
# each step themselves.

# Nothing is left out: every ID.json in a release of this repository has a line in the index, with the
# id, fault, accepted and sha256 that it was released with. A run cannot be left out by a "no" in the
# index. The releases come from the public API, with no token, page after page until an empty one.
released_are_listed() {
  local number=1 answer count urls='' url report line released='' different
  local api='https://api.github.com/repos/abd-ulbasit/who-noticed/releases?per_page=100&page='
  while :; do
    answer=$(curl -fsSL --retry 3 "$api$number") ||
      { echo "the GitHub API did not give page $number of the releases (a rate limit, or no network?)" >&2; return 1; }
    # An answer that is empty or not a list must not pass for the last page.
    count=$("$jq" 'if type == "array" then length else error("not a list") end' <<<"$answer" 2>/dev/null) || count=
    [[ -n $count ]] || { echo "page $number of the releases is not a list" >&2; return 1; }
    [[ $count != 0 ]] || break
    urls+=$("$jq" -r '.[].assets[] | select(.name | endswith(".json")) | .browser_download_url' <<<"$answer")$'\n' ||
      return 1
    number=$((number + 1))
  done
  [[ -n ${urls//$'\n'/} ]] || { echo "the releases hold no ID.json" >&2; return 1; }
  for url in $urls; do
    report=$(curl -fsSL --retry 3 "$url") || { echo "a released ID.json could not be downloaded" >&2; return 1; }
    url=${url##*/}
    line=$("$jq" -rs --arg id "${url%.json}" 'if length == 1 and (.[0] | .id == $id and (.accepted | type) == "boolean")
      then .[0] | [.id, .fault, (if .accepted then "yes" else "no" end), .sha256] | @tsv
      else error("another file") end' <<<"$report" 2>/dev/null) ||
      { echo "a released ID.json does not say what its name says, or whether the run was accepted" >&2; return 1; }
    released+=$line$'\n'
  done
  different=$(awk -F'\t' 'NR == FNR {listed[$1 FS $2 FS $3 FS $6] = 1; next} $0 != "" && !($0 in listed)' \
    "$index" - <<<"$released") || return 1
  [[ -z $different ]]
}
# Nothing is moved: a run belongs to a milestone by its test bed, the last column of the index.
beds_are_listed() {
  awk -F'\t' 'NR == FNR {known[$2] = 1; next} FNR > 1 && !($8 in known) {bad = 1} END {exit bad}' "$beds" "$index"
}
one_milestone_each() {
  awk -F'\t' 'NR > 1 { if ($2 in of && of[$2] != $1) bad = 1; of[$2] = $1 } END {exit bad}' "$beds"
}
# The points about the releases and the beds, which are about every milestone at once.
release_points() {
  point "every released recording stands in the index as it was released" "$index" released_are_listed
  point "every test bed of the index is under a milestone" "$beds" beds_are_listed
  point "no test bed is under two milestones" "$beds" one_milestone_each
}

# accepted <awk condition on the fault, $2>: the ids of the accepted runs of the test bed $bed.
accepted() { awk -F'\t' -v bed="$bed" "NR > 1 && \$3 == \"yes\" && \$8 == bed && $1 {print \$1}" "$index"; }

# holds <file> <jq expression>: the file is one JSON value for which the expression is true. In it,
# $id, $set, $fault and $listed are the variables of those names in the function that calls, if it has
# them. A missing field makes it false.
holds() {
  [[ -f $1 ]] && "$jq" -es --arg id "${id-}" --arg set "${set-}" --arg fault "${fault-}" \
    --arg listed "${listed-}" "length == 1 and (.[0] | $2)" "$1" >/dev/null 2>&1
}

# rows <fault> <rule set>: of the lines of the table for them on this test bed, "scored recordings" and
# "third missing". The columns are found by their names, which are those of internal/table.
rows() {
  awk -F'\t' -v fault="$1" -v rules="$2" -v bed="$bed" '
    NR == 1 {
      for (i = 1; i <= NF; i++) at[$i] = i
      if (!("fault" in at && "rule set" in at && "bed_sha256" in at && "scored recordings" in at &&
        "third missing" in at)) exit 1
      next
    }
    $at["fault"] == fault && $at["rule set"] == rules && $at["bed_sha256"] == bed {
      print $at["scored recordings"] "\t" $at["third missing"]
    }' "$table"
}
# each_outage <command>: command <fault> <rule set> <their rows> holds for each fault with both sets.
each_outage() {
  [[ -f $table ]] || { echo "no such file: $table" >&2; return 1; }
  local fault set found
  for fault in $faults; do
    for set in $sets; do
      found=$(rows "$fault" "$set") ||
        { echo "$table does not have the columns that this script reads" >&2; return 1; }
      "$1" "$fault" "$set" "$found" || return 1
    done
  done
}
# internal/table counted them and said whether a third is missing: nothing is compared again here.
# Without a row awk reads one empty line, and that is fewer than two.
two_scored() { awk -F'\t' '$1 + 0 < 2 {exit 1}' <<<"$3"; }
none_missing() { awk -F'\t' '$0 != "" && $2 != "no" {exit 1}' <<<"$3"; }
# A table made from other score files than these would answer for other recordings.
same_count() {
  local fault=$1 set=$2 id scored=0
  for id in $(accepted "\$2 == \"$fault\""); do
    ! holds "$runs/$id/$set.score.json" '.scored == true' || scored=$((scored + 1))
  done
  [[ -z $3 ]] || awk -F'\t' -v scored="$scored" '$1 != scored {exit 1}' <<<"$3"
}

# Every accepted recording of a fault has a score with both sets, and it is the score of that recording.
all_scored() {
  local id set fault
  for id in $ids; do
    fault=$(awk -F'\t' -v id="$id" '$1 == id {print $2}' "$index")
    for set in $sets; do
      holds "$runs/$id/$set.score.json" '.recording == $id and .set.name == $set and .fault == $fault and
        (.scored == false or
          (.scored == true and (.verdict | IN("named", "symptom", "misleading", "unjudged", "silent"))))' ||
        return 1
    done
  done
}
# A score of a third set would be left out of what is read from the scores without a word.
no_third_set() {
  local file name
  for file in "$runs"/*/*.score.json; do
    name=${file##*/}
    [[ ! -e $file || " $sets " == *" ${name%.score.json} "* ]] || return 1
  done
}
both_or_neither() {
  local id one two
  for id in $ids; do
    one=$runs/$id/stack-defaults.score.json two=$runs/$id/awesome.score.json
    [[ ! -f $one || ! -f $two ]] || "$jq" -es '.[0].scored == .[1].scored' "$one" "$two" >/dev/null 2>&1 ||
      return 1
  done
}
# each_score <jq expression>: it holds for every score that is there. all_scored says if one is missing.
each_score() {
  local id set files=()
  for id in $ids; do
    for set in $sets; do
      [[ ! -e $runs/$id/$set.score.json ]] || files+=("$runs/$id/$set.score.json")
    done
  done
  # jq without a file would read standard input.
  ((${#files[@]} == 0)) || "$jq" -es --arg quiets "$quiets" "all(.[]; $1)" "${files[@]}" >/dev/null 2>&1
}
# For every recording that is unpacked for the table, of any bed, and every accepted one of this bed.
same_bed() {
  local dir id listed file all
  # shellcheck disable=SC2086 # each id is one word
  all=" $(printf '%s ' $ids $quiets)"
  for dir in "$out"/recordings/*; do
    [[ ! -e $dir || $all == *" ${dir##*/} "* ]] || all+="${dir##*/} "
  done
  for id in $all; do
    listed=$(awk -F'\t' -v id="$id" '$1 == id {print $8}' "$index")
    [[ -n $listed ]] && holds "$out/recordings/$id/manifest.json" '.bed_sha256 == $listed' || return 1
    for file in "$runs/$id"/*.score.json; do
      [[ ! -e $file ]] || holds "$file" '.bed_sha256 == $listed' || return 1
    done
  done
}
# same_bed sees only what is unpacked here. make table leaves out the runs of later milestones, and a
# release does not name the bed. So for every other accepted run, the manifest is read from the archive
# that has the sha256 of the index, which is the released one.
archives_have_their_beds() {
  local id sha url listed others file=.tools/released-archive
  others=$(awk -F'\t' -v bed="$bed" 'NR > 1 && $3 == "yes" && $8 != bed {print $1, $6, $7, $8}' "$index") ||
    return 1
  while read -r id sha url listed; do
    [[ -n $id && ! -f $out/recordings/$id/manifest.json ]] || continue
    curl -fsSL --retry 3 "$url" >"$file" || { echo "an archive could not be downloaded" >&2; return 1; }
    [[ $(shasum -a 256 "$file" | awk '{print $1}') == "$sha" ]] ||
      { echo "an archive does not have the sha256 of the index" >&2; return 1; }
    tar -xzOf "$file" manifest.json >"$file.manifest" && holds "$file.manifest" '.bed_sha256 == $listed' ||
      return 1
    rm "$file" "$file.manifest"
  done <<<"$others"
}

# The points about the recordings on the test bed of one milestone: bed_point, then number_points, then
# recording_points. The two on the number of recordings are apart, as milestone 4 counts its runs in another
# way.

# bed_point <milestone> <its faults>: the milestone has one test bed. It leaves $faults and $bed for the two
# below, and the ids of the accepted runs of that bed in $ids and $quiets.
bed_point() {
  faults=$2
  # Empty unless milestones.tsv has exactly one line for the milestone.
  bed=$(awk -F'\t' -v m="$1" 'NR > 1 && $1 == m {lines++; bed = $2} END {if (lines == 1) print bed}' "$beds")
  point "milestone $1 has one test bed" "$beds" test -n "$bed"
  ids=$(accepted '$2 != "quiet"')
  quiets=$(accepted '$2 == "quiet"')
}
number_points() {
  point "every outage has at least two scored recordings with each rule set" "$table" each_outage two_scored
  point "no third recording is missing" "$table" each_outage none_missing
}
# recording_points: every other point about them.
recording_points() {
  point "the table counts the scored recordings that the score files hold" "$table" each_outage same_count
  point "an accepted run that is not unpacked has the test bed of its archive" "$index" archives_have_their_beds
  point "every accepted recording has a score with each rule set" "$runs" all_scored
  point "there is no score of a third rule set" "$runs" no_third_set
  point "a recording is scored with both rule sets or with neither" "$runs" both_or_neither
  point "every scored recording used at least three quiet runs" "$runs" each_score \
    '.scored != true or (.quiet_used | type == "array" and (unique | length >= 3))'
  point "every scored recording looked at every accepted quiet run of the bed" "$runs" each_score \
    '.scored != true or ($quiets | split("\n") - [""]) - (.quiet_used + [.quiet_refused[]?.id]) == []'
  point "the score, the manifest and the index name the same test bed" "$out" same_bed
}

# The same file twice, also through a link, would compare our table with itself.
same_table() { [[ ! $1 -ef $2 ]] && cmp -s "$1" "$2"; }
# row_for_each <table> <faults>. "yours" is the rule set of "make score", so that this is not another table.
row_for_each() {
  local fault
  [[ -n $2 ]] || return 1
  for fault in $2; do grep -q "^| $fault | yours |" "$1" 2>/dev/null || return 1; done
}
# stranger_points <theirs> <ours> <faults>: two table.md files of "make score".
stranger_points() {
  point "the stranger's table is ours, byte for byte, and another file" "$1" same_table "$1" "$2"
  point "the table of make score has a row for each fault" "$2" row_for_each "$2" "$3"
}

has_table() { grep -q '^| fault | rule set |' <<<"$part"; }
# says <sentence> [<another that will do>]
says() { [[ $text == *"$1"* || (-n ${2-} && $text == *"${2-}"*) ]]; }
# page_points <page> <sentence>...: the page holds the table, and beside it each sentence: both under the
# heading "## The table", up to the next heading of that level or above. Words elsewhere on the page, such
# as a design that says what will stand there, do not count. A line break counts as a space.
# It leaves that part of the page in $part, and in one line in $text, for says.
page_points() {
  local page=$1 sentence
  shift
  part=
  if [[ -f $page ]]; then
    part=$(awk '/^##? / {inside = $0 == "## The table"} inside' "$page")
  else
    echo "no such file: $page" >&2
  fi
  point "the page has the table under the heading \"## The table\"" "$page" has_table
  text=$(tr -s '[:space:]' ' ' <<<"$part")
  for sentence; do
    point "the page says \"$sentence\"" "$page" says "$sentence"
  done
}

# The points above look for words. The ones below hold the published page against what the program wrote,
# so that no typing mistake and no table edited by hand is published as our result. They come after
# page_points, which leaves the part under "## The table" in $part.
number_row='^ *[|] *[0-9]+ *[|]'
# rows_are_ours <pattern> <table.md>: the lines of that form under "## The table" are those of that form in
# the table, byte for byte, each once and in its order. The table must have the row of an outage among them.
rows_are_ours() {
  local ours
  ours=$(grep -E "$1" "$2") && grep -qE "$number_row" <<<"$ours" && [[ $(grep -E "$1" <<<"$part") == "$ours" ]]
}
# A line with nothing but one of these words still stands where something was to be written. grep gives 1
# if it read the file and found none.
no_placeholder() {
  local status=0
  grep -qxE '[[:space:]]*(ANSWERS|CLOSED-2|CLOSED-3)[[:space:]]*' "$1" || status=$?
  [[ $status == 1 ]]
}
# table_points <page> <pattern of the lines of the long table that are compared>
table_points() {
  local file
  point "the rows under \"## The table\" are those of the table, each once and in its order" "$1" \
    rows_are_ours "$2" "$out/table.md"
  for file in "$1" docs/milestones/2.md docs/milestones/3.md; do
    point "no placeholder is left" "$file" no_placeholder "$file"
  done
}
# The rows of 8 columns above "## The table" are those of the short table. What short-table.sh says about
# an error is not passed on, as it names an outage.
short_table_is_ours() {
  local ours found
  ours=$(recordings/short-table.sh "$table" 2>/dev/null) ||
    { echo "recordings/short-table.sh $table gives no table: run it to see why" >&2; return 1; }
  # Between 8 cells and the two outer | are 10 fields.
  found=$(awk -F'|' '$0 == "## The table" {exit} NF == 10 && $2 ~ /^ *[0-9]+ *$/' "$1") &&
    [[ $found == "$ours" ]]
}
# whole_table_points <page>: the short table, and the whole table in a file beside the page:
# docs/results-table.md for docs/results.md.
whole_table_points() {
  local beside=${1%.md}-table.md
  point "the short table is what recordings/short-table.sh prints" "$1" short_table_is_ours "$1"
  point "the table beside the page is the program's, byte for byte" "$beside" same_table "$beside" "$out/table.md"
}
