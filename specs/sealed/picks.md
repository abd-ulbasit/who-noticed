# How the six were picked

Written by the session that picked them, before any of our rules existed. In here an outage is called by its number in
[pool.tsv](pool.tsv), "candidate 9", or by its id, "19".

## The brief

> Read CLAUDE.md, docs/PRD.md, specs/README.md, three files of specs/faults, bed/, docs/milestones/4.md and this file.
> Do not open: other notes, recordings, releases, .runs, docs/evidence, docs/milestones/2.md and 3.md, issues, pull requests, BlindSpot's results. Do not open the rule files of the two sets before the lot is drawn.
> 1. Write a pool of at least 24 outages, half near, half far, over all five areas of the PRD's table. If you cannot find 24 good ones, write fewer, and how many and why. Each has a public source that shows it happens to people. The bed can show it with no change to bed/, with harm that a user sees and an error that has a name. None is one of the 18, or the same change to the same object. Do not choose by what you think an alert would say. If you notice that you do, write it down.
> 2. Draw: `openssl rand -hex 32` once, into picks.md. Order near and far each by the sha256 of that number, a space and the line's number. Go through both orders in turns, near then far, and take three of each. Pass over one whose area has two already. If one order runs out, the other does not fill up.
> 3. For each of the six: fault file, check, a planted mistake, and in picks.md why the harm lasts 75 minutes. The target lists the broken object by every label under which any metric of the shipped stack names it, not just those that the two sets use. `alertname` only as "The six" in specs/README.md allows.
> 4. Try both on this Mac, each on a fresh cluster: works, broken, broken, and never "broken" with the mistake. Where Kubernetes could repair it by itself, one more trial with `-window 75m`. Two repairs at most, then drop it, write why, and take the next of the same order. If fewer than six good ones come out, that many are sealed. If fewer than four, seal nothing and report: the owner decides.
> 5. A second session in this folder reviews the six as CLAUDE.md asks, and plants one mistake of its own in one of them. Findings and answers go into picks.md.
> 6. Ids 19 to 24, near ones first. Put all into specs/faults of your clone and make one quiet trial: all 24 checks say "works" three times. If one does not, find out which one disturbs it.
> 7. Test data. `make check` in your clone with the six and their Go test, through heavy.sh. Then LIST, pack, delete the rest, report.

In it, "this file" stood for the notes that the session got, and "bed/" for the test bed at the commit that
[trials.tsv](trials.tsv) names.

## The pool

- 30 candidates, 15 near and 15 far. The areas: control plane 4, API extensions 7, quiet wiring 6, quiet workloads 8,
  nodes and monitoring 5. For "far" in the control plane only one good one was found: almost every other part of it is
  the scheduler, the controller manager, etcd or the API server, and those are near.
- The sources were searched for on Stack Overflow, GitHub and the web. Most show the same break. Three show it less
  directly: for 2 and 3 the source is about rights or limits that were lost or set wrong in general, and for 9 it is the
  warning of a cloud provider about exactly this mistake.
- The pool was finished, and its sha256 written down, before the lot was drawn: `8354c79b7ba5ceacdf79ed9bc31fe81586e315758520b583f26444d05d7288df` (the lines as they stand in
  pool.tsv, columns 1 to 6, with `|` between them).
- **Thoughts about alerts.** The brief asks to write them down. Twice, while making the pool, it crossed my mind that a
  replica that is not ready is something that rules can see. I did not leave anything out or take anything in for that. I
  did leave out node-exporter, etcd and Prometheus itself, for another reason: the four numbers that say whether the
  machine was overloaded come from them, so a run that breaks them could never be scored. And I know the common rule
  sets in general, like anybody who wrote about Kubernetes, so "without thinking of alerts" is my word and no more.
- One line of the pool was wrong. For candidate 9 it said that CoreDNS answers "no such name". It answers "server
  failure". The harm is the same. The line stands as it was drawn.

## The lot

