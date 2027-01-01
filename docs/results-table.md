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

Minutes are the replay's, also for the rule set that ran live. They are counted from the injection, whole and rounded down: read them as within about a minute.
A cell with several values has them in the order of the recordings.

- any critical: minutes until the first new critical alert, whatever it is about.
- compared: firings in the window matched between live and replay, for the rule set that ran live, without
  Watchdog. It checks the recording, so every rule set has it.

### Fault 03, recording 03-20261224T004238Z-48c5

- awesome, stack-defaults: not scored, overload: etcd_commit_5m_seconds is 0.3065600000000001, over the limit of 0.25

### Fault 06, recording 06-20261224T020835Z-c0a8

- awesome, stack-defaults: not scored, overload: etcd_commit_5m_seconds is 0.43377777777777715, over the limit of 0.25

### Fault 09, recording 09-20261224T004034Z-353f

- awesome, stack-defaults: not scored, overload: etcd_commit_5m_seconds is 0.3971657142857147, over the limit of 0.25

### Quiet runs on test bed 02ba85c05ae4166dd7d8fb5c3bfbcdb84e6d22df88eb781e149b7388eb231e4a

Recordings on this test bed: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8

- used: quiet-20261224T154514Z-6681 (all 24)
- used: quiet-20261224T155017Z-13c7 (all 24)
- used: quiet-20261224T185248Z-721a (all 24)
- used: quiet-20261224T203208Z-3fad (all 24)
- refused: quiet-20261223T203809Z-2204, bed: another test bed (all 24)
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261223T203815Z-3dbb, bed: another test bed (all 24)
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261223T203900Z-7476, bed: another test bed (all 24)
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261223T204006Z-5e31, bed: another test bed (all 24)
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261224T003806Z-aad2, bed: another test bed (all 24)
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261224T003806Z-aad2, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261224T003812Z-0429, bed: another test bed (all 24)
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261224T003812Z-0429, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261224T003812Z-0fb3, bed: another test bed (all 24)
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261224T003812Z-0fb3, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261224T021026Z-c0d5, bed: another test bed (all 24)
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261224T021026Z-c0d5, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261224T021032Z-25fa, bed: another test bed (all 24)
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "04" has now
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "05" has now
  - only for: 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "07" has now
  - only for: 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "08" has now
  - only for: 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "11" has now
  - only for: 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "12" has now
  - only for: 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "13" has now
  - only for: 13-20261224T141435Z-d331, 13-20261224T172240Z-913a
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "14" has now
  - only for: 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "15" has now
  - only for: 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "16" has now
  - only for: 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "17" has now
  - only for: 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- refused: quiet-20261224T021032Z-25fa, check: it did not run the check that fault "18" has now
  - only for: 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- refused: quiet-20261224T021032Z-25fa, overload: etcd_commit_5m_seconds is 0.29952000000000073, over the limit of 0.25 (all 24)

### Quiet runs on test bed ccb89d081181bd75bc114ba72e78cce3b8f48df91ac23e560f8c240b6e5494ff

Recordings on this test bed: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T004238Z-48c5, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T020835Z-c0a8, 06-20261224T034901Z-dcad, 09-20261224T004034Z-353f, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28

- used: quiet-20261224T003806Z-aad2 (all 15)
- used: quiet-20261224T003812Z-0429 (all 15)
- used: quiet-20261224T003812Z-0fb3 (all 15)
- used: quiet-20261224T021026Z-c0d5 (all 15)
- refused: quiet-20261223T203809Z-2204, bed: another test bed (all 15)
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "01" has now
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "03" has now
  - only for: 03-20261224T004238Z-48c5, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "06" has now
  - only for: 06-20261224T003812Z-60a2, 06-20261224T020835Z-c0a8, 06-20261224T034901Z-dcad
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "09" has now
  - only for: 09-20261224T004034Z-353f, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44
- refused: quiet-20261223T203809Z-2204, check: it did not run the check that fault "10" has now
  - only for: 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- refused: quiet-20261223T203815Z-3dbb, bed: another test bed (all 15)
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "01" has now
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "03" has now
  - only for: 03-20261224T004238Z-48c5, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "06" has now
  - only for: 06-20261224T003812Z-60a2, 06-20261224T020835Z-c0a8, 06-20261224T034901Z-dcad
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "09" has now
  - only for: 09-20261224T004034Z-353f, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44
