# Builds the made-up folders for recordings/runs-due_test.sh from cases in the words of
# specs/next-run.yaml. It is part of that check: if it were wrong, a case would try something else than it says.
#
# The files of each case, as lines of: number of the case, file, one line of that file. Besides the files:
# "ids" to give to the script, "want" (a line of next.tsv, its extra runs, and the state in due.tsv or
# "none" if there is no due.tsv) and "asks". The case that needs no word of its own has the outage 19.
def keys_of($known): (keys - $known) as $new
  | if $new == [] then . else error("a key that this test does not know: \($new)") end;
def one_of($known): if IN($known[]) then . else error("a word that this test does not know: \(tojson)") end;

# A job of a run of GitHub, from the words of specs/next-run.yaml.
def job($fault; $kind; $words):
  ($words / "+" | map(one_of(["fine", "accepted", "overloaded", "differs", "outage", "outage of another",
    "machine", "other", "lost", "cancelled", "running", "skipped", "branch"]))) as $w
  | def has($word): any($w[]; . == $word);
  first(("lost", "cancelled", "running") | select(has(.))) // "kept" | . as $state
  | {$fault, $kind, $state, branch: (if has("branch") then "side" else "main" end),
     skipped: (if has("skipped") and $state == "kept" then "yes" else "no" end),
     refused: (if $state != "kept" then [] else
       [(select(has("outage")) | if $fault == "quiet" then "outage:19" else "outage" end),
        (select(has("outage of another")) | "outage:20"),
        (select(has("machine")) | "machine"),
        (select(has("other") or has("skipped")) | "other")] end),
     problems: [(select(has("overloaded")) | "overload"), (select(has("differs")) | "agreement")]};