`e46743362db9af4668c5b719744bc0716bf1af24a22fffbf704cb09d4453eb72`, drawn once with `openssl rand -hex 32`. The order of each half is that of
`printf '%s %s' e46743362db9af4668c5b719744bc0716bf1af24a22fffbf704cb09d4453eb72 NUMBER | shasum -a 256`, smallest first.

- Near: 9, 13, 1, 8, 5, 14, 6, 4, 10, 7, 2, 11, 15, 3, 12.
- Far: 22, 19, 29, 23, 26, 30, 27, 18, 24, 28, 17, 20, 21, 16, 25.

Taken in turns from the two orders, near first: 9, 22, 13, 19, 1, 29. No area had more than two, so none was passed
over.

| Id | Candidate | Half |
|---|---|---|
| 19 | 9 | near |
| 20 | 13 | near |
| 21 | 1 | near |
| 22 | 22 | far |
| 23 | 19 | far |
| 24 | 29 | far |

Only then did I open the rule files of the two sets, and only to look for alerts that name the part without any label of
it. None of that changed what is broken or how it is checked.

## Why each lasts 75 minutes

- **19:** the configuration is a ConfigMap, and nothing in the cluster writes it again. CoreDNS keeps what it read.
- **20:** the claim is gone from the API server, and its disk was deleted with it. No controller makes a claim for a
  Deployment. The new Pod waits for it for ever.
- **21:** the API server makes its default roles and bindings only when it starts, and nothing here starts it again.
  This one was watched for the whole 75 minutes, because a restart would end it: "broken" at the
  end too, the API server and the scheduler with 0 restarts, and the Pod of the CronJob waiting for 74 minutes.
- **22:** kindnet puts the configuration of the plugins on each node, not the programs. They came with the image of the
  node, and kindnet has only `/etc/cni/net.d` of the node in its Pod, so it could not put one back.
- **23:** it is a label of a namespace. Nothing owns it but the person who set it.
- **24:** the operator keeps the StatefulSet as the Alertmanager object says, so it keeps the mistake too. No node has
  that much memory, and none is added.

## The planted mistakes

Each is a slip that somebody could make while writing the injection. The command ends well, and the check must not say
"broken".

- **19:** the block gets the word that passes other names on, so nobody loses a name.
- **20:** the claim is deleted, but the app is not restarted, so it keeps its disk.
- **21:** another ClusterRoleBinding of the scheduler is deleted, `system:volume-scheduler`. The rights that a plain Pod
  needs stay.
- **22:** the file is moved away on the control plane, where no new Pod starts.
- **23:** the label says `warn` instead of `enforce`, so the API server warns and lets the Pod in.
- **24:** Alertmanager asks for 256Mi, which fits. It is replaced once and answers again.

## The trials

Each on a fresh cluster on a Mac with 16 GB, one at a time, deleted afterwards. [trials.tsv](trials.tsv) has them all.

- The images came from a copy on the same machine, through the settings of the container runtime of the nodes, because the
  internet was slow that day. The digests are the same, and `bed/` was not touched. The bed got 1500 seconds to come up
  instead of 900, for the same reason.
- One cluster was used only to look around, before any trial. It is not in the list.
- **19 had a second real trial** after the inner review, with a sharper check. See below.
- **20 had one more real trial.** After the first one I made `broken` stricter: it now also wants the failed write, so an old
  Pod that still saves cannot count. The first outputs fit both patterns.
- All six files have the injection and the check, byte for byte, that ran in their last real trial.
- **21 had one long trial** of 75 minutes, see "Why each lasts". The others were watched for 3 minutes after the
  injection. That they last is an argument there, not something that was seen.