- refused: quiet-20261223T203815Z-3dbb, check: it did not run the check that fault "10" has now
  - only for: 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- refused: quiet-20261223T203900Z-7476, bed: another test bed (all 15)
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "01" has now
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "03" has now
  - only for: 03-20261224T004238Z-48c5, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "06" has now
  - only for: 06-20261224T003812Z-60a2, 06-20261224T020835Z-c0a8, 06-20261224T034901Z-dcad
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "09" has now
  - only for: 09-20261224T004034Z-353f, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44
- refused: quiet-20261223T203900Z-7476, check: it did not run the check that fault "10" has now
  - only for: 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- refused: quiet-20261223T204006Z-5e31, bed: another test bed (all 15)
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "01" has now
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "03" has now
  - only for: 03-20261224T004238Z-48c5, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "06" has now
  - only for: 06-20261224T003812Z-60a2, 06-20261224T020835Z-c0a8, 06-20261224T034901Z-dcad
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "09" has now
  - only for: 09-20261224T004034Z-353f, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44
- refused: quiet-20261223T204006Z-5e31, check: it did not run the check that fault "10" has now
  - only for: 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- refused: quiet-20261224T021032Z-25fa, overload: etcd_commit_5m_seconds is 0.29952000000000073, over the limit of 0.25 (all 15)
- refused: quiet-20261224T154514Z-6681, bed: another test bed (all 15)
- refused: quiet-20261224T155017Z-13c7, bed: another test bed (all 15)
- refused: quiet-20261224T185248Z-721a, bed: another test bed (all 15)
- refused: quiet-20261224T203208Z-3fad, bed: another test bed (all 15)

### Quiet runs on test bed dee37202ca7e1cfab8711f52dd6161c1401aa7734a9803ca308a706731afb957

Recordings on this test bed: 02-20261223T203813Z-b7dc

- used: quiet-20261223T203809Z-2204 (all 1)
- used: quiet-20261223T203815Z-3dbb (all 1)
- used: quiet-20261223T203900Z-7476 (all 1)
- used: quiet-20261223T204006Z-5e31 (all 1)
- refused: quiet-20261224T003806Z-aad2, bed: another test bed (all 1)
- refused: quiet-20261224T003812Z-0429, bed: another test bed (all 1)
- refused: quiet-20261224T003812Z-0fb3, bed: another test bed (all 1)
- refused: quiet-20261224T021026Z-c0d5, bed: another test bed (all 1)
- refused: quiet-20261224T021032Z-25fa, bed: another test bed (all 1)
- refused: quiet-20261224T021032Z-25fa, overload: etcd_commit_5m_seconds is 0.29952000000000073, over the limit of 0.25 (all 1)
- refused: quiet-20261224T154514Z-6681, bed: another test bed (all 1)
- refused: quiet-20261224T155017Z-13c7, bed: another test bed (all 1)
- refused: quiet-20261224T185248Z-721a, bed: another test bed (all 1)
- refused: quiet-20261224T203208Z-3fad, bed: another test bed (all 1)

### Rules of awesome that cannot be judged

A rule with nothing under it holds for every scored recording of this set: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8

