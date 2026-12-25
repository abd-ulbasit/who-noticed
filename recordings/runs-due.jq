# The rules of runs-due.sh: "Withdrawn", "Another run" and the stop under "False alarms" in specs/README.md.
# They are apart from the script so that each can be read by itself. The cases of specs/next-run.yaml
# try them. If they were wrong, a run would be asked for that is not due, or one that is due would not be.
#
# Given: $seen (seen.tsv), $table (table.tsv), $two (the table of the first two scored recordings of each outage
# alone), $ids (the six), $quiet_runs, and as inputs the score files.

# "a, b and c"
def listed: if length > 1 then "\(.[:-1] | join(", ")) and \(.[-1])" else .[0] end;

# The lines of seen.tsv, oldest run first.
def lines_of_seen:
  $seen | rtrimstr("\n") / "\n" | .[1:]
  | map(. as $line | split("\t")
    | if length == 8 then . else error("seen.tsv has a line without 8 columns: \($line)") end
    | {run: (.[0] | tonumber), fault: .[1], kind: .[2], branch: .[3], state: .[4], skipped: .[5],
       recording: .[6], refused: (if .[7] == "-" then [] else .[7] / "," end)}
    | (if .fault == "quiet" then "^(outage:.+|machine|other)$" else "^(outage|machine|other)$" end) as $kinds
    | if (.kind | IN("trial", "full")) and (.state | IN("running", "lost", "cancelled", "kept"))
        and (.skipped | IN("yes", "no")) and all(.refused[]; test($kinds))
      then . else error("seen.tsv has a line that this script does not read: \($line)") end)
  | sort_by(.run);

