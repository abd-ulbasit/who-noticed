# Early measurements, 2026-12-23

Raw output behind the numbers in the [PRD](../PRD.md). One throwaway run, five faults on one cluster, overlapping in time.
It is a reason to do the project, not a result.

| File | What it is |
|---|---|
| `injections.txt` | When each fault was put in and taken out |
| `live-timeline.tsv`, `live-timeline-crash-loop.tsv` | Alerts seen on the running cluster |
| `replay-stack-defaults.tsv` | The `kube-prometheus-stack` 96.9.4 rules replayed over the recording |
| `replay-awesome.tsv` | The [awesome-prometheus-alerts](https://github.com/samber/awesome-prometheus-alerts) rules, commit `2f8c4f3`, replayed over the same recording |
