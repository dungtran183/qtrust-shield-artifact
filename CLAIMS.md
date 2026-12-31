# Claims files: time of writing, prior knowledge, results

Each file states claims with criteria and was written before the runs that test them. Missed claims stay in the files and are reported.
Claims are paired by seed with 95 percent bootstrap intervals unless a file states otherwise.

| File | Written | Known at that time | Results |
|---|---|---|---|
| `claims.yaml` | 2026-12-27, before the pilot | seeds 1 to 4, seen while the simulator was debugged; the pilot uses seeds from 101 | `results/pilot1_522447` (pilot only) |
| `claims_shield.yaml` | 2026-12-28, before the main campaign | runs with seeds 1 to 40 during debugging, which showed the direction of most claims: these claims are confirmatory, not blind. A 30 s smoke test used seed 201; the campaign uses seeds from 301 | `results/shield1_522606` |
| `claims_proto.yaml` | 2026-12-29, before the prototype campaign | the simulation results, and smoke runs of `qnode` with seed 1; the campaign uses seeds from 301 | `results/controls_20261229` |
| `claims_revision.yaml` | 2026-12-29, before the campaign | all earlier results and pilot seed 1 of `compose`, which showed the direction of C2 to C4 (confirmatory); no run of `cost4`, `cost16`, `sustain`. Seeds from 401 | `results/revision_20261229` |
| `claims_revision_proto.yaml` | 2026-12-29, before the second prototype campaign | the first prototype campaign, unit tests, one smoke run with seed 1 | `results/revision_20261229/proto*.jsonl` |
| `claims_revision_mig.yaml` | 2026-12-29 | earlier results | `results/revision_20261229/mig.jsonl` |
| `claims_revision_t2.yaml` | 2026-12-29 | earlier results | `results/revision_20261229/cost4x.jsonl` |
| `claims_revision_n16.yaml` | 2026-12-30 | earlier results | `results/revision_20261229/proto16solo.jsonl` |
| `claims_revision_r7.yaml`, `r7b`, `r7c`, `r7d` | 2026-12-30, each before its campaign | the campaigns before it | `results/revision_20261229/r7` to `r7d` |
| `claims_revision_r7net.yaml` | 2026-12-30 | the unit test `r7_test.go` and pilot seeds 1 and 2, not part of the results | `results/revision_20261229/r7net` |
| `claims_revision_r7e.yaml` | 2026-12-30 | see `seen_before` in the file | `results/revision_20261229/r7e` |
| `claims_revision_policy.yaml` | 2026-12-30, before the first read of the test part of the trace | see `seen_before`; the arms with resubmission, claim A7 and the grid at high load were added after the pilot and before the lock | `results/policy` |
| `claims_revision_policy_fix.yaml` | 2026-12-31, before the first run on its windows | all results of the first placement campaign | `results/policy_fix` |
| `claims_revision_timers.yaml` | 2026-12-31, before the first run on its windows | the missed claim C3 of the second placement campaign and the pilots in `results/timers_pilot`. A start one minute before the lock was stopped and its attack runs deleted, to correct two numbers under `seen_before` | `results/timers` |

## Details
- **Reason for `claims_revision.yaml`:** the runs of the first overhead table did not receive the same transactions with and without the shield,
  and the shield had not been compared with a safe composition of known mechanisms on the same ledger.
- **Reason for `claims_revision_proto.yaml`:** (1) a member that a message moved to a higher view did not restart its timer and could stay there
  for ever; 11 of the 75 archived runs with the full shield ended with a held balance, an open reference or a frozen account. (2) The old driver
  did not follow aborts and migrations to their end. (3) The prototype left out the first 5 s, the simulator 10 s. The second campaign has the
  configurations and seeds of the first, 35 s of load (first 10 s not measured) and 40 s without load; the simulated counterparts use the same
  window and seeds. The back-off of the commit timeout stays capped at 2^6 in the program.
- **`claims_revision_r7net.yaml`:** the prototype implements R7, rotation timeouts and measured delays; each validator derives count, hold and
  delay from its own ledger. It has no epochs: windows of 60 heights take their place, without a draw.
- **`claims_revision_r7c.yaml`:** `run_r7c.sh`, `-tv 38.6 -sv 117.0`, drain 900 s unless the configuration states another.
- **`claims_revision_r7d.yaml`:** `run_r7d.sh`, `-tv 38.6 -sv 117.0 -guard 1`, seeds from 801. Differences are in percentage points of the share
  committed within 30 s.
- **`claims_revision_r7e.yaml`:** `run_r7e.sh`, `-tv 38.6 -sv 117.0 -guard 1`, seeds from 1001; workload, delays and faults as in `r7d`. Claims are
  in percentage points of the share committed within 30 s.
- **`claims_revision_policy.yaml`:** one round every 30 s, at most 150 requests per round, input is finalized transactions only. Seeds from 1101;
  pilot seeds 1 to 3 use the validation part. The gate before locking was passed.
- **`claims_revision_policy_fix.yaml`:** C2 to C5 and C7 have the margins of A2 to A5 and A7.
