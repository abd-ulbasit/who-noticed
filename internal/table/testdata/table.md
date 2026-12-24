| fault | rule set | recordings | verdict | alert | severity | minutes | any critical | compared | rules not judged | left out because of a quiet run | note |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 91 | set-a | 91-run, 91-run-2 | named it | MadeUpGone | critical | 11, 10 | 11, 10 | 4 | 0 | 0 | - |
| 91 | set-b | 91-run, 91-run-2 | symptom* | MadeUpStuck | warning | 12, 11 | none, none | 4 (pending differences: 1), 4 | 1 | 0 | - |
| 92 | set-a | 92-run | misleading (target changed) | MadeUp\|Odd Name | unset | 5 | 7 | 2 | 1 | 0 | - |
| 92 | set-b | 92-run | cannot be judged | MadeUpDayOld | warning | 6 | none | 2 | 1 | 0 | - |
| 93 | set-a | 93-run | silent (2 rules not judged) | - | - | - | none | 3 | 2 | 1 | - |
| 93 | set-b | 93-run | not scored | - | - | - | - | 0 | - | - | - |
| 94 | set-a | 94-1 | named it | MadeUpGone | warning | 1 | none | 4 | 0 | 0 | another bed |
| 94 | set-a | 94-2 | named it | MadeUpGone | warning | 1 | none | 4 | 0 | 0 | the recordings disagree: alert_time |
| 94 | set-a | 94-3 | named it | MadeUpGone | warning | 8 | none | 4 | 0 | 0 | the recordings disagree: alert_time |

Minutes are the replay's, also for the rule set that ran live. They are counted from the injection, whole and rounded down: read them as within about a minute.
A trial is never listed.
A cell with several values has them in the order of the recordings.

- any critical: minutes until the first new critical alert, whatever it is about.
- compared: firings in the window matched between live and replay, for the rule set that ran live, without
  Watchdog. It checks the recording, so every rule set has it.

### Fault 91, recording 91-run

- set-b: \* would be "silent" if alerts that were only pending in a quiet run counted as known
- set-b: a rule that cannot be judged matched the target or a consequence: MadeUpDayOld

### Fault 91, recording 91-run-2

- set-b: \* would be "cannot be judged" if alerts that were only pending in a quiet run counted as known
- set-b: a rule that cannot be judged matched the target or a consequence: MadeUpDayOld

### Fault 92, recording 92-run

- set-a: the target was changed after the recording
- set-a: a rule that cannot be judged matched the target or a consequence: MadeUpDayOld
- set-a: new alert: MadeUp|Odd Name, severity unset, minutes 5
- set-a: new alert: MadeUpLater, severity critical, minutes 7
- set-b: nothing new fired, but a rule that cannot be judged matched the target or a consequence

### Fault 93, recording 93-run

- set-b: not scored, overload: made-up load over its limit
- set-b: not scored, quiet_count: 0 quiet runs fit, want at least 3

### Quiet runs on test bed bed

Recordings on this test bed: 91-run, 91-run-2, 92-run, 93-run, 94-2, 94-3

- no quiet run used
  - only for: 93-run (set-b)
- used: quiet-1
  - only for: 91-run, 91-run-2, 92-run, 93-run (set-a), 94-2, 94-3
- used: quiet-2
  - only for: 91-run, 91-run-2, 92-run, 93-run (set-a), 94-2, 94-3
- used: quiet-3
  - only for: 91-run, 91-run-2, 92-run, 93-run (set-a), 94-2, 94-3
- refused: quiet-4, bed: another test bed
  - only for: 93-run (set-a)
- refused: quiet-4, set: replayed with another version of the rule set
  - only for: 93-run (set-a)

### Quiet runs on test bed older-bed

Recordings on this test bed: 94-1

- used: quiet-1 (all 1)
- used: quiet-2 (all 1)
- used: quiet-3 (all 1)

### Rules of set-a that cannot be judged

A rule with nothing under it holds for every scored recording of this set: 91-run, 91-run-2, 92-run, 93-run, 94-1, 94-2, 94-3

- MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m
  - only for: 92-run, 93-run
- MadeUpNoData (rule made-up.yaml/group/2): no metric made_up_total; looks back 48h0m
  - only for: 93-run
- none
  - only for: 91-run, 91-run-2, 94-1, 94-2, 94-3

### Rules of set-b that cannot be judged

A rule with nothing under it holds for every scored recording of this set: 91-run, 91-run-2, 92-run

- MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m