- CorednsForwardPluginHighLatency (rule coredns-embedded-exporter.yaml/EmbeddedExporter/4): nothing offered coredns_forward_request_duration_seconds_bucket
- CorednsForwardPluginServfailRateCritical (rule coredns-embedded-exporter.yaml/EmbeddedExporter/0): nothing offered coredns_forward_responses_total
- CorednsForwardPluginServfailRateHigh (rule coredns-embedded-exporter.yaml/EmbeddedExporter/7): nothing offered coredns_forward_responses_total
- CorednsForwardUpstreamHealthcheckFailing (rule coredns-embedded-exporter.yaml/EmbeddedExporter/8): nothing offered coredns_forward_healthcheck_failures_total
- EtcdGrpcRequestsSlow (rule etcd-embedded-exporter.yaml/EmbeddedExporter/11): nothing offered grpc_server_handling_seconds_bucket
- EtcdHighNumberOfFailedHttpRequestsCritical (rule etcd-embedded-exporter.yaml/EmbeddedExporter/8): nothing offered etcd_http_failed_total, etcd_http_received_total
- EtcdHighNumberOfFailedHttpRequestsWarning (rule etcd-embedded-exporter.yaml/EmbeddedExporter/12): nothing offered etcd_http_failed_total, etcd_http_received_total
- EtcdHttpRequestsSlow (rule etcd-embedded-exporter.yaml/EmbeddedExporter/13): nothing offered etcd_http_successful_duration_seconds_bucket
- EtcdMemberCommunicationSlow (rule etcd-embedded-exporter.yaml/EmbeddedExporter/14): nothing offered etcd_network_peer_round_trip_time_seconds_bucket
- EtcdPeerCommunicationFailures (rule etcd-embedded-exporter.yaml/EmbeddedExporter/16): nothing offered etcd_network_peer_sent_failures_total
- HostContextSwitchingHigh (rule host-and-hardware-node-exporter.yaml/NodeExporter/22): looks back 24h0m0s, too long for a young cluster
- HostEdacCorrectableErrorsDetected (rule host-and-hardware-node-exporter.yaml/NodeExporter/38): nothing offered node_edac_correctable_errors_total
- HostEdacUncorrectableErrorsDetected (rule host-and-hardware-node-exporter.yaml/NodeExporter/32): nothing offered node_edac_uncorrectable_errors_total
- HostMemoryIsUnderutilized (rule host-and-hardware-node-exporter.yaml/NodeExporter/7): looks back 168h0m0s, too long for a young cluster
- HostNetworkBondDegraded (rule host-and-hardware-node-exporter.yaml/NodeExporter/16): nothing offered node_bonding_active, node_bonding_slaves
- HostNodeOvertemperatureAlarm (rule host-and-hardware-node-exporter.yaml/NodeExporter/20): nothing offered node_hwmon_temp_alarm, node_hwmon_temp_crit_alarm_celsius
  - only for: 01-20261224T003808Z-81f8, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 03-20261224T034856Z-7e6a, 04-20261224T172241Z-d7a9, 07-20261224T141509Z-6c78, 08-20261224T172236Z-3bd5, 09-20261224T021101Z-0d77, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28, 11-20261224T141521Z-1e30, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 14-20261224T141522Z-e5b5, 15-20261224T172235Z-d3c8, 16-20261224T172244Z-2999, 18-20261224T154452Z-7112
- HostPhysicalComponentTooHot (rule host-and-hardware-node-exporter.yaml/NodeExporter/23): nothing offered node_hwmon_temp_celsius, node_hwmon_temp_max_celsius
  - only for: 01-20261224T003808Z-81f8, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 03-20261224T034856Z-7e6a, 04-20261224T172241Z-d7a9, 07-20261224T141509Z-6c78, 08-20261224T172236Z-3bd5, 09-20261224T021101Z-0d77, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28, 11-20261224T141521Z-1e30, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 14-20261224T141522Z-e5b5, 15-20261224T172235Z-d3c8, 16-20261224T172244Z-2999, 18-20261224T154452Z-7112
- HostPhysicalComponentTooHot (rule host-and-hardware-node-exporter.yaml/NodeExporter/23): nothing offered node_hwmon_temp_max_celsius
  - only for: 01-20261224T003811Z-588d, 04-20261224T141455Z-6b20, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 13-20261224T172240Z-913a, 14-20261224T172230Z-271f, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b