def jobs($fault; $kind; $words): [$words[] | job($fault; $kind; .)];
def quiet_run($words; $list): job("quiet"; "full"; $words) + {$list};
def times($n; make): [range($n // 0) | make];
def trial($ids): [$ids[] | job(.; "trial"; "fine")];

# The rest of the six, for "others" of an outage case. "it" is 19.
def others($word):
  {trials: {ids: ["20"], trials: [], full: []},
   first: {ids: ["20"], trials: ["20"], full: []},
   began: {ids: ["20", "21"], trials: ["20"], full: jobs("21"; "full"; ["accepted"])},
   lost: {ids: ["20", "21"], trials: ["20", "21"],
     full: (jobs("20"; "full"; ["accepted"]) + jobs("21"; "full"; ["lost", "lost", "lost"]))},
   "used up": {ids: ["20", "21"], trials: ["20", "21"],
     full: (jobs("20"; "full"; ["accepted"]) + jobs("21"; "full"; ["lost", "lost", "lost", "lost"]))},
   "lost twice": {ids: ["20", "21"], trials: ["20", "21"],
     full: (jobs("20"; "full"; ["accepted"]) + jobs("21"; "full"; ["lost", "lost"]))},
   ready: {ids: ["20", "21"], trials: ["20", "21"],
     full: (jobs("20"; "full"; ["accepted"]) + jobs("21"; "full"; ["accepted"]))}}
  | .[$word // "ready" | one_of(["trials", "first", "began", "lost", "lost twice", "used up", "ready"])];

def outage_case:
  keys_of(["asks", "trials", "quiet_trials", "runs", "others", "quiet", "third", "want", "extra"])
  | . as $c | others(.others) as $others
  | (.quiet // "not over" | one_of(["over", "not over"])) as $quiet
  | (.want | one_of(["trial", "quiet trial", "run", "withdrawn", "wait", "done"])) as $want
  | (jobs("19"; "trial"; .trials // ["fine"]) + jobs("quiet"; "trial"; .quiet_trials // ["fine"])
     + trial($others.trials) + $others.full) as $before
  | jobs("19"; "full"; .runs // []) as $runs
  | times(if $quiet == "over" then 10 else 0 end; quiet_run("accepted"; "used")) as $quiet_jobs
  # Three that are scored mean that the third was due, so the quiet runs were over when it was started. They
  # stand right after the second scored run, or after all runs if there are not two.
  | ([$runs | to_entries[] | select(.value | .state == "kept" and .refused == [] and .problems == []
       and .branch == "main" and .skipped == "no") | .key + 1][1] // ($runs | length)) as $at
  | ($before + $runs[:$at] + $quiet_jobs + $runs[$at:]) as $jobs
  | [.extra[]? | . + ($before | length) + (if . > $at then $quiet_jobs | length else 0 end)] as $extra
  | {asks, ids: (["19"] + $others.ids), $jobs, third: ($c.third // false | one_of([true, false])), what: "19", $want,
     extra: (if $extra == [] then "-" else $extra | map(tostring) | join(",") end),
     state: (if $quiet != "over" or $extra != [] then "none"
       elif $want == "withdrawn" or $want == "done" then $want else "due" end)};

def quiet_case:
  keys_of(["asks", "outages", "count", "running", "refused", "lost", "overloaded", "branch", "want"])
  | (.outages // [["accepted"], ["accepted"]]) as $outages
  | [range($outages | length) | "\(19 + .)"] as $ids
  | (.want | if type == "number" then tostring else one_of(["wait", "over", "ask"]) end) as $want
  | {asks, $ids, third: false, what: "quiet", $want, extra: "-",
     state: (if $want == "over" then "due" else "none" end),
     jobs: (trial($ids) + jobs("quiet"; "trial"; ["fine"])
       + [range($outages | length) as $i | jobs($ids[$i]; "full"; $outages[$i])[]]
       + times(.count; quiet_run("accepted"; "used")) + times(.running; quiet_run("running"; null))
       # Refused by the recorder and by the scorer, in turn.
       + [range(.refused // 0)
          | if . % 2 == 0 then quiet_run("other"; null) else quiet_run("accepted"; "check") end]
       + times(.lost; quiet_run("lost"; null))
       + [range(.overloaded // 0)
          | if . % 2 == 0 then quiet_run("machine"; null) else quiet_run("accepted"; "overload") end]
       # Listed as used, so that a script that reads them counts them.
       + times(.branch; quiet_run("branch+accepted"; "used")))};

def files($header; $number):
  ([.jobs | to_entries[] | .value + {run: (.key + 1)}
    | . + {recording: (if .state == "kept" then "\(.fault)-r\(.run)" else "-" end)}]) as $jobs
  | ($jobs | map(select(.list == "used") | .recording)) as $used
  | ($jobs | map(select(.list == "check" or .list == "overload")
      | {id: .recording, reasons: [{kind: .list}]})) as $refused
  | ($jobs | map(select(.fault != "quiet" and .kind == "full" and .state == "kept" and .refused == []
      and .branch == "main" and .skipped == "no"))) as $accepted
  | . as $case
  | (["ids", (.ids | join(" "))], ["asks", .asks], ["want", "\(.what)\t\(.want)\t\(.extra)\t\(.state)"],
     ["case.tsv", "run\tfault\tkind\tbranch\tstate\tskipped\trecording\trefused"],
     ($jobs[] | ["case.tsv", ([.run, .fault, .kind, .branch, .state, .skipped, .recording,
        (if .refused == [] then "-" else .refused | join(",") end)] | map(tostring) | join("\t"))]),
     # "noticed table" reads these files, so each has all that a score file has. Where three of an outage are
     # scored, or the case says that a third is missing, the first one differs from the others.
     ($accepted[] as $a | ("stack-defaults", "awesome") as $set
       | [$accepted[] | select(.fault == $a.fault and .problems == [])] as $scored
       | (($case.third and $a.fault == "19") or ($scored | length) >= 3) as $differ
       | ["runs/\($a.recording)/\($set).score.json", ({format: 1, recording: $a.recording, fault: $a.fault,
           set: {name: $set, sha256: "set"}, bed_sha256: "bed", quiet_used: $used,
           quiet_refused: [$refused[] | .reasons |= map(. + {text: "made up"})], scored: ($a.problems == []),
           problems: [$a.problems[] | {kind: ., text: "made up"}],
           verdict: (if $a.problems != [] then "" elif $differ and $a == $scored[0] then "named it"
             else "silent" end),
           earned_by: null, verdict_if_pending_counted: "", unjudged_match: null, target_changed: false,
           any_critical_seconds: null, compared: 0, pending_differences: 0, new: [], left_out: [],
           cannot_be_judged: [], notes: []} | tojson)]),
     ["table.tsv", $header],
     ($accepted[] as $a | ("stack-defaults", "awesome") as $set
       | ["table.tsv", ($header / "\t" | map(if . == "fault" then $a.fault elif . == "rule set" then $set
           elif . == "third missing" then (if $case.third and $a.fault == "19" then "yes" else "no" end)
           else "-" end) | join("\t"))]))
  | "\($number)\t\(.[0])\t\(.[1])";
