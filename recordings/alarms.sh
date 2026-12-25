#!/usr/bin/env bash
# False alarms of our rules, and their alerts about something else. specs/README.md says what counts, under
# "False alarms" and "Alerts about something else". This reads what "make score RULES=rules" left in
# .runs/score and what "make table MILESTONE=N" left in .runs/milestone-N, and writes two files into
# .runs/new-rules/, from which recordings/new-rules.sh writes the page:
#   alarms.tsv  one line for each alarm: kind, recording, minute, rule, labels and summary. The kinds are
#               "false", "else" (about something else) and "earlier" (in no number). The last two are JSON.
#   hours.tsv   one line for each time that counts, also one without an alarm: kind, recording, seconds.
#
#   recordings/alarms.sh 4 19 20 21 22 23 24     the milestone, and the ids of all that were sealed
#
# The page calls our result bad for one such alarm. If this were wrong, one could be left out.
#
# It shows no number and no alert, because the owner may not have predicted yet. A message about a file
# that is missing or broken names it. RULES is the folder of our rules, rules/ if it is not set: the
# rehearsal has its stand-in rule outside the repository.
# shellcheck disable=SC2016 # in single quotes, $ is read by jq, not by the shell
set -euo pipefail
export LC_ALL=C # the version of a rule set is worked out over its files in this order
cd "$(dirname "$0")/.."