- HostSoftwareRaidDiskFailure (rule host-and-hardware-node-exporter.yaml/NodeExporter/30): nothing offered node_md_disks
- HostSoftwareRaidInsufficientDrives (rule host-and-hardware-node-exporter.yaml/NodeExporter/21): nothing offered node_md_disks, node_md_disks_required
- HostSystemdServiceCrashLooping (rule host-and-hardware-node-exporter.yaml/NodeExporter/37): nothing offered node_systemd_service_restart_total
- HostSystemdServiceCrashed (rule host-and-hardware-node-exporter.yaml/NodeExporter/29): nothing offered node_systemd_unit_state
- KubernetesHpaMetricsUnavailability (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/28): nothing offered kube_horizontalpodautoscaler_status_condition
- KubernetesHpaScaleInability (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/27): nothing offered kube_horizontalpodautoscaler_spec_max_replicas, kube_horizontalpodautoscaler_status_condition, kube_horizontalpodautoscaler_status_desired_replicas
- KubernetesHpaScaleMaximum (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/41): nothing offered kube_horizontalpodautoscaler_spec_max_replicas, kube_horizontalpodautoscaler_spec_min_replicas, kube_horizontalpodautoscaler_status_desired_replicas
- KubernetesHpaUnderutilized (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/42): nothing offered kube_horizontalpodautoscaler_spec_min_replicas, kube_horizontalpodautoscaler_status_desired_replicas; looks back 24h0m0s, too long for a young cluster
- KubernetesKube-state-metricsList/watchErrors (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/18): nothing offered kube_state_metrics_list_total, kube_state_metrics_watch_total
- KubernetesPersistentvolumeError (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/11): nothing offered kube_persistentvolume_status_phase
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubernetesPersistentvolumeclaimPending (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/25): nothing offered kube_persistentvolumeclaim_status_phase
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubernetesPoddisruptionbudgetNotEnoughHealthyPods (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/39): nothing offered kube_poddisruptionbudget_status_current_healthy, kube_poddisruptionbudget_status_desired_healthy
- KubernetesResourcequotaExceeded (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/43): nothing offered kube_resourcequota
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubernetesVolumeFullInFourDays (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/26): nothing offered kubelet_volume_stats_available_bytes
- KubernetesVolumeInodesFullInFourDays (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/6): nothing offered kubelet_volume_stats_inodes_free
- KubernetesVolumeOutOfDiskSpace (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/5): nothing offered kubelet_volume_stats_available_bytes, kubelet_volume_stats_capacity_bytes
- KubernetesVolumeOutOfInodes (rule kubernetes-kubestate-exporter.yaml/KubestateExporter/7): nothing offered kubelet_volume_stats_inodes, kubelet_volume_stats_inodes_free
- PrometheusServiceDiscoveryRefreshFailure (rule prometheus-self-monitoring-embedded-exporter.yaml/EmbeddedExporter/31): nothing offered prometheus_sd_refresh_failures_total

### Rules of stack-defaults that cannot be judged

A rule with nothing under it holds for every scored recording of this set: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8

- AlertmanagerClusterFailedPeers (rule kps-kube-prometheus-stack-alertmanager.rules.yaml/alertmanager.rules/8): nothing offered alertmanager_cluster_failed_peers
- AlertmanagerMembersInconsistent (rule kps-kube-prometheus-stack-alertmanager.rules.yaml/alertmanager.rules/1): nothing offered alertmanager_cluster_members
- CPUThrottlingHigh (rule kps-kube-prometheus-stack-kubernetes-resources.yaml/kubernetes-resources/7): nothing offered container_cpu_cfs_periods_total, container_cpu_cfs_throttled_periods_total
  - only for: 02-20261223T203813Z-b7dc
