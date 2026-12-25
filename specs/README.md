# The judge

The exact meaning of the words in the [PRD](../docs/PRD.md#words-with-a-fixed-meaning). The program follows this page.
All numbers are in [limits.yaml](limits.yaml).
A change here gets a pull request of its own.
**(C)** marks a point the PRD left open and Claude chose. The reasons are in `docs/milestones/1.md`.
For repeated recordings each reason is given beside its point.

Examples use minutes after the injection: "+12" is 12 minutes after it.

## Times

- **Injection time:** the moment the injection script starts. In a quiet run, where nothing is injected, it is a mark made at the same point.
- **Window:** from the injection time to 75 minutes later. An alert that fires exactly at the end counts. One exactly at the start does not.
- **Clock:** every time comes from Prometheus, because its times are the ones in the data.
- **Exactness (C):** these pairs may be at most 15 seconds apart:
  - the end of the last check that said "works", and the injection. In a quiet run, which runs the checks of many faults, that is the last of them all
  - the end of the window and the start of the check after it
  - the snapshot, and the moment it was due: 90 seconds after the window, or the end of the last check if that is later
  - the last sample in the recording and the snapshot

  So a clock that is wrong by more than 15 seconds is caught. A smaller error is not, and several small ones can add up. The table shows whole minutes.
- **Minutes:** from the injection time to firing, in whole minutes, rounded down from the exact time. *11 minutes 59 seconds is 11.*
  Firing is as the replay has it, for every rule set, also the one that ran live, so that all sets are measured the same way. "Any critical" too.

## Did the fault take effect?

- **Check:** does what a user would do. It answers *works*, *broken* or *unclear*.
- **Broken** needs the error named in the fault file. Any other error is *unclear*.
- **Before the injection** it must say *works*.
- **After the injection (C)** it is repeated until it says *broken*, for at most the time in the fault file (`within`). Some harm needs a moment to show. Every answer is kept.
- **After the window** it runs once, and must say *broken* again.
- Anything else, and the fault did not **take effect**: the run is not scored.
- **In a quiet run** it runs once at each of these moments, and must say *works* every time.

## Which alerts count

An alert is **active** when it is pending or firing. **Same alert** means exactly the same labels, whichever rule made it.
Alerts of rules that look back a day or more are put aside first and compared only with each other (C). Quiet runs are the exception: there an alert counts whichever rule made it (point 5).

An alert is **new** if it passes all of these. The first one it fails is the reason shown.

1. **It fires in the window:** it turns to firing after the injection time, and no later than the end of the window.
   An alert that does not is not listed, not even as left out. That includes one that its rule had firing before the injection and never stopped.
   If another rule makes the same alert and turns to firing in the window, point 4 holds for that one.
2. **Its severity is not `info` or `none`.** An alert without a severity counts, and is shown as "unset".
3. **It is not about something the check made (C).** Those objects have names that start with `proof-`, so no label value may start with that.
4. **It was not active at the injection,** which means at the last evaluation of its rule up to that time. An evaluation exactly at that time is included. If several rules make the same alert, one that had it active is enough. Then it is left out for the whole window.
   *Pending at -1, cleared at +2, fires at +20: left out, and the reason says that it cleared.*
5. **It fired in no quiet run (C):** no alert with the same name, namespace and job was firing in a quiet run at any time from the moment the bed was healthy, before the warm-up, to the end of the window.
   It does not matter when that alert started or which rule made it, even a rule that cannot be judged. A missing label counts as empty.
   One that stops exactly at the moment the bed was healthy was not firing then. One that turns to firing exactly at the end of the window was.
   *Firing there from -30 to -5: left out. Only pending there: still new. It is marked, and the table marks a verdict that would change if an alert that was only pending in a quiet run were left out too.*
6. **Its rule can be judged,** see below.

## Target and consequence

Each fault file lists them before the run. The program matches what is listed, and nothing else.
This says what a file may list.

- **Target:** the part that the [PRD's name of the fault](../docs/PRD.md#the-18-faults) says is broken.
- **Consequence:** everything that suffers from it.
  *Fault 1, "scheduler removed": the scheduler is the target. The Pod of the CronJob that never starts is a consequence.*
- **Neither:** an alert about something else, which only shares a label with that part. Where a selector of the
  file would take it, the file leaves it out, by name or by a second label. The names left out are one list for both
  rule sets.
  *Why: a shared label would give credit for an alert that does not point at what broke.*

## The verdict

| Verdict | When |
|---|---|
| **Named it** | A new alert matches the target |
| **Symptom** | None does, but one matches a consequence |
| **Misleading** | There are new alerts, and none matches either |
| **Cannot be judged (C)** | There is no new alert. But one of a rule that looks back a day or more passes points 1 to 5, and matches the target or a consequence |
| **Silent** | Nothing of all this |

- **Matches:** all labels of one selector fit. A pattern must fit the whole value.
- **Which alert earns it:** the earliest that matches. For "misleading", the earliest new one. At the same moment, to the millisecond: critical, then warning, then the rest, then by name, then by labels. For that, the labels of each alert are sorted by their names and compared one by one as text, the name before the value. If one alert runs out of labels and all before were the same, it goes first.
  For "cannot be judged", the same among the alerts of the rules that look back: the target first, then a consequence.
  *A consequence at +6 and the target at +12: "named it", 12 minutes.*
- **Any critical alert:** the earliest new one with severity `critical`, whether it matches or not.
- **A note:** if the verdict is "symptom" or "misleading", and an alert of a rule that looks back a day or more passes points 1 to 5 and matches the target or a consequence, the verdict stays and the table says so.

## Rules that cannot be judged

- **Missing metric:** nothing in the cluster offered a metric the rule needs, neither as data nor in the list of metrics that each target announces. With `or`, one side is enough.
  If the rule fired anyway, it is judged like any other (C): it did not need that metric to fire.
  Some programs show a metric only once something has happened, mostly a failure. Those listed under `on_failure_metrics` in limits.yaml are not missing.
  For them, absent means that nothing the metric counts has happened (limits.yaml says what that is). It does not mean that a healthy cluster never has it.
- **Looks back a day or more:** the cluster is too young for it. Its alerts never count as new.
- Both follow the rule set's own recording rules.
- "Silent" is always shown with the number of rules that could not be judged. Both kinds count, and a rule with several reasons counts once. A rule that only lacks a metric but fired is judged, so it does not count. One that looks back a day or more always counts.

## When a run is not scored

Every full run that is not scored is kept and listed with its reasons. A trial, a short run to test the machinery, is never scored and not listed.
A trial that is given as a quiet run is refused like any other that does not fit, with the reason.

- **The injection was skipped,** or the fault did not take effect.
- **Its times or files do not fit together.**
- **The machine was overloaded** at some time from 10 minutes before the injection to the end of the window. Worked out from the recording, without looking at alerts. A number with no data counts as over the limit.
  All four numbers use only the samples of that time: no 5-minute window reaches back before it.
- **etcd was slow just before the injection (C).** At the end of the warm-up the recorder asks how long 99% of etcd's commits took at most in the last 5 minutes. Over `etcd_commit_before`, or without an answer, it stops and breaks nothing, in a quiet run too. Such a run does not count as one of the repeats that a fault may have. A machine that passes can still be overloaded. The recorder applies this from milestone 3 on. Runs recorded before are not judged by it. The number was picked from the machine data of earlier full runs, scored or discarded. No alert was looked at.
  *Why: a slow disk stays slow, so such a run would mostly be discarded as overloaded about 75 minutes later.*
- **Live and replay differ.** Checked with the rule set that ran live, and it holds for the whole run, whichever set is scored.
  Each time an alert turns to firing in the window, live or in the replay, the other side must have a firing with the same labels. The starts are at most 60 seconds apart, and so are the ends.
  A firing still open when the data ends counts as ending there. Several firings of one alert are matched one to one. No exception for short ones.
  `Watchdog`, which always fires, must fire on both sides all the time. The number of other firings compared is always shown, also when it is zero.
  Alerts that were only pending are compared too. A difference there is counted and shown, but does not refuse the run (C).
- **The injection or the check is not the one in the fault file,** as that file is now. Target and consequences are written before the run. If they are changed later, every recording is scored again, and the table marks each run that was recorded before the change (C).
- **Fewer than three quiet runs fit (C).** To fit, a quiet run must pass the points above, come from the same test bed, have run this fault's check as its fault file has it now, and be replayed with the same version of the rule set.
  Another fault's check does not count, even with the same text. The injection in a quiet run's copy of the fault file does not matter: it never ran.
  All that fit are used. Nobody picks: the program takes every one it finds, and lists the ones it refused with the reason.
  A run that is given twice counts once, and the second is listed as refused (C).

## When two recordings disagree

Each fault is recorded more than once. Two recordings are compared only if all of this holds (C):
they are of the same fault and the same test bed (the same `bed_sha256`), both are scored, and both scores
are for the same version of the same rule set.
A recording of another bed, or one that is not scored, is never compared, and never counts as one of the recordings here.
*Why: after a change to the bed or the rules, another answer can come from the change. A run that is not scored has no verdict.*

The two **disagree** if at least one of these differs. Each has a name, which is given as the reason.

| Reason | It differs when | Example |
|---|---|---|
| `verdict` | the verdicts are not the same | "named it" and "symptom" |
| `alert` | the alerts that earned the verdict have other names (`alertname`) | `SchedulerGone` and `TargetGone` |
| `severity` | those alerts have other severities | warning and "unset" |
| `alert_time` | their times are more than 5 minutes apart (`repeat_within`) | +12 and +18 |
| `critical` | a new critical alert fired in one and not in the other | one at +9, and none |
| `critical_time` | the first new critical alerts are more than 5 minutes apart (`repeat_within`) | +9 and +15 |

- **Each point is looked at on its own (C),** and every one that differs is a reason.
  *Why: a reader should see everything that differs, not only what was found first.*
- **The alert that earned it:** `alert`, `severity` and `alert_time` are compared only when both recordings have such an alert.
  "Silent" has none, so it can differ only in `verdict` and `critical`. "Cannot be judged" has one, so all count.
- **Nothing else of that alert is compared (C):** not its other labels, such as the name of a Pod, which changes
  from cluster to cluster, and not the rule that made it.
  *Why: the name and the severity are what the person on call reads.*
- **Of the first critical alert only the time is compared,** not its name. It need not be the alert that earned the verdict.
- **Times:** each is counted from the injection of its own recording. They are compared to the millisecond,
  not in the whole minutes of the table. Exactly 5 minutes apart is no difference, in either direction.
  *+12:00 and +17:00 agree. +12:00 and +17:00.001 do not. +12:00 and +17:59 do not, although a table shows 12 and 17.*
- **Nothing else in a score is compared (C),** such as the other new alerts or the number of rules not judged.
  *Why: these can change while the verdict, its alert and the critical alert stay the same.*
- **More than two:** every pair is compared.
  *+14, +10 and +18: the second and the third disagree, so the three disagree.*
- **The reasons for more than two (C)** are those of all pairs together, each once, in the order of the table.
  *Why: stopping at the first pair that disagrees would hide what the others differ in.*
  *A warning at +10, a warning at +16 and "unset" at +13 give `severity` and `alert_time`, though no pair differs in both.*

**A third recording is missing** when two recordings of one fault and bed disagree for a rule set, and fewer than
three of that fault and bed are scored for that set. A disagreement for one of the two rule sets is enough: one
third run is made and scored with both. A third run that is not scored does not count, so one is still missing.
All three are shown. No majority, no average.

The cases in [repeats/](repeats/) are written by hand from this section. Each is a few recordings of one fault, scored
with one rule set, and the answer: the reasons, in the order of the table above, and whether a third is missing.

## Which outages did a rule set miss?

For milestone 4, which writes rules for outages that both sets missed. When this was written, the six outages of
milestones 1 and 2 had been scored, and its author knew those results. The first recordings of the other twelve were
released, but none was scored. Its author had notes on what some rules can say, had seen how many alerts fired in
short trials of these twelve, but not which, and knew BlindSpot's results for 7 and 17.

Each rule set, in one version, gets one answer for each outage. It comes from all scored recordings of that outage, on
every test bed, third ones too. *Why every bed: if a rule pointed at the outage, or at what suffers from it, on one of
them, the set has such a rule.* If a third recording is missing for either rule set, on any bed, the outage has no answer
yet: none of the three below, and not "both missed it".

| Answer | When |
|---|---|
| **Not missed** | At least one recording has the verdict "named it" or "symptom" |
| **Missed** | At least one recording is scored, and each has the verdict "silent" or "misleading" |
| **Not known** | Anything else: no recording is scored, or at least one "cannot be judged" and none has "named it" or "symptom" |

- **A symptom is not a miss.** *Why: an alert fired on something that suffers from it, though not on what broke.*
- **"Misleading" is a miss.** *Why: the new alerts point neither at what broke nor at what suffers from it.* This also
  holds if a rule that looks back a day or more fired on the target or a consequence: beside new alerts, the verdict does not count it.
- **"Cannot be judged" is neither.** *Why: a rule on the target or a consequence fired, but the cluster was too young to
  trust it.*
- **Both missed it** if the answer is "missed" for each of the two rule sets. "Not known" for one of them is not enough.
- Only the verdict counts: not its marks and notes, and not the first critical alert.
- A set can miss an outage because a rule needs a metric that the recording does not have. So beside each miss stands,
  for each of its recordings, how many rules could not be judged.

The cases in [missed.tsv](missed.tsv) are written by hand from this section. Each line is one outage. The first two
columns have the verdicts of its recordings, with commas between them, in the words of a score file: `named` is "named
it", and `unjudged` is "cannot be judged". A `-` is a recording that is not scored. No third recording is missing there.

## Rules of our own

For milestone 4. "Our rules" are written for outages that both other rule sets missed. "The six" are outages picked
before that, to test them. This was written before the six were picked and before any of our rules.

### The six

- Three are **near:** they break a part that one of the 18 breaks, in another way. Three are **far:** they break another
  part. If fewer good ones are found, that many are sealed, and the page says so. "Six" then stands for that number here,
  and the sentences below say "five" or "four" for it. With fewer than `new_rules.scored_at_least` nothing is sealed.
- `specs/sealed.txt`, made later, is the sha256 of the list of their files. After it is on `main`, no byte of these
  files changes: not the target, the consequences, the injection, the check or the test data. If something in them is
  wrong, the page says so beside the row.
- [Target and consequence](#target-and-consequence) hold, with one difference: a selector may use `alertname` to take in
  an alert that has no other label of the part. It never uses it to leave one out, neither with `!=` nor with `!~`. A
  test refuses such a file. *Why: whoever writes the file knows the names in the two sets and not those in ours. A name
  that is let in helps the two sets alone. A name that is left out would do the same.*
- An alert about something else that shares a label with the target is then taken for the target, whichever set it is
  from. So the page shows the alert that earned each verdict.

### False alarms

- **A quiet run counts** if the scorer used it for every accepted recording of the six. All that count are used. More are
  started until at least 10 count (`new_rules.quiet_runs`): as many as are missing, once none is running. Whether one
  counts is decided by numbers and checks, never by an alert. There is one stop. Once three full quiet runs that were not
  [overloaded](#another-run) have ended without counting, no more are started. A run that left nothing is one of these.
  If then none is running and still fewer than 10 count, the owner is asked. *Why: a check that cannot be changed any
  more could fail in every quiet run, and then 10 would never count.* A quiet run from a branch other than `main` never
  counts, and is not one of the three.
- **A false alarm:** an alert turns to firing while nothing is broken. That is
  - in a quiet run that counts, from the healthy bed, before the warm-up, to the end of the window,
  - in a scored recording of the six, from the healthy bed to the injection.

  Each time counts, for each rule: two rules that make the same labels are two false alarms. An alert that is firing
  already when the bed is healthy counts once.
- **Not counted:** severity `info` and `none`, and alerts about objects that the check made (`proof-`).
- **Hours:** the sum of all these times.
- False alarms in quiet runs of earlier milestones are shown apart, and are in no number.

### Alerts about something else

- An alert of our rules that is new in a scored recording of the six and matches neither target nor consequence. Each
  counts once for each recording, also if that is the only scored one of its outage.
- It can be true, about something that the fault file forgot. It counts all the same. *Why: that can only count
  against us.* The page shows each one with its text.

### The numbers

An outage **could be scored** if at least two recordings of it are scored and no
[third recording is missing](#when-two-recordings-disagree). The two other rule sets decide whether a third is needed.
Ours never ask for one, as "named" below needs every scored recording. An outage that could not be scored is in no number
below but F, H and O.

| | |
|---|---|
| **N** | How many of the six could be scored |
| **X** | How many of them our rules named: "named it" in every scored recording |
| **M** | How many of them both other sets [missed](#which-outages-did-a-rule-set-miss) |
| **K** | How many of those our rules named |
| **U** | For how many it is not known whether both missed them: "not known" for at least one of the two sets, and "not missed" for neither |
| **F**, **H** | False alarms of our rules, and in how many hours, rounded down to one decimal |
| **O** | Alerts of our rules about something else |
| **W** | How many outages were withdrawn |

There are no numbers yet before the quiet runs are over, as [Another run](#another-run) says it, or while a run that is
due has not been made. A missing score file is an error, not a zero.

### The sentences

A program writes them, and the page has them word for word, in this order. "At once" is the day of the score. "Later" is
when the authors of the two sets have had the table for 7 days.

| | Sentence | When |
|---|---|---|
| a | `N of the six outages could be scored.` | always |
| b | `That is too few to say whether our rules find outages.` | N is under 4 (`new_rules.scored_at_least`) |
| c | `Our rules named X of them.` | N is over 0 |
| d | `Whether both other rule sets missed them, and so whether this is a bad result, is not published yet.` | at once, if N is at least 4, and F and O are 0 |
| e | `Whether both other rule sets missed them is not published yet.` | at once, if N is over 0 and d does not stand |
| f | `Both other rule sets missed M of them. Our rules named K of those.` | later, if N is over 0 |
| g | `For U of them it is not known whether both missed them.` | later, if U is over 0 |
| h | `False alarms of our rules in H hours with nothing broken: F.` | always |
| i | `Alerts of our rules about something else in the six outages: O.` | N or O is over 0 |
| j | `This is a bad result.` | F or O is over 0. Later also if N is at least 4, M is over 0, and K is less than half of M (`new_rules.named_at_least`) |
| k | `The six do not show whether our rules are needed.` | later, if N is at least 4, and M and U are 0 |
| l | `Outages withdrawn before they were scored: W.` | always |
| m | `Six outages prove little.` | always |

No sentence says that a result is good. The cases in [new-rules.yaml](new-rules.yaml) are written by hand from this section.

### Offered to others

One of our rules is offered only if all of this holds:

- It names the outage it was written for in every scored recording.
- It raised no false alarm, neither in any quiet run of any milestone nor before the injection of any recording, and no
  alert about something else in any recording.
- It is quiet where the same state is meant, such as an app that somebody scaled to zero.
- A reviewer found no rule that does the same in either project at its newest version, or in BlindSpot. That includes a
  rule that needs a metric our test bed does not have.

### Withdrawn

Before the full recordings, each of the six has a short trial on GitHub, and one quiet trial runs all checks. After the
first full run of any of the six there is no trial any more.

- **The recorder's reasons are of three kinds,** listed in [refusals.tsv](refusals.tsv). `outage` is about the outage
  itself: its check, its injection, or how long the harm took to show. `machine` is an etcd that was too slow just before
  the injection, or did not say how fast it is. `other` is all the rest: the clocks, the files, the snapshot. If a refused
  run has reasons of more than one kind, `outage` decides, and else `other`. That a trial is a trial is no reason.
- **An outage is withdrawn** if its trial, its part of the quiet trial, or a full recording is refused for a reason of the
  kind `outage`, and it has no accepted full recording yet.
- **An outage with an accepted full recording is never withdrawn.** The second recordings start only when each outage
  that is left has one, or cannot be scored any more. So does each further run of an outage that has one, also if the
  first was overloaded. After the trials, an outage that has none does not wait for the others.
- **The quiet runs that count wait longer.** They start only when each outage that is left has an accepted full
  recording, or has had all its full runs, as [Another run](#another-run) counts them. *Why: an outage whose first run is
  lost still gets its second one, and if that one is accepted, the quiet runs need its check.*
- **Some runs decide nothing:** a run whose injection was skipped, and a run started from a branch other than `main`.
  Whatever their other reasons are, they neither withdraw an outage nor count as one of its runs or trials. What was due
  is still due. They still have their lines in [recordings/runs.tsv](../recordings/runs.tsv). A run on `main` that left
  nothing is lost, and not one of these, also if its injection was to be skipped. *Why: nothing is left that says so.*
- Only the recorder decides. No alert is looked at, nothing of the outage is repaired, and no other one takes its place.
- **The quiet runs that count have no check of an outage without an accepted full recording.** Before they start, the
  copy of each such outage in `specs/faults` is taken out, withdrawn or not. The sealed file stays as it is. *Why: such a
  check could get every quiet run refused, or keep it from leaving a file.*
- The page says how many were withdrawn, and why.

### Another run

The rule "No quiet repeats" of the [PRD](../docs/PRD.md#how-we-know-it-is-right) holds, with the addition of its
[decision 5](../docs/PRD.md#decisions). An outage that is not withdrawn gets two full runs, and one more for each of these
reasons, and for no other. A program finds the reasons. Nobody may add one or leave one out.

1. **The machine was overloaded.** That is a run that the recorder refused for reasons of the kind `machine` alone. Or it
   is an accepted recording that is [not scored](#when-a-run-is-not-scored) for an overload, also if its live and replayed
   alerts differ. The second case gives at most two more runs for each outage.
2. **A third recording is missing,** and no third one was made yet. This is the third one that the PRD asks for when two
   recordings disagree. After it was made, only reasons 1 and 3 give another run. It is asked only when the quiet runs are
   over: at least 10 [count](#false-alarms) (`new_rules.quiet_runs`), none is still running, and none is started after
   that. Until then no outage with two scored recordings is finished, also if they agree. *Why: a later quiet run can
   still leave an alert out of both recordings. Two that disagreed can then agree, and two that agreed can disagree.*
3. **A run left no usable recording.** That is a run that left nothing, because its job failed or was cancelled,
   whatever the cause: it counts also if the outage broke it, as nothing is left that says so. Or it is one that the
   recorder refused for a reason of the kind `other`, and for none of the kind `outage`. The two together give at most
   two more runs for each outage. *Why this is no way to choose: our rules are tried on the recording afterwards. A run
   that left nothing has shown nothing of them, and no reason of the kind `other` is about an alert.* *Why at most two:
   an outage that breaks the machine of GitHub would be run without end.*

A run that meets two reasons gives one more run, not two.

**The page names each run of reason 3,** also one that is not made again: its outage, its address on GitHub, and what was
wrong. For the kind `other` the cause is found. The page names it beside the reason that the recorder gave, and links the
pull request if something had to be mended.

**A full run on `main` is not left out because it was not released.** *Why: else somebody could look at it first.*

**A full run beyond those that an outage gets is extra.** The oldest count first. Within one run of GitHub, the order of
its list decides. One that was started too early is not extra: it counts as the next one. A third that was due when it
was started stays the third, also if the replay is mended later. An extra run is in none of **N**, **X**, **M**, **K** and
**U**, and the page names it. What it shows still counts in **F**, **H** and **O**. It gives no other run, for no
reason, and it withdraws no outage. *Why: else somebody could go on until a run looks right.*

**No other run is made again.** It still counts as one of the runs of its outage. So an outage can be left with too few
scored recordings, or without its third. Then it could not be scored. It still gets every run that is due to it, its two
full runs and what the reasons give: what they show counts in **F**, **H** and **O**. The runs that are not made again:

- **A run that was refused for a reason of the kind `outage`** after another recording was accepted. The page names it.
- **A run of reason 1 or 3 beyond the limit** of that reason.
- **A run whose live and replayed alerts differ, and that was not overloaded.** The mistake can be in the replay. If it
  is, the replay is mended in a pull request that the page links, and the same recording is replayed again.

**Trials are not under this rule,** as a trial is never scored. Each outage gets one trial, and there is one quiet trial.
One that left nothing, or has reasons but none of the kind `outage`, says nothing about an outage. Only then is it made
again, before the first full run, and there are at most three of each. After a third that says nothing, the full runs
start all the same: such a trial withdraws no outage. Any other trial decides nothing. Its run still has its line in
[recordings/runs.tsv](../recordings/runs.tsv).

The cases in [next-run.yaml](next-run.yaml) are written by hand from this section and from [Withdrawn](#withdrawn): what
was made until now, and which run comes next.

### Runs that nobody may start

The two sections above say what a run means for its outage, whoever started it and however. After one of these runs the
milestone cannot be closed, whatever is written about it later:

- a full run that names one of the six with its release switched off, or from a branch other than `main`;
- a full quiet run on `main` with its release switched off that keeps a recording, once a run has named one of the six;
- a run that names one of the six before the list of the six is opened;
- a full run of one of the six before any of the six had a trial;
- a run that names one of the six twice, or a run of one of the six whose report says that the injection was skipped;
- a trial of one of the six, or a quiet one, once the first full run of any of the six was started;
- a quiet run on `main` after the list of the six was opened and before the first run that names one of them. So the quiet
  trial is in the same run as the first trials of the six, or in a later one;
- a run after run 10 whose title does not give its list as in `["quiet","19"]`: in double quotes, each name `quiet` or
  two digits. Runs 1 to 10 of `record.yml` are from before the titles said what was run.

*Why: from outside, a mistake looks like a run that was tried in private, or made again until it looked right. The closing
script of the milestone reads GitHub's list of the runs and of their jobs. Those show each of these but a skipped
injection, which the recorder's report shows.*

The closing script, as it is now, does not pass in these cases either:

- A run of one of the six is [extra](#another-run). A person has to look, and the script has to learn the case in a pull
  request of its own.
- A third recording was due and made, and a mend of the replay then makes the first two agree. The script sees the
  recordings only as they are replayed now, so it asks for a person in the same way.
- None of the six has an accepted full recording, and no more full runs of them are to come. Then no quiet run can count,
  and the owner is asked.
- A full run since milestone 3 was to be released and kept no recording, and either it names an outage that is not of the
  six, or it came before the first run that names one of the six. The script does not excuse its missing release.

## Do we agree with BlindSpot?

For faults 7 and 17 only. [BlindSpot](https://github.com/aymen-nasri/blindspot) broke both and publishes a file
for each trial. [blindspot.tsv](blindspot.tsv) lists the files that are compared, with their checksums, at one commit
of its repository. **Owner: those files show its results. Predict 7 and 17 before you open them.**

This was written before anything of 7 or 17 ran here, trials too. Its author had already seen BlindSpot's results.

### The list

- **A result file** is one trial. `set` names the rules of ours that it is compared with: `stack-defaults` is that
  rule set, and `stack-defaults+blindspot` is that set and BlindSpot's rule file, replayed together.
- **The rule file** has no fault (`-`).
- **A fault file** has no set (`-`). Its `relevant` list says which alerts count for that fault.

### Relevant alerts

An alert is **relevant** if it fits at least one entry of the `relevant` list, read as BlindSpot's program reads it:

- its name (`alertname`) fits the entry's `alertname`. An entry without one takes any name;
- and each label under the entry's `labels` fits. A missing label counts as empty.

A pattern must fit the whole value. `Watchdog` and `InfoInhibitor` are never relevant, whatever the list says.

### Theirs

From the result files of one fault and set:

- **Valid trial:** its `status` is `valid`. The others are not counted.
- **A trial fired:** its `outcome` is `caught` or `fired, not delivered`. With any other outcome it did not.
- **It fires there:** more than half of the valid trials fired (`blindspot.fired_more_than`). Exactly half is not more.
  With no valid trial we do not agree.
- **Their name:** the `first_relevant_alert` that is the most common among the trials that fired. If two names are
  equally common, there is no name to share, and we do not agree.
- **Their time:** for each trial that fired, `harm_after_t0_s` plus `seconds_after_harm`, which is its time in seconds
  from their injection. Their time is the median of these, whatever the alert's name. Of an even number, the median is
  the mean of the two in the middle. The numbers are taken as the file has them: for `caught` they end at delivery,
  for `fired, not delivered` at firing.

### Ours

For each scored recording of the fault, and each set:

- The recording and its quiet runs are replayed with that set. `stack-defaults` is at the version of the fault's row
  in the table. All points of [Which alerts count](#which-alerts-count) hold.
- **It fires here:** there is a new alert that is relevant and turns to firing after the injection, and at most
  30 minutes (`blindspot.window`) after it. At 30:00 it counts, one millisecond later it does not.
- **Our first alert:** the earliest of these. At the same millisecond the order is that of
  [Which alert earns it](#the-verdict).
- **Our time:** from the injection of this recording to that firing.

### Agree

- **On one recording and one set:** it fires neither there nor here. Or it fires both there and here, our first
  alert has their name, and our time is at most 5 minutes (`blindspot.median_within`) from their time, earlier or
  later. Exactly 5 minutes agrees. Times are compared to the millisecond. Anything else does not agree.
- **On a fault:** we agree when we agree on every scored recording that its row of the table rests on, and on each
  of them for every set that the fault's result files name. With no such recording there is no answer.
- **The table** shows our verdict and its alert beside BlindSpot's outcomes, whatever this comparison says.
- **"We can say why not"** needs one difference from this list: how it was broken, how often somebody asked, the
  network of the cluster, where monitoring runs, the text of the rules, delivery. And it needs a replay, or one more
  run, without that difference, in which we agree. Otherwise the table says "we do not know why", and the owner
  decides.
