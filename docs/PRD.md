# Who Noticed? What we are building

Status: accepted by the owner on 2026-12-23. Being built, one milestone at a time.
Written 2026-12-23, and rewritten the same day after we found a project that had already done the first version of
this plan. Facts marked (spike) were measured that day; see [Evidence](#evidence).

## In one minute

People install a free set of alert rules on their Kubernetes cluster and assume that if something breaks, somebody
gets told. To find out whether that is true, you have to break a cluster and wait an hour or more. Then you change a rule
and wait again.

We will break a cluster in 18 ways, mostly in its own control parts, and **record** each outage. After that anybody
can test any set of alert rules against all of them in seconds, with no cluster.

**What exists at the end**
1. A public set of recorded Kubernetes outages.
2. `noticed`, one command that replays a rule file over them and says, for each outage: named it, showed only a symptom, misleading, or silent, and after how many minutes.
3. The first comparison made with it: two widely used free rule sets, side by side on the same outages.

## Why it is worth doing

We already have one recording, 18 MB for about an hour. Replaying two rule sets over it took 4 and 26 seconds (spike):

| What we broke | `kube-prometheus-stack` defaults | `awesome-prometheus-alerts` (8,291 stars) |
|---|---|---|
| Removed the scheduler | **Critical**, names it, about 16 min | Never names it. Critical about a Pod that cannot start, about 16 min |
| Made the scheduler crash in a loop | Warning, names it, about 10 min | **Critical**, names it, about 1 min |
| Broke an API extension | Warning, names it, about 5 min | Silent |
| Pointed a Service at no Pods | Silent for 44 min | Silent for 44 min |
| Left a namespace stuck on a finalizer | Silent for 44 min | Silent for 44 min |

Neither set is better. Each one is blind to something the other sees, and both are blind to the last two. Nobody
could tell that by counting rules: they have 159 and 152.

All five faults shared one cluster and overlapped in time, so this table is a reason to do the project, not a result.
Every row will be run again alone.

**Who it is for:** people who write or choose alert rules and have no outages to test them on.

## What exists already

This area is busier than it looks. The README must say so.

| Work | What it does | What is left for us |
|---|---|---|
| **[BlindSpot](https://github.com/aymen-nasri/blindspot)** (Nov 2026, v0.5.0) | The closest, and very good. Breaks a fresh cluster 235 times with 18 kinds of failure, proves users were hurt, and scores what was **delivered** by the default rules: 7 of 18 caught. Adds five tested rules | It scores the default rules, alone and with its own, by running clusters, and publishes results, not metrics. Testing another rule set means running everything again. The scheduler, etcd and `awesome-prometheus-alerts` are on its list but not done |
| [alert-fatigue](https://github.com/The-DevOps-Daily/alert-fatigue) by DevOps Daily (Dec 2026) | Compares the same two rule sets as we do, at the same versions, on four simulated weeks of a small cluster with a known answer. Counts which pages needed a human | Its incidents are simulated, and none is in the control plane. Its scripts make the metrics again, ours come from clusters that were broken |
| [kubernetes-alert-lab](https://github.com/ShanikaNishadhi/kubernetes-alert-lab) by Shanika Wickramasinghe (Dec 2026) | Breaks kind clusters in 11 ways, also the API server and etcd, and measures how long the default alerts take, with and without four rules of its own | It saves the times, not the metrics, so other rules cannot be run on them |
| [OpenShift's CI](https://storage.googleapis.com/storage/v1/b/test-platform-results-public/o?prefix=logs/periodic-ci-openshift-release-main-nightly-4.23-e2e-metal-ovn-two-node-fencing-recovery-1of3/2135681740692262912/artifacts/e2e-metal-ovn-two-node-fencing-recovery/gather-extra/artifacts/metrics/) | Publishes Prometheus data of test runs on full OpenShift clusters, among them runs that [break control plane parts on purpose](https://storage.googleapis.com/test-platform-results-public/logs/periodic-ci-openshift-release-main-nightly-4.23-e2e-metal-ovn-two-node-fencing-recovery-1of3/2135681740692262912/artifacts/e2e-metal-ovn-two-node-fencing-recovery/baremetalds-e2e-test/artifacts/junit/junit_e2e__20261223-120643.xml) | One dump covers a whole run of several tests, with no target or quiet run for a fault. We saw no comparison of rule sets made from them |
| [alert-backtest](https://github.com/gkoufie1/alert-backtest) | Records incidents to files and replays rules over them | Its sample incidents are made-up application errors |
| [alertreplay](https://github.com/filippo-agent/alertreplay), [another alertreplay](https://github.com/steved/alertreplay), [vmalert replay](https://victoriametrics.com/blog/rules-replay) | Replay rules over a server's past data | They need data. Our recordings can feed them too |
| [Aurora](https://www.aurorasre.ai/blog/alert-fatigue) | Two faults on kind. Already reported that no default rule reads Service or endpoint metrics | More faults, scored by fixed rules |
| [ITBench-Lite](https://huggingface.co/datasets/ibm-research/ITBench-Lite) (IBM) | 35 recorded incidents with alerts and metrics, for testing AI agents | Its metrics are exported per Pod, so rules about the control plane cannot be run on them |
| [Mutiny](https://arxiv.org/abs/2404.11169), [Validating Alerts](https://arxiv.org/abs/2510.23970), [SREGym](https://github.com/SREGym/SREGym) | Large fault experiments. None scores free rule sets on control plane outages | Ideas for faults |

So the parts exist. What we add is **shared recordings of one named fault each, with a proof of harm and quiet runs**,
and a fair comparison made from them. Two of our 18 faults repeat BlindSpot's on purpose, to check that we agree with it.

## Words with a fixed meaning

These are settled **before** any scored run. Changing one later means scoring every recording again, which takes minutes.
The details are in [specs/README.md](../specs/README.md), and every number in [specs/limits.yaml](../specs/limits.yaml).

- **Fault:** one change that breaks something. One fault per fresh cluster. Its file gives the exact command.
- **Took effect:** a check that shows the harm a user would see, not the setting we just changed. It must say "works" just before the injection. Right after the injection it is repeated until it says "broken", for at most the time in the fault file. At the end of the window it runs once more and must say "broken" again. All answers go into the recording with their times. If one of the three is missing, or "broken" is earlier than the injection, the run is not scored.
- **Target:** written in the fault file before the run, as exact label matches. For the scheduler: `{job="kube-scheduler"}`, or `{namespace="kube-system", pod=~"kube-scheduler-.*"}`, or `{alertname="KubeSchedulerDown"}`.
- **Consequences:** other things we expect to break because of it, written the same way.
- **New alert:** it was not pending or firing at injection, and in no quiet run was an alert with the same name, namespace and job firing, at any time from the healthy bed before the warm-up to the end of the window. Alerts of severity `info` or `none` are ignored. So are alerts about objects that the check itself created: their names start with `proof-`.
- **Quiet run:** the same run with no fault. Its checks must say "works" every time. It counts only for recordings of the same test bed, and only if it ran the same check. All that fit are used, at least three, and nobody picks. When the bed or a check changes, three new ones are recorded.
- **Window:** 75 minutes after injection.

**Verdict for each rule set on each outage.** A program decides it from alert labels. Nobody's opinion is involved.

| Verdict | Meaning |
|---|---|
| **Named it** | A new alert matches the target |
| **Symptom** | None matches the target, but one matches a consequence |
| **Misleading** | New alerts fired, but match neither |
| **Silent** | Nothing new fired in the window |
| **Cannot be judged** | Instead of silent: nothing new fired, but a rule that looks back a day or more fired on the target or a consequence |

Severity and minutes are those of the alert that earned the verdict. "Any critical alert" is a separate column. If a rule
needs a metric the recording does not have, or looks back over a day or more, `noticed` lists it as **cannot be
judged** instead of counting it as silent. A rule that needs a missing metric but fired anyway is judged like any other.
A metric that a program shows only once something has happened is not missing, if
[specs/limits.yaml](../specs/limits.yaml) lists it.
"Silent" is always shown with the number of rules that could not be judged. If a verdict would change when alerts that
were only pending in a quiet run also counted as known, the table marks it.

This is about alerts **firing**. Whether the message then reaches a person is a different question, and BlindSpot has
answered it well.

## The 18 faults

The list says what breaks, not what we expect, so a reader can predict first. The owner made no predictions
([decision 6](#decisions)).

| Area | Faults |
|---|---|
| Control plane (5) | 1 scheduler removed · 2 scheduler crash-looping · 3 controller manager crash-looping · 4 etcd out of space, so writes are refused · 5 API server down |
| API extensions (4) | 6 aggregated API down · 7 admission webhook down, so no Pod can be created **(also in BlindSpot)** · 8 CRD conversion webhook down, so its objects cannot be read · 9 namespace stuck on a finalizer |
| Quiet wiring (4) | 10 Service that selects no Pods · 11 Service pointing at the wrong port · 12 kube-proxy stopped on one node, then the app moves · 13 CoreDNS scaled to zero |
| Quiet workloads (3) | 14 quota used up, so replicas are missing · 15 volume claim that never binds · 16 CronJob suspended and forgotten |
| Nodes and monitoring (2) | 17 kubelet stopped on one node **(also in BlindSpot)** · 18 kube-state-metrics down |

**Not included:** full disks and clock drift, because kind nodes share one kernel; cloud load balancers.

## How it works

```
fresh cluster -> healthy -> inject -> prove -> wait 75 min -> prove again -> save recording -> delete cluster

recording + rule file -> replay -> alerts with times -> score -> one row of the table      (seconds, no cluster)
```

- **Test bed:** a kind cluster with three nodes: control plane, a worker that gets broken, and a node only for the monitoring, which is never broken. Prometheus is read through a port on that node, so it still answers when the API server is down. No rule, threshold or waiting time is changed. Every other change to the chart is listed in `bed/`, with a reason.
- **Recording:** a Prometheus snapshot and a manifest with versions, times and both proofs. Recordings are release downloads, not files in git.
- **Replay** runs Prometheus's own rule code over the recording, including the rule set's own recording rules. In the spike it gave the same alerts as the live cluster, within about 41 seconds.
- **Rule sets** are downloaded at a pinned version and checksum, never copied into this repository.

One Go program, `noticed`, with five commands: `record`, `replay`, `score`, `table`, `compare`. Files on disk, no database. `compare` says whether we [agree](../specs/README.md#do-we-agree-with-blindspot) with BlindSpot, so that code decides it and not a person who has seen both results.

## Milestones

Each one ends with something you can look at and a check that could have failed. The weeks assume 20 to 30 hours a week on
this project alone, and are a guess.

| | You can see | Done when | About |
|---|---|---|---|
| **0. Test bed** (setup, now) | `make up` gives a healthy cluster; `make facts` prints the rule counts | Counts match the numbers in this document | now |
| **1. One outage, end to end** | Fault 2 recorded, and both rule sets scored on it. Three quiet runs recorded | At least one alert is compared, and live and replayed alerts are the same set, within 60 seconds. Skipping the injection is rejected. Hand-written expected scores come out right, including one with a wrong target | weeks 1 to 2 |
| **2. First public table** | Six outages (1, 2, 3, 6, 9, 10), two rule sets | Each fault is recorded twice. If the two disagree, a third is made and all three are shown | week 3 |
| **3. All 18** | The full table and all recordings | On faults 7 and 17 we [agree](../specs/README.md#do-we-agree-with-blindspot) with BlindSpot, or can say why not. A stranger can score their own rule file by following the README | weeks 4 to 5 |
| **4. The missing alerts** (optional) | Rules for outages that **both** sets missed, offered to both projects | See below | week 6 |

**How milestone 4 avoids fooling us.** Rules written after seeing an outage will always catch it. So before any rule is
written, a separate session picks six new outages, tries them, and publishes only a checksum of its list. The rules are
finished and tagged. Then the list is opened, the six are recorded in public, and every run that passes its checks is
scored, including false alarms on new quiet runs. The rule "No quiet repeats" below holds here too, with the addition
of [decision 5](#decisions), and a program applies it. The result is published even if it is bad. It is still a
home-made test, and the README says so.

## How we know it is right

This is a measuring project, so the risk is a wrong measurement, not a crash. There is **no formal model here**. The
questions are "did it fire" and "when", and running it answers them better than a proof would. What we use instead:

- **Two routes to the same answer:** live and replayed alerts must agree on every run.
- **Mistakes on purpose:** a fault that is not injected, a wrong target, and a shifted injection time must each be caught. A clock that is wrong by more than 15 seconds is caught. A smaller error is not, so the table shows whole minutes, rounded down.
- **Someone else's numbers:** two faults are shared with BlindSpot.
- **No quiet repeats:** a run is repeated only if the machine was overloaded, by a limit written down beforehand, and decided without looking at the alerts. In milestone 4 also if it left nothing, or was refused with no reason about the outage itself ([decision 5](#decisions)). Discarded runs are kept and listed.

## Your part and Claude's part

Claude writes all the code. You own what it measures and whether to believe it.

| You | Claude |
|---|---|
| Decide what is built and what is not | Builds the recorder, the replay and the scorer |
| Decide whether a letter to other people is sent | Writes fault files and the proofs. Fresh sessions that have seen no verdict check each target and its consequences ([decision 6](#decisions)) |
| If you like, explain each surprise in your own words in [the notebook](NOTEBOOK.md) | Shows the query, the raw data and the rule behind each verdict |
| If you like, find the planted mistake: once per milestone, a separate session hides one error | Reveals it after your answer |

**What you will learn:** what each part of the control plane does when it fails, how Prometheus decides that an alert
fires, what kube-state-metrics can and cannot see, and how to write a rule that names a cause.

## Not doing

Delivery of alerts, dashboards, logs, traces, AI diagnosis, application alerts, cloud clusters, a website with a
database, or paid monitoring products.

## Risks and when to stop

| Risk | What we do |
|---|---|
| Someone publishes the same thing first. BlindSpot could add recordings any week | Check again before milestone 2. If it happens, offer our recordings to them and stop |
| The comparison is dull | If both sets get the same verdict on all six outages of milestone 2, publish the recordings and stop |
| A comparison can be unfair: a rule set may expect other labels or exporters | Use each set as shipped, list every rule that cannot be judged, and send its authors the table before it is public |
| A young cluster can fool rules that look back a day. In the spike, one such rule in the second set fired while nothing was wrong | Those rules are "cannot be judged" |
| Time: 18 faults twice plus three quiet runs in each of milestones 1 to 3, at about 95 minutes each, is about 71 hours | Run side by side on GitHub's free runners for public repositories |
| kind is not a real cluster | Say so beside the table. No claim about managed clusters |

## Decisions

Taken by the owner on 2026-12-23.

1. **The narrower project goes ahead,** although BlindSpot already did much of the first plan. The stop rules above still apply.
2. **The repository is public from the start,** so that outages can be recorded side by side on GitHub's free runners.
3. **The 18 faults stay as listed.** One can still be swapped before its first scored run.

Taken by the owner on 2026-12-25.

4. **In milestone 4 the six new outages are recorded after the rules are finished.** Before, this page had them recorded
   before any rule was written. They are still picked, and sealed with a checksum, before any rule is written.
   - *Why:* while the rules are written there is no recording that anybody could look at. So no recording has to be
     hidden in this public repository. The list itself stays outside it until it is opened.
   - *Drawbacks:* our rules are known when the six are recorded, so a recording that looks bad for them could be thrown
     away and made again. Against that, a program decides on repeats, by the rule "No quiet repeats" above, and every
     run on GitHub is listed. Also, the owner cannot approve the targets of the six beforehand. The owner can still
     predict them, after the list is opened and before the first run on GitHub.

Taken by the owner on 2026-12-26.

5. **In milestone 4 a run that left no usable recording is made again.** That is a run that left nothing,
   whatever the cause, or one that the recorder refused with no reason about the outage itself, such as for wrong
   clocks. Before, such a run was not made again, and counted as one of the two of its outage.
   - *Why:* otherwise one breakdown at GitHub can leave an outage with too few recordings to be scored.
   - *How:* a program decides it. It looks at no alert after the injection and at none of our rules. But a bed with an
     alert other than Watchdog before the injection is not healthy, and such a run can end with nothing. The page with
     the results names each such run with its reason. [The judge](../specs/README.md#another-run) says how many there
     can be.
   - *Drawbacks:* this loosens the rule "No quiet repeats". If a run failed while the recorder was running and left
     nothing, a program cannot tell why. GitHub may have broken it, our recorder or test bed may have failed, or the
     outage itself may have stopped the recorder. So an outage that often stops the recorder gets more tries, and a run
     that gets through is scored. Somebody may also cancel a run to get another one. GitHub shows that a run was
     cancelled, and a note on its job may name who did it. Against that, the judge limits these repeats, and the page
     names each. Our rules are tried on a recording only afterwards, so a run that left nothing has shown nothing of
     them. A refused run does leave a recording, and our rules could be tried on it. But the recorder writes its reasons
     during the run, before anybody can do that, and our rules are not in the cluster it records. A run that left a good
     recording is not made again for this reason.

6. **The owner makes no predictions, and does not check the targets and consequences personally.** Before, this page
   asked the owner to predict each outage before its first run, and to approve each fault file.
   - *What this changes:* nothing waits for either any more. The tables say "not written", and nobody else fills the
     predictions in. For the 18, Claude has seen the results, so what it wrote now would not be a prediction. The
     planted mistakes and the notebook stay, for whoever wants them, and hold nothing up. This also ends what decision 4
     says about predicting the six.
   - *The order of events:* no prediction was ever written, and all 18 outages were recorded before this decision. The
     six of milestone 4 were not recorded by then. So the owner could still have predicted them, and chose not to.
   - *Why:* no verdict depends on a prediction. It was an exercise.
   - *Drawback:* no person has checked whether the targets and consequences are fair, and a wrong one can make a wrong
     verdict. Against that, fresh Claude sessions that have seen no verdict check each target and its consequences once
     more, and what they find is published. They can share the mistakes of the session that wrote these. The authors of
     the rule sets can object. The pages with the results say that the owner did not check the targets or the
     consequences.

## Evidence

The raw files are in [evidence/](evidence/README.md).

Measured on 2026-12-23 on an M1 Pro: kind 0.33.0, Kubernetes 1.37.0, chart `kube-prometheus-stack` 96.9.4, Prometheus
3.17.0, and `awesome-prometheus-alerts` at commit `2f8c4f3` (its Kubernetes, etcd, host, Prometheus and CoreDNS files).

- **The table** comes from one recording with one run per fault. Three faults were injected together at 07:34:41, the scheduler was removed at 07:43:00 and set crash-looping at 08:02:47 while they were still active. The recording ends at 08:19. Times are from the replay, which looks every 30 seconds.
- **Live times** for the default rules on the same cluster: 16 min 11 s, 10 min 33 s, and 5 min 40 s.
- **The default rules:** 159 alert rules with 140 different names: 41 critical, 109 warning, 7 info, 2 with severity `none`. 156 wait one hour or less. None reads Service, EndpointSlice or namespace metrics.
- **The cluster** needed at most about 2.9 GiB of memory with three nodes. In 19 healthy minutes only the always-on `Watchdog` fired.