- KubeAPIErrorBudgetBurn (rule kps-kube-prometheus-stack-kube-apiserver-slos.yaml/kube-apiserver-slos/2): looks back 24h5m0s, too long for a young cluster
- KubeAPIErrorBudgetBurn (rule kps-kube-prometheus-stack-kube-apiserver-slos.yaml/kube-apiserver-slos/3): looks back 72h5m0s, too long for a young cluster
- KubeCPUQuotaOvercommit (rule kps-kube-prometheus-stack-kubernetes-resources.yaml/kubernetes-resources/2): nothing offered kube_resourcequota
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubeHpaMaxedOut (rule kps-kube-prometheus-stack-kubernetes-apps.yaml/kubernetes-apps/15): nothing offered kube_horizontalpodautoscaler_spec_max_replicas, kube_horizontalpodautoscaler_spec_min_replicas, kube_horizontalpodautoscaler_status_condition, kube_horizontalpodautoscaler_status_current_replicas
- KubeHpaReplicasMismatch (rule kps-kube-prometheus-stack-kubernetes-apps.yaml/kubernetes-apps/14): nothing offered kube_horizontalpodautoscaler_spec_max_replicas, kube_horizontalpodautoscaler_spec_min_replicas, kube_horizontalpodautoscaler_status_current_replicas, kube_horizontalpodautoscaler_status_desired_replicas
- KubeMemoryQuotaOvercommit (rule kps-kube-prometheus-stack-kubernetes-resources.yaml/kubernetes-resources/3): nothing offered kube_resourcequota
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubePdbNotEnoughHealthyPods (rule kps-kube-prometheus-stack-kubernetes-apps.yaml/kubernetes-apps/16): nothing offered kube_poddisruptionbudget_status_current_healthy, kube_poddisruptionbudget_status_desired_healthy, kube_poddisruptionbudget_status_expected_pods
- KubePersistentVolumeErrors (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/4): nothing offered kube_persistentvolume_status_phase
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubePersistentVolumeFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/0): nothing offered kube_persistentvolumeclaim_access_mode, kube_persistentvolumeclaim_labels, kubelet_volume_stats_available_bytes, kubelet_volume_stats_capacity_bytes, kubelet_volume_stats_used_bytes
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubePersistentVolumeFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/0): nothing offered kubelet_volume_stats_available_bytes, kubelet_volume_stats_capacity_bytes, kubelet_volume_stats_used_bytes
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- KubePersistentVolumeFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/1): nothing offered kube_persistentvolumeclaim_access_mode, kube_persistentvolumeclaim_labels, kubelet_volume_stats_available_bytes, kubelet_volume_stats_capacity_bytes, kubelet_volume_stats_used_bytes
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubePersistentVolumeFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/1): nothing offered kubelet_volume_stats_available_bytes, kubelet_volume_stats_capacity_bytes, kubelet_volume_stats_used_bytes
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- KubePersistentVolumeInodesFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/2): nothing offered kube_persistentvolumeclaim_access_mode, kube_persistentvolumeclaim_labels, kubelet_volume_stats_inodes, kubelet_volume_stats_inodes_free, kubelet_volume_stats_inodes_used
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubePersistentVolumeInodesFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/2): nothing offered kubelet_volume_stats_inodes, kubelet_volume_stats_inodes_free, kubelet_volume_stats_inodes_used
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- KubePersistentVolumeInodesFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/3): nothing offered kube_persistentvolumeclaim_access_mode, kube_persistentvolumeclaim_labels, kubelet_volume_stats_inodes, kubelet_volume_stats_inodes_free, kubelet_volume_stats_inodes_used
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubePersistentVolumeInodesFillingUp (rule kps-kube-prometheus-stack-kubernetes-storage.yaml/kubernetes-storage/3): nothing offered kubelet_volume_stats_inodes, kubelet_volume_stats_inodes_free, kubelet_volume_stats_inodes_used
  - only for: 04-20261224T141455Z-6b20, 04-20261224T172241Z-d7a9, 05-20261224T141448Z-fa7b, 05-20261224T203206Z-979c, 07-20261224T141509Z-6c78, 07-20261224T172234Z-bf8c, 08-20261224T141458Z-6193, 08-20261224T172236Z-3bd5, 11-20261224T141521Z-1e30, 11-20261224T172246Z-fbb5, 12-20261224T141519Z-fa4e, 12-20261224T172225Z-97e3, 13-20261224T141435Z-d331, 13-20261224T172240Z-913a, 14-20261224T141522Z-e5b5, 14-20261224T172230Z-271f, 15-20261224T141435Z-1f50, 15-20261224T172235Z-d3c8, 16-20261224T141502Z-dd2f, 16-20261224T172244Z-2999, 17-20261224T154445Z-5a15, 17-20261224T173813Z-c45b, 18-20261224T154452Z-7112, 18-20261224T185716Z-59d8
- KubeQuotaAlmostFull (rule kps-kube-prometheus-stack-kubernetes-resources.yaml/kubernetes-resources/4): nothing offered kube_resourcequota
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubeQuotaExceeded (rule kps-kube-prometheus-stack-kubernetes-resources.yaml/kubernetes-resources/6): nothing offered kube_resourcequota
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubeQuotaFullyUsed (rule kps-kube-prometheus-stack-kubernetes-resources.yaml/kubernetes-resources/5): nothing offered kube_resourcequota
  - only for: 01-20261224T003808Z-81f8, 01-20261224T003811Z-588d, 02-20261223T203813Z-b7dc, 02-20261224T003808Z-d0ab, 02-20261224T020809Z-e8ab, 03-20261224T020828Z-4d15, 03-20261224T034856Z-7e6a, 06-20261224T003812Z-60a2, 06-20261224T034901Z-dcad, 09-20261224T021101Z-0d77, 09-20261224T035329Z-8d44, 10-20261224T003808Z-6804, 10-20261224T021004Z-cf28
