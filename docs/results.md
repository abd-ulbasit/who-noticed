# Two free sets of alert rules on 18 Kubernetes outages

We broke small [kind](https://kind.sigs.k8s.io/) clusters in 18 ways, one outage per fresh cluster, and saved what Prometheus recorded.
Then we replayed two free sets of alert rules over the recordings: the default rules of the chart [kube-prometheus-stack](https://github.com/prometheus-community/helm-charts/tree/main/charts/kube-prometheus-stack) (version 96.9.4), and five rule files of [awesome-prometheus-alerts](https://github.com/samber/awesome-prometheus-alerts) (commit 2f8c4f3), [for Kubernetes, etcd, hosts, Prometheus and CoreDNS](../specs/rulesets.tsv).
We left out its files for blackbox-exporter, which our cluster does not have, and for cAdvisor. The chart's settings drop some metrics of cAdvisor, and in our recordings 5 of that file's 10 rules lack a metric that they need. We replayed the other 5 afterwards: no verdict would change.
The repository calls an outage a "fault", and some words below do too.
A program gave each set a verdict for each outage, from the labels of the alerts that fired.
It looked at new alerts in the 75 minutes after the injection, the moment we broke something.
Each outage has at least two scored recordings, each with a check that worked before the injection and was broken after it.

How to read a verdict:

- **named it**: a new alert matches the target, which is the part that the outage broke.
- **symptom**: none matches the target, but a new alert matches a consequence, which is something that suffers from it.
- **misleading**: new alerts fired, and none matches either.
- **silent**: there is no new alert. The number behind it says how many rules of the set could not be judged on that recording. Such a rule needs a metric that nothing in the cluster offered, or looks back a day or more.
- **cannot be judged**: there is no new alert, but a rule that looks back a day or more raised one on the target or a consequence. The cluster is too young to trust such a rule.

An alert is not new if it was pending or firing at the injection, or if it also fired in a run with nothing broken.
Alerts of severity `info` or `none` do not count, and neither do those of rules that look back a day or more.
The labels of each target and consequence are in [the fault files](../specs/faults), and the exact rules in [specs/README.md](../specs/README.md).
No outage here came out as misleading, or as "cannot be judged".

## In short

Minutes are counted from the injection, whole and rounded down.
Two numbers, such as "2, 3", are two recordings that differ.

| outage | what broke | kube-prometheus-stack | alert | minutes | awesome-prometheus-alerts | alert | minutes |
|---|---|---|---|---|---|---|---|
| 1 | scheduler removed | named it | `KubeSchedulerDown` | 15 | symptom | `KubernetesPodNotHealthy` | 17 |
| 2 | scheduler crash-looping | named it | `TargetDown` | 10 | named it | `PrometheusAllTargetsMissing` | 1 |
| 3 | controller manager crash-looping | named it | `TargetDown` | 10 | named it | `PrometheusAllTargetsMissing` | 1 |
| 4 | etcd out of space | named it | `etcdHighNumberOfFailedGRPCRequests` | 6 | named it | `EtcdHighNumberOfFailedGrpcRequestsCritical` | 2, 3 |
| 5 | API server down | named it | `KubeAPIDown` | 15 | symptom | `PrometheusAllTargetsMissing` | 1 |
| 6 | aggregated API down | named it | `KubeAggregatedAPIDown` | 6 | named it | `KubernetesPodCrashLooping` | 2 |
| 7 | admission webhook down | named it | `KubeDeploymentReplicasMismatch` | 15 | named it | `KubernetesPodCrashLooping` | 2 |
| 8 | CRD conversion webhook down | named it | `KubeDeploymentReplicasMismatch` | 15 | named it | `KubernetesPodCrashLooping` | 2 |
| 9 | namespace stuck on a finalizer | silent (37 rules not judged) | - | - | silent (35, 33 rules not judged) | - | - |
| 10 | Service that selects no Pods | silent (37 rules not judged) | - | - | silent (35 rules not judged) | - | - |
| 11 | Service pointing at the wrong port | silent (31 rules not judged) | - | - | silent (32, 30 rules not judged) | - | - |
| 12 | kube-proxy stopped on one node, then the app moves | named it | `TargetDown` | 10 | named it | `PrometheusTargetMissing` | 1 |
| 13 | CoreDNS scaled to zero | silent (31 rules not judged) | - | - | silent (32, 31 rules not judged) | - | - |
| 14 | quota used up | symptom | `KubeDeploymentReplicasMismatch` | 24 | symptom | `KubernetesDeploymentReplicasMismatch` | 10 |
| 15 | volume claim that never binds | symptom | `KubeDeploymentReplicasMismatch` | 15 | named it | `KubernetesPersistentvolumeclaimPending` | 2 |
| 16 | CronJob suspended and forgotten | silent (31 rules not judged) | - | - | named it | `KubernetesCronjobSuspended` | 0 |
| 17 | kubelet stopped on one node | named it | `TargetDown` | 10 | named it | `PrometheusTargetMissing` | 1 |
| 18 | kube-state-metrics down | named it | `TargetDown` | 10 | named it | `PrometheusAllTargetsMissing` | 1 |

Outage 2 also has one older recording on an earlier test bed. It is in the full table and not in the rows above.

- Both sets named these outages: 2 (scheduler crash-looping), 3 (controller manager crash-looping), 4 (etcd out of space), 6 (aggregated API down), 7 (admission webhook down), 8 (CRD conversion webhook down), 12 (kube-proxy stopped on one node, then the app moves), 17 (kubelet stopped on one node) and 18 (kube-state-metrics down).
- Both were silent on 9 (namespace stuck on a finalizer), 10 (Service that selects no Pods), 11 (Service pointing at the wrong port) and 13 (CoreDNS scaled to zero). In those recordings 31 to 37 rules of kube-prometheus-stack and 30 to 35 of awesome-prometheus-alerts could not be judged.
- Both had only a symptom on outage 14 (quota used up).
- Only awesome-prometheus-alerts named outages 15 (volume claim that never binds) and 16 (CronJob suspended and forgotten). There kube-prometheus-stack had a symptom on 15 and was silent on 16.
- Only kube-prometheus-stack named outages 1 (scheduler removed) and 5 (API server down). There awesome-prometheus-alerts had a symptom.
- Both sets named outages 7 and 8 through alerts about the server that is down. No rule of either set, as we ran them, mentions a webhook. In both outages `KubernetesApiServerLatency` of awesome-prometheus-alerts also fired, within 3 minutes, about the requests that failed: making Pods in outage 7, and reading the custom resource in outage 8. It is on neither of our two lists, and it changes no verdict.

## The table

This is about alerts firing, not about messages arriving.
kind is not a real cluster, and this says nothing about managed ones.
Each outage was recorded at least twice, and each row names its recordings.
Neither rule set was changed: each is one pinned version, checked by its sha256.
The results are for machines with a normal disk, with one exception: one run of outage 6 comes from a slow machine and stays scored.
[What could be wrong here](#what-could-be-wrong-here) says more about slow machines.
The six outages of milestone 2 are 1, 2, 3, 6, 9 and 10.
Six outages are not a grade, and 18 are not one either.
The owner wrote no prediction for fault 3, or for any other.

Some things about our test that change what a rule can see:

- Fault 12 needs the app to move: kube-proxy is broken on one node, and then the app gets a new Pod with a new address.
- Fault 13 scales CoreDNS to zero. Its Deployment then asks for no Pods, so no Pod is missing from it.
- etcd may use 256 MiB here, not the 2 GiB it has by default, so that fault 4 can fill it.
- A small program asks for the custom resource every 15 seconds. Fault 8 breaks the server that translates that resource.

Where a set is silent, the table also says how many of its rules could not be judged, as above.

We sent this table to the authors of both rule sets on 2026-12-25 (22:30 UTC).
We sent the comparison to the author of BlindSpot on 2026-12-25 (22:30 UTC).
The table we sent had the same rows, without the last column, `predicted`.

| fault | rule set | recordings | verdict | alert | severity | minutes | any critical | compared | rules not judged | left out because of a quiet run | note | test bed | predicted |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 01 | awesome | 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d | symptom | KubernetesPodNotHealthy | critical | 17, 17 | 17, 17 | 1 | 35, 34 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 01 | stack-defaults | 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d | named it | KubeSchedulerDown | critical | 15, 15 | 15, 15 | 1 | 37 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 02 | awesome | 02-20261223T203813Z-b7dc | named it | PrometheusAllTargetsMissing | critical | 1 | 1 | 4 | 35 | 0 | another bed | bed of milestone 1 | not written (had seen an early result) |
| 02 | stack-defaults | 02-20261223T203813Z-b7dc | named it | TargetDown | warning | 10 | none | 4 | 38 | 0 | another bed | bed of milestone 1 | not written (had seen an early result) |
| 02 | awesome | 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab | named it | PrometheusAllTargetsMissing | critical | 1, 1 | 1, 1 | 4 | 35, 33 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 02 | stack-defaults | 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab | named it | TargetDown | warning | 10, 10 | none, none | 4 | 37 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 03 | awesome | 03-20261224T004238Z-48c5 | not scored | - | - | - | - | 4 | - | - | - | bed of milestone 2 | not written |
| 03 | stack-defaults | 03-20261224T004238Z-48c5 | not scored | - | - | - | - | 4 | - | - | - | bed of milestone 2 | not written |
| 03 | awesome | 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a | named it | PrometheusAllTargetsMissing | critical | 1, 1 | 1, 1 | 4 | 33, 35 | 0 | - | bed of milestone 2 | not written |
| 03 | stack-defaults | 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a | named it | TargetDown | warning | 10, 10 | none, none | 4 | 37 | 0 | - | bed of milestone 2 | not written |
| 04 | awesome | 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9 | named it | EtcdHighNumberOfFailedGrpcRequestsCritical | critical | 2, 3 | 2, 3 | 10 | 31, 32 | 0 | - | bed of milestone 3 | not written |
| 04 | stack-defaults | 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9 | named it | etcdHighNumberOfFailedGRPCRequests | critical | 6, 6 | 3, 4 | 10 | 31 | 0 | - | bed of milestone 3 | not written |
| 05 | awesome | 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c | symptom | PrometheusAllTargetsMissing | critical | 1, 1 | 0, 0 | 16, 15 | 30 | 0 | - | bed of milestone 3 | not written |
| 05 | stack-defaults | 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c | named it | KubeAPIDown | critical | 15, 15 | 15, 15 | 16, 15 | 31 | 0 | - | bed of milestone 3 | not written |
| 06 | awesome | 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad | named it | KubernetesPodCrashLooping | warning | 2, 2 | none, none | 5 | 34 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 06 | stack-defaults | 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad | named it | KubeAggregatedAPIDown | warning | 6, 6 | none, none | 5 | 37 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 06 | awesome | 06-20261224T020835Z-c0a8 | not scored | - | - | - | - | 5 | - | - | - | bed of milestone 2 | not written (had seen an early result) |
| 06 | stack-defaults | 06-20261224T020835Z-c0a8 | not scored | - | - | - | - | 5 | - | - | - | bed of milestone 2 | not written (had seen an early result) |
| 07 | awesome | 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c | named it | KubernetesPodCrashLooping | warning | 2, 2 | none, none | 4 | 32, 31 | 0 | - | bed of milestone 3 | not written |
| 07 | stack-defaults | 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c | named it | KubeDeploymentReplicasMismatch | warning | 15, 15 | none, none | 4 | 31 | 0 | - | bed of milestone 3 | not written |
| 08 | awesome | 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5 | named it | KubernetesPodCrashLooping | warning | 2, 2 | none, none | 4 | 31, 32 | 0 | - | bed of milestone 3 | not written |
| 08 | stack-defaults | 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5 | named it | KubeDeploymentReplicasMismatch | warning | 15, 15 | none, none | 4 | 31 | 0 | - | bed of milestone 3 | not written |
| 09 | awesome | 09-20261224T004034Z-353f | not scored | - | - | - | - | 1 | - | - | - | bed of milestone 2 | not written (had seen an early result) |
| 09 | stack-defaults | 09-20261224T004034Z-353f | not scored | - | - | - | - | 1 | - | - | - | bed of milestone 2 | not written (had seen an early result) |
| 09 | awesome | 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44 | silent (35 rules not judged), silent (33 rules not judged) | - | - | -, - | none, none | 0 | 35, 33 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 09 | stack-defaults | 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44 | silent (37 rules not judged) | - | - | -, - | none, none | 0 | 37 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 10 | awesome | 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28 | silent (35 rules not judged) | - | - | -, - | none, none | 0 | 35 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 10 | stack-defaults | 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28 | silent (37 rules not judged) | - | - | -, - | none, none | 0 | 37 | 0 | - | bed of milestone 2 | not written (had seen an early result) |
| 11 | awesome | 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5 | silent (32 rules not judged), silent (30 rules not judged) | - | - | -, - | none, none | 0 | 32, 30 | 0 | - | bed of milestone 3 | not written |
| 11 | stack-defaults | 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5 | silent (31 rules not judged) | - | - | -, - | none, none | 0 | 31 | 0 | - | bed of milestone 3 | not written |
| 12 | awesome | 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3 | named it | PrometheusTargetMissing | critical | 1, 1 | 1, 1 | 5, 6 | 32 | 0 | - | bed of milestone 3 | not written |
| 12 | stack-defaults | 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3 | named it | TargetDown | warning | 10, 10 | none, none | 5, 6 | 31 | 0 | - | bed of milestone 3 | not written |
| 13 | awesome | 13-20261224T141435Z-d331, 13-20261224T172240Z-913a | silent (32 rules not judged), silent (31 rules not judged) | - | - | -, - | none, none | 0 | 32, 31 | 0 | - | bed of milestone 3 | not written |
| 13 | stack-defaults | 13-20261224T141435Z-d331, 13-20261224T172240Z-913a | silent (31 rules not judged) | - | - | -, - | none, none | 0 | 31 | 0 | - | bed of milestone 3 | not written |
| 14 | awesome | 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f | symptom | KubernetesDeploymentReplicasMismatch | warning | 10, 10 | none, none | 3 | 32, 31 | 0 | - | bed of milestone 3 | not written |
| 14 | stack-defaults | 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f | symptom | KubeDeploymentReplicasMismatch | warning | 24, 24 | none, none | 3 | 31 | 0 | - | bed of milestone 3 | not written |
| 15 | awesome | 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8 | named it | KubernetesPersistentvolumeclaimPending | warning | 2, 2 | 15, 15 | 3 | 30, 32 | 0 | - | bed of milestone 3 | not written |
| 15 | stack-defaults | 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8 | symptom | KubeDeploymentReplicasMismatch | warning | 15, 15 | none, none | 3 | 31 | 0 | - | bed of milestone 3 | not written |
| 16 | awesome | 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999 | named it | KubernetesCronjobSuspended | warning | 0, 0 | none, none | 0 | 30, 32 | 0 | - | bed of milestone 3 | not written |
| 16 | stack-defaults | 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999 | silent (31 rules not judged) | - | - | -, - | none, none | 0 | 31 | 0 | - | bed of milestone 3 | not written |
| 17 | awesome | 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b | named it | PrometheusTargetMissing | critical | 1, 1 | 1, 1 | 27 | 31 | 0 | - | bed of milestone 3 | not written |
| 17 | stack-defaults | 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b | named it | TargetDown | warning | 10, 10 | none, none | 27 | 31 | 0 | - | bed of milestone 3 | not written |
| 18 | awesome | 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8 | named it | PrometheusAllTargetsMissing | critical | 1, 1 | 1, 1 | 1 | 32, 30 | 0 | - | bed of milestone 3 | not written |
| 18 | stack-defaults | 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8 | named it | TargetDown | warning | 10, 10 | none, none | 1 | 31 | 0 | - | bed of milestone 3 | not written |

[The whole table as the program wrote it](results-table.md) goes on with the quiet runs that were used or refused, and the rules that could not be judged.

### What the columns mean

- `fault`: the number of the outage.
- `rule set`: `stack-defaults` is the default rules of kube-prometheus-stack, `awesome` is the files of awesome-prometheus-alerts.
- `recordings`: the recordings that the row stands for. A cell with several values has them in this order.
- `verdict`: as above. `not scored` means that the machine was overloaded, by a limit set beforehand.
- `alert`, `severity`, `minutes`: of the alert that earned the verdict. Minutes count from the injection, whole and rounded down. They are those of the replay, also for the rules that ran live.
- `any critical`: minutes until the first new critical alert, whatever it is about.
- `compared`: firings matched between the live cluster and the replay, for the rules that ran live, without `Watchdog`.
- `rules not judged`: the rules of the set that could not be judged on that recording.
- `left out because of a quiet run`: alerts left out because they also fired with nothing broken. It is 0 in every scored row.
- `note`: `another bed` marks a row from a test bed older than the newest one of the same outage.
- `test bed`: the test cluster got new parts between milestones, and this says which one a row is from.
- `predicted`: nobody wrote a prediction. `(had seen an early result)` marks the outages of which the owner had seen an early result, in [the PRD](PRD.md#why-it-is-worth-doing).

## Why some outages were not named

"No rule" here means that we searched all rules of both sets as we ran them, and found none.
One rule of awesome-prometheus-alerts, `PrometheusTimeseriesCardinality`, counts the series of every metric.
It does not look at what they say, so we leave it out here.

Three words below come from Prometheus. `up` is a number it writes for each target it reads: 1 if the read worked, 0 if not.
A scrape config is the part of its settings that says which targets to read, and the `job` label of a series says which of them it comes from.

- **1, scheduler removed (symptom for awesome-prometheus-alerts).** Within a minute `up` had no series for the scheduler any more, so the set's rules that need `up == 0` had nothing to read. None of its rules has the scheduler in its name or query. `PrometheusTargetEmpty` had no reason to fire either. It fires when Prometheus finds no target at all for a scrape config, before it picks out the ones it wants. The chart's config for the scheduler looks through all of `kube-system`, where 35 others were left. What fired was about the CronJob's Job and its Pod, which never started.
- **5, API server down (symptom for awesome-prometheus-alerts).** `up` for the API server ended within a minute, and the set's two `absent(up{...})` rules are about Prometheus and Alertmanager. `PrometheusTargetEmpty` fired in the first minute about the API server's scrape config, but Prometheus itself reports the number that this rule reads. So the alert carries the `job` of Prometheus and matched neither list. `PrometheusAllTargetsMissing` fired for the scheduler, the controller manager, the kubelets and kube-state-metrics, which count as consequences.
- **9, namespace stuck on a finalizer (silent for both).** The recordings show the namespace as `Terminating` within a minute, and then to the end. No rule reads a `kube_namespace_` metric.
- **10, Service that selects no Pods (silent for both).** The endpoints of the Service were gone from the metrics within a minute. No rule reads a Service, endpoint or EndpointSlice metric of kube-state-metrics.
- **11, Service pointing at the wrong port (silent for both).** The endpoint port in the metrics changed from 8080 to 8081 within a minute. As for outage 10, no rule reads it.
- **13, CoreDNS scaled to zero (silent for both).** With no Pod there is nothing to scrape: `up` and CoreDNS's own metrics end within a minute, so rules on them have nothing to read. No rule asks with `absent` whether CoreDNS is there. `PrometheusTargetEmpty` of awesome-prometheus-alerts had no reason to fire, as in outage 1: the chart's config for CoreDNS looks through all of `kube-system` too, where 16 others were left. The Deployment asks for 0 copies and has 0, so the rules that compare the two see nothing missing.
- **14, quota used up (symptom for both).** The quota stood at 2 Pods used of 2. `KubeQuotaExceeded` and `KubernetesResourcequotaExceeded` need more than 100%. `KubeQuotaFullyUsed` of kube-prometheus-stack named the quota after 15 minutes, but with severity `info`, which we do not count. What counted were rules about the app having too few copies. If we counted `info`, one verdict would change: outage 14 would be `named it` for kube-prometheus-stack, after 15 minutes.
- **15, volume claim that never binds (symptom for kube-prometheus-stack).** The recordings show the claim as `Pending` within a minute. No rule of this set reads that metric. What the set did fire was about the app that waits for the disk.
- **16, CronJob suspended and forgotten (silent for kube-prometheus-stack).** The recordings show the CronJob as suspended within a minute. No rule of this set reads a `kube_cronjob_` metric.

## What could be wrong here

- **The lists of targets and consequences.** The owner did not check them personally. Two automated reviews that had seen no verdict checked them after the recordings. The only result in their folder was the alerts of one trial of outage 2, from the test data. They found none wrong, and would change something in outages 4, 5, 6, 13, 17 and 18 ([what they would change](milestones/3.md#targets-checked-once-more)). We scored again with all those changes. Of the 36 verdicts one changes: outage 5 for `awesome` would be `named it`, with `PrometheusTargetEmpty`. The table has the lists as they were before the recordings. In the scored recordings, only two alerts that were new matched neither list: `PrometheusTargetEmpty` in outage 5 and `KubernetesApiServerLatency` in outages 7 and 8, all of awesome-prometheus-alerts.
- **Slow machines.** In recording `06-20261224T034901Z-dcad`, 99% of etcd's commits took up to 0.246 s in the worst 5 minutes. The limit, set beforehand, is 0.25 s, so the recording counts.
  Later we added a second limit, 50 ms just before the injection. This run was at 107 ms, but it was made before that limit.
  In one of the four quiet runs of milestone 3's test bed, 99% of etcd's commits took up to 0.206 s in the worst 5 minutes.
- **Recordings that are not scored.** All are kept and listed.

  | recording | reason |
  |---|---|
  | `03-20261224T004238Z-48c5` | overloaded: etcd's commits took up to 0.31 s, limit 0.25 s |
  | `06-20261224T020835Z-c0a8` | overloaded: etcd's commits took up to 0.43 s, limit 0.25 s |
  | `09-20261224T004034Z-353f` | overloaded: etcd's commits took up to 0.40 s, limit 0.25 s |
  | `05-20261224T172229Z-f514` | stopped before the injection: etcd was slow, 192.5 ms, limit 50 ms |
  | `quiet-20261224T185239Z-25c2` | stopped before the injection: etcd was slow, 221.2 ms, limit 50 ms |
  | `quiet-20261224T021032Z-25fa` | not used as a quiet run, overloaded: etcd's commits took up to 0.30 s, limit 0.25 s |

  One more full quiet run of milestone 3, run 15, only tested its new test bed. It is in [runs.tsv](../recordings/runs.tsv).

- **Few quiet runs.** The test bed of milestone 3 has four runs with nothing broken. A rule that fires for nothing now and then can get through them.
- **What fired with nothing broken.** We count the 12 quiet runs that the scores use, from the moment the test bed was healthy to the end of the window. kube-prometheus-stack fired one alert there, `Watchdog`, which always fires. awesome-prometheus-alerts fired three: `PrometheusAlertmanagerE2eDeadManSwitch`, which always fires, `HostContextSwitchingHigh` (warning) in all 12 runs, and `HostDiskMayFillIn24Hours` (warning) in 2. `HostContextSwitchingHigh` compares with the last day, and our clusters are younger than that: it is one of the rules that could not be judged. None of these alerts counts in the table. Outside that count, `HostRebooted` (severity `info`) fired in one of these runs before the bed was healthy, and `EtcdHighCommitDurations` fired in the quiet run that was not used because the machine was overloaded.
- **The monitoring is that of one of the two sets.** Prometheus, its exporters, their labels and what is scraped are those of kube-prometheus-stack, with [few changes](../bed/values.yaml), none of them to labels or to what is scraped. awesome-prometheus-alerts was replayed over the same data. With other settings, some of its rules could see more or less.
- **One small cluster.** Three nodes, one version of each part: Kubernetes 1.37.0, kind 0.33.0, Prometheus 3.17.0, evaluating alert rules every 30 seconds, and scraping every 30 seconds too (cAdvisor every 10).
- **Not the newest rules.** Both sets are pinned. On 2027-01-01 the chart had a newer version, [97.3.1](https://github.com/prometheus-community/helm-charts/releases/tag/kube-prometheus-stack-97.3.1), and awesome-prometheus-alerts was [68 commits further](https://github.com/samber/awesome-prometheus-alerts/compare/2f8c4f3...afd1cf42), with changes in all five files that we use. We did not run the newer ones.
- **Sooner is not better by itself.** A rule with a short wait can also speak more often for nothing. We looked for that in 12 runs with nothing broken, which is not many. [alert-fatigue](https://github.com/The-DevOps-Daily/alert-fatigue) by DevOps Daily looked at noise in simulated weeks. In the three weeks it did not tune on, awesome-prometheus-alerts paged 40 times, 31 of them not for an incident, and kube-prometheus-stack never did. But counted by alerts that fired, kube-prometheus-stack was the noisier one: about 170 a week, against about 147.

## The authors

- 2026-12-25 (22:30 UTC): we sent the table to the authors of both rule sets, and the comparison with [BlindSpot](https://github.com/aymen-nasri/blindspot) to its author.
- We asked the authors of the rule sets whether we use their rules fairly.
- One of the three projects answered. We print an answer only if its author wants that, so it is not here. By 2027-01-01, 22:30 UTC, nobody had asked for more time or told us that a list of ours is unfair. This page was published after that.
- In outage 5, does the `config` label of `PrometheusTargetEmpty` tell which target is gone? We looked at the metric behind that alert, `prometheus_sd_discovered_targets`, in both recordings. 17 scrape configs have it. In the first minute the API server's fell from 1 to 0, and no other one did. Its `config` label has `apiserver` in it, and none of its other labels does.
- So here the label does tell it, because the chart named this scrape config after the API server. But we knew the results when we looked, and we change a list only [if an author says that it is unfair](milestones/3.md#targets-checked-once-more). So outage 5 stays `symptom` for awesome-prometheus-alerts. With `config` counted, it would be `named it`.
- Four CoreDNS rules of awesome-prometheus-alerts could not be judged on any scored recording. They read `coredns_forward_responses_total`, `coredns_forward_request_duration_seconds_bucket` and `coredns_forward_healthcheck_failures_total`, and nothing in the cluster offered these three. CoreDNS 1.11.0 and later has metrics named `coredns_proxy_...` in their place. We sent a fix, which was merged on 2026-12-28: [pull request 705](https://github.com/samber/awesome-prometheus-alerts/pull/705). The table still measures the version we pinned, which does not have that fix.

## Make it yourself

You need Go and no cluster. `make table` downloads about 490 MB of recordings, which unpack to about 1.2 GB.
[The README](../README.md#what-works-today) lists the other tools.

```sh
git clone https://github.com/abd-ulbasit/who-noticed
cd who-noticed
make table MILESTONE=3          # the table, in .runs/milestone-3/table.md
make compare                    # the comparison with BlindSpot, in .runs/milestone-3/blindspot/answer.json
make score RULES=../my-rules    # your own rules over the same outages, in .runs/score/table.md
```
