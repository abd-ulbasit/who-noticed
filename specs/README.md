# The judge

The exact meaning of the words in the [PRD](../docs/PRD.md#words-with-a-fixed-meaning). The program follows this page.
All numbers are in [limits.yaml](limits.yaml). A change here gets a pull request of its own.
**(C)** marks a point the PRD left open and Claude chose. The reasons are in `docs/milestones/1.md`.
For repeated recordings each reason is given beside its point.

Examples use minutes after the injection: "+12" is 12 minutes after it.

## Times

- **Injection time:** the moment the injection script starts. In a quiet run, where nothing is injected, it is a mark made at the same point.
- **Window:** from the injection time to 75 minutes later. An alert that fires exactly at the end counts. One exactly at the start does not.
- **Clock:** every time comes from Prometheus, because its times are the ones in the data.
- **Exactness (C):** these pairs may be at most 15 seconds apart:
  - the end of the last check that said "works", and the injection
  - the end of the window and the start of the check after it
  - the snapshot, and the moment it was due: 90 seconds after the window, or the end of the last check if that is later
  - the last sample in the recording and the snapshot

  So a clock that is wrong by more than 15 seconds is caught. A smaller error is not, and several small ones can add up. The table shows whole minutes.
- **Minutes:** from the injection time to firing, in whole minutes, rounded down from the exact time. *11 minutes 59 seconds is 11.*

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
   An alert that does not is not listed, not even as left out.
2. **Its severity is not `info` or `none`.** An alert without a severity counts, and is shown as "unset".
3. **It is not about something the check made (C).** Those objects have names that start with `proof-`, so no label value may start with that.
4. **It was not active at the injection,** which means at the last evaluation of its rule up to that time. An evaluation exactly at that time is included. If several rules make the same alert, one that had it active is enough. Then it is left out for the whole window.
   *Pending at -1, cleared at +2, fires at +20: left out, and the reason says that it cleared.*
5. **It fired in no quiet run (C):** no alert with the same name, namespace and job was firing in a quiet run at any time from the moment the bed was healthy, before the warm-up, to the end of the window.
   It does not matter when that alert started or which rule made it, even a rule that cannot be judged. A missing label counts as empty.
   *Firing there from -30 to -5: left out. Only pending there: still new. It is marked, and the table marks a verdict that would change if pending counted.*
6. **Its rule can be judged,** see below.

## The verdict

| Verdict | When |
|---|---|
| **Named it** | A new alert matches the target |
| **Symptom** | None does, but one matches a consequence |
| **Misleading** | There are new alerts, and none matches either |
| **Cannot be judged (C)** | There is no new alert. But one of a rule that looks back a day or more passes points 1 to 5, and matches the target or a consequence |
| **Silent** | Nothing of all this |

- **Matches:** all labels of one selector fit. A pattern must fit the whole value.
- **Which alert earns it:** the earliest that matches. For "misleading", the earliest new one. At the same moment, to the millisecond: critical, then warning, then the rest, then by name, then by labels.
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
- "Silent" is always shown with the number of rules that could not be judged.

## When a run is not scored

Every full run that is not scored is kept and listed with its reasons. A trial, a short run to test the machinery, is never scored and not listed.
A trial that is given as a quiet run is refused like any other that does not fit, with the reason.

- **The injection was skipped,** or the fault did not take effect.
- **Its times or files do not fit together.**
- **The machine was overloaded** at some time from 10 minutes before the injection to the end of the window. Worked out from the recording, without looking at alerts. A number with no data counts as over the limit.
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