# What the score files say of each recording, by its id. Both sets have to say the same, as none of it
# depends on the rules. "quiet_count" is left out: before the quiet runs are made, fewer than three fit, so
# no recording is scored. For the count, one with no other problem is one that is scored.
def scores:
  [inputs | (input_filename / "/")[-2] as $id
    | if .format == 1 and .recording == $id and (.scored | type) == "boolean" and (.problems | type) == "array"
        and (.quiet_used | type) == "array" and (.quiet_refused | type) == "array"
      then {id: $id, says: {scored, problems: ([.problems[].kind] - ["quiet_count"] | unique),
        used: (.quiet_used | sort),
        refused: (.quiet_refused | map({(.id): ([.reasons[].kind] | unique)}) | add // {})}}
      else error("\(input_filename) is not a score file that this script reads") end]
  | group_by(.id)
  | map(if length == 2 and .[0].says == .[1].says then {(.[0].id): .[0].says}
      else error("the two score files of \(.[0].id) do not say the same. Run make table again") end)
  | add // {};

# What a full run of an outage counts as. "machine" alone means that the machine was overloaded. "lost" and
# "other" left no usable recording: nothing, or a refusal that is not about the outage.
def word($scores):
  if .state == "running" then "running"
  elif .state != "kept" then "lost"
  elif .refused == ["machine"] then "machine"
  elif any(.refused[]; . == "outage") then "outage"
  elif .refused != [] then "other"
  else $scores[.recording].problems
    | if any(. == "overload") then "overloaded" elif . == [] then "scored" else "unscored" end
  end;
def accepted: .word | IN("scored", "overloaded", "unscored");

# "Another run": how many full runs an outage gets, from its runs, oldest first. Two, and one more for:
# each "machine"; each "overloaded", at most two of these; each "lost" or "other", at most two for both
# together. A run beyond what is allowed is the third recording if two before it are scored and there was
# no third yet. Else it is extra. "third" is the run number of that one.
def counted:
  reduce .[] as $run ({allowed: 2, made: 0, overloads: 0, unusable: 0, scored: 0, third: null, extra: []};
    if .made >= .allowed and (.third != null or .scored < 2) then .extra += [$run.run]
    else
      (if .made >= .allowed then .third = $run.run | .allowed += 1 else . end)
      | .made += 1
      | if $run.word == "machine" then .allowed += 1
        elif $run.word == "overloaded" then .overloads += 1 | if .overloads <= 2 then .allowed += 1 else . end
        elif $run.word | IN("lost", "other") then .unusable += 1 | if .unusable <= 2 then .allowed += 1 else . end
        elif $run.word == "scored" then .scored += 1
        else . end
    end);

# Every order of a list.
def orders: if length < 2 then . else range(length) as $i | [.[$i]] + (del(.[$i]) | orders) end;

# The count of one outage. seen.tsv does not have the order of the list of one run of GitHub, and that
# order can decide which job of an outage is extra. So every order is tried. If they do not give the same,
# the script stops. It does not say whose order it is, so it names each run that has several jobs.
def count_of($id):
  counted as $count
  | [group_by(.run)[] | select(length > 1)] as $shared
  | (any(group_by(.run) | map([orders]) | combinations | add // [] | counted; . != $count)) as $differs
  | [$shared[] | .[0].run as $run
      | ([$count.extra[] | select(. == $run)] | length) as $extra
      | select($differs or ($extra > 0 and $extra < length))] as $unclear
  | if $unclear == [] then $count
    else error("\($unclear | map("run \(.[0].run) has \(length) jobs") | listed) of outage \($id), and the "
      + "order of a list decides which one is extra") end;

# What the trials of an outage, or the quiet trials, say about it: "fine", "withdrawn", "wait" or "again".
# One that left nothing, or has reasons but none of the kind outage, says nothing and is made again. There
# are at most three, and the first that says something decides.
def says($id):
  .[:3]
  | map({run, say: (
      if .state == "running" then "wait"
      elif any(.refused[]; . == "outage" or . == "outage:" + $id) then "withdrawn"
      elif any(.refused[]; startswith("outage")) or (.state == "kept" and .refused == []) then "fine"
      else "nothing" end)})
  | first(.[] | select(.say != "nothing")) // {say: (if length == 3 then "fine" else "again" end), run: last.run};

# Everything about one outage, from its full runs, its trials and the quiet trials.
def outage($id; $runs; $trials; $quiet_trials; $scores):
  ($runs | map(. + {word: word($scores)})) as $full
  | ($full | count_of($id)) as $count
  # Withdrawn: refused for the outage with no accepted full recording before. An extra run withdraws nothing.
  | ($trials | says($id)) as $trial
  | ($quiet_trials | says($id)) as $quiet
  | ([($trial, $quiet) | select(.say == "withdrawn")]
      + [range($full | length) as $i | $full[$i]
        | select(.word == "outage" and (.run | IN($count.extra[]) | not) and (any($full[:$i][]; accepted) | not))]
      | first) as $withdrawn
  # With nothing accepted before, a run of GitHub with an accepted job and one refused for the outage
  # withdraws it or not by the order of its list, which seen.tsv does not have.
  | ([$full[] | select(accepted) | .run] | min) as $kept
  | if any($full[]; .word == "outage" and .run == $kept and (.run | IN($count.extra[]) | not))
      and ($withdrawn == null or $withdrawn.run == $kept)
    then error("run \($kept) has an accepted job of outage \($id) and one refused for the outage, and the order "
      + "of its list decides whether the outage is withdrawn") else . end
  | {id: $id, full: $full, count: $count, trial: $trial, quiet: $quiet, withdrawn: $withdrawn,
     accepted: any($full[]; accepted), running: any($full[]; .word == "running"),
     # A withdrawn outage gets no run, so each later one is extra, accepted or not.
     extra: ($count.extra
       + [select($withdrawn != null) | $full[] | select(.run > $withdrawn.run) | .run] | unique)};

# What a full quiet run counts as. The scorer decides whether one that the recorder accepted counts: it has
# to be used for every accepted recording of the six. "overloaded" is not one of the three of the stop.
def quiet_word($scores):
  if .state == "running" then "running"
  elif .state != "kept" then "failed"
  elif .refused == ["machine"] then "overloaded"
  elif .refused != [] then "failed"
  else .recording as $id
    | [$scores[] | select(any(.used[]; . == $id) | not)
      | .refused[$id] // error("the quiet run \($id) is in neither list of a score file. Run make table again")]
    | if . == [] then "counts" elif any(.[][]; . == "overload") then "overloaded" else "failed" end
  end;

# "False alarms": how many quiet runs are started now, or "wait", "over" or "ask".
def quiet_answer($left; $runs; $scores):
  def answer($next; $why): {$next, $why};
  if any($left[]; (.accepted | not) and (.running or .count.made < .count.allowed))
  then answer("wait"; "an outage has no accepted recording yet, and has runs to come")
  elif $scores == {} then answer("ask"; "no recording of the six is accepted, so no quiet run can count")
  else [$runs[] | quiet_word($scores)] as $words
    | ($words | map(select(. == "counts")) | length) as $counts
    | ($words | map(select(. == "failed")) | length) as $failed
    | if any($words[]; . == "running") then answer("wait"; "a quiet run is running")
      elif $counts >= $quiet_runs then answer("over"; "\($counts) quiet runs count")
      elif $failed >= 3 then answer("ask"; "\($failed) quiet runs ended without counting, and \($counts) count")
      else answer("\($quiet_runs - $counts)"; "\($counts) of \($quiet_runs) quiet runs count") end
  end;

# Whether a table says that a third recording of an outage is missing, for either set.
def third_missing($table; $id):
  ($table | rtrimstr("\n") / "\n" | map(. / "\t")) as $rows
  | ($rows[0] | index("fault")) as $fault
  | ($rows[0] | index("third missing")) as $third
  | if $fault == null or $third == null then error("table.tsv has no column fault or no column third missing")
    else [$rows[1:][] | select(.[$fault] == $id) | .[$third]] end
  | if . != [] and all(IN("yes", "no")) then any(. == "yes")
    else error("table.tsv does not say yes or no for outage \($id). Run make table again") end;

# A third is asked only after the quiet runs, and only if one is missing. One that somebody made was due only
# if the first two scored recordings disagree. $two has those two alone, as table.tsv compares all three at
# once. If they disagree, it is the third, also if it was started too early. If not, it is in doubt, whenever
# it was started. Only asked when the quiet runs are over.
# A mend of the replay since then can make two agree that disagreed. specs/README.md says that such a third
# stays the third, but this sees the recordings only as they are replayed now, and puts it in doubt. A person
# then looks in the pull request of the mend whether the two disagreed before it. If they did, this script has
# to be taught that third, in a pull request of its own that links the mend. Until then there is no due.tsv.
# If the second and the third scored recording are jobs of one run of GitHub, the order of its list says
# which of the two is compared with the first, and seen.tsv does not have it. So the script stops.
def in_doubt:
  [.full[] | select(.word == "scored") | .run] as $made
  | .count.third != null
    and if $made[1] == $made[2]
      then error("run \($made[1]) has the second and the third scored recording of outage \(.id), and the "
        + "order of its list decides which two are compared")
      else third_missing($two; .id) | not end;

# What comes next for one outage that is not the quiet runs. $others are the rest that are left.
# $began: one of the six had a full run, so there is no trial any more. $over: the quiet runs are over.
def answer($others; $began; $over):
  def say($next; $why; $run): {$next, $why, $run};
  # It can still get two scored recordings.
  def can_be_scored:
    .count.extra as $extra
    | ([.full[] | select(.word == "running" and (.run | IN($extra[]) | not))] | length) as $running
    | .count.scored + $running + .count.allowed - .count.made >= 2;
  if .withdrawn then say("withdrawn"; "refused for the outage"; .withdrawn.run)
  elif .doubt then say("wait"; "a person has to look at its third run"; .count.third)
  elif ($began | not) and .trial.say == "again" then say("trial"; "no trial of it says anything yet"; .trial.run)
  elif ($began | not) and .trial.say == "wait" then say("wait"; "its trial is running"; .trial.run)
  elif ($began | not) and .quiet.say == "again" then say("quiet trial"; "no quiet trial says anything yet"; .quiet.run)
  elif ($began | not) and .quiet.say == "wait" then say("wait"; "the quiet trial is running"; .quiet.run)
  elif ($began | not) and any($others[]; .trial.say | IN("again", "wait"))
  then say("wait"; "another outage still needs its trial"; null)
  elif .running then say("wait"; "a run of it is running"; last(.full[] | select(.word == "running")).run)
  elif .count.made < .count.allowed then
    # A third that was made early gives no other run until it is known whether it was due.
    if .count.third != null and ($over | not) then say("wait"; "the quiet runs are not over"; null)
    elif .accepted and any($others[]; (.accepted | not) and can_be_scored)
    then say("wait"; "another outage has no accepted recording yet"; null)
    else say("run"; "\(.count.made) of its \(.count.allowed) runs are made";
      last(.full[] | select(.word | IN("machine", "overloaded", "lost", "other"))).run // null) end
  elif ($over | not) and .count.scored >= 2 then say("wait"; "the quiet runs are not over"; null)
  # The third is asked only now, and only once.
  elif $over and .count.scored >= 2 and .count.third == null and .accepted and third_missing($table; .id)
  then say("run"; "a third recording is missing"; null)
  else say("done"; "no run of it can become due"; null)
  end;

($ids / " ") as $six
| scores as $scores
# A run whose injection was skipped, and one from another branch, decide nothing.
| (lines_of_seen | map(select(.skipped == "no" and .branch == "main"))) as $lines
| ($lines | map(select(.kind == "full" and (.fault | IN($six[]))))) as $full
| ($full != []) as $began
# After the first full run of any of the six there is no trial any more.
| ($lines | map(select(.kind == "trial" and (($began | not) or .run < $full[0].run)))) as $trials
| [$six[] as $id | outage($id; $full | map(select(.fault == $id)); $trials | map(select(.fault == $id));
    $trials | map(select(.fault == "quiet")); $scores)] as $outages
| ($outages | map(select(.withdrawn | not))) as $left
| ($lines | map(select(.kind == "full" and .fault == "quiet"))) as $quiet_lines
| quiet_answer($left; $quiet_lines; $scores) as $quiet
| ($quiet.next == "over") as $over
| [$outages[] | .id as $id
    | . + {doubt: ($over and (.withdrawn | not) and in_doubt)}
    | . + answer($left | map(select(.id != $id)); $began; $over)] as $answers
| [$answers[] | select(.doubt)
    | "run \(.count.third) of outage \(.id) is a third one that may not have been due: a person has to look"]
  as $doubts
| [$answers[] | .id as $id | .extra[] | "run \(.) of outage \($id) is extra: a person has to look"] as $extra
| def of($next): $answers | map(select(.next == $next) | .id);
  [(of("trial") | select(. != []) | "trials of \(listed)"),
   # The closing script refuses a quiet run from before the first run of the six, and runs-seen.sh lists
   # runs from that one on: with no line yet, none of the six was run.
   (select(($began | not) and any($left[]; .quiet.say == "again"))
     | "one quiet trial" + if lines_of_seen == [] then " in the same run or a later one" else "" end),
   (of("run") | select(. != []) | "a full run of \(listed)"),
   ($quiet.next | select(test("^[0-9]+$")) | "\(.) quiet run\(if . == "1" then "" else "s" end)")] as $start
| {next: ([["what", "next", "why", "extra"],
      ($answers[] | [.id, .next, .why + (if .run then " (run \(.run))" else "" end),
        (if .extra == [] then "-" else .extra | map(tostring) | join(",") end)]),
      ["quiet", $quiet.next, $quiet.why, "-"]] | map(join("\t")) | join("\n")),
   due: (if $over and $extra == [] and $doubts == [] then [["fault", "state", "reason", "run"],
      ($answers[] | [.id, (if .next | IN("withdrawn", "done") then .next else "due" end), .why,
        (.run // "-" | tostring)])] | map(join("\t")) | join("\n") else null end),
   screen: (["start now: \(if $start == [] then "nothing" else $start | join(", ") end)",
      ($quiet | select(.next == "ask") | "ask the owner: \(.why)"),
      $extra[], $doubts[]] | join("\n")),
   no_due: (if $over | not then "the quiet runs are not over" elif $extra != [] then "a run is extra"
     elif $doubts != [] then "a third run may not have been due" else "" end),
   # The quiet runs that count have no check of an outage without an accepted full recording.
   no_check: (if $quiet.next | test("^[0-9]+$") then $outages | map(select(.accepted | not) | .id) else [] end
     | join(" "))}
