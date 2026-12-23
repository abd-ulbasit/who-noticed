# The judge

The exact meaning of the words in the [PRD](../docs/PRD.md#words-with-a-fixed-meaning). The program follows this page.
All numbers are in [limits.yaml](limits.yaml). A change here gets a pull request of its own.
**(C)** marks a point the PRD left open and Claude chose. The reasons are in `docs/milestones/1.md`.

Examples use minutes after the injection: "+12" is 12 minutes after it.

## Times

- **Injection time:** the moment the injection script starts. In a quiet run, where nothing is injected, it is a mark made at the same point.
- **Window:** from the injection time to 75 minutes later. An alert that fires exactly at the end counts. One exactly at the start does not.
- **Clock:** every time comes from Prometheus, because its times are the ones in the data.
- **Exactness (C):** these pairs may be at most 15 seconds apart:
  - the last "works" and the injection
  - the end of the window and the start of the check after it
  - the snapshot, and the moment it was due: 90 seconds after the window, or the end of the last check if that is later
  - the last sample in the recording and the snapshot

  So a clock that is wrong by more than 15 seconds is caught. A smaller error is not, and several small ones can add up. The table shows whole minutes.

## Did the fault take effect?

- **Check:** does what a user would do. It answers *works*, *broken* or *unclear*.
- **Broken** needs the error named in the fault file. Any other error is *unclear*.
- **Took effect:** *works* just before the injection, *broken* after it, and *broken* again after the window. Anything else, and the run is not scored.

## Which alerts count

**Same alert** means exactly the same labels, whichever rule made it. An alert is **active** when it is pending or firing.

An alert is **new** if it passes all of these. The first one it fails is the reason shown.

1. **It fires in the window:** it turns to firing after the injection time.
2. **Its severity is not `info` or `none`.** An alert without a severity counts, and is shown as "unset".
3. **It is not about something the check made (C).** Those objects have names that start with `proof-`, so no label value may start with that.
4. **It was not active at the injection,** which means at the last evaluation of its rule up to that time. Otherwise it is left out for the whole window.
   *Pending at -1, cleared at +2, fires at +20: left out, and the reason says that it cleared.*
5. **It fired in no quiet run (C):** no alert with the same name, namespace and job was firing at any time in the window of a quiet run. A missing label counts as empty. It does not matter which rule made that alert.
   *Only pending there: still new. It is marked, and the table marks a verdict that would change if pending counted.*
6. **Its rule can be judged,** see below.

## The verdict

| Verdict | When |
|---|---|
| **Named it** | A new alert matches the target |
| **Symptom** | None does, but one matches a consequence |
| **Misleading** | There are new alerts, and none matches either |
| **Silent** | There is no new alert |
| **Cannot be judged (C)** | A rule that looks back a day or more would have earned "named it" or "symptom", and that is better than what the other rules earned |

- **Matches:** all labels of one selector fit. A pattern must fit the whole value.
- **Which alert earns it:** the earliest that matches. At the same moment: critical, then warning, then the rest, then by name, then by labels.
  *A consequence at +6 and the target at +12: "named it", 12 minutes.*
- **Minutes:** from the injection time to firing.
- **Any critical alert:** the earliest new one with severity `critical`, whether it matches or not.

## Rules that cannot be judged

- **Missing metric:** nothing in the cluster offered a metric the rule needs, neither as data nor in the list of metrics that each target announces. With `or`, one side is enough.
  If the rule fired anyway, it is judged like any other (C).
- **Looks back a day or more:** the cluster is too young for it. Its alerts never count as new.
- Both follow the rule set's own recording rules.
- "Silent" is always shown with the number of rules that could not be judged.

## When a run is not scored

A run that is not scored is kept and listed with its reasons.

- **It is a trial,** the injection was skipped, or the fault did not take effect.
- **Its times or files do not fit together.**
- **The machine was overloaded.** Worked out from the recording, without looking at alerts.
- **Live and replay differ.** Each alert that turns to firing in the window, live or in the replay, must also fire on the other side with the same labels, with start and end at most 60 seconds apart. No exception for short alerts.
  `Watchdog`, which always fires, must fire on both sides all the time. The number of other alerts compared is always shown, also when it is zero.
- **The injection or the check is not the one in the fault file.** Target and consequences may change later: that needs a new score, not a new recording.
- **There are not three good quiet runs (C).** Each must pass the points above, come from the same test bed, have run this fault's check in the same version, and be replayed with the same version of the rule set.
