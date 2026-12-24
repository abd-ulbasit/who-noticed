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

### Fault 91, rule set set-a, recording 91-run

- quiet runs used: quiet-1, quiet-2, quiet-3

### Fault 91, rule set set-b, recording 91-run

- \* would be "silent" if alerts that were only pending in a quiet run counted as known
- a rule that cannot be judged matched the target or a consequence: MadeUpDayOld
- quiet runs used: quiet-1, quiet-2, quiet-3
- cannot be judged: MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m

### Fault 91, rule set set-a, recording 91-run-2

- quiet runs used: quiet-1, quiet-2, quiet-3

### Fault 91, rule set set-b, recording 91-run-2

- \* would be "cannot be judged" if alerts that were only pending in a quiet run counted as known
- a rule that cannot be judged matched the target or a consequence: MadeUpDayOld
- quiet runs used: quiet-1, quiet-2, quiet-3
- cannot be judged: MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m

### Fault 92, rule set set-a, recording 92-run

- the target was changed after the recording
- a rule that cannot be judged matched the target or a consequence: MadeUpDayOld
- new alert: MadeUp|Odd Name, severity unset, minutes 5
- new alert: MadeUpLater, severity critical, minutes 7
- quiet runs used: quiet-1, quiet-2, quiet-3
- cannot be judged: MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m

### Fault 92, rule set set-b, recording 92-run

- nothing new fired, but a rule that cannot be judged matched the target or a consequence
- quiet runs used: quiet-1, quiet-2, quiet-3
- cannot be judged: MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m

### Fault 93, rule set set-a, recording 93-run

- quiet runs used: quiet-1, quiet-2, quiet-3
- quiet run refused: quiet-4, bed: another test bed
- quiet run refused: quiet-4, set: replayed with another version of the rule set
- cannot be judged: MadeUpDayOld (rule made-up.yaml/group/1): looks back 24h5m
- cannot be judged: MadeUpNoData (rule made-up.yaml/group/2): no metric made_up_total; looks back 48h0m

### Fault 93, rule set set-b, recording 93-run

- not scored, overload: made-up load over its limit
- not scored, quiet_count: 0 quiet runs fit, want at least 3
- quiet runs used: none

### Fault 94, rule set set-a, recording 94-1

- quiet runs used: quiet-1, quiet-2, quiet-3

### Fault 94, rule set set-a, recording 94-2

- quiet runs used: quiet-1, quiet-2, quiet-3

### Fault 94, rule set set-a, recording 94-3

- quiet runs used: quiet-1, quiet-2, quiet-3
