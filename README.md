# Who Noticed?

Break a small Kubernetes cluster on purpose and record each outage. Then replay an alert rule file over the
recordings, and say for each outage whether an alert named the thing that broke, showed only a symptom,
misled, or stayed silent, and after how many minutes.

**Status: milestones 1, 2 and 3 are done.** All 18 outages are recorded, released and scored with both rule sets, and
[the results](docs/results.md) are published. You can score your own rule file over the same recordings. How each
milestone was closed: [1](docs/milestones/1.md#how-it-was-closed), [2](docs/milestones/2.md#how-it-was-closed),
[3](docs/milestones/3.md#how-it-was-closed). Milestone 4, rules of our own for outages that both sets
missed, is being built. The plan is in [docs/PRD.md](docs/PRD.md); its
[early observations](docs/PRD.md#why-it-is-worth-doing) are marked there as not a result.

All code in this repository is written and reviewed by Claude, an AI model. The owner decides what is built.

## If you want to predict first

[predictions.csv](predictions.csv) has a line for each outage and rule set, for what the alerts will say about it. Nobody
filled it in: on 2026-12-26, after all 18 outages were recorded, the owner decided to make no predictions
([decision 6](docs/PRD.md#decisions)). The tables say "not written". If you want to predict, write yours down before you
open any of these:

- [The results page](docs/results.md), [its whole table](docs/results-table.md), the sections [The result](#the-result)
  and [Check milestones 2 and 3](#check-milestones-2-and-3) below, and the pages of
  [milestone 2](docs/milestones/2.md) and [milestone 3](docs/milestones/3.md).
- The releases of this repository, the downloads of a run of the workflow `record`, and what `make table`,
  `make score` and `make compare` write. They hold what Prometheus recorded, also in short trials. From run 11 on, the
  name of a run says which faults it has.
- Runs 7 to 13 of the workflow `bed`. They were experiments with faults of milestones 1 and 2. Most of their logs name
  alerts, and their downloads hold the same kind of data.
- [The PRD](docs/PRD.md) and the pages under [Earlier work](#earlier-work). They say what others saw or expect in some of
  these outages. For faults 7 and 17 that is above all [BlindSpot](docs/milestones/3.md#do-we-agree-with-blindspot).

## The result

This section gives the answers. If you want to predict first, stop here: the section above says what not to open.
We broke small clusters in 18 ways and replayed the default rules of kube-prometheus-stack and five files of awesome-prometheus-alerts over the recordings.
Both were silent on a namespace stuck on a finalizer, a Service that selects no Pods, a Service pointing at the wrong port, and CoreDNS scaled to zero. In those recordings 31 to 37 rules of kube-prometheus-stack and 30 to 35 of awesome-prometheus-alerts could not be judged.
Each set also named outages that the other did not.
[The results page](docs/results.md) has the table, the reasons, and what could be wrong.

## What works today

### Score your own rules

This replays your alert rules over the recorded outages and says for each outage what they noticed. It needs no
cluster and no Docker.

**You need** macOS on Apple silicon or Linux on x86-64, `bash`, `git`, `make`, `curl`, `tar`, `diff`, `shasum`,
[Go](https://go.dev/dl/) 1.21 or later (it gets the version in [go.mod](go.mod) by itself), and your rules:
[Prometheus rule files](https://prometheus.io/docs/prometheus/latest/configuration/alerting_rules/)
in one folder. Their names end in `.yaml`, so rename `.yml` files. A `PrometheusRule` object of Kubernetes is not a rule
file: put what is under its `spec:` into one. Nothing else in the folder is read, subfolders neither, and the command
says which files it reads.

Your rules see no recording rule but those in your folder, also none that comes with `kube-prometheus-stack`. If your
rules read recording rules, put the files that define them into the folder. After a run, those of the stack are in
`.tools/rulesets/stack-defaults/`, in files without alerts. An alert that reads one you left out is listed below the
table as `nothing offered NAME`.

```sh
git clone https://github.com/abd-ulbasit/who-noticed
cd who-noticed
make score RULES=../my-rules                  # every recorded fault
make score RULES=../my-rules FAULTS="02 10"   # some faults only: the ids are the file names in specs/faults
```

`RULES` is your folder, as a full path or as seen from the clone: `../my-rules` lies next to it. It may not be inside
`.runs/` or `.tools/`. The command downloads the recordings, and pinned versions of `helm`, `yq` and
`kube-prometheus-stack` into `.tools/`. It replays each recording with your rules and with the defaults of
`kube-prometheus-stack` (those ran live, so their replay checks the recording), and scores yours. The table is in
`.runs/score/table.md`, where your rules are the set `yours`. **Each run first deletes the table of the run before,** so
copy one that you want to keep.

**Time and size.** Measured on 2026-12-25 on an Apple M1 Pro (8 cores, busy with other work), in fresh clones.
All 18 faults took 7 min 52 s once and 11 min 59 s another time, and downloaded 491 MB of recordings. Unpacked, they are
most of the 1.3 GB that the clone held afterwards. A second run, which downloads no recordings, took 3 min 36 s. Another
such run on the same busy machine took 7 min 20 s. Go had been used for this project on that machine before. On a
machine where it has not, the first run also downloads and builds Go's modules. That takes longer and needs more room.
`FAULTS="02 10"` downloads 126 MB. The command prints a line for each recording that it downloads, replays and scores.

**The table** comes first in the file, with one row for each fault and test bed. A fault gets more rows if its recordings
[disagree](specs/README.md#when-two-recordings-disagree), and a recording that is not scored has a row of its own.
`recordings` has the ids of those that the row stands for. The `verdict` is one of:

- `named it`: a new alert matches the target in the [fault file](specs/faults).
- `symptom`: none matches the target, but one matches a consequence.
- `misleading`: new alerts fired, and none matches either.
- `silent`: nothing new fired.
- `cannot be judged`: nothing new fired, but a rule that cannot be judged matched the target or a consequence.
- `not scored`: the recording [did not pass a check](specs/README.md#when-a-run-is-not-scored), for example because the
  machine was overloaded. It says nothing about your rules. The reason is below the table.

A match is by the labels of an alert, not by what its name says. An alert without the labels of the target does not
name it. Some targets have the name of an alert of the two compared rule sets, which your rule may not use.

`alert`, `severity` and `minutes` are of the alert that earned the verdict, counted from the injection. `any critical`
is the minutes to your first new critical alert. An alert is not new if it was pending or firing at the injection, or
also fires with nothing broken. Alerts of severity `info` or `none` are ignored. `rules not judged` counts your rules
that need a metric that the recording does not have, or look back a day or more. They are listed below the table with
the reason, so look there for a misspelled metric name, or for a recording rule that is not in your folder. `compared`
is about the default rules, not yours. `left out because of a quiet run` is the number of your alerts that fired after
the injection and were left aside because they also fired in a quiet run, a recording with nothing broken. `note` says
if recordings disagree, or if a row is from an older version of the test bed.

**Below the table** the file first has a section for each recording that needs more words than its row: why it is not
scored, the new alerts of a `misleading` verdict, what a `*` behind a verdict means, or a match by a rule that cannot be
judged. Then it has a section "Quiet runs on test bed ..." for each version of the test bed, named by its checksum. The
section says for each quiet run whether it was used, and why not if it was refused. The last section lists your rules
that cannot be judged. [The exact rules](specs/README.md) say the rest. `.runs/score/runs/ID/yours.json` has every alert
of your rules on recording `ID`, and notes beside each rule, such as a selector that matches no series.

**A mistake stops the run, and there is no table,** also not the one of the run before. Some mistakes in `RULES` or
`FAULTS`, such as a `.yml` file or an unknown fault id, are found before any download: a line starts with `FAIL:` and
says what to change. For a mistake inside a rule file, the message names your file, and the line of a misspelled field
or the group and rule of a query that cannot be read. A query that fails while it runs is named as `file/group/number`,
counted from 0. The line after it starts with `FAILED:` and names the step that stopped, with a log that says the same.
You do not need it to mend your file.

The results are for [this test bed](#the-test-bed) alone: a small kind cluster with its own labels, and one run or a
few of each fault.

### The table of the two rule sets, and the other commands

`make table` goes from the released recordings to the table. It gets both rule sets, builds `noticed`, gets every
recording that [recordings/index.tsv](recordings/index.tsv) accepts, replays each with both sets, scores each run of a
fault and writes the table to `.runs/table.md`. It prints no verdict and no name of an alert. What `noticed` says goes
into logs in `.runs/`. A second run does not download the recordings again, but it replays and scores again. It first
deletes every score file in `.runs/`, also those you made, so that the table holds only what it has just scored.
The table of all 18 outages, as it was published, is in [docs/results.md](docs/results.md#the-table).

`make table` downloads all 53 accepted recordings, 491 MB by [the index](recordings/index.tsv). Unpacked, they take
about 1.2 GB. In a fresh clone on an Apple M1 Pro (8 cores, busy with other work), `make table MILESTONE=3`, which takes
the same recordings, took 14 min 47 s on 2026-12-26. Go had been used for this project on that machine before. Where it
has not, Go's modules, toolchain and build cache come on top.

Each row of the table names its test bed, and each written prediction says whether it was written before the first
recording of its outage. The date of a prediction is when its line of [predictions.csv](predictions.csv) came to
`origin/main`, by the committer's time. [recordings/first.tsv](recordings/first.tsv) has the start of the earliest
recording of each outage that anybody could download, trials too, and the workflow and number of its run. So
`make table` needs a git clone with its whole history, and stops if `predictions.csv` is not the one on `origin/main`.

`make table MILESTONE=N` does the same for one milestone.
[recordings/milestones.tsv](recordings/milestones.tsv) says which test bed, by the sha256 of its files, belongs to
which milestone. It takes the runs of the beds of milestones 1 to N, so a later bed does not change the table. It
writes `table.md` and `table.tsv` into `.runs/milestone-N/`, with `recordings/`, `runs/` and `index.tsv`, the lines of
the index for those beds. A recording that is unpacked already is linked, not downloaded again. All else in
`recordings/` there is removed. `make table` without a milestone does not look into these folders. A bed of the index
that is in no milestone, or a bed in two milestones, stops it. So does a milestone with no accepted run of a fault of
its own.

`noticed`, the one program, has five commands: `record`, `replay`, `score`, `table` and `compare`. All five are built.
`noticed compare` writes to a file whether [we agree with BlindSpot](specs/README.md#do-we-agree-with-blindspot) on
faults 7 and 17, and shows no result on the screen. If you want to predict 7 and 17, do so before you open that file.
`make compare`, after `make table MILESTONE=3`, replays and scores what that needs, writes the file to
`.runs/milestone-3/blindspot/answer.json` and keeps BlindSpot's files, which show its results, in `.tools/blindspot/`.

`noticed replay -recording ID -set NAME -rules DIR` runs the `*.yaml` rule files of `DIR` over the recording unpacked
in `.recordings/ID`. It writes `.runs/ID/NAME.json`: the alerts, the rules that cannot be judged, how busy the machine
was and, for the rule set that ran live, whether replayed and live alerts agree. It gives no verdict. `NAME` is a file
name, without a path, that does not end in `.score`. Status 0 means that the file is written, also when live and replay
do not agree. Status 2 means that it is not, with the reason. With `-strict`, a rule that fails in any evaluation is
such a reason.

`noticed score -recording ID -set NAME` gives the verdict of one rule set on one recording and writes it to
`.runs/ID/NAME.score.json`. First replay the run and every quiet run in `.recordings/`, with `NAME` and with the set
that ran live (`stack-defaults`, or `-live`). All those quiet runs are used or refused with a reason. None can be
picked, and an accepted quiet run of the same test bed in [recordings/index.tsv](recordings/index.tsv) has to be there.
`-recordings`, `-runs`, `-index`, `-fault` and `-out` name other places. Status 0 means that the file is written, also
when the run is not scored: the file says why. Status 2 means that it is not, with the reason. A run that stopped
early, for example because the fault never took effect, is such a case: it cannot be replayed, so it gets no score
file and no row in the table. A released one is listed with its reason in
[recordings/index.tsv](recordings/index.tsv). A quiet run is not scored: status 2.

`noticed table` puts every score file, `.runs/ID/NAME.score.json`, into one Markdown table with notes below it, or
with `-tsv` into tab-separated lines. `-runs DIR` reads another folder. The recordings of a fault on one test bed share
a row if they agree, and get a row each if they [disagree](specs/README.md#when-two-recordings-disagree). With
`-beds recordings/milestones.tsv`, a column names the test bed of each row. With `-predictions predictions.csv`, the
last column has the owner's predictions. It works only together with `-first recordings/first.tsv` and `-written FILE`,
the times that `recordings/table.sh` asks git for. `make table` adds both columns.

`noticed record` does one run on the test bed: it checks that a user's action works, breaks the cluster, checks that
the action now fails, waits, and saves what Prometheus recorded as an archive in `.recordings/`. Status 0 means that
the run may be scored, or that a trial (`-trial`, short, never scored) has nothing else against it. Status 1 means
that there is a recording that may not be scored, with the reasons beside it. Status 2 means that there is none.
A full run on a machine where etcd is slow just before the injection breaks nothing and ends with status 1
([why](specs/README.md#when-a-run-is-not-scored)).

<a id="the-test-bed"></a>The test bed is a three-node kind cluster. It runs `kube-prometheus-stack` and
[metrics-server](https://github.com/kubernetes-sigs/metrics-server), both at pinned versions. A CronJob starts a
short Pod every 2 minutes. There is also a small web app with a client, a second Service to the same Pod, and a
namespace that cannot be deleted. For the faults of milestone 3 it also runs two webhooks, a custom resource with a
program that reads it, and an app with a quota and a disk. etcd may use 256 MiB here, not the 2 GiB it has by
default. One node is only for the monitoring, and Prometheus is read through a port on it, `127.0.0.1:30090`. Its
admin API is on, so that a snapshot of its data can be made.

You need macOS on Apple silicon or Linux on x86-64, `bash`, `git`, `make`, `curl`, `tar`, `diff` and `shasum`, and for
the test bed a running Docker and `openssl`, which makes the certificate of the webhooks. `make table` needs neither
Docker nor `openssl`. It needs [Go](https://go.dev/dl/), and so does
`make check`, which on Linux also needs a C compiler for the race detector. Go 1.21 or later will do: if
[go.mod](go.mod) names a newer version, Go [downloads it itself](https://go.dev/doc/toolchain), unless `GOTOOLCHAIN`
says otherwise. Other tools are downloaded into `.tools/` at pinned versions and checked by sha256.

| Command | What it does |
|---|---|
| `make help` | Lists the targets |
| `make check` | Shell lint, text check, the health check on made-up answers, rule counts, both rule sets, the scripts of the recordings, of `make table` and of `make score`, and Go format, vet, tests, coverage, fuzzing and mutants. No cluster |
| `make fuzz` | Runs every Go fuzz target for 5 seconds |
| `make mutate` | Changes one thing at a time in the packages that decide a verdict. A test must fail, or [the list](scripts/mutants-allowed.txt) says why none can |
| `make facts` | Compares the rule counts and a digest of the rules in the chart with [bed/facts.txt](bed/facts.txt) |
| `make rulesets` | Gets both rule sets into `.tools/rulesets/`, and checks them against [specs/rulesets.tsv](specs/rulesets.tsv) |
| `make table` | Goes from the released recordings to the table in `.runs/table.md`. No cluster |
| `make score RULES=folder` | Scores your own rule files over the recorded outages, into `.runs/score/table.md`. No cluster |
| `make table MILESTONE=1` | The same for the recordings of one milestone, in `.runs/milestone-1/` |
| `make up` | Creates the cluster and waits until [bed/healthy.sh](bed/healthy.sh) finds nothing wrong: nodes and Pods ready, targets up, API extensions available, the CronJob has succeeded, and no alert but `Watchdog` is pending or firing |
| `make facts-live` | The same, and compares each rule in the running Prometheus with the chart's |
| `make record FAULT=02` | Creates the cluster, records fault 2 (or `quiet`) in a full run of about an hour and a half, and deletes the cluster |
| `make down` | Deletes the cluster |

**On GitHub.** [The record workflow](.github/workflows/record.yml), started by hand, records each run of a list on a
fresh runner of its own, side by side. `gh workflow run record.yml -f 'faults=["02","quiet"]'` makes short trials.
With `-f trial=false -f publish=true`, on `main`, it makes full runs and releases them. Asking to publish a trial, or
from another branch, fails at once. The last job prints a line for each run for
[recordings/index.tsv](recordings/index.tsv), and `recordings/get.sh ID` downloads a run listed there, checks its sha256
and unpacks it into `.recordings/ID`, or into another folder that you name after the id.
No recording is repeated in place: the job that records refuses a second attempt, so start a new run. From milestone 3
on, [recordings/runs.tsv](recordings/runs.tsv) lists each attempt of each run, trials too.

The kubeconfig is written to `.kube/config` inside this folder. A failed or interrupted `make up` deletes the cluster.
What the deletion printed is in `.tools/down.log`.

The two rule sets to be compared are the defaults of
[kube-prometheus-stack](https://github.com/prometheus-community/helm-charts/tree/main/charts/kube-prometheus-stack)
and the Kubernetes, etcd, host, Prometheus and CoreDNS rules of
[awesome-prometheus-alerts](https://github.com/samber/awesome-prometheus-alerts). They are downloaded, not copied
into this repository.

## Check milestone 1

Run `make table`, then `scripts/close-milestone-1.sh 02-20261223T203813Z-b7dc`, the id of the run of fault 2 in
[recordings/index.tsv](recordings/index.tsv). The script prints `OK` or `FAIL` for each point of "Done when" of
[milestone 1](docs/PRD.md#milestones), and no result. All is well when the last line is
`OK: milestone 1 may be closed` and the exit status is 0.

One point is weaker than it looks. The script skips no injection itself: it reads
[a kept file](recordings/skipped-injection/README.md) from an earlier trial. With Go and a running Docker, you can skip
one on a cluster of your own:

```sh
go build -o .tools/bin/noticed ./cmd/noticed
make up
.tools/bin/noticed record -trial -skip-injection -fault specs/faults/02.yaml
make down
```

The `record` command should end with status 1 and print the archive it made, `.recordings/ID.tar.gz`. Give the script
the file beside it: `SKIPPED=.recordings/ID.json scripts/close-milestone-1.sh 02-20261223T203813Z-b7dc`.

## Check milestones 2 and 3

This repeats what was published, without a cluster. Milestone 2 has six outages and milestone 3 all 18:

```sh
make table MILESTONE=2
scripts/close-milestone-2.sh -published docs/results.md

make table MILESTONE=3
make compare
scripts/close-milestone-3.sh -published docs/results.md
```

The script of milestone 3 is for the repository as it was when that milestone was closed. When milestone 4 adds fault
files, runs and releases, some of its points will say `FAIL`
([why](docs/milestones/3.md#how-it-was-closed)). The tables can still be made and compared.

Each script prints `OK` or `FAIL` for each point of "Done when" of [its milestone](docs/PRD.md#milestones), and no
result. It also holds the published page against the table that you just made, and the script of milestone 3 the
[whole table](docs/results-table.md) too, byte for byte. All is well when no line begins with `FAIL` and the exit status
is 0. For milestone 2 the last line is then `GO ON`. `STOP` there would mean that both rule sets got the same verdict on
all six outages. For milestone 3 it is `Not looked at: the stranger's table`, because the command above compares none.
With `-stranger`, as below, it is one more `OK`.

The scripts ask GitHub's public API which recordings are released, and the one of milestone 3 also which runs there were.
That is 2 requests for milestone 2 and 4 for milestone 3. Without a token, GitHub allows
[60 an hour](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api).

To see whether your machine scores a rule file as another one does, run `make score` with the same rules on both, over
every outage, so without `FAULTS`. Then give the script of milestone 3 both tables. They must be equal:

```sh
make score RULES=../my-rules
scripts/close-milestone-3.sh -published docs/results.md -stranger ../their-table.md .runs/score/table.md
```

On GitHub's Ubuntu machines with 4 cores, `make table` took 20 minutes for milestone 2 and 44 minutes for milestone 3,
`make compare` under 3 minutes and `make score` 10 minutes ([jobs 1 and 2 of this run](https://github.com/abd-ulbasit/who-noticed/actions/runs/53232402285)).
Another time, `make table MILESTONE=3` took 27 minutes ([this run](https://github.com/abd-ulbasit/who-noticed/actions/runs/53226357338)).

## Earlier work

Others got to parts of this before us.

- [BlindSpot](https://github.com/aymen-nasri/blindspot): the closest work, and very good. It breaks fresh clusters and
  scores what the default rules deliver, alone and with five tested rules of its own. We look only at alerts firing. It
  publishes results, not metrics, so testing another rule set means running everything again. Its
  [README](https://github.com/aymen-nasri/blindspot#build-status) plans awesome-prometheus-alerts, etcd and the
  scheduler. We share recordings that others can replay.
- [alert-fatigue](https://github.com/The-DevOps-Daily/alert-fatigue) by DevOps Daily ([post](https://devops-daily.com/posts/alert-fatigue-measured)): compares
  the same two rule sets as we do, on four simulated weeks of a small cluster, and counts which pages needed a human.
  Its incidents are a bad release, a failing payment service and a full disk, and its scripts make the metrics again
  from a seed. It pins the same versions as we do, and uses three files of awesome-prometheus-alerts, where we use five.
  We break kind clusters and share the recordings.
- [kubernetes-alert-lab](https://github.com/ShanikaNishadhi/kubernetes-alert-lab) by Shanika Wickramasinghe: breaks kind
  clusters in 11 ways, also the API server and etcd, and measures how long the default alerts take, with and without four rules of its own.
  Its [post](https://dev.to/shanikanishadhi/would-your-kubernetes-alerts-notice-if-your-app-went-down-4icf) has the
  results for eight of the 11. It saves the times, not the metrics.
- OpenShift's CI: free [Prometheus data of test runs](https://storage.googleapis.com/storage/v1/b/test-platform-results-public/o?prefix=logs/periodic-ci-openshift-release-main-nightly-4.23-e2e-metal-ovn-two-node-fencing-recovery-1of3/2135681740692262912/artifacts/e2e-metal-ovn-two-node-fencing-recovery/gather-extra/artifacts/metrics/)
  on full OpenShift clusters, also from a run that [crashed an etcd process on purpose](https://storage.googleapis.com/test-platform-results-public/logs/periodic-ci-openshift-release-main-nightly-4.23-e2e-metal-ovn-two-node-fencing-recovery-1of3/2135681740692262912/artifacts/e2e-metal-ovn-two-node-fencing-recovery/baremetalds-e2e-test/artifacts/junit/junit_e2e__20261223-120643.xml).
  One dump covers several tests. Each of our scored recordings has one named fault, with a proof of harm. We also share
  quiet runs, with no fault.
- [alert-backtest](https://github.com/gkoufie1/alert-backtest): records incidents to files and replays rules over them.
- [ITBench-Lite](https://huggingface.co/datasets/ibm-research/ITBench-Lite) (IBM): recorded incidents with alerts and
  metrics, for testing AI agents.
- alertreplay ([1](https://github.com/filippo-agent/alertreplay), [2](https://github.com/steved/alertreplay)) and
  [vmalert replay](https://victoriametrics.com/blog/rules-replay): replay rules over past data.
- [Aurora: alert fatigue](https://www.aurorasre.ai/blog/alert-fatigue): two faults on kind.
- [Mutiny](https://arxiv.org/abs/2404.11169), [Validating Alerts](https://arxiv.org/abs/2510.23970) and
  [SREGym](https://github.com/SREGym/SREGym): large fault experiments.

## Licence

[Apache-2.0](LICENSE)