- KubeStateMetricsListErrors (rule kps-kube-prometheus-stack-kube-state-metrics.yaml/kube-state-metrics/0): nothing offered kube_state_metrics_list_total
- KubeStateMetricsShardingMismatch (rule kps-kube-prometheus-stack-kube-state-metrics.yaml/kube-state-metrics/2): nothing offered kube_state_metrics_total_shards
- KubeStateMetricsShardsMissing (rule kps-kube-prometheus-stack-kube-state-metrics.yaml/kube-state-metrics/3): nothing offered kube_state_metrics_shard_ordinal, kube_state_metrics_total_shards
- KubeStateMetricsWatchErrors (rule kps-kube-prometheus-stack-kube-state-metrics.yaml/kube-state-metrics/1): nothing offered kube_state_metrics_watch_total
- KubeletServerCertificateExpiration (rule kps-kube-prometheus-stack-kubernetes-system-kubelet.yaml/kubernetes-system-kubelet/10): nothing offered kubelet_certificate_manager_server_ttl_seconds
- KubeletServerCertificateExpiration (rule kps-kube-prometheus-stack-kubernetes-system-kubelet.yaml/kubernetes-system-kubelet/11): nothing offered kubelet_certificate_manager_server_ttl_seconds
- KubeletServerCertificateRenewalErrors (rule kps-kube-prometheus-stack-kubernetes-system-kubelet.yaml/kubernetes-system-kubelet/13): nothing offered kubelet_server_expiration_renew_errors
- NodeBondingDegraded (rule kps-kube-prometheus-stack-node-exporter.yaml/node-exporter/25): nothing offered node_bonding_active, node_bonding_slaves
- NodeRAIDDegraded (rule kps-kube-prometheus-stack-node-exporter.yaml/node-exporter/14): nothing offered node_md_disks, node_md_disks_required
- NodeRAIDDiskFailure (rule kps-kube-prometheus-stack-node-exporter.yaml/node-exporter/15): nothing offered node_md_disks
- NodeSystemdServiceCrashlooping (rule kps-kube-prometheus-stack-node-exporter.yaml/node-exporter/24): nothing offered node_systemd_service_restart_total
- NodeSystemdServiceFailed (rule kps-kube-prometheus-stack-node-exporter.yaml/node-exporter/23): nothing offered node_systemd_unit_state
- PrometheusOperatorResourceError (rule kps-kube-prometheus-stack-prometheus-operator.yaml/prometheus-operator/11): nothing offered prometheus_operator_prometheus_agent_status_condition
- PrometheusOperatorResourceError (rule kps-kube-prometheus-stack-prometheus-operator.yaml/prometheus-operator/9): nothing offered prometheus_operator_thanos_ruler_status_condition
- PrometheusRemoteStorageFailures (rule kps-kube-prometheus-stack-prometheus.yaml/prometheus/11): nothing offered prometheus_remote_storage_failed_samples_total, prometheus_remote_storage_samples_failed_total, prometheus_remote_storage_samples_total, prometheus_remote_storage_succeeded_samples_total
- PrometheusRemoteWriteBehind (rule kps-kube-prometheus-stack-prometheus.yaml/prometheus/12): nothing offered prometheus_remote_storage_queue_highest_sent_timestamp_seconds, prometheus_remote_storage_queue_highest_timestamp_seconds
- PrometheusRemoteWriteDesiredShards (rule kps-kube-prometheus-stack-prometheus.yaml/prometheus/13): nothing offered prometheus_remote_storage_shards_desired, prometheus_remote_storage_shards_max
- PrometheusSDRefreshFailure (rule kps-kube-prometheus-stack-prometheus.yaml/prometheus/1): nothing offered prometheus_sd_refresh_failures_total
- etcdGRPCRequestsSlow (rule kps-kube-prometheus-stack-etcd.yaml/etcd/6): nothing offered grpc_server_handling_seconds_bucket
- etcdMemberCommunicationSlow (rule kps-kube-prometheus-stack-etcd.yaml/etcd/7): nothing offered etcd_network_peer_round_trip_time_seconds_bucket