fail() { echo "FAIL: $1" >&2; exit 1; }
(($# >= 2)) ||
  fail "say which milestone and the ids of the six, as in: recordings/alarms.sh 4 19 20 21 22 23 24"
milestone=$1
shift
ids=" $* "
rules=${RULES:-rules}
table=.runs/milestone-$milestone runs=.runs/score/runs out=.runs/new-rules
index=$table/index.tsv due=$table/due.tsv
# Without FAULTS, or the quiet runs of earlier test beds may not all be replayed.
again="Run make score RULES=$rules first, without FAULTS"

# First, so that nothing from before is left if a step fails.
rm -f "$out/alarms.tsv" "$out/hours.tsv"
# The ids are those of due.tsv, all of them. Without one, a quiet run could count that the scorer did not use
# for it. No fault file is asked for: the copy of an outage without an accepted recording leaves specs/faults
# before the quiet runs that count.
[[ -f $due ]] || fail "no $due. Run recordings/runs-due.sh first"
[[ $(awk -F'\t' 'NR > 1 {print $1}' "$due" | sort) == "$(printf '%s\n' "$@" | sort)" ]] ||
  fail "$due does not have one line for each id given, and no other"
[[ -f $index ]] || fail "no $index. Run make table MILESTONE=$milestone first"
# That index can be an old file, and the scores can be old with it. A run that came or went since would be
# left out, or in, unseen. So both indexes must accept the same of what is read here: the six, and the
# quiet runs of the beds that "make table" takes.
read_here() { # <an index>
  awk -F'\t' -v m="$milestone" -v ids="$ids" '
    NR == FNR { if (FNR > 1 && $1 + 0 <= m + 0) bed[$2] = 1; next }
    FNR > 1 && $3 == "yes" && (index(ids, " " $2 " ") || ($2 == "quiet" && $8 in bed))' \
    recordings/milestones.tsv "$1" | sort
}
in_table=$(read_here "$index")
in_repo=$(read_here recordings/index.tsv)
if [[ $in_table != "$in_repo" ]]; then
  # For the message alone. An empty list is one empty line here, which names no run.
  differs=$(comm -3 <(echo "$in_table") <(echo "$in_repo") |
    awk -F'\t' '$1 $2 != "" && !n++ {print ($1 == "" ? $2 : $1)}')
  fail "$index and recordings/index.tsv differ on the run $differs. Run make table MILESTONE=$milestone first"
fi
compgen -G "$rules/*.yaml" >/dev/null || fail "no *.yaml file in $rules"
scripts/get-tools.sh jq yq
jq=.tools/bin/jq

# The version of the rules, which every replay and score names: see internal/replay/set_test.go.
sha=$(cd "$rules" && shasum -a 256 -- *.yaml | shasum -a 256 | cut -d' ' -f1)
# The summary of each alert rule, by the id that a replay gives the rule: file/group/place in the group.
summaries=$(
  for file in "$rules"/*.yaml; do
    .tools/bin/yq -o=json . "$file" | "$jq" --arg file "${file##*/}" '.groups[] | .name as $group | .rules
      | to_entries[] | select(.value.alert) | {("\($file)/\($group)/\(.key)"): .value.annotations.summary}' ||
      exit 1
  done | "$jq" -ces 'add | select(. != null and all(.[]; type == "string"))'
) || fail "an alert rule in $rules has no summary, or a file there cannot be read"

# A time of our files, such as 2001-02-03T10:00:00.120Z, in milliseconds since 1970.
ms='def ms: ((.[0:19] + "Z" | fromdate) + ("0" + .[19:23] | tonumber)) * 1000 | round;'
# A line for each time that an alert of a replay turns to firing after $from and up to $to. One that is
# firing at $from already counts once. The text must be one replay, of these rules and this recording.
false_alarms='if length != 1 then error("not one value") else .[0] end
  | if .format == 1 and .recording == $id and .set.name == "yours" and .set.sha256 == $sha
      and (.alerts | type) == "array"
      and all(.alerts[]; $summaries[.rule] and (.labels | type) == "object" and (.changes | type) == "array"
        and all(.changes[]; .state | IN("pending", "firing", "inactive")))
    then .alerts[] else error("not a replay of these rules") end
  | .rule as $rule | .labels as $labels
  # Not counted: severity info and none, and what is about an object that the check made.
  | select(($labels.severity | IN("info", "none") | not) and all($labels[]; startswith("proof-") | not))
  | [.changes[] | .at |= ms] as $changes
  | (if ($changes | map(select(.at <= $from)) | last.state) == "firing" then $from else empty end,
     ($changes[] | select(.state == "firing" and .at > $from and .at <= $to) | .at))
  | [if $kind == "earlier" then "earlier" else "false" end, $id, ((. - $from) / 60000 | floor), $rule,
     ($labels | tojson), ($summaries[$rule] | tojson)]
  | join("\t")'
# The new alerts of a score that match neither target nor consequence. The same labels are the same alert.
about_else='.new | map(select(.is == "other")) | unique_by(.labels) | .[]
  | ["else", $id, (.seconds / 60 | floor), .rule, (.labels | tojson), ($summaries[.rule] | tojson)]
  | join("\t")'

alarms='' hours=''
# counted <quiet|before|earlier> <recording>: a time with nothing broken. In a quiet run it goes from the
# healthy bed to the end of the window, in a recording of the six ("before") only to the injection.
counted() {
  local kind=$1 id=$2 manifest=$table/recordings/$2/manifest.json replay=$runs/$2/yours.json
  local span from to seconds lines
  [[ -f $manifest ]] || fail "no $manifest. Run make table MILESTONE=$milestone first"
  span=$("$jq" -ers --arg kind "$kind" --arg id "$id" "$ms"'
    if length != 1 or .[0].id != $id then error("not this manifest") else .[0] end
    | (.times.healthy | ms) as $from
    | (if $kind == "before" then .times.inject_start | ms
       else (.times.inject_start | ms) + (.settings.window_seconds | numbers) * 1000 end) as $to
    | "\($from) \($to) \(($to - $from) / 1000)"' "$manifest" 2>/dev/null) ||
    fail "$manifest is not a manifest that this script reads"
  read -r from to seconds <<<"$span"
  [[ -f $replay ]] || fail "no $replay. $again"
  lines=$("$jq" -rs --arg kind "$kind" --arg id "$id" --arg sha "$sha" --argjson summaries "$summaries" \
    --argjson from "$from" --argjson to "$to" "$ms$false_alarms" "$replay" 2>/dev/null) ||
    fail "$replay is not a replay with the rules in $rules"
  [[ -z $lines ]] || alarms+=$'\n'$lines
  [[ $kind == earlier ]] || hours+=$'\n'"$kind	$id	$seconds"
}

# The accepted recordings of the six, and for each the quiet runs that the scorer used for it.
six=$(awk -F'\t' -v ids="$ids" 'NR > 1 && $3 == "yes" && index(ids, " " $2 " ") {print $1}' "$index")
[[ -n $six ]] || fail "$index has no accepted recording of the six, so there are no sentences. Ask the owner"
used=''
for id in $six; do
  file=$runs/$id/yours.score.json
  [[ -f $file ]] || fail "no $file. $again"
  score=$("$jq" -ecs --arg id "$id" --arg sha "$sha" --argjson summaries "$summaries" '
    if length != 1 then error("not one value") else .[0] end
    | select(.format == 1 and .recording == $id and .set.name == "yours" and .set.sha256 == $sha
      and (.scored | type) == "boolean" and (.quiet_used | type) == "array"
      and (.quiet_refused | type) == "array" and (.new | type) == "array"
      and all(.new[]; $summaries[.rule] and (.is | IN("target", "consequence", "other"))
        and (.seconds | type) == "number" and (.labels | type) == "object"))' "$file" 2>/dev/null) ||
    fail "$file is not a score of the rules in $rules"
  used+=$("$jq" -c .quiet_used <<<"$score")$'\n'
  # The scorer lists every quiet run that it was given as used or as refused. One that is in neither came
  # after the score was made, and would be left out unseen, with its false alarms and its hours.
  listed=" $("$jq" -r '[.quiet_used[], .quiet_refused[].id] | join(" ")' <<<"$score") "
  bed=$(awk -F'\t' -v id="$id" '$1 == id {print $8}' "$index")
  quiets=$(awk -F'\t' -v bed="$bed" '$2 == "quiet" && $3 == "yes" && $8 == bed {print $1}' "$index")
  for other in $quiets; do
    [[ $listed == *" $other "* ]] ||
      fail "$file does not list the accepted quiet run $other of its test bed. $again"
  done
  # A recording that is not scored counts for nothing here, but its list of quiet runs does.
  [[ $("$jq" .scored <<<"$score") == true ]] || continue
  counted before "$id"
  lines=$("$jq" -r --arg id "$id" --argjson summaries "$summaries" "$about_else" <<<"$score")
  [[ -z $lines ]] || alarms+=$'\n'$lines
done

# A quiet run counts if the scorer used it for every accepted recording of the six.
quiet=$("$jq" -rs 'reduce .[1:][] as $next (.[0]; . - (. - $next)) | unique[]' <<<"$used")
for id in $quiet; do counted quiet "$id"; done
# The quiet runs of earlier milestones, by their test bed. What fired there is shown apart.
earlier=$(awk -F'\t' -v m="$milestone" 'NR == FNR { if (FNR > 1 && $1 + 0 < m + 0) bed[$2] = 1; next }
  $3 == "yes" && $2 == "quiet" && $8 in bed {print $1}' recordings/milestones.tsv "$index")
for id in $earlier; do counted earlier "$id"; done

# Written at the end, so that a step that fails leaves neither file.
mkdir -p "$out"
printf 'kind\trecording\tminute\trule\tlabels\tsummary%s\n' "$alarms" >"$out/alarms.tsv"
printf 'kind\trecording\tseconds%s\n' "$hours" >"$out/hours.tsv"
echo "the alarms are in $out/alarms.tsv and the hours in $out/hours.tsv, and neither is shown here"