- **One quiet trial** with nothing broken: all 24 checks said "works" three times. No Pod of a check was left over.
- The commits in trials.tsv are those of the picker's own clone: `main` at 588fe3e with the drafts on top. They were
  never pushed, and the clone is deleted. What ties a trial to its file is the checksum of its injection and check
  (`action_sha256` in the manifest). That of each last trial of the real thing, which is also that of the sealed file:
  - 19, 2026-12-27T11:00:16.589Z: `458dc5be1f7432807145b203e57293e0049addf92b3e329f7a9d09e58ee933a8`
  - 20, 2026-12-27T11:34:15.060Z: `471c2ff46ef1f43a8ee76976bb613d3525f6b212cc4f2bcde3f659561d4743aa`
  - 21, 2026-12-27T11:50:15.218Z: `bcc5d61264f2eadad98a758437800d1c3941e5c5ef821829fcbda9a8936a0505`
  - 22, 2026-12-27T09:40:46.368Z: `4ab4b37a62c24e477b6e1fc96631d809044d03f47e9a7696b0f6d0b05d80d263`
  - 23, 2026-12-27T09:48:08.755Z: `392b123d2d0702ce69172daeb584ce7d9299bc15bde25ff480700abcd5be85d8`
  - 24, 2026-12-27T09:57:11.828Z: `a9a52631117800a043d0c3968ddbed016b7b12234427639746eefffcfddf3ac2`

## The inner review

An agent of the strongest model at high effort got the six files, the PRD, `specs/`, the test bed and the trials, but
none of the reasons above. What it found, and what I did:

1. **22, must fix:** the target took in everything about the node, so a node that is short of memory would have
   counted as "named it". *Fixed.* The target now has what the node says about giving a Pod its network, and whether its
   network is ready. The node as a whole is a consequence, without what is said about pressure.
2. **22:** an alert about a Pod's network that has lost the label of the node was not taken in. *Fixed.*
3. **24:** `KubeMemoryOvercommit` will fire, truly, and has no label at all. *Fixed:* a consequence. An alert of our rules like
   it has no such line, and nobody can write one now.
4. **24:** numbers for the namespace as a whole were missing. *Fixed.*
5. **24:** the consequence about Prometheus also took in alerts about its rules and about what it scrapes. *Fixed.*
6. **21, 22, 23:** the reason said that the CronJob makes a new Pod every 2 minutes. It does not while one waits. *Fixed.*
7. **20:** the pattern was changed after the trial. *Tried again*, see above.
8. The script that looks for labels that no selector takes in found nothing when it was given a whole fault file. It had
   been given the targets alone, where it works. *Mended all the same, and run again.*
9. **21:** if the API server starts again within the 75 minutes, it puts the binding back. *Known.* The last check would then
   say "works", and no wrong verdict comes of it. It did not start again in any trial.
10. **21:** the check cannot tell a scheduler without rights from one that is gone. *Left.* The part and the harm are the same.
11. **23:** an alert about failed calls of the controller manager may name nothing but the program. *Fixed.* My first way was a
    label, and it took in everything about that program. The review refused it too, see 15. Now one alert is let in by its name.
12. **23:** the namespace itself is only taken in as `phase="Active"`. *Left.* The other numbers about it say when it was made.
13. The tests spoke of outputs that were not there yet, and a slip had left empty folders. *Both done.*
14. **19:** the check asked for one name only, so it could not tell "all names of the cluster" from "the names of one
    namespace". *Fixed,* see below.
15. **23:** see 11.
16. **22:** the node as a whole still takes in an alert about a certificate or about too many Pods. *Left.* Neither can be true here.

**Its own mistake fooled the check of 19.** It gave the block a zone, `shop.svc.cluster.local`, so only the names of one
namespace were lost, and the check said "broken" twice. The check now asks for names of two namespaces. With the new
text there was a new real trial, one more with my mistake, and one more with the mistake of the reviewer: "works", then
"broken" twice, "works" all the way, and never "broken" but "unclear" for the 10 minutes.
This was the one repair of 19.

## How I know that the tests can fail

In a throwaway copy, one change at a time: each condition of each `broken` taken out, a time limit, a word of an injection and
a selector changed. Each time a test failed. All six planted mistakes ran on a cluster, and no check said "broken".
